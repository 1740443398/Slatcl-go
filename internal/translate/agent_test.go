package translate

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestIsLangFile(t *testing.T) {
	cases := map[string]bool{
		"assets/testmod/lang/en_us.json": true,
		"assets/foo/lang/zh_cn.lang":     true,
		"assets/foo/lang/en_us.json":     true,
		"assets/foo/textures/x.png":      false,
		"mcmod.info":                     false,
	}
	for name, want := range cases {
		if got := isLangFile(name); got != want {
			t.Errorf("%s: got %v want %v", name, got, want)
		}
	}
}

func TestCollectAndPlan(t *testing.T) {
	dir := t.TempDir()
	mod := filepath.Join(dir, "assets", "testmod", "lang")
	if err := os.MkdirAll(mod, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(mod, "en_us.json"), []byte(`{"item.a":"Iron Ingot","item.b":"Iron Ingot","block.c":"Stone"}`), 0o644)

	files, err := CollectFromDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("应收集 1 个语言文件，得到 %d", len(files))
	}
	plan := BuildPlan(files)
	// "Iron Ingot" 出现两次，去重后应为 2 条
	if plan.Targets != 2 {
		t.Fatalf("去重后应 2 条，得到 %d：%v", plan.Targets, plan.Texts)
	}
}

func TestWriteZip(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "in.jar")
	fo, _ := os.Create(src)
	zw := zip.NewWriter(fo)
	w, _ := zw.Create("assets/m/lang/en_us.json")
	_, _ = w.Write([]byte(`{"a":"Hello"}`))
	w2, _ := zw.Create("mcmod.info")
	_, _ = w2.Write([]byte(`[]`))
	_ = zw.Close()
	_ = fo.Close()

	files, err := CollectFromZip(src)
	if err != nil {
		t.Fatal(err)
	}
	files[0].Doc.SetText("a", "你好")
	out := filepath.Join(dir, "out.jar")
	if err := WriteZip(src, out, files); err != nil {
		t.Fatal(err)
	}
	check, err := CollectFromZip(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(check) != 1 {
		t.Fatalf("输出包应有 1 个语言文件，得到 %d", len(check))
	}
	if got := check[0].Doc.TextOf("a"); got != "你好" {
		t.Fatalf("译文字节写回失败：got %s", got)
	}
}
