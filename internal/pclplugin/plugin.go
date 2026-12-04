// Package pclplugin 实现 PCL 插件生态。
//
// 设计取向与原版一致：插件是独立目录下的 plugin.json 清单 + XAML 界面，
// 放进 Plugins 目录即可生效，不需要重新编译启动器。
//
// 为什么用声明式界面而不是 DLL：
// DLL 插件需要反射加载任意代码，等于给插件完全的系统权限，一旦投毒就是灾难。
// 声明式界面只能描述界面与声明式事件，能做的事情有明确边界。
//
// 安全边界：
//   - 插件只能声明并使用清单里写明的权限
//   - 敏感能力（读写玩家数据、执行外部程序、访问网络）默认关闭，必须显式声明
//   - 单个插件加载失败不影响其它插件，也不影响启动器本身
package pclplugin

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ManifestName 是插件清单的固定文件名。
const ManifestName = "plugin.json"

// Manifest 是插件清单，对应原版 PluginManifest。
type Manifest struct {
	// ID 是插件唯一标识，建议用反域名格式。必填。
	ID string `json:"id"`
	// Name 是显示名称。必填。
	Name string `json:"name"`
	// Version 是版本号，如 1.0.0。必填。
	Version string `json:"version"`
	// Author 是作者。
	Author string `json:"author"`
	// Description 是一句话说明。
	Description string `json:"description"`
	// Entry 是入口界面文件名，默认 main.xaml。
	Entry string `json:"entry"`
	// Icon 是图标文件名。
	Icon string `json:"icon"`
	// ConfigPage 是配置页文件名。
	ConfigPage string `json:"configPage"`
	// Category 是分类。
	Category string `json:"category"`
	// Homepage 是主页地址。
	Homepage string `json:"homepage"`
	// MinVersionCode 是最低启动器版本码，低于此值不加载。
	MinVersionCode int `json:"minVersionCode"`
	// NeedNetwork 表示需要网络权限。
	NeedNetwork bool `json:"needNetwork"`
	// NeedPlayerData 表示需要读取玩家数据（存档、模组、日志）。
	NeedPlayerData bool `json:"needPlayerData"`
	// NeedExecute 表示需要执行外部程序。
	NeedExecute bool `json:"needExecute"`
	// Runtime 是运行时类型，默认 js。
	Runtime string `json:"runtime"`
	// Permissions 是声明的权限列表。
	Permissions []string `json:"permissions"`
	// Titlebar 表示是否在标题栏显示入口。
	Titlebar bool `json:"titlebar"`
	// TitlebarText 是标题栏显示的文字。
	TitlebarText string `json:"titlebarText"`
	// TitlebarIcon 是标题栏图标。
	TitlebarIcon string `json:"titlebarIcon"`
}

// Valid 判断清单是否可用。
func (m *Manifest) Valid() bool {
	return strings.TrimSpace(m.ID) != "" &&
		strings.TrimSpace(m.Name) != "" &&
		strings.TrimSpace(m.Version) != ""
}

// EntryPoint 返回插件的权限说明，供界面直接展示给用户看。
func (m *Manifest) PermissionList() []string {
	out := make([]string, 0, len(m.Permissions)+3)
	out = append(out, m.Permissions...)
	if m.NeedNetwork {
		out = append(out, "network")
	}
	if m.NeedPlayerData {
		out = append(out, "player-data")
	}
	if m.NeedExecute {
		out = append(out, "execute")
	}
	if len(out) == 0 {
		out = append(out, "无（仅显示界面）")
	}
	return out
}

// Plugin 是一个已扫描到的插件。
type Plugin struct {
	Manifest Manifest `json:"manifest"`
	// Directory 是插件目录。
	Directory string `json:"directory"`
	// EntryPath 是入口界面路径。
	EntryPath string `json:"entryPath"`
	// IconPath 是图标路径。
	IconPath string `json:"iconPath"`
	// Enabled 是否启用。
	Enabled bool `json:"enabled"`
	// FailureReason 是加载失败原因，空表示正常。
	FailureReason string `json:"failureReason"`
	// ID / Name / Version 直接摊平，方便前端展示。
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Dir 返回插件根目录。
func Dir(base string) string {
	return filepath.Join(base, "Plugins")
}

// Scan 扫描插件目录，返回全部插件。
//
// 单个插件加载失败只标记 FailureReason，不影响其它插件——这是原版的失败隔离要求。
func Scan(base string) []Plugin {
	root := Dir(base)
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil
	}

	out := make([]Plugin, 0, len(ents))
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		mPath := filepath.Join(dir, ManifestName)
		raw, err := os.ReadFile(mPath)
		if err != nil {
			// 没有清单的目录不算插件，静默跳过
			continue
		}
		var m Manifest
		p := Plugin{Directory: dir, Enabled: true}
		if err := json.Unmarshal(raw, &m); err != nil {
			p.FailureReason = "清单解析失败：" + err.Error()
			p.Name = e.Name()
			out = append(out, p)
			continue
		}
		if !m.Valid() {
			p.FailureReason = "清单缺少必填字段（id / name / version）"
			p.Name = m.Name
			if p.Name == "" {
				p.Name = e.Name()
			}
			out = append(out, p)
			continue
		}
		if m.Entry == "" {
			m.Entry = "main.xaml"
		}
		p.Manifest = m
		p.ID = m.ID
		p.Name = m.Name
		p.Version = m.Version
		p.EntryPath = filepath.Join(dir, m.Entry)
		if _, err := os.Stat(p.EntryPath); err != nil {
			p.FailureReason = "入口文件缺失：" + m.Entry
		}
		if m.Icon != "" {
			ip := filepath.Join(dir, m.Icon)
			if _, err := os.Stat(ip); err == nil {
				p.IconPath = ip
			}
		}
		out = append(out, p)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].FailureReason == "" && out[j].FailureReason != "" {
			return true
		}
		if out[i].FailureReason != "" && out[j].FailureReason == "" {
			return false
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// SetEnabled 启用或停用插件。
//
// 停用方式与原版一致：重命名为 .disabled 后缀，不删除文件。
func SetEnabled(base, id string, enabled bool) error {
	for _, p := range Scan(base) {
		if p.ID != id {
			continue
		}
		marker := filepath.Join(p.Directory, ".disabled")
		if enabled {
			if _, err := os.Stat(marker); err == nil {
				if err := os.Remove(marker); err != nil {
					return err
				}
			}
			return nil
		}
		if _, err := os.Stat(marker); err == nil {
			return nil
		}
		return os.WriteFile(marker, []byte("disabled by user\n"), 0o644)
	}
	return fmt.Errorf("找不到插件 %s", id)
}

// IsEnabled 判断插件是否处于启用状态。
func IsEnabled(base, id string) bool {
	for _, p := range Scan(base) {
		if p.ID != id {
			continue
		}
		_, err := os.Stat(filepath.Join(p.Directory, ".disabled"))
		return err != nil
	}
	return false
}

// Remove 删除插件目录。
func Remove(base, id string) error {
	for _, p := range Scan(base) {
		if p.ID == id {
			return os.RemoveAll(p.Directory)
		}
	}
	return fmt.Errorf("找不到插件 %s", id)
}

// CreateScaffold 生成一份可直接运行的插件骨架。
//
// 对应原版的「新建插件骨架」：plugin.json 清单 + main.xaml 界面 + config.xaml 配置页。
func CreateScaffold(base, id, name string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		id = "com.example.demo"
	}
	if name == "" {
		name = "示例插件"
	}
	dir := filepath.Join(Dir(base), id)
	if _, err := os.Stat(dir); err == nil {
		return "", fmt.Errorf("插件 %s 已存在", id)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	manifest := Manifest{
		ID:             id,
		Name:           name,
		Version:        "1.0.0",
		Author:         "你",
		Description:    "这是一个可直接运行的示例，改 main.xaml 就能看到效果",
		Entry:          "main.xaml",
		Icon:           "icon.png",
		ConfigPage:     "config.xaml",
		Category:       "示例",
		MinVersionCode: 100,
	}
	mRaw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, ManifestName), mRaw, 0o644); err != nil {
		return "", err
	}

	// 入口界面：声明式描述，结构对齐原版的 MyCard + StackPanel
	main := `<plugin title="示例插件">
  <card title="示例插件">
    <stack margin="25,38,25,15">
      <text size="15" weight="bold">插件加载成功！</text>
      <text wrap="true" color="gray3" margin="0,8,0,0">改这个文件（main.xaml）再点「重新扫描」就能看到效果。</text>
    </stack>
  </card>
</plugin>
`
	if err := os.WriteFile(filepath.Join(dir, "main.xaml"), []byte(main), 0o644); err != nil {
		return "", err
	}

	cfg := `<plugin title="示例设置页">
  <card title="示例设置页">
    <stack margin="20,32,20,14">
      <text wrap="true">这是插件自己的配置界面。</text>
      <checkbox text="启用某个功能" margin="0,10,0,0" />
    </stack>
  </card>
</plugin>
`
	if err := os.WriteFile(filepath.Join(dir, "config.xaml"), []byte(cfg), 0o644); err != nil {
		return "", err
	}

	readme := `# ` + name + `

- ` + ManifestName + ` —— 插件清单
- main.xaml —— 入口界面
- config.xaml —— 配置界面

改完文件后回到「已安装」点「重新扫描」即可看到效果。
`
	_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte(readme), 0o644)

	return dir, nil
}

// ReadEntry 读取插件入口界面内容。
func ReadEntry(base, id string) (string, error) {
	for _, p := range Scan(base) {
		if p.ID != id {
			continue
		}
		if p.FailureReason != "" {
			return "", fmt.Errorf("%s", p.FailureReason)
		}
		raw, err := os.ReadFile(p.EntryPath)
		if err != nil {
			return "", err
		}
		return string(raw), nil
	}
	return "", fmt.Errorf("找不到插件 %s", id)
}

// ImportArchive 从 zip 归档导入插件。
//
// 插件以目录形式存在，这里把归档结构展开成目录。
// 归档里可以带一层顶层目录（常见于 GitHub 打包），会自动识别。
func ImportArchive(base, archivePath string, raw []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", fmt.Errorf("不是有效的压缩包：%w", err)
	}

	// 找出顶层目录（如果整个包都在同一个目录下）
	top := ""
	for _, f := range zr.File {
		name := filepath.ToSlash(f.Name)
		if name == "" || strings.HasSuffix(name, "/") {
			continue
		}
		if i := strings.Index(name, "/"); i > 0 {
			d := name[:i]
			if top == "" {
				top = d
			} else if top != d {
				top = "" // 有多个顶层目录，按原样解
				break
			}
		} else {
			top = "" // 顶层就是文件
			break
		}
	}

	root := Dir(base)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(root, "imported-"+fmt.Sprintf("%d", time.Now().UnixNano()))
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", err
	}

	for _, f := range zr.File {
		name := filepath.ToSlash(f.Name)
		if top != "" {
			if !strings.HasPrefix(name, top+"/") {
				continue
			}
			name = strings.TrimPrefix(name, top+"/")
		}
		if name == "" {
			continue
		}
		// 阻断路径穿越
		target := filepath.Join(dest, filepath.FromSlash(name))
		rel, err := filepath.Rel(dest, target)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(target, 0o755)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", err
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			rc.Close()
			return "", err
		}
		_, cerr := io.Copy(out, rc)
		rc.Close()
		out.Close()
		if cerr != nil {
			return "", cerr
		}
	}
	return dest, nil
}
