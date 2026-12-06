package merge

import (
	"fmt"
	"strings"
	"testing"
)

func buildMergeInputs(lines, edits int) (string, string, string) {
	var b, l, r strings.Builder
	for i := 0; i < lines; i++ {
		line := fmt.Sprintf("line-%05d-payload-for-benchmarking\n", i)
		b.WriteString(line)
		if edits > 0 && i%(lines/edits) == 10 {
			l.WriteString(fmt.Sprintf("left-edit-%05d\n", i))
			r.WriteString(line)
		} else if edits > 0 && i%(lines/edits) == 20 {
			l.WriteString(line)
			r.WriteString(fmt.Sprintf("right-edit-%05d\n", i))
		} else {
			l.WriteString(line)
			r.WriteString(line)
		}
	}
	return b.String(), l.String(), r.String()
}

func BenchmarkMergeThree4000SmallDiff(b *testing.B) {
	base, left, right := buildMergeInputs(4000, 10)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := MergeThree(base, left, right)
		if err != nil || res.ConflictCount() != 0 {
			b.Fatalf("unexpected: %v %d", err, res.ConflictCount())
		}
	}
}

func BenchmarkMergeThree2000SmallDiff(b *testing.B) {
	base, left, right := buildMergeInputs(2000, 5)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := MergeThree(base, left, right)
		if err != nil || res.ConflictCount() != 0 {
			b.Fatalf("unexpected: %v %d", err, res.ConflictCount())
		}
	}
}
