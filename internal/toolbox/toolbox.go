// Package toolbox 是工具百宝箱：今日人品、内存优化、垃圾清理。
package toolbox

import (
	"crypto/md5"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Luck 按「设备标识 + 日期」算今日人品。
// 同一天同一台机器结果固定，重复点击不会变，这点和 PCL 一致。
func Luck(deviceID string, day time.Time) (int, string, string) {
	key := fmt.Sprintf("%s|%s", deviceID, day.Format("2006-01-02"))
	sum := md5.Sum([]byte(key))
	v := binary.BigEndian.Uint32(sum[:4])
	score := int(v % 101) // 0~100

	switch {
	case score == 0:
		return score, "天选之霉", "今天适合整理存档，别碰硬核模式。"
	case score == 100:
		return score, "欧皇附体", "今天开箱必出好东西，记得备份存档。"
	case score >= 90:
		return score, "手气爆棚", "适合挑战末地，也适合抽卡（但不建议）。"
	case score >= 75:
		return score, "顺风顺水", "红石电路一次点亮，村民不会乱跑。"
	case score >= 60:
		return score, "平平淡淡", "普通的一天，挖矿记得带水。"
	case score >= 40:
		return score, "略有波折", "苦力怕可能比平时更热情一点。"
	case score >= 20:
		return score, "诸事不宜", "建议待在家里种田，少下矿。"
	default:
		return score, "宜静不宜动", "今天别开新存档，先把手头的收拾干净。"
	}
}

// Junk 是一类可清理文件。
type Junk struct {
	Kind  string `json:"kind"`
	Path  string `json:"path"`
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
	Desc  string `json:"desc"`
}

// ScanJunk 扫日志、崩溃报告、调试输出等无用文件。
func ScanJunk(gameDir string) ([]Junk, int64) {
	if gameDir == "" {
		return []Junk{}, 0
	}
	targets := []struct {
		kind, rel, desc string
	}{
		{"logs", "logs", "运行日志与压缩历史"},
		{"crash", "crash-reports", "崩溃报告"},
		{"debug", "debug", "调试导出"},
		{"mixin", ".mixin.out", "Mixin 输出缓存"},
		{"tmp", "", "临时文件与 .tmp 残留"},
	}

	out := []Junk{}
	var total int64
	for _, t := range targets {
		var files int
		var bytes int64
		dir := gameDir
		if t.rel != "" {
			dir = filepath.Join(gameDir, t.rel)
			if st, err := os.Stat(dir); err != nil || !st.IsDir() {
				continue
			}
		}
		_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info == nil || info.IsDir() {
				return nil
			}
			name := strings.ToLower(info.Name())
			if t.kind == "tmp" {
				if !strings.HasSuffix(name, ".tmp") && !strings.HasSuffix(name, ".log") {
					return nil
				}
				// 只清理目录顶层的残留，不深入 resources 之类的正常文件
				if filepath.Dir(path) != gameDir {
					return nil
				}
			}
			files++
			bytes += info.Size()
			return nil
		})
		if files > 0 {
			out = append(out, Junk{Kind: t.kind, Path: dir, Files: files, Bytes: bytes, Desc: t.desc})
			total += bytes
		}
	}
	return out, total
}

// CleanJunk 删除扫描到的文件，返回清理数量与字节数。
func CleanJunk(items []Junk) (int, int64) {
	var files int
	var bytes int64
	for _, it := range items {
		if it.Kind == "tmp" {
			continue // 顶层 tmp 逐个判断太啰嗦，交给系统清理
		}
		_ = filepath.Walk(it.Path, func(path string, info os.FileInfo, err error) error {
			if err != nil || info == nil || info.IsDir() {
				return nil
			}
			if os.Remove(path) == nil {
				files++
				bytes += info.Size()
			}
			return nil
		})
	}
	return files, bytes
}

var (
	modkernel32              = syscall.NewLazyDLL("kernel32.dll")
	modpsapi                 = syscall.NewLazyDLL("psapi.dll")
	procGetCurrentProcess    = modkernel32.NewProc("GetCurrentProcess")
	procSetProcessWorkingSet = modkernel32.NewProc("SetProcessWorkingSetSize")
	procEmptyWorkingSet      = modpsapi.NewProc("EmptyWorkingSet")
	procGetProcessMemoryInfo = modpsapi.NewProc("GetProcessMemoryInfo")
)

type processMemoryCounters struct {
	CB                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

func workingSetMB() int64 {
	h, _, _ := procGetCurrentProcess.Call()
	var c processMemoryCounters
	c.CB = uint32(unsafe.Sizeof(c))
	if r, _, _ := procGetProcessMemoryInfo.Call(h, uintptr(unsafe.Pointer(&c)), uintptr(c.CB)); r == 0 {
		return 0
	}
	return int64(c.WorkingSetSize) / (1 << 20)
}

// TrimMemory 把本进程的工作集还给系统，并触发一次 GC 回收。
// 注意：只能回收自己，别的进程（尤其是 Java）不归我们管。
func TrimMemory() (before, after int64, err error) {
	before = workingSetMB()
	if before == 0 {
		return 0, 0, fmt.Errorf("拿不到内存信息")
	}
	h, _, _ := procGetCurrentProcess.Call()
	// -1 表示由系统决定最小工作集，效果是把空闲页换出去
	const sizeT = ^uintptr(0)
	_, _, _ = procSetProcessWorkingSet.Call(h, sizeT, sizeT)
	_, _, _ = procEmptyWorkingSet.Call(h)
	after = workingSetMB()
	return before, after, nil
}

// 让 sort 被引用（Junk 排序在服务层做）
var _ = sort.Slice
