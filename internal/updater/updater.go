// Package updater 提供 GoCompare 的版本检查、更新发现、安装包下载与 SHA-256 校验功能。
package updater

import (
	"bufio"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/netproxy"
)

// DefaultReleaseURL 是 GitHub 最新发布的默认查询地址。
const DefaultReleaseURL = "https://api.github.com/repos/jhzhang09/gocompare/releases/latest"

// DefaultReleasesListURL 是 GitHub 发布列表的默认查询地址（用于接收预发布版本）。
const DefaultReleasesListURL = "https://api.github.com/repos/jhzhang09/gocompare/releases?per_page=30"

// MaxResponseBytes 限制单次元数据响应读取上限为 1 MiB。
const MaxResponseBytes = 1 << 20

// MaxDownloadBytes 限制单次安装包下载上限为 512 MiB。
const MaxDownloadBytes = 512 << 20

// DownloadStallTimeout 限制下载流连续无数据到达的最大等待时长。
var DownloadStallTimeout = 45 * time.Second

var errDownloadStalled = errors.New("download stalled: no data received")

var (
	updaterTransportOnce sync.Once
	updaterTransport     *http.Transport
)

func httpTransport() *http.Transport {
	updaterTransportOnce.Do(func() {
		t := netproxy.Transport().Clone()
		t.ResponseHeaderTimeout = 30 * time.Second
		updaterTransport = t
	})
	return updaterTransport
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	if safeDownloadURL(req.URL.String()) == "" {
		return errors.New("refused non-HTTPS redirect")
	}
	return nil
}

// Release 代表远程发布的元数据。
type Release struct {
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []Asset   `json:"assets"`
}

// Asset 代表发布中附带的二进制或压缩包产物。
type Asset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// CheckResult 包含更新检查的完整结果。
type CheckResult struct {
	CurrentVersion string   `json:"current_version"`
	LatestVersion  string   `json:"latest_version"`
	HasUpdate      bool     `json:"has_update"`
	DownloadURL    string   `json:"download_url"`
	AssetName      string   `json:"asset_name,omitempty"`
	AssetSize      int64    `json:"asset_size,omitempty"`
	ChecksumsURL   string   `json:"checksums_url,omitempty"`
	ReleaseNotes   string   `json:"release_notes"`
	Release        *Release `json:"release,omitempty"`
	ETag           string   `json:"etag,omitempty"`
	NotModified    bool     `json:"not_modified,omitempty"`
}

// CheckOptions 配置一次更新检查请求的可选参数。
type CheckOptions struct {
	APIURL             string
	CurrentVersion     string
	Product            Product
	IncludePrereleases bool
	ETag               string
}

// Product 区分发布中的产物类别：同一个 Release 同时包含桌面应用安装包和 CLI 压缩包。
type Product int

const (
	// ProductCLI 匹配名称含 "cli" 的命令行压缩包。
	ProductCLI Product = iota
	// ProductApp 匹配桌面应用安装包（dmg、安装程序、deb、免安装包等）。
	ProductApp
)

// Check 查询远程发布地址，并与当前版本进行对比；下载地址按 product 选择对应产物。
// 若 apiURL 为空，则默认使用 DefaultReleaseURL。
func Check(ctx context.Context, apiURL string, currentVersion string, product Product) (*CheckResult, error) {
	return CheckWithOptions(ctx, CheckOptions{
		APIURL:         apiURL,
		CurrentVersion: currentVersion,
		Product:        product,
	})
}

// CheckAll 查询远程发布地址；当 includePrereleases 为真且使用默认地址时，
// 会从发布列表中选择最高的非草稿语义化版本（含预发布版本）。
func CheckAll(ctx context.Context, apiURL string, currentVersion string, product Product, includePrereleases bool) (*CheckResult, error) {
	return CheckWithOptions(ctx, CheckOptions{
		APIURL:             apiURL,
		CurrentVersion:     currentVersion,
		Product:            product,
		IncludePrereleases: includePrereleases,
	})
}

// CheckWithOptions 执行带条件缓存头（ETag）和协议校验的更新检查请求。
func CheckWithOptions(ctx context.Context, opts CheckOptions) (*CheckResult, error) {
	apiURL := opts.APIURL
	useList := false
	if apiURL == "" {
		if opts.IncludePrereleases {
			apiURL = DefaultReleasesListURL
			useList = true
		} else {
			apiURL = DefaultReleaseURL
		}
	}
	if safeDownloadURL(apiURL) == "" {
		return nil, errors.New("refused non-HTTPS update URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create update request: %w", err)
	}
	req.Header.Set("User-Agent", "GoCompare/"+opts.CurrentVersion)
	req.Header.Set("Accept", "application/vnd.github.v3+json")
	if etag := strings.TrimSpace(opts.ETag); etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	client := &http.Client{
		Timeout:       15 * time.Second,
		Transport:     httpTransport(),
		CheckRedirect: checkRedirect,
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch update info: %w", err)
	}
	defer resp.Body.Close()

	respETag := strings.TrimSpace(resp.Header.Get("ETag"))
	if resp.StatusCode == http.StatusNotModified {
		return &CheckResult{
			CurrentVersion: opts.CurrentVersion,
			ETag:           cmp.Or(respETag, strings.TrimSpace(opts.ETag)),
			NotModified:    true,
		}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d from update server", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read update response: %w", err)
	}

	var rel Release
	trimmed := strings.TrimSpace(string(data))
	if useList || strings.HasPrefix(trimmed, "[") {
		var list []Release
		if err := json.Unmarshal(data, &list); err != nil {
			return nil, fmt.Errorf("parse releases JSON: %w", err)
		}
		best, ok := pickHighestRelease(list, opts.IncludePrereleases)
		if !ok {
			return &CheckResult{
				CurrentVersion: opts.CurrentVersion,
				LatestVersion:  opts.CurrentVersion,
				ETag:           respETag,
			}, nil
		}
		rel = best
	} else {
		if err := json.Unmarshal(data, &rel); err != nil {
			return nil, fmt.Errorf("parse release JSON: %w", err)
		}
	}

	res := buildCheckResult(&rel, opts.CurrentVersion, opts.Product)
	res.ETag = respETag
	return res, nil
}

func pickHighestRelease(list []Release, includePrereleases bool) (Release, bool) {
	var best Release
	found := false
	for _, r := range list {
		if r.Draft {
			continue
		}
		if r.Prerelease && !includePrereleases {
			continue
		}
		if _, _, ok := parseSemver(r.TagName); !ok {
			continue
		}
		if !found || IsNewer(r.TagName, best.TagName) {
			best = r
			found = true
		}
	}
	return best, found
}

func buildCheckResult(rel *Release, currentVersion string, product Product) *CheckResult {
	hasUpdate := IsNewer(rel.TagName, currentVersion)
	res := &CheckResult{
		CurrentVersion: currentVersion,
		LatestVersion:  rel.TagName,
		HasUpdate:      hasUpdate,
		DownloadURL:    httpsOnly(rel.HTMLURL),
		ReleaseNotes:   rel.Body,
		Release:        rel,
	}

	// 尝试寻找与当前平台匹配的产物；下载地址只接受 https（或回环测试地址），避免把服务端返回的任意 scheme 展示给用户。
	if asset := FindAsset(rel.Assets, runtime.GOOS, runtime.GOARCH, product); asset != nil && safeDownloadURL(asset.BrowserDownloadURL) != "" {
		res.DownloadURL = asset.BrowserDownloadURL
		res.AssetName = asset.Name
		res.AssetSize = asset.Size
	}
	if sumAsset := FindChecksumsAsset(rel.Assets); sumAsset != nil && safeDownloadURL(sumAsset.BrowserDownloadURL) != "" {
		res.ChecksumsURL = sumAsset.BrowserDownloadURL
	}
	return res
}

func httpsOnly(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	return raw
}

// safeDownloadURL 允许 https，以及供本地测试使用的 loopback http 地址。
func safeDownloadURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	if u.Scheme == "https" {
		return raw
	}
	if u.Scheme == "http" && isLoopbackHost(u.Hostname()) {
		return raw
	}
	return ""
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// FindChecksumsAsset 在发布产物中查找 SHA256SUMS 校验文件。
func FindChecksumsAsset(assets []Asset) *Asset {
	for i := range assets {
		lower := strings.ToLower(assets[i].Name)
		if lower == "sha256sums.txt" || lower == "sha256sums" {
			return &assets[i]
		}
	}
	return nil
}

// FetchExpectedSHA256 下载校验和文件并提取指定产物名对应的 SHA-256 十六进制摘要。
func FetchExpectedSHA256(ctx context.Context, checksumsURL, assetName string) (string, error) {
	if safeDownloadURL(checksumsURL) == "" {
		return "", errors.New("invalid checksums URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, checksumsURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "GoCompare-Updater")
	client := &http.Client{
		Timeout:       15 * time.Second,
		Transport:     httpTransport(),
		CheckRedirect: checkRedirect,
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("checksums HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes))
	if err != nil {
		return "", err
	}
	return ParseChecksum(string(data), assetName)
}

// ParseChecksum 从 sha256sum 输出中解析指定文件名对应的 64 位十六进制 SHA-256。
func ParseChecksum(content, assetName string) (string, error) {
	want := filepath.Base(assetName)
	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(fields[0])
		name := strings.TrimPrefix(fields[1], "*")
		name = filepath.Base(name)
		if name == want && len(hash) == 64 {
			if _, err := hex.DecodeString(hash); err == nil {
				return hash, nil
			}
		}
	}
	return "", fmt.Errorf("checksum not found for %s", want)
}

// VerifyFileSHA256 校验本地已有常规文件的 SHA-256 是否与期望值一致（用于安全复用本地缓存）。
func VerifyFileSHA256(filePath, expectedSHA256 string) (bool, error) {
	expected := strings.ToLower(strings.TrimSpace(expectedSHA256))
	if len(expected) != 64 {
		return false, nil
	}
	if _, err := hex.DecodeString(expected); err != nil {
		return false, nil
	}
	info, err := os.Lstat(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if !info.Mode().IsRegular() || info.Size() > MaxDownloadBytes {
		return false, nil
	}
	f, err := os.Open(filePath)
	if err != nil {
		return false, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, MaxDownloadBytes+1))
	if err != nil {
		return false, err
	}
	if n > MaxDownloadBytes {
		return false, nil
	}
	return hex.EncodeToString(h.Sum(nil)) == expected, nil
}

// DownloadAsset 将更新产物安全下载至 destDir/filename，实时汇报进度并在完成后校验 SHA-256。
func DownloadAsset(ctx context.Context, downloadURL, destDir, filename, expectedSHA256 string, onProgress func(downloaded, total int64)) (string, error) {
	if safeDownloadURL(downloadURL) == "" {
		return "", errors.New("refused non-HTTPS download URL")
	}
	base := filepath.Base(strings.TrimSpace(filename))
	if base == "" || base == "." || base == "/" || base == ".." {
		return "", errors.New("invalid asset filename")
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", fmt.Errorf("create download directory: %w", err)
	}
	dlCtx, dlCancel := context.WithCancelCause(ctx)
	defer dlCancel(nil)
	req, err := http.NewRequestWithContext(dlCtx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", fmt.Errorf("create download request: %w", err)
	}
	req.Header.Set("User-Agent", "GoCompare-Updater")
	client := &http.Client{
		Transport:     httpTransport(),
		CheckRedirect: checkRedirect,
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("download update: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > MaxDownloadBytes {
		return "", fmt.Errorf("update asset exceeds %d bytes limit", MaxDownloadBytes)
	}

	stallTimeout := DownloadStallTimeout
	var stallTimer *time.Timer
	if stallTimeout > 0 {
		stallTimer = time.AfterFunc(stallTimeout, func() {
			dlCancel(errDownloadStalled)
		})
		defer stallTimer.Stop()
	}

	finalPath := filepath.Join(destDir, base)
	partPath := finalPath + ".part"
	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(partPath)
		}
	}()

	h := sha256.New()
	total := resp.ContentLength
	var downloaded int64
	buf := make([]byte, 32*1024)
	lastReport := time.Time{}

	for {
		if err := ctx.Err(); err != nil {
			_ = f.Close()
			return "", err
		}
		if errors.Is(context.Cause(dlCtx), errDownloadStalled) {
			_ = f.Close()
			return "", errDownloadStalled
		}
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if stallTimer != nil {
				stallTimer.Reset(stallTimeout)
			}
			downloaded += int64(n)
			if downloaded > MaxDownloadBytes {
				_ = f.Close()
				return "", fmt.Errorf("update asset exceeds %d bytes limit", MaxDownloadBytes)
			}
			if _, werr := f.Write(buf[:n]); werr != nil {
				_ = f.Close()
				return "", fmt.Errorf("write update file: %w", werr)
			}
			_, _ = h.Write(buf[:n])
			if onProgress != nil && (time.Since(lastReport) >= 50*time.Millisecond || rerr == io.EOF) {
				lastReport = time.Now()
				onProgress(downloaded, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = f.Close()
			if errors.Is(context.Cause(dlCtx), errDownloadStalled) {
				return "", errDownloadStalled
			}
			if err := ctx.Err(); err != nil {
				return "", err
			}
			return "", fmt.Errorf("read update stream: %w", rerr)
		}
	}
	if stallTimer != nil {
		stallTimer.Stop()
	}
	if onProgress != nil {
		onProgress(downloaded, total)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("close update file: %w", err)
	}

	if expected := strings.ToLower(strings.TrimSpace(expectedSHA256)); expected != "" {
		got := hex.EncodeToString(h.Sum(nil))
		if got != expected {
			return "", fmt.Errorf("SHA-256 mismatch: expected %s, got %s", expected, got)
		}
	}

	if err := os.Rename(partPath, finalPath); err != nil {
		return "", fmt.Errorf("finalize update file: %w", err)
	}
	cleanup = false
	return finalPath, nil
}

// IsNewer 比较远程版本是否严格高于当前版本。
// 支持带有前缀 "v" 的语义化版本（例如 v1.2.3 或 1.2.3-rc.1）；数字部分相同时，
// 正式版高于预发布版，预发布标识按 SemVer 规则逐段比较，构建元数据（+xxx）不参与比较。
// 当前版本不是合法版本（如 "dev"）时，只要远程是合法版本就认为有更新。
func IsNewer(remoteVer, currentVer string) bool {
	rNums, rPre, rOK := parseSemver(remoteVer)
	cNums, cPre, cOK := parseSemver(currentVer)
	if !rOK {
		return false
	}
	if !cOK {
		return true
	}
	for i := 0; i < max(len(rNums), len(cNums)); i++ {
		rVal, cVal := 0, 0
		if i < len(rNums) {
			rVal = rNums[i]
		}
		if i < len(cNums) {
			cVal = cNums[i]
		}
		if rVal != cVal {
			return rVal > cVal
		}
	}
	return comparePrerelease(rPre, cPre) > 0
}

// parseSemver 拆出数字段和预发布标识段。
func parseSemver(v string) ([]int, []string, bool) {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "v") || strings.HasPrefix(v, "V") {
		v = v[1:]
	}
	if idx := strings.IndexByte(v, '+'); idx >= 0 {
		v = v[:idx]
	}
	var pre []string
	if idx := strings.IndexByte(v, '-'); idx >= 0 {
		if v[idx+1:] == "" {
			return nil, nil, false
		}
		pre = strings.Split(v[idx+1:], ".")
		for _, id := range pre {
			if id == "" {
				return nil, nil, false
			}
		}
		v = v[:idx]
	}
	var nums []int
	for _, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, nil, false
		}
		nums = append(nums, n)
	}
	return nums, pre, len(nums) > 0
}

func parsePrereleaseNum(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// comparePrerelease 按 SemVer 第 11 条比较：无预发布标识的版本更高；
// 数字标识按数值、其他按 ASCII 比较，数字标识低于非数字标识，前缀相同时段数多者更高。
func comparePrerelease(a, b []string) int {
	switch {
	case len(a) == 0 && len(b) == 0:
		return 0
	case len(a) == 0:
		return 1
	case len(b) == 0:
		return -1
	}
	for i := 0; i < min(len(a), len(b)); i++ {
		an, aNum := parsePrereleaseNum(a[i])
		bn, bNum := parsePrereleaseNum(b[i])
		switch {
		case aNum && bNum:
			if an != bn {
				if an > bn {
					return 1
				}
				return -1
			}
		case aNum:
			return -1
		case bNum:
			return 1
		default:
			if c := strings.Compare(a[i], b[i]); c != 0 {
				return c
			}
		}
	}
	switch {
	case len(a) > len(b):
		return 1
	case len(a) < len(b):
		return -1
	}
	return 0
}

// archAliases 列出常见发布命名中与 GOARCH 等价的写法。
var archAliases = map[string][]string{
	"amd64": {"amd64", "x86_64", "x64"},
	"arm64": {"arm64", "aarch64"},
	"386":   {"386", "i386", "x86"},
}

// osAliases 列出常见发布命名中与 GOOS 等价的写法。
var osAliases = map[string][]string{
	"darwin":  {"darwin", "macos", "mac"},
	"windows": {"windows", "win"},
	"linux":   {"linux"},
}

// skipAssetSuffixes 是校验和、签名、SBOM、增量补丁等附属文件，不能作为完整安装包下载。
var skipAssetSuffixes = []string{".sha256", ".sha512", ".sig", ".asc", ".pem", ".sbom", ".spdx", ".json", ".txt", ".intoto.jsonl", ".delta"}

// extOS 是安装包格式本身隐含的平台：dmg、deb 的文件名里不一定带系统名。
var extOS = map[string]string{".dmg": "darwin", ".pkg": "darwin", ".deb": "linux", ".rpm": "linux", ".appimage": "linux", ".exe": "windows", ".msi": "windows"}

// FindAsset 按照产物类别、OS 和架构在产物列表中选择优先级最高的下载包。
// 名称按非字母数字切分成词后整词匹配，避免 "arm" 误中 "arm64"；
// 名称里没有任何架构词的 macOS 包（universal dmg）视为适用所有架构；
// 同一平台存在多种包格式时优先匹配安装程序（如 setup .exe 优于 portable .zip，.deb 优于 .tar.gz，.dmg 优于 .tar.gz）。
func FindAsset(assets []Asset, goos, goarch string, product Product) *Asset {
	goos = strings.ToLower(goos)
	wantOS := aliases(osAliases, goos)
	wantArch := aliases(archAliases, strings.ToLower(goarch))
	var best *Asset
	bestScore := -1
	for i := range assets {
		name := strings.ToLower(assets[i].Name)
		skip := false
		for _, suffix := range skipAssetSuffixes {
			if strings.HasSuffix(name, suffix) {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		words := map[string]bool{}
		for _, w := range strings.FieldsFunc(name, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
		}) {
			words[w] = true
		}
		if words["cli"] != (product == ProductCLI) {
			continue
		}
		ext := assetExt(name)
		osOK := anyWord(words, wantOS) || extOS[ext] == goos
		exactArch := anyWord(words, wantArch)
		archOK := exactArch || (goos == "darwin" && !hasArch(words))
		if !osOK || !archOK {
			continue
		}
		score := assetPriority(ext, words, goos, product, exactArch)
		if score > bestScore {
			bestScore = score
			best = &assets[i]
		}
	}
	return best
}

func assetExt(name string) string {
	for _, ext := range []string{".tar.gz", ".tar.xz", ".tgz"} {
		if strings.HasSuffix(name, ext) {
			return ext
		}
	}
	return path.Ext(name)
}

func assetPriority(ext string, words map[string]bool, goos string, product Product, exactArch bool) int {
	score := 10
	if product == ProductCLI {
		switch goos {
		case "windows":
			switch ext {
			case ".zip":
				score = 100
			case ".tar.gz", ".tgz":
				score = 60
			default:
				score = 20
			}
		default:
			switch ext {
			case ".tar.gz", ".tgz":
				score = 100
			case ".zip":
				score = 60
			default:
				score = 20
			}
		}
	} else {
		switch goos {
		case "darwin":
			switch ext {
			case ".dmg":
				score = 100
			case ".pkg":
				score = 90
			case ".zip":
				score = 50
			case ".tar.gz", ".tgz":
				score = 20
			}
		case "windows":
			switch ext {
			case ".msi":
				score = 100
			case ".exe":
				if words["setup"] || words["installer"] {
					score = 100
				} else {
					score = 90
				}
			case ".zip":
				score = 60
			case ".tar.gz", ".tgz":
				score = 20
			}
		case "linux":
			switch ext {
			case ".deb":
				score = 100
			case ".rpm":
				score = 95
			case ".appimage":
				score = 90
			case ".tar.gz", ".tgz":
				score = 60
			case ".zip":
				score = 50
			}
		}
	}
	if exactArch {
		score += 5
	}
	return score
}

func aliases(table map[string][]string, key string) []string {
	if list, ok := table[key]; ok {
		return list
	}
	return []string{key}
}

func hasArch(words map[string]bool) bool {
	for _, list := range archAliases {
		if anyWord(words, list) {
			return true
		}
	}
	return words["arm"]
}

func anyWord(words map[string]bool, candidates []string) bool {
	for _, c := range candidates {
		if words[c] {
			return true
		}
	}
	return false
}
