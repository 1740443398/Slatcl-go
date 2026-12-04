// Package schematic 解析投影文件（Litematica / Sponge / 原版结构），
// 并给出方块统计、等轴测预览图与前端 3D 视图所需的列高数据。
package schematic

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/bits"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"slatcl-go/internal/nbt"
)

// Palette 是调色板里的一项。
type Palette struct {
	Name  string `json:"name"`
	Color string `json:"color"`
	Count int    `json:"count"`
}

// Column 是俯视的一列：用于 3D 视图挤出一根柱子。
type Column struct {
	X int16 `json:"x"`
	Z int16 `json:"z"`
	Y int16 `json:"y"` // 该列最高非空气方块的高度（0 起）
	C uint8 `json:"c"` // 调色板下标
}

// Surface 是交给前端的紧凑载荷。
type Surface struct {
	Size    [3]int   `json:"size"`
	Colors  []string `json:"colors"`
	Columns []Column `json:"columns"`
}

// Loaded 是一次解析的结果。
type Loaded struct {
	Path      string    `json:"path"`
	Name      string    `json:"name"`
	Format    string    `json:"format"`
	Size      [3]int    `json:"size"`
	Regions   int       `json:"regions"`
	Blocks    int       `json:"blocks"`
	Palette   []Palette `json:"palette"`
	Truncated bool      `json:"truncated"`
	Warnings  []string  `json:"warnings"`

	voxels       []voxel
	paletteNames []string
}

type voxel struct {
	x, y, z int16
	p       uint16
}

const maxVoxels = 400000

// Open 解析一个投影文件。
func Open(path string) (*Loaded, error) {
	root, err := nbt.ParseFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取失败：%w", err)
	}
	l := &Loaded{
		Path:     path,
		Name:     strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
		Warnings: []string{},
	}

	switch {
	case root.Get("Regions") != nil:
		err = l.parseLitematic(root)
		l.Format = "litematic"
	case root.Get("BlockData") != nil:
		err = l.parseSponge(root)
		l.Format = "schem"
	case root.Get("blocks") != nil && root.Get("palette") != nil:
		err = l.parseStructure(root)
		l.Format = "structure"
	default:
		return nil, fmt.Errorf("看不懂这个格式，支持 .litematic / .schem / .nbt")
	}
	if err != nil {
		return nil, err
	}

	l.finish()
	return l, nil
}

// ---- Litematica ----

func (l *Loaded) parseLitematic(root *nbt.Tag) error {
	regions := root.Get("Regions")
	if regions == nil || regions.Comp == nil {
		return fmt.Errorf("投影里没有区域")
	}

	minX, minY, minZ := math.MaxInt32, math.MaxInt32, math.MaxInt32
	maxX, maxY, maxZ := math.MinInt32, math.MinInt32, math.MinInt32

	type region struct {
		pos, size [3]int
		tag       *nbt.Tag
	}
	var list []region

	for name, r := range regions.Comp {
		if r == nil || r.Comp == nil {
			continue
		}
		p, s := r.Get("Position"), r.Get("Size")
		if p == nil || s == nil {
			continue
		}
		pos := [3]int{p.IntOf("x", 0), p.IntOf("y", 0), p.IntOf("z", 0)}
		sz := [3]int{s.IntOf("x", 0), s.IntOf("y", 0), s.IntOf("z", 0)}
		// 负尺寸表示区域反着摆，取绝对值后位置要跟着挪
		for i := 0; i < 3; i++ {
			if sz[i] < 0 {
				pos[i] += sz[i] + 1
				sz[i] = -sz[i]
			}
		}
		if sz[0] <= 0 || sz[1] <= 0 || sz[2] <= 0 {
			l.Warnings = append(l.Warnings, "区域 "+name+" 尺寸异常，已跳过")
			continue
		}
		list = append(list, region{pos: pos, size: sz, tag: r})
		minX = minInt(minX, pos[0])
		minY = minInt(minY, pos[1])
		minZ = minInt(minZ, pos[2])
		maxX = maxInt(maxX, pos[0]+sz[0])
		maxY = maxInt(maxY, pos[1]+sz[1])
		maxZ = maxInt(maxZ, pos[2]+sz[2])
	}
	if len(list) == 0 {
		return fmt.Errorf("投影里没有可读区域")
	}
	l.Regions = len(list)
	l.Size = [3]int{maxX - minX, maxY - minY, maxZ - minZ}

	// 全局调色板：多个区域的名字合并，方便统计
	palIndex := map[string]uint16{}
	var palNames []string

	for _, rg := range list {
		pl := rg.tag.Get("BlockStatePalette")
		states := rg.tag.Get("BlockStates")
		if pl == nil || states == nil {
			continue
		}
		local := make([]uint16, len(pl.List))
		for i, item := range pl.List {
			nm := item.StrOf("Name")
			if nm == "" {
				nm = "minecraft:air"
			}
			idx, ok := palIndex[nm]
			if !ok {
				if len(palNames) >= 60000 {
					idx = 0
				} else {
					idx = uint16(len(palNames))
					palIndex[nm] = idx
					palNames = append(palNames, nm)
				}
			}
			local[i] = idx
		}

		bitsPer := bits.Len(uint(len(pl.List) - 1))
		if bitsPer < 2 {
			bitsPer = 2
		}

		sx, sy, sz := rg.size[0], rg.size[1], rg.size[2]
		if int64(sx)*int64(sy)*int64(sz) > 64<<20 {
			l.Truncated = true
			continue
		}
		for y := 0; y < sy; y++ {
			for z := 0; z < sz; z++ {
				for x := 0; x < sx; x++ {
					// Litematica 的线性序是 x 最快、其次 z、最后 y
					i := (y*sz+z)*sx + x
					v := packedGet(states.Longs, i, bitsPer)
					if int(v) >= len(local) {
						continue
					}
					name := palNames[local[v]]
					if isAir(name) {
						continue
					}
					if len(l.voxels) >= maxVoxels {
						l.Truncated = true
						return nil
					}
					l.voxels = append(l.voxels, voxel{
						x: int16(rg.pos[0] - minX + x),
						y: int16(rg.pos[1] - minY + y),
						z: int16(rg.pos[2] - minZ + z),
						p: local[v],
					})
				}
			}
		}
	}
	l.paletteNames = palNames
	return nil
}

// ---- Sponge .schem ----

func (l *Loaded) parseSponge(root *nbt.Tag) error {
	sx := root.IntOf("Width", 0)
	sy := root.IntOf("Height", 0)
	sz := root.IntOf("Length", 0)
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return fmt.Errorf("尺寸字段缺失")
	}
	l.Size = [3]int{sx, sy, sz}
	l.Regions = 1

	pal := root.Get("Palette")
	if pal == nil || pal.Comp == nil {
		return fmt.Errorf("缺少调色板")
	}
	// Sponge 的调色板是 name -> 序号
	byID := make(map[int]string, len(pal.Comp))
	maxID := 0
	for name, t := range pal.Comp {
		id := int(t.Int)
		byID[id] = name
		if id > maxID {
			maxID = id
		}
	}
	names := make([]string, maxID+1)
	for i := range names {
		if n, ok := byID[i]; ok {
			names[i] = n
		} else {
			names[i] = "minecraft:air"
		}
	}

	data := root.Get("BlockData")
	if data == nil {
		return fmt.Errorf("缺少方块数据")
	}
	// BlockData 是 varint 序列，索引顺序 x 最快、其次 z、最后 y
	idx := 0
	pos := 0
	for y := 0; y < sy && pos < len(data.Bytes); y++ {
		for z := 0; z < sz && pos < len(data.Bytes); z++ {
			for x := 0; x < sx && pos < len(data.Bytes); x++ {
				var val, shift uint32
				for pos < len(data.Bytes) {
					b := data.Bytes[pos]
					pos++
					val |= uint32(b&0x7F) << shift
					if b&0x80 == 0 {
						break
					}
					shift += 7
				}
				idx++
				if int(val) >= len(names) {
					continue
				}
				name := names[val]
				if isAir(name) {
					continue
				}
				if len(l.voxels) >= maxVoxels {
					l.Truncated = true
					return nil
				}
				l.voxels = append(l.voxels, voxel{int16(x), int16(y), int16(z), uint16(val)})
			}
		}
	}
	l.paletteNames = names
	return nil
}

// ---- 原版结构 .nbt ----

func (l *Loaded) parseStructure(root *nbt.Tag) error {
	sizeTag := root.Get("size")
	if sizeTag == nil || len(sizeTag.List) < 3 {
		return fmt.Errorf("缺少 size")
	}
	sx := int(sizeTag.List[0].Int)
	sy := int(sizeTag.List[1].Int)
	sz := int(sizeTag.List[2].Int)
	l.Size = [3]int{sx, sy, sz}
	l.Regions = 1

	palTag := root.Get("palette")
	names := make([]string, len(palTag.List))
	for i, t := range palTag.List {
		names[i] = t.StrOf("Name")
	}
	l.paletteNames = names

	blocks := root.Get("blocks")
	for _, b := range blocks.List {
		pos := b.Get("pos")
		if pos == nil || len(pos.List) < 3 {
			continue
		}
		st := int(b.Get("state").Int)
		if st < 0 || st >= len(names) || isAir(names[st]) {
			continue
		}
		if len(l.voxels) >= maxVoxels {
			l.Truncated = true
			return nil
		}
		l.voxels = append(l.voxels, voxel{
			int16(pos.List[0].Int), int16(pos.List[1].Int), int16(pos.List[2].Int), uint16(st),
		})
	}
	return nil
}

// finish 生成统计信息与调色板（按方块数降序）。
func (l *Loaded) finish() {
	counts := make(map[uint16]int, 128)
	for _, v := range l.voxels {
		if int(v.p) < len(l.paletteNames) {
			counts[v.p]++
		}
	}
	for id, n := range counts {
		name := l.paletteNames[id]
		l.Palette = append(l.Palette, Palette{Name: prettyName(name), Color: ColorOf(name), Count: n})
	}
	sort.Slice(l.Palette, func(i, j int) bool { return l.Palette[i].Count > l.Palette[j].Count })
	l.Blocks = len(l.voxels)
}

// Surface 生成前端用的列高数据（只保留每列最高的方块）。
func (l *Loaded) Surface() *Surface {
	s := &Surface{Size: l.Size}
	// 颜色下标按出现顺序重排，前端直接用
	colorIdx := map[uint16]uint8{}
	top := map[[2]int16]int{}
	topP := map[[2]int16]uint16{}

	for _, v := range l.voxels {
		k := [2]int16{v.x, v.z}
		if y, ok := top[k]; !ok || int(v.y) > y {
			top[k] = int(v.y)
			topP[k] = v.p
		}
	}
	for k, y := range top {
		p := topP[k]
		ci, ok := colorIdx[p]
		if !ok {
			name := ""
			if int(p) < len(l.paletteNames) {
				name = l.paletteNames[p]
			}
			ci = uint8(len(s.Colors))
			s.Colors = append(s.Colors, ColorOf(name))
			colorIdx[p] = ci
		}
		s.Columns = append(s.Columns, Column{X: k[0], Z: k[1], Y: int16(y), C: ci})
	}
	sort.Slice(s.Columns, func(i, j int) bool {
		a, b := s.Columns[i], s.Columns[j]
		if a.Z != b.Z {
			return a.Z < b.Z
		}
		return a.X < b.X
	})
	return s
}

// PNG 渲染等轴测预览，边长约 maxSide 像素。
func (l *Loaded) PNG(maxSide int) ([]byte, error) {
	if maxSide <= 0 {
		maxSide = 512
	}
	sx, sy, sz := l.Size[0], l.Size[1], l.Size[2]
	if sx <= 0 || sz <= 0 {
		return nil, fmt.Errorf("尺寸为零")
	}
	tile := maxSide / (sx + sz)
	if tile < 3 {
		tile = 3
	}
	if tile > 14 {
		tile = 14
	}
	w := tile
	h := tile / 2
	if h < 1 {
		h = 1
	}

	imgW := (sx+sz)*w + 2*w
	imgH := (sx+sz)*h + sy*tile + 2*tile + 8
	if imgW > 4096 {
		imgW = 4096
	}
	if imgH > 4096 {
		imgH = 4096
	}
	img := image.NewRGBA(image.Rect(0, 0, imgW, imgH))

	top := map[[2]int16]int{}
	topP := map[[2]int16]uint16{}
	for _, v := range l.voxels {
		k := [2]int16{v.x, v.z}
		if y, ok := top[k]; !ok || int(v.y) > y {
			top[k] = int(v.y)
			topP[k] = v.p
		}
	}
	keys := make([][2]int16, 0, len(top))
	for k := range top {
		keys = append(keys, k)
	}
	// 画家算法：x+z 小的先画，被后面的挡住
	sort.Slice(keys, func(i, j int) bool {
		return int(keys[i][0])+int(keys[i][1]) < int(keys[j][0])+int(keys[j][1])
	})

	ox := (sz)*w + w
	oy := h*1 + tile

	for _, k := range keys {
		x := int(k[0])
		z := int(k[1])
		y := top[k]
		name := ""
		if int(topP[k]) < len(l.paletteNames) {
			name = l.paletteNames[topP[k]]
		}
		base := parseHex(ColorOf(name))
		cx := float64(ox + (x-z)*w)
		cy := float64(oy + (x+z)*h - y*tile)

		// 侧面厚度：只画一层，够看出立体感
		depth := float64(tile)
		left := []point{{cx - float64(w), cy}, {cx, cy + float64(h)}, {cx, cy + float64(h) + depth}, {cx - float64(w), cy + depth}}
		right := []point{{cx + float64(w), cy}, {cx, cy + float64(h)}, {cx, cy + float64(h) + depth}, {cx + float64(w), cy + depth}}
		face := []point{{cx, cy - float64(h)}, {cx + float64(w), cy}, {cx, cy + float64(h)}, {cx - float64(w), cy}}

		fillPoly(img, left, shade(base, 0.66))
		fillPoly(img, right, shade(base, 0.82))
		fillPoly(img, face, shade(base, 1.0))
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type point struct{ x, y float64 }

func fillPoly(img *image.RGBA, poly []point, c color.RGBA) {
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range poly {
		minY = math.Min(minY, p.y)
		maxY = math.Max(maxY, p.y)
	}
	y0 := int(math.Floor(minY))
	y1 := int(math.Ceil(maxY))
	if y0 < 0 {
		y0 = 0
	}
	if y1 > img.Rect.Dy() {
		y1 = img.Rect.Dy()
	}
	xs := make([]float64, 0, 8)
	for y := y0; y < y1; y++ {
		fy := float64(y) + 0.5
		xs = xs[:0]
		for i := 0; i < len(poly); i++ {
			a := poly[i]
			b := poly[(i+1)%len(poly)]
			if (a.y <= fy && b.y > fy) || (b.y <= fy && a.y > fy) {
				t := (fy - a.y) / (b.y - a.y)
				xs = append(xs, a.x+t*(b.x-a.x))
			}
		}
		if len(xs) < 2 {
			continue
		}
		sort.Float64s(xs)
		xa := int(math.Round(xs[0]))
		xb := int(math.Round(xs[len(xs)-1]))
		if xa < 0 {
			xa = 0
		}
		if xb > img.Rect.Dx() {
			xb = img.Rect.Dx()
		}
		for x := xa; x < xb; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func shade(c color.RGBA, k float64) color.RGBA {
	f := func(v uint8) uint8 {
		n := float64(v) * k
		if n > 255 {
			n = 255
		}
		return uint8(n)
	}
	return color.RGBA{f(c.R), f(c.G), f(c.B), 255}
}

func parseHex(s string) color.RGBA {
	var r, g, b uint8
	if len(s) == 7 && s[0] == '#' {
		fmt.Sscanf(s[1:], "%02x%02x%02x", &r, &g, &b)
	} else {
		r, g, b = 150, 150, 150
	}
	return color.RGBA{r, g, b, 255}
}

// packedGet 从按位打包的长整型数组里取第 index 个值（跨 long 边界）。
func packedGet(data []int64, index, bitsPer int) uint64 {
	if bitsPer <= 0 || len(data) == 0 {
		return 0
	}
	bitIndex := index * bitsPer
	li := bitIndex >> 6
	if li < 0 || li >= len(data) {
		return 0
	}
	off := uint(bitIndex & 63)
	v := uint64(data[li]) >> off
	if off+uint(bitsPer) > 64 && li+1 < len(data) {
		v |= uint64(data[li+1]) << (64 - off)
	}
	mask := uint64(1)<<uint(bitsPer) - 1
	return v & mask
}

func isAir(name string) bool {
	n := strings.ToLower(name)
	return n == "minecraft:air" || n == "minecraft:cave_air" || n == "minecraft:void_air" || n == "air"
}

// prettyName 去掉命名空间并把下划线换成空格。
func prettyName(name string) string {
	n := strings.TrimPrefix(name, "minecraft:")
	return strings.ReplaceAll(n, "_", " ")
}

// ColorOf 给方块名一个观感接近的颜色，用于预览与统计色块。
func ColorOf(name string) string {
	n := strings.ToLower(strings.TrimPrefix(name, "minecraft:"))

	type rule struct {
		keys []string
		hex  string
	}
	rules := []rule{
		{[]string{"water", "bubble"}, "#3f6fd8"},
		{[]string{"lava", "magma"}, "#e2621b"},
		{[]string{"grass_block", "grass_path", "moss"}, "#6aa84f"},
		{[]string{"leaves", "vine", "azalea", "lily", "bamboo", "kelp", "cactus"}, "#4e9a3f"},
		{[]string{"snow", "powder"}, "#eef4f8"},
		{[]string{"ice", "frosted"}, "#9fd3ef"},
		{[]string{"sand", "sandstone", "gravel"}, "#e0d3a3"},
		{[]string{"deepslate"}, "#4a4a50"},
		{[]string{"blackstone", "basalt", "obsidian"}, "#2c2733"},
		{[]string{"netherrack", "nether_wart", "crimson", "warped"}, "#7a3541"},
		{[]string{"end_stone", "purpur", "chorus"}, "#d9d4a8"},
		{[]string{"terracotta", "clay"}, "#a06a4e"},
		{[]string{"brick"}, "#9c5a4a"},
		{[]string{"glass", "beacon", "sea_lantern"}, "#cfe8ee"},
		{[]string{"diamond", "emerald", "prismarine", "sculk"}, "#39c1a5"},
		{[]string{"gold", "honey", "glowstone"}, "#e8c34a"},
		{[]string{"iron", "copper", "anvil", "cauldron"}, "#c9c2b6"},
		{[]string{"redstone", "tnt", "nether_brick"}, "#b03a2e"},
		{[]string{"lapis"}, "#2c4aa8"},
		{[]string{"wool", "concrete", "carpet", "bed", "banner"}, "#b9b3ad"},
		{[]string{"log", "wood", "planks", "fence", "door", "chest", "barrel", "crafting_table", "bookshelf"}, "#9a6b43"},
		{[]string{"dirt", "podzol", "farmland", "mud", "rooted"}, "#7d5a3c"},
		{[]string{"stone", "cobble", "andesite", "diorite", "granite", "tuff", "calcite"}, "#8d8d8d"},
		{[]string{"dripstone", "pointed"}, "#a08b7a"},
		{[]string{"glow", "shroom", "mushroom"}, "#c98a8a"},
	}
	for _, r := range rules {
		for _, k := range r.keys {
			if strings.Contains(n, k) {
				return r.hex
			}
		}
	}
	return "#a0a0a0"
}

// List 扫描一个目录下的投影文件。
func List(dir string) []string {
	var out []string
	ents, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext == ".litematic" || ext == ".schem" || ext == ".nbt" || ext == ".schematic" {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(out)
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
