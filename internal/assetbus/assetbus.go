// Package assetbus 把大块数据放进共享内存，用本机 HTTP 回环地址交给 WebView。
//
// 为什么不直接走 Wails 的 IPC：IPC 是 JSON-RPC 字符串，一张 1MB 的 PNG 要
// 先 base64（+33%）再塞进 JSON 字符串，Go 侧一次序列化、JS 侧一次解析，
// 两边各多一次全量拷贝。改成页面文件映射 + 回环 HTTP 之后：
//   - Go 只做一次 memcpy 进映射区，之后零拷贝输出（http.ServeContent + ReaderAt）；
//   - 浏览器侧走的是自身网络栈，能流式读、能 Range、能缓存，不占 IPC 带宽；
//   - 大数据不再出现在任何 RPC 返回值里，IPC 只传 token 和元信息。
package assetbus

import (
	"bytes"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type blob struct {
	data    []byte
	release func()
	ctype   string
	name    string
	etag    string
	exp     time.Time
}

// Bus 是一个进程内的小型只读对象服务。
type Bus struct {
	mu     sync.Mutex
	blobs  map[string]*blob
	base   string
	srv    *http.Server
	closed atomic.Bool

	servedBytes atomic.Int64
	servedCount atomic.Int64
}

// New 启动总线。监听失败时退化为内存模式（Publish 仍返回 data URL）。
func New() *Bus {
	b := &Bus{blobs: make(map[string]*blob)}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return b
	}
	b.base = "http://" + ln.Addr().String()
	mux := http.NewServeMux()
	mux.HandleFunc("/b/", b.serve)
	b.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = b.srv.Serve(ln) }()
	go b.gc()
	return b
}

// Base 返回回环根地址，未监听时为空。
func (b *Bus) Base() string { return b.base }

// Stats 供设置页展示「绕过了多少 IPC 流量」。
type Stats struct {
	Base   string `json:"base"`
	Count  int64  `json:"count"`
	Bytes  int64  `json:"bytes"`
	Blobs  int    `json:"blobs"`
	Shared bool   `json:"shared"`
}

func (b *Bus) Stats() Stats {
	b.mu.Lock()
	n := len(b.blobs)
	b.mu.Unlock()
	return Stats{
		Base:   b.base,
		Count:  b.servedCount.Load(),
		Bytes:  b.servedBytes.Load(),
		Blobs:  n,
		Shared: b.base != "",
	}
}

// Publish 把数据放进共享内存并返回可直接给 <img src> / fetch() 用的地址。
func (b *Bus) Publish(data []byte, ctype, name string) string {
	token := randToken()
	etag := fmt.Sprintf(`"%x"`, sha1.Sum(data))

	buf, release, err := allocShared(len(data))
	if err != nil || buf == nil {
		// 退化路径：直接持引用，仍然走 HTTP，只是不落在共享映射里
		buf = data
		release = func() {}
	} else {
		copy(buf, data)
	}

	if b.base == "" {
		release()
		return "data:" + ctype + ";base64," + base64.StdEncoding.EncodeToString(data)
	}

	b.mu.Lock()
	b.blobs[token] = &blob{
		data:    buf,
		release: release,
		ctype:   ctype,
		name:    name,
		etag:    etag,
		exp:     time.Now().Add(30 * time.Minute),
	}
	b.mu.Unlock()

	p := "/b/" + token + "/"
	if name != "" {
		p += url.PathEscape(name)
	}
	return b.base + p
}

// PublishJSON 序列化后发布，供前端 fetch() 取大对象（体素、方块表）。
func (b *Bus) PublishJSON(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return b.Publish(raw, "application/json; charset=utf-8", ""), nil
}

// Drop 立刻释放（例如窗口切换时主动回收）。
func (b *Bus) Drop(url string) {
	i := strings.Index(url, "/b/")
	if i < 0 {
		return
	}
	rest := url[i+3:]
	if j := strings.IndexByte(rest, '/'); j >= 0 {
		rest = rest[:j]
	}
	b.mu.Lock()
	if it, ok := b.blobs[rest]; ok {
		it.release()
		delete(b.blobs, rest)
	}
	b.mu.Unlock()
}

func (b *Bus) serve(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/b/")
	token := rest
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		token = rest[:i]
	}

	b.mu.Lock()
	it, ok := b.blobs[token]
	if ok {
		it.exp = time.Now().Add(30 * time.Minute)
	}
	b.mu.Unlock()

	if !ok {
		http.Error(w, "blob expired", http.StatusNotFound)
		return
	}

	h := w.Header()
	h.Set("Content-Type", it.ctype)
	h.Set("ETag", it.etag)
	h.Set("Cache-Control", "private, max-age=3600")
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("X-Content-Type-Options", "nosniff")

	if match := r.Header.Get("If-None-Match"); match == it.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	rd := bytes.NewReader(it.data)
	// ServeContent 会用 ReaderAt 分段写，不再整块拷贝
	http.ServeContent(w, r, it.name, time.Now(), rd)
	b.servedCount.Add(1)
	b.servedBytes.Add(int64(len(it.data)))
}

func (b *Bus) gc() {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for range t.C {
		if b.closed.Load() {
			return
		}
		b.gcOnce()
	}
}

// gcOnce 清理一次过期对象，单独拆出来方便测试。
func (b *Bus) gcOnce() {
	now := time.Now()
	b.mu.Lock()
	for k, it := range b.blobs {
		if now.After(it.exp) {
			it.release()
			delete(b.blobs, k)
		}
	}
	b.mu.Unlock()
}

// Close 释放全部共享映射并停掉监听。
func (b *Bus) Close() {
	b.closed.Store(true)
	if b.srv != nil {
		_ = b.srv.Close()
	}
	b.mu.Lock()
	for k, it := range b.blobs {
		it.release()
		delete(b.blobs, k)
	}
	b.mu.Unlock()
}

func randToken() string {
	var x [12]byte
	_, _ = rand.Read(x[:])
	return hex.EncodeToString(x[:])
}
