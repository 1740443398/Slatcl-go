package lab

import (
	"encoding/json"
	"strings"
)

// ---------------------------------------------------------------------------
// 渐变字生成器
// ---------------------------------------------------------------------------

// 输出格式编号，与前端下拉框的顺序一一对应。
const (
	GradientFormatSection = 0 // § 颜色码
	GradientFormatAmp     = 1 // & 颜色码
	GradientFormatTellraw = 2 // tellraw JSON
	GradientFormatTitle   = 3 // title JSON
	GradientFormatPlain   = 4 // 纯文本预览
)

// GradientRequest 一次生成请求。
type GradientRequest struct {
	Text     string `json:"text"`
	StartHex string `json:"startHex"`
	EndHex   string `json:"endHex"`
	LoopBack bool   `json:"loopBack"`
	RGB      bool   `json:"rgb"`    // true=#RRGGBB（1.16+），false=吸附到 16 色
	Format   int    `json:"format"` // 见上方常量
}

// GradientSpan 每个字符最终得到的颜色，前端用它画预览条。
type GradientSpan struct {
	Text  string `json:"text"`
	Color string `json:"color"`
}

// GradientResult 生成结果。OK=false 时 Error 一定有内容。
type GradientResult struct {
	OK      bool           `json:"ok"`
	Error   string         `json:"error,omitempty"`
	Output  string         `json:"output"`
	Chars   int            `json:"chars"`
	Length  int            `json:"length"`
	Preview []GradientSpan `json:"preview"`
}

// chatPart 是 tellraw / title 里单个字符的 JSON 片段。
// 字段顺序就是序列化顺序，跟原版拼出来的字符串保持一致。
type chatPart struct {
	Text  string `json:"text"`
	Color string `json:"color"`
}

type chatRoot struct {
	Text  string     `json:"text"`
	Extra []chatPart `json:"extra"`
}

// GenerateGradient 逐字插值，生成对应格式的字符串。
func GenerateGradient(req GradientRequest) GradientResult {
	text := req.Text
	if text == "" {
		return GradientResult{OK: false, Error: "先输入要渐变的文字"}
	}

	// 默认色与 PCL 版一致：珊瑚红 → 亮蓝
	c1 := ParseHex(req.StartHex, RGB{R: 0xFF, G: 0x6B, B: 0x6B})
	c2 := ParseHex(req.EndHex, RGB{R: 0x4D, G: 0x96, B: 0xFF})

	chars := []rune(text)
	n := len(chars)
	cols := make([]RGB, n)
	spans := make([]GradientSpan, n)
	for i := 0; i < n; i++ {
		t := 0.0
		if n > 1 {
			t = float64(i) / float64(n-1)
		}
		if req.LoopBack {
			// 首尾循环：0 升到 1 再降回 0
			if t < 0.5 {
				t = 2 * t
			} else {
				t = 2 - 2*t
			}
		}
		cols[i] = lerp(c1, c2, t)
		spans[i] = GradientSpan{Text: string(chars[i]), Color: cols[i].Hex()}
	}

	var out string
	switch req.Format {
	case GradientFormatSection, GradientFormatAmp:
		prefix := "\u00a7"
		if req.Format == GradientFormatAmp {
			prefix = "&"
		}
		var sb strings.Builder
		for i := 0; i < n; i++ {
			switch {
			case chars[i] == ' ':
				// 空格不需要染色，染色反而会让复制出来的内容变长
				sb.WriteRune(' ')
			case req.RGB:
				// 1.16+ 写法：§x§R§R§G§G§B§B，每个通道重复两次
				sb.WriteString(prefix)
				sb.WriteByte('x')
				for _, v := range []uint8{cols[i].R, cols[i].G, cols[i].B} {
					pair := hexPair(v)
					sb.WriteString(prefix)
					sb.WriteString(pair[:1])
					sb.WriteString(prefix)
					sb.WriteString(pair[1:])
				}
				sb.WriteRune(chars[i])
			default:
				sb.WriteString(prefix)
				sb.WriteString(NearestCode(cols[i]))
				sb.WriteRune(chars[i])
			}
		}
		out = sb.String()

	case GradientFormatTellraw, GradientFormatTitle:
		parts := make([]chatPart, n)
		for i := 0; i < n; i++ {
			color := cols[i].Hex()
			if !req.RGB {
				color = "#" + codeToHex(NearestCode(cols[i]))
			}
			parts[i] = chatPart{Text: string(chars[i]), Color: color}
		}
		raw, err := json.Marshal(chatRoot{Text: "", Extra: parts})
		if err != nil {
			return GradientResult{OK: false, Error: "序列化失败：" + err.Error()}
		}
		if req.Format == GradientFormatTellraw {
			out = "/tellraw @a " + string(raw)
		} else {
			out = "/title @a title " + string(raw)
		}

	default:
		out = text
	}

	return GradientResult{
		OK:      true,
		Output:  out,
		Chars:   n,
		Length:  len([]rune(out)),
		Preview: spans,
	}
}

// hexPair 输出两位小写十六进制，与 PCL 版 ToString("x2") 一致。
func hexPair(v uint8) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[v>>4], digits[v&0x0f]})
}
