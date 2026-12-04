// Package download 的加载器安装向导。
//
// 数据源全部对齐 PCL2 原版（ModDownload.cs / ModDownloadLib.cs）：
//   - Fabric  : bmclapi fabric-meta/v2/versions[...]，profile/json 自带 inheritsFrom
//   - Forge   : bmclapi forge/minecraft/{gameVer}，installer 内 version.json 可直接落盘
//   - NeoForge: bmclapi neoforge/meta/api/maven/details，installer 内 version.json
//   - OptiFine: bmclapi optifine/{gameVer} + optifine/versionList
//   - LiteLoader: bmclapi maven/com/mumfrey/liteloader/versions.json（老版本）
//
// 关键：Fabric / Forge / NeoForge 的版本 JSON 自带 inheritsFrom 与 mainClass，
// 直接落盘即可复用 minecraft.Resolve 的继承链与 download.Install 的依赖下载。
package download

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"slatcl-go/internal/fetch"
)

const bmcl = "https://bmclapi2.bangbang93.com"

// LoaderKind 是安装向导里的一种加载器。
type LoaderKind string

const (
	LoaderForge      LoaderKind = "forge"
	LoaderNeoForge   LoaderKind = "neoforge"
	LoaderFabric     LoaderKind = "fabric"
	LoaderFabricAPI  LoaderKind = "fabric-api"
	LoaderOptiFine   LoaderKind = "optifine"
	LoaderOptiFabric LoaderKind = "optifabric"
	LoaderLiteLoader LoaderKind = "liteloader"
)

// LoaderVersion 是版本下拉框里的一项。
type LoaderVersion struct {
	ID     string `json:"id"`     // 显示名，如 47.0.35 / 0.20.1 / HD_U_I5
	Value  string `json:"value"`  // 安装用的稳定标识
	Stable bool   `json:"stable"` // 是否稳定版
	Note   string `json:"note"`   // 附注（推荐版、快照等）
}

// LoaderVersionsResult 是一次版本查询的返回。
type LoaderVersionsResult struct {
	Kind     string          `json:"kind"`
	GameVer  string          `json:"gameVer"`
	Versions []LoaderVersion `json:"versions"`
	Tip      string          `json:"tip"` // 原版提示语，前端照抄
}

// LoaderPlan 描述"选中某个加载器版本后要做什么"。
// 前端拿它去下载 + 落盘；真正的文件下载仍走 fetch.Download，保证 SHA1 校验与续传。
type LoaderPlan struct {
	Kind       string `json:"kind"`
	GameVer    string `json:"gameVer"`
	VersionID  string `json:"versionId"`  // 落盘的版本目录 id
	MainClass  string `json:"mainClass"`  // 继承 JSON 的 mainClass
	Inherits   string `json:"inherits"`   // inheritsFrom
	VersionURL string `json:"versionUrl"` // 可直接下载并落盘的版本 JSON（Fabric/Forge/NeoForge）
	JarURL     string `json:"jarUrl"`     // 需要 installer 时给出 jar 地址（OptiFine/LiteLoader）
	JarName    string `json:"jarName"`
	NeedJava   bool   `json:"needJava"` // 是否要本机 Java 运行安装器
	Note       string `json:"note"`
}

// GameVersions 从 fabric meta 取所有可用游戏版本，给安装向导的版本下拉用。
func GameVersions(ctx context.Context) ([]string, error) {
	var meta struct {
		Game []struct {
			Version string `json:"version"`
			Stable  bool   `json:"stable"`
		} `json:"game"`
	}
	if err := fetch.GetJSON(ctx, bmcl+"/fabric-meta/v2/versions", &meta); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(meta.Game))
	for _, g := range meta.Game {
		out = append(out, g.Version)
	}
	// 语义化版本倒序：新版本在前，与 PCL 版本下拉一致。
	sort.SliceStable(out, func(i, j int) bool { return versionGreater(out[i], out[j]) })
	return out, nil
}

// versionGreater 粗略比较 Minecraft 版本号（如 26.4 > 1.21.4 > 1.20.1 > 1.8.9）。
func versionGreater(a, b string) bool {
	parse := func(s string) []int {
		var out []int
		cur := 0
		has := false
		for _, r := range s {
			if r >= '0' && r <= '9' {
				cur = cur*10 + int(r-'0')
				has = true
			} else {
				if has {
					out = append(out, cur)
					cur, has = 0, false
				}
			}
		}
		if has {
			out = append(out, cur)
		}
		return out
	}
	pa, pb := parse(a), parse(b)
	for i := 0; i < len(pa) && i < len(pb); i++ {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return len(pa) > len(pb)
}

// LoaderVersions 查询某游戏版本下某加载器的可选版本。
func LoaderVersions(ctx context.Context, kind LoaderKind, gameVer string) (*LoaderVersionsResult, error) {
	r := &LoaderVersionsResult{Kind: string(kind), GameVer: gameVer, Versions: []LoaderVersion{}}
	switch kind {
	case LoaderFabric:
		var list []struct {
			Loader struct {
				Version string `json:"version"`
				Stable  bool   `json:"stable"`
			} `json:"loader"`
		}
		if err := fetch.GetJSON(ctx, bmcl+"/fabric-meta/v2/versions/loader/"+gameVer, &list); err != nil {
			return nil, fmt.Errorf("获取 Fabric 版本失败：%w", err)
		}
		for _, e := range list {
			v := e.Loader.Version
			r.Versions = append(r.Versions, LoaderVersion{ID: v, Value: v, Stable: e.Loader.Stable})
		}
		r.Tip = "如果不安装 Fabric API，大多数 Mod 都会无法使用！"

	case LoaderFabricAPI:
		// Fabric API 本质是 Mod，用 Modrinth 的 P7dR8mSH 项目，版本由 Modrinth 侧给。
		// 这里返回空列表 + 说明，让前端直接跳 Modrinth 搜索（见前端分支）。
		r.Tip = "Fabric API 会作为 Mod 安装到目标版本的 mods 目录。"

	case LoaderForge:
		var list []struct {
			Version     string `json:"version"`
			Build       int    `json:"build"`
			Recommended bool   `json:"recommended"`
		}
		if err := fetch.GetJSON(ctx, bmcl+"/forge/minecraft/"+gameVer, &list); err != nil {
			return nil, fmt.Errorf("获取 Forge 版本失败：%w", err)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Build > list[j].Build })
		for _, e := range list {
			note := ""
			if e.Recommended {
				note = "推荐"
			}
			r.Versions = append(r.Versions, LoaderVersion{
				ID: e.Version, Value: strconv.Itoa(e.Build), Stable: true, Note: note,
			})
		}

	case LoaderNeoForge:
		// maven details：files[] 里 DIRECTORY 即为版本号
		var meta struct {
			Files []struct {
				Name string `json:"name"`
				Type string `json:"type"`
			} `json:"files"`
		}
		if err := fetch.GetJSON(ctx, bmcl+"/neoforge/meta/api/maven/details/releases/net/neoforged/neoforge", &meta); err != nil {
			return nil, fmt.Errorf("获取 NeoForge 版本失败：%w", err)
		}
		// 只保留与 gameVer 匹配的（NeoForge 版本前缀即 MC 版本，如 1.20.1-47.x / 20.2.x）
		for _, f := range meta.Files {
			if f.Type != "DIRECTORY" {
				continue
			}
			if !strings.HasPrefix(f.Name, gameVer+"-") && !strings.HasPrefix(f.Name, strings.ReplaceAll(gameVer, "1.", "")+".") {
				continue
			}
			r.Versions = append(r.Versions, LoaderVersion{ID: f.Name, Value: f.Name, Stable: !strings.Contains(f.Name, "beta") && !strings.Contains(f.Name, "alpha")})
		}
		if len(r.Versions) == 0 {
			// 前缀匹配不到时给出全部新版本，让用户自己挑
			for _, f := range meta.Files {
				if f.Type == "DIRECTORY" && !strings.Contains(f.Name, "beta") {
					r.Versions = append(r.Versions, LoaderVersion{ID: f.Name, Value: f.Name, Stable: true})
				}
			}
		}

	case LoaderOptiFine:
		var list []struct {
			Patch    string `json:"patch"`
			Type     string `json:"type"`
			Filename string `json:"filename"`
		}
		if err := fetch.GetJSON(ctx, bmcl+"/optifine/"+gameVer, &list); err != nil {
			return nil, fmt.Errorf("获取 OptiFine 版本失败：%w", err)
		}
		for _, e := range list {
			if e.Type == "" {
				e.Type = "HD_U"
			}
			r.Versions = append(r.Versions, LoaderVersion{
				ID: e.Patch + " · " + e.Type,
				// Value 编码 type|patch，MakePlan 据此拼正确下载路径
				Value:  e.Type + "|" + e.Patch,
				Stable: !strings.Contains(e.Patch, "pre"),
			})
		}
		r.Tip = "OptiFine 与一部分 Mod 的兼容性不佳，请谨慎安装。"

	case LoaderOptiFabric:
		r.Tip = "必须安装 OptiFabric 才能正常使用 OptiFine！"

	case LoaderLiteLoader:
		var meta map[string]any
		raw, err := fetch.Get(ctx, bmcl+"/maven/com/mumfrey/liteloader/versions.json")
		if err != nil {
			// 老接口偶发跳转，跟随官方源
			raw, err = fetch.Get(ctx, "https://dl.liteloader.com/versions/versions.json")
		}
		if err != nil {
			return nil, fmt.Errorf("获取 LiteLoader 版本失败：%w", err)
		}
		if err := json.Unmarshal(raw, &meta); err != nil {
			return nil, fmt.Errorf("解析 LiteLoader 版本失败：%w", err)
		}
		// versions -> {gameVer: {snapshots:{...}, artefacts:{...}}}
		if versions, ok := meta["versions"].(map[string]any); ok {
			if entry, ok := versions[gameVer].(map[string]any); ok {
				collectLite(r, entry)
			}
		}
		r.Tip = "LiteLoader 仅支持 1.12.2 及更早版本。"

	default:
		return nil, fmt.Errorf("未知加载器：%s", kind)
	}

	// 去重 + 稳定版优先
	seen := map[string]bool{}
	uniq := r.Versions[:0]
	for _, v := range r.Versions {
		if v.ID == "" || seen[v.ID] {
			continue
		}
		seen[v.ID] = true
		uniq = append(uniq, v)
	}
	r.Versions = uniq
	return r, nil
}

func collectLite(r *LoaderVersionsResult, entry map[string]any) {
	// 结构：{snapshots|artefacts: {"com.mumfrey:liteloader": {<md5|latest>: {version, file, ...}}}}
	for _, k := range []string{"artefacts", "snapshots", "releases"} {
		m, ok := entry[k].(map[string]any)
		if !ok {
			continue
		}
		for _, group := range m {
			builds, ok := group.(map[string]any)
			if !ok {
				continue
			}
			for _, raw := range builds {
				b, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				ver, _ := b["version"].(string)
				if ver == "" {
					continue
				}
				r.Versions = append(r.Versions, LoaderVersion{
					ID: ver, Value: ver, Stable: k != "snapshots",
				})
			}
		}
	}
}

// MakePlan 生成安装计划：能直接落盘版本 JSON 的给出 VersionURL，
// 需要安装器 jar 的给出 JarURL，并标记是否需要 Java 参与。
func MakePlan(ctx context.Context, kind LoaderKind, gameVer, version string) (*LoaderPlan, error) {
	p := &LoaderPlan{Kind: string(kind), GameVer: gameVer}

	switch kind {
	case LoaderFabric:
		p.VersionID = fmt.Sprintf("fabric-loader-%s-%s", version, gameVer)
		p.VersionURL = fmt.Sprintf("%s/fabric-meta/v2/versions/loader/%s/%s/profile/json", bmcl, gameVer, version)
		p.Note = "Fabric 版本 JSON 自带继承，可直接安装"

	case LoaderForge:
		// build 号 -> 从列表找对应 version 名，installer 里的 version.json id 即最终目录名
		var list []struct {
			Version string `json:"version"`
			Build   int    `json:"build"`
			Files   []struct {
				Format   string `json:"format"`
				Category string `json:"category"`
				Hash     string `json:"hash"`
			} `json:"files"`
		}
		if err := fetch.GetJSON(ctx, bmcl+"/forge/minecraft/"+gameVer, &list); err != nil {
			return nil, err
		}
		build, _ := strconv.Atoi(version)
		var found *struct {
			Version string `json:"version"`
			Build   int    `json:"build"`
			Files   []struct {
				Format   string `json:"format"`
				Category string `json:"category"`
				Hash     string `json:"hash"`
			} `json:"files"`
		}
		for i := range list {
			if list[i].Build == build {
				found = &list[i]
				break
			}
		}
		if found == nil {
			return nil, fmt.Errorf("找不到 Forge build %s", version)
		}
		p.VersionID = fmt.Sprintf("%s-forge-%s", gameVer, found.Version)
		p.JarURL = fmt.Sprintf("%s/maven/net/minecraftforge/forge/%s-%s/forge-%s-%s-installer.jar", bmcl, gameVer, found.Version, gameVer, found.Version)
		p.JarName = "forge-installer.jar"
		p.NeedJava = true
		p.Note = "下载 Forge 安装器后用本机 Java 完成安装"

	case LoaderNeoForge:
		p.VersionID = fmt.Sprintf("%s-neoforge-%s", gameVer, version)
		// BMCLAPI 的 maven 镜像直接提供 installer，版本目录在 neoforge/meta 里已确认存在
		p.JarURL = fmt.Sprintf("%s/maven/net/neoforged/neoforge/%s/neoforge-%s-installer.jar", bmcl, version, version)
		p.JarName = "neoforge-installer.jar"
		p.NeedJava = true
		p.Note = "下载 NeoForge 安装器后用本机 Java 完成安装"

	case LoaderOptiFine:
		p.VersionID = fmt.Sprintf("%s-optifine-%s", gameVer, version)
		oftype, patch := "HD_U", version
		if parts := strings.SplitN(version, "|", 2); len(parts) == 2 {
			oftype, patch = parts[0], parts[1]
		}
		// 路径恒为 /optifine/{ver}/{type}/{patch}；type 已含 HD_U 前缀，与原版 PCL 拼法一致
		p.JarURL = fmt.Sprintf("%s/optifine/%s/%s/%s", bmcl, gameVer, oftype, patch)
		p.JarName = "optifine-installer.jar"
		p.NeedJava = true
		p.Note = "OptiFine 需运行安装器；若与 Mod 冲突请改用 Iris"

	case LoaderLiteLoader:
		p.VersionID = fmt.Sprintf("%s-LiteLoader", gameVer)
		jar, err := liteLoaderJarURL(ctx, gameVer, version)
		if err != nil {
			return nil, err
		}
		p.JarURL = jar
		p.JarName = "liteloader.jar"
		p.Note = "LiteLoader 老版本，安装器需本机 Java 运行"

	default:
		return nil, fmt.Errorf("未知加载器：%s", kind)
	}
	return p, nil
}

// liteLoaderJarURL 从 versions.json 解析指定版本的 jar 下载地址。
// repo.url 是 maven/ivy 根，file 是文件名；PCL 用 dl.liteloader.com/versions/ 作镜像。
func liteLoaderJarURL(ctx context.Context, gameVer, wantVersion string) (string, error) {
	var meta map[string]any
	raw, err := fetch.Get(ctx, bmcl+"/maven/com/mumfrey/liteloader/versions.json")
	if err != nil {
		return "", fmt.Errorf("获取 LiteLoader 版本失败：%w", err)
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return "", fmt.Errorf("解析 LiteLoader 版本失败：%w", err)
	}
	versions, _ := meta["versions"].(map[string]any)
	entry, _ := versions[gameVer].(map[string]any)
	if entry == nil {
		return "", fmt.Errorf("LiteLoader 不支持 %s", gameVer)
	}
	repo, _ := entry["repo"].(map[string]any)
	repoURL, _ := repo["url"].(string)
	for _, k := range []string{"artefacts", "snapshots", "releases"} {
		group, _ := entry[k].(map[string]any)
		for _, g := range group {
			builds, _ := g.(map[string]any)
			for _, b := range builds {
				bm, _ := b.(map[string]any)
				ver, _ := bm["version"].(string)
				if ver != wantVersion {
					continue
				}
				file, _ := bm["file"].(string)
				if file == "" {
					continue
				}
				// PCL 拼法：repo.url + "com/mumfrey/liteloader/{version}/{file}"
				base := repoURL
				if base == "" || strings.Contains(base, "repo.mumfrey.com") {
					// mumfrey 快照仓库已失效，统一改用 dl.liteloader.com/versions/
					base = "https://dl.liteloader.com/versions/"
				}
				base = strings.TrimSuffix(base, "/") + "/"
				return base + "com/mumfrey/liteloader/" + ver + "/" + file, nil
			}
		}
	}
	if repoURL != "" {
		return "", fmt.Errorf("找不到 LiteLoader %s 的下载地址（原仓库 %s）", wantVersion, repoURL)
	}
	return "", fmt.Errorf("找不到 LiteLoader %s 的下载地址", wantVersion)
}

// ReadInstallerVersionJSONBytes 从 installer jar 字节里提取 version.json / versionInfo。
func ReadInstallerVersionJSONBytes(raw []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("打开安装器失败：%w", err)
	}
	for _, name := range []string{"version.json", "install_profile.json"} {
		for _, f := range zr.File {
			if f.Name != name {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			b, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return nil, err
			}
			if name == "install_profile.json" {
				// 老版 Forge：versionInfo 内嵌
				var prof struct {
					VersionInfo json.RawMessage `json:"versionInfo"`
				}
				if json.Unmarshal(b, &prof) == nil && len(prof.VersionInfo) > 0 {
					return prof.VersionInfo, nil
				}
				continue
			}
			return b, nil
		}
	}
	return nil, fmt.Errorf("安装器里没有 version.json")
}

// HTTPGetBytes 供服务层下载 installer（带 UA 与重试，和 fetch 保持一致）。
func HTTPGetBytes(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", fetch.UA)
	resp, err := fetch.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d：%s", resp.StatusCode, u)
	}
	return io.ReadAll(resp.Body)
}
