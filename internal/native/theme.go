package native

import (
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"gocompare/internal/config"
)

// 矢量 SVG 图标（基于 Onevra Lucide 图标集）
var (
	iconTextDiff     = lucide.FileDiff()
	iconFileDiff     = lucide.FileText()
	iconFolderDiff   = lucide.Folder()
	iconGitMerge     = lucide.GitMerge()
	iconImageDiff    = lucide.Image()
	iconMediaTag     = lucide.Music()
	iconVersionReg   = lucide.ShieldCheck()
	iconRemote       = lucide.Server()
	iconTable        = lucide.Table()
	iconCompare      = lucide.Play()
	iconSwap         = lucide.ArrowLeftRight()
	iconChevronUp    = lucide.ChevronUp()
	iconChevronDown  = lucide.ChevronDown()
	iconChevronLeft  = lucide.ChevronLeft()
	iconChevronRight = lucide.ChevronRight()
	iconSearch       = lucide.Search()
	iconSliders      = lucide.SlidersHorizontal()
	iconFolderOpen   = lucide.FolderOpen()
	iconSave         = lucide.Save()
	iconFile         = lucide.File()
	iconCheck        = lucide.Check()
	iconAlert        = lucide.TriangleAlert()
	iconExternal     = lucide.ExternalLink()
	iconSync         = lucide.RefreshCw()
	iconUndo         = lucide.Undo2()
	iconRedo         = lucide.Redo2()
	iconReset        = lucide.RotateCcw()
	iconAnchor       = lucide.Anchor()
	iconDrop         = lucide.Download()
	iconInfo         = lucide.Info()
	iconPalette      = lucide.Palette()
	iconKeyboard     = lucide.Keyboard()
	iconUser         = lucide.UserRound()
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
func palettePreviewColor(idx int) ui.Color {
	colors := map[string]string{
		paletteEmerald:  "#059669",
		paletteViolet:   "#6366f1",
		paletteGraphite: "#52525b",
		paletteAmber:    "#d97706",
	}
	if hex, ok := colors[paletteNameOf(idx)]; ok {
		return ui.Hex(hex)
	}
	return ui.Hex("#2563eb")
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

// buildPresetTheme 根据预设名和日间/夜间状态构造完整 ui.Theme。
func buildPresetTheme(preset string, dark bool) *ui.Theme {
	black, white := ui.RGB(0, 0, 0), ui.RGB(255, 255, 255)
	table, t := lightPresets, ui.LightTheme()
	if dark {
		table, t = darkPresets, ui.DarkTheme()
		t.Dark = true
	}
	spec, ok := table[preset]
	if !ok {
		spec = table[paletteClassic]
	}
	accent := ui.Hex(spec.accent)
	hoverTarget := black
	if spec.hoverMixWhite {
		hoverTarget = white
	}
	t.Radius = 7
	t.Background = ui.Hex(spec.bg)
	t.Surface = ui.Hex(spec.surf)
	t.SurfaceHover = ui.Hex(spec.hover)
	t.SurfacePressed = ui.Hex(spec.press)
	t.Border = ui.Hex(spec.border)
	t.Text = ui.Hex(spec.text)
	t.TextMuted = ui.Hex(spec.muted)
	t.Accent = accent
	t.AccentHover = accent.Mix(hoverTarget, spec.hoverMix)
	t.AccentPressed = accent.Mix(black, spec.pressMix)
	t.AccentText = ui.Hex(spec.accentText)
	if dark {
		t.Danger, t.Warning, t.Success = ui.Hex("#f87171"), ui.Hex("#fbbf24"), ui.Hex("#34d399")
		t.Selection, t.Focus, t.Scrollbar = t.Accent.Alpha(0.26), t.Accent.Alpha(0.75), t.Text.Alpha(0.32)
	} else {
		t.Danger, t.Warning, t.Success = ui.Hex("#dc2626"), ui.Hex("#d97706"), ui.Hex("#059669")
		t.Selection, t.Focus, t.Scrollbar = t.Accent.Alpha(0.20), t.Accent.Alpha(0.55), t.Text.Alpha(0.28)
	}
	return t
}

// activeTheme 返回当前配置下的主题（供 Shell.Theme 与无 Shell 视图共用）。
func activeTheme(c *ui.Context) *ui.Theme {
	t := buildPresetTheme(config.Current().Palette, c.Theme().Dark)
	p := c.Preferences()
	if p.HighContrast {
		t.Border = t.Border.Mix(t.Text, 0.45)
		t.TextMuted = t.TextMuted.Mix(t.Text, 0.4)
		t.Focus.A = 255
		t.Scrollbar = t.Scrollbar.Alpha(1.6)
	}
	if s := p.TextScale; s > 0 && s != 1 {
		t.FontSize *= s
	}
	return t
}

// applyOnevraTheme 将当前活动主题应用到当前帧，并返回主题实例。
func applyOnevraTheme(c *ui.Context) *ui.Theme {
	t := activeTheme(c)
	c.SetTheme(t)
	return t
}

// uiPalette 定义融合 Onevra 基底与 GoCompare 语义差异色的调色板
type uiPalette struct {
	sidebarBg, sidebarBorder, sidebarText, sidebarMuted          ui.Color
	appBg, headerBg, subtleSurface, cardBg, cardBorder           ui.Color
	leftAccent, leftBg, rightAccent, rightBg, baseAccent, baseBg ui.Color
	sameFg, sameBg, diffFg, diffBg, dangerFg, dangerBg           ui.Color
	successFg, successBg                                         ui.Color
}

func paletteFor(t *ui.Theme) uiPalette {
	if t.Dark {
		return uiPalette{
			sidebarBg: t.Surface, sidebarBorder: t.Border, sidebarText: t.Text, sidebarMuted: t.TextMuted,
			appBg: t.Background, headerBg: t.Surface, subtleSurface: t.Background.Mix(t.Surface, 0.55), cardBg: t.Surface, cardBorder: t.Border,
			leftAccent: ui.Hex("#4ade80"), leftBg: ui.Hex("#162c20"), rightAccent: ui.Hex("#c084fc"), rightBg: ui.Hex("#2b1c3b"), baseAccent: t.Accent, baseBg: t.Accent.Alpha(0.18),
			sameFg: t.TextMuted, sameBg: t.Text.Alpha(0.06), diffFg: t.Warning, diffBg: ui.Hex("#3b2a10"),
			dangerFg: t.Danger, dangerBg: ui.Hex("#3b1c22"), successFg: t.Success, successBg: ui.Hex("#152e20"),
		}
	}
	return uiPalette{
		sidebarBg: t.Background.Mix(t.Text, 0.025), sidebarBorder: t.Border, sidebarText: t.Text, sidebarMuted: t.TextMuted,
		appBg: t.Background, headerBg: t.Surface, subtleSurface: t.Background.Mix(t.Text, 0.02), cardBg: t.Surface, cardBorder: t.Border,
		leftAccent: ui.Hex("#15803d"), leftBg: ui.Hex("#dcfce7"), rightAccent: ui.Hex("#7c3aed"), rightBg: ui.Hex("#f3e8ff"), baseAccent: t.Accent, baseBg: t.Accent.Alpha(0.10),
		sameFg: t.TextMuted, sameBg: t.Text.Alpha(0.05), diffFg: t.Warning, diffBg: ui.Hex("#fef3c7"),
		dangerFg: t.Danger, dangerBg: ui.Hex("#ffe4e6"), successFg: t.Success, successBg: ui.Hex("#dcfce7"),
	}
}

// statusPill 使用 Onevra Badge 组件渲染极简圆角药丸徽章。
func statusPill(c *ui.Context, text string, fg, bg ui.Color) {
	components.Badge(c, text).AlignSelf(ui.Center).Shrink(0).FontSize(11).Padding(2, 7).Background(bg).TextColor(fg).Border(1, fg.Alpha(0.22))
}

// sideBadge 左右侧专属高亮标记胶囊。
func sideBadge(c *ui.Context, side int, pal uiPalette) {
	label, fg, bg := "LEFT", pal.leftAccent, pal.leftBg
	if side == 1 {
		label, fg, bg = "RIGHT", pal.rightAccent, pal.rightBg
	} else if side == 2 {
		label, fg, bg = "BASE", pal.baseAccent, pal.baseBg
	}
	components.Badge(c, label).AlignSelf(ui.Center).Shrink(0).FontSize(9).Padding(2, 5).Radius(4).Background(bg).TextColor(fg).Border(1, fg.Alpha(0.25))
}

func makeBtn(c *ui.Context, label string, icon *ui.SVG, variant components.ButtonVariant, padV, padH, gap, rad float32, shrink, bold, disabled bool, fg *ui.Color) ui.Element {
	btn := components.Button(c, "", variant).Label(label).Padding(padV, padH).Gap(gap).Radius(rad).Disabled(disabled)
	if shrink {
		btn.Shrink(0)
	}
	if disabled {
		btn.Opacity(0.45)
	}
	btn.Children(func() {
		if icon != nil {
			ic := components.Icon(c, icon).Size(11, 11)
			if fg != nil {
				ic.TextColor(*fg)
			}
		}
		txt := components.Text(c, label).FontSize(11).SingleLine()
		if bold || variant == components.ButtonPrimary {
			txt.Bold()
		}
		if fg != nil {
			txt.TextColor(*fg)
		}
	})
	return btn
}

func toolbarBtn(c *ui.Context, label string, icon *ui.SVG, variant components.ButtonVariant, disabled bool) ui.Element {
	return makeBtn(c, label, icon, variant, 4, 9, 4, 6, false, false, disabled, nil)
}

func compactBtn(c *ui.Context, label string, icon *ui.SVG, variant components.ButtonVariant, disabled bool) ui.Element {
	return makeBtn(c, label, icon, variant, 3, 8, 3, 5, true, false, disabled, nil)
}

func dangerBtn(c *ui.Context, label string, icon *ui.SVG, pal uiPalette, disabled bool) ui.Element {
	fg := pal.dangerFg
	return makeBtn(c, label, icon, components.ButtonSecondary, 4, 8, 4, 6, true, true, disabled, &fg).
		Background(pal.dangerBg).Border(1, pal.dangerFg.Alpha(0.28)).TextColor(pal.dangerFg)
}

func toggleBtn(c *ui.Context, label string, active, disabled bool) ui.Element {
	pal := paletteFor(c.Theme())
	btn := compactBtn(c, label, nil, components.ButtonSecondary, disabled)
	if active && !disabled {
		btn.Background(pal.baseBg).Border(1, pal.baseAccent.Alpha(0.35)).TextColor(pal.baseAccent)
	}
	return btn
}

func simpleSelect(c *ui.Context, selected *string, options []string, disabled bool) ui.Element {
	sel := components.Select(c, selected)
	sel.Trigger.Disabled(disabled).Padding(4, 22, 4, 8)
	sel.Trigger.Children(func() { components.Text(c, *selected).FontSize(11).SingleLine() })
	sel.Popup(func(panel ui.Element) {
		for _, opt := range options {
			item := sel.Item(opt)
			item.Children(func() { components.Text(c, opt).FontSize(11).SingleLine() })
		}
	})
	return sel.Trigger
}
