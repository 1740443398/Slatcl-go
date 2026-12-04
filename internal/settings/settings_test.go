package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenStripsBOM(t *testing.T) {
	dir := t.TempDir()
	// PowerShell 5.1 写 UTF-8 时会带 BOM
	data := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"ThemeColor":"kitten","Theme":"light"}`)...)
	if err := os.WriteFile(filepath.Join(dir, "Settings.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	s := Open(dir)
	if got := s.Get("ThemeColor"); got != "kitten" {
		t.Errorf("ThemeColor=%q want kitten (BOM 应被剥离)", got)
	}
	if got := s.Get("Theme"); got != "light" {
		t.Errorf("Theme=%q want light", got)
	}
}

func TestOpenPlainJSON(t *testing.T) {
	dir := t.TempDir()
	data := []byte(`{"LastTab":"download","Max":16}`)
	if err := os.WriteFile(filepath.Join(dir, "Settings.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	s := Open(dir)
	if got := s.Get("LastTab"); got != "download" {
		t.Errorf("LastTab=%q", got)
	}
	if got := s.Get("Max"); got != "16" {
		t.Errorf("Max=%q want 16 (数字应转字符串)", got)
	}
}
