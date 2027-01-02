//go:build !js

package app

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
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
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const defaultSDKRemoteBaseURL = "https://go.tilemcu.com"

var sdkPackIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func sdkRemoteBaseURL() string {
	base := strings.TrimSpace(os.Getenv("TILEMCU_SDK_BASE_URL"))
	if base == "" {
		base = defaultSDKRemoteBaseURL
	}
	return strings.TrimRight(base, "/")
}

// sdkSourceMode controls how desktop/CLI resolves external vendor SDK packs:
//   - "cloud" (default): cloud mirror first, falling back to official upstream_url
//   - "official": official upstream_url first (with SHA-256 check), falling back to cloud mirror
//   - "official-only": official upstream_url only (never contacts cloud mirror)
//   - "cloud-only": cloud mirror only
func sdkSourceMode() string {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("TILEMCU_SDK_SOURCE_MODE"))) {
	case "official", "upstream":
		return "official"
	case "official-only", "upstream-only":
		return "official-only"
	case "cloud-only":
		return "cloud-only"
	default:
		return "cloud"
	}
}

// sdkCacheDir stores downloaded SDK catalog metadata and extracted support
// packs on the desktop. Keeping it under the user cache directory means the
// standalone exe has no sdks directory beside it and still remains writable.
func sdkCacheDir() string {
	if custom := strings.TrimSpace(os.Getenv("TILEMCU_SDK_CACHE_DIR")); custom != "" {
		if abs, err := filepath.Abs(custom); err == nil {
			return abs
		}
		return custom
	}
	if cache, err := os.UserCacheDir(); err == nil && strings.TrimSpace(cache) != "" {
		return filepath.Join(cache, "TileMCU", "sdks")
	}
	return filepath.Join(tileMCUConfigDir(), "sdks")
}

func desktopSDKIndexCachePath() string {
	return filepath.Join(sdkCacheDir(), "index.json")
}

func desktopSDKIndexCacheExists() bool {
	st, err := os.Stat(desktopSDKIndexCachePath())
	return err == nil && !st.IsDir() && st.Size() > 0
}

func sdkCachePackDir(id string) string {
	id = strings.TrimSpace(id)
	if id == "" || !sdkPackIDRe.MatchString(id) {
		return ""
	}
	dir := filepath.Join(sdkCacheDir(), id)
	st, err := os.Stat(filepath.Join(dir, "manifest.json"))
	if err != nil || st.IsDir() {
		return ""
	}
	return dir
}

func loadDesktopRemoteSDKIndexPacks(seen map[string]bool) []*SDKPack {
	data, err := os.ReadFile(desktopSDKIndexCachePath())
	if err != nil {
		return nil
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	var raws []json.RawMessage
	if err := json.Unmarshal(data, &raws); err != nil {
		return nil
	}
	out := make([]*SDKPack, 0, len(raws))
	for _, raw := range raws {
		// Installed local manifests already win de-duplication by pack ID.
		// Check the first-level id without decoding the multi-KB targets map
		// so cached remote index entries for local packs cost almost nothing.
		if id := jsonRawStringField(raw, "id"); id != "" && seen[id] {
			continue
		}
		if p := parseSDKPackManifest(raw); p != nil {
			out = append(out, p)
		}
	}
	return out
}

func jsonRawStringField(raw []byte, key string) string {
	needle := []byte(`"` + key + `"`)
	i := bytes.Index(raw, needle)
	if i < 0 {
		return ""
	}
	j := i + len(needle)
	for j < len(raw) && (raw[j] == ' ' || raw[j] == '\t' || raw[j] == '\n' || raw[j] == '\r') {
		j++
	}
	if j >= len(raw) || raw[j] != ':' {
		return ""
	}
	j++
	for j < len(raw) && (raw[j] == ' ' || raw[j] == '\t' || raw[j] == '\n' || raw[j] == '\r') {
		j++
	}
	if j >= len(raw) || raw[j] != '"' {
		return ""
	}
	j++
	start := j
	for j < len(raw) {
		if raw[j] == '\\' {
			j += 2
			continue
		}
		if raw[j] == '"' {
			return string(raw[start:j])
		}
		j++
	}
	return ""
}

var (
	desktopHTTPOnce   sync.Once
	desktopHTTPClient *http.Client
)

func getDesktopHTTPClient() *http.Client {
	desktopHTTPOnce.Do(func() {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.Proxy = http.ProxyFromEnvironment
		tr.DialContext = (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext
		tr.TLSHandshakeTimeout = 15 * time.Second
		tr.ResponseHeaderTimeout = 30 * time.Second
		tr.ExpectContinueTimeout = 1 * time.Second
		desktopHTTPClient = &http.Client{Transport: tr}
	})
	return desktopHTTPClient
}

func desktopHTTPGet(rawURL string, timeout time.Duration) (*http.Response, context.CancelFunc, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		cancel()
		return nil, cancel, err
	}
	req.Header.Set("User-Agent", "TileMCU/desktop")
	resp, err := getDesktopHTTPClient().Do(req)
	if err != nil {
		cancel()
		return nil, cancel, err
	}
	return resp, cancel, nil
}

func fetchRemoteSDKIndexData() ([]byte, error) {
	base := sdkRemoteBaseURL()
	var lastErr error
	for _, rawURL := range []string{base + "/sdk/index.json.gz", base + "/sdk/index.json"} {
		resp, cancel, err := desktopHTTPGet(rawURL, 20*time.Second)
		if err != nil {
			lastErr = err
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		status := resp.StatusCode
		_ = resp.Body.Close()
		cancel()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if status != http.StatusOK {
			lastErr = fmt.Errorf("HTTP %d", status)
			continue
		}
		if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
			gz, gzErr := gzip.NewReader(bytes.NewReader(data))
			if gzErr != nil {
				lastErr = gzErr
				continue
			}
			plain, plainErr := io.ReadAll(io.LimitReader(gz, 64<<20))
			_ = gz.Close()
			if plainErr != nil {
				lastErr = plainErr
				continue
			}
			data = plain
		}
		data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
		var raws []json.RawMessage
		if err := json.Unmarshal(data, &raws); err != nil || len(raws) == 0 {
			lastErr = errors.New("芯片支持包目录格式无效")
			continue
		}
		return data, nil
	}
	if lastErr == nil {
		lastErr = errors.New("未知错误")
	}
	return nil, fmt.Errorf("无法下载芯片支持包目录：%w", lastErr)
}

var (
	desktopSDKIndexMu        sync.Mutex
	desktopSDKIndexInFlight  chan struct{}
	desktopSDKIndexLastOK    bool
	desktopSDKIndexLastErr   error
	desktopSDKIndexLastSaved bool
)

func refreshDesktopSDKIndex(force bool) (bool, error) {
	cachePath := desktopSDKIndexCachePath()
	if !force {
		if desktopSDKIndexCacheExists() {
			return false, nil
		}
	}
	desktopSDKIndexMu.Lock()
	if ch := desktopSDKIndexInFlight; ch != nil {
		desktopSDKIndexMu.Unlock()
		<-ch
		desktopSDKIndexMu.Lock()
		changed, err := desktopSDKIndexLastSaved, desktopSDKIndexLastErr
		desktopSDKIndexMu.Unlock()
		return changed, err
	}
	ch := make(chan struct{})
	desktopSDKIndexInFlight = ch
	desktopSDKIndexMu.Unlock()

	changed, err := doRefreshDesktopSDKIndex(cachePath)

	desktopSDKIndexMu.Lock()
	desktopSDKIndexLastOK = err == nil
	desktopSDKIndexLastSaved = changed
	desktopSDKIndexLastErr = err
	desktopSDKIndexInFlight = nil
	close(ch)
	desktopSDKIndexMu.Unlock()
	return changed, err
}

func doRefreshDesktopSDKIndex(cachePath string) (bool, error) {
	remote, err := fetchRemoteSDKIndexData()
	if err != nil {
		return false, err
	}
	if old, err := os.ReadFile(cachePath); err == nil && bytes.Equal(old, remote) {
		return false, nil
	}
	if err := os.MkdirAll(sdkCacheDir(), 0o755); err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(sdkCacheDir(), ".sdk-index-*.tmp")
	if err != nil {
		return false, err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		_ = tmp.Close()
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(remote); err != nil {
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	if err := os.Rename(tmpPath, cachePath); err != nil {
		return false, err
	}
	ok = true
	return true, nil
}

// ensureDesktopRemoteSDKIndexCached makes sure some SDK catalogue is cached,
// fetching it once when absent. It does not refresh an existing cache.
func ensureDesktopRemoteSDKIndexCached() error {
	if !desktopSDKIndexCacheExists() {
		if _, err := refreshDesktopSDKIndex(false); err != nil {
			return err
		}
	}
	if !desktopSDKIndexCacheExists() {
		return errors.New("芯片支持包目录尚未缓存")
	}
	// The caller reached here because the current in-memory catalog failed to
	// resolve a pack. Reload local packs + the cached remote catalogue so the
	// newly available manifests take effect immediately.
	ResetSDKPackCache()
	clearChipSDKSummaryCache()
	return nil
}

// refreshDesktopSDKIndexForResolution always asks the server for the latest
// SDK catalogue, even when a cached copy exists (a stale cache may predate the
// pack for a newly selected chip), then reloads the in-memory pack catalogue.
func refreshDesktopSDKIndexForResolution() error {
	_, refreshErr := refreshDesktopSDKIndex(true)
	if !desktopSDKIndexCacheExists() {
		if refreshErr != nil {
			return refreshErr
		}
		return errors.New("芯片支持包目录尚未缓存")
	}
	ResetSDKPackCache()
	clearChipSDKSummaryCache()
	return nil
}

var (
	desktopSDKIndexRetryMu   sync.Mutex
	desktopSDKIndexRetryLast time.Time
)

const desktopSDKIndexAutoRetryInterval = 5 * time.Second

// requestDesktopSDKIndexRetry refreshes the remote catalogue in the background
// when a chip was not matched. Explicit operations (force=true) bypass the
// cooldown so every one of them gets a fresh lookup attempt.
func requestDesktopSDKIndexRetry(a *App, force bool) {
	if a == nil {
		return
	}
	now := time.Now()
	desktopSDKIndexRetryMu.Lock()
	if !force && !desktopSDKIndexRetryLast.IsZero() && now.Sub(desktopSDKIndexRetryLast) < desktopSDKIndexAutoRetryInterval {
		desktopSDKIndexRetryMu.Unlock()
		return
	}
	desktopSDKIndexRetryLast = now
	desktopSDKIndexRetryMu.Unlock()

	go func() {
		_, err := refreshDesktopSDKIndex(true)
		if desktopSDKIndexCacheExists() {
			ResetSDKPackCache()
			clearChipSDKSummaryCache()
		}
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.invalidateProjectCaches()
			if err != nil && !desktopSDKIndexCacheExists() && (a.status == "" || strings.HasPrefix(a.status, "芯片支持包目录获取失败")) {
				a.status = "芯片支持包目录获取失败：" + err.Error()
			}
			a.prefetchGeneratedSDKPackEx(false)
			a.redraw()
		})
	}()
}

// startDesktopSDKIndexRefresh refreshes the remote SDK catalogue in the
// background so a freshly distributed exe quickly knows every supported chip
// pack without blocking the first window frame.
func startDesktopSDKIndexRefresh(app *App) {
	go func() {
		changed, err := refreshDesktopSDKIndex(true)
		if app == nil || app.win == nil {
			return
		}
		app.win.Update(func() {
			if err == nil && changed {
				ResetSDKPackCache()
				clearChipSDKSummaryCache()
				app.invalidateProjectCaches()
			}
			if err != nil && !desktopSDKIndexCacheExists() && app.status == "" {
				app.status = "芯片支持包目录获取失败：" + err.Error()
			}
			// Do not resolve/download the active chip's SDK pack here: resolving
			// scans and parses every installed manifest on the UI thread, which
			// made the editor freeze briefly right after launch. Prefetch starts
			// later from concrete actions such as opening the code tab or export.
			app.redraw()
		})
	}()
}

type desktopSDKPackCall struct {
	done chan struct{}
	err  error
}

var (
	desktopSDKPackCallsMu sync.Mutex
	desktopSDKPackCalls   = map[string]*desktopSDKPackCall{}
)

func ensureDesktopSDKPack(pack *SDKPack) error {
	return ensureDesktopSDKPackProgress(pack, nil)
}

func ensureDesktopSDKPackProgress(pack *SDKPack, progress sdkProgressFunc) error {
	if pack == nil || strings.TrimSpace(pack.ID) == "" {
		return errors.New("芯片支持包编号为空")
	}
	if sdkPackUsesSynthesizedSupport(pack) || sdkPackResolvedDir(pack) != "" {
		return nil
	}
	id := strings.TrimSpace(pack.ID)
	if !sdkPackIDRe.MatchString(id) {
		return errors.New("芯片支持包编号无效")
	}

	desktopSDKPackCallsMu.Lock()
	if call := desktopSDKPackCalls[id]; call != nil {
		desktopSDKPackCallsMu.Unlock()
		<-call.done
		return call.err
	}
	call := &desktopSDKPackCall{done: make(chan struct{})}
	desktopSDKPackCalls[id] = call
	desktopSDKPackCallsMu.Unlock()

	err := downloadAndExtractDesktopSDKPack(pack, progress)

	desktopSDKPackCallsMu.Lock()
	call.err = err
	delete(desktopSDKPackCalls, id)
	close(call.done)
	desktopSDKPackCallsMu.Unlock()
	return err
}

func formatSDKDownloadStatus(pack *SDKPack, loaded, total int64, detail string) string {
	name := "芯片支持包"
	if pack != nil {
		if strings.TrimSpace(pack.Name) != "" {
			name = pack.Name
		} else if strings.TrimSpace(pack.ID) != "" {
			name = pack.ID
		}
	}
	mb := func(n int64) string { return fmt.Sprintf("%.1f", float64(n)/(1<<20)) }
	if detail != "" {
		return fmt.Sprintf("正在下载%s（%s，已下载 %s MB）…", name, detail, mb(loaded))
	}
	if total > 0 {
		pct := int(float64(loaded) / float64(total) * 100)
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
		return fmt.Sprintf("正在下载%s：%s / %s MB（%d%%）…", name, mb(loaded), mb(total), pct)
	}
	return fmt.Sprintf("正在下载%s：已下载 %s MB…", name, mb(loaded))
}

func downloadAndExtractDesktopSDKPack(pack *SDKPack, progress sdkProgressFunc) error {
	id := pack.ID
	cacheRoot := sdkCacheDir()
	if err := os.MkdirAll(cacheRoot, 0o755); err != nil {
		return fmt.Errorf("创建芯片支持包缓存目录失败：%w", err)
	}
	if sdkCachePackDir(id) != "" {
		return nil
	}

	tmpArchive, err := os.CreateTemp(cacheRoot, ".sdkpack-"+id+"-*.bin")
	if err != nil {
		return fmt.Errorf("创建下载临时文件失败：%w", err)
	}
	tmpArchivePath := tmpArchive.Name()
	_ = tmpArchive.Close()
	defer os.Remove(tmpArchivePath)

	archiveKind, stripRoot, err := downloadDesktopSDKPackDualSource(pack, tmpArchivePath, progress)
	if err != nil {
		return err
	}

	tmpDir, err := os.MkdirTemp(cacheRoot, ".sdk-"+id+"-*")
	if err != nil {
		return fmt.Errorf("创建解压临时目录失败：%w", err)
	}
	defer os.RemoveAll(tmpDir)

	count, err := extractSDKArchiveToDir(tmpArchivePath, archiveKind, tmpDir, stripRoot)
	if err != nil {
		return fmt.Errorf("解压芯片支持包失败：%w", err)
	}
	if count == 0 {
		return fmt.Errorf("芯片支持包 %s 内容为空", id)
	}
	manifest, err := json.MarshalIndent(pack, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "manifest.json"), manifest, 0o644); err != nil {
		return err
	}

	finalDir := filepath.Join(cacheRoot, id)
	if sdkCachePackDir(id) != "" {
		return nil
	}
	if st, err := os.Stat(finalDir); err == nil && st.IsDir() {
		_ = os.RemoveAll(finalDir)
	}
	if err := os.Rename(tmpDir, finalDir); err != nil {
		if sdkCachePackDir(id) != "" {
			return nil
		}
		return fmt.Errorf("保存芯片支持包失败：%w", err)
	}
	if sdkCachePackDir(id) == "" {
		return fmt.Errorf("芯片支持包 %s 解压后缺少 manifest.json", id)
	}
	return nil
}

func downloadDesktopSDKPackDualSource(pack *SDKPack, archivePath string, progress sdkProgressFunc) (archiveKind string, stripRoot bool, err error) {
	mode := sdkSourceMode()
	upstreamURL := pack.EffectiveUpstreamURL()

	tryCloud := func() error {
		f, err := os.OpenFile(archivePath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		err = downloadDesktopSDKPackArchive(pack.ID, f, progress)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		return closeErr
	}

	tryOfficial := func() (string, error) {
		if upstreamURL == "" {
			return "", fmt.Errorf("芯片支持包 %s 未配置官方上游下载地址", pack.ID)
		}
		return downloadDesktopSDKFromUpstream(pack, upstreamURL, archivePath, progress)
	}

	switch mode {
	case "official-only":
		kind, uerr := tryOfficial()
		if uerr != nil {
			return "", false, uerr
		}
		return kind, true, nil
	case "official":
		if upstreamURL != "" {
			if kind, uerr := tryOfficial(); uerr == nil {
				return kind, true, nil
			} else {
				if cerr := tryCloud(); cerr == nil {
					return "zip", false, nil
				}
				return "", false, uerr
			}
		}
		if cerr := tryCloud(); cerr != nil {
			return "", false, cerr
		}
		return "zip", false, nil
	case "cloud-only":
		if cerr := tryCloud(); cerr != nil {
			return "", false, cerr
		}
		return "zip", false, nil
	default: // "cloud"
		cerr := tryCloud()
		if cerr == nil {
			return "zip", false, nil
		}
		if upstreamURL != "" {
			if kind, uerr := tryOfficial(); uerr == nil {
				return kind, true, nil
			}
		}
		return "", false, cerr
	}
}

func downloadDesktopSDKFromUpstream(pack *SDKPack, rawURL, archivePath string, progress sdkProgressFunc) (string, error) {
	resp, cancel, err := desktopHTTPGet(rawURL, 30*time.Minute)
	if err != nil {
		return "", fmt.Errorf("连接原厂官方地址失败：%w", err)
	}
	defer cancel()
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载原厂芯片支持包失败：HTTP %d", resp.StatusCode)
	}
	f, err := os.OpenFile(archivePath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	hasher := sha256.New()
	mw := io.MultiWriter(f, hasher)
	_, copyErr := copyHTTPBodyToFile(resp.Body, mw, 0, resp.ContentLength, "官方源", progress)
	closeErr := f.Close()
	if copyErr != nil {
		return "", fmt.Errorf("下载原厂芯片支持包失败：%w", copyErr)
	}
	if closeErr != nil {
		return "", closeErr
	}
	if wantSHA := strings.ToLower(strings.TrimSpace(pack.UpstreamSHA256)); wantSHA != "" {
		gotSHA := hex.EncodeToString(hasher.Sum(nil))
		if gotSHA != wantSHA {
			return "", fmt.Errorf("原厂芯片支持包 SHA-256 校验失败：期望 %s，实际 %s", wantSHA, gotSHA)
		}
	}
	return detectSDKArchiveKind(archivePath, rawURL), nil
}

func detectSDKArchiveKind(archivePath, rawURL string) string {
	f, err := os.Open(archivePath)
	if err == nil {
		var hdr [4]byte
		n, _ := f.Read(hdr[:])
		_ = f.Close()
		if n >= 2 && hdr[0] == 0x1f && hdr[1] == 0x8b {
			return "targz"
		}
		if n >= 2 && hdr[0] == 'P' && hdr[1] == 'K' {
			return "zip"
		}
	}
	low := strings.ToLower(rawURL)
	if strings.HasSuffix(low, ".tar.gz") || strings.HasSuffix(low, ".tgz") {
		return "targz"
	}
	return "zip"
}

func downloadDesktopSDKPackArchive(id string, out *os.File, progress sdkProgressFunc) error {
	base := sdkRemoteBaseURL()
	zipURL := base + "/sdk/packs/" + url.PathEscape(id) + ".zip"
	resp, cancel, err := desktopHTTPGet(zipURL, 30*time.Minute)
	if err != nil {
		return fmt.Errorf("连接下载服务器失败：%w", err)
	}
	if resp.StatusCode == http.StatusOK {
		defer cancel()
		defer resp.Body.Close()
		if _, err := copyHTTPBodyToFile(resp.Body, out, 0, resp.ContentLength, "", progress); err != nil {
			return fmt.Errorf("下载芯片支持包失败：%w", err)
		}
		return nil
	}
	status := resp.StatusCode
	_ = resp.Body.Close()
	cancel()
	if status != http.StatusNotFound {
		return fmt.Errorf("下载芯片支持包失败：HTTP %d", status)
	}

	// Large packs are hosted as .zip.part01/.part02/... pieces. Probe the
	// split form only after the single archive returns 404, matching the web.
	totalLoaded := int64(0)
	for idx := 1; idx <= 99; idx++ {
		partURL := zipURL + ".part" + fmt.Sprintf("%02d", idx)
		partResp, partCancel, err := desktopHTTPGet(partURL, 30*time.Minute)
		if err != nil {
			return fmt.Errorf("连接下载服务器失败：%w", err)
		}
		if partResp.StatusCode == http.StatusNotFound {
			_ = partResp.Body.Close()
			partCancel()
			if idx == 1 {
				return fmt.Errorf("未找到芯片支持包：sdk/packs/%s.zip（请确认已上传 sdk/packs 目录）", id)
			}
			break
		}
		if partResp.StatusCode != http.StatusOK {
			status := partResp.StatusCode
			_ = partResp.Body.Close()
			partCancel()
			return fmt.Errorf("下载芯片支持包失败：HTTP %d", status)
		}
		n, copyErr := copyHTTPBodyToFile(partResp.Body, out, totalLoaded, 0, fmt.Sprintf("分段 %d", idx), progress)
		_ = partResp.Body.Close()
		partCancel()
		if copyErr != nil {
			return fmt.Errorf("下载芯片支持包失败：%w", copyErr)
		}
		if n == 0 {
			return fmt.Errorf("芯片支持包分段 %d 内容为空", idx)
		}
		totalLoaded += n
	}
	if totalLoaded == 0 {
		return fmt.Errorf("未找到芯片支持包：sdk/packs/%s.zip", id)
	}
	return nil
}

func copyHTTPBodyToFile(body io.Reader, w io.Writer, baseLoaded, total int64, detail string, progress sdkProgressFunc) (int64, error) {
	buf := make([]byte, 64<<10)
	var loaded int64
	lastReport := time.Time{}
	report := func(force bool) {
		if progress == nil {
			return
		}
		if !force && time.Since(lastReport) < 200*time.Millisecond {
			return
		}
		lastReport = time.Now()
		progress(baseLoaded+loaded, total, detail)
	}
	report(true)
	for {
		n, rerr := body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return loaded, werr
			}
			loaded += int64(n)
			report(false)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return loaded, rerr
		}
	}
	report(true)
	return loaded, nil
}

func extractSDKArchiveToDir(archivePath, archiveKind, destDir string, stripSingleRoot bool) (int, error) {
	if archiveKind == "targz" {
		return extractSDKTarGzToDir(archivePath, destDir, stripSingleRoot)
	}
	return extractSDKZipToDirOpts(archivePath, destDir, stripSingleRoot)
}

func detectCommonSingleRoot(rels []string) string {
	common := ""
	for _, rel := range rels {
		idx := strings.IndexByte(rel, '/')
		if idx <= 0 {
			return ""
		}
		top := rel[:idx]
		if common == "" {
			common = top
		} else if common != top {
			return ""
		}
	}
	if common == "" {
		return ""
	}
	// Do not strip standard SDK roots like Drivers/ or CMSIS/ or Device/.
	switch strings.ToLower(common) {
	case "drivers", "cmsis", "device", "inc", "src", "include", "source", "startup":
		return ""
	}
	return common + "/"
}

func extractSDKZipToDir(zipPath, destDir string) (int, error) {
	return extractSDKZipToDirOpts(zipPath, destDir, false)
}

func extractSDKZipToDirOpts(zipPath, destDir string, stripSingleRoot bool) (int, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return 0, err
	}
	defer zr.Close()
	prefix := ""
	if stripSingleRoot {
		rels := make([]string, 0, len(zr.File))
		for _, f := range zr.File {
			if f.FileInfo().IsDir() || f.Mode()&os.ModeSymlink != 0 {
				continue
			}
			if rel := sdkNormalizeRel(f.Name); rel != "" {
				rels = append(rels, rel)
			}
		}
		prefix = detectCommonSingleRoot(rels)
	}
	count := 0
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		rel := sdkNormalizeRel(f.Name)
		if prefix != "" {
			rel = strings.TrimPrefix(rel, prefix)
		}
		if rel == "" || rel == "manifest.json" {
			continue
		}
		target := filepath.Join(destDir, filepath.FromSlash(rel))
		relCheck, err := filepath.Rel(destDir, target)
		if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(os.PathSeparator)) || filepath.IsAbs(relCheck) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return 0, err
		}
		rc, err := f.Open()
		if err != nil {
			return 0, err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			_ = rc.Close()
			return 0, err
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, 512<<20))
		closeOutErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return 0, copyErr
		}
		if closeOutErr != nil {
			return 0, closeOutErr
		}
		count++
	}
	return count, nil
}

func extractSDKTarGzToDir(tarGzPath, destDir string, stripSingleRoot bool) (int, error) {
	openTar := func() (*os.File, *gzip.Reader, *tar.Reader, error) {
		f, err := os.Open(tarGzPath)
		if err != nil {
			return nil, nil, nil, err
		}
		gz, err := gzip.NewReader(f)
		if err != nil {
			_ = f.Close()
			return nil, nil, nil, err
		}
		return f, gz, tar.NewReader(gz), nil
	}

	prefix := ""
	if stripSingleRoot {
		f, gz, tr, err := openTar()
		if err != nil {
			return 0, err
		}
		rels := []string{}
		for {
			hdr, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				_ = gz.Close()
				_ = f.Close()
				return 0, err
			}
			if hdr.Typeflag != tar.TypeReg {
				continue
			}
			if rel := sdkNormalizeRel(hdr.Name); rel != "" {
				rels = append(rels, rel)
			}
		}
		_ = gz.Close()
		_ = f.Close()
		prefix = detectCommonSingleRoot(rels)
	}

	f, gz, tr, err := openTar()
	if err != nil {
		return 0, err
	}
	defer f.Close()
	defer gz.Close()

	count := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		rel := sdkNormalizeRel(hdr.Name)
		if prefix != "" {
			rel = strings.TrimPrefix(rel, prefix)
		}
		if rel == "" || rel == "manifest.json" {
			continue
		}
		target := filepath.Join(destDir, filepath.FromSlash(rel))
		relCheck, err := filepath.Rel(destDir, target)
		if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(os.PathSeparator)) || filepath.IsAbs(relCheck) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return 0, err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			return 0, err
		}
		_, copyErr := io.Copy(out, io.LimitReader(tr, 512<<20))
		closeOutErr := out.Close()
		if copyErr != nil {
			return 0, copyErr
		}
		if closeOutErr != nil {
			return 0, closeOutErr
		}
		count++
	}
	return count, nil
}

// ensureDesktopSDKForProject makes the active chip's SDK pack available before
// export or compile. It runs from the caller's background goroutine, so first
// use may perform one network download and cache the extracted pack on disk.
func ensureDesktopSDKForProject(p *Project, progress func(string)) error {
	if p == nil {
		return nil
	}
	chip := ChipByName(p.Chip)
	if chip == nil {
		return nil
	}
	pack, _, _, ok := ResolveSDKPackForChip(chip)
	if !ok || pack == nil {
		// Each compile/export operation retries the remote catalogue instead
		// of trusting a stale cached copy forever.
		if err := refreshDesktopSDKIndexForResolution(); err != nil {
			return fmt.Errorf("无法获取芯片支持包目录：%w", err)
		}
		pack, _, _, ok = ResolveSDKPackForChip(chip)
	}
	if !ok || pack == nil || sdkPackUsesSynthesizedSupport(pack) || !sdkPackIsVirtual(pack) {
		return nil
	}
	if progress != nil {
		progress(formatSDKDownloadStatus(pack, 0, 0, ""))
	}
	err := ensureDesktopSDKPackProgress(pack, func(loaded, total int64, detail string) {
		if progress != nil {
			progress(formatSDKDownloadStatus(pack, loaded, total, detail))
		}
	})
	if err != nil {
		name := pack.Name
		if strings.TrimSpace(name) == "" {
			name = pack.ID
		}
		return fmt.Errorf("下载芯片支持包 %s 失败：%w", name, err)
	}
	return nil
}

var (
	desktopPrefetchMu       sync.Mutex
	desktopPrefetching      = map[string]bool{}
	desktopPrefetchFailedAt = map[string]time.Time{}
)

// prefetchDesktopSDKPack downloads a missing SDK pack in the background for
// code preview and chip switching. Once extracted, the pack is immediately
// visible through sdkCachePackDir without restarting the application.
func prefetchDesktopSDKPack(a *App, pack *SDKPack, force bool) {
	if a == nil || pack == nil || strings.TrimSpace(pack.ID) == "" {
		return
	}
	id := pack.ID
	desktopPrefetchMu.Lock()
	if desktopPrefetching[id] {
		desktopPrefetchMu.Unlock()
		return
	}
	if !force {
		if failedAt := desktopPrefetchFailedAt[id]; !failedAt.IsZero() && time.Since(failedAt) < 30*time.Second {
			desktopPrefetchMu.Unlock()
			return
		}
	}
	desktopPrefetching[id] = true
	desktopPrefetchMu.Unlock()
	taskID := a.sdkDownloadBegin(pack)

	go func() {
		// Download progress callbacks fire for every read chunk. Repainting the
		// whole editor per chunk floods the UI thread, so only publish a task
		// update to the bottom-right corner card at most ~1.3 times per second.
		// The final state below always updates.
		lastProgressAt := time.Time{}
		lastProgressText := ""
		err := ensureDesktopSDKPackProgress(pack, func(loaded, total int64, detail string) {
			text := formatSDKDownloadStatus(pack, loaded, total, detail)
			if text == lastProgressText {
				return
			}
			now := time.Now()
			if !lastProgressAt.IsZero() && now.Sub(lastProgressAt) < 750*time.Millisecond {
				return
			}
			lastProgressAt = now
			lastProgressText = text
			if taskID != "" {
				a.sdkDownloadProgress(taskID, loaded, total, detail)
			}
		})
		desktopPrefetchMu.Lock()
		delete(desktopPrefetching, id)
		if err != nil {
			desktopPrefetchFailedAt[id] = time.Now()
		} else {
			delete(desktopPrefetchFailedAt, id)
		}
		desktopPrefetchMu.Unlock()
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if taskID != "" {
				a.sdkDownloadFinish(taskID, err)
			}
			if err != nil {
				a.status = "芯片支持包下载失败：" + err.Error()
			} else {
				// The pack is now on disk: the picker can move its chips from
				// "需下载" to "可用" immediately.
				clearChipSDKSummaryCache()
				a.invalidateProjectCaches()
				a.status = "芯片支持包已就绪：" + pack.Name
			}
			a.redraw()
		})
	}()
}
