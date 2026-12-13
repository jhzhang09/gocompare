package native

import (
	"runtime"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"gocompare/internal/i18n"
)

func shellVibrancy() mygo.Vibrancy {
	switch runtime.GOOS {
	case "darwin":
		return mygo.VibrancySidebar
	case "windows":
		return mygo.VibrancyMica
	default:
		return mygo.VibrancyNone
	}
}

// createMainWindow 使用 MyGo 1.0 原生隐藏标题栏、毛玻璃/Mica 材质与窗口状态持久化创建主窗口。
func (a *workspaceState) createMainWindow() *mygo.Window {
	return mygo.NewWindow(mygo.WindowOptions{
		Title:                "GoCompare",
		Width:                1380,
		Height:               880,
		MinWidth:             900,
		MinHeight:            600,
		StateKey:             "gocompare.main",
		TitleBarStyle:        mygo.TitleBarHidden,
		TrafficLightPosition: &mygo.Point{X: 16, Y: 16},
		Transparent:          runtime.GOOS == "darwin",
		Vibrancy:             shellVibrancy(),
		Content:              ui.View(a.shellView),
	})
}

// shellView 是带原生标题栏拖拽区、可折叠/可拖拽宽度侧边栏和 Toast 浮层的主窗口视图。
func (a *workspaceState) shellView() {
	a.ensureSignals()
	c := ui.Current()
	a.bindThemeEffect(c)
	a.initUpdaterAtStartup(c)

	ui.Box().Style(styleFill, s.Background(palTokens.appBg)).Children(func() {
		ui.Show(a.sidebarOpenSig, func() {
			ui.Split(a.sidebarWidthSig, func() {
				a.renderShellSidebar(c)
			}, func() {
				a.renderShellMain(c)
			}).Limits(ui.SplitLimits{FirstMin: 152, FirstMax: 260}).Reset(176).Style(styleFill)
		}, func() {
			a.renderShellMain(c)
		})
	})

	a.renderOverlaysAndShortcuts()
	a.renderToastViewport()
}

func (a *workspaceState) renderShellSidebar(c *ui.Context) {
	tb := c.TitleBar()
	ui.Column().Style(
		styleFill,
		s.Background(palTokens.sidebarBg),
		s.BorderWidth(0, 1, 0, 0), s.BorderColor(palTokens.sidebarBorder),
	).Children(func() {
		// 顶部标题栏留白（避开 macOS 交通灯按钮，支持拖拽窗口）
		ui.Row().DragWindow().Style(
			s.Width(s.Fill),
			s.Height(func() s.Length {
				h := tb.Get().Height
				if h < 38 {
					h = 38
				}
				return s.Px(h)
			}),
			s.Padding(0, 10), s.Align(s.Center), s.Justify(s.End),
		).Children(func() {
			toggle := ui.Button("").Label(i18n.T("nav.toggleSidebar")).Tooltip(i18n.T("nav.toggleSidebar")).
				Style(
					s.Size(26, 26), s.Padding(0), s.Radius(6), styleCenter,
					s.Background(s.Transparent), s.BorderWidth(0),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
				).OnClick(func() {
				a.sidebarOpenSig.Set(false)
			})
			toggle.Children(func() {
				ui.Icon(iconSidebarToggle).Style(s.Size(14, 14), s.TextColor(palTokens.sidebarMuted))
			})
		})
		a.renderSidebarBody()
	})
}

func (a *workspaceState) renderShellMain(c *ui.Context) {
	tb := c.TitleBar()
	ui.Column().Style(styleFill, s.MinWidth(0), s.Background(palTokens.appBg)).Children(func() {
		// 顶部操作与标题栏（支持原生窗口拖拽）
		ui.Row().DragWindow().Style(
			s.Width(s.Fill),
			s.Height(func() s.Length {
				h := tb.Get().Height
				if h < 44 {
					h = 44
				}
				return s.Px(h)
			}),
			s.Padding(func() s.Edges {
				t := tb.Get()
				left := float32(14)
				if !a.sidebarOpenSig.Get() && t.ControlsLeft > 0 {
					left = t.ControlsLeft + 10
				}
				right := float32(14)
				if t.ControlsRight > 0 {
					right = t.ControlsRight + 10
				}
				return s.Pad(0, right, 0, left)
			}),
			s.Gap(8), s.Align(s.Center),
			s.Background(palTokens.headerBg),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(palTokens.cardBorder),
		).Children(func() {
			ui.Show(func() bool { return !a.sidebarOpenSig.Get() }, func() {
				btn := ui.Button("").Label(i18n.T("nav.toggleSidebar")).Tooltip(i18n.T("nav.toggleSidebar")).
					Style(
						s.Size(26, 26), s.Padding(0), s.Radius(6), styleCenter,
						s.Background(s.Transparent), s.BorderWidth(0),
						s.Hover(s.Background(s.Palette.SurfaceHover)),
					).OnClick(func() {
					a.sidebarOpenSig.Set(true)
				})
				btn.Children(func() {
					ui.Icon(iconSidebarToggle).Style(s.Size(14, 14), s.TextColor(palTokens.sidebarMuted))
				})
			})
			a.renderHeaderContents()
		})

		a.renderWorkspaceMain()
	})
}

func (a *workspaceState) renderToastViewport() {
	ui.ToastViewport(func(v ui.Element) {
		v.Style(
			s.Position(s.Absolute),
			s.Right(16), s.Bottom(36),
			s.Gap(8), s.MaxWidth(360),
		)
	})
}

func (a *workspaceState) toast(msg string) {
	if a.uiCtx != nil && msg != "" {
		a.uiCtx.Toast(msg)
	}
}

func (a *workspaceState) toastAction(msg, label string, fn func()) {
	if a.uiCtx != nil && msg != "" {
		a.uiCtx.ToastAction(msg, label, fn)
	}
}
