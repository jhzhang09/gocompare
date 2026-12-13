package native

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gocompare/internal/i18n"
)

func TestDiffNavigationHighlightsHunk(t *testing.T) {
	i18n.SetLanguage(i18n.ZhCN)
	dir := t.TempDir()
	left, right := filepath.Join(dir, "l.txt"), filepath.Join(dir, "r.txt")
	os.WriteFile(left, []byte("a\nb\nc\nd\ne\nf\ng\nh\n"), 0o600)
	// 三处差异：第 2 行修改、第 5 行删除、末尾追加两行。
	os.WriteFile(right, []byte("a\nB\nc\nd\nf\ng\nh\ni\nj\n"), 0o600)
	a := &workspaceState{paths: [2]string{left, right}}
	a.load()
	tt := ui.NewTester(a.view, 1400, 880)
	tt.Frame()
	hunks := a.diff.Hunks()
	if len(hunks) != 3 {
		t.Fatalf("hunks %+v", hunks)
	}
	if !tt.HasText(i18n.TArgs("diff.hunkTotal", 3)) {
		t.Fatal("total count missing before navigating")
	}

	a.diffNext()
	sel, ok := a.diff.SelectedLines()
	if !ok || sel.Side != editor.DiffNew || sel.Start != hunks[0].NewStart || sel.End != hunks[0].NewEnd-1 || a.hunkFocus != 1 {
		t.Fatalf("first hunk focus %+v %v %d", sel, ok, a.hunkFocus)
	}
	tt.Frame()
	if !tt.HasText("1 / 3") || a.message != i18n.TArgs("status.hunkPosition", 1, 3) {
		t.Fatalf("position not shown: %q", a.message)
	}

	// 纯删除的块在新文本中没有行，改为高亮旧文本对应的行。
	a.diffNext()
	sel, ok = a.diff.SelectedLines()
	if !ok || sel.Side != editor.DiffOld || sel.Start != hunks[1].OldStart || a.hunkFocus != 2 {
		t.Fatalf("deletion focus %+v %v", sel, ok)
	}
	a.diffNext()
	a.diffNext() // 越过最后一处回到第一处
	if a.hunkFocus != 1 {
		t.Fatalf("wrap forward: %d", a.hunkFocus)
	}
	a.diffPrev()
	if a.hunkFocus != 3 {
		t.Fatalf("wrap backward: %d", a.hunkFocus)
	}

	// 内容变化后重新计算，旧的定位与高亮清除。
	a.panes[1].buffer.Set("a\nb\nc\nd\ne\nf\ng\nh\nz\n")
	a.refreshComparison()
	tt.Frame()
	if _, ok = a.diff.SelectedLines(); ok || a.hunkFocus != 0 {
		t.Fatal("stale focus kept after recompute")
	}
}

func TestApplyPreservesFocusAndCenterGutterActions(t *testing.T) {
	i18n.SetLanguage(i18n.ZhCN)
	dir := t.TempDir()
	left, right := filepath.Join(dir, "l.txt"), filepath.Join(dir, "r.txt")
	os.WriteFile(left, []byte("same1\nleftA\nsame2\nleftB\nsame3\nleftC\n"), 0o600)
	os.WriteFile(right, []byte("same1\nrightA\nsame2\nrightB\nsame3\nrightC\n"), 0o600)

	a := &workspaceState{paths: [2]string{left, right}}
	a.load()
	tt := ui.NewTester(a.view, 1400, 880)
	tt.Frame()
	tt.SetDark(true)
	tt.SetDark(false)

	bands := a.diff.HunkBands()
	if len(bands) != 3 {
		t.Fatalf("expected 3 hunk bands, got %d", len(bands))
	}
	for i, b := range bands {
		if b.Height <= 0 {
			t.Fatalf("band %d height <= 0: %+v", i, b)
		}
		if i > 0 && b.Top <= bands[i-1].Top {
			t.Fatalf("band %d top %v not after %v", i, b.Top, bands[i-1].Top)
		}
	}

	// 通过中间差异列点击聚焦第 2 处差异（索引 1）。
	a.selectHunk(1)
	tt.Frame()
	if a.hunkFocus != 2 || !tt.HasText("2 / 3") {
		t.Fatalf("expected focus on hunk 2/3, got %d", a.hunkFocus)
	}

	// 点击中间列的“应用到右侧 #2”按钮，应仅应用第 2 处差异，并自动将焦点保持到下一处（原第 3 处，现为 2/2）。
	rightBtn2, ok := tt.Find(i18n.T("action.applyRight") + " #2")
	if !ok {
		t.Fatal("missing center gutter right apply button #2")
	}
	tt.ClickAt(ui.Point{X: rightBtn2.X + rightBtn2.W/2, Y: rightBtn2.Y + rightBtn2.H/2})
	tt.Frame()

	hunks := a.diff.Hunks()
	if len(hunks) != 2 {
		t.Fatalf("expected 2 hunks remaining, got %d", len(hunks))
	}
	if a.hunkFocus != 2 || !tt.HasText("2 / 2") {
		t.Fatalf("focus lost after applying hunk 2: focus=%d", a.hunkFocus)
	}
	sel, hasSel := a.diff.SelectedLines()
	if !hasSel || sel.Start != hunks[1].NewStart {
		t.Fatalf("expected highlight on new hunk[1], got %+v %v", sel, hasSel)
	}

	// 再次直接调用 apply(0)（应用到左侧），应作用于当前聚焦的第 2 处（原第 3 处），而不是跳回第 1 处。
	a.apply(0)
	tt.Frame()
	hunks = a.diff.Hunks()
	if len(hunks) != 1 {
		t.Fatalf("expected 1 hunk remaining, got %d", len(hunks))
	}
	if a.hunkFocus != 1 || !tt.HasText("1 / 1") {
		t.Fatalf("expected focus clamped to remaining hunk 1/1, got %d", a.hunkFocus)
	}
	if gotL := a.panes[0].buffer.String(); gotL != "same1\nleftA\nsame2\nleftB\nsame3\nrightC\n" {
		t.Fatalf("unexpected left buffer: %q", gotL)
	}
	if gotR := a.panes[1].buffer.String(); gotR != "same1\nrightA\nsame2\nleftB\nsame3\nrightC\n" {
		t.Fatalf("unexpected right buffer: %q", gotR)
	}

	// 应用最后一处差异后，两边完全一致，焦点与高亮清除。
	a.apply(1)
	tt.Frame()
	if len(a.diff.Hunks()) != 0 || a.hunkFocus != 0 {
		t.Fatalf("expected 0 hunks and focus=0, got hunks=%d focus=%d", len(a.diff.Hunks()), a.hunkFocus)
	}
	if _, hasSel = a.diff.SelectedLines(); hasSel {
		t.Fatal("expected selection cleared when no hunks remain")
	}
}

func TestRestoreClearsUndoRedoStackAndHighlightsAppliedChanges(t *testing.T) {
	i18n.SetLanguage(i18n.ZhCN)
	dir := t.TempDir()
	left, right := filepath.Join(dir, "l.txt"), filepath.Join(dir, "r.txt")
	const leftInit = "same1\nleftA\nsame2\nleftB\nsame3\nleftC\n"
	const rightInit = "same1\nrightA\nsame2\nrightB\nsame3\nrightC\n"
	os.WriteFile(left, []byte(leftInit), 0o600)
	os.WriteFile(right, []byte(rightInit), 0o600)

	a := &workspaceState{paths: [2]string{left, right}}
	a.load()
	tt := ui.NewTester(a.view, 1400, 880)
	tt.Frame()

	// 初始状态：撤销、重做、恢复按钮均不显示，已应用高亮为空。
	if tt.HasText(i18n.T("action.undo")) || tt.HasText(i18n.T("action.redo")) || tt.HasText(i18n.T("action.restore")) {
		t.Fatal("undo/redo/restore must be hidden before any edits")
	}
	if len(a.history.applied[0]) != 0 || len(a.history.applied[1]) != 0 {
		t.Fatalf("unexpected initial applied ranges: %+v", a.history.applied)
	}

	// 将第 1 处差异应用到右侧，将新的第 1 处差异应用到左侧。
	a.applyHunk(0, 1)
	tt.Frame()
	a.applyHunk(0, 0)
	tt.Frame()

	// 验证左右两侧已应用的修改区间均被标记，且编辑器背景高亮、行号槽标记、分栏头部计数及中间列已应用标记均已生成。
	if len(a.history.applied[0]) != 1 || a.history.applied[0][0] != (editor.DiffLineRange{Side: editor.DiffOld, Start: 3, End: 3}) {
		t.Fatalf("expected left applied range at line 3, got %+v", a.history.applied[0])
	}
	if len(a.history.applied[1]) != 1 || a.history.applied[1][0] != (editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1}) {
		t.Fatalf("expected right applied range at line 1, got %+v", a.history.applied[1])
	}
	if len(a.diff.Backgrounds[0]) != 1 || len(a.diff.GutterMarks[0]) != 1 {
		t.Fatalf("expected left editor background/gutter mark for applied range, got bg=%+v gm=%+v", a.diff.Backgrounds[0], a.diff.GutterMarks[0])
	}
	if len(a.diff.Backgrounds[1]) != 1 || len(a.diff.GutterMarks[1]) != 1 {
		t.Fatalf("expected right editor background/gutter mark for applied range, got bg=%+v gm=%+v", a.diff.Backgrounds[1], a.diff.GutterMarks[1])
	}
	if !tt.HasText(i18n.TArgs("pane.appliedCount", 1)) {
		t.Fatal("expected pane applied count pill to be visible")
	}
	appliedRightBadge, ok := tt.Find(i18n.T("diff.appliedRight"))
	if !ok {
		t.Fatal("missing center gutter appliedRight badge")
	}
	if _, ok := tt.Find(i18n.T("diff.appliedLeft")); !ok {
		t.Fatal("missing center gutter appliedLeft badge")
	}

	// 点击中间列的“已应用到右侧”标记，应选中并高亮该已应用行区间。
	tt.ClickAt(ui.Point{X: appliedRightBadge.X + appliedRightBadge.W/2, Y: appliedRightBadge.Y + appliedRightBadge.H/2})
	tt.Frame()
	if sel, hasSel := a.diff.SelectedLines(); !hasSel || sel != (editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1}) {
		t.Fatalf("clicking center applied badge did not select range: %+v %v", sel, hasSel)
	}

	// 制造复杂的撤销/重做栈状态（撤销一次，此时既有可撤销项又有可重做项）。
	a.undo()
	tt.Frame()
	if !a.canUndo() || !a.canRedo() || !a.canRestore() {
		t.Fatalf("expected undo, redo, and restore available: undo=%v redo=%v restore=%v", a.canUndo(), a.canRedo(), a.canRestore())
	}

	// 单独点击「恢复右侧」：右侧恢复初始文本并清空右侧撤销/重做栈与已应用标记。
	if err := tt.Click(i18n.T("pane.restoreRight")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.panes[1].buffer.String(); got != rightInit {
		t.Fatalf("right buffer not restored: %q", got)
	}
	if a.panes[1].buffer.CanUndo() || a.panes[1].buffer.CanRedo() || a.panes[1].buffer.Modified() {
		t.Fatal("right buffer undo/redo stack not cleared after restoreRight")
	}
	if _, ok := tt.Find(i18n.T("pane.undoRight")); ok {
		t.Fatal("undoRight should be hidden after restoreRight")
	}
	if _, ok := tt.Find(i18n.T("pane.redoRight")); ok {
		t.Fatal("redoRight should be hidden after restoreRight")
	}
	if _, ok := tt.Find(i18n.T("pane.restoreRight")); ok {
		t.Fatal("restoreRight should be hidden after restoreRight")
	}

	// 左侧仍有重做历史（因为刚才 undo 了左侧的修改），点击顶部公共工具栏「恢复」彻底清空所有历史并回到初始状态。
	if !a.canRestore() {
		t.Fatal("expected toolbar restore still available for left side redo history")
	}
	if err := tt.Click(i18n.T("action.restore")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.panes[0].buffer.String() != leftInit || a.panes[1].buffer.String() != rightInit {
		t.Fatalf("buffers not at initial baseline: left=%q right=%q", a.panes[0].buffer.String(), a.panes[1].buffer.String())
	}
	if a.canUndo() || a.canRedo() || a.canRestore() {
		t.Fatalf("all undo/redo/restore state must be cleared: undo=%v redo=%v restore=%v", a.canUndo(), a.canRedo(), a.canRestore())
	}
	if _, ok := tt.Find(i18n.T("action.undo")); ok {
		t.Fatal("undo button must disappear after full restore")
	}
	if _, ok := tt.Find(i18n.T("action.redo")); ok {
		t.Fatal("redo button must disappear after full restore")
	}
	if _, ok := tt.Find(i18n.T("action.restore")); ok {
		t.Fatal("restore button must disappear after full restore")
	}
	if len(a.history.applied[0]) != 0 || len(a.history.applied[1]) != 0 {
		t.Fatalf("applied ranges not cleared after restore: %+v", a.history.applied)
	}
}

func TestDiffMinimapScrollPastEndAndFocus(t *testing.T) {
	i18n.SetLanguage(i18n.ZhCN)
	dir := t.TempDir()
	left, right := filepath.Join(dir, "long_l.txt"), filepath.Join(dir, "long_r.txt")
	var lb, rb strings.Builder
	for i := 0; i < 160; i++ {
		if i == 10 || i == 145 {
			fmt.Fprintf(&lb, "left-only-%03d\n", i)
			fmt.Fprintf(&rb, "right-only-%03d\n", i)
		} else {
			fmt.Fprintf(&lb, "shared-line-%03d\n", i)
			fmt.Fprintf(&rb, "shared-line-%03d\n", i)
		}
	}
	if err := os.WriteFile(left, []byte(lb.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(right, []byte(rb.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	a := &workspaceState{paths: [2]string{left, right}}
	a.load()
	a.diff.SplitPercent = 42
	if !a.diff.ScrollPastEnd {
		t.Fatal("expected ScrollPastEnd enabled on file diff")
	}
	a.ensureScratch()
	if !a.scratchDiff.ScrollPastEnd {
		t.Fatal("expected ScrollPastEnd enabled on scratch diff")
	}

	tt := ui.NewTester(a.view, 1400, 640)
	tt.Frame()
	if a.diff.ViewportHeight() <= 0 {
		t.Fatalf("expected positive ViewportHeight, got %v", a.diff.ViewportHeight())
	}
	if bands := a.diff.HunkBands(); len(bands) != 2 {
		t.Fatalf("expected 2 hunk bands with SplitPercent + CenterWidth, got %d", len(bands))
	}

	// 切换浅色/深色主题绘制概览标尺并验证点击标尺跳转滚动位置。
	tt.SetDark(true)
	tt.Frame()
	tt.SetDark(false)
	tt.Frame()

	mm, ok := tt.Find(i18n.T("diff.minimap"))
	if !ok || mm.W <= 0 || mm.H <= 0 {
		t.Fatalf("diff minimap not rendered: ok=%v bounds=%+v", ok, mm)
	}
	tt.ClickAt(ui.Point{X: mm.X + mm.W/2, Y: mm.Y + mm.H*0.92})
	tt.Frame()
	if a.diff.ScrollY() <= 0 {
		t.Fatalf("expected clicking bottom of minimap to scroll down, got ScrollY=%v", a.diff.ScrollY())
	}

	// 验证 selectHunk 配合 ScrollPastEnd 将末尾差异块定位到视口中并同步焦点侧。
	a.diff.SetScrollY(0)
	tt.Frame()
	a.selectHunk(1)
	tt.Frame()
	if a.diff.ScrollY() <= 0 {
		t.Fatalf("expected selectHunk on trailing hunk to scroll, got ScrollY=%v", a.diff.ScrollY())
	}
	if side := a.diff.ActiveSide(); side != editor.DiffOld && side != editor.DiffNew {
		t.Fatalf("unexpected active side: %v", side)
	}

	// 忽略空行模式下也保持 ScrollPastEnd 与 SplitPercent。
	a.ignoreBlankLines = true
	blank := a.activeDiff()
	if !blank.ScrollPastEnd || blank.SplitPercent != 42 {
		t.Fatalf("expected blankDiff to keep ScrollPastEnd and SplitPercent=42, got %+v %v", blank.ScrollPastEnd, blank.SplitPercent)
	}
}
