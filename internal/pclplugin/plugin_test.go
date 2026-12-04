package pclplugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestScaffoldAndScan 确认骨架生成后能被扫到，且清单字段正确。
func TestScaffoldAndScan(t *testing.T) {
	base := t.TempDir()

	dir, err := CreateScaffold(base, "com.test.demo", "测试插件")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ManifestName)); err != nil {
		t.Fatalf("清单应存在：%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "main.xaml")); err != nil {
		t.Fatalf("入口应存在：%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.xaml")); err != nil {
		t.Fatalf("配置页应存在：%v", err)
	}

	plugins := Scan(base)
	if len(plugins) != 1 {
		t.Fatalf("应扫到 1 个插件，实际 %d", len(plugins))
	}
	p := plugins[0]
	if p.ID != "com.test.demo" || p.Name != "测试插件" || p.Version != "1.0.0" {
		t.Fatalf("清单字段不对：%+v", p)
	}
	if p.FailureReason != "" {
		t.Fatalf("不应有失败原因：%s", p.FailureReason)
	}
	if p.EntryPath == "" {
		t.Fatal("入口路径应解析出来")
	}
}

// TestScanFailureIsolation 确认单个插件损坏不影响其它插件。
func TestScanFailureIsolation(t *testing.T) {
	base := t.TempDir()

	// 正常插件
	if _, err := CreateScaffold(base, "com.test.ok", "正常"); err != nil {
		t.Fatal(err)
	}
	// 损坏插件：清单不是合法 JSON
	bad := filepath.Join(Dir(base), "broken")
	_ = os.MkdirAll(bad, 0o755)
	_ = os.WriteFile(filepath.Join(bad, ManifestName), []byte("{ not json"), 0o644)

	plugins := Scan(base)
	if len(plugins) != 2 {
		t.Fatalf("应扫到 2 个插件，实际 %d", len(plugins))
	}
	// 正常插件排在前面
	if plugins[0].FailureReason != "" {
		t.Fatalf("正常插件应排前面且无失败原因：%+v", plugins[0])
	}
	if plugins[1].FailureReason == "" {
		t.Fatal("损坏插件应带失败原因")
	}
}

// TestScanMissingRequiredFields 确认缺必填字段的清单被标记失败。
func TestScanMissingRequiredFields(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(Dir(base), "incomplete")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, ManifestName), []byte(`{"id":"x"}`), 0o644)

	plugins := Scan(base)
	if len(plugins) != 1 {
		t.Fatalf("应扫到 1 个插件，实际 %d", len(plugins))
	}
	if plugins[0].FailureReason == "" {
		t.Fatal("缺必填字段应标记失败")
	}
}

// TestSetEnabled 确认启停用通过 .disabled 标记实现，且不删文件。
func TestSetEnabled(t *testing.T) {
	base := t.TempDir()
	if _, err := CreateScaffold(base, "com.test.toggle", "开关"); err != nil {
		t.Fatal(err)
	}

	if !IsEnabled(base, "com.test.toggle") {
		t.Fatal("新建插件应为启用状态")
	}
	if err := SetEnabled(base, "com.test.toggle", false); err != nil {
		t.Fatal(err)
	}
	if IsEnabled(base, "com.test.toggle") {
		t.Fatal("应已停用")
	}
	// 停用不应删文件
	if _, err := os.Stat(filepath.Join(Dir(base), "com.test.toggle", ManifestName)); err != nil {
		t.Fatalf("停用不应删除文件：%v", err)
	}
	if err := SetEnabled(base, "com.test.toggle", true); err != nil {
		t.Fatal(err)
	}
	if !IsEnabled(base, "com.test.toggle") {
		t.Fatal("应已重新启用")
	}
}

// TestManifestValid 确认必填字段校验。
func TestManifestValid(t *testing.T) {
	empty := Manifest{}
	if empty.Valid() {
		t.Fatal("空清单应无效")
	}
	partial := Manifest{ID: "a"}
	if partial.Valid() {
		t.Fatal("缺 name/version 应无效")
	}
	full := Manifest{ID: "a", Name: "n", Version: "1"}
	if !full.Valid() {
		t.Fatal("完整清单应有效")
	}
}

// TestManifestRoundTrip 确认清单能正常序列化与反序列化。
func TestManifestRoundTrip(t *testing.T) {
	m := Manifest{
		ID: "com.test.rt", Name: "往返", Version: "2.0.0",
		NeedNetwork: true, Permissions: []string{"read-config"},
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var back Manifest
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.ID != m.ID || back.Name != m.Name || !back.NeedNetwork {
		t.Fatalf("往返后字段丢失：%+v", back)
	}
	perms := back.PermissionList()
	found := false
	for _, p := range perms {
		if p == "network" {
			found = true
		}
	}
	if !found {
		t.Fatalf("权限列表应含 network：%v", perms)
	}
}
