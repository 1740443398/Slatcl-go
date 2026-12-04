package security

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckVersion(t *testing.T) {
	cases := []struct {
		version  string
		affected bool
		fixed    bool
	}{
		{"1.20.4", false, true},
		{"1.20.5", true, false},
		{"1.21.10", true, false},
		{"26.2", true, false},
		{"26.3", false, true},
		{"24w03a", true, false},
		{"unknown", false, false},
	}
	for _, c := range cases {
		r := CheckVersion(c.version)
		if r.Affected != c.affected || r.Fixed != c.fixed {
			t.Errorf("%s: got affected=%v fixed=%v, want affected=%v fixed=%v",
				c.version, r.Affected, r.Fixed, c.affected, c.fixed)
		}
	}
}

func TestScanResourcePacks(t *testing.T) {
	dir := t.TempDir()
	packs := filepath.Join(dir, "resourcepacks")
	if err := os.MkdirAll(packs, 0o755); err != nil {
		t.Fatal(err)
	}
	// 造一个带字体的 zip 资源包
	zipPath := filepath.Join(packs, "test.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("assets/minecraft/font/test.ttf")
	_, _ = w.Write([]byte("fake font data"))
	_ = zw.Close()
	_ = f.Close()

	findings, err := ScanResourcePacks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 {
		t.Fatalf("应发现 1 个字体，得到 %d", len(findings))
	}
	if findings[0].Pack != "test.zip" || findings[0].File != "assets/minecraft/font/test.ttf" {
		t.Fatalf("发现结果错误：%+v", findings[0])
	}
}

func TestHintingFlag(t *testing.T) {
	if !hintingFlagPresent([]byte("abc cvt def")) {
		t.Fatal("应检出 cvt 表")
	}
	if hintingFlagPresent([]byte("plain bytes")) {
		t.Fatal("普通内容不应误报")
	}
}
