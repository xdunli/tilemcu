package app

import (
	"embed"
	"io/fs"
	"sort"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Remix Icon 4.9.1 (https://remixicon.com) line icons used across the native
// UI. Only the icons the app actually needs are embedded; LICENSE sits beside
// them in assets/icons/remix. Icons are parsed once and drawn natively as SVG
// masks by mygo/ui — no webview, no icon font, no external network at runtime.
//
//go:embed assets/icons/remix/*.svg
var remixIconFS embed.FS

const remixIconDir = "assets/icons/remix"

var (
	remixIndexOnce  sync.Once
	remixIconNames_ map[string]bool // available icon name -> true, built from directory only
	remixIconCache  sync.Map        // icon name -> *ui.SVG, parsed lazily on demand
	remixMenuCache  sync.Map        // icon name -> *mygo.MenuIcon (or nil)
)

func loadRemixIconIndex() {
	remixIconNames_ = map[string]bool{}
	entries, err := fs.ReadDir(remixIconFS, remixIconDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".svg") {
			continue
		}
		remixIconNames_[strings.TrimSuffix(entry.Name(), ".svg")] = true
	}
}

func resolveRemixName(name string) string {
	switch name {
	case "clipboard-line":
		return "file-copy-line"
	case "palette-line":
		return "shape-line"
	case "file-edit-line":
		return "edit-line"
	case "cursor-line":
		return "radio-button-line"
	case "checkbox-multiple-line":
		return "shape-line"
	case "check-circle-fill":
		return "checkbox-circle-line"
	case "git-compare-line":
		return "git-merge-line"
	case "waveform-line":
		return "equalizer-line"
	}
	return name
}

func loadRemixIcon(name string) *ui.SVG {
	if name == "" {
		return nil
	}
	if cached, ok := remixIconCache.Load(name); ok {
		return cached.(*ui.SVG)
	}
	remixIndexOnce.Do(loadRemixIconIndex)
	if !remixIconNames_[name] {
		return nil
	}
	data, err := remixIconFS.ReadFile(remixIconDir + "/" + name + ".svg")
	if err != nil {
		return nil
	}
	svg, err := ui.ParseSVG(data)
	if err != nil {
		return nil
	}
	remixIconCache.Store(name, svg)
	return svg
}

// remixIcon returns the parsed SVG for a Remix Icon name (without .svg). Icons
// are parsed lazily on first use so startup only pays for visible glyphs. Any
// unexpected name falls back to a visible question mark rather than a blank
// hole, so a missing asset can never break layout.
func remixIcon(name string) *ui.SVG {
	name = resolveRemixName(name)
	if s := loadRemixIcon(name); s != nil {
		return s
	}
	if s := loadRemixIcon("question-line"); s != nil {
		return s
	}
	return loadRemixIcon("close-line")
}

func remixIconNames() []string {
	remixIndexOnce.Do(loadRemixIconIndex)
	out := make([]string, 0, len(remixIconNames_))
	for name := range remixIconNames_ {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func hasRemixIcon(name string) bool {
	remixIndexOnce.Do(loadRemixIconIndex)
	return remixIconNames_[resolveRemixName(name)]
}

// remixMenuIcon converts a Remix SVG into the native template menu icon format
// (macOS template / Windows monochrome menu bitmap) so right-click and project
// menus carry the same icon language as the in-window UI.
func remixMenuIcon(name string) ui.MenuIcon {
	name = resolveRemixName(name)
	if cached, ok := remixMenuCache.Load(name); ok {
		if cached == nil {
			return nil
		}
		return cached.(*mygo.MenuIcon)
	}
	icon, err := mygo.NewMenuIconSVG(remixIcon(name), true)
	if err != nil {
		remixMenuCache.Store(name, nil)
		return nil
	}
	remixMenuCache.Store(name, icon)
	return icon
}

// menuItem adds a Remix Icon to a native menu item.
func menuItem(m *ui.Menu, iconName, label string) *ui.MenuItem {
	it := m.Item(T(label))
	if icon := remixMenuIcon(iconName); icon != nil {
		it.Icon(icon)
	}
	return it
}

// iconElem makes a native vector icon element. Its color is inherited from the
// parent element (button text color, heading color, selected state, …).
func iconElem(c *ui.Context, name string, size float32) ui.Element {
	if size <= 0 {
		size = 15
	}
	return ui.Icon(c, remixIcon(name)).FontSize(size).Shrink(0)
}

// iconButton is the standard icon+label toolbar button.
func iconButton(c *ui.Context, iconName, label, tip string) ui.Element {
	tip = T(tip)
	b := buttonT(c, "").Gap(6).Padding(6, 9).Radius(7).FontSize(12).Cursor(ui.CursorPointer)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	b.Children(func() {
		iconElem(c, iconName, 15)
		if label != "" {
			textT(c, label).FontSize(12).SingleLine()
		}
	})
	b = colorsOnly(b)
	return pressState(b, b.Pressed(), 0.04)
}

// primaryIconButton is the accent-colored primary action with an icon.
func primaryIconButton(c *ui.Context, iconName, label, tip string) ui.Element {
	tip = T(tip)
	b := primaryButtonT(c, "").Gap(6).Padding(6, 10).Radius(7).FontSize(12).Cursor(ui.CursorPointer)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	b.Children(func() {
		iconElem(c, iconName, 15)
		if label != "" {
			textT(c, label).FontSize(12).SingleLine()
		}
	})
	b = colorsOnly(b)
	return pressState(b, b.Pressed(), 0.04)
}

// iconButtonCompact is the smaller icon+label button used in sidebars,
// inspector rows and dense toolbars.
func iconButtonCompact(c *ui.Context, iconName, label, tip string) ui.Element {
	tip = T(tip)
	b := buttonT(c, "").Gap(5).Padding(4, 8).Radius(6).FontSize(11.5).Cursor(ui.CursorPointer)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	b.Children(func() {
		iconElem(c, iconName, 13.5)
		if label != "" {
			textT(c, label).FontSize(11.5).SingleLine()
		}
	})
	b = colorsOnly(b)
	return pressState(b, b.Pressed(), 0.035)
}

// iconButtonSmall is the smallest icon+label button for compact rows and
// dialogs.
func iconButtonSmall(c *ui.Context, iconName, label, tip string) ui.Element {
	tip = T(tip)
	b := buttonT(c, "").Gap(4).Padding(3, 7).Radius(5).FontSize(10.5).Cursor(ui.CursorPointer)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	b.Children(func() {
		iconElem(c, iconName, 12.5)
		if label != "" {
			textT(c, label).FontSize(10.5).SingleLine()
		}
	})
	b = colorsOnly(b)
	return pressState(b, b.Pressed(), 0.035)
}

// iconOnlyButton is a pure icon toolbar button; the tooltip carries the label.
func iconOnlyButton(c *ui.Context, iconName, tip string) ui.Element {
	tip = T(tip)
	b := buttonT(c, "").Padding(5, 7).Radius(7).Cursor(ui.CursorPointer)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	b.Children(func() { iconElem(c, iconName, 16) })
	b = colorsOnly(b)
	return pressState(b, b.Pressed(), 0.04)
}

// iconHeadingRow is a section heading with a leading Remix Icon.
func iconHeadingRow(c *ui.Context, p palette, iconName, title string) ui.Element {
	row := ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Shrink(0)
	row.Children(func() {
		ui.Icon(c, remixIcon(iconName)).FontSize(15).Shrink(0).TextColor(p.Accent)
		textT(c, title).FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
	})
	return row
}

// iconBadge renders a compact status pill with a Remix Icon.
func iconBadge(c *ui.Context, iconName, text string, fg, bg ui.Color) ui.Element {
	e := ui.Row(c).AlignItems(ui.Center).Gap(3).Padding(1, 5).Radius(5).Background(bg).Shrink(0)
	e.Children(func() {
		ui.Icon(c, remixIcon(iconName)).FontSize(10.5).TextColor(fg).Shrink(0)
		textT(c, text).FontSize(9.5).TextColor(fg).SingleLine()
	})
	return e
}

// ---- Icon selection for domain objects ----

func moduleIconName(cat string) string {
	switch cat {
	case "lora", "lora_uart":
		return "radar-line"
	case "lorawan":
		return "broadcast-line"
	case "g24":
		return "broadcast-line"
	case "rf433":
		return "radio-line"
	case "uwb":
		return "crosshair-2-line"
	case "wifi":
		return "wifi-line"
	case "nbiot", "cat1":
		return "signal-tower-line"
	case "gsm":
		return "smartphone-line"
	case "ble":
		return "bluetooth-line"
	case "gnss":
		return "map-pin-line"
	}
	return "wifi-line"
}

func componentGroupIconName(group string) string {
	switch group {
	case "通信模组":
		return "router-line"
	case "传感器":
		return "sensor-line"
	case "执行器与显示":
		return "lightbulb-line"
	case "存储与接口":
		return "database-2-line"
	case BoardComponentGroup:
		return "cpu-line"
	}
	return "cpu-line"
}

func componentIconName(cs ComponentSpec) string {
	switch cs.ID {
	case "esp8266", "esp32_at":
		return "wifi-line"
	case "nbiot", "cat1":
		return "signal-tower-line"
	case "gsm_gprs":
		return "smartphone-line"
	case "ble_at":
		return "bluetooth-line"
	case "lora_uart":
		return "radar-line"
	case "gnss":
		return "map-pin-line"
	case "w5500":
		return "router-line"
	case "nrf24":
		return "broadcast-line"
	case "rfid":
		return "qr-scan-line"
	case "fingerprint":
		return "fingerprint-line"
	case "dht", "th_i2c", "ds18b20", "thermocouple", "ir_temp", "ntc", "temp_digital", "temp_industrial":
		return "thermometer-line"
	case "env_pressure", "co2_i2c", "co2_uart", "env_multi", "weather":
		return "cloud-line"
	case "mq_gas", "env_adc", "flame", "gas_electrochem":
		return "fire-line"
	case "dust_uart", "dust_adc":
		return "windy-line"
	case "light_i2c", "light_adc", "photo_lm393", "color":
		return "sun-line"
	case "pir", "hall", "touch", "input_hid", "ir", "ir_obstacle", "ir_slot", "vibration", "tilt", "photoelectric", "proximity":
		return "radio-button-line"
	case "ultrasonic", "tof", "radar":
		return "radar-line"
	case "camera":
		return "qr-scan-line"
	case "encoder":
		return "drag-move-2-line"
	case "imu":
		return "compass-3-line"
	case "soil", "ph", "tds", "turbidity", "liquid_level", "water_flow", "rain", "orp", "dissolved_oxygen", "pressure_industrial":
		return "water-flash-line"
	case "sound":
		return "volume-up-line"
	case "power_i2c", "power_adc":
		return "battery-charge-line"
	case "weight":
		return "scales-3-line"
	case "biomed":
		return "heart-pulse-line"
	case "relay":
		return "toggle-line"
	case "servo", "stepper", "motor", "pwm_led":
		return "settings-5-line"
	case "buzzer":
		return "volume-up-line"
	case "led":
		return "lightbulb-line"
	case "oled", "lcd_char", "tft", "sevenseg":
		return "tv-line"
	case "eeprom", "spi_flash":
		return "database-2-line"
	case "sdcard":
		return "sd-card-line"
	case "rtc":
		return "time-line"
	case "io_expand":
		return "shape-line"
	case "dac_adc":
		return "equalizer-line"
	case "board_dht":
		return "thermometer-line"
	case "board_opamp":
		return "heart-pulse-line"
	case "board_logic":
		return "git-branch-line"
	case "board_adc_dac":
		return "equalizer-line"
	case "board_mosfet":
		return "toggle-line"
	case "board_power":
		return "battery-charge-line"
	case "board_interface_spi", "board_interface_uart":
		return "router-line"
	case "board_display_driver":
		return "tv-line"
	case "board_env_sensor":
		return "cloud-line"
	}
	return componentGroupIconName(cs.Group)
}

func categoryIconName(cat string) string {
	if strings.HasPrefix(cat, "module:") {
		return moduleIconName(strings.TrimPrefix(cat, "module:"))
	}
	if strings.HasPrefix(cat, "component:") {
		return componentGroupIconName(strings.TrimPrefix(cat, "component:"))
	}
	switch cat {
	case CatBasic, "控制流程":
		return "flow-chart"
	case CatPeripheral, "GPIO / 外设", "通信总线":
		return "cpu-line"
	case CatSignal:
		return "heart-pulse-line"
	case CatTool:
		return "tools-line"
	case CatConfig:
		return "settings-3-line"
	case CatNative, "自定义代码":
		return "braces-line"
	case "无线模块":
		return "radar-line"
	}
	return "code-line"
}

func blockIconName(def *BlockDef) string {
	if def == nil {
		return "code-line"
	}
	if def.ModelKind == "module" {
		return moduleIconName(def.FamilyID)
	}
	if def.ModelKind == "component" {
		if cs := ComponentByID(def.FamilyID); cs != nil {
			return componentIconName(*cs)
		}
		return "sensor-line"
	}
	t := blockBaseType(def.Type)
	switch t {
	case "flow.loop", "flow.for":
		return "loop-left-line"
	case "flow.if", "flow.switch":
		return "git-branch-line"
	case "flow.break", "flow.continue":
		return "arrow-right-s-line"
	case "flow.return":
		return "arrow-go-back-line"
	case "flow.delay":
		return "time-line"
	case "flow.set", "flow.add":
		return "edit-line"
	case "call.routine":
		return "function-line"
	case "gpio.init", "gpio.write", "gpio.read", "gpio.toggle", "key.init", "key.scan", "key.read", "key.combo":
		return "radio-button-line"
	case "keypad.init", "keypad.scan", "keypad.read":
		return "layout-grid-line"
	case "uart.init", "uart.send", "uart.recv", "uart.rx_isr", "vision.range_parse", "tds.dual_poll", "tjc.text", "tjc.num", "tjc.pic", "tjc.command":
		return "arrow-left-right-line"
	case "i2c.init", "i2c.read", "i2c.write":
		return "git-commit-line"
	case "spi.init", "spi.transfer":
		return "git-branch-line"
	case "adc.read":
		return "equalizer-line"
	case "pwm.output":
		return "speed-line"
	case "pwm.update", "pwm.stop":
		return "speed-line"
	case "wave.start", "wave.update", "wave.stop":
		return "heart-pulse-line"
	case "fourier.coeff":
		return "function-line"
	case "scope.capture", "scope.measure", "scope.metric", "scope.fft", "scope.plot_oled", "scope.uart_dump":
		return "equalizer-line"
	case "power.init", "power.measure", "power.metric", "power.reset":
		return "dashboard-line"
	case "dma.init":
		return "send-plane-2-line"
	case "exti.attach", "module.on_irq", "component.on_irq":
		return "lightbulb-flash-line"
	case "cfg.clock":
		return "time-line"
	case "cfg.include":
		return "file-code-line"
	case "cfg.nvic":
		return "shield-check-line"
	case "cfg.pinmux":
		return "git-commit-line"
	case "macro.define":
		return "file-text-line"
	case "math.op":
		return "calculator-line"
	case "bit.op":
		return "braces-line"
	case "string.op":
		return "file-text-line"
	case "code.raw", "code.custom":
		return "code-line"
	case "code.function", "code.global":
		return "file-code-line"
	case "module.init", "module.send", "module.recv", "module.command", "module.on_receive",
		"rf24.link_init", "rf24.link_send", "rf24.link_poll", "rf24.link_read":
		return "radar-line"
	case "module.sleep", "module.deep_sleep", "component.sleep", "component.deep_sleep":
		return "moon-line"
	case "module.wake", "component.wake":
		return "sun-line"
	case "power.lowpower":
		return "battery-charge-line"
	case "lora.config", "lora.start_receive", "lora.sleep", "lora.read_signal", "lora.cad":
		return "radar-line"
	case "lorawan.config", "lorawan.join", "lorawan.send", "lorawan.recv":
		return "broadcast-line"
	case "at.command", "at.wifi_join", "at.tcp_connect", "at.tcp_send", "at.mqtt_publish", "at.on_urc",
		"at.http_request", "at.http_poll":
		return "terminal-box-line"
	case "uwb.range":
		return "crosshair-2-line"
	case "component.init", "component.read", "component.write":
		return "sensor-line"
	}
	return categoryIconName(def.Category)
}

// blockIconForBlock refines generic block icons with the selected wireless
// module or component so LoRa, 2.4G, Wi-Fi, display, motor, etc. each carry a
// recognizable glyph on the canvas.
func blockIconForBlock(b *Block) string {
	if b == nil {
		return "code-line"
	}
	if def := BlockDefByType(b.Type); def != nil && def.ModelKind != "" {
		return blockIconName(def)
	}
	switch {
	case b.Type == "module.init" || strings.HasPrefix(b.Type, "module.") ||
		strings.HasPrefix(b.Type, "lora.") || strings.HasPrefix(b.Type, "lorawan."):
		if m := ModuleByName(b.Params["module"]); m != nil {
			return moduleIconName(m.Category)
		}
	case strings.HasPrefix(b.Type, "component."):
		if cs := ComponentByID(b.Params["component"]); cs != nil {
			return componentIconName(*cs)
		}
	}
	return blockIconName(BlockDefByType(b.Type))
}

// paletteIconName resolves the icon for a palette row from the block type plus
// any preset module / component.
func paletteIconName(kind, presetModule, category string) string {
	switch kind {
	case "module.init":
		if m := ModuleByName(presetModule); m != nil {
			return moduleIconName(m.Category)
		}
	case "component.init":
		if cs := ComponentByID(presetModule); cs != nil {
			return componentIconName(*cs)
		}
	}
	if def := BlockDefByType(kind); def != nil {
		return blockIconName(def)
	}
	return categoryIconName(category)
}
