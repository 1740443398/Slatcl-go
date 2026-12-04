package lab

import "testing"

// 命令生成器：模板类命令按位置填参数，空的可选项不能留下多余空格。
func TestBuildCommandTemplates(t *testing.T) {
	kinds := CommandKinds()
	if len(kinds) < 40 {
		t.Fatalf("命令种类太少：%d", len(kinds))
	}

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"gamemode 游戏模式", []string{"@p", "creative"}, "/gamemode creative @p"},
		{"fill 填充方块", []string{"0", "60", "0", "10", "60", "10", "minecraft:stone"},
			"/fill 0 60 0 10 60 10 minecraft:stone"},
		{"op 授予管理员", []string{"Steve"}, "/op Steve"},
		{"say 广播", []string{"服务器开了"}, "/say 服务器开了"},
		{"list 玩家列表", []string{""}, "/list"},
		{"kick 踢出玩家", []string{"Steve", "开挂"}, "/kick Steve 开挂"},
	}
	for _, c := range cases {
		idx := -1
		for i, k := range kinds {
			if k.Name == c.name {
				idx = i
				break
			}
		}
		if idx < 0 {
			t.Fatalf("找不到命令：%s", c.name)
		}
		got, err := BuildCommand(idx, c.args, "")
		if err != nil {
			t.Fatalf("%s 生成失败：%v", c.name, err)
		}
		if got != c.want {
			t.Errorf("%s = %q，期望 %q", c.name, got, c.want)
		}
	}
}

// 必填项为空要报错，不能生成半截命令。
func TestBuildCommandRequired(t *testing.T) {
	kinds := CommandKinds()
	idx := -1
	for i, k := range kinds {
		if k.Name == "give 给物品" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatal("找不到 give")
	}
	if _, err := BuildCommand(idx, []string{"", "minecraft:stone", "1"}, ""); err == nil {
		t.Fatal("目标为空时应该报错")
	}
	if _, err := BuildCommand(idx, []string{"@p", "minecraft:stone", "1"}, ""); err != nil {
		t.Fatalf("正常参数不该报错：%v", err)
	}
}

// give 这类老命令仍走专门逻辑，NBT 拼在末尾。
func TestBuildCommandGiveWithNBT(t *testing.T) {
	got, err := BuildCommand(0, []string{"@p", "minecraft:diamond_sword", "1"}, `{Unbreakable:1b}`)
	if err != nil {
		t.Fatalf("生成失败：%v", err)
	}
	want := "/give @p minecraft:diamond_sword 1{Unbreakable:1b}"
	if got != want {
		t.Fatalf("= %q，期望 %q", got, want)
	}
}

// 命令种类与顺序要对得上前端下拉框。
func TestCommandKindOrder(t *testing.T) {
	kinds := CommandKinds()
	names := make([]string, 0, len(kinds))
	for _, k := range kinds {
		names = append(names, k.Name)
	}
	if names[0] != "give 给物品" {
		t.Fatalf("第一条命令变了：%s", names[0])
	}
	for i, k := range kinds {
		if k.Template == "" && i >= 9 {
			t.Fatalf("第 %d 条命令 %s 没有模板，会生成不出来", i, k.Name)
		}
	}
}
