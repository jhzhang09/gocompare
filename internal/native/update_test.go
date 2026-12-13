package native

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strconv"
	"testing"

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
