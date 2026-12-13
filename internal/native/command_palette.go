package native

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	"github.com/egoist/mygo/ui/editor"
	"gocompare/internal/i18n"
)

func (a *workspaceState) renderCommandPalette() {
	a.cmdPalette.Label = i18n.T("nav.commandPalette")
	a.cmdPalette.Placeholder = i18n.T("command.placeholder")
	a.cmdPalette.EmptyText = i18n.T("command.empty")
	command.Palette(a.cmdPalette, a.commandItems, a.runCommand)
}

func (a *workspaceState) commandItems() []command.Item {
	_ = a.rev.Get()
	items := make([]command.Item, 0, 28)

	// 8 种比较模式快速切换
	for _, m := range modes {
		items = append(items, command.Item{
			ID:       fmt.Sprintf("mode:%d", m.kind),
			Title:    i18n.T(m.msgKey),
			Detail:   i18n.T("command.switchMode"),
			Keywords: m.msgKey,
			Disabled: a.busy,
		})
	}

	// 常用工作区操作
	canDiff := (a.kind == kindScratch || (a.kind == kindFile && a.panes[0] != nil)) && !a.busy
	items = append(items,
		command.Item{
			ID:       "action:compare",
			Title:    i18n.T("action.compare"),
			Detail:   i18n.T("command.action"),
			Keywords: "compare run reload 比较",
			Disabled: a.busy || a.kind == kindScratch,
		},
		command.Item{
			ID:       "action:swap",
			Title:    i18n.T("action.swap"),
			Detail:   i18n.T("command.action"),
			Keywords: "swap 交换",
			Disabled: a.busy,
		},
		command.Item{
			ID:       "action:reset",
			Title:    i18n.T("action.reset"),
			Detail:   i18n.T("command.action"),
			Keywords: "reset clear 重置",
			Disabled: a.busy || !a.canReset(),
		},
		command.Item{
			ID:       "action:next-diff",
			Title:    i18n.T("action.nextDiff"),
			Detail:   i18n.T("command.action"),
			Keywords: "next hunk diff 下一处",
			Disabled: !canDiff,
		},
		command.Item{
			ID:       "action:prev-diff",
			Title:    i18n.T("action.prevDiff"),
			Detail:   i18n.T("command.action"),
			Keywords: "prev previous hunk diff 上一处",
			Disabled: !canDiff,
		},
		command.Item{
			ID:       "action:find",
			Title:    i18n.T("action.find"),
			Detail:   i18n.T("command.action"),
			Keywords: "find search 查找",
			Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyF},
			Disabled: !canDiff,
		},
		command.Item{
			ID:       "action:toggle-connectors",
			Title:    i18n.T("option.connectors"),
			Detail:   i18n.T("command.action"),
			Keywords: "connectors bridge diff 连接带",
			Disabled: !canDiff,
		},
		command.Item{
			ID:       "action:toggle-options",
			Title:    i18n.T("action.options"),
			Detail:   i18n.T("command.action"),
			Keywords: "options drawer 选项",
			Disabled: !a.hasOptions(),
		},
		command.Item{
			ID:       "action:toggle-sidebar",
			Title:    i18n.T("nav.toggleSidebar"),
			Detail:   i18n.T("command.action"),
			Keywords: "sidebar 侧边栏",
		},
		command.Item{
			ID:       "action:open-session",
			Title:    i18n.T("nav.openSession"),
			Detail:   i18n.T("nav.session"),
			Keywords: "open session 打开会话",
			Disabled: a.busy,
		},
		command.Item{
			ID:       "action:save-session",
			Title:    i18n.T("nav.saveSession"),
			Detail:   i18n.T("nav.session"),
			Keywords: "save session 保存会话",
			Disabled: a.busy || !a.canSaveSession(),
		},
		command.Item{
			ID:       "action:check-update",
			Title:    i18n.T("nav.checkUpdate"),
			Detail:   i18n.T("update.title"),
			Keywords: "update upgrade version 更新 升级",
		},
		command.Item{
			ID:       "action:settings",
			Title:    i18n.T("settings.title"),
			Detail:   i18n.T("command.appearance"),
			Keywords: "settings preferences theme language 设置 主题 语言",
			Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyComma},
		},
		command.Item{
			ID:       "action:about",
			Title:    i18n.T("about.title"),
			Detail:   i18n.T("nav.about"),
			Keywords: "about version 关于",
		},
	)

	// 配色方案快速切换
	palKeys := []string{"settings.paletteClassic", "settings.paletteEmerald", "settings.paletteViolet", "settings.paletteGraphite", "settings.paletteAmber"}
	for idx, key := range palKeys {
		items = append(items, command.Item{
			ID:       fmt.Sprintf("palette:%d", idx),
			Title:    i18n.T("settings.palette") + ": " + i18n.T(key),
			Detail:   i18n.T("command.appearance"),
			Keywords: "theme palette color 配色 主题 " + paletteKeys[idx],
		})
	}

	return items
}

func (a *workspaceState) runCommand(id string) {
	switch id {
	case "action:compare":
		a.guard(a.load)
	case "action:swap":
		if a.kind == kindScratch {
			a.swapScratchSides()
		} else {
			a.swapInputs()
		}
	case "action:reset":
		a.resetCurrentMode()
	case "action:next-diff":
		a.diffNext()
	case "action:prev-diff":
		a.diffPrev()
	case "action:find":
		a.activeDiff().Run(editor.Find)
	case "action:toggle-connectors":
		a.diffConnectors = !a.diffConnectors
		a.syncDiffOptions()
		a.sync()
	case "action:toggle-options":
		a.optionsOpen = !a.optionsOpen
		a.sync()
	case "action:toggle-sidebar":
		a.sidebarOpenSig.Set(!a.sidebarOpenSig.Peek())
	case "action:open-session":
		a.sessionDialog(false)
	case "action:save-session":
		a.sessionDialog(true)
	case "action:check-update":
		a.openUpdateDialogAndCheck()
	case "action:settings":
		a.settingsOpen = true
		a.sync()
	case "action:about":
		a.aboutOpen = true
		a.sync()
	default:
		var n int
		if _, err := fmt.Sscanf(id, "mode:%d", &n); err == nil {
			a.selectKind(n)
			return
		}
		if _, err := fmt.Sscanf(id, "palette:%d", &n); err == nil {
			a.applyPalette(n)
			a.toast(i18n.T("settings.palette") + ": " + paletteNameOf(n))
		}
	}
}
