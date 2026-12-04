package seedmap

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"strings"
	"testing"
)

// 数字种子与文本种子都要能压成同一个稳定的整数。
func TestHashString(t *testing.T) {
	if got := HashString("0"); got != 0 {
		t.Fatalf("种子 0 应该映射到 0，实际 %d", got)
	}
	if got := HashString("12345"); got != 12345 {
		t.Fatalf("数字种子应原样保留，实际 %d", got)
	}
	a := HashString("lovewall")
	b := HashString("lovewall")
	if a != b {
		t.Fatalf("同一文本种子两次结果不同：%d vs %d", a, b)
	}
	if a == HashString("lovewal2") {
		t.Fatal("不同文本种子压出了同一个值，哈希太弱")
	}
	if a < 0 {
		t.Fatalf("种子不能为负：%d", a)
	}
}

// 生成的图必须是合法 PNG，且边长等于请求值。
func TestRenderProducesPNG(t *testing.T) {
	res := Render(Request{Seed: "0", Side: 64})
	if !res.OK {
		t.Fatalf("生成失败：%s", res.Error)
	}
	if !strings.HasPrefix(res.PNG, "data:image/png;base64,") {
		t.Fatalf("PNG 前缀不对：%.40s", res.PNG)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(res.PNG, "data:image/png;base64,"))
	if err != nil {
		t.Fatalf("base64 解码失败：%v", err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("PNG 解码失败：%v", err)
	}
	if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 64 {
		t.Fatalf("尺寸应为 64×64，实际 %d×%d", b.Dx(), b.Dy())
	}
}

// 分位数阈值的作用：任何一个种子都不该整张图只有一种群系。
func TestNoSingleBiome(t *testing.T) {
	for _, seed := range []string{"0", "1", "-7", "lovewall", "深夜的种子"} {
		res := Render(Request{Seed: seed, Side: 48})
		if !res.OK {
			t.Fatalf("%s 生成失败：%s", seed, res.Error)
		}
		raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(res.PNG, "data:image/png;base64,"))
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%s 解码失败：%v", seed, err)
		}
		colors := make(map[[3]uint32]int)
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bl, _ := img.At(x, y).RGBA()
				colors[[3]uint32{r >> 8, g >> 8, bl >> 8}]++
			}
		}
		if len(colors) < 4 {
			t.Fatalf("种子 %s 只出现了 %d 种群系，阈值判定失效", seed, len(colors))
		}
	}
}

// 不同种子必须给出不同的图，否则种子参数形同虚设。
func TestSeedChangesMap(t *testing.T) {
	a := Render(Request{Seed: "1", Side: 40})
	b := Render(Request{Seed: "2", Side: 40})
	if a.PNG == b.PNG {
		t.Fatal("两个不同种子生成了完全一样的图")
	}
}

// 结构点只画在范围内，数量统计要对得上。
func TestStructures(t *testing.T) {
	res := Render(Request{Seed: "0", Side: 128, ShowStructures: true})
	if !res.OK {
		t.Fatalf("生成失败：%s", res.Error)
	}
	if res.Village == 0 {
		t.Fatal("128×128 格范围里一个村庄都没标出来")
	}
	if res.Fortress == 0 {
		t.Fatal("128×128 格范围里一个要塞都没标出来")
	}
}

// 离谱的边长要被夹住，不能因为传了 99999 就把内存吃光。
func TestSideClamped(t *testing.T) {
	if res := Render(Request{Side: 99999}); res.Side != 512 {
		t.Fatalf("上限应为 512，实际 %d", res.Side)
	}
	if res := Render(Request{Side: -3}); res.Side != 32 {
		t.Fatalf("下限应为 32，实际 %d", res.Side)
	}
}
