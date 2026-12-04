package schematic

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseSponge(t *testing.T) {
	l, err := Open(filepath.Join("testdata", "pyramid.schem"))
	if err != nil {
		t.Fatal(err)
	}
	if l.Format != "schem" {
		t.Fatalf("格式应为 schem，实际 %s", l.Format)
	}
	if l.Size != [3]int{5, 5, 5} {
		t.Fatalf("尺寸应为 5x5x5，实际 %v", l.Size)
	}
	// 金字塔三层：5x5 + 3x3 + 1x1
	if l.Blocks != 35 {
		t.Fatalf("方块数应为 35，实际 %d", l.Blocks)
	}
	if len(l.Palette) != 1 || l.Palette[0].Name != "stone" {
		t.Fatalf("调色板应只有 stone，实际 %+v", l.Palette)
	}
	if l.Palette[0].Color == "" {
		t.Fatal("调色板应有颜色")
	}
}

func TestParseLitematic(t *testing.T) {
	l, err := Open(filepath.Join("testdata", "platform.litematic"))
	if err != nil {
		t.Fatal(err)
	}
	if l.Format != "litematic" {
		t.Fatalf("格式应为 litematic，实际 %s", l.Format)
	}
	if l.Size != [3]int{7, 3, 7} {
		t.Fatalf("尺寸应为 7x3x7，实际 %v", l.Size)
	}
	// 7x7 平台 + 3x3 台面 + 1 根柱子
	if l.Blocks != 49+9+1 {
		t.Fatalf("方块数应为 59，实际 %d", l.Blocks)
	}
	if l.Regions != 1 {
		t.Fatalf("区域数应为 1，实际 %d", l.Regions)
	}
}

func TestParseStructure(t *testing.T) {
	l, err := Open(filepath.Join("testdata", "hut.nbt"))
	if err != nil {
		t.Fatal(err)
	}
	if l.Format != "structure" {
		t.Fatalf("格式应为 structure，实际 %s", l.Format)
	}
	if l.Size != [3]int{4, 2, 4} {
		t.Fatalf("尺寸应为 4x2x4，实际 %v", l.Size)
	}
	if l.Blocks != 32 {
		t.Fatalf("方块数应为 32，实际 %d", l.Blocks)
	}
}

func TestSurfaceAndPNG(t *testing.T) {
	l, err := Open(filepath.Join("testdata", "platform.litematic"))
	if err != nil {
		t.Fatal(err)
	}
	s := l.Surface()
	if len(s.Columns) != 49 {
		t.Fatalf("列数应为 49，实际 %d", len(s.Columns))
	}
	for _, c := range s.Columns {
		if c.X == 3 && c.Z == 3 && c.Y != 2 {
			t.Fatalf("中心列高度应为 2，实际 %d", c.Y)
		}
	}
	if len(s.Colors) == 0 {
		t.Fatal("应有颜色表")
	}

	png, err := l.PNG(512)
	if err != nil {
		t.Fatal(err)
	}
	if len(png) < 200 {
		t.Fatalf("PNG 太小：%d 字节", len(png))
	}
	// 写出来方便人工看一眼
	_ = os.WriteFile(filepath.Join("testdata", "_preview.png"), png, 0o644)
}

func TestUnknownFormat(t *testing.T) {
	if _, err := Open(filepath.Join("testdata", "pyramid.schem") + ".nope"); err == nil {
		t.Fatal("不存在的文件应该报错")
	}
}
