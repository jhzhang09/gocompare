package table

import (
	"fmt"
	"math/rand"
	"testing"
)

func TestTableProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(2025))

	// Property 1: ColLetter <-> cellReference bijectivity for cols 0..16383.
	for col := 0; col < 16384; col += 17 {
		ref := ColLetter(col) + "1"
		gotCol, gotRow, err := cellReference(ref)
		if err != nil || gotCol != col || gotRow != 1 {
			t.Fatalf("ColLetter(%d)=%q -> (%d,%d,%v)", col, ref, gotCol, gotRow, err)
		}
	}

	// Property 2: Composite keys containing \x1f never collide.
	s1 := Sheet{Name: "s", Rows: [][]string{{"a\x1fb", "c", "1"}, {"a", "b\x1fc", "2"}}}
	s2 := Sheet{Name: "s", Rows: [][]string{{"a\x1fb", "c", "1"}, {"a", "b\x1fc", "9"}}}
	diffs := Compare(s1, s2, Options{Keys: []int{0, 1}})
	for _, d := range diffs {
		if d.Kind == "duplicate" {
			t.Fatalf("composite key collision reported duplicate: %+v", d)
		}
	}
	if len(diffs) != 1 || diffs[0].Kind != "changed" || diffs[0].Left != "2" || diffs[0].Right != "9" {
		t.Fatalf("expected 1 changed cell for row 2, got %+v", diffs)
	}

	// Property 3: Shuffled multi-sheet workbooks match by name with zero false diffs.
	for trial := 0; trial < 40; trial++ {
		n := 2 + rng.Intn(5)
		left := make([]Sheet, n)
		for i := 0; i < n; i++ {
			left[i] = Sheet{
				Name: fmt.Sprintf("Sheet%d", i),
				Rows: [][]string{{"id", "val"}, {fmt.Sprintf("%d", i), fmt.Sprintf("%.2f", rng.Float64()*100)}},
			}
		}
		perm := rng.Perm(n)
		right := make([]Sheet, n)
		for i, p := range perm {
			right[i] = left[p]
		}
		if d := CompareSheets(left, right, Options{}); len(d) != 0 {
			t.Fatalf("trial %d shuffled identical sheets produced diffs: %+v", trial, d)
		}
	}

	// Property 4: within reflexivity including Inf.
	for _, v := range []string{"0", "1.5", "-42.125", "+Inf", "-Inf"} {
		if !within(v, v, 0) {
			t.Fatalf("within(%q, %q, 0) = false", v, v)
		}
	}
}
