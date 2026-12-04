// Package server 服务端核心的获取、下载与本地服务端管理。
//
// 核心列表与构建信息来自 FastMirror 公开 API（无极镜像）：
//
//	GET {ApiBase}                      -> { data: [ { name, tag, homepage, recommend, mc_versions[] } ] }
//	GET {ApiBase}/{core}/{mcVersion}    -> { data: { builds: [ { name, mc_version, core_version, update_time, sha1 } ] } }
//	下载                                GET {DownloadBase}/{core}/{mcVersion}/{build}
//
// 下载后按 API 提供的 sha1 校验完整性，不匹配则丢弃并报错。
package server

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ApiBase 是 FastMirror API 根地址。
const ApiBase = "https://download.fastmirror.net/api/v3"

// DownloadBase 是 FastMirror 下载根地址。
const DownloadBase = "https://download.fastmirror.net/download"

// CoreKind 是服务端核心类别，与 FastMirror 的 tag 对应。
type CoreKind int

const (
	// CoreVanilla 是原版服务端。
	CoreVanilla CoreKind = 0
	// CorePlugin 是插件服（Bukkit/Paper 系）。
	CorePlugin CoreKind = 1
	// CoreModded 是模组服（Forge/Fabric 系）。
	CoreModded CoreKind = 2
	// CoreBedrock 是基岩版服务端（Nukkit/PocketMine）。
	CoreBedrock CoreKind = 3
	// CoreProxy 是代理端（BungeeCord/Velocity）。
	CoreProxy CoreKind = 4
)

// Text 返回类别的中文名。
func (k CoreKind) Text() string {
	switch k {
	case CoreVanilla:
		return "原版"
	case CorePlugin:
		return "插件服"
	case CoreModded:
		return "模组服"
	case CoreBedrock:
		return "基岩版"
	case CoreProxy:
		return "代理端"
	default:
		return "其他"
	}
}

// Ability 返回该类别能做什么，避免选错。
func (k CoreKind) Ability() string {
	switch k {
	case CoreVanilla:
		return "只能玩原版，不能装插件或模组"
	case CorePlugin:
		return "能装插件，不能装模组"
	case CoreModded:
		return "能装模组，不能装插件"
	case CoreBedrock:
		return "给手机/主机玩家用的基岩版服务端"
	case CoreProxy:
		return "群组服转发，不承载游戏世界"
	default:
		return ""
	}
}

// KindFromTag 把 FastMirror 的 tag 映射成类别。
func KindFromTag(tag string) CoreKind {
	switch strings.ToLower(strings.TrimSpace(tag)) {
	case "vanilla":
		return CoreVanilla
	case "pure":
		return CorePlugin
	case "mod":
		return CoreModded
	case "bedrock":
		return CoreBedrock
	case "proxy":
		return CoreProxy
	default:
		return CorePlugin
	}
}

// CoreOption 是一个服务端核心。
type CoreOption struct {
	Name        string   `json:"name"`
	Kind        CoreKind `json:"kind"`
	KindText    string   `json:"kindText"`
	Ability     string   `json:"ability"`
	RawTag      string   `json:"rawTag"`
	Description string   `json:"description"`
	Homepage    string   `json:"homepage"`
	Versions    []string `json:"versions"`
	Recommend   bool     `json:"recommend"`
}

// CoreFile 是某个核心在某游戏版本下的一个可下载构建。
type CoreFile struct {
	CoreName   string `json:"coreName"`
	McVersion  string `json:"mcVersion"`
	Build      string `json:"build"`
	URL        string `json:"url"`
	Sha1       string `json:"sha1"`
	UpdateTime string `json:"updateTime"`
	Size       int64  `json:"size"`
}

// coreDescriptions 收录各核心的中文说明（API 只给英文名）。
var coreDescriptions = map[string]string{
	"Vanilla":     "Mojang 官方原版服务端。纯净生存用这个。",
	"Paper":       "最主流的插件服务端，性能比原版好，插件生态最大。",
	"Purpur":      "基于 Paper，额外提供大量可调项（末影龙、刷怪、坐骑等）。",
	"Folia":       "Paper 的多线程实验分支，适合大型服务器，插件兼容性差。",
	"Leaves":      "Paper 的分支，偏向性能优化与部分原版特性恢复。",
	"Arclight":    "Forge + Bukkit 混合核心，能同时装插件和模组。",
	"Forge":       "经典模组服务端，装 Forge 模组。",
	"Fabric":      "轻量模组服务端，性能好，模组生态大。",
	"SpongeForge": "Sponge 系列 Forge 核心，模组兼容范围更广。",
	"SpongeNeo":   "Sponge 系列 NeoForge 核心。",
	"BungeeCord":  "经典群组服代理，用于 BungeeCord 网络。",
	"Velocity":    "现代群组服代理，性能优于 BungeeCord。",
	"Nukkit":      "Java 实现的基岩版服务端。",
	"PocketMine":  "PHP 实现的基岩版服务端，跨平台。",
}

// client 是共用 HTTP 客户端。
var client = &http.Client{Timeout: 30 * time.Second}

// FetchCores 拉取全部服务端核心。
//
// 推荐的核心排前面，其次按类别、再按名称，保证界面顺序稳定。
func FetchCores(ctx context.Context) ([]CoreOption, error) {
	raw, err := httpGet(ctx, ApiBase)
	if err != nil {
		return nil, err
	}
	var root struct {
		Data []struct {
			Name       string   `json:"name"`
			Tag        string   `json:"tag"`
			Homepage   string   `json:"homepage"`
			Recommend  bool     `json:"recommend"`
			McVersions []string `json:"mc_versions"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("解析核心列表失败：%w", err)
	}

	out := make([]CoreOption, 0, len(root.Data))
	for _, it := range root.Data {
		name := strings.TrimSpace(it.Name)
		if name == "" {
			continue
		}
		kind := KindFromTag(it.Tag)
		desc := coreDescriptions[name]
		if desc == "" {
			desc = fmt.Sprintf("%s 服务端核心。", name)
		}
		out = append(out, CoreOption{
			Name:        name,
			Kind:        kind,
			KindText:    kind.Text(),
			Ability:     kind.Ability(),
			RawTag:      it.Tag,
			Description: desc,
			Homepage:    it.Homepage,
			Versions:    it.McVersions,
			Recommend:   it.Recommend,
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("没有取到任何服务端核心")
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Recommend != out[j].Recommend {
			return out[i].Recommend
		}
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// FetchBuilds 拉取某核心在某游戏版本下的可下载构建。
func FetchBuilds(ctx context.Context, core, mcVersion string) ([]CoreFile, error) {
	if strings.TrimSpace(core) == "" || strings.TrimSpace(mcVersion) == "" {
		return nil, fmt.Errorf("核心名与游戏版本都不能为空")
	}
	raw, err := httpGet(ctx, fmt.Sprintf("%s/%s/%s", ApiBase, esc(core), esc(mcVersion)))
	if err != nil {
		return nil, err
	}
	var root struct {
		Data struct {
			Builds []struct {
				Name        string `json:"name"`
				McVersion   string `json:"mc_version"`
				CoreVersion string `json:"core_version"`
				UpdateTime  string `json:"update_time"`
				Sha1        string `json:"sha1"`
			} `json:"builds"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("解析构建列表失败：%w", err)
	}

	out := make([]CoreFile, 0, len(root.Data.Builds))
	for _, b := range root.Data.Builds {
		if strings.TrimSpace(b.CoreVersion) == "" {
			continue
		}
		out = append(out, CoreFile{
			CoreName:   core,
			McVersion:  mcVersion,
			Build:      b.CoreVersion,
			URL:        fmt.Sprintf("%s/%s/%s/%s", DownloadBase, esc(core), esc(mcVersion), esc(b.CoreVersion)),
			Sha1:       b.Sha1,
			UpdateTime: b.UpdateTime,
		})
	}
	// 最新构建在前
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpdateTime > out[j].UpdateTime })
	return out, nil
}

// DownloadCore 下载核心 jar 到 dir，返回落盘路径。
//
// 传 wantSha1 时会校验完整性；校验不过会删除半成品并报错。
func DownloadCore(ctx context.Context, f CoreFile, dir string, wantSha1 string, progress func(downloaded, total int64)) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s-%s-%s.jar", f.CoreName, f.McVersion, sanitize(f.Build))
	dst := filepath.Join(dir, name)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "SLATCL-Go/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("下载核心失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载核心失败：HTTP %d", resp.StatusCode)
	}

	total := resp.ContentLength
	if total <= 0 && f.Size > 0 {
		total = f.Size
	}

	tmp := dst + ".part"
	fh, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	defer fh.Close()

	h := sha1.New()
	buf := make([]byte, 1<<16)
	var done int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := fh.Write(buf[:n]); err != nil {
				os.Remove(tmp)
				return "", err
			}
			h.Write(buf[:n])
			done += int64(n)
			if progress != nil {
				progress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			os.Remove(tmp)
			return "", fmt.Errorf("下载中断：%w", rerr)
		}
	}

	if wantSha1 != "" {
		got := hex.EncodeToString(h.Sum(nil))
		if !strings.EqualFold(got, wantSha1) {
			os.Remove(tmp)
			return "", fmt.Errorf("核心完整性校验失败（期望 %s，实际 %s）", wantSha1, got)
		}
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return dst, nil
}

// httpGet 取一次 JSON 文本。
func httpGet(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "SLATCL-Go/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("请求失败：HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

// esc 做 URL 路径转义。
func esc(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, " ", "%20"), "/", "%2F")
}

// sanitize 去掉文件名里的非法字符。
func sanitize(s string) string {
	r := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	out := strings.TrimSpace(r.Replace(s))
	if out == "" {
		out = "build"
	}
	return out
}

// ParseMemMB 解析内存字符串（"2048" / "2G" / "2048MB"）为 MB。
func ParseMemMB(s string) int {
	s = strings.TrimSpace(strings.ToUpper(s))
	if s == "" {
		return 0
	}
	mult := 1
	if strings.HasSuffix(s, "GB") || strings.HasSuffix(s, "G") {
		mult = 1024
		s = strings.TrimRight(strings.TrimRight(s, "B"), "G")
	} else if strings.HasSuffix(s, "MB") || strings.HasSuffix(s, "M") {
		s = strings.TrimRight(strings.TrimRight(s, "B"), "M")
	}
	s = strings.TrimSpace(s)
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n * mult
}

// WriteStartScript 写一份启动脚本，方便用户双击或从外部托管。
//
// .bat 供 Windows 直接运行，.sh 供 Linux/macOS。
func WriteStartScript(dir, jar, core, mcVersion string) error {
	jarName := filepath.Base(jar)
	meta := fmt.Sprintf("# %s %s (%s)\n", core, mcVersion, core)
	if err := os.WriteFile(filepath.Join(dir, "start.bat"), []byte(meta+
		"@echo off\r\n"+
		"chcp 65001 >nul\r\n"+
		"java -Xms1024M -Xmx2048M -jar \""+jarName+"\" nogui\r\n"+
		"pause\r\n"), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "start.sh"), []byte(meta+
		"#!/bin/sh\n"+
		"cd \"$(dirname \"$0\")\"\n"+
		"exec java -Xms1024M -Xmx2048M -jar \""+jarName+"\" nogui\n"), 0o755)
}
