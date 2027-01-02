package app

import (
	"sort"
	"strings"
)

var chipDB []*ChipSpec

func init() {
	chipDB = buildChips()
	// Only the curated chips are indexed during package init. The full 10k+
	// TSV catalogue is loaded lazily by ensureChipCatalogReady when the chip
	// picker, CLI or AI lookup actually needs it, so opening the desktop app
	// does not parse/gunzip all catalogues before the first frame.
	initCuratedChipIndex()
	buildChipBriefs()
	buildChipPickerGroups()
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
	// Fast path for pure ASCII part numbers, which is nearly every call while
	// building the 11k-entry alias map. Return the original string unchanged
	// when it is already uppercase alphanumeric to avoid allocating ~10k
	// duplicate keys on first catalogue load.
	allASCII := true
	keep := 0
	clean := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 {
			allASCII = false
			break
		}
		switch {
		case c >= 'A' && c <= 'Z':
			keep++
		case c >= '0' && c <= '9':
			keep++
		case c >= 'a' && c <= 'z':
			keep++
			clean = false
		default:
			clean = false
		}
	}
	if !allASCII {
		var b strings.Builder
		for _, r := range strings.ToUpper(s) {
			if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	if keep == 0 {
		return ""
	}
	if clean && keep == len(s) {
		return s
	}
	out := make([]byte, keep)
	j := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			out[j] = c
			j++
		}
	}
	return string(out)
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
		// Only check the in-memory catalogue here. lookupChip falls back to
		// scanning installed DFP/vendor SDK manifests on disk when a name is
		// unknown, which used to make opening the chip picker read and JSON-
		// decode every SDK pack just to build prompt aliases.
		if chipKnownWithoutSDK(name) {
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
	ensureChipCatalogReady()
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
