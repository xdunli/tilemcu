package main

import "strings"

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
