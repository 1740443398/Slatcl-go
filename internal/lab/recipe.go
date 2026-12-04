package lab

import (
	"encoding/json"
	"strings"
)

// ---------------------------------------------------------------------------
// 配方生成器：输出可直接放进数据包的 recipe JSON
// ---------------------------------------------------------------------------

// 配方类型编号，对应前端下拉框顺序。
const (
	RecipeShaped    = 0 // 工作台（有序）
	RecipeShapeless = 1 // 工作台（无序）
	RecipeSmelting  = 2 // 熔炉
	RecipeStonecut  = 3 // 切石机
)

// RecipeRequest 一次生成请求。Cells 固定 9 格（工作台 3x3），
// 熔炉与切石机只读第 0 格。
type RecipeRequest struct {
	Kind     int      `json:"kind"`
	Cells    []string `json:"cells"`
	Output   string   `json:"output"`
	Count    int      `json:"count"`
	Exp      float64  `json:"exp"`
	CookTime int      `json:"cookTime"`
}

// RecipeResult 生成结果。JSON 是格式化好的多行文本，可直接落盘。
type RecipeResult struct {
	OK          bool   `json:"ok"`
	Error       string `json:"error,omitempty"`
	JSON        string `json:"json"`
	SuggestName string `json:"suggestName"`
}

// 下面几个结构体的字段顺序就是 JSON 里的书写顺序，和原版数据包保持一致。
type recipeItem struct {
	Item string `json:"item"`
}

type recipeCount struct {
	Item  string `json:"item"`
	Count int    `json:"count"`
}

type shapedRecipe struct {
	Type    string                `json:"type"`
	Pattern []string              `json:"pattern"`
	Key     map[string]recipeItem `json:"key"`
	Result  recipeCount           `json:"result"`
}

type shapelessRecipe struct {
	Type        string       `json:"type"`
	Ingredients []recipeItem `json:"ingredients"`
	Result      recipeCount  `json:"result"`
}

type smeltingRecipe struct {
	Type        string      `json:"type"`
	Ingredient  recipeItem  `json:"ingredient"`
	Result      recipeCount `json:"result"`
	Experience  float64     `json:"experience"`
	CookingTime int         `json:"cookingtime"`
}

type stonecuttingRecipe struct {
	Type       string     `json:"type"`
	Ingredient recipeItem `json:"ingredient"`
	Result     string     `json:"result"`
	Count      int        `json:"count"`
}

// GenerateRecipe 生成配方 JSON。
func GenerateRecipe(req RecipeRequest) RecipeResult {
	output := strings.TrimSpace(req.Output)
	if output == "" {
		return RecipeResult{OK: false, Error: "请先填写产物物品"}
	}
	outItem := normalizeItem(output)
	count := req.Count
	if count < 1 {
		count = 1
	}

	cells := make([]string, 9)
	for i := 0; i < 9 && i < len(req.Cells); i++ {
		cells[i] = strings.TrimSpace(req.Cells[i])
	}

	var v any
	switch req.Kind {
	case RecipeShaped:
		// 裁掉四周的空行空列，否则游戏里会因为尺寸不符而无法匹配
		minR, maxR, minC, maxC := 2, 0, 2, 0
		any := false
		for r := 0; r < 3; r++ {
			for c := 0; c < 3; c++ {
				if cells[r*3+c] == "" {
					continue
				}
				any = true
				if r < minR {
					minR = r
				}
				if r > maxR {
					maxR = r
				}
				if c < minC {
					minC = c
				}
				if c > maxC {
					maxC = c
				}
			}
		}
		if !any {
			return RecipeResult{OK: false, Error: "请至少填一个材料"}
		}

		letters := "ABCDEFGHI"
		next := 0
		key := map[string]recipeItem{}
		order := make([]string, 0, 9) // 已分配字母的顺序，用来查重复材料
		var pattern []string
		for r := minR; r <= maxR; r++ {
			var row strings.Builder
			for c := minC; c <= maxC; c++ {
				it := cells[r*3+c]
				if it == "" {
					row.WriteByte(' ')
					continue
				}
				it = normalizeItem(it)
				l := ""
				for _, used := range order {
					if key[used].Item == it {
						l = used
						break
					}
				}
				if l == "" {
					if next >= len(letters) {
						return RecipeResult{OK: false, Error: "材料种类超过 9 种，游戏不支持"}
					}
					l = string(letters[next])
					next++
					key[l] = recipeItem{Item: it}
					order = append(order, l)
				}
				row.WriteString(l)
			}
			pattern = append(pattern, row.String())
		}
		v = shapedRecipe{
			Type:    "minecraft:crafting_shaped",
			Pattern: pattern,
			Key:     key,
			Result:  recipeCount{Item: outItem, Count: count},
		}

	case RecipeShapeless:
		var ing []recipeItem
		for _, c := range cells {
			if c != "" {
				ing = append(ing, recipeItem{Item: normalizeItem(c)})
			}
		}
		if len(ing) == 0 {
			return RecipeResult{OK: false, Error: "请至少填一个材料"}
		}
		v = shapelessRecipe{
			Type:        "minecraft:crafting_shapeless",
			Ingredients: ing,
			Result:      recipeCount{Item: outItem, Count: count},
		}

	case RecipeSmelting:
		if cells[0] == "" {
			return RecipeResult{OK: false, Error: "熔炉配方需要在左上角填原料"}
		}
		cookTime := req.CookTime
		if cookTime <= 0 {
			cookTime = 200
		}
		v = smeltingRecipe{
			Type:        "minecraft:smelting",
			Ingredient:  recipeItem{Item: normalizeItem(cells[0])},
			Result:      recipeCount{Item: outItem, Count: count},
			Experience:  req.Exp,
			CookingTime: cookTime,
		}

	case RecipeStonecut:
		if cells[0] == "" {
			return RecipeResult{OK: false, Error: "切石机配方需要在左上角填原料"}
		}
		v = stonecuttingRecipe{
			Type:       "minecraft:stonecutting",
			Ingredient: recipeItem{Item: normalizeItem(cells[0])},
			Result:     outItem,
			Count:      count,
		}

	default:
		return RecipeResult{OK: false, Error: "未知的配方类型"}
	}

	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return RecipeResult{OK: false, Error: "序列化失败：" + err.Error()}
	}
	return RecipeResult{
		OK:          true,
		JSON:        string(raw),
		SuggestName: suggestRecipeName(output),
	}
}

// normalizeItem 补全 minecraft: 命名空间。
func normalizeItem(s string) string {
	t := strings.TrimSpace(s)
	if t == "" || strings.Contains(t, ":") {
		return t
	}
	return "minecraft:" + t
}

// suggestRecipeName 用产物名做文件名建议。
func suggestRecipeName(item string) string {
	t := strings.TrimSpace(item)
	if i := strings.LastIndex(t, ":"); i >= 0 {
		t = t[i+1:]
	}
	if t == "" {
		t = "recipe"
	}
	return strings.ToLower(strings.ReplaceAll(t, " ", "_"))
}

// RecipeSample 返回每种配方的示例材料与产物，供前端「填入示例」使用。
func RecipeSample(kind int) (cells []string, output string) {
	cells = make([]string, 9)
	switch kind {
	case RecipeShaped:
		cells[0] = "minecraft:iron_ingot"
		cells[1] = "minecraft:iron_ingot"
		cells[2] = "minecraft:iron_ingot"
		cells[4] = "minecraft:stick"
		cells[7] = "minecraft:stick"
		return cells, "minecraft:iron_pickaxe"
	case RecipeShapeless:
		cells[0] = "minecraft:iron_ingot"
		cells[4] = "minecraft:gunpowder"
		return cells, "minecraft:fire_charge"
	case RecipeSmelting:
		cells[0] = "minecraft:raw_iron"
		return cells, "minecraft:iron_ingot"
	default:
		cells[0] = "minecraft:stone"
		return cells, "minecraft:stone_slab"
	}
}
