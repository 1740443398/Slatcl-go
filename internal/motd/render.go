// MOTD 文本渲染：把 JSON 聊天组件与传统 § 颜色码统一解析成 Span 列表，
// 前端按 Span 着色显示，逻辑与 VB 版保持一致。
package motd

import (
	"encoding/json"
	"strings"
)

// Span 是一段同样式的文本。
type Span struct {
	Text      string `json:"text"`
	Color     string `json:"color,omitempty"`
	Bold      bool   `json:"bold,omitempty"`
	Italic    bool   `json:"italic,omitempty"`
	Underline bool   `json:"underline,omitempty"`
	Strike    bool   `json:"strike,omitempty"`
}

// 命名色 → CSS 颜色（与 Minecraft 原版一致）。
var namedColors = map[string]string{
	"black":        "#000000",
	"dark_blue":    "#0000AA",
	"dark_green":   "#00AA00",
	"dark_aqua":    "#00AAAA",
	"dark_red":     "#AA0000",
	"dark_purple":  "#AA00AA",
	"gold":         "#FFAA00",
	"gray":         "#AAAAAA",
	"dark_gray":    "#555555",
	"blue":         "#5555FF",
	"green":        "#55FF55",
	"aqua":         "#55FFFF",
	"red":          "#FF5555",
	"light_purple": "#FF55FF",
	"yellow":       "#FFFF55",
	"white":        "#FFFFFF",
}

// 传统 § 颜色码 → CSS。
var legacyColors = map[byte]string{
	'0': "#000000", '1': "#0000AA", '2': "#00AA00", '3': "#00AAAA",
	'4': "#AA0000", '5': "#AA00AA", '6': "#FFAA00", '7': "#AAAAAA",
	'8': "#555555", '9': "#5555FF", 'a': "#55FF55", 'b': "#55FFFF",
	'c': "#FF5555", 'd': "#FF55FF", 'e': "#FFFF55", 'f': "#FFFFFF",
}

// ParseChat 解析 description 字段：可能是字符串，也可能是聊天组件对象/数组。
func ParseChat(raw json.RawMessage) []Span {
	var spans []Span
	parseNode(raw, &Span{}, &spans)
	return spans
}

func parseNode(raw json.RawMessage, base *Span, out *[]Span) {
	if len(raw) == 0 {
		return
	}
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "\"") {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			// 纯字符串也可能带 § 传统颜色码（Hypixel 就是这么发的），一并解析
			*out = append(*out, ParseLegacy(s)...)
		}
		return
	}
	if strings.HasPrefix(trimmed, "[") {
		var arr []json.RawMessage
		if json.Unmarshal(raw, &arr) == nil && len(arr) > 0 {
			parseNode(arr[0], base, out)
			for _, item := range arr[1:] {
				parseNode(item, base, out)
			}
		}
		return
	}
	var node struct {
		Text      string          `json:"text"`
		Color     string          `json:"color"`
		Bold      *bool           `json:"bold"`
		Italic    *bool           `json:"italic"`
		Underline *bool           `json:"underlined"`
		Strike    *bool           `json:"strikethrough"`
		Extra     json.RawMessage `json:"extra"`
		Translate string          `json:"translate"`
	}
	if json.Unmarshal(raw, &node) != nil {
		return
	}
	cur := Span{Text: node.Text, Color: base.Color, Bold: base.Bold,
		Italic: base.Italic, Underline: base.Underline, Strike: base.Strike}
	if v, ok := namedColors[strings.ToLower(node.Color)]; ok {
		cur.Color = v
	} else if strings.HasPrefix(node.Color, "#") && len(node.Color) >= 7 {
		cur.Color = node.Color[:7]
	}
	if node.Bold != nil {
		cur.Bold = *node.Bold
	}
	if node.Italic != nil {
		cur.Italic = *node.Italic
	}
	if node.Underline != nil {
		cur.Underline = *node.Underline
	}
	if node.Strike != nil {
		cur.Strike = *node.Strike
	}
	if cur.Text != "" {
		*out = append(*out, cur)
	}
	if len(node.Extra) > 0 {
		parseNode(node.Extra, &cur, out)
	}
}

// ParseLegacy 解析传统 § 颜色码文本（基岩版常用）。
func ParseLegacy(text string) []Span {
	var spans []Span
	cur := Span{}
	var sb strings.Builder
	flush := func() {
		if sb.Len() > 0 {
			cur.Text = sb.String()
			spans = append(spans, cur)
			sb.Reset()
		}
	}
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		if runes[i] == '\u00a7' && i+1 < len(runes) {
			code := runes[i+1]
			flush()
			i++
			switch {
			case legacyColors[byte(code)] != "":
				cur = Span{Color: legacyColors[byte(code)]}
			case code == 'l':
				cur.Bold = true
			case code == 'o':
				cur.Italic = true
			case code == 'n':
				cur.Underline = true
			case code == 'm':
				cur.Strike = true
			case code == 'r':
				cur = Span{}
			}
			continue
		}
		sb.WriteRune(runes[i])
	}
	flush()
	return spans
}
