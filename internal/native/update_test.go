package native

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"gocompare/internal/config"
	"gocompare/internal/i18n"
	"gocompare/internal/updater"
)

func mockAssetForCurrentPlatform() string {
	switch runtime.GOOS {
	case "darwin":
		return "gocompare-99.0.0.dmg"
	case "windows":
		return "gocompare-setup-99.0.0-" + runtime.GOARCH + ".exe"
	default:
		if runtime.GOARCH == "arm64" {
			return "gocompare-99.0.0-linux-arm64.tar.gz"
		}
		return "gocompare_99.0.0_" + runtime.GOARCH + ".deb"
	}
}

func TestInAppUpdateFlowDownloadVerifyAndSkip(t *testing.T) {
	i18n.SetLanguage(i18n.ZhCN)
	t.Cleanup(func() { i18n.SetLanguage(i18n.ZhCN) })
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)

	payload := []byte("gocompare-v99-installer-binary-data")
	sum := sha256.Sum256(payload)
	wantHash := hex.EncodeToString(sum[:])
	assetName := mockAssetForCurrentPlatform()

	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/releases", func(w http.ResponseWriter, r *http.Request) {
		rel := updater.Release{
			TagName: "v99.0.0",
			Name:    "GoCompare v99.0.0",
			Body:    "## 本次更新\n- 升级至 **MyGo 1.0**\n- 支持程序内自动更新与校验",
			HTMLURL: "https://github.com/jhzhang09/gocompare/releases/tag/v99.0.0",
			Assets: []updater.Asset{
				{Name: assetName, Size: int64(len(payload)), BrowserDownloadURL: srv.URL + "/download/" + assetName},
				{Name: "SHA256SUMS.txt", BrowserDownloadURL: srv.URL + "/SHA256SUMS.txt"},
			},
		}
		_ = json.NewEncoder(w).Encode(rel)
	})
	mux.HandleFunc("/download/"+assetName, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	})
	mux.HandleFunc("/SHA256SUMS.txt", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(wantHash + "  " + assetName + "\n"))
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	a := &workspaceState{
		kind:        kindScratch,
		optionsOpen: true,
		inlineDiff:  true,
		updateState: updateState{
			autoCheckUpdates:  true,
			updateDownloadDir: t.TempDir(),
		},
	}
	a.ensureScratch()
	tt := ui.NewTester(a.view, 1380, 880)
	tt.Frame()

	// 触发更新检查并打开程序内更新弹窗。
	a.updateOpen = true
	a.checkForUpdates(srv.URL + "/releases")
	tt.Frame()

	if a.updatePhase != updateAvailable || a.updateLatestVer != "v99.0.0" {
		t.Fatalf("expected updateAvailable v99.0.0, got phase=%d ver=%q status=%q", a.updatePhase, a.updateLatestVer, a.updateStatus)
	}
	if !a.hasUnseenUpdateBadge() {
		t.Fatal("expected unseen update badge when update is available")
	}
	if !tt.HasText("v99.0.0") || !tt.HasText("本次更新") || !tt.HasText("下载更新") {
		t.Fatalf("expected update modal with release notes and download CTA, texts=%v", tt.Texts())
	}

	// 点击“下载更新”执行流式下载与 SHA-256 校验。
	if err := tt.Click(i18n.T("update.downloadNow")); err != nil {
		t.Fatalf("click downloadNow: %v", err)
	}
	tt.Frame()

	if a.updatePhase != updateReadyInstaller {
		t.Fatalf("expected updateReadyInstaller, got phase=%d status=%q", a.updatePhase, a.updateStatus)
	}
	if !a.updateChecksumOK {
		t.Fatal("expected SHA-256 checksum verification to succeed")
	}
	if _, err := os.Stat(a.updateInstalledPath); err != nil {
		t.Fatalf("downloaded installer missing at %q: %v", a.updateInstalledPath, err)
	}
	if !tt.HasText(i18n.T("update.checksumVerified")) || !tt.HasText(i18n.T("update.openInstaller")) {
		t.Fatalf("expected verified badge and open installer button, texts=%v", tt.Texts())
	}

	// 测试跳过该版本：持久化至 config 且隐藏未读更新角标。
	a.skipAvailableUpdate()
	tt.Frame()
	if a.skippedVersion != "v99.0.0" || a.updateOpen {
		t.Fatalf("skipAvailableUpdate state unexpected: skipped=%q open=%v", a.skippedVersion, a.updateOpen)
	}
	if a.hasUnseenUpdateBadge() {
		t.Fatal("skipped version must hide unseen update badge")
	}
	loaded := config.Load()
	if loaded.SkippedVersion != "v99.0.0" {
		t.Fatalf("expected persisted SkippedVersion=v99.0.0, got %+v", loaded)
	}
}

func TestUpdateSettingsPersistenceAndCommandPalette(t *testing.T) {
	i18n.SetLanguage(i18n.ZhCN)
	t.Cleanup(func() { i18n.SetLanguage(i18n.ZhCN) })
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)

	a := &workspaceState{
		kind:        kindScratch,
		optionsOpen: true,
		inlineDiff:  true,
		updateState: updateState{
			autoCheckUpdates: true,
		},
	}
	a.ensureScratch()
	tt := ui.NewTester(a.view, 1380, 880)
	tt.Frame()

	// 1. 测试通过 Cmd+K 打开命令面板并切换 Diff 连接带。
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !a.cmdPalette.Open.Peek() {
		t.Fatal("Cmd+K did not open command palette")
	}
	if !tt.HasText(i18n.T("nav.checkUpdate")) {
		t.Fatalf("expected update command in palette, texts=%v", tt.Texts())
	}
	a.runCommand("action:toggle-connectors")
	tt.Frame()
	if !a.diffConnectors || !a.activeDiff().Connectors {
		t.Fatalf("expected diff connectors enabled, state=%v diff=%v", a.diffConnectors, a.activeDiff().Connectors)
	}
	a.cmdPalette.Open.Set(false)
	tt.Frame()

	// 2. 测试更新偏好持久化（自动检查 + 预发布通道）。
	a.setAutoCheckUpdates(false)
	a.setIncludePrereleases(true)
	loaded := config.Load()
	if loaded.AutoCheckEnabled() {
		t.Fatal("expected AutoCheckEnabled=false after toggle")
	}
	if !loaded.IncludePrereleases {
		t.Fatal("expected IncludePrereleases=true after toggle")
	}
}

func TestMyGo1ReactiveHygieneLightAndDark(t *testing.T) {
	i18n.SetLanguage(i18n.ZhCN)
	t.Cleanup(func() { i18n.SetLanguage(i18n.ZhCN) })

	for name, builder := range map[string]func(*workspaceState) func(){
		"view":      func(a *workspaceState) func() { return a.view },
		"shellView": func(a *workspaceState) func() { return a.shellView },
	} {
		t.Run(name, func(t *testing.T) {
			a := &workspaceState{
				kind:        kindScratch,
				optionsOpen: true,
				inlineDiff:  true,
			}
			a.ensureScratch()
			tt := ui.NewTester(builder(a), 1380, 880)
			for _, dark := range []bool{false, true} {
				tt.SetDark(dark)
				tt.Frame()
			}
			if u := tt.Untracked(); len(u) > 0 {
				t.Errorf("%s has untracked reads: %v", name, u)
			}
			if se := tt.StaticEffects(); len(se) > 0 {
				t.Errorf("%s has static effects: %v", name, se)
			}
			if ow := tt.OwnedWrites(); len(ow) > 0 {
				t.Errorf("%s has owned writes: %v", name, ow)
			}
		})
	}
}

func TestSettingsModalScrollbarClearanceAndI18n(t *testing.T) {
	i18n.SetLanguage(i18n.ZhCN)
	t.Cleanup(func() { i18n.SetLanguage(i18n.ZhCN) })
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)

	// 验证全局主题统一配置了更纤细的滚动条轨道与滑块样式。
	for _, dark := range []bool{false, true} {
		th := buildPresetTheme(paletteClassic, dark)
		if th.ScrollbarStyle.TrackWidth != scrollbarTrackWidth || th.ScrollbarStyle.ThumbWidth != scrollbarThumbWidth {
			t.Fatalf("dark=%v unexpected ScrollbarStyle: %+v", dark, th.ScrollbarStyle)
		}
		hc := buildPresetThemeWithPrefs(paletteClassic, dark, ui.Preferences{HighContrast: true})
		if hc.ScrollbarStyle.Thumb.A <= th.ScrollbarStyle.Thumb.A {
			t.Fatalf("dark=%v high-contrast scrollbar thumb alpha did not increase: %v -> %v", dark, th.ScrollbarStyle.Thumb.A, hc.ScrollbarStyle.Thumb.A)
		}
	}

	a := &workspaceState{
		kind:          kindScratch,
		optionsOpen:   true,
		inlineDiff:    true,
		settingsOpen:  true,
		settingsTheme: 1,
		updateState: updateState{
			autoCheckUpdates: true,
			updateLatestVer:  "v9.9.9",
			lastUpdateCheck:  "2026-12-13T12:27:00Z",
		},
	}
	a.ensureScratch()

	// 在较矮的窗口高度（640px）下强制触发设置弹窗内部滚动，验证滚动条不遮挡任何控件。
	tt := ui.NewTester(a.view, 1180, 640)
	tt.SetDark(true)
	tt.Frame()

	// 1. 绝不允许出现未翻译的原始 i18n 键或 fmt 占位错误。
	for _, txt := range tt.Texts() {
		for _, bad := range []string{
			"settings.autoCheckUpdate",
			"settings.includePrereleasesHint",
			"settings.lastChecked",
			"update.badgeAvailable",
			"%!(EXTRA",
		} {
			if strings.Contains(txt, bad) {
				t.Fatalf("found untranslated i18n text %q (matched %q)", txt, bad)
			}
		}
	}
	for _, want := range []string{
		i18n.T("settings.autoCheckUpdates"),
		i18n.T("settings.autoCheckUpdateHint"),
		i18n.T("settings.includePrereleasesHint"),
		i18n.T("settings.close"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("missing localized text %q in settings modal; got %v", want, tt.Texts())
		}
	}

	// 2. 找到设置弹窗对话框范围与固定在底部的“关闭”按钮。
	dialogRect, ok := tt.Find(i18n.T("settings.title"))
	if !ok {
		t.Fatal("settings dialog not found")
	}
	closeBefore, ok := tt.Find(i18n.T("settings.close"))
	if !ok {
		t.Fatal("settings close button not found before scrolling")
	}

	// 将鼠标悬停在滚动区并向下滚动到底部，使右侧滚动条处于可见状态。
	scrollCenter := ui.Point{X: dialogRect.X + dialogRect.W/2, Y: dialogRect.Y + dialogRect.H/2}
	tt.MoveTo(scrollCenter)
	tt.Scroll(scrollCenter, 0, 260)
	tt.Frame()

	// 滚动后，顶部标题和底部“关闭”按钮必须保持原位、固定在滚动区外且可见。
	closeAfter, ok := tt.Find(i18n.T("settings.close"))
	if !ok {
		t.Fatal("settings close button not found after scrolling")
	}
	if closeAfter.Y != closeBefore.Y {
		t.Fatalf("close button moved while scrolling body: before=%+v after=%+v", closeBefore, closeAfter)
	}

	// 3. 验证滚动区内的右对齐按钮与右侧滚动条轨道保持安全间距（右边缘 <= 滚动条轨道左边缘）。
	// settingsModal 面板水平内边距为 20 DIP，滚动条轨道位于滚动区最右侧 scrollbarTrackWidth 区域内。
	scrollRightEdge := dialogRect.X + dialogRect.W - 20
	trackLeft := scrollRightEdge - scrollbarTrackWidth
	for _, label := range []string{i18n.T("settings.checkUpdate"), i18n.T("nav.about")} {
		btnRect, found := tt.Find(label)
		if !found {
			t.Fatalf("control %q not found inside scrolled settings modal", label)
		}
		if btnRect.X+btnRect.W > trackLeft {
			t.Fatalf("control %q right edge %.1f overlaps scrollbar track starting at %.1f (dialogRect=%+v, btnRect=%+v)",
				label, btnRect.X+btnRect.W, trackLeft, dialogRect, btnRect)
		}
	}

	if snapDir := os.Getenv("GOCOMPARE_SNAPSHOT_DIR"); snapDir != "" {
		if err := os.MkdirAll(snapDir, 0o755); err != nil {
			t.Fatalf("mkdir snapshot dir: %v", err)
		}
		f, err := os.Create(filepath.Join(snapDir, "settings-modal-dark.png"))
		if err != nil {
			t.Fatalf("create snapshot png: %v", err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatalf("encode snapshot png: %v", err)
		}
	}
}

func TestNormalizeMygoVersion(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"v1.3.1", "1.3.1"},
		{"V1.3.1-rc.1", "1.3.1-rc.1"},
		{"1.3.1", "1.3.1"},
		{"dev", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := normalizeMygoVersion(tc.in); got != tc.want {
			t.Errorf("normalizeMygoVersion(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestInAppUpdateFailClosedWithoutChecksums(t *testing.T) {
	i18n.SetLanguage(i18n.ZhCN)
	t.Cleanup(func() { i18n.SetLanguage(i18n.ZhCN) })

	payload := []byte("gocompare-v99-installer-binary")
	sum := sha256.Sum256(payload)
	wantHash := hex.EncodeToString(sum[:])
	assetName := mockAssetForCurrentPlatform()

	// Case 1: 发布产物缺少 SHA256SUMS.txt 时必须拒绝无校验下载。
	var srvNoSum *httptest.Server
	var dlHitsNoSum atomic.Int32
	srvNoSum = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases":
			_ = json.NewEncoder(w).Encode(updater.Release{
				TagName: "v99.0.0",
				HTMLURL: "https://github.com/jhzhang09/gocompare/releases/tag/v99.0.0",
				Assets: []updater.Asset{
					{Name: assetName, Size: int64(len(payload)), BrowserDownloadURL: srvNoSum.URL + "/download/" + assetName},
				},
			})
		case "/download/" + assetName:
			dlHitsNoSum.Add(1)
			_, _ = w.Write(payload)
		}
	}))
	defer srvNoSum.Close()

	a := &workspaceState{
		kind:        kindScratch,
		updateState: updateState{updateOpen: true, updateDownloadDir: t.TempDir()},
	}
	a.ensureScratch()
	a.checkForUpdates(srvNoSum.URL + "/releases")
	a.startInAppUpdate()
	if a.updatePhase != updateError || a.updateStatus != i18n.T("update.checksumMissing") {
		t.Fatalf("expected fail-closed checksumMissing error, got phase=%d status=%q", a.updatePhase, a.updateStatus)
	}
	if dlHitsNoSum.Load() != 0 || a.updateInstalledPath != "" {
		t.Fatalf("download must not run when SHA256SUMS.txt is missing (hits=%d path=%q)", dlHitsNoSum.Load(), a.updateInstalledPath)
	}

	// Case 2: SHA256SUMS.txt 拉取返回 HTTP 500 时中止下载并提供重试按钮，恢复后点击重试可成功完成。
	var failSums atomic.Bool
	failSums.Store(true)
	var srvRecover *httptest.Server
	srvRecover = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases":
			_ = json.NewEncoder(w).Encode(updater.Release{
				TagName: "v99.0.0",
				HTMLURL: "https://github.com/jhzhang09/gocompare/releases/tag/v99.0.0",
				Assets: []updater.Asset{
					{Name: assetName, Size: int64(len(payload)), BrowserDownloadURL: srvRecover.URL + "/download/" + assetName},
					{Name: "SHA256SUMS.txt", BrowserDownloadURL: srvRecover.URL + "/SHA256SUMS.txt"},
				},
			})
		case "/SHA256SUMS.txt":
			if failSums.Load() {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte(wantHash + "  " + assetName + "\n"))
		case "/download/" + assetName:
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			_, _ = w.Write(payload)
		}
	}))
	defer srvRecover.Close()

	b := &workspaceState{
		kind:        kindScratch,
		updateState: updateState{updateOpen: true, updateDownloadDir: t.TempDir()},
	}
	b.ensureScratch()
	tt := ui.NewTester(b.view, 1380, 880)
	tt.Frame()

	b.checkForUpdates(srvRecover.URL + "/releases")
	tt.Frame()
	if err := tt.Click(i18n.T("update.downloadNow")); err != nil {
		t.Fatalf("click downloadNow: %v", err)
	}
	tt.Frame()
	if b.updatePhase != updateError || b.updateErrKind != updateErrDownload {
		t.Fatalf("expected download error on checksum HTTP 500, got phase=%d errKind=%d status=%q", b.updatePhase, b.updateErrKind, b.updateStatus)
	}
	if !tt.HasText(i18n.T("update.retryDownload")) {
		t.Fatalf("expected retryDownload button on download error, texts=%v", tt.Texts())
	}

	failSums.Store(false)
	if err := tt.Click(i18n.T("update.retryDownload")); err != nil {
		t.Fatalf("click retryDownload: %v", err)
	}
	tt.Frame()
	if b.updatePhase != updateReadyInstaller || !b.updateChecksumOK {
		t.Fatalf("expected retry to succeed into updateReadyInstaller, got phase=%d checksumOK=%v status=%q", b.updatePhase, b.updateChecksumOK, b.updateStatus)
	}
}

func TestInAppUpdateSilentCheckErrorAndThrottle(t *testing.T) {
	i18n.SetLanguage(i18n.ZhCN)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	prevTime := "2026-12-13T10:00:00Z"
	a := &workspaceState{
		updateState: updateState{
			updatePhase:     updateIdle,
			lastUpdateCheck: prevTime,
		},
	}
	a.checkForUpdatesWithMode(srv.URL, true)
	if a.updatePhase != updateIdle || a.updateStatus != "" || a.lastUpdateCheck != prevTime {
		t.Fatalf("silent failure polluted state: phase=%d status=%q last=%q", a.updatePhase, a.updateStatus, a.lastUpdateCheck)
	}

	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	if !a.shouldSkipAutoCheck(now) {
		t.Fatal("expected shouldSkipAutoCheck=true within autoCheckInterval")
	}
	if a.shouldSkipAutoCheck(now.Add(autoCheckInterval)) {
		t.Fatal("expected shouldSkipAutoCheck=false once autoCheckInterval elapsed")
	}
}

func TestInAppUpdateRecheckClearsStaleFields(t *testing.T) {
	i18n.SetLanguage(i18n.ZhCN)
	assetName := mockAssetForCurrentPlatform()
	var failCheck atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failCheck.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(updater.Release{
			TagName: "v99.0.0",
			Body:    "New notes",
			HTMLURL: "https://github.com/jhzhang09/gocompare/releases/tag/v99.0.0",
			Assets: []updater.Asset{
				{Name: assetName, Size: 2048, BrowserDownloadURL: "https://example.com/" + assetName},
			},
		})
	}))
	defer srv.Close()

	a := &workspaceState{}
	a.checkForUpdates(srv.URL)
	if a.updateLatestVer != "v99.0.0" || a.updateAssetName != assetName || a.updateNotes == "" {
		t.Fatalf("unexpected initial check state: ver=%q asset=%q notes=%q", a.updateLatestVer, a.updateAssetName, a.updateNotes)
	}

	failCheck.Store(true)
	a.checkForUpdates(srv.URL)
	if a.updatePhase != updateError || a.updateErrKind != updateErrCheck {
		t.Fatalf("expected updateError(check), got phase=%d kind=%d", a.updatePhase, a.updateErrKind)
	}
	if a.updateLatestVer != "" || a.updateNotes != "" || a.updateAssetName != "" || a.updateURL != "" {
		t.Fatalf("stale fields survived re-check: ver=%q notes=%q asset=%q url=%q", a.updateLatestVer, a.updateNotes, a.updateAssetName, a.updateURL)
	}
}

func TestInAppUpdateCacheReuse(t *testing.T) {
	i18n.SetLanguage(i18n.ZhCN)
	payload := []byte("cached-installer-bytes")
	sum := sha256.Sum256(payload)
	wantHash := hex.EncodeToString(sum[:])
	assetName := mockAssetForCurrentPlatform()

	dlDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dlDir, assetName), payload, 0o600); err != nil {
		t.Fatal(err)
	}

	var downloadHits atomic.Int32
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases":
			_ = json.NewEncoder(w).Encode(updater.Release{
				TagName: "v99.0.0",
				HTMLURL: "https://github.com/jhzhang09/gocompare/releases/tag/v99.0.0",
				Assets: []updater.Asset{
					{Name: assetName, Size: int64(len(payload)), BrowserDownloadURL: srv.URL + "/download/" + assetName},
					{Name: "SHA256SUMS.txt", BrowserDownloadURL: srv.URL + "/SHA256SUMS.txt"},
				},
			})
		case "/SHA256SUMS.txt":
			_, _ = w.Write([]byte(wantHash + "  " + assetName + "\n"))
		case "/download/" + assetName:
			downloadHits.Add(1)
			_, _ = w.Write(payload)
		}
	}))
	defer srv.Close()

	a := &workspaceState{
		kind: kindScratch,
		updateState: updateState{
			updateOpen:        true,
			updateDownloadDir: dlDir,
		},
	}
	a.ensureScratch()
	a.checkForUpdates(srv.URL + "/releases")
	a.startInAppUpdate()

	if downloadHits.Load() != 0 {
		t.Fatalf("expected cached package reuse with 0 downloads, got %d hits", downloadHits.Load())
	}
	if a.updatePhase != updateReadyInstaller || !a.updateChecksumOK || a.updateInstalledPath != filepath.Join(dlDir, assetName) {
		t.Fatalf("unexpected cache reuse state: phase=%d ok=%v path=%q", a.updatePhase, a.updateChecksumOK, a.updateInstalledPath)
	}
}

func TestInAppUpdateRelaunchGuardsDirtyAndBusy(t *testing.T) {
	i18n.SetLanguage(i18n.ZhCN)
	a := &workspaceState{
		kind: kindScratch,
		busy: true,
		updateState: updateState{
			updateOpen:         true,
			updatePhase:        updateReadyRelaunch,
			updateSignedEngine: true,
			updateLatestVer:    "v99.0.0",
			updateMygoUpdate:   &mygo.Update{Version: "99.0.0"},
		},
	}
	a.ensureScratch()
	tt := ui.NewTester(a.view, 1380, 880)
	tt.Frame()

	a.applyDownloadedUpdate()
	tt.Frame()
	if a.updateActionErr != i18n.T("status.closeBusy") || !tt.HasText(i18n.T("status.closeBusy")) {
		t.Fatalf("expected busy error in updateModal, got err=%q texts=%v", a.updateActionErr, tt.Texts())
	}

	a.busy = false
	a.updateActionErr = ""
	a.scratchPanes[0].buffer.Set("unsaved scratch edits\n")
	if !a.scratchUnsaved() {
		t.Fatal("expected scratchUnsaved() to be true")
	}

	a.applyDownloadedUpdate()
	if a.updateOpen || !a.confirm || a.pending == nil {
		t.Fatalf("expected confirm dialog on unsaved relaunch, got open=%v confirm=%v pending=%v", a.updateOpen, a.confirm, a.pending != nil)
	}
	a.pending()
	if !a.forceRelaunch {
		t.Fatal("expected confirmed pending relaunch callback to set forceRelaunch=true")
	}
}

func TestUpdateModalButtonBoundsZhAndEn(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(i18n.ZhCN) })

	for _, lang := range []i18n.Language{i18n.ZhCN, i18n.EnUS} {
		i18n.SetLanguage(lang)
		t.Run(string(lang), func(t *testing.T) {
			checkButtons := func(tt *ui.Tester, labels []string) {
				t.Helper()
				dialogRect, ok := tt.Find(i18n.T("update.title"))
				if !ok {
					t.Fatalf("update dialog not found (lang=%s)", lang)
				}
				findButton := func(label string) (ui.Rect, bool) {
					var best ui.Rect
					found := false
					for _, node := range tt.Access().Nodes {
						if node.Label == label && node.Bounds.W > 0 && node.Bounds.H > 0 {
							r := ui.Rect{
								X: float32(node.Bounds.X),
								Y: float32(node.Bounds.Y),
								W: float32(node.Bounds.W),
								H: float32(node.Bounds.H),
							}
							if r.Y >= dialogRect.Y && r.Y <= dialogRect.Y+dialogRect.H && (!found || r.Y > best.Y) {
								best = r
								found = true
							}
						}
					}
					return best, found
				}
				var prev ui.Rect
				for i, label := range labels {
					r, found := findButton(label)
					if !found {
						t.Fatalf("button %q not found (lang=%s, texts=%v)", label, lang, tt.Texts())
					}
					if r.X < dialogRect.X+12 || r.X+r.W > dialogRect.X+dialogRect.W-12 || r.Y < dialogRect.Y || r.Y+r.H > dialogRect.Y+dialogRect.H {
						t.Fatalf("button %q rect %+v escapes dialog %+v", label, r, dialogRect)
					}
					if i > 0 && prev.X+prev.W > r.X+0.5 {
						t.Fatalf("button %q (%+v) overlaps previous button (%+v)", label, r, prev)
					}
					prev = r
				}
			}

			a := &workspaceState{
				kind: kindScratch,
				updateState: updateState{
					updateOpen:       true,
					updatePhase:      updateAvailable,
					updateLatestVer:  "v99.0.0",
					updateNotes:      "## Notes\n- Item",
					updateURL:        "https://example.com/gocompare-99.0.0.dmg",
					updateReleaseURL: "https://github.com/jhzhang09/gocompare/releases/tag/v99.0.0",
					updateAssetName:  "gocompare-99.0.0.dmg",
				},
			}
			a.ensureScratch()
			tt := ui.NewTester(a.view, 1380, 880)
			tt.Frame()
			checkButtons(tt, []string{
				i18n.T("update.skipVersion"),
				i18n.T("update.openReleasePage"),
				i18n.T("update.remindLater"),
				i18n.T("update.downloadNow"),
			})

			a.updatePhase = updateReadyInstaller
			a.updateInstalledPath = filepath.Join(t.TempDir(), "gocompare-99.0.0.dmg")
			a.updateChecksumOK = true
			a.updateStatus = i18n.TArgs("update.readyInstaller", "gocompare-99.0.0.dmg")
			a.sync()
			tt.Frame()
			checkButtons(tt, []string{
				i18n.T("update.showInFolder"),
				i18n.T("settings.close"),
				i18n.T("update.openInstaller"),
			})

			a.updatePhase = updateError
			a.updateErrKind = updateErrDownload
			a.updateStatus = i18n.T("update.downloadFailed") + ": timeout"
			a.sync()
			tt.Frame()
			checkButtons(tt, []string{
				i18n.T("update.openReleasePage"),
				i18n.T("settings.checkUpdate"),
				i18n.T("settings.close"),
				i18n.T("update.retryDownload"),
			})
		})
	}
}
