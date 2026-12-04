package minecraft

import (
	"archive/zip"
	"bufio"
	"crypto/md5"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// LaunchOptions 是一次启动的全部输入。
type LaunchOptions struct {
	GameDir    string `json:"gameDir"`
	VersionID  string `json:"versionId"`
	JavaPath   string `json:"javaPath"`
	PlayerName string `json:"playerName"`
	// 微软账号要带真实 UUID 与令牌；留空则按离线账号处理
	UUID        string   `json:"uuid"`
	AccessToken string   `json:"accessToken"`
	UserType    string   `json:"userType"`
	MemoryMB    int      `json:"memoryMb"`
	Width       int      `json:"width"`
	Height      int      `json:"height"`
	ExtraJVM    []string `json:"extraJvm"`
	ExtraGame   []string `json:"extraGame"`
	Fullscreen  bool     `json:"fullscreen"`
}

// Prepared 是拼装完成的启动计划，界面可以先把这些信息显示出来。
type Prepared struct {
	Exe            string   `json:"exe"`
	Args           []string `json:"args"`
	Dir            string   `json:"dir"`
	MainClass      string   `json:"mainClass"`
	ClasspathCount int      `json:"classpathCount"`
	NativesDir     string   `json:"nativesDir"`
	Missing        []string `json:"missing"`
	Warnings       []string `json:"warnings"`
}

// JVMPreset 是界面上的内存档位，避免用户对着数字发愁。
var JVMPreset = []int{1024, 2048, 3072, 4096, 6144, 8192}

// OfflineUUID 按 Java 版的离线规则生成 UUID：
// 对 "OfflinePlayer:<名字>" 取 MD5，再把版本位置成 3、变体位成 RFC 4122。
func OfflineUUID(name string) string {
	h := md5.Sum([]byte("OfflinePlayer:" + name))
	h[6] = (h[6] & 0x0f) | 0x30
	h[8] = (h[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// Prepare 解析版本、收集类路径、解压 natives、拼出完整命令行。
// 返回的 Prepared 不是进程，只是「将要执行的命令」，便于界面预览。
func Prepare(opts LaunchOptions) (*Prepared, error) {
	if opts.GameDir == "" {
		return nil, fmt.Errorf("还没指定游戏目录")
	}
	if opts.VersionID == "" {
		return nil, fmt.Errorf("还没选择版本")
	}
	v, err := Resolve(opts.GameDir, opts.VersionID)
	if err != nil {
		return nil, err
	}

	features := map[string]bool{}
	libDir := filepath.Join(opts.GameDir, "libraries")
	nativesDir := filepath.Join(opts.GameDir, "versions", opts.VersionID, "natives")

	p := &Prepared{
		Exe:        opts.JavaPath,
		Dir:        opts.GameDir,
		MainClass:  v.MainClass,
		NativesDir: nativesDir,
	}

	// 1) 类路径：所有命中规则的库 + 客户端 jar
	var classpath []string
	for _, lib := range v.Libraries {
		if !lib.allowed(features) {
			continue
		}
		if art := lib.Downloads.Artifact; art != nil && art.Path != "" {
			full := filepath.Join(libDir, filepath.FromSlash(art.Path))
			if _, err := os.Stat(full); err != nil {
				p.Missing = append(p.Missing, art.Path)
				continue
			}
			classpath = append(classpath, full)
		}
	}

	clientJar := ""
	candidates := []string{v.Jar}
	candidates = append(candidates, v.jarChain...)
	candidates = append(candidates, opts.VersionID, v.ID)
	for _, id := range candidates {
		if id == "" {
			continue
		}
		candidate := filepath.Join(opts.GameDir, "versions", id, id+".jar")
		if _, err := os.Stat(candidate); err == nil {
			clientJar = candidate
			break
		}
	}
	if clientJar == "" {
		p.Warnings = append(p.Warnings, "没找到客户端 jar，版本可能没下载完整")
	} else {
		classpath = append(classpath, clientJar)
	}
	p.ClasspathCount = len(classpath)

	// 2) natives：只解压当前平台的 classifier，先清空再解，避免旧 dll 残留
	if err := extractNatives(v, libDir, nativesDir, features, p); err != nil {
		p.Warnings = append(p.Warnings, "解压 natives 失败："+err.Error())
	}

	// 3) 变量表
	assetsRoot := filepath.Join(opts.GameDir, "assets")
	assetsIndex := v.AssetIndex.ID
	if assetsIndex == "" {
		assetsIndex = v.Assets
	}
	if assetsIndex == "" {
		assetsIndex = "legacy"
	}
	player := strings.TrimSpace(opts.PlayerName)
	if player == "" {
		player = "Player"
	}
	uuid := opts.UUID
	if uuid == "" {
		uuid = OfflineUUID(player)
	}
	token := opts.AccessToken
	if token == "" {
		token = "0"
	}
	userType := opts.UserType
	if userType == "" {
		userType = "legacy"
	}
	versionType := v.Type
	if versionType == "" {
		versionType = "release"
	}

	vars := map[string]string{
		"${natives_directory}":   nativesDir,
		"${launcher_name}":       "SLATCL",
		"${launcher_version}":    "1.0.0",
		"${classpath}":           strings.Join(classpath, string(filepath.ListSeparator)),
		"${classpath_separator}": string(filepath.ListSeparator),
		"${library_directory}":   libDir,
		"${version_name}":        opts.VersionID,
		"${version_type}":        versionType,
		"${game_directory}":      opts.GameDir,
		"${assets_root}":         assetsRoot,
		"${game_assets}":         filepath.Join(assetsRoot, "virtual", "legacy"),
		"${assets_index_name}":   assetsIndex,
		"${auth_player_name}":    player,
		"${auth_uuid}":           uuid,
		"${auth_access_token}":   token,
		"${auth_session}":        "-",
		"${user_type}":           userType,
		"${user_properties}":     "{}",
		"${clientid}":            "",
		"${auth_xuid}":           "",
		"${resolution_width}":    strconv.Itoa(maxInt(opts.Width, 854)),
		"${resolution_height}":   strconv.Itoa(maxInt(opts.Height, 480)),
	}
	replacer := buildReplacer(vars)

	// 4) JVM 参数
	versionJVM := v.Arguments.JVM.Flatten(features)

	// 版本自带的 -D 参数优先级更高，默认值里同名的就不要再加一遍
	verKeys := make(map[string]bool)
	for _, a := range versionJVM {
		if strings.HasPrefix(a, "-D") {
			if k, _, ok := strings.Cut(a, "="); ok {
				verKeys[k] = true
			}
		}
	}

	jvm := []string{
		"-Xmx" + strconv.Itoa(maxInt(opts.MemoryMB, 1024)) + "m",
		"-Xms" + strconv.Itoa(maxInt(opts.MemoryMB/4, 512)) + "m",
	}
	defaults := []string{
		"-Djava.library.path=" + nativesDir,
		"-Dminecraft.launcher.brand=SLATCL",
		"-Dminecraft.launcher.version=1.0.0",
		"-Dfile.encoding=UTF-8",
	}
	for _, d := range defaults {
		if k, _, ok := strings.Cut(d, "="); ok && verKeys[k] {
			continue
		}
		jvm = append(jvm, d)
	}
	// G1 在 Java 8 之后体感更稳，老版本不加
	if opts.MemoryMB >= 2048 {
		jvm = append(jvm, "-XX:+UseG1GC", "-XX:G1NewSizePercent=20", "-XX:MaxGCPauseMillis=50")
	}
	hasCP := false
	for _, a := range versionJVM {
		if a == "-cp" || a == "-classpath" || strings.HasPrefix(a, "-Djava.library.path") {
			if a == "-cp" || a == "-classpath" {
				hasCP = true
			}
		}
	}
	for _, a := range versionJVM {
		jvm = append(jvm, replacer.Replace(a))
	}
	if !hasCP {
		jvm = append(jvm, "-cp", replacer.Replace("${classpath}"))
	}
	jvm = append(jvm, opts.ExtraJVM...)

	// 5) 游戏参数：新版本走 arguments.game，老版本走 minecraftArguments
	var game []string
	if len(v.Arguments.Game) > 0 {
		for _, a := range v.Arguments.Game.Flatten(features) {
			game = append(game, replacer.Replace(a))
		}
	} else if v.MinecraftArguments != "" {
		for _, a := range strings.Fields(v.MinecraftArguments) {
			game = append(game, replacer.Replace(a))
		}
	} else {
		return nil, fmt.Errorf("这个版本没有任何游戏参数，文件可能不完整")
	}

	// 分辨率：新版参数里不带，需要自己补；老版通常也没有
	if !contains(game, "--width") {
		game = append(game, "--width", strconv.Itoa(maxInt(opts.Width, 854)))
		game = append(game, "--height", strconv.Itoa(maxInt(opts.Height, 480)))
	}
	if opts.Fullscreen && !contains(game, "--fullscreen") {
		game = append(game, "--fullscreen")
	}
	game = append(game, opts.ExtraGame...)

	args := append(jvm, v.MainClass)
	args = append(args, game...)
	p.Args = args
	return p, nil
}

// buildReplacer 一次性替换所有变量。用 Replacer 而不是循环 Replace，
// 避免替换出来的内容又被后续规则二次替换（用户名里带 ${} 时尤其重要）。
func buildReplacer(vars map[string]string) *strings.Replacer {
	pairs := make([]string, 0, len(vars)*2)
	for k, v := range vars {
		pairs = append(pairs, k, v)
	}
	return strings.NewReplacer(pairs...)
}

// extractNatives 解压 natives jar 到指定目录。
func extractNatives(v *VersionJSON, libDir, nativesDir string, features map[string]bool, p *Prepared) error {
	// 先清空，防止上一次启动残留的旧 dll 被优先加载
	if err := os.RemoveAll(nativesDir); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(nativesDir, 0o755); err != nil {
		return err
	}

	for _, lib := range v.Libraries {
		if !lib.allowed(features) {
			continue
		}
		classifier := lib.nativeClassifier()
		if classifier == "" {
			continue
		}
		art := lib.Downloads.Classifiers[classifier]
		if art == nil || art.Path == "" {
			continue
		}
		jarPath := filepath.Join(libDir, filepath.FromSlash(art.Path))
		if _, err := os.Stat(jarPath); err != nil {
			p.Missing = append(p.Missing, art.Path)
			continue
		}
		if err := unzip(jarPath, nativesDir, lib.Extract); err != nil {
			p.Warnings = append(p.Warnings, "解压 "+filepath.Base(jarPath)+" 失败："+err.Error())
		}
	}
	return nil
}

// unzip 把 jar 里的文件展开到 target，按 extract.exclude 跳过 META-INF 之类。
func unzip(src, target string, extract *struct {
	Exclude []string `json:"exclude"`
}) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()

	var excludes []string
	if extract != nil {
		excludes = extract.Exclude
	}

	for _, f := range r.File {
		name := f.Name
		if strings.HasSuffix(name, "/") {
			continue
		}
		skip := false
		for _, ex := range excludes {
			if strings.HasPrefix(name, ex) {
				skip = true
				break
			}
		}
		if skip || strings.HasPrefix(name, "META-INF/") {
			continue
		}
		// 只取文件名，natives 不需要目录结构
		base := filepath.Base(name)
		if base == "" || base == "." {
			continue
		}
		dst := filepath.Join(target, base)
		if err := writeZipFile(f, dst); err != nil {
			return err
		}
	}
	return nil
}

func writeZipFile(f *zip.File, dst string) error {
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

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

/* ---------------------------------------------------------------------------
   进程
   --------------------------------------------------------------------------- */

// Runner 管一个游戏进程。同一时间只允许一个实例。
type Runner struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	running bool
	started int64
}

// Start 拉起进程，日志逐行回调。onExit 在进程结束时调用，参数是退出码。
func (r *Runner) Start(p *Prepared, onLine func(string), onExit func(code int)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running {
		return fmt.Errorf("游戏已经在运行了")
	}
	if p.Exe == "" {
		return fmt.Errorf("没有指定 Java 路径")
	}

	cmd := exec.Command(p.Exe, p.Args...)
	cmd.Dir = p.Dir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: false, CreationFlags: 0x00000200} // CREATE_NEW_PROCESS_GROUP

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动失败：%w", err)
	}
	r.cmd = cmd
	r.running = true

	pump := func(rd io.Reader) {
		sc := bufio.NewScanner(rd)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			if onLine != nil {
				onLine(sc.Text())
			}
		}
	}
	go pump(stdout)
	go pump(stderr)

	go func() {
		err := cmd.Wait()
		code := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else {
				code = -1
			}
		}
		r.mu.Lock()
		r.running = false
		r.cmd = nil
		r.mu.Unlock()
		if onExit != nil {
			onExit(code)
		}
	}()
	return nil
}

// Stop 结束进程。先走 taskkill，超时再强制。
func (r *Runner) Stop() bool {
	r.mu.Lock()
	cmd := r.cmd
	running := r.running
	r.mu.Unlock()
	if !running || cmd == nil || cmd.Process == nil {
		return false
	}
	// Java 的窗口关闭不等于退出，直接 taskkill 更可靠
	kill := exec.Command("taskkill", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F")
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := kill.Run(); err != nil {
		_ = cmd.Process.Kill()
	}
	return true
}

// Running 报告进程是否还活着。
func (r *Runner) Running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}
