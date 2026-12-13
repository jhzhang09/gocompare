package native

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"gocompare/internal/i18n"
	"gocompare/internal/table"
)

func (a *workspaceState) loadTable() {
	paths := a.paths
	a.tableGen++
	gen := a.tableGen
	auth := a.takeURLPasswords()
	a.job(func(ctx context.Context) {
		leftData, err := readInputBytes(ctx, paths[0], 32<<20, auth)
		var rightData []byte
		if err == nil {
			rightData, err = readInputBytes(ctx, paths[1], 32<<20, auth)
		}
		var leftSheets, rightSheets []table.Sheet
		var diffs []table.Diff
		if err == nil {
			leftSheets, err = table.ParseFile(paths[0], leftData)
		}
		if err == nil {
			rightSheets, err = table.ParseFile(paths[1], rightData)
		}
		if err == nil {
			diffs = table.CompareSheets(leftSheets, rightSheets, table.Options{})
		}
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		a.publish(func() {
			if gen != a.tableGen {
				return
			}
			a.busy = false
			if err != nil {
				if !a.handleRemoteError(err, a.load) {
					a.err = err.Error()
				}
				a.clearTable()
				return
			}
			a.tableSheets = [2][]table.Sheet{leftSheets, rightSheets}
			a.tableDiffs = diffs
			a.tableReady = true
			a.tableSelectedSheet = ""
			a.tablePage = 0
			a.err = ""
			if len(diffs) == 0 {
				a.message = i18n.T("table.same")
			} else {
				a.message = i18n.TArgs("table.diffCount", len(diffs))
			}
		})
	})
}

func readTableFile(path string) ([]byte, error) {
	return readInputBytes(context.Background(), path, 32<<20, remoteAuth{})
}

func (a *workspaceState) clearTable() {
	a.tableSheets = [2][]table.Sheet{}
	a.tableDiffs = nil
	a.tableReady = false
	a.tableSelectedSheet = ""
	a.tablePage = 0
}

type tableSheetTab struct {
	name      string
	diffCount int
	isLeft    bool
	isRight   bool
}

func collectSheetTabs(sheets [2][]table.Sheet, diffs []table.Diff) []tableSheetTab {
	var tabs []tableSheetTab
	idxMap := make(map[string]int)

	for _, s := range sheets[0] {
		idxMap[s.Name] = len(tabs)
		tabs = append(tabs, tableSheetTab{name: s.Name, isLeft: true})
	}
	for _, s := range sheets[1] {
		if idx, ok := idxMap[s.Name]; ok {
			tabs[idx].isRight = true
		} else {
			idxMap[s.Name] = len(tabs)
			tabs = append(tabs, tableSheetTab{name: s.Name, isRight: true})
		}
	}
	for _, d := range diffs {
		if idx, ok := idxMap[d.Sheet]; ok {
			tabs[idx].diffCount++
		}
	}
	return tabs
}

func formatCellCoord(key string, col int) string {
	rowIdx, err := strconv.Atoi(key)
	colLetter := table.ColLetter(col)
	if err == nil {
		rowNum := rowIdx + 1
		colNum := col + 1
		ref := fmt.Sprintf("%s%d", colLetter, rowNum)
		return i18n.TArgs("table.cellCoord", ref, rowNum, colNum)
	}
	return i18n.TArgs("table.cellKey", displayKey(key), col+1, colLetter)
}

func (a *workspaceState) tableView() {
	ui.Dynamic(func() {
		_ = a.rev.Get()
		a.tableViewContent()
	})
}

func (a *workspaceState) tableViewContent() {
	ui.Row().Style(styleSubHeaderRow).Children(func() {
		ui.Icon(iconTable).Style(s.Size(13, 13), s.TextColor(palTokens.baseAccent))
		ui.Text(i18n.T("mode.table")).Style(s.FontSize(11), s.FontWeight(s.Bold))
		if a.tableReady {
			if len(a.tableDiffs) == 0 {
				statusPill(i18n.T("table.same"), palTokens.sameFg, palTokens.sameBg)
			} else {
				statusPill(i18n.TArgs("table.diffCount", len(a.tableDiffs)), palTokens.diffFg, palTokens.diffBg)
			}
		}
	})

	if !a.tableReady {
		if a.err == "" {
			a.modeEmptyView(kindTable)
		}
		return
	}

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(14, 16+scrollbarTrackWidth, 14, 16), s.Gap(12), s.Overflow(s.Scroll)).Children(func() {
		// 状态概览卡片
		ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(12), s.Align(s.Center), styleCard).Children(func() {
			ui.Text(i18n.TArgs("table.sheetCount", len(a.tableSheets[0]), len(a.tableSheets[1]))).Style(s.FontSize(12))
			ui.Box().Style(s.Grow(1))
			if len(a.tableDiffs) == 0 {
				ui.Text(i18n.T("table.same")).Style(s.FontSize(12), s.TextColor(palTokens.sameFg), s.FontWeight(s.Bold))
			} else {
				ui.Text(i18n.TArgs("table.diffCount", len(a.tableDiffs))).Style(s.FontSize(12), s.TextColor(palTokens.diffFg), s.FontWeight(s.Bold))
			}
		})

		// 工作表标签栏（若存在多张工作表）
		tabs := collectSheetTabs(a.tableSheets, a.tableDiffs)
		if len(tabs) > 1 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
				allActive := a.tableSelectedSheet == ""
				allBg, allBorder, allFg := palTokens.cardBg, palTokens.cardBorder, s.Palette.Text
				if allActive {
					allBg, allBorder, allFg = palTokens.baseAccent, palTokens.baseAccent, s.Palette.AccentText
				}
				ui.Row().Style(s.Padding(4, 10), s.Radius(6), s.Align(s.Center), s.Background(allBg), borderAttr(1, allBorder), s.Cursor(s.CursorPointer)).OnClick(func() {
					a.tableSelectedSheet = ""
					a.tablePage = 0
					a.bump()
				}).Children(func() {
					ui.Text(i18n.TArgs("table.allSheets", len(a.tableDiffs))).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(allFg))
				})

				for _, tab := range tabs {
					tabName := tab.name
					isActive := a.tableSelectedSheet == tabName
					tabBg, tabBorder, tabFg := palTokens.cardBg, palTokens.cardBorder, s.Palette.Text
					if isActive {
						tabBg, tabBorder, tabFg = palTokens.baseAccent, palTokens.baseAccent, s.Palette.AccentText
					}
					tabItem := tab
					ui.Row().Style(s.Padding(4, 10), s.Gap(6), s.Radius(6), s.Align(s.Center), s.Background(tabBg), borderAttr(1, tabBorder), s.Cursor(s.CursorPointer)).OnClick(func() {
						a.tableSelectedSheet = tabName
						a.tablePage = 0
						a.bump()
					}).Children(func() {
						ui.Text(tabName).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(tabFg))
						if tabItem.diffCount == 0 {
							statusPill(i18n.T("table.sheetNoDiff"), palTokens.sameFg, palTokens.sameBg)
						} else {
							statusPill(strconv.Itoa(tabItem.diffCount), palTokens.diffFg, palTokens.diffBg)
						}
					})
				}
			})
		}

		// 过滤当前选中工作表的差异
		var filtered []table.Diff
		for _, d := range a.tableDiffs {
			if a.tableSelectedSheet == "" || d.Sheet == a.tableSelectedSheet {
				filtered = append(filtered, d)
			}
		}

		totalCount := len(filtered)
		start, end, totalPages := pageRange(&a.tablePage, totalCount, 50)

		if totalCount > 0 {
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), styleCard).Children(func() {
				ui.Row().Style(s.Width(s.Fill)).Children(func() {
					ui.Text(i18n.T("table.details")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
					ui.Box().Style(s.Grow(1))
					if totalPages > 1 {
						ui.Text(i18n.TArgs("table.pageInfo", a.tablePage+1, totalPages, totalCount)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					}
				})

				for i := start; i < end; i++ {
					a.renderDiffCard(filtered[i])
				}

				a.renderPageNav(&a.tablePage, totalPages)
			})
		}
	})
}

func pageRange(page *int, totalCount, pageSize int) (start, end, totalPages int) {
	totalPages = max((totalCount+pageSize-1)/pageSize, 1)
	if *page >= totalPages {
		*page = totalPages - 1
	}
	if *page < 0 {
		*page = 0
	}
	start = *page * pageSize
	end = min(start+pageSize, totalCount)
	return start, end, totalPages
}

func (a *workspaceState) renderPageNav(page *int, totalPages int) {
	if totalPages <= 1 {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Padding(4, 0), s.Gap(8)).Children(func() {
		ui.Box().Style(s.Grow(1))
		if *page > 0 {
			compactBtn(i18n.T("table.pagePrev"), nil, btnSecondary, false).OnClick(func() {
				*page--
				a.bump()
			})
		}
		if *page < totalPages-1 {
			compactBtn(i18n.T("table.pageNext"), nil, btnSecondary, false).OnClick(func() {
				*page++
				a.bump()
			})
		}
	})
}

func (a *workspaceState) renderDiffCard(d table.Diff) {
	tagBg, tagFg := palTokens.diffBg, palTokens.diffFg
	ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(6), s.Radius(6), s.Background(palTokens.subtleSurface), borderAttr(1, palTokens.cardBorder)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			statusPill(d.Sheet, palTokens.baseAccent, palTokens.baseBg)
			if d.Kind == "changed" {
				statusPill(formatCellCoord(d.Key, d.Column), tagFg, tagBg)
			} else {
				statusPill(i18n.T("table.kind."+d.Kind), tagFg, tagBg)
			}
		})

		switch d.Kind {
		case "changed":
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				vals := [2]string{d.Left, d.Right}
				bgs := [2]s.Color{palTokens.leftBg, palTokens.rightBg}
				accents := [2]s.Color{palTokens.leftAccent, palTokens.rightAccent}
				for side := 0; side < 2; side++ {
					if side == 1 {
						ui.Column().Style(s.Shrink(0), s.Padding(10, 2)).Children(func() {
							ui.Text("≠").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(palTokens.diffFg))
						})
					}
					v := vals[side]
					ui.Column().Style(s.Grow(1), s.Basis(0), s.Padding(6, 8), s.Radius(4), s.Background(bgs[side]), borderAttr(1, accents[side].Alpha(0.20))).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() { sideBadge(side) })
						if v == "" {
							ui.Text(i18n.T("table.valEmpty")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						} else {
							ui.Text(v).Style(s.FontSize(11), s.TextColor(s.Palette.Text))
						}
					})
				}
			})
		case "sheet_left_only":
			ui.Text(i18n.T("table.sheetMissingRight")).Style(s.FontSize(11), s.TextColor(palTokens.leftAccent))
		case "sheet_right_only":
			ui.Text(i18n.T("table.sheetMissingLeft")).Style(s.FontSize(11), s.TextColor(palTokens.rightAccent))
		default:
			ui.Text(displayKey(d.Key)).Style(s.FontSize(11), s.TextColor(s.Palette.Text))
		}
	})
}

// displayKey 把复合键内部的 \x1f 分隔符换成可读的逗号。
func displayKey(key string) string {
	return strings.ReplaceAll(key, "\x1f", ", ")
}
