package native

import (
	"bufio"
	"context"
	"errors"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"gocompare/internal/i18n"
	"gocompare/internal/pever"
	"gocompare/internal/regfile"
)

// versionResult 是一次 PE 版本或 .reg 文本比较的结果。kind 为 pe 或 reg。
type versionResult struct {
	kind        string
	left, right string
	leftPE      pever.Info
	rightPE     pever.Info
	diffs       []string
	regDiffs    []regfile.DiffEntry
}

// loadVersion 在后台读取两侧文件。两侧都以注册表头开始时比较 .reg 文本，否则读取 PE 的版本与元数据。
// 不访问实时注册表。失败时清掉上一次的版本和差异，不交给文本比较。
func (a *workspaceState) loadVersion() {
	paths := a.paths
	a.infoGen++
	gen := a.infoGen
	auth := a.takeURLPasswords()
	a.job(func(ctx context.Context) {
		left, err := readInputBytes(ctx, paths[0], 128<<20, auth)
		var right []byte
		if err == nil {
			right, err = readInputBytes(ctx, paths[1], 128<<20, auth)
		}
		var result versionResult
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		if err == nil {
			result, err = compareVersionBytes(left, right)
		}
		a.publish(func() {
			if gen != a.infoGen {
				return
			}
			a.busy = false
			if err != nil {
				if !a.handleRemoteError(err, a.load) {
					a.err = err.Error()
				}
				a.clearVersion()
				return
			}
			a.infoKind = result.kind
			a.infoLeft = result.left
			a.infoRight = result.right
			a.infoLeftPE = result.leftPE
			a.infoRightPE = result.rightPE
			a.infoDiffs = result.diffs
			a.infoRegDiffs = result.regDiffs
			a.infoRegPage = 0
			a.infoReady = true
			a.err = ""
			a.message = i18n.T("version.loaded")
		})
	})
}

func (a *workspaceState) clearVersion() {
	a.infoKind = ""
	a.infoLeft = ""
	a.infoRight = ""
	a.infoLeftPE = pever.Info{}
	a.infoRightPE = pever.Info{}
	a.infoDiffs = nil
	a.infoRegDiffs = nil
	a.infoRegPage = 0
	a.infoReady = false
}

// versionView 只展示已经读到的 FileVersion 或 .reg 差异。实时注册表不在这里读取。
func (a *workspaceState) versionView() {
	ui.Dynamic(func() {
		_ = a.rev.Get()
		ui.Row().Style(styleSubHeaderRow).Children(func() {
			ui.Icon(iconVersionReg).Style(s.Size(13, 13), s.TextColor(palTokens.baseAccent))
			ui.Text(i18n.T("version.header")).Style(s.FontSize(11), s.FontWeight(s.Bold))
			statusPill(i18n.T("version.noLive"), palTokens.sameFg, palTokens.sameBg)
		})

		if !a.infoReady {
			if a.err == "" {
				a.modeEmptyView(kindVersion)
			}
			return
		}

		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(14, 16+scrollbarTrackWidth, 14, 16), s.Gap(12), s.Overflow(s.Scroll)).Children(func() {
			if a.infoKind == "pe" {
				same := a.infoLeft == a.infoRight
				note := i18n.T("version.different")
				fg, bg := palTokens.diffFg, palTokens.diffBg
				if same {
					note = i18n.T("version.same")
					fg, bg = palTokens.successFg, palTokens.successBg
				}
				ui.Row().Style(s.Padding(8, 12), s.Gap(8), s.Radius(6), s.Align(s.Center), s.Background(bg)).Children(func() {
					ui.Icon(iconCheck).Style(s.Size(14, 14), s.TextColor(fg))
					ui.Text(note).Style(s.FontWeight(s.Bold), s.FontSize(12), s.TextColor(fg))
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
					verKeys := [2]string{"version.left", "version.right"}
					verVals := [2]string{a.infoLeft, a.infoRight}
					peVals := [2]pever.Info{a.infoLeftPE, a.infoRightPE}
					for side := 0; side < 2; side++ {
						self, other := peVals[side], peVals[1-side]
						ui.Column().Style(s.Grow(1), s.Basis(0), s.Padding(14, 16), s.Gap(8), styleCard).Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								sideBadge(side)
								if self.Architecture != "" {
									statusPill(self.Architecture, palTokens.baseAccent, palTokens.baseBg)
								}
							})
							ui.Text(i18n.TArgs(verKeys[side], verVals[side])).Style(s.FontSize(14), s.FontWeight(s.Bold))
							a.peMetaRows(self, other)
						})
					}
				})
				return
			}

			if len(a.infoDiffs) == 0 {
				ui.Row().Style(s.Padding(10, 14), s.Gap(8), s.Radius(6), s.Align(s.Center), s.Background(palTokens.successBg)).Children(func() {
					ui.Icon(iconCheck).Style(s.Size(14, 14), s.TextColor(palTokens.successFg))
					ui.Text(i18n.T("version.regSame")).Style(s.FontWeight(s.Bold), s.FontSize(13), s.TextColor(palTokens.successFg))
				})
				return
			}

			totalCount := len(a.infoDiffs)
			start, end, totalPages := pageRange(&a.infoRegPage, totalCount, 50)

			ui.Column().Style(s.Width(s.Fill), s.Padding(12, 14), s.Gap(6), styleCard).Children(func() {
				if totalPages > 1 {
					ui.Row().Style(s.Width(s.Fill)).Children(func() {
						ui.Box().Style(s.Grow(1))
						ui.Text(i18n.TArgs("table.pageInfo", a.infoRegPage+1, totalPages, totalCount)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					})
				}
				for i := start; i < end; i++ {
					line := a.infoDiffs[i]
					kind := ""
					if i < len(a.infoRegDiffs) {
						kind = a.infoRegDiffs[i].Kind
					}
					ui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(6), s.Radius(5), s.Align(s.Center), s.Background(palTokens.diffBg)).Children(func() {
						ui.Icon(iconAlert).Style(s.Size(13, 13), s.TextColor(palTokens.diffFg))
						ui.Text(i18n.TArgs("version.diffLine", line)).Style(s.Grow(1), s.FontSize(12), s.TextColor(palTokens.diffFg))
						if kind != "" {
							kFg, kBg := palTokens.diffFg, palTokens.cardBg
							if kind == "left_only" {
								kFg, kBg = palTokens.leftAccent, palTokens.leftBg
							} else if kind == "right_only" {
								kFg, kBg = palTokens.rightAccent, palTokens.rightBg
							}
							statusPill(i18n.T("version.kind."+kind), kFg, kBg)
						}
					})
				}
				a.renderPageNav(&a.infoRegPage, totalPages)
			})
		})
	})
}

func (a *workspaceState) peMetaRows(self, other pever.Info) {
	if self.Architecture != "" || other.Architecture != "" {
		a.mediaFieldRow(i18n.TArgs("version.arch", self.Architecture), self.Architecture != other.Architecture)
	}
	if self.ProductName != "" || other.ProductName != "" {
		a.mediaFieldRow(i18n.TArgs("version.productName", self.ProductName), self.ProductName != other.ProductName)
	}
	if self.FileDescription != "" || other.FileDescription != "" {
		a.mediaFieldRow(i18n.TArgs("version.fileDesc", self.FileDescription), self.FileDescription != other.FileDescription)
	}
	if self.CompanyName != "" || other.CompanyName != "" {
		a.mediaFieldRow(i18n.TArgs("version.company", self.CompanyName), self.CompanyName != other.CompanyName)
	}
	if self.LegalCopyright != "" || other.LegalCopyright != "" {
		a.mediaFieldRow(i18n.TArgs("version.copyright", self.LegalCopyright), self.LegalCopyright != other.LegalCopyright)
	}
	if self.SHA256 != "" || other.SHA256 != "" {
		a.mediaFieldRow(i18n.TArgs("version.sha256", self.SHA256, self.Size), self.SHA256 != other.SHA256 || self.Size != other.Size)
	}
}

func compareVersionBytes(left, right []byte) (versionResult, error) {
	leftText, leftErr := regfile.Decode(left)
	rightText, rightErr := regfile.Decode(right)
	leftReg := leftErr == nil && looksLikeRegistry(leftText)
	rightReg := rightErr == nil && looksLikeRegistry(rightText)
	if leftReg || rightReg {
		if !leftReg || !rightReg {
			return versionResult{}, errors.New(i18n.T("version.mixed"))
		}
		lv, err := regfile.Parse(leftText)
		if err != nil {
			return versionResult{}, err
		}
		rv, err := regfile.Parse(rightText)
		if err != nil {
			return versionResult{}, err
		}
		details := regfile.DiffDetails(lv, rv)
		diffs := make([]string, len(details))
		for i, d := range details {
			diffs[i] = d.Path
		}
		return versionResult{kind: "reg", diffs: diffs, regDiffs: details}, nil
	}
	lInfo, err := pever.Inspect(left)
	if err != nil {
		return versionResult{}, err
	}
	rInfo, err := pever.Inspect(right)
	if err != nil {
		return versionResult{}, err
	}
	return versionResult{
		kind:    "pe",
		left:    lInfo.FileVersion,
		right:   rInfo.FileVersion,
		leftPE:  lInfo,
		rightPE: rInfo,
	}, nil
}

// looksLikeRegistry 只看第一条实质内容是否为合法 .reg 头（5.00 或 REGEDIT4），用来选择比较器。它不读取注册表。
func looksLikeRegistry(text string) bool {
	s := bufio.NewScanner(strings.NewReader(text))
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, ";") {
			continue
		}
		return regfile.IsHeader(line)
	}
	return false
}
