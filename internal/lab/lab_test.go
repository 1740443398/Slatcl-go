package lab

import (
	"strings"
	"testing"
)

// 渐变字：RGB 模式必须产出 §x§r§r§g§g§b§b 这种六段写法。
func TestGradientRGBSection(t *testing.T) {
	r := GenerateGradient(GradientRequest{
		Text: "AB", StartHex: "#FF0000", EndHex: "#FF0000", RGB: true, Format: GradientFormatSection,
	})
	if !r.OK {
		t.Fatalf("生成失败：%s", r.Error)
	}
	want := "\u00a7x\u00a7f\u00a7f\u00a70\u00a70\u00a70\u00a70A" + "\u00a7x\u00a7f\u00a7f\u00a70\u00a70\u00a70\u00a70B"
	if r.Output != want {
		t.Fatalf("RGB 写法不对\n得到 %q\n期望 %q", r.Output, want)
	}
	if r.Chars != 2 || len(r.Preview) != 2 {
		t.Fatalf("预览长度不对：chars=%d preview=%d", r.Chars, len(r.Preview))
	}
	if r.Preview[0].Color != "#FF0000" {
		t.Fatalf("首字颜色应为 #FF0000，实际 %s", r.Preview[0].Color)
	}
}

// 传统码模式：每个字一个 § + 1 位色码，空格不染色。
func TestGradientLegacySkipsSpace(t *testing.T) {
	r := GenerateGradient(GradientRequest{
		Text: "A B", StartHex: "#000000", EndHex: "#FFFFFF", Format: GradientFormatAmp,
	})
	if !r.OK {
		t.Fatalf("生成失败：%s", r.Error)
	}
	if !strings.Contains(r.Output, " ") || strings.Contains(r.Output, "&0 ") {
		t.Fatalf("空格不应带颜色码，实际 %q", r.Output)
	}
	if strings.Count(r.Output, "&") != 2 {
		t.Fatalf("两个字符应各有 1 个 &，实际 %q", r.Output)
	}
}

// 首尾循环：中间最接近终点色，两端回到起点色。
func TestGradientLoopBack(t *testing.T) {
	r := GenerateGradient(GradientRequest{
		Text: "ABCDE", StartHex: "#000000", EndHex: "#FFFFFF", LoopBack: true, RGB: true, Format: GradientFormatPlain,
	})
	if !r.OK || len(r.Preview) != 5 {
		t.Fatalf("生成失败：%+v", r)
	}
	if r.Preview[0].Color != "#000000" || r.Preview[4].Color != "#000000" {
		t.Fatalf("首尾应为起点色，实际 %s / %s", r.Preview[0].Color, r.Preview[4].Color)
	}
	if r.Preview[2].Color != "#FFFFFF" {
		t.Fatalf("中间应为终点色，实际 %s", r.Preview[2].Color)
	}
}

// tellraw 必须是合法 JSON 结构，且带 /tellraw @a 前缀。
func TestGradientTellraw(t *testing.T) {
	r := GenerateGradient(GradientRequest{
		Text: "嗨", StartHex: "#FF6B6B", EndHex: "#4D96FF", RGB: true, Format: GradientFormatTellraw,
	})
	if !r.OK {
		t.Fatalf("生成失败：%s", r.Error)
	}
	if !strings.HasPrefix(r.Output, "/tellraw @a {") {
		t.Fatalf("tellraw 前缀不对：%q", r.Output)
	}
	if !strings.Contains(r.Output, `"extra":[{"text":"嗨","color":"#FF6B6B"}]`) {
		t.Fatalf("单字符时颜色应取起点色：%q", r.Output)
	}
}

// 命令：effect 的等级要从 1 减到 0。
func TestCommandEffectLevel(t *testing.T) {
	got, err := BuildCommand(3, []string{"@p", "minecraft:speed", "30", "1"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/effect give @p minecraft:speed 30 0" {
		t.Fatalf("等级换算不对：%s", got)
	}
}

// 命令：give 的 NBT 要紧跟在物品名后，数量缺省补 1。
func TestCommandGiveWithNBT(t *testing.T) {
	got, err := BuildCommand(0, []string{"@p", "minecraft:diamond_sword", ""}, "{Unbreakable:1b}")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/give @p minecraft:diamond_sword 1{Unbreakable:1b}" {
		t.Fatalf("NBT 位置不对：%s", got)
	}
}

// 命令：空参数要给中文报错，而不是拼出半截命令。
func TestCommandRequire(t *testing.T) {
	if _, err := BuildCommand(1, []string{"@p", "", "64", "0"}, ""); err == nil {
		t.Fatal("坐标为空时应当报错")
	}
}

// 配方：有序合成要裁掉空白行列，材料去重成同一字母。
func TestRecipeShapedTrim(t *testing.T) {
	cells := []string{
		"iron_ingot", "iron_ingot", "iron_ingot",
		"", "stick", "",
		"", "stick", "",
	}
	r := GenerateRecipe(RecipeRequest{Kind: RecipeShaped, Cells: cells, Output: "diamond_sword", Count: 2})
	if !r.OK {
		t.Fatalf("生成失败：%s", r.Error)
	}
	if !strings.Contains(r.JSON, `"AAA"`) || !strings.Contains(r.JSON, `" B "`) {
		t.Fatalf("裁剪后的 pattern 不对：\n%s", r.JSON)
	}
	if !strings.Contains(r.JSON, `"item": "minecraft:stick"`) {
		t.Fatalf("应自动补 minecraft: 前缀：\n%s", r.JSON)
	}
	if r.SuggestName != "diamond_sword" {
		t.Fatalf("文件名建议不对：%s", r.SuggestName)
	}
}

// 配方：无序合成收集所有非空材料。
func TestRecipeShapeless(t *testing.T) {
	cells := []string{"minecraft:iron_ingot", "", "", "", "minecraft:gunpowder", "", "", "", ""}
	r := GenerateRecipe(RecipeRequest{Kind: RecipeShapeless, Cells: cells, Output: "fire_charge", Count: 1})
	if !r.OK {
		t.Fatalf("生成失败：%s", r.Error)
	}
	if strings.Count(r.JSON, `"item"`) != 3 { // 2 个材料 + 1 个产物
		t.Fatalf("材料数量不对：\n%s", r.JSON)
	}
}

// 旗帜：底色 + 一层图案，命令里 Base 与 Color 都要对。
func TestBannerCommand(t *testing.T) {
	r := BuildBanner(BannerRequest{
		Base:   0,
		Layers: []BannerLayer{{Pattern: "creeper", Color: 14}},
		Form:   0,
	})
	if !r.OK {
		t.Fatalf("生成失败：%s", r.Error)
	}
	want := `/give @p white_banner{BlockEntityTag:{Base:0,Patterns:[{Pattern:"creeper",Color:14}]}} 1`
	if r.Command != want {
		t.Fatalf("命令不对\n得到 %s\n期望 %s", r.Command, want)
	}
	if len(r.Grid) != 40 || len(r.Grid[0]) != 20 {
		t.Fatalf("像素表尺寸不对：%d 行", len(r.Grid))
	}
	// 苦力怕的眼睛在第 12-17 行、第 4-7 列
	if r.Grid[14][5] != 'e' {
		t.Fatalf("苦力怕左眼应为红色（e），实际 %c", r.Grid[14][5])
	}
	if r.Grid[0][0] != '0' {
		t.Fatalf("顶行左角应保持底色白（0），实际 %c", r.Grid[0][0])
	}
}

// 旗帜：超过 6 层要截断，非法图案要丢弃。
func TestBannerLimits(t *testing.T) {
	layers := make([]BannerLayer, 0, 8)
	for i := 0; i < 8; i++ {
		layers = append(layers, BannerLayer{Pattern: "border", Color: i})
	}
	layers = append(layers, BannerLayer{Pattern: "not_a_pattern", Color: 1})
	r := BuildBanner(BannerRequest{Layers: layers, Form: 1})
	if len(r.Layers) != BannerMaxLayers {
		t.Fatalf("应截断到 %d 层，实际 %d", BannerMaxLayers, len(r.Layers))
	}
	if !strings.HasPrefix(r.Command, "/setblock ~ ~ ~ white_banner") {
		t.Fatalf("setblock 形式不对：%s", r.Command)
	}
}
