package native

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"gocompare/internal/compare"
	"gocompare/internal/dirmerge"
	"gocompare/internal/i18n"
	"gocompare/internal/operations"
	"gocompare/internal/remote"
)

func (a *workspaceState) loadDirectory(paths [2]string) {
	a.scanSeen = nil
	a.scanPath = ""
	filter, mode, mtime, follow := a.dirFilter, a.compareMode, a.compareTime, a.followLinks
	auth := a.takeURLPasswords()
	paths = a.paths // 密码已从地址中移出
	a.job(func(ctx context.Context) {
		lastProgress := time.Time{}
		links := compare.LinkRecord
		if follow {
			links = compare.LinkFollow
		}
		var sources [2]compare.Source
		var err error
		for i := range paths {
			var done func()
			if sources[i], done, err = openSource(ctx, paths[i], auth); err != nil {
				break
			}
			defer done()
		}
		var rows []compare.Entry
		if err == nil {
			rows, err = compare.CompareSources(ctx, sources[0], sources[1], compare.ScanOptions{
				Filter:      filter,
				KeepParents: true,
				Links:       links,
				CompareMode: mode,
				CompareTime: mtime,
				Progress: func(rel string) error {
					if err := ctx.Err(); err != nil {
						return err
					}
					if a.win != nil && time.Since(lastProgress) < 50*time.Millisecond {
						return nil
					}
					lastProgress = time.Now()
					// 进度限流，避免扫描大目录淹没 UI 队列。
					a.publish(func() {
						a.scanPath = rel
						if a.win == nil {
							a.scanSeen = append(a.scanSeen, rel)
						}
					})
					return nil
				},
			})
		}
		a.publish(func() {
			a.busy = false
			if err != nil {
				if !a.handleRemoteError(err, a.load) {
					a.err = err.Error()
				}
				return
			}
			a.installDirectory(paths, rows)
			a.directoryOptions = compare.ScanOptions{Filter: filter, CompareMode: mode, CompareTime: mtime, Links: links}
		})
	})
}

func (a *workspaceState) installDirectory(paths [2]string, rows []compare.Entry) {
	if paths != a.directoryRoots {
		a.closedDirs = nil
		a.closedDirsVer++
		a.dirSearch = ""
	}
	a.directoryOptions = compare.ScanOptions{}
	a.stopComparison()
	a.compareRequested = false
	a.panes = [2]*pane{}
	a.syncPlan = nil
	a.dirMergeDecisions = nil
	if a.syncChoice == "" {
		a.syncChoice = i18n.T(syncModes[0].key)
	}
	a.directoryRows = rows
	a.directoryRoots = paths
	a.paths = paths
	a.kind = kindDirectory
	if a.directoryNote != "" {
		a.message = a.directoryNote
		a.directoryNote = ""
	} else {
		a.message = i18n.TArgs("dir.done", len(rows))
	}
	if a.win != nil {
		a.win.SetTitle(i18n.T("mode.directory") + " — GoCompare")
	}
	a.sync()
}

func (a *workspaceState) openDirectoryEntry(entry compare.Entry) {
	if a.busy {
		return
	}
	if (entry.Left != nil && entry.Left.Directory) || (entry.Right != nil && entry.Right.Directory) {
		if a.closedDirs == nil {
			a.closedDirs = map[string]bool{}
		}
		a.closedDirs[entry.Path] = !a.closedDirs[entry.Path]
		a.closedDirsVer++
		a.bump()
		return
	}
	if entry.Status == compare.Failed || entry.Status == compare.TypeChanged || (entry.Left != nil && entry.Left.Symlink) || (entry.Right != nil && entry.Right.Symlink) {
		a.err = entry.Error
		if a.err == "" {
			a.err = i18n.T("err.notRegular")
		}
		a.bump()
		return
	}
	a.saveModeSession(kindDirectory)
	for i, root := range a.directoryRoots {
		if remote.IsURL(root) {
			a.paths[i] = remote.JoinPath(root, entry.Path)
		} else {
			a.paths[i] = filepath.Join(root, filepath.FromSlash(entry.Path))
		}
	}
	a.allowMissing = true
	a.kind = kindFile
	a.sync()
	a.load()
}

func (a *workspaceState) visibleDirectoryRows() []compare.Entry {
	var first *compare.Entry
	if len(a.directoryRows) > 0 {
		first = &a.directoryRows[0]
	}
	if a.dirVisValid &&
		a.dirVisRowsLen == len(a.directoryRows) &&
		a.dirVisRowsFirst == first &&
		a.dirVisOnlyDiff == a.onlyDifferences &&
		a.dirVisSearch == a.dirSearch &&
		a.dirVisClosedVer == a.closedDirsVer {
		return a.dirVisCache
	}
	searchLower := strings.ToLower(a.dirSearch)
	hasClosed := searchLower == "" && len(a.closedDirs) > 0
	rows := make([]compare.Entry, 0, len(a.directoryRows))
	for _, r := range a.directoryRows {
		if a.onlyDifferences && r.Status == compare.Same {
			continue
		}
		if searchLower != "" && !strings.Contains(strings.ToLower(r.Path), searchLower) {
			continue
		}
		if hasClosed {
			hidden := false
			for parent := filepath.ToSlash(filepath.Dir(r.Path)); parent != "."; parent = filepath.ToSlash(filepath.Dir(parent)) {
				if a.closedDirs[parent] {
					hidden = true
					break
				}
			}
			if hidden {
				continue
			}
		}
		rows = append(rows, r)
	}
	a.dirVisCache = rows
	a.dirVisRowsLen = len(a.directoryRows)
	a.dirVisRowsFirst = first
	a.dirVisOnlyDiff = a.onlyDifferences
	a.dirVisSearch = a.dirSearch
	a.dirVisClosedVer = a.closedDirsVer
	a.dirVisValid = true
	return rows
}

func (a *workspaceState) directoryView() {
	previewMode := ui.NewMemo(func() int {
		_ = a.rev.Get()
		if a.syncPlan != nil {
			return 1
		}
		if a.dirMergeDecisions != nil {
			return 2
		}
		return 0
	})

	ui.Dynamic(func() {
		switch previewMode.Get() {
		case 1:
			ui.Dynamic(func() {
				_ = a.rev.Get()
				a.syncPreviewView()
			})
			return
		case 2:
			ui.Dynamic(func() {
				_ = a.rev.Get()
				a.dirMergePreviewView()
			})
			return
		}

		// 搜索过滤与同步操作栏（保持 ui.SearchField / Checkbox / Select 挂载以保留输入焦点）
		ui.Row().Style(
			s.Width(s.Fill), s.Height(38), s.Padding(0, 14), s.Gap(8), s.Align(s.Center),
			s.Background(palTokens.cardBg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
		).Children(func() {
			ui.SearchField(a.dirSearchSig).
				Placeholder(i18n.T("dir.filterPlaceholder")).
				Label(i18n.T("dir.searchLabel")).
				Style(s.Grow(1), s.MinWidth(130), s.Height(26))
			ui.Checkbox(a.onlyDiffSig, i18n.T("dir.onlyDiff"))

			ui.Dynamic(func() {
				_ = a.rev.Get()
				rows := a.visibleDirectoryRows()
				changed := 0
				for _, r := range rows {
					if r.Status != compare.Same {
						changed++
					}
				}
				statusPill(i18n.TArgs("dir.items", len(rows)), palTokens.baseAccent, palTokens.baseBg)
				if changed > 0 {
					statusPill(i18n.TArgs("dir.diffCount", changed), palTokens.diffFg, palTokens.diffBg)
				} else if len(rows) > 0 {
					statusPill(i18n.T("dir.allSame"), palTokens.successFg, palTokens.successBg)
				}
			})

			ui.Box().Style(styleDividerV)
			a.normalizeSyncChoice()
			simpleSelect(a.syncChoiceSig, syncOptions(), a.busy || a.remoteDirectory())

			ui.Dynamic(func() {
				_ = a.rev.Get()
				localOnly := a.busy || a.remoteDirectory()
				localTip := ""
				if a.remoteDirectory() {
					localTip = i18n.T("dir.remoteLocalOnly")
				}
				toolbarBtn(i18n.T("sync.preview"), iconSync, btnSecondary, localOnly).Tooltip(localTip).OnClick(a.previewSync)
				toolbarBtn(i18n.T("dirmerge.action"), iconGitMerge, btnSecondary, localOnly).Tooltip(localTip).OnClick(a.previewDirMerge)
				if a.lastJournal != "" && !a.syncRolledBack {
					toolbarBtn(i18n.T("sync.undo"), iconUndo, btnSecondary, localOnly).OnClick(a.undoSync)
				}
				if a.lastJournal != "" {
					compactBtn(i18n.T("sync.journal"), nil, btnSecondary, false).OnClick(func() {
						if err := mygo.Shell.OpenPath(a.lastJournal); err != nil {
							a.err = err.Error()
							a.bump()
						}
					})
				}
			})
		})

		// 表头
		ui.Row().Style(
			s.Width(s.Fill), s.Height(30), s.Padding(0, 14+scrollbarTrackWidth, 0, 14), s.Gap(10), s.Align(s.Center),
			s.Background(palTokens.subtleSurface), s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
		).Children(func() {
			ui.Row().Style(s.Grow(1), s.Basis(0), s.Gap(6), s.Align(s.Center)).Children(func() {
				sideBadge(0)
				ui.Text(i18n.T("dir.leftHeader")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			})
			ui.Row().Style(s.Width(88), styleCenter).Children(func() {
				ui.Text(i18n.T("dir.resultHeader")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			})
			ui.Row().Style(s.Grow(1), s.Basis(0), s.Gap(6), s.Align(s.Center)).Children(func() {
				sideBadge(1)
				ui.Text(i18n.T("dir.rightHeader")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			})
		})

		// 虚拟化目录条目列表（使用 MyGo 1.0 响应式切片 getter，保持挂载和滚动位置，仅增删/状态变更行平滑动画）
		hasRows := ui.NewMemo(func() bool {
			_ = a.rev.Get()
			return len(a.visibleDirectoryRows()) > 0
		})
		type dirRowItem struct {
			entry  compare.Entry
			closed bool
		}
		type dirRowKey struct {
			path      string
			status    compare.Status
			closed    bool
			err       string
			leftSize  int64
			rightSize int64
		}
		ui.Show(hasRows.Get, func() {
			ui.List(func() []dirRowItem {
				_ = a.rev.Get()
				vis := a.visibleDirectoryRows()
				items := make([]dirRowItem, len(vis))
				for i, e := range vis {
					items[i] = dirRowItem{entry: e, closed: a.closedDirs[e.Path]}
				}
				return items
			}, func(it dirRowItem) dirRowKey {
				var ls, rs int64
				if it.entry.Left != nil {
					ls = it.entry.Left.Size
				}
				if it.entry.Right != nil {
					rs = it.entry.Right.Size
				}
				return dirRowKey{
					path:      it.entry.Path,
					status:    it.entry.Status,
					closed:    it.closed,
					err:       it.entry.Error,
					leftSize:  ls,
					rightSize: rs,
				}
			}, func(it dirRowItem, row ui.ListRow) {
				entry := it.entry
				fg, bg := palTokens.sameFg, palTokens.sameBg
				switch entry.Status {
				case compare.Different:
					fg, bg = palTokens.diffFg, palTokens.diffBg
				case compare.LeftOnly:
					fg, bg = palTokens.leftAccent, palTokens.leftBg
				case compare.RightOnly:
					fg, bg = palTokens.rightAccent, palTokens.rightBg
				case compare.Failed, compare.TypeChanged:
					fg, bg = palTokens.dangerFg, palTokens.dangerBg
				}
				ui.Row().Style(
					s.Height(34), s.Padding(0, 14+scrollbarTrackWidth, 0, 14), s.Gap(10), s.Align(s.Center),
					s.Background(func() s.Color {
						if row.Index()%2 == 1 {
							return palTokens.subtleSurface.Alpha(0.35)
						}
						return s.Transparent
					}),
					s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder.Alpha(0.5)),
				).Children(func() {
					for side, m := range []*compare.Metadata{entry.Left, entry.Right} {
						if side == 1 {
							ui.Row().Style(s.Width(88), styleCenter).Children(func() {
								statusPill(statusLabel(entry.Status), fg, bg)
							})
						}
						ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(5), s.Align(s.Center)).Children(func() {
							if m == nil {
								ui.Text("—").Style(s.Grow(1), s.TextColor(s.Palette.TextMuted))
								return
							}
							prefix := "· "
							icon := iconFile
							iconColor := s.Palette.TextMuted
							if m.Directory {
								icon = iconFolderOpen
								iconColor = palTokens.baseAccent
								prefix = "▾ "
								if it.closed {
									prefix = "▸ "
								}
							}
							indent := float32(strings.Count(entry.Path, "/") * 12)
							ui.Text(prefix).Style(s.Width(10), s.Margin(0, 0, 0, indent), s.FontSize(11), s.TextColor(fg))
							ui.Icon(icon).Style(s.Size(13, 13), s.TextColor(iconColor))
							btn := ui.Button(filepath.Base(entry.Path)).
								Label(entry.Path).
								Tooltip(entry.Path+"\n"+entry.Error).
								Disabled(func() bool { _ = a.rev.Get(); return a.busy }).
								Style(
									s.Grow(1), s.MinWidth(0), s.Padding(2, 4), s.Justify(s.Start),
									s.BorderWidth(0), s.Background(s.Transparent),
								)
							if m.Directory {
								btn.Style(s.FontWeight(s.Bold))
							}
							btn.OnClick(func() { a.openDirectoryEntry(entry) })
							ui.Text(metadataLabel(m)).Style(s.Width(64), s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
						})
					}
				})
			}).RowHeight(34).MoveAnimation(ui.Animation{Duration: 160 * time.Millisecond}).Style(s.Grow(1), s.Width(s.Fill))
		}, func() {
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), styleCenter, s.Gap(6)).Children(func() {
				ui.Text(i18n.T("dir.emptyTitle")).Style(s.FontSize(16), s.FontWeight(s.Bold))
				ui.Text(i18n.T("dir.emptyDesc")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
		})
	})
}

func metadataLabel(m *compare.Metadata) string {
	if m == nil {
		return "—"
	}
	if m.Error != "" {
		return i18n.T("dir.readFailed")
	}
	if m.Symlink {
		return i18n.T("dir.symlink")
	}
	if m.Directory {
		return i18n.T("dir.directory")
	}
	return fmt.Sprintf("%d B", m.Size)
}

func statusLabel(st compare.Status) string {
	key, ok := map[compare.Status]string{compare.Same: "dir.same", compare.Different: "dir.different", compare.LeftOnly: "dir.leftOnly", compare.RightOnly: "dir.rightOnly", compare.TypeChanged: "dir.typeChanged", compare.Failed: "dir.readFailed"}[st]
	if !ok {
		return ""
	}
	return i18n.T(key)
}

var syncModes = []struct {
	key  string
	mode operations.Mode
}{
	{"sync.updateRight", operations.UpdateRight},
	{"sync.updateLeft", operations.UpdateLeft},
	{"sync.updateBoth", operations.UpdateBoth},
	{"sync.mirrorRight", operations.MirrorRight},
	{"sync.mirrorLeft", operations.MirrorLeft},
}

func syncOptions() []string {
	out := make([]string, len(syncModes))
	for i, m := range syncModes {
		out[i] = i18n.T(m.key)
	}
	return out
}

func syncModeOf(choice string) operations.Mode {
	for _, m := range syncModes {
		if i18n.Matches(m.key, choice) {
			return m.mode
		}
	}
	return ""
}

func (a *workspaceState) normalizeSyncChoice() {
	for _, m := range syncModes {
		if i18n.Matches(m.key, a.syncChoice) {
			a.syncChoice = i18n.T(m.key)
			return
		}
	}
}

func (a *workspaceState) previewSync() {
	if a.busy || a.remoteDirectory() {
		return
	}
	if a.directoryOptions.Filter != "" || a.directoryOptions.CompareMode || a.directoryOptions.CompareTime || a.directoryOptions.Links == compare.LinkFollow {
		a.err = i18n.T("err.syncRules")
		a.bump()
		return
	}
	roots := a.directoryRoots
	mode := syncModeOf(a.syncChoice)
	a.job(func(ctx context.Context) {
		plan, err := operations.Preview(ctx, roots[0], roots[1], mode)
		a.publish(func() {
			a.busy = false
			if err != nil {
				a.err = err.Error()
				return
			}
			a.syncPlan = &plan
			a.message = i18n.T("sync.previewReady")
		})
	})
}

func (a *workspaceState) syncPreviewView() {
	plan := a.syncPlan
	ui.Row().Style(
		s.Height(38), s.Padding(0, 16), s.Gap(10), s.Align(s.Center),
		s.Background(palTokens.cardBg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
	).Children(func() {
		compactBtn(i18n.T("sync.back"), nil, btnSecondary, false).OnClick(func() {
			a.syncPlan = nil
			a.bump()
		})
		statusPill(i18n.TArgs("sync.pending", len(plan.Actions)), palTokens.diffFg, palTokens.diffBg)
		ui.Text(i18n.T("sync.backupNote")).Style(s.Grow(1), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		compactBtn(i18n.T("sync.execute"), nil, btnPrimary, a.busy || len(plan.Actions) == 0).OnClick(func() {
			a.confirmSync = true
			a.sync()
		})
	})
	if len(plan.Actions) == 0 {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), styleCenter, s.Gap(6)).Children(func() {
			ui.Icon(iconCheck).Style(s.Size(22, 22), s.TextColor(palTokens.successFg))
			ui.Text(i18n.T("sync.nothing")).Style(s.FontSize(15), s.FontWeight(s.Bold))
		})
		return
	}
	ui.List(plan.Actions, func(item operations.Action) string { return item.Kind + ":" + item.Path }, func(item operations.Action, _ ui.ListRow) {
		actionText := i18n.T(map[string]string{"copy": "sync.copy", "delete": "sync.delete", "create-directory": "sync.mkdir", "remove-directory": "sync.rmdir"}[item.Kind])
		fg, bg := palTokens.baseAccent, palTokens.baseBg
		if item.Kind == "delete" || item.Kind == "remove-directory" {
			fg, bg = palTokens.dangerFg, palTokens.dangerBg
		} else if item.Kind == "create-directory" {
			fg, bg = palTokens.successFg, palTokens.successBg
		}
		ui.Row().Style(
			s.Height(34), s.Padding(0, 16+scrollbarTrackWidth, 0, 16), s.Gap(12), s.Align(s.Center),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder.Alpha(0.4)),
		).Children(func() {
			ui.Row().Style(s.Width(80), s.Align(s.Center)).Children(func() {
				statusPill(actionText, fg, bg)
			})
			ui.Text(item.Path).TooltipTruncated().Style(s.Grow(1), s.MinWidth(0), s.FontWeight(s.Bold), s.FontSize(12), s.SingleLine(true))
			if item.To != "" {
				ui.Text("→").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				ui.Text(item.To).TooltipTruncated().Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			}
		})
	}).RowHeight(34).MoveAnimation(ui.Animation{Duration: 160 * time.Millisecond}).Style(s.Grow(1), s.Width(s.Fill))
}

func (a *workspaceState) undoSync() {
	if a.busy || a.lastJournal == "" || a.syncRolledBack {
		return
	}
	journal := a.lastJournal
	roots := a.directoryRoots
	a.job(func(ctx context.Context) {
		_, err := operations.Restore(ctx, journal)
		a.publish(func() {
			a.busy = false
			if err != nil {
				a.err = err.Error()
				return
			}
			a.syncRolledBack = true
			a.directoryNote = i18n.T("sync.undone")
			if roots[0] != "" {
				a.loadDirectory(roots)
			} else {
				a.message = a.directoryNote
				a.directoryNote = ""
			}
		})
	})
}

func (a *workspaceState) executeSync() {
	if a.busy || a.syncPlan == nil {
		return
	}
	plan := *a.syncPlan
	backup := a.backupDir
	if backup == "" {
		a.err = i18n.T("err.noBackupDir")
		a.bump()
		return
	}
	a.syncGen++
	runBackup := filepath.Join(backup, fmt.Sprintf("run-%d-%d", time.Now().UnixNano(), a.syncGen))
	a.job(func(ctx context.Context) {
		report, err := operations.Execute(ctx, plan, runBackup)
		a.publish(func() {
			a.busy = false
			a.lastJournal = report.Journal
			if err != nil {
				a.syncRolledBack = report.RolledBack
				if report.RolledBack {
					a.err = i18n.TArgs("sync.stoppedRolledBack", err, len(report.Undone))
					a.directoryNote = a.err
				} else {
					a.err = i18n.TArgs("sync.stoppedPartial", err, len(report.Completed), report.Journal)
				}
				a.loadDirectory(a.directoryRoots)
				return
			}
			a.syncRolledBack = false
			a.message = i18n.TArgs("sync.done", len(report.Completed), report.Journal)
			a.loadDirectory(a.directoryRoots)
		})
	})
}

func (a *workspaceState) previewDirMerge() {
	if a.busy || a.remoteDirectory() {
		return
	}
	roots := a.directoryRoots
	if roots[0] == "" || roots[1] == "" {
		return
	}
	a.job(func(ctx context.Context) {
		decisions, err := dirmerge.Two(ctx, roots[0], roots[1])
		a.publish(func() {
			a.busy = false
			if err != nil {
				a.err = err.Error()
				return
			}
			a.dirMergeDecisions = decisions
			a.message = i18n.TArgs("dirmerge.previewDone", len(decisions))
		})
	})
}

func (a *workspaceState) dirMergePreviewView() {
	decisions := a.dirMergeDecisions
	conflicts := 0
	for _, d := range decisions {
		if d.Kind == dirmerge.KindConflict {
			conflicts++
		}
	}
	ui.Row().Style(
		s.Height(38), s.Padding(0, 16), s.Gap(10), s.Align(s.Center),
		s.Background(palTokens.cardBg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
	).Children(func() {
		compactBtn(i18n.T("sync.back"), nil, btnSecondary, false).OnClick(func() {
			a.dirMergeDecisions = nil
			a.bump()
		})
		statusPill(i18n.TArgs("dirmerge.items", len(decisions)), palTokens.baseAccent, palTokens.baseBg)
		if conflicts > 0 {
			statusPill(i18n.TArgs("dirmerge.conflicts", conflicts), palTokens.dangerFg, palTokens.dangerBg)
		} else {
			statusPill(i18n.T("dirmerge.clean"), palTokens.successFg, palTokens.successBg)
		}
		ui.Box().Style(s.Grow(1))
	})
	if len(decisions) == 0 {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), styleCenter, s.Gap(6)).Children(func() {
			ui.Icon(iconCheck).Style(s.Size(22, 22), s.TextColor(palTokens.successFg))
			ui.Text(i18n.T("dirmerge.empty")).Style(s.FontSize(15), s.FontWeight(s.Bold))
		})
		return
	}
	ui.List(decisions, func(item dirmerge.Decision) string { return item.Path }, func(item dirmerge.Decision, row ui.ListRow) {
		fg, bg := palTokens.baseAccent, palTokens.baseBg
		switch item.Kind {
		case dirmerge.KindConflict:
			fg, bg = palTokens.dangerFg, palTokens.dangerBg
		case dirmerge.KindLeft:
			fg, bg = palTokens.leftAccent, palTokens.leftBg
		case dirmerge.KindRight:
			fg, bg = palTokens.rightAccent, palTokens.rightBg
		case dirmerge.KindDelete:
			fg, bg = palTokens.dangerFg, palTokens.dangerBg
		case dirmerge.KindMerged:
			fg, bg = palTokens.successFg, palTokens.successBg
		}
		ui.Row().Style(
			s.Height(34), s.Padding(0, 14+scrollbarTrackWidth, 0, 14), s.Gap(10), s.Align(s.Center),
			s.Background(func() s.Color {
				if row.Index()%2 == 1 {
					return palTokens.subtleSurface.Alpha(0.35)
				}
				return s.Transparent
			}),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder.Alpha(0.5)),
		).Children(func() {
			statusPill(i18n.T("dirmerge.kind."+item.Kind), fg, bg)
			ui.Text(item.Path).TooltipTruncated().Style(s.FontSize(12), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			if reason := dirMergeReason(item.Reason); reason != "" {
				ui.Text(reason).Style(s.FontSize(11), s.TextColor(palTokens.dangerFg), s.SingleLine(true))
			}
		})
	}).RowHeight(34).MoveAnimation(ui.Animation{Duration: 160 * time.Millisecond}).Style(s.Grow(1), s.Width(s.Fill))
}

func dirMergeReason(reason string) string {
	switch reason {
	case "binary conflict":
		return i18n.T("dirmerge.reason.binary")
	case "delete/modify conflict":
		return i18n.T("dirmerge.reason.deleteModify")
	}
	return reason
}

func (a *workspaceState) remoteDirectory() bool {
	return remote.IsURL(a.directoryRoots[0]) || remote.IsURL(a.directoryRoots[1])
}

func openSource(ctx context.Context, p string, auth remoteAuth) (compare.Source, func(), error) {
	if !remote.IsURL(p) {
		return compare.LocalSource(p), func() {}, nil
	}
	store, dir, err := remote.ParseDirURL(p)
	if err != nil {
		return nil, nil, err
	}
	auth.apply(p, store)
	conn, err := remote.Connect(ctx, store)
	if err != nil {
		return nil, nil, &remoteInputError{raw: p, err: err}
	}
	return taggedSource{Source: compare.RemoteSource(conn, dir), raw: p}, func() { conn.Close() }, nil
}

type taggedSource struct {
	compare.Source
	raw string
}

func (t taggedSource) Scan(ctx context.Context, opt compare.ScanOptions) (map[string]*compare.Metadata, error) {
	m, err := t.Source.Scan(ctx, opt)
	if err != nil && !errors.Is(err, context.Canceled) {
		return nil, &remoteInputError{raw: t.raw, err: err}
	}
	return m, err
}
