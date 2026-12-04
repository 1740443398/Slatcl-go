package minecraft

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 没有规则默认允许；有规则看最后一条命中的。
func TestAllows(t *testing.T) {
	if !Allows(nil, nil) {
		t.Fatal("空规则应当允许")
	}

	allowWin := []Rule{{Action: "allow", OS: &RuleOS{Name: "windows"}}}
	if !Allows(allowWin, nil) {
		t.Fatal("windows 规则在当前平台应当命中")
	}

	denyWin := []Rule{{Action: "disallow", OS: &RuleOS{Name: "windows"}}}
	if Allows(denyWin, nil) {
		t.Fatal("disallow windows 应当被排除")
	}

	// 先 allow 全部再 disallow windows：后者是最后命中的，应排除
	mixed := []Rule{
		{Action: "allow"},
		{Action: "disallow", OS: &RuleOS{Name: "windows"}},
	}
	if Allows(mixed, nil) {
		t.Fatal("最后命中的规则是 disallow，应当排除")
	}

	// features 未启用时，要求 feature=true 的规则不命中
	feat := []Rule{{Action: "allow", Features: map[string]bool{"is_demo_user": true}}}
	if Allows(feat, nil) {
		t.Fatal("未启用 feature 的规则不该命中")
	}
}

// arguments 数组里字符串与对象混排，要都能读出来。
func TestArgsUnmarshal(t *testing.T) {
	raw := `["--username","${auth_player_name}",{"rules":[{"action":"allow","os":{"name":"windows"}}],"value":"-Dwin=true"},{"rules":[{"action":"allow","os":{"name":"osx"}}],"value":["-Dmac=true"]}]`
	var a Args
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	got := a.Flatten(nil)
	want := []string{"--username", "${auth_player_name}", "-Dwin=true"}
	if len(got) != len(want) {
		t.Fatalf("展开结果数量不对：%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 项应为 %s，实际 %s", i, want[i], got[i])
		}
	}
}

// 子版本继承父版本：libraries 累积、mainClass 被子版本覆盖。
func TestResolveInherits(t *testing.T) {
	dir := t.TempDir()
	writeVersion(t, dir, "1.20.1", `{
	  "id": "1.20.1",
	  "type": "release",
	  "mainClass": "net.minecraft.client.main.Main",
	  "assetIndex": {"id": "5"},
	  "libraries": [{"name": "a:a:1.0","downloads":{"artifact":{"path":"a/a/1.0/a-1.0.jar"}}}],
	  "arguments": {"game": ["--username","${auth_player_name}"]}
	}`)
	writeVersion(t, dir, "1.20.1-forge", `{
	  "id": "1.20.1-forge",
	  "inheritsFrom": "1.20.1",
	  "mainClass": "cpw.mods.bootstraplauncher.BootstrapLauncher",
	  "libraries": [{"name": "b:b:2.0","downloads":{"artifact":{"path":"b/b/2.0/b-2.0.jar"}}}],
	  "arguments": {"game": ["--launchTarget","forgeclient"]}
	}`)

	v, err := Resolve(dir, "1.20.1-forge")
	if err != nil {
		t.Fatalf("合并失败：%v", err)
	}
	if v.MainClass != "cpw.mods.bootstraplauncher.BootstrapLauncher" {
		t.Fatalf("mainClass 应被子版本覆盖，实际 %s", v.MainClass)
	}
	if len(v.Libraries) != 2 {
		t.Fatalf("库应当累积成 2 个，实际 %d", len(v.Libraries))
	}
	if v.AssetIndex.ID != "5" {
		t.Fatalf("assetIndex 应从父版本继承，实际 %s", v.AssetIndex.ID)
	}
	gameArgs := v.Arguments.Game.Flatten(nil)
	if len(gameArgs) != 4 {
		t.Fatalf("游戏参数应累积，实际 %v", gameArgs)
	}
	if v.ID != "1.20.1-forge" {
		t.Fatalf("id 应为用户选的版本，实际 %s", v.ID)
	}
}

// 扫描要能容忍坏文件，并识别模组加载器。
func TestScanVersions(t *testing.T) {
	dir := t.TempDir()
	writeVersion(t, dir, "1.20.1", `{"id":"1.20.1","type":"release","mainClass":"a.B","releaseTime":"2023-06-12T00:00:00+00:00"}`)
	writeVersion(t, dir, "fabric-1.20.1", `{"id":"fabric-1.20.1","type":"release","mainClass":"net.fabricmc.loader.impl.launch.knot.KnotClient"}`)
	mustWrite(t, filepath.Join(dir, "versions", "broken", "broken.json"), "{oops")

	list := ScanVersions(dir)
	if len(list) != 3 {
		t.Fatalf("应当扫到 3 个版本，实际 %d", len(list))
	}
	byID := make(map[string]Meta)
	for _, m := range list {
		byID[m.ID] = m
	}
	if !byID["broken"].Broken {
		t.Fatal("坏文件应当被标成 broken")
	}
	if byID["fabric-1.20.1"].Loader != "Fabric" {
		t.Fatalf("加载器识别失败：%s", byID["fabric-1.20.1"].Loader)
	}
	if list[0].ID != "1.20.1" {
		t.Fatalf("有时间戳的应排在前面，实际第一项 %s", list[0].ID)
	}
}

// 离线 UUID 必须稳定且符合 RFC 4122 的版本位。
func TestOfflineUUID(t *testing.T) {
	a := OfflineUUID("Steve")
	b := OfflineUUID("Steve")
	if a != b {
		t.Fatalf("同一名字两次结果不同：%s vs %s", a, b)
	}
	if len(a) != 36 {
		t.Fatalf("UUID 长度不对：%s", a)
	}
	if a[14] != '3' {
		t.Fatalf("版本位应为 3，实际 %c（%s）", a[14], a)
	}
	if a == OfflineUUID("Alex") {
		t.Fatal("不同名字不该撞 UUID")
	}
}

// Prepare 要拼出完整命令行：内存、natives、类路径、主类、用户名都在。
func TestPrepare(t *testing.T) {
	dir := t.TempDir()
	writeVersion(t, dir, "1.20.1", `{
	  "id": "1.20.1",
	  "type": "release",
	  "mainClass": "net.minecraft.client.main.Main",
	  "assetIndex": {"id": "5"},
	  "libraries": [
	    {"name":"org.lwjgl:lwjgl:3.3.1","downloads":{"artifact":{"path":"org/lwjgl/lwjgl/3.3.1/lwjgl-3.3.1.jar"}}}
	  ],
	  "arguments": {
	    "jvm": ["-Djava.library.path=${natives_directory}","-cp","${classpath}"],
	    "game": ["--username","${auth_player_name}","--version","${version_name}","--gameDir","${game_directory}","--assetsDir","${assets_root}","--assetIndex","${assets_index_name}","--uuid","${auth_uuid}","--accessToken","${auth_access_token}","--userType","${user_type}"]
	  }
	}`)

	// 造一个假的库文件与客户端 jar，Prepare 会检查存在性
	libFile := filepath.Join(dir, "libraries", "org", "lwjgl", "lwjgl", "3.3.1", "lwjgl-3.3.1.jar")
	mustWrite(t, libFile, "jar")
	mustWrite(t, filepath.Join(dir, "versions", "1.20.1", "1.20.1.jar"), "jar")

	p, err := Prepare(LaunchOptions{
		GameDir:    dir,
		VersionID:  "1.20.1",
		JavaPath:   `C:\Java\bin\javaw.exe`,
		PlayerName: "TestPlayer",
		MemoryMB:   4096,
		Width:      1280,
		Height:     720,
	})
	if err != nil {
		t.Fatalf("拼装失败：%v", err)
	}

	joined := strings.Join(p.Args, " ")
	checks := []string{
		"-Xmx4096m",
		"-Djava.library.path=" + filepath.Join(dir, "versions", "1.20.1", "natives"),
		"lwjgl-3.3.1.jar",
		"1.20.1.jar",
		"net.minecraft.client.main.Main",
		"--username TestPlayer",
		"--assetIndex 5",
		"--width 1280",
		"--height 720",
	}
	for _, want := range checks {
		if !strings.Contains(joined, want) {
			t.Fatalf("命令行里缺少 %q\n实际：%s", want, joined)
		}
	}
	if p.ClasspathCount != 2 {
		t.Fatalf("类路径应有 2 项（库 + 客户端），实际 %d", p.ClasspathCount)
	}
	if len(p.Missing) != 0 {
		t.Fatalf("不该有缺失库：%v", p.Missing)
	}
	// 主类必须紧跟 jvm 参数、在游戏参数之前
	idxMain := indexOf(p.Args, "net.minecraft.client.main.Main")
	idxUser := indexOf(p.Args, "--username")
	if idxMain < 0 || idxUser < 0 || idxMain > idxUser {
		t.Fatalf("主类位置不对：main=%d user=%d", idxMain, idxUser)
	}
}

// 老版本用 minecraftArguments 单字符串，也要能拆成参数。
func TestPrepareLegacyArgs(t *testing.T) {
	dir := t.TempDir()
	writeVersion(t, dir, "1.7.10", `{
	  "id":"1.7.10","mainClass":"net.minecraft.client.main.Main","assets":"1.7.10",
	  "minecraftArguments":"--username ${auth_player_name} --gameDir ${game_directory} --assetsDir ${assets_root}",
	  "libraries":[]
	}`)
	mustWrite(t, filepath.Join(dir, "versions", "1.7.10", "1.7.10.jar"), "jar")

	p, err := Prepare(LaunchOptions{GameDir: dir, VersionID: "1.7.10", JavaPath: "java.exe", PlayerName: "Old"})
	if err != nil {
		t.Fatalf("拼装失败：%v", err)
	}
	joined := strings.Join(p.Args, " ")
	if !strings.Contains(joined, "--username Old") {
		t.Fatalf("老版本参数没拼对：%s", joined)
	}
	if !strings.Contains(joined, "--assetsDir "+filepath.Join(dir, "assets")) {
		t.Fatalf("assetsDir 不对：%s", joined)
	}
}

func writeVersion(t *testing.T, dir, id, body string) {
	t.Helper()
	mustWrite(t, filepath.Join(dir, "versions", id, id+".json"), body)
}

func mustWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func indexOf(list []string, want string) int {
	for i, v := range list {
		if v == want {
			return i
		}
	}
	return -1
}

// 子版本不写 javaVersion 时要回到父版本取，否则会挑错 Java 大版本。
func TestJavaMajorInherited(t *testing.T) {
	dir := t.TempDir()
	writeVersion(t, dir, "1.20.1", `{"id":"1.20.1","type":"release","mainClass":"a.B","javaVersion":{"majorVersion":17}}`)
	writeVersion(t, dir, "1.20.1-forge", `{"id":"1.20.1-forge","inheritsFrom":"1.20.1","mainClass":"c.D"}`)

	for _, m := range ScanVersions(dir) {
		if m.JavaMajor != 17 {
			t.Fatalf("%s 的 Java 要求应为 17，实际 %d", m.ID, m.JavaMajor)
		}
	}
}

// 客户端 jar 挂在父版本目录下时也要找得到。
func TestClientJarFromParent(t *testing.T) {
	dir := t.TempDir()
	writeVersion(t, dir, "1.20.1", `{"id":"1.20.1","mainClass":"a.B","assetIndex":{"id":"5"},"libraries":[],"arguments":{"game":["--username","${auth_player_name}"]}}`)
	writeVersion(t, dir, "1.20.1-forge", `{"id":"1.20.1-forge","inheritsFrom":"1.20.1","mainClass":"c.D","libraries":[]}`)
	mustWrite(t, filepath.Join(dir, "versions", "1.20.1", "1.20.1.jar"), "jar")

	p, err := Prepare(LaunchOptions{GameDir: dir, VersionID: "1.20.1-forge", JavaPath: "java.exe"})
	if err != nil {
		t.Fatalf("拼装失败：%v", err)
	}
	if len(p.Warnings) > 0 {
		t.Fatalf("不该报缺客户端 jar：%v", p.Warnings)
	}
	if p.ClasspathCount != 1 {
		t.Fatalf("类路径应含父版本的 jar，实际 %d 项", p.ClasspathCount)
	}
}

// 版本自带的 -D 参数不能和默认值重复。
func TestNoDuplicateSystemProps(t *testing.T) {
	dir := t.TempDir()
	writeVersion(t, dir, "1.20.1", `{"id":"1.20.1","mainClass":"a.B","assetIndex":{"id":"5"},"libraries":[],
	  "arguments":{"jvm":["-Djava.library.path=${natives_directory}","-cp","${classpath}"],"game":["--username","${auth_player_name}"]}}`)
	mustWrite(t, filepath.Join(dir, "versions", "1.20.1", "1.20.1.jar"), "jar")

	p, err := Prepare(LaunchOptions{GameDir: dir, VersionID: "1.20.1", JavaPath: "java.exe"})
	if err != nil {
		t.Fatalf("拼装失败：%v", err)
	}
	n := 0
	for _, a := range p.Args {
		if strings.HasPrefix(a, "-Djava.library.path") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("-Djava.library.path 出现了 %d 次，应当只有 1 次", n)
	}
}
