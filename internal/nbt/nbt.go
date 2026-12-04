// Package nbt 是最小可用的 NBT 读取器（只读，够解析投影与结构文件）。
// 支持 gzip 自动识别、BigEndian、全部 12 种 Tag 类型。
package nbt

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
)

// Tag 类型常量。
const (
	TagEnd = iota
	TagByte
	TagShort
	TagInt
	TagLong
	TagFloat
	TagDouble
	TagByteArray
	TagString
	TagList
	TagCompound
	TagIntArray
	TagLongArray
)

// Tag 是一个 NBT 节点。
type Tag struct {
	Type  byte
	Name  string
	Int   int64
	Float float64
	Str   string
	Bytes []byte
	Ints  []int32
	Longs []int64
	List  []*Tag
	Comp  map[string]*Tag
}

// Get 取子节点，空安全。
func (t *Tag) Get(name string) *Tag {
	if t == nil || t.Comp == nil {
		return nil
	}
	return t.Comp[name]
}

// IntOf 取整型子节点，缺失返回 def。
func (t *Tag) IntOf(name string, def int) int {
	if c := t.Get(name); c != nil {
		return int(c.Int)
	}
	return def
}

// StrOf 取字符串子节点。
func (t *Tag) StrOf(name string) string {
	if c := t.Get(name); c != nil {
		return c.Str
	}
	return ""
}

type reader struct {
	r *bufio.Reader
}

func (rd *reader) u8() (byte, error) { return rd.r.ReadByte() }
func (rd *reader) i16() (int16, error) {
	var b [2]byte
	if _, err := io.ReadFull(rd.r, b[:]); err != nil {
		return 0, err
	}
	return int16(binary.BigEndian.Uint16(b[:])), nil
}
func (rd *reader) i32() (int32, error) {
	var b [4]byte
	if _, err := io.ReadFull(rd.r, b[:]); err != nil {
		return 0, err
	}
	return int32(binary.BigEndian.Uint32(b[:])), nil
}
func (rd *reader) i64() (int64, error) {
	var b [8]byte
	if _, err := io.ReadFull(rd.r, b[:]); err != nil {
		return 0, err
	}
	return int64(binary.BigEndian.Uint64(b[:])), nil
}

func (rd *reader) str() (string, error) {
	n, err := rd.i16()
	if err != nil {
		return "", err
	}
	if n < 0 || n > 32767 {
		return "", fmt.Errorf("字符串长度异常：%d", n)
	}
	if n == 0 {
		return "", nil
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(rd.r, b); err != nil {
		return "", err
	}
	return string(b), nil
}

// ParseFile 打开文件并解析，自动识别 gzip。
func ParseFile(path string) (*Tag, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	br := bufio.NewReaderSize(f, 1<<20)
	head, err := br.Peek(2)
	if err != nil && err != io.EOF {
		return nil, err
	}
	var src io.Reader = br
	if len(head) >= 2 && head[0] == 0x1f && head[1] == 0x8b {
		gz, err := gzip.NewReader(br)
		if err != nil {
			return nil, fmt.Errorf("解压失败：%w", err)
		}
		defer gz.Close()
		src = gz
	}
	return Parse(bufio.NewReaderSize(src, 1<<20))
}

// Parse 从流里读一个完整的根 Compound。
func Parse(r *bufio.Reader) (*Tag, error) {
	rd := &reader{r: r}
	typ, err := rd.u8()
	if err != nil {
		return nil, err
	}
	if typ == TagEnd {
		return nil, fmt.Errorf("空的 NBT")
	}
	name, err := rd.str()
	if err != nil {
		return nil, err
	}
	t, err := rd.payload(typ, 0)
	if err != nil {
		return nil, err
	}
	if t != nil {
		t.Name = name
	}
	return t, nil
}

func (rd *reader) payload(typ byte, depth int) (*Tag, error) {
	if depth > 48 {
		return nil, fmt.Errorf("NBT 嵌套过深")
	}
	t := &Tag{Type: typ}
	switch typ {
	case TagByte:
		b, err := rd.u8()
		if err != nil {
			return nil, err
		}
		t.Int = int64(int8(b))
	case TagShort:
		v, err := rd.i16()
		if err != nil {
			return nil, err
		}
		t.Int = int64(v)
	case TagInt:
		v, err := rd.i32()
		if err != nil {
			return nil, err
		}
		t.Int = int64(v)
	case TagLong:
		v, err := rd.i64()
		if err != nil {
			return nil, err
		}
		t.Int = v
	case TagFloat:
		v, err := rd.i32()
		if err != nil {
			return nil, err
		}
		t.Float = float64(math.Float32frombits(uint32(v)))
	case TagDouble:
		v, err := rd.i64()
		if err != nil {
			return nil, err
		}
		t.Float = math.Float64frombits(uint64(v))
	case TagByteArray:
		n, err := rd.i32()
		if err != nil {
			return nil, err
		}
		if n < 0 || n > 64<<20 {
			return nil, fmt.Errorf("字节数组过大：%d", n)
		}
		t.Bytes = make([]byte, n)
		_, err = io.ReadFull(rd.r, t.Bytes)
		return t, err
	case TagString:
		v, err := rd.str()
		if err != nil {
			return nil, err
		}
		t.Str = v
	case TagList:
		et, err := rd.u8()
		if err != nil {
			return nil, err
		}
		n, err := rd.i32()
		if err != nil {
			return nil, err
		}
		if n < 0 || n > 8<<20 {
			return nil, fmt.Errorf("列表过大：%d", n)
		}
		t.List = make([]*Tag, 0, min(int(n), 4096))
		for i := int32(0); i < n; i++ {
			item, err := rd.payload(et, depth+1)
			if err != nil {
				return nil, err
			}
			t.List = append(t.List, item)
		}
	case TagCompound:
		t.Comp = make(map[string]*Tag, 16)
		for {
			ct, err := rd.u8()
			if err != nil {
				return nil, err
			}
			if ct == TagEnd {
				break
			}
			nm, err := rd.str()
			if err != nil {
				return nil, err
			}
			item, err := rd.payload(ct, depth+1)
			if err != nil {
				return nil, err
			}
			if item != nil {
				item.Name = nm
				t.Comp[nm] = item
			}
		}
	case TagIntArray:
		n, err := rd.i32()
		if err != nil {
			return nil, err
		}
		if n < 0 || n > 32<<20 {
			return nil, fmt.Errorf("整型数组过大：%d", n)
		}
		t.Ints = make([]int32, n)
		for i := range t.Ints {
			v, err := rd.i32()
			if err != nil {
				return nil, err
			}
			t.Ints[i] = v
		}
	case TagLongArray:
		n, err := rd.i32()
		if err != nil {
			return nil, err
		}
		if n < 0 || n > 32<<20 {
			return nil, fmt.Errorf("长整型数组过大：%d", n)
		}
		t.Longs = make([]int64, n)
		for i := range t.Longs {
			v, err := rd.i64()
			if err != nil {
				return nil, err
			}
			t.Longs[i] = v
		}
	default:
		return nil, fmt.Errorf("未知 Tag 类型 %d", typ)
	}
	return t, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
