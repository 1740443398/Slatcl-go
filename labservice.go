// 实验室工具箱服务：把 internal/lab 的纯算法暴露给前端。
// 这一层只做转接与兜底，逻辑一律沉在 internal/lab 里，方便单测。
package main

import "slatcl-go/internal/lab"

// LabService 实验室工具的服务入口。
type LabService struct{}

// LabCatalog 一次性取回的静态目录，前端挂载时调用一次即可。
type LabCatalog struct {
	CommandKinds   []lab.CommandKind   `json:"commandKinds"`
	NBTSnippets    []lab.NBTSnippet    `json:"nbtSnippets"`
	Dyes           []lab.Dye           `json:"dyes"`
	Patterns       []lab.BannerPattern `json:"patterns"`
	MaxBannerLayer int                 `json:"maxBannerLayer"`
}

// Catalog 返回命令类型、NBT 片段、染料与图案表。
func (s *LabService) Catalog() LabCatalog {
	return LabCatalog{
		CommandKinds:   lab.CommandKinds(),
		NBTSnippets:    lab.NBTSnippets(),
		Dyes:           lab.Dyes(),
		Patterns:       lab.BannerPatterns(),
		MaxBannerLayer: lab.BannerMaxLayers,
	}
}

// Gradient 生成渐变字。
func (s *LabService) Gradient(req lab.GradientRequest) lab.GradientResult {
	return lab.GenerateGradient(req)
}

// Command 生成游戏命令。
func (s *LabService) Command(req lab.CommandRequest) lab.CommandResult {
	cmd, err := lab.BuildCommand(req.Kind, req.Args, req.NBT)
	if err != nil {
		return lab.CommandResult{OK: false, Error: err.Error()}
	}
	return lab.CommandResult{OK: true, Command: cmd}
}

// Recipe 生成数据包配方 JSON。
func (s *LabService) Recipe(req lab.RecipeRequest) lab.RecipeResult {
	return lab.GenerateRecipe(req)
}

// RecipeSample 返回某种配方的示例材料与产物。
type RecipeSampleResult struct {
	Cells  []string `json:"cells"`
	Output string   `json:"output"`
}

// RecipeSample 供「填入示例」按钮使用。
func (s *LabService) RecipeSample(kind int) RecipeSampleResult {
	cells, output := lab.RecipeSample(kind)
	return RecipeSampleResult{Cells: cells, Output: output}
}

// Banner 生成旗帜命令与像素示意。
func (s *LabService) Banner(req lab.BannerRequest) lab.BannerResult {
	return lab.BuildBanner(req)
}
