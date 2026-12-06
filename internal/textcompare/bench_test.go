package textcompare

import (
	"fmt"
	"strings"
	"testing"
)

func buildDiffLines(n, every int) ([]string, []string) {
	a := make([]string, n)
	b := make([]string, n)
	for i := 0; i < n; i++ {
		s := fmt.Sprintf("line-%05d-content", i)
		a[i] = s
		if every > 0 && i%every == 0 {
			b[i] = fmt.Sprintf("changed-%05d-content", i)
		} else {
			b[i] = s
		}
	}
	return a, b
}

func BenchmarkMyersHighDiff(b *testing.B) {
	a, c := buildDiffLines(2000, 5)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := DiffLines(a, c, Myers)
		if err != nil || res.Equal {
			b.Fatalf("unexpected: %v %v", err, res.Equal)
		}
	}
}

func BenchmarkPatience5000(b *testing.B) {
	a, c := buildDiffLines(5000, 50)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := DiffLines(a, c, Patience)
		if err != nil || res.Equal {
			b.Fatalf("unexpected: %v %v", err, res.Equal)
		}
	}
}

func BenchmarkHistogram2000(b *testing.B) {
	a := make([]string, 2000)
	c := make([]string, 2000)
	for i := 0; i < 2000; i++ {
		a[i] = strings.Repeat(fmt.Sprintf("tok%d", i%80), 2)
		if i%17 == 0 {
			c[i] = fmt.Sprintf("diff%d", i)
		} else {
			c[i] = a[i]
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := DiffLines(a, c, Histogram)
		if err != nil || res.Equal {
			b.Fatalf("unexpected: %v %v", err, res.Equal)
		}
	}
}
