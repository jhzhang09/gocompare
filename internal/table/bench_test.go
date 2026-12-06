package table

import (
	"fmt"
	"testing"
)

func BenchmarkCompareCSV10kKeyed(b *testing.B) {
	rowsL := make([][]string, 10000)
	rowsR := make([][]string, 10000)
	for i := 0; i < 10000; i++ {
		k := fmt.Sprintf("key-%05d", i)
		v := fmt.Sprintf("alpha-%d", i)
		if i%50 == 0 {
			rowsR[i] = []string{k, v + "-changed", "beta"}
		} else {
			rowsR[i] = []string{k, v, "beta"}
		}
		rowsL[i] = []string{k, v, "beta"}
	}
	left := Sheet{Name: "s", Rows: rowsL}
	right := Sheet{Name: "s", Rows: rowsR}
	opt := Options{Keys: []int{0}, Tolerance: 0.01}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d := Compare(left, right, opt)
		if len(d) != 200 {
			b.Fatalf("expected 200 diffs, got %d", len(d))
		}
	}
}
