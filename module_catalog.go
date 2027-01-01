package main

import (
	"regexp"
	"strconv"
	"strings"
)

// ModuleSpec describes one wireless module supported by TileMCU. Every model
// has its own catalog entry and its own model-specific operation blocks, even
// when several models share a driver code path (SX1278 LoRa modules from
// different vendors, nRF24-compatible 2.4G modules, ESP-AT modules, etc).
type ModuleSpec struct {
	Name         string
	Slug         string // C identifier suffix, e.g. Ra_01
	Vendor       string // 安信可 / 亿佰特 / 乐鑫 / 移远 ...
	VendorEN     string // Ai-Thinker / EBYTE / Espressif ...
	Category     string // lora, lora_uart, lorawan, g24, rf433, uwb, wifi, nbiot, cat1, gsm, ble, gnss
	CategoryName string
	Interface    string // SPI or UART
	Chip         string // SX1278 / SX1262 / LLCC68 / ASR6601 / ESP8266 / nRF24L01+ ...
	Profile      string // sx127x / sx126x / nrf24 / lora_at / lorawan_at / wifi_at / modem_at / ble_at / gnss / rf433_at / uwb_at
	Frequency    string
	DriverDir    string
	Summary      string
	OfficialSDK  string
	OfficialURL  string
	UsageNote    string
	Protocol     string
	Aliases      []string
}

var moduleDB []ModuleSpec

func init() {
	moduleDB = buildModules()
}

// PAN3120-based Ai-SG01-P carries a GC1131 RF front end controlled by two
// extra MCU pins (CPS / CSD). Keep the board defaults and fallback logic in
// one place so codegen, validation and the pin report agree.
const (
	pan3120GcCpsDefault = "PB0"
	pan3120GcCsdDefault = "PB11"
)

func isPan3120PModule(m *ModuleSpec) bool {
	return m != nil && m.Profile == "pan3120" && strings.Contains(strings.ToUpper(m.Name), "SG01-P")
}

func pan3120GcPin(b *Block, key string) string {
	def := pan3120GcCpsDefault
	if key == "csd" {
		def = pan3120GcCsdDefault
	}
	if b == nil {
		return def
	}
	v := strings.TrimSpace(b.Params[key])
	if v == "" || v == "-" {
		return def
	}
	return v
}

// moduleParamValue returns the raw user-entered value of a module param. Unlike
// NormalizeBlockParams it never substitutes the ParamDef default, so an empty
// chip_model / work_freq on an existing project can still fall back to the
// catalog value at render time (the defaults are intentionally "").
func moduleParamValue(b *Block, key string) string {
	if b == nil {
		return ""
	}
	return strings.TrimSpace(b.Params[key])
}

// moduleEffectiveChip returns the chip to display/generate for one module
// instance: the user-provided chip_model wins when non-empty, otherwise the
// catalog Chip (which may itself be empty for pure modules / power / display).
func moduleEffectiveChip(b *Block, m *ModuleSpec) string {
	if v := moduleParamValue(b, "chip_model"); v != "" {
		return v
	}
	if m != nil {
		return strings.TrimSpace(m.Chip)
	}
	return ""
}

// moduleEffectiveFreq returns the working band/frequency to display/generate for
// one module instance: the user-provided work_freq wins when non-empty,
// otherwise the catalog Frequency.
func moduleEffectiveFreq(b *Block, m *ModuleSpec) string {
	if v := moduleParamValue(b, "work_freq"); v != "" {
		return v
	}
	if m != nil {
		return strings.TrimSpace(m.Frequency)
	}
	return ""
}

// moduleChipForDisplay renders the chip label used in pickers/reports. An empty
// chip is shown as "自定义（可填）" instead of a blank so the 620 gap modules
// without public chip info invite the user to fill one in.
func moduleChipForDisplay(b *Block, m *ModuleSpec) string {
	if v := moduleEffectiveChip(b, m); v != "" {
		return v
	}
	return "自定义（可填）"
}

// moduleFreqForDisplay renders the band/frequency label; empty shows
// "自定义（可填）".
func moduleFreqForDisplay(b *Block, m *ModuleSpec) string {
	if v := moduleEffectiveFreq(b, m); v != "" {
		return v
	}
	return "自定义（可填）"
}

// moduleChipFreqComment builds the generated-code comment body
// "芯片: <chip> | 频段: <freq>" using the effective (user override > catalog)
// values, substituting 未标注 when both are empty.
func moduleChipFreqComment(b *Block, m *ModuleSpec) string {
	chip := moduleEffectiveChip(b, m)
	if chip == "" {
		chip = "未标注"
	}
	freq := moduleEffectiveFreq(b, m)
	if freq == "" {
		freq = "未标注"
	}
	return "芯片: " + chip + " | 频段: " + freq
}

// buildModuleInitPlaceholders returns the module.init chip_model / work_freq
// Placeholder strings for the given selected module. When the catalog already
// carries a value the placeholder shows "默认: <目录值>" so leaving the field
// blank means "use the catalog value"; otherwise the placeholder is the generic
// input hint. These placeholders are purely presentational (the inspector reads
// them from visibleParams); they are never written into a project's Params.
func buildModuleInitPlaceholders(m *ModuleSpec) (chipPH, freqPH string) {
	chipPH = "SX1262 / nRF24L01 / EC800M / 留空按目录"
	freqPH = "433MHz / 868MHz / 2.4GHz / 留空按目录"
	if m == nil {
		return
	}
	if v := strings.TrimSpace(m.Chip); v != "" {
		chipPH = "默认: " + v + "（留空即用目录值）"
	}
	if v := strings.TrimSpace(m.Frequency); v != "" {
		freqPH = "默认: " + v + "（留空即用目录值）"
	}
	return
}

var moduleFreqNumRe = regexp.MustCompile(`(\d+(?:\.\d+)?)`)

// parseModuleFreqMHz extracts a numeric MHz value from a free-form frequency
// string such as "868MHz", "433", "2.4GHz", "2400-2500MHz" or "868/915MHz".
// GHz values are converted to MHz. Returns 0 when no usable number is found.
func parseModuleFreqMHz(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	loc := moduleFreqNumRe.FindStringIndex(s)
	if loc == nil {
		return 0
	}
	numStr := s[loc[0]:loc[1]]
	// Look at the unit token that immediately follows the number to decide
	// whether it is expressed in GHz.
	tail := strings.ToLower(strings.TrimSpace(s[loc[1]:]))
	ghz := strings.HasPrefix(tail, "ghz")
	v := 0.0
	if f, err := strconv.ParseFloat(numStr, 64); err == nil {
		v = f
	}
	if v > 0 && ghz {
		v *= 1000
	}
	// A bare sub-10 value (e.g. "2.4") without a unit is almost certainly GHz.
	if v > 0 && v < 100 && !strings.Contains(tail, "mhz") {
		v *= 1000
	}
	return v
}
