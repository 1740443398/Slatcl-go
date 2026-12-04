package assetbus

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// 总线要给前端一个能直接 <img src> 的地址，并且支持 ETag 与 Range。
func TestPublishAndFetch(t *testing.T) {
	b := New()
	defer b.Close()
	if !strings.HasPrefix(b.base, "http://127.0.0.1:") {
		t.Fatalf("base 不是回环地址：%q", b.base)
	}

	data := []byte("hello-blob-0123456789")
	url := b.Publish(data, "text/plain", "a.txt")
	if url == "" {
		t.Fatal("Publish 返回空地址")
	}

	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET 失败：%v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != string(data) {
		t.Fatalf("内容不一致：%q", body)
	}
	if resp.Header.Get("Content-Type") != "text/plain" {
		t.Fatalf("Content-Type = %q", resp.Header.Get("Content-Type"))
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatal("没有 ETag，重复加载会重复传")
	}

	// 带 If-None-Match 再取一次，应该拿到 304
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("If-None-Match", etag)
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("第二次 GET 失败：%v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotModified {
		t.Fatalf("期望 304，实际 %d", resp2.StatusCode)
	}

	// Range 请求要能只取中段（分段渲染大图时用得上）
	req3, _ := http.NewRequest("GET", url, nil)
	req3.Header.Set("Range", "bytes=6-10")
	resp3, err := http.DefaultClient.Do(req3)
	if err != nil {
		t.Fatalf("Range 请求失败：%v", err)
	}
	defer resp3.Body.Close()
	part, _ := io.ReadAll(resp3.Body)
	if resp3.StatusCode != http.StatusPartialContent || string(part) != string(data[6:11]) {
		t.Fatalf("Range 结果不对：%d %q", resp3.StatusCode, part)
	}

	// 统计里应该记到这次访问
	st := b.Stats()
	if st.Count == 0 || st.Bytes == 0 {
		t.Fatalf("统计没记上：%+v", st)
	}

	b.Drop(url)
	resp4, err := http.Get(url)
	if err != nil {
		t.Fatalf("Drop 之后请求失败：%v", err)
	}
	resp4.Body.Close()
	if resp4.StatusCode != http.StatusNotFound {
		t.Fatalf("Drop 之后还能取到，状态码 %d", resp4.StatusCode)
	}
}

// 过期对象要能被回收，避免长时间开着占用共享内存。
func TestGCEvictsIdle(t *testing.T) {
	b := New()
	defer b.Close()
	url := b.Publish([]byte("temp"), "text/plain", "t.txt")

	b.mu.Lock()
	for _, it := range b.blobs {
		it.exp = time.Now().Add(-time.Minute)
	}
	b.mu.Unlock()

	b.gcOnce()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("过期后请求失败：%v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("过期对象没被回收，状态码 %d", resp.StatusCode)
	}
}

// JSON 走总线时不该再被 base64 撑大。
func TestPublishJSON(t *testing.T) {
	b := New()
	defer b.Close()
	url, err := b.PublishJSON(map[string]any{"n": 1, "s": "中文"})
	if err != nil {
		t.Fatalf("PublishJSON 失败：%v", err)
	}
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET 失败：%v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "中文") {
		t.Fatalf("JSON 内容不对：%s", body)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("Content-Type = %q", ct)
	}
}
