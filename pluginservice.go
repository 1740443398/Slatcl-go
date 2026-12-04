// 插件服务：扫描 PCL 插件目录、启停、删除、生成骨架、读取入口界面。
//
// 与服务端插件（ServerService 里的 plugins 目录）是两套东西：
// 这里管理的是启动器自身的插件生态，对应原版的 PCL\Plugins。
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"slatcl-go/internal/pclplugin"
)

// PluginService 管理 PCL 插件生态。
type PluginService struct {
	app *application.App
}

// Scan 扫描已安装插件。
//
// 单个插件加载失败只标记失败原因，不影响其它插件（原版的失败隔离要求）。
func (s *PluginService) Scan() []pclplugin.Plugin {
	return pclplugin.Scan(baseDir())
}

// SetEnabled 启用或停用插件。
func (s *PluginService) SetEnabled(id string, enabled bool) error {
	return pclplugin.SetEnabled(baseDir(), id, enabled)
}

// Remove 删除插件。
func (s *PluginService) Remove(id string) error {
	return pclplugin.Remove(baseDir(), id)
}

// CreateScaffold 生成一份可直接运行的插件骨架。
func (s *PluginService) CreateScaffold(id, name string) (string, error) {
	return pclplugin.CreateScaffold(baseDir(), id, name)
}

// ReadEntry 读取插件入口界面内容。
func (s *PluginService) ReadEntry(id string) (string, error) {
	return pclplugin.ReadEntry(baseDir(), id)
}

// OpenFolder 打开插件目录。
func (s *PluginService) OpenFolder() {
	dir := pclplugin.Dir(baseDir())
	_ = os.MkdirAll(dir, 0o755)
	openFolder(dir)
}

// WriteEntry 写入插件入口界面内容。
//
// 允许插件自己或用户在编辑器里改 main.xaml，改完重新扫描即可生效。
func (s *PluginService) WriteEntry(id, content string) error {
	for _, p := range pclplugin.Scan(baseDir()) {
		if p.ID != id {
			continue
		}
		if p.EntryPath == "" {
			return fmt.Errorf("插件 %s 没有入口文件", id)
		}
		return os.WriteFile(p.EntryPath, []byte(content), 0o644)
	}
	return fmt.Errorf("找不到插件 %s", id)
}

// ImportFromJar 从 jar 文件里导入插件。
//
// 插件以目录形式存在，这里把 zip 结构展开成目录。
func (s *PluginService) ImportFromJar(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return pclplugin.ImportArchive(baseDir(), path, raw)
}

// openFolder 用系统默认程序打开目录。
func openFolder(dir string) {
	cmd := exec.Command("explorer.exe", filepath.Clean(dir))
	_ = cmd.Start()
}
