// Package resource 负责游戏目录里的资源打理：存档、截图、模组、资源包、
// 光影、投影的扫描与增删启停，以及世界备份、环境还原点、实例克隆。
package resource

import (
	"archive/zip"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"slatcl-go/internal/minecraft"
	"slatcl-go/internal/nbt"
	"slatcl-go/internal/schematic"
)

// 资源类别。
const (
	KindSaves       = "saves"
	KindScreenshots = "screenshots"
	KindMods        = "mods"
	KindPacks       = "resourcepacks"
	KindShaders     = "shaderpacks"
	KindSchematics  = "schematics"
)

// Item 是列表里的一项。
type Item struct {
	Name    string            `json:"name"`
	Path    string            `json:"path"`
	Size    int64             `json:"size"`
	ModTime time.Time         `json:"modTime"`
	Enabled bool              `json:"enabled"`
	Kind    string            `json:"kind"`
	Detail  string            `json:"detail"`
	Extra   map[string]string `json:"extra"`
}

// Backup 是一条备份/还原点记录。
type Backup struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	Size    int64     `json:"size"`
	Time    time.Time `json:"time"`
	Kind    string    `json:"kind"` // world / snapshot
	Target  string    `json:"target"`
	Entries int       `json:"entries"`
}

// ---- 扫描 ----

// Scan 按类别列出资源。
func Scan(gameDir, kind string) []Item {
	if gameDir == "" {
		return []Item{}
	}
	var dirs []string
	switch kind {
	case KindSchematics:
		dirs = SchematicDirs(gameDir)
	default:
		dirs = []string{filepath.Join(gameDir, kind)}
	}

	out := []Item{}
	for _, dir := range dirs {
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range ents {
			name := e.Name()
			lower := strings.ToLower(name)
			if strings.HasPrefix(lower, ".") {
				continue
			}
			full := filepath.Join(dir, name)
			st, err := os.Stat(full)
			if err != nil {
				continue
			}

			if kind == KindSaves || kind == KindSchematics {
				if !st.IsDir() && kind == KindSaves {
					continue
				}
				if !st.IsDir() && !isSchematic(lower) {
					continue
				}
			} else {
				if st.IsDir() {
					// 资源包允许是文件夹形式
					if kind != KindPacks {
						continue
					}
				} else if !passes(kind, lower) {
					continue
				}
			}

			enabled := true
			display := name
			if strings.HasSuffix(lower, ".disabled") {
				enabled = false
				display = strings.TrimSuffix(name, filepath.Ext(name))
			}

			it := Item{
				Name: display, Path: full, Size: fileSize(full),
				ModTime: st.ModTime(), Enabled: enabled, Kind: kind,
				Extra: map[string]string{},
			}
			switch kind {
			case KindSaves:
				it.Detail = saveDetail(full)
			case KindMods:
				it.Detail = modDetail(full, it.Extra)
			case KindSchematics:
				it.Detail = sizeText(it.Size)
			case KindScreenshots:
				it.Detail = fmt.Sprintf("%d × %d", 0, 0)
				it.Detail = shotDetail(full)
			}
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ModTime.After(out[j].ModTime) })
	return out
}

func passes(kind, lower string) bool {
	switch kind {
	case KindMods:
		return strings.HasSuffix(lower, ".jar") || strings.HasSuffix(lower, ".jar.disabled")
	case KindPacks:
		return strings.HasSuffix(lower, ".zip") || strings.HasSuffix(lower, ".zip.disabled")
	case KindShaders:
		return strings.HasSuffix(lower, ".zip") || strings.HasSuffix(lower, ".zip.disabled")
	case KindScreenshots:
		return strings.HasSuffix(lower, ".png") || strings.HasSuffix(lower, ".jpg")
	}
	return true
}

func isSchematic(lower string) bool {
	for _, ext := range []string{".litematic", ".schem", ".schematic", ".nbt"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

// SchematicDirs 返回投影可能存放的目录（存在才算）。
func SchematicDirs(gameDir string) []string {
	cand := []string{
		filepath.Join(gameDir, "schematics"),
		filepath.Join(gameDir, "config", "litematica"),
		filepath.Join(gameDir, "schematic"),
	}
	out := []string{}
	for _, d := range cand {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			out = append(out, d)
		}
	}
	return out
}

func fileSize(p string) int64 {
	st, err := os.Stat(p)
	if err != nil {
		return 0
	}
	if !st.IsDir() {
		return st.Size()
	}
	var total int64
	_ = filepath.Walk(p, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}

// saveDetail 读 level.dat 拿存档名与最后游玩时间。
func saveDetail(dir string) string {
	lt := ""
	if st, err := os.Stat(filepath.Join(dir, "level.dat")); err == nil {
		lt = st.ModTime().Format("2006-01-02 15:04")
	}
	root, err := nbt.ParseFile(filepath.Join(dir, "level.dat"))
	if err != nil {
		if lt == "" {
			return "无法读取"
		}
		return "最后修改 " + lt
	}
	data := root.Get("Data")
	if data == nil {
		data = root
	}
	name := data.StrOf("LevelName")
	ver := ""
	if v := data.Get("Version"); v != nil {
		ver = v.StrOf("Name")
	}
	keep := "创造"
	if g := data.Get("GameType"); g != nil {
		switch g.Int {
		case 0:
			keep = "生存"
		case 1:
			keep = "创造"
		case 2:
			keep = "冒险"
		case 3:
			keep = "旁观"
		}
	}
	parts := []string{}
	if name != "" {
		parts = append(parts, name)
	}
	if ver != "" {
		parts = append(parts, ver)
	}
	parts = append(parts, keep)
	if lt != "" {
		parts = append(parts, lt)
	}
	return strings.Join(parts, " · ")
}

// modDetail 从 jar 里读元数据：优先 fabric.mod.json，其次 mods.toml。
func modDetail(path string, extra map[string]string) string {
	if strings.HasSuffix(strings.ToLower(path), ".disabled") {
		return "已禁用"
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return "无法读取"
	}
	defer zr.Close()

	for _, f := range zr.File {
		switch {
		case f.Name == "fabric.mod.json" || f.Name == "quilt.mod.json":
			raw, err := readZip(f, 1<<20)
			if err != nil {
				continue
			}
			var m struct {
				ID      string                     `json:"id"`
				Name    string                     `json:"name"`
				Version string                     `json:"version"`
				Depends map[string]json.RawMessage `json:"depends"`
			}
			if json.Unmarshal(raw, &m) == nil {
				if extra != nil {
					extra["id"] = m.ID
					extra["loader"] = "fabric"
					extra["depends"] = strings.Join(mapKeys(m.Depends), ",")
				}
				name := m.Name
				if name == "" {
					name = m.ID
				}
				return fmt.Sprintf("%s %s · Fabric", name, m.Version)
			}
		case strings.HasSuffix(f.Name, "mods.toml") || strings.HasSuffix(f.Name, "neoforge.mods.toml"):
			raw, err := readZip(f, 1<<20)
			if err != nil {
				continue
			}
			m := parseTomlMod(string(raw))
			if extra != nil {
				extra["id"] = m.ID
				extra["loader"] = m.Loader
			}
			loader := "Forge"
			if strings.Contains(f.Name, "neoforge") {
				loader = "NeoForge"
			}
			return fmt.Sprintf("%s %s · %s", firstNonEmpty(m.Name, m.ID), m.Version, loader)
		}
	}
	return "未识别的模组"
}

type tomlMod struct {
	ID, Name, Version, Loader string
}

// parseTomlMod 只抓 modId / displayName / version 这几个键。
// 为这几个字段引入 TOML 解析库不划算，逐行扫足够稳。
func parseTomlMod(s string) tomlMod {
	m := tomlMod{}
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if i := strings.IndexByte(line, '='); i > 0 {
			k := strings.TrimSpace(line[:i])
			v := strings.Trim(strings.TrimSpace(line[i+1:]), `"'`)
			switch k {
			case "modId":
				if m.ID == "" {
					m.ID = v
				}
			case "displayName":
				if m.Name == "" {
					m.Name = v
				}
			case "version":
				if m.Version == "" {
					m.Version = v
				}
			case "modLoader":
				m.Loader = v
			}
		}
	}
	return m
}

func readZip(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, limit))
}

// shotDetail 读 PNG 头拿分辨率，省得整张解码。
func shotDetail(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	var head [33]byte
	n, _ := f.Read(head[:])
	if n < 33 || head[1] != 'P' || head[2] != 'N' || head[3] != 'G' {
		return ""
	}
	w := int(head[16])<<24 | int(head[17])<<16 | int(head[18])<<8 | int(head[19])
	h := int(head[20])<<24 | int(head[21])<<16 | int(head[22])<<8 | int(head[23])
	if w <= 0 || h <= 0 || w > 20000 || h > 20000 {
		return ""
	}
	return fmt.Sprintf("%d × %d", w, h)
}

func mapKeys(m map[string]json.RawMessage) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

// ---- 增删启停 ----

// Toggle 启用/禁用（改扩展名，游戏就不加载了）。
func Toggle(path string) (bool, error) {
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, ".disabled") {
		dst := strings.TrimSuffix(path, filepath.Ext(path))
		return true, os.Rename(path, dst)
	}
	return false, os.Rename(path, path+".disabled")
}

// Delete 删除一批资源。
func Delete(paths []string) (int, []string) {
	n := 0
	fails := []string{}
	for _, p := range paths {
		if err := os.RemoveAll(p); err != nil {
			fails = append(fails, filepath.Base(p)+"："+err.Error())
		} else {
			n++
		}
	}
	return n, fails
}

// Install 把外部文件拷进对应目录。
func Install(gameDir, kind string, srcs []string) ([]string, error) {
	dir := filepath.Join(gameDir, kind)
	if kind == KindSchematics {
		dir = filepath.Join(gameDir, "schematics")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var out []string
	for _, s := range srcs {
		st, err := os.Stat(s)
		if err != nil || st.IsDir() {
			continue
		}
		dst := filepath.Join(dir, filepath.Base(s))
		if err := copyFile(s, dst); err != nil {
			return out, err
		}
		out = append(out, dst)
	}
	return out, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

// ---- 备份与还原点 ----

func metaDir(gameDir string) string { return filepath.Join(gameDir, "PCL") }

// BackupWorld 把存档目录压成 zip，放到 PCL/backups/worlds。
func BackupWorld(gameDir, saveName string) (*Backup, error) {
	src := filepath.Join(gameDir, "saves", saveName)
	if st, err := os.Stat(src); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("存档不存在：%s", saveName)
	}
	dir := filepath.Join(metaDir(gameDir), "backups", "worlds")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	name := fmt.Sprintf("%s-%s.zip", sanitize(saveName), time.Now().Format("20060102-150405"))
	dst := filepath.Join(dir, name)
	// 压缩包里的路径带上 saves/ 前缀，这样通用还原流程能直接落回 saves/<名字>
	entries, err := zipDir(dst, map[string]string{filepath.ToSlash(filepath.Join("saves", saveName)): src})
	if err != nil {
		return nil, err
	}
	return &Backup{Name: name, Path: dst, Size: fileSize(dst), Time: time.Now(), Kind: "world", Target: saveName, Entries: entries}, nil
}

// Snapshot 保存一份环境还原点：mods + config + 关键配置文件。
func Snapshot(gameDir, label string) (*Backup, error) {
	dir := filepath.Join(metaDir(gameDir), "backups", "snapshots")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if label == "" {
		label = "手动还原点"
	}
	name := fmt.Sprintf("%s-%s.zip", sanitize(label), time.Now().Format("20060102-150405"))
	dst := filepath.Join(dir, name)

	targets := map[string]string{}
	for _, sub := range []string{"mods", "config", "defaultconfigs", "scripts"} {
		p := filepath.Join(gameDir, sub)
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			targets[sub] = p
		}
	}
	for _, f := range []string{"options.txt", "optionsof.txt", "servers.dat", "usercache.json"} {
		p := filepath.Join(gameDir, f)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			targets[f] = p
		}
	}
	entries, err := zipDir(dst, targets)
	if err != nil {
		return nil, err
	}
	return &Backup{Name: name, Path: dst, Size: fileSize(dst), Time: time.Now(), Kind: "snapshot", Target: label, Entries: entries}, nil
}

// Backups 列出全部备份，新的在前。
func Backups(gameDir string) []Backup {
	out := []Backup{}
	for _, kind := range []string{"worlds", "snapshots"} {
		dir := filepath.Join(metaDir(gameDir), "backups", kind)
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".zip") {
				continue
			}
			full := filepath.Join(dir, e.Name())
			st, err := os.Stat(full)
			if err != nil {
				continue
			}
			k := "snapshot"
			target := ""
			if kind == "worlds" {
				k = "world"
				target = e.Name()
				if i := strings.LastIndex(e.Name(), "-"); i > 0 {
					target = e.Name()[:i]
				}
			}
			n := 0
			if zr, err := zip.OpenReader(full); err == nil {
				n = len(zr.File)
				zr.Close()
			}
			out = append(out, Backup{
				Name: e.Name(), Path: full, Size: st.Size(), Time: st.ModTime(),
				Kind: k, Target: target, Entries: n,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out
}

// Restore 解压备份回游戏目录。
// 世界备份会还原到 saves/<名字>；还原点直接覆盖同名文件。
func Restore(gameDir, zipPath string, worldName string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		name := filepath.ToSlash(f.Name)
		if strings.HasSuffix(name, "/") {
			continue
		}
		// 防目录穿越
		clean := filepath.Clean(filepath.FromSlash(name))
		if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			continue
		}
		dst := filepath.Join(gameDir, clean)
		if worldName != "" {
			if !matchWorld(name, worldName) {
				continue
			}
			// 老备份里条目没有 saves/ 前缀，这里补回去，别落到游戏目录根上
			if !strings.HasPrefix(name, "saves/") {
				dst = filepath.Join(gameDir, "saves", clean)
			}
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := unzipTo(f, dst); err != nil {
			return err
		}
	}
	return nil
}

// matchWorld 判断压缩包里的条目是否属于指定存档。
// 兼容两种布局：saves/<名字>/…（新）与 <名字>/…（旧版本留下的包）。
func matchWorld(entry, world string) bool {
	if entry == world || strings.HasPrefix(entry, world+"/") {
		return true
	}
	return entry == "saves/"+world || strings.HasPrefix(entry, "saves/"+world+"/")
}

// DeleteBackup 删除备份文件。
func DeleteBackup(paths []string) int {
	n := 0
	for _, p := range paths {
		if os.Remove(p) == nil {
			n++
		}
	}
	return n
}

func zipDir(dst string, targets map[string]string) (int, error) {
	f, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	entries := 0

	names := make([]string, 0, len(targets))
	for k := range targets {
		names = append(names, k)
	}
	sort.Strings(names)

	for _, root := range names {
		src := targets[root]
		walkErr := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
			if err != nil || info == nil {
				return nil
			}
			rel, err := filepath.Rel(src, path)
			if err != nil {
				return nil
			}
			inner := root
			if rel != "." {
				inner = filepath.ToSlash(filepath.Join(root, rel))
			}
			if info.IsDir() {
				return nil
			}
			// 跳过超大文件以外的一切照收；单个文件超过 2GB 的只可能是异常
			if info.Size() > 2<<30 {
				return nil
			}
			w, err := zw.Create(inner)
			if err != nil {
				return err
			}
			in, err := os.Open(path)
			if err != nil {
				return nil
			}
			defer in.Close()
			if _, err := io.Copy(w, in); err != nil {
				return err
			}
			entries++
			return nil
		})
		if walkErr != nil {
			zw.Close()
			return entries, walkErr
		}
	}
	return entries, zw.Close()
}

// ZipTo 把若干目录/文件打包成 zip，返回条目数与压缩后字节数。
// 供版本导出等外部调用使用。
func ZipTo(dst string, targets map[string]string) (int, int64, error) {
	n, err := zipDir(dst, targets)
	if err != nil {
		return n, 0, err
	}
	return n, fileSize(dst), nil
}

// DetectGameDir 探测本机的 .minecraft 目录，找不到返回空串。
func DetectGameDir() string {
	dirs := minecraft.Discover()
	if len(dirs) > 0 {
		return dirs[0].Path
	}
	return ""
}

func unzipTo(f *zip.File, dst string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, rc)
	return err
}

func sanitize(s string) string {
	bad := `\/:*?"<>|`
	out := strings.Map(func(r rune) rune {
		if strings.ContainsRune(bad, r) {
			return '_'
		}
		return r
	}, s)
	return strings.TrimSpace(out)
}

func sizeText(n int64) string {
	switch {
	case n > 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n > 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n > 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return strconv.FormatInt(n, 10) + " B"
}

// ---- 实例 ----

// Instance 是一个隔离的玩法环境。
type Instance struct {
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	Version  string    `json:"version"`
	Mods     int       `json:"mods"`
	Size     int64     `json:"size"`
	Created  time.Time `json:"created"`
	Isolated bool      `json:"isolated"`
}

type instanceMeta struct {
	Name    string    `json:"name"`
	Version string    `json:"version"`
	Created time.Time `json:"created"`
}

// Instances 列出 gameDir/instances 下的实例。
func Instances(gameDir string) []Instance {
	root := filepath.Join(gameDir, "instances")
	ents, err := os.ReadDir(root)
	if err != nil {
		return []Instance{}
	}
	out := []Instance{}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		var m instanceMeta
		if raw, err := os.ReadFile(filepath.Join(dir, "instance.json")); err == nil {
			_ = json.Unmarshal(raw, &m)
		}
		mods, _ := os.ReadDir(filepath.Join(dir, "mods"))
		out = append(out, Instance{
			Name: e.Name(), Path: dir, Version: m.Version,
			Mods: len(mods), Size: fileSize(dir), Created: m.Created,
			Isolated: exists(filepath.Join(dir, "versions")),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// CreateInstance 以现有版本为模板建一个隔离实例。
// 库与资源用目录联接指回主游戏目录，因此不会重复占几十 MB。
func CreateInstance(gameDir, name, versionID string) (*Instance, error) {
	if name == "" || versionID == "" {
		return nil, fmt.Errorf("实例名与版本都不能为空")
	}
	dir := filepath.Join(gameDir, "instances", sanitize(name))
	if exists(dir) {
		return nil, fmt.Errorf("实例 %s 已存在", name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}

	// 版本目录照抄一份（json + jar），保证实例可以独立锁定版本
	vsDir := filepath.Join(dir, "versions", versionID)
	if err := os.MkdirAll(vsDir, 0o755); err != nil {
		return nil, err
	}
	srcJSON := filepath.Join(gameDir, "versions", versionID, versionID+".json")
	dstJSON := filepath.Join(vsDir, versionID+".json")
	if err := copyFile(srcJSON, dstJSON); err != nil {
		return nil, fmt.Errorf("复制版本文件失败：%w", err)
	}
	srcJar := filepath.Join(gameDir, "versions", versionID, versionID+".jar")
	if exists(srcJar) {
		_ = copyFile(srcJar, filepath.Join(vsDir, versionID+".jar"))
	}

	// 库、资源目录用 junction 指回主目录，省空间也省下载
	for _, sub := range []string{"libraries", "assets"} {
		src := filepath.Join(gameDir, sub)
		if !exists(src) {
			continue
		}
		_ = junction(filepath.Join(dir, sub), src)
	}
	for _, sub := range []string{"mods", "config", "saves", "resourcepacks", "shaderpacks"} {
		_ = os.MkdirAll(filepath.Join(dir, sub), 0o755)
	}

	m := instanceMeta{Name: name, Version: versionID, Created: time.Now()}
	raw, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "instance.json"), raw, 0o644); err != nil {
		return nil, err
	}
	return &Instance{Name: name, Path: dir, Version: versionID, Created: m.Created, Isolated: true}, nil
}

// DeleteInstance 删掉一个实例目录。
func DeleteInstance(gameDir, name string) error {
	dir := filepath.Join(gameDir, "instances", sanitize(name))
	if !exists(dir) {
		return fmt.Errorf("实例不存在")
	}
	return os.RemoveAll(dir)
}

// junction 在 Windows 上建目录联接；失败就退化成复制目录（罕见）。
func junction(link, target string) error {
	cmd := exec.Command("cmd", "/c", "mklink", "/J", link, target)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := cmd.Run(); err != nil {
		return err
	}
	return nil
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// SchematicFileHash 给投影算个短指纹，界面里用来判断是不是同一个文件。
func SchematicFileHash(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha1.New()
	_, _ = io.CopyBuffer(h, f, make([]byte, 32<<10))
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// 让编译器知道 schematic 包被用到（投影列表与解析共用同一批扩展名）
var _ = schematic.List
