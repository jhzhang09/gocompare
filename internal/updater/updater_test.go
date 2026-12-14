package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestIsNewer(t *testing.T) {
	tests := []struct {
		remote  string
		current string
		want    bool
	}{
		{"v1.2.4", "v1.2.3", true},
		{"v1.3.0", "v1.2.9", true},
		{"v2.0.0", "v1.9.9", true},
		{"v1.2.3", "v1.2.3", false},
		{"v1.2.2", "v1.2.3", false},
		{"1.2.4", "1.2.3", true},
		{"v1.2.4-rc1", "v1.2.3", true},
		{"v1.0.0", "dev", true},
		{"invalid", "v1.0.0", false},
		// 正式版高于同号预发布版，预发布按 SemVer 逐段比较。
		{"v1.0.0", "v1.0.0-rc1", true},
		{"v1.0.0-rc1", "v1.0.0", false},
		{"v1.0.0-rc.10", "v1.0.0-rc.2", true},
		{"v1.0.0-beta", "v1.0.0-alpha.1", true},
		{"v1.0.0-alpha.1", "v1.0.0-alpha", true},
		{"v1.0.0+build2", "v1.0.0+build1", false},
	}

	for _, tt := range tests {
		got := IsNewer(tt.remote, tt.current)
		if got != tt.want {
			t.Errorf("IsNewer(%q, %q) = %v; want %v", tt.remote, tt.current, got, tt.want)
		}
	}
}

func TestFindAsset(t *testing.T) {
	assets := []Asset{
		{Name: "gocompare-cli_1.0.0_darwin_arm64.tar.gz", BrowserDownloadURL: "https://example.com/darwin_arm64"},
		{Name: "gocompare-cli_1.0.0_linux_amd64.tar.gz", BrowserDownloadURL: "https://example.com/linux_amd64"},
		{Name: "gocompare-cli_1.0.0_windows_amd64.zip", BrowserDownloadURL: "https://example.com/windows_amd64"},
	}

	a := FindAsset(assets, "darwin", "arm64", ProductCLI)
	if a == nil || a.BrowserDownloadURL != "https://example.com/darwin_arm64" {
		t.Fatalf("unexpected darwin arm64 asset: %v", a)
	}

	a = FindAsset(assets, "windows", "amd64", ProductCLI)
	if a == nil || a.BrowserDownloadURL != "https://example.com/windows_amd64" {
		t.Fatalf("unexpected windows amd64 asset: %v", a)
	}

	a = FindAsset(assets, "freebsd", "386", ProductCLI)
	if a != nil {
		t.Fatalf("expected nil for unsupported platform, got: %v", a)
	}
}

func TestCheckUpdate(t *testing.T) {
	mockRelease := Release{
		TagName:     "v1.5.0",
		Name:        "Release 1.5.0",
		Body:        "Bug fixes and improvements",
		HTMLURL:     "https://github.com/jhzhang09/gocompare/releases/tag/v1.5.0",
		PublishedAt: time.Now(),
		Assets: []Asset{
			{Name: "gocompare-cli_1.5.0_darwin_arm64.tar.gz", BrowserDownloadURL: "https://dl.example.com/darwin_arm64"},
			{Name: "gocompare-cli_1.5.0_darwin_amd64.tar.gz", BrowserDownloadURL: "https://dl.example.com/darwin_amd64"},
		},
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/vnd.github.v3+json" {
			t.Errorf("missing or wrong Accept header: %s", r.Header.Get("Accept"))
		}
		_ = json.NewEncoder(w).Encode(mockRelease)
	}))
	defer ts.Close()

	ctx := context.Background()

	// 1. Current version older -> has update
	res, err := Check(ctx, ts.URL, "v1.4.0", ProductCLI)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if !res.HasUpdate {
		t.Errorf("expected HasUpdate = true")
	}
	if res.LatestVersion != "v1.5.0" {
		t.Errorf("expected LatestVersion v1.5.0, got %s", res.LatestVersion)
	}
	if res.ReleaseNotes != "Bug fixes and improvements" {
		t.Errorf("unexpected release notes: %s", res.ReleaseNotes)
	}

	// 2. Current version equal -> no update
	res, err = Check(ctx, ts.URL, "v1.5.0", ProductCLI)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if res.HasUpdate {
		t.Errorf("expected HasUpdate = false for identical version")
	}
}

func TestCheckUpdateErrors(t *testing.T) {
	// 1. Server returns 500
	tsErr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer tsErr.Close()

	_, err := Check(context.Background(), tsErr.URL, "v1.0.0", ProductCLI)
	if err == nil {
		t.Fatal("expected error on HTTP 500")
	}

	// 2. Server returns invalid JSON
	tsBadJSON := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json"))
	}))
	defer tsBadJSON.Close()

	_, err = Check(context.Background(), tsBadJSON.URL, "v1.0.0", ProductCLI)
	if err == nil {
		t.Fatal("expected error on invalid JSON")
	}
}

func TestFindAssetWholeWords(t *testing.T) {
	assets := []Asset{
		{Name: "gocompare-cli_1.0.0_linux_arm64.tar.gz.sha256", BrowserDownloadURL: "https://example.com/sum"},
		{Name: "gocompare-cli_1.0.0_linux_arm64.tar.gz", BrowserDownloadURL: "https://example.com/arm64"},
		{Name: "gocompare-cli_1.0.0_linux_arm.tar.gz", BrowserDownloadURL: "https://example.com/arm"},
	}
	if a := FindAsset(assets, "linux", "arm", ProductCLI); a == nil || a.BrowserDownloadURL != "https://example.com/arm" {
		t.Fatalf("arm matched %+v", a)
	}
	if a := FindAsset(assets, "linux", "arm64", ProductCLI); a == nil || a.BrowserDownloadURL != "https://example.com/arm64" {
		t.Fatalf("checksum or wrong asset matched %+v", a)
	}
}

func TestFindAssetByProduct(t *testing.T) {
	// 与 release.yml / package-cli.sh 的实际命名一致。
	assets := []Asset{
		{Name: "gocompare-cli_0.2.0_darwin_arm64.tar.gz"},
		{Name: "gocompare-cli_0.2.0_linux_amd64.tar.gz"},
		{Name: "gocompare-cli_0.2.0_windows_amd64.zip"},
		{Name: "gocompare-0.2.0.dmg"},
		{Name: "gocompare-setup-0.2.0-amd64.exe"},
		{Name: "gocompare-0.2.0-windows-arm64-portable.zip"},
		{Name: "gocompare_0.2.0_amd64.deb"},
		{Name: "gocompare-0.2.0-linux-arm64.tar.gz"},
		{Name: "SHA256SUMS.txt"},
	}
	cases := []struct {
		goos, goarch string
		product      Product
		want         string
	}{
		{"darwin", "arm64", ProductApp, "gocompare-0.2.0.dmg"},
		{"darwin", "amd64", ProductApp, "gocompare-0.2.0.dmg"},
		{"darwin", "arm64", ProductCLI, "gocompare-cli_0.2.0_darwin_arm64.tar.gz"},
		{"windows", "amd64", ProductApp, "gocompare-setup-0.2.0-amd64.exe"},
		{"windows", "arm64", ProductApp, "gocompare-0.2.0-windows-arm64-portable.zip"},
		{"windows", "amd64", ProductCLI, "gocompare-cli_0.2.0_windows_amd64.zip"},
		{"linux", "amd64", ProductApp, "gocompare_0.2.0_amd64.deb"},
		{"linux", "arm64", ProductApp, "gocompare-0.2.0-linux-arm64.tar.gz"},
		{"linux", "amd64", ProductCLI, "gocompare-cli_0.2.0_linux_amd64.tar.gz"},
	}
	for _, tc := range cases {
		a := FindAsset(assets, tc.goos, tc.goarch, tc.product)
		if a == nil || a.Name != tc.want {
			t.Errorf("%s/%s product %d = %+v, want %s", tc.goos, tc.goarch, tc.product, a, tc.want)
		}
	}
}

func TestCheckAllPrereleasesAndChecksums(t *testing.T) {
	releases := []Release{
		{TagName: "v2.1.0-draft", Draft: true, Prerelease: false},
		{
			TagName:    "v2.0.0-beta.1",
			Prerelease: true,
			Body:       "## Beta Notes\n- New features",
			HTMLURL:    "https://github.com/jhzhang09/gocompare/releases/tag/v2.0.0-beta.1",
			Assets: []Asset{
				{Name: "gocompare-2.0.0-beta.1.dmg", Size: 1024, BrowserDownloadURL: "https://example.com/beta.dmg"},
				{Name: "gocompare_2.0.0-beta.1_amd64.deb", Size: 1024, BrowserDownloadURL: "https://example.com/beta.deb"},
				{Name: "gocompare-2.0.0-beta.1-linux-arm64.tar.gz", Size: 1024, BrowserDownloadURL: "https://example.com/beta-arm64.tar.gz"},
				{Name: "gocompare-setup-2.0.0-beta.1-amd64.exe", Size: 1024, BrowserDownloadURL: "https://example.com/beta.exe"},
				{Name: "SHA256SUMS.txt", BrowserDownloadURL: "https://example.com/SHA256SUMS.txt"},
			},
		},
		{
			TagName:    "v1.9.0",
			Prerelease: false,
			Body:       "Stable release",
			HTMLURL:    "https://github.com/jhzhang09/gocompare/releases/tag/v1.9.0",
			Assets: []Asset{
				{Name: "gocompare-1.9.0.dmg", Size: 512, BrowserDownloadURL: "https://example.com/stable.dmg"},
				{Name: "gocompare_1.9.0_amd64.deb", Size: 512, BrowserDownloadURL: "https://example.com/stable.deb"},
				{Name: "gocompare-1.9.0-linux-arm64.tar.gz", Size: 512, BrowserDownloadURL: "https://example.com/stable-arm64.tar.gz"},
				{Name: "gocompare-setup-1.9.0-amd64.exe", Size: 512, BrowserDownloadURL: "https://example.com/stable.exe"},
				{Name: "SHA256SUMS.txt", BrowserDownloadURL: "https://example.com/stable-sums.txt"},
			},
		},
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(releases)
	}))
	defer ts.Close()

	// Stable channel ignores draft and prerelease.
	stable, err := CheckAll(context.Background(), ts.URL, "v1.8.0", ProductApp, false)
	if err != nil {
		t.Fatalf("CheckAll stable: %v", err)
	}
	if !stable.HasUpdate || stable.LatestVersion != "v1.9.0" || stable.ChecksumsURL != "https://example.com/stable-sums.txt" {
		t.Fatalf("unexpected stable result: %+v", stable)
	}

	// Prerelease channel picks the newer beta while skipping draft.
	pre, err := CheckAll(context.Background(), ts.URL, "v1.9.0", ProductApp, true)
	if err != nil {
		t.Fatalf("CheckAll prerelease: %v", err)
	}
	if !pre.HasUpdate || pre.LatestVersion != "v2.0.0-beta.1" || pre.ChecksumsURL != "https://example.com/SHA256SUMS.txt" {
		t.Fatalf("unexpected prerelease result: %+v", pre)
	}
}

func TestParseChecksum(t *testing.T) {
	body := "" +
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  gocompare-1.0.0.dmg\n" +
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb *./gocompare_1.0.0_amd64.deb\n" +
		"# comment line\n"
	if got, err := ParseChecksum(body, "gocompare-1.0.0.dmg"); err != nil || got != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("got %q err=%v", got, err)
	}
	if got, err := ParseChecksum(body, "gocompare_1.0.0_amd64.deb"); err != nil || got != "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" {
		t.Fatalf("got %q err=%v", got, err)
	}
	if got, err := ParseChecksum(body, "missing.exe"); err == nil || got != "" {
		t.Fatalf("expected error for missing asset, got %q err=%v", got, err)
	}
}

func TestDownloadAssetAndChecksumVerification(t *testing.T) {
	payload := []byte("gocompare-update-installer-payload-1234567890")
	sum := sha256.Sum256(payload)
	wantHash := hex.EncodeToString(sum[:])

	mux := http.NewServeMux()
	mux.HandleFunc("/pkg.tar.gz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	})
	mux.HandleFunc("/SHA256SUMS.txt", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(wantHash + "  pkg.tar.gz\n"))
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	// FetchExpectedSHA256
	gotHash, err := FetchExpectedSHA256(context.Background(), ts.URL+"/SHA256SUMS.txt", "pkg.tar.gz")
	if err != nil || gotHash != wantHash {
		t.Fatalf("FetchExpectedSHA256 = %q, %v; want %q", gotHash, err, wantHash)
	}

	// Verified download with progress callbacks.
	destDir := t.TempDir()
	var lastDone, lastTotal int64
	localPath, err := DownloadAsset(context.Background(), ts.URL+"/pkg.tar.gz", destDir, "pkg.tar.gz", gotHash, func(done, total int64) {
		lastDone, lastTotal = done, total
	})
	if err != nil {
		t.Fatalf("DownloadAsset failed: %v", err)
	}
	if lastDone != int64(len(payload)) || lastTotal != int64(len(payload)) {
		t.Fatalf("unexpected progress: %d/%d", lastDone, lastTotal)
	}
	data, err := os.ReadFile(localPath)
	if err != nil || string(data) != string(payload) {
		t.Fatalf("downloaded content mismatch: %q err=%v", string(data), err)
	}

	// Checksum mismatch removes temp file and fails cleanly.
	badHash := strings.Repeat("0", 64)
	if _, err := DownloadAsset(context.Background(), ts.URL+"/pkg.tar.gz", t.TempDir(), "pkg.tar.gz", badHash, nil); err == nil {
		t.Fatal("expected error on SHA-256 mismatch")
	}

	// Non-HTTPS external host is rejected.
	if _, err := DownloadAsset(context.Background(), "http://example.com/pkg.tar.gz", t.TempDir(), "pkg.tar.gz", "", nil); err == nil {
		t.Fatal("expected error on non-HTTPS remote URL")
	}

	// Cancelled context aborts download.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := DownloadAsset(ctx, ts.URL+"/pkg.tar.gz", t.TempDir(), "pkg.tar.gz", "", nil); err == nil {
		t.Fatal("expected error on canceled context")
	}
}

func TestFindAssetRealReleaseOrderAndDeltaExclusion(t *testing.T) {
	// 与 v1.3.1 GitHub Release 返回的字母顺序完全一致，并混入启用 MyGo 签名更新后的 .delta 与内部 .tar.gz。
	assets := []Asset{
		{Name: "SHA256SUMS.txt"},
		{Name: "gocompare-1.3.0-to-1.3.1-darwin-universal.delta"},
		{Name: "gocompare-1.3.0-to-1.3.1-linux-amd64.delta"},
		{Name: "gocompare-1.3.0-to-1.3.1-windows-amd64.delta"},
		{Name: "gocompare-1.3.1-darwin-universal.tar.gz"},
		{Name: "gocompare-1.3.1-linux-amd64.tar.gz"},
		{Name: "gocompare-1.3.1-linux-arm64.tar.gz"},
		{Name: "gocompare-1.3.1-windows-amd64-portable.zip"},
		{Name: "gocompare-1.3.1-windows-amd64.tar.gz"},
		{Name: "gocompare-1.3.1-windows-arm64-portable.zip"},
		{Name: "gocompare-1.3.1.dmg"},
		{Name: "gocompare-cli_1.3.1_darwin_amd64.tar.gz"},
		{Name: "gocompare-cli_1.3.1_darwin_arm64.tar.gz"},
		{Name: "gocompare-cli_1.3.1_linux_amd64.tar.gz"},
		{Name: "gocompare-cli_1.3.1_linux_arm64.tar.gz"},
		{Name: "gocompare-cli_1.3.1_windows_amd64.zip"},
		{Name: "gocompare-cli_1.3.1_windows_arm64.zip"},
		{Name: "gocompare-setup-1.3.1-amd64.exe"},
		{Name: "gocompare-setup-1.3.1-arm64.exe"},
		{Name: "gocompare_1.3.1_amd64.deb"},
		{Name: "gocompare_1.3.1_arm64.deb"},
	}

	cases := []struct {
		goos, goarch string
		product      Product
		want         string
	}{
		{"windows", "amd64", ProductApp, "gocompare-setup-1.3.1-amd64.exe"},
		{"windows", "arm64", ProductApp, "gocompare-setup-1.3.1-arm64.exe"},
		{"linux", "amd64", ProductApp, "gocompare_1.3.1_amd64.deb"},
		{"linux", "arm64", ProductApp, "gocompare_1.3.1_arm64.deb"},
		{"darwin", "arm64", ProductApp, "gocompare-1.3.1.dmg"},
		{"darwin", "amd64", ProductApp, "gocompare-1.3.1.dmg"},
		{"darwin", "arm64", ProductCLI, "gocompare-cli_1.3.1_darwin_arm64.tar.gz"},
		{"darwin", "amd64", ProductCLI, "gocompare-cli_1.3.1_darwin_amd64.tar.gz"},
		{"linux", "amd64", ProductCLI, "gocompare-cli_1.3.1_linux_amd64.tar.gz"},
		{"linux", "arm64", ProductCLI, "gocompare-cli_1.3.1_linux_arm64.tar.gz"},
		{"windows", "amd64", ProductCLI, "gocompare-cli_1.3.1_windows_amd64.zip"},
		{"windows", "arm64", ProductCLI, "gocompare-cli_1.3.1_windows_arm64.zip"},
	}
	for _, tc := range cases {
		got := FindAsset(assets, tc.goos, tc.goarch, tc.product)
		if got == nil || got.Name != tc.want {
			t.Errorf("%s/%s product=%d got %+v, want %s", tc.goos, tc.goarch, tc.product, got, tc.want)
		}
	}
}

func TestCheckWithOptionsETagNotModified(t *testing.T) {
	var seenIfNoneMatch string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenIfNoneMatch = r.Header.Get("If-None-Match")
		if seenIfNoneMatch == `"v1.5.0-etag"` {
			w.Header().Set("ETag", `"v1.5.0-etag"`)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1.5.0-etag"`)
		_ = json.NewEncoder(w).Encode(Release{
			TagName: "v1.5.0",
			HTMLURL: "https://github.com/jhzhang09/gocompare/releases/tag/v1.5.0",
		})
	}))
	defer ts.Close()

	first, err := CheckWithOptions(context.Background(), CheckOptions{
		APIURL:         ts.URL,
		CurrentVersion: "v1.4.0",
		Product:        ProductApp,
	})
	if err != nil {
		t.Fatalf("first CheckWithOptions failed: %v", err)
	}
	if first.ETag != `"v1.5.0-etag"` || first.NotModified || !first.HasUpdate {
		t.Fatalf("unexpected first check result: %+v", first)
	}

	second, err := CheckWithOptions(context.Background(), CheckOptions{
		APIURL:         ts.URL,
		CurrentVersion: "v1.4.0",
		Product:        ProductApp,
		ETag:           first.ETag,
	})
	if err != nil {
		t.Fatalf("second CheckWithOptions failed: %v", err)
	}
	if seenIfNoneMatch != `"v1.5.0-etag"` || !second.NotModified || second.ETag != `"v1.5.0-etag"` {
		t.Fatalf("expected 304 NotModified with ETag preserved, got %+v (If-None-Match=%q)", second, seenIfNoneMatch)
	}
}

func TestDownloadAssetStallTimeout(t *testing.T) {
	oldTimeout := DownloadStallTimeout
	DownloadStallTimeout = 80 * time.Millisecond
	t.Cleanup(func() { DownloadStallTimeout = oldTimeout })

	unblock := make(chan struct{})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1024")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("partial"))
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		<-unblock
	}))
	t.Cleanup(func() {
		close(unblock)
		ts.Close()
	})

	_, err := DownloadAsset(context.Background(), ts.URL+"/stalled.bin", t.TempDir(), "stalled.bin", "", nil)
	if err == nil {
		t.Fatal("expected stall error")
	}
	if errors.Is(err, context.Canceled) {
		t.Fatalf("stall error must not be misclassified as context.Canceled: %v", err)
	}
	if !strings.Contains(strings.ToLower(err.Error()), "stalled") {
		t.Fatalf("expected stalled error message, got %v", err)
	}
}

func TestVerifyFileSHA256(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "installer.bin")
	payload := []byte("verified-installer-payload")
	if err := os.WriteFile(p, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	want := hex.EncodeToString(sum[:])

	ok, err := VerifyFileSHA256(p, want)
	if err != nil || !ok {
		t.Fatalf("VerifyFileSHA256 valid = %v, %v", ok, err)
	}
	ok, err = VerifyFileSHA256(p, strings.Repeat("a", 64))
	if err != nil || ok {
		t.Fatalf("VerifyFileSHA256 wrong hash = %v, %v", ok, err)
	}
	ok, err = VerifyFileSHA256(filepath.Join(dir, "missing.bin"), want)
	if err != nil || ok {
		t.Fatalf("VerifyFileSHA256 missing = %v, %v", ok, err)
	}
}

func TestCheckRejectsInsecureCustomURL(t *testing.T) {
	if _, err := Check(context.Background(), "http://example.com/releases/latest", "v1.0.0", ProductApp); err == nil {
		t.Fatal("expected error for non-HTTPS custom API URL")
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/downgraded.json", http.StatusFound)
	}))
	defer ts.Close()

	if _, err := CheckAll(context.Background(), ts.URL, "v1.0.0", ProductApp, false); err == nil {
		t.Fatal("expected error for non-HTTPS redirect from update API")
	}
}
