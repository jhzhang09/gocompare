package textcompare

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

func TestDiffAlgorithmsProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(101))
	algs := []Algorithm{Myers, Patience, Histogram}

	for trial := 0; trial < 250; trial++ {
		nl := rng.Intn(40)
		nr := rng.Intn(40)
		var lb, rb strings.Builder
		for i := 0; i < nl; i++ {
			fmt.Fprintf(&lb, "L%d\n", rng.Intn(10))
		}
		for i := 0; i < nr; i++ {
			fmt.Fprintf(&rb, "L%d\n", rng.Intn(10))
		}
		left, right := lb.String(), rb.String()
		leftLines, rightLines := splitPlain(left), splitPlain(right)

		for _, alg := range algs {
			res, err := Compare(left, right, Rules{}, alg, nil)
			if err != nil {
				t.Fatalf("trial %d (%s): %v", trial, alg, err)
			}
			// Non-overlapping & monotonic hunks
			for i := 1; i < len(res.Hunks); i++ {
				if res.Hunks[i].LeftStart < res.Hunks[i-1].LeftEnd || res.Hunks[i].RightStart < res.Hunks[i-1].RightEnd {
					t.Fatalf("trial %d (%s) overlapping hunks: %+v", trial, alg, res.Hunks)
				}
			}
			// Exact reconstruction of right
			got := applyHunks(t, leftLines, res.Hunks, rightLines)
			if !sameLines(got, rightLines) {
				t.Fatalf("trial %d (%s) failed reconstruction", trial, alg)
			}
			// Equal <=> len(Hunks) == 0
			if res.Equal != (len(res.Hunks) == 0) {
				t.Fatalf("trial %d (%s) Equal=%v len(Hunks)=%d", trial, alg, res.Equal, len(res.Hunks))
			}
		}
	}
}
