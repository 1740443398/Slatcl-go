package modmgr

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

// 造一个带 fabric.mod.json 的假 Mod jar。
func writeFakeJar(t *testing.T, dir, name, id, version string, deps ...string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	w, err := zw.Create("fabric.mod.json")
	if err != nil {
		t.Fatal(err)
	}
	depJSON := ""
	for i, d := range deps {
		if i > 0 {
			depJSON += ","
		}
		depJSON += `"` + d + `"`
	}
	_, err = w.Write([]byte(`{"id":"` + id + `","version":"` + version + `","depends":[` + depJSON + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	zw.Close()
	return p
}

func TestListAndEnableDisable(t *testing.T) {
	dir := t.TempDir()
	mods := filepath.Join(dir, "mods")
	if err := os.MkdirAll(mods, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFakeJar(t, mods, "jei-1.0.0.jar", "jei", "1.0.0")
	writeFakeJar(t, mods, "fabric-api-0.90.0.jar", "fabric-api", "0.90.0")
	writeFakeJar(t, mods, "sodium-1.jar", "sodium", "1")

	list := List(dir)
	if len(list) != 3 {
		t.Fatalf("期望 3 个 Mod，实际 %d", len(list))
	}
	// 排序按名字小写：fabric-api 应排最前
	if list[0].Name != "fabric-api" {
		t.Fatalf("排序不对：%s", list[0].Name)
	}
	if list[0].Version != "0.90.0" {
		t.Fatalf("版本没解析出来：%q", list[0].Version)
	}

	p := list[0].Path
	if err := Disable(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p + ".disabled"); err != nil {
		t.Fatalf("禁用后文件没改名：%v", err)
	}
	if err := Enable(p + ".disabled"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("启用后文件没还原：%v", err)
	}
}

func TestDisabledList(t *testing.T) {
	dir := t.TempDir()
	mods := filepath.Join(dir, "mods")
	_ = os.MkdirAll(mods, 0o755)
	writeFakeJar(t, mods, "a-1.jar", "a", "1")
	writeFakeJar(t, mods, "b-1.jar", "b", "1")
	if err := Disable(filepath.Join(mods, "a-1.jar")); err != nil {
		t.Fatal(err)
	}
	d := Disabled(dir)
	if len(d) != 1 || d[0].Name != "a" {
		t.Fatalf("禁用列表不对：%+v", d)
	}
}

func TestRecycleRestore(t *testing.T) {
	dir := t.TempDir()
	mods := filepath.Join(dir, "mods")
	_ = os.MkdirAll(mods, 0o755)
	writeFakeJar(t, mods, "gone-1.jar", "gone", "1")

	n, fails := MoveToRecycle(dir, []string{filepath.Join(mods, "gone-1.jar")})
	if n != 1 || len(fails) != 0 {
		t.Fatalf("移入回收站失败：%d %v", n, fails)
	}
	entries := RecycleList(dir)
	if len(entries) != 1 {
		t.Fatalf("回收站应有 1 条，实际 %d", len(entries))
	}
	if entries[0].Name != "gone-1.jar" {
		t.Fatalf("原名没记对：%q", entries[0].Name)
	}
	ok, err := Restore(dir, entries[0].ID)
	if err != nil || !ok {
		t.Fatalf("还原失败：%v %v", ok, err)
	}
	if _, err := os.Stat(filepath.Join(mods, "gone-1.jar")); err != nil {
		t.Fatalf("还原后文件不在：%v", err)
	}
}

func TestCheckDeps(t *testing.T) {
	dir := t.TempDir()
	mods := filepath.Join(dir, "mods")
	_ = os.MkdirAll(mods, 0o755)
	writeFakeJar(t, mods, "a-1.jar", "a", "1", "b")
	writeFakeJar(t, mods, "b-1.jar", "b", "1")

	issues := CheckDeps(dir)
	if len(issues) != 0 {
		t.Fatalf("前置齐全时不该有问题：%+v", issues)
	}

	// 删掉 b，a 就缺前置了
	_ = os.Remove(filepath.Join(mods, "b-1.jar"))
	issues = CheckDeps(dir)
	if len(issues) != 1 {
		t.Fatalf("应报 1 条缺前置，实际 %d：%+v", len(issues), issues)
	}
	if issues[0].Requires != "b" {
		t.Fatalf("缺的前置名不对：%q", issues[0].Requires)
	}
}
