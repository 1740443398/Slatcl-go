// Package minecraft 负责版本扫描、Java 探测与启动命令拼装。
//
// 这里不依赖任何第三方启动库：版本 JSON 的结构是公开且稳定的，
// 自己解析反而更好控制——继承合并、规则匹配、natives 解压都能按需处理。
package minecraft

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

// Rule 是版本 JSON 里的一条平台规则。
type Rule struct {
	Action   string          `json:"action"`
	OS       *RuleOS         `json:"os"`
	Features map[string]bool `json:"features"`
}

// RuleOS 描述规则适用的操作系统。
type RuleOS struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Arch    string `json:"arch"`
}

// matches 判断单条规则是否命中当前平台。
// features 一律按 false 处理（不启用 demo、不自定义分辨率），
// 因此带 features 的规则通常不命中，这与官方启动器的默认行为一致。
func (r Rule) matches(features map[string]bool) bool {
	if r.OS != nil {
		if r.OS.Name != "" && r.OS.Name != osName() {
			return false
		}
		if r.OS.Arch != "" && r.OS.Arch != osArch() {
			return false
		}
		if r.OS.Version != "" {
			re, err := regexp.Compile(r.OS.Version)
			if err != nil || !re.MatchString(versionOfOS()) {
				return false
			}
		}
	}
	for k, want := range r.Features {
		if features[k] != want {
			return false
		}
	}
	return true
}

// Allows 按 Mojang 的语义判定：没有规则默认允许，
// 有规则则看最后一条命中的 action。
func Allows(rules []Rule, features map[string]bool) bool {
	if len(rules) == 0 {
		return true
	}
	allowed := false
	for _, r := range rules {
		if r.matches(features) {
			allowed = r.Action == "allow"
		}
	}
	return allowed
}

func osName() string {
	switch runtime.GOOS {
	case "windows":
		return "windows"
	case "darwin":
		return "osx"
	default:
		return "linux"
	}
}

func osArch() string {
	switch runtime.GOARCH {
	case "amd64":
		return "x86_64"
	case "386":
		return "x86"
	case "arm64":
		return "arm64"
	default:
		return runtime.GOARCH
	}
}

func versionOfOS() string {
	if runtime.GOOS != "windows" {
		return "10.0"
	}
	// 版本号只用来匹配少数 "^10\\." 这类规则，取个 10.0 足够
	return "10.0"
}

// ArgValue 是 arguments 数组里的一项，可能是纯字符串，也可能是带规则的块。
type ArgValue struct {
	Rules  []Rule
	Values []string
}

// Args 是 game / jvm 参数序列。
type Args []ArgValue

// UnmarshalJSON 兼容 "字符串" 与 {"rules":[...],"value":"..."} 两种写法。
func (a *Args) UnmarshalJSON(data []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	for _, item := range raw {
		var s string
		if err := json.Unmarshal(item, &s); err == nil {
			*a = append(*a, ArgValue{Values: []string{s}})
			continue
		}
		var obj struct {
			Rules []Rule          `json:"rules"`
			Value json.RawMessage `json:"value"`
		}
		if err := json.Unmarshal(item, &obj); err != nil {
			continue
		}
		var one string
		if err := json.Unmarshal(obj.Value, &one); err == nil {
			*a = append(*a, ArgValue{Rules: obj.Rules, Values: []string{one}})
			continue
		}
		var many []string
		if err := json.Unmarshal(obj.Value, &many); err == nil {
			*a = append(*a, ArgValue{Rules: obj.Rules, Values: many})
		}
	}
	return nil
}

// Flatten 按规则过滤后展开成字符串序列。
func (a Args) Flatten(features map[string]bool) []string {
	var out []string
	for _, av := range a {
		if !Allows(av.Rules, features) {
			continue
		}
		out = append(out, av.Values...)
	}
	return out
}

// Artifact 是一个可下载的产物。
type Artifact struct {
	Path string `json:"path"`
	URL  string `json:"url"`
	SHA1 string `json:"sha1"`
	Size int64  `json:"size"`
}

// LibraryDownloads 是库的下载信息。
type LibraryDownloads struct {
	Artifact    *Artifact            `json:"artifact"`
	Classifiers map[string]*Artifact `json:"classifiers"`
}

// Library 是一个依赖库。
type Library struct {
	Name      string            `json:"name"`
	Downloads LibraryDownloads  `json:"downloads"`
	Natives   map[string]string `json:"natives"`
	Rules     []Rule            `json:"rules"`
	Extract   *struct {
		Exclude []string `json:"exclude"`
	} `json:"extract"`
}

// allowed 判断库在当前平台是否需要。
func (l Library) allowed(features map[string]bool) bool {
	return Allows(l.Rules, features)
}

// nativeClassifier 返回当前平台的 natives 分类键，如 "natives-windows"。
func (l Library) nativeClassifier() string {
	if l.Natives == nil {
		return ""
	}
	key := l.Natives[osName()]
	if key == "" {
		return ""
	}
	// 少数库里带 ${arch} 占位
	suffix := "64"
	if osArch() == "x86" {
		suffix = "32"
	}
	return strings.ReplaceAll(key, "${arch}", suffix)
}

// VersionJSON 是版本文件。字段只取启动需要的部分。
type VersionJSON struct {
	ID           string `json:"id"`
	Type         string `json:"type"`
	MainClass    string `json:"mainClass"`
	Assets       string `json:"assets"`
	InheritsFrom string `json:"inheritsFrom"`
	Jar          string `json:"jar"`
	AssetIndex   struct {
		ID   string `json:"id"`
		URL  string `json:"url"`
		SHA1 string `json:"sha1"`
		Size int64  `json:"size"`
	} `json:"assetIndex"`
	// Downloads 在安装阶段要用；启动阶段用不到，所以解析失败不影响启动。
	Downloads struct {
		Client *Artifact `json:"client"`
		Server *Artifact `json:"server"`
	} `json:"downloads"`
	Logging struct {
		Client struct {
			Argument string    `json:"argument"`
			File     *Artifact `json:"file"`
		} `json:"client"`
	} `json:"logging"`
	Libraries []Library `json:"libraries"`
	Arguments struct {
		Game Args `json:"game"`
		JVM  Args `json:"jvm"`
	} `json:"arguments"`
	MinecraftArguments string `json:"minecraftArguments"`
	JavaVersion        *struct {
		MajorVersion int    `json:"majorVersion"`
		Component    string `json:"component"`
	} `json:"javaVersion"`
	ReleaseTime string `json:"releaseTime"`
	Time        string `json:"time"`

	// jarChain 记录继承链上的版本 id（从顶层到父级），
	// 客户端 jar 可能挂在父版本目录下，找 jar 时要依次试。
	jarChain []string
}

// Meta 是给界面看的版本摘要。
type Meta struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	ReleaseTime string `json:"releaseTime"`
	JavaMajor   int    `json:"javaMajor"`
	Inherits    string `json:"inherits"`
	Loader      string `json:"loader"`
	HasJar      bool   `json:"hasJar"`
	Path        string `json:"path"`
	Broken      bool   `json:"broken"`
	BrokenWhy   string `json:"brokenWhy"`
}

// ScanVersions 扫描 versions 目录，返回按时间倒序的版本列表。
// 单个版本 JSON 损坏不会影响其它版本，只把它标成 broken。
func ScanVersions(gameDir string) []Meta {
	dir := filepath.Join(gameDir, "versions")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	out := make([]Meta, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		jsonPath := filepath.Join(dir, e.Name(), e.Name()+".json")
		raw, err := os.ReadFile(jsonPath)
		if err != nil {
			continue
		}
		var v VersionJSON
		if err := json.Unmarshal(raw, &v); err != nil {
			out = append(out, Meta{ID: e.Name(), Path: jsonPath, Broken: true, BrokenWhy: "版本 JSON 解析失败"})
			continue
		}
		m := Meta{
			ID:          firstNonEmpty(v.ID, e.Name()),
			Type:        v.Type,
			ReleaseTime: firstNonEmpty(v.ReleaseTime, v.Time),
			Inherits:    v.InheritsFrom,
			Path:        jsonPath,
			Loader:      detectLoader(e.Name(), v.MainClass),
		}
		if v.JavaVersion != nil {
			m.JavaMajor = v.JavaVersion.MajorVersion
		} else if v.InheritsFrom != "" {
			// Forge / Fabric 这类子版本通常不写 javaVersion，要回到父版本取
			m.JavaMajor = javaMajorOf(gameDir, v.InheritsFrom, 0)
		}
		if _, err := os.Stat(filepath.Join(dir, e.Name(), e.Name()+".jar")); err == nil {
			m.HasJar = true
		}
		out = append(out, m)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ReleaseTime != out[j].ReleaseTime {
			return out[i].ReleaseTime > out[j].ReleaseTime
		}
		return out[i].ID > out[j].ID
	})
	return out
}

// detectLoader 从 id 与主类猜模组加载器，纯展示用。
func detectLoader(id, mainClass string) string {
	lower := strings.ToLower(id + " " + mainClass)
	switch {
	case strings.Contains(lower, "fabric"):
		return "Fabric"
	case strings.Contains(lower, "quilt"):
		return "Quilt"
	case strings.Contains(lower, "forge") && strings.Contains(lower, "optifine"):
		return "Forge + OptiFine"
	case strings.Contains(lower, "neoforge"):
		return "NeoForge"
	case strings.Contains(lower, "forge"):
		return "Forge"
	case strings.Contains(lower, "optifine"):
		return "OptiFine"
	case strings.Contains(lower, "liteloader"):
		return "LiteLoader"
	default:
		return ""
	}
}

// Resolve 读取版本并向上合并 inheritsFrom，得到可直接启动的完整描述。
func Resolve(gameDir, versionID string) (*VersionJSON, error) {
	seen := make(map[string]bool)
	var chain []*VersionJSON

	cur := versionID
	for cur != "" {
		if seen[cur] {
			return nil, fmt.Errorf("版本继承出现环：%s", cur)
		}
		seen[cur] = true

		raw, err := os.ReadFile(filepath.Join(gameDir, "versions", cur, cur+".json"))
		if err != nil {
			return nil, fmt.Errorf("读取版本 %s 失败：%w", cur, err)
		}
		var v VersionJSON
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, fmt.Errorf("解析版本 %s 失败：%w", cur, err)
		}
		chain = append(chain, &v)
		cur = v.InheritsFrom
	}

	// 从最底层（父版本）往上合并，子版本覆盖父版本
	merged := &VersionJSON{}
	for i := len(chain) - 1; i >= 0; i-- {
		v := chain[i]
		if v.ID != "" {
			merged.ID = versionID // 顶层 id 保持用户选的那个
		}
		if v.Type != "" {
			merged.Type = v.Type
		}
		if v.MainClass != "" {
			merged.MainClass = v.MainClass
		}
		if v.Assets != "" {
			merged.Assets = v.Assets
		}
		if v.AssetIndex.ID != "" {
			merged.AssetIndex = v.AssetIndex
		}
		if v.Downloads.Client != nil {
			merged.Downloads.Client = v.Downloads.Client
		}
		if v.Downloads.Server != nil {
			merged.Downloads.Server = v.Downloads.Server
		}
		if v.Logging.Client.File != nil {
			merged.Logging.Client = v.Logging.Client
		}
		if v.Jar != "" {
			merged.Jar = v.Jar
		}
		if v.MinecraftArguments != "" {
			merged.MinecraftArguments = v.MinecraftArguments
		}
		if v.JavaVersion != nil {
			merged.JavaVersion = v.JavaVersion
		}
		if v.ReleaseTime != "" {
			merged.ReleaseTime = v.ReleaseTime
		}
		merged.Libraries = append(merged.Libraries, v.Libraries...)
		merged.Arguments.Game = append(merged.Arguments.Game, v.Arguments.Game...)
		merged.Arguments.JVM = append(merged.Arguments.JVM, v.Arguments.JVM...)
	}
	merged.ID = versionID
	for _, v := range chain {
		if v.ID != "" {
			merged.jarChain = append(merged.jarChain, v.ID)
		}
	}
	if merged.AssetIndex.ID == "" {
		merged.AssetIndex.ID = merged.Assets
	}
	if merged.MainClass == "" {
		return nil, errors.New("这个版本没有 mainClass，文件可能不完整")
	}
	return merged, nil
}

// javaMajorOf 顺着 inheritsFrom 找 javaVersion.majorVersion。
// 找不到返回 0，调用方按 8 兜底。
func javaMajorOf(gameDir, versionID string, depth int) int {
	if versionID == "" || depth > 4 {
		return 0
	}
	raw, err := os.ReadFile(filepath.Join(gameDir, "versions", versionID, versionID+".json"))
	if err != nil {
		return 0
	}
	var v VersionJSON
	if json.Unmarshal(raw, &v) != nil {
		return 0
	}
	if v.JavaVersion != nil && v.JavaVersion.MajorVersion > 0 {
		return v.JavaVersion.MajorVersion
	}
	return javaMajorOf(gameDir, v.InheritsFrom, depth+1)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
