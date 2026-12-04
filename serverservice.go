// 开服与插件服务：建服、控制台、properties、插件增删。
package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"slatcl-go/internal/download"
	"slatcl-go/internal/fetch"
	"slatcl-go/internal/minecraft"
	"slatcl-go/internal/server"
	"slatcl-go/internal/settings"
)

// ServerService 管理本机服务端。
type ServerService struct {
	app   *application.App
	store *settings.Store

	mu     sync.Mutex
	runner *server.Runner
	logs   []string
	dir    string
}

// Root 返回服务端根目录（游戏目录下的 servers）。
func (s *ServerService) Root() string {
	return filepath.Join(s.gameDir(), "servers")
}

// List 列出已有服务端。
func (s *ServerService) List() []server.Info {
	return server.List(s.Root())
}

// PaperVersions 列出 Paper 可用版本。
func (s *ServerService) PaperVersions() ([]string, error) {
	return server.PaperVersions(context.Background())
}

// Cores 列出 FastMirror 上的全部服务端核心，按类别与推荐排序。
//
// 对应 net 版「下载核心」第 1 步：先按类别（插件服/模组服/原版/基岩版/代理端）
// 列出可选核心，未支持的类别灰显。
func (s *ServerService) Cores() ([]server.CoreOption, error) {
	return server.FetchCores(context.Background())
}

// CoreBuilds 列出某核心在某游戏版本下的可下载构建。
//
// 对应 net 版「下载核心」第 3 步：选一个游戏版本。
func (s *ServerService) CoreBuilds(core, mcVersion string) ([]server.CoreFile, error) {
	return server.FetchBuilds(context.Background(), core, mcVersion)
}

// CreateFromCore 按核心与构建创建一个服务端实例。
//
// 对应 net 版「确认信息并创建」：下载核心 jar、写好 eula 与基础配置。
// 下载过程通过 srv:progress 事件汇报进度。
func (s *ServerService) CreateFromCore(name, core, mcVersion, build string) (*server.Info, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("服务端名称不能为空")
	}
	dir := filepath.Join(s.Root(), name)
	if _, err := os.Stat(dir); err == nil {
		return nil, fmt.Errorf("同名服务端已存在")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}

	builds, err := server.FetchBuilds(context.Background(), core, mcVersion)
	if err != nil {
		return nil, err
	}
	var picked *server.CoreFile
	for i := range builds {
		if builds[i].Build == build {
			picked = &builds[i]
			break
		}
	}
	if picked == nil {
		// 没指定构建时取最新的一个
		if len(builds) > 0 {
			picked = &builds[0]
		} else {
			return nil, fmt.Errorf("该核心没有可用的构建")
		}
	}

	prog := func(done, total int64) {
		s.app.Event.Emit("srv:progress", map[string]any{"done": done, "total": total})
	}
	jar, err := server.DownloadCore(context.Background(), *picked, dir, picked.Sha1, prog)
	if err != nil {
		return nil, err
	}

	// 写好 eula 与 server.properties，让用户少改一步
	_ = os.WriteFile(filepath.Join(dir, "eula.txt"), []byte("eula=true\n"), 0o644)
	port := findFreePort(25565)
	if err := server.WriteDefaultProps(dir, port, "SLATCL 服务端", true); err != nil {
		return nil, err
	}
	if err := server.WriteStartScript(dir, jar, picked.CoreName, mcVersion); err != nil {
		return nil, err
	}

	info := server.Info{
		Name:       name,
		Path:       dir,
		Type:       picked.CoreName,
		Version:    mcVersion,
		Jar:        jar,
		Port:       port,
		OnlineMode: true,
		MaxPlayers: 20,
		HasEULA:    true,
		Modified:   time.Now(),
	}
	return &info, nil
}

// Create 新建一个服务端。
func (s *ServerService) Create(name, kind, mcVersion string) (*server.Info, error) {
	name = strings.TrimSpace(name)
	if name == "" || mcVersion == "" {
		return nil, fmt.Errorf("服务端名称与版本都要填")
	}
	dir := filepath.Join(s.Root(), name)
	if _, err := os.Stat(dir); err == nil {
		return nil, fmt.Errorf("同名服务端已存在")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}

	prog := func(done, total int64) {
		s.app.Event.Emit("srv:progress", map[string]any{"done": done, "total": total})
	}

	var jar string
	var err error
	if kind == "vanilla" {
		jar, err = server.CreateVanilla(context.Background(), dir, mcVersion, prog)
	} else {
		jar, err = server.CreatePaper(context.Background(), dir, mcVersion, prog)
	}
	if err != nil {
		return nil, err
	}
	if err := server.AcceptEULA(dir); err != nil {
		return nil, err
	}
	port := findFreePort(25565)
	if err := server.WriteDefaultProps(dir, port, name+" —— 由 SLATCL 开服", false); err != nil {
		return nil, err
	}
	_ = os.MkdirAll(filepath.Join(dir, "plugins"), 0o755)

	info, err := server.Detect(dir)
	if err != nil {
		// 文件都在但 properties 还没刷新，直接给个结果
		info = &server.Info{Path: dir, Jar: jar, Port: port, MaxPlayers: 20, MemoryMB: 4096}
	}
	info.Name = name
	return info, nil
}

// Start 启动服务端。
func (s *ServerService) Start(name string, memoryMB int) error {
	s.mu.Lock()
	if s.runner != nil && s.runner.Running() {
		s.mu.Unlock()
		return fmt.Errorf("已经有服务端在运行，请先关闭")
	}
	dir := filepath.Join(s.Root(), name)
	info, err := server.Detect(dir)
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("找不到服务端：%s", name)
	}
	if info.Jar == "" {
		s.mu.Unlock()
		return fmt.Errorf("目录里没有服务端 jar")
	}

	java := minecraft.PickJava(minecraft.FindJavas(), 17)
	if java == nil {
		s.mu.Unlock()
		return fmt.Errorf("没有找到可用的 Java 17+")
	}
	if memoryMB <= 0 {
		memoryMB = 4096
	}
	r := &server.Runner{}
	s.runner = r
	s.logs = s.logs[:0]
	s.dir = dir
	s.mu.Unlock()

	s.appendLog(fmt.Sprintf("[SLATCL] 启动 %s，Java %d，内存 %d MB", name, java.Major, memoryMB))
	err = r.Start(dir, info.Jar, java.Path, memoryMB,
		func(line string) {
			s.appendLog(line)
			s.app.Event.Emit("srv:log", map[string]any{"line": line})
		},
		func(code int) {
			s.appendLog(fmt.Sprintf("[SLATCL] 服务端已退出，退出码 %d", code))
			s.app.Event.Emit("srv:state", map[string]any{"running": false, "code": code})
		},
	)
	if err != nil {
		s.appendLog("[SLATCL] 启动失败：" + err.Error())
		return err
	}
	s.app.Event.Emit("srv:state", map[string]any{"running": true, "code": 0})
	return nil
}

// Stop 停服。
func (s *ServerService) Stop() bool {
	s.mu.Lock()
	r := s.runner
	s.mu.Unlock()
	if r == nil {
		return false
	}
	return r.Stop()
}

// Send 往控制台发命令。
func (s *ServerService) Send(cmd string) error {
	s.mu.Lock()
	r := s.runner
	s.mu.Unlock()
	if r == nil {
		return fmt.Errorf("服务端没有在运行")
	}
	s.appendLog("> " + cmd)
	return r.Send(cmd)
}

// Running 是否在跑。
func (s *ServerService) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runner != nil && s.runner.Running()
}

// Logs 返回已缓存日志。
func (s *ServerService) Logs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.logs))
	copy(out, s.logs)
	return out
}

func (s *ServerService) appendLog(line string) {
	s.mu.Lock()
	s.logs = append(s.logs, line)
	if len(s.logs) > 800 {
		s.logs = s.logs[len(s.logs)-800:]
	}
	s.mu.Unlock()
}

// Props 读服务端配置。
func (s *ServerService) Props(name string) (map[string]string, error) {
	return server.ReadProperties(filepath.Join(s.Root(), name))
}

// SaveProps 写服务端配置（只覆盖传入的键）。
func (s *ServerService) SaveProps(name string, kv map[string]string) error {
	return server.WriteProperties(filepath.Join(s.Root(), name), kv)
}

// Plugins 列出插件。
func (s *ServerService) Plugins(name string) []server.Plugin {
	return server.Plugins(filepath.Join(s.Root(), name))
}

// TogglePlugin 启停插件。
func (s *ServerService) TogglePlugin(path string) (bool, error) {
	return server.TogglePlugin(path)
}

// DeletePlugin 删除插件。
func (s *ServerService) DeletePlugin(path string) error {
	return os.Remove(path)
}

// AcceptEULA 接受 EULA。
func (s *ServerService) AcceptEULA(name string) error {
	return server.AcceptEULA(filepath.Join(s.Root(), name))
}

// OpenFolder 打开服务端目录。
func (s *ServerService) OpenFolder(name string) {
	dir := filepath.Join(s.Root(), name)
	cmd := exec.Command("explorer", dir)
	cmd.SysProcAttr = hiddenSysProc()
	_ = cmd.Start()
}

// InstallPlugin 从 Modrinth 装插件（Paper 插件在 Modrinth 上归为 plugin 类型）。
func (s *ServerService) InstallPlugin(name, projectID, gameVer string) ([]string, error) {
	dir := filepath.Join(s.Root(), name, "plugins")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	versions, err := download.Versions(context.Background(), projectID, "paper", gameVer)
	if err != nil || len(versions) == 0 {
		versions, err = download.Versions(context.Background(), projectID, "bukkit", gameVer)
	}
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		versions, err = download.Versions(context.Background(), projectID, "", "")
		if err != nil {
			return nil, err
		}
	}
	if len(versions) == 0 {
		return nil, fmt.Errorf("这个项目没有可下载的版本")
	}
	v := versions[0]
	var done []string
	for _, f := range v.Files {
		if !f.Primary && len(v.Files) > 1 {
			continue
		}
		dst := filepath.Join(dir, f.Filename)
		if err := fetch.Download(context.Background(), f.URL, dst, f.Hashes["sha1"], nil); err != nil {
			return done, err
		}
		done = append(done, f.Filename)
	}
	return done, nil
}

// SortedPlugins 按名字排序（界面直接渲染）。
func (s *ServerService) SortedPlugins(name string) []server.Plugin {
	list := s.Plugins(name)
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}

// ports 里找一个空闲端口，避免和已有服务端撞车。
func findFreePort(start int) int {
	for p := start; p < start+200; p++ {
		ln, err := net.Listen("tcp", ":"+strconv.Itoa(p))
		if err == nil {
			ln.Close()
			return p
		}
	}
	return start
}

func (s *ServerService) gameDir() string {
	if s.store != nil {
		if v := s.store.Get("LastGameDir"); strings.TrimSpace(v) != "" {
			if st, err := os.Stat(v); err == nil && st.IsDir() {
				return v
			}
		}
	}
	dirs := minecraft.Discover()
	if len(dirs) > 0 {
		return dirs[0].Path
	}
	return "."
}
