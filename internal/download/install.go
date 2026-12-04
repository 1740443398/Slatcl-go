// Package download 负责版本清单、并发安装与 Modrinth 资源获取。
//
// 安装器的核心要求是「断点可续、并发可控、进度可观测」，因此所有文件都走
// fetch.Download（.part + SHA1 校验 + Range 续传），进度由 reporter 汇总节流。
package download

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"slatcl-go/internal/fetch"
	"slatcl-go/internal/minecraft"
)

// Entry 是版本清单里的一条。
type Entry struct {
	ID     string    `json:"id"`
	Type   string    `json:"type"`
	URL    string    `json:"url"`
	Time   time.Time `json:"releaseTime"`
	Sha1   string    `json:"sha1"`
	Stable bool      `json:"stable"`
}

// Manifest 是 Mojang 的版本清单（v2 带 sha1）。
type Manifest struct {
	Latest struct {
		Release  string `json:"release"`
		Snapshot string `json:"snapshot"`
	} `json:"latest"`
	Versions []Entry `json:"versions"`
}

const manifestURL = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"

// FetchManifest 拉取版本清单；mirror 为真时走国内镜像。
func FetchManifest(ctx context.Context, mirror bool) (*Manifest, error) {
	u := manifestURL
	if mirror {
		u = fetch.Mirror(u)
	}
	var m Manifest
	if err := fetch.GetJSON(ctx, u, &m); err != nil {
		// 镜像挂了就回官方源再试一次，用户不该被镜像可用性卡住
		if mirror {
			if err2 := fetch.GetJSON(ctx, manifestURL, &m); err2 == nil {
				return finishManifest(&m), nil
			}
		}
		return nil, err
	}
	return finishManifest(&m), nil
}

func finishManifest(m *Manifest) *Manifest {
	for i := range m.Versions {
		m.Versions[i].Stable = m.Versions[i].ID == m.Latest.Release
		if m.Versions[i].Time.IsZero() {
			m.Versions[i].Time = time.Now()
		}
	}
	return m
}

// Find 按 id 找一条清单记录。
func (m *Manifest) Find(id string) *Entry {
	for i := range m.Versions {
		if m.Versions[i].ID == id {
			return &m.Versions[i]
		}
	}
	return nil
}

// Released 返回按发布时间倒序的正式版列表。
func (m *Manifest) Released() []Entry {
	out := make([]Entry, 0, len(m.Versions))
	for _, v := range m.Versions {
		if v.Type == "release" {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out
}

// Progress 是安装进度快照，前端直接画进度条。
type Progress struct {
	TaskID     string `json:"taskId"`
	Stage      string `json:"stage"`
	Label      string `json:"label"`
	File       string `json:"file"`
	Done       int    `json:"done"`
	Total      int    `json:"total"`
	Bytes      int64  `json:"bytes"`
	TotalBytes int64  `json:"totalBytes"`
	Speed      int64  `json:"speed"`
	Error      string `json:"error"`
}

// Options 控制一次安装。
type Options struct {
	GameDir    string `json:"gameDir"`
	ID         string `json:"id"`
	Mirror     bool   `json:"mirror"`
	Threads    int    `json:"threads"`
	SkipAssets bool   `json:"skipAssets"`
	// VersionJSON 非空时直接从这段 JSON 安装加载器版本（Fabric/Forge/NeoForge），
	// 不再去 Mojang 清单里按 ID 查找——这类版本本就不在官方清单里。
	VersionJSON []byte `json:"-"`
	// MaxAssets 仅供自检使用，0 表示不限制。
	MaxAssets int `json:"maxAssets"`
}

// Install 把指定版本完整装到游戏目录，装完即可启动。
func Install(ctx context.Context, opt Options, report func(Progress)) error {
	if opt.GameDir == "" {
		return fmt.Errorf("没有指定游戏目录")
	}
	if opt.ID == "" {
		return fmt.Errorf("没有指定版本")
	}
	threads := opt.Threads
	if threads <= 0 {
		threads = 16
	}
	if threads > 64 {
		threads = 64
	}

	rp := &reporter{fn: report, taskID: opt.ID}
	rp.setStage("version", "获取版本信息")

	var raw []byte
	if len(opt.VersionJSON) > 0 {
		// 加载器版本：调用方已下好带 inheritsFrom 的版本 JSON
		raw = opt.VersionJSON
	} else {
		m, err := FetchManifest(ctx, opt.Mirror)
		if err != nil {
			rp.fail("获取版本清单失败：" + err.Error())
			return err
		}
		entry := m.Find(opt.ID)
		if entry == nil {
			rp.fail("版本清单里没有 " + opt.ID)
			return fmt.Errorf("版本 %s 不存在", opt.ID)
		}

		raw, err = fetchJSONBytes(ctx, entry.URL, opt.Mirror)
		if err != nil {
			rp.fail("下载版本 JSON 失败：" + err.Error())
			return err
		}
	}
	vdir := filepath.Join(opt.GameDir, "versions", opt.ID)
	if err := os.MkdirAll(vdir, 0o755); err != nil {
		return err
	}
	// 原样落盘，不做地址改写：启动器读的是结构，URL 只用于安装
	if err := os.WriteFile(filepath.Join(vdir, opt.ID+".json"), raw, 0o644); err != nil {
		return err
	}

	v, err := minecraft.Resolve(opt.GameDir, opt.ID)
	if err != nil {
		rp.fail("解析版本失败：" + err.Error())
		return err
	}

	// ---- 客户端 jar ----
	rp.setStage("client", "下载客户端")
	if v.Downloads.Client != nil && v.Downloads.Client.URL != "" {
		a := v.Downloads.Client
		dst := filepath.Join(vdir, opt.ID+".jar")
		rp.addTotalBytes(a.Size)
		if err := fetch.Download(ctx, pickURL(a.URL, opt.Mirror), dst, a.SHA1, rp.wrapFile(a.Path)); err != nil {
			rp.fail("客户端下载失败：" + err.Error())
			return err
		}
		rp.fileDone()
	}

	// ---- 依赖库 ----
	rp.setStage("libraries", "下载依赖库")
	libDir := filepath.Join(opt.GameDir, "libraries")
	type job struct {
		url, dst, sha1, name string
		size                 int64
	}
	var jobs []job
	seen := map[string]bool{}
	for _, l := range v.Libraries {
		if !minecraft.Allows(l.Rules, nil) {
			continue
		}
		add := func(a *minecraft.Artifact) {
			if a == nil || a.URL == "" || a.Path == "" || seen[a.Path] {
				return
			}
			seen[a.Path] = true
			jobs = append(jobs, job{
				url:  pickURL(a.URL, opt.Mirror),
				dst:  filepath.Join(libDir, filepath.FromSlash(a.Path)),
				sha1: a.SHA1, name: a.Path, size: a.Size,
			})
		}
		add(l.Downloads.Artifact)
		// natives 不在这里解压，先按原始 jar 备齐，启动时再展开
		for _, a := range l.Downloads.Classifiers {
			add(a)
		}
	}
	rp.total += len(jobs)
	for _, j := range jobs {
		rp.addTotalBytes(j.size)
	}
	if err := runPool(ctx, threads, len(jobs), func(i int) error {
		j := jobs[i]
		if err := fetch.Download(ctx, j.url, j.dst, j.sha1, rp.wrapFile(j.name)); err != nil {
			return fmt.Errorf("%s：%w", j.name, err)
		}
		rp.fileDone()
		return nil
	}); err != nil {
		rp.fail(err.Error())
		return err
	}

	// ---- 资源索引与对象 ----
	if !opt.SkipAssets {
		rp.setStage("assets", "下载资源文件")
		idxURL := v.AssetIndex.URL
		if idxURL == "" && v.AssetIndex.SHA1 != "" {
			idxURL = "https://piston-meta.mojang.com/v1/packages/" + v.AssetIndex.SHA1 + "/" + v.AssetIndex.ID + ".json"
		}
		if idxURL == "" {
			rp.log("这个版本没有资源索引，跳过")
		} else {
			idxRaw, err := fetchJSONBytes(ctx, idxURL, opt.Mirror)
			if err != nil {
				rp.fail("资源索引下载失败：" + err.Error())
				return err
			}
			idxDir := filepath.Join(opt.GameDir, "assets", "indexes")
			if err := os.MkdirAll(idxDir, 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(idxDir, v.AssetIndex.ID+".json"), idxRaw, 0o644); err != nil {
				return err
			}

			var idx struct {
				Objects map[string]struct {
					Hash string `json:"hash"`
					Size int64  `json:"size"`
				} `json:"objects"`
			}
			if err := json.Unmarshal(idxRaw, &idx); err != nil {
				rp.fail("资源索引解析失败：" + err.Error())
				return err
			}

			objDir := filepath.Join(opt.GameDir, "assets", "objects")
			uniq := map[string]int64{}
			for _, o := range idx.Objects {
				uniq[o.Hash] = o.Size
			}
			list := make([]string, 0, len(uniq))
			for h := range uniq {
				list = append(list, h)
			}
			sort.Strings(list)
			if opt.MaxAssets > 0 && len(list) > opt.MaxAssets {
				list = list[:opt.MaxAssets]
			}
			rp.total += len(list)
			for _, h := range list {
				rp.addTotalBytes(uniq[h])
			}
			if err := runPool(ctx, threads, len(list), func(i int) error {
				h := list[i]
				u := "https://resources.download.minecraft.net/" + h[:2] + "/" + h
				if opt.Mirror {
					u = fetch.Mirror(u)
				}
				dst := filepath.Join(objDir, h[:2], h)
				if err := fetch.Download(ctx, u, dst, h, rp.wrapFile(h)); err != nil {
					return fmt.Errorf("资源 %s：%w", h[:8], err)
				}
				rp.fileDone()
				return nil
			}); err != nil {
				rp.fail(err.Error())
				return err
			}
		}
	}

	// ---- 日志配置（1.7+ 的客户端靠它输出 log4j 配置） ----
	if f := v.Logging.Client.File; f != nil && f.URL != "" {
		dst := filepath.Join(opt.GameDir, "assets", "log_configs", filepath.Base(f.Path))
		rp.addTotalBytes(f.Size)
		_ = fetch.Download(ctx, pickURL(f.URL, opt.Mirror), dst, f.SHA1, rp.wrapFile("log4j"))
	}

	rp.setStage("done", "安装完成")
	rp.emit(true)
	return nil
}

func pickURL(u string, mirror bool) string {
	if mirror {
		return fetch.Mirror(u)
	}
	return u
}

func fetchJSONBytes(ctx context.Context, u string, mirror bool) ([]byte, error) {
	raw, err := fetch.Get(ctx, pickURL(u, mirror))
	if err != nil && mirror {
		return fetch.Get(ctx, u)
	}
	return raw, err
}

// runPool 跑一个固定大小的并发池，遇错立刻取消其余任务。
// 取任务用原子计数器，不加锁，避免几十个工作线程争一把锁。
func runPool(ctx context.Context, workers, total int, fn func(i int) error) error {
	if total == 0 {
		return nil
	}
	if workers > total {
		workers = total
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		next     atomic.Int64
		mu       sync.Mutex
		firstErr error
		wg       sync.WaitGroup
	)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1)) - 1
				if i >= total || ctx.Err() != nil {
					return
				}
				if err := fn(i); err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
						cancel()
					}
					mu.Unlock()
					return
				}
			}
		}()
	}
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	return firstErr
}

// reporter 汇总并发任务的进度，按 120ms 节流推送，避免刷爆 IPC。
type reporter struct {
	mu         sync.Mutex
	locked     bool
	taskID     string
	stage      string
	label      string
	file       string
	done       int
	total      int
	bytes      int64
	totalBytes int64
	fn         func(Progress)
	lastAt     time.Time
	lastBytes  int64
	speed      int64
}

func (r *reporter) lock()   { r.mu.Lock() }
func (r *reporter) unlock() { r.mu.Unlock() }

func (r *reporter) setStage(stage, label string) {
	r.lock()
	r.stage, r.label = stage, label
	r.unlock()
	r.emit(true)
}

func (r *reporter) addTotalBytes(n int64) {
	if n <= 0 {
		return
	}
	r.lock()
	r.totalBytes += n
	r.unlock()
}

func (r *reporter) fileDone() {
	r.lock()
	r.done++
	r.unlock()
	r.emit(false)
}

func (r *reporter) log(msg string) {
	r.lock()
	r.file = msg
	r.unlock()
	r.emit(true)
}

// wrapFile 返回单个文件的进度回调，把增量累加到总进度里。
func (r *reporter) wrapFile(name string) func(done, total int64) {
	var prev int64
	return func(done, total int64) {
		d := done - prev
		prev = done
		if d < 0 {
			d = 0
		}
		r.lock()
		r.bytes += d
		r.file = name
		r.unlock()
		r.emit(false)
	}
}

func (r *reporter) emit(force bool) {
	if r.fn == nil {
		return
	}
	r.lock()
	now := time.Now()
	if !force && now.Sub(r.lastAt) < 120*time.Millisecond {
		r.unlock()
		return
	}
	if dt := now.Sub(r.lastAt).Seconds(); dt > 0.2 {
		r.speed = int64(float64(r.bytes-r.lastBytes) / dt)
		r.lastBytes = r.bytes
		r.lastAt = now
	}
	p := Progress{
		TaskID: r.taskID, Stage: r.stage, Label: r.label, File: r.file,
		Done: r.done, Total: r.total, Bytes: r.bytes, TotalBytes: r.totalBytes, Speed: r.speed,
	}
	r.unlock()
	r.fn(p)
}

func (r *reporter) fail(msg string) {
	r.lock()
	r.stage = "error"
	r.label = msg
	p := Progress{
		TaskID: r.taskID, Stage: "error", Label: msg, File: r.file,
		Done: r.done, Total: r.total, Bytes: r.bytes, TotalBytes: r.totalBytes, Error: msg,
	}
	r.unlock()
	if r.fn != nil {
		r.fn(p)
	}
}

// Installed 检查一个版本是否已经装好（json + jar 都在）。
func Installed(gameDir, id string) bool {
	base := filepath.Join(gameDir, "versions", id, id)
	if _, err := os.Stat(base + ".json"); err != nil {
		return false
	}
	if _, err := os.Stat(base + ".jar"); err == nil {
		return true
	}
	// 继承版本允许客户端 jar 挂在父目录，交给 Resolve 判断
	_, err := minecraft.Resolve(gameDir, id)
	return err == nil && strings.TrimSpace(id) != ""
}
