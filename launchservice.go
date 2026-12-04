// 启动页服务：探测游戏目录与 Java，扫描版本，拼命令并拉起进程。
// 真正的逻辑在 internal/minecraft 里，这里只做事件推送与状态缓存。
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"slatcl-go/internal/minecraft"
	"slatcl-go/internal/security"
	"slatcl-go/internal/settings"
)

const maxLogLines = 1200

// LaunchService 是启动 Tab 的服务入口。
type LaunchService struct {
	app   *application.App
	store *settings.Store

	mu     sync.Mutex
	runner *minecraft.Runner
	logs   []string
	last   *minecraft.Prepared
}

// StartResult 是启动请求的返回。
type StartResult struct {
	OK       bool                `json:"ok"`
	Error    string              `json:"error,omitempty"`
	Prepared *minecraft.Prepared `json:"prepared,omitempty"`
}

// PreviewResult 是命令预览的返回。
type PreviewResult struct {
	OK       bool                `json:"ok"`
	Error    string              `json:"error,omitempty"`
	Prepared *minecraft.Prepared `json:"prepared,omitempty"`
}

// Dirs 返回本机探测到的游戏目录。
func (s *LaunchService) Dirs() []minecraft.GameDir {
	return minecraft.Discover()
}

// PickDir 让用户手动选一个 .minecraft 目录。
func (s *LaunchService) PickDir() PickEntry {
	dlg := s.app.Dialog.OpenFile()
	dlg.SetOptions(&application.OpenFileDialogOptions{
		Title:                "选择 .minecraft 目录",
		CanChooseDirectories: true,
		CanChooseFiles:       false,
	})
	dir, err := dlg.PromptForSingleSelection()
	if err != nil || dir == "" {
		return PickEntry{OK: false, Error: "已取消"}
	}
	return PickEntry{OK: true, Name: filepath.Base(dir), Path: dir}
}

// Versions 扫描指定目录下的版本。
func (s *LaunchService) Versions(gameDir string) []minecraft.Meta {
	if gameDir == "" {
		return nil
	}
	return minecraft.ScanVersions(gameDir)
}

// Javas 列出本机 Java。
func (s *LaunchService) Javas() []minecraft.Java {
	return minecraft.FindJavas()
}

// PickJava 手动选一个 java.exe。
func (s *LaunchService) PickJava() PickEntry {
	dlg := s.app.Dialog.OpenFile()
	dlg.SetOptions(&application.OpenFileDialogOptions{Title: "选择 java.exe 或 javaw.exe"})
	path, err := dlg.AddFilter("Java 可执行文件", "*.exe").PromptForSingleSelection()
	if err != nil || path == "" {
		return PickEntry{OK: false, Error: "已取消"}
	}
	return PickEntry{OK: true, Name: filepath.Base(path), Path: path}
}

// Preview 只拼命令不启动，界面用来显示「将要执行什么」。
func (s *LaunchService) Preview(opts minecraft.LaunchOptions) PreviewResult {
	p, err := minecraft.Prepare(opts)
	if err != nil {
		return PreviewResult{OK: false, Error: err.Error()}
	}
	return PreviewResult{OK: true, Prepared: p}
}

// Start 启动游戏。日志通过 launch:log 事件推送，退出通过 launch:state。
func (s *LaunchService) Start(opts minecraft.LaunchOptions) StartResult {
	s.mu.Lock()
	if s.runner == nil {
		s.runner = &minecraft.Runner{}
	}
	if s.runner.Running() {
		s.mu.Unlock()
		return StartResult{OK: false, Error: "游戏已经在运行了"}
	}
	s.logs = s.logs[:0]
	s.mu.Unlock()

	p, err := minecraft.Prepare(opts)
	if err != nil {
		return StartResult{OK: false, Error: err.Error()}
	}

	// 记录这次的选择，下次进页面直接回填
	_ = s.store.Set("LastGameDir", opts.GameDir)
	_ = s.store.Set("LastVersion", opts.VersionID)
	_ = s.store.Set("LastPlayer", opts.PlayerName)

	s.appendLog(fmt.Sprintf("[SLATCL] 启动 %s，Java %s", opts.VersionID, opts.JavaPath))
	s.appendLog(fmt.Sprintf("[SLATCL] 类路径 %d 项，内存 %d MB", p.ClasspathCount, opts.MemoryMB))

	// Minecraft2Shell 高危漏洞：受影响版本启动前给出明确警告。
	// 只在日志里提示，不强行阻止启动——用户可能只在单机或可信服玩。
	if risk := security.CheckVersion(opts.VersionID); risk.Affected {
		s.appendLog("[安全警告] Minecraft2Shell 高危漏洞：" + risk.Reason)
		s.appendLog("[安全警告] " + risk.Advice)
	}
	for _, w := range p.Warnings {
		s.appendLog("[SLATCL] 注意：" + w)
	}
	if len(p.Missing) > 0 {
		s.appendLog(fmt.Sprintf("[SLATCL] 缺 %d 个库文件，游戏可能启动失败；建议用启动器补全资源", len(p.Missing)))
	}

	err = s.runner.Start(p,
		func(line string) {
			s.appendLog(line)
			s.app.Event.Emit("launch:log", map[string]any{"line": line})
		},
		func(code int) {
			s.appendLog(fmt.Sprintf("[SLATCL] 游戏已退出，退出码 %d", code))
			s.app.Event.Emit("launch:state", map[string]any{"running": false, "code": code})
		},
	)
	if err != nil {
		s.appendLog("[SLATCL] 启动失败：" + err.Error())
		return StartResult{OK: false, Error: err.Error(), Prepared: p}
	}

	s.mu.Lock()
	s.last = p
	s.mu.Unlock()
	s.app.Event.Emit("launch:state", map[string]any{"running": true, "code": 0})
	return StartResult{OK: true, Prepared: p}
}

// Stop 结束游戏进程。
func (s *LaunchService) Stop() bool {
	s.mu.Lock()
	r := s.runner
	s.mu.Unlock()
	if r == nil {
		return false
	}
	return r.Stop()
}

// Running 报告游戏是否在运行。
func (s *LaunchService) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runner != nil && s.runner.Running()
}

// Logs 返回当前缓存的日志，界面重新挂载时用来补齐。
func (s *LaunchService) Logs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.logs))
	copy(out, s.logs)
	return out
}

// ClearLogs 清空日志缓冲。
func (s *LaunchService) ClearLogs() {
	s.mu.Lock()
	s.logs = s.logs[:0]
	s.mu.Unlock()
}

func (s *LaunchService) appendLog(line string) {
	s.mu.Lock()
	s.logs = append(s.logs, line)
	if len(s.logs) > maxLogLines {
		s.logs = s.logs[len(s.logs)-maxLogLines:]
	}
	s.mu.Unlock()
}

// Settings 返回上次用过的目录/版本/昵称与内存档位，供界面回填。
type LaunchSettings struct {
	GameDir  string `json:"gameDir"`
	Version  string `json:"version"`
	Player   string `json:"player"`
	MemoryMB int    `json:"memoryMb"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

// Settings 读回上次的启动设置。
func (s *LaunchService) Settings() LaunchSettings {
	mem := atoiOr(s.store.Get("LastMemory"), 4096)
	return LaunchSettings{
		GameDir:  s.store.Get("LastGameDir"),
		Version:  s.store.Get("LastVersion"),
		Player:   s.store.Get("LastPlayer"),
		MemoryMB: mem,
		Width:    atoiOr(s.store.Get("LastWidth"), 854),
		Height:   atoiOr(s.store.Get("LastHeight"), 480),
	}
}

// SaveSettings 记住启动设置。
func (s *LaunchService) SaveSettings(v LaunchSettings) {
	_ = s.store.Set("LastGameDir", v.GameDir)
	_ = s.store.Set("LastVersion", v.Version)
	_ = s.store.Set("LastPlayer", v.Player)
	_ = s.store.Set("LastMemory", fmt.Sprint(v.MemoryMB))
	_ = s.store.Set("LastWidth", fmt.Sprint(v.Width))
	_ = s.store.Set("LastHeight", fmt.Sprint(v.Height))
}

// OpenURL 用系统默认浏览器打开链接，缺版本时给用户一条出路。
func (s *LaunchService) OpenURL(url string) error {
	if url == "" {
		return nil
	}
	return s.app.Browser.OpenURL(url)
}

// OpenGameDir 在资源管理器里打开游戏目录。
func (s *LaunchService) OpenGameDir(dir string) {
	if dir == "" {
		return
	}
	if _, err := os.Stat(dir); err != nil {
		return
	}
	cmd := exec.Command("explorer", dir)
	cmd.SysProcAttr = hiddenSysProc()
	_ = cmd.Start()
}

func atoiOr(s string, fallback int) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return fallback
		}
		n = n*10 + int(c-'0')
	}
	if n == 0 {
		return fallback
	}
	return n
}
