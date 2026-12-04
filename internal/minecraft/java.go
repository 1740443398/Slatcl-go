package minecraft

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

// Java 是一个探测到的 Java 运行时。
type Java struct {
	Path    string `json:"path"`
	Home    string `json:"home"`
	Version string `json:"version"`
	Major   int    `json:"major"`
	Arch    string `json:"arch"`
	Vendor  string `json:"vendor"`
	Source  string `json:"source"`
}

// javaCandidates 收集所有可能的 java(w).exe 路径，去重后交给版本探测。
func javaCandidates() []Java {
	seen := make(map[string]bool)
	var out []Java

	add := func(home, source string) {
		if home == "" {
			return
		}
		home = strings.Trim(strings.TrimSpace(home), `"`)
		// 注册表里有的直接指向 exe，有的是 bin 目录，统一收敛成 home
		lower := strings.ToLower(home)
		if strings.HasSuffix(lower, "javaw.exe") || strings.HasSuffix(lower, "java.exe") {
			home = filepath.Dir(filepath.Dir(home))
		} else if strings.HasSuffix(lower, `\bin`) || strings.HasSuffix(lower, "/bin") {
			home = filepath.Dir(home)
		}
		for _, exe := range []string{"javaw.exe", "java.exe"} {
			p := filepath.Join(home, "bin", exe)
			if _, err := os.Stat(p); err == nil {
				key := strings.ToLower(p)
				if !seen[key] {
					seen[key] = true
					out = append(out, Java{Path: p, Home: home, Source: source})
				}
				return
			}
		}
	}

	// 1) 注册表：Oracle JDK/JRE、Adoptium、Zulu、Microsoft、Corretto 都会登记
	regRoots := []struct {
		path string
		val  string
	}{
		{`SOFTWARE\JavaSoft\Java Runtime Environment`, "JavaHome"},
		{`SOFTWARE\JavaSoft\Java Development Kit`, "JavaHome"},
		{`SOFTWARE\JavaSoft\JRE`, "JavaHome"},
		{`SOFTWARE\JavaSoft\JDK`, "JavaHome"},
		{`SOFTWARE\WOW6432Node\JavaSoft\Java Runtime Environment`, "JavaHome"},
		{`SOFTWARE\WOW6432Node\JavaSoft\Java Development Kit`, "JavaHome"},
	}
	for _, r := range regRoots {
		for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
			k, err := registry.OpenKey(root, r.path, registry.READ)
			if err != nil {
				continue
			}
			subs, err := k.ReadSubKeyNames(-1)
			k.Close()
			if err != nil {
				continue
			}
			for _, sub := range subs {
				sk, err := registry.OpenKey(root, r.path+`\`+sub, registry.READ)
				if err != nil {
					continue
				}
				home, _, _ := sk.GetStringValue(r.val)
				sk.Close()
				add(home, "注册表")
			}
		}
	}

	// Adoptium / Zulu / Microsoft / Corretto 的注册表结构是 <vendor>\JDK\<ver>\<feature>
	vendors := []string{
		`SOFTWARE\Eclipse Adoptium\JDK`,
		`SOFTWARE\Eclipse Foundation\JDK`,
		`SOFTWARE\Azul Systems\Zulu`,
		`SOFTWARE\Microsoft\JDK`,
		`SOFTWARE\Amazon Corretto`,
		`SOFTWARE\BellSoft\LibericaJDK`,
	}
	for _, v := range vendors {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, v, registry.READ)
		if err != nil {
			continue
		}
		vers, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, ver := range vers {
			for _, feat := range []string{`\hotspot\MSI`, `\MSI`, ""} {
				sk, err := registry.OpenKey(registry.LOCAL_MACHINE, v+`\`+ver+feat, registry.READ)
				if err != nil {
					continue
				}
				if home, _, err := sk.GetStringValue("Path"); err == nil {
					add(home, "注册表")
				}
				if home, _, err := sk.GetStringValue("InstallationPath"); err == nil {
					add(home, "注册表")
				}
				sk.Close()
			}
		}
	}

	// 2) PATH 里的 java —— 很多人只装了 JDK 没配注册表
	if p, err := exec.LookPath("javaw.exe"); err == nil {
		add(p, "PATH")
	} else if p, err := exec.LookPath("java.exe"); err == nil {
		add(p, "PATH")
	}

	// 3) 常见安装目录逐层扫
	roots := []string{
		`C:\Program Files\Java`,
		`C:\Program Files\Eclipse Adoptium`,
		`C:\Program Files\Eclipse Foundation`,
		`C:\Program Files\Zulu`,
		`C:\Program Files\Microsoft`,
		`C:\Program Files\Amazon Corretto`,
		`C:\Program Files\BellSoft`,
		`C:\Program Files (x86)\Java`,
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Eclipse Adoptium"),
		filepath.Join(os.Getenv("APPDATA"), ".minecraft", "runtime"),
	}
	for _, root := range roots {
		subs, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, de := range subs {
			if !de.IsDir() {
				continue
			}
			add(filepath.Join(root, de.Name()), "目录扫描")
			// .minecraft/runtime 下面还有一层 windows-x64 之类的目录
			deeper, err := os.ReadDir(filepath.Join(root, de.Name()))
			if err != nil {
				continue
			}
			for _, d2 := range deeper {
				if d2.IsDir() {
					add(filepath.Join(root, de.Name(), d2.Name()), "目录扫描")
				}
			}
		}
	}

	for i := range out {
		probeJava(&out[i])
	}

	// 只有探测到版本号的才留下，按大版本倒序
	valid := out[:0]
	for _, j := range out {
		if j.Major > 0 {
			valid = append(valid, j)
		}
	}
	sort.SliceStable(valid, func(i, k int) bool {
		if valid[i].Major != valid[k].Major {
			return valid[i].Major > valid[k].Major
		}
		return valid[i].Path < valid[k].Path
	})
	return valid
}

var javaVersionRe = regexp.MustCompile(`(?i)version\s+"([^"]+)"`)

// probeJava 跑一次 java -version 拿到真实版本。
// 输出走 stderr，这是 JVM 的老习惯。
func probeJava(j *Java) {
	if j == nil || j.Path == "" {
		return
	}
	cmd := exec.Command(j.Path, "-version")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	raw, err := cmd.CombinedOutput()
	text := string(raw)
	if err != nil && text == "" {
		return
	}

	if m := javaVersionRe.FindStringSubmatch(text); len(m) == 2 {
		j.Version = m[1]
		j.Major = parseMajor(m[1])
	}
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "openjdk"):
		j.Vendor = "OpenJDK"
	case strings.Contains(lower, "graalvm"):
		j.Vendor = "GraalVM"
	default:
		j.Vendor = "Oracle"
	}
	if strings.Contains(lower, "64-bit") {
		j.Arch = "64"
	} else if strings.Contains(lower, "32-bit") {
		j.Arch = "32"
	}
	// JDK 与 JRE 的区别影响不大，但界面标一下更清楚
	if _, err := os.Stat(filepath.Join(j.Home, "bin", "javac.exe")); err == nil {
		j.Vendor += "（JDK）"
	}
}

// parseMajor 把 1.8.0_301 与 17.0.8 统一成 8 / 17。
func parseMajor(ver string) int {
	parts := strings.Split(ver, ".")
	if len(parts) == 0 {
		return 0
	}
	if parts[0] == "1" && len(parts) > 1 {
		n, _ := strconv.Atoi(parts[1])
		return n
	}
	// 17.0.8+9 这类后缀要切掉
	head := strings.SplitN(parts[0], "-", 2)[0]
	head = strings.SplitN(head, "+", 2)[0]
	n, _ := strconv.Atoi(head)
	return n
}

// FindJavas 返回本机所有可用 Java。
func FindJavas() []Java {
	return javaCandidates()
}

// PickJava 挑一个满足要求的 Java：版本够用且位数匹配。
// 没有满足的返回 nil，调用方负责提示用户手动指定。
func PickJava(list []Java, needMajor int) *Java {
	if len(list) == 0 {
		return nil
	}
	if needMajor <= 0 {
		needMajor = 8
	}
	// 优先版本刚好够用的最小值，避免老版本模组被 Java 21 的模块系统坑
	var ok []Java
	for _, j := range list {
		if j.Major >= needMajor && j.Arch != "32" {
			ok = append(ok, j)
		}
	}
	if len(ok) == 0 {
		return nil
	}
	sort.SliceStable(ok, func(i, k int) bool { return ok[i].Major < ok[k].Major })
	return &ok[0]
}
