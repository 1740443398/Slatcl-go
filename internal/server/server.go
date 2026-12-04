// Package server 负责开服：服务端下载、properties 读写、控制台进程与插件管理。
package server

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"slatcl-go/internal/fetch"
)

// Info 是一个服务端实例。
type Info struct {
	Name        string    `json:"name"`
	Path        string    `json:"path"`
	Type        string    `json:"type"`
	Version     string    `json:"version"`
	Jar         string    `json:"jar"`
	Port        int       `json:"port"`
	MOTD        string    `json:"motd"`
	OnlineMode  bool      `json:"onlineMode"`
	MaxPlayers  int       `json:"maxPlayers"`
	Plugins     int       `json:"plugins"`
	MemoryMB    int       `json:"memoryMb"`
	Modified    time.Time `json:"modified"`
	HasEULA     bool      `json:"hasEula"`
	WorldSizeMB int64     `json:"worldSizeMb"`
}

// List 扫描根目录下的服务端（每个子目录有 server.properties 或 *.jar）。
func List(root string) []Info {
	ents, err := os.ReadDir(root)
	if err != nil {
		return []Info{}
	}
	out := []Info{}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(root, e.Name())
		if info, err := Detect(p); err == nil {
			info.Name = e.Name()
			out = append(out, *info)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Modified.After(out[j].Modified) })
	return out
}

// Detect 读一个目录，判断是不是服务端。
func Detect(dir string) (*Info, error) {
	props := filepath.Join(dir, "server.properties")
	raw, err := os.ReadFile(props)
	if err != nil {
		// 没有 properties 但有 jar 也算（还没首次启动）
		jars, _ := filepath.Glob(filepath.Join(dir, "*.jar"))
		if len(jars) == 0 {
			return nil, fmt.Errorf("不是服务端目录")
		}
		st, _ := os.Stat(jars[0])
		return &Info{Path: dir, Jar: filepath.Base(jars[0]), Port: 25565, MaxPlayers: 20, MemoryMB: 4096, Modified: modTime(st)}, nil
	}
	kv := parseProps(string(raw))
	info := &Info{
		Path:       dir,
		Port:       atoi(kv["server-port"], 25565),
		MOTD:       kv["motd"],
		OnlineMode: kv["online-mode"] != "false",
		MaxPlayers: atoi(kv["max-players"], 20),
		MemoryMB:   4096,
		Version:    strings.TrimPrefix(kv["version"], " "),
		HasEULA:    eulaAccepted(dir),
	}
	if jars, _ := filepath.Glob(filepath.Join(dir, "*.jar")); len(jars) > 0 {
		info.Jar = filepath.Base(jars[0])
	}
	plugins, _ := os.ReadDir(filepath.Join(dir, "plugins"))
	for _, p := range plugins {
		if strings.HasSuffix(strings.ToLower(p.Name()), ".jar") {
			info.Plugins++
		}
	}
	if st, err := os.Stat(filepath.Join(dir, "world")); err == nil && st.IsDir() {
		var total int64
		_ = filepath.Walk(filepath.Join(dir, "world"), func(_ string, fi os.FileInfo, err error) error {
			if err == nil && fi != nil && !fi.IsDir() {
				total += fi.Size()
			}
			return nil
		})
		info.WorldSizeMB = total / (1 << 20)
	}
	info.Modified = modTime(nil)
	if st, err := os.Stat(props); err == nil {
		info.Modified = st.ModTime()
	}
	return info, nil
}

func modTime(st os.FileInfo) time.Time {
	if st == nil {
		return time.Now()
	}
	return st.ModTime()
}

func atoi(s string, def int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
		return v
	}
	return def
}

func eulaAccepted(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "eula.txt"))
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(raw)), "eula=true")
}

func parseProps(s string) map[string]string {
	kv := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if i := strings.IndexByte(line, '='); i > 0 {
			kv[strings.TrimSpace(line[:i])] = strings.TrimSpace(line[i+1:])
		}
	}
	return kv
}

// ReadProperties 读配置。
func ReadProperties(dir string) (map[string]string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "server.properties"))
	if err != nil {
		return map[string]string{}, err
	}
	return parseProps(string(raw)), nil
}

// WriteProperties 只改传入的键，其余原样保留（含注释与顺序）。
func WriteProperties(dir string, kv map[string]string) error {
	path := filepath.Join(dir, "server.properties")
	raw, err := os.ReadFile(path)
	if err != nil {
		var sb strings.Builder
		keys := make([]string, 0, len(kv))
		for k := range kv {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			sb.WriteString(k + "=" + kv[k] + "\n")
		}
		return os.WriteFile(path, []byte(sb.String()), 0o644)
	}

	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		trim := strings.TrimRight(line, "\r")
		if trim == "" || strings.HasPrefix(trim, "#") {
			out = append(out, trim)
			continue
		}
		if i := strings.IndexByte(trim, '='); i > 0 {
			k := strings.TrimSpace(trim[:i])
			if v, ok := kv[k]; ok {
				out = append(out, k+"="+v)
				delete(kv, k)
				continue
			}
		}
		out = append(out, trim)
	}
	for k, v := range kv {
		out = append(out, k+"="+v)
	}
	return os.WriteFile(path, []byte(strings.Join(out, "\n")), 0o644)
}

// AcceptEULA 写 eula.txt。
func AcceptEULA(dir string) error {
	return os.WriteFile(filepath.Join(dir, "eula.txt"), []byte("eula=true\n"), 0o644)
}

// PaperVersions 列出 Paper 支持的版本（新的在前）。
func PaperVersions(ctx context.Context) ([]string, error) {
	var out struct {
		Versions []string `json:"versions"`
	}
	if err := fetch.GetJSON(ctx, "https://api.papermc.io/v2/projects/paper", &out); err != nil {
		return nil, err
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out.Versions)))
	return out.Versions, nil
}

// CreatePaper 下载 Paper 服务端到 dir。
// stage 回调给前端画进度，stage 取值 download / done。
func CreatePaper(ctx context.Context, dir, mcVersion string, prog func(done, total int64)) (string, error) {
	var builds struct {
		Builds []struct {
			Build     int `json:"build"`
			Downloads struct {
				Application struct {
					Name string `json:"name"`
				} `json:"application"`
			} `json:"downloads"`
			Channel string `json:"channel"`
		} `json:"builds"`
	}
	u := fmt.Sprintf("https://api.papermc.io/v2/projects/paper/versions/%s/builds", mcVersion)
	if err := fetch.GetJSON(ctx, u, &builds); err != nil {
		return "", fmt.Errorf("取 Paper 构建列表失败：%w", err)
	}
	if len(builds.Builds) == 0 {
		return "", fmt.Errorf("Paper 没有 %s 的构建", mcVersion)
	}
	// builds 是升序，最后一个最新且通过检查
	last := builds.Builds[len(builds.Builds)-1]
	name := last.Downloads.Application.Name
	if name == "" {
		return "", fmt.Errorf("构建信息不完整")
	}
	dl := fmt.Sprintf("https://api.papermc.io/v2/projects/paper/versions/%s/builds/%d/downloads/%s", mcVersion, last.Build, name)
	dst := filepath.Join(dir, name)
	if err := fetch.Download(ctx, dl, dst, "", prog); err != nil {
		return "", fmt.Errorf("下载 Paper 失败：%w", err)
	}
	return name, nil
}

// CreateVanilla 下载官方服务端。
func CreateVanilla(ctx context.Context, dir, mcVersion string, prog func(done, total int64)) (string, error) {
	var manifest struct {
		Versions []struct {
			ID  string `json:"id"`
			URL string `json:"url"`
		} `json:"versions"`
	}
	if err := fetch.GetJSON(ctx, "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json", &manifest); err != nil {
		return "", err
	}
	url := ""
	for _, v := range manifest.Versions {
		if v.ID == mcVersion {
			url = v.URL
			break
		}
	}
	if url == "" {
		return "", fmt.Errorf("没有这个版本：%s", mcVersion)
	}
	var detail struct {
		Downloads struct {
			Server struct {
				URL  string `json:"url"`
				SHA1 string `json:"sha1"`
			} `json:"server"`
		} `json:"downloads"`
	}
	if err := fetch.GetJSON(ctx, url, &detail); err != nil {
		return "", err
	}
	if detail.Downloads.Server.URL == "" {
		return "", fmt.Errorf("这个版本没有独立服务端")
	}
	name := "server-" + mcVersion + ".jar"
	dst := filepath.Join(dir, name)
	if err := fetch.Download(ctx, detail.Downloads.Server.URL, dst, detail.Downloads.Server.SHA1, prog); err != nil {
		return "", err
	}
	return name, nil
}

// WriteDefaultProps 首次创建时写一份能直接连的配置。
func WriteDefaultProps(dir string, port int, motd string, online bool) error {
	kv := map[string]string{
		"server-port":          strconv.Itoa(port),
		"motd":                 motd,
		"online-mode":          boolStr(online),
		"max-players":          "20",
		"view-distance":        "8",
		"simulation-distance":  "6",
		"enable-command-block": "true",
		"spawn-protection":     "0",
	}
	if _, err := os.Stat(filepath.Join(dir, "server.properties")); err == nil {
		return WriteProperties(dir, kv)
	}
	lines := []string{
		"#Minecraft server properties",
		"#由 SLATCL 生成，改完重启服务端生效",
	}
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		lines = append(lines, k+"="+kv[k])
	}
	return os.WriteFile(filepath.Join(dir, "server.properties"), []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// Plugin 是一个服务端插件文件。
type Plugin struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Enabled bool   `json:"enabled"`
	Size    int64  `json:"size"`
}

// Plugins 列出插件。
func Plugins(dir string) []Plugin {
	ents, err := os.ReadDir(filepath.Join(dir, "plugins"))
	if err != nil {
		return []Plugin{}
	}
	out := []Plugin{}
	for _, e := range ents {
		lower := strings.ToLower(e.Name())
		if !strings.HasSuffix(lower, ".jar") && !strings.HasSuffix(lower, ".jar.disabled") {
			continue
		}
		st, _ := e.Info()
		var size int64
		if st != nil {
			size = st.Size()
		}
		name := e.Name()
		enabled := true
		if strings.HasSuffix(lower, ".disabled") {
			enabled = false
			name = strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		}
		out = append(out, Plugin{Name: name, Path: filepath.Join(dir, "plugins", e.Name()), Enabled: enabled, Size: size})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// TogglePlugin 启停插件。
func TogglePlugin(path string) (bool, error) {
	if strings.HasSuffix(strings.ToLower(path), ".disabled") {
		return true, os.Rename(path, strings.TrimSuffix(path, ".disabled"))
	}
	return false, os.Rename(path, path+".disabled")
}

// Runner 是一个服务端进程。
type Runner struct {
	mu   sync.Mutex
	cmd  *exec.Cmd
	in   io.WriteCloser
	logs []string
}

// Start 启动服务端，日志按行回调。
func (r *Runner) Start(dir, jar, javaPath string, memoryMB int, onLine func(string), onExit func(int)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cmd != nil {
		return fmt.Errorf("服务端已经在运行")
	}
	if memoryMB < 1024 {
		memoryMB = 1024
	}

	args := []string{
		fmt.Sprintf("-Xmx%dm", memoryMB),
		fmt.Sprintf("-Xms%dm", memoryMB/2),
		"-Dfile.encoding=UTF-8",
		"-Dterminal.jline=false",
		"-Dterminal.ansi=false",
		"-jar", jar, "nogui",
	}
	cmd := exec.Command(javaPath, args...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	r.cmd = cmd
	r.in = stdin

	scan := func(rc io.Reader) {
		sc := bufio.NewScanner(rc)
		sc.Buffer(make([]byte, 0, 64<<10), 512<<10)
		for sc.Scan() {
			line := sc.Text()
			if onLine != nil {
				onLine(line)
			}
		}
	}
	go scan(stdout)
	go scan(stderr)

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
		r.cmd = nil
		r.in = nil
		r.mu.Unlock()
		if onExit != nil {
			onExit(code)
		}
	}()
	return nil
}

// Send 往控制台写一条命令。
func (r *Runner) Send(line string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.in == nil {
		return fmt.Errorf("服务端没有在运行")
	}
	_, err := io.WriteString(r.in, line+"\n")
	return err
}

// Stop 停服：先发 stop，等不及就结束进程树。
func (r *Runner) Stop() bool {
	r.mu.Lock()
	cmd := r.cmd
	in := r.in
	r.mu.Unlock()
	if cmd == nil {
		return false
	}
	if in != nil {
		_, _ = io.WriteString(in, "stop\n")
	}
	done := make(chan struct{})
	go func() {
		for i := 0; i < 60; i++ {
			r.mu.Lock()
			running := r.cmd != nil
			r.mu.Unlock()
			if !running {
				close(done)
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
	}

	r.mu.Lock()
	still := r.cmd
	r.mu.Unlock()
	if still != nil && still.Process != nil {
		_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(still.Process.Pid)).Run()
	}
	return true
}

// Running 是否在跑。
func (r *Runner) Running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cmd != nil
}
