package app

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Device support status grades shared by desktop and browser/WASM builds.
// Keep these values in sync with device_db.go (non-js build) so every build
// exposes the same honest support status labels.
const (
	DeviceStatusVerified      = "verified"
	DeviceStatusPorted        = "ported"
	DeviceStatusSelectionOnly = "selection_only"
	DeviceStatusUnsupported   = "unsupported"
)

var validDeviceStatuses = []string{
	DeviceStatusVerified,
	DeviceStatusPorted,
	DeviceStatusSelectionOnly,
	DeviceStatusUnsupported,
}

// The full MCU catalogues are ported from the original Tauri build:
//   - assets/chips-vendor.tsv: 7,678 non-ST parts from 51 vendor catalogues,
//     plus 1,028 MCU rows derived from real local DFP manifests (PDSC + device
//     headers; see assets/chips-dfp-mcu-provenance.csv for derivation basis).
//     (originally vendor-catalog-data.ts + vendor-catalog-extra.ts).
//   - assets/chips-stm32.tsv: 2,717 parts expanded from STM32CubeMX 6.17.0
//     device list RN0094 Rev 80.
//
// The curated chips in chip.go stay first in the picker and keep their
// hand-written pin tables; catalogue rows are materialised on demand so
// loading 10k+ parts stays cheap in memory. On the browser build the two TSV
// files are external chunks (web/chunks/chip_catalog.json.gz) loaded after the
// UI starts, while desktop builds keep them embedded.
const (
	chipPickerKindCommon  = "common"
	chipPickerKindAll     = "all"
	chipPickerKindCurated = "curated"
	chipPickerKindVendor  = "vendor"
	chipPickerKindCore    = "core"
	chipPickerKindFamily  = "family"
)

// ChipPickerGroup is one category bucket in the chip picker sidebar.
type ChipPickerGroup struct {
	ID    string
	Label string
	Count int
}

type chipCatalogEntry struct {
	Name        string
	Vendor      string
	Core        string
	CoreGroup   string
	Family      string // the vendor catalogue family id, e.g. catalog-nxp
	FamilyLabel string
	ClockMHz    int
	FlashKB     int
	RAMKB       int
	PinCount    int
	PinKind     string
	PinArg      string
	UARTs       []string
	I2Cs        []string
	SPIs        []string
	Timers      []string
	ADCs        []string
	HasPWM      bool
	HasEXTI     bool
	HasRadio    bool
	ModelLower  string
	IDLower     string
	SearchText  string
}

// chipBrief is the lightweight row used by the searchable picker. It never
// holds pin lists or peripheral tables.
type chipBrief struct {
	Name        string
	Vendor      string
	Core        string
	CoreGroup   string
	Family      string
	FamilyLabel string
	ClockMHz    int
	FlashKB     int
	RAMKB       int
	PinCount    int
	Curated     bool
	Popular     bool
	ModelLower  string
	IDLower     string
	SearchText  string
	Order       int
}

var (
	chipByName        map[string]*ChipSpec
	catalogEntries    []chipCatalogEntry
	catalogByName     map[string]int
	catalogSpecCache  map[int]*ChipSpec
	catalogMu         sync.Mutex
	chipBriefs        []chipBrief
	chipBriefByLower  map[string]int
	chipVendorGroups  []ChipPickerGroup
	chipCoreGroups    []ChipPickerGroup
	chipFamilyGroups  []ChipPickerGroup
	chipPickerIndexed bool
)

type chipPickerFilterCacheKey struct {
	query    string
	kind     string
	id       string
	page     int
	pageSize int
	usageRev uint64
	sdkRev   uint64
}

type chipPickerFilterCacheEntry struct {
	key    chipPickerFilterCacheKey
	items  []chipBrief
	total  int
	pages  int
	actual int
}

var chipPickerFilterCacheMu sync.Mutex
var chipPickerFilterCache = make([]chipPickerFilterCacheEntry, 0, 8)

var cortexCoreRe = regexp.MustCompile(`(?i)cortex-[am]\d+\+?`)
var avrWordRe = regexp.MustCompile(`\bavr\b`)
var picWordRe = regexp.MustCompile(`\bpic\b|pic\d`)

var chipVendorAliases = map[string]string{
	"stmicroelectronics":     "st 意法 意法半导体 stm32 stm8",
	"gigadevice":             "gd 兆易 兆易创新",
	"espressif systems":      "espressif 乐鑫 乐鑫科技 esp8266 esp32",
	"espressif":              "乐鑫 乐鑫科技 esp8266 esp32",
	"wch":                    "沁恒 沁恒微 南京沁恒 ch32",
	"stc micro":              "stc 宏晶 宏晶科技 宏景 宏景科技",
	"stc":                    "stc 宏晶 宏晶科技 宏景 宏景科技 8051",
	"artery technology":      "雅特力 雅特力科技 at32",
	"mindmotion":             "灵动 灵动微 灵动微电子 mm32",
	"geehy":                  "极海 极海半导体 apm32",
	"nations technologies":   "国民技术 n32",
	"fudan microelectronics": "复旦微 复旦微电子 fm",
	"huada semiconductor":    "华大 华大半导体 hdsc hc32",
	"jieli technology":       "杰理 杰理科技",
	"cmsemicon":              "中微 中微半导体 cms",
	"chipsea":                "芯海 芯海科技 csu",
	"sinowealth":             "中颖 中颖电子",
	"puya semiconductor":     "普冉 普冉半导体 py32",
	"puya":                   "普冉 普冉半导体 py32",
	"hangshun chip":          "航顺 航顺芯片 hk32",
	"nuvoton":                "新唐 新唐科技",
	"renesas":                "瑞萨 瑞萨电子",
	"infineon":               "英飞凌 xmc",
	"nxp":                    "恩智浦 lpc kinetis",
	"microchip":              "微芯 pic avr sam",
	"holtek":                 "合泰 盛群",
	"texas instruments":      "ti 德州仪器 msp430",
	"silicon labs":           "芯科 芯科科技 efm32 efr32",
	"toshiba":                "东芝",
	"cypress":                "赛普拉斯 psoc",
	"bouffalo lab":           "博流 博流智能 bl",
	"beken":                  "博通集成 bk",
	"telink":                 "泰凌 泰凌微 tlsr tl",
	"winnermicro":            "联盛德 wm",
	"phyplus":                "奉加微 phy",
	"bluetrum":               "中科蓝讯 ab",
	"asr microelectronics":   "翱捷 翱捷科技 asr",
	"nordic semiconductor":   "北欧 nordic nrf",
	"realtek":                "瑞昱 ameba",
	"ambiq":                  "安必奇 apollo",
	"hpmicro":                "先楫 先楫半导体 hpm",
	"synwit":                 "华芯微特 swm",
	"fortior tech":           "峰岹",
	"raspberry pi":           "树莓派 rp2040 rp2350",
	"padauk":                 "应广",
	"actions semiconductor":  "炬芯",
	"greenwaves":             "青浪 gap",
	"feeling technology":     "飞凌",
	"shengxi micro":          "晟矽微",
	"kungfu":                 "芯旺微",
	"silan micro":            "士兰微",
	"analog devices":         "adi 亚德诺 maxim",
	"abov":                   "现代",
	"sonix":                  "松翰",
	"actions":                "炬力",
}

var chipVendorLabels = map[string]string{
	"stmicroelectronics":     "ST 意法半导体",
	"gigadevice":             "GigaDevice · 兆易创新",
	"espressif systems":      "Espressif · 乐鑫科技",
	"espressif":              "Espressif · 乐鑫科技",
	"wch":                    "WCH · 沁恒微",
	"stc micro":              "STC · 宏晶科技",
	"artery technology":      "Artery · 雅特力",
	"mindmotion":             "MindMotion · 灵动微",
	"geehy":                  "Geehy · 极海半导体",
	"nations technologies":   "Nations · 国民技术",
	"fudan microelectronics": "复旦微电子",
	"huada semiconductor":    "华大半导体",
	"jieli technology":       "杰理科技",
	"cmsemicon":              "中微半导体",
	"chipsea":                "芯海科技",
	"sinowealth":             "中颖电子",
	"puya semiconductor":     "Puya · 普冉半导体",
	"hangshun chip":          "航顺芯片",
	"nuvoton":                "Nuvoton · 新唐科技",
	"renesas":                "Renesas · 瑞萨",
	"infineon":               "Infineon · 英飞凌",
	"nxp":                    "NXP · 恩智浦",
	"microchip":              "Microchip · 微芯",
	"holtek":                 "Holtek · 合泰",
	"texas instruments":      "TI · 德州仪器",
	"silicon labs":           "Silicon Labs · 芯科",
	"toshiba":                "Toshiba · 东芝",
	"cypress":                "Cypress · 赛普拉斯",
	"bouffalo lab":           "Bouffalo · 博流",
	"beken":                  "Beken · 博通集成",
	"telink":                 "Telink · 泰凌微",
	"winnermicro":            "WinnerMicro · 联盛德",
	"phyplus":                "PHYPlus · 奉加微",
	"bluetrum":               "Bluetrum · 中科蓝讯",
	"asr microelectronics":   "ASR · 翱捷科技",
	"nordic semiconductor":   "Nordic · 北欧半导体",
	"realtek":                "Realtek · 瑞昱",
	"ambiq":                  "Ambiq · 安必奇",
	"hpmicro":                "HPMicro · 先楫半导体",
	"synwit":                 "Synwit · 华芯微特",
	"fortior tech":           "Fortior · 峰岹",
	"raspberry pi":           "Raspberry Pi · 树莓派",
	"actions semiconductor":  "Actions · 炬芯科技",
	"analog devices":         "ADI · 亚德诺",
	"greenwaves":             "GreenWaves",
	"feeling technology":     "Feeling · 飞凌",
	"shengxi micro":          "Shengxi · 晟矽微",
	"kungfu":                 "KungFu · 芯旺微",
	"silan micro":            "Silan · 士兰微",
	"padauk":                 "PADAUK · 应广",
	"abov":                   "ABOV · 现代",
	"sonix":                  "Sonix · 松翰",
}

func initChipCatalog() {
	ensureChipCatalogReady()
}

var (
	chipCatalogReadyOnce sync.Once
	chipCatalogLoaded    atomic.Bool
)

// ensureChipCatalogReady decodes the embedded vendor/STM32 TSV catalogues on
// first use and builds the searchable index. It is safe to call repeatedly;
// native cold start no longer runs this during package initialization.
func ensureChipCatalogReady() {
	chipCatalogReadyOnce.Do(func() {
		ensureChipCatalogResources()
		reloadChipCatalogData()
	})
}

// initCuratedChipIndex builds just the curated chip lookup map. It runs during
// package init (cheap, ~60 chips) so ChipByName for a curated project does not
// force the full catalogue to load before the first frame.
func initCuratedChipIndex() {
	chipByName = make(map[string]*ChipSpec, len(chipDB)+len(catalogEntries))
	for _, c := range chipDB {
		chipByName[strings.ToLower(strings.TrimSpace(c.Name))] = c
	}
	catalogByName = make(map[string]int)
	catalogSpecCache = map[int]*ChipSpec{}
}

// reloadChipCatalogData rebuilds the full chip index from the curated chips
// plus the vendor/STM32 TSV catalogues. On the browser build it runs once at
// startup with only curated chips and again when the lazy chip_catalog chunk
// arrives, so the picker can update live after the UI is already visible.
func reloadChipCatalogData() {
	initCuratedChipIndex()
	catalogEntries = make([]chipCatalogEntry, 0, 12000)
	catalogByName = make(map[string]int, 12000)
	catalogSpecCache = map[int]*ChipSpec{}
	parseCatalogTSV(vendorChipCatalogTSV, false)
	parseCatalogTSV(stm32ChipCatalogTSV, true)
	buildChipBriefs()
	buildChipPickerGroups()
	chipPickerIndexed = true
	// Mark loaded before building prompt aliases: buildChipPromptAliases calls
	// lookupChip, which must not re-enter ensureChipCatalogReady.
	chipCatalogLoaded.Store(true)
	chipPromptAliases = buildChipPromptAliases()
	chipPickerFilterCacheMu.Lock()
	chipPickerFilterCache = chipPickerFilterCache[:0]
	chipPickerFilterCacheMu.Unlock()
}

func parseCatalogTSV(data string, stm32 bool) {
	cols := make([]string, 0, 16)
	for len(data) > 0 {
		line := data
		if i := strings.IndexByte(data, '\n'); i >= 0 {
			line, data = data[:i], data[i+1:]
		} else {
			data = ""
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// Split on '|' into a reusable buffer; fields point into the embedded
		// catalog string (zero-copy) instead of allocating a []string per row.
		cols = cols[:0]
		rest := line
		for {
			if i := strings.IndexByte(rest, '|'); i >= 0 {
				cols = append(cols, rest[:i])
				rest = rest[i+1:]
				continue
			}
			cols = append(cols, rest)
			break
		}
		var e chipCatalogEntry
		if stm32 {
			if len(cols) < 14 {
				continue
			}
			e.Name = cols[0]
			e.Family = cols[1]
			e.FamilyLabel = cols[2]
			e.Core = cols[3]
			e.Vendor = "STMicroelectronics"
			e.ClockMHz, _ = strconv.Atoi(cols[4])
			e.FlashKB, _ = strconv.Atoi(cols[5])
			e.RAMKB, _ = strconv.Atoi(cols[6])
			e.setPinCode(cols[7])
			e.UARTs = splitCSV(cols[8])
			e.I2Cs = splitCSV(cols[9])
			e.SPIs = splitCSV(cols[10])
			e.Timers = splitCSV(cols[11])
			e.ADCs = splitCSV(cols[12])
			for _, f := range strings.Split(cols[13], ",") {
				switch strings.TrimSpace(f) {
				case "pwm":
					e.HasPWM = true
				case "exti":
					e.HasEXTI = true
				case "radio":
					e.HasRadio = true
				}
			}
		} else {
			if len(cols) < 15 {
				continue
			}
			e.Name = cols[0]
			e.Vendor = cols[1]
			e.Core = cols[2]
			e.Family = cols[3]
			e.FamilyLabel = cols[4]
			e.ClockMHz, _ = strconv.Atoi(cols[5])
			e.FlashKB, _ = strconv.Atoi(cols[6])
			e.RAMKB, _ = strconv.Atoi(cols[7])
			e.setPinCode(cols[8])
			e.UARTs = splitCSV(cols[9])
			e.I2Cs = splitCSV(cols[10])
			e.SPIs = splitCSV(cols[11])
			e.Timers = splitCSV(cols[12])
			e.ADCs = splitCSV(cols[13])
			for _, f := range strings.Split(cols[14], ",") {
				switch strings.TrimSpace(f) {
				case "pwm":
					e.HasPWM = true
				case "exti":
					e.HasEXTI = true
				case "radio":
					e.HasRadio = true
				}
			}
		}
		key := strings.ToLower(strings.TrimSpace(e.Name))
		if key == "" {
			continue
		}
		if _, exists := chipByName[key]; exists {
			continue
		}
		if _, exists := catalogByName[key]; exists {
			continue
		}
		e.CoreGroup = chipCoreGroup(e.Core)
		e.ModelLower = key
		e.IDLower = normalizeChipID(e.Name)
		e.PinCount = catalogPinCount(e.PinKind, e.PinArg)
		e.SearchText = buildChipSearchText(e.Name, e.Vendor, e.Core, e.CoreGroup, e.Family, e.FamilyLabel)
		// CubeMX keys use a wildcard X for the temperature/package suffix
		// (e.g. STM32F411CEUX). Let searches for the orderable STM32F411CEU6
		// also find the catalogue part.
		if len(e.Name) > 1 && strings.HasSuffix(e.Name, "X") && strings.HasPrefix(strings.ToUpper(e.Name), "STM32") {
			variant := e.Name[:len(e.Name)-1] + "6"
			e.SearchText += " " + strings.ToLower(variant) + " " + normalizeChipID(variant)
		}
		catalogByName[key] = len(catalogEntries)
		catalogEntries = append(catalogEntries, e)
	}
}

func (e *chipCatalogEntry) setPinCode(code string) {
	code = strings.TrimSpace(code)
	if i := strings.IndexByte(code, ':'); i >= 0 {
		e.PinKind = strings.TrimSpace(code[:i])
		e.PinArg = strings.TrimSpace(code[i+1:])
		return
	}
	e.PinKind = code
}

func splitCSV(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	// Single pass without the intermediate []string from strings.Split; most
	// peripheral lists hold one or two items, so trim each field in place and
	// keep substrings of the embedded catalogue (zero-copy).
	var out []string
	for {
		part := s
		if i := strings.IndexByte(s, ','); i >= 0 {
			part, s = s[:i], s[i+1:]
		} else {
			s = ""
		}
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
		if s == "" {
			return out
		}
	}
}

func normalizeChipID(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var chipVendorCanonical = map[string]string{
	"espressif":             "Espressif Systems",
	"espressif systems":     "Espressif Systems",
	"stc":                   "STC Micro",
	"stc micro":             "STC Micro",
	"stc microelectronics":  "STC Micro",
	"宏晶科技":                  "STC Micro",
	"宏景科技":                  "STC Micro",
	"puya":                  "Puya Semiconductor",
	"puya semiconductor":    "Puya Semiconductor",
	"asr":                   "ASR Microelectronics",
	"asr microelectronics":  "ASR Microelectronics",
	"nordic":                "Nordic Semiconductor",
	"nordic semiconductor":  "Nordic Semiconductor",
	"realtek semiconductor": "Realtek",
	"realtek":               "Realtek",
	"bouffalo":              "Bouffalo Lab",
	"bouffalo lab":          "Bouffalo Lab",
}

// canonicalChipVendor merges vendor aliases that came from curated chips and
// the bulk catalog so the picker never shows duplicate groups such as "STC"
// and "STC · 宏晶科技" or "Espressif" and "Espressif Systems".
func canonicalChipVendor(vendor string) string {
	key := strings.ToLower(strings.TrimSpace(vendor))
	if key == "" {
		return ""
	}
	if c, ok := chipVendorCanonical[key]; ok {
		return c
	}
	return strings.TrimSpace(vendor)
}

func chipVendorAlias(vendor string) string {
	return chipVendorAliases[strings.ToLower(strings.TrimSpace(vendor))]
}

func chipVendorLabel(vendor string) string {
	if l, ok := chipVendorLabels[strings.ToLower(strings.TrimSpace(vendor))]; ok {
		return l
	}
	if strings.TrimSpace(vendor) == "" {
		return "其他"
	}
	return vendor
}

func buildChipSearchText(name, vendor, core, coreGroup, family, familyLabel string) string {
	vendor = strings.TrimSpace(vendor)
	var b strings.Builder
	b.Grow(len(name)*2 + len(vendor)*3 + len(core) + len(coreGroup) + len(family) + len(familyLabel) + 16)
	writeField := func(i int, s string) {
		if i > 0 {
			b.WriteByte(' ')
		}
		for j := 0; j < len(s); j++ {
			c := s[j]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			b.WriteByte(c)
		}
	}
	writeField(0, name)
	writeField(1, normalizeChipID(name))
	writeField(2, vendor)
	writeField(3, chipVendorAlias(vendor))
	writeField(4, chipVendorLabel(vendor))
	writeField(5, core)
	writeField(6, coreGroup)
	writeField(7, family)
	writeField(8, familyLabel)
	return b.String()
}

var chipCoreGroupCache sync.Map

// chipCoreGroup normalises vendor core spellings into stable picker buckets,
// mirroring the original chip-picker.ts behaviour. Results are cached because
// thousands of catalog rows share a few dozen distinct core spellings.
func chipCoreGroup(core string) string {
	if v, ok := chipCoreGroupCache.Load(core); ok {
		return v.(string)
	}
	group := chipCoreGroupUncached(core)
	chipCoreGroupCache.Store(core, group)
	return group
}

func chipCoreGroupUncached(core string) string {
	raw := strings.TrimSpace(core)
	low := strings.ToLower(raw)
	matches := cortexCoreRe.FindAllString(raw, -1)
	if len(matches) > 0 {
		seen := map[string]bool{}
		var parts []string
		for _, m := range matches {
			ml := strings.ToLower(m)
			switch {
			case strings.HasPrefix(ml, "cortex-a"):
				m = "Cortex-A" + ml[len("cortex-a"):]
			case strings.HasPrefix(ml, "cortex-m"):
				m = "Cortex-M" + ml[len("cortex-m"):]
			}
			if !seen[m] {
				seen[m] = true
				parts = append(parts, m)
			}
		}
		sort.Slice(parts, func(i, j int) bool {
			ri, rj := cortexCoreRank(parts[i]), cortexCoreRank(parts[j])
			if ri != rj {
				return ri < rj
			}
			return parts[i] < parts[j]
		})
		if strings.Contains(low, "risc-v") || strings.Contains(low, "riscv") {
			parts = append(parts, "RISC-V")
		}
		if strings.Contains(low, "xtensa") {
			parts = append(parts, "Xtensa")
		}
		return strings.Join(parts, " + ")
	}
	switch {
	case strings.Contains(low, "risc-v") || strings.Contains(low, "riscv"):
		return "RISC-V"
	case strings.Contains(low, "xtensa"):
		return "Xtensa"
	case strings.Contains(low, "star-mc1"):
		return "STAR-MC1"
	case strings.Contains(low, "8051") || strings.Contains(low, "mcs-51") || strings.Contains(low, "8xc251"):
		return "8051"
	case avrWordRe.MatchString(low):
		return "AVR"
	case picWordRe.MatchString(low):
		return "PIC"
	case strings.Contains(low, "stm8"):
		return "STM8"
	case strings.Contains(low, "msp430"):
		return "MSP430"
	case strings.HasPrefix(low, "mips"):
		return "MIPS"
	case strings.HasPrefix(low, "jl"):
		return "杰理 32-bit"
	case strings.Contains(low, "rl78"):
		return "RL78"
	case strings.Contains(low, "rxv"):
		return "RX"
	}
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(raw), "arm ") {
		raw = strings.TrimSpace(raw[4:])
	}
	if raw == "" {
		return "其他"
	}
	return raw
}

func cortexCoreRank(name string) float64 {
	if name == "Cortex-M0" {
		return 1
	}
	if name == "Cortex-M0+" {
		return 1.01
	}
	kind := 0.0
	if strings.HasPrefix(name, "Cortex-M") {
		kind = 2
	} else {
		kind = 3
	}
	num := 0.0
	if _, err := fmt.Sscanf(name[len("Cortex-X"):], "%f", &num); err == nil {
		return kind + num/1000.0
	}
	return 10
}

var stm32PackageCapacity = map[string]int{
	"J": 8, "D": 14, "E": 20, "F": 20, "G": 28, "K": 32, "T": 36, "U": 40,
	"C": 48, "R": 64, "Y": 64, "M": 80, "V": 100, "O": 100, "L": 100, "S": 100,
	"Q": 132, "Z": 144, "A": 144, "B": 144, "H": 144, "I": 176,
}

var stm32PackageNames = map[string]string{
	"J": "WLCSP8", "D": "WLCSP14", "E": "WLCSP20", "F": "TSSOP20", "G": "UFQFPN28",
	"K": "UFQFPN32", "T": "LQFP36", "U": "UFQFPN40", "C": "LQFP48", "R": "LQFP64",
	"Y": "WLCSP64", "M": "LQFP80", "V": "LQFP100", "O": "LQFP100", "L": "LQFP100",
	"S": "LQFP100", "Q": "LQFP132", "Z": "LQFP144", "A": "LQFP144", "B": "LQFP144",
	"H": "LQFP144", "I": "LQFP176",
}

func stm32Capacity(pkg string) int {
	if cap, ok := stm32PackageCapacity[strings.ToUpper(strings.TrimSpace(pkg))]; ok {
		return cap
	}
	return 64
}

func stm32PackageName(pkg string) string {
	pkg = strings.ToUpper(strings.TrimSpace(pkg))
	if name, ok := stm32PackageNames[pkg]; ok {
		return name
	}
	return fmt.Sprintf("LQFP%d", stm32Capacity(pkg))
}

func stm32BasePinNames(capacity int) []string {
	var groups []struct {
		port string
		nums []int
	}
	all := func() []int {
		out := make([]int, 16)
		for i := range out {
			out[i] = i
		}
		return out
	}
	switch {
	case capacity <= 8:
		groups = []struct {
			port string
			nums []int
		}{{"A", all()[:8]}}
	case capacity <= 14:
		groups = []struct {
			port string
			nums []int
		}{{"A", []int{0, 1, 2, 3, 4, 5, 6, 7, 9, 10}}, {"B", []int{0, 1}}}
	case capacity <= 20:
		groups = []struct {
			port string
			nums []int
		}{{"A", []int{0, 1, 2, 3, 4, 5, 6, 7, 9, 10, 11, 12, 13, 14, 15}}, {"B", []int{0, 1}}}
	case capacity <= 28:
		groups = []struct {
			port string
			nums []int
		}{{"A", all()}, {"B", []int{0, 1, 2, 10, 11}}}
	case capacity <= 48:
		groups = []struct {
			port string
			nums []int
		}{{"A", all()}, {"B", all()}, {"C", []int{13, 14, 15}}}
	case capacity <= 64:
		groups = []struct {
			port string
			nums []int
		}{{"A", all()}, {"B", all()}, {"C", all()}, {"D", []int{2}}}
	case capacity <= 100:
		groups = []struct {
			port string
			nums []int
		}{{"A", all()}, {"B", all()}, {"C", all()}, {"D", all()}, {"E", all()}}
	case capacity <= 144:
		groups = []struct {
			port string
			nums []int
		}{{"A", all()}, {"B", all()}, {"C", all()}, {"D", all()}, {"E", all()}, {"F", all()}}
	case capacity <= 176:
		groups = []struct {
			port string
			nums []int
		}{{"A", all()}, {"B", all()}, {"C", all()}, {"D", all()}, {"E", all()}, {"F", all()}, {"G", all()}}
	default:
		groups = []struct {
			port string
			nums []int
		}{{"A", all()}, {"B", all()}, {"C", all()}, {"D", all()}, {"E", all()}, {"F", all()}, {"G", all()}, {"H", all()}}
	}
	out := make([]string, 0, 64)
	for _, g := range groups {
		for _, n := range g.nums {
			out = append(out, fmt.Sprintf("P%s%d", g.port, n))
		}
	}
	return out
}

func stm32BasePinCount(capacity int) int {
	switch {
	case capacity <= 8:
		return 8
	case capacity <= 14:
		return 12
	case capacity <= 20:
		return 17
	case capacity <= 28:
		return 21
	case capacity <= 48:
		return 35
	case capacity <= 64:
		return 49
	case capacity <= 100:
		return 80
	case capacity <= 144:
		return 96
	case capacity <= 176:
		return 112
	default:
		return 128
	}
}

func catalogPinCount(kind, arg string) int {
	if kind == "stm" {
		return stm32BasePinCount(stm32Capacity(arg))
	}
	n, _ := strconv.Atoi(arg)
	return n
}

func catalogPins(kind, arg string) []string {
	// Empty pin metadata means the DFP/catalog carries no verified pin names
	// (for example a vendor DFP target whose manifest has only a package
	// feature count). Never synthesize placeholder pins for it.
	if strings.TrimSpace(kind) == "" || strings.TrimSpace(arg) == "" {
		return nil
	}
	if kind == "stm" {
		return stm32BasePinNames(stm32Capacity(arg))
	}
	n, _ := strconv.Atoi(arg)
	clamp := func(v, lo, hi int) int {
		if v < lo {
			return lo
		}
		if v > hi {
			return hi
		}
		return v
	}
	out := make([]string, 0, n)
	switch kind {
	case "esp":
		count := clamp(n, 8, 64)
		for i := 0; i < count; i++ {
			out = append(out, fmt.Sprintf("GPIO%d", i))
		}
	case "asr":
		count := clamp(n, 4, 64)
		for _, block := range [][2]int{{0, 18}, {23, 32}, {41, 46}, {58, 63}} {
			for i := block[0]; i < block[1] && len(out) < count; i++ {
				out = append(out, fmt.Sprintf("GPIO%02d", i))
			}
		}
	case "telink":
		count := clamp(n, 6, 40)
		for _, port := range []string{"PB", "PC", "PD", "PA", "PE"} {
			for i := 0; i < 8 && len(out) < count; i++ {
				out = append(out, fmt.Sprintf("%s%d", port, i))
			}
			if len(out) >= count {
				break
			}
		}
	case "stc":
		count := clamp(n, 8, 40)
		if count <= 8 {
			for i := 0; i < count; i++ {
				out = append(out, fmt.Sprintf("P3.%d", i))
			}
		} else {
			out = append(out, "P3.1", "P3.0")
			used := map[string]bool{"P3.1": true, "P3.0": true}
			for _, port := range []string{"P0", "P1", "P2", "P4", "P3"} {
				for i := 0; i < 8 && len(out) < count; i++ {
					name := fmt.Sprintf("%s.%d", port, i)
					if used[name] {
						continue
					}
					used[name] = true
					out = append(out, name)
				}
			}
		}
	case "stm":
		return stm32BasePinNames(stm32Capacity(arg))
	default: // arm
		count := clamp(n, 6, 176)
		for _, port := range []string{"PA", "PB", "PC", "PD", "PE", "PF", "PG", "PH", "PI", "PJ", "PK"} {
			for i := 0; i < 16 && len(out) < count; i++ {
				out = append(out, fmt.Sprintf("%s%d", port, i))
			}
			if len(out) >= count {
				break
			}
		}
	}
	return out
}

func (e *chipCatalogEntry) packageName() string {
	if strings.TrimSpace(e.PinKind) == "" || strings.TrimSpace(e.PinArg) == "" {
		return ""
	}
	switch e.PinKind {
	case "stm":
		return stm32PackageName(e.PinArg)
	case "stc":
		return fmt.Sprintf("%d 脚 8051 封装", e.PinCount)
	case "esp":
		return fmt.Sprintf("QFN / 模组 %d GPIO", e.PinCount)
	default:
		return fmt.Sprintf("%d 脚封装", e.PinCount)
	}
}

func formatChipMemory(flashKB, ramKB int) string {
	flash := "无内置 Flash"
	if flashKB > 0 {
		flash = fmt.Sprintf("%dKB Flash", flashKB)
	}
	ram := "未知 RAM"
	if ramKB > 0 {
		ram = fmt.Sprintf("%dKB RAM", ramKB)
	}
	return flash + " / " + ram
}

func (e *chipCatalogEntry) toChipSpec() *ChipSpec {
	c := &ChipSpec{
		Name:          e.Name,
		Vendor:        e.Vendor,
		Core:          e.Core,
		Family:        e.FamilyLabel,
		Package:       e.packageName(),
		FlashKB:       e.FlashKB,
		RAMKB:         e.RAMKB,
		Pins:          catalogPins(e.PinKind, e.PinArg),
		UART:          append([]string(nil), e.UARTs...),
		I2C:           append([]string(nil), e.I2Cs...),
		SPI:           append([]string(nil), e.SPIs...),
		Timers:        append([]string(nil), e.Timers...),
		ADC:           append([]string(nil), e.ADCs...),
		HasPWM:        e.HasPWM,
		HasEXTI:       e.HasEXTI,
		HasRadio:      e.HasRadio,
		Note:          fmt.Sprintf("%s · %s · %d MHz · %s", e.FamilyLabel, chipVendorLabel(e.Vendor), e.ClockMHz, formatChipMemory(e.FlashKB, e.RAMKB)),
		DefaultBus:    map[string]string{},
		SupportStatus: DeviceStatusSelectionOnly,
	}
	if len(c.UART) > 0 {
		c.DefaultBus["instance.uart"] = c.UART[0]
	}
	if len(c.I2C) > 0 {
		c.DefaultBus["instance.i2c"] = c.I2C[0]
	}
	if len(c.SPI) > 0 {
		c.DefaultBus["instance.spi"] = c.SPI[0]
	}
	if len(c.Timers) > 0 {
		c.DefaultBus["instance.timer"] = c.Timers[0]
	}
	if len(c.ADC) > 0 {
		c.DefaultBus["instance.adc"] = c.ADC[0]
	}
	return c
}

func buildChipBriefs() {
	chipBriefs = make([]chipBrief, 0, len(chipDB)+len(catalogEntries))
	for i, c := range chipDB {
		coreGroup := chipCoreGroup(c.Core)
		family := strings.ToLower(strings.TrimSpace(c.Family))
		if family == "" {
			family = "other"
		}
		clock := parseClockMHz(c.Note + " " + c.Core)
		vendor := canonicalChipVendor(c.Vendor)
		chipBriefs = append(chipBriefs, chipBrief{
			Name:        c.Name,
			Vendor:      vendor,
			Core:        c.Core,
			CoreGroup:   coreGroup,
			Family:      family,
			FamilyLabel: c.Family,
			ClockMHz:    clock,
			FlashKB:     c.FlashKB,
			RAMKB:       c.RAMKB,
			PinCount:    len(c.Pins),
			Curated:     true,
			Popular:     c.Popular,
			ModelLower:  strings.ToLower(c.Name),
			IDLower:     normalizeChipID(c.Name),
			SearchText:  buildChipSearchText(c.Name, vendor, c.Core, coreGroup, family, c.Family),
			Order:       i,
		})
	}
	offset := len(chipBriefs)
	for i := range catalogEntries {
		e := &catalogEntries[i]
		family := strings.ToLower(strings.TrimSpace(e.Family))
		if family == "" {
			family = "other"
		}
		chipBriefs = append(chipBriefs, chipBrief{
			Name:        e.Name,
			Vendor:      canonicalChipVendor(e.Vendor),
			Core:        e.Core,
			CoreGroup:   e.CoreGroup,
			Family:      family,
			FamilyLabel: e.FamilyLabel,
			ClockMHz:    e.ClockMHz,
			FlashKB:     e.FlashKB,
			RAMKB:       e.RAMKB,
			PinCount:    e.PinCount,
			ModelLower:  e.ModelLower,
			IDLower:     e.IDLower,
			SearchText:  e.SearchText,
			Order:       offset + i,
		})
	}
	chipBriefByLower = make(map[string]int, len(chipBriefs))
	for i := range chipBriefs {
		key := chipBriefs[i].ModelLower
		if key == "" {
			continue
		}
		if _, exists := chipBriefByLower[key]; !exists {
			chipBriefByLower[key] = i
		}
	}
}

var clockMHzRe = regexp.MustCompile(`(\d+)\s*MHz`)

func parseClockMHz(s string) int {
	if m := clockMHzRe.FindStringSubmatch(s); len(m) == 2 {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

func groupCounts(values map[string]*ChipPickerGroup) []ChipPickerGroup {
	out := make([]ChipPickerGroup, 0, len(values))
	for _, g := range values {
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Label < out[j].Label
	})
	return out
}

func buildChipPickerGroups() {
	vendors := map[string]*ChipPickerGroup{}
	cores := map[string]*ChipPickerGroup{}
	families := map[string]*ChipPickerGroup{}
	bump := func(m map[string]*ChipPickerGroup, id, label string) {
		if g, ok := m[id]; ok {
			g.Count++
			return
		}
		m[id] = &ChipPickerGroup{ID: id, Label: label, Count: 1}
	}
	for _, b := range chipBriefs {
		bump(vendors, b.Vendor, chipVendorLabel(b.Vendor))
		bump(cores, b.CoreGroup, b.CoreGroup)
		famLabel := b.FamilyLabel
		if famLabel == "" {
			famLabel = b.Family
		}
		bump(families, b.Family, famLabel)
	}
	chipVendorGroups = groupCounts(vendors)
	chipCoreGroups = groupCounts(cores)
	chipFamilyGroups = groupCounts(families)
}

// CatalogChipCount returns the number of chips in the complete built-in
// catalogue (curated + CubeMX STM32 + vendor catalogues).
func CatalogChipCount() int {
	return len(chipBriefs)
}

func CuratedChipCount() int {
	return len(chipDB)
}

// CatalogStats returns short numbers for the picker header/tooltips.
func CatalogStats() (curated, catalog, vendors int) {
	ensureChipCatalogReady()
	return len(chipDB), len(catalogEntries), len(chipVendorGroups)
}

func chipLookupLocked(name string) *ChipSpec {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return nil
	}
	if c, ok := chipByName[key]; ok {
		return c
	}
	idx, ok := catalogByName[key]
	if !ok {
		return nil
	}
	if c, ok := catalogSpecCache[idx]; ok {
		return c
	}
	c := catalogEntries[idx].toChipSpec()
	catalogSpecCache[idx] = c
	return c
}

var chipTapeSuffixRe = regexp.MustCompile(`(?i)(?:-)?(?:TR|T&R|TRAY|TU|TUBE|REEL)$`)

// chipOrderableCandidates returns normalized candidate device names for an
// orderable part number. Distributors append tape/reel or package suffixes
// (STM32F030F4P6TR, GD32F103VET6A, MS51FB9AE-T, HC32F460PETB-LQFP100) while
// vendor catalogs/DFPs index the underlying device or package-family name.
// Candidates are ordered from most specific to broadest; callers only accept
// an exact catalog/SDK target hit, never a fuzzy match.
func chipOrderableCandidates(name string) []string {
	raw := strings.ToUpper(strings.TrimSpace(name))
	if raw == "" {
		return nil
	}
	seen := map[string]bool{}
	cands := make([]string, 0, 16)
	add := func(s string) {
		s = strings.ToUpper(strings.TrimSpace(s))
		if len(s) < 3 || seen[s] {
			return
		}
		seen[s] = true
		cands = append(cands, s)
	}
	add(raw)
	bases := []string{raw}
	for pass := 0; pass < 2; pass++ {
		for _, b := range append([]string(nil), bases...) {
			if nb := chipTapeSuffixRe.ReplaceAllString(b, ""); nb != b {
				bases = append(bases, nb)
				add(nb)
			}
		}
	}
	// STM32 order codes use 6/8/B as the flash/package letter while CubeMX
	// lists wildcard package names ending in X (STM32F030F4P6 -> STM32F030F4PX).
	for _, b := range append([]string(nil), bases...) {
		if strings.HasPrefix(b, "STM32") && len(b) >= 10 {
			add(b[:len(b)-1] + "X")
		}
	}
	// Temperature/order/revision letter after the package digit (STM32L151C8T6A)
	// strips to the same CubeMX wildcard device (STM32L151C8TX).
	for _, b := range append([]string(nil), bases...) {
		if strings.HasPrefix(b, "STM32") && len(b) >= 10 && (b[len(b)-1] == 'A' || b[len(b)-1] == 'Y' || b[len(b)-1] == 'K' || b[len(b)-1] == 'J') {
			trimmed := b[:len(b)-1]
			add(trimmed)
			if len(trimmed) >= 9 {
				add(trimmed[:len(trimmed)-1] + "X")
			}
		}
	}
	// Revision / temperature / packing suffix (GD32F303VET6A, LPC824...Y).
	for _, b := range append([]string(nil), bases...) {
		if len(b) < 8 {
			continue
		}
		switch b[len(b)-1] {
		case 'A', 'Y', 'K', 'J':
			add(b[:len(b)-1])
		}
	}
	// Package / tape trailing characters (up to 8 chars, e.g. MSP430G2553IPW28R
	// -> MSP430G2553, ATTINY816-MNR -> ATTINY816, XMC1302-T038X0032ABT).
	for _, b := range append([]string(nil), bases...) {
		maxCut := 8
		if len(b) < 10 {
			maxCut = 2
		}
		for cut := 1; cut <= maxCut && len(b)-cut >= 6; cut++ {
			base := b[:len(b)-cut]
			// Only treat it as a package/order suffix when it starts with a
			// letter (package/temperature/tape codes), not an arbitrary digit.
			rem := b[len(b)-cut:]
			if rem[0] >= 'A' && rem[0] <= 'Z' {
				add(base)
			}
		}
	}
	// Dash-separated package suffix (MS51FB9AE-T, HC32F460PETB-LQFP100).
	for _, b := range append([]string(nil), bases...) {
		if i := strings.LastIndex(b, "-"); i >= 6 {
			add(b[:i])
		}
	}
	return cands
}

func chipCloneWithName(c *ChipSpec, name string) *ChipSpec {
	if c == nil {
		return nil
	}
	clone := *c
	clone.Name = strings.ToUpper(strings.TrimSpace(name))
	return &clone
}

func chipSpecFromSDKTarget(name string, pack *SDKPack, targetKey string, t SDKTarget) *ChipSpec {
	vendor := ""
	if pack != nil {
		vendor = strings.TrimSpace(pack.Vendor)
	}
	family := strings.TrimSpace(t.Device)
	if family == "" {
		family = targetKey
	}
	c := &ChipSpec{
		Name:          strings.ToUpper(strings.TrimSpace(name)),
		Vendor:        vendor,
		Core:          strings.TrimSpace(t.Core),
		Family:        family,
		FlashKB:       t.FlashKB,
		RAMKB:         t.RAMKB,
		Note:          fmt.Sprintf("%s · %s · %s", family, targetKey, formatChipMemory(t.FlashKB, t.RAMKB)),
		DefaultBus:    map[string]string{},
		SupportStatus: DeviceStatusPorted,
	}
	if c.Core == "" && pack != nil {
		if pack.Arch != "" && !strings.EqualFold(pack.Arch, "cmsis-dfp") {
			c.Core = pack.Arch
		} else {
			c.Core = "ARM Cortex-M"
		}
	}
	return c
}

func chipSiliconAlias(name string) string {
	up := strings.ToUpper(strings.TrimSpace(name))
	switch up {
	case "ESP32-D0WD-V3", "ESP32-D0WDQ6-V3", "ESP32-U4WDH", "ESP32-PICO-V3-02":
		// Same classic ESP32 Xtensa dual-core MCU die; package/embedded-flash
		// variants are handled by the ESP-IDF target "esp32".
		return "ESP32"
	}
	if strings.HasPrefix(up, "ESP8285") {
		// ESP8285 is the ESP8266EX die with in-package 1 MB flash.
		return "ESP8266EX"
	}
	return ""
}

// chipKnownWithoutSDK checks curated chips and the already-loaded TSV
// catalogue without consulting installed DFP/arch SDK packs (which touch the
// filesystem). Prompt-alias initialization uses this to stay in-memory.
func chipKnownWithoutSDK(name string) bool {
	orig := strings.ToUpper(strings.TrimSpace(name))
	key := strings.ToLower(orig)
	if key == "" {
		return false
	}
	if _, ok := chipByName[key]; ok {
		return true
	}
	if base := chipSiliconAlias(orig); base != "" {
		if _, ok := chipByName[strings.ToLower(base)]; ok {
			return true
		}
	}
	if _, ok := catalogByName[key]; ok {
		return true
	}
	for _, cand := range chipOrderableCandidates(orig) {
		if _, ok := catalogByName[strings.ToLower(cand)]; ok {
			return true
		}
	}
	return false
}

func lookupChip(name string) *ChipSpec {
	orig := strings.ToUpper(strings.TrimSpace(name))
	key := strings.ToLower(orig)
	if key == "" {
		return nil
	}
	if c, ok := chipByName[key]; ok {
		return c
	}
	if base := chipSiliconAlias(orig); base != "" {
		if c, ok := chipByName[strings.ToLower(base)]; ok {
			return chipCloneWithName(c, orig)
		}
	}
	if !chipCatalogLoaded.Load() {
		ensureChipCatalogReady()
	}
	catalogMu.Lock()
	if c := chipLookupLocked(key); c != nil {
		catalogMu.Unlock()
		return c
	}
	// 可订购型号回退：去掉编带/封装/版本后缀或 STM32 T6→TX/X 通配，
	// 命中目录后保留用户输入的完整型号名。
	for _, cand := range chipOrderableCandidates(orig) {
		ck := strings.ToLower(cand)
		if ck == key {
			continue
		}
		if _, ok := catalogByName[ck]; !ok {
			continue
		}
		if c := chipLookupLocked(ck); c != nil {
			catalogMu.Unlock()
			return chipCloneWithName(c, orig)
		}
	}
	catalogMu.Unlock()

	// 目录里没有登记的衍生料号，但已安装的 DFP / vendor SDK 明确声明了
	// 对应 target（如 NXP MKL17Z64VFM4 -> MKL17Z64xxx4、Geehy APM32F103RCT6）
	// 时，用 SDK target 的真实 Core/Flash/RAM 元数据构造目录条目。
	if h, ok := lookupDFPTarget(orig); ok && h != nil && h.pack != nil {
		catalogMu.Lock()
		if c := chipLookupLocked(strings.ToLower(h.key)); c != nil {
			catalogMu.Unlock()
			return chipCloneWithName(c, orig)
		}
		catalogMu.Unlock()
		return chipSpecFromSDKTarget(orig, h.pack, h.key, h.value)
	}
	if h, ok := lookupArchTarget(orig); ok && h != nil && h.pack != nil {
		return chipSpecFromSDKTarget(orig, h.pack, h.key, h.value)
	}
	return nil
}

func chipCatalogNames() []string {
	ensureChipCatalogReady()
	out := make([]string, 0, len(chipBriefs))
	for _, b := range chipBriefs {
		out = append(out, b.Name)
	}
	return out
}

// chipCatalogPrefix finds the shortest catalog part whose name starts with
// prefix. Curated chips are searched by callers first.
func chipCatalogPrefix(prefix string) *ChipSpec {
	ensureChipCatalogReady()
	prefix = strings.ToLower(strings.TrimSpace(prefix))
	if prefix == "" {
		return nil
	}
	best := ""
	for i := range catalogEntries {
		name := catalogEntries[i].Name
		if !strings.HasPrefix(catalogEntries[i].ModelLower, prefix) {
			continue
		}
		if best == "" || len(name) < len(best) || (len(name) == len(best) && name < best) {
			best = name
		}
	}
	if best == "" {
		return nil
	}
	return lookupChip(best)
}

// filterChipPicker searches the lightweight index. kind is one of all,
// curated, vendor, core, family; id narrows vendor/core/family buckets.
func filterChipPicker(query, kind, id string, page, pageSize int) (items []chipBrief, total, pages, actualPage int) {
	ensureChipCatalogReady()
	key := chipPickerFilterCacheKey{query: strings.ToLower(strings.TrimSpace(query)), kind: kind, id: id, page: page, pageSize: pageSize, usageRev: chipUsageCacheRev(), sdkRev: currentChipSDKSummaryRev()}
	chipPickerFilterCacheMu.Lock()
	for i := range chipPickerFilterCache {
		if chipPickerFilterCache[i].key == key {
			e := chipPickerFilterCache[i]
			chipPickerFilterCacheMu.Unlock()
			return append([]chipBrief(nil), e.items...), e.total, e.pages, e.actual
		}
	}
	chipPickerFilterCacheMu.Unlock()
	items, total, pages, actualPage = filterChipPickerUncached(query, kind, id, page, pageSize)
	chipPickerFilterCacheMu.Lock()
	if len(chipPickerFilterCache) >= 8 {
		copy(chipPickerFilterCache, chipPickerFilterCache[1:])
		chipPickerFilterCache = chipPickerFilterCache[:7]
	}
	chipPickerFilterCache = append(chipPickerFilterCache, chipPickerFilterCacheEntry{
		key: key, items: append([]chipBrief(nil), items...), total: total, pages: pages, actual: actualPage,
	})
	chipPickerFilterCacheMu.Unlock()
	return items, total, pages, actualPage
}

var (
	chipBriefTierMu    sync.RWMutex
	chipBriefTierRev   uint64
	chipBriefTierCache []int8 // -1 = unknown, 0/1/2 = cached chipPickerTier
)

func chipBriefTierCached(idx int, name string) int {
	rev := currentChipSDKSummaryRev()
	n := len(chipBriefs)
	chipBriefTierMu.RLock()
	if len(chipBriefTierCache) == n && chipBriefTierRev == rev && idx >= 0 && idx < n {
		if v := chipBriefTierCache[idx]; v >= 0 {
			chipBriefTierMu.RUnlock()
			return int(v)
		}
	}
	chipBriefTierMu.RUnlock()

	t := chipPickerTier(name)
	chipBriefTierMu.Lock()
	if len(chipBriefTierCache) != n || chipBriefTierRev != rev {
		chipBriefTierCache = make([]int8, n)
		for i := range chipBriefTierCache {
			chipBriefTierCache[i] = -1
		}
		chipBriefTierRev = rev
	}
	if idx >= 0 && idx < len(chipBriefTierCache) {
		chipBriefTierCache[idx] = int8(t)
	}
	chipBriefTierMu.Unlock()
	return t
}

// chipPickerTier orders chips by immediate availability:
//   - 0: usable now (synthesized support or device pack already cached)
//   - 1: a matching pack exists but has to be downloaded first
//   - 2: no support pack matched (kept outside the main usable list)
func chipPickerTier(name string) int {
	s := ChipSDKSummary(name)
	switch {
	case !s.OK:
		return 2
	case s.Ready:
		return 0
	default:
		return 1
	}
}

// chipPickerTierForBrief returns the cached SDK tier for a picker row without
// allocating an uppercase cache key or resolving SDK packs again.
func chipPickerTierForBrief(name string) int {
	key := strings.ToLower(strings.TrimSpace(name))
	if idx, ok := chipBriefByLower[key]; ok && idx >= 0 && idx < len(chipBriefs) {
		return chipBriefTierCached(idx, chipBriefs[idx].Name)
	}
	return chipPickerTier(name)
}

func sortChipBriefsByTier(items []chipBrief) {
	if len(items) < 2 {
		return
	}
	tiers := make([]int, len(items))
	ready := true
	for i := range items {
		tiers[i] = chipPickerTierForBrief(items[i].Name)
		if tiers[i] != 0 {
			ready = false
		}
	}
	if ready {
		return
	}
	idx := make([]int, len(items))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(i, j int) bool {
		a, b := idx[i], idx[j]
		if tiers[a] != tiers[b] {
			return tiers[a] < tiers[b]
		}
		// 2026-12-26: within the same SDK-availability tier, curated chips come
		// before the imported vendor catalogue, so the default picker starts with
		// the familiar STM32F407VGT6 / STM32F103C8T6 parts instead of an
		// arbitrary CubeMX wildcard part.
		if items[a].Curated != items[b].Curated {
			return items[a].Curated
		}
		return items[a].Order < items[b].Order
	})
	out := make([]chipBrief, len(items))
	for i, at := range idx {
		out[i] = items[at]
	}
	copy(items, out)
}

func filterChipPickerUncached(query, kind, id string, page, pageSize int) (items []chipBrief, total, pages, actualPage int) {
	if pageSize <= 0 {
		pageSize = 80
	}
	queryRaw := strings.ToLower(strings.TrimSpace(query))
	tokens := searchQueryTokens(queryRaw)
	clampPage := func(total int) int {
		pages = (total + pageSize - 1) / pageSize
		if pages == 0 {
			return 0
		}
		if page < 0 {
			return 0
		}
		if page >= pages {
			return pages - 1
		}
		return page
	}
	// Exact orderable part number (STM32F030F4P6TR, GD32F103VET6A,
	// MKL17Z64VFM4, ...) resolved through a catalog alias or SDK target.
	if queryRaw != "" && len(tokens) == 1 {
		if _, exists := chipBriefByLower[queryRaw]; !exists {
			if c := lookupChip(queryRaw); c != nil && strings.EqualFold(c.Name, queryRaw) {
				vendor := canonicalChipVendor(c.Vendor)
				coreGroup := chipCoreGroup(c.Core)
				family := strings.ToLower(strings.TrimSpace(c.Family))
				if family == "" {
					family = "other"
				}
				pinCount := len(c.Pins)
				if pinCount == 0 {
					if n, err := strconv.Atoi(strings.TrimSpace(c.Package)); err == nil {
						pinCount = n
					}
				}
				b := chipBrief{
					Name:        c.Name,
					Vendor:      vendor,
					Core:        c.Core,
					CoreGroup:   coreGroup,
					Family:      family,
					FamilyLabel: c.Family,
					ClockMHz:    parseClockMHz(c.Note + " " + c.Core),
					FlashKB:     c.FlashKB,
					RAMKB:       c.RAMKB,
					PinCount:    pinCount,
					ModelLower:  strings.ToLower(c.Name),
					IDLower:     normalizeChipID(c.Name),
					SearchText:  strings.ToLower(c.Name + " " + vendor + " " + c.Core + " " + coreGroup + " " + family + " " + c.Family),
					Order:       -1,
				}
				allow := true
				switch kind {
				case chipPickerKindCurated:
					allow = false
				case chipPickerKindVendor:
					allow = id == "" || b.Vendor == id
				case chipPickerKindCore:
					allow = id == "" || b.CoreGroup == id
				case chipPickerKindFamily:
					allow = id == "" || b.Family == id
				}
				if allow {
					sortChipBriefsByTier([]chipBrief{b})
					if page <= 0 {
						return []chipBrief{b}, 1, 1, 0
					}
					return nil, 1, 1, 0
				}
			}
		}
	}
	// "常用" is dynamically built: recently used chips (by last-use time)
	// first, then curated chips filling the remaining slots. With no usage
	// history this is exactly the curated list.
	if queryRaw == "" && kind == chipPickerKindCommon {
		common := commonChipBriefs(loadChipUsageHistory())
		sortChipBriefsByTier(common)
		return paginateChipBriefs(common, page, pageSize)
	}
	// Hot path: the full catalogue list with no keyword can be sliced
	// directly, avoiding a 10k-element scan/allocation on every frame.
	if queryRaw == "" && (kind == "" || kind == chipPickerKindAll) {
		total = len(chipBriefs)
		actualPage = clampPage(total)
		start := actualPage * pageSize
		if start >= total {
			return nil, total, pages, actualPage
		}
		end := start + pageSize
		if end > total {
			end = total
		}
		out := append([]chipBrief(nil), chipBriefs[start:end]...)
		sortChipBriefsByTier(out)
		return out, total, pages, actualPage
	}
	type match struct {
		idx   int
		score int
		tier  int
	}
	matched := make([]match, 0, 128)
	for i := range chipBriefs {
		b := &chipBriefs[i]
		switch kind {
		case chipPickerKindCurated:
			if !b.Curated {
				continue
			}
		case chipPickerKindVendor:
			if id != "" && b.Vendor != id {
				continue
			}
		case chipPickerKindCore:
			if id != "" && b.CoreGroup != id {
				continue
			}
		case chipPickerKindFamily:
			if id != "" && b.Family != id {
				continue
			}
		}
		if len(tokens) > 0 {
			ok := true
			for _, tok := range tokens {
				if !searchTokenMatchesText(b.SearchText, tok) {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
		}
		score := 0
		if queryRaw != "" {
			switch {
			case b.ModelLower == queryRaw:
				score = 120
			case b.IDLower == queryRaw:
				score = 112
			case strings.HasPrefix(b.ModelLower, queryRaw):
				score = 100
			case strings.HasPrefix(b.IDLower, queryRaw):
				score = 92
			case strings.Contains(b.ModelLower, queryRaw):
				at := strings.Index(b.ModelLower, queryRaw)
				if at > 30 {
					at = 30
				}
				score = 80 - at
			case strings.Contains(b.IDLower, queryRaw):
				at := strings.Index(b.IDLower, queryRaw)
				if at > 30 {
					at = 30
				}
				score = 70 - at
			case strings.HasPrefix(b.SearchText, queryRaw):
				score = 60
			default:
				score = 50
			}
			if b.Popular {
				score += 8
			} else if b.Curated {
				score += 4
			}
		}
		matched = append(matched, match{idx: i, score: score})
	}
	total = len(matched)
	actualPage = clampPage(total)
	start := actualPage * pageSize
	if start >= total {
		return nil, total, pages, actualPage
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	// Computing ChipSDKSummary for all 10k chips synchronously on the first
	// keystroke (e.g. "s" or "stm") stalls the UI thread. When the match set
	// is small we compute tiers for all matches; when it is huge we first
	// rank by (score, Curated, Order) and only resolve SDK tiers for the
	// leading candidate window covering the requested page.
	const fullTierLimit = 250
	if total <= fullTierLimit {
		for i := range matched {
			m := &matched[i]
			m.tier = chipBriefTierCached(m.idx, chipBriefs[m.idx].Name)
		}
		sort.SliceStable(matched, func(i, j int) bool {
			if len(tokens) > 0 && matched[i].score != matched[j].score {
				return matched[i].score > matched[j].score
			}
			if matched[i].tier != matched[j].tier {
				return matched[i].tier < matched[j].tier
			}
			ci, cj := chipBriefs[matched[i].idx].Curated, chipBriefs[matched[j].idx].Curated
			if ci != cj {
				return ci
			}
			return chipBriefs[matched[i].idx].Order < chipBriefs[matched[j].idx].Order
		})
	} else {
		sort.SliceStable(matched, func(i, j int) bool {
			if len(tokens) > 0 && matched[i].score != matched[j].score {
				return matched[i].score > matched[j].score
			}
			ci, cj := chipBriefs[matched[i].idx].Curated, chipBriefs[matched[j].idx].Curated
			if ci != cj {
				return ci
			}
			return chipBriefs[matched[i].idx].Order < chipBriefs[matched[j].idx].Order
		})
		window := end + 160
		if window > total {
			window = total
		}
		for i := 0; i < window; i++ {
			m := &matched[i]
			m.tier = chipBriefTierCached(m.idx, chipBriefs[m.idx].Name)
		}
		sort.SliceStable(matched[:window], func(i, j int) bool {
			if len(tokens) > 0 && matched[i].score != matched[j].score {
				return matched[i].score > matched[j].score
			}
			if matched[i].tier != matched[j].tier {
				return matched[i].tier < matched[j].tier
			}
			ci, cj := chipBriefs[matched[i].idx].Curated, chipBriefs[matched[j].idx].Curated
			if ci != cj {
				return ci
			}
			return chipBriefs[matched[i].idx].Order < chipBriefs[matched[j].idx].Order
		})
	}
	items = make([]chipBrief, 0, end-start)
	for _, m := range matched[start:end] {
		items = append(items, chipBriefs[m.idx])
	}
	return items, total, pages, actualPage
}

// chipPickDefault returns the brief for the current chip if present.
func chipPickDefault(name string) string {
	ensureChipCatalogReady()
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return ""
	}
	if idx, ok := chipBriefByLower[key]; ok && idx >= 0 && idx < len(chipBriefs) {
		return chipBriefs[idx].Name
	}
	return ""
}
