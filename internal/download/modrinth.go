package download

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"slatcl-go/internal/fetch"
)

var modrinthAPI = "https://api.modrinth.com/v2"

// SearchHit 是搜索结果里的一条。
type SearchHit struct {
	ProjectID   string    `json:"project_id"`
	Slug        string    `json:"slug"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	IconURL     string    `json:"icon_url"`
	Downloads   int64     `json:"downloads"`
	Follows     int64     `json:"follows"`
	Author      string    `json:"author"`
	Categories  []string  `json:"categories"`
	Versions    []string  `json:"versions"`
	ProjectType string    `json:"project_type"`
	DateCreated time.Time `json:"date_created"`
	License     string    `json:"license"`
	Source      string    `json:"source"`
}

// SearchResult 是分页结果。
type SearchResult struct {
	Hits      []SearchHit `json:"hits"`
	Offset    int         `json:"offset"`
	Limit     int         `json:"limit"`
	TotalHits int         `json:"total_hits"`
}

// Search 按类型/加载器/游戏版本筛选项目。
// projectType 取 mod / modpack / resourcepack / shader / datapack / plugin。
func Search(ctx context.Context, query, projectType, loader, gameVer string, limit, offset int) (*SearchResult, error) {
	// Modrinth 单页最多 100 条，小于等于 0 时给个保守默认
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	var groups []string
	if projectType != "" {
		groups = append(groups, `["project_type:`+projectType+`"]`)
	}
	if loader != "" {
		groups = append(groups, `["categories:`+loader+`"]`)
	}
	if gameVer != "" {
		groups = append(groups, `["versions:`+gameVer+`"]`)
	}
	facet := "[" + strings.Join(groups, ",") + "]"

	q := url.Values{}
	q.Set("query", query)
	q.Set("limit", fmt.Sprint(limit))
	q.Set("offset", fmt.Sprint(offset))
	// 没给关键词时按下载量排序，否则按相关性——空查询走相关性会给出很杂的结果
	if strings.TrimSpace(query) == "" {
		q.Set("index", "downloads")
	} else {
		q.Set("index", "relevance")
	}
	if len(groups) > 0 {
		q.Set("facets", facet)
	}

	var out SearchResult
	if err := fetch.GetJSON(ctx, modrinthAPI+"/search?"+q.Encode(), &out); err != nil {
		return nil, err
	}
	if out.Hits == nil {
		out.Hits = []SearchHit{}
	}
	return &out, nil
}

// VersionFile 是版本里的一个文件。
type VersionFile struct {
	URL      string            `json:"url"`
	Filename string            `json:"filename"`
	Primary  bool              `json:"primary"`
	Size     int64             `json:"size"`
	Hashes   map[string]string `json:"hashes"`
}

// Dependency 描述前置关系。
type Dependency struct {
	VersionID      string `json:"version_id"`
	ProjectID      string `json:"project_id"`
	FileName       string `json:"file_name"`
	DependencyType string `json:"dependency_type"` // required / optional / incompatible / embedded
}

// Version 是项目的一个发布版本。
type Version struct {
	ID            string        `json:"id"`
	ProjectID     string        `json:"project_id"`
	Name          string        `json:"name"`
	VersionNumber string        `json:"version_number"`
	VersionType   string        `json:"version_type"`
	Loaders       []string      `json:"loaders"`
	GameVersions  []string      `json:"game_versions"`
	DatePublished time.Time     `json:"date_published"`
	Downloads     int64         `json:"downloads"`
	Files         []VersionFile `json:"files"`
	Dependencies  []Dependency  `json:"dependencies"`
	Changelog     string        `json:"changelog"`
}

// Project 是项目详情。
type Project struct {
	ID           string   `json:"id"`
	Slug         string   `json:"slug"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Body         string   `json:"body"`
	IconURL      string   `json:"icon_url"`
	ProjectType  string   `json:"project_type"`
	Downloads    int64    `json:"downloads"`
	Followers    int64    `json:"followers"`
	Categories   []string `json:"categories"`
	GameVersions []string `json:"game_versions"`
	Loaders      []string `json:"loaders"`
	SourceURL    string   `json:"source_url"`
	IssuesURL    string   `json:"issues_url"`
	License      struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"license"`
}

// ProjectDetail 拉取单个项目。
func ProjectDetail(ctx context.Context, idOrSlug string) (*Project, error) {
	var p Project
	if err := fetch.GetJSON(ctx, modrinthAPI+"/project/"+url.PathEscape(idOrSlug), &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// Versions 列出项目版本，可按加载器与游戏版本筛选。
func Versions(ctx context.Context, idOrSlug, loader, gameVer string) ([]Version, error) {
	q := url.Values{}
	if loader != "" {
		q.Set("loaders", `["`+loader+`"]`)
	}
	if gameVer != "" {
		q.Set("game_versions", `["`+gameVer+`"]`)
	}
	u := modrinthAPI + "/project/" + url.PathEscape(idOrSlug) + "/version"
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var list []Version
	if err := fetch.GetJSON(ctx, u, &list); err != nil {
		return nil, err
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].DatePublished.After(list[j].DatePublished) })
	return list, nil
}

// VersionByID 按版本 id 取详情，装前置时用。
func VersionByID(ctx context.Context, id string) (*Version, error) {
	var v Version
	if err := fetch.GetJSON(ctx, modrinthAPI+"/version/"+url.PathEscape(id), &v); err != nil {
		return nil, err
	}
	return &v, nil
}

// PrimaryFile 取版本的主文件（modrinth 标了 primary 的那个）。
func PrimaryFile(v Version) *VersionFile { return primaryFile(v) }

func primaryFile(v Version) *VersionFile {
	for i := range v.Files {
		if v.Files[i].Primary {
			return &v.Files[i]
		}
	}
	if len(v.Files) > 0 {
		return &v.Files[0]
	}
	return nil
}

// SubDirFor 把项目类型映射到游戏目录下的子目录。
func SubDirFor(projectType string) string {
	switch projectType {
	case "resourcepack":
		return "resourcepacks"
	case "shader":
		return "shaderpacks"
	case "datapack":
		return "datapacks"
	case "modpack":
		return ""
	default:
		return "mods"
	}
}

// InstalledFile 是装完后的结果条目。
type InstalledFile struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Version string `json:"version"`
	Project string `json:"project"`
	Title   string `json:"title"`
	Dep     bool   `json:"dep"`
}

// InstallOptions 描述一次资源安装。
type InstallOptions struct {
	GameDir     string `json:"gameDir"`
	ProjectID   string `json:"projectId"`
	ProjectType string `json:"projectType"`
	Loader      string `json:"loader"`
	GameVersion string `json:"gameVersion"`
	WithDeps    bool   `json:"withDeps"`
	Mirror      bool   `json:"mirror"`
	// TargetVersion 指定装到哪个版本目录（gameDir/versions/<id>），空则装到游戏目录根部。
	TargetVersion string `json:"targetVersion"`
}

// InstallProject 下载项目主文件，可选递归安装必需前置。
// 同名旧版本会先删掉，避免 mods 里堆两个版本互相打架。
func InstallProject(ctx context.Context, opt InstallOptions, onFile func(string)) ([]InstalledFile, error) {
	if opt.GameDir == "" {
		return nil, fmt.Errorf("没有指定游戏目录")
	}
	sub := SubDirFor(opt.ProjectType)
	if sub == "" {
		return nil, fmt.Errorf("整合包请用「安装整合包」入口")
	}

	versions, err := Versions(ctx, opt.ProjectID, opt.Loader, opt.GameVersion)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		// 没有精确匹配时退一步：装最新的，让用户自己判断能不能用
		versions, err = Versions(ctx, opt.ProjectID, "", "")
		if err != nil {
			return nil, err
		}
	}
	if len(versions) == 0 {
		return nil, fmt.Errorf("这个项目还没有可用版本")
	}

	var out []InstalledFile
	seen := map[string]bool{opt.ProjectID: true}
	var walk func(pid string, depth int) error
	walk = func(pid string, depth int) error {
		if depth > 3 {
			return nil
		}
		vs, err := Versions(ctx, pid, opt.Loader, opt.GameVersion)
		if err != nil || len(vs) == 0 {
			vs, err = Versions(ctx, pid, "", "")
			if err != nil {
				return nil // 前置取不到不该让主流程失败
			}
		}
		if len(vs) == 0 {
			return nil
		}
		v := vs[0]
		f := primaryFile(v)
		if f == nil {
			return nil
		}
		dir := filepath.Join(opt.GameDir, sub)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		dst := filepath.Join(dir, f.Filename)
		if onFile != nil {
			onFile(f.Filename)
		}
		if err := fetch.DownloadMirror(ctx, f.URL, dst, f.Hashes["sha1"], nil); err != nil {
			return fmt.Errorf("下载 %s 失败：%w", f.Filename, err)
		}
		title := v.Name
		if p, err := ProjectDetail(ctx, pid); err == nil {
			title = p.Title
			removeOtherVersions(dir, p.Slug, f.Filename)
		}
		out = append(out, InstalledFile{
			Name: f.Filename, Path: dst, Size: f.Size,
			Version: v.VersionNumber, Project: pid, Title: title, Dep: depth > 0,
		})

		if opt.WithDeps {
			for _, d := range v.Dependencies {
				if d.DependencyType != "required" || d.ProjectID == "" || seen[d.ProjectID] {
					continue
				}
				seen[d.ProjectID] = true
				_ = walk(d.ProjectID, depth+1)
			}
		}
		return nil
	}
	if err := walk(opt.ProjectID, 0); err != nil {
		return out, err
	}
	return out, nil
}

// removeOtherVersions 删掉同项目其它版本的 jar。
// Modrinth 的文件名一般以 slug 开头（sodium-fabric-0.5.8.jar），
// 按前缀匹配足够可靠，且不会误伤别的模组。
func removeOtherVersions(dir, slug, keep string) {
	if slug == "" {
		return
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if n == keep || !strings.HasSuffix(strings.ToLower(n), ".jar") {
			continue
		}
		if strings.HasPrefix(strings.ToLower(n), strings.ToLower(slug)+"-") ||
			strings.HasPrefix(strings.ToLower(n), strings.ToLower(slug)+"_") {
			_ = os.Remove(filepath.Join(dir, n))
		}
	}
}

// MrpackSummary 是整合包安装结果。
type MrpackSummary struct {
	Name      string   `json:"name"`
	VersionID string   `json:"versionId"`
	Minecraft string   `json:"minecraft"`
	Loader    string   `json:"loader"`
	LoaderVer string   `json:"loaderVersion"`
	Files     int      `json:"files"`
	Overrides int      `json:"overrides"`
	Failed    []string `json:"failed"`
}

// InstallMrpack 解开 .mrpack：先铺 overrides，再按 index 里的清单下载。
// 不自动装加载器（那要写版本 JSON），但会把需要的版本号回报给界面。
func InstallMrpack(ctx context.Context, gameDir, packPath string, onFile func(string)) (*MrpackSummary, error) {
	zr, err := zip.OpenReader(packPath)
	if err != nil {
		return nil, fmt.Errorf("打开整合包失败：%w", err)
	}
	defer zr.Close()

	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		return nil, err
	}

	sum := &MrpackSummary{
		Name:   strings.TrimSuffix(filepath.Base(packPath), filepath.Ext(packPath)),
		Failed: []string{},
	}

	var idx struct {
		Name      string `json:"name"`
		VersionID string `json:"versionId"`
		Files     []struct {
			Path      string            `json:"path"`
			Hashes    map[string]string `json:"hashes"`
			Downloads []string          `json:"downloads"`
			FileSize  int64             `json:"fileSize"`
		} `json:"files"`
		Dependencies map[string]string `json:"dependencies"`
	}

	// 先扫一遍：index 拿出来，overrides 直接铺
	for _, f := range zr.File {
		clean := filepath.ToSlash(f.Name)
		switch {
		case clean == "modrinth.index.json":
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			err = json.NewDecoder(rc).Decode(&idx)
			rc.Close()
			if err != nil {
				return nil, fmt.Errorf("整合包清单损坏：%w", err)
			}
		case strings.HasPrefix(clean, "overrides/"):
			rel := strings.TrimPrefix(clean, "overrides/")
			if rel == "" || strings.HasSuffix(rel, "/") {
				continue
			}
			dst := filepath.Join(gameDir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return nil, err
			}
			if err := unzipOne(f, dst); err != nil {
				return nil, err
			}
			sum.Overrides++
		}
	}

	if idx.Name != "" {
		sum.Name = idx.Name
	}
	sum.VersionID = idx.VersionID
	sum.Minecraft = idx.Dependencies["minecraft"]
	for _, k := range []string{"fabric-loader", "forge", "neoforge", "quilt-loader"} {
		if v, ok := idx.Dependencies[k]; ok {
			sum.Loader, sum.LoaderVer = k, v
			break
		}
	}

	// 文件下载：同样并发，清单通常几十到几百项
	type job struct {
		dst, sha1 string
		urls      []string
		size      int64
	}
	jobs := make([]job, 0, len(idx.Files))
	for _, f := range idx.Files {
		if len(f.Downloads) == 0 {
			continue
		}
		jobs = append(jobs, job{
			dst:  filepath.Join(gameDir, filepath.FromSlash(f.Path)),
			sha1: f.Hashes["sha1"],
			urls: f.Downloads,
			size: f.FileSize,
		})
	}
	var mu sync.Mutex
	_ = runPool(ctx, 12, len(jobs), func(i int) error {
		j := jobs[i]
		if onFile != nil {
			onFile(filepath.Base(j.dst))
		}
		var lastErr error
		for _, u := range j.urls {
			if err := fetch.DownloadMirror(ctx, u, j.dst, j.sha1, nil); err == nil {
				mu.Lock()
				sum.Files++
				mu.Unlock()
				return nil
			} else {
				lastErr = err
			}
		}
		mu.Lock()
		sum.Failed = append(sum.Failed, filepath.Base(j.dst)+"："+errText(lastErr))
		mu.Unlock()
		return nil
	})
	return sum, nil
}

func errText(e error) string {
	if e == nil {
		return "未知错误"
	}
	return e.Error()
}

func unzipOne(f *zip.File, dst string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, rc)
	return err
}
