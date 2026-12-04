// Package modmgr 管理版本级的 Mod 列表：回收站、依赖检查、版本独立设置。
//
// 对应 net 版的 PageInstanceMod（Mod 管理）、MyLocalModItem（单项操作）
// 与 PageInstanceSetup（版本独立设置）。
package modmgr

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Mod 是一个 Mod 文件的元信息。
type Mod struct {
	Name     string            `json:"name"`
	File     string            `json:"file"`
	Path     string            `json:"path"`
	Size     int64             `json:"size"`
	ModTime  time.Time         `json:"modTime"`
	Enabled  bool              `json:"enabled"`
	Version  string            `json:"version"`
	Loader   string            `json:"loader"`
	MCVer    string            `json:"mcVer"`
	Deps     []string          `json:"deps"`
	DepOf    []string          `json:"depOf"`
	Extra    map[string]string `json:"extra"`
	Missing  bool              `json:"missing"`
	Broken   bool              `json:"broken"`
	BreakWhy string            `json:"breakWhy"`
}

// RecycleEntry 是回收站里的一条记录。
type RecycleEntry struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Origin  string    `json:"origin"`
	Path    string    `json:"path"`
	Size    int64     `json:"size"`
	Time    time.Time `json:"time"`
	Restore string    `json:"restore"`
}

// DepIssue 是一条依赖检查结论。
type DepIssue struct {
	Mod      string `json:"mod"`
	Kind     string `json:"kind"` // missing / broken / version
	Requires string `json:"requires"`
	Advice   string `json:"advice"`
}

// ---- Mod 列表 ----

// jarNameRe 从文件名里粗略提取 Mod 名。
var jarNameRe = regexp.MustCompile(`(?i)-(\d+\.\d+[\w.\-+]*)\.jar$`)

// modMeta 是 jar 内 fabric.mod.json / META-INF/mods.toml 的最小结构。
type modMeta struct {
	ID        string   `json:"id"`
	Version   string   `json:"version"`
	Loaders   []string `json:"loader"`
	Minecraft string   `json:"minecraft"`
	Depends   []string `json:"depends"`
}

func readJarMeta(path string) (modMeta, map[string]string) {
	m := modMeta{}
	extra := map[string]string{}
	f, err := zip.OpenReader(path)
	if err != nil {
		return m, extra
	}
	defer f.Close()
	for _, zf := range f.File {
		lower := strings.ToLower(zf.Name)
		switch {
		case lower == "fabric.mod.json":
			readZipJSON(zf, &m)
		case lower == "quilt.mod.json":
			readZipJSON(zf, &m)
		case lower == "meta-inf/mods.toml":
			readModsToml(zf, &m, extra)
		case lower == "meta-inf/neoforge.mods.toml":
			readModsToml(zf, &m, extra)
		case lower == "meta-inf/mcmod.info":
			readLegacyInfo(zf, extra)
		}
	}
	return m, extra
}

func readZipJSON(zf *zip.File, out any) {
	rc, err := zf.Open()
	if err != nil {
		return
	}
	defer rc.Close()
	raw, err := io.ReadAll(io.LimitReader(rc, 1<<20))
	if err != nil {
		return
	}
	_ = json.Unmarshal(raw, out)
}

// readModsToml 解析 Forge 系的 mods.toml，只取名字与依赖。
func readModsToml(zf *zip.File, out *modMeta, extra map[string]string) {
	rc, err := zf.Open()
	if err != nil {
		return
	}
	defer rc.Close()
	raw, err := io.ReadAll(io.LimitReader(rc, 1<<20))
	if err != nil {
		return
	}
	s := string(raw)
	if i := strings.Index(s, "[[mods]]"); i >= 0 {
		s = s[i:]
	}
	for _, line := range strings.Split(s, "\n") {
		l := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(l, "modId"):
			out.ID = tomlValue(l)
		case strings.HasPrefix(l, "version"):
			out.Version = tomlValue(l)
		case strings.HasPrefix(l, "loaderVersion"):
			out.Loaders = append(out.Loaders, tomlValue(l))
		case strings.HasPrefix(l, "mandatory"):
			if tomlValue(l) == "true" {
				out.Depends = append(out.Depends, "")
			}
		}
	}
	if out.ID == "" {
		out.ID = filepath.Base(zf.Name)
	}
	extra["格式"] = "Forge / NeoForge"
}

func readLegacyInfo(zf *zip.File, extra map[string]string) {
	rc, err := zf.Open()
	if err != nil {
		return
	}
	defer rc.Close()
	raw, err := io.ReadAll(io.LimitReader(rc, 1<<20))
	if err != nil {
		return
	}
	var info struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if json.Unmarshal(raw, &info) == nil {
		if info.Name != "" {
			extra["名称"] = info.Name
		}
		if info.Version != "" {
			extra["版本"] = info.Version
		}
	}
}

func tomlValue(line string) string {
	i := strings.Index(line, "=")
	if i < 0 {
		return ""
	}
	v := strings.TrimSpace(line[i+1:])
	v = strings.Trim(v, `"'`)
	return v
}

// List 列出某版本目录下的 Mod。
func List(versionDir string) []Mod {
	out := []Mod{}
	modsDir := filepath.Join(versionDir, "mods")
	ents, err := os.ReadDir(modsDir)
	if err != nil {
		return out
	}
	for _, e := range ents {
		name := e.Name()
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, ".") || strings.HasPrefix(lower, "_") {
			continue
		}
		disabled := strings.HasSuffix(lower, ".disabled")
		// 判扩展名时先去掉 .disabled，否则被禁用的 Mod 会在这一步被丢掉
		extLower := lower
		if disabled {
			extLower = strings.TrimSuffix(lower, ".disabled")
		}
		if !strings.HasSuffix(extLower, ".jar") && !strings.HasSuffix(extLower, ".zip") {
			continue
		}
		full := filepath.Join(modsDir, name)
		st, err := os.Stat(full)
		if err != nil {
			continue
		}
		m := Mod{
			Name: name, File: name, Path: full, Size: st.Size(),
			ModTime: st.ModTime(), Enabled: !disabled,
			Extra: map[string]string{},
		}
		base := strings.TrimSuffix(name, filepath.Ext(name))
		if disabled {
			base = strings.TrimSuffix(base, ".disabled")
		}
		if mm := jarNameRe.FindStringSubmatch(base); len(mm) == 2 {
			m.Version = mm[1]
			m.Name = strings.TrimSuffix(base, "-"+mm[1])
		} else {
			m.Name = base
		}
		meta, extra := readJarMeta(full)
		if meta.ID != "" {
			m.Name = meta.ID
		}
		if meta.Version != "" {
			m.Version = meta.Version
		}
		if len(meta.Loaders) > 0 {
			m.Loader = meta.Loaders[0]
		}
		m.MCVer = meta.Minecraft
		m.Deps = meta.Depends
		for k, v := range extra {
			m.Extra[k] = v
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// Disabled 列出被禁用的 Mod（文件名带 .disabled）。
func Disabled(versionDir string) []Mod {
	out := []Mod{}
	for _, m := range List(versionDir) {
		if !m.Enabled {
			out = append(out, m)
		}
	}
	return out
}

// ---- 启停 / 删除 ----

// Enable 启用一个 Mod。
func Enable(path string) error {
	lower := strings.ToLower(path)
	if !strings.HasSuffix(lower, ".disabled") {
		return nil
	}
	return os.Rename(path, strings.TrimSuffix(path, filepath.Ext(path)))
}

// Disable 禁用一个 Mod。
func Disable(path string) error {
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, ".disabled") {
		return nil
	}
	return os.Rename(path, path+".disabled")
}

// ---- 回收站 ----

// recycleDir 是回收站根目录。
func recycleDir(versionDir string) string {
	return filepath.Join(versionDir, ".slatcl-recycle")
}

// MoveToRecycle 把一批文件移入回收站，返回实际移入的数量。
func MoveToRecycle(versionDir string, paths []string) (int, []string) {
	dir := recycleDir(versionDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, []string{err.Error()}
	}
	n := 0
	fails := []string{}
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			fails = append(fails, filepath.Base(p)+"：文件不存在")
			continue
		}
		id := fmt.Sprintf("%d_%s", time.Now().UnixNano(), filepath.Base(p))
		dst := filepath.Join(dir, id)
		if err := os.Rename(p, dst); err != nil {
			fails = append(fails, filepath.Base(p)+"："+err.Error())
			continue
		}
		_ = st
		n++
	}
	return n, fails
}

// RecycleList 列出回收站内容。
func RecycleList(versionDir string) []RecycleEntry {
	out := []RecycleEntry{}
	ents, err := os.ReadDir(recycleDir(versionDir))
	if err != nil {
		return out
	}
	for _, e := range ents {
		full := filepath.Join(recycleDir(versionDir), e.Name())
		st, err := os.Stat(full)
		if err != nil {
			continue
		}
		// id_原名 → 拆回来
		raw := e.Name()
		origin := raw
		if i := strings.Index(raw, "_"); i > 0 {
			origin = raw[i+1:]
		}
		out = append(out, RecycleEntry{
			ID: raw, Name: origin, Origin: origin, Path: full,
			Size: st.Size(), Time: st.ModTime(), Restore: filepath.Join(versionDir, "mods", origin),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out
}

// Restore 从回收站还原一个文件。
func Restore(versionDir, id string) (bool, error) {
	dir := recycleDir(versionDir)
	src := filepath.Join(dir, id)
	st, err := os.Stat(src)
	if err != nil {
		return false, err
	}
	_ = st
	origin := id
	if i := strings.Index(id, "_"); i > 0 {
		origin = id[i+1:]
	}
	dst := filepath.Join(versionDir, "mods", origin)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false, err
	}
	if err := os.Rename(src, dst); err != nil {
		return false, err
	}
	return true, nil
}

// Purge 彻底删除回收站里的一项。
func Purge(versionDir, id string) error {
	return os.RemoveAll(filepath.Join(recycleDir(versionDir), id))
}

// ClearRecycle 清空回收站，返回删除数量。
func ClearRecycle(versionDir string) int {
	dir := recycleDir(versionDir)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range ents {
		if os.RemoveAll(filepath.Join(dir, e.Name())) == nil {
			n++
		}
	}
	return n
}

// ---- 依赖检查 ----

// CheckDeps 检查已装 Mod 的前置是否齐全。
func CheckDeps(versionDir string) []DepIssue {
	mods := List(versionDir)
	issues := []DepIssue{}
	byID := map[string]Mod{}
	for _, m := range mods {
		if m.Enabled {
			byID[strings.ToLower(m.Name)] = m
		}
	}
	for _, m := range mods {
		if !m.Enabled {
			continue
		}
		for _, d := range m.Deps {
			d = strings.TrimSpace(d)
			if d == "" {
				continue
			}
			key := strings.ToLower(d)
			if _, ok := byID[key]; ok {
				continue
			}
			// 前缀匹配也算命中
			hit := false
			for id := range byID {
				if strings.HasPrefix(id, key) || strings.Contains(id, key) {
					hit = true
					break
				}
			}
			if hit {
				continue
			}
			issues = append(issues, DepIssue{
				Mod: m.Name, Kind: "missing", Requires: d,
				Advice: "缺少前置 " + d + "，装上才能正常启动",
			})
		}
	}
	return issues
}
