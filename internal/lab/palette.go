// Package lab 提供「实验室工具箱」的纯算法实现。
//
// 这里只做计算：不碰网络、不碰磁盘、不碰 UI。前端负责把输入递进来、
// 把结果画出来，两边各自可测。渐变字、命令、配方、旗帜四个工具
// 的判定规则全部照搬 PCL 版 Modules/Lab 的行为，避免两个版本给出不同结果。
package lab

import (
	"fmt"
	"strconv"
	"strings"
)

// RGB 是一个不含 alpha 的颜色，对应 VB 版的 System.Windows.Media.Color。
type RGB struct {
	R, G, B uint8
}

// MC 十六色：颜色码与对应的十六进制值，顺序即 0-9 a-f。
var (
	paletteCodes = []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "a", "b", "c", "d", "e", "f"}
	paletteHex   = []string{
		"#000000", "#0000AA", "#00AA00", "#00AAAA", "#AA0000", "#AA00AA", "#FFAA00", "#AAAAAA",
		"#555555", "#5555FF", "#55FF55", "#55FFFF", "#FF5555", "#FF55FF", "#FFFF55", "#FFFFFF",
	}
)

// ParseHex 解析 #RRGGBB（# 可省略，也接受 3 位缩写），失败时返回 fallback。
func ParseHex(s string, fallback RGB) RGB {
	t := strings.TrimSpace(s)
	if t == "" {
		return fallback
	}
	t = strings.TrimPrefix(t, "#")
	switch len(t) {
	case 3:
		// #abc -> #aabbcc，和 CSS 的缩写规则一致
		t = string([]byte{t[0], t[0], t[1], t[1], t[2], t[2]})
	case 6:
	default:
		return fallback
	}
	v, err := strconv.ParseUint(t, 16, 32)
	if err != nil {
		return fallback
	}
	return RGB{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v)}
}

// Hex 输出 #RRGGBB（大写，便于和游戏内指令对照）。
func (c RGB) Hex() string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

// clampByte 把插值结果夹回 0-255。NaN 一律当 0，避免转换出未定义值。
func clampByte(v float64) uint8 {
	if v != v { // NaN
		return 0
	}
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

// lerp 在两个颜色之间线性插值。t 会被夹到 [0,1]。
func lerp(a, b RGB, t float64) RGB {
	if t != t {
		t = 0
	}
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return RGB{
		R: clampByte(float64(a.R) + (float64(b.R)-float64(a.R))*t),
		G: clampByte(float64(a.G) + (float64(b.G)-float64(a.G))*t),
		B: clampByte(float64(a.B) + (float64(b.B)-float64(a.B))*t),
	}
}

// NearestCode 找到最接近的传统颜色码。
// 亮度差额外加权，否则深色容易被判成同色相的亮色。
func NearestCode(c RGB) string {
	best, bestD := 0, -1.0
	for i, hex := range paletteHex {
		p := ParseHex(hex, RGB{})
		dr, dg, db := float64(c.R)-float64(p.R), float64(c.G)-float64(p.G), float64(c.B)-float64(p.B)
		d := dr*dr + dg*dg + db*db
		sumC := float64(c.R) + float64(c.G) + float64(c.B)
		sumP := float64(p.R) + float64(p.G) + float64(p.B)
		if sumC > sumP {
			d += (sumC - sumP) * 2
		} else {
			d += (sumP - sumC) * 2
		}
		if bestD < 0 || d < bestD {
			best, bestD = i, d
		}
	}
	return paletteCodes[best]
}

// codeToHex 把颜色码还原成不带 # 的十六进制，供 JSON 里的 color 字段使用。
func codeToHex(code string) string {
	for i, c := range paletteCodes {
		if c == code {
			return strings.TrimPrefix(paletteHex[i], "#")
		}
	}
	return "FFFFFF"
}
