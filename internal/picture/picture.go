// Package picture 用像素而不是整文件哈希比较图片。
package picture

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"os"

	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
)

// MaxPixels 是单张图片的像素上限（约 6700 万像素）。解码前按文件头检查，
// 防止声明超大尺寸的小文件在解码时耗尽内存。
const MaxPixels = 64 << 20

// Open 解码 PNG、JPEG 或 GIF，并转换成原点为 (0,0) 的 *image.RGBA，后续逐像素比较不再走接口转换。
// GIF 只返回第一帧，不播放后续帧。其他内容和未知格式返回错误，不按整文件哈希比较。
// JPEG 的 EXIF 方向不做旋转，按存储的像素比较。
func Open(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cfg, format, err := image.DecodeConfig(f)
	if err != nil {
		return nil, err
	}
	switch format {
	case "png", "jpeg", "gif":
	default:
		return nil, fmt.Errorf("%s is not supported", format)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, fmt.Errorf("image %dx%d exceeds %d pixel limit", cfg.Width, cfg.Height, MaxPixels)
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	return toRGBA(img), nil
}

// toRGBA 把任意图片转换成原点为 (0,0) 的预乘 RGBA。
func toRGBA(src image.Image) *image.RGBA {
	b := src.Bounds()
	if rgba, ok := src.(*image.RGBA); ok && b.Min == (image.Point{}) {
		return rgba
	}
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), src, b.Min, draw.Src)
	return out
}

// PixelDiff 是两张图的第一处像素差异。尺寸不同时 Found 为 true，且 X、Y 无意义。
type PixelDiff struct {
	SameSize bool
	Found    bool
	X        int
	Y        int
}

// FirstDifference 按从左到右、从上到下找到第一处通道不同的像素。
func FirstDifference(a, b image.Image) PixelDiff {
	ar, br := toRGBA(a), toRGBA(b)
	w, h := ar.Rect.Dx(), ar.Rect.Dy()
	if w != br.Rect.Dx() || h != br.Rect.Dy() {
		return PixelDiff{Found: true}
	}
	rowBytes := w * 4
	if ar.Stride == rowBytes && br.Stride == rowBytes && bytes.Equal(ar.Pix, br.Pix) {
		return PixelDiff{SameSize: true}
	}
	for y := 0; y < h; y++ {
		arow := ar.Pix[y*ar.Stride : y*ar.Stride+rowBytes]
		brow := br.Pix[y*br.Stride : y*br.Stride+rowBytes]
		if bytes.Equal(arow, brow) {
			continue
		}
		for x := 0; x < w; x++ {
			off := x * 4
			if arow[off] != brow[off] || arow[off+1] != brow[off+1] || arow[off+2] != brow[off+2] || arow[off+3] != brow[off+3] {
				return PixelDiff{SameSize: true, Found: true, X: x, Y: y}
			}
		}
	}
	return PixelDiff{SameSize: true}
}

// SideBySide 把两张图横向拼在一起。
func SideBySide(a, b image.Image) *image.RGBA {
	ar, br := toRGBA(a), toRGBA(b)
	aw, ah := ar.Rect.Dx(), ar.Rect.Dy()
	bw, bh := br.Rect.Dx(), br.Rect.Dy()
	h := max(ah, bh)
	out := image.NewRGBA(image.Rect(0, 0, aw+bw, h))
	aBytes, bBytes := aw*4, bw*4
	for y := 0; y < ah; y++ {
		copy(out.Pix[y*out.Stride:y*out.Stride+aBytes], ar.Pix[y*ar.Stride:y*ar.Stride+aBytes])
	}
	for y := 0; y < bh; y++ {
		copy(out.Pix[y*out.Stride+aBytes:y*out.Stride+aBytes+bBytes], br.Pix[y*br.Stride:y*br.Stride+bBytes])
	}
	return out
}

// Overlay 按像素平均叠加。超出一侧范围的像素保留另一侧。
func Overlay(a, b image.Image) *image.RGBA {
	ar, br := toRGBA(a), toRGBA(b)
	aw, ah := ar.Rect.Dx(), ar.Rect.Dy()
	bw, bh := br.Rect.Dx(), br.Rect.Dy()
	w, h := max(aw, bw), max(ah, bh)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		outRow := out.Pix[y*out.Stride : y*out.Stride+w*4]
		aInY := y < ah
		bInY := y < bh
		if aInY && bInY && aw == bw {
			aRow := ar.Pix[y*ar.Stride : y*ar.Stride+aw*4]
			bRow := br.Pix[y*br.Stride : y*br.Stride+bw*4]
			for off := 0; off < aw*4; off += 4 {
				outRow[off] = uint8((int(aRow[off]) + int(bRow[off])) >> 1)
				outRow[off+1] = uint8((int(aRow[off+1]) + int(bRow[off+1])) >> 1)
				outRow[off+2] = uint8((int(aRow[off+2]) + int(bRow[off+2])) >> 1)
				outRow[off+3] = uint8((int(aRow[off+3]) + int(bRow[off+3])) >> 1)
			}
			continue
		}
		var aRow, bRow []byte
		if aInY {
			aRow = ar.Pix[y*ar.Stride : y*ar.Stride+aw*4]
		}
		if bInY {
			bRow = br.Pix[y*br.Stride : y*br.Stride+bw*4]
		}
		for x := 0; x < w; x++ {
			off := x * 4
			aok := aInY && x < aw
			bok := bInY && x < bw
			switch {
			case aok && bok:
				outRow[off] = uint8((int(aRow[off]) + int(bRow[off])) >> 1)
				outRow[off+1] = uint8((int(aRow[off+1]) + int(bRow[off+1])) >> 1)
				outRow[off+2] = uint8((int(aRow[off+2]) + int(bRow[off+2])) >> 1)
				outRow[off+3] = uint8((int(aRow[off+3]) + int(bRow[off+3])) >> 1)
			case aok:
				copy(outRow[off:off+4], aRow[off:off+4])
			case bok:
				copy(outRow[off:off+4], bRow[off:off+4])
			}
		}
	}
	return out
}

// Difference 输出每个通道的绝对差。
func Difference(a, b image.Image) *image.RGBA {
	ar, br := toRGBA(a), toRGBA(b)
	aw, ah := ar.Rect.Dx(), ar.Rect.Dy()
	bw, bh := br.Rect.Dx(), br.Rect.Dy()
	w, h := max(aw, bw), max(ah, bh)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		outRow := out.Pix[y*out.Stride : y*out.Stride+w*4]
		aInY := y < ah
		bInY := y < bh
		if aInY && bInY && aw == bw {
			aRow := ar.Pix[y*ar.Stride : y*ar.Stride+aw*4]
			bRow := br.Pix[y*br.Stride : y*br.Stride+bw*4]
			for off := 0; off < aw*4; off += 4 {
				outRow[off] = dist(aRow[off], bRow[off])
				outRow[off+1] = dist(aRow[off+1], bRow[off+1])
				outRow[off+2] = dist(aRow[off+2], bRow[off+2])
				outRow[off+3] = 255
			}
			continue
		}
		var aRow, bRow []byte
		if aInY {
			aRow = ar.Pix[y*ar.Stride : y*ar.Stride+aw*4]
		}
		if bInY {
			bRow = br.Pix[y*br.Stride : y*br.Stride+bw*4]
		}
		for x := 0; x < w; x++ {
			off := x * 4
			var ar0, ag0, ab0, br0, bg0, bb0 uint8
			if aInY && x < aw {
				ar0, ag0, ab0 = aRow[off], aRow[off+1], aRow[off+2]
			}
			if bInY && x < bw {
				br0, bg0, bb0 = bRow[off], bRow[off+1], bRow[off+2]
			}
			outRow[off] = dist(ar0, br0)
			outRow[off+1] = dist(ag0, bg0)
			outRow[off+2] = dist(ab0, bb0)
			outRow[off+3] = 255
		}
	}
	return out
}

// Within 判断两张图尺寸相同，且每个像素的通道差都不超过 tol。
func Within(a, b image.Image, tol uint8) bool {
	ar, br := toRGBA(a), toRGBA(b)
	w, h := ar.Rect.Dx(), ar.Rect.Dy()
	if w != br.Rect.Dx() || h != br.Rect.Dy() {
		return false
	}
	rowBytes := w * 4
	if tol == 0 && ar.Stride == rowBytes && br.Stride == rowBytes {
		return bytes.Equal(ar.Pix, br.Pix)
	}
	for y := 0; y < h; y++ {
		aRow := ar.Pix[y*ar.Stride : y*ar.Stride+rowBytes]
		bRow := br.Pix[y*br.Stride : y*br.Stride+rowBytes]
		if tol == 0 {
			if !bytes.Equal(aRow, bRow) {
				return false
			}
			continue
		}
		for off := 0; off < rowBytes; off += 4 {
			if dist(aRow[off], bRow[off]) > tol ||
				dist(aRow[off+1], bRow[off+1]) > tol ||
				dist(aRow[off+2], bRow[off+2]) > tol ||
				dist(aRow[off+3], bRow[off+3]) > tol {
				return false
			}
		}
	}
	return true
}

// Summary 统计两张图的像素差异。尺寸不同时，只在一侧存在的像素同时计入 Differing 和 Exceeding。
type Summary struct {
	SameSize  bool
	Total     int // 两图外接矩形内的像素数
	Differing int // 任一通道不同的像素数
	Exceeding int // 任一通道差超过容差的像素数
	First     image.Point
	Found     bool // 是否存在 Differing 像素；First 为扫描顺序中的第一处
}

// Summarize 一次扫描得到差异像素数、超出容差的像素数和第一处差异。
func Summarize(a, b image.Image, tol uint8) Summary {
	ar, br := toRGBA(a), toRGBA(b)
	aw, ah := ar.Rect.Dx(), ar.Rect.Dy()
	bw, bh := br.Rect.Dx(), br.Rect.Dy()
	w, h := max(aw, bw), max(ah, bh)
	s := Summary{SameSize: aw == bw && ah == bh, Total: w * h}
	for y := 0; y < h; y++ {
		aInY := y < ah
		bInY := y < bh
		if aInY && bInY && aw == bw {
			aRow := ar.Pix[y*ar.Stride : y*ar.Stride+aw*4]
			bRow := br.Pix[y*br.Stride : y*br.Stride+bw*4]
			if bytes.Equal(aRow, bRow) {
				continue
			}
			for x := 0; x < aw; x++ {
				off := x * 4
				ar0, ag0, ab0, aa0 := aRow[off], aRow[off+1], aRow[off+2], aRow[off+3]
				br0, bg0, bb0, ba0 := bRow[off], bRow[off+1], bRow[off+2], bRow[off+3]
				if ar0 == br0 && ag0 == bg0 && ab0 == bb0 && aa0 == ba0 {
					continue
				}
				if !s.Found {
					s.Found, s.First = true, image.Point{X: x, Y: y}
				}
				s.Differing++
				if dist(ar0, br0) > tol || dist(ag0, bg0) > tol || dist(ab0, bb0) > tol || dist(aa0, ba0) > tol {
					s.Exceeding++
				}
			}
			continue
		}
		var aRow, bRow []byte
		if aInY {
			aRow = ar.Pix[y*ar.Stride : y*ar.Stride+aw*4]
		}
		if bInY {
			bRow = br.Pix[y*br.Stride : y*br.Stride+bw*4]
		}
		for x := 0; x < w; x++ {
			aok := aInY && x < aw
			bok := bInY && x < bw
			if !aok && !bok {
				continue
			}
			if aok && bok {
				off := x * 4
				ar0, ag0, ab0, aa0 := aRow[off], aRow[off+1], aRow[off+2], aRow[off+3]
				br0, bg0, bb0, ba0 := bRow[off], bRow[off+1], bRow[off+2], bRow[off+3]
				if ar0 == br0 && ag0 == bg0 && ab0 == bb0 && aa0 == ba0 {
					continue
				}
				if !s.Found {
					s.Found, s.First = true, image.Point{X: x, Y: y}
				}
				s.Differing++
				if dist(ar0, br0) > tol || dist(ag0, bg0) > tol || dist(ab0, bb0) > tol || dist(aa0, ba0) > tol {
					s.Exceeding++
				}
				continue
			}
			if !s.Found {
				s.Found, s.First = true, image.Point{X: x, Y: y}
			}
			s.Differing++
			s.Exceeding++
		}
	}
	return s
}

// ToleranceMap 标出超出容差的像素：超出的画成红色，容差内的画成左图的暗灰度，
// 只在一侧存在的区域也算超出。用来直观看到压缩噪点被过滤后剩下的真实差异。
func ToleranceMap(a, b image.Image, tol uint8) *image.RGBA {
	ar, br := toRGBA(a), toRGBA(b)
	aw, ah := ar.Rect.Dx(), ar.Rect.Dy()
	bw, bh := br.Rect.Dx(), br.Rect.Dy()
	w, h := max(aw, bw), max(ah, bh)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		outRow := out.Pix[y*out.Stride : y*out.Stride+w*4]
		aInY := y < ah
		bInY := y < bh
		if aInY && bInY && aw == bw {
			aRow := ar.Pix[y*ar.Stride : y*ar.Stride+aw*4]
			bRow := br.Pix[y*br.Stride : y*br.Stride+bw*4]
			for off := 0; off < aw*4; off += 4 {
				ar0, ag0, ab0, aa0 := aRow[off], aRow[off+1], aRow[off+2], aRow[off+3]
				br0, bg0, bb0, ba0 := bRow[off], bRow[off+1], bRow[off+2], bRow[off+3]
				if dist(ar0, br0) > tol || dist(ag0, bg0) > tol || dist(ab0, bb0) > tol || dist(aa0, ba0) > tol {
					outRow[off] = 255
					outRow[off+1] = 0
					outRow[off+2] = 0
					outRow[off+3] = 255
					continue
				}
				l := uint8((299*int(ar0) + 587*int(ag0) + 114*int(ab0)) * 2 / 5 / 1000)
				outRow[off] = l
				outRow[off+1] = l
				outRow[off+2] = l
				outRow[off+3] = 255
			}
			continue
		}
		var aRow, bRow []byte
		if aInY {
			aRow = ar.Pix[y*ar.Stride : y*ar.Stride+aw*4]
		}
		if bInY {
			bRow = br.Pix[y*br.Stride : y*br.Stride+bw*4]
		}
		for x := 0; x < w; x++ {
			off := x * 4
			aok := aInY && x < aw
			bok := bInY && x < bw
			if !aok && !bok {
				continue
			}
			if !aok || !bok {
				outRow[off] = 255
				outRow[off+3] = 255
				continue
			}
			ar0, ag0, ab0, aa0 := aRow[off], aRow[off+1], aRow[off+2], aRow[off+3]
			br0, bg0, bb0, ba0 := bRow[off], bRow[off+1], bRow[off+2], bRow[off+3]
			if dist(ar0, br0) > tol || dist(ag0, bg0) > tol || dist(ab0, bb0) > tol || dist(aa0, ba0) > tol {
				outRow[off] = 255
				outRow[off+3] = 255
				continue
			}
			l := uint8((299*int(ar0) + 587*int(ag0) + 114*int(ab0)) * 2 / 5 / 1000)
			outRow[off] = l
			outRow[off+1] = l
			outRow[off+2] = l
			outRow[off+3] = 255
		}
	}
	return out
}

// ReplaceColor 把容差内的颜色替换成另一种颜色。
func ReplaceColor(src image.Image, from, to color.Color, tol uint8) *image.RGBA {
	fr, fg, fb, fa := from.RGBA()
	fr8, fg8, fb8, fa8 := uint8(fr>>8), uint8(fg>>8), uint8(fb>>8), uint8(fa>>8)
	tr, tg, tb, ta := to.RGBA()
	tr8, tg8, tb8, ta8 := uint8(tr>>8), uint8(tg>>8), uint8(tb>>8), uint8(ta>>8)
	sr := toRGBA(src)
	w, h := sr.Rect.Dx(), sr.Rect.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	rowBytes := w * 4
	for y := 0; y < h; y++ {
		sRow := sr.Pix[y*sr.Stride : y*sr.Stride+rowBytes]
		outRow := out.Pix[y*out.Stride : y*out.Stride+rowBytes]
		for off := 0; off < rowBytes; off += 4 {
			r0, g0, b0, a0 := sRow[off], sRow[off+1], sRow[off+2], sRow[off+3]
			if dist(r0, fr8) <= tol && dist(g0, fg8) <= tol && dist(b0, fb8) <= tol && dist(a0, fa8) <= tol {
				outRow[off] = tr8
				outRow[off+1] = tg8
				outRow[off+2] = tb8
				outRow[off+3] = ta8
				continue
			}
			outRow[off] = r0
			outRow[off+1] = g0
			outRow[off+2] = b0
			outRow[off+3] = a0
		}
	}
	return out
}

// FlipH 左右翻转。
func FlipH(src image.Image) *image.RGBA {
	sr := toRGBA(src)
	w, h := sr.Rect.Dx(), sr.Rect.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sRow := sr.Pix[y*sr.Stride : y*sr.Stride+w*4]
		outRow := out.Pix[y*out.Stride : y*out.Stride+w*4]
		for x := 0; x < w; x++ {
			soff := x * 4
			doff := (w - 1 - x) * 4
			outRow[doff] = sRow[soff]
			outRow[doff+1] = sRow[soff+1]
			outRow[doff+2] = sRow[soff+2]
			outRow[doff+3] = sRow[soff+3]
		}
	}
	return out
}

// FlipV 上下翻转。
func FlipV(src image.Image) *image.RGBA {
	sr := toRGBA(src)
	w, h := sr.Rect.Dx(), sr.Rect.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	rowBytes := w * 4
	for y := 0; y < h; y++ {
		copy(out.Pix[(h-1-y)*out.Stride:(h-1-y)*out.Stride+rowBytes], sr.Pix[y*sr.Stride:y*sr.Stride+rowBytes])
	}
	return out
}

func dist(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}
