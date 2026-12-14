package native

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"gocompare/internal/brand"
	"gocompare/internal/config"
	"gocompare/internal/i18n"
	"gocompare/internal/updater"
)

type updatePhase int

const (
	updateIdle updatePhase = iota
	updateChecking
	updateAvailable
	updateUpToDate
	updateDownloading
	updateVerifying
	updateReadyRelaunch
	updateReadyInstaller
	updateError
)

type updateErrKind int

const (
	updateErrNone updateErrKind = iota
	updateErrCheck
	updateErrDownload
)

// autoCheckInterval 限制启动静默检查的最小间隔，避免短时间内重复请求 GitHub API 触发限流。
var autoCheckInterval = 6 * time.Hour

// updateState 管理程序内更新的完整状态机：
//  1. 当以 `mygo build` 配置了签名更新时，优先使用 MyGo 1.0 内置的 mygo.Updater
//     （支持 Ed25519 签名校验、二进制增量 delta 补丁、自动重启替换与启动失败自动回滚）。
//  2. 在便携版、开发构建或尚未配置签名密钥时，自动回退至 GitHub Releases 应用内下载：
//     展示 Markdown 更新日志、实时进度条下载、SHA256SUMS.txt 强制校验与一键启动安装程序。
type updateState struct {
	updateOpen          bool
	updatePhase         updatePhase
	updateChecking      bool
	updateGen           uint64
	updateErrKind       updateErrKind
	updateStatus        string
	updateActionErr     string
	updateURL           string
	updateReleaseURL    string
	updateLatestVer     string
	updateNotes         string
	updateAssetName     string
	updateAssetSize     int64
	updateChecksumsURL  string
	updateSignedEngine  bool
	updateMygoUpdate    *mygo.Update
	updateDownloaded    int64
	updateTotal         int64
	updateInstalledPath string
	updateChecksumOK    bool
	updateCancel        context.CancelFunc
	updateDownloadDir   string
	forceRelaunch       bool

	updateCachedETag   string
	updateCachedPre    bool
	updateCachedResult *updater.CheckResult

	autoCheckUpdates   bool
	includePrereleases bool
	skippedVersion     string
	lastUpdateCheck    string
}

func (a *workspaceState) persistUpdateConfig() {
	themeStr := []string{"light", "dark", "system"}
	tStr := "system"
	if a.settingsTheme >= 0 && a.settingsTheme < len(themeStr) {
		tStr = themeStr[a.settingsTheme]
	}
	_ = config.Save(config.Settings{
		Language:           string(i18n.CurrentLanguage()),
		Theme:              tStr,
		Palette:            paletteNameOf(a.settingsPalette),
		AutoCheckUpdates:   config.BoolPtr(a.autoCheckUpdates),
		IncludePrereleases: a.includePrereleases,
		SkippedVersion:     a.skippedVersion,
		LastUpdateCheck:    a.lastUpdateCheck,
	})
}

func (a *workspaceState) setAutoCheckUpdates(on bool) {
	a.autoCheckUpdates = on
	a.persistUpdateConfig()
	a.sync()
}

func (a *workspaceState) setIncludePrereleases(on bool) {
	a.includePrereleases = on
	a.updateCachedETag = ""
	a.updateCachedResult = nil
	mygo.Updater.SetPrereleases(on)
	a.persistUpdateConfig()
	a.sync()
}

func (a *workspaceState) shouldSkipAutoCheck(now time.Time) bool {
	if a.lastUpdateCheck == "" {
		return false
	}
	ts, err := time.Parse(time.RFC3339, a.lastUpdateCheck)
	if err != nil {
		return false
	}
	elapsed := now.Sub(ts)
	return elapsed >= 0 && elapsed < autoCheckInterval
}

// initUpdaterAtStartup 在主窗口挂载后检查是否曾因新版本启动失败而回滚，并按配置调度静默后台检查。
func (a *workspaceState) initUpdaterAtStartup(c *ui.Context) {
	mygo.Updater.SetPrereleases(a.includePrereleases)
	if rolled := mygo.Updater.RolledBack(); rolled != "" {
		a.toast(i18n.TArgs("update.rolledBack", rolled))
	}
	if !a.autoCheckUpdates || a.win == nil {
		return
	}
	cancel := c.After(8*time.Second, func() {
		if !a.autoCheckUpdates || a.shouldSkipAutoCheck(time.Now()) {
			return
		}
		a.checkForUpdatesWithMode("", true)
	})
	ui.OnCleanup(cancel)
}

// openUpdateDialogAndCheck 打开程序内更新对话框并立即检查更新。
func (a *workspaceState) openUpdateDialogAndCheck() {
	a.updateOpen = true
	a.updateActionErr = ""
	a.sync()
	if a.updatePhase == updateDownloading || a.updatePhase == updateVerifying || a.updatePhase == updateReadyRelaunch || a.updatePhase == updateReadyInstaller {
		return
	}
	a.checkForUpdatesWithMode("", false)
}

// checkForUpdates 独立于 a.job 运行：更新检查可以和比较任务并行，
// 不能覆盖当前任务的 cancel，也不能在任务未完成时把 busy 复位。
func (a *workspaceState) checkForUpdates(customURL string) {
	a.checkForUpdatesWithMode(customURL, false)
}

func (a *workspaceState) checkForUpdatesWithMode(customURL string, silent bool) {
	if a.updateChecking || a.updatePhase == updateDownloading || a.updatePhase == updateVerifying {
		return
	}
	if silent && (a.updatePhase == updateReadyRelaunch || a.updatePhase == updateReadyInstaller) {
		return
	}
	a.updateGen++
	gen := a.updateGen
	a.updateChecking = true
	a.updateActionErr = ""
	if !silent {
		a.updatePhase = updateChecking
		a.updateErrKind = updateErrNone
		a.updateStatus = i18n.T("settings.checkingUpdate")
		a.updateURL = ""
		a.updateReleaseURL = ""
		a.updateLatestVer = ""
		a.updateNotes = ""
		a.updateAssetName = ""
		a.updateAssetSize = 0
		a.updateChecksumsURL = ""
		a.updateSignedEngine = false
		a.updateMygoUpdate = nil
		a.updateInstalledPath = ""
		a.updateChecksumOK = false
		a.updateDownloaded = 0
		a.updateTotal = 0
		if a.ready {
			a.updateProgressSig.Set(0)
			a.updateProgressTextSig.Set("")
		}
		a.sync()
	}

	useMygoSigned := customURL == "" && mygo.Updater.Enabled()
	includePre := a.includePrereleases
	var cachedETag string
	if !useMygoSigned && customURL == "" && a.updateCachedETag != "" && a.updateCachedPre == includePre && a.updateCachedResult != nil {
		cachedETag = a.updateCachedETag
	}

	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		if useMygoSigned {
			mygo.Updater.SetPrereleases(includePre)
			up, err := mygo.Updater.Check(ctx)
			a.publish(func() {
				a.finishMygoUpdateCheck(gen, up, err, silent)
			})
			return
		}

		res, err := updater.CheckWithOptions(ctx, updater.CheckOptions{
			APIURL:             customURL,
			CurrentVersion:     brand.AppVersion(),
			Product:            updater.ProductApp,
			IncludePrereleases: includePre,
			ETag:               cachedETag,
		})
		a.publish(func() {
			a.finishReleaseUpdateCheck(gen, includePre, res, err, silent)
		})
	}
	if a.win == nil {
		run()
	} else {
		go run()
	}
}

func (a *workspaceState) finishMygoUpdateCheck(gen uint64, up *mygo.Update, err error, silent bool) {
	if gen != a.updateGen {
		return
	}
	a.updateChecking = false
	if err != nil {
		if silent {
			a.sync()
			return
		}
		a.updatePhase = updateError
		a.updateErrKind = updateErrCheck
		a.updateStatus = i18n.T("settings.updateFailed") + ": " + err.Error()
		a.sync()
		return
	}
	a.lastUpdateCheck = time.Now().Format(time.RFC3339)
	if a.win != nil {
		a.persistUpdateConfig()
	}
	if up == nil {
		if silent && a.updatePhase != updateIdle && a.updatePhase != updateUpToDate {
			a.sync()
			return
		}
		a.updatePhase = updateUpToDate
		a.updateErrKind = updateErrNone
		a.updateStatus = i18n.T("settings.updateLatest")
		a.updateLatestVer = ""
		a.updateNotes = ""
		a.sync()
		return
	}
	ver := normalizeVersionTag(up.Version)
	a.updateSignedEngine = true
	a.updateMygoUpdate = up
	a.updateLatestVer = ver
	a.updateNotes = strings.TrimSpace(up.Notes)
	a.updateURL = brand.RepoURL + "/releases/tag/" + ver
	a.updateReleaseURL = a.updateURL
	a.updateAssetName = ""
	a.updateAssetSize = 0
	a.updateChecksumsURL = ""
	a.updateErrKind = updateErrNone
	a.updatePhase = updateAvailable
	a.updateStatus = i18n.TArgs("settings.updateAvailable", ver)
	if silent && a.skippedVersion == ver {
		a.sync()
		return
	}
	if silent {
		a.toastAction(
			i18n.TArgs("settings.updateAvailable", ver),
			i18n.T("update.viewUpdate"),
			func() {
				a.updateOpen = true
				a.sync()
			},
		)
	}
	a.sync()
}

func (a *workspaceState) finishReleaseUpdateCheck(gen uint64, includePre bool, res *updater.CheckResult, err error, silent bool) {
	if gen != a.updateGen {
		return
	}
	a.updateChecking = false
	if err != nil {
		if silent {
			a.sync()
			return
		}
		a.updatePhase = updateError
		a.updateErrKind = updateErrCheck
		a.updateStatus = i18n.T("settings.updateFailed") + ": " + err.Error()
		a.sync()
		return
	}
	if res != nil && res.NotModified && a.updateCachedResult != nil {
		cached := *a.updateCachedResult
		cached.ETag = cmp.Or(res.ETag, cached.ETag)
		res = &cached
	}
	if res != nil && res.ETag != "" {
		a.updateCachedETag = res.ETag
		a.updateCachedPre = includePre
		cachedCopy := *res
		a.updateCachedResult = &cachedCopy
	}
	a.lastUpdateCheck = time.Now().Format(time.RFC3339)
	if a.win != nil {
		a.persistUpdateConfig()
	}
	if res == nil || !res.HasUpdate {
		if silent && a.updatePhase != updateIdle && a.updatePhase != updateUpToDate {
			a.sync()
			return
		}
		a.updatePhase = updateUpToDate
		a.updateErrKind = updateErrNone
		a.updateStatus = i18n.T("settings.updateLatest")
		a.updateLatestVer = ""
		a.updateNotes = ""
		a.sync()
		return
	}
	ver := normalizeVersionTag(res.LatestVersion)
	a.updateSignedEngine = false
	a.updateMygoUpdate = nil
	a.updateLatestVer = ver
	a.updateNotes = strings.TrimSpace(res.ReleaseNotes)
	a.updateURL = res.DownloadURL
	a.updateReleaseURL = brand.RepoURL + "/releases"
	if res.Release != nil && strings.HasPrefix(res.Release.HTMLURL, "https://") {
		a.updateReleaseURL = res.Release.HTMLURL
	}
	a.updateAssetName = res.AssetName
	a.updateAssetSize = res.AssetSize
	a.updateChecksumsURL = res.ChecksumsURL
	a.updateErrKind = updateErrNone
	a.updatePhase = updateAvailable
	a.updateStatus = i18n.TArgs("settings.updateAvailable", ver)
	if silent && a.skippedVersion == ver {
		a.sync()
		return
	}
	if silent {
		a.toastAction(
			i18n.TArgs("settings.updateAvailable", ver),
			i18n.T("update.viewUpdate"),
			func() {
				a.updateOpen = true
				a.sync()
			},
		)
	}
	a.sync()
}

// startInAppUpdate 执行程序内下载与安装：
// - MyGo 签名更新模式：调用 mygo.Update.Install(ctx, progress) 完成增量/全量替换，就绪后一键 Relaunch。
// - 安装包下载模式：先强制获取 SHA256SUMS.txt（fail-closed），校验本地缓存或流式下载后核验 SHA-256。
func (a *workspaceState) startInAppUpdate() {
	if a.updatePhase != updateAvailable && !(a.updatePhase == updateError && a.updateErrKind == updateErrDownload) {
		return
	}
	if a.updateCancel != nil {
		a.updateCancel()
		a.updateCancel = nil
	}
	a.updateGen++
	gen := a.updateGen
	a.updateErrKind = updateErrNone
	a.updateActionErr = ""
	a.updateDownloaded = 0
	a.updateTotal = a.updateAssetSize
	a.updateChecksumOK = false
	a.updateInstalledPath = ""

	if a.updateSignedEngine && a.updateMygoUpdate != nil {
		ctx, cancel := context.WithCancel(context.Background())
		a.updateCancel = cancel
		a.updatePhase = updateDownloading
		a.updateStatus = i18n.T("update.downloading")
		if a.ready {
			a.updateProgressSig.Set(-1)
			a.updateProgressTextSig.Set(i18n.T("update.downloading"))
		}
		a.sync()

		up := a.updateMygoUpdate
		run := func() {
			defer cancel()
			err := up.Install(ctx, func(downloaded, total int64) {
				a.runOnUI(func() {
					if gen != a.updateGen {
						return
					}
					a.updateDownloaded = downloaded
					a.updateTotal = total
					if a.ready {
						if total > 0 {
							a.updateProgressSig.Set(min(1.0, float64(downloaded)/float64(total)))
						} else {
							a.updateProgressSig.Set(-1)
						}
						a.updateProgressTextSig.Set(formatDownloadProgress(downloaded, total))
					}
				})
			})
			a.publish(func() {
				if gen != a.updateGen {
					return
				}
				a.updateCancel = nil
				if err != nil {
					if errors.Is(err, context.Canceled) {
						a.updatePhase = updateAvailable
						a.updateStatus = i18n.T("update.cancelled")
					} else {
						a.updatePhase = updateError
						a.updateErrKind = updateErrDownload
						a.updateStatus = i18n.T("update.downloadFailed") + ": " + err.Error()
					}
					if a.ready {
						a.updateProgressSig.Set(0)
						a.updateProgressTextSig.Set("")
					}
					return
				}
				if a.ready {
					a.updateProgressSig.Set(1)
					a.updateProgressTextSig.Set("")
				}
				a.updatePhase = updateReadyRelaunch
				a.updateChecksumOK = true
				a.updateStatus = i18n.T("update.readyRelaunch")
			})
		}
		if a.win == nil {
			run()
		} else {
			go run()
		}
		return
	}

	checksumsURL := a.updateChecksumsURL
	if checksumsURL == "" {
		a.updatePhase = updateError
		a.updateErrKind = updateErrDownload
		a.updateStatus = i18n.T("update.checksumMissing")
		a.sync()
		return
	}

	downloadURL := a.updateURL
	assetName := a.updateAssetName
	if assetName == "" {
		assetName = assetBaseFromURL(downloadURL)
	}
	useDefaultCache := a.updateDownloadDir == ""
	destDir := a.updateDownloadDir
	if destDir == "" {
		cacheDir, err := os.UserCacheDir()
		if err != nil || cacheDir == "" {
			cacheDir = os.TempDir()
		}
		destDir = filepath.Join(cacheDir, "GoCompare", "updates", sanitizeDirName(a.updateLatestVer))
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.updateCancel = cancel
	a.updatePhase = updateVerifying
	a.updateStatus = i18n.T("update.verifying")
	if a.ready {
		a.updateProgressSig.Set(-1)
		a.updateProgressTextSig.Set(i18n.T("update.verifying"))
	}
	a.sync()

	run := func() {
		defer cancel()
		expectedHash, err := updater.FetchExpectedSHA256(ctx, checksumsURL, assetName)
		if err != nil {
			a.publish(func() {
				if gen != a.updateGen {
					return
				}
				a.updateCancel = nil
				if errors.Is(err, context.Canceled) {
					a.updatePhase = updateAvailable
					a.updateStatus = i18n.T("update.cancelled")
				} else {
					a.updatePhase = updateError
					a.updateErrKind = updateErrDownload
					a.updateStatus = i18n.TArgs("update.checksumFetchFailed", err.Error())
				}
				if a.ready {
					a.updateProgressSig.Set(0)
					a.updateProgressTextSig.Set("")
				}
			})
			return
		}
		if err := ctx.Err(); err != nil {
			a.publish(func() {
				if gen != a.updateGen {
					return
				}
				a.updateCancel = nil
				a.updatePhase = updateAvailable
				a.updateStatus = i18n.T("update.cancelled")
				if a.ready {
					a.updateProgressSig.Set(0)
					a.updateProgressTextSig.Set("")
				}
			})
			return
		}

		candidate := filepath.Join(destDir, filepath.Base(assetName))
		if ok, _ := updater.VerifyFileSHA256(candidate, expectedHash); ok {
			if useDefaultCache {
				cleanupStaleUpdateDirs(destDir)
			}
			a.publish(func() {
				if gen != a.updateGen {
					return
				}
				a.updateCancel = nil
				if a.ready {
					a.updateProgressSig.Set(1)
					a.updateProgressTextSig.Set("")
				}
				a.updateInstalledPath = candidate
				a.updateChecksumOK = true
				a.updatePhase = updateReadyInstaller
				a.updateStatus = i18n.TArgs("update.reusedCache", filepath.Base(candidate))
			})
			return
		}

		a.publish(func() {
			if gen != a.updateGen {
				return
			}
			a.updatePhase = updateDownloading
			a.updateStatus = i18n.T("update.downloading")
			if a.ready {
				a.updateProgressSig.Set(-1)
				a.updateProgressTextSig.Set(i18n.T("update.downloading"))
			}
		})

		localPath, err := updater.DownloadAsset(ctx, downloadURL, destDir, assetName, expectedHash, func(downloaded, total int64) {
			a.runOnUI(func() {
				if gen != a.updateGen {
					return
				}
				a.updateDownloaded = downloaded
				a.updateTotal = total
				if a.ready {
					if total > 0 {
						a.updateProgressSig.Set(min(1.0, float64(downloaded)/float64(total)))
					} else {
						a.updateProgressSig.Set(-1)
					}
					a.updateProgressTextSig.Set(formatDownloadProgress(downloaded, total))
				}
			})
		})
		if err == nil && useDefaultCache {
			cleanupStaleUpdateDirs(destDir)
		}
		a.publish(func() {
			if gen != a.updateGen {
				return
			}
			a.updateCancel = nil
			if err != nil {
				if errors.Is(err, context.Canceled) {
					a.updatePhase = updateAvailable
					a.updateStatus = i18n.T("update.cancelled")
				} else {
					a.updatePhase = updateError
					a.updateErrKind = updateErrDownload
					a.updateStatus = i18n.T("update.downloadFailed") + ": " + err.Error()
				}
				if a.ready {
					a.updateProgressSig.Set(0)
					a.updateProgressTextSig.Set("")
				}
				return
			}
			if a.ready {
				a.updateProgressSig.Set(1)
				a.updateProgressTextSig.Set("")
			}
			a.updateInstalledPath = localPath
			a.updateChecksumOK = true
			a.updatePhase = updateReadyInstaller
			a.updateStatus = i18n.TArgs("update.readyInstaller", filepath.Base(localPath))
		})
	}
	if a.win == nil {
		run()
	} else {
		go run()
	}
}

func (a *workspaceState) cancelInAppUpdate() {
	if a.updateCancel != nil {
		a.updateCancel()
		a.updateCancel = nil
	}
	a.updateGen++
	if a.updatePhase == updateDownloading || a.updatePhase == updateVerifying {
		a.updatePhase = updateAvailable
		a.updateStatus = i18n.T("update.cancelled")
		if a.ready {
			a.updateProgressSig.Set(0)
			a.updateProgressTextSig.Set("")
		}
		a.sync()
	}
}

func (a *workspaceState) skipAvailableUpdate() {
	if a.updateLatestVer == "" {
		return
	}
	a.skippedVersion = a.updateLatestVer
	a.persistUpdateConfig()
	a.updateOpen = false
	a.toast(i18n.TArgs("update.skippedNotice", a.updateLatestVer))
	a.sync()
}

func (a *workspaceState) applyDownloadedUpdate() {
	a.updateActionErr = ""
	if a.updatePhase == updateReadyRelaunch {
		if a.busy {
			a.updateActionErr = i18n.T("status.closeBusy")
			a.sync()
			return
		}
		if a.dirty() || a.scratchUnsaved() {
			a.updateOpen = false
			a.pending = func() {
				a.forceRelaunch = true
				if mygo.App.IsReady() {
					mygo.App.Relaunch()
				}
			}
			a.confirm = true
			a.sync()
			return
		}
		a.forceRelaunch = true
		if mygo.App.IsReady() {
			mygo.App.Relaunch()
		}
		return
	}
	if a.updatePhase == updateReadyInstaller && a.updateInstalledPath != "" {
		lower := strings.ToLower(a.updateInstalledPath)
		if runtime.GOOS == "windows" && (strings.HasSuffix(lower, ".exe") || strings.HasSuffix(lower, ".msi")) && (a.dirty() || a.scratchUnsaved()) {
			a.updateOpen = false
			a.pending = func() {
				a.openInstallerNow()
			}
			a.confirm = true
			a.sync()
			return
		}
		a.openInstallerNow()
	}
}

func (a *workspaceState) openInstallerNow() {
	if a.updateInstalledPath == "" {
		return
	}
	if mygo.App.IsReady() {
		if err := mygo.Shell.OpenPath(a.updateInstalledPath); err != nil {
			a.updateActionErr = err.Error()
			a.updateOpen = true
			a.sync()
			return
		}
	}
	a.updateOpen = false
	a.sync()
}

func (a *workspaceState) revealDownloadedUpdate() {
	if a.updateInstalledPath == "" || !mygo.App.IsReady() {
		return
	}
	mygo.Shell.ShowItemInFolder(a.updateInstalledPath)
}

func (a *workspaceState) hasUnseenUpdateBadge() bool {
	return a.updateLatestVer != "" &&
		a.skippedVersion != a.updateLatestVer &&
		(a.updatePhase == updateAvailable || a.updatePhase == updateDownloading || a.updatePhase == updateVerifying || a.updatePhase == updateReadyRelaunch || a.updatePhase == updateReadyInstaller)
}

func formatDownloadProgress(downloaded, total int64) string {
	if total > 0 {
		pct := min(100.0, float64(downloaded)*100.0/float64(total))
		return i18n.TArgs("update.progress", humanSize(downloaded), humanSize(total), pct)
	}
	if downloaded > 0 {
		return i18n.TArgs("update.progressUnknown", humanSize(downloaded))
	}
	return i18n.T("update.downloading")
}

func assetBaseFromURL(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		base := path.Base(u.Path)
		if base != "" && base != "." && base != "/" {
			return base
		}
	}
	return ""
}

func cleanupStaleUpdateDirs(keepDir string) {
	parent := filepath.Dir(keepDir)
	keepBase := filepath.Base(keepDir)
	entries, err := os.ReadDir(parent)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() != keepBase {
			_ = os.RemoveAll(filepath.Join(parent, entry.Name()))
		}
	}
}

func installerPlatformHint(goos string) string {
	switch goos {
	case "darwin":
		return i18n.T("update.hintDarwin")
	case "windows":
		return i18n.T("update.hintWindows")
	case "linux":
		return i18n.T("update.hintLinux")
	default:
		return ""
	}
}

func normalizeVersionTag(v string) string {
	v = strings.TrimSpace(v)
	if v != "" && !strings.HasPrefix(v, "v") && !strings.HasPrefix(v, "V") {
		return "v" + v
	}
	return v
}

func normalizeMygoVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || strings.EqualFold(v, "dev") {
		return ""
	}
	if strings.HasPrefix(v, "v") || strings.HasPrefix(v, "V") {
		v = v[1:]
	}
	return v
}

func sanitizeDirName(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "latest"
	}
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, v)
}

// updateModal 渲染程序内更新对话框：版本信息、Markdown 更新日志、实时下载进度条、校验徽章与安装重启操作。
func (a *workspaceState) updateModal() {
	ui.Dialog(a.updateOpenSig, func(panel ui.Element) {
		panel.Label(i18n.T("update.title")).Style(
			s.Width(560), s.MaxWidth(560), s.Padding(18, 20), s.Gap(12), s.Radius(12),
		)

		ui.Dynamic(func() {
			_ = a.rev.Get()
			// 顶部标题栏
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Row().Style(
					s.Size(28, 28), styleCenter, s.Radius(8),
					s.Background(palTokens.baseBg), borderAttr(1, palTokens.baseAccent.Alpha(0.25)),
				).Children(func() {
					ui.Icon(iconUpdateDownload).Style(s.Size(15, 15), s.TextColor(palTokens.baseAccent))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					title := i18n.T("update.title")
					if a.updateLatestVer != "" {
						title = i18n.TArgs("update.newVersionTitle", a.updateLatestVer)
					}
					ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText))
					if a.updateLatestVer != "" {
						ui.Text(i18n.TArgs("update.versionDiff", brand.AppVersion(), a.updateLatestVer)).
							Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					}
				})
				if a.updateLatestVer != "" {
					engineKey := "update.engineInstaller"
					if a.updateSignedEngine {
						engineKey = "update.engineSigned"
					}
					statusPill(i18n.T(engineKey), palTokens.baseAccent, palTokens.baseBg)
				}
				iconCloseBtn(i18n.T("settings.close"), func() {
					a.updateOpen = false
					a.sync()
				})
			})

			ui.Box().Style(styleDividerH)

			switch a.updatePhase {
			case updateChecking:
				ui.Row().Style(s.Width(s.Fill), s.Padding(20, 8), s.Gap(10), styleCenter).Children(func() {
					ui.Spinner().Style(s.Size(18, 18))
					ui.Text(i18n.T("update.checking")).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				})

			case updateUpToDate:
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(14, 14), s.Gap(10), s.Align(s.Center), s.Radius(8),
					s.Background(palTokens.successBg), borderAttr(1, palTokens.successFg.Alpha(0.25)),
				).Children(func() {
					ui.Icon(iconCheck).Style(s.Size(18, 18), s.TextColor(palTokens.successFg))
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text(i18n.T("settings.updateLatest")).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(palTokens.successFg))
						ui.Text(i18n.TArgs("update.upToDateDesc", brand.AppVersion())).Style(s.FontSize(11), s.TextColor(palTokens.sidebarText))
					})
				})

			case updateError:
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(12, 14), s.Gap(10), s.Align(s.Center), s.Radius(8),
					s.Background(palTokens.dangerBg), borderAttr(1, palTokens.dangerFg.Alpha(0.25)),
				).Children(func() {
					ui.Icon(iconAlert).Style(s.Size(16, 16), s.TextColor(palTokens.dangerFg))
					ui.Text(a.updateStatus).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(palTokens.dangerFg)).Selectable()
				})
			}

			if a.updateActionErr != "" && a.updatePhase != updateError {
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Align(s.Center), s.Radius(8),
					s.Background(palTokens.dangerBg), borderAttr(1, palTokens.dangerFg.Alpha(0.25)),
				).Children(func() {
					ui.Icon(iconAlert).Style(s.Size(15, 15), s.TextColor(palTokens.dangerFg))
					ui.Text(a.updateActionErr).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(palTokens.dangerFg)).Selectable()
				})
			}

			// Release Notes (使用 MyGo 1.0 原生 Markdown 渲染)
			if a.updateLatestVer != "" && (a.updatePhase == updateAvailable || a.updatePhase == updateDownloading || a.updatePhase == updateVerifying || a.updatePhase == updateReadyRelaunch || a.updatePhase == updateReadyInstaller || a.updatePhase == updateError) {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(i18n.T("update.releaseNotes")).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText))
						if a.updateAssetName != "" {
							label := a.updateAssetName
							if a.updateAssetSize > 0 {
								label += " · " + humanSize(a.updateAssetSize)
							}
							statusPill(label, palTokens.sameFg, palTokens.sameBg)
						}
					})
					notes := a.updateNotes
					if notes == "" {
						notes = i18n.T("update.noNotes")
					}
					ui.ScrollView().Style(
						s.Width(s.Fill), s.Height(190), s.Padding(10, 12+scrollbarTrackWidth, 10, 12), styleSubtleCard,
					).Children(func() {
						markdown.View(notes, &markdown.Options{
							PreserveLineBreaks: true,
							OnLink: func(url string) {
								a.openExternalURL(url)
							},
						})
					})
				})
			}

			// 实时下载与校验进度条（由独立信号驱动，避免整页重绘）
			if a.updatePhase == updateDownloading || a.updatePhase == updateVerifying {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 12), styleSubtleCard).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Spinner().Style(s.Size(13, 13))
						ui.Text(func() string {
							if txt := a.updateProgressTextSig.Get(); txt != "" {
								return txt
							}
							return a.updateStatus
						}).Style(s.Grow(1), s.FontSize(11), s.TextColor(palTokens.sidebarText))
					})
					ui.ProgressBar(a.updateProgressSig).Style(s.Width(s.Fill))
				})
			}

			// 下载/安装完成横幅
			if a.updatePhase == updateReadyRelaunch || a.updatePhase == updateReadyInstaller {
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(10, 12), s.Gap(6), s.Radius(8),
					s.Background(palTokens.successBg), borderAttr(1, palTokens.successFg.Alpha(0.28)),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(iconCheck).Style(s.Size(16, 16), s.TextColor(palTokens.successFg))
						ui.Text(a.updateStatus).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(palTokens.successFg))
						if a.updateChecksumOK {
							statusPill(i18n.T("update.checksumVerified"), palTokens.successFg, palTokens.cardBg)
						}
					})
					if a.updatePhase == updateReadyInstaller {
						if hint := installerPlatformHint(runtime.GOOS); hint != "" {
							ui.Text(hint).Style(s.FontSize(11), s.TextColor(palTokens.sidebarText))
						}
					}
				})
			}

			ui.Box().Style(styleDividerH)

			// 底部操作区
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				switch a.updatePhase {
				case updateAvailable:
					compactBtn(i18n.T("update.skipVersion"), nil, btnSecondary, false).
						OnClick(a.skipAvailableUpdate)
					if a.updateReleaseURL != "" {
						compactBtn(i18n.T("update.openReleasePage"), iconExternal, btnSecondary, false).
							OnClick(func() { a.openExternalURL(a.updateReleaseURL) })
					}
					ui.Box().Style(s.Grow(1))
					compactBtn(i18n.T("update.remindLater"), nil, btnSecondary, false).
						OnClick(func() { a.updateOpen = false; a.sync() })
					actionLabel := i18n.T("update.downloadNow")
					if a.updateSignedEngine {
						actionLabel = i18n.T("update.installNow")
					}
					canDownload := a.updateSignedEngine || (a.updateURL != "" && a.updateAssetName != "")
					if canDownload {
						toolbarBtn(actionLabel, iconUpdateDownload, btnPrimary, false).
							OnClick(a.startInAppUpdate)
					} else if a.updateURL != "" {
						toolbarBtn(i18n.T("update.openReleasePage"), iconExternal, btnPrimary, false).
							OnClick(func() { a.openExternalURL(a.updateURL) })
					}

				case updateDownloading, updateVerifying:
					ui.Box().Style(s.Grow(1))
					dangerBtn(i18n.T("update.cancelDownload"), nil, false).
						OnClick(a.cancelInAppUpdate)

				case updateReadyRelaunch:
					ui.Box().Style(s.Grow(1))
					compactBtn(i18n.T("update.remindLater"), nil, btnSecondary, false).
						OnClick(func() { a.updateOpen = false; a.sync() })
					toolbarBtn(i18n.T("update.relaunchNow"), iconSync, btnPrimary, false).
						OnClick(a.applyDownloadedUpdate)

				case updateReadyInstaller:
					compactBtn(i18n.T("update.showInFolder"), iconFolderOpen, btnSecondary, false).
						OnClick(a.revealDownloadedUpdate)
					ui.Box().Style(s.Grow(1))
					compactBtn(i18n.T("settings.close"), nil, btnSecondary, false).
						OnClick(func() { a.updateOpen = false; a.sync() })
					toolbarBtn(i18n.T("update.openInstaller"), iconExternal, btnPrimary, false).
						OnClick(a.applyDownloadedUpdate)

				case updateError:
					canRetryDownload := a.updateErrKind == updateErrDownload &&
						(a.updateSignedEngine || (a.updateURL != "" && a.updateAssetName != ""))
					if canRetryDownload {
						if a.updateReleaseURL != "" {
							compactBtn(i18n.T("update.openReleasePage"), iconExternal, btnSecondary, false).
								OnClick(func() { a.openExternalURL(a.updateReleaseURL) })
						}
						compactBtn(i18n.T("settings.checkUpdate"), iconSync, btnSecondary, a.updateChecking).
							OnClick(func() { a.checkForUpdates("") })
						ui.Box().Style(s.Grow(1))
						compactBtn(i18n.T("settings.close"), nil, btnSecondary, false).
							OnClick(func() { a.updateOpen = false; a.sync() })
						toolbarBtn(i18n.T("update.retryDownload"), iconUpdateDownload, btnPrimary, false).
							OnClick(a.startInAppUpdate)
					} else {
						compactBtn(i18n.T("settings.checkUpdate"), iconSync, btnSecondary, a.updateChecking).
							OnClick(func() { a.checkForUpdates("") })
						ui.Box().Style(s.Grow(1))
						toolbarBtn(i18n.T("settings.close"), nil, btnPrimary, false).
							OnClick(func() { a.updateOpen = false; a.sync() })
					}

				default:
					compactBtn(i18n.T("settings.checkUpdate"), iconSync, btnSecondary, a.updateChecking).
						OnClick(func() { a.checkForUpdates("") })
					ui.Box().Style(s.Grow(1))
					toolbarBtn(i18n.T("settings.close"), nil, btnPrimary, false).
						OnClick(func() { a.updateOpen = false; a.sync() })
				}
			})
		})
	})
}
