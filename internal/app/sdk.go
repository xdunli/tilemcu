package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// SDKTarget describes one concrete MCU density/device target inside an SDK pack.
type SDKTarget struct {
	GCCStartup string `json:"gcc_startup"`
	ARMStartup string `json:"arm_startup"`
	Linker     string `json:"linker"`
	// Generic CMSIS-Pack DFP targets carry the vendor device header/define.
	Device  string `json:"device,omitempty"`
	Header  string `json:"header,omitempty"`
	Defines string `json:"defines,omitempty"`
	Core    string `json:"core,omitempty"`
	FlashKB int    `json:"flash_kb,omitempty"`
	RAMKB   int    `json:"ram_kb,omitempty"`
}

// SDKPack is an external vendor SDK/HAL plugin stored under <app>/sdks/<id>.
// The compiler only embeds the BSP adapter template; vendor HAL/CMSIS sources
// stay outside the binary and are copied into exported projects on demand.
type SDKPack struct {
	ID              string               `json:"id"`
	Name            string               `json:"name"`
	Vendor          string               `json:"vendor"`
	Series          string               `json:"series"`
	Description     string               `json:"description"`
	License         string               `json:"license"`
	Source          string               `json:"source"`
	UpstreamURL     string               `json:"upstream_url,omitempty"`
	UpstreamVersion string               `json:"upstream_version,omitempty"`
	UpstreamSHA256  string               `json:"upstream_sha256,omitempty"`
	LicenseFiles    []string             `json:"license_files,omitempty"`
	ExcludedDirs    []string             `json:"excluded_dirs,omitempty"`
	HalFamily       string               `json:"hal_family"`
	HalInc          string               `json:"hal_inc"`
	HalSrc          string               `json:"hal_src"`
	CMSISInc        string               `json:"cmsis_inc"`
	DeviceInc       string               `json:"device_inc"`
	SystemSrc       string               `json:"system_src"`
	Arch            string               `json:"arch,omitempty"`
	IncludeDirs     []string             `json:"include_dirs,omitempty"`
	Targets         map[string]SDKTarget `json:"targets"`
	Dir             string               `json:"-"`
	FamilyDefine    string               `json:"-"`
	HalMacro        string               `json:"-"`
}

// sdkPackIsAuxOnly reports packets that only carry auxiliary support
// (SPL/FreeRTOS helper sources) rather than a chip/DFP target. They are kept
// out of the chip SDK catalogue and resolved by their built-in descriptors on
// demand, while still being indexed and served by cmd/sdkweb.
func sdkPackIsAuxOnly(p *SDKPack) bool {
	if p == nil || len(p.Targets) == 0 {
		return false
	}
	for k := range p.Targets {
		if !strings.HasPrefix(k, "__aux_") {
			return false
		}
	}
	return true
}

// EffectiveUpstreamURL returns the official vendor download URL recorded for
// this SDK pack, falling back to Source when it already holds an HTTP(S) URL.
func (p *SDKPack) EffectiveUpstreamURL() string {
	if p == nil {
		return ""
	}
	if u := strings.TrimSpace(p.UpstreamURL); u != "" {
		return u
	}
	if s := strings.TrimSpace(p.Source); strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") {
		return s
	}
	return ""
}

// BSP/FreeRTOS/SPL support sources are embedded on desktop builds and loaded
// on demand from web/chunks/templates.json.gz on browser builds. The variable
// declarations live in embed_assets_*.go.
var (
	// sdkCacheMu guards the lazy SDK catalogue and its lookup indexes. The
	// catalogue can be reloaded from a background refresh while the UI is
	// resolving chip support packages, so plain sync.Once resets are unsafe:
	// a concurrent reset could tear a map/slice header mid-lookup and freeze
	// or crash the UI thread.
	sdkCacheMu          sync.RWMutex
	sdkPacksLoaded      bool
	sdkPacks            []*SDKPack
	sdkDFPIndex         map[string][]*sdkDFPHit
	sdkDFFPatterns      []*sdkDFPHit
	sdkDFFPatternsByLen map[int][]*sdkDFPHit
	sdkDFFWildPrefix    map[string][]*sdkDFPHit
	sdkArchIndex        map[string]*sdkDFPHit
)

type sdkDFPHit struct {
	pack  *SDKPack
	key   string
	value SDKTarget
	// norm is sdkNormIdent(key) for wildcard DFP patterns; precomputed so
	// picker summaries do not re-normalize thousands of patterns per chip.
	norm string
	// seq is the deterministic pattern order (pack ID, then key) used to pick a
	// stable match when several vendor wildcard templates overlap.
	seq int
	// diskState caches whether the concrete pack on disk actually contains the
	// referenced device header/startup files: 0 unknown, 1 ok, 2 missing.
	// Checking this eagerly for every catalogue target used to issue tens of
	// thousands of os.Stat calls while loading SDK packs; now it is resolved
	// only for candidates that actually match a chip.
	diskState atomic.Int32
}

// filesOK reports whether the pack on disk contains the files referenced by
// this target. Meta packs such as the Silicon Labs GeckoPlatform manifests
// share target names with real device packs but ship no Device/ files; the
// real pack must win when both declare the same name.
func (h *sdkDFPHit) filesOK() bool {
	if h == nil {
		return false
	}
	switch h.diskState.Load() {
	case 1:
		return true
	case 2:
		return false
	}
	ok := sdkDFPTargetFilesOK(h.pack, h.value)
	if ok {
		h.diskState.Store(1)
	} else {
		h.diskState.Store(2)
	}
	return ok
}

// sdkDFPCandidateUsable mirrors the old lookup rule: a concrete target is
// usable when its files exist on disk, or when it belongs to the synthesized
// CMSIS catalogue pack (which generates headers/startup files on demand).
func sdkDFPCandidateUsable(h *sdkDFPHit) bool {
	if h == nil {
		return false
	}
	if h.filesOK() {
		return true
	}
	return h.pack != nil && strings.EqualFold(h.pack.HalFamily, "cmsis-catalog")
}

func sdkDFPLookupConcrete(up string) (*sdkDFPHit, bool) {
	for _, h := range sdkDFPIndex[up] {
		if sdkDFPCandidateUsable(h) {
			return h, true
		}
	}
	return nil, false
}

func sdkDFPConcreteHasFields(up string) bool {
	for _, h := range sdkDFPIndex[up] {
		if h != nil && h.value.Header != "" && h.value.ARMStartup != "" && h.value.GCCStartup != "" {
			return true
		}
	}
	return false
}

func sdkDFPTargetFilesOK(pack *SDKPack, t SDKTarget) bool {
	if pack == nil || strings.TrimSpace(pack.Dir) == "" {
		return true
	}
	header := strings.TrimSpace(t.Header)
	if header != "" && header != "device.h" {
		if _, err := os.Stat(filepath.Join(pack.Dir, filepath.FromSlash(header))); err != nil {
			return false
		}
	}
	gccStartup := strings.TrimSpace(t.GCCStartup)
	armStartup := strings.TrimSpace(t.ARMStartup)
	if gccStartup == "" && armStartup == "" {
		// Meta/GeckoPlatform packs list device names/headers but ship no
		// startup vectors; a real device pack declaring the same target wins.
		return false
	}
	if gccStartup != "" {
		if _, err := os.Stat(filepath.Join(pack.Dir, filepath.FromSlash(gccStartup))); err != nil {
			return false
		}
	}
	if armStartup != "" {
		if _, err := os.Stat(filepath.Join(pack.Dir, filepath.FromSlash(armStartup))); err != nil {
			return false
		}
	}
	return true
}

func sdkNormIdent(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			if c >= 'a' && c <= 'z' {
				c -= 'a' - 'A'
			}
			b.WriteByte(c)
		}
	}
	return b.String()
}

func sdkPatternMatch(pattern, name string) bool {
	return sdkPatternNormMatch(sdkNormIdent(pattern), sdkNormIdent(name))
}

// sdkPatternNormMatch compares an already-normalized wildcard pattern against
// a normalized candidate name.
func sdkPatternNormMatch(pattern, name string) bool {
	if len(pattern) != len(name) {
		return false
	}
	for i := 0; i < len(pattern); i++ {
		p := pattern[i]
		if p == 'X' || p == name[i] {
			continue
		}
		return false
	}
	return true
}

func buildDFPIndexLocked() {
	sdkDFPIndex = map[string][]*sdkDFPHit{}
	sdkDFFPatterns = nil
	sdkDFFPatternsByLen = map[int][]*sdkDFPHit{}
	sdkDFFWildPrefix = map[string][]*sdkDFPHit{}
	sdkArchIndex = map[string]*sdkDFPHit{}
	for _, p := range sdkPacks {
		if strings.TrimSpace(p.Arch) != "" && !strings.EqualFold(p.Arch, "cmsis-dfp") {
			for k, t := range p.Targets {
				up := strings.ToUpper(strings.TrimSpace(k))
				if up == "" {
					continue
				}
				if _, exists := sdkArchIndex[up]; !exists {
					sdkArchIndex[up] = &sdkDFPHit{pack: p, key: k, value: t}
				}
			}
			continue
		}
		if !strings.EqualFold(p.Arch, "cmsis-dfp") {
			continue
		}
		for k, t := range p.Targets {
			up := strings.ToUpper(strings.TrimSpace(k))
			if up == "" {
				continue
			}
			hit := &sdkDFPHit{pack: p, key: k, value: t}
			sdkDFPIndex[up] = append(sdkDFPIndex[up], hit)
			if strings.ContainsAny(up, "X") {
				hit.norm = sdkNormIdent(k)
				sdkDFFPatterns = append(sdkDFFPatterns, hit)
			}
		}
	}
	sort.Slice(sdkDFFPatterns, func(i, j int) bool {
		a, b := sdkDFFPatterns[i], sdkDFFPatterns[j]
		aid, bid := "", ""
		if a.pack != nil {
			aid = a.pack.ID
		}
		if b.pack != nil {
			bid = b.pack.ID
		}
		if aid != bid {
			return aid < bid
		}
		return strings.ToUpper(a.key) < strings.ToUpper(b.key)
	})
	for i, pat := range sdkDFFPatterns {
		pat.seq = i
		sdkDFFPatternsByLen[len(pat.norm)] = append(sdkDFFPatternsByLen[len(pat.norm)], pat)
		key := strings.ToUpper(strings.TrimSpace(pat.key))
		if firstX := strings.IndexByte(key, 'X'); firstX >= 8 && firstX < len(key) {
			prefix := key[:firstX]
			sdkDFFWildPrefix[prefix] = append(sdkDFFWildPrefix[prefix], pat)
		}
	}
}

// chipVendorDFPTargetAlias maps orderable wireless MCU/SoC part numbers to
// the family target declared by the installed vendor DFP. Only families whose
// target is actually declared in that vendor device family pack are listed;
// the target's real Core/Flash/RAM metadata is then used by lookupChip.
func chipVendorDFPTargetAlias(chipName string) string {
	up := strings.ToUpper(strings.TrimSpace(chipName))
	switch {
	case strings.HasPrefix(up, "NRF52840"):
		return "nRF52840_xxAA"
	case strings.HasPrefix(up, "NRF52832"):
		if strings.Contains(up, "QFAB") || strings.Contains(up, "XXAB") {
			return "nRF52832_xxAB"
		}
		return "nRF52832_xxAA"
	case strings.HasPrefix(up, "NRF52833"):
		return "nRF52833_xxAA"
	case strings.HasPrefix(up, "NRF52820"):
		return "nRF52820_xxAA"
	case strings.HasPrefix(up, "NRF52811"):
		return "nRF52811_xxAA"
	case strings.HasPrefix(up, "NRF52810"):
		return "nRF52810_xxAA"
	case strings.HasPrefix(up, "NRF52805"):
		return "nRF52805_xxAA"
	case strings.HasPrefix(up, "NRF5340"):
		return "nRF5340_xxAA"
	case strings.HasPrefix(up, "NRF51802"):
		return "nRF51802_xxAA"
	case strings.HasPrefix(up, "NRF51822"):
		if strings.Contains(up, "QFAC") || strings.Contains(up, "XXAC") {
			return "nRF51822_xxAC"
		}
		if strings.Contains(up, "QFAB") || strings.Contains(up, "XXAB") {
			return "nRF51822_xxAB"
		}
		return "nRF51822_xxAA"
	case strings.HasPrefix(up, "PY32F002B"):
		return "PY32F002Bx5"
	case strings.HasPrefix(up, "PY32F002A"):
		return "PY32F002Ax5"
	case strings.HasPrefix(up, "PY32F003") || strings.HasPrefix(up, "PY32F030") ||
		strings.HasPrefix(up, "PY32F031") || strings.HasPrefix(up, "PY32F072"):
		family := up[:8]
		flashCode := ""
		rest := up[len(family):]
		if i := strings.Index(rest, "F"); i >= 0 && len(rest) >= i+3 {
			flashCode = rest[i+1 : i+3]
		}
		// Some order codes omit the voltage letter: PY32F030K18T6 has rest
		// "K18T6" where digits 18 select the same 64KB flash tier (x8).
		if flashCode == "" && len(rest) >= 3 && rest[0] >= 'A' && rest[0] <= 'Z' &&
			rest[1] >= '0' && rest[1] <= '9' && rest[2] >= '0' && rest[2] <= '9' {
			flashCode = rest[1:3]
		}
		// Puya order code flash/voltage digit pairs: 14=16K, 16=32K,
		// 17=48K, 18/28=64K. Target suffix digit selects the matching flash tier.
		switch flashCode {
		case "14", "24", "34", "44":
			return family + "x4"
		case "16", "26", "36", "46":
			return family + "x6"
		case "17", "27", "37", "47":
			return family + "x7"
		case "18", "28", "38", "48", "1B", "2B":
			return family + "x8"
		}
	case strings.HasPrefix(up, "PY32F071"):
		if strings.Contains(up, "C1B") || strings.Contains(up, "C2B") {
			return "PY32F071CxB"
		}
	case strings.HasPrefix(up, "GD32F"), strings.HasPrefix(up, "APM32"):
		// GigaDevice GD32F10x/F30x and Geehy APM32 DFP packs declare the base
		// device (GD32F103RB, APM32F103RC, APM32E030K8); order codes append
		// package + temperature suffix such as T6 / U6 / T6A / U7. Strip only a
		// recognised order suffix and accept it only when the base target exists
		// in the installed official DFP index.
		trimmed := up
		if strings.HasSuffix(trimmed, "A") && strings.HasPrefix(up, "GD32F303") {
			trimmed = trimmed[:len(trimmed)-1]
		}
		if len(trimmed) >= 10 && (trimmed[len(trimmed)-2] == 'T' || trimmed[len(trimmed)-2] == 'U') &&
			trimmed[len(trimmed)-1] >= '0' && trimmed[len(trimmed)-1] <= '9' {
			base := trimmed[:len(trimmed)-2]
			if sdkDFPConcreteHasFields(base) {
				return base
			}
		}
	}
	return ""
}

func lookupArchTarget(chipName string) (*sdkDFPHit, bool) {
	up := strings.ToUpper(strings.TrimSpace(chipName))
	if up == "" {
		return nil, false
	}
	LoadSDKPacks()
	sdkCacheMu.RLock()
	defer sdkCacheMu.RUnlock()
	for _, cand := range chipOrderableCandidates(up) {
		if h, ok := sdkArchIndex[cand]; ok {
			return h, true
		}
	}
	return nil, false
}

func lookupDFPTarget(chipName string) (*sdkDFPHit, bool) {
	up := strings.ToUpper(strings.TrimSpace(chipName))
	if up == "" {
		return nil, false
	}
	LoadSDKPacks()
	sdkCacheMu.RLock()
	defer sdkCacheMu.RUnlock()
	cands := chipOrderableCandidates(up)
	for _, cand := range cands {
		if h, ok := sdkDFPLookupConcrete(cand); ok {
			return h, true
		}
	}
	if tk := chipVendorDFPTargetAlias(up); tk != "" {
		if h, ok := sdkDFPLookupConcrete(strings.ToUpper(tk)); ok {
			return h, true
		}
	}
	// Some DFPs (NXP, TI, Puya, ...) declare wildcard device templates such as
	// K32L2A31xxxxA, PY32F071CXB or MKL17Z64xxx4. Match those patterns against
	// the full orderable name and its package/suffix-trimmed candidates.
	normCands := make([]string, 0, len(cands))
	for _, cand := range cands {
		normCands = append(normCands, sdkNormIdent(cand))
	}
	// Keep the original priority: a matching pattern whose vendor files exist
	// on disk wins first; otherwise fall back to the first matching pattern.
	// filesOK is resolved lazily only for patterns that actually match, so a
	// no-match query never stats thousands of wildcard targets.
	var fallbackPat, diskPat *sdkDFPHit
	for _, c := range normCands {
		for _, pat := range sdkDFFPatternsByLen[len(c)] {
			if !sdkPatternNormMatch(pat.norm, c) {
				continue
			}
			if fallbackPat == nil || pat.seq < fallbackPat.seq {
				fallbackPat = pat
			}
			if diskPat != nil && diskPat.seq <= pat.seq {
				continue
			}
			if pat.filesOK() {
				diskPat = pat
			}
		}
	}
	if diskPat != nil {
		return diskPat, true
	}
	if fallbackPat != nil {
		return fallbackPat, true
	}
	// Vendor DFPs often use a base family device name (R7FA4M1AB,
	// MM32F103C8T, K32L3A60xxx) while the catalog/order code appends the
	// package/temperature/flash suffix (R7FA4M1AB3CFM, MM32F103C8T6,
	// K32L3A60VPJ1A). Prefer the longest concrete prefix that still has real
	// vendor files on disk. Order-code suffixes are at most 6 characters, so
	// probe the few possible prefix lengths directly instead of scanning the
	// whole 10k+ target index.
	baseLimit := len(up) - 1
	minLen := len(up) - 6
	if minLen < 8 {
		minLen = 8
	}
	for n := baseLimit; n >= minLen; n-- {
		key := up[:n]
		if strings.ContainsAny(key, "X") {
			continue
		}
		if !sdkOrderSuffixOK(up[n:]) {
			continue
		}
		if h, ok := sdkDFPLookupConcrete(key); ok {
			return h, true
		}
	}
	var bestWild *sdkDFPHit
	for n := len(up); n >= 8 && bestWild == nil; n-- {
		for _, pat := range sdkDFFWildPrefix[up[:n]] {
			if pat == nil || pat.pack == nil {
				continue
			}
			if bestWild == nil {
				bestWild = pat
			}
			if bestWild.filesOK() {
				break
			}
			if pat.filesOK() {
				bestWild = pat
				break
			}
		}
	}
	if bestWild != nil {
		return bestWild, true
	}
	return nil, false
}

// sdkOrderSuffixOK limits prefix-fallback matching to plausible package/
// temperature/flash order-code suffixes (e.g. "6", "T6", "3CFM"), keeping
// unrelated devices that merely share a vendor prefix from matching.
func sdkOrderSuffixOK(suffix string) bool {
	if suffix == "" || len(suffix) > 6 {
		return false
	}
	for i := 0; i < len(suffix); i++ {
		c := suffix[i]
		if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')) {
			return false
		}
	}
	return true
}

func sdkCandidateDirs() []string {
	dirs := []string{}
	if env := strings.TrimSpace(os.Getenv("TILEMCU_SDK_DIR")); env != "" {
		for _, part := range filepath.SplitList(env) {
			if strings.TrimSpace(part) != "" {
				dirs = append(dirs, part)
			}
		}
	}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "sdks"))
	}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, filepath.Join(wd, "sdks"))
		dirs = append(dirs, filepath.Join(wd, "..", "sdks"))
	}
	dirs = append(dirs, sdkCacheDir())
	return dirs
}

func normalizeSDKPack(p *SDKPack) *SDKPack {
	if p == nil {
		return nil
	}
	arch := strings.ToLower(strings.TrimSpace(p.Arch))
	isDFP := arch == "cmsis-dfp"
	isArch := arch != "" && !isDFP
	if strings.TrimSpace(p.ID) == "" || (strings.TrimSpace(p.Series) == "" && !isDFP && !isArch) || len(p.Targets) == 0 {
		return nil
	}
	if isDFP || isArch {
		return p
	}
	switch strings.ToLower(strings.TrimSpace(p.HalFamily)) {
	case "stm32f1xx", "stm32f1":
		p.FamilyDefine = "BSP_FAMILY_F1"
		p.HalMacro = "USE_HAL_DRIVER"
	case "stm32f4xx", "stm32f4":
		p.FamilyDefine = "BSP_FAMILY_F4"
		p.HalMacro = "USE_HAL_DRIVER"
	default:
		return nil
	}
	return p
}

func parseSDKPackManifest(data []byte) *SDKPack {
	// Strip a UTF-8 BOM without copying the whole manifest twice through
	// string -> []byte conversions (manifests are multi-MB JSON files).
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	var p SDKPack
	if err := json.Unmarshal(data, &p); err != nil {
		return nil
	}
	return normalizeSDKPack(&p)
}

func loadSDKPack(dir string, manifestPath string) *SDKPack {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil
	}
	p := parseSDKPackManifest(data)
	if p == nil {
		return nil
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	p.Dir = abs
	return p
}

// LoadSDKPacks scans external plugin directories once per process. In the
// browser build it reads the HTTP-served SDK catalogue prepared for static
// hosting (sdk/index.json), while pack files are downloaded on demand.
func LoadSDKPacks() []*SDKPack {
	if isBrowserRuntime() && !lazyAssetIsLoaded(lazyAssetKindSDKIndex) {
		// The browser SDK catalogue is a lazy chunk; do not permanently cache
		// a partial pack list before it has arrived, but expose the built-in
		// STM32F1 metadata so the most common chips (STM32F103C8T6) can still
		// generate/download immediately if the catalogue is slow or unavailable.
		if p := fallbackSTM32F1SDKPack(); p != nil {
			return []*SDKPack{p}
		}
		return nil
	}
	sdkCacheMu.RLock()
	if sdkPacksLoaded {
		packs := sdkPacks
		sdkCacheMu.RUnlock()
		return packs
	}
	sdkCacheMu.RUnlock()

	sdkCacheMu.Lock()
	defer sdkCacheMu.Unlock()
	if sdkPacksLoaded {
		return sdkPacks
	}
	seen := map[string]bool{}
	loaded := make([]*SDKPack, 0, len(sdkPacks))
	addPack := func(p *SDKPack) {
		if p == nil || seen[p.ID] || sdkPackIsAuxOnly(p) {
			return
		}
		seen[p.ID] = true
		loaded = append(loaded, p)
	}
	for _, p := range loadBrowserSDKPacks() {
		addPack(p)
	}
	if !isBrowserRuntime() {
		var manifestDirs, manifestPaths []string
		seenManifest := map[string]bool{}
		for _, root := range sdkCandidateDirs() {
			entries, err := os.ReadDir(root)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				dir := filepath.Join(root, e.Name())
				mp := filepath.Join(dir, "manifest.json")
				if seenManifest[mp] {
					continue
				}
				seenManifest[mp] = true
				if st, err := os.Stat(mp); err != nil || st.IsDir() {
					continue
				}
				manifestDirs = append(manifestDirs, dir)
				manifestPaths = append(manifestPaths, mp)
			}
		}
		// Manifest JSON (several MB across hundreds of vendor packs) is
		// independent per pack; parse it in parallel while preserving the
		// deterministic directory order used for ID de-duplication.
		parsed := make([]*SDKPack, len(manifestPaths))
		workers := runtime.GOMAXPROCS(0)
		if workers > 8 {
			workers = 8
		}
		if workers < 1 {
			workers = 1
		}
		if len(manifestPaths) < 32 || workers == 1 {
			for i := range manifestPaths {
				parsed[i] = loadSDKPack(manifestDirs[i], manifestPaths[i])
			}
		} else {
			jobs := make(chan int)
			var wg sync.WaitGroup
			for w := 0; w < workers; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for i := range jobs {
						parsed[i] = loadSDKPack(manifestDirs[i], manifestPaths[i])
					}
				}()
			}
			for i := range manifestPaths {
				jobs <- i
			}
			close(jobs)
			wg.Wait()
		}
		for _, p := range parsed {
			addPack(p)
		}
		for _, p := range loadDesktopRemoteSDKIndexPacks(seen) {
			addPack(p)
		}
	}
	// STM32F1xx HAL is the most frequently used pack (STM32F103C8T6 and
	// friends). Keep its manifest built in so a missing/slow remote catalogue
	// can never make a valid chip look unsupported; the actual sources are
	// still fetched on demand when not already cached locally.
	if !seen["stm32f1-hal"] {
		addPack(fallbackSTM32F1SDKPack())
	}
	sort.SliceStable(loaded, func(i, j int) bool {
		return len(loaded[i].Series) > len(loaded[j].Series)
	})
	sdkPacks = loaded
	buildDFPIndexLocked()
	sdkPacksLoaded = true
	return sdkPacks
}

// ResetSDKPackCache drops the cached SDK catalogue (used by tests that create
// temporary SDK directories and by desktop index refreshes). Callers and
// readers are serialized by sdkCacheMu so a reset can never race with a UI
// lookup in progress.
func ResetSDKPackCache() {
	sdkCacheMu.Lock()
	sdkPacksLoaded = false
	sdkPacks = nil
	sdkDFPIndex = nil
	sdkDFFPatterns = nil
	sdkDFFPatternsByLen = nil
	sdkDFFWildPrefix = nil
	sdkArchIndex = nil
	sdkCacheMu.Unlock()
}

var chipDigitsRe = regexp.MustCompile(`(\d+)`)

func sdkPickF1Target(chipName string, flashKB int) string {
	up := strings.ToUpper(strings.TrimSpace(chipName))
	if len(up) < 9 || !strings.HasPrefix(up, "STM32F1") {
		return ""
	}
	series := strings.ToUpper(up[:9])
	x := "x"
	letter := ""
	switch series {
	case "STM32F103", "STM32F101":
		switch {
		case flashKB > 0 && flashKB <= 32:
			letter = "6"
		case flashKB <= 128:
			letter = "B"
		case flashKB <= 512:
			letter = "E"
		default:
			letter = "G"
		}
		if series == "STM32F101" && flashKB <= 0 {
			letter = "B"
		}
	case "STM32F100":
		if flashKB > 128 {
			letter = "E"
		} else {
			letter = "B"
		}
	case "STM32F102":
		if flashKB > 0 && flashKB <= 32 {
			letter = "6"
		} else {
			letter = "B"
		}
	case "STM32F105", "STM32F107":
		letter = "C"
	default:
		letter = "B"
	}
	return series + x + letter
}

func sdkPickF4Target(chipName string, flashKB int) string {
	up := strings.ToUpper(strings.TrimSpace(chipName))
	if len(up) < 9 || !strings.HasPrefix(up, "STM32F4") {
		return ""
	}
	series := strings.ToUpper(up[:9])
	switch series {
	case "STM32F401":
		if flashKB > 256 {
			return "STM32F401xE"
		}
		return "STM32F401xC"
	case "STM32F410":
		// STM32F410 has C/R/T package variants with the same flash size.
		return "STM32F410Cx"
	case "STM32F411":
		return "STM32F411xE"
	case "STM32F412":
		return "STM32F412Vx"
	case "STM32F413", "STM32F423", "STM32F405", "STM32F407", "STM32F415", "STM32F417",
		"STM32F427", "STM32F429", "STM32F437", "STM32F439", "STM32F446", "STM32F469", "STM32F479":
		return series + "xx"
	}
	return series + "xx"
}

func sdkPacksLoadedNow() bool {
	sdkCacheMu.RLock()
	defer sdkCacheMu.RUnlock()
	return sdkPacksLoaded
}

// resolveLocalSDKPackDir resolves an already-installed pack directory by ID
// without scanning or JSON-decoding every manifest under the SDK roots.
func resolveLocalSDKPackDir(id string) string {
	id = strings.TrimSpace(id)
	if id == "" || strings.ContainsAny(id, `/\`) || strings.Contains(id, "..") {
		return ""
	}
	if isBrowserRuntime() {
		return ""
	}
	if d := sdkCachePackDir(id); d != "" {
		return d
	}
	for _, root := range sdkCandidateDirs() {
		dir := filepath.Join(root, id)
		if st, err := os.Stat(filepath.Join(dir, "manifest.json")); err == nil && !st.IsDir() {
			if abs, err := filepath.Abs(dir); err == nil {
				return abs
			}
			return dir
		}
	}
	return ""
}

// resolveFallbackSTM32F1Chip resolves the common STM32F1 family from the
// built-in HAL/CMSIS manifest, avoiding a full scan and JSON decode of every
// installed SDK manifest during first-frame UI and code generation. The
// returned pack points at a real local/cache directory when present.
func resolveFallbackSTM32F1Chip(chip *ChipSpec) (*SDKPack, string, SDKTarget, bool) {
	if chip == nil {
		return nil, "", SDKTarget{}, false
	}
	base := fallbackSTM32F1SDKPack()
	if base == nil {
		return nil, "", SDKTarget{}, false
	}
	name := strings.ToUpper(strings.TrimSpace(chip.Name))
	series := strings.ToUpper(strings.TrimSpace(base.Series))
	if series == "" || !strings.HasPrefix(name, series) {
		return nil, "", SDKTarget{}, false
	}
	key := ""
	if flash := firstChipNumber(chip.FlashKB); flash > 0 {
		key = sdkPickF1Target(chip.Name, chip.FlashKB)
	} else {
		key = sdkPickF1Target(chip.Name, 64)
	}
	var target SDKTarget
	var ok bool
	if key != "" {
		target, ok = base.Targets[key]
	}
	if !ok {
		key = ""
		for k, t := range base.Targets {
			if strings.HasPrefix(name, strings.ToUpper(strings.TrimRight(k, "xX"))) {
				key, target, ok = k, t, true
				break
			}
		}
	}
	if !ok {
		return nil, "", SDKTarget{}, false
	}
	pack := base
	if strings.TrimSpace(base.Dir) == "" {
		if d := resolveLocalSDKPackDir(base.ID); d != "" {
			clone := *base
			clone.Dir = d
			pack = &clone
		}
	}
	return pack, key, target, true
}

// ResolveSDKPackForChip finds a matching external SDK plugin and concrete target.
func ResolveSDKPackForChip(chip *ChipSpec) (*SDKPack, string, SDKTarget, bool) {
	if chip == nil {
		return nil, "", SDKTarget{}, false
	}
	if !sdkPacksLoadedNow() {
		if pack, key, target, ok := resolveFallbackSTM32F1Chip(chip); ok {
			return pack, key, target, true
		}
	}
	name := strings.ToUpper(strings.TrimSpace(chip.Name))
	if h, ok := lookupDFPTarget(chip.Name); ok {
		return h.pack, h.key, h.value, true
	}
	if h, ok := lookupArchTarget(chip.Name); ok {
		return h.pack, h.key, h.value, true
	}
	packs := LoadSDKPacks()
	for _, pack := range packs {
		series := strings.ToUpper(strings.TrimSpace(pack.Series))
		if series == "" || !strings.HasPrefix(name, series) {
			continue
		}
		key := ""
		switch strings.ToUpper(pack.HalFamily) {
		case "STM32F1XX", "STM32F1":
			if flash := firstChipNumber(chip.FlashKB); flash > 0 {
				key = sdkPickF1Target(chip.Name, chip.FlashKB)
			} else {
				key = sdkPickF1Target(chip.Name, 64)
			}
		case "STM32F4XX", "STM32F4":
			key = sdkPickF4Target(chip.Name, chip.FlashKB)
		}
		if key != "" {
			if target, ok := pack.Targets[key]; ok {
				return pack, key, target, true
			}
		}
		// Fallback to the first target of the same series (still a real pack).
		for k, target := range pack.Targets {
			if strings.HasPrefix(strings.ToUpper(chip.Name), strings.ToUpper(strings.TrimRight(k, "xX"))) {
				return pack, k, target, true
			}
		}
	}
	// Catalog-only Cortex-M models whose vendor DFP is unavailable or
	// incomplete still get a concrete ARM CMSIS standard project backed by the
	// vendor catalogue pack (generated device.h + CMSIS core + startup/linker).
	if strings.Contains(strings.ToLower(chip.Core), "cortex-m") {
		vendor := strings.ToLower(strings.TrimSpace(chip.Vendor))
		for _, pack := range packs {
			if pack == nil || !strings.EqualFold(pack.HalFamily, "cmsis-catalog") {
				continue
			}
			if vendor != "" && strings.ToLower(strings.TrimSpace(pack.Vendor)) != vendor {
				continue
			}
			target := SDKTarget{Device: chip.Name, Header: "device.h", Core: chip.Core, FlashKB: chip.FlashKB, RAMKB: chip.RAMKB}
			return pack, chip.Name, target, true
		}
	}
	return nil, "", SDKTarget{}, false
}

func firstChipNumber(v int) int { return v }

func sdkFlashFromName(name string) int {
	m := strings.ToLower(name)
	// Common STM32 flash-code letters after the 3-digit series + package pin:
	// C8 = 64K, CB = 128K, RC = 256K, VE = 512K, ZG = 1024K.
	if len(m) >= 11 {
		code := m[10]
		switch code {
		case '4':
			return 16
		case '6':
			return 32
		case '8':
			return 64
		case 'b':
			return 128
		case 'c':
			return 256
		case 'd':
			return 384
		case 'e':
			return 512
		case 'f':
			return 768
		case 'g':
			return 1024
		}
	}
	return 0
}

// DescribeSDKPacks returns a compact user-facing list of installed SDK plugins.
func DescribeSDKPacks() []string {
	out := []string{}
	for _, p := range LoadSDKPacks() {
		out = append(out, p.Name+"（"+p.Series+"）")
	}
	return out
}

type chipSDKSummary struct {
	OK       bool
	PackName string
	PackID   string
	Target   string
	Label    string
	// Ready means the chip can be used immediately: its support is synthesized
	// from the manifest or its device pack is already present on disk.
	Ready bool
	// NeedsDownload means a matching pack exists, but it is not cached yet and
	// must be fetched before export/compile can use the vendor files.
	NeedsDownload bool
}

var chipSDKSummaryMu sync.Mutex
var chipSDKSummaryCache = map[string]chipSDKSummary{}
var chipSDKSummaryRev atomic.Uint64

func clearChipSDKSummaryCache() {
	chipSDKSummaryMu.Lock()
	chipSDKSummaryCache = map[string]chipSDKSummary{}
	chipSDKSummaryMu.Unlock()
	chipSDKSummaryRev.Add(1)
}

func currentChipSDKSummaryRev() uint64 {
	return chipSDKSummaryRev.Load()
}

func sdkPackShortLabel(pack *SDKPack) string {
	if pack == nil {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(pack.Arch)) {
	case "cmsis-dfp":
		return "CMSIS 设备包"
	case "c51-sfr":
		return "Keil C51"
	case "riscv-gcc":
		return "RISC-V GCC"
	case "arm-a-gcc":
		return "ARM GCC"
	case "":
		return "厂商 HAL"
	default:
		name := strings.TrimSpace(pack.Name)
		name = strings.TrimSuffix(name, "设备支持")
		name = strings.TrimSpace(name)
		if name == "" {
			return pack.Arch
		}
		return name
	}
}

func chipSDKSummaryFromPack(pack *SDKPack, targetKey string) chipSDKSummary {
	if pack == nil {
		return chipSDKSummary{}
	}
	ready := sdkPackUsesSynthesizedSupport(pack) || !sdkPackIsVirtual(pack)
	return chipSDKSummary{
		OK:            true,
		PackName:      pack.Name,
		PackID:        pack.ID,
		Target:        targetKey,
		Label:         sdkPackShortLabel(pack),
		Ready:         ready,
		NeedsDownload: !ready,
	}
}

// chipSDKSummaryFastForChip is the lightweight variant used by passive UI
// (the inspector info card). Before the full SDK catalogue is loaded it can
// only answer from the in-memory cache or the built-in STM32F1 fallback, so
// opening a project never blocks the first frame on scanning all SDK packs.
func chipSDKSummaryFastForChip(chip *ChipSpec) chipSDKSummary {
	if chip == nil {
		return chipSDKSummary{}
	}
	key := strings.ToUpper(strings.TrimSpace(chip.Name))
	if key == "" {
		return chipSDKSummary{}
	}
	chipSDKSummaryMu.Lock()
	if s, ok := chipSDKSummaryCache[key]; ok {
		chipSDKSummaryMu.Unlock()
		return s
	}
	chipSDKSummaryMu.Unlock()
	if sdkPacksLoadedNow() {
		return ChipSDKSummary(chip.Name)
	}
	if pack, targetKey, _, ok := resolveFallbackSTM32F1Chip(chip); ok && pack != nil {
		return chipSDKSummaryFromPack(pack, targetKey)
	}
	return chipSDKSummary{}
}

// ChipSDKSummary reports the device support package matched for a chip. The
// result is cached per model so large picker pages do not repeatedly scan the
// SDK catalogue on every frame.
func ChipSDKSummary(name string) chipSDKSummary {
	key := strings.ToUpper(strings.TrimSpace(name))
	if key == "" {
		return chipSDKSummary{}
	}
	chipSDKSummaryMu.Lock()
	if s, ok := chipSDKSummaryCache[key]; ok {
		chipSDKSummaryMu.Unlock()
		return s
	}
	chipSDKSummaryMu.Unlock()

	var summary chipSDKSummary
	if chip := ChipByName(name); chip != nil {
		if pack, targetKey, _, ok := ResolveSDKPackForChip(chip); ok && pack != nil {
			summary = chipSDKSummaryFromPack(pack, targetKey)
		}
	}
	chipSDKSummaryMu.Lock()
	chipSDKSummaryCache[key] = summary
	chipSDKSummaryMu.Unlock()
	return summary
}

func sdkPickNumber(s string) int {
	m := chipDigitsRe.FindString(s)
	if m == "" {
		return 0
	}
	n, _ := strconv.Atoi(m)
	return n
}
