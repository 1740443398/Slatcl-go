// 资源 Tab 的服务入口：资源扫描与增删、备份还原点、实例、投影预览。
// 投影的预览图与体素数据都走共享内存总线，不进 IPC。
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"slatcl-go/internal/assetbus"
	"slatcl-go/internal/minecraft"
	"slatcl-go/internal/resource"
	"slatcl-go/internal/schematic"
	"slatcl-go/internal/settings"
)

// ResourceService 管理游戏目录里的全部资源。
type ResourceService struct {
	app   *application.App
	bus   *assetbus.Bus
	store *settings.Store

	mu    sync.Mutex
	cache map[string]*schematic.Loaded
}

// SchematicView 是投影解析后交给界面的东西。
type SchematicView struct {
	Path      string              `json:"path"`
	Name      string              `json:"name"`
	Format    string              `json:"format"`
	Size      [3]int              `json:"size"`
	Blocks    int                 `json:"blocks"`
	Regions   int                 `json:"regions"`
	Truncated bool                `json:"truncated"`
	Palette   []schematic.Palette `json:"palette"`
	PNG       string              `json:"png"`
	Surface   string              `json:"surface"`
}

// Scan 按类别列出资源。
func (s *ResourceService) Scan(kind string) []resource.Item {
	return resource.Scan(s.gameDir(), kind)
}

// Toggle 启用/禁用某项资源。
func (s *ResourceService) Toggle(path string) (bool, error) {
	return resource.Toggle(path)
}

// Delete 删除选中资源。
func (s *ResourceService) Delete(paths []string) (int, []string) {
	return resource.Delete(paths)
}

// Install 选文件并拷进对应目录。
func (s *ResourceService) Install(kind string) ([]string, error) {
	pattern := "*.jar"
	switch kind {
	case resource.KindPacks, resource.KindShaders:
		pattern = "*.zip"
	case resource.KindSchematics:
		pattern = "*.litematic;*.schem;*.nbt"
	case resource.KindSaves:
		return nil, fmt.Errorf("存档请直接解压到 saves 目录")
	}
	dlg := s.app.Dialog.OpenFile()
	dlg.SetOptions(&application.OpenFileDialogOptions{
		Title:                   "选择要安装的文件",
		AllowsMultipleSelection: true,
		CanChooseFiles:          true,
		Filters:                 []application.FileFilter{{DisplayName: "资源文件", Pattern: pattern}},
	})
	files, err := dlg.PromptForMultipleSelection()
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("已取消")
	}
	return resource.Install(s.gameDir(), kind, files)
}

// OpenFolder 在资源管理器里打开。
func (s *ResourceService) OpenFolder(path string) {
	if path == "" {
		return
	}
	if st, err := os.Stat(path); err != nil || !st.IsDir() {
		path = filepath.Dir(path)
	}
	cmd := exec.Command("explorer", path)
	cmd.SysProcAttr = hiddenSysProc()
	_ = cmd.Start()
}

// Reveal 选中文件。
func (s *ResourceService) Reveal(path string) {
	cmd := exec.Command("explorer", "/select,"+path)
	cmd.SysProcAttr = hiddenSysProc()
	_ = cmd.Start()
}

// ---- 备份与还原点 ----

// Backups 列出全部备份。
func (s *ResourceService) Backups() []resource.Backup {
	return resource.Backups(s.gameDir())
}

// BackupWorld 手动备份一个存档。
func (s *ResourceService) BackupWorld(saveName string) (*resource.Backup, error) {
	if saveName == "" {
		return nil, fmt.Errorf("没有指定存档")
	}
	return resource.BackupWorld(s.gameDir(), saveName)
}

// Snapshot 保存环境还原点。
func (s *ResourceService) Snapshot(label string) (*resource.Backup, error) {
	return resource.Snapshot(s.gameDir(), label)
}

// Restore 还原备份。
func (s *ResourceService) Restore(path string) error {
	if path == "" {
		return fmt.Errorf("没有指定备份")
	}
	return resource.Restore(s.gameDir(), path, "")
}

// DeleteBackups 删除备份文件。
func (s *ResourceService) DeleteBackups(paths []string) int {
	return resource.DeleteBackup(paths)
}

// ---- 实例 ----

// Instances 列出隔离实例。
func (s *ResourceService) Instances() []resource.Instance {
	return resource.Instances(s.gameDir())
}

// CreateInstance 以现有版本建实例。
func (s *ResourceService) CreateInstance(name, versionID string) (*resource.Instance, error) {
	return resource.CreateInstance(s.gameDir(), name, versionID)
}

// DeleteInstance 删除实例。
func (s *ResourceService) DeleteInstance(name string) error {
	return resource.DeleteInstance(s.gameDir(), name)
}

// ---- 投影 ----

// SchematicList 列出可用的投影文件。
func (s *ResourceService) SchematicList() []resource.Item {
	return resource.Scan(s.gameDir(), resource.KindSchematics)
}

// PickSchematic 选一个投影文件（可以选游戏目录之外的）。
func (s *ResourceService) PickSchematic() (string, error) {
	dlg := s.app.Dialog.OpenFile()
	dlg.SetOptions(&application.OpenFileDialogOptions{
		Title:   "选择投影文件",
		Filters: []application.FileFilter{{DisplayName: "投影文件", Pattern: "*.litematic;*.schem;*.nbt;*.schematic"}},
	})
	path, err := dlg.PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	return path, nil
}

// OpenSchematic 解析投影并返回预览资源地址。
func (s *ResourceService) OpenSchematic(path string, pngSize int) (*SchematicView, error) {
	if path == "" {
		return nil, fmt.Errorf("没有选择文件")
	}
	key := path
	s.mu.Lock()
	l, ok := s.cache[key]
	s.mu.Unlock()

	if !ok {
		var err error
		l, err = schematic.Open(path)
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		if s.cache == nil {
			s.cache = map[string]*schematic.Loaded{}
		}
		// 只留最近 6 个，投影文件解析结果可能不小
		if len(s.cache) > 6 {
			s.cache = map[string]*schematic.Loaded{}
		}
		s.cache[key] = l
		s.mu.Unlock()
	}

	png, err := l.PNG(pngSize)
	if err != nil {
		return nil, err
	}
	view := &SchematicView{
		Path: l.Path, Name: l.Name, Format: l.Format, Size: l.Size,
		Blocks: l.Blocks, Regions: l.Regions, Truncated: l.Truncated, Palette: l.Palette,
		PNG: s.bus.Publish(png, "image/png", l.Name+".png"),
	}
	if url, err := s.bus.PublishJSON(l.Surface()); err == nil {
		view.Surface = url
	}
	return view, nil
}

// DropSchematic 主动释放缓存（切换页面时调用）。
func (s *ResourceService) DropSchematic(path string) {
	s.mu.Lock()
	if l, ok := s.cache[path]; ok {
		delete(s.cache, path)
		_ = l
	}
	s.mu.Unlock()
}

func (s *ResourceService) gameDir() string {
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
