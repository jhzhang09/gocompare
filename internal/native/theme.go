package native

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	paletteClassic  = "classic"
	paletteEmerald  = "emerald"
	paletteViolet   = "violet"
	paletteGraphite = "graphite"
	paletteAmber    = "amber"
)

var paletteKeys = []string{paletteClassic, paletteEmerald, paletteViolet, paletteGraphite, paletteAmber}

func paletteIndexOf(name string) int {
	for i, k := range paletteKeys {
		if k == name {
			return i
		}
	}
	return 0
}

func paletteNameOf(idx int) string {
	if idx >= 0 && idx < len(paletteKeys) {
		return paletteKeys[idx]
	}
	return paletteClassic
}

// palettePreviewColor 返回各主题预设在设置面板中的代表色圆点。
func palettePreviewColor(idx int) s.Color {
	colors := map[string]string{
		paletteEmerald:  "#059669",
		paletteViolet:   "#6366f1",
		paletteGraphite: "#52525b",
		paletteAmber:    "#d97706",
	}
	if hex, ok := colors[paletteNameOf(idx)]; ok {
		return s.Hex(hex)
	}
	return s.Hex("#2563eb")
}

type presetSpec struct {
	bg, surf, hover, press, border, text, muted, accent, accentText string
	hoverMixWhite                                                   bool
	hoverMix, pressMix                                              float32
}

var darkPresets = map[string]presetSpec{
	paletteEmerald:  {"#0c1713", "#13241e", "#1b322a", "#234036", "#254238", "#ecfdf5", "#8fb8a8", "#10b981", "#062118", true, 0.14, 0.14},
	paletteViolet:   {"#11101d", "#1a182b", "#24223a", "#2e2b49", "#322f4f", "#f5f3ff", "#a5a1c2", "#818cf8", "#131126", true, 0.14, 0.14},
	paletteGraphite: {"#121214", "#1c1c1f", "#27272a", "#323236", "#323238", "#f4f4f5", "#a1a1aa", "#d4d4d8", "#18181b", true, 0.20, 0.15},
	paletteAmber:    {"#171410", "#221e18", "#2e2820", "#3a3228", "#3d352a", "#f7f2e8", "#b5a895", "#f59e0b", "#1f1608", true, 0.14, 0.14},
	paletteClassic:  {"#0f172a", "#1e293b", "#283548", "#334155", "#334155", "#f8fafc", "#94a3b8", "#3b82f6", "#ffffff", true, 0.14, 0.14},
}

var lightPresets = map[string]presetSpec{
	paletteEmerald:  {"#f4f9f6", "#ffffff", "#eaf3ee", "#dbe9e1", "#d5e6dd", "#0f291e", "#527364", "#059669", "#ffffff", false, 0.12, 0.22},
	paletteViolet:   {"#f7f6fc", "#ffffff", "#eeecfa", "#e2def5", "#e0dcf0", "#1e1b4b", "#636087", "#6366f1", "#ffffff", false, 0.12, 0.22},
	paletteGraphite: {"#f8f8f9", "#ffffff", "#f1f1f3", "#e4e4e7", "#e4e4e7", "#18181b", "#71717a", "#27272a", "#ffffff", true, 0.15, 0.20},
	paletteAmber:    {"#fcfaf5", "#ffffff", "#f5efe2", "#ebe2ce", "#e6dcc8", "#292116", "#786b59", "#d97706", "#ffffff", false, 0.12, 0.22},
	paletteClassic:  {"#f8fafc", "#ffffff", "#f1f5f9", "#e2e8f0", "#e2e8f0", "#0f172a", "#64748b", "#2563eb", "#ffffff", false, 0.12, 0.22},
}

const (
	// scrollbarTrackWidth 与 scrollbarGutter 统一滚动条轨道宽度及右侧预留安全边距（DIP），
	// 保证所有滚动容器与列表的右侧控件、徽章和文字都不会被悬浮滚动条遮挡。
	scrollbarTrackWidth float32 = 10
	scrollbarThumbWidth float32 = 5
	scrollbarGutter     float32 = 16
)

func clampScrollHeight(h, minH, maxH float32) float32 {
	if h < minH {
		return minH
	}
	if h > maxH {
		return maxH
	}
	return h
}

// buildPresetTheme 根据预设名和日间/夜间状态构造完整 ui.Theme。
func buildPresetTheme(preset string, dark bool) *ui.Theme {
	black, white := s.RGB(0, 0, 0), s.RGB(255, 255, 255)
	table, t := lightPresets, ui.LightTheme()
	if dark {
		table, t = darkPresets, ui.DarkTheme()
		t.Dark = true
	}
	spec, ok := table[preset]
	if !ok {
		spec = table[paletteClassic]
	}
	accent := s.Hex(spec.accent)
	hoverTarget := black
	if spec.hoverMixWhite {
		hoverTarget = white
	}
	t.Radius = 7
	t.Background = s.Hex(spec.bg)
	t.Surface = s.Hex(spec.surf)
	t.SurfaceHover = s.Hex(spec.hover)
	t.SurfacePressed = s.Hex(spec.press)
	t.Border = s.Hex(spec.border)
	t.Text = s.Hex(spec.text)
	t.TextMuted = s.Hex(spec.muted)
	t.Accent = accent
	t.AccentHover = accent.Mix(hoverTarget, spec.hoverMix)
	t.AccentPressed = accent.Mix(black, spec.pressMix)
	t.AccentText = s.Hex(spec.accentText)
	if dark {
		t.Danger, t.Warning, t.Success = s.Hex("#f87171"), s.Hex("#fbbf24"), s.Hex("#34d399")
		t.Selection, t.Focus, t.Scrollbar = t.Accent.Alpha(0.26), t.Accent.Alpha(0.75), t.Text.Alpha(0.26)
		t.ScrollbarStyle = ui.ScrollbarStyle{
			TrackWidth: scrollbarTrackWidth,
			ThumbWidth: scrollbarThumbWidth,
			MinLength:  28,
			Thumb:      t.Text.Alpha(0.26),
			Hover:      t.Text.Alpha(0.44),
			Active:     t.Text.Alpha(0.62),
		}
	} else {
		t.Danger, t.Warning, t.Success = s.Hex("#dc2626"), s.Hex("#d97706"), s.Hex("#059669")
		t.Selection, t.Focus, t.Scrollbar = t.Accent.Alpha(0.20), t.Accent.Alpha(0.55), t.Text.Alpha(0.22)
		t.ScrollbarStyle = ui.ScrollbarStyle{
			TrackWidth: scrollbarTrackWidth,
			ThumbWidth: scrollbarThumbWidth,
			MinLength:  28,
			Thumb:      t.Text.Alpha(0.22),
			Hover:      t.Text.Alpha(0.40),
			Active:     t.Text.Alpha(0.58),
		}
	}
	return t
}

func buildPresetThemeWithPrefs(preset string, dark bool, p ui.Preferences) *ui.Theme {
	t := buildPresetTheme(preset, dark)
	if p.HighContrast {
		t.Border = t.Border.Mix(t.Text, 0.45)
		t.TextMuted = t.TextMuted.Mix(t.Text, 0.4)
		t.Focus.A = 255
		t.Scrollbar = t.Scrollbar.Alpha(1.6)
		t.ScrollbarStyle.Thumb = t.ScrollbarStyle.Thumb.Alpha(1.6)
		t.ScrollbarStyle.Hover = t.ScrollbarStyle.Hover.Alpha(1.4)
		t.ScrollbarStyle.Active = t.ScrollbarStyle.Active.Alpha(1.3)
	}
	if scale := p.TextScale; scale > 0 && scale != 1 {
		t.FontSize *= scale
	}
	return t
}

// uiPalette 使用 MyGo 1.0 语义化色板令牌与 LightDark 动态颜色，自动随明暗外观与预设切换。
type uiPalette struct {
	sidebarBg, sidebarBorder, sidebarText, sidebarMuted          s.Color
	appBg, headerBg, subtleSurface, cardBg, cardBorder           s.Color
	leftAccent, leftBg, rightAccent, rightBg, baseAccent, baseBg s.Color
	sameFg, sameBg, diffFg, diffBg, dangerFg, dangerBg           s.Color
	successFg, successBg                                         s.Color
}

var palTokens = uiPalette{
	sidebarBg:     s.LightDark(s.Hex("#f3f6fa"), s.Hex("#162032")),
	sidebarBorder: s.Palette.Border,
	sidebarText:   s.Palette.Text,
	sidebarMuted:  s.Palette.TextMuted,
	appBg:         s.Palette.Background,
	headerBg:      s.Palette.Surface,
	subtleSurface: s.LightDark(s.Hex("#f1f5f9"), s.Hex("#172133")),
	cardBg:        s.Palette.Surface,
	cardBorder:    s.Palette.Border,
	leftAccent:    s.LightDark(s.Hex("#15803d"), s.Hex("#4ade80")),
	leftBg:        s.LightDark(s.Hex("#dcfce7"), s.Hex("#162c20")),
	rightAccent:   s.LightDark(s.Hex("#7c3aed"), s.Hex("#c084fc")),
	rightBg:       s.LightDark(s.Hex("#f3e8ff"), s.Hex("#2b1c3b")),
	baseAccent:    s.Palette.Accent,
	baseBg:        s.Palette.Accent.Alpha(0.14),
	sameFg:        s.Palette.TextMuted,
	sameBg:        s.Palette.Text.Alpha(0.06),
	diffFg:        s.Palette.Warning,
	diffBg:        s.LightDark(s.Hex("#fef3c7"), s.Hex("#3b2a10")),
	dangerFg:      s.Palette.Danger,
	dangerBg:      s.LightDark(s.Hex("#ffe4e6"), s.Hex("#3b1c22")),
	successFg:     s.Palette.Success,
	successBg:     s.LightDark(s.Hex("#dcfce7"), s.Hex("#152e20")),
}

// paletteFor 返回具体解析后的调色板颜色（供 Canvas 绘制回调和编辑器背景色使用）。
func paletteFor(t *ui.Theme) uiPalette {
	if t == nil {
		t = ui.LightTheme()
	}
	if t.Dark {
		return uiPalette{
			sidebarBg: t.Surface, sidebarBorder: t.Border, sidebarText: t.Text, sidebarMuted: t.TextMuted,
			appBg: t.Background, headerBg: t.Surface, subtleSurface: t.Background.Mix(t.Surface, 0.55), cardBg: t.Surface, cardBorder: t.Border,
			leftAccent: s.Hex("#4ade80"), leftBg: s.Hex("#162c20"), rightAccent: s.Hex("#c084fc"), rightBg: s.Hex("#2b1c3b"), baseAccent: t.Accent, baseBg: t.Accent.Alpha(0.18),
			sameFg: t.TextMuted, sameBg: t.Text.Alpha(0.06), diffFg: t.Warning, diffBg: s.Hex("#3b2a10"),
			dangerFg: t.Danger, dangerBg: s.Hex("#3b1c22"), successFg: t.Success, successBg: s.Hex("#152e20"),
		}
	}
	return uiPalette{
		sidebarBg: t.Background.Mix(t.Text, 0.025), sidebarBorder: t.Border, sidebarText: t.Text, sidebarMuted: t.TextMuted,
		appBg: t.Background, headerBg: t.Surface, subtleSurface: t.Background.Mix(t.Text, 0.02), cardBg: t.Surface, cardBorder: t.Border,
		leftAccent: s.Hex("#15803d"), leftBg: s.Hex("#dcfce7"), rightAccent: s.Hex("#7c3aed"), rightBg: s.Hex("#f3e8ff"), baseAccent: t.Accent, baseBg: t.Accent.Alpha(0.10),
		sameFg: t.TextMuted, sameBg: t.Text.Alpha(0.05), diffFg: t.Warning, diffBg: s.Hex("#fef3c7"),
		dangerFg: t.Danger, dangerBg: s.Hex("#ffe4e6"), successFg: t.Success, successBg: s.Hex("#dcfce7"),
	}
}

func borderAttr(w float32, c s.Color) s.Attr {
	return s.Of(s.BorderWidth(w), s.BorderColor(c))
}

// 复用样式包（MyGo 1.0 typed style bundles）
var (
	styleFill         = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	styleCenter       = s.Of(s.Align(s.Center), s.Justify(s.Center))
	styleToolbarRow   = s.Of(s.Width(s.Fill), s.Wrap(true), s.MinHeight(38), s.Padding(5, 14), s.Gap(6), s.Align(s.Center), s.Background(palTokens.headerBg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder))
	styleSubHeaderRow = s.Of(s.Width(s.Fill), s.Height(36), s.Padding(0, 16), s.Gap(8), s.Align(s.Center), s.Background(palTokens.cardBg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder))
	styleCard         = s.Of(s.Radius(8), s.Background(palTokens.cardBg), s.BorderWidth(1), s.BorderColor(palTokens.cardBorder))
	styleSubtleCard   = s.Of(s.Radius(7), s.Background(palTokens.subtleSurface), s.BorderWidth(1), s.BorderColor(palTokens.cardBorder))
	styleDividerH     = s.Of(s.Height(1), s.Width(s.Fill), s.Background(palTokens.cardBorder))
	styleDividerV     = s.Of(s.Width(1), s.Height(16), s.Margin(0, 2), s.Background(palTokens.cardBorder))
)

// statusPill 使用原生 MyGo 1.0 Badge 渲染圆角药丸徽章。
func statusPill(text string, fg, bg s.Color) ui.Element {
	return ui.Badge(text).Style(
		s.AlignSelf(s.Center), s.Shrink(0), s.FontSize(11), s.Padding(2, 7), s.Radius(999),
		s.Background(bg), s.TextColor(fg), borderAttr(1, fg.Alpha(0.24)),
	)
}

// sideBadge 左右侧与基准专属标记胶囊。
func sideBadge(side int) ui.Element {
	label, fg, bg := "LEFT", palTokens.leftAccent, palTokens.leftBg
	if side == 1 {
		label, fg, bg = "RIGHT", palTokens.rightAccent, palTokens.rightBg
	} else if side == 2 {
		label, fg, bg = "BASE", palTokens.baseAccent, palTokens.baseBg
	}
	return ui.Badge(label).Style(
		s.AlignSelf(s.Center), s.Shrink(0), s.FontSize(9), s.FontWeight(s.Bold),
		s.Padding(2, 5), s.Radius(4),
		s.Background(bg), s.TextColor(fg), borderAttr(1, fg.Alpha(0.25)),
	)
}

type btnVariant int

const (
	btnSecondary btnVariant = iota
	btnPrimary
	btnToolbar
	btnDanger
)

func makeBtn(label string, icon *ui.SVG, variant btnVariant, padV, padH, gap, rad float32, noShrink, bold, disabled bool) ui.Element {
	var btn ui.Element
	if variant == btnPrimary {
		btn = ui.PrimaryButton("")
	} else {
		btn = ui.Button("")
	}
	attrs := []s.Attr{
		s.Padding(padV, padH), s.Gap(gap), s.Radius(rad),
		s.Align(s.Center), s.Justify(s.Center),
		s.Disabled(s.Opacity(0.45)),
	}
	if noShrink {
		attrs = append(attrs, s.Shrink(0))
	}
	var fg *s.Color
	switch variant {
	case btnPrimary:
		c := s.Palette.AccentText
		fg = &c
	case btnDanger:
		c := palTokens.dangerFg
		fg = &c
		attrs = append(attrs,
			s.Background(palTokens.dangerBg),
			borderAttr(1, palTokens.dangerFg.Alpha(0.28)),
			s.TextColor(palTokens.dangerFg),
			s.Hover(s.Background(palTokens.dangerBg.Alpha(0.85))),
		)
	case btnToolbar:
		c := palTokens.baseAccent
		fg = &c
		attrs = append(attrs,
			s.Background(palTokens.baseBg),
			borderAttr(1, palTokens.baseAccent.Alpha(0.35)),
			s.TextColor(palTokens.baseAccent),
		)
	}
	btn.Label(label).Disabled(disabled).Style(attrs...)
	btn.Children(func() {
		if icon != nil {
			ic := ui.Icon(icon).Style(s.Size(11, 11), s.Shrink(0))
			if fg != nil {
				ic.Style(s.TextColor(*fg))
			}
		}
		if label != "" {
			txt := ui.Text(label).Style(s.FontSize(11), s.SingleLine(true))
			if bold || variant == btnPrimary || variant == btnDanger {
				txt.Style(s.FontWeight(s.Bold))
			}
			if fg != nil {
				txt.Style(s.TextColor(*fg))
			}
		}
	})
	return btn
}

func toolbarBtn(label string, icon *ui.SVG, variant btnVariant, disabled bool) ui.Element {
	return makeBtn(label, icon, variant, 4, 9, 4, 6, false, false, disabled)
}

func compactBtn(label string, icon *ui.SVG, variant btnVariant, disabled bool) ui.Element {
	return makeBtn(label, icon, variant, 3, 8, 3, 5, true, false, disabled)
}

func dangerBtn(label string, icon *ui.SVG, disabled bool) ui.Element {
	return makeBtn(label, icon, btnDanger, 4, 8, 4, 6, true, true, disabled)
}

func toggleBtn(label string, active, disabled bool) ui.Element {
	variant := btnSecondary
	if active && !disabled {
		variant = btnToolbar
	}
	return compactBtn(label, nil, variant, disabled)
}

func iconCloseBtn(label string, onClick func()) ui.Element {
	btn := ui.Button("").Label(label).Style(
		s.Size(26, 26), s.Padding(0), s.Radius(6), styleCenter,
		s.Background(s.Transparent), s.BorderWidth(0),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	).OnClick(onClick)
	btn.Children(func() {
		ui.Icon(iconClose).Style(s.Size(13, 13), s.TextColor(s.Palette.TextMuted))
	})
	return btn
}

func simpleSelect(selected *ui.Signal[string], options []string, disabled bool) ui.Element {
	return ui.Select(selected, options).Disabled(disabled).Style(
		s.FontSize(11), s.Padding(4, 24, 4, 8), s.Radius(6),
	)
}
