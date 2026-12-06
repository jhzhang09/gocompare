package merge

import (
	"fmt"

	"gocompare/internal/textcompare"
)

// maxScalableLines 是单份输入仍接受 Myers 对齐的行数上限。
const maxScalableLines = 100000

type hunk struct {
	a0, a1 int
	b0, b1 int
}

func diffHunks(a, b []string) ([]hunk, error) {
	if len(a) > maxScalableLines || len(b) > maxScalableLines {
		return nil, fmt.Errorf("merge input exceeds %d lines", maxScalableLines)
	}
	result, err := textcompare.DiffLines(a, b, textcompare.Myers)
	if err != nil {
		return nil, err
	}
	out := make([]hunk, len(result.Hunks))
	for i, h := range result.Hunks {
		out[i] = hunk{a0: h.LeftStart, a1: h.LeftEnd, b0: h.RightStart, b1: h.RightEnd}
	}
	return out, nil
}
