package app

import (
	"fmt"
	"hash/fnv"
	"math"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// blockWheelSize is the number of hues used to colour component families and
// peripheral block groups. 48 slots are far enough apart (7.5 degrees) to stay
// visually distinct while still keeping a consistent, deterministic mapping
// between a family's palette card and every block dragged from it.
const blockWheelSize = 48

func hslHex(hue, sat, light float64) ui.Color {
	hue = math.Mod(math.Mod(hue, 360)+360, 360)
	if sat < 0 {
		sat = 0
	}
	if sat > 1 {
		sat = 1
	}
	if light < 0 {
		light = 0
	}
	if light > 1 {
		light = 1
	}
	c := (1 - math.Abs(2*light-1)) * sat
	hp := hue / 60
	x := c * (1 - math.Abs(math.Mod(hp, 2)-1))
	var r, g, b float64
	switch {
	case hp < 1:
		r, g, b = c, x, 0
	case hp < 2:
		r, g, b = x, c, 0
	case hp < 3:
		r, g, b = 0, c, x
	case hp < 4:
		r, g, b = 0, x, c
	case hp < 5:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	m := light - c/2
	return ui.Hex(fmt.Sprintf("#%02x%02x%02x",
		int(math.Round((r+m)*255)),
		int(math.Round((g+m)*255)),
		int(math.Round((b+m)*255))))
}

func blockWheelColor(index int, p palette) ui.Color {
	index = ((index % blockWheelSize) + blockWheelSize) % blockWheelSize
	hue := float64(index) * (360.0 / float64(blockWheelSize))
	if p.Dark {
		return hslHex(hue, 0.72, 0.66)
	}
	return hslHex(hue, 0.72, 0.40)
}

func legacyColor(darkHex, lightHex string, p palette) ui.Color {
	if p.Dark {
		return ui.Hex(darkHex)
	}
	return ui.Hex(lightHex)
}

func stableColorIndex(key string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(key)))
	return int(h.Sum32() % blockWheelSize)
}

// componentFamilyIndex returns the family's position in the component catalog
// so neighbouring families in the palette get neighbouring (but distinct)
// hues. Unknown IDs fall back to a stable hash.
func componentFamilyIndex(id string) int {
	needle := strings.ToLower(strings.TrimSpace(id))
	for i, c := range ListComponents() {
		if strings.ToLower(c.ID) == needle {
			return i
		}
	}
	return stableColorIndex(needle)
}

// componentFamilyColor gives every component family (OLED, DHT11, BH1750,
// servo, relay ...) its own colour. OLED keeps the orange used by its palette
// cards so its dedicated blocks and the library entry share one colour.
func componentFamilyColor(id string, p palette) ui.Color {
	key := strings.ToLower(strings.TrimSpace(id))
	if key == "oled" || strings.HasPrefix(key, "oled_") {
		return legacyColor("#f5a524", "#b45309", p)
	}
	return blockWheelColor(componentFamilyIndex(key), p)
}

// moduleFamilyColor colours wireless module families. LoRa stays purple,
// G24/2.4G blue, RF433 orange and UWB green as before.
func moduleFamilyColor(category string, p palette) ui.Color {
	cat := strings.ToLower(strings.TrimSpace(category))
	cat = strings.TrimPrefix(cat, "module:")
	switch cat {
	case "lora", "lora_uart", "lorawan", "lora_2g4":
		return legacyColor("#c084fc", "#7c3aed", p)
	case "g24", "nrf24", "2.4g":
		return legacyColor("#5aa2ff", "#2563eb", p)
	case "rf433", "433":
		return legacyColor("#f5a524", "#b45309", p)
	case "uwb":
		return legacyColor("#4ade80", "#15803d", p)
	case "wifi", "esp8266", "esp32":
		return blockWheelColor(27, p)
	case "ble", "bluetooth":
		return blockWheelColor(23, p)
	case "gnss", "gps":
		return blockWheelColor(19, p)
	case "nbiot", "4g", "5g", "cellular":
		return blockWheelColor(33, p)
	case "zigbee":
		return blockWheelColor(3, p)
	case "":
		return p.Accent
	}
	return blockWheelColor(stableColorIndex("module:"+cat), p)
}

// blockPrefixColorIndex maps functional block prefixes to fixed hues. This
// gives unrelated peripherals (GPIO, PWM, ADC, UART, I2C, SPI, relays,
// steppers, PID ...) clearly different block colours instead of one generic
// blue peripheral colour.
func blockPrefixColorIndex(prefix string) (int, bool) {
	switch prefix {
	case "flow":
		return 36, true // violet
	case "math":
		return 7, true // gold
	case "var":
		return 23, true // teal
	case "bit":
		return 19, true // green
	case "string":
		return 44, true // rose
	case "call":
		return 33, true // indigo
	case "json":
		return 27, true // sky
	case "macro":
		return 40, true // magenta
	case "time":
		return 5, true // amber
	case "gpio":
		return 19, true // green
	case "pwm":
		return 3, true // orange
	case "bldc":
		return 13, true // lime / motor green
	case "adc":
		return 7, true // gold
	case "uart":
		return 27, true // sky
	case "i2c":
		return 23, true // teal
	case "spi":
		return 25, true // cyan
	case "dma":
		return 33, true // indigo
	case "exti":
		return 0, true // red
	case "relay":
		return 44, true // rose
	case "stepper":
		return 3, true // orange
	case "key", "keypad":
		return 40, true // magenta
	case "power":
		return 5, true // amber
	case "lvgl", "tjc":
		return 44, true // rose
	case "scope", "wave":
		return 5, true // amber
	case "fourier":
		return 29, true // blue
	case "fuzzy_pid":
		return 23, true // teal
	case "tds":
		return 27, true // sky
	case "car":
		return 3, true // orange
	case "locker":
		return 29, true // blue
	case "vision":
		return 40, true // magenta
	case "rf24":
		return 27, true // sky
	case "wifi", "http":
		return 27, true // sky
	case "at":
		return 25, true // cyan
	}
	return 0, false
}

type blockColorCacheKey struct {
	typ  string
	dark bool
}

var (
	blockColorCacheMu sync.RWMutex
	blockColorCache   = map[blockColorCacheKey]ui.Color{}
)

// blockColorForBlock is the single source of truth for a block's visual
// colour. It is shared by the canvas, minimap, inspector and palette cards so
// dragging a palette entry never changes its colour.
func blockColorForBlock(b *Block, def *BlockDef, p palette) ui.Color {
	if def == nil {
		return p.Accent
	}
	// Fast path: most block types have a static color determined solely by
	// def.Type and theme polarity (dark/light).
	staticKey := !strings.HasPrefix(def.Type, "component.") &&
		!strings.HasPrefix(def.Type, "module.") &&
		!strings.HasPrefix(def.Type, "model.") &&
		!strings.HasPrefix(def.Type, "part.")
	if staticKey {
		ck := blockColorCacheKey{typ: def.Type, dark: p.Dark}
		blockColorCacheMu.RLock()
		col, ok := blockColorCache[ck]
		blockColorCacheMu.RUnlock()
		if ok {
			return col
		}
		col = computeBlockColorForBlock(b, def, p)
		blockColorCacheMu.Lock()
		blockColorCache[ck] = col
		blockColorCacheMu.Unlock()
		return col
	}
	return computeBlockColorForBlock(b, def, p)
}

func computeBlockColorForBlock(b *Block, def *BlockDef, p palette) ui.Color {
	if def.ModelKind == "component" && def.FamilyID != "" {
		return componentFamilyColor(def.FamilyID, p)
	}
	if def.ModelKind == "module" && def.FamilyID != "" {
		return moduleFamilyColor(def.FamilyID, p)
	}
	typ := strings.ToLower(strings.TrimSpace(def.Type))
	prefix := typ
	if i := strings.IndexByte(typ, '.'); i >= 0 {
		prefix = typ[:i]
	}
	switch prefix {
	case "oled":
		return componentFamilyColor("oled", p)
	case "part":
		if def.FamilyID != "" {
			return componentFamilyColor(def.FamilyID, p)
		}
		if b != nil {
			if cid := ComponentIDFromChoice(b.Params["component"]); cid != "" {
				return componentFamilyColor(cid, p)
			}
		}
	case "component":
		if b != nil {
			if cid := ComponentIDFromChoice(b.Params["component"]); cid != "" {
				return componentFamilyColor(cid, p)
			}
		}
		return blockWheelColor(29, p)
	case "model", "module":
		if def.FamilyID != "" {
			return moduleFamilyColor(def.FamilyID, p)
		}
		if b != nil {
			if name := strings.TrimSpace(b.Params["module"]); name != "" {
				if m := ModuleByName(name); m != nil {
					return moduleFamilyColor(m.Category, p)
				}
			}
		}
		if def.Category == "无线模块" {
			return moduleFamilyColor("lora", p)
		}
		return blockWheelColor(29, p)
	case "lora", "lorawan":
		return moduleFamilyColor("lora", p)
	}
	if idx, ok := blockPrefixColorIndex(prefix); ok {
		return blockWheelColor(idx, p)
	}
	return categoryColor(def.Category, p)
}

// paletteAccent resolves the accent colour for a palette entry. Block entries
// reuse blockColorForBlock; generic component/module entries resolve through
// their preset family so their card matches the block they create.
func paletteAccent(kind, presetModule, category string, p palette) ui.Color {
	if def := BlockDefByType(kind); def != nil {
		if def.ModelKind == "component" && def.FamilyID != "" {
			return componentFamilyColor(def.FamilyID, p)
		}
		if def.ModelKind == "module" && def.FamilyID != "" {
			return moduleFamilyColor(def.FamilyID, p)
		}
		if strings.HasPrefix(def.Type, "component.") {
			if presetModule != "" {
				if cid := ComponentIDFromChoice(presetModule); cid != "" {
					return componentFamilyColor(cid, p)
				}
			}
			return blockWheelColor(29, p)
		}
		if (def.OpType == "module.init" || def.Type == "module.init") && presetModule != "" {
			if m := ModuleByName(presetModule); m != nil {
				return moduleFamilyColor(m.Category, p)
			}
		}
		return blockColorForBlock(nil, def, p)
	}
	return categoryColor(category, p)
}

// resolveColorKey implements the extended category key syntax used by the
// palette and shared colour helpers:
//
//	family:<component-id>  -> per-family component colour
//	module:<module-cat>    -> per-module-family colour
//	block:<block-type>     -> colour of that block definition
//
// Legacy category strings are still accepted.
func resolveColorKey(cat string, p palette) ui.Color {
	key := strings.TrimSpace(cat)
	if strings.HasPrefix(key, "family:") {
		return componentFamilyColor(strings.TrimPrefix(key, "family:"), p)
	}
	if strings.HasPrefix(key, "block:") {
		if def := BlockDefByType(strings.TrimPrefix(key, "block:")); def != nil {
			return blockColorForBlock(nil, def, p)
		}
		return p.Accent
	}
	if strings.HasPrefix(key, "module:") {
		return moduleFamilyColor(strings.TrimPrefix(key, "module:"), p)
	}
	if strings.HasPrefix(key, "component:") {
		group := strings.TrimPrefix(key, "component:")
		if i := strings.IndexByte(group, ':'); i >= 0 {
			return componentFamilyColor(group[i+1:], p)
		}
		switch group {
		case "通信模组":
			return legacyColor("#c084fc", "#7c3aed", p)
		case "传感器":
			return legacyColor("#3ddc97", "#127f4e", p)
		case "执行器与显示":
			return legacyColor("#f5a524", "#b45309", p)
		case "存储与接口":
			return legacyColor("#22d3ee", "#0e7490", p)
		}
		return p.Accent
	}
	switch strings.ToLower(key) {
	case "lora", "lora_uart", "lorawan":
		return moduleFamilyColor("lora", p)
	case "g24", "rf433", "uwb", "wifi", "ble", "gnss", "nbiot", "4g":
		return moduleFamilyColor(key, p)
	case strings.ToLower(CatBasic), "控制流程":
		return legacyColor("#a78bfa", "#7c3aed", p)
	case strings.ToLower(CatPeripheral), "gpio / 外设", "通信总线":
		return legacyColor("#5aa2ff", "#2563eb", p)
	case strings.ToLower(CatSignal):
		return legacyColor("#f59e0b", "#b45309", p)
	case strings.ToLower(CatMotor):
		return blockWheelColor(13, p)
	case strings.ToLower(CatTool):
		return legacyColor("#22d3ee", "#0e7490", p)
	case strings.ToLower(CatConfig):
		return legacyColor("#f472b6", "#be185d", p)
	case strings.ToLower(CatNative), "自定义代码":
		return legacyColor("#fb923c", "#c2410c", p)
	case "无线模块":
		return moduleFamilyColor("lora", p)
	}
	return p.Accent
}

// blockColorForPaletteEntry exposes the same colour lookup for callers that
// only have a palette kind/module/category triple.
func blockColorForPaletteEntry(kind, presetModule, category string, p palette) ui.Color {
	return paletteAccent(kind, presetModule, category, p)
}
