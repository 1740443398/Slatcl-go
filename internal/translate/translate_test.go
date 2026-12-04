package translate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// JSON 语言文件要保住原始键序，否则写回后整份文件都在 diff。
func TestJSONRoundTripKeepsOrder(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "en_us.json")
	body := `{
  "zeta.item": "Zeta",
  "alpha.item": "Alpha",
  "block.stone": "Stone"
}`
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	doc, err := Read(src)
	if err != nil {
		t.Fatalf("读取失败：%v", err)
	}
	if doc.Format() != "json" {
		t.Fatalf("格式应为 json，实际 %s", doc.Format())
	}
	entries := doc.Entries()
	if len(entries) != 3 || entries[0].Key != "zeta.item" {
		t.Fatalf("键序没保住：%+v", entries)
	}

	doc.SetText("alpha.item", "阿尔法")
	out := filepath.Join(dir, "zh_cn.json")
	if err := doc.WriteTo(out); err != nil {
		t.Fatalf("写回失败：%v", err)
	}
	raw, _ := os.ReadFile(out)
	text := string(raw)
	if strings.Index(text, "zeta.item") > strings.Index(text, "alpha.item") {
		t.Fatalf("写回后键序变了：\n%s", text)
	}
	if !strings.Contains(text, `"alpha.item": "阿尔法"`) {
		t.Fatalf("译文没写进去：\n%s", text)
	}
	// 中文不能被转义成 \uXXXX
	if strings.Contains(text, `\u`) {
		t.Fatalf("中文被转义了：\n%s", text)
	}
}

// .lang 文件要保留注释与空行，只替换值。
func TestLangRoundTripKeepsComments(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "en_US.lang")
	body := "# 这是注释\r\nitem.sword=Sword\r\n\r\nitem.pick=Pickaxe\r\n"
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	doc, err := Read(src)
	if err != nil {
		t.Fatalf("读取失败：%v", err)
	}
	if doc.Format() != "lang" {
		t.Fatalf("格式应为 lang，实际 %s", doc.Format())
	}
	if got := doc.Entries(); len(got) != 2 || got[0].Key != "item.sword" {
		t.Fatalf("条目解析不对：%+v", got)
	}

	doc.SetText("item.sword", "剑")
	out := filepath.Join(dir, "zh_CN.lang")
	if err := doc.WriteTo(out); err != nil {
		t.Fatalf("写回失败：%v", err)
	}
	raw, _ := os.ReadFile(out)
	text := string(raw)
	if !strings.HasPrefix(text, "# 这是注释") {
		t.Fatalf("注释丢了：\n%s", text)
	}
	if !strings.Contains(text, "item.sword=剑") {
		t.Fatalf("译文没写进去：\n%s", text)
	}
	if !strings.Contains(text, "item.pick=Pickaxe") {
		t.Fatalf("未翻译的条目被改了：\n%s", text)
	}
}

// 「只翻没翻译过的条目」依赖 MissingKeys。
func TestMissingKeys(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "zh_cn.json")
	if err := os.WriteFile(src, []byte(`{"a":"已有","b":"","c":"   "}`), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := Read(src)
	if err != nil {
		t.Fatal(err)
	}
	missing := doc.MissingKeys()
	if len(missing) != 2 || missing[0] != "b" || missing[1] != "c" {
		t.Fatalf("空条目判断不对：%v", missing)
	}
}

// 数组值这类非字符串条目要原样保留，不能被翻译流程破坏。
func TestNonStringValuePreserved(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "en_us.json")
	if err := os.WriteFile(src, []byte(`{"a":"Hi","plural":["One","Many"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := Read(src)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "zh_cn.json")
	if err := doc.WriteTo(out); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(out)
	if !strings.Contains(string(raw), `["One","Many"]`) {
		t.Fatalf("数组值被改坏了：\n%s", raw)
	}
}

// 模型返回带围栏或带解释时都要能解析回来。
func TestBackfillTolerant(t *testing.T) {
	out := []string{"a", "b", "c"}
	ids := []int{0, 1, 2}

	backfill(out, 0, "```json\n{\"0\":\"甲\",\"1\":\"乙\",\"2\":\"丙\"}\n```", ids)
	if out[0] != "甲" || out[2] != "丙" {
		t.Fatalf("带围栏的返回没解析对：%v", out)
	}

	backfill(out, 0, "好的，结果如下：{\"0\":\"甲二\"}希望有帮助", ids)
	if out[0] != "甲二" {
		t.Fatalf("带解释的返回没解析对：%v", out)
	}

	// 缺失的条目保留原文，不能被清空
	backfill(out, 0, "{\"0\":\"甲三\"}", ids)
	if out[1] != "乙" || out[2] != "丙" {
		t.Fatalf("缺失条目被覆盖了：%v", out)
	}
}

// payload 必须是保序 JSON，编号从 offset 起算。
func TestBuildPayload(t *testing.T) {
	payload, ids := buildPayload([]string{"Sword", "Pick"}, 6)
	if payload != `{"6":"Sword","7":"Pick"}` {
		t.Fatalf("payload 不对：%s", payload)
	}
	if len(ids) != 2 || ids[0] != 6 || ids[1] != 7 {
		t.Fatalf("ids 不对：%v", ids)
	}
}

// 没填 Key 时要给出可操作的提示，而不是 401。
func TestChatWithoutKey(t *testing.T) {
	c := NewClient("", "")
	_, err := c.Chat("sys", "hi")
	if err == nil || !strings.Contains(err.Error(), "API Key") {
		t.Fatalf("缺 Key 的报错不友好：%v", err)
	}
	if c.Model != DefaultModel {
		t.Fatalf("空模型名应回落默认值，实际 %s", c.Model)
	}
}
