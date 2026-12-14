package native

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
)

// workspaceSignals 保存所有驱动 MyGo 1.0 保留式响应式 UI 的信号，
// 通过 ensureSignals() 懒初始化，确保零值 &workspaceState{} 同样可直接用于测试和运行。
type workspaceSignals struct {
	ready bool

	rev             *ui.Signal[uint64]
	kindSig         *ui.Signal[int]
	sidebarOpenSig  *ui.Signal[bool]
	sidebarWidthSig *ui.Signal[float32]
	paletteSig      *ui.Signal[int]
	langSig         *ui.Signal[int]
	themeSig        *ui.Signal[int]

	pathSigs       [2]*ui.Signal[string]
	mergeBaseSig   *ui.Signal[string]
	mergeOutputSig *ui.Signal[string]
	dirSearchSig   *ui.Signal[string]
	dirFilterSig   *ui.Signal[string]
	onlyDiffSig    *ui.Signal[bool]
	compareModeSig *ui.Signal[bool]
	compareTimeSig *ui.Signal[bool]
	followLinksSig *ui.Signal[bool]
	syncChoiceSig  *ui.Signal[string]

	modeSig        *ui.Signal[int]
	ignoreSpaceSig *ui.Signal[bool]
	ignoreBlankSig *ui.Signal[bool]
	wrapSig        *ui.Signal[bool]
	inlineDiffSig  *ui.Signal[bool]
	connectorsSig  *ui.Signal[bool]

	settingsOpenSig *ui.Signal[bool]
	aboutOpenSig    *ui.Signal[bool]
	updateOpenSig   *ui.Signal[bool]
	confirmSig      *ui.Signal[bool]
	confirmSyncSig  *ui.Signal[bool]

	pictureTolSig    *ui.Signal[float64]
	pictureSliderSig *ui.Signal[float32]

	autoCheckUpdateSig    *ui.Signal[bool]
	prereleaseUpdateSig   *ui.Signal[bool]
	updateProgressSig     *ui.Signal[float64]
	updateProgressTextSig *ui.Signal[string]

	cmdPalette    *command.State
	mergeScrollTo func(int)

	uiCtx *ui.Context
}

func (a *workspaceState) ensureSignals() {
	if a.ready {
		return
	}
	a.ready = true
	a.rev = ui.NewSignal[uint64](1)
	a.kindSig = ui.NewSignal(a.kind)
	a.sidebarOpenSig = ui.NewSignal(true)
	a.sidebarWidthSig = ui.NewSignal[float32](176)
	a.paletteSig = ui.NewSignal(a.settingsPalette)
	a.langSig = ui.NewSignal(a.settingsLang)
	a.themeSig = ui.NewSignal(a.settingsTheme)

	a.pathSigs = [2]*ui.Signal[string]{
		ui.NewSignal(a.paths[0]),
		ui.NewSignal(a.paths[1]),
	}
	a.mergeBaseSig = ui.NewSignal(a.mergeBase)
	a.mergeOutputSig = ui.NewSignal(a.mergeOutput)
	a.dirSearchSig = ui.NewSignal(a.dirSearch)
	a.dirFilterSig = ui.NewSignal(a.dirFilter)
	a.onlyDiffSig = ui.NewSignal(a.onlyDifferences)
	a.compareModeSig = ui.NewSignal(a.compareMode)
	a.compareTimeSig = ui.NewSignal(a.compareTime)
	a.followLinksSig = ui.NewSignal(a.followLinks)
	a.syncChoiceSig = ui.NewSignal(a.syncChoice)

	a.modeSig = ui.NewSignal(a.mode)
	a.ignoreSpaceSig = ui.NewSignal(a.ignoreSpace)
	a.ignoreBlankSig = ui.NewSignal(a.ignoreBlankLines)
	a.wrapSig = ui.NewSignal(a.wrap)
	a.inlineDiffSig = ui.NewSignal(a.inlineDiff)
	a.connectorsSig = ui.NewSignal(a.diffConnectors)

	a.settingsOpenSig = ui.NewSignal(a.settingsOpen)
	a.aboutOpenSig = ui.NewSignal(a.aboutOpen)
	a.updateOpenSig = ui.NewSignal(a.updateOpen)
	a.confirmSig = ui.NewSignal(a.confirm)
	a.confirmSyncSig = ui.NewSignal(a.confirmSync)

	a.pictureTolSig = ui.NewSignal(float64(a.pictureTol))
	pos := a.pictureSliderPos
	if pos <= 0 || pos > 100 {
		pos = 50
	}
	a.pictureSliderSig = ui.NewSignal(pos)

	a.autoCheckUpdateSig = ui.NewSignal(a.autoCheckUpdates)
	a.prereleaseUpdateSig = ui.NewSignal(a.includePrereleases)
	a.updateProgressSig = ui.NewSignal[float64](0)
	a.updateProgressTextSig = ui.NewSignal("")
	a.cmdPalette = command.NewState()
}

// sync 将 struct 字段同步至信号并递增视图版本号，驱动保留式 UI 精确刷新。
func (a *workspaceState) sync() {
	if !a.ready {
		return
	}
	a.kindSig.Set(a.kind)
	a.paletteSig.Set(a.settingsPalette)
	a.langSig.Set(a.settingsLang)
	a.themeSig.Set(a.settingsTheme)
	a.pathSigs[0].Set(a.paths[0])
	a.pathSigs[1].Set(a.paths[1])
	a.mergeBaseSig.Set(a.mergeBase)
	a.mergeOutputSig.Set(a.mergeOutput)
	a.dirSearchSig.Set(a.dirSearch)
	a.dirFilterSig.Set(a.dirFilter)
	a.onlyDiffSig.Set(a.onlyDifferences)
	a.compareModeSig.Set(a.compareMode)
	a.compareTimeSig.Set(a.compareTime)
	a.followLinksSig.Set(a.followLinks)
	a.syncChoiceSig.Set(a.syncChoice)
	a.modeSig.Set(a.mode)
	a.ignoreSpaceSig.Set(a.ignoreSpace)
	a.ignoreBlankSig.Set(a.ignoreBlankLines)
	a.wrapSig.Set(a.wrap)
	a.inlineDiffSig.Set(a.inlineDiff)
	a.connectorsSig.Set(a.diffConnectors)
	a.settingsOpenSig.Set(a.settingsOpen)
	a.aboutOpenSig.Set(a.aboutOpen)
	a.updateOpenSig.Set(a.updateOpen)
	a.confirmSig.Set(a.confirm)
	a.confirmSyncSig.Set(a.confirmSync)
	a.pictureTolSig.Set(float64(a.pictureTol))
	if a.pictureSliderPos > 0 && a.pictureSliderPos <= 100 {
		a.pictureSliderSig.Set(a.pictureSliderPos)
	}
	a.autoCheckUpdateSig.Set(a.autoCheckUpdates)
	a.prereleaseUpdateSig.Set(a.includePrereleases)
	a.rev.Set(a.rev.Peek() + 1)
}

func (a *workspaceState) bump() {
	if a.ready {
		a.rev.Set(a.rev.Peek() + 1)
	}
}

func watchChanges[T comparable](sig *ui.Signal[T], fn func(v T)) {
	first := true
	ui.Watch(sig.Get, func(v, _ T) {
		if first {
			first = false
			return
		}
		fn(v)
	})
}

// bindThemeEffect 将调色板预设与系统无障碍偏好绑定至 MyGo 1.0 双主题（c.SetThemes），
// 并监听双向控件信号变化以同步回 workspaceState。
func (a *workspaceState) bindThemeEffect(c *ui.Context) {
	a.uiCtx = c
	ui.OnCleanup(func() {
		if a.uiCtx == c {
			a.uiCtx = nil
		}
	})

	ui.Effect(func() {
		palIdx := a.paletteSig.Get()
		prefs := c.Preferences()
		light := buildPresetThemeWithPrefs(paletteNameOf(palIdx), false, prefs)
		dark := buildPresetThemeWithPrefs(paletteNameOf(palIdx), true, prefs)
		c.SetThemes(light, dark)
	})

	watchChanges(a.pathSigs[0], func(v string) { a.paths[0] = v; a.bump() })
	watchChanges(a.pathSigs[1], func(v string) { a.paths[1] = v; a.bump() })
	watchChanges(a.mergeBaseSig, func(v string) { a.mergeBase = v; a.bump() })
	watchChanges(a.mergeOutputSig, func(v string) { a.mergeOutput = v; a.bump() })
	watchChanges(a.dirSearchSig, func(v string) { a.dirSearch = v; a.bump() })
	watchChanges(a.dirFilterSig, func(v string) { a.dirFilter = v; a.bump() })
	watchChanges(a.onlyDiffSig, func(v bool) { a.onlyDifferences = v; a.bump() })
	watchChanges(a.compareModeSig, func(v bool) { a.compareMode = v; a.bump() })
	watchChanges(a.compareTimeSig, func(v bool) { a.compareTime = v; a.bump() })
	watchChanges(a.followLinksSig, func(v bool) { a.followLinks = v; a.bump() })
	watchChanges(a.syncChoiceSig, func(v string) { a.syncChoice = v; a.bump() })

	watchChanges(a.modeSig, func(v int) {
		if a.mode != v {
			a.mode = v
			a.bump()
		}
	})
	watchChanges(a.ignoreSpaceSig, func(v bool) {
		if a.ignoreSpace != v {
			a.ignoreSpace = v
			a.refreshComparison()
			a.bump()
		}
	})
	watchChanges(a.ignoreBlankSig, func(v bool) {
		if a.ignoreBlankLines != v {
			a.setIgnoreBlankLines(v)
		}
	})
	watchChanges(a.wrapSig, func(v bool) {
		if a.wrap != v {
			a.wrap = v
			a.syncDiffOptions()
			a.bump()
		}
	})
	watchChanges(a.inlineDiffSig, func(v bool) {
		if a.inlineDiff != v {
			a.setInlineDiff(v)
		}
	})
	watchChanges(a.connectorsSig, func(v bool) {
		if a.diffConnectors != v {
			a.diffConnectors = v
			a.syncDiffOptions()
			a.bump()
		}
	})

	watchChanges(a.settingsOpenSig, func(v bool) { a.settingsOpen = v; a.bump() })
	watchChanges(a.aboutOpenSig, func(v bool) { a.aboutOpen = v; a.bump() })
	watchChanges(a.updateOpenSig, func(v bool) { a.updateOpen = v; a.bump() })
	watchChanges(a.confirmSig, func(v bool) {
		a.confirm = v
		if !v {
			a.pending = nil
		}
		a.bump()
	})
	watchChanges(a.confirmSyncSig, func(v bool) { a.confirmSync = v; a.bump() })

	watchChanges(a.langSig, func(v int) {
		if a.settingsLang != v {
			a.applySettings(v, a.settingsTheme)
		}
	})
	watchChanges(a.themeSig, func(v int) {
		if a.settingsTheme != v {
			a.applySettings(a.settingsLang, v)
		}
	})
	watchChanges(a.pictureTolSig, func(v float64) {
		tol := uint8(v + 0.5)
		if a.pictureTol != tol {
			a.setPictureTolerance(tol)
		}
	})
	watchChanges(a.pictureSliderSig, func(v float32) {
		a.pictureSliderPos = v
	})
	watchChanges(a.autoCheckUpdateSig, func(v bool) {
		if a.autoCheckUpdates != v {
			a.setAutoCheckUpdates(v)
		}
	})
	watchChanges(a.prereleaseUpdateSig, func(v bool) {
		if a.includePrereleases != v {
			a.setIncludePrereleases(v)
		}
	})
}
