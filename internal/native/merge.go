package native

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gocompare/internal/document"
	"gocompare/internal/i18n"
	"gocompare/internal/merge"
)

// openMergeWindow 另开一个只含文本合并的窗口，不切换当前文件比较或目录比较。
func (a *workspaceState) openMergeWindow() {
	if a.busy {
		return
	}
	if strings.TrimSpace(a.paths[0]) == "" || strings.TrimSpace(a.paths[1]) == "" {
		a.err = i18n.T("err.selectBothFiles")
		a.bump()
		return
	}
	child := &workspaceState{
		kind:            kindMerge,
		detached:        true,
		paths:           a.paths,
		mergeBase:       a.mergeBase,
		mergeOutput:     a.mergeOutput,
		backupDir:       a.backupDir,
		settingsPalette: a.settingsPalette,
	}
	if a.win != nil && mygo.App.IsReady() {
		child.attachWindow(a)
	}
	child.load()
	if child.win == nil && child.err != "" {
		a.err = child.err
		a.bump()
		return
	}
	a.mergeWindows = append(a.mergeWindows, child)
	a.err = ""
	a.message = i18n.T("merge.opened")
	a.bump()
}

func (a *workspaceState) attachWindow(parent *workspaceState) {
	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title:     i18n.T("merge.windowTitle"),
		Width:     1200,
		Height:    800,
		MinWidth:  800,
		MinHeight: 520,
		Content:   ui.View(a.mergeWindowView),
	})
	a.win.OnClose(func(e *mygo.CloseEvent) {
		if a.busy {
			e.PreventDefault()
			return
		}
		if a.dirty() {
			e.PreventDefault()
			a.guard(func() { a.win.Destroy() })
		}
	})
	a.win.OnClosed(func() {
		if a.cancel != nil {
			a.cancel()
		}
		if parent != nil {
			for i, w := range parent.mergeWindows {
				if w == a {
					parent.mergeWindows = append(parent.mergeWindows[:i], parent.mergeWindows[i+1:]...)
					break
				}
			}
		}
	})
}

// mergeWindowView 是独立合并窗口的全部内容，不含文件比较工具栏。
func (a *workspaceState) mergeWindowView() {
	a.ensureSignals()
	c := ui.Current()
	a.bindThemeEffect(c)

	ui.Column().Style(styleFill, s.Background(palTokens.appBg)).Children(func() {
		ui.Row().Style(
			s.Height(44), s.Padding(0, 16), s.Gap(8), s.Align(s.Center),
			s.Background(palTokens.headerBg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
		).Children(func() {
			ui.Row().Style(s.Size(24, 24), styleCenter, s.Radius(6), s.Background(palTokens.baseBg)).Children(func() {
				ui.Icon(iconGitMerge).Style(s.Size(13, 13), s.TextColor(palTokens.baseAccent))
			})
			ui.Text(i18n.T("merge.windowTitle")).Label(i18n.T("merge.windowLabel")).Style(s.FontSize(15), s.FontWeight(s.Bold))
			statusPill(i18n.T("merge.ownBuffer"), palTokens.baseAccent, palTokens.baseBg)
		})

		ui.Dynamic(func() {
			_ = a.rev.Get()
			if a.err != "" {
				ui.Row().Style(
					s.Padding(6, 16), s.Gap(8), s.Align(s.Center),
					s.Background(palTokens.dangerBg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.dangerFg.Alpha(0.2)),
				).Children(func() {
					ui.Icon(iconAlert).Style(s.Size(13, 13), s.TextColor(palTokens.dangerFg))
					ui.Text(a.err).Label(i18n.T("a11y.error")).Style(s.Grow(1), s.FontSize(11), s.TextColor(palTokens.dangerFg))
				})
			}
			a.mergeView()
			message := a.message
			if a.busy {
				message = i18n.T("status.processingFiles")
			}
			ui.Row().Style(
				s.Height(26), s.Padding(0, 14), s.Gap(6), s.Align(s.Center),
				s.Background(palTokens.subtleSurface), s.BorderWidth(1, 0, 0, 0), s.BorderColor(palTokens.cardBorder),
			).Children(func() {
				ui.Box().Style(s.Size(5, 5), s.Radius(999), s.Background(palTokens.successFg))
				ui.Text(message).Style(s.Grow(1), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
		})
	})

	ui.AlertDialog(a.confirmSig,
		func() string { _ = a.rev.Get(); return i18n.T("dialog.discardTitle") },
		func() string { _ = a.rev.Get(); return i18n.T("merge.discardDesc") },
		ui.AlertButton{Label: i18n.T("dialog.cancel"), OnClick: func() { a.pending = nil; a.confirm = false; a.sync() }},
		ui.AlertButton{Label: i18n.T("dialog.discard"), Destructive: true, OnClick: func() {
			fn := a.pending
			a.pending = nil
			a.confirm = false
			a.sync()
			if fn != nil {
				fn()
			}
		}},
	)

	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if a.mergeBuffer != nil && a.mergeBuffer.Modified() {
			a.saveMerge()
		}
	})
}

func (a *workspaceState) loadMerge() {
	if a.busy {
		return
	}
	auth := a.takeURLPasswords()
	left, right, base := a.paths[0], a.paths[1], strings.TrimSpace(a.mergeBase)
	if strings.TrimSpace(left) == "" || strings.TrimSpace(right) == "" {
		a.err = i18n.T("err.selectBothFiles")
		a.bump()
		return
	}
	a.job(func(ctx context.Context) {
		lf, err := openMergeInput(ctx, left, auth)
		var rf, bf *document.File
		var result merge.Result
		if err == nil {
			rf, err = openMergeInput(ctx, right, auth)
		}
		if err == nil && base != "" {
			bf, err = openMergeInput(ctx, base, auth)
			if err == nil {
				result, err = merge.MergeThree(bf.Text, lf.Text, rf.Text)
			}
		} else if err == nil {
			result, err = merge.MergeTwo(lf.Text, rf.Text)
		}
		a.publish(func() {
			a.busy = false
			if err != nil {
				if !a.handleRemoteError(err, a.load) {
					a.err = err.Error()
				}
				a.clearMerge()
				return
			}
			a.installMerge(lf, result)
		})
	})
}

func openMergeInput(ctx context.Context, path string, auth remoteAuth) (*document.File, error) {
	f, err := openInput(ctx, path, false, auth)
	if err != nil {
		return nil, err
	}
	if f.ReadOnly() {
		return nil, fmt.Errorf("%s: %w", f.Path, document.ErrReadOnly)
	}
	return f, nil
}

func (a *workspaceState) clearMerge() {
	a.mergeResult = nil
	a.mergeRows = nil
	a.mergeBuffer = nil
	a.mergeEdit = editor.State{}
	a.mergeLeft = nil
	a.mergeSaved = nil
	a.mergeConflict = 0
}

func (a *workspaceState) installMerge(left *document.File, result merge.Result) {
	a.stopComparison()
	a.panes = [2]*pane{}
	a.directoryRows = nil
	a.syncPlan = nil
	a.dirMergeDecisions = nil
	a.kind = kindMerge
	a.mergeLeft = left
	a.mergeResult = &result
	a.mergeRows = result.Alignments()
	a.mergeConflict = 0
	a.mergeBuffer = editor.NewBuffer(result.Text())
	a.mergeEdit = editor.State{Buffer: a.mergeBuffer, Label: i18n.T("merge.output")}
	if result.ConflictCount() == 0 {
		a.message = i18n.T("merge.doneClean")
	} else {
		a.message = i18n.TArgs("merge.doneConflicts", result.ConflictCount())
	}
	a.sync()
}

func (a *workspaceState) takeConflict(choice merge.Choice) {
	if a.busy || a.mergeResult == nil || a.mergeBuffer == nil {
		return
	}
	if a.mergeBuffer.String() != a.mergeResult.Text() {
		a.err = i18n.T("merge.editedManually")
		a.bump()
		return
	}
	next, err := a.mergeResult.Take(a.mergeConflict, choice)
	if err != nil {
		a.err = err.Error()
		a.bump()
		return
	}
	a.installMerge(a.mergeLeft, next)
}

func (a *workspaceState) saveMerge() {
	if a.busy || a.mergeBuffer == nil || a.mergeLeft == nil {
		return
	}
	path := strings.TrimSpace(a.mergeOutput)
	if path == "" {
		a.err = i18n.T("merge.needOutput")
		a.bump()
		return
	}
	file, text, version := a.mergeLeft, a.mergeBuffer.String(), a.mergeBuffer.Version()
	baseline := a.mergeSaved
	if full, err := filepath.Abs(path); err != nil || baseline == nil || full != baseline.Path {
		baseline = nil
	}
	a.job(func(ctx context.Context) {
		var saved *document.File
		var err error
		if baseline != nil {
			saved, err = file.SaveAsOverwrite(ctx, path, text, baseline)
		} else {
			saved, err = file.SaveAs(ctx, path, text)
		}
		a.publish(func() {
			a.busy = false
			if err != nil {
				a.err = err.Error()
				return
			}
			a.mergeOutput = saved.Path
			a.mergeSaved = saved
			if a.mergeBuffer.Version() == version {
				a.mergeBuffer.MarkSaved()
			}
			a.message = i18n.TArgs("merge.saved", saved.Path)
			a.toast(a.message)
		})
	})
}

func (a *workspaceState) mergeInputsRow() {
	sideBadge(2)
	baseDrag := ui.NewSignal(false)
	ui.Row().
		OnFileDragOver(baseDrag.Set).
		OnFileDrop(func(files []string) {
			if len(files) > 0 {
				a.mergeBase = files[0]
				a.sync()
			}
		}).
		Style(
			s.Grow(1), s.Basis(0), s.MinWidth(140), s.Height(34), s.Padding(0, 8), s.Gap(6), s.Radius(7), s.Align(s.Center),
			s.Background(palTokens.cardBg), borderAttr(1, palTokens.cardBorder),
			s.When(baseDrag, s.Background(palTokens.baseBg), borderAttr(1.5, palTokens.baseAccent)),
		).Children(func() {
		ui.TextInput(a.mergeBaseSig).
			Placeholder(i18n.T("merge.basePlaceholder")).
			OnSubmit(func() { a.guard(a.load) }).
			Disabled(a.busy).
			Label(i18n.T("merge.baseLabel")).
			Style(s.Grow(1), s.MinWidth(0), s.Height(26), s.Padding(0, 6), s.Background(s.Transparent), s.BorderWidth(0))
		compactBtn(i18n.T("action.browse"), nil, btnSecondary, a.busy).OnClick(func() {
			if paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: i18n.T("merge.baseLabel")}); err == nil && len(paths) > 0 {
				a.mergeBase = paths[0]
				a.sync()
			}
		})
	})

	outDrag := ui.NewSignal(false)
	ui.Row().
		OnFileDragOver(outDrag.Set).
		OnFileDrop(func(files []string) {
			if len(files) > 0 {
				a.mergeOutput = files[0]
				a.sync()
			}
		}).
		Style(
			s.Grow(1), s.Basis(0), s.MinWidth(140), s.Height(34), s.Padding(0, 8), s.Gap(6), s.Radius(7), s.Align(s.Center),
			s.Background(palTokens.cardBg), borderAttr(1, palTokens.cardBorder),
			s.When(outDrag, s.Background(palTokens.baseBg), borderAttr(1.5, palTokens.baseAccent)),
		).Children(func() {
		ui.TextInput(a.mergeOutputSig).
			Placeholder(i18n.T("merge.outputPlaceholder")).
			Disabled(a.busy).
			Label(i18n.T("merge.outputLabel")).
			Style(s.Grow(1), s.MinWidth(0), s.Height(26), s.Padding(0, 6), s.Background(s.Transparent), s.BorderWidth(0))
		compactBtn(i18n.T("action.browse"), nil, btnSecondary, a.busy).OnClick(func() {
			if p, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.win, Title: i18n.T("merge.outputLabel")}); err == nil && p != "" {
				a.mergeOutput = p
				a.sync()
			}
		})
	})

	toolbarBtn(i18n.T("merge.save"), iconSave, btnPrimary, a.busy || a.mergeBuffer == nil).OnClick(a.saveMerge)
}

func (a *workspaceState) mergeView() {
	if a.detached {
		ui.Row().Style(
			s.Padding(6, 14), s.Gap(8), s.Align(s.Center),
			s.Background(palTokens.cardBg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
		).Children(func() {
			a.mergeInputsRow()
		})
	}
	ui.Dynamic(func() {
		_ = a.rev.Get()
		if a.mergeResult == nil || a.mergeBuffer == nil {
			if a.err == "" {
				a.modeEmptyView(kindMerge)
			}
			return
		}
		count := a.mergeResult.ConflictCount()
		ui.Row().Style(
			s.Width(s.Fill), s.Height(34), s.Padding(0, 14), s.Gap(5), s.Align(s.Center),
			s.Background(palTokens.subtleSurface), s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
		).Children(func() {
			compactBtn(i18n.T("merge.takeLeft"), nil, btnSecondary, a.busy || count == 0).OnClick(func() { a.takeConflict(merge.ChoiceLeft) })
			compactBtn(i18n.T("merge.takeRight"), nil, btnSecondary, a.busy || count == 0).OnClick(func() { a.takeConflict(merge.ChoiceRight) })
			compactBtn(i18n.T("merge.takeBoth"), nil, btnSecondary, a.busy || count == 0).OnClick(func() { a.takeConflict(merge.ChoiceBoth) })
			compactBtn(i18n.T("merge.takeBase"), nil, btnSecondary, a.busy || count == 0 || a.mergeBase == "").OnClick(func() { a.takeConflict(merge.ChoiceBase) })
			ui.Box().Style(styleDividerV)
			compactBtn(i18n.T("merge.prevConflict"), nil, btnSecondary, a.busy || count == 0).OnClick(func() {
				if a.mergeConflict > 0 {
					a.mergeConflict--
					a.bump()
				}
			})
			compactBtn(i18n.T("merge.nextConflict"), nil, btnSecondary, a.busy || count == 0).OnClick(func() {
				if a.mergeConflict+1 < count {
					a.mergeConflict++
					a.bump()
				}
			})
			ui.Box().Style(s.Grow(1))
			label := i18n.T("merge.noConflict")
			fg, bg := palTokens.successFg, palTokens.successBg
			if count > 0 {
				label = i18n.TArgs("merge.conflictPos", a.mergeConflict+1, count)
				fg, bg = palTokens.dangerFg, palTokens.dangerBg
			}
			statusPill(label, fg, bg)
		})
		a.alignmentView()
		ui.Row().Style(
			s.Width(s.Fill), s.Height(24), s.Padding(0, 14), s.Gap(6), s.Align(s.Center),
			s.Background(palTokens.subtleSurface), s.BorderWidth(1, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
		).Children(func() {
			ui.Text(i18n.T("merge.outputHeader")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
		})
		a.mergeEdit.ReadOnly = a.busy
		editor.View(&a.mergeEdit).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(80))
	})
}

func (a *workspaceState) alignmentView() {
	rows := a.mergeRows
	showBase := a.mergeResult != nil && a.mergeResult.HasBase()
	ui.Row().Style(
		s.Height(26), s.Padding(0, 14+scrollbarTrackWidth, 0, 14), s.Gap(8), s.Align(s.Center),
		s.Background(palTokens.cardBg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
	).Children(func() {
		if showBase {
			ui.Row().Style(s.Grow(1), s.Basis(0), s.Gap(5), s.Align(s.Center)).Children(func() {
				sideBadge(2)
				ui.Text(i18n.T("merge.colBase")).Label(i18n.TArgs("merge.colLabel", i18n.T("merge.colBase"))).Style(s.FontWeight(s.Bold), s.FontSize(11))
			})
		}
		ui.Row().Style(s.Grow(1), s.Basis(0), s.Gap(5), s.Align(s.Center)).Children(func() {
			sideBadge(0)
			ui.Text(i18n.T("merge.colLeft")).Label(i18n.TArgs("merge.colLabel", i18n.T("merge.colLeft"))).Style(s.FontWeight(s.Bold), s.FontSize(11))
		})
		ui.Row().Style(s.Grow(1), s.Basis(0), s.Gap(5), s.Align(s.Center)).Children(func() {
			sideBadge(1)
			ui.Text(i18n.T("merge.colRight")).Label(i18n.TArgs("merge.colLabel", i18n.T("merge.colRight"))).Style(s.FontWeight(s.Bold), s.FontSize(11))
		})
	})
	if len(rows) == 0 {
		ui.Text(i18n.T("merge.noRows")).Style(s.Padding(6, 14), s.TextColor(s.Palette.TextMuted))
		return
	}
	type indexedRow struct {
		idx int
		row merge.AlignRow
	}
	indexed := make([]indexedRow, len(rows))
	for i, r := range rows {
		indexed[i] = indexedRow{idx: i, row: r}
	}
	conflictBg := s.LightDark(s.Hex("#fef2f2"), s.Hex("#3d221e"))
	activeConflictBg := s.LightDark(s.Hex("#fee2e2"), s.Hex("#592b25"))

	list := ui.List(indexed, func(it indexedRow) int { return it.idx }, func(it indexedRow, _ ui.ListRow) {
		item := it.row
		line := ui.Row().Style(
			s.Padding(2, 14+scrollbarTrackWidth, 2, 14), s.Gap(8),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder.Alpha(0.3)),
		)
		if item.Conflict {
			if item.ConflictIndex == a.mergeConflict {
				line.Style(s.Background(activeConflictBg))
			} else {
				line.Style(s.Background(conflictBg))
			}
		}
		line.Children(func() {
			if showBase {
				alignCell(i18n.T("merge.colBase"), it.idx, item.Base, item.HasBase)
			}
			alignCell(i18n.T("merge.colLeft"), it.idx, item.Left, item.HasLeft)
			alignCell(i18n.T("merge.colRight"), it.idx, item.Right, item.HasRight)
		})
	})
	list.Style(s.Grow(2), s.Width(s.Fill), s.MinHeight(110))
	a.mergeScrollTo = func(idx int) {
		list.ScrollTo(idx, s.Start)
	}
	ui.OnCleanup(func() {
		a.mergeScrollTo = nil
	})
}

func alignCell(side string, index int, text string, present bool) {
	shown := "·"
	if present {
		shown = text
		if text == "" {
			shown = i18n.T("merge.emptyLine")
		}
	}
	ui.Text(shown).Label(alignCellLabel(side, index, text, present)).Style(
		s.Grow(1), s.Basis(0), s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(12),
	)
}

func alignCellLabel(side string, index int, text string, present bool) string {
	if !present {
		return i18n.TArgs("merge.cellMissing", side, index+1)
	}
	if text == "" {
		return i18n.TArgs("merge.cellBlank", side, index+1)
	}
	return i18n.TArgs("merge.cellText", side, index+1, text)
}
