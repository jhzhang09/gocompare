package merge

import (
	"math/rand"
	"strings"
	"testing"
)

func TestMergeProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(2026))
	gen := func(n int) string {
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteByte(byte('a' + rng.Intn(4)))
			if i < n-1 || rng.Intn(2) == 0 {
				b.WriteByte('\n')
			}
		}
		return b.String()
	}

	for trial := 0; trial < 500; trial++ {
		base := gen(rng.Intn(8))
		left := gen(rng.Intn(8))
		right := gen(rng.Intn(8))

		// Symmetry of MergeThree(b, l, r) vs MergeThree(b, r, l)
		lr, err := MergeThree(base, left, right)
		if err != nil {
			t.Fatalf("trial %d MergeThree: %v", trial, err)
		}
		rl, err := MergeThree(base, right, left)
		if err != nil {
			t.Fatalf("trial %d MergeThree reversed: %v", trial, err)
		}
		if lr.ConflictCount() != rl.ConflictCount() {
			t.Fatalf("trial %d conflict count asymmetry: %d vs %d", trial, lr.ConflictCount(), rl.ConflictCount())
		}

		// Alignments preserve all original lines invariant under Take(), and Take decrements ConflictCount().
		origAlign := lr.Alignments()
		cur := lr
		origCount := lr.ConflictCount()
		for cur.ConflictCount() > 0 {
			prevCount := cur.ConflictCount()
			choice := []Choice{ChoiceLeft, ChoiceRight, ChoiceBase, ChoiceBoth}[rng.Intn(4)]
			next, err := cur.Take(0, choice)
			if err != nil {
				t.Fatalf("trial %d Take: %v", trial, err)
			}
			if cur.ConflictCount() != prevCount {
				t.Fatalf("trial %d Take mutated receiver", trial)
			}
			if next.ConflictCount() != prevCount-1 {
				t.Fatalf("trial %d ConflictCount = %d, want %d", trial, next.ConflictCount(), prevCount-1)
			}
			afterAlign := next.Alignments()
			if len(afterAlign) != len(origAlign) {
				t.Fatalf("trial %d alignment length changed after Take: %d -> %d", trial, len(origAlign), len(afterAlign))
			}
			for i := range origAlign {
				if origAlign[i].Base != afterAlign[i].Base ||
					origAlign[i].Left != afterAlign[i].Left ||
					origAlign[i].Right != afterAlign[i].Right ||
					origAlign[i].HasBase != afterAlign[i].HasBase ||
					origAlign[i].HasLeft != afterAlign[i].HasLeft ||
					origAlign[i].HasRight != afterAlign[i].HasRight {
					t.Fatalf("trial %d alignment row %d content changed after Take", trial, i)
				}
			}
			cur = next
		}
		if lr.ConflictCount() != origCount {
			t.Fatalf("trial %d original result mutated", trial)
		}

		// MergeTwo reflexivity: MergeTwo(x, x) has 0 conflicts and equals x.
		twoSame, err := MergeTwo(left, left)
		if err != nil || twoSame.ConflictCount() != 0 || twoSame.Text() != left {
			t.Fatalf("trial %d MergeTwo(x, x) failed: %q conflicts=%d err=%v", trial, twoSame.Text(), twoSame.ConflictCount(), err)
		}
	}
}
