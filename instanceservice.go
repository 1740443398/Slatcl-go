// 版本管理服务：对应 net 版的 PageInstance 体系。
//
// net 版有四个子页：概览、设置、Mod 管理、导出。
// 这里是同一个服务的四个入口，前端按子页调用对应方法。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"slatcl-go/internal/modmgr"
	"slatcl-go/internal/resource"
	"slatcl-go/internal/settings"
)

// InstanceService 管理单个 Minecraft 版本。
type InstanceService struct {
	store *settings.Store
}

// VersionOverview 是「概览」子页的数据。
type VersionOverview struct {
	ID       string   `json:"id"`
	Path     string   `json:"path"`
	Exists   bool     `json:"exists"`
	Icon     string   `json:"icon"`
	ShowType string   `json:"showType"`
	Hidden   bool     `json:"hidden"`
	Starred  bool     `json:"starred"`
	Desc     string   `json:"desc"`
	ModCount int      `json:"modCount"`
	TotalMB  int64    `json:"totalMB"`
	Folders  []string `json:"folders"`
	Files    []string `json:"files"`
}

// FolderLink 是一个快捷方式。
type FolderLink struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}

// Overview 取版本的概览信息。
func (s *InstanceService) Overview(versionID string) VersionOverview {
	gd := s.gameDir()
	dir := filepath.Join(gd, "versions", versionID)
	ov := VersionOverview{ID: versionID, Path: dir, Icon: "auto", ShowType: "auto"}
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		ov.Exists = true
	}
	key := "Instance." + versionID + "."
	ov.Icon = s.store.GetDefault(key+"Icon", "auto")
	ov.ShowType = s.store.GetDefault(key+"ShowType", "auto")
	ov.Desc = s.store.Get(key + "Desc")
	ov.Starred = s.store.Get(key+"Starred") == "1"
	ov.Hidden = ov.ShowType == "hidden"

	mods := modmgr.List(dir)
	ov.ModCount = len(mods)
	for _, m := range mods {
		ov.TotalMB += m.Size / 1024 / 1024
	}
	ov.Folders = []string{"版本文件夹", "存档文件夹", "Mod 文件夹", "截图文件夹"}
	ov.Files = []string{"导出启动脚本", "补全文件", "检查 Mod 更新"}
	return ov
}

// FolderPath 取某个快捷方式的真实路径。
func (s *InstanceService) FolderPath(versionID, kind string) string {
	gd := s.gameDir()
	dir := filepath.Join(gd, "versions", versionID)
	switch kind {
	case "version":
		return dir
	case "saves":
		return filepath.Join(dir, "saves")
	case "mods":
		return filepath.Join(dir, "mods")
	case "screenshots":
		return filepath.Join(dir, "screenshots")
	}
	return dir
}

// SetOverview 保存概览里的个性化项。
func (s *InstanceService) SetOverview(versionID, icon, showType, desc string) {
	key := "Instance." + versionID + "."
	s.store.Set(key+"Icon", icon)
	s.store.Set(key+"ShowType", showType)
	s.store.Set(key+"Desc", desc)
}

// ToggleStar 收藏/取消收藏。
func (s *InstanceService) ToggleStar(versionID string) bool {
	key := "Instance." + versionID + ".Starred"
	next := "1"
	if s.store.Get(key) == "1" {
		next = ""
	}
	s.store.Set(key, next)
	return next == "1"
}

// DeleteVersion 删除版本目录。
func (s *InstanceService) DeleteVersion(versionID string) error {
	gd := s.gameDir()
	dir := filepath.Join(gd, "versions", versionID)
	if dir == gd {
		return fmt.Errorf("路径不合法")
	}
	return os.RemoveAll(dir)
}

// ---- 版本独立设置 ----

// InstanceSettings 是一个版本的独立设置。
type InstanceSettings struct {
	VersionID     string `json:"versionId"`
	Title         string `json:"title"`
	Info          string `json:"info"`
	JavaPath      string `json:"javaPath"`
	JavaMode      string `json:"javaMode"`
	RamType       string `json:"ramType"`
	RamCustom     int    `json:"ramCustom"`
	RamOptimize   string `json:"ramOptimize"`
	ServerLogin   string `json:"serverLogin"`
	ServerEnter   string `json:"serverEnter"`
	JvmArgs       string `json:"jvmArgs"`
	GameArgs      string `json:"gameArgs"`
	PreRun        string `json:"preRun"`
	GC            string `json:"gc"`
	WaitPreRun    bool   `json:"waitPreRun"`
	DisableModUpd bool   `json:"disableModUpdate"`
	DisableAssets bool   `json:"disableAssets"`
	DisableJLW    bool   `json:"disableJLW"`
	DisableUnsafe bool   `json:"disableUnsafe"`
	OfflineSkin   string `json:"offlineSkin"`
	CustomSkin    bool   `json:"customSkin"`
	SkinServer    string `json:"skinServer"`
}

// InstanceSettingsOf 读出版本独立设置。
func (s *InstanceService) InstanceSettingsOf(versionID string) InstanceSettings {
	st := InstanceSettings{VersionID: versionID, RamType: "global", RamOptimize: "global", JavaMode: "auto"}
	raw := s.store.Get("InstanceSettings." + versionID)
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &st)
		st.VersionID = versionID
	}
	return st
}

// SaveInstanceSettings 保存版本独立设置。
func (s *InstanceService) SaveInstanceSettings(st InstanceSettings) error {
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return s.store.Set("InstanceSettings."+st.VersionID, string(raw))
}

// ---- Mod 管理 ----

// Mods 列出版本下的 Mod。
func (s *InstanceService) Mods(versionID string) []modmgr.Mod {
	return modmgr.List(s.versionDir(versionID))
}

// DisabledMods 列出版本下被禁用的 Mod。
func (s *InstanceService) DisabledMods(versionID string) []modmgr.Mod {
	return modmgr.Disabled(s.versionDir(versionID))
}

// ToggleMod 启用/禁用一个 Mod。
func (s *InstanceService) ToggleMod(path string) (bool, error) {
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, ".disabled") {
		if err := modmgr.Enable(path); err != nil {
			return false, err
		}
		return true, nil
	}
	if err := modmgr.Disable(path); err != nil {
		return false, err
	}
	return false, nil
}

// DeleteMods 把一批 Mod 移入回收站。
func (s *InstanceService) DeleteMods(versionID string, paths []string) (int, []string) {
	return modmgr.MoveToRecycle(s.versionDir(versionID), paths)
}

// RecycleList 列出回收站。
func (s *InstanceService) RecycleList(versionID string) []modmgr.RecycleEntry {
	return modmgr.RecycleList(s.versionDir(versionID))
}

// RestoreMod 从回收站还原。
func (s *InstanceService) RestoreMod(versionID, id string) (bool, error) {
	return modmgr.Restore(s.versionDir(versionID), id)
}

// PurgeMod 彻底删除回收站里的一项。
func (s *InstanceService) PurgeMod(versionID, id string) error {
	return modmgr.Purge(s.versionDir(versionID), id)
}

// ClearRecycle 清空回收站。
func (s *InstanceService) ClearRecycle(versionID string) int {
	return modmgr.ClearRecycle(s.versionDir(versionID))
}

// CheckDeps 检查已装 Mod 的前置是否齐全。
func (s *InstanceService) CheckDeps(versionID string) []modmgr.DepIssue {
	return modmgr.CheckDeps(s.versionDir(versionID))
}

// OpenModsFolder 打开 Mod 文件夹。
func (s *InstanceService) OpenModsFolder(versionID string) string {
	p := filepath.Join(s.versionDir(versionID), "mods")
	_ = os.MkdirAll(p, 0o755)
	return p
}

// ---- 导出 ----

// ExportOptions 是整合包导出的选项。
type ExportOptions struct {
	VersionID string `json:"versionId"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Basic     bool   `json:"basic"`
	Options   bool   `json:"options"`
	Mods      bool   `json:"mods"`
	Packs     bool   `json:"resourcePacks"`
	Shaders   bool   `json:"shaderPacks"`
	ShaderCfg bool   `json:"shaderPackSettings"`
	Saves     bool   `json:"saves"`
	Java      bool   `json:"java"`
	Pcl       bool   `json:"pcl"`
	PclCustom bool   `json:"pclCustom"`
	Include   bool   `json:"include"`
	Modrinth  bool   `json:"modrinth"`
}

// ExportResult 是导出结果。
type ExportResult struct {
	OK      bool   `json:"ok"`
	Path    string `json:"path"`
	Name    string `json:"name"`
	Files   int    `json:"files"`
	Bytes   int64  `json:"bytes"`
	Message string `json:"message"`
}

// Export 导出版本为整合包压缩包。
func (s *InstanceService) Export(opt ExportOptions) ExportResult {
	gd := s.gameDir()
	dir := s.versionDir(opt.VersionID)
	name := strings.TrimSpace(opt.Name)
	if name == "" {
		name = opt.VersionID
	}
	out := filepath.Join(gd, "导出", name+".zip")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return ExportResult{Message: err.Error()}
	}
	targets := map[string]string{}
	if opt.Mods {
		targets["mods"] = filepath.Join(dir, "mods")
	}
	if opt.Packs {
		targets["resourcepacks"] = filepath.Join(dir, "resourcepacks")
	}
	if opt.Shaders {
		targets["shaderpacks"] = filepath.Join(dir, "shaderpacks")
	}
	if opt.ShaderCfg {
		targets["shaderpacks-config"] = filepath.Join(dir, "shaderpacks-config")
	}
	if opt.Saves {
		targets["saves"] = filepath.Join(dir, "saves")
	}
	if opt.Options {
		for _, f := range []string{"options.txt", "optionsof.txt", "servers.dat"} {
			p := filepath.Join(dir, f)
			if _, err := os.Stat(p); err == nil {
				targets[f] = p
			}
		}
	}
	if opt.Java {
		targets["java-runtime"] = filepath.Join(dir, "java-runtime")
	}
	if opt.Pcl {
		targets["pcl"] = filepath.Join(dir, "PCL")
	}
	if opt.PclCustom {
		targets["pcl-custom"] = filepath.Join(dir, "PCL-Custom")
	}
	if opt.Basic {
		for _, sub := range []string{"config", "defaultconfigs", "scripts"} {
			p := filepath.Join(dir, sub)
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				targets[sub] = p
			}
		}
	}
	n, size, err := resource.ZipTo(out, targets)
	if err != nil {
		return ExportResult{Message: err.Error()}
	}
	return ExportResult{OK: true, Path: out, Name: name + ".zip", Files: n, Bytes: size, Message: "导出完成"}
}

// ---- 内部 ----

func (s *InstanceService) versionDir(versionID string) string {
	return filepath.Join(s.gameDir(), "versions", versionID)
}

func (s *InstanceService) gameDir() string {
	if s.store != nil {
		if v := s.store.Get("LastGameDir"); strings.TrimSpace(v) != "" {
			if st, err := os.Stat(v); err == nil && st.IsDir() {
				return v
			}
		}
	}
	return resource.DetectGameDir()
}
