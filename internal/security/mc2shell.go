// Package security 处理 Minecraft 已知高危漏洞的启动器侧防护。
//
// Minecraft2Shell（2026-11 公开）：Minecraft Java 版自带的 FreeType 2.14.3
// 在解析 TrueType 字体的 hinting 指令时存在原生越界写，恶意服务器下发特制
// 资源包后只需一条动作栏文本即可在玩家机器上执行任意代码。
// 影响范围：24w03a（1.20.5）起至 26.2 的所有 Java 版，全平台；
// 1.20.4 及更早、26.3 及以后的已修复版本不受影响。
//
// 启动器侧能做的防护：
//  1. 精确识别版本是否受影响，启动前给出明确警告；
//  2. 扫描本地资源包里的 .ttf/.otf 字体，提示可能的恶意字体；
//  3. 提供「禁用服务器资源包」的一次性 JVM 参数建议。
package security

import (
	"archive/zip"
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// VersionRisk 是某个版本的漏洞风险判定。
type VersionRisk struct {
	Version  string `json:"version"`
	Affected bool   `json:"affected"`
	Fixed    bool   `json:"fixed"`
	Reason   string `json:"reason"`
	Advice   string `json:"advice"`
}

// versionCode 把 Minecraft 版本号转成可比较的整数。
// 1.20.5 → 12005；26.3 → 26003；24w03a → 24003（快照单独标记）。
func versionCode(v string) (int, bool) {
	s := strings.TrimSpace(v)
	if s == "" {
		return 0, false
	}
	snapshot := false
	if strings.Contains(s, "w") {
		snapshot = true
	}
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == '.' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '-' || r == '_'
	})
	if len(parts) == 0 {
		return 0, snapshot
	}
	n, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, snapshot
	}
	major := n
	minor, patch := 0, 0
	if len(parts) > 1 {
		minor, _ = strconv.Atoi(parts[1])
	}
	if len(parts) > 2 {
		patch, _ = strconv.Atoi(parts[2])
	}
	// 版本号统一映射到 major*10000 + minor*100 + patch 的单调空间。
	// 新版 26.3 记法：major=26,minor=3 → 260300；
	// 老版 1.20.5：major=1,minor=20,patch=5 → 12005；
	// 26.2 → 260200 < 260300（修复点），1.21.10 → 12110 < 260300 且 >=12005。
	code := major*10000 + minor*100 + patch
	if snapshot && major == 24 && minor == 3 {
		code = 12005 // 24w03a 是 1.20.5 的快照，漏洞起点
	}
	return code, snapshot
}

// CheckVersion 判断给定版本是否受 Minecraft2Shell 影响。
func CheckVersion(version string) VersionRisk {
	code, snapshot := versionCode(version)
	r := VersionRisk{Version: version}
	switch {
	case code == 0:
		r.Reason = "无法识别版本号，未做漏洞判定"
	case code >= 260300:
		r.Fixed = true
		r.Reason = "该版本已包含修复后的 FreeType，不受影响"
	case code >= 12005:
		r.Affected = true
		if snapshot {
			r.Reason = "这是漏洞引入后的快照版本，使用含缺陷的 FreeType"
		} else {
			r.Reason = "该版本使用含缺陷的 FreeType 2.14.3，恶意资源包可触发任意代码执行"
		}
		r.Advice = "不要接受陌生服务器推送的资源包；在多人游戏设置里把服务器资源包设为禁用；只安装来源可信的资源包"
	case code < 12005:
		r.Fixed = true
		r.Reason = "1.20.4 及更早版本使用不同的字体实现，不受该漏洞影响"
	}
	return r
}

// FontFinding 是一处发现的字体文件。
type FontFinding struct {
	Pack string `json:"pack"`
	File string `json:"file"`
	Size int64  `json:"size"`
}

// ScanResourcePacks 扫描游戏目录下的资源包，列出其中的 TrueType 字体。
// 注意：发现字体不等于恶意——只是提示用户这些文件具备触发条件，来源要可信。
func ScanResourcePacks(gameDir string) ([]FontFinding, error) {
	packsDir := filepath.Join(gameDir, "resourcepacks")
	entries, err := os.ReadDir(packsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []FontFinding{}, nil
		}
		return nil, err
	}
	out := []FontFinding{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			// 解压后的资源包目录
			_ = filepath.Walk(filepath.Join(packsDir, name), func(p string, info os.FileInfo, err error) error {
				if err != nil || info == nil || info.IsDir() {
					return nil
				}
				if isFontFile(info.Name()) {
					rel, _ := filepath.Rel(packsDir, p)
					out = append(out, FontFinding{Pack: name, File: filepath.ToSlash(rel), Size: info.Size()})
				}
				return nil
			})
			continue
		}
		if strings.EqualFold(filepath.Ext(name), ".zip") {
			findings, _ := scanZipFonts(filepath.Join(packsDir, name), name)
			out = append(out, findings...)
		}
	}
	return out, nil
}

func isFontFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".ttf" || ext == ".otf" || ext == ".ttc"
}

func scanZipFonts(path, packName string) ([]FontFinding, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	out := []FontFinding{}
	for _, f := range zr.File {
		if isFontFile(f.Name) && !strings.HasPrefix(f.Name, "/") && !strings.Contains(f.Name, "..") {
			out = append(out, FontFinding{Pack: packName, File: f.Name, Size: int64(f.UncompressedSize64)})
		}
	}
	return out, nil
}

// hintingFlagPresent 粗筛字体里是否带 hinting 指令表。
// TrueType 的 hinting 存放在 'cvt ' / 'fpgm' / 'prep' / 'glyf' 表中。
// 这只做存在性检测，不做漏洞利用判定。
func hintingFlagPresent(data []byte) bool {
	for _, table := range []string{"cvt ", "fpgm", "prep"} {
		if bytes.Contains(data, []byte(table)) {
			return true
		}
	}
	return false
}

// ScanFontHinting 读取找到的字体前 2MB，粗筛是否包含 hinting 指令表。
func ScanFontHinting(gameDir string) ([]FontFinding, error) {
	findings, err := ScanResourcePacks(gameDir)
	if err != nil {
		return nil, err
	}
	out := []FontFinding{}
	for _, f := range findings {
		full := filepath.Join(gameDir, "resourcepacks", filepath.FromSlash(f.File))
		fh, err := os.Open(full)
		if err != nil {
			continue
		}
		scanner := bufio.NewReader(fh)
		buf := make([]byte, 2<<20)
		n, _ := scanner.Read(buf)
		_ = fh.Close()
		if hintingFlagPresent(buf[:n]) {
			out = append(out, f)
		}
	}
	return out, nil
}

// AdviceText 给前端展示的完整建议文本。
func AdviceText(r VersionRisk) string {
	var b strings.Builder
	b.WriteString(r.Reason)
	if r.Affected {
		b.WriteString("\n")
		b.WriteString(r.Advice)
	}
	return b.String()
}
