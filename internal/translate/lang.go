// Package translate 负责模组语言文件的读写与 GLM 批量翻译。
//
// 语言文件有两种：1.13+ 的 .json（键值对象）与旧版 .lang（key=value 文本）。
// 写回时必须保持原有格式与顺序，否则模组作者一 diff 全是噪音，
// 所以这里不用 map 序列化，而是把原始行/键序一路留着。
package translate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Entry 是一条可翻译条目。
type Entry struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

type lineKind int

const (
	lineRaw lineKind = iota // 空行、注释、无法识别的行，原样输出
	lineKV                  // key=value
)

type langLine struct {
	kind lineKind
	raw  string
	key  string
}

// Document 是一份已读入内存的语言文件。
type Document struct {
	path    string
	format  string // "json" 或 "lang"
	entries []Entry
	order   []string
	values  map[string]string
	raws    map[string]json.RawMessage // 非字符串值原样保留，不参与翻译
	lines   []langLine                 // 仅 .lang 使用
}

// Read 读入语言文件。扩展名不区分大小写。
func Read(path string) (*Document, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(path, raw)
}

// Parse 从字节解析语言文件，供整包汉化 Agent 处理内存中的条目用。
// name 只用来判断格式（.json / .lang）与记录来源路径。
func Parse(name string, raw []byte) (*Document, error) {
	// 有些老文件带 UTF-8 BOM，json 解析器不认识
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})

	doc := &Document{
		path:   name,
		values: make(map[string]string),
		raws:   make(map[string]json.RawMessage),
	}
	if strings.EqualFold(filepath.Ext(name), ".json") {
		doc.format = "json"
		return doc, doc.parseJSON(raw)
	}
	doc.format = "lang"
	return doc, doc.parseLang(raw)
}

// FormatBytes 返回按当前格式重新序列化后的字节，供写回压缩包用。
func (d *Document) FormatBytes() ([]byte, error) {
	if d.format == "json" {
		return d.encodeJSON()
	}
	return d.encodeLang(), nil
}

// parseJSON 用 token 流读，保留键的原始顺序。
func (d *Document) parseJSON(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()

	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("不是合法的 JSON：%w", err)
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return errors.New("语言文件的顶层必须是对象")
	}

	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return err
		}
		key, _ := kt.(string)
		var value any
		if err := dec.Decode(&value); err != nil {
			return err
		}
		d.order = append(d.order, key)
		switch v := value.(type) {
		case string:
			d.values[key] = v
			d.entries = append(d.entries, Entry{Key: key, Text: v})
		default:
			// 少数模组会用数组做复数形式，这类条目整段保留、不翻译
			rawValue, err := json.Marshal(v)
			if err != nil {
				return err
			}
			d.raws[key] = rawValue
			d.entries = append(d.entries, Entry{Key: key, Text: string(rawValue)})
		}
	}
	return nil
}

// parseLang 按行解析 key=value，注释与空行记成 lineRaw 原样保留。
func (d *Document) parseLang(raw []byte) error {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			d.lines = append(d.lines, langLine{kind: lineRaw, raw: line})
			continue
		}
		eq := strings.Index(line, "=")
		if eq <= 0 {
			d.lines = append(d.lines, langLine{kind: lineRaw, raw: line})
			continue
		}
		key := strings.TrimSpace(line[:eq])
		value := line[eq+1:]
		d.lines = append(d.lines, langLine{kind: lineKV, raw: line, key: key})
		if _, seen := d.values[key]; !seen {
			d.order = append(d.order, key)
			d.entries = append(d.entries, Entry{Key: key, Text: value})
		}
		d.values[key] = value
	}
	return nil
}

// Format 返回 "json" 或 "lang"，界面用来提示保存格式。
func (d *Document) Format() string { return d.format }

// Path 返回源文件路径。
func (d *Document) Path() string { return d.path }

// Entries 返回按原文件顺序排列的条目，调用方可以随意改这个切片。
func (d *Document) Entries() []Entry {
	out := make([]Entry, len(d.entries))
	copy(out, d.entries)
	return out
}

// TextOf 取某条键当前的文本。
func (d *Document) TextOf(key string) string { return d.values[key] }

// SetText 改一条键的文本，值会同步到写回缓冲里。
func (d *Document) SetText(key, text string) {
	if _, exists := d.values[key]; !exists {
		return
	}
	d.values[key] = text
	for i := range d.entries {
		if d.entries[i].Key == key {
			d.entries[i].Text = text
			break
		}
	}
}

// SetTexts 批量改，一次加锁式遍历，供翻译回填使用。
func (d *Document) SetTexts(m map[string]string) {
	for k, v := range m {
		d.SetText(k, v)
	}
}

// MissingKeys 返回空值的键，用于「只翻没翻译过的条目」。
func (d *Document) MissingKeys() []string {
	var out []string
	for _, e := range d.entries {
		if _, isRaw := d.raws[e.Key]; isRaw {
			continue
		}
		if strings.TrimSpace(e.Text) == "" {
			out = append(out, e.Key)
		}
	}
	return out
}

// WriteTo 按原格式写回。JSON 走手工拼接以保住键序，并关掉 HTML 转义。
func (d *Document) WriteTo(path string) error {
	var payload []byte
	var err error
	if d.format == "json" {
		payload, err = d.encodeJSON()
	} else {
		payload = d.encodeLang()
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, payload, 0o644)
}

func (d *Document) encodeJSON() ([]byte, error) {
	var b strings.Builder
	b.WriteString("{\n")
	for i, key := range d.order {
		if i > 0 {
			b.WriteString(",\n")
		}
		b.WriteString("  ")
		b.WriteString(quoteJSON(key))
		b.WriteString(": ")
		if raw, ok := d.raws[key]; ok {
			b.Write(raw)
			continue
		}
		b.WriteString(quoteJSON(d.values[key]))
	}
	b.WriteString("\n}\n")
	return []byte(b.String()), nil
}

func (d *Document) encodeLang() []byte {
	var b strings.Builder
	for _, ln := range d.lines {
		switch ln.kind {
		case lineKV:
			b.WriteString(ln.key)
			b.WriteByte('=')
			b.WriteString(d.values[ln.key])
		default:
			b.WriteString(ln.raw)
		}
		b.WriteString("\r\n")
	}
	return []byte(b.String())
}

// quoteJSON 与 encoding/json 的输出保持一致，但不转义 < > &。
func quoteJSON(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	out := strings.TrimRight(buf.String(), "\n")
	return out
}
