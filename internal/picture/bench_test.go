package picture

import (
	"image"
	"image/color"
	"testing"
)

func make1080p(seed uint8) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x++ {
			off := img.PixOffset(x, y)
			img.Pix[off] = uint8(x + int(seed))
			img.Pix[off+1] = uint8(y)
			img.Pix[off+2] = uint8(x ^ y)
			img.Pix[off+3] = 255
		}
	}
	return img
}

func BenchmarkFirstDifference1080pIdentical(b *testing.B) {
	a := make1080p(0)
	c := make1080p(0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d := FirstDifference(a, c)
		if d.Found {
			b.Fatal("unexpected diff")
		}
	}
}

func BenchmarkWithin1080pEarlyMismatch(b *testing.B) {
	a := make1080p(0)
	c := make1080p(0)
	c.SetRGBA(5, 5, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if Within(a, c, 0) {
			b.Fatal("expected mismatch")
		}
	}
}

func BenchmarkFlipV1080p(b *testing.B) {
	a := make1080p(0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = FlipV(a)
	}
}

func BenchmarkSideBySide1080p(b *testing.B) {
	a := make1080p(0)
	c := make1080p(1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = SideBySide(a, c)
	}
}

func BenchmarkOverlay1080p(b *testing.B) {
	a := make1080p(0)
	c := make1080p(1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Overlay(a, c)
	}
}

func BenchmarkDifference1080p(b *testing.B) {
	a := make1080p(0)
	c := make1080p(1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Difference(a, c)
	}
}

func BenchmarkSummarize1080p(b *testing.B) {
	a := make1080p(0)
	c := make1080p(1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Summarize(a, c, 2)
	}
}

func BenchmarkToleranceMap1080p(b *testing.B) {
	a := make1080p(0)
	c := make1080p(1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ToleranceMap(a, c, 2)
	}
}

func BenchmarkReplaceColor1080p(b *testing.B) {
	a := make1080p(0)
	from := color.RGBA{R: 10, G: 20, B: 30, A: 255}
	to := color.RGBA{R: 255, B: 255, A: 255}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ReplaceColor(a, from, to, 5)
	}
}
