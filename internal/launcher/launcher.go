// Package launcher 扫描本机常见的 Minecraft 启动器，并提供启停能力。
//
// 扫描范围刻意保守：桌面、下载、程序目录、AppData 与卸载注册表，
// 每个目录都有深度与子目录数量上限，不会因为用户桌面堆了几万个文件夹就卡住。
package launcher

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows/registry"
)

// Entry 是扫描出来的一个启动器。
type Entry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Version  string `json:"version"`
	Count    int    `json:"count"`
	LastUsed string `json:"lastUsed"`
	Running  bool   `json:"running"`
}

// Known 是显示名与可执行文件名的对照表，顺序即优先级。
var Known = []struct {
	Name string
	Exe  string
}{
	{"PCL2", "PCL.exe"},
	{"HMCL", "HMCL.exe"},
	{"官方启动器", "MinecraftLauncher.exe"},
	{"BakaXL", "BakaXL.exe"},
	{"Prism Launcher", "prismlauncher.exe"},
	{"MultiMC", "MultiMC.exe"},
	{"ATLauncher", "ATLauncher.exe"},
	{"CurseForge", "CurseForge.exe"},
}

// nameHint 用于注册表里按显示名粗筛，避免把整张卸载表都当成启动器。
var nameHint = []string{"minecraft", "launcher", "pcl", "hmcl", "bakaxl", "prism", "multimc", "atlauncher", "curseforge"}

const maxSubDirs = 400

// Scan 扫描本机。statsPath 指向统计文件，可为空。
func Scan(statsPath string) []Entry {
	found := make(map[string]*Entry)
	seen := make(map[string]bool)

	addDir := func(dir string) {
		if dir == "" {
			return
		}
		clean := strings.ToLower(filepath.Clean(dir))
		if seen[clean] {
			return
		}
		seen[clean] = true
		scanDir(dir, 0, 2, found)
	}

	home, _ := os.UserHomeDir()
	addDir(filepath.Join(home, "Desktop"))
	addDir(filepath.Join(home, "Downloads"))
	addDir(exeDir())
	addDir(filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs"))
	scanDir(os.Getenv("LOCALAPPDATA"), 0, 1, found)
	scanDir(os.Getenv("APPDATA"), 0, 1, found)
	scanDir(os.Getenv("ProgramFiles"), 0, 1, found)
	scanDir(os.Getenv("ProgramFiles(x86)"), 0, 1, found)

	scanRegistry(found)

	stats := loadStats(statsPath)
	running := runningSet()

	out := make([]Entry, 0, len(found))
	for _, e := range found {
		if s, ok := stats[strings.ToLower(e.Path)]; ok {
			e.Count = s.Count
			e.LastUsed = s.LastUsed
		}
		e.Running = running[strings.ToLower(filepath.Base(e.Path))]
		out = append(out, *e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Running != out[j].Running {
			return out[i].Running
		}
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// scanDir 递归找 exe。深度与子目录数都有上限。
func scanDir(dir string, depth, maxDepth int, found map[string]*Entry) {
	if dir == "" || depth > maxDepth {
		return
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, de := range entries {
		if de.IsDir() {
			continue
		}
		name := de.Name()
		for _, k := range Known {
			if strings.EqualFold(name, k.Exe) {
				full := filepath.Join(dir, name)
				if _, dup := found[full]; !dup {
					found[full] = &Entry{Name: k.Name, Path: full}
				}
			}
		}
	}

	scanned := 0
	for _, de := range entries {
		if !de.IsDir() || scanned >= maxSubDirs {
			continue
		}
		// 跳过明显不会是启动器的目录，少读一堆无关文件夹
		lower := strings.ToLower(de.Name())
		if lower == "node_modules" || lower == ".git" || lower == "windows" {
			continue
		}
		scanned++
		scanDir(filepath.Join(dir, de.Name()), depth+1, maxDepth, found)
	}
}

// scanRegistry 从卸载表里捞启动器，覆盖装在非标准路径的情况。
func scanRegistry(found map[string]*Entry) {
	roots := []struct {
		root registry.Key
		path string
	}{
		{registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
	}

	for _, r := range roots {
		k, err := registry.OpenKey(r.root, r.path, registry.READ)
		if err != nil {
			continue
		}
		subs, err := k.ReadSubKeyNames(-1)
		k.Close()
		if err != nil {
			continue
		}
		for _, sub := range subs {
			sk, err := registry.OpenKey(r.root, r.path+`\`+sub, registry.READ)
			if err != nil {
				continue
			}
			display, _, _ := sk.GetStringValue("DisplayName")
			location, _, _ := sk.GetStringValue("InstallLocation")
			icon, _, _ := sk.GetStringValue("DisplayIcon")
			sk.Close()

			if !matchesHint(display) && !matchesHint(sub) {
				continue
			}
			for _, dir := range []string{location, filepath.Dir(strings.Trim(icon, `"`))} {
				if dir == "" {
					continue
				}
				for _, k := range Known {
					full := filepath.Join(dir, k.Exe)
					if _, err := os.Stat(full); err == nil {
						if _, dup := found[full]; !dup {
							found[full] = &Entry{Name: k.Name, Path: full, Version: display}
						}
					}
				}
			}
		}
	}
}

func matchesHint(s string) bool {
	if s == "" {
		return false
	}
	lower := strings.ToLower(s)
	for _, h := range nameHint {
		if strings.Contains(lower, h) {
			return true
		}
	}
	return false
}

// Launch 以独立进程拉起启动器，工作目录设成 exe 所在目录。
func Launch(path string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	cmd := exec.Command(path)
	cmd.Dir = filepath.Dir(path)
	// GUI 程序不需要控制台；这里不隐藏窗口，启动器自己的窗口要正常显示
	cmd.SysProcAttr = &syscall.SysProcAttr{}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// KillAll 结束所有已知启动器的进程，返回结束的数量。
func KillAll(entries []Entry) int {
	running := runningSet()
	n := 0
	done := make(map[string]bool)
	for _, e := range entries {
		exe := strings.ToLower(filepath.Base(e.Path))
		if !running[exe] || done[exe] {
			continue
		}
		done[exe] = true
		if killProcess(exe) {
			n++
		}
	}
	return n
}

func killProcess(exe string) bool {
	cmd := exec.Command("taskkill", "/IM", exe, "/F")
	cmd.SysProcAttr = hiddenProc()
	if err := cmd.Run(); err != nil {
		return false
	}
	return true
}

// runningSet 一次 tasklist 拿到全部进程名，比逐个 FindProcess 快得多。
func runningSet() map[string]bool {
	out := make(map[string]bool)
	cmd := exec.Command("tasklist", "/NH", "/FO", "CSV")
	cmd.SysProcAttr = hiddenProc()
	raw, err := cmd.Output()
	if err != nil {
		return out
	}
	r := csv.NewReader(strings.NewReader(string(raw)))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return out
	}
	for _, row := range rows {
		if len(row) > 0 {
			out[strings.ToLower(strings.TrimSpace(row[0]))] = true
		}
	}
	return out
}

// hiddenProc 让 tasklist / taskkill 不闪黑窗。
func hiddenProc() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

// RecordUse 记一次使用，返回更新后的统计。
func RecordUse(entry Entry, statsPath string) {
	stats := loadStats(statsPath)
	key := strings.ToLower(entry.Path)
	cur := stats[key]
	cur.Count++
	cur.LastUsed = time.Now().Format("01-02 15:04")
	cur.Name = entry.Name
	cur.Path = entry.Path
	stats[key] = cur
	saveStats(stats, statsPath)
}

func loadStats(path string) map[string]Entry {
	out := make(map[string]Entry)
	if path == "" {
		return out
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	var list []Entry
	if json.Unmarshal(raw, &list) != nil {
		return out
	}
	for _, e := range list {
		out[strings.ToLower(e.Path)] = e
	}
	return out
}

func saveStats(stats map[string]Entry, path string) {
	if path == "" {
		return
	}
	list := make([]Entry, 0, len(stats))
	for _, e := range stats {
		list = append(list, e)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Path < list[j].Path })
	payload, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, payload, 0o644)
}

// exeDir 返回程序所在目录，配置与统计都跟着程序走，保持便携。
func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}
