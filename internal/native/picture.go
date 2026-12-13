package native

import (
	"context"
	"fmt"
	"image"
	"image/color"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"gocompare/internal/i18n"
	"gocompare/internal/picture"
)

// pictureCanvasScale 把每个源像素放大成整数倍方块，测试在方块中心取样。
const pictureCanvasScale = 20

// pictureTinyLimit 以内的图片默认用像素网格显示，否则单个像素几乎看不见。
const pictureTinyLimit = 32

const (
	pictureSide = iota
	pictureOverlay
	pictureDifference
	pictureTolerance
	pictureReplace
	pictureCompare
)

// pictureFlip 是单侧图片的翻转状态。翻转与显示模式正交：先翻转，再按并排、叠加、差值等模式比较，
// 差异统计也基于翻转后的图片，用来检查一张图是否是另一张的镜像。
type pictureFlip struct {
	H bool
	V bool
}

// 缩放模式：适应窗口只缩小不放大；像素网格按 pictureCanvasScale 放大，用于极小图片。
const (
	pictureZoomFit = iota
	pictureZoom100
	pictureZoom200
	pictureZoomGrid
)

// pictureReplaceColor 是替换颜色模式的高亮色，选用自然图片里少见的品红。
var pictureReplaceColor = color.RGBA{R: 255, B: 255, A: 255}

// loadPictures 在后台解码两张图。失败时清空画布，不把内容交给文本比较。
func (a *workspaceState) loadPictures() {
	paths := a.paths
	a.pictureGen++
	gen := a.pictureGen
	auth := a.takeURLPasswords()
	a.job(func(ctx context.Context) {
		leftPath, leftClean, err := openInputTemp(ctx, paths[0], 128<<20, auth)
		defer leftClean()
		var left image.Image
		if err == nil {
			left, err = picture.Open(leftPath)
		}
		var right image.Image
		if err == nil {
			var rightPath string
			var rightClean func()
			rightPath, rightClean, err = openInputTemp(ctx, paths[1], 128<<20, auth)
			defer rightClean()
			if err == nil {
				right, err = picture.Open(rightPath)
			}
		}
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		a.publish(func() {
			// 同一时刻只有一个后台任务，结束时总要释放 busy，过期结果只是不再采用。
			a.busy = false
			if gen != a.pictureGen {
				return
			}
			if err != nil {
				if !a.handleRemoteError(err, a.load) {
					a.err = err.Error()
				}
				a.clearPictures()
				return
			}
			a.pictureLeft = left
			a.pictureRight = right
			a.pictureMode = pictureSide
			a.pictureTol = 2
			a.pictureFlips = [2]pictureFlip{}
			a.pictureSliderPos = 50
			a.pictureZoom = pictureZoomFit
			if isTiny(left) && isTiny(right) {
				a.pictureZoom = pictureZoomGrid
			}
			a.err = ""
			a.message = i18n.T("picture.loaded")
			a.renderPicture()
		})
	})
}

func isTiny(img image.Image) bool {
	b := img.Bounds()
	return b.Dx() <= pictureTinyLimit && b.Dy() <= pictureTinyLimit
}

func (a *workspaceState) clearPictures() {
	a.pictureGen++
	a.pictureLeft = nil
	a.pictureRight = nil
	a.pictureResult = nil
	a.pictureBitmap = nil
	a.pictureSideBitmaps = [2]*ui.Bitmap{}
	a.pictureNote = ""
	a.pictureSummary = picture.Summary{}
	a.pictureFlips = [2]pictureFlip{}
	a.pictureSliderPos = 50
	a.pictureRerender = false
}

func (a *workspaceState) showPicture(mode int) {
	if a.pictureLeft == nil || a.pictureRight == nil {
		return
	}
	a.pictureMode = mode
	a.renderPicture()
	a.sync()
}

// setPictureTolerance 修改容差。容差影响统计、容差图和替换颜色，所以总是重算。
func (a *workspaceState) setPictureTolerance(tol uint8) {
	if a.pictureLeft == nil || a.pictureRight == nil {
		return
	}
	a.pictureTol = tol
	a.renderPicture()
	a.sync()
}

// toggleFlip 切换一侧图片的水平或垂直翻转；再点一次恢复原方向。
func (a *workspaceState) toggleFlip(side int, vertical bool) {
	if a.pictureLeft == nil || a.pictureRight == nil {
		return
	}
	if vertical {
		a.pictureFlips[side].V = !a.pictureFlips[side].V
	} else {
		a.pictureFlips[side].H = !a.pictureFlips[side].H
	}
	a.renderPicture()
	a.sync()
}

func (a *workspaceState) showTolerance(tol uint8) {
	if a.pictureLeft == nil || a.pictureRight == nil {
		return
	}
	a.pictureMode = pictureTolerance
	a.setPictureTolerance(tol)
}

// renderPicture 在后台生成位图和差异统计，避免大图逐像素计算阻塞界面。
// 计算期间再次请求（例如拖动容差滑块）只记下需要重算，完成后按最新参数补算一次。
func (a *workspaceState) renderPicture() {
	left, right := a.pictureLeft, a.pictureRight
	if left == nil || right == nil {
		return
	}
	if a.busy {
		a.pictureRerender = true
		return
	}
	a.pictureRerender = false
	mode, tol, flips := a.pictureMode, a.pictureTol, a.pictureFlips
	a.pictureGen++
	gen := a.pictureGen
	a.job(func(ctx context.Context) {
		fLeft := applyFlip(left, flips[0])
		fRight := applyFlip(right, flips[1])
		out, note, summary := buildPicture(fLeft, fRight, mode, tol)
		a.publish(func() {
			a.busy = false
			if gen != a.pictureGen {
				return
			}
			a.pictureResult = out
			a.pictureNote = note
			a.pictureSummary = summary
			if a.pictureBitmap == nil {
				a.pictureBitmap = ui.NewBitmap(out).Pixelated()
			} else {
				a.pictureBitmap.Update(out)
			}
			for i, sideImg := range []image.Image{fLeft, fRight} {
				if a.pictureSideBitmaps[i] == nil {
					a.pictureSideBitmaps[i] = ui.NewBitmap(sideImg).Pixelated()
				} else {
					a.pictureSideBitmaps[i].Update(sideImg)
				}
			}
			if a.pictureRerender {
				a.renderPicture()
			}
		})
	})
}

func applyFlip(img image.Image, f pictureFlip) image.Image {
	if f.H {
		img = picture.FlipH(img)
	}
	if f.V {
		img = picture.FlipV(img)
	}
	return img
}

// buildPicture 按模式生成画布，并返回说明文案的 i18n 键和差异统计。输入是已按各侧状态翻转后的图片。
// 替换颜色把处理后的左图与右图并排，方便核对去背景后的内容。
func buildPicture(left, right image.Image, mode int, tol uint8) (*image.RGBA, string, picture.Summary) {
	summary := picture.Summarize(left, right, tol)
	switch mode {
	case pictureOverlay:
		return picture.Overlay(left, right), "picture.modeOverlay", summary
	case pictureDifference:
		return picture.Difference(left, right), "picture.modeDifference", summary
	case pictureTolerance:
		note := "picture.outOfTolerance"
		if summary.SameSize && summary.Exceeding == 0 {
			note = "picture.withinTolerance"
		}
		return picture.ToleranceMap(left, right, tol), note, summary
	case pictureReplace:
		b := left.Bounds()
		from := left.At(b.Min.X, b.Min.Y)
		out := picture.SideBySide(
			picture.ReplaceColor(left, from, pictureReplaceColor, tol),
			picture.ReplaceColor(right, from, pictureReplaceColor, tol),
		)
		return out, "picture.modeReplace", summary
	case pictureCompare:
		return picture.SideBySide(left, right), "picture.modeSlider", summary
	default:
		return picture.SideBySide(left, right), "picture.modeSide", summary
	}
}

func (a *workspaceState) pictureView() {
	type toolbarKey struct {
		loaded bool
		mode   int
		zoom   int
		flips  [2]pictureFlip
		lang   i18n.Language
	}
	tbKey := ui.NewMemo(func() toolbarKey {
		_ = a.rev.Get()
		return toolbarKey{
			loaded: a.pictureLeft != nil && a.pictureRight != nil,
			mode:   a.pictureMode,
			zoom:   a.pictureZoom,
			flips:  a.pictureFlips,
			lang:   i18n.CurrentLanguage(),
		}
	})

	ui.Dynamic(func() {
		tk := tbKey.Get()
		isDisabled := func() bool { _ = a.rev.Get(); return a.busy || !tk.loaded }
		modeBtn := func(label string, active bool, fn func()) {
			toggleBtn(label, active, false).Disabled(isDisabled).OnClick(fn)
		}

		ui.Row().Style(
			s.Width(s.Fill), s.Wrap(true), s.MinHeight(38), s.Padding(5, 14), s.Gap(5), s.Align(s.Center),
			s.Background(palTokens.cardBg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
		).Children(func() {
			modeBtn(i18n.T("picture.modeSide"), tk.mode == pictureSide, func() { a.showPicture(pictureSide) })
			modeBtn(i18n.T("picture.modeSlider"), tk.mode == pictureCompare, func() { a.showPicture(pictureCompare) })
			modeBtn(i18n.T("picture.modeOverlay"), tk.mode == pictureOverlay, func() { a.showPicture(pictureOverlay) })
			modeBtn(i18n.T("picture.modeDifference"), tk.mode == pictureDifference, func() { a.showPicture(pictureDifference) })
			modeBtn(i18n.T("picture.modeTolerance"), tk.mode == pictureTolerance, func() { a.showPicture(pictureTolerance) })
			ui.Box().Style(styleDividerV)
			modeBtn(i18n.T("picture.modeReplace"), tk.mode == pictureReplace, func() { a.showPicture(pictureReplace) })
			if tk.loaded {
				ui.Box().Style(styleDividerV)
				modeBtn(i18n.T("picture.zoomFit"), tk.zoom == pictureZoomFit, func() { a.pictureZoom = pictureZoomFit; a.bump() })
				modeBtn(i18n.T("picture.zoom100"), tk.zoom == pictureZoom100, func() { a.pictureZoom = pictureZoom100; a.bump() })
				modeBtn(i18n.T("picture.zoom200"), tk.zoom == pictureZoom200, func() { a.pictureZoom = pictureZoom200; a.bump() })
				modeBtn(i18n.T("picture.zoomGrid"), tk.zoom == pictureZoomGrid, func() { a.pictureZoom = pictureZoomGrid; a.bump() })
				ui.Box().Style(styleDividerV)
				a.pictureFlipControls(false)
			}
		})
	})

	ui.Dynamic(func() {
		_ = a.rev.Get()
		loaded := a.pictureLeft != nil && a.pictureRight != nil
		disabled := a.busy || !loaded
		if loaded {
			a.pictureStatusRow(disabled)
		}
		if a.pictureBitmap == nil || a.pictureResult == nil {
			if a.err == "" {
				a.modeEmptyView(kindPicture)
			}
			return
		}
		a.pictureCanvas()
	})
}

// pictureStatusRow 显示容差滑块和缓存的差异统计；统计在后台随画布一起计算，绘制时不扫描像素。
func (a *workspaceState) pictureStatusRow(disabled bool) {
	ui.Row().Style(
		s.Width(s.Fill), s.Wrap(true), s.MinHeight(34), s.Padding(5, 14), s.Gap(8), s.Align(s.Center),
		s.Background(palTokens.subtleSurface), s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
	).Children(func() {
		ui.Text(i18n.TArgs("picture.toleranceValue", a.pictureTol)).Style(s.Shrink(0), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		ui.Slider(a.pictureTolSig, 0, 255).Label(i18n.T("picture.toleranceSlider")).Disabled(disabled).Style(s.Width(160), s.Shrink(0))
		ui.Box().Style(s.Grow(1))
		lb, rb := a.pictureLeft.Bounds(), a.pictureRight.Bounds()
		statusPill(fmt.Sprintf("%d×%d vs %d×%d px", lb.Dx(), lb.Dy(), rb.Dx(), rb.Dy()), palTokens.sameFg, palTokens.sameBg)
		sum := a.pictureSummary
		switch {
		case sum.Total == 0:
		case !sum.Found:
			key := "picture.identical"
			if a.pictureFlips != ([2]pictureFlip{}) {
				key = "picture.identicalFlipped"
			}
			statusPill(i18n.T(key), palTokens.successFg, palTokens.successBg)
		case !sum.SameSize:
			statusPill(i18n.T("picture.sizeMismatch"), palTokens.diffFg, palTokens.diffBg)
		default:
			statusPill(i18n.TArgs("picture.diffFound", sum.First.X, sum.First.Y), palTokens.diffFg, palTokens.diffBg)
		}
		if sum.Total > 0 && sum.Found {
			percent := float64(sum.Exceeding) * 100 / float64(sum.Total)
			statusPill(i18n.TArgs("picture.exceedCount", sum.Exceeding, percent), palTokens.diffFg, palTokens.diffBg)
		}
		if a.pictureNote != "" {
			fg, bg := palTokens.baseAccent, palTokens.baseBg
			switch a.pictureNote {
			case "picture.outOfTolerance":
				fg, bg = palTokens.diffFg, palTokens.diffBg
			case "picture.withinTolerance":
				fg, bg = palTokens.successFg, palTokens.successBg
			}
			statusPill(i18n.T(a.pictureNote), fg, bg)
		}
	})
}

func flipNote(f pictureFlip) string {
	switch {
	case f.H && f.V:
		return i18n.T("picture.flippedBoth")
	case f.H:
		return i18n.T("picture.flippedH")
	case f.V:
		return i18n.T("picture.flippedV")
	}
	return ""
}

func (a *workspaceState) pictureFlipControls(disabled bool) {
	for side := 0; side < 2; side++ {
		side := side
		ui.Row().Style(s.Gap(3), s.Shrink(0), s.Margin(0, 6, 0, 0), s.Align(s.Center)).Children(func() {
			sideBadge(side)
			for _, vertical := range []bool{false, true} {
				vertical := vertical
				active := a.pictureFlips[side].H
				textKey, labelKey := "picture.flipH", []string{"picture.flipLeftH", "picture.flipRightH"}[side]
				if vertical {
					active = a.pictureFlips[side].V
					textKey, labelKey = "picture.flipV", []string{"picture.flipLeftV", "picture.flipRightV"}[side]
				}
				toggleBtn(i18n.T(textKey), active, disabled).Label(i18n.T(labelKey)).OnClick(func() {
					a.toggleFlip(side, vertical)
				})
			}
		})
	}
}

func (a *workspaceState) pictureCanvas() {
	b := a.pictureResult.Bounds()
	bw, bh := float32(b.Dx()), float32(b.Dy())
	sideBySide := a.pictureMode == pictureSide || a.pictureMode == pictureReplace
	legend := func(width float32, side int, img image.Image) {
		row := ui.Row().Style(s.Gap(4), s.Align(s.Center))
		switch {
		case width > 0:
			row.Style(s.Width(width))
		case width == 0:
			row.Style(s.Grow(1), s.Basis(0))
		}
		row.Children(func() {
			sideBadge(side)
			ui.Text(i18n.T([]string{"picture.leftImage", "picture.rightImage"}[side])).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText))
			ui.Text(fmt.Sprintf("%d×%d px", img.Bounds().Dx(), img.Bounds().Dy())).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			if note := flipNote(a.pictureFlips[side]); note != "" {
				ui.Text(note).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(palTokens.baseAccent))
			}
		})
	}

	// 卷帘对比模式：使用 MyGo 1.0 原生 s.Direction(s.Stacked) + s.ClipInset GPU 裁剪实现
	if a.pictureMode == pictureCompare && a.pictureSideBitmaps[0] != nil && a.pictureSideBitmaps[1] != nil {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(12, 16), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Width(s.Fill)).Children(func() {
				legend(0, 0, a.pictureLeft)
				legend(0, 1, a.pictureRight)
			})
			var stage ui.Element
			updatePos := func(x float32) {
				if bounds := stage.Bounds(); bounds.W > 0 {
					pct := max(float32(0), min(float32(100), x*100/bounds.W))
					a.pictureSliderPos = pct
					a.pictureSliderSig.Set(pct)
				}
			}
			stage = ui.Box().Ref(&stage).Label(i18n.T("a11y.pictureCanvas")).Style(
				s.Grow(1), s.Width(s.Fill), s.Direction(s.Stacked), s.Overflow(s.Clip),
				s.Radius(8), borderAttr(1, palTokens.cardBorder), s.Cursor(s.CursorResizeEW),
			).OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerPress || (ev.Kind == ui.PointerMove && ev.Button == 0) {
					updatePos(ev.X)
				}
			}).DrawOver(func(p *ui.Painter, r ui.Rect) {
				if r.W <= 0 || r.H <= 0 {
					return
				}
				pct := a.pictureSliderSig.Peek()
				x := r.X + r.W*pct/100
				p.Fill(ui.Rect{X: x - 1, Y: r.Y, W: 2, H: r.H}, p.Theme().Accent, 0)
				handle := ui.Rect{X: x - 12, Y: r.Y + r.H/2 - 12, W: 24, H: 24}
				p.Fill(handle, p.Theme().Surface, 12)
				p.Border(handle, p.Theme().Accent, 1.5, 12)
			})
			ui.Effect(func() {
				_ = a.pictureSliderSig.Get()
				if stage.Valid() {
					stage.Repaint()
				}
			})
			stage.Children(func() {
				ui.Image(a.pictureSideBitmaps[1]).Fit(ui.Contain).Style(styleFill)
				ui.Box().Style(
					styleFill,
					s.ClipInset(func() s.Inset {
						return s.Inset{Right: 100 - a.pictureSliderSig.Get(), Percent: true}
					}),
				).Children(func() {
					ui.Image(a.pictureSideBitmaps[0]).Fit(ui.Contain).Style(styleFill)
				})
			})
		})
		return
	}

	if a.pictureZoom == pictureZoomFit {
		fit := ui.ScaleDown
		if bw <= 256 && bh <= 256 {
			fit = ui.Contain
		}
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(12, 16), s.Gap(6)).Children(func() {
			if sideBySide {
				ui.Row().Style(s.Width(s.Fill)).Children(func() {
					legend(0, 0, a.pictureLeft)
					legend(0, 1, a.pictureRight)
				})
			}
			ui.Image(a.pictureBitmap).Fit(fit).Label(i18n.T("a11y.pictureCanvas")).Style(s.Grow(1), s.Width(s.Fill))
		})
		return
	}

	scale := float32(1)
	switch a.pictureZoom {
	case pictureZoom200:
		scale = 2
	case pictureZoomGrid:
		scale = pictureCanvasScale
	}
	w, h := bw*scale, bh*scale
	ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Overflow(s.ScrollBoth)).Children(func() {
		ui.Column().Style(s.Padding(12, 16+scrollbarTrackWidth, 12+scrollbarTrackWidth, 16), s.Gap(6), s.AlignSelf(s.Start)).Children(func() {
			if sideBySide {
				lw := float32(a.pictureLeft.Bounds().Dx()) * scale
				rw := float32(a.pictureRight.Bounds().Dx()) * scale
				if lw >= 120 {
					ui.Row().Style(s.Width(w)).Children(func() {
						legend(lw, 0, a.pictureLeft)
						legend(rw, 1, a.pictureRight)
					})
				} else {
					ui.Row().Style(s.Gap(12)).Children(func() {
						legend(-1, 0, a.pictureLeft)
						legend(-1, 1, a.pictureRight)
					})
				}
			}
			ui.Image(a.pictureBitmap).Label(i18n.T("a11y.pictureCanvas")).Style(s.Size(s.Px(w), s.Px(h)), s.MaxWidth(w), s.MaxHeight(h), s.AlignSelf(s.Start))
		})
	})
}
