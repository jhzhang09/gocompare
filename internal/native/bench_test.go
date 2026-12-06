package native

import (
	"fmt"
	"testing"

	"gocompare/internal/compare"
)

func BenchmarkVisibleDirectoryRows5000(b *testing.B) {
	rows := make([]compare.Entry, 5000)
	for i := range rows {
		st := compare.Same
		if i%10 == 0 {
			st = compare.Different
		}
		rows[i] = compare.Entry{
			Path:   fmt.Sprintf("dir%02d/sub%02d/file%04d.go", i/250, (i/25)%10, i),
			Status: st,
		}
	}
	a := &workspaceState{
		directoryRows:   rows,
		onlyDifferences: false,
		dirSearch:       "file04",
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		got := a.visibleDirectoryRows()
		if len(got) == 0 {
			b.Fatal("expected matches")
		}
	}
}
