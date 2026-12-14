package native

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gocompare/internal/brand"
	"gocompare/internal/document"
	"gocompare/internal/i18n"
	"gocompare/internal/remote"
)

func readInput(ctx context.Context, path string, missing bool) (*document.File, error) {
	f, err := document.ReadDetected(ctx, path)
	if missing && os.IsNotExist(err) {
		return document.EmptyAt(path)
	}
	return f, err
}

func (a *workspaceState) selectKind(kind int) {
	if a.busy || kind == a.kind {
		return
	}
	a.guard(func() {
		a.ensureModeSessions()
		a.stopComparison()
		a.hunkFocus = 0
		a.pendingFocusHunk = 0
		a.compareRequested = false
		currentPaths := a.paths
		hasScratch := a.kind == kindScratch && a.scratchPanes[0] != nil && (a.scratchPanes[0].buffer.Len() > 0 || a.scratchPanes[1].buffer.Len() > 0)
		hadResult := a.panes[0] != nil || a.directoryRows != nil || a.mergeResult != nil || a.pictureResult != nil || a.mediaReady || a.infoReady || a.tableReady || hasScratch

		if hadResult || currentPaths[0] != "" || currentPaths[1] != "" {
			a.saveModeSession(a.kind)
		}

		a.kind = kind
		a.err = ""
		if !a.restoreModeSession(kind) {
			a.panes = [2]*pane{}
			a.directoryRows = nil
			a.syncPlan = nil
			a.dirMergeDecisions = nil
			a.clearMerge()
			a.clearPictures()
			a.clearMedia()
			a.clearVersion()
			a.clearTable()
			a.allowMissing = false
			a.directoryRoots = [2]string{}
			if kind == kindScratch {
				a.paths = [2]string{}
			} else if !hadResult {
				a.paths = currentPaths
			} else {
				a.paths = [2]string{}
			}
			if kind == kindScratch {
				a.ensureScratch()
				a.refreshComparison()
				a.syncDiffOptions()
				a.message = i18n.T("status.scratchReady")
			} else {
				a.message = i18n.T("status.selectSource")
			}
		} else {
			if kind == kindScratch {
				a.paths = [2]string{}
				a.ensureScratch()
				a.refreshComparison()
				a.syncDiffOptions()
			} else if kind == kindFile && a.panes[0] != nil {
				a.refreshComparison()
				a.syncDiffOptions()
			}
		}
		a.sync()
	})
}

func (a *workspaceState) navigateDiff(step int) {
	panes := a.activePanes()
	diff := a.activeDiff()
	if panes[0] == nil || a.compareRunning || a.compareErr != nil || !diff.ComparisonReady() {
		return
	}
	hunks := diff.Hunks()
	n := len(hunks)
	if n == 0 {
		return
	}
	i := -1
	if a.hunkFocus > 0 && a.hunkFocus <= n {
		i = (a.hunkFocus - 1 + step + n) % n
	} else {
		cur, _ := diff.CurrentHunk()
		if cur < 0 {
			if step > 0 {
				i = 0
			} else {
				i = n - 1
			}
		} else {
			i = (cur + step + n) % n
		}
	}
	a.selectHunk(i)
}

func (a *workspaceState) selectHunk(i int) {
	panes := a.activePanes()
	diff := a.activeDiff()
	if panes[0] == nil || a.compareRunning || a.compareErr != nil || !diff.ComparisonReady() {
		return
	}
	hunks := diff.Hunks()
	n := len(hunks)
	if i < 0 || i >= n {
		return
	}
	diff.GoToHunk(i)
	diff.Focus()
	focusHunk(diff, hunks[i])
	a.hunkFocus = i + 1
	a.message = i18n.TArgs("status.hunkPosition", i+1, n)
	diff.Refresh()
	a.sync()
}

// focusHunk 高亮差异块的全部行，让跳转位置一眼可见；光标只是一条细线，编辑器失焦时还不显示。
// 高亮只能落在一侧：优先新文本，纯删除的块在新文本里没有行，改为高亮旧文本。
func focusHunk(diff *editor.DiffState, h editor.DiffHunk) {
	r := editor.DiffLineRange{Side: editor.DiffNew, Start: h.NewStart, End: h.NewEnd - 1}
	if h.NewEnd <= h.NewStart {
		r = editor.DiffLineRange{Side: editor.DiffOld, Start: h.OldStart, End: h.OldEnd - 1}
	}
	diff.SetSelectedLines(r, r.End >= r.Start)
}

// hunkCounter 显示当前位置：跳转后为"第几处 / 共几处"，未跳转时只显示总数，没有差异时不显示。
func (a *workspaceState) hunkCounter() {
	total := len(a.activeDiff().Hunks())
	if total == 0 {
		return
	}
	label := i18n.TArgs("diff.hunkTotal", total)
	if a.hunkFocus > 0 && a.hunkFocus <= total {
		label = fmt.Sprintf("%d / %d", a.hunkFocus, total)
	}
	statusPill(label, palTokens.diffFg, palTokens.diffBg)
}

func (a *workspaceState) diffPrev() { a.navigateDiff(-1) }
func (a *workspaceState) diffNext() { a.navigateDiff(1) }

type modeItem struct {
	kind   int
	msgKey string
	icon   *ui.SVG
}

var modes = []modeItem{
	{kind: kindScratch, msgKey: "mode.scratch", icon: iconTextDiff},
	{kind: kindFile, msgKey: "mode.file", icon: iconFileDiff},
	{kind: kindDirectory, msgKey: "mode.directory", icon: iconFolderDiff},
	{kind: kindMerge, msgKey: "mode.merge", icon: iconGitMerge},
	{kind: kindTable, msgKey: "mode.table", icon: iconTable},
	{kind: kindPicture, msgKey: "mode.picture", icon: iconImageDiff},
	{kind: kindMedia, msgKey: "mode.media", icon: iconMediaTag},
	{kind: kindVersion, msgKey: "mode.version", icon: iconVersionReg},
}

func modeTitle(kind int) string {
	for _, m := range modes {
		if m.kind == kind {
			return i18n.T(m.msgKey)
		}
	}
	return i18n.T("mode.file")
}

func modeIcon(kind int) *ui.SVG {
	for _, m := range modes {
		if m.kind == kind {
			return m.icon
		}
	}
	return iconFileDiff
}

func (a *workspaceState) swapInputs() {
	if a.busy {
		return
	}
	a.guard(func() {
		a.paths[0], a.paths[1] = a.paths[1], a.paths[0]
		a.sync()
		a.load()
	})
}

func (a *workspaceState) swapScratchSides() {
	if a.busy {
		return
	}
	a.ensureScratch()
	leftBuf := a.scratchPanes[0].buffer
	rightBuf := a.scratchPanes[1].buffer
	lt := leftBuf.String()
	rt := rightBuf.String()
	a.scratchHistory.recordDualEdit(a.scratchPanes, func() {
		leftBuf.Set(rt)
		rightBuf.Set(lt)
	})
	a.refreshComparison()
	a.message = i18n.T("status.swappedSides")
	a.sync()
}

func sidebarActionRow(label string, icon *ui.SVG, active, disabled bool, trailing func(), onClick func()) ui.Element {
	btn := ui.Button("").Label(label).Disabled(disabled).Style(
		s.Width(s.Fill), s.Padding(5, 8), s.Gap(7), s.Radius(6),
		s.Align(s.Center), s.Justify(s.Start), s.BorderWidth(0),
		s.Background(s.Transparent),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Disabled(s.Opacity(0.45)),
	).OnClick(onClick)
	if active {
		btn.Style(s.Background(palTokens.baseBg))
	}
	btn.Children(func() {
		if icon != nil {
			ic := ui.Icon(icon).Style(s.Size(13, 13), s.Shrink(0), s.TextColor(palTokens.sidebarMuted))
			if active {
				ic.Style(s.TextColor(palTokens.baseAccent))
			}
		}
		txt := ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.SingleLine(true), s.TextColor(palTokens.sidebarText))
		if active {
			txt.Style(s.FontWeight(s.Bold), s.TextColor(palTokens.baseAccent))
		}
		if trailing != nil {
			trailing()
		}
	})
	return btn
}

func (a *workspaceState) renderSidebarBody() {
	modeID := ui.NewSignal(fmt.Sprintf("%d", a.kind))
	ui.Watch(a.kindSig.Get, func(k, _ int) {
		modeID.Set(fmt.Sprintf("%d", k))
	})
	watchChanges(modeID, func(id string) {
		var k int
		if _, err := fmt.Sscanf(id, "%d", &k); err == nil && k != a.kind {
			a.selectKind(k)
			if a.kind != k {
				modeID.Set(fmt.Sprintf("%d", a.kind))
			}
		}
	})

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(4, 6, 10, 6), s.Gap(4)).Children(func() {
		// 品牌标识区
		ui.Row().Style(s.Padding(4, 6), s.Gap(8), s.Margin(0, 0, 4, 0), s.Align(s.Center)).Children(func() {
			if icon := a.appIcon(); icon != nil {
				ui.Box().Style(
					s.Size(26, 26), styleCenter, s.Radius(6),
					s.Background(palTokens.cardBg),
					s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.08)}),
				).Children(func() {
					ui.Image(icon).Label(i18n.T("a11y.appIcon")).Style(s.Size(20, 20))
				})
			}
			ui.Column().Style(s.Gap(1)).Children(func() {
				ui.Text("GoCompare").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText), s.SingleLine(true))
				ui.Text("Diff Workbench").Style(s.FontSize(9), s.TextColor(palTokens.sidebarMuted), s.SingleLine(true))
			})
		})

		// 比较模式导航（使用 MyGo 1.0 原生 Sidebar 树形键盘导航组件）
		ui.Dynamic(func() {
			_ = a.langSig.Get()
			ui.Sidebar(modeID, func() {
				ui.SidebarSection(i18n.T("nav.modes"), nil, func() {
					for _, m := range modes {
						ui.SidebarItem(fmt.Sprintf("%d", m.kind), m.icon, i18n.T(m.msgKey)).
							Style(s.FontSize(12), s.Padding(5, 8))
					}
				})
			}).Style(s.Width(s.Fill), s.Padding(0))
		})

		ui.Box().Style(s.Grow(1))
		ui.Box().Style(styleDividerH, s.Margin(4, 4))

		// 会话、快捷命令、设置、更新与关于
		ui.Dynamic(func() {
			_ = a.rev.Get()
			modKey := "⌘"
			if runtime.GOOS != "darwin" {
				modKey = "Ctrl+"
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				ui.Text(i18n.T("nav.session")).Style(
					s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarMuted),
					s.Padding(2, 8), s.SingleLine(true),
				)
				sidebarActionRow(i18n.T("nav.openSession"), iconFolderOpen, false, a.busy, nil, func() {
					a.sessionDialog(false)
				})
				sidebarActionRow(i18n.T("nav.saveSession"), iconSave, false, a.busy || !a.canSaveSession(), nil, func() {
					a.sessionDialog(true)
				})
				sidebarActionRow(i18n.T("nav.commandPalette"), iconCommand, false, false, func() {
					ui.Text(modKey+"K").Style(s.FontSize(10), s.TextColor(palTokens.sidebarMuted), s.SingleLine(true))
				}, func() {
					a.cmdPalette.Open.Set(true)
				}).Tooltip(i18n.T("nav.commandPalette") + " (" + modKey + "K)")
				sidebarActionRow(i18n.T("nav.settings"), iconSliders, a.settingsOpen, false, func() {
					ui.Text(modKey+",").Style(s.FontSize(10), s.TextColor(palTokens.sidebarMuted), s.SingleLine(true))
				}, func() {
					a.settingsOpen = true
					a.sync()
				}).Tooltip(i18n.T("nav.settings") + " (" + modKey + ",)")
				sidebarActionRow(i18n.T("nav.checkUpdate"), iconUpdateDownload, a.updateOpen, false, func() {
					if a.hasUnseenUpdateBadge() {
						statusPill(a.updateLatestVer, palTokens.baseAccent, palTokens.baseBg)
					}
				}, func() {
					a.openUpdateDialogAndCheck()
				})
				sidebarActionRow(i18n.T("nav.about"), iconInfo, a.aboutOpen, false, nil, func() {
					a.aboutOpen = true
					a.sync()
				})
			})
		})
	})
}

func (a *workspaceState) renderHeaderContents() {
	// 左侧模式图标与标题（带 MyGo 1.0 ContentTransition 图标切换动效）
	ui.Row().Style(s.Size(24, 24), styleCenter, s.Radius(6), s.Background(palTokens.baseBg), s.Shrink(0)).Children(func() {
		ui.Icon(func() *ui.SVG { return modeIcon(a.kindSig.Get()) }).
			ContentTransition(ui.ContentTransition{}).
			Style(s.Size(13, 13), s.TextColor(palTokens.baseAccent))
	})
	ui.Text(func() string {
		_ = a.langSig.Get()
		return modeTitle(a.kindSig.Get())
	}).Style(s.FontSize(15), s.FontWeight(s.Bold), s.SingleLine(true), s.TextColor(palTokens.sidebarText))

	// 右侧动态状态徽章与快捷操作
	ui.Dynamic(func() {
		_ = a.rev.Get()
		a.renderHeaderBadge()
		ui.Box().Style(s.Grow(1))

		if a.kind == kindFile && a.panes[0] != nil && a.directoryRoots[0] != "" {
			toolbarBtn(i18n.T("action.backToFolder"), iconFolderOpen, btnSecondary, a.busy).
				OnClick(func() {
					a.guard(func() {
						if a.restoreModeSession(kindDirectory) {
							a.kind = kindDirectory
							a.sync()
						} else {
							a.paths = a.directoryRoots
							a.kind = kindDirectory
							a.sync()
							a.load()
						}
					})
				})
		}

		if a.busy || a.compareRunning {
			ui.Spinner().Style(s.Size(14, 14))
			dangerBtn(i18n.T("action.cancelTask"), nil, false).OnClick(func() {
				a.stopComparison()
				a.compareErr = context.Canceled
				if a.cancel != nil {
					a.cancel()
				}
				a.sync()
			})
		}

		if a.hasUnseenUpdateBadge() {
			compactBtn(i18n.TArgs("update.badgeNew", a.updateLatestVer), iconUpdateDownload, btnToolbar, false).
				Tooltip(i18n.T("update.title")).
				OnClick(func() {
					a.updateOpen = true
					a.sync()
				})
		}

		modKey := "⌘"
		if runtime.GOOS != "darwin" {
			modKey = "Ctrl+"
		}
		compactBtn(modKey+"K", iconCommand, btnSecondary, false).
			Tooltip(i18n.T("nav.commandPalette") + " (" + modKey + "K)").
			OnClick(func() { a.cmdPalette.Open.Set(true) })

		// 只有存在比较选项的模式才提供抽屉开关，避免打开一条空抽屉。
		if a.hasOptions() {
			variant := btnSecondary
			if a.optionsOpen {
				variant = btnToolbar
			}
			toolbarBtn(i18n.T("action.options"), iconSliders, variant, false).
				OnClick(func() {
					a.optionsOpen = !a.optionsOpen
					a.sync()
				})
		}
	})
}

func (a *workspaceState) renderWorkspaceMain() {
	// 双侧来源路径胶囊区（使用 ui.Show 保留 TextInput 焦点，不随 rev 重建）
	ui.Show(func() bool { return a.kindSig.Get() != kindScratch }, func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(6, 14), s.Gap(8),
			s.Background(palTokens.subtleSurface),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
		).Children(func() {
			for side := 0; side < 2; side++ {
				side := side
				dragOver := ui.NewSignal(false)
				sideRow := ui.Row().Style(
					s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(34),
					s.Padding(0, 8), s.Gap(6), s.Radius(7), s.Align(s.Center),
					s.Dynamic(func() s.Attr {
						if dragOver.Get() {
							return s.Of(s.Background(palTokens.baseBg), borderAttr(1.5, palTokens.baseAccent))
						}
						return s.Of(s.Background(palTokens.cardBg), borderAttr(1, palTokens.cardBorder))
					}),
				).OnFileDragOver(func(over bool) {
					dragOver.Set(over)
				}).OnFileDrop(func(files []string) {
					dragOver.Set(false)
					a.handleDrop(side, files)
				})
				sideRow.Children(func() {
					sideBadge(side)
					ui.Show(func() bool { return remote.IsURL(a.pathSigs[side].Get()) }, func() {
						statusPill(i18n.T("remote.badge"), palTokens.baseAccent, palTokens.baseBg)
					})
					sideLabelKey := []string{"pane.leftPath", "pane.rightPath"}[side]
					ui.TextInput(a.pathSigs[side]).
						Placeholder(i18n.T("pane.pathPlaceholder")).
						OnSubmit(func() { a.guard(a.load) }).
						Label(func() string { _ = a.langSig.Get(); return i18n.T(sideLabelKey) }).
						Disabled(func() bool { _ = a.rev.Get(); return a.busy }).
						Style(s.Grow(1), s.MinWidth(0), s.Padding(3, 6), s.Background(s.Transparent), s.BorderWidth(0))
					ui.Dynamic(func() {
						_ = a.rev.Get()
						compactBtn(i18n.T("action.browse"), nil, btnSecondary, a.busy).
							OnClick(func() { a.browse(side) })
						// 所有双侧来源模式都支持远程来源：打开连接对话框选择，不必手输地址。
						compactBtn(i18n.T("remote.open"), iconRemote, btnSecondary, a.busy).
							Tooltip(i18n.T("remote.openTooltip")).
							OnClick(func() { a.openRemoteDialog(side) })
					})
				})
			}
		})
	})

	// 文本合并的基准与输出路径和左右来源同属输入，常驻显示，不受比较选项开关影响。
	ui.Show(func() bool { return a.kindSig.Get() == kindMerge }, func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(6, 14), s.Gap(8),
			s.Background(palTokens.subtleSurface),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
		).Children(func() {
			a.mergeInputsRow()
		})
	})

	// 操作命令工具栏（文本比较与各模式完全对齐）
	ui.Dynamic(func() {
		_ = a.rev.Get()
		if a.kind == kindScratch {
			a.scratchToolbar()
		} else {
			a.actionToolbar()
		}
	})

	// 比较选项抽屉：位于操作命令工具栏正下方，只在存在比较选项的模式显示。
	optionsVisible := ui.NewMemo(func() bool {
		_ = a.rev.Get()
		return a.optionsOpen && a.hasOptions()
	})
	ui.Show(optionsVisible.Get, func() {
		a.optionsView()
	})

	// 错误横幅
	ui.Dynamic(func() {
		_ = a.rev.Get()
		if a.err == "" {
			return
		}
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(6, 16), s.Gap(8), s.Align(s.Center),
			s.Background(palTokens.dangerBg),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.dangerFg.Alpha(0.2)),
		).Children(func() {
			ui.Icon(iconAlert).Style(s.Size(14, 14), s.TextColor(palTokens.dangerFg), s.Shrink(0))
			ui.Text(i18n.T("dialog.error")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(palTokens.dangerFg), s.Shrink(0))
			ui.Text(a.err).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.TextColor(palTokens.dangerFg))
			compactBtn(i18n.T("action.closeAlert"), nil, btnSecondary, false).
				OnClick(func() { a.err = ""; a.sync() })
		})
	})

	// 按模式与加载状态派生主视图键，确保正常编辑输入时不重建 DiffView 或模式容器。
	type mainStage struct {
		kind   int
		loaded bool
	}
	stage := ui.NewMemo(func() mainStage {
		_ = a.rev.Get()
		switch a.kind {
		case kindScratch, kindMerge, kindPicture, kindMedia, kindVersion, kindTable:
			return mainStage{kind: a.kind, loaded: true}
		case kindDirectory:
			return mainStage{kind: a.kind, loaded: a.directoryRows != nil}
		default:
			return mainStage{kind: a.kind, loaded: a.panes[0] != nil}
		}
	})

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Dynamic(func() {
			st := stage.Get()
			switch {
			case st.kind == kindScratch:
				a.scratchView()
			case st.kind == kindMerge:
				a.mergeView()
			case st.kind == kindPicture:
				a.pictureView()
			case st.kind == kindMedia:
				a.mediaView()
			case st.kind == kindVersion:
				a.versionView()
			case st.kind == kindTable:
				a.tableView()
			case st.kind == kindDirectory && st.loaded:
				a.directoryView()
			case st.kind == kindFile && st.loaded:
				a.textView()
			default:
				a.modeEmptyView(st.kind)
			}
		})
	})

	// 底部状态栏
	ui.Dynamic(func() {
		_ = a.rev.Get()
		message := a.message
		if a.compareRunning {
			message = i18n.T("status.diffRunning")
		} else if a.compareErr != nil {
			message = i18n.T("status.diffStopped")
		}
		if a.busy {
			message = i18n.T("status.processing")
		}
		dotColor := palTokens.successFg
		if a.busy || a.compareRunning {
			dotColor = palTokens.diffFg
		} else if a.err != "" || a.compareErr != nil {
			dotColor = palTokens.dangerFg
		}
		ui.Row().Style(
			s.Width(s.Fill), s.Height(26), s.Padding(0, 14), s.Gap(6), s.Align(s.Center),
			s.Background(palTokens.subtleSurface),
			s.BorderWidth(1, 0, 0, 0), s.BorderColor(palTokens.cardBorder),
		).Children(func() {
			ui.Box().Style(s.Size(5, 5), s.Radius(999), s.Background(dotColor), s.Shrink(0))
			ui.Text(message).Tooltip(message).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			ui.Text(i18n.T("status.saveShortcut")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
	})
}

func (a *workspaceState) renderOverlaysAndShortcuts() {
	a.settingsModal()
	a.aboutModal()
	a.updateModal()
	a.renderCommandPalette()
	a.remoteDialogView()
	a.remoteDialogs()

	ui.AlertDialog(
		a.confirmSyncSig,
		func() string { _ = a.langSig.Get(); return i18n.T("dialog.syncTitle") },
		func() string { _ = a.langSig.Get(); return i18n.T("dialog.syncDesc") },
		ui.AlertButton{Label: i18n.T("dialog.cancel")},
		ui.AlertButton{
			Label: i18n.T("dialog.execute"),
			OnClick: func() {
				a.confirmSync = false
				a.executeSync()
			},
		},
	)

	ui.AlertDialog(
		a.confirmSig,
		func() string { _ = a.langSig.Get(); return i18n.T("dialog.discardTitle") },
		func() string { _ = a.langSig.Get(); return i18n.T("dialog.discardDesc") },
		ui.AlertButton{
			Label: i18n.T("dialog.cancel"),
			OnClick: func() {
				a.pending = nil
				a.confirm = false
				a.sync()
			},
		},
		ui.AlertButton{
			Label:       i18n.T("dialog.discard"),
			Destructive: true,
			OnClick: func() {
				fn := a.pending
				a.pending = nil
				a.confirm = false
				a.sync()
				if fn != nil {
					fn()
				}
			},
		},
	)

	ui.Shortcut(ui.Cmd, ui.KeyK, func() {
		a.cmdPalette.Open.Set(!a.cmdPalette.Open.Peek())
	})
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() {
		a.settingsOpen = !a.settingsOpen
		a.sync()
	})
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if a.kind == kindMerge && a.mergeBuffer != nil && a.mergeBuffer.Modified() {
			a.saveMerge()
			return
		}
		if a.kind != kindFile || a.panes[0] == nil {
			return
		}
		side := int(a.activeDiff().ActiveSide())
		if a.mode > 0 {
			side = a.mode - 1
		}
		if a.panes[side] != nil && a.panes[side].buffer.Modified() {
			a.save(side)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
		if a.kind == kindFile || a.kind == kindScratch {
			a.undo()
		}
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() {
		if a.kind == kindFile || a.kind == kindScratch {
			a.redo()
		}
	})
}

// view 是供无头 ui.Tester 与测试使用的完整工作区视图。
func (a *workspaceState) view() {
	if !a.ready {
		a.refreshComparison()
	}
	a.ensureSignals()
	c := ui.Current()
	a.bindThemeEffect(c)

	ui.Row().Style(styleFill, s.Background(palTokens.appBg)).Children(func() {
		// 左侧侧边栏
		ui.Column().Style(
			s.Width(172), s.Height(s.Fill), s.Padding(8, 0, 0, 0),
			s.Background(palTokens.sidebarBg),
			s.BorderWidth(0, 1, 0, 0), s.BorderColor(palTokens.sidebarBorder),
		).Children(func() {
			a.renderSidebarBody()
		})

		// 右侧主工作区
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Height(44), s.Padding(0, 16), s.Gap(8), s.Align(s.Center),
				s.Background(palTokens.headerBg),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
			).Children(func() {
				a.renderHeaderContents()
			})
			a.renderWorkspaceMain()
		})
	})

	a.renderOverlaysAndShortcuts()
	a.renderToastViewport()
}

func (a *workspaceState) renderToolbarMeta() {
	switch a.kind {
	case kindDirectory:
		statusPill(i18n.T("meta.dir"), palTokens.sameFg, palTokens.sameBg)
		if strings.TrimSpace(a.dirFilter) != "" {
			statusPill(i18n.TArgs("dir.filterPill", a.dirFilter), palTokens.baseAccent, palTokens.baseBg)
		}
		if a.compareMode {
			statusPill(i18n.T("meta.permission"), palTokens.baseAccent, palTokens.baseBg)
		}
		if a.compareTime {
			statusPill(i18n.T("meta.time"), palTokens.baseAccent, palTokens.baseBg)
		}
	case kindMerge:
		if strings.TrimSpace(a.mergeBase) != "" {
			statusPill(i18n.T("meta.merge3"), palTokens.baseAccent, palTokens.baseBg)
		} else {
			statusPill(i18n.T("meta.merge2"), palTokens.sameFg, palTokens.sameBg)
		}
	case kindPicture:
		statusPill(i18n.T("meta.picture"), palTokens.sameFg, palTokens.sameBg)
	case kindMedia:
		statusPill(i18n.T("meta.media"), palTokens.sameFg, palTokens.sameBg)
	case kindVersion:
		statusPill(i18n.T("meta.version"), palTokens.sameFg, palTokens.sameBg)
	}
}

func (a *workspaceState) renderHeaderBadge() {
	switch {
	case a.kind == kindScratch:
		diff := a.activeDiff()
		if diff.ComparisonReady() {
			n := len(diff.Hunks())
			if n == 0 {
				statusPill(i18n.T("badge.same"), palTokens.successFg, palTokens.successBg)
			} else {
				statusPill(i18n.TArgs("badge.diffCount", n), palTokens.diffFg, palTokens.diffBg)
			}
		}
	case a.kind == kindFile && a.panes[0] != nil && a.activeDiff().ComparisonReady():
		n := len(a.activeDiff().Hunks())
		if n == 0 {
			statusPill(i18n.T("badge.same"), palTokens.successFg, palTokens.successBg)
		} else {
			statusPill(i18n.TArgs("badge.diffCount", n), palTokens.diffFg, palTokens.diffBg)
		}
	case a.kind == kindDirectory && a.directoryRows != nil:
		statusPill(i18n.TArgs("badge.itemCount", len(a.directoryRows)), palTokens.baseAccent, palTokens.baseBg)
	case a.kind == kindMerge && a.mergeResult != nil:
		n := a.mergeResult.ConflictCount()
		if n == 0 {
			statusPill(i18n.T("badge.noConflict"), palTokens.successFg, palTokens.successBg)
		} else {
			statusPill(i18n.TArgs("badge.conflictCount", n), palTokens.dangerFg, palTokens.dangerBg)
		}
	}
}

func (a *workspaceState) canReset() bool {
	if strings.TrimSpace(a.paths[0]) != "" || strings.TrimSpace(a.paths[1]) != "" {
		return true
	}
	if a.err != "" {
		return true
	}
	switch a.kind {
	case kindFile:
		return a.panes[0] != nil || a.panes[1] != nil
	case kindDirectory:
		return a.directoryRows != nil || strings.TrimSpace(a.dirFilter) != ""
	case kindMerge:
		return a.mergeResult != nil || strings.TrimSpace(a.mergeBase) != "" || strings.TrimSpace(a.mergeOutput) != ""
	case kindPicture:
		return a.pictureLeft != nil || a.pictureRight != nil
	case kindMedia:
		return a.mediaReady
	case kindVersion:
		return a.infoReady
	case kindTable:
		return a.tableReady
	case kindScratch:
		return a.scratchPanes[0] != nil && (a.scratchPanes[0].buffer.Len() > 0 || a.scratchPanes[1].buffer.Len() > 0)
	}
	return false
}

func (a *workspaceState) resetCurrentMode() {
	if a.busy {
		return
	}
	a.paths = [2]string{"", ""}
	a.err = ""
	a.message = ""
	a.confirm = false

	switch a.kind {
	case kindFile:
		a.stopComparison()
		a.panes = [2]*pane{nil, nil}
		a.diff = editor.DiffState{}
		a.history = editHistory{}
		a.anchors = nil
		a.anchorLeftSet = false
		a.anchorRightSet = false
	case kindDirectory:
		a.directoryRows = nil
		a.directoryRoots = [2]string{"", ""}
		a.syncPlan = nil
		a.dirMergeDecisions = nil
		a.syncChoice = ""
		a.dirFilter = ""
		a.directoryNote = ""
	case kindMerge:
		a.clearMerge()
		a.mergeBase = ""
		a.mergeOutput = ""
	case kindPicture:
		a.clearPictures()
		a.pictureMode = pictureSide
		a.pictureTol = 2
		a.pictureZoom = pictureZoomFit
	case kindMedia:
		a.clearMedia()
	case kindVersion:
		a.clearVersion()
	case kindTable:
		a.clearTable()
	case kindScratch:
		// 重建面板和差异状态；只清空差异状态会让比较视图失去缓冲区，无法继续输入。
		a.stopComparison()
		a.scratchPanes = [2]*pane{}
		a.ensureScratch()
		a.refreshComparison()
		a.syncDiffOptions()
	}
	if a.modeSessions != nil {
		delete(a.modeSessions, a.kind)
	}
	a.message = i18n.T("status.resetDone")
	a.sync()
}

func (a *workspaceState) modeEmptyView(kind int) {
	icon := modeIcon(kind)
	introPrefixes := map[int]string{
		kindDirectory: "dir",
		kindMerge:     "merge",
		kindPicture:   "picture",
		kindMedia:     "media",
		kindVersion:   "version",
		kindTable:     "table",
	}
	prefix := introPrefixes[kind]
	if prefix == "" {
		prefix = "file"
	}
	tagKey, titleKey, descKey := "intro."+prefix+"Tag", "intro."+prefix+"Title", "intro."+prefix+"Desc"
	f1TKey, f1DKey := "intro."+prefix+"Feat1Title", "intro."+prefix+"Feat1Desc"
	f2TKey, f2DKey := "intro."+prefix+"Feat2Title", "intro."+prefix+"Feat2Desc"
	f3TKey, f3DKey := "intro."+prefix+"Feat3Title", "intro."+prefix+"Feat3Desc"

	dragOver := ui.NewSignal(false)
	emptyCol := ui.Column().Style(
		s.Grow(1), s.Width(s.Fill), styleCenter, s.Padding(24),
		s.Dynamic(func() s.Attr {
			if dragOver.Get() {
				return s.Background(palTokens.baseBg.Alpha(0.25))
			}
			return s.Attr{}
		}),
	).OnFileDragOver(func(over bool) {
		dragOver.Set(over)
	}).OnFileDrop(func(files []string) {
		dragOver.Set(false)
		a.handleDrop(-1, files)
	})

	emptyCol.Children(func() {
		ui.Dynamic(func() {
			_ = a.langSig.Get()
			card := ui.Column().Style(
				s.MaxWidth(620), s.Padding(24, 28), s.Gap(10), s.Radius(12), styleCenter,
				s.Background(palTokens.cardBg),
				s.Dynamic(func() s.Attr {
					if dragOver.Get() {
						return s.Of(borderAttr(2, palTokens.baseAccent), s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 16, Color: palTokens.baseAccent.Alpha(0.2)}))
					}
					return s.Of(borderAttr(1, palTokens.cardBorder), s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.04)}))
				}),
			)
			card.Children(func() {
				ui.Row().Style(
					s.Size(36, 36), styleCenter, s.Radius(10),
					s.Background(palTokens.baseBg), borderAttr(1, palTokens.baseAccent.Alpha(0.2)),
				).Children(func() {
					ui.Icon(icon).Style(s.Size(18, 18), s.TextColor(palTokens.baseAccent))
				})
				statusPill(i18n.T(tagKey), palTokens.baseAccent, palTokens.baseBg)
				ui.Text(i18n.T(titleKey)).Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText))
				ui.Text(i18n.T(descKey)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))

				ui.Row().Style(s.Margin(2, 0, 0, 0), s.Gap(6), styleCenter).Children(func() {
					ui.Icon(iconDrop).Style(s.Size(13, 13), s.TextColor(palTokens.baseAccent))
					ui.Text(i18n.T("pane.dropPrompt")).Style(s.FontSize(11), s.TextColor(palTokens.baseAccent))
				})

				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Margin(8, 0, 0, 0)).Children(func() {
					feats := []struct{ t, d string }{
						{i18n.T(f1TKey), i18n.T(f1DKey)},
						{i18n.T(f2TKey), i18n.T(f2DKey)},
						{i18n.T(f3TKey), i18n.T(f3DKey)},
					}
					for _, f := range feats {
						ui.Column().Style(
							s.Grow(1), s.Basis(0), s.Padding(10, 12), s.Gap(4), styleSubtleCard,
						).Children(func() {
							ui.Text(f.t).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText), s.SingleLine(true))
							ui.Text(f.d).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
						})
					}
				})

				if kind == kindFile {
					ui.Row().Style(s.Margin(6, 0, 0, 0), s.Gap(8), styleCenter).Children(func() {
						ui.Text(i18n.T("intro.fileScratchHint")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						compactBtn(i18n.T("intro.toScratch"), nil, btnToolbar, false).
							OnClick(func() { a.selectKind(kindScratch) })
					})
				}
			})
		})
	})
}

func (a *workspaceState) actionToolbar() {
	ui.Row().Style(styleToolbarRow).Children(func() {
		toolbarBtn(i18n.T("action.compare"), iconCompare, btnPrimary, a.busy).
			OnClick(func() { a.guard(a.load) })

		toolbarBtn(i18n.T("action.swap"), iconSwap, btnSecondary, a.busy).
			OnClick(a.swapInputs)

		toolbarBtn(i18n.T("action.reset"), iconReset, btnSecondary, a.busy || !a.canReset()).
			OnClick(a.resetCurrentMode)

		// 独立合并窗口按左右文本文件逐行合并，只在文件比较和文本合并提供，位置固定在重置之后。
		if a.canOpenMerge() {
			ui.Box().Style(styleDividerV)
			toolbarBtn(i18n.T("action.openMerge"), iconExternal, btnSecondary, a.busy).
				OnClick(a.openMergeWindow)
		}

		if a.kind == kindFile && a.panes[0] != nil {
			ui.Box().Style(styleDividerV)
			ready := a.activeDiff().ComparisonReady() && !a.busy && !a.compareRunning && a.compareErr == nil
			a.renderDiffToolbarControls(ready, ready, ready)
		} else {
			ui.Box().Style(s.Grow(1))
			a.renderToolbarMeta()
		}
	})
}

func (a *workspaceState) renderDiffToolbarControls(showCounter, navReady, applyReady bool) {
	if showCounter {
		a.hunkCounter()
	}
	toolbarBtn(i18n.T("action.prevDiff"), iconChevronUp, btnSecondary, !navReady).OnClick(a.diffPrev)
	toolbarBtn(i18n.T("action.nextDiff"), iconChevronDown, btnSecondary, !navReady).OnClick(a.diffNext)
	toolbarBtn(i18n.T("action.applyLeft"), nil, btnSecondary, !applyReady || a.ignoreBlankLines).OnClick(func() { a.apply(0) })
	toolbarBtn(i18n.T("action.applyRight"), nil, btnSecondary, !applyReady || a.ignoreBlankLines).OnClick(func() { a.apply(1) })
	a.renderToolbarUndoRedo()
	toolbarBtn(i18n.T("action.find"), iconSearch, btnSecondary, false).OnClick(func() { a.activeDiff().Run(editor.Find) })
}

func (a *workspaceState) scratchToolbar() {
	a.ensureScratch()
	leftBuf := a.scratchPanes[0].buffer
	rightBuf := a.scratchPanes[1].buffer
	leftLen := leftBuf.Len()
	rightLen := rightBuf.Len()

	ui.Row().Style(styleToolbarRow, s.Background(palTokens.cardBg)).Children(func() {
		toolbarBtn(i18n.T("action.reset"), iconReset, btnSecondary, a.busy || !a.canReset()).
			OnClick(a.resetCurrentMode)

		toolbarBtn(i18n.T("action.clear"), nil, btnSecondary, leftLen == 0 && rightLen == 0).
			OnClick(func() {
				a.scratchHistory.recordDualEdit(a.scratchPanes, func() {
					leftBuf.Set("")
					rightBuf.Set("")
				})
				a.refreshComparison()
				a.message = i18n.T("status.clearedBoth")
				a.sync()
			})

		toolbarBtn(i18n.T("action.sample"), iconSparkles, btnSecondary, false).
			OnClick(func() {
				const sampleLeft = "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"Hello, GoCompare!\")\n\titems := []string{\"apple\", \"banana\", \"cherry\"}\n\tfor i, item := range items {\n\t\tfmt.Printf(\"%d: %s\\n\", i, item)\n\t}\n}\n"
				const sampleRight = "package main\n\nimport (\n\t\"fmt\"\n\t\"strings\"\n)\n\nfunc main() {\n\tfmt.Println(\"Hello, GoCompare v2!\")\n\titems := []string{\"apple\", \"blueberry\", \"cherry\", \"date\"}\n\tfor i, item := range items {\n\t\tfmt.Printf(\"[%d] %s\\n\", i+1, strings.ToUpper(item))\n\t}\n}\n"
				leftBuf.Reset(sampleLeft)
				rightBuf.Reset(sampleRight)
				a.scratchHistory.setBaseline(a.scratchPanes, 0, sampleLeft)
				a.scratchHistory.setBaseline(a.scratchPanes, 1, sampleRight)
				a.scratchHistory.undo, a.scratchHistory.redo = nil, nil
				a.scratchHistory.applied = [2][]editor.DiffLineRange{}
				a.hunkFocus = 0
				a.pendingFocusHunk = 0
				a.recompute()
				a.syncDiffOptions()
				a.message = i18n.T("status.sampleLoaded")
				a.sync()
			})

		toolbarBtn(i18n.T("action.swap"), iconSwap, btnSecondary, a.busy).
			OnClick(a.swapScratchSides)

		ui.Box().Style(styleDividerV)

		diff := a.activeDiff()
		ready := diff.ComparisonReady() && !a.busy && !a.compareRunning && a.compareErr == nil
		hasHunks := ready && len(diff.Hunks()) > 0
		a.renderDiffToolbarControls(hasHunks, hasHunks, ready)
	})
}

// hasOptions 报告当前模式是否有比较选项；没有选项的模式不显示抽屉和开关。
func (a *workspaceState) hasOptions() bool {
	return a.kind == kindScratch || a.kind == kindFile || a.kind == kindDirectory
}

// canOpenMerge 报告当前模式的左右来源能否送入独立合并窗口：只有文本文件来源可以。
func (a *workspaceState) canOpenMerge() bool {
	return a.kind == kindFile || a.kind == kindMerge
}

func (a *workspaceState) optionsView() {
	ui.Column().Style(
		s.Width(s.Fill), s.Padding(6, 14), s.Gap(6),
		s.Background(palTokens.subtleSurface),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
	).Children(func() {
		ui.Dynamic(func() {
			k := a.kindSig.Get()
			_ = a.langSig.Get()
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
				if k == kindDirectory {
					ui.TextInput(a.dirFilterSig).
						Placeholder(i18n.T("option.dirFilterPlaceholder")).
						Label(i18n.T("option.dirFilter")).
						Disabled(func() bool { _ = a.rev.Get(); return a.busy }).
						Style(s.Grow(1), s.MinWidth(160), s.Padding(4, 8))
					ui.Checkbox(a.compareModeSig, i18n.T("option.compareMode")).Disabled(func() bool { _ = a.rev.Get(); return a.busy })
					ui.Checkbox(a.compareTimeSig, i18n.T("option.compareTime")).Disabled(func() bool { _ = a.rev.Get(); return a.busy })
					ui.Checkbox(a.followLinksSig, i18n.T("option.followLinks")).Disabled(func() bool { _ = a.rev.Get(); return a.busy })
				}
				if k == kindFile || k == kindScratch {
					if k == kindFile {
						ui.Segmented(
							a.modeSig,
							i18n.T("option.modeCompare"),
							i18n.T("option.modeEditLeft"),
							i18n.T("option.modeEditRight"),
						)
					}
					ui.Checkbox(a.ignoreSpaceSig, i18n.T("option.ignoreSpace"))
					ui.Checkbox(a.ignoreBlankSig, i18n.T("option.ignoreBlankLines"))
					ui.Checkbox(a.wrapSig, i18n.T("option.wrap"))
					ui.Checkbox(a.inlineDiffSig, i18n.T("option.inlineDiff"))
					ui.Checkbox(a.connectorsSig, i18n.T("option.connectors"))
					ui.Dynamic(func() {
						_ = a.rev.Get()
						compactBtn(i18n.T("action.recompute"), iconSync, btnSecondary, a.kind == kindFile && a.panes[0] == nil).
							OnClick(a.recompute)
					})
				}
			})
		})

		ui.Dynamic(func() {
			_ = a.rev.Get()
			if a.kind == kindFile && a.panes[0] != nil {
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(iconAnchor).Style(s.Size(12, 12), s.TextColor(palTokens.baseAccent))
					ui.Text(i18n.T("option.anchors")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
					compactBtn(i18n.T("option.markLeft"), nil, btnSecondary, false).
						OnClick(func() { a.markAnchorSide(editor.DiffOld) })
					compactBtn(i18n.T("option.markRight"), nil, btnSecondary, false).
						OnClick(func() { a.markAnchorSide(editor.DiffNew) })
					compactBtn(i18n.T("option.alignHere"), nil, btnSecondary, false).
						OnClick(a.commitAnchor)
					compactBtn(i18n.T("option.clearAnchors"), nil, btnSecondary, false).
						OnClick(a.releaseAnchors)
					if len(a.anchors) > 0 {
						statusPill(i18n.TArgs("option.anchorCount", len(a.anchors)), palTokens.baseAccent, palTokens.baseBg)
					}
				})
			}
		})
	})
}

func (a *workspaceState) openExternalURL(url string) {
	if !mygo.App.IsReady() {
		return
	}
	if err := mygo.Shell.OpenExternal(url); err != nil {
		a.err = err.Error()
		if a.updateOpen {
			a.updateActionErr = err.Error()
		}
		a.sync()
	}
}

func (a *workspaceState) settingsModal() {
	modKey := "⌘"
	shiftKey := "⇧⌘"
	if runtime.GOOS != "darwin" {
		modKey = "Ctrl+"
		shiftKey = "Ctrl+Shift+"
	}
	winSize := ui.Current().Size()
	ui.Dialog(a.settingsOpenSig, func(panel ui.Element) {
		panel.Label(func() string { _ = a.langSig.Get(); return i18n.T("settings.title") }).
			OverlayShortcut(ui.Cmd, ui.KeyComma, func() {
				a.settingsOpen = false
				a.sync()
			}).
			Style(s.Width(596), s.MaxWidth(596), s.Padding(18, 20), s.Gap(12), s.Radius(12))

		// 顶部标题栏固定在滚动区上方，避免随内容滚出视口或被滚动条遮挡。
		ui.Dynamic(func() {
			_ = a.langSig.Get()
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(iconSliders).Style(s.Size(16, 16), s.TextColor(palTokens.baseAccent))
					ui.Text(i18n.T("settings.title")).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText))
					statusPill(modKey+",", palTokens.sameFg, palTokens.sameBg)
				})
				ui.Box().Style(s.Grow(1))
				iconCloseBtn(i18n.T("settings.close"), func() {
					a.settingsOpen = false
					a.sync()
				})
			})
		})

		ui.Box().Style(styleDividerH)

		ui.ScrollView().Style(
			s.Width(s.Fill),
			s.MaxHeight(func() float32 {
				return clampScrollHeight(winSize.Get().Height-230, 220, 620)
			}),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(2, scrollbarGutter, 2, 0), s.Gap(12)).Children(func() {
				ui.Dynamic(func() {
					_ = a.langSig.Get()
					// 语言设置
					ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
						ui.Text(i18n.T("settings.language")).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText))
						ui.Text(i18n.T("settings.languageHint")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						ui.Segmented(
							a.langSig,
							i18n.T("settings.langZhCN"),
							i18n.T("settings.langZhTW"),
							i18n.T("settings.langEn"),
						)
					})

					// 日间/夜间/系统外观
					ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
						ui.Text(i18n.T("settings.appearance")).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText))
						ui.Text(i18n.T("settings.themeHint")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						ui.Segmented(
							a.themeSig,
							i18n.T("settings.themeLight"),
							i18n.T("settings.themeDark"),
							i18n.T("settings.themeSystem"),
						)
					})
				})

				// 主题配色方案
				ui.Dynamic(func() {
					_ = a.rev.Get()
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Icon(iconPalette).Style(s.Size(13, 13), s.TextColor(palTokens.baseAccent))
							ui.Text(i18n.T("settings.palette")).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText))
						})
						ui.Text(i18n.T("settings.paletteHint")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						paletteNames := []string{
							i18n.T("settings.paletteClassic"),
							i18n.T("settings.paletteEmerald"),
							i18n.T("settings.paletteViolet"),
							i18n.T("settings.paletteGraphite"),
							i18n.T("settings.paletteAmber"),
						}
						ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
							for idx, pName := range paletteNames {
								idx, pName := idx, pName
								selected := a.settingsPalette == idx
								dotColor := palettePreviewColor(idx)
								bg := palTokens.subtleSurface
								borderCol := palTokens.cardBorder
								borderW := float32(1)
								if selected {
									bg = palTokens.baseBg
									borderCol = palTokens.baseAccent
									borderW = 1.5
								}
								btn := ui.Button("").Label(pName).Style(
									s.Grow(1), s.Shrink(0), s.Padding(6, 8), s.Gap(5), s.Radius(7),
									styleCenter, s.Background(bg), borderAttr(borderW, borderCol),
								).OnClick(func() {
									a.applyPalette(idx)
								})
								btn.Children(func() {
									ui.Box().Style(s.Size(10, 10), s.Radius(999), s.Background(dotColor), s.Shrink(0))
									txt := ui.Text(pName).Style(s.FontSize(11), s.Shrink(0))
									if selected {
										txt.Style(s.FontWeight(s.Bold), s.TextColor(palTokens.baseAccent))
									} else {
										txt.Style(s.TextColor(palTokens.sidebarText))
									}
								})
							}
						})
					})
				})

				ui.Box().Style(styleDividerH)

				// 快捷键一览
				ui.Dynamic(func() {
					_ = a.langSig.Get()
					ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Icon(iconKeyboard).Style(s.Size(13, 13), s.TextColor(palTokens.baseAccent))
							ui.Text(i18n.T("settings.shortcuts")).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText))
						})
						shortcuts := [][2]string{
							{i18n.T("settings.shortcutCommandPalette"), modKey + "K"},
							{i18n.T("settings.shortcutPreferences"), modKey + ","},
							{i18n.T("settings.shortcutSave"), modKey + "S"},
							{i18n.T("settings.shortcutUndoRedo"), modKey + "Z / " + shiftKey + "Z"},
							{i18n.T("settings.shortcutFind"), modKey + "F"},
						}
						ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
							for _, sc := range shortcuts {
								sc := sc
								ui.Row().Style(
									s.Grow(1), s.Basis(0), s.MinWidth(180), s.Padding(4, 8),
									s.Align(s.Center), styleSubtleCard,
								).Children(func() {
									ui.Text(sc[0]).Style(s.Grow(1), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
									statusPill(sc[1], palTokens.sidebarText, palTokens.cardBg)
								})
							}
						})
					})
				})

				ui.Box().Style(styleDividerH)

				// 软件更新（原生 Switch 开关 + 程序内更新对话框入口）
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Dynamic(func() {
						_ = a.rev.Get()
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Text(i18n.T("settings.updateSection")).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText))
							ui.Text(i18n.TArgs("settings.currentVersion", brand.AppVersion())).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
							ui.Box().Style(s.Grow(1))
							if a.updateLatestVer != "" {
								compactBtn(i18n.T("update.viewUpdate"), iconUpdateDownload, btnToolbar, false).
									OnClick(func() {
										a.settingsOpen = false
										a.updateOpen = true
										a.sync()
									})
							}
							busyCheck := a.updateChecking || a.updatePhase == updateDownloading || a.updatePhase == updateVerifying
							compactBtn(i18n.T("settings.checkUpdate"), iconSync, btnSecondary, busyCheck).
								OnClick(func() {
									if a.updatePhase == updateReadyRelaunch || a.updatePhase == updateReadyInstaller {
										a.settingsOpen = false
										a.openUpdateDialogAndCheck()
										return
									}
									a.checkForUpdates("")
								})
						})
					})

					ui.Dynamic(func() {
						_ = a.langSig.Get()
						ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(8), styleSubtleCard).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
									ui.Text(i18n.T("settings.autoCheckUpdates")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText))
									ui.Text(i18n.T("settings.autoCheckUpdateHint")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
								})
								ui.Switch(a.autoCheckUpdateSig, "")
							})
							ui.Box().Style(styleDividerH)
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
									ui.Text(i18n.T("settings.includePrereleases")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText))
									ui.Text(i18n.T("settings.includePrereleasesHint")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
								})
								ui.Switch(a.prereleaseUpdateSig, "")
							})
						})
					})

					ui.Dynamic(func() {
						_ = a.rev.Get()
						if a.lastUpdateCheck != "" {
							displayTime := a.lastUpdateCheck
							if ts, err := time.Parse(time.RFC3339, a.lastUpdateCheck); err == nil {
								displayTime = ts.Local().Format("2006-01-02 15:04")
							}
							ui.Text(i18n.TArgs("update.lastChecked", displayTime)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
						}
						if a.updateStatus != "" {
							ui.Text(a.updateStatus).Style(s.FontSize(11), s.TextColor(palTokens.baseAccent))
						}
						if a.updateURL != "" {
							ui.Text(i18n.TArgs("settings.downloadURL", a.updateURL)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted)).Selectable()
						}

						// 作者与 GitHub 卡片
						ui.Row().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(8), s.Align(s.Center), styleSubtleCard).Children(func() {
							ui.Icon(iconUser).Style(s.Size(14, 14), s.TextColor(palTokens.baseAccent), s.Shrink(0))
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
									ui.Text(i18n.T("about.author")+": "+brand.Author).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText))
									statusPill(brand.License, palTokens.sameFg, palTokens.sameBg)
								})
								ui.Text(brand.RepoURL).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Selectable()
							})
							compactBtn("GitHub", iconExternal, btnSecondary, false).
								Tooltip(brand.RepoURL).
								OnClick(func() { a.openExternalURL(brand.RepoURL) })
							compactBtn(i18n.T("nav.about"), iconInfo, btnSecondary, false).
								OnClick(func() {
									a.settingsOpen = false
									a.aboutOpen = true
									a.sync()
								})
						})
					})
				})
			})
		})

		ui.Box().Style(styleDividerH)

		// 底部操作栏固定在滚动区下方，随时可见且不受滚动条影响。
		ui.Dynamic(func() {
			_ = a.langSig.Get()
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
				toolbarBtn(i18n.T("settings.close"), nil, btnPrimary, false).OnClick(func() {
					a.settingsOpen = false
					a.sync()
				})
			})
		})
	})
}

func (a *workspaceState) aboutModal() {
	ui.Dialog(a.aboutOpenSig, func(panel ui.Element) {
		panel.Label(func() string { _ = a.langSig.Get(); return i18n.T("about.title") }).
			Style(s.Width(430), s.MaxWidth(430), s.Padding(18, 20), s.Gap(12), s.Radius(12))

		ui.Dynamic(func() {
			_ = a.rev.Get()
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(iconInfo).Style(s.Size(16, 16), s.TextColor(palTokens.baseAccent))
					ui.Text(i18n.T("about.title")).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText))
				})
				ui.Box().Style(s.Grow(1))
				iconCloseBtn(i18n.T("settings.close"), func() {
					a.aboutOpen = false
					a.sync()
				})
			})

			ui.Box().Style(styleDividerH)

			// 顶部品牌标识
			ui.Row().Style(s.Width(s.Fill), s.Padding(6, 4), s.Gap(12), s.Align(s.Center)).Children(func() {
				if icon := a.appIcon(); icon != nil {
					ui.Box().Style(s.Size(48, 48), styleCenter, s.Radius(12), styleSubtleCard).Children(func() {
						ui.Image(icon).Label(i18n.T("a11y.appIcon")).Style(s.Size(36, 36))
					})
				}
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text("GoCompare").Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText))
						statusPill("v"+brand.AppVersion(), palTokens.baseAccent, palTokens.baseBg)
					})
					ui.Text(i18n.T("about.desc")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
			})

			// 作者与开源信息列表
			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), styleSubtleCard).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text(i18n.T("about.author")).Style(s.Width(90), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					ui.Text(brand.Author).Style(s.Grow(1), s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText)).Selectable()
				})
				ui.Box().Style(styleDividerH)
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(i18n.T("about.github")).Style(s.Width(90), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					ui.Text(brand.RepoURL).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.TextColor(palTokens.baseAccent), s.SingleLine(true)).Selectable()
					compactBtn(i18n.T("about.openGithub"), iconExternal, btnSecondary, false).
						OnClick(func() { a.openExternalURL(brand.RepoURL) })
				})
				ui.Box().Style(styleDividerH)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text(i18n.T("about.license")).Style(s.Width(90), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					ui.Text(brand.License).Style(s.Grow(1), s.FontSize(11), s.TextColor(palTokens.sidebarText))
				})
				if fw := a.frameworkVersion(); fw != "" {
					ui.Box().Style(styleDividerH)
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						ui.Text(i18n.T("about.framework")).Style(s.Width(90), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						ui.Text("MyGo "+fw).Style(s.Grow(1), s.FontSize(11), s.TextColor(palTokens.sidebarText))
					})
				}
			})

			if a.updateStatus != "" {
				ui.Text(a.updateStatus).Style(s.FontSize(11), s.TextColor(palTokens.baseAccent))
			}

			ui.Box().Style(styleDividerH)

			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				compactBtn(i18n.T("settings.checkUpdate"), iconSync, btnSecondary, a.updateChecking).
					OnClick(func() {
						a.aboutOpen = false
						a.openUpdateDialogAndCheck()
					})
				ui.Box().Style(s.Grow(1))
				toolbarBtn(i18n.T("settings.close"), nil, btnPrimary, false).OnClick(func() {
					a.aboutOpen = false
					a.sync()
				})
			})
		})
	})
}

func (a *workspaceState) textView() {
	// 双栏头部（支持拖入替换文件）
	ui.Row().Style(
		s.Width(s.Fill), s.Gap(1), s.Background(palTokens.cardBorder),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
	).Children(func() {
		for side := 0; side < 2; side++ {
			side := side
			dragOver := ui.NewSignal(false)
			sideRow := ui.Row().Style(
				s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(36),
				s.Padding(0, 12), s.Gap(8), s.Align(s.Center),
				s.Dynamic(func() s.Attr {
					if dragOver.Get() {
						return s.Of(s.Background(palTokens.baseBg), borderAttr(1.5, palTokens.baseAccent))
					}
					return s.Background(palTokens.cardBg)
				}),
			).OnFileDragOver(func(over bool) {
				dragOver.Set(over)
			}).OnFileDrop(func(files []string) {
				dragOver.Set(false)
				a.handleDrop(side, files)
			})
			sideRow.Children(func() {
				ui.Dynamic(func() {
					_ = a.rev.Get()
					p := a.panes[side]
					if p == nil {
						return
					}
					name := filepath.Base(p.file.Path)
					if p.file.Missing() {
						name += i18n.T("pane.missing")
					}
					isDirty := p.buffer.Modified()
					if isDirty {
						name += " •"
					}
					parent := filepath.Base(filepath.Dir(p.file.Path))
					sideBadge(side)
					if parent != "" && parent != "." && parent != "/" {
						ui.Text(parent+"/").Style(s.Shrink(0), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					}
					ui.Text(name).Tooltip(p.file.Path).Style(s.FontWeight(s.Bold), s.FontSize(12), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.TextColor(palTokens.sidebarText))
					if isDirty {
						statusPill(i18n.T("pane.unsaved"), palTokens.diffFg, palTokens.diffBg)
					}
					if a.ignoreBlankLines {
						statusPill(i18n.T("pane.blankIgnored"), palTokens.baseAccent, palTokens.baseBg)
					}
					a.renderPaneUndoRedo(side)
					saveLabel := []string{i18n.T("pane.saveLeft"), i18n.T("pane.saveRight")}[side]
					compactBtn(saveLabel, iconSave, btnSecondary, a.busy || !isDirty || p.file.ReadOnly()).
						OnClick(func() { a.save(side) })
					compactBtn(i18n.T("pane.saveAs"), nil, btnSecondary, a.busy || p.file.ReadOnly()).
						OnClick(func() { a.saveAs(side) })
				})
			})
		}
	})

	// 中部比较/单栏编辑区（通过 Memo 仅在模式或 DiffState 实例变化时重建）
	type textStage struct {
		mode  int
		blank bool
		left  *editor.Buffer
		right *editor.Buffer
		editP *pane
	}
	stage := ui.NewMemo(func() textStage {
		_ = a.rev.Get()
		var editP *pane
		if a.mode > 0 && a.mode <= 2 {
			editP = a.panes[a.mode-1]
		}
		var lb, rb *editor.Buffer
		if a.panes[0] != nil {
			lb = a.panes[0].buffer
		}
		if a.panes[1] != nil {
			rb = a.panes[1].buffer
		}
		return textStage{
			mode:  a.mode,
			blank: a.ignoreBlankLines,
			left:  lb,
			right: rb,
			editP: editP,
		}
	})

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Dynamic(func() {
			st := stage.Get()
			if st.mode == 0 {
				a.comparisonView()
				return
			}
			side := st.mode - 1
			p := st.editP
			if p == nil {
				return
			}
			c := ui.Current()
			pal := paletteFor(c.Theme())
			a.syncAppliedDecorations(&a.diff, pal)
			p.edit.SoftWrap = a.wrap
			p.edit.ReadOnly = a.busy || (p.file != nil && p.file.ReadOnly())
			p.edit.LineBackgrounds = a.diff.Backgrounds[side]
			p.edit.GutterMarks = a.diff.GutterMarks[side]
			p.edit.DiffBase = a.activeHistory().baseBuf[side]
			editor.View(&p.edit).Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill))
		})
	})

	// 底部文件编码/行数信息栏
	ui.Dynamic(func() {
		_ = a.rev.Get()
		ui.Row().Style(
			s.Width(s.Fill), s.Height(26), s.Padding(0, 12), s.Gap(12), s.Align(s.Center),
			s.Background(palTokens.cardBg),
			s.BorderWidth(1, 0, 0, 0), s.BorderColor(palTokens.cardBorder),
		).Children(func() {
			for _, p := range a.panes {
				if p == nil {
					continue
				}
				ending := "LF"
				if p.file.CRLF {
					ending = "CRLF"
				}
				ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(iconFile).Style(s.Size(11, 11), s.TextColor(s.Palette.TextMuted), s.Shrink(0))
					ui.Text(i18n.TArgs("pane.fileInfo", strings.ToUpper(p.file.Encoding), ending, p.buffer.LineCount())).
						Style(s.Grow(1), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					if lang := p.buffer.Language(); lang != nil && lang.Name != "" {
						statusPill(lang.Name, palTokens.sameFg, palTokens.sameBg)
					}
				})
			}
		})
	})
}

func (a *workspaceState) scratchView() {
	a.ensureScratch()
	c := ui.Current()

	// 双栏头部（左侧与右侧）
	ui.Dynamic(func() {
		_ = a.rev.Get()
		a.ensureScratch()
		leftBuf := a.scratchPanes[0].buffer
		rightBuf := a.scratchPanes[1].buffer
		bufs := [2]*editor.Buffer{leftBuf, rightBuf}
		paneKeys := [2]string{"pane.leftText", "pane.rightText"}
		pasteLabelKeys := [2]string{"pane.pasteLeft", "pane.pasteRight"}
		pastedKeys := [2]string{"scratch.pastedLeft", "scratch.pastedRight"}
		copiedKeys := [2]string{"scratch.copiedLeft", "scratch.copiedRight"}

		ui.Row().Style(
			s.Width(s.Fill), s.Gap(1), s.Background(palTokens.cardBorder),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
		).Children(func() {
			for side := 0; side < 2; side++ {
				side := side
				buf := bufs[side]
				nLines := buf.LineCount()
				nBytes := buf.Len()
				ui.Row().Style(
					s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(38),
					s.Padding(0, 12), s.Gap(8), s.Align(s.Center), s.Background(palTokens.cardBg),
				).Children(func() {
					sideBadge(side)
					ui.Text(i18n.T(paneKeys[side])).Style(s.FontWeight(s.Bold), s.FontSize(12), s.TextColor(palTokens.sidebarText), s.SingleLine(true))
					ui.Text(i18n.TArgs("scratch.stat", nLines, nBytes)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					ui.Box().Style(s.Grow(1))
					a.renderPaneUndoRedo(side)

					compactBtn(i18n.T("pane.paste"), nil, btnSecondary, false).
						Label(i18n.T(pasteLabelKeys[side])).
						OnClick(func() {
							clip := c.Clipboard().Text()
							if clip != "" {
								buf.Reset(clip)
								a.scratchHistory.setBaseline(a.scratchPanes, side, clip)
								a.scratchHistory.removeSide(&a.scratchHistory.undo, side)
								a.scratchHistory.removeSide(&a.scratchHistory.redo, side)
								a.scratchHistory.applied[side] = nil
								a.recompute()
								a.syncDiffOptions()
								a.message = i18n.TArgs(pastedKeys[side], len(clip))
							} else {
								a.message = i18n.T("scratch.clipboardEmpty")
							}
							a.sync()
						})
					compactBtn(i18n.T("pane.copy"), nil, btnSecondary, nBytes == 0).
						OnClick(func() {
							c.WriteClipboard(buf.String())
							a.message = i18n.T(copiedKeys[side])
							a.toast(a.message)
							a.sync()
						})
					compactBtn(i18n.T("pane.clear"), nil, btnSecondary, nBytes == 0).
						OnClick(func() {
							a.scratchHistory.sync(a.scratchPanes)
							buf.Set("")
							a.scratchHistory.recordEdit(a.scratchPanes, side)
							a.refreshComparison()
							a.sync()
						})
					compactBtn(i18n.T("pane.saveAs"), nil, btnSecondary, nBytes == 0).
						OnClick(func() { a.saveScratchAs(side) })
				})
			}
		})

		if leftBuf.Len() == 0 && rightBuf.Len() == 0 {
			ui.Row().Style(
				s.Width(s.Fill), s.Height(32), s.Padding(0, 14), s.Gap(8), s.Align(s.Center),
				s.Background(palTokens.subtleSurface),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
			).Children(func() {
				ui.Text(i18n.T("pane.scratchTip")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
		}
	})

	// 核心双栏 DiffView（通过 Memo 仅在切换忽略空行或重建缓冲区时重挂载）
	type scratchStage struct {
		blank bool
		left  *editor.Buffer
		right *editor.Buffer
	}
	stage := ui.NewMemo(func() scratchStage {
		_ = a.rev.Get()
		a.ensureScratch()
		return scratchStage{
			blank: a.ignoreBlankLines,
			left:  a.scratchPanes[0].buffer,
			right: a.scratchPanes[1].buffer,
		}
	})

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Dynamic(func() {
			_ = stage.Get()
			a.comparisonView()
		})
	})
}

// comparisonView 绘制当前比较视图，使用 MyGo 1.0 原生 DiffView、OnEdit、OnView 标尺联动与可选 Connectors 连接带。
func (a *workspaceState) comparisonView() {
	diff := a.activeDiff()
	panes := a.activePanes()
	editable := !a.busy && !a.ignoreBlankLines
	c := ui.Current()

	diff.Wrap = a.wrap
	diff.ScrollPastEnd = true
	diff.Connectors = a.diffConnectors
	diff.Editable = editable && (panes[1] == nil || panes[1].file == nil || !panes[1].file.ReadOnly())
	diff.OldEditable = editable && (panes[0] == nil || panes[0].file == nil || !panes[0].file.ReadOnly())
	diff.OnEdit = func() {
		a.refreshComparison()
		a.bump()
	}
	a.syncAppliedDecorations(diff, paletteFor(c.Theme()))
	diff.CenterWidth = 40
	diff.RenderCenter = func(col ui.Element) {
		a.renderDiffCenter(col, diff, panes, editable)
	}

	ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		editor.DiffView(diff).Style(s.Grow(1), s.Height(s.Fill))
		a.renderDiffMinimap(diff)
	})
}

type minimapMark struct {
	topFrac float32
	botFrac float32
	color   s.Color
	focused bool
}

// renderDiffMinimap 使用 DiffState 的 LineTop / ScrollY / SetScrollY / ViewportHeight / OnView
// 在对比视图右侧渲染可点击与拖动的差异概览标尺。
func (a *workspaceState) renderDiffMinimap(diff *editor.DiffState) {
	c := ui.Current()
	minimap := ui.Box().
		Label(func() string { _ = a.langSig.Get(); return i18n.T("diff.minimap") }).
		Tooltip(func() string { _ = a.langSig.Get(); return i18n.T("diff.minimap") }).
		Style(
			s.Width(12), s.Height(s.Fill), s.Shrink(0),
			s.Background(palTokens.subtleSurface),
			s.BorderWidth(0, 0, 0, 1), s.BorderColor(palTokens.cardBorder),
			s.Cursor(s.CursorPointer),
		)

	totalHeight := func() float64 {
		if diff == nil {
			return 0
		}
		oldLines, newLines := 0, 0
		if diff.Old != nil {
			oldLines = diff.Old.LineCount()
		}
		if diff.New != nil {
			newLines = diff.New.LineCount()
		}
		return max(diff.LineTop(editor.DiffOld, oldLines), diff.LineTop(editor.DiffNew, newLines))
	}

	var (
		cachedTotalH float64
		cachedMarks  []minimapMark
	)
	recomputeMarks := func() {
		if diff == nil {
			cachedTotalH = 0
			cachedMarks = nil
			return
		}
		cachedTotalH = totalHeight()
		if cachedTotalH <= 0 || a.compareRunning || a.compareErr != nil || !diff.ComparisonReady() {
			cachedMarks = nil
			return
		}
		pal := paletteFor(c.Theme())
		hunks := diff.Hunks()
		marks := make([]minimapMark, 0, len(hunks))
		for i, h := range hunks {
			side := editor.DiffNew
			start, end := h.NewStart, h.NewEnd
			col := pal.diffFg
			switch {
			case h.NewEnd <= h.NewStart:
				side = editor.DiffOld
				start, end = h.OldStart, h.OldEnd
				col = pal.leftAccent
			case h.OldEnd <= h.OldStart:
				col = pal.rightAccent
			}
			top := diff.LineTop(side, start)
			bot := diff.LineTop(side, end)
			if bot < top {
				bot = top
			}
			marks = append(marks, minimapMark{
				topFrac: float32(max(0.0, min(top/cachedTotalH, 1.0))),
				botFrac: float32(max(0.0, min(bot/cachedTotalH, 1.0))),
				color:   col,
				focused: a.hunkFocus == i+1,
			})
		}
		cachedMarks = marks
	}

	if diff != nil {
		diff.OnView = func() {
			if minimap.Valid() {
				minimap.Repaint()
			}
		}
	}

	// rev、缓冲区行数、差异块或主题变化时更新缓存标尺标记并触发重绘
	ui.Effect(func() {
		_ = a.rev.Get()
		_ = a.paletteSig.Get()
		recomputeMarks()
		if minimap.Valid() {
			minimap.Repaint()
		}
	})

	dragging := false
	scrollTo := func(py float32) {
		if diff == nil {
			return
		}
		totalH := cachedTotalH
		if totalH <= 0 {
			return
		}
		if b := minimap.Bounds(); b.H > 0 {
			ratio := max(0.0, min(float64(py)/float64(b.H), 1.0))
			target := ratio*totalH - diff.ViewportHeight()/2
			diff.SetScrollY(max(0.0, target))
			minimap.Repaint()
		}
	}
	minimap.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				dragging = true
				scrollTo(ev.Y)
			}
		case ui.PointerMove:
			if dragging {
				scrollTo(ev.Y)
			}
		case ui.PointerRelease, ui.PointerCancel:
			dragging = false
		}
	})

	minimap.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 || diff == nil || cachedTotalH <= 0 {
			return
		}
		t := c.Theme()
		if viewH := diff.ViewportHeight(); viewH > 0 {
			scrollY := diff.ScrollY()
			top := float32(max(0.0, min(scrollY/cachedTotalH, 1.0))) * r.H
			h := max(float32(10), float32(min(viewH/cachedTotalH, 1.0))*r.H)
			if top+h > r.H {
				top = max(float32(0), r.H-h)
			}
			lensCol := t.Text.Alpha(0.10)
			if t.Dark {
				lensCol = t.Text.Alpha(0.16)
			}
			p.Fill(ui.Rect{X: r.X + 1, Y: r.Y + top, W: max(float32(1), r.W-2), H: h}, lensCol, 2)
		}
		for _, m := range cachedMarks {
			y0 := r.Y + m.topFrac*r.H
			y1 := r.Y + m.botFrac*r.H
			mh := max(float32(2), y1-y0)
			if y0+mh > r.Y+r.H {
				y0 = max(r.Y, r.Y+r.H-mh)
			}
			col := m.color.Alpha(0.75)
			x := r.X + 2
			w := max(float32(2), r.W-4)
			if m.focused {
				col = m.color
				x = r.X + 1
				w = max(float32(2), r.W-2)
			}
			p.Fill(ui.Rect{X: x, Y: y0, W: w, H: mh}, col, 1)
		}
	})
}

// syncAppliedDecorations 将各侧相对于初始基线已应用/已修改的行区间同步为编辑器背景色与行号槽标记。
func (a *workspaceState) syncAppliedDecorations(diff *editor.DiffState, pal uiPalette) {
	if a.ignoreBlankLines {
		diff.Backgrounds = [2][]editor.LineBackground{}
		diff.GutterMarks = [2][]editor.GutterMark{}
		return
	}
	h := a.activeHistory()
	bgCol := pal.baseAccent.Alpha(0.14)
	markCol := pal.baseAccent
	for side := 0; side < 2; side++ {
		ranges := h.applied[side]
		if len(ranges) == 0 {
			diff.Backgrounds[side] = nil
			diff.GutterMarks[side] = nil
			continue
		}
		bgs := make([]editor.LineBackground, 0, len(ranges))
		var marks []editor.GutterMark
		for _, r := range ranges {
			bgs = append(bgs, editor.LineBackground{
				First: r.Start,
				Last:  r.End,
				Color: bgCol,
			})
			for line := r.Start; line <= r.End; line++ {
				marks = append(marks, editor.GutterMark{
					Line:  line,
					Color: markCol,
				})
			}
		}
		diff.Backgrounds[side] = bgs
		diff.GutterMarks[side] = marks
	}
}

// renderDiffCenter 在双栏文本比较中间绘制差异块连接与焦点列，支持点击聚焦、就地向左右两侧应用差异块，并标出已应用的修改位置。
func (a *workspaceState) renderDiffCenter(col ui.Element, diff *editor.DiffState, panes [2]*pane, editable bool) {
	col.Style(
		s.Background(palTokens.subtleSurface),
		s.BorderWidth(0, 1, 0, 1), s.BorderColor(palTokens.cardBorder),
	)
	if a.compareRunning || a.compareErr != nil || !diff.ComparisonReady() {
		return
	}
	bands := diff.HunkBands()
	var appliedRanges []editor.DiffLineRange
	if !a.ignoreBlankLines {
		h := a.activeHistory()
		appliedRanges = append(appliedRanges, h.applied[0]...)
		appliedRanges = append(appliedRanges, h.applied[1]...)
	}
	appliedBands := diff.LineBands(appliedRanges)
	if len(bands) == 0 && len(appliedBands) == 0 {
		return
	}
	leftCanApply := editable && (panes[0] == nil || panes[0].file == nil || !panes[0].file.ReadOnly())
	rightCanApply := editable && (panes[1] == nil || panes[1].file == nil || !panes[1].file.ReadOnly())
	total := len(bands)
	col.Children(func() {
		for _, ab := range appliedBands {
			ab := ab
			h := max(ab.Height, float32(18))
			if ab.Top+h < -100 || ab.Top > 4000 {
				continue
			}
			isLeft := ab.Range.Side == editor.DiffOld
			tip := i18n.T("diff.appliedRight")
			accent := palTokens.rightAccent
			bg := palTokens.rightBg.Alpha(0.85)
			if isLeft {
				tip = i18n.T("diff.appliedLeft")
				accent = palTokens.leftAccent
				bg = palTokens.leftBg.Alpha(0.85)
			}
			badge := ui.Row().
				Label(tip).Tooltip(tip).
				Style(
					s.Position(s.Absolute), s.Left(2), s.Right(2), s.Top(ab.Top), s.Height(h),
					styleCenter, s.Gap(1), s.Radius(4),
					s.Background(bg), borderAttr(1, accent.Alpha(0.45)),
					s.Cursor(s.CursorPointer),
				).
				OnClick(func() { diff.SetSelectedLines(ab.Range, true) })
			badge.Children(func() {
				if isLeft {
					ui.Icon(iconChevronLeft).Style(s.Size(9, 9), s.TextColor(accent))
					ui.Icon(iconCheck).Style(s.Size(9, 9), s.TextColor(accent))
				} else {
					ui.Icon(iconCheck).Style(s.Size(9, 9), s.TextColor(accent))
					ui.Icon(iconChevronRight).Style(s.Size(9, 9), s.TextColor(accent))
				}
			})
		}
		for _, band := range bands {
			band := band
			h := max(band.Height, float32(20))
			if band.Top+h < -100 || band.Top > 4000 {
				continue
			}
			focused := a.hunkFocus == band.Index+1
			bg := palTokens.diffBg.Alpha(0.55)
			borderCol := palTokens.diffFg.Alpha(0.35)
			borderW := float32(1)
			if focused {
				bg = palTokens.diffBg
				borderCol = palTokens.diffFg
				borderW = 1.5
			}
			posTip := i18n.TArgs("status.hunkPosition", band.Index+1, total)
			item := ui.Row().
				Tooltip(posTip).
				Style(
					s.Position(s.Absolute), s.Left(1), s.Right(1), s.Top(band.Top), s.Height(h),
					styleCenter, s.Gap(2), s.Radius(4),
					s.Background(bg), borderAttr(borderW, borderCol),
					s.Cursor(s.CursorPointer),
				).
				OnClick(func() { a.selectHunk(band.Index) })
			item.Children(func() {
				if leftCanApply || rightCanApply {
					btnBg := palTokens.cardBg.Alpha(0.88)
					if focused {
						btnBg = palTokens.cardBg
					}
					for side := 0; side < 2; side++ {
						side := side
						actionKey, icon, col, can := "action.applyLeft", iconChevronLeft, palTokens.leftAccent, leftCanApply
						if side == 1 {
							actionKey, icon, col, can = "action.applyRight", iconChevronRight, palTokens.rightAccent, rightCanApply
						}
						btn := ui.Button("").
							Label(fmt.Sprintf("%s #%d", i18n.T(actionKey), band.Index+1)).
							Tooltip(i18n.T(actionKey)).
							Disabled(!can).
							Style(
								s.Size(16, 16), s.Padding(0), s.Radius(3), styleCenter,
								s.Background(btnBg), borderAttr(1, borderCol),
							).
							OnClick(func() { a.applyHunk(band.Index, side) })
						btn.Children(func() {
							ui.Icon(icon).Style(s.Size(10, 10), s.TextColor(col))
						})
					}
				}
			})
		}
	})
}

// renderToolbarUndoRedo 在公共工具栏按需渲染跨侧撤销、重做与恢复按钮；无修改时不占位。
func (a *workspaceState) renderToolbarUndoRedo() {
	disabled := a.busy || a.ignoreBlankLines
	if a.canUndo() {
		toolbarBtn(i18n.T("action.undo"), iconUndo, btnSecondary, disabled).
			OnClick(a.undo)
	}
	if a.canRedo() {
		toolbarBtn(i18n.T("action.redo"), iconRedo, btnSecondary, disabled).
			OnClick(a.redo)
	}
	if a.canRestore() {
		toolbarBtn(i18n.T("action.restore"), iconReset, btnSecondary, disabled).
			OnClick(a.restoreAll)
	}
}

// renderPaneUndoRedo 在左右分栏头部按需渲染本侧已改标记、独立撤销、重做与恢复按钮；本侧无修改时不显示。
func (a *workspaceState) renderPaneUndoRedo(side int) {
	panes, _ := a.basePanes()
	if side < 0 || side > 1 || panes[side] == nil {
		return
	}
	p := panes[side]
	if !a.ignoreBlankLines {
		if n := len(a.activeHistory().applied[side]); n > 0 {
			statusPill(i18n.TArgs("pane.appliedCount", n), palTokens.baseAccent, palTokens.baseBg)
		}
	}
	disabled := a.busy || a.ignoreBlankLines || (p.file != nil && p.file.ReadOnly())
	if p.buffer.CanUndo() {
		label := i18n.T([]string{"pane.undoLeft", "pane.undoRight"}[side])
		compactBtn(i18n.T("action.undo"), iconUndo, btnSecondary, disabled).
			Label(label).Tooltip(label).
			OnClick(func() { a.undoSide(side) })
	}
	if p.buffer.CanRedo() {
		label := i18n.T([]string{"pane.redoLeft", "pane.redoRight"}[side])
		compactBtn(i18n.T("action.redo"), iconRedo, btnSecondary, disabled).
			Label(label).Tooltip(label).
			OnClick(func() { a.redoSide(side) })
	}
	if a.canRestoreSide(side) {
		label := i18n.T([]string{"pane.restoreLeft", "pane.restoreRight"}[side])
		compactBtn(i18n.T("action.restore"), iconReset, btnSecondary, disabled).
			Label(label).Tooltip(label).
			OnClick(func() { a.restoreSide(side) })
	}
}
