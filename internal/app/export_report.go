//go:build !js || codegen_worker

package app

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// PinAssignment describes one pin used by a block in the visual project.
type PinAssignment struct {
	Pin        string
	Signal     string
	Peripheral string
	Bus        string
	Mode       string
	Routine    string
	BlockID    string
	BlockType  string
	BlockLabel string
	ParamKey   string
	Group      string
	Valid      bool
	PinNote    string
}

// PinConflict lists one physical pin referenced by different signal groups.
type PinConflict struct {
	Pin         string
	Assignments []PinAssignment
}

// ClockSetting describes one cfg.clock block.
type ClockSetting struct {
	Routine   string
	BlockID   string
	Source    string
	SysCLKRaw string
	SysCLKHz  int64
}

// PinClockReport is the structured pin / clock configuration report.
type PinClockReport struct {
	ProjectName string
	ChipName    string
	Vendor      string
	Core        string
	Family      string
	Package     string
	FlashKB     int
	RAMKB       int
	ChipNote    string
	MaxClockMHz int
	// DefaultClockMHz is the real clock used by generated code when the project
	// has no cfg.clock block (e.g. CH32V MounRiver exports boot at 8 MHz HSI).
	DefaultClockMHz int
	TargetLabel     string
	GeneratedAt     time.Time
	Routines        int
	Blocks          int
	TotalChipPins   int
	Pins            []PinAssignment
	Conflicts       []PinConflict
	InvalidPins     []PinAssignment
	Clocks          []ClockSetting
	ClockAlerts     []string
	UnusedPins      []string
}

var pinParamKeys = map[string]bool{
	"pin": true, "scl": true, "sda": true, "sck": true, "mosi": true, "miso": true,
	"cs": true, "tx": true, "rx": true, "irq": true, "rst_n": true, "rst": true,
	"rstn": true, "ce": true, "busy": true, "wake_pin": true, "cps": true, "csd": true,
}

var pinParamLabels = map[string]string{
	"pin": "引脚", "scl": "SCL", "sda": "SDA", "sck": "SCK", "mosi": "MOSI", "miso": "MISO",
	"cs": "CS", "tx": "TX", "rx": "RX", "irq": "IRQ", "rst_n": "RST", "rst": "RST",
	"rstn": "RST", "ce": "CE", "busy": "BUSY", "wake_pin": "WAKE", "cps": "CPS", "csd": "CSD",
}

func pinIsEmpty(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	switch v {
	case "", "-", "—", "无", "none", "n/a", "na", "null", "0":
		return true
	}
	return false
}

func pinLooksLike(v string, chip *ChipSpec) bool {
	v = strings.TrimSpace(v)
	if pinIsEmpty(v) {
		return false
	}
	if chip != nil && chip.HasPin(v) {
		return true
	}
	if strings.HasPrefix(strings.ToUpper(v), "GPIO") || (strings.HasPrefix(strings.ToUpper(v), "P") && strings.Contains(v, ".")) {
		return true
	}
	if len(v) >= 3 && (v[0] == 'P' || v[0] == 'p') && ((v[1] >= 'A' && v[1] <= 'Z') || (v[1] >= 'a' && v[1] <= 'z')) {
		for _, r := range v[2:] {
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	}
	return false
}

func blockDisplayName(b *Block) string {
	if b == nil {
		return ""
	}
	if s := strings.TrimSpace(b.Label); s != "" {
		return s
	}
	if def := BlockDefByType(b.Type); def != nil {
		return def.Name
	}
	return b.Type
}

func blockParam(def *BlockDef, key string) string {
	if def == nil {
		return ""
	}
	for _, pd := range def.Params {
		if pd.Key == key {
			return pd.Label
		}
	}
	return ""
}

func blockInstanceLabel(b *Block) string {
	if b == nil {
		return ""
	}
	for _, k := range []string{"instance", "bus", "spi", "uart", "module", "component", "driver"} {
		if v := strings.TrimSpace(b.Params[k]); v != "" && !pinIsEmpty(v) {
			return v
		}
	}
	return ""
}

func blockBusForSignal(b *Block, signal string) string {
	if b == nil {
		return ""
	}
	up := strings.ToUpper(signal)
	switch b.Type {
	case "module.init":
		mod := ModuleByName(b.Params["module"])
		if mod != nil && strings.EqualFold(mod.Interface, "UART") {
			if up == "TX" || up == "RX" {
				return strings.TrimSpace(b.Params["uart"])
			}
			return ""
		}
		if mod != nil && strings.EqualFold(mod.Interface, "SPI") {
			switch up {
			case "SCK", "MOSI", "MISO":
				return strings.TrimSpace(b.Params["spi"])
			case "CS", "IRQ", "RST", "BUSY", "CE", "CPS", "CSD":
				return strings.TrimSpace(b.Params["spi"])
			}
			return ""
		}
		if up == "TX" || up == "RX" {
			return strings.TrimSpace(b.Params["uart"])
		}
		return strings.TrimSpace(b.Params["spi"])
	case "oled.init":
		return strings.TrimSpace(b.Params["bus"])
	case "i2c.init", "spi.init", "uart.init", "pwm.output", "pwm.update", "pwm.stop", "wave.start", "wave.update", "adc.read", "scope.capture":
		return strings.TrimSpace(b.Params["instance"])
	case "component.init":
		return strings.TrimSpace(b.Params["bus"])
	case "cfg.pinmux":
		return "GPIO"
	}
	for _, k := range []string{"bus", "spi", "uart"} {
		if v := strings.TrimSpace(b.Params[k]); v != "" && !pinIsEmpty(v) {
			return v
		}
	}
	if v := strings.TrimSpace(b.Params["instance"]); v != "" {
		return v
	}
	return ""
}

func pinSignalForBlock(b *Block, key string) string {
	if b == nil {
		return strings.ToUpper(key)
	}
	switch b.Type {
	case "gpio.init", "gpio.write", "gpio.toggle", "gpio.read":
		if key == "pin" {
			return "GPIO"
		}
	case "pwm.output":
		if key == "pin" {
			return "PWM"
		}
	case "pwm.update", "wave.start", "wave.update":
		if key == "pin" {
			return "PWM"
		}
	case "cfg.pinmux":
		if key == "pin" {
			return "AF"
		}
	case "exti.attach":
		if key == "pin" {
			return "EXTI"
		}
	case "component.init":
		if key == "pin" {
			bus := strings.ToUpper(b.Params["bus"])
			switch {
			case strings.HasPrefix(bus, "SPI"):
				return "CS"
			case strings.HasPrefix(bus, "TIM"):
				return "PWM"
			case strings.HasPrefix(bus, "GPIO"):
				return "GPIO"
			default:
				return "DATA"
			}
		}
	case "module.init":
		if key == "rst_n" {
			return "RST"
		}
	}
	if sig, ok := pinParamLabels[key]; ok {
		return sig
	}
	return strings.ToUpper(key)
}

func pinModeForBlock(b *Block, key string) string {
	if b == nil {
		return ""
	}
	switch b.Type {
	case "gpio.init":
		return strings.TrimSpace(b.Params["mode"])
	case "cfg.pinmux":
		return "复用功能 " + strings.TrimSpace(b.Params["af"])
	case "i2c.init":
		spd := strings.TrimSpace(b.Params["speed"])
		if spd != "" {
			return spd + " Hz"
		}
	case "uart.init":
		baud := strings.TrimSpace(b.Params["baud"])
		if baud != "" {
			return baud + " bps"
		}
	case "pwm.output":
		return fmt.Sprintf("%s %s, %s Hz, 占空比 %s%%", b.Params["instance"], b.Params["channel"], b.Params["frequency"], b.Params["duty"])
	case "pwm.update":
		return fmt.Sprintf("%s %s, 动态 %s Hz, 占空比 %s%%", b.Params["instance"], b.Params["channel"], b.Params["frequency"], b.Params["duty"])
	case "wave.start":
		return fmt.Sprintf("%s %s %s %s Hz, 载波 %s Hz, 幅度 %s%%", b.Params["instance"], b.Params["channel"], b.Params["waveform"], b.Params["freq_hz"], b.Params["carrier_hz"], b.Params["amp_pct"])
	case "wave.update":
		return fmt.Sprintf("动态 %s Hz, 幅度 %s%%, 偏置 %s%%", b.Params["freq_hz"], b.Params["amp_pct"], b.Params["bias_pct"])
	case "exti.attach":
		return "边沿: " + b.Params["edge"]
	case "power.lowpower":
		return strings.TrimSpace(b.Params["mode"])
	case "oled.init":
		driver := strings.TrimSpace(b.Params["driver"])
		if driver == "" {
			driver = "SSD1306"
		}
		iface := strings.TrimSpace(b.Params["interface"])
		addr := strings.TrimSpace(b.Params["address"])
		if strings.EqualFold(iface, "SPI") {
			return fmt.Sprintf("%s x %s, %s %s", b.Params["width"], b.Params["height"], driver, iface)
		}
		return fmt.Sprintf("%s x %s, %s %s %s", b.Params["width"], b.Params["height"], driver, iface, addr)
	case "module.init":
		name := strings.TrimSpace(b.Params["module"])
		if name == "" {
			name = "模块"
		}
		if m := ModuleByName(name); m != nil && m.Interface != "" {
			chip := moduleChipForDisplay(b, m)
			freq := moduleFreqForDisplay(b, m)
			return fmt.Sprintf("%s, %s, 芯片 %s, 频段 %s", name, m.Interface, chip, freq)
		}
		return name
	case "component.init":
		id := strings.TrimSpace(b.Params["component"])
		addr := strings.TrimSpace(b.Params["address"])
		if addr != "" && !pinIsEmpty(addr) {
			return fmt.Sprintf("%s, %s", id, addr)
		}
		return id
	}
	if v := strings.TrimSpace(b.Params["mode"]); v != "" {
		return v
	}
	return ""
}

func pinGroupForAssignment(b *Block, signal, bus string) string {
	if b == nil {
		return ""
	}
	up := strings.ToUpper(signal)
	bus = strings.ToUpper(strings.TrimSpace(bus))
	// gpio.init and gpio.read / gpio.write / gpio.toggle on the same pin are
	// one normal GPIO configuration, not a pin-mux conflict.
	if up == "GPIO" && strings.HasPrefix(b.Type, "gpio.") {
		return "GPIO"
	}
	if bus == "" || bus == "GPIO" {
		return ""
	}
	switch up {
	case "SCL", "SDA", "SCK", "MOSI", "MISO", "TX", "RX":
		return bus + ":" + up
	}
	return ""
}

func parameterIsPinKey(b *Block, key string) bool {
	if pinParamKeys[key] {
		return true
	}
	low := strings.ToLower(key)
	return strings.HasSuffix(low, "_pin") || strings.HasSuffix(low, "pin")
}

func collectPinAssignments(p *Project) []PinAssignment {
	if p == nil {
		return nil
	}
	chip := ChipByName(p.Chip)
	var out []PinAssignment
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, raw := range r.Blocks {
			if raw == nil {
				continue
			}
			b := expandModelBlock(raw)
			if b == nil {
				b = raw
			}
			def := BlockDefByType(b.Type)
			keys := make([]string, 0, len(b.Params))
			for k := range b.Params {
				keys = append(keys, k)
			}
			if b.Type == "module.init" && isPan3120PModule(ModuleByName(b.Params["module"])) {
				for _, k := range []string{"cps", "csd"} {
					if _, ok := b.Params[k]; !ok {
						keys = append(keys, k)
					}
				}
			}
			sort.Strings(keys)
			for _, key := range keys {
				if !parameterIsPinKey(b, key) {
					continue
				}
				val := strings.TrimSpace(b.Params[key])
				if b.Type == "module.init" && (key == "cps" || key == "csd") {
					if m := ModuleByName(b.Params["module"]); isPan3120PModule(m) {
						val = pan3120GcPin(b, key)
					} else {
						continue
					}
				}
				if pinIsEmpty(val) {
					continue
				}
				if def != nil {
					isDeclaredPin := false
					for _, pd := range def.Params {
						if pd.Key == key && pd.Kind == "pin" {
							isDeclaredPin = true
							break
						}
					}
					// Some blocks (module.init busy, and dynamic module models)
					// carry pin values as text parameters; accept them only when
					// the value really looks like a pin.
					if !isDeclaredPin && !pinLooksLike(val, chip) {
						continue
					}
				} else if !pinLooksLike(val, chip) {
					continue
				}
				// component.init uses bus=address for I2C sensors; the generic
				// "pin" field is not wired in that case.
				if b.Type == "component.init" && key == "pin" {
					bus := strings.ToUpper(strings.TrimSpace(b.Params["bus"]))
					if strings.HasPrefix(bus, "I2C") || strings.HasPrefix(bus, "ADC") || strings.HasPrefix(bus, "UART") {
						continue
					}
				}
				// module.init stores both SPI and UART pin defaults; keep only
				// the pin group belonging to the module's actual interface.
				if b.Type == "module.init" {
					if mod := ModuleByName(b.Params["module"]); mod != nil {
						iface := strings.ToUpper(strings.TrimSpace(mod.Interface))
						switch key {
						case "sck", "mosi", "miso", "cs", "irq", "rst_n", "busy", "ce", "cps", "csd":
							if iface != "SPI" {
								continue
							}
						case "tx", "rx":
							if iface != "UART" {
								continue
							}
						}
					}
				}
				// oled.init stores both I2C and SPI optional pins; keep only
				// the pins for the selected interface.
				if ib := oledEffectiveInitBlock(b); ib != nil {
					iface := strings.ToUpper(strings.TrimSpace(ib.Params["interface"]))
					if iface == "" {
						iface = "I2C"
					}
					switch key {
					case "scl", "sda":
						if iface != "I2C" {
							continue
						}
					case "sck", "mosi", "miso", "cs":
						if iface != "SPI" {
							continue
						}
					}
				}
				pin := strings.TrimSpace(val)
				signal := pinSignalForBlock(b, key)
				bus := blockBusForSignal(b, signal)
				assign := PinAssignment{
					Pin:        pin,
					Signal:     signal,
					Peripheral: blockInstanceLabel(b),
					Bus:        bus,
					Mode:       pinModeForBlock(b, key),
					Routine:    r.Name,
					BlockID:    b.ID,
					BlockType:  b.Type,
					BlockLabel: blockDisplayName(b),
					ParamKey:   key,
					Group:      pinGroupForAssignment(b, signal, bus),
					Valid:      true,
				}
				if chip != nil && len(chip.Pins) > 0 && !chip.HasPin(pin) {
					assign.Valid = false
				}
				if chip != nil {
					assign.PinNote = chip.PinNote(pin)
				}
				out = append(out, assign)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if pinNorm(out[i].Pin) != pinNorm(out[j].Pin) {
			return pinLess(out[i].Pin, out[j].Pin)
		}
		if out[i].Routine != out[j].Routine {
			return out[i].Routine < out[j].Routine
		}
		if out[i].BlockID != out[j].BlockID {
			return out[i].BlockID < out[j].BlockID
		}
		return out[i].Signal < out[j].Signal
	})
	return out
}

func collectClockSettings(p *Project) ([]ClockSetting, []string) {
	var out []ClockSetting
	var alerts []string
	if p == nil {
		return out, alerts
	}
	chip := ChipByName(p.Chip)
	maxMHz := 0
	if chip != nil {
		maxMHz = parseClockMHz(chip.Note)
	}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Type != "cfg.clock" {
				continue
			}
			raw := strings.TrimSpace(b.Params["sysclk"])
			hz := int64(0)
			if n, err := strconv.ParseInt(raw, 0, 64); err == nil {
				hz = n
			}
			src := strings.TrimSpace(b.Params["source"])
			if src == "" {
				src = "未指定"
			}
			out = append(out, ClockSetting{
				Routine:   r.Name,
				BlockID:   b.ID,
				Source:    src,
				SysCLKRaw: raw,
				SysCLKHz:  hz,
			})
			if hz > 0 && maxMHz > 0 && hz > int64(maxMHz)*1000000 {
				alerts = append(alerts, fmt.Sprintf("%s / %s 配置系统主频 %s，超过芯片标称最高 %d MHz", r.Name, blockDisplayName(b), formatHz(hz), maxMHz))
			}
		}
	}
	return out, alerts
}

func formatHz(hz int64) string {
	if hz <= 0 {
		return "未设置"
	}
	if hz%1000000 == 0 {
		return fmt.Sprintf("%d MHz", hz/1000000)
	}
	return fmt.Sprintf("%.3f MHz", float64(hz)/1000000.0)
}

// BuildPinClockReport extracts pin usage, conflicts, invalid pins and clock
// settings from the visual project.
func BuildPinClockReport(p *Project) *PinClockReport {
	r := &PinClockReport{GeneratedAt: time.Now()}
	if p == nil {
		return r
	}
	r.ProjectName = strings.TrimSpace(p.Name)
	if r.ProjectName == "" {
		r.ProjectName = "未命名工程"
	}
	r.ChipName = p.Chip
	r.TargetLabel = ExportTargetLabel(EffectiveExportTarget(p))
	r.Routines = len(p.Routines)
	r.Blocks = p.TotalBlocks()
	chip := ChipByName(p.Chip)
	if chip != nil {
		if chipsRememberName(chip.Name) {
			r.ChipName = chip.Name
		}
		r.Vendor = chip.Vendor
		r.Core = chip.Core
		r.Family = chip.Family
		r.Package = chip.Package
		r.FlashKB = chip.FlashKB
		r.RAMKB = chip.RAMKB
		r.ChipNote = chip.Note
		r.MaxClockMHz = parseClockMHz(chip.Note)
		r.DefaultClockMHz = defaultExportClockMHz(p, chip)
		r.TotalChipPins = len(chip.Pins)
	}
	r.Pins = collectPinAssignments(p)
	r.Clocks, r.ClockAlerts = collectClockSettings(p)

	used := map[string]bool{}
	for _, a := range r.Pins {
		key := pinNorm(a.Pin)
		used[key] = true
		if !a.Valid {
			r.InvalidPins = append(r.InvalidPins, a)
		}
	}
	if chip != nil {
		for _, pin := range chip.Pins {
			if !used[pinNorm(pin)] {
				r.UnusedPins = append(r.UnusedPins, pin)
			}
		}
		sort.SliceStable(r.UnusedPins, func(i, j int) bool { return pinLess(r.UnusedPins[i], r.UnusedPins[j]) })
	}
	// Group assignments by physical pin and flag different signal groups.
	byPin := map[string][]PinAssignment{}
	order := []string{}
	for _, a := range r.Pins {
		key := pinNorm(a.Pin)
		if _, ok := byPin[key]; !ok {
			order = append(order, key)
		}
		byPin[key] = append(byPin[key], a)
	}
	sort.SliceStable(order, func(i, j int) bool { return pinLess(order[i], order[j]) })
	for _, key := range order {
		list := byPin[key]
		if len(list) <= 1 {
			continue
		}
		groups := map[string]bool{}
		for _, a := range list {
			g := a.Group
			if g == "" {
				g = fmt.Sprintf("%s:%s:%s", a.Routine, a.BlockID, a.Signal)
			}
			groups[g] = true
		}
		if len(groups) > 1 {
			r.Conflicts = append(r.Conflicts, PinConflict{Pin: list[0].Pin, Assignments: list})
		}
	}
	return r
}

func chipsRememberName(name string) bool { return strings.TrimSpace(name) != "" }

// defaultExportClockMHz returns the actual default SystemCoreClock of the
// generated project when no cfg.clock block is present. CH32V MounRiver
// exports currently initialize SystemInit() with the 8 MHz HSI default.
func defaultExportClockMHz(p *Project, chip *ChipSpec) int {
	if chip == nil {
		return 0
	}
	name := strings.ToUpper(strings.TrimSpace(chip.Name))
	if strings.HasPrefix(name, "CH32V") {
		return 8
	}
	return 0
}

func formatClockForReport(c ClockSetting) string {
	if c.SysCLKHz > 0 {
		return formatHz(c.SysCLKHz)
	}
	if strings.TrimSpace(c.SysCLKRaw) != "" {
		return c.SysCLKRaw + " Hz"
	}
	return "未设置"
}

func pinAssignmentLine(a PinAssignment) string {
	periph := a.Peripheral
	if periph == "" {
		periph = "-"
	}
	if a.Bus != "" && !strings.EqualFold(a.Bus, periph) {
		periph += " (" + a.Bus + ")"
	}
	loc := strings.TrimSpace(a.Routine)
	if loc == "" {
		loc = "-"
	}
	blk := a.BlockLabel
	if blk == "" {
		blk = a.BlockType
	}
	if a.BlockID != "" {
		blk += " [" + a.BlockID + "]"
	}
	mode := a.Mode
	if mode == "" {
		mode = a.PinNote
	}
	if mode == "" {
		mode = "-"
	}
	status := ""
	if !a.Valid {
		status = "  [无效引脚]"
	}
	return fmt.Sprintf("%-6s %-6s %-20s %-28s %s%s", a.Pin, a.Signal, periph, loc+" / "+blk, mode, status)
}

// buildPinClockReportLines renders the report as plain text lines shared by
// the TXT and PDF exporters.
func buildPinClockReportLines(r *PinClockReport) []string {
	if r == nil {
		r = &PinClockReport{GeneratedAt: time.Now()}
	}
	var lines []string
	lines = append(lines, "TileMCU 引脚 / 时钟配置报告")
	lines = append(lines, strings.Repeat("=", 72))
	lines = append(lines, "工程名称: "+r.ProjectName)
	lines = append(lines, "目标芯片: "+r.ChipName)
	if r.Vendor != "" || r.Core != "" {
		lines = append(lines, fmt.Sprintf("芯片信息: 厂商=%s | 内核=%s | 系列=%s | 封装=%s", dash(r.Vendor), dash(r.Core), dash(r.Family), dash(r.Package)))
	}
	if r.FlashKB > 0 || r.RAMKB > 0 {
		lines = append(lines, fmt.Sprintf("存储资源: Flash=%d KB | RAM=%d KB", r.FlashKB, r.RAMKB))
	}
	if r.MaxClockMHz > 0 {
		lines = append(lines, fmt.Sprintf("芯片标称主频: %d MHz", r.MaxClockMHz))
	}
	lines = append(lines, fmt.Sprintf("导出目标: %s | 流程=%d | 代码块=%d", dash(r.TargetLabel), r.Routines, r.Blocks))
	lines = append(lines, "生成时间: "+r.GeneratedAt.Format("2006-01-02 15:04:05"))
	lines = append(lines, "")

	lines = append(lines, "一、时钟配置")
	lines = append(lines, strings.Repeat("-", 72))
	if len(r.Clocks) == 0 {
		if r.DefaultClockMHz > 0 {
			if r.MaxClockMHz > 0 {
				lines = append(lines, fmt.Sprintf("工程中未显式添加「时钟树配置」积木；导出工程按实际默认主频 %d MHz 运行（芯片标称最高 %d MHz，%s）。", r.DefaultClockMHz, r.MaxClockMHz, dash(r.ChipNote)))
			} else {
				lines = append(lines, fmt.Sprintf("工程中未显式添加「时钟树配置」积木；导出工程按实际默认主频 %d MHz 运行。", r.DefaultClockMHz))
			}
		} else if r.MaxClockMHz > 0 {
			lines = append(lines, fmt.Sprintf("工程中未显式添加「时钟树配置」积木；导出工程使用默认时钟初始化（芯片标称最高 %d MHz，实际主频以导出系统时钟配置为准，%s）。", r.MaxClockMHz, dash(r.ChipNote)))
		} else {
			lines = append(lines, "工程中未显式添加「时钟树配置」积木；请按芯片数据手册确认时钟树。")
		}
	} else {
		lines = append(lines, fmt.Sprintf("%-14s %-18s %-10s %-16s", "流程", "积木", "时钟源", "系统主频"))
		for _, c := range r.Clocks {
			lines = append(lines, fmt.Sprintf("%-14s %-18s %-10s %-16s", dash(c.Routine), "时钟树配置 ["+c.BlockID+"]", dash(c.Source), formatClockForReport(c)))
		}
	}
	if len(r.ClockAlerts) > 0 {
		lines = append(lines, "时钟告警:")
		for _, a := range r.ClockAlerts {
			lines = append(lines, "  - "+a)
		}
	}
	lines = append(lines, "")

	lines = append(lines, "二、引脚配置")
	lines = append(lines, strings.Repeat("-", 72))
	if len(r.Pins) == 0 {
		lines = append(lines, "工程中未配置任何引脚（未发现 GPIO / 总线 / 元器件初始化引脚配置）。")
	} else {
		usedPins := map[string]bool{}
		for _, a := range r.Pins {
			usedPins[pinNorm(a.Pin)] = true
		}
		if r.TotalChipPins > 0 {
			lines = append(lines, fmt.Sprintf("已配置 %d 个引脚（去重后 %d 个），芯片可选引脚 %d 个。", len(r.Pins), len(usedPins), r.TotalChipPins))
		} else {
			lines = append(lines, fmt.Sprintf("已配置 %d 个引脚（去重后 %d 个）。", len(r.Pins), len(usedPins)))
		}
		lines = append(lines, fmt.Sprintf("%-6s %-6s %-20s %-28s %s", "引脚", "信号", "外设/模块", "流程 / 积木", "模式 / 说明"))
		for _, a := range r.Pins {
			lines = append(lines, pinAssignmentLine(a))
		}
	}
	lines = append(lines, "")

	lines = append(lines, "三、引脚复用与冲突检查")
	lines = append(lines, strings.Repeat("-", 72))
	if len(r.Conflicts) == 0 {
		lines = append(lines, "未发现引脚冲突（同一总线上的共享 SCK/MOSI/MISO/SCL/SDA/TX/RX 视为正常复用）。")
	} else {
		for i, c := range r.Conflicts {
			lines = append(lines, fmt.Sprintf("冲突 %d: 引脚 %s 被以下不同信号重复使用:", i+1, c.Pin))
			for _, a := range c.Assignments {
				lines = append(lines, "  - "+pinAssignmentLine(a))
			}
		}
	}
	if len(r.InvalidPins) > 0 {
		lines = append(lines, "无效引脚告警:")
		seen := map[string]bool{}
		for _, a := range r.InvalidPins {
			key := pinNorm(a.Pin) + "|" + a.Routine + "|" + a.BlockID
			if seen[key] {
				continue
			}
			seen[key] = true
			lines = append(lines, fmt.Sprintf("  - %s 不属于当前芯片 %s（%s / %s）", a.Pin, r.ChipName, dash(a.Routine), a.BlockLabel))
		}
	}
	lines = append(lines, "")

	lines = append(lines, "四、未使用引脚")
	lines = append(lines, strings.Repeat("-", 72))
	if len(r.UnusedPins) == 0 {
		if r.TotalChipPins > 0 {
			lines = append(lines, "芯片没有剩余未使用引脚。")
		} else {
			lines = append(lines, "未知芯片引脚列表。")
		}
	} else {
		lines = append(lines, fmt.Sprintf("未使用引脚（%d 个）:", len(r.UnusedPins)))
		lines = append(lines, strings.Join(r.UnusedPins, ", "))
	}
	lines = append(lines, "")
	lines = append(lines, "说明: 本报告根据 TileMCU 可视化工程中的积木参数自动汇总；导入工程的原始 C 文件中可能包含")
	lines = append(lines, "      额外引脚/时钟初始化代码，迁移前请同时核对原始外设初始化文件。")
	return lines
}

func dash(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "-"
	}
	return s
}

// FormatPinClockReportTXT renders the pin / clock report as UTF-8 text.
func FormatPinClockReportTXT(p *Project) string {
	r := BuildPinClockReport(p)
	return strings.Join(buildPinClockReportLines(r), "\n") + "\n"
}

// IsSTM32MPName reports whether a chip name belongs to the STM32MP Linux MPU family.
