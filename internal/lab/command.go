package lab

import (
	"fmt"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------------------
// 命令生成器
// ---------------------------------------------------------------------------

// ParamDef 一个参数输入框的元信息。
type ParamDef struct {
	Label       string `json:"label"`
	Placeholder string `json:"placeholder"`
	Default     string `json:"default"`
	// Required 为真时该参数不能为空。
	Required bool `json:"required"`
}

// CommandKind 一类命令：名称 + 它需要的参数。
type CommandKind struct {
	Name   string     `json:"name"`
	Hint   string     `json:"hint"`
	Params []ParamDef `json:"params"`
	// Template 直接按模板拼装，{0} {1} 代表第 n 个参数。
	// 有 Template 的命令走通用拼装，没��的走 BuildCommand 里的专门逻辑。
	Template string `json:"template"`
}

// p 是造参数定义的快捷函数。
func p(label, placeholder, def string, required bool) ParamDef {
	return ParamDef{Label: label, Placeholder: placeholder, Default: def, Required: required}
}

// CommandKinds 返回全部命令类型的定义，前端据此动态渲染参数区。
func CommandKinds() []CommandKind {
	return []CommandKind{
		{
			Name: "give 给物品",
			Hint: "给玩家发放物品，NBT 会接在物品名后面。",
			Params: []ParamDef{
				p("目标玩家", "@p", "@p", true),
				p("物品", "minecraft:diamond_sword", "minecraft:diamond_sword", true),
				p("数量", "1", "1", false),
			},
		},
		{
			Name: "tp 传送",
			Hint: "把目标传送到指定坐标，坐标可以是 ~ 相对值。",
			Params: []ParamDef{
				p("目标", "@p", "@p", true),
				p("X", "0", "0", true),
				p("Y", "64", "64", true),
				p("Z", "0", "0", true),
			},
		},
		{
			Name: "summon 生成实体",
			Hint: "在指定位置生成实体，默认跟随执行者坐标。",
			Params: []ParamDef{
				p("实体", "minecraft:zombie", "minecraft:zombie", true),
				p("X", "~", "~", true),
				p("Y", "~", "~", true),
				p("Z", "~", "~", true),
			},
		},
		{
			Name: "effect 给药水效果",
			Hint: "等级按玩家习惯从 1 起算，生成时会自动减 1。",
			Params: []ParamDef{
				p("目标", "@p", "@p", true),
				p("效果", "minecraft:speed", "minecraft:speed", true),
				p("时长（秒）", "30", "30", true),
				p("等级", "1", "1", false),
			},
		},
		{
			Name: "time 改时间",
			Hint: "day / noon / night / midnight，或 0-24000 的数值。",
			Params: []ParamDef{
				p("时间", "day", "day", true),
			},
		},
		{
			Name: "weather 改天气",
			Hint: "持续时间为空时，天气会一直保持。",
			Params: []ParamDef{
				p("天气", "clear", "clear", true),
				p("持续（秒，可空）", "", "", false),
			},
		},
		{
			Name: "gamerule 改规则",
			Hint: "规则名区分大小写，值通常是 true / false 或整数。",
			Params: []ParamDef{
				p("规则", "keepInventory", "keepInventory", true),
				p("值", "true", "true", true),
			},
		},
		{
			Name: "setblock 放方块",
			Hint: "在指定坐标放置方块，可叠加方块状态或 NBT。",
			Params: []ParamDef{
				p("X", "~", "~", true),
				p("Y", "~", "~", true),
				p("Z", "~", "~", true),
				p("方块", "minecraft:stone", "minecraft:stone", true),
			},
		},
		{
			Name: "enchant 附魔",
			Hint: "附魔名用 1.20.5+ 的新写法，等级填数字。",
			Params: []ParamDef{
				p("目标", "@p", "@p", true),
				p("附魔", "minecraft:sharpness", "minecraft:sharpness", true),
				p("等级", "5", "5", false),
			},
		},
		{
			Name:     "gamemode 游戏模式",
			Hint:     "survival / creative / adventure / spectator。",
			Template: "/gamemode {1} {0}",
			Params: []ParamDef{
				p("目标", "@p", "@p", true),
				p("模式", "creative", "creative", true),
			},
		},
		{
			Name:     "fill 填充方块",
			Hint:     "从一个角到另一个角整片填充，体积别开太大。",
			Template: "/fill {0} {1} {2} {3} {4} {5} {6}",
			Params: []ParamDef{
				p("起点X", "0", "0", true),
				p("起点Y", "60", "60", true),
				p("起点Z", "0", "0", true),
				p("终点X", "10", "10", true),
				p("终点Y", "60", "60", true),
				p("终点Z", "10", "10", true),
				p("方块", "minecraft:stone", "minecraft:stone", true),
			},
		},
		{
			Name:     "clone 复制区域",
			Hint:     "把一块区域复制到另一处，可整块或按掩码。",
			Template: "/clone {0} {1} {2} {3} {4} {5} {6}",
			Params: []ParamDef{
				p("源X", "0", "0", true),
				p("源Y", "60", "60", true),
				p("源Z", "0", "0", true),
				p("目标X", "10", "10", true),
				p("目标Y", "60", "60", true),
				p("目标Z", "10", "10", true),
				p("掩码模式", "normal", "normal", false),
			},
		},
		{
			Name:     "data 修改数据",
			Hint:     "读取或修改方块、实体、物品的 NBT。",
			Template: "/data {0} {1} {2} {3}",
			Params: []ParamDef{
				p("操作", "get", "get", true),
				p("目标", "@e[type=minecraft:cow]", "@e[type=minecraft:cow]", true),
				p("路径", "Health", "Health", false),
				p("值", "", "", false),
			},
		},
		{
			Name:     "item 物品修改",
			Hint:     "改槽位里的物品数量、名称或 NBT。",
			Template: "/item {0} {1} {2}",
			Params: []ParamDef{
				p("操作", "replace", "replace", true),
				p("槽位", "weapon.mainhand", "weapon.mainhand", true),
				p("物品", "minecraft:stone", "minecraft:stone", true),
			},
		},
		{
			Name:     "particle 粒子",
			Hint:     "在坐标处放一簇粒子。",
			Template: "/particle {0} {1} {2} {3} {4}",
			Params: []ParamDef{
				p("粒子", "minecraft:flame", "minecraft:flame", true),
				p("X", "~", "~", true),
				p("Y", "~", "~", true),
				p("Z", "~", "~", true),
				p("数量", "1", "1", false),
			},
		},
		{
			Name:     "scoreboard 计分板",
			Hint:     "add / set / remove / list 四种操作。",
			Template: "/scoreboard {0} {1} {2} {3}",
			Params: []ParamDef{
				p("操作", "set", "set", true),
				p("计分项", "score", "score", true),
				p("目标", "@p", "@p", false),
				p("值", "0", "0", false),
			},
		},
		{
			Name:     "attribute 修改属性",
			Hint:     "改生命、攻击、移速等属性。",
			Template: "/attribute {0} {1} {2} {3}",
			Params: []ParamDef{
				p("目标", "@p", "@p", true),
				p("属性", "minecraft:generic.max_health", "minecraft:generic.max_health", true),
				p("操作", "set", "set", true),
				p("值", "20", "20", true),
			},
		},
		{
			Name:     "tag 标签",
			Hint:     "给实体加标签或去掉标签。",
			Template: "/tag {0} {1} {2}",
			Params: []ParamDef{
				p("操作", "add", "add", true),
				p("目标", "@e[type=minecraft:cow]", "@e[type=minecraft:cow]", true),
				p("标签", "marked", "marked", true),
			},
		},
		{
			Name:     "kick 踢出玩家",
			Hint:     "把玩家踢出服务器，可带理由。",
			Template: "/kick {0} {1}",
			Params: []ParamDef{
				p("玩家", "@p", "@p", true),
				p("理由", "", "", false),
			},
		},
		{
			Name:     "op 授予管理员",
			Hint:     "给玩家管理员权限；去掉权限用 deop。",
			Template: "/op {0}",
			Params: []ParamDef{
				p("玩家", "@p", "@p", true),
			},
		},
		{
			Name:     "deop 取消管理员",
			Hint:     "收回管理员权限。",
			Template: "/deop {0}",
			Params: []ParamDef{
				p("玩家", "@p", "@p", true),
			},
		},
		{
			Name:     "whitelist 白名单",
			Hint:     "add / remove / on / off / list。",
			Template: "/whitelist {0} {1}",
			Params: []ParamDef{
				p("操作", "add", "add", true),
				p("玩家", "Steve", "Steve", false),
			},
		},
		{
			Name:     "advancement 进度",
			Hint:     "give / revoke，只给玩家自己的进度。",
			Template: "/advancement {0} {1} {2}",
			Params: []ParamDef{
				p("操作", "grant", "grant", true),
				p("目标", "@p", "@p", true),
				p("进度", "minecraft:story/root", "minecraft:story/root", true),
			},
		},
		{
			Name:     "recipe 配方",
			Hint:     "give 给玩家配方，或 unlock 解锁。",
			Template: "/recipe {0} {1} {2}",
			Params: []ParamDef{
				p("操作", "give", "give", true),
				p("目标", "@p", "@p", false),
				p("配方", "minecraft:stone", "minecraft:stone", true),
			},
		},
		{
			Name:     "seed 随机种子",
			Hint:     "重置世界随机种子。",
			Template: "/seed {0}",
			Params: []ParamDef{
				p("种子", "0", "0", true),
			},
		},
		{
			Name:     "difficulty 难度",
			Hint:     "peaceful / easy / normal / hard。",
			Template: "/difficulty {0}",
			Params: []ParamDef{
				p("难度", "normal", "normal", true),
			},
		},
		{
			Name:     "spectate 旁观",
			Hint:     "旁观某名玩家的视角。",
			Template: "/spectate {0}",
			Params: []ParamDef{
				p("目标", "@p", "@p", true),
			},
		},
		{
			Name:     "ride 骑乘",
			Hint:     "让目标骑上另一实体。",
			Template: "/ride {0} {1}",
			Params: []ParamDef{
				p("乘客", "@p", "@p", true),
				p("载具", "@e[type=minecraft:horse]", "@e[type=minecraft:horse]", true),
			},
		},
		{
			Name:     "clear 清除物品",
			Hint:     "清空背包或某个槽位。",
			Template: "/clear {0} {1}",
			Params: []ParamDef{
				p("目标", "@p", "@p", true),
				p("物品", "", "", false),
			},
		},
		{
			Name:     "loot 获取战利品",
			Hint:     "从方块或实体处拿掉落物。",
			Template: "/loot {0} {1}",
			Params: []ParamDef{
				p("目标", "@s", "@s", true),
				p("来源", "minecraft:stone", "minecraft:stone", true),
			},
		},
		{
			Name:     "kill 杀死实体",
			Hint:     "直接干掉目标实体。",
			Template: "/kill {0}",
			Params: []ParamDef{
				p("目标", "@e[type=minecraft:cow]", "@e[type=minecraft:cow]", true),
			},
		},
		{
			Name:     "say 广播",
			Hint:     "给全服发一条消息。",
			Template: "/say {0}",
			Params: []ParamDef{
				p("内容", "服务器要开了", "服务器要开了", true),
			},
		},
		{
			Name:     "msg 私聊",
			Hint:     "只对一个人说话。",
			Template: "/msg {0} {1}",
			Params: []ParamDef{
				p("目标", "@p", "@p", true),
				p("内容", "你好", "你好", true),
			},
		},
		{
			Name:     "title 标题",
			Hint:     "显示在屏幕中央的大标题。",
			Template: "/title {0} {1} {2}",
			Params: []ParamDef{
				p("目标", "@p", "@p", true),
				p("动作", "title", "title", true),
				p("内容", "欢迎", "欢迎", true),
			},
		},
		{
			Name:     "actionbar 物品栏提示",
			Hint:     "显示在物品栏上方的一行小字。",
			Template: "/actionbar {0} {1}",
			Params: []ParamDef{
				p("目标", "@p", "@p", true),
				p("内容", "生命 +1", "生命 +1", true),
			},
		},
		{
			Name:     "setworldspawn 重生点",
			Hint:     "设置世界的重生点。",
			Template: "/setworldspawn {0} {1} {2}",
			Params: []ParamDef{
				p("X", "0", "0", true),
				p("Y", "64", "64", true),
				p("Z", "0", "0", true),
			},
		},
		{
			Name:     "locate 定位结构",
			Hint:     "找最近的神殿、村庄、末地传送门之类的结构。",
			Template: "/locate {0}",
			Params: []ParamDef{
				p("结构", "minecraft:village_plains", "minecraft:village_plains", true),
			},
		},
		{
			Name:     "schedule 延迟执行",
			Hint:     "把一条命令挂到函数里，稍后执行。",
			Template: "/schedule {0} {1} {2}",
			Params: []ParamDef{
				p("函数名", "my:task", "my:task", true),
				p("时间", "5s", "5s", true),
				p("命令", "say 到了", "say 到了", true),
			},
		},
		{
			Name:     "function 调用函数",
			Hint:     "执行一个函数文件。",
			Template: "/function {0}",
			Params: []ParamDef{
				p("函数", "minecraft:tick", "minecraft:tick", true),
			},
		},
		{
			Name:     "save-all 存档",
			Hint:     "保存全部区块与数据。",
			Template: "/save-all {0}",
			Params: []ParamDef{
				p("范围", "all", "all", false),
			},
		},
		{
			Name:     "reload 重载",
			Hint:     "重新加载数据包与函数。",
			Template: "/reload {0}",
			Params: []ParamDef{
				p("范围", "", "", false),
			},
		},
		{
			Name:     "stop 停服",
			Hint:     "关掉服务器（会先保存）。",
			Template: "/stop {0}",
			Params: []ParamDef{
				p("延迟（秒，可空）", "", "", false),
			},
		},
		{
			Name:     "list 玩家列表",
			Hint:     "查看在线玩家与延迟。",
			Template: "/list {0}",
			Params: []ParamDef{
				p("玩家名（可空）", "", "", false),
			},
		},
		{
			Name:     "help 帮助",
			Hint:     "查某条命令的用法。",
			Template: "/help {0}",
			Params: []ParamDef{
				p("命令", "give", "give", true),
			},
		},
	}
}

// CommandRequest 一次生成请求。Args 的长度需与对应类型的参数个数一致，
// 少传的部分按空字符串处理。
type CommandRequest struct {
	Kind int      `json:"kind"`
	Args []string `json:"args"`
	NBT  string   `json:"nbt"`
}

// CommandResult 生成结果。
type CommandResult struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	Command string `json:"command"`
}

// BuildCommand 按类型拼出完整命令。
func BuildCommand(kind int, args []string, nbt string) (string, error) {
	kinds := CommandKinds()
	if kind < 0 || kind >= len(kinds) {
		return "", fmt.Errorf("未知的命令类型")
	}
	def := kinds[kind]

	// 补齐到参数个数，避免前端少传时越界
	v := make([]string, len(def.Params))
	for i := range def.Params {
		if i < len(args) {
			v[i] = strings.TrimSpace(args[i])
		}
	}
	n := strings.TrimSpace(nbt)

	// 必填校验
	for i, pd := range def.Params {
		if pd.Required && v[i] == "" {
			return "", fmt.Errorf("「%s」不能为空", pd.Label)
		}
	}

	// 有模板的直接按模板拼
	if def.Template != "" {
		out := def.Template
		for i := range def.Params {
			out = strings.ReplaceAll(out, fmt.Sprintf("{%d}", i), v[i])
		}
		return tidy(out) + n, nil
	}

	switch kind {
	case 0: // give
		// 数量留空按 1 处理，避免清空输入框后直接报错
		cmd := "/give " + v[0] + " " + v[1] + " " + orDefault(v[2], "1")
		return cmd + n, nil

	case 1: // tp
		return "/tp " + v[0] + " " + v[1] + " " + v[2] + " " + v[3], nil

	case 2: // summon
		return "/summon " + v[0] + " " + v[1] + " " + v[2] + " " + v[3] + n, nil

	case 3: // effect
		lv, _ := strconv.Atoi(orDefault(v[3], "1"))
		// 命令等级从 0 开始，界面上按玩家习惯从 1 开始
		if lv < 1 {
			lv = 1
		}
		return fmt.Sprintf("/effect give %s %s %s %d", v[0], v[1], v[2], lv-1), nil
	}
	return "", fmt.Errorf("未知的命令类型")
}

// tidy 收掉多余空格，模板里空参数留下的坑就靠它抹平。
func tidy(s string) string {
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	return strings.TrimSpace(s)
}

// require 检查前 lastIndex+1 个参数都不为空。
func require(v []string, lastIndex int, msg string) error {
	if len(v) <= lastIndex {
		return fmt.Errorf("%s", msg)
	}
	for i := 0; i <= lastIndex; i++ {
		if strings.TrimSpace(v[i]) == "" {
			return fmt.Errorf("%s", msg)
		}
	}
	return nil
}

func orDefault(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

// NBTSnippet 常用 NBT 片段，前端一键插入。
type NBTSnippet struct {
	Name    string `json:"name"`
	Snippet string `json:"snippet"`
}

// NBTSnippets 返回常用 NBT 片段。
func NBTSnippets() []NBTSnippet {
	return []NBTSnippet{
		{Name: "自定义名称", Snippet: `{CustomName:'{"text":"我的神剑","color":"gold"}'}`},
		{Name: "无法破坏", Snippet: `{Unbreakable:1b}`},
		{Name: "锋利 X", Snippet: `{Enchantments:[{id:"minecraft:sharpness",lvl:10s}]}`},
		{Name: "发光", Snippet: `{Enchantments:[{id:"minecraft:unbreaking",lvl:5s}],HideFlags:1}`},
		{Name: "自定义 Lore", Snippet: `{Lore:['{"text":"第一行","color":"gray"}']}`},
		{Name: "火焰抗性", Snippet: `{Enchantments:[{id:"minecraft:fire_protection",lvl:4s}]}`},
		{Name: "无限耐久", Snippet: `{Unbreakable:1b}`},
	}
}
