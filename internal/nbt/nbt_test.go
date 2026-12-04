package nbt

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// 手工拼一段 NBT：根 Compound 里放 Int / String / IntArray / List。
func buildNBT() []byte {
	var b bytes.Buffer
	w := func(v any) { _ = binary.Write(&b, binary.BigEndian, v) }

	w(byte(TagCompound))
	w(uint16(4))
	b.WriteString("Data")

	w(byte(TagInt))
	w(uint16(5))
	b.WriteString("count")
	w(int32(42))

	w(byte(TagString))
	w(uint16(5))
	b.WriteString("level")
	w(uint16(3))
	b.WriteString("abc")

	w(byte(TagIntArray))
	w(uint16(3))
	b.WriteString("pos")
	w(int32(3))
	w([]int32{1, 2, 3})

	w(byte(TagList))
	w(uint16(5))
	b.WriteString("items")
	w(byte(TagString))
	w(int32(2))
	w(uint16(1))
	b.WriteString("a")
	w(uint16(1))
	b.WriteString("b")

	w(byte(TagEnd))
	return b.Bytes()
}

func TestParseTags(t *testing.T) {
	tags, err := Parse(bufio.NewReader(bytes.NewReader(buildNBT())))
	if err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if tags.Type != TagCompound {
		t.Fatalf("根类型 = %d", tags.Type)
	}
	if tags.Name != "Data" {
		t.Fatalf("根名字 = %q", tags.Name)
	}
	if got := tags.IntOf("count", 0); got != 42 {
		t.Fatalf("count = %d", got)
	}
	if got := tags.StrOf("level"); got != "abc" {
		t.Fatalf("level = %q", got)
	}
	pos := tags.Get("pos")
	if pos == nil || len(pos.Ints) != 3 || pos.Ints[2] != 3 {
		t.Fatalf("pos 不对：%+v", pos)
	}
	items := tags.Get("items")
	if items == nil || len(items.List) != 2 || items.List[1].Str != "b" {
		t.Fatalf("items 不对：%+v", items)
	}
	// 缺失的键要回落到默认值，不能 panic
	if got := tags.IntOf("nope", 7); got != 7 {
		t.Fatalf("缺省值 = %d", got)
	}
	if tags.Get("nope") != nil {
		t.Fatal("缺失键应返回 nil")
	}
}

func TestParseFileGzip(t *testing.T) {
	dir := t.TempDir()
	raw := buildNBT()
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write(raw)
	_ = zw.Close()

	p := filepath.Join(dir, "level.dat")
	if err := os.WriteFile(p, gz.Bytes(), 0o644); err != nil {
		t.Fatalf("写文件失败：%v", err)
	}
	tags, err := ParseFile(p)
	if err != nil {
		t.Fatalf("解析 gzip 失败：%v", err)
	}
	if tags.IntOf("count", 0) != 42 {
		t.Fatalf("gzip 内容不对")
	}

	// 未压缩的也要能读
	p2 := filepath.Join(dir, "plain.nbt")
	if err := os.WriteFile(p2, raw, 0o644); err != nil {
		t.Fatalf("写文件失败：%v", err)
	}
	if _, err := ParseFile(p2); err != nil {
		t.Fatalf("解析未压缩文件失败：%v", err)
	}
}
