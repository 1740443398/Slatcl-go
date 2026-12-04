package pclplugin

import "testing"

func TestAuditRejectsDangerous(t *testing.T) {
	files := map[string]string{
		"main.js": `const x = eval("1+1");`,
	}
	findings := AuditContent(files)
	if !AuditRejected(findings) {
		t.Fatalf("eval 应被判定为危险内容，findings=%+v", findings)
	}
	found := false
	for _, f := range findings {
		if f.Level == "dangerous" && f.Kind != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("应返回 dangerous 级别的发现，got=%+v", findings)
	}
}

func TestAuditProcessStart(t *testing.T) {
	files := map[string]string{
		"main.js": `Process.Start("cmd.exe");`,
	}
	if !AuditRejected(AuditContent(files)) {
		t.Fatal("Process.Start 应被拒绝")
	}
}

func TestAuditPathTraversal(t *testing.T) {
	files := map[string]string{
		"main.xaml": `<Image Source="../../outside.png" />`,
	}
	if !AuditRejected(AuditContent(files)) {
		t.Fatal("路径穿越应被拒绝")
	}
}

func TestAuditAllowsCaution(t *testing.T) {
	files := map[string]string{
		"main.js": `fetch("https://api.example.com/data");`,
	}
	findings := AuditContent(files)
	if AuditRejected(findings) {
		t.Fatalf("网络访问只应提示，不应拒绝，findings=%+v", findings)
	}
	hasCaution := false
	for _, f := range findings {
		if f.Level == "caution" {
			hasCaution = true
		}
	}
	if !hasCaution {
		t.Fatalf("网络访问应产生 caution 提示，got=%+v", findings)
	}
}

func TestAuditAllowsClean(t *testing.T) {
	files := map[string]string{
		"plugin.json": `{"id":"com.example.hello","name":"Hello","version":"1.0.0"}`,
		"main.xaml":   `<StackPanel><TextBlock Text="Hello" /></StackPanel>`,
	}
	if AuditRejected(AuditContent(files)) {
		t.Fatal("正常插件不应被拒绝")
	}
}

func TestIsOfficialTemplate(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{OfficialTemplate, true},
		{"https://github.com/1740443398/pcl-plugin-template", true},
		{"https://github.com/1740443398/pcl-plugin-template.git", true},
		{"1740443398/pcl-plugin-template", true},
		{"someone/other-template", false},
		{"", false},
	}
	for _, c := range cases {
		if got := isOfficialTemplate(c.in); got != c.want {
			t.Errorf("isOfficialTemplate(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestParseMarker(t *testing.T) {
	raw := []byte(`{"template":"1740443398/pcl-plugin-template","spec":"pcl-plugin-template/3","id":"com.example.hello","version":"1.2.0"}`)
	m := parseMarker(raw)
	if !m.templateOK || !m.specOK {
		t.Fatalf("合法标记应通过校验：%+v", m)
	}
	if m.TemplateVer != 3 {
		t.Errorf("TemplateVer = %d, want 3", m.TemplateVer)
	}
	if m.PluginID != "com.example.hello" || m.Version != "1.2.0" {
		t.Errorf("解析字段错误：%+v", m)
	}
}

func TestParseMarkerRejectsWrongTemplate(t *testing.T) {
	raw := []byte(`{"template":"someone/other","spec":"pcl-plugin-template/1"}`)
	m := parseMarker(raw)
	if m.templateOK {
		t.Fatal("非官方模板不应通过")
	}
}
