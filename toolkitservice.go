// 「更多」与「实验室」下各工具的服务层。
//
// 这一层只做三件事：接参数、调 internal 里的纯逻辑、把结果包成前端好用的形状。
// 所有需要窗口/对话框的能力都通过注入的 *application.App 拿，服务本身不持全局状态。
package main

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"slatcl-go/internal/account"
	"slatcl-go/internal/assetbus"
	"slatcl-go/internal/launcher"
	"slatcl-go/internal/minecraft"
	"slatcl-go/internal/seedmap"
	"slatcl-go/internal/settings"
	"slatcl-go/internal/skin"
	"slatcl-go/internal/translate"
)

// baseDir 返回程序所在目录。配置、统计、日志都跟着程序走，保持便携。
func baseDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

/* ---------------------------------------------------------------------------
   设置
   --------------------------------------------------------------------------- */

// SettingsService 提供键值配置的读写，界面上「翻译 Key 设置」用它。
type SettingsService struct {
	store *settings.Store
}

// SettingsInfo 告诉界面配置存在哪。
type SettingsInfo struct {
	Dir  string            `json:"dir"`
	Path string            `json:"path"`
	All  map[string]string `json:"all"`
}

// All 返回全部配置。
func (s *SettingsService) All() map[string]string { return s.store.All() }

// Info 返回配置目录与内容。
func (s *SettingsService) Info() SettingsInfo {
	return SettingsInfo{Dir: baseDir(), Path: s.store.Path(), All: s.store.All()}
}

// Set 写一个键。返回空串表示成功，否则是给界面直接显示的错因。
func (s *SettingsService) Set(key, value string) string {
	if err := s.store.Set(key, value); err != nil {
		return "保存失败：" + err.Error()
	}
	return ""
}

/* ---------------------------------------------------------------------------
   种子地图
   --------------------------------------------------------------------------- */

// SeedMapService 负责近似图的生成与精确地图窗口。
type SeedMapService struct {
	app *application.App
	bus *assetbus.Bus
	mu  sync.Mutex
	win *application.WebviewWindow
}

// SaveResult 是通用的「保存成功/失败」结果。
type SaveResult struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	Path  string `json:"path"`
}

// Render 生成近似生物群系图。
// PNG 走共享内存总线，返回的是可直接放进 <img src> 的回环地址，
// 不再把几百 KB 的 base64 塞进 IPC 返回值。
func (s *SeedMapService) Render(req seedmap.Request) seedmap.Result {
	r := seedmap.Render(req)
	if s.bus != nil && r.PNG != "" {
		r.PNG = s.bus.Publish(seedmap.PNGOf(r.PNG), "image/png", "seedmap.png")
	}
	return r
}

// Export 把生成的图导出成 PNG，弹保存对话框。
func (s *SeedMapService) Export(dataURL, suggested string) SaveResult {
	if suggested == "" {
		suggested = "seedmap.png"
	}
	if !strings.HasSuffix(strings.ToLower(suggested), ".png") {
		suggested += ".png"
	}
	dlg := s.app.Dialog.SaveFile()
	dlg.SetOptions(&application.SaveFileDialogOptions{
		Title:    "导出种子地图",
		Filename: suggested,
	})
	path, err := dlg.AddFilter("PNG 图片", "*.png").PromptForSingleSelection()
	if err != nil || path == "" {
		return SaveResult{OK: false, Error: "已取消"}
	}
	if err := skin.SaveFile(path, dataURL); err != nil {
		return SaveResult{OK: false, Error: err.Error()}
	}
	return SaveResult{OK: true, Path: path}
}

// OpenExact 在程序自己的第二个窗口里打开精确地图。
// 已经开着就聚焦并换种子，不开一堆重复窗口。
func (s *SeedMapService) OpenExact(seed string) SaveResult {
	target := "https://minecraftsearch.com/zh-CN/tools/seed-map"
	if v := strings.TrimSpace(seed); v != "" {
		target += "?seed=" + url.QueryEscape(v)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.win != nil {
		s.win.SetURL(target)
		s.win.SetTitle("精确种子地图 · 种子 " + fallbackSeed(seed))
		s.win.Show()
		s.win.Focus()
		return SaveResult{OK: true, Path: target}
	}

	win := s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "seedmap",
		Title:            "精确种子地图 · 种子 " + fallbackSeed(seed),
		Width:            1120,
		Height:           820,
		MinWidth:         720,
		MinHeight:        520,
		URL:              target,
		BackgroundColour: application.NewRGB(255, 255, 255),
		Windows: application.WindowsWindow{
			Theme: application.Light,
		},
	})
	win.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		s.mu.Lock()
		s.win = nil
		s.mu.Unlock()
	})
	win.Show()
	s.win = win
	return SaveResult{OK: true, Path: target}
}

func fallbackSeed(seed string) string {
	if v := strings.TrimSpace(seed); v != "" {
		return v
	}
	return "0"
}

/* ---------------------------------------------------------------------------
   皮肤编辑器
   --------------------------------------------------------------------------- */

// SkinService 负责皮肤的读写。像素编辑在前端画布做。
type SkinService struct {
	app      *application.App
	store    *settings.Store
	bus      *assetbus.Bus
	lastPath string
}

// SkinOpenResult 是打开皮肤的结果。
type SkinOpenResult struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	DataURL string `json:"dataUrl"`
	Path    string `json:"path"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
}

// dataURLFallback 在没有共享内存总线时退回 data URL。
func dataURLFallback(raw []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)
}

// Open 弹文件对话框选一张皮肤。
func (s *SkinService) Open() SkinOpenResult {
	path, err := s.app.Dialog.OpenFile().
		SetTitle("选择皮肤文件").
		AddFilter("PNG 图片", "*.png").
		PromptForSingleSelection()
	if err != nil || path == "" {
		return SkinOpenResult{OK: false, Error: "已取消"}
	}
	// PNG 走共享内存总线，不 base64 塞进 IPC 的 JSON：
	// 一张 64×64 皮肤 base64 后会涨 33%，走管道两端各多一次全量拷贝。
	raw, w, h, err := skin.LoadPNG(path)
	if err != nil {
		return SkinOpenResult{OK: false, Error: err.Error(), Path: path}
	}
	s.lastPath = path
	url := dataURLFallback(raw)
	if s.bus != nil {
		url = s.bus.Publish(raw, "image/png", "skin.png")
	}
	return SkinOpenResult{OK: true, DataURL: url, Path: path, Width: w, Height: h}
}

// Save 保存画布。saveAs 为 true 或此前没存过时弹对话框。
func (s *SkinService) Save(dataURL string, saveAs bool) SaveResult {
	path := s.lastPath
	if saveAs || path == "" {
		dlg := s.app.Dialog.SaveFile()
		dlg.SetOptions(&application.SaveFileDialogOptions{
			Title:    "保存皮肤",
			Filename: "skin.png",
		})
		picked, err := dlg.AddFilter("PNG 图片", "*.png").PromptForSingleSelection()
		if err != nil || picked == "" {
			return SaveResult{OK: false, Error: "已取消"}
		}
		path = picked
	}
	if !strings.HasSuffix(strings.ToLower(path), ".png") {
		path += ".png"
	}
	if err := skin.SaveFile(path, dataURL); err != nil {
		return SaveResult{OK: false, Error: err.Error()}
	}
	s.lastPath = path
	return SaveResult{OK: true, Path: path}
}

// SkinUploadResult 是上传到 Mojang 的结果。
type SkinUploadResult struct {
	OK    bool   `json:"ok"`
	Model string `json:"model"`
	Error string `json:"error,omitempty"`
}

// UploadToMojang 把当前画布上传到微软账号的 Mojang 皮肤。
// model 接受 "steve" / "alex"（Mojang 侧对应 steve / slim）。
// 高清画布会先最近邻缩到 64×64，因为官方只接受这个尺寸。
func (s *SkinService) UploadToMojang(dataURL, model string) SkinUploadResult {
	if model != "alex" && model != "slim" {
		model = "steve"
	}
	mojangModel := model
	if model == "alex" {
		mojangModel = "slim"
	}

	dir := "."
	if s.store != nil {
		if v := s.store.Get("LastGameDir"); strings.TrimSpace(v) != "" {
			if st, err := os.Stat(v); err == nil && st.IsDir() {
				dir = v
			}
		}
	}
	if dir == "." {
		if found := minecraft.Discover(); len(found) > 0 {
			dir = found[0].Path
		}
	}
	acc := account.NewStore(dir).Active()
	if acc == nil || acc.Type != "microsoft" || strings.TrimSpace(acc.AccessToken) == "" || strings.TrimSpace(acc.UUID) == "" {
		return SkinUploadResult{Error: "请先到「启动」页用微软账号登录；离线账号没有 Mojang 皮肤档案"}
	}

	img, err := skin.DecodeDataURL(dataURL)
	if err != nil {
		return SkinUploadResult{Error: err.Error()}
	}
	b := img.Bounds()
	if b.Dx() != skin.Size || (b.Dy() != skin.Size && b.Dy() != 32) {
		img = skin.Resize(img, skin.Size, skin.Size)
	}
	pngBytes, err := skin.EncodePNG(img)
	if err != nil {
		return SkinUploadResult{Error: err.Error()}
	}

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if err := w.WriteField("model", mojangModel); err != nil {
		return SkinUploadResult{Error: err.Error()}
	}
	part, err := w.CreateFormFile("file", "skin.png")
	if err != nil {
		return SkinUploadResult{Error: err.Error()}
	}
	if _, err := part.Write(pngBytes); err != nil {
		return SkinUploadResult{Error: err.Error()}
	}
	if err := w.Close(); err != nil {
		return SkinUploadResult{Error: err.Error()}
	}

	url := "https://api.mojang.com/user/profile/" + acc.UUID + "/skin"
	req, err := http.NewRequest(http.MethodPost, url, &body)
	if err != nil {
		return SkinUploadResult{Error: err.Error()}
	}
	req.Header.Set("Authorization", "Bearer "+acc.AccessToken)
	req.Header.Set("Content-Type", w.FormDataContentType())

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return SkinUploadResult{Error: "连接 Mojang 失败：" + err.Error()}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 180 {
			msg = msg[:180]
		}
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			return SkinUploadResult{Error: "登录凭据已过期，请重新进行微软登录"}
		}
		return SkinUploadResult{Error: "Mojang 拒绝了上传（" + resp.Status + "）：" + msg}
	}
	return SkinUploadResult{OK: true, Model: mojangModel}
}

/* ---------------------------------------------------------------------------
   模组翻译
   --------------------------------------------------------------------------- */

// TranslateService 负责语言文件读取、GLM 翻译与写回。
type TranslateService struct {
	app   *application.App
	store *settings.Store

	mu        sync.Mutex
	docs      map[string]*translate.Document
	order     []string
	packFiles map[string][]translate.LangFile
}

// LangEntry 是暴露给界面的一条键值。
type LangEntry struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

// PickResult 是选完文件后的摘要，预览只带前若干条。
type PickResult struct {
	OK      bool        `json:"ok"`
	Error   string      `json:"error,omitempty"`
	Path    string      `json:"path"`
	Format  string      `json:"format"`
	Total   int         `json:"total"`
	Missing int         `json:"missing"`
	Preview []LangEntry `json:"preview"`
}

// Pick 弹对话框选语言文件，读入内存并返回摘要。
func (s *TranslateService) Pick() PickResult {
	path, err := s.app.Dialog.OpenFile().
		SetTitle("选择要翻译的语言文件").
		AddFilter("语言文件", "*.json;*.lang").
		AddFilter("所有文件", "*.*").
		PromptForSingleSelection()
	if err != nil || path == "" {
		return PickResult{OK: false, Error: "已取消"}
	}
	return s.load(path)
}

func (s *TranslateService) load(path string) PickResult {
	doc, err := translate.Read(path)
	if err != nil {
		return PickResult{OK: false, Error: "读取失败：" + err.Error(), Path: path}
	}
	entries := doc.Entries()

	s.mu.Lock()
	if s.docs == nil {
		s.docs = make(map[string]*translate.Document)
	}
	key := strings.ToLower(path)
	if _, exists := s.docs[key]; !exists {
		s.order = append(s.order, key)
	}
	s.docs[key] = doc
	s.mu.Unlock()

	limit := 40
	if len(entries) < limit {
		limit = len(entries)
	}
	preview := make([]LangEntry, 0, limit)
	for _, e := range entries[:limit] {
		preview = append(preview, LangEntry{Key: e.Key, Text: e.Text})
	}
	return PickResult{
		OK:      true,
		Path:    path,
		Format:  doc.Format(),
		Total:   len(entries),
		Missing: len(doc.MissingKeys()),
		Preview: preview,
	}
}

// TranslateRequest 是一次翻译请求。
type TranslateRequest struct {
	Path string `json:"path"`
	// Code 是目标语言代码：zh_cn / zh_tw / en_us / ja_jp / ko_kr
	Code string `json:"code"`
	// OnlyMissing 为 true 时只翻空条目
	OnlyMissing bool `json:"onlyMissing"`
}

// TranslateResult 返回翻译后的前若干条与统计。
type TranslateResult struct {
	OK      bool        `json:"ok"`
	Error   string      `json:"error,omitempty"`
	Total   int         `json:"total"`
	Changed int         `json:"changed"`
	Preview []LangEntry `json:"preview"`
}

// Translate 同步执行翻译。进度通过 toolkit:translate 事件推送。
func (s *TranslateService) Translate(req TranslateRequest) TranslateResult {
	s.mu.Lock()
	doc := s.docs[strings.ToLower(req.Path)]
	s.mu.Unlock()
	if doc == nil {
		return TranslateResult{OK: false, Error: "文件没有载入，请重新选择"}
	}

	key := s.store.Get("GlmApiKey")
	if strings.TrimSpace(key) == "" {
		return TranslateResult{OK: false, Error: "还没有填写 GLM API Key，先点右上角「翻译 Key」填一个"}
	}
	client := translate.NewClient(key, s.store.Get("GlmModel"))

	entries := doc.Entries()
	targets := make([]string, 0, len(entries))
	keys := make([]string, 0, len(entries))
	missing := doc.MissingKeys()
	missingSet := make(map[string]bool, len(missing))
	for _, m := range missing {
		missingSet[m] = true
	}
	for _, e := range entries {
		if strings.TrimSpace(e.Text) == "" {
			continue // 空条目没有翻译价值
		}
		if req.OnlyMissing && !missingSet[e.Key] {
			continue
		}
		keys = append(keys, e.Key)
		targets = append(targets, e.Text)
	}
	if len(targets) == 0 {
		return TranslateResult{OK: true, Total: len(entries), Changed: 0, Preview: previewOf(entries, 60)}
	}

	lang := translate.TargetByCode(req.Code)
	translated := client.TranslateTexts(targets, lang, func(done, total int) {
		s.emitProgress(done, total)
	})

	updated := make(map[string]string, len(keys))
	for i, k := range keys {
		if strings.TrimSpace(translated[i]) != "" {
			updated[k] = translated[i]
		}
	}
	doc.SetTexts(updated)

	return TranslateResult{
		OK:      true,
		Total:   len(entries),
		Changed: len(updated),
		Preview: previewOf(doc.Entries(), 60),
	}
}

func (s *TranslateService) emitProgress(done, total int) {
	s.app.Event.Emit("toolkit:translate", map[string]any{"done": done, "total": total})
}

func previewOf(entries []translate.Entry, limit int) []LangEntry {
	n := len(entries)
	if n > limit {
		n = limit
	}
	out := make([]LangEntry, 0, n)
	for _, e := range entries[:n] {
		out = append(out, LangEntry{Key: e.Key, Text: e.Text})
	}
	return out
}

// SaveTarget 把译文写成目标语言文件，默认放在源文件同目录、同名同扩展名。
func (s *TranslateService) SaveTarget(req TranslateRequest) SaveResult {
	s.mu.Lock()
	doc := s.docs[strings.ToLower(req.Path)]
	s.mu.Unlock()
	if doc == nil {
		return SaveResult{OK: false, Error: "文件没有载入，请重新选择"}
	}

	dir := filepath.Dir(req.Path)
	ext := filepath.Ext(req.Path)
	code := req.Code
	if code == "" {
		code = "zh_cn"
	}
	suggested := code + ext

	dlg := s.app.Dialog.SaveFile()
	dlg.SetOptions(&application.SaveFileDialogOptions{
		Title:     "保存译文",
		Filename:  suggested,
		Directory: dir,
	})
	path, err := dlg.AddFilter("语言文件", "*"+ext).PromptForSingleSelection()
	if err != nil || path == "" {
		return SaveResult{OK: false, Error: "已取消"}
	}
	if err := doc.WriteTo(path); err != nil {
		return SaveResult{OK: false, Error: "写入失败：" + err.Error()}
	}
	return SaveResult{OK: true, Path: path}
}

// RevealInExplorer 在资源管理器里定位文件，翻译/皮肤保存后都好用。
func (s *TranslateService) RevealInExplorer(path string) {
	reveal(path)
}

/* ---------------------------------------------------------------------------
   整包汉化 Agent
   --------------------------------------------------------------------------- */

// PackPickResult 是选中整包后的摘要。
type PackPickResult struct {
	OK      bool        `json:"ok"`
	Error   string      `json:"error,omitempty"`
	Path    string      `json:"path"`
	IsDir   bool        `json:"isDir"`
	Files   []string    `json:"files"`
	Total   int         `json:"total"`
	Unique  int         `json:"unique"`
	Preview []LangEntry `json:"preview"`
}

// PackTranslateRequest 是一次整包汉化请求。
type PackTranslateRequest struct {
	Path     string `json:"path"`
	Code     string `json:"code"`
	Endpoint string `json:"endpoint"`
	APIKey   string `json:"apiKey"`
	Model    string `json:"model"`
}

// PackTranslateResult 是整包汉化结果。
type PackTranslateResult struct {
	OK      bool        `json:"ok"`
	Error   string      `json:"error,omitempty"`
	Changed int         `json:"changed"`
	Total   int         `json:"total"`
	OutPath string      `json:"outPath"`
	Preview []LangEntry `json:"preview"`
}

// PickPackForTranslate 弹对话框选整个模组（jar/zip）或资源目录。
func (s *TranslateService) PickPackForTranslate() PackPickResult {
	path, err := s.app.Dialog.OpenFile().
		SetTitle("选择要汉化的模组或语言目录").
		AddFilter("模组/压缩包", "*.jar;*.zip").
		AddFilter("所有文件", "*.*").
		PromptForSingleSelection()
	if err != nil || path == "" {
		return PackPickResult{OK: false, Error: "已取消"}
	}
	return s.inspectPack(path)
}

// PickLangDir 选择一个资源目录做整包汉化。
func (s *TranslateService) PickLangDir() PackPickResult {
	path, err := s.app.Dialog.OpenFile().
		SetTitle("选择含 lang 目录的资源文件夹").
		CanChooseFiles(false).
		CanChooseDirectories(true).
		PromptForSingleSelection()
	if err != nil || path == "" {
		return PackPickResult{OK: false, Error: "已取消"}
	}
	return s.inspectPack(path)
}

func (s *TranslateService) inspectPack(path string) PackPickResult {
	files, err := translate.Collect(path)
	if err != nil {
		return PackPickResult{OK: false, Error: "读取失败：" + err.Error(), Path: path}
	}
	s.mu.Lock()
	if s.packFiles == nil {
		s.packFiles = make(map[string][]translate.LangFile)
	}
	s.packFiles[strings.ToLower(path)] = files
	s.mu.Unlock()

	plan := translate.BuildPlan(files)
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, f.Name)
	}
	prev := []LangEntry{}
	for i, t := range plan.Texts {
		if i >= 30 {
			break
		}
		prev = append(prev, LangEntry{Key: plan.Keys[i], Text: t})
	}
	st, _ := os.Stat(path)
	return PackPickResult{
		OK: true, Path: path, IsDir: st != nil && st.IsDir(),
		Files: names, Total: len(plan.Texts), Unique: len(plan.Texts), Preview: prev,
	}
}

// TranslatePack 执行整包汉化：扫描 → 术语一致批量翻译 → 写回完整包。
func (s *TranslateService) TranslatePack(req PackTranslateRequest) PackTranslateResult {
	s.mu.Lock()
	files := s.packFiles[strings.ToLower(req.Path)]
	s.mu.Unlock()
	if len(files) == 0 {
		return PackTranslateResult{OK: false, Error: "包没有载入，请重新选择"}
	}
	// 模型配置：请求里带了就用，否则读设置；都不填则明确报错，不再默认走垃圾 Key。
	endpoint := strings.TrimSpace(req.Endpoint)
	apiKey := strings.TrimSpace(req.APIKey)
	model := strings.TrimSpace(req.Model)
	if endpoint == "" {
		endpoint = strings.TrimSpace(s.store.Get("TranslateEndpoint"))
	}
	if apiKey == "" {
		apiKey = strings.TrimSpace(s.store.Get("TranslateAPIKey"))
	}
	if model == "" {
		model = strings.TrimSpace(s.store.Get("TranslateModel"))
	}
	if apiKey == "" {
		return PackTranslateResult{OK: false, Error: "整包汉化需要配置模型 Key。请到「设置 → 翻译」填写 OpenAI 兼容端点与 Key"}
	}

	plan := translate.BuildPlan(files)
	agent := translate.NewAgent(translate.AgentConfig{
		Endpoint: endpoint,
		APIKey:   apiKey,
		Model:    model,
		Target:   translate.TargetByCode(req.Code),
	})
	agent.OnProgress = func(done, total int) { s.emitProgress(done, total) }
	changed, err := agent.Run(plan, 20)
	if err != nil {
		return PackTranslateResult{OK: false, Error: err.Error()}
	}

	st, _ := os.Stat(req.Path)
	isDir := st != nil && st.IsDir()
	outPath := ""
	if isDir {
		outPath = strings.TrimSuffix(req.Path, string(os.PathSeparator)) + "_zh_cn"
		if err := translate.WriteDir(outPath, files); err != nil {
			return PackTranslateResult{OK: false, Error: "写出失败：" + err.Error()}
		}
	} else {
		ext := filepath.Ext(req.Path)
		outPath = strings.TrimSuffix(req.Path, ext) + "_zh_cn" + ext
		if err := translate.WriteZip(req.Path, outPath, files); err != nil {
			return PackTranslateResult{OK: false, Error: "写出失败：" + err.Error()}
		}
	}

	// 预览取首个文件的前若干条
	prev := []LangEntry{}
	if len(files) > 0 {
		prev = previewOf(files[0].Doc.Entries(), 40)
	}
	return PackTranslateResult{OK: true, Changed: changed, Total: plan.Targets, OutPath: outPath, Preview: prev}
}

/* ---------------------------------------------------------------------------
   启动器管理
   --------------------------------------------------------------------------- */

// LauncherService 负责扫描本机启动器与启停。
type LauncherService struct {
	app   *application.App
	store *settings.Store
}

func (s *LauncherService) statsPath() string {
	return filepath.Join(baseDir(), "LabLaunchers.json")
}

// Scan 扫描本机启动器。
func (s *LauncherService) Scan() []launcher.Entry {
	return launcher.Scan(s.statsPath())
}

// Launch 启动指定启动器并记一次使用。
func (s *LauncherService) Launch(path, name string) string {
	if err := launcher.Launch(path); err != nil {
		return "启动失败：" + err.Error()
	}
	launcher.RecordUse(launcher.Entry{Path: path, Name: name}, s.statsPath())
	return ""
}

// KillAll 结束所有已知启动器进程，返回结束数量。
func (s *LauncherService) KillAll() int {
	entries := launcher.Scan(s.statsPath())
	return launcher.KillAll(entries)
}

// Add 手动添加一个 exe。
func (s *LauncherService) Add() PickEntry {
	path, err := s.app.Dialog.OpenFile().
		SetTitle("选择启动器程序").
		AddFilter("可执行文件", "*.exe").
		PromptForSingleSelection()
	if err != nil || path == "" {
		return PickEntry{OK: false, Error: "已取消"}
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	for _, k := range launcher.Known {
		if strings.EqualFold(k.Exe, filepath.Base(path)) {
			name = k.Name
			break
		}
	}
	return PickEntry{OK: true, Name: name, Path: path}
}

// PickEntry 是手动添加的返回值。
type PickEntry struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	Name  string `json:"name"`
	Path  string `json:"path"`
}

// OpenFolder 打开启动器所在目录。
func (s *LauncherService) OpenFolder(path string) {
	if path == "" {
		return
	}
	_ = exec.Command("explorer", "/select,", path).Start()
}

/* ---------------------------------------------------------------------------
   杂项
   --------------------------------------------------------------------------- */

// reveal 用资源管理器选中文件。
func reveal(path string) {
	if path == "" {
		return
	}
	cmd := exec.Command("explorer", "/select,", path)
	cmd.SysProcAttr = hiddenSysProc()
	_ = cmd.Start()
}

// Today 让前端能拿到本地时间做「最近使用」之类的展示。
func (s *SettingsService) Today() string {
	return time.Now().Format("2006-01-02 15:04")
}

// Keys 返回设置里出现过的键，调试用。
func (s *SettingsService) Keys() []string {
	all := s.store.All()
	out := make([]string, 0, len(all))
	for k := range all {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// hiddenSysProc 让外部命令不闪黑窗。
func hiddenSysProc() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
