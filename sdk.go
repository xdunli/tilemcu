package main

import (
	"embed"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// SDKTarget describes one concrete MCU density/device target inside an SDK pack.
type SDKTarget struct {
	GCCStartup string `json:"gcc_startup"`
	ARMStartup string `json:"arm_startup"`
	Linker     string `json:"linker"`
}

// SDKPack is an external vendor SDK/HAL plugin stored under <app>/sdks/<id>.
// The compiler only embeds the BSP adapter template; vendor HAL/CMSIS sources
// stay outside the binary and are copied into exported projects on demand.
type SDKPack struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	Vendor       string               `json:"vendor"`
	Series       string               `json:"series"`
	Description  string               `json:"description"`
	License      string               `json:"license"`
	Source       string               `json:"source"`
	HalFamily    string               `json:"hal_family"`
	HalInc       string               `json:"hal_inc"`
	HalSrc       string               `json:"hal_src"`
	CMSISInc     string               `json:"cmsis_inc"`
	DeviceInc    string               `json:"device_inc"`
	SystemSrc    string               `json:"system_src"`
	Targets      map[string]SDKTarget `json:"targets"`
	Dir          string               `json:"-"`
	FamilyDefine string               `json:"-"`
	HalMacro     string               `json:"-"`
}

//go:embed templates/bsp_stm32.c
var bspSTM32Source string

//go:embed templates/freertos/gcc/arm_cm3/port.c
var freeRTOSGCCPortC string

//go:embed templates/freertos/gcc/arm_cm3/portmacro.h
var freeRTOSGCCPortmacroH string

//go:embed templates/spl_f1
var splF1Pack embed.FS

var (
	sdkPacksOnce sync.Once
	sdkPacks     []*SDKPack
)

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
	return dirs
}

func loadSDKPack(dir string, manifestPath string) *SDKPack {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil
	}
	data = []byte(strings.TrimPrefix(string(data), "\ufeff"))
	var p SDKPack
	if err := json.Unmarshal(data, &p); err != nil {
		return nil
	}
	if strings.TrimSpace(p.ID) == "" || strings.TrimSpace(p.Series) == "" || len(p.Targets) == 0 {
		return nil
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	p.Dir = abs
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
	return &p
}

// LoadSDKPacks scans external plugin directories once per process.
func LoadSDKPacks() []*SDKPack {
	sdkPacksOnce.Do(func() {
		seen := map[string]bool{}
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
				p := loadSDKPack(dir, filepath.Join(dir, "manifest.json"))
				if p == nil || seen[p.ID] {
					continue
				}
				seen[p.ID] = true
				sdkPacks = append(sdkPacks, p)
			}
		}
		sort.SliceStable(sdkPacks, func(i, j int) bool {
			return len(sdkPacks[i].Series) > len(sdkPacks[j].Series)
		})
	})
	return sdkPacks
}

// ResetSDKPackCache is used by tests that create temporary SDK directories.
func ResetSDKPackCache() {
	sdkPacksOnce = sync.Once{}
	sdkPacks = nil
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

// ResolveSDKPackForChip finds a matching external SDK plugin and concrete target.
func ResolveSDKPackForChip(chip *ChipSpec) (*SDKPack, string, SDKTarget, bool) {
	if chip == nil {
		return nil, "", SDKTarget{}, false
	}
	name := strings.ToUpper(strings.TrimSpace(chip.Name))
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

func sdkPickNumber(s string) int {
	m := chipDigitsRe.FindString(s)
	if m == "" {
		return 0
	}
	n, _ := strconv.Atoi(m)
	return n
}

type chipSDKSummary struct {
	OK       bool
	PackName string
	PackID   string
	Target   string
	Label    string
}

var chipSDKSummaryMu sync.Mutex
var chipSDKSummaryCache = map[string]chipSDKSummary{}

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
	chip := ChipByName(name)
	if chip != nil {
		if pack, targetKey, _, ok := ResolveSDKPackForChip(chip); ok && pack != nil {
			summary = chipSDKSummary{OK: true, PackName: pack.Name, PackID: pack.ID, Target: targetKey, Label: "厂商 HAL"}
		}
	}
	if !summary.OK {
		up := strings.ToUpper(name)
		switch {
		case strings.HasPrefix(up, "STC") || strings.HasPrefix(up, "AT89"):
			summary = chipSDKSummary{OK: true, PackName: "Keil C51 设备支持", PackID: "keil-c51:" + up, Target: up, Label: "Keil C51"}
		case strings.HasPrefix(up, "CH32V"):
			summary = chipSDKSummary{OK: true, PackName: "RISC-V GCC 设备支持", PackID: "riscv-gcc:" + up, Target: up, Label: "RISC-V GCC"}
		}
	}
	chipSDKSummaryMu.Lock()
	chipSDKSummaryCache[key] = summary
	chipSDKSummaryMu.Unlock()
	return summary
}
