package lab

import (
	"math"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------------------
// 旗帜设计器：图案目录 + NBT 命令 + 20x40 像素示意
// ---------------------------------------------------------------------------

// Dye 一种染料。Idx 就是 NBT 里 Base / Color 的数值。
type Dye struct {
	Name string `json:"name"`
	Hex  string `json:"hex"`
}

// BannerPattern 一种旗帜图案。
type BannerPattern struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var dyes = []Dye{
	{"白色", "#F9FFFE"}, {"橙色", "#F9801D"}, {"品红色", "#C74EBD"}, {"淡蓝色", "#3AB3DA"},
	{"黄色", "#FED83D"}, {"黄绿色", "#80C71F"}, {"粉红色", "#F38BAA"}, {"灰色", "#474F52"},
	{"淡灰色", "#9D9D97"}, {"青色", "#169C9C"}, {"紫色", "#8932B8"}, {"蓝色", "#3C44AA"},
	{"棕色", "#835432"}, {"绿色", "#5E7C16"}, {"红色", "#B02E26"}, {"黑色", "#1D1D21"},
}

var bannerPatterns = []BannerPattern{
	{"stripe_bottom", "横条（底部）"}, {"stripe_top", "横条（顶部）"}, {"stripe_center", "横条（中间）"},
	{"stripe_left", "竖条（左侧）"}, {"stripe_right", "竖条（右侧）"}, {"stripe_middle", "竖条（中间）"},
	{"small_stripes", "细横纹"}, {"cross", "十字"}, {"straight_cross", "斜十字"},
	{"diagonal_left", "左斜"}, {"diagonal_right", "右斜"}, {"diagonal_up_left", "上左斜"},
	{"diagonal_up_right", "上右斜"}, {"circle", "圆形"}, {"rhombus", "菱形"},
	{"border", "方框"}, {"bricks", "砖纹"}, {"curly_border", "波纹边框"},
	{"gradient", "渐变"}, {"gradient_up", "反向渐变"}, {"triangles_bottom", "上下三角"},
	{"half_vertical", "左右半幅"}, {"half_horizontal", "上下半幅"}, {"creeper", "苦力怕"},
	{"skull", "骷髅"}, {"flower", "花朵"}, {"globe", "地球"}, {"mojang", "Mojang 标志"},
}

// Dyes 返回染料表。
func Dyes() []Dye { return dyes }

// BannerPatterns 返回图案表。
func BannerPatterns() []BannerPattern { return bannerPatterns }

// BannerLayer 一层图案：图案 id + 染料序号。
type BannerLayer struct {
	Pattern string `json:"pattern"`
	Color   int    `json:"color"`
}

// BannerRequest 一次生成请求。
type BannerRequest struct {
	Base   int           `json:"base"`
	Layers []BannerLayer `json:"layers"`
	Form   int           `json:"form"` // 0=give，1=setblock
}

// BannerResult 生成结果。Grid 是 40 行 × 20 列的染料序号（十六进制字符），
// 前端按这张表逐像素上色，保证预览和命令里的数据完全同源。
type BannerResult struct {
	OK      bool          `json:"ok"`
	Error   string        `json:"error,omitempty"`
	Command string        `json:"command"`
	Grid    []string      `json:"grid"`
	Layers  []BannerLayer `json:"layers"`
}

// 图案层数上限，与游戏内一致。
const BannerMaxLayers = 6

// BuildBanner 生成命令与像素示意。
func BuildBanner(req BannerRequest) BannerResult {
	base := req.Base
	if base < 0 || base >= len(dyes) {
		base = 0
	}
	layers := make([]BannerLayer, 0, len(req.Layers))
	for _, l := range req.Layers {
		if len(layers) >= BannerMaxLayers {
			break
		}
		if !validPattern(l.Pattern) {
			continue
		}
		if l.Color < 0 || l.Color >= len(dyes) {
			l.Color = 0
		}
		layers = append(layers, l)
	}

	return BannerResult{
		OK:      true,
		Command: bannerCommand(base, layers, req.Form),
		Grid:    bannerGrid(base, layers),
		Layers:  layers,
	}
}

func validPattern(id string) bool {
	for _, p := range bannerPatterns {
		if p.ID == id {
			return true
		}
	}
	return false
}

// bannerCommand 拼出 give / setblock 命令。
func bannerCommand(base int, layers []BannerLayer, form int) string {
	var sb strings.Builder
	sb.WriteString("{BlockEntityTag:{Base:")
	sb.WriteString(strconv.Itoa(base))
	if len(layers) > 0 {
		sb.WriteString(",Patterns:[")
		for i, l := range layers {
			if i > 0 {
				sb.WriteString(",")
			}
			sb.WriteString(`{Pattern:"`)
			sb.WriteString(l.Pattern)
			sb.WriteString(`",Color:`)
			sb.WriteString(strconv.Itoa(l.Color))
			sb.WriteString("}")
		}
		sb.WriteString("]")
	}
	sb.WriteString("}}")
	nbt := sb.String()
	if form == 1 {
		return "/setblock ~ ~ ~ white_banner" + nbt
	}
	return "/give @p white_banner" + nbt + " 1"
}

// bannerGrid 逐像素算出每格属于哪一层，返回 40 行、每行 20 个十六进制字符。
func bannerGrid(base int, layers []BannerLayer) []string {
	const w, h = 20, 40
	cells := make([]int, w*h)
	for i := range cells {
		cells[i] = base
	}
	for _, l := range layers {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if patternHit(l.Pattern, x, y, w, h) {
					cells[y*w+x] = l.Color
				}
			}
		}
	}
	const digits = "0123456789abcdef"
	rows := make([]string, h)
	for y := 0; y < h; y++ {
		var row strings.Builder
		for x := 0; x < w; x++ {
			row.WriteByte(digits[cells[y*w+x]&0x0f])
		}
		rows[y] = row.String()
	}
	return rows
}

// patternHit 判断某一像素是否落在图案内（近似还原游戏效果，用于示意）。
func patternHit(pattern string, x, y, w, h int) bool {
	midX := float64(w-1) / 2
	midY := float64(h-1) / 2
	fx, fy := float64(x), float64(y)

	switch pattern {
	case "stripe_bottom":
		return y >= h-6
	case "stripe_top":
		return y <= 5
	case "stripe_center":
		return y >= 18 && y <= 21
	case "stripe_left":
		return x <= 3
	case "stripe_right":
		return x >= w-4
	case "stripe_middle":
		return x >= 8 && x <= 11
	case "small_stripes":
		return (y/3)%2 == 0
	case "cross":
		return (x >= 3 && x <= w-4 && y >= 18 && y <= 21) ||
			(y >= 3 && y <= h-4 && x >= 8 && x <= 11)
	case "straight_cross":
		return (x >= 2 && x <= w-3 && y >= 17 && y <= 22) ||
			(y >= 2 && y <= h-3 && x >= 7 && x <= 12)
	case "diagonal_left":
		return math.Abs((fx-midX)-(fy-midY)*0.5) < 2.0
	case "diagonal_right":
		return math.Abs((fx-midX)+(fy-midY)*0.5) < 2.0
	case "diagonal_up_left":
		return math.Abs((fx-midX)-(midY-fy)*0.5) < 2.0
	case "diagonal_up_right":
		return math.Abs((fx-midX)+(midY-fy)*0.5) < 2.0
	case "circle":
		return math.Hypot(fx-midX, fy-midY) <= 7.5
	case "rhombus":
		return math.Abs(fx-midX)/midX+math.Abs(fy-midY)/midY <= 0.9
	case "border":
		return x <= 1 || x >= w-2 || y <= 1 || y >= h-2
	case "bricks":
		return (y/5)%2 == 0 && (x/6)%2 == 0
	case "curly_border":
		return x <= 1 || x >= w-2 || y <= 1 || y >= h-2 || (x+y)%7 == 0
	case "gradient":
		return y >= h-1-(x*3)
	case "gradient_up":
		return y <= 4+(x*3)
	case "triangles_bottom":
		if y < h-8 {
			return false
		}
		return math.Abs(fx-midX)/midX <= float64(y-(h-8))/8.0
	case "half_vertical":
		return fx >= midX
	case "half_horizontal":
		return fy >= midY
	case "creeper":
		eyeL := x >= 4 && x <= 7 && y >= 12 && y <= 17
		eyeR := x >= 12 && x <= 15 && y >= 12 && y <= 17
		mouth := x >= 7 && x <= 12 && y >= 19 && y <= 27
		jaw := (x >= 5 && x <= 7 && y >= 24 && y <= 28) ||
			(x >= 12 && x <= 14 && y >= 24 && y <= 28)
		return eyeL || eyeR || mouth || jaw
	case "skull":
		face := x >= 5 && x <= 14 && y >= 10 && y <= 24
		eyeL := x >= 7 && x <= 9 && y >= 14 && y <= 17
		eyeR := x >= 11 && x <= 13 && y >= 14 && y <= 17
		return face && !eyeL && !eyeR
	case "flower":
		d := math.Hypot(fx-midX, fy-midY)
		return d <= 4.2 && !(d >= 1.4 && d <= 2.2)
	case "globe":
		d := math.Hypot(fx-midX, fy-midY)
		return d <= 8 && d >= 6.2
	case "mojang":
		return (x/4+y/4)%2 == 0
	}
	return false
}

// BannerPatternName 把图案 id 翻回中文名，供前端的层列表使用。
func BannerPatternName(id string) string {
	for _, p := range bannerPatterns {
		if p.ID == id {
			return p.Name
		}
	}
	return id
}
