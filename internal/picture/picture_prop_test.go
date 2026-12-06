package picture

import (
	"image"
	"image/color"
	"math/rand"
	"testing"
)

func randRGBA(rng *rand.Rand, ox, oy, w, h int) image.Image {
	full := image.NewRGBA(image.Rect(0, 0, ox+w+2, oy+h+2))
	sub := full.SubImage(image.Rect(ox, oy, ox+w, oy+h)).(*image.RGBA)
	for y := oy; y < oy+h; y++ {
		for x := ox; x < ox+w; x++ {
			sub.SetRGBA(x, y, color.RGBA{
				R: uint8(rng.Intn(256)),
				G: uint8(rng.Intn(256)),
				B: uint8(rng.Intn(256)),
				A: uint8(rng.Intn(256)),
			})
		}
	}
	return sub
}

func sameRGBA(a, b *image.RGBA) bool {
	if a.Bounds().Dx() != b.Bounds().Dx() || a.Bounds().Dy() != b.Bounds().Dy() {
		return false
	}
	w, h := a.Bounds().Dx(), a.Bounds().Dy()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if a.RGBAAt(a.Bounds().Min.X+x, a.Bounds().Min.Y+y) != b.RGBAAt(b.Bounds().Min.X+x, b.Bounds().Min.Y+y) {
				return false
			}
		}
	}
	return true
}

func TestPictureProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(123))
	for trial := 0; trial < 80; trial++ {
		aw, ah := 1+rng.Intn(12), 1+rng.Intn(12)
		bw, bh := 1+rng.Intn(12), 1+rng.Intn(12)
		a := randRGBA(rng, rng.Intn(4), rng.Intn(4), aw, ah)
		b := randRGBA(rng, rng.Intn(4), rng.Intn(4), bw, bh)
		if trial%4 == 0 {
			b = a
		}

		// Flip involution & commutativity
		aNorm := toRGBA(a)
		if !sameRGBA(FlipH(FlipH(a)), aNorm) {
			t.Fatalf("trial %d FlipH(FlipH(a)) != a", trial)
		}
		if !sameRGBA(FlipV(FlipV(a)), aNorm) {
			t.Fatalf("trial %d FlipV(FlipV(a)) != a", trial)
		}
		if !sameRGBA(FlipH(FlipV(a)), FlipV(FlipH(a))) {
			t.Fatalf("trial %d FlipH(FlipV(a)) != FlipV(FlipH(a))", trial)
		}

		// Summarize invariants: bounds, monotonicity, symmetry, Within agreement
		t1 := uint8(rng.Intn(128))
		t2 := t1 + uint8(rng.Intn(256-int(t1)))
		s1 := Summarize(a, b, t1)
		s2 := Summarize(a, b, t2)
		sb := Summarize(b, a, t1)

		if s1.Exceeding < 0 || s1.Exceeding > s1.Differing || s1.Differing > s1.Total {
			t.Fatalf("trial %d summary bounds violated: %+v", trial, s1)
		}
		if s2.Exceeding > s1.Exceeding {
			t.Fatalf("trial %d exceeding not monotonic in tol: tol %d -> %d, tol %d -> %d", trial, t1, s1.Exceeding, t2, s2.Exceeding)
		}
		if s1.Differing != sb.Differing || s1.Exceeding != sb.Exceeding || s1.Total != sb.Total || s1.SameSize != sb.SameSize {
			t.Fatalf("trial %d summary not symmetric: %+v vs %+v", trial, s1, sb)
		}
		if Within(a, b, t1) != (s1.SameSize && s1.Exceeding == 0) {
			t.Fatalf("trial %d Within disagrees with Summarize", trial)
		}
		fd := FirstDifference(a, b)
		if fd.Found != s1.Found || fd.SameSize != s1.SameSize {
			t.Fatalf("trial %d FirstDifference disagrees with Summarize: %+v vs %+v", trial, fd, s1)
		}
		if fd.Found && fd.SameSize && fd.X != s1.First.X && fd.Y != s1.First.Y {
			t.Fatalf("trial %d FirstDifference point mismatch: %+v vs %+v", trial, fd, s1.First)
		}

		// Symmetry of Difference and Overlay
		if !sameRGBA(Difference(a, b), Difference(b, a)) {
			t.Fatalf("trial %d Difference not symmetric", trial)
		}
		if !sameRGBA(Overlay(a, b), Overlay(b, a)) {
			t.Fatalf("trial %d Overlay not symmetric", trial)
		}
	}

	// Cross-aspect-ratio empty corner (1,1) in 2x1 vs 1x2 must not be counted.
	a := image.NewRGBA(image.Rect(0, 0, 2, 1))
	b := image.NewRGBA(image.Rect(0, 0, 1, 2))
	s := Summarize(a, b, 0)
	if s.Differing != 2 || s.Exceeding != 2 {
		// (0,0) is equal (both 0,0,0,0), (1,0) is a-only, (0,1) is b-only, (1,1) is neither.
		t.Fatalf("2x1 vs 1x2 zero-filled: got %+v, want Differing=2 Exceeding=2", s)
	}
	tm := ToleranceMap(a, b, 0)
	if tm.RGBAAt(1, 1) != (color.RGBA{}) {
		t.Fatalf("empty corner (1,1) painted in ToleranceMap: %v", tm.RGBAAt(1, 1))
	}
}
