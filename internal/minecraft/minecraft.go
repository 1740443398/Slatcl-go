package minecraft

import (
	"os"
	"path/filepath"
)

// GameDir 是一个探测到的游戏目录。
type GameDir struct {
	Path     string `json:"path"`
	Label    string `json:"label"`
	Versions int    `json:"versions"`
	Exists   bool   `json:"exists"`
}

// Discover 找本机可能存在的 .minecraft 目录。
// 只列真实存在的，按版本数量倒序，界面直接当候选列表用。
func Discover() []GameDir {
	seen := make(map[string]bool)
	var out []GameDir

	add := func(path, label string) {
		if path == "" {
			return
		}
		clean := filepath.Clean(path)
		key := lower(clean)
		if seen[key] {
			return
		}
		seen[key] = true
		info, err := os.Stat(clean)
		if err != nil || !info.IsDir() {
			return
		}
		n := countVersions(clean)
		out = append(out, GameDir{Path: clean, Label: label, Versions: n, Exists: true})
	}

	appData := os.Getenv("APPDATA")
	home, _ := os.UserHomeDir()

	add(filepath.Join(appData, ".minecraft"), "官方启动器")
	add(filepath.Join(home, ".minecraft"), "用户目录")
	add(filepath.Join(exeDir(), ".minecraft"), "程序目录")

	// 便携版启动器常把 .minecraft 放在自己旁边
	for _, base := range []string{
		filepath.Join(home, "Desktop"),
		filepath.Join(home, "Downloads"),
		exeDir(),
	} {
		subs, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, de := range subs {
			if !de.IsDir() {
				continue
			}
			candidate := filepath.Join(base, de.Name(), ".minecraft")
			if info, err := os.Stat(candidate); err == nil && info.IsDir() {
				add(candidate, "便携版 · "+de.Name())
			}
		}
	}

	// 版本多的排前面，通常是主力目录
	sortGameDirs(out)
	return out
}

func sortGameDirs(list []GameDir) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j].Versions > list[j-1].Versions; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

func countVersions(gameDir string) int {
	entries, err := os.ReadDir(filepath.Join(gameDir, "versions"))
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if e.IsDir() {
			n++
		}
	}
	return n
}

// exeDir 返回程序所在目录。
func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}

func lower(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}
