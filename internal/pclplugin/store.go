// 插件广场：从 GitHub 拉取基于官方模板创建的启动器插件仓库。
//
// 与原版 ModPluginStore.vb 对齐：
//   - 搜索 topic:pcl-plugin 与 topic:plaincraftlauncher-plugin 的仓库
//   - 仓库里必须有 .pcl-plugin.json 标记文件，且 template 字段指向官方模板
//   - 标记文件的 spec 字段必须是 pcl-plugin-template/x 格式
//   - 安装后静态审计，命中危险模式直接拒绝
//
// 白名单负责「宁缺毋滥」，审计负责「有也不怕」。
package pclplugin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"

	"slatcl-go/internal/fetch"
)

const (
	// StoreTopic 是官方插件广场的 GitHub topic。
	StoreTopic = "pcl-plugin"
	// StoreTopicAlt 是兼容的旧 topic。
	StoreTopicAlt = "plaincraftlauncher-plugin"
	// OfficialTemplate 是官方插件模板仓库。
	OfficialTemplate = "1740443398/pcl-plugin-template"
	// MarkerFile 是每个插件仓库必须自带的标记文件。
	MarkerFile = ".pcl-plugin.json"
	// SpecPrefix 是标记文件 spec 字段的前缀。
	SpecPrefix = "pcl-plugin-template/"
)

// StoreEntry 是广场里的一条插件记录。
type StoreEntry struct {
	RepoFullName string `json:"repoFullName"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Author       string `json:"author"`
	Homepage     string `json:"homepage"`
	Stars        int    `json:"stars"`
	UpdatedAt    string `json:"updatedAt"`
	Branch       string `json:"branch"`
	PluginID     string `json:"pluginId"`
	Version      string `json:"version"`
	TemplateVer  int    `json:"templateVersion"`
	DisplayName  string `json:"displayName"`
}

type ghRepo struct {
	FullName    string `json:"full_name"`
	Name        string `json:"name"`
	Description string `json:"description"`
	HTMLURL     string `json:"html_url"`
	Stargazers  int    `json:"stargazers_count"`
	UpdatedAt   string `json:"updated_at"`
	DefaultBr   string `json:"default_branch"`
	Owner       struct {
		Login string `json:"login"`
	} `json:"owner"`
}

type ghSearch struct {
	Items []ghRepo `json:"items"`
}

type markerInfo struct {
	Template    string `json:"template"`
	Spec        string `json:"spec"`
	PluginID    string `json:"id"`
	Version     string `json:"version"`
	TemplateVer int    `json:"templateVersion"`
	templateOK  bool
	specOK      bool
}

func isOfficialTemplate(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimSuffix(s, ".git")
	s = strings.TrimPrefix(s, "https://github.com/")
	return s == strings.ToLower(OfficialTemplate)
}

func parseMarker(raw []byte) markerInfo {
	var m markerInfo
	if json.Unmarshal(raw, &m) != nil {
		return m
	}
	m.templateOK = isOfficialTemplate(m.Template)
	m.specOK = strings.HasPrefix(strings.ToLower(strings.TrimSpace(m.Spec)), SpecPrefix)
	if _, err := fmt.Sscanf(m.Spec, SpecPrefix+"%d", &m.TemplateVer); err != nil {
		m.TemplateVer = 0
	}
	return m
}

func rawURL(repo, branch, file string) string {
	return fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s", repo, branch, file)
}

// getRaw 读取 GitHub 原始文件。
// raw.githubusercontent.com 在国内代理下常出现 TLS 握手失败，
// 优先走 ghproxy 镜像，失败再回退源站。
func getRaw(ctx context.Context, repo, branch, file string) ([]byte, error) {
	u := rawURL(repo, branch, file)
	if raw, err := fetch.Get(ctx, "https://ghproxy.net/"+u); err == nil {
		return raw, nil
	}
	return fetch.Get(ctx, u)
}

/**
 * FetchStore 从 GitHub 拉取插件广场列表。
 * 只收录带官方模板标记文件的仓库，按星标数降序。
 */
func FetchStore(ctx context.Context) ([]StoreEntry, error) {
	seen := map[string]bool{}
	var repos []ghRepo
	for _, topic := range []string{StoreTopic, StoreTopicAlt} {
		u := fmt.Sprintf("https://api.github.com/search/repositories?q=topic:%s&sort=stars&order=desc&per_page=50", url.QueryEscape(topic))
		var out ghSearch
		// GitHub API 要求 Accept: application/vnd.github+json，否则未认证请求会 403。
		if err := fetch.GetJSONWithHeaders(ctx, u, &out, map[string]string{
			"Accept": "application/vnd.github+json",
		}); err != nil {
			// 单个 topic 失败不影响另一个
			continue
		}
		for _, r := range out.Items {
			if seen[r.FullName] {
				continue
			}
			seen[r.FullName] = true
			repos = append(repos, r)
		}
	}

	// 并发探测标记文件：串行 50 个仓库太慢，限流 8 路避免打爆镜像。
	const workers = 8
	jobs := make(chan ghRepo)
	results := make(chan StoreEntry, len(repos))
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := range jobs {
				branch := r.DefaultBr
				if branch == "" {
					branch = "master"
				}
				raw, err := getRaw(ctx, r.FullName, branch, MarkerFile)
				if err != nil {
					continue
				}
				m := parseMarker(raw)
				if !m.templateOK || !m.specOK {
					continue
				}
				name := r.Name
				if m.PluginID != "" {
					name = m.PluginID
				}
				results <- StoreEntry{
					RepoFullName: r.FullName,
					Name:         name,
					Description:  r.Description,
					Author:       r.Owner.Login,
					Homepage:     r.HTMLURL,
					Stars:        r.Stargazers,
					UpdatedAt:    r.UpdatedAt,
					Branch:       branch,
					PluginID:     m.PluginID,
					Version:      m.Version,
					TemplateVer:  m.TemplateVer,
					DisplayName:  r.Name,
				}
			}
		}()
	}
	for _, r := range repos {
		jobs <- r
	}
	close(jobs)
	wg.Wait()
	close(results)

	entries := make([]StoreEntry, 0, len(results))
	for e := range results {
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Stars > entries[j].Stars })
	return entries, nil
}

// AuditFinding 是一条审计发现。
type AuditFinding struct {
	Kind    string `json:"kind"`
	Level   string `json:"level"` // dangerous / caution
	Message string `json:"message"`
}

var (
	reDangerous = []struct {
		kind, pattern, msg string
	}{
		{"进程执行", `\b(Process\.Start|Shell|WScript\.Shell|cmd\.exe|powershell|pwsh)\b`, "插件不能启动外部程序。这是硬限制。"},
		{"注册表写入", `\b(Registry|RegWrite|HKEY_)`, "插件不能写注册表。"},
		{"本地文件读取", `file://|\\\\\?\\|[A-Za-z]:\\`, "插件不能访问插件目录之外的本地路径。"},
		{"远程代码", `(eval\s*\(|new\s+Function\s*\(|execScript|ActiveXObject)`, "插件不能动态执行代码或创建 ActiveX 对象。"},
		{"路径穿越", `\.\./|\.\\`, "插件不能引用插件目录之外的路径。"},
	}
	reCaution = []struct {
		kind, pattern, msg string
	}{
		{"网络访问", `https?://`, "插件会向外部地址发请求，确认域名可信。"},
		{"剪贴板", `\b(Clipboard|GetText|SetText)\b`, "插件可能读写剪贴板。"},
		{"输入模拟", `\b(SendKeys|keybd_event|mouse_event)\b`, "插件可能模拟键鼠输入。"},
	}
)

var dangerRE = func() []*regexp.Regexp {
	out := make([]*regexp.Regexp, 0, len(reDangerous))
	for _, d := range reDangerous {
		re, err := regexp.Compile(d.pattern)
		if err == nil {
			out = append(out, re)
		}
	}
	return out
}()

var cautionRE = func() []*regexp.Regexp {
	out := make([]*regexp.Regexp, 0, len(reCaution))
	for _, c := range reCaution {
		re, err := regexp.Compile(c.pattern)
		if err == nil {
			out = append(out, re)
		}
	}
	return out
}()

/**
 * AuditContent 静态审计插件文本内容。
 * 命中危险模式返回 dangerous，调用方应拒绝安装并删除。
 */
func AuditContent(files map[string]string) []AuditFinding {
	var out []AuditFinding
	for name, content := range files {
		for i, re := range dangerRE {
			if re.MatchString(content) {
				out = append(out, AuditFinding{
					Kind:    fmt.Sprintf("%s (%s)", reDangerous[i].kind, name),
					Level:   "dangerous",
					Message: reDangerous[i].msg,
				})
			}
		}
		for i, re := range cautionRE {
			if re.MatchString(content) {
				out = append(out, AuditFinding{
					Kind:    fmt.Sprintf("%s (%s)", reCaution[i].kind, name),
					Level:   "caution",
					Message: reCaution[i].msg,
				})
			}
		}
	}
	return out
}

// AuditRejected 判断是否含危险内容，命中即拒绝。
func AuditRejected(findings []AuditFinding) bool {
	for _, f := range findings {
		if f.Level == "dangerous" {
			return true
		}
	}
	return false
}
