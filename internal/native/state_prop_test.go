package native

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNativeStateProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(1337))

	// Property 1: Toggling ignoreBlankLines never mutates/loses editable buffers, keeps dirty() true, and blocks apply.
	{
		dir := t.TempDir()
		lp, rp := filepath.Join(dir, "l.txt"), filepath.Join(dir, "r.txt")
		_ = os.WriteFile(lp, []byte("a\n\nb\n\nc\n"), 0o644)
		_ = os.WriteFile(rp, []byte("a\nx\n\nc\n"), 0o644)

		a := &workspaceState{kind: kindFile, paths: [2]string{lp, rp}}
		a.load()
		edited := "edited\n\nkeep\n"
		a.panes[1].buffer.Set(edited)

		for step := 0; step < 20; step++ {
			wantIgnore := step%2 == 0
			a.setIgnoreBlankLines(wantIgnore)
			if !a.dirty() {
				t.Fatalf("step %d dirty() must stay true while unsaved edits exist", step)
			}
			if a.panes[1].buffer.String() != edited {
				t.Fatalf("step %d underlying buffer mutated: %q", step, a.panes[1].buffer.String())
			}
			if wantIgnore {
				if got := a.activePanes()[1].buffer.String(); got != "edited\nkeep\n" {
					t.Fatalf("step %d active blank-stripped view = %q", step, got)
				}
				a.apply(1)
				if a.panes[0].buffer.String() != "a\n\nb\n\nc\n" {
					t.Fatalf("step %d read-only blank view allowed apply", step)
				}
			}
		}
		a.setIgnoreBlankLines(false)
		if a.panes[1].buffer.String() != edited {
			t.Fatalf("edits lost after toggling off: %q", a.panes[1].buffer.String())
		}
	}

	// Property 2: Rapid random mode switching across all 8 modes never panics when rendering in light/dark themes.
	{
		a := &workspaceState{kind: kindFile}
		a.ensureScratch()
		tt := ui.NewTester(a.view, 1024, 720)
		allKinds := []int{kindScratch, kindFile, kindDirectory, kindMerge, kindTable, kindPicture, kindMedia, kindVersion}
		for step := 0; step < 32; step++ {
			k := allKinds[rng.Intn(len(allKinds))]
			a.selectKind(k)
			tt.SetDark(step%2 == 0)
			tt.Frame()
			if a.kind != k {
				t.Fatalf("step %d kind=%d, want %d", step, a.kind, k)
			}
		}
	}

	// Property 3: Random per-side/global edits + undo/redo/restoreAll always restore exact baseline.
	{
		a := &workspaceState{kind: kindScratch}
		a.ensureScratch()
		a.scratchPanes[0].buffer.Set("line1\nline2\n")
		a.scratchPanes[1].buffer.Set("line1\nother\n")
		a.refreshComparison()
		h := a.activeHistory()
		h.setBaseline(a.scratchPanes, 0, "line1\nline2\n")
		h.setBaseline(a.scratchPanes, 1, "line1\nother\n")

		for step := 0; step < 25; step++ {
			switch rng.Intn(5) {
			case 0:
				a.scratchPanes[0].buffer.Set(fmt.Sprintf("L%d\nline2\n", step))
				a.activeHistory().recordEdit(a.scratchPanes, 0)
			case 1:
				a.scratchPanes[1].buffer.Set(fmt.Sprintf("R%d\nother\n", step))
				a.activeHistory().recordEdit(a.scratchPanes, 1)
			case 2:
				a.undoSide(rng.Intn(2))
			case 3:
				a.redoSide(rng.Intn(2))
			case 4:
				a.undo()
			}
		}
		a.restoreAll()
		if a.scratchPanes[0].buffer.String() != "line1\nline2\n" || a.scratchPanes[1].buffer.String() != "line1\nother\n" {
			t.Fatalf("restoreAll did not restore baseline: %q / %q", a.scratchPanes[0].buffer.String(), a.scratchPanes[1].buffer.String())
		}
	}
}
