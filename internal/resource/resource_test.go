package resource

import (
	"os"
	"path/filepath"
	"testing"
)

// 造一个假的 .minecraft 目录，验证扫描、启停、备份还原三条主链路。
func fakeGameDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	mods := filepath.Join(dir, "mods")
	_ = os.MkdirAll(mods, 0o755)
	_ = os.WriteFile(filepath.Join(mods, "demo-1.0.0.jar"), []byte("jar"), 0o644)
	_ = os.WriteFile(filepath.Join(mods, "notes.txt"), []byte("txt"), 0o644)

	saves := filepath.Join(dir, "saves", "World")
	_ = os.MkdirAll(saves, 0o755)
	_ = os.WriteFile(filepath.Join(saves, "level.dat"), []byte("dat"), 0o644)

	shots := filepath.Join(dir, "screenshots")
	_ = os.MkdirAll(shots, 0o755)
	_ = os.WriteFile(filepath.Join(shots, "shot1.png"), []byte("png"), 0o644)

	return dir
}

func TestScanKinds(t *testing.T) {
	dir := fakeGameDir(t)

	mods := Scan(dir, KindMods)
	if len(mods) != 1 || mods[0].Name != "demo-1.0.0.jar" {
		t.Fatalf("模组扫描结果不对：%+v", mods)
	}
	if mods[0].Size != 3 {
		t.Fatalf("模组大小不对：%d", mods[0].Size)
	}

	saves := Scan(dir, KindSaves)
	if len(saves) != 1 || saves[0].Name != "World" {
		t.Fatalf("存档扫描结果不对：%+v", saves)
	}

	shots := Scan(dir, KindScreenshots)
	if len(shots) != 1 {
		t.Fatalf("截图扫描结果不对：%+v", shots)
	}

	if got := Scan(dir, "不存在的分类"); len(got) != 0 {
		t.Fatalf("未知分类应返回空：%+v", got)
	}
}

func TestToggleMod(t *testing.T) {
	dir := fakeGameDir(t)

	// 和界面一致：扫一遍拿到当前路径，再对路径做启停
	item := Scan(dir, KindMods)[0]
	enabled, err := Toggle(item.Path)
	if err != nil {
		t.Fatalf("Toggle 失败：%v", err)
	}
	if enabled {
		t.Fatal("第一次 Toggle 应把文件禁用")
	}
	if _, err := os.Stat(item.Path + ".disabled"); err != nil {
		t.Fatalf("禁用后没有生成 .disabled：%v", err)
	}

	// 禁用后重新扫描：名字去掉后缀，标记为未启用
	after := Scan(dir, KindMods)
	if len(after) != 1 {
		t.Fatalf("禁用后扫描不到：%+v", after)
	}
	if after[0].Enabled {
		t.Fatal("禁用后应标记为未启用")
	}
	if after[0].Name != "demo-1.0.0.jar" {
		t.Fatalf("禁用后显示名不对：%q", after[0].Name)
	}

	// 再点一次就恢复
	enabled, err = Toggle(after[0].Path)
	if err != nil {
		t.Fatalf("再次 Toggle 失败：%v", err)
	}
	if !enabled {
		t.Fatal("第二次 Toggle 应恢复启用")
	}
	if _, err := os.Stat(filepath.Join(dir, "mods", "demo-1.0.0.jar")); err != nil {
		t.Fatalf("恢复后原文件不在：%v", err)
	}
}

func TestBackupAndRestoreWorld(t *testing.T) {
	dir := fakeGameDir(t)

	bk, err := BackupWorld(dir, "World")
	if err != nil {
		t.Fatalf("备份失败：%v", err)
	}
	if bk.Path == "" {
		t.Fatal("备份没有路径")
	}
	if _, err := os.Stat(bk.Path); err != nil {
		t.Fatalf("备份文件不存在：%v", err)
	}

	// 改坏存档再还原
	saveDir := filepath.Join(dir, "saves", "World")
	_ = os.WriteFile(filepath.Join(saveDir, "level.dat"), []byte("broken"), 0o644)
	if err := Restore(dir, bk.Path, "World"); err != nil {
		t.Fatalf("还原失败：%v", err)
	}
	data, err := os.ReadFile(filepath.Join(saveDir, "level.dat"))
	if err != nil {
		t.Fatalf("读还原后的文件失败：%v", err)
	}
	if string(data) != "dat" {
		t.Fatalf("还原内容不对：%q", data)
	}
}
