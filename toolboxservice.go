// 百宝箱服务：今日人品、内存优化、垃圾清理、自定义下载。
package main

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"slatcl-go/internal/fetch"
	"slatcl-go/internal/minecraft"
	"slatcl-go/internal/settings"
	"slatcl-go/internal/toolbox"
)

// ToolboxService 是工具百宝箱。
type ToolboxService struct {
	app   *application.App
	store *settings.Store
}

// LuckResult 是今日人品。
type LuckResult struct {
	Score   int    `json:"score"`
	Title   string `json:"title"`
	Comment string `json:"comment"`
	Date    string `json:"date"`
}

// MemResult 是内存优化结果。
type MemResult struct {
	BeforeMB int64 `json:"beforeMb"`
	AfterMB  int64 `json:"afterMb"`
}

// JunkResult 是垃圾扫描结果。
type JunkResult struct {
	Items []toolbox.Junk `json:"items"`
	Total int64          `json:"total"`
}

// CleanResult 是清理结果。
type CleanResult struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

// Luck 按设备 + 日期算人品，同一天结果固定。
func (s *ToolboxService) Luck() LuckResult {
	day := time.Now()
	score, title, comment := toolbox.Luck(s.deviceID(), day)
	return LuckResult{Score: score, Title: title, Comment: comment, Date: day.Format("2006-01-02")}
}

// TrimMemory 归还本进程工作集。
func (s *ToolboxService) TrimMemory() (MemResult, error) {
	b, a, err := toolbox.TrimMemory()
	return MemResult{BeforeMB: b, AfterMB: a}, err
}

// ScanJunk 扫描可清理文件。
func (s *ToolboxService) ScanJunk() JunkResult {
	items, total := toolbox.ScanJunk(s.gameDir())
	return JunkResult{Items: items, Total: total}
}

// CleanJunk 清理选中的类别。
func (s *ToolboxService) CleanJunk(items []toolbox.Junk) CleanResult {
	f, b := toolbox.CleanJunk(items)
	return CleanResult{Files: f, Bytes: b}
}

// Download 自定义下载：弹保存框，边下边推事件。
func (s *ToolboxService) Download(url, filename string) (string, error) {
	url = strings.TrimSpace(url)
	if !strings.HasPrefix(url, "http") {
		return "", fmt.Errorf("请输入以 http 开头的地址")
	}
	if filename == "" {
		filename = filepath.Base(strings.Split(url, "?")[0])
	}
	dlg := s.app.Dialog.SaveFile()
	dlg.SetOptions(&application.SaveFileDialogOptions{Title: "保存到", Filename: filename})
	path, err := dlg.PromptForSingleSelection()
	if err != nil || path == "" {
		return "", fmt.Errorf("已取消")
	}

	go func() {
		err := fetch.Download(context.Background(), url, path, "", func(done, total int64) {
			s.app.Event.Emit("toolbox:download", map[string]any{
				"done": done, "total": total, "path": path,
			})
		})
		payload := map[string]any{"ok": err == nil, "path": path}
		if err != nil {
			payload["error"] = err.Error()
		}
		s.app.Event.Emit("toolbox:downloadDone", payload)
	}()
	return path, nil
}

// SystemInfo 是「关于」页要展示的环境信息。
type SystemInfo struct {
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	CPUs     int    `json:"cpus"`
	GoVer    string `json:"goVersion"`
	GameDir  string `json:"gameDir"`
	Javas    int    `json:"javas"`
	BestJava string `json:"bestJava"`
}

// SysInfo 返回运行环境。
func (s *ToolboxService) SysInfo() SystemInfo {
	javas := minecraft.FindJavas()
	best := ""
	if j := minecraft.PickJava(javas, 17); j != nil {
		best = fmt.Sprintf("Java %d · %s", j.Major, j.Vendor)
	}
	return SystemInfo{
		OS: runtime.GOOS, Arch: runtime.GOARCH, CPUs: runtime.NumCPU(),
		GoVer: runtime.Version(), GameDir: s.gameDir(), Javas: len(javas), BestJava: best,
	}
}

// SortedJunk 按占用空间排序，界面直接取用。
func (s *ToolboxService) SortedJunk() []toolbox.Junk {
	items, _ := toolbox.ScanJunk(s.gameDir())
	sort.Slice(items, func(i, j int) bool { return items[i].Bytes > items[j].Bytes })
	return items
}

// deviceID 是一台机器的稳定标识：主机名 + 用户名的哈希。
// 只用于人品计算，不联网、不上报。
func (s *ToolboxService) deviceID() string {
	host, _ := os.Hostname()
	user := os.Getenv("USERNAME")
	sum := md5.Sum([]byte(host + "|" + user))
	return hex.EncodeToString(sum[:8])
}

func (s *ToolboxService) gameDir() string {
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
	return ""
}
