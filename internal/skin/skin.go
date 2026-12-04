// Package skin 负责皮肤 PNG 的读写与校验。
//
// 皮肤永远是 64×64（1.8 之后含手臂的 64×64 布局），像素编辑本身放在前端画布做，
// Go 这层只管两件事：把磁盘上的 PNG 转成能直接塞进 canvas 的 data URL，
// 以及把画布导出的 data URL 校验、重编码后落盘。
package skin

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

// Size 是经典皮肤贴图的边长。
const Size = 64

// ValidSize 判断是不是可编辑的皮肤贴图尺寸。
// 64×32 是旧格式，64×64 是现代格式，128/256 是高清（YSM 等资源包常用）。
func ValidSize(w, h int) bool {
	return (w == 64 && (h == 32 || h == 64)) ||
		(w == 128 && (h == 64 || h == 128)) ||
		(w == 256 && h == 256)
}

// DataURLPrefix 是前端 canvas.toDataURL() 的输出前缀。
const DataURLPrefix = "data:image/png;base64,"

// LoadFile 读一个 PNG，校验尺寸，返回 data URL 与原图尺寸。
func LoadFile(path string) (dataURL string, width, height int, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", 0, 0, err
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", 0, 0, fmt.Errorf("不是合法的 PNG：%w", err)
	}
	b := img.Bounds()
	width, height = b.Dx(), b.Dy()
	if !ValidSize(width, height) {
		return "", width, height, fmt.Errorf("这张图是 %d×%d，皮肤需要 64×32 / 64×64 / 128×64 / 128×128 / 256×256", width, height)
	}
	return DataURLPrefix + base64.StdEncoding.EncodeToString(raw), width, height, nil
}

// SaveFile 把 data URL 解码成 PNG 写到 path，非 64×64 一律拒绝。
func SaveFile(path, dataURL string) error {
	img, err := DecodeDataURL(dataURL)
	if err != nil {
		return err
	}
	b := img.Bounds()
	if !ValidSize(b.Dx(), b.Dy()) {
		return fmt.Errorf("画布是 %d×%d，皮肤尺寸不支持", b.Dx(), b.Dy())
	}

	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// DecodeDataURL 解析 data:image/png;base64,....，也容忍不带前缀的裸 base64。
func DecodeDataURL(s string) (image.Image, error) {
	s = strings.TrimSpace(s)
	if idx := strings.Index(s, ","); strings.HasPrefix(s, "data:") && idx > 0 {
		s = s[idx+1:]
	}
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("图像数据损坏：%w", err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("图像不是 PNG：%w", err)
	}
	return img, nil
}

// EncodeDataURL 把任意图片重新编码成 data URL，供预览用。
func EncodeDataURL(img image.Image) (string, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", err
	}
	return DataURLPrefix + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// EncodePNG 把图片编码成 PNG 字节，供上传到 Mojang 用。
func EncodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Resize 把画布按最近邻缩放到目标尺寸（皮肤是像素画，不能插值模糊）。
func Resize(img image.Image, w, h int) image.Image {
	b := img.Bounds()
	if b.Dx() == w && b.Dy() == h {
		return img
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.SetNRGBA(x, y, color.NRGBAModel.Convert(img.At(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h)).(color.NRGBA))
		}
	}
	return out
}

// LoadPNG 读一张 PNG 文件，返回原始字节与尺寸。
//
// 给共享内存总线用：大块二进制不必再 base64 塞进 IPC 的 JSON 里。
func LoadPNG(path string) (raw []byte, width, height int, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, 0, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("图像不是 PNG：%w", err)
	}
	return b, cfg.Width, cfg.Height, nil
}

// PNGOf 从 data URL 里取出原始 PNG 字节，供共享内存总线输出。
func PNGOf(dataURL string) ([]byte, error) {
	s := strings.TrimSpace(dataURL)
	if idx := strings.Index(s, ","); strings.HasPrefix(s, "data:") && idx > 0 {
		s = s[idx+1:]
	}
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("图像数据损坏：%w", err)
	}
	return raw, nil
}
