// Package seedmap 按种子与坐标推算生物群系分布，生成俯视示意图。
//
// 这是基于值噪声（value noise）的近似还原，用于找方向和规划路线，
// 不代表世界的逐方块真实地形；要逐方块精确结果得靠 cubiomes 那套完整算法。
//
// 与 VB 版相比修掉了两个隐患：
//  1. 噪声阈值改成按本图分位数取，噪声场绝对值随种子漂移时不会整张图变成海；
//  2. 位运算全程走 uint64，不会因为 32 位截断让同一个坐标算出两种颜色。
package seedmap

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Biome 是一个群系的展示信息，顺序即判定结果里的索引。
type Biome struct {
	Name string `json:"name"`
	Hex  string `json:"hex"`
}

// Biomes 是示意图里会用到的九种地形，索引与 classify 的返回值一一对应。
var Biomes = []Biome{
	{"海洋", "#2D5FA8"},
	{"沙滩", "#E8D8A0"},
	{"平原", "#6FA84A"},
	{"森林", "#3F6E32"},
	{"丛林", "#2E7A2E"},
	{"沙漠", "#E0C878"},
	{"沼泽", "#59703C"},
	{"雪原", "#EDF3FF"},
	{"山地", "#8C8C8C"},
}

// Request 是一次生成请求。Side 是边长（格数），一格等于一个区块。
type Request struct {
	Seed           string `json:"seed"`
	CenterX        int    `json:"centerX"`
	CenterZ        int    `json:"centerZ"`
	Side           int    `json:"side"`
	ShowStructures bool   `json:"showStructures"`
}

// Result 直接给前端用：PNG 走 base64，避免再多一层二进制通道。
type Result struct {
	OK       bool    `json:"ok"`
	Error    string  `json:"error,omitempty"`
	Info     string  `json:"info"`
	PNG      string  `json:"png"`
	Side     int     `json:"side"`
	Legend   []Biome `json:"legend"`
	SeedInt  int     `json:"seedInt"`
	Village  int     `json:"village"`
	Fortress int     `json:"fortress"`
}

// HashString 把任意文本种子压成整数，规则对齐 Java 版 String.hashCode 的变体。
func HashString(s string) int {
	t := strings.TrimSpace(s)
	if t == "" {
		return 0
	}
	if n, err := strconv.ParseInt(t, 10, 64); err == nil {
		return int(n & 0x7FFFFFFF)
	}
	h := int64(1125899906842597)
	for _, ch := range t {
		h = (h*131 + int64(ch)) & 0xFFFFFFFF
	}
	return int(h & 0x7FFFFFFF)
}

// rand01 是坐标哈希，返回 [0,1)。全部用 uint64 做，避免负数右移的歧义。
func rand01(x, y, seed int) float64 {
	h := (uint64(uint32(x)) & 0xFFFF) * 374761393
	h ^= (uint64(uint32(y)) & 0xFFFF) * 668265263
	h ^= (uint64(uint32(seed)) & 0xFFFF) * 1013904223
	h &= 0xFFFFFFFF
	h = ((h ^ (h >> 13)) * 1274126177) & 0xFFFFFFFF
	h ^= h >> 16
	return float64(h&0xFFFFFF) / float64(0xFFFFFF)
}

// noise2D 是双线性插值的值噪声，插值曲线用 smoothstep 让色块边界不生硬。
func noise2D(x, y float64, seed int) float64 {
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	fx = fx * fx * (3 - 2*fx)
	fy = fy * fy * (3 - 2*fy)

	v00 := rand01(x0, y0, seed)
	v10 := rand01(x0+1, y0, seed)
	v01 := rand01(x0, y0+1, seed)
	v11 := rand01(x0+1, y0+1, seed)

	a := v00 + (v10-v00)*fx
	b := v01 + (v11-v01)*fx
	return a + (b-a)*fy
}

// fbm 叠四层噪声，幅度递减，得到有大块也有细节的地形。
func fbm(x, y float64, seed int) float64 {
	var v, amp, f float64 = 0, 0.55, 1
	for i := 0; i < 4; i++ {
		v += noise2D(x*f, y*f, seed+i*17) * amp
		amp *= 0.5
		f *= 2
	}
	return v
}

// quantile 取已排序切片的分位数，边界全部夹住。
func quantile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if p < 0 {
		p = 0
	} else if p > 1 {
		p = 1
	}
	k := int(math.Round(float64(len(sorted)-1) * p))
	if k < 0 {
		k = 0
	}
	if k > len(sorted)-1 {
		k = len(sorted) - 1
	}
	return sorted[k]
}

func parseHex(s string) color.RGBA {
	var r, g, b uint8 = 128, 128, 128
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) >= 6 {
		v, err := strconv.ParseUint(s[:6], 16, 32)
		if err == nil {
			r = uint8(v >> 16)
			g = uint8(v >> 8)
			b = uint8(v)
		}
	}
	return color.RGBA{R: r, G: g, B: b, A: 255}
}

// Render 生成示意图。Side 会被夹到 [32, 512]，防止误传大数字把内存吃光。
func Render(req Request) Result {
	side := req.Side
	switch {
	case side == 0:
		side = 128 // 未指定时给个够看的默认值
	case side < 32:
		side = 32
	case side > 512:
		side = 512
	}

	seed := HashString(req.Seed)
	total := side * side
	cont := make([]float64, total)
	temp := make([]float64, total)
	hum := make([]float64, total)

	startChunkX := req.CenterX/16 - side/2
	startChunkZ := req.CenterZ/16 - side/2

	for j := 0; j < side; j++ {
		for i := 0; i < side; i++ {
			wx := float64((startChunkX+i)*16 + 8)
			wz := float64((startChunkZ+j)*16 + 8)
			k := j*side + i
			// 采样点整体平移，避开噪声原点附近那片恒定低值区
			cont[k] = fbm(wx/900.0+513.7, wz/900.0+271.9, seed)
			temp[k] = fbm(wx/1600.0+831.7, wz/1600.0+417.3, seed+7)
			hum[k] = fbm(wx/1200.0+673.1, wz/1200.0+951.9, seed+13)
		}
	}

	contSorted := append([]float64(nil), cont...)
	tempSorted := append([]float64(nil), temp...)
	humSorted := append([]float64(nil), hum...)
	sort.Float64s(contSorted)
	sort.Float64s(tempSorted)
	sort.Float64s(humSorted)

	contSea := quantile(contSorted, 0.26)
	contBeach := quantile(contSorted, 0.30)
	contMount := quantile(contSorted, 0.90)
	tempCold := quantile(tempSorted, 0.16)
	tempHot := quantile(tempSorted, 0.80)
	humDry := quantile(humSorted, 0.32)
	humMid := quantile(humSorted, 0.55)
	humWet := quantile(humSorted, 0.80)

	palette := make([]color.RGBA, len(Biomes))
	for i, b := range Biomes {
		palette[i] = parseHex(b.Hex)
	}

	img := image.NewRGBA(image.Rect(0, 0, side, side))
	for k := 0; k < total; k++ {
		var idx int
		switch {
		case cont[k] < contSea:
			idx = 0
		case cont[k] < contBeach:
			idx = 1
		case temp[k] < tempCold:
			idx = 7
		case cont[k] > contMount:
			idx = 8
		case temp[k] > tempHot && hum[k] < humDry:
			idx = 5
		case temp[k] > tempHot && hum[k] > humWet:
			idx = 4
		case hum[k] > humWet:
			idx = 6
		case hum[k] > humMid:
			idx = 3
		default:
			idx = 2
		}
		img.SetRGBA(k%side, k/side, palette[idx])
	}

	villages, fortresses := 0, 0
	if req.ShowStructures {
		villages = drawVillages(img, side, startChunkX, startChunkZ, seed)
		fortresses = drawFortresses(img, side, startChunkX, startChunkZ, seed)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return Result{OK: false, Error: "生成 PNG 失败：" + err.Error()}
	}

	info := fmt.Sprintf("种子 %s（%d）　中心 (%d, %d)　范围 %d x %d 格　每格 16 方块（1 区块）",
		displaySeed(req.Seed), seed, req.CenterX, req.CenterZ, side, side)

	return Result{
		OK:       true,
		Info:     info,
		PNG:      "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()),
		Side:     side,
		Legend:   Biomes,
		SeedInt:  seed,
		Village:  villages,
		Fortress: fortresses,
	}
}

// drawVillages 每 32×32 区块放一个候选点，白十字标出，返回实际画了几个。
func drawVillages(img *image.RGBA, side, startChunkX, startChunkZ, seed int) int {
	n := 0
	vx := floorDiv(startChunkX, 32)
	vz := floorDiv(startChunkZ, 32)
	white := color.RGBA{255, 255, 255, 255}
	for j := 0; j <= side/32+2; j++ {
		for i := 0; i <= side/32+2; i++ {
			ccx := (vx + i) * 32
			ccz := (vz + j) * 32
			if rand01(ccx, ccz, seed+101) <= 0.45 {
				continue
			}
			if plotCross(img, side, ccx-startChunkX, ccz-startChunkZ, white) {
				n++
			}
		}
	}
	return n
}

// drawFortresses 每 48×48 区块放一个候选点，深灰点标出。
func drawFortresses(img *image.RGBA, side, startChunkX, startChunkZ, seed int) int {
	n := 0
	fx := floorDiv(startChunkX, 48)
	fz := floorDiv(startChunkZ, 48)
	dark := color.RGBA{32, 32, 32, 255}
	for j := 0; j <= side/48+2; j++ {
		for i := 0; i <= side/48+2; i++ {
			ccx := (fx + i) * 48
			ccz := (fz + j) * 48
			if rand01(ccx, ccz, seed+202) <= 0.6 {
				continue
			}
			if plotDot(img, side, ccx-startChunkX, ccz-startChunkZ, dark) {
				n++
			}
		}
	}
	return n
}

func plotDot(img *image.RGBA, side, x, y int, c color.RGBA) bool {
	if x < 0 || x >= side || y < 0 || y >= side {
		return false
	}
	img.SetRGBA(x, y, c)
	return true
}

func plotCross(img *image.RGBA, side, x, y int, c color.RGBA) bool {
	hit := plotDot(img, side, x, y, c)
	plotDot(img, side, x-1, y, c)
	plotDot(img, side, x+1, y, c)
	plotDot(img, side, x, y-1, c)
	plotDot(img, side, x, y+1, c)
	return hit
}

// floorDiv 是向下取整的整除，负数坐标才不会算错区块。
func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func displaySeed(s string) string {
	t := strings.TrimSpace(s)
	if t == "" {
		return "0"
	}
	return t
}

// PNGOf 从 data URL 里取出原始 PNG 字节，供共享内存总线输出。
func PNGOf(dataURL string) []byte {
	i := strings.Index(dataURL, "base64,")
	if i < 0 {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(dataURL[i+7:])
	if err != nil {
		return nil
	}
	return raw
}
