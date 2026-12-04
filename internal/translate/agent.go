// Agent 是整包汉化引擎：把整个模组（jar/zip）或资源目录里的所有语言文件
// 一次性收集、带术语表批量翻译、再原样写回，而不是只翻单个文件。
//
// 它做的事更接近一个小型 agent：
//  1. 扫描包结构，识别 assets/<namespace>/lang/*.json 与 *.lang；
//  2. 汇总全部待译条目，去重后分批送模型，保证术语前后一致；
//  3. 把译文回填到各自文件，保留键顺序、非字符串值和文件格式；
//  4. 输出完整的汉化包，可另存为新文件。
package translate

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// LangFile 是包里的一个语言文件。
type LangFile struct {
	Name string    `json:"name"`
	Ext  string    `json:"ext"`
	Doc  *Document `json:"-"`
}

// Globs 识别语言文件路径。
var (
	jsonLangRE = regexp.MustCompile(`(?i)(^|/)assets/[^/]+/lang/[^/]+\.json$`)
	langLangRE = regexp.MustCompile(`(?i)(^|/)assets/[^/]+/lang/[^/]+\.lang$`)
	legacyRE   = regexp.MustCompile(`(?i)(^|/)(en_us|en_gb|zh_cn)\.(json|lang)$`)
)

func isLangFile(name string) bool {
	n := filepath.ToSlash(name)
	return jsonLangRE.MatchString(n) || langLangRE.MatchString(n) || legacyRE.MatchString(n)
}

// CollectFromZip 从 zip/jar 里收集语言文件。
func CollectFromZip(path string) ([]LangFile, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	out := []LangFile{}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !isLangFile(f.Name) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(rc, 16<<20))
		_ = rc.Close()
		if err != nil {
			continue
		}
		doc, err := Parse(f.Name, raw)
		if err != nil {
			continue
		}
		out = append(out, LangFile{Name: f.Name, Ext: filepath.Ext(f.Name), Doc: doc})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// CollectFromDir 从目录里递归收集语言文件。
func CollectFromDir(dir string) ([]LangFile, error) {
	out := []LangFile{}
	err := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() || !isLangFile(p) {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		doc, err := Parse(filepath.ToSlash(rel), raw)
		if err != nil {
			return nil
		}
		out = append(out, LangFile{Name: filepath.ToSlash(rel), Ext: filepath.Ext(p), Doc: doc})
		return nil
	})
	return out, err
}

// Collect 自动判断路径类型并收集。
func Collect(path string) ([]LangFile, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return CollectFromDir(path)
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".jar" || ext == ".zip" {
		return CollectFromZip(path)
	}
	// 单个语言文件也支持，当作只有一个文件的包
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc, err := Parse(filepath.Base(path), raw)
	if err != nil {
		return nil, err
	}
	return []LangFile{{Name: filepath.Base(path), Ext: ext, Doc: doc}}, nil
}

// Plan 是翻译计划：去重后的全部待译文本。
type Plan struct {
	Texts   []string
	Owners  []int // 每条文本属于哪个文件
	Keys    []string
	Files   []LangFile
	Targets int
}

// BuildPlan 汇总所有文件里非空条目，去重后生成计划。
func BuildPlan(files []LangFile) *Plan {
	p := &Plan{Files: files}
	seen := make(map[string]int)
	for i, f := range files {
		for _, e := range f.Doc.Entries() {
			text := strings.TrimSpace(e.Text)
			if text == "" {
				continue
			}
			if idx, ok := seen[text]; ok {
				_ = idx
				continue // 同一原文只翻一次，保证术语一致
			}
			seen[text] = len(p.Texts)
			p.Texts = append(p.Texts, text)
			p.Owners = append(p.Owners, i)
			p.Keys = append(p.Keys, e.Key)
		}
	}
	p.Targets = len(p.Texts)
	return p
}

// AgentConfig 是模型配置。支持任何 OpenAI 兼容端点。
type AgentConfig struct {
	Endpoint string // 如 https://api.openai.com/v1/chat/completions
	APIKey   string
	Model    string
	Target   string // 目标语言中文名，如「简体中文」
}

// Agent 整包汉化执行器。
type Agent struct {
	Cfg        AgentConfig
	HTTP       *http.Client
	OnProgress func(done, total int)
}

// NewAgent 构造执行器，空端点回退到内置的服务端代理地址。
func NewAgent(cfg AgentConfig) *Agent {
	if strings.TrimSpace(cfg.Endpoint) == "" {
		cfg.Endpoint = "https://api.openai.com/v1/chat/completions"
	}
	if strings.TrimSpace(cfg.Model) == "" {
		cfg.Model = "gpt-4o-mini"
	}
	return &Agent{Cfg: cfg, HTTP: &http.Client{Timeout: 120 * time.Second}}
}

// glossaryPrompt 构造带术语表的系统提示词。
func (a *Agent) glossaryPrompt(glossary map[string]string) string {
	var b strings.Builder
	b.WriteString("你是资深 Minecraft 模组本地化专家。把用户给出的 JSON 条目翻译成")
	b.WriteString(a.Cfg.Target)
	b.WriteString("。要求：\n")
	b.WriteString("1. 只输出一个 JSON 对象，键是输入编号的字符串，值是译文；不要解释、不要代码块。\n")
	b.WriteString("2. 保留 %s/%d/{0}/\\n/§a 等占位符与颜色码，不得改动。\n")
	b.WriteString("3. 专有名词（人名、地名、物品 ID、命令）保留原文不译。\n")
	b.WriteString("4. 译文自然地道，符合中文模组社区习惯，不要机翻腔。\n")
	if len(glossary) > 0 {
		b.WriteString("5. 以下术语必须严格按给定译法，保证全包一致：\n")
		keys := make([]string, 0, len(glossary))
		for k := range glossary {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			b.WriteString("   " + k + " = " + glossary[k] + "\n")
		}
	}
	return b.String()
}

// translateBatch 翻译一批文本，返回与输入等长的译文。
func (a *Agent) translateBatch(texts []string, glossary map[string]string) []string {
	out := make([]string, len(texts))
	copy(out, texts)

	payload := make(map[string]string, len(texts))
	for i, t := range texts {
		payload[fmt.Sprint(i)] = t
	}
	user, _ := json.Marshal(payload)

	type message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	body, _ := json.Marshal(map[string]any{
		"model":       a.Cfg.Model,
		"messages":    []message{{Role: "system", Content: a.glossaryPrompt(glossary)}, {Role: "user", Content: string(user)}},
		"temperature": 0.2,
	})

	req, err := http.NewRequest(http.MethodPost, a.Cfg.Endpoint, bytes.NewReader(body))
	if err != nil {
		return out
	}
	req.Header.Set("Content-Type", "application/json")
	if a.Cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+a.Cfg.APIKey)
	}
	resp, err := a.HTTP.Do(req)
	if err != nil {
		return out
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return out
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(raw, &parsed) != nil || len(parsed.Choices) == 0 {
		return out
	}
	answer := parsed.Choices[0].Message.Content
	answer = strings.TrimSpace(answer)
	if i := strings.Index(answer, "{"); i >= 0 {
		if j := strings.LastIndex(answer, "}"); j > i {
			answer = answer[i : j+1]
		}
	}
	var got map[string]string
	if json.Unmarshal([]byte(answer), &got) != nil {
		return out
	}
	for k, v := range got {
		idx, err := strconv.Atoi(k)
		if err == nil && idx >= 0 && idx < len(out) && strings.TrimSpace(v) != "" {
			out[idx] = v
		}
	}
	return out
}

// Run 执行整包汉化，返回更新条目数。
func (a *Agent) Run(plan *Plan, batchSize int) (int, error) {
	if batchSize <= 0 {
		batchSize = 20
	}
	glossary := map[string]string{}

	translated := make([]string, len(plan.Texts))
	copy(translated, plan.Texts)
	for start := 0; start < len(plan.Texts); start += batchSize {
		end := start + batchSize
		if end > len(plan.Texts) {
			end = len(plan.Texts)
		}
		done := a.translateBatch(plan.Texts[start:end], glossary)
		copy(translated[start:end], done)
		if a.OnProgress != nil {
			a.OnProgress(end, len(plan.Texts))
		}
	}

	// 回填到各自文件：按原文匹配，一个原文可能被多个键引用
	updated := 0
	transMap := make(map[string]string, len(plan.Texts))
	for i, src := range plan.Texts {
		transMap[src] = translated[i]
	}
	for _, f := range plan.Files {
		for _, e := range f.Doc.Entries() {
			if v, ok := transMap[strings.TrimSpace(e.Text)]; ok && v != e.Text {
				f.Doc.SetText(e.Key, v)
				updated++
			}
		}
	}
	return updated, nil
}

// WriteZip 把汉化后的文件写回一个新的 zip/jar，未改动的文件原样复制。
func WriteZip(srcPath, outPath string, files []LangFile) error {
	src, err := zip.OpenReader(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()

	byName := make(map[string]*LangFile, len(files))
	for i := range files {
		byName[files[i].Name] = &files[i]
	}

	fo, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer fo.Close()
	zw := zip.NewWriter(fo)

	for _, f := range src.File {
		if lf, ok := byName[f.Name]; ok {
			data, err := lf.Doc.FormatBytes()
			if err != nil {
				return err
			}
			w, err := zw.Create(f.Name)
			if err != nil {
				return err
			}
			if _, err := w.Write(data); err != nil {
				return err
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, err = io.Copy(w, rc)
		_ = rc.Close()
		if err != nil {
			return err
		}
	}
	return zw.Close()
}

// WriteDir 把汉化后的文件写回目录树。
func WriteDir(outDir string, files []LangFile) error {
	for _, f := range files {
		data, err := f.Doc.FormatBytes()
		if err != nil {
			return err
		}
		full := filepath.Join(outDir, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
