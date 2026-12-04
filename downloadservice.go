// 下载 Tab 的服务入口：版本清单、异步安装、Modrinth 检索与资源安装。
// 进度用事件推送，前端只收增量；安装任务可取消。
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"slatcl-go/internal/assetbus"
	"slatcl-go/internal/download"
	"slatcl-go/internal/fetch"
	"slatcl-go/internal/minecraft"
	"slatcl-go/internal/resource"
	"slatcl-go/internal/settings"
)

// DownloadService 承载下载相关的全部操作。
type DownloadService struct {
	app   *application.App
	bus   *assetbus.Bus
	store *settings.Store

	mu    sync.Mutex
	tasks map[string]context.CancelFunc
	seq   int
}

// VersionsResult 是版本列表 + 已安装标记。
type VersionsResult struct {
	Items     []download.Entry `json:"items"`
	Installed []string         `json:"installed"`
	Latest    string           `json:"latest"`
	Mirror    bool             `json:"mirror"`
}

// Manifest 返回正式版清单（默认只给正式版，快照另开开关）。
func (s *DownloadService) Manifest(mirror bool, snapshots bool) (*VersionsResult, error) {
	ctx := context.Background()
	m, err := download.FetchManifest(ctx, mirror)
	if err != nil {
		return nil, err
	}
	list := m.Released()
	if snapshots {
		for _, v := range m.Versions {
			if v.Type != "release" {
				list = append(list, v)
			}
		}
	}
	dir := s.gameDir()
	inst := []string{}
	if dir != "" {
		for _, meta := range minecraft.ScanVersions(dir) {
			inst = append(inst, meta.ID)
		}
	}
	sort.Strings(inst)
	return &VersionsResult{Items: list, Installed: inst, Latest: m.Latest.Release, Mirror: mirror}, nil
}

// ManifestAll 返回全部版本（含快照与旧版），供资源中心分组折叠展示。
func (s *DownloadService) ManifestAll(mirror bool) (*VersionsResult, error) {
	ctx := context.Background()
	m, err := download.FetchManifest(ctx, mirror)
	if err != nil {
		return nil, err
	}
	list := append([]download.Entry{}, m.Versions...)
	dir := s.gameDir()
	inst := []string{}
	if dir != "" {
		for _, meta := range minecraft.ScanVersions(dir) {
			inst = append(inst, meta.ID)
		}
	}
	sort.Strings(inst)
	return &VersionsResult{Items: list, Installed: inst, Latest: m.Latest.Release, Mirror: mirror}, nil
}

// InstallTarget 是一个可选的安装目标：已装好的版本，或隔离实例。
type InstallTarget struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Path  string `json:"path"`
	Kind  string `json:"kind"` // version / instance / root
}

// Targets 列出能装东西的目标。装模组时 PCL 的做法是装进
// versions/<版本号>/mods，不同版本互不干扰。
func (s *DownloadService) Targets() []InstallTarget {
	dir := s.gameDir()
	out := []InstallTarget{}
	if dir == "" {
		return out
	}
	for _, meta := range minecraft.ScanVersions(dir) {
		out = append(out, InstallTarget{
			ID:    meta.ID,
			Label: meta.ID,
			Path:  filepath.Join(dir, "versions", meta.ID),
			Kind:  "version",
		})
	}
	for _, inst := range resource.Instances(dir) {
		out = append(out, InstallTarget{
			ID:    inst.Name,
			Label: inst.Name + "（实例）",
			Path:  inst.Path,
			Kind:  "instance",
		})
	}
	return out
}

// Install 启动一次异步安装，立刻返回任务 id。
func (s *DownloadService) Install(opt download.Options) (string, error) {
	if opt.GameDir == "" {
		opt.GameDir = s.gameDir()
	}
	if opt.GameDir == "" {
		return "", fmt.Errorf("还没有设置游戏目录")
	}
	if opt.Threads == 0 {
		opt.Threads = 16
	}

	s.mu.Lock()
	s.seq++
	taskID := fmt.Sprintf("v-%d", s.seq)
	ctx, cancel := context.WithCancel(context.Background())
	if s.tasks == nil {
		s.tasks = map[string]context.CancelFunc{}
	}
	s.tasks[taskID] = cancel
	s.mu.Unlock()

	go func() {
		defer func() {
			s.mu.Lock()
			delete(s.tasks, taskID)
			s.mu.Unlock()
			cancel()
		}()
		err := download.Install(ctx, opt, func(p download.Progress) {
			p.TaskID = taskID
			s.app.Event.Emit("dl:progress", p)
		})
		payload := map[string]any{"taskId": taskID, "id": opt.ID, "ok": err == nil}
		if err != nil {
			payload["error"] = err.Error()
		}
		s.app.Event.Emit("dl:done", payload)
	}()
	return taskID, nil
}

// Cancel 取消安装任务。
func (s *DownloadService) Cancel(taskID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.tasks[taskID]; ok {
		c()
		delete(s.tasks, taskID)
		return true
	}
	return false
}

// Search 检索 Modrinth + CurseForge 两个源，合并去重。
// 用户在设置里填了 CurseForge Key 才会启用 CurseForge 源。
func (s *DownloadService) Search(query, ptype, loader, gameVer string, limit, offset int) (*download.SearchResult, error) {
	cfKey := ""
	if s.store != nil {
		cfKey = s.store.Get("CurseForgeKey")
	}
	return download.SearchBoth(context.Background(), cfKey, query, ptype, loader, gameVer, limit, offset)
}

// CurseForgeEnabled 告诉前端当前是否可用 CurseForge 源。
//
// 内置了 PCL2 的公共代理 Key，所以没填自己的 Key 时这个源照样能用；
// 填了自己的 Key 则优先用自己的。
func (s *DownloadService) CurseForgeEnabled() bool {
	return download.CurseForgeKeyOf(s.userCurseForgeKey()) != ""
}

// ResourceCounts 取各社区资源类型的条目总数，供侧栏显示真实规模。
func (s *DownloadService) ResourceCounts() download.ResourceCounts {
	return download.Counts(context.Background(), s.userCurseForgeKey())
}

// userCurseForgeKey 读用户自己填的 CurseForge Key（可能为空）。
func (s *DownloadService) userCurseForgeKey() string {
	if s.store == nil {
		return ""
	}
	return strings.TrimSpace(s.store.Get("CurseForgeKey"))
}

// Project 取项目详情。
func (s *DownloadService) Project(id string) (*download.Project, error) {
	return download.ProjectDetail(context.Background(), id)
}

// ProjectVersions 取项目版本列表。
func (s *DownloadService) ProjectVersions(id, loader, gameVer string) ([]download.Version, error) {
	return download.Versions(context.Background(), id, loader, gameVer)
}

// InstallProject 安装资源（模组/资源包/光影），返回落盘文件。
func (s *DownloadService) InstallProject(opt download.InstallOptions) ([]download.InstalledFile, error) {
	if opt.GameDir == "" {
		opt.GameDir = s.gameDir()
	}
	if opt.GameDir == "" {
		return nil, fmt.Errorf("还没有设置游戏目录")
	}
	// 选了版本就装进该版本目录，mods 不跟别的版本混在一起
	if opt.TargetVersion != "" {
		opt.GameDir = filepath.Join(opt.GameDir, "versions", opt.TargetVersion)
	}
	return download.InstallProject(context.Background(), opt, func(name string) {
		s.app.Event.Emit("dl:progress", download.Progress{
			Stage: "project", Label: "正在下载", File: name, Total: 1,
		})
	})
}

// InstallMrpack 把 .mrpack 装进游戏目录。
func (s *DownloadService) InstallMrpack(gameDir, packPath, targetVersion string) (*download.MrpackSummary, error) {
	if gameDir == "" {
		gameDir = s.gameDir()
	}
	if gameDir == "" {
		return nil, fmt.Errorf("还没有设置游戏目录")
	}
	if targetVersion != "" {
		gameDir = filepath.Join(gameDir, "versions", targetVersion)
	}
	if packPath == "" {
		return nil, fmt.Errorf("没有选择整合包文件")
	}
	return download.InstallMrpack(context.Background(), gameDir, packPath, func(name string) {
		s.app.Event.Emit("dl:progress", download.Progress{
			Stage: "modpack", Label: "正在解包并下载", File: name, Total: 1,
		})
	})
}

// InstallModpack 从 Modrinth 直接装整合包：下 .mrpack 到临时文件再解包。
func (s *DownloadService) InstallModpack(projectID, loader, gameVer, targetVersion string) (*download.MrpackSummary, error) {
	dir := s.gameDir()
	if dir == "" {
		return nil, fmt.Errorf("还没有设置游戏目录")
	}
	if targetVersion != "" {
		dir = filepath.Join(dir, "versions", targetVersion)
	}
	ctx := context.Background()
	versions, err := download.Versions(ctx, projectID, loader, gameVer)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		versions, err = download.Versions(ctx, projectID, "", "")
		if err != nil {
			return nil, err
		}
	}
	if len(versions) == 0 {
		return nil, fmt.Errorf("这个整合包没有可下载版本")
	}
	f := download.PrimaryFile(versions[0])
	if f == nil {
		return nil, fmt.Errorf("版本里没有文件")
	}
	tmp := filepath.Join(os.TempDir(), f.Filename)
	defer os.Remove(tmp)
	s.app.Event.Emit("dl:progress", download.Progress{
		Stage: "modpack", Label: "下载整合包", File: f.Filename, Total: 1,
	})
	if err := fetch.Download(ctx, f.URL, tmp, f.Hashes["sha1"], func(done, total int64) {
		s.app.Event.Emit("dl:progress", download.Progress{
			Stage: "modpack", Label: "下载整合包", File: f.Filename,
			Bytes: done, TotalBytes: total, Total: 1,
		})
	}); err != nil {
		return nil, err
	}
	return download.InstallMrpack(ctx, dir, tmp, func(name string) {
		s.app.Event.Emit("dl:progress", download.Progress{
			Stage: "modpack", Label: "解包并补全文件", File: name, Total: 1,
		})
	})
}

// PickPack 选一个整合包文件。
func (s *DownloadService) PickPack() (string, error) {
	path, err := s.app.Dialog.OpenFile().
		SetTitle("选择整合包").
		AddFilter("整合包", "*.mrpack;*.zip").
		PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	return path, nil
}

// LoaderGameVersions 给加载器安装向导的版本下拉用：所有可装加载器的游戏版本。
func (s *DownloadService) LoaderGameVersions() ([]string, error) {
	return download.GameVersions(context.Background())
}

// LoaderVersions 查询某游戏版本下某加载器的可选版本。
func (s *DownloadService) LoaderVersions(kind, gameVer string) (*download.LoaderVersionsResult, error) {
	return download.LoaderVersions(context.Background(), download.LoaderKind(kind), gameVer)
}

// InstallLoader 安装加载器。Fabric/Forge/NeoForge 直接落盘带 inheritsFrom 的版本 JSON
// 后复用完整安装流程；OptiFine/LiteLoader 下载安装器 jar 到游戏目录，交由用户按原版流程运行。
// 返回任务 id，进度与 dl:progress / dl:done 事件共用。
func (s *DownloadService) InstallLoader(kind, gameVer, version string) (string, error) {
	gameDir := s.gameDir()
	if gameDir == "" {
		return "", fmt.Errorf("还没有设置游戏目录")
	}

	ctx := context.Background()
	k := download.LoaderKind(kind)
	plan, err := download.MakePlan(ctx, k, gameVer, version)
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	s.seq++
	taskID := fmt.Sprintf("v-%d", s.seq)
	cctx, cancel := context.WithCancel(context.Background())
	if s.tasks == nil {
		s.tasks = map[string]context.CancelFunc{}
	}
	s.tasks[taskID] = cancel
	s.mu.Unlock()

	go func() {
		defer func() {
			s.mu.Lock()
			delete(s.tasks, taskID)
			s.mu.Unlock()
			cancel()
		}()
		emit := func(p download.Progress) {
			p.TaskID = taskID
			s.app.Event.Emit("dl:progress", p)
		}
		done := func(ok bool, err error) {
			payload := map[string]any{"taskId": taskID, "id": plan.VersionID, "ok": ok}
			if err != nil {
				payload["error"] = err.Error()
			}
			s.app.Event.Emit("dl:done", payload)
		}

		var raw []byte
		switch {
		case plan.VersionURL != "":
			// Fabric profile/json：自带 inheritsFrom，直接落盘复用安装流程
			raw, err = fetch.Get(cctx, plan.VersionURL)
			if err != nil {
				done(false, fmt.Errorf("下载版本 JSON 失败：%w", err))
				return
			}
		case plan.JarURL != "" && (k == download.LoaderForge || k == download.LoaderNeoForge):
			// Forge/NeoForge installer：提取 version.json 落盘，同样复用安装流程
			emit(download.Progress{Stage: "version", Label: "下载安装器"})
			var jar []byte
			jar, err = download.HTTPGetBytes(cctx, plan.JarURL)
			if err == nil {
				raw, err = download.ReadInstallerVersionJSONBytes(jar)
			}
			if err != nil {
				done(false, fmt.Errorf("解析安装器失败：%w", err))
				return
			}
		case plan.JarURL != "":
			// OptiFine/LiteLoader：把安装器 jar 下到本地，在版本目录旁给出提示
			emit(download.Progress{Stage: "version", Label: "下载安装器"})
			jar, e := download.HTTPGetBytes(cctx, plan.JarURL)
			if e != nil {
				done(false, e)
				return
			}
			vdir := filepath.Join(gameDir, "versions", plan.VersionID)
			if e = os.MkdirAll(vdir, 0o755); e == nil {
				e = os.WriteFile(filepath.Join(vdir, plan.JarName), jar, 0o644)
			}
			if e != nil {
				done(false, e)
				return
			}
			s.app.Event.Emit("dl:done", map[string]any{
				"taskId": taskID, "id": plan.VersionID, "ok": true, "note": plan.Note,
			})
			return
		default:
			done(false, fmt.Errorf("该加载器暂不支持自动安装"))
			return
		}

		err = download.Install(cctx, download.Options{
			GameDir: gameDir, ID: plan.VersionID, Mirror: true, Threads: 16,
			VersionJSON: raw,
		}, emit)
		done(err == nil, err)
	}()
	return taskID, nil
}

// AssetStats 暴露共享内存总线的统计，设置页用来证明大数据没走 IPC。
func (s *DownloadService) AssetStats() assetbus.Stats {
	if s.bus == nil {
		return assetbus.Stats{}
	}
	return s.bus.Stats()
}

func (s *DownloadService) gameDir() string {
	if s.store != nil {
		if v := s.store.Get("LastGameDir"); strings.TrimSpace(v) != "" {
			if st, err := os.Stat(v); err == nil && st.IsDir() {
				return filepath.Clean(v)
			}
		}
	}
	dirs := minecraft.Discover()
	if len(dirs) > 0 {
		return dirs[0].Path
	}
	return ""
}
