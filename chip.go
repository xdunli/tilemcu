package main

import (
	"sort"
	"strings"
)

const DefaultChipName = "STM32F103C8T6"

// ChipSpec describes an MCU supported by the native editor and code generator.
type ChipSpec struct {
	Name       string
	Vendor     string
	Core       string
	Family     string
	Package    string
	FlashKB    int
	RAMKB      int
	Pins       []string
	UART       []string
	I2C        []string
	SPI        []string
	Timers     []string
	ADC        []string
	Note       string
	Popular    bool
	HasPWM     bool
	HasEXTI    bool
	HasRadio   bool
	DefaultBus map[string]string
}

var chipDB []*ChipSpec

func init() {
	chipDB = buildChips()
	initChipCatalog()
	chipPromptAliases = buildChipPromptAliases()
}

func ListChips() []*ChipSpec {
	return chipDB
}

func ChipByName(name string) *ChipSpec {
	return lookupChip(name)
}

type chipPromptAlias struct {
	key  string
	name string
}

var chipPromptAliases []chipPromptAlias
var chipPromptAliasMap = map[string]string{}

func normalizeChipToken(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func chipPromptTokens(s string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
		}
	}
	for _, r := range strings.ToUpper(s) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return out
}

func buildChipPromptAliases() []chipPromptAlias {
	byKey := map[string]string{}
	add := func(key, name string) {
		key = normalizeChipToken(key)
		if key == "" || name == "" {
			return
		}
		if _, exists := byKey[key]; !exists {
			byKey[key] = name
		}
	}
	// Exact chip names first so family aliases never shadow a real part number.
	// chipBriefs starts with the curated chips, then the full 10k+ catalogue.
	for _, b := range chipBriefs {
		add(b.Name, b.Name)
	}
	// CubeMX catalogue keys end in a wildcard X; also accept the common
	// orderable suffix ending in 6 (STM32F411CEU6 → STM32F411CEUX).
	for i := range catalogEntries {
		e := &catalogEntries[i]
		if len(e.Name) > 1 && strings.HasSuffix(e.Name, "X") && strings.HasPrefix(strings.ToUpper(e.Name), "STM32") {
			add(e.Name[:len(e.Name)-1]+"6", e.Name)
		}
	}
	for _, c := range chipDB {
		add(c.Family, c.Name)
		for _, part := range strings.FieldsFunc(c.Family, func(r rune) bool { return r == '/' || r == ',' }) {
			add(part, c.Name)
		}
	}
	// Common family and module aliases.
	for key, name := range map[string]string{
		"STM32":         DefaultChipName,
		"STM32F103":     DefaultChipName,
		"STM32F103C8":   DefaultChipName,
		"BLUEPILL":      DefaultChipName,
		"STM32F407VET6": "STM32F407VET6",
		"STM32F407VGT6": "STM32F407VGT6",
		"STM32F407":     "STM32F407VGT6",
		"STM32F030":     "STM32F030F4P6",
		"STM32G030":     "STM32G030F6P6",
		"STM32L412":     "STM32L412C8TX",
		"STM32H723":     "STM32H723VET6",
		"ESP8266":       "ESP8266EX",
		"ESP8266EX":     "ESP8266EX",
		"ESP8266MOD":    "ESP8266EX",
		"ESP12":         "ESP8266EX",
		"ESP12E":        "ESP8266EX",
		"ESP12F":        "ESP8266EX",
		"NODEMCU":       "ESP8266EX",
		"ESP32WROOM":    "ESP32",
		"ESP32WROOM32":  "ESP32",
		"ESP32DEVKIT":   "ESP32",
		"ESP32C3":       "ESP32-C3",
		"ESP32S3":       "ESP32-S3",
		"ESP32C6":       "ESP32-C6",
		"ESP32C2":       "ESP32-C2",
		"ESP32S2":       "ESP32-S2",
		"GD32":          "GD32F103C8T6",
		"GD32F103":      "GD32F103C8T6",
		"GD32F303":      "GD32F303CCT6",
		"GD32F407":      "GD32F407VET6",
		"8051":          "STC89C52RC",
		"MCS51":         "STC89C52RC",
		"STC89C51":      "STC89C52RC",
		"STC89C52":      "STC89C52RC",
		"STC89C52RC":    "STC89C52RC",
		"STC89C516":     "STC89C516RD+",
		"STC89C516RD":   "STC89C516RD+",
		"STC12":         "STC12C5A60S2",
		"STC15":         "STC15W4K32S4",
		"STC8H":         "STC8H8K64U",
		"AT89C51":       "STC89C52RC",
		"AT89C52":       "AT89C52",
		"STC32":         "STC32G12K128",
		"STC8":          "STC8051U",
		"STC8051":       "STC8051U",
		"PY32F030":      "PY32F030K18T",
		"ASR":           "ASR6601",
		"ASR6601":       "ASR6601",
		"TL3238":        "TL3238E1",
	} {
		if lookupChip(name) != nil {
			add(key, name)
		}
	}
	chipPromptAliasMap = byKey
	out := make([]chipPromptAlias, 0, len(byKey))
	for key, name := range byKey {
		out = append(out, chipPromptAlias{key: key, name: name})
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].key) != len(out[j].key) {
			return len(out[i].key) > len(out[j].key)
		}
		return out[i].key < out[j].key
	})
	return out
}

// DetectChipFromPrompt returns the MCU explicitly named in a natural-language
// prompt (e.g. "做一个 ESP8266 的工程"), or nil if the prompt names no chip.
func DetectChipFromPrompt(prompt string) *ChipSpec {
	// Natural Chinese references to the 8051 family map to a concrete classic
	// part instead of silently falling back to the current STM32 project.
	compactPrompt := strings.ToUpper(prompt)
	if strings.Contains(compactPrompt, "51单片机") || strings.Contains(compactPrompt, "MCS-51") || strings.Contains(compactPrompt, "MCS51") || strings.Contains(compactPrompt, "8051") {
		if c := lookupChip("STC89C52RC"); c != nil {
			return c
		}
	}
	tokens := chipPromptTokens(prompt)
	if len(tokens) == 0 {
		return nil
	}
	bestKey := ""
	bestName := ""
	consider := func(cand string) {
		if cand == "" || len(cand) <= len(bestKey) {
			return
		}
		if name, ok := chipPromptAliasMap[cand]; ok {
			bestKey, bestName = cand, name
		}
	}
	for _, tok := range tokens {
		consider(tok)
	}
	for i := 0; i+1 < len(tokens); i++ {
		consider(tokens[i] + tokens[i+1])
	}
	for i := 0; i+2 < len(tokens); i++ {
		consider(tokens[i] + tokens[i+1] + tokens[i+2])
	}
	if bestName == "" {
		compact := strings.Join(tokens, "")
		for _, al := range chipPromptAliases {
			if len(al.key) >= 5 && strings.Contains(compact, al.key) {
				bestKey, bestName = al.key, al.name
				break
			}
		}
	}
	if bestName == "" {
		// Family-prefix prompt (e.g. "STM32F411") resolves to the shortest
		// concrete catalogue part with that prefix.
		for _, tok := range tokens {
			if len(tok) < 6 {
				continue
			}
			prefixKey, prefixName := "", ""
			for _, al := range chipPromptAliases {
				if len(al.key) >= len(tok) && strings.HasPrefix(al.key, tok) {
					if prefixName == "" || len(al.key) < len(prefixKey) {
						prefixKey, prefixName = al.key, al.name
					}
				}
			}
			if prefixName != "" {
				bestKey, bestName = prefixKey, prefixName
				break
			}
		}
	}
	if bestName == "" {
		return nil
	}
	return ChipByName(bestName)
}

// ResolveAIChip chooses the chip for an AI layout request: an explicit chip
// mentioned in the prompt wins, otherwise the current project chip is kept.
func ResolveAIChip(prompt, currentChip string) *ChipSpec {
	if c := DetectChipFromPrompt(prompt); c != nil {
		return c
	}
	if c := ChipByName(currentChip); c != nil {
		return c
	}
	return ChipByName(DefaultChipName)
}

func ChipNames() []string {
	return chipCatalogNames()
}

func (c *ChipSpec) PinNames() []string {
	if c == nil {
		return nil
	}
	return c.Pins
}

func (c *ChipSpec) HasPin(pin string) bool {
	if c == nil {
		return false
	}
	for _, p := range c.Pins {
		if strings.EqualFold(p, pin) {
			return true
		}
	}
	return false
}

func (c *ChipSpec) DefaultPinFor(key string) string {
	if c == nil || len(c.Pins) == 0 {
		return ""
	}
	find := func(cands ...string) string {
		for _, cand := range cands {
			if c.HasPin(cand) {
				return cand
			}
		}
		return ""
	}
	switch key {
	case "tx":
		if p := find("PA9", "PA2", "GPIO4", "P1.0"); p != "" {
			return p
		}
	case "rx":
		if p := find("PA10", "PA3", "GPIO5", "P1.1"); p != "" {
			return p
		}
	case "scl":
		if p := find("PB6", "PA5", "GPIO8", "P1.2"); p != "" {
			return p
		}
	case "sda":
		if p := find("PB7", "PA6", "GPIO9", "P1.3"); p != "" {
			return p
		}
	case "sck", "sclk":
		if p := find("PA5", "PA6", "GPIO6", "P1.2"); p != "" {
			return p
		}
	case "mosi":
		if p := find("PA7", "PA8", "GPIO7", "P1.3"); p != "" {
			return p
		}
	case "miso":
		if p := find("PA6", "PA9", "GPIO5", "P1.4"); p != "" {
			return p
		}
	case "cs":
		if p := find("PA4", "PA8", "GPIO7", "P1.5"); p != "" {
			return p
		}
	case "irq":
		if p := find("PB0", "PA0", "GPIO8", "P1.6"); p != "" {
			return p
		}
	case "rst", "rst_n":
		if p := find("PB1", "PA1", "GPIO9", "P1.7"); p != "" {
			return p
		}
	case "led":
		if p := find("PA5", "PB5", "GPIO2", "P1.0"); p != "" {
			return p
		}
	case "pin":
		if p := find("PA0", "PB0", "GPIO1", "P1.0"); p != "" {
			return p
		}
	}
	return c.Pins[0]
}

func (c *ChipSpec) OptionsForParam(key, category string) []string {
	if c == nil {
		return nil
	}
	switch key {
	case "instance":
		switch category {
		case "uart":
			return c.UART
		case "i2c":
			return c.I2C
		case "spi":
			return c.SPI
		case "timer":
			return c.Timers
		case "adc":
			return c.ADC
		}
	case "led":
		return []string{"PA5", "PB0", "PA1", "GPIO2", "GPIO8", "P1.0"}
	case "rst_n":
		return c.Pins
	case "tx", "rx", "scl", "sda", "sck", "mosi", "miso", "cs", "irq", "rst":
		return c.Pins
	}
	return nil
}

func (c *ChipSpec) PinNote(pin string) string {
	common := map[string]string{
		"PA13": "SWDIO 调试接口", "PA14": "SWCLK 调试接口", "PA15": "JTDI（可复用 GPIO）",
		"PB3": "JTDO（可复用 GPIO）", "PB4": "NJTRST（可复用 GPIO）",
		"PA9": "USART1_TX（默认串口发送）", "PA10": "USART1_RX（默认串口接收）",
		"PA5": "SPI1_SCK / 常用板载 LED", "PA6": "SPI1_MISO", "PA7": "SPI1_MOSI",
		"PB6": "I2C1_SCL", "PB7": "I2C1_SDA",
		"PA0": "WKUP / TIM2_CH1 / ADC_IN0", "PA1": "TIM2_CH2 / ADC_IN1",
		"PA2": "USART2_TX", "PA3": "USART2_RX", "PA4": "SPI1_NSS / DAC_OUT1",
		"PC13": "板载 LED（BluePill）/ 侵入检测", "PF0": "OSC_IN 晶振", "PF1": "OSC_OUT 晶振",
		"GPIO0": "BOOT 模式引脚", "GPIO2": "常用板载 LED", "GPIO20": "UART0_RX（部分型号）", "GPIO21": "UART0_TX（部分型号）",
		"GPIO8": "ESP32-C3 常用板载 LED / I2C SDA（部分型号）",
	}
	if n, ok := common[strings.ToUpper(pin)]; ok {
		return n
	}
	if strings.HasPrefix(pin, "P") && strings.Contains(pin, ".") {
		return "8051 通用 I/O（可复用外设）"
	}
	if c.HasRadio && (strings.HasPrefix(pin, "PA") || strings.HasPrefix(pin, "PB")) {
		return "通用 I/O / 片上射频外设复用"
	}
	return "通用 I/O（支持复用外设）"
}

func (c *ChipSpec) KindOfPin(pin string) string {
	if strings.EqualFold(pin, "PF0") || strings.EqualFold(pin, "PF1") || strings.EqualFold(pin, "PA13") || strings.EqualFold(pin, "PA14") {
		return "system"
	}
	if strings.HasPrefix(pin, "GPIO") {
		return "gpio"
	}
	if strings.Contains(pin, ".") {
		return "gpio"
	}
	return "gpio"
}

func chipForTextKey(key string) *ChipSpec {
	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" {
		return nil
	}
	if key == "esp32" {
		// Classic ESP32 must not shadow the more specific C3/C6/S3/S2 keys.
		for _, c := range chipDB {
			if strings.EqualFold(c.Name, "ESP32") {
				return c
			}
		}
		return nil
	}
	for _, c := range chipDB {
		nameLow := strings.ToLower(c.Name)
		if nameLow == key || strings.HasPrefix(nameLow, key) {
			return c
		}
	}
	return chipCatalogPrefix(key)
}

// DetectChipFromText picks the closest supported chip by matching model names.
func DetectChipFromText(text string) *ChipSpec {
	low := strings.ToLower(text)
	// Ordered from most specific to most generic.
	candidates := []string{
		"tl3238cg12t40r", "tl3238ce11t40r", "tl3238ce10t40r", "tl3238be10t52r", "tl3238e1", "tl3238",
		"asr6601cbr", "asr6601cb", "asr6601ser", "asr6601se", "asr6601", "asr6501", "asr6502",
		"stm32h723", "stm32l412", "stm32g030c8", "stm32g030f6", "stm32f030c8", "stm32f030f4",
		"stm32f407", "stm32f103", "py32f030",
		"gd32f303", "gd32f407", "gd32f103c8", "gd32f103rc", "gd32f103",
		"esp32-s3", "esp32s3", "esp32-c6", "esp32c6", "esp32-c3", "esp32c3", "esp32-c2", "esp32c2", "esp32-s2", "esp32s2", "esp8266",
		"esp32-wroom", "esp32dev", "esp32",
		"stc32g12k128", "stc32", "stc8051u", "stc8",
	}
	for _, key := range candidates {
		if !strings.Contains(low, key) {
			continue
		}
		if c := chipForTextKey(key); c != nil {
			return c
		}
	}
	// Any concrete part number from the full catalogue (for example
	// STM32L476RET6 or CH32V307VCT6) is also recognised.
	if c := DetectChipFromPrompt(text); c != nil {
		return c
	}
	return nil
}
