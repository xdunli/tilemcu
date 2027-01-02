package app

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Hardware safety review: a deterministic, datasheet-aware pre-hardware audit
// for TileMCU projects. It checks the things TileMCU actually knows about —
// chip pins, peripheral buses, component families, pin straps and estimated
// supply current — and reports findings attached to exact blocks and params.
// It deliberately does not pretend to inspect PCB copper or probe a real
// board; those items are called out in the report assumptions.

const (
	hardwareReviewSeverityError = "error"
	hardwareReviewSeverityWarn  = "warn"
	hardwareReviewSeverityInfo  = "info"
)

type HardwareReviewOptions struct {
	SupplyVoltage         float64 `json:"supplyVoltage"`
	SupplyCurrentBudgetMA float64 `json:"supplyCurrentBudgetMA"`
	MCUCurrentMA          float64 `json:"mcuCurrentMA"`
}

func DefaultHardwareReviewOptions() HardwareReviewOptions {
	return HardwareReviewOptions{
		SupplyVoltage:         3.3,
		SupplyCurrentBudgetMA: 500,
		MCUCurrentMA:          50,
	}
}

type HardwareReviewLocation struct {
	RoutineID   string `json:"routineId,omitempty"`
	RoutineName string `json:"routineName,omitempty"`
	BlockID     string `json:"blockId,omitempty"`
	BlockLabel  string `json:"blockLabel,omitempty"`
	ParamKey    string `json:"paramKey,omitempty"`
	Pin         string `json:"pin,omitempty"`
	Value       string `json:"value,omitempty"`
}

type HardwareReviewFix struct {
	Kind      string `json:"kind"` // set_param | auto_pin_conflicts
	Label     string `json:"label"`
	RoutineID string `json:"routineId,omitempty"`
	BlockID   string `json:"blockId,omitempty"`
	ParamKey  string `json:"paramKey,omitempty"`
	Before    string `json:"before,omitempty"`
	NewValue  string `json:"newValue,omitempty"`
	Pin       string `json:"pin,omitempty"`
	AfterPin  string `json:"afterPin,omitempty"`
}

type HardwareFinding struct {
	ID        string                   `json:"id"`
	RuleID    string                   `json:"ruleId"`
	Severity  string                   `json:"severity"`
	Category  string                   `json:"category"`
	Title     string                   `json:"title"`
	Detail    string                   `json:"detail"`
	Impact    string                   `json:"impact"`
	Fix       string                   `json:"fix"`
	Locations []HardwareReviewLocation `json:"locations,omitempty"`
	AutoFix   *HardwareReviewFix       `json:"autoFix,omitempty"`
}

type HardwareReviewCheck struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Status   string `json:"status"` // pass, warn, error, skip
	Findings int    `json:"findings"`
	Note     string `json:"note,omitempty"`
}

type HardwareReviewSummary struct {
	Score        int    `json:"score"`
	Grade        string `json:"grade"`
	Errors       int    `json:"errors"`
	Warnings     int    `json:"warnings"`
	Infos        int    `json:"infos"`
	AutoFixable  int    `json:"autoFixable"`
	ChecksTotal  int    `json:"checksTotal"`
	ChecksPassed int    `json:"checksPassed"`
}

type HardwareReviewMetrics struct {
	Blocks              int     `json:"blocks"`
	ActiveBlocks        int     `json:"activeBlocks"`
	PinUses             int     `json:"pinUses"`
	UsedPins            int     `json:"usedPins"`
	I2CDevices          int     `json:"i2cDevices"`
	SPIDevices          int     `json:"spiDevices"`
	EstimatedCurrentMA  float64 `json:"estimatedCurrentMA"`
	SupplyBudgetMA      float64 `json:"supplyBudgetMA"`
	CurrentHeadroomPct  float64 `json:"currentHeadroomPct"`
}

type HardwareReviewReport struct {
	OK          bool                     `json:"ok"`
	ProjectName string                   `json:"projectName,omitempty"`
	Chip        string                   `json:"chip"`
	Summary     HardwareReviewSummary    `json:"summary"`
	Metrics     HardwareReviewMetrics    `json:"metrics"`
	Assumptions []string                 `json:"assumptions,omitempty"`
	Checks      []HardwareReviewCheck    `json:"checks,omitempty"`
	Findings    []HardwareFinding        `json:"findings,omitempty"`
}

type HardwareReviewFixResult struct {
	Report   *HardwareReviewReport `json:"report"`
	Applied  []string              `json:"applied,omitempty"`
	Skipped  []string              `json:"skipped,omitempty"`
	Changed  bool                  `json:"changed"`
	AppliedN int                   `json:"appliedCount"`
}

func chipNominalVoltage(chip *ChipSpec) float64 {
	if chip == nil {
		return 3.3
	}
	s := strings.ToUpper(chip.Name + " " + chip.Family + " " + chip.Core + " " + chip.Vendor)
	for _, kw := range []string{"STC", "AT89", "AT90", "ATMEGA", "ATTINY", "PIC10", "PIC12", "PIC16", "PIC18", "HT68", "HT66", "EM78", "SN8", "SONIX", "ABOV", "8051", "MCS-51"} {
		if strings.Contains(s, kw) {
			return 5.0
		}
	}
	return 3.3
}

func isSTM32Family(chip *ChipSpec) bool {
	if chip == nil {
		return false
	}
	up := strings.ToUpper(chip.Name + " " + chip.Family + " " + chip.Core)
	return strings.HasPrefix(strings.ToUpper(chip.Name), "STM32") ||
		strings.HasPrefix(strings.ToUpper(chip.Name), "GD32") ||
		strings.HasPrefix(strings.ToUpper(chip.Name), "CH32") ||
		strings.HasPrefix(strings.ToUpper(chip.Name), "AT32") ||
		strings.HasPrefix(strings.ToUpper(chip.Name), "APM32") ||
		strings.HasPrefix(strings.ToUpper(chip.Name), "MM32") ||
		strings.Contains(up, "CORTEX-M")
}

func isESP32Chip(chip *ChipSpec) bool {
	if chip == nil {
		return false
	}
	return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(chip.Name)), "ESP32")
}

func isESP8266Chip(chip *ChipSpec) bool {
	if chip == nil {
		return false
	}
	return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(chip.Name)), "ESP8266")
}

func esp32InputOnlyPin(pin string) bool {
	pn := strings.ToUpper(strings.TrimSpace(pin))
	pn = strings.TrimPrefix(pn, "GPIO")
	n, err := strconv.Atoi(pn)
	return err == nil && n >= 34 && n <= 39
}

func esp32StrapPin(pin string) bool {
	pn := strings.ToUpper(strings.TrimSpace(pin))
	pn = strings.TrimPrefix(pn, "GPIO")
	switch pn {
	case "0", "2", "12", "15":
		return true
	}
	return false
}

func esp32FlashPin(pin string) bool {
	pn := strings.ToUpper(strings.TrimSpace(pin))
	pn = strings.TrimPrefix(pn, "GPIO")
	n, err := strconv.Atoi(pn)
	return err == nil && n >= 6 && n <= 11
}

func esp8266BootPin(pin string) bool {
	pn := strings.ToUpper(strings.TrimSpace(pin))
	pn = strings.TrimPrefix(pn, "GPIO")
	switch pn {
	case "0", "2", "15", "16":
		return true
	}
	return false
}

func esp8266FlashPin(pin string) bool {
	pn := strings.ToUpper(strings.TrimSpace(pin))
	pn = strings.TrimPrefix(pn, "GPIO")
	n, err := strconv.Atoi(pn)
	return err == nil && n >= 6 && n <= 11
}

func reviewPinReserved(chip *ChipSpec, pin string) bool {
	if chip == nil {
		return true
	}
	if chip.KindOfPin(pin) == "system" {
		return true
	}
	if isESP32Chip(chip) {
		return esp32InputOnlyPin(pin) || esp32StrapPin(pin) || esp32FlashPin(pin)
	}
	if isESP8266Chip(chip) {
		return esp8266BootPin(pin) || esp8266FlashPin(pin)
	}
	if isSTM32Family(chip) {
		switch strings.ToUpper(strings.TrimSpace(pin)) {
		case "PA15", "PB3", "PB4":
			return true
		}
	}
	return false
}

func reviewFieldKey(field string) string {
	k := strings.ToLower(strings.TrimSpace(field))
	switch k {
	case "tx":
		return "tx"
	case "rx":
		return "rx"
	case "scl", "scl_pin":
		return "scl"
	case "sda", "sda_pin":
		return "sda"
	case "sck", "sclk":
		return "sck"
	case "mosi":
		return "mosi"
	case "miso":
		return "miso"
	case "cs", "csn":
		return "cs"
	case "irq":
		return "irq"
	case "rst", "rst_n":
		return "rst"
	case "led":
		return "led"
	}
	return "pin"
}

// pickReviewFreePin picks a pin that is safe to use on the active chip for the
// given field, avoiding pins already used and chip-specific bootstrap, flash,
// debug and crystal pins. It shares the same chip geometry as the editor.
func pickReviewFreePin(chip *ChipSpec, field string, used map[string]bool) string {
	if chip == nil || len(chip.Pins) == 0 {
		return ""
	}
	ok := func(cand string) bool {
		if strings.TrimSpace(cand) == "" {
			return false
		}
		if used[pinNorm(cand)] {
			return false
		}
		return !reviewPinReserved(chip, cand)
	}
	if def := chip.DefaultPinFor(reviewFieldKey(field)); def != "" && ok(def) {
		return def
	}
	for _, cand := range chip.Pins {
		if ok(cand) {
			return cand
		}
	}
	return ""
}

func reviewPinUseIsOutput(b *Block, field string) bool {
	if b == nil {
		return false
	}
	fk := strings.ToLower(strings.TrimSpace(field))
	switch blockBaseType(b.Type) {
	case "gpio.write", "gpio.toggle", "pwm.output", "pwm.update", "wave.start", "wave.update":
		return true
	case "gpio.read", "exti.attach":
		return false
	case "i2c.init", "spi.init", "uart.init":
		return !(fk == "rx" || fk == "miso")
	case "component.init":
		id := ComponentIDFromChoice(b.Params["component"])
		switch id {
		case "relay", "servo", "stepper", "motor", "buzzer", "led", "pwm_led", "oled", "lcd_char", "tft", "sevenseg", "heater", "humidifier", "curtain", "fan", "pump":
			// UART RX / analog input fields of any component family are inputs.
			return !(fk == "rx" || strings.HasPrefix(strings.ToUpper(strings.TrimSpace(b.Params["bus"])), "ADC"))
		}
	}
	return false
}

type reviewPinRule struct {
	RuleID   string
	Severity string
	Title    string
	Detail   string
	Impact   string
	Fix      string
}

func reviewPinConstraint(chip *ChipSpec, pin string, b *Block, field string) *reviewPinRule {
	if chip == nil || strings.TrimSpace(pin) == "" {
		return nil
	}
	pn := strings.ToUpper(strings.TrimSpace(pin))
	if chip.KindOfPin(pin) == "system" {
		title := "占用了系统/调试引脚"
		impact := "可能导致 SWD/调试器无法连接，或外部晶振不起振、下载调试失败"
		if pn == "PF0" || pn == "PF1" || pn == "PH0" || pn == "PH1" {
			title = "占用了晶振引脚"
			impact = "外部高速晶振无法起振，芯片可能只能依赖内部时钟或直接无法启动"
		}
		return &reviewPinRule{
			RuleID: "pin.constraint.system", Severity: hardwareReviewSeverityWarn,
			Title: title,
			Detail: fmt.Sprintf("芯片 %s 的 %s 是系统/晶振/调试引脚（%s），不应分配给普通外设。", chip.Name, pin, chip.PinNote(pin)),
			Impact: impact,
			Fix:    "把该外设改到普通 GPIO 或对应的调试复用功能，并保留 SWD/晶振引脚；修改后重新下载验证。",
		}
	}
	if isESP32Chip(chip) && esp32StrapPin(pin) {
		return &reviewPinRule{
			RuleID: "pin.constraint.esp32-strap", Severity: hardwareReviewSeverityWarn,
			Title: "使用了 ESP32 启动绑带引脚",
			Detail: fmt.Sprintf("ESP32 的 %s 是上电启动绑带引脚，外设在上电/复位期间的电平会参与决定启动模式。", pin),
			Impact: "外设上拉或下拉可能阻止 ESP32 正常启动、反复复位或误入下载模式",
			Fix:    "换到非绑带 GPIO；若必须保留，确认外设在复位期间处于高阻态且满足启动电平要求。",
		}
	}
	if isESP32Chip(chip) && esp32InputOnlyPin(pin) && reviewPinUseIsOutput(b, field) {
		return &reviewPinRule{
			RuleID: "pin.constraint.esp32-input-only", Severity: hardwareReviewSeverityError,
			Title: "ESP32 仅输入引脚不能驱动输出",
			Detail: fmt.Sprintf("ESP32 的 %s 属于 GPIO34–GPIO39 仅输入引脚，没有输出驱动电路。", pin),
			Impact: "输出/PWM/总线控制不会生效，接继电器或功率器件还可能造成误动作",
			Fix:    "改用支持输出的 GPIO（如 GPIO4/5/18/19/21/22/23/25/26/27/32/33），并保留 34–39 给纯输入采集。",
		}
	}
	if isESP32Chip(chip) && esp32FlashPin(pin) {
		return &reviewPinRule{
			RuleID: "pin.constraint.esp32-flash", Severity: hardwareReviewSeverityError,
			Title: "占用了 ESP32 内部 Flash 引脚",
			Detail: fmt.Sprintf("ESP32 的 %s 通常连接到模组内部 SPI Flash，不能作为普通外设引脚使用。", pin),
			Impact: "外部负载会干扰 Flash 通信，导致无法启动或运行中崩溃",
			Fix:    "换到未连接内部 Flash 的 GPIO；不要拆改模组内部 Flash 走线。",
		}
	}
	if isESP8266Chip(chip) && esp8266BootPin(pin) {
		return &reviewPinRule{
			RuleID: "pin.constraint.esp8266-boot", Severity: hardwareReviewSeverityWarn,
			Title: "使用了 ESP8266 启动引脚",
			Detail: fmt.Sprintf("ESP8266 的 %s 是启动配置引脚，上电时外设电平会影响启动/下载模式。", pin),
			Impact: "外设拉高/拉低错误时可能无法启动或无法烧录",
			Fix:    "换到普通 GPIO，或保证复位期间外设不拉偏启动电平。",
		}
	}
	if isESP8266Chip(chip) && esp8266FlashPin(pin) {
		return &reviewPinRule{
			RuleID: "pin.constraint.esp8266-flash", Severity: hardwareReviewSeverityError,
			Title: "占用了 ESP8266 内部 Flash 引脚",
			Detail: fmt.Sprintf("ESP8266 的 %s 属于内部 Flash SPI 引脚，不应连接普通外设。", pin),
			Impact: "会导致无法启动、Flash 读写异常或刷机失败",
			Fix:    "换到 GPIO4/5/12/13/14 等普通 IO。",
		}
	}
	if isSTM32Family(chip) {
		switch pn {
		case "PA15", "PB3", "PB4":
			return &reviewPinRule{
				RuleID: "pin.constraint.jtag", Severity: hardwareReviewSeverityWarn,
				Title: "占用了 JTAG 调试复用引脚",
				Detail: fmt.Sprintf("芯片 %s 的 %s 复位后默认是 JTAG 调试功能，用作普通 GPIO 需要先关闭 JTAG/复用重映射。", chip.Name, pin),
				Impact: "未正确重映射时输出无效，或调试器无法连接",
				Fix:    "优先换到普通 GPIO；若必须保留，生成代码时关闭 JTAG 并只保留 SWD，上板后验证下载与输出。",
			}
		}
	}
	return nil
}

type reviewI2CDevice struct {
	RoutineID   string
	RoutineName string
	BlockID     string
	BlockLabel  string
	BusKey      string
	Address     string
	RawAddress  string
}

func reviewNormalizeAddress(raw string) string {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" || s == "-" {
		return ""
	}
	if strings.HasPrefix(s, "0x") {
		if v, err := strconv.ParseUint(s[2:], 16, 16); err == nil {
			if v == 0 {
				return ""
			}
			return fmt.Sprintf("0x%02X", v)
		}
		return s
	}
	if v, err := strconv.ParseUint(s, 10, 16); err == nil {
		if v == 0 {
			return ""
		}
		return fmt.Sprintf("0x%02X", v)
	}
	if v, err := strconv.ParseUint(s, 16, 16); err == nil && len(s) <= 3 {
		if v == 0 {
			return ""
		}
		return fmt.Sprintf("0x%02X", v)
	}
	return s
}

func reviewCollectI2CDevices(p *Project) []reviewI2CDevice {
	devices := []reviewI2CDevice{}
	if p == nil {
		return devices
	}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Disabled {
				continue
			}
			base := blockBaseType(b.Type)
			label := BlockLabel(b, p)
			if b.Label != "" {
				label = b.Label
			}
			switch base {
			case "component.init":
				c := ComponentByID(ComponentIDFromChoice(b.Params["component"]))
				if c == nil {
					continue
				}
				bus := strings.ToUpper(strings.TrimSpace(b.Params["bus"]))
				scl, sda := pinNorm(b.Params["scl"]), pinNorm(b.Params["sda"])
				isI2C := strings.HasPrefix(bus, "I2C") || scl != "" || sda != ""
				if !isI2C && (bus == "" || bus == "-") && strings.Contains(strings.ToUpper(c.Interface), "I2C") {
					isI2C = true
				}
				if !isI2C {
					continue
				}
				// Bus labels sometimes hold a non-I2C instance for a multi-interface part.
				if bus != "" && !strings.HasPrefix(bus, "I2C") {
					continue
				}
				addr := strings.TrimSpace(b.Params["address"])
				if addr == "" || addr == "-" {
					addr = c.DefaultAddr
				}
				norm := reviewNormalizeAddress(addr)
				if norm == "" {
					continue
				}
				busKey := strings.TrimSpace(b.Params["bus"])
				if busKey == "" || busKey == "-" {
					busKey = "I2C@" + scl + "/" + sda
				}
				devices = append(devices, reviewI2CDevice{
					RoutineID: r.ID, RoutineName: r.Name, BlockID: b.ID, BlockLabel: label,
					BusKey: busKey, Address: norm, RawAddress: addr,
				})
			case "oled.init":
				if strings.EqualFold(strings.TrimSpace(b.Params["interface"]), "SPI") {
					continue
				}
				addr := strings.TrimSpace(b.Params["address"])
				norm := reviewNormalizeAddress(addr)
				if norm == "" {
					continue
				}
				busKey := strings.TrimSpace(b.Params["bus"])
				if busKey == "" || busKey == "-" {
					scl, sda := pinNorm(b.Params["scl"]), pinNorm(b.Params["sda"])
					if scl == "" && sda == "" {
						busKey = "I2C"
					} else {
						busKey = "I2C@" + scl + "/" + sda
					}
				}
				devices = append(devices, reviewI2CDevice{
					RoutineID: r.ID, RoutineName: r.Name, BlockID: b.ID, BlockLabel: label,
					BusKey: busKey, Address: norm, RawAddress: addr,
				})
			}
		}
	}
	return devices
}

type reviewSPIDevice struct {
	RoutineID   string
	RoutineName string
	BlockID     string
	BlockLabel  string
	Field       string
	CS          string
}

func reviewCollectSPIDevices(p *Project) []reviewSPIDevice {
	devices := []reviewSPIDevice{}
	if p == nil {
		return devices
	}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Disabled {
				continue
			}
			label := BlockLabel(b, p)
			if b.Label != "" {
				label = b.Label
			}
			base := blockBaseType(b.Type)
			field, cs := "", ""
			switch base {
			case "component.init":
				c := ComponentByID(ComponentIDFromChoice(b.Params["component"]))
				if c == nil {
					continue
				}
				bus := strings.ToUpper(strings.TrimSpace(b.Params["bus"]))
				isSPI := strings.HasPrefix(bus, "SPI") ||
					((bus == "" || bus == "-") && strings.Contains(strings.ToUpper(c.Interface), "SPI"))
				if !isSPI || (bus != "" && bus != "-" && !strings.HasPrefix(bus, "SPI")) {
					continue
				}
				field, cs = "pin", strings.TrimSpace(b.Params["pin"])
			case "module.init":
				if m := ModuleByName(b.Params["module"]); m != nil && !strings.EqualFold(m.Interface, "SPI") {
					continue
				}
				field, cs = "cs", strings.TrimSpace(b.Params["cs"])
			case "oled.init":
				if !strings.EqualFold(strings.TrimSpace(b.Params["interface"]), "SPI") {
					continue
				}
				field, cs = "cs", strings.TrimSpace(b.Params["cs"])
			}
			if field == "" || cs == "" || cs == "-" {
				continue
			}
			devices = append(devices, reviewSPIDevice{
				RoutineID: r.ID, RoutineName: r.Name, BlockID: b.ID, BlockLabel: label,
				Field: field, CS: cs,
			})
		}
	}
	return devices
}

var reviewAnalog5VComponents = map[string]bool{
	"mq_gas": true, "air_quality": true, "env_adc": true, "flame": true, "sound": true,
	"soil": true, "rain": true, "ph": true, "tds": true, "turbidity": true,
	"liquid_level": true, "light_adc": true, "photo_lm393": true, "ir_obstacle": true,
	"gas_electrochem": true, "pressure_industrial": true, "power_adc": true,
	"dissolved_oxygen": true, "orp": true,
}

var reviewHighPowerComponents = map[string]bool{
	"motor": true, "pump": true, "fan": true, "heater": true, "humidifier": true,
	"servo": true, "stepper": true, "relay": true, "pwm_led": true,
}

func reviewComponentCurrentMA(id string) float64 {
	switch id {
	case "relay":
		return 70
	case "servo":
		return 250
	case "stepper":
		return 200
	case "motor":
		return 300
	case "pump":
		return 300
	case "fan":
		return 120
	case "heater":
		return 500
	case "humidifier":
		return 200
	case "buzzer":
		return 30
	case "pwm_led":
		return 60
	case "oled":
		return 20
	case "lcd_char":
		return 20
	case "tft":
		return 80
	case "sevenseg":
		return 40
	case "esp8266", "esp32_at":
		return 180
	case "nbiot":
		return 120
	case "cat1", "gsm_gprs":
		return 250
	case "ble_at":
		return 30
	case "lora_uart", "wireless_uart":
		return 90
	case "gnss":
		return 40
	case "w5500":
		return 130
	case "nrf24":
		return 20
	case "camera":
		return 120
	}
	return 8
}

func reviewModuleCurrentMA(m *ModuleSpec) float64 {
	if m == nil {
		return 20
	}
	switch strings.ToLower(strings.TrimSpace(m.Category)) {
	case "wifi":
		return 180
	case "ble":
		return 30
	case "lora", "lora_uart":
		return 90
	case "lorawan":
		return 80
	case "g2", "g24", "cat1", "gsm":
		return 220
	case "nbiot":
		return 120
	case "gnss":
		return 40
	case "rf433":
		return 25
	case "uwb":
		return 40
	}
	return 25
}

func reviewPickBlockModel(b *Block) string {
	if b == nil {
		return ""
	}
	if m := strings.TrimSpace(blockModelName(b)); m != "" {
		return m
	}
	return strings.TrimSpace(b.Params["model"])
}

func reviewIsBareRelayModel(model string) bool {
	up := strings.ToUpper(strings.TrimSpace(model))
	if up == "" || strings.Contains(up, "MODULE") || strings.Contains(up, "模块") || strings.Contains(up, "BOARD") {
		return false
	}
	for _, prefix := range []string{"SRD-", "JQC-", "HF32", "HF46", "HK4100", "HK19", "G5LE", "G5V", "G2R", "LY2", "MY2", "HFD"} {
		if strings.HasPrefix(up, prefix) {
			return true
		}
	}
	return false
}

func reviewUsedWithoutPin(used map[string]bool, pin string) map[string]bool {
	out := make(map[string]bool, len(used))
	for k, v := range used {
		out[k] = v
	}
	delete(out, pinNorm(pin))
	return out
}

func reviewAddFinding(findings *[]HardwareFinding, f HardwareFinding) {
	if strings.TrimSpace(f.Severity) == "" {
		f.Severity = hardwareReviewSeverityInfo
	}
	*findings = append(*findings, f)
}

// BuildHardwareReview audits a TileMCU project against chip pin/peripheral
// constraints and component-family electrical risks.
func BuildHardwareReview(p *Project, opts HardwareReviewOptions) *HardwareReviewReport {
	report := &HardwareReviewReport{
		OK:          true,
		Assumptions: []string{},
		Checks:      []HardwareReviewCheck{},
		Findings:    []HardwareFinding{},
	}
	if p == nil {
		report.Assumptions = append(report.Assumptions, "工程为空，未执行审查。")
		report.Summary = HardwareReviewSummary{Score: 100, Grade: "A"}
		return report
	}
	if opts.SupplyVoltage <= 0 {
		opts.SupplyVoltage = 3.3
	}
	if opts.SupplyCurrentBudgetMA <= 0 {
		opts.SupplyCurrentBudgetMA = 500
	}
	if opts.MCUCurrentMA <= 0 {
		opts.MCUCurrentMA = 50
	}
	chip := ChipByName(p.Chip)
	chipName := strings.TrimSpace(p.Chip)
	chipVoltage := chipNominalVoltage(chip)
	if chip != nil && chip.Name != "" {
		chipName = chip.Name
	}
	report.ProjectName = p.Name
	report.Chip = chipName
	report.Assumptions = append(report.Assumptions,
		fmt.Sprintf("审查基于 TileMCU 工程里的积木参数、引脚占用与内置器件库，不读取 PCB 铜皮、钢网或实物波形；打样前仍需结合原理图/PCB 复核。"),
		fmt.Sprintf("逻辑/供电假设：主控按 %.1fV 标称 IO 电压审查；整板 5V 输入电流预算 %.0fmA，MCU 估算 %.0fmA。", chipVoltage, opts.SupplyCurrentBudgetMA, opts.MCUCurrentMA),
		"5V 模拟/数字模块风险按常见模块形态给出提示；若已加分压、电平转换或选用 3.3V 版本，请在报告中保留硬件依据。",
	)
	if chip == nil {
		report.Assumptions = append(report.Assumptions, fmt.Sprintf("未能解析芯片 %q 的引脚/外设数据，引脚约束和供电审查结果不完整。", p.Chip))
	}

	var findings []HardwareFinding
	metrics := HardwareReviewMetrics{SupplyBudgetMA: opts.SupplyCurrentBudgetMA}
	usedPins := map[string]bool{}
	uses := collectPinUses(p)
	metrics.PinUses = len(uses)
	var activeInitBlocks int
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Disabled {
				continue
			}
			metrics.Blocks++
			base := blockBaseType(b.Type)
			if base == "component.init" || base == "module.init" || base == "oled.init" || base == "i2c.init" || base == "spi.init" || base == "uart.init" {
				metrics.ActiveBlocks++
			}
			if base == "component.init" || base == "module.init" || base == "oled.init" {
				activeInitBlocks++
			}
		}
	}
	for _, u := range uses {
		usedPins[pinNorm(u.Pin)] = true
	}
	metrics.UsedPins = len(usedPins)

	// 1) Hard pin conflicts from the project validator (GPIO vs peripheral, etc.).
	for _, issue := range ValidateProject(p) {
		if strings.ToLower(strings.TrimSpace(issue.Severity)) != "error" || !strings.HasPrefix(issue.Message, "引脚 ") {
			continue
		}
		fields := strings.Fields(issue.Message)
		pin := ""
		if len(fields) >= 2 {
			pin = fields[1]
		}
		locs := []HardwareReviewLocation{}
		for _, u := range uses {
			if pin != "" && pinNorm(u.Pin) != pinNorm(pin) {
				continue
			}
			locs = append(locs, HardwareReviewLocation{
				RoutineID: u.RoutineID, RoutineName: u.RoutineName, BlockID: u.BlockID, BlockLabel: u.BlockLabel,
				ParamKey: u.Field, Pin: u.Pin, Value: u.Role,
			})
		}
		fixLabels := []string{}
		autoFixable := false
		for _, fx := range issue.Fixes {
			if fx.Label != "" {
				fixLabels = append(fixLabels, fx.Label)
			}
			if !fx.Delete && fx.ParamKey != "" && fx.NewValue != "" {
				autoFixable = true
			}
		}
		af := (*HardwareReviewFix)(nil)
		if autoFixable {
			af = &HardwareReviewFix{Kind: "auto_pin_conflicts", Label: "迁移冲突引脚到空闲引脚"}
		}
		reviewAddFinding(&findings, HardwareFinding{
			RuleID: "pin.conflict", Severity: hardwareReviewSeverityError, Category: "引脚安全",
			Title:  fmt.Sprintf("引脚 %s 被多个外设同时占用", pin),
			Detail: fmt.Sprintf("校验器检测到硬件资源冲突：%s。同一物理引脚不能同时承担不兼容的外设功能。", issue.Message),
			Impact: "两个外设互相抢占引脚，至少一个功能失效；若一方是推挽输出而另一方是输入/总线，还可能造成短路电流。",
			Fix:    "保留真正需要的外设，按建议把其中一个外设迁到空闲引脚；若冲突来自总线复用，请确认同一 I2C/SPI/UART 实例的引脚和实例配置一致。",
			Locations: locs, AutoFix: af,
		})
	}

	// 2) Chip-specific pin constraints: system/debug/crystal, bootstrap, input-only, JTAG.
	seenPinRule := map[string]bool{}
	for _, u := range uses {
		r, b, _ := p.FindBlock(u.BlockID)
		if r == nil || b == nil {
			continue
		}
		rule := reviewPinConstraint(chip, u.Pin, b, u.Field)
		if rule == nil {
			continue
		}
		key := u.BlockID + "|" + pinNorm(u.Pin) + "|" + rule.RuleID
		if seenPinRule[key] {
			continue
		}
		seenPinRule[key] = true
		locs := []HardwareReviewLocation{{
			RoutineID: r.ID, RoutineName: r.Name, BlockID: b.ID, BlockLabel: BlockLabel(b, p),
			ParamKey: u.Field, Pin: u.Pin, Value: strings.TrimSpace(b.Params[u.Field]),
		}}
		var af *HardwareReviewFix
		if alt := pickReviewFreePin(chip, u.Field, reviewUsedWithoutPin(usedPins, u.Pin)); alt != "" && pinNorm(alt) != pinNorm(u.Pin) {
			before := strings.TrimSpace(b.Params[u.Field])
			if next, ok := replacePinToken(before, u.Pin, alt); ok && next != before {
				af = &HardwareReviewFix{
					Kind: "set_param", Label: "迁移到安全引脚 " + alt,
					RoutineID: r.ID, BlockID: b.ID, ParamKey: u.Field, Before: before, NewValue: next, Pin: u.Pin, AfterPin: alt,
				}
			}
		}
		reviewAddFinding(&findings, HardwareFinding{
			RuleID: rule.RuleID, Severity: rule.Severity, Category: "引脚约束",
			Title: rule.Title + "：" + u.Pin,
			Detail: rule.Detail + fmt.Sprintf(" 位置：「%s」.%s = %s。", BlockLabel(b, p), u.Field, u.Pin),
			Impact: rule.Impact, Fix: rule.Fix, Locations: locs, AutoFix: af,
		})
	}

	// 3) 5V analog output into a 3.3V ADC input.
	analogRiskChecked := 0
	if chipVoltage <= 3.5 {
		for _, r := range p.Routines {
			if r == nil {
				continue
			}
			for _, b := range r.Blocks {
				if b == nil || b.Disabled || blockBaseType(b.Type) != "component.init" {
					continue
				}
				id := ComponentIDFromChoice(b.Params["component"])
				if !reviewAnalog5VComponents[id] {
					continue
				}
				c := ComponentByID(id)
				bus := strings.ToUpper(strings.TrimSpace(b.Params["bus"]))
				usesADC := strings.HasPrefix(bus, "ADC") || ((bus == "" || bus == "-") && c != nil && strings.Contains(strings.ToUpper(c.Interface), "ADC"))
				if !usesADC {
					continue
				}
				analogRiskChecked++
				label := BlockLabel(b, p)
				if b.Label != "" {
					label = b.Label
				}
				model := reviewPickBlockModel(b)
				pin := strings.TrimSpace(b.Params["pin"])
				locs := []HardwareReviewLocation{}
				if pin != "" {
					locs = append(locs, HardwareReviewLocation{
						RoutineID: r.ID, RoutineName: r.Name, BlockID: b.ID, BlockLabel: label,
						ParamKey: "pin", Pin: pin, Value: pin,
					})
				}
				reviewAddFinding(&findings, HardwareFinding{
					RuleID: "adc.5v-analog-input", Severity: hardwareReviewSeverityWarn, Category: "电平与ADC安全",
					Title:  fmt.Sprintf("%s 的模拟输出可能超过 %.1fV ADC 量程", label, chipVoltage),
					Detail: fmt.Sprintf("元器件「%s」（%s，型号 %s）常见模块由 5V 供电，其模拟输出随被测物理量可接近 5V；主控 %s 的 ADC 参考与 IO 标称 %.1fV，工程中也没有记录分压/钳位约束。", label, id, reviewFirstNonEmpty(model, "未填写"), chipName, chipVoltage),
					Impact: "ADC 读数饱和或失真；超过引脚绝对最大额定值时可能击穿 ADC 输入保护结构，造成永久损坏或通道间串扰。",
					Fix:    "在模块输出与 ADC 引脚之间加分压网络（例如 10kΩ/20kΩ）或运放跟随+钳位，确认最高输入不超过 VREF；优先选用 3.3V 兼容的传感器/模块，并在原理图标注分压比。",
					Locations: locs,
				})
			}
		}
	}

	// 4) 5V digital Echo from HC-SR04-style ultrasonic modules into 3.3V GPIO.
	echoRiskChecked := 0
	if chipVoltage <= 3.5 {
		for _, r := range p.Routines {
			if r == nil {
				continue
			}
			for _, b := range r.Blocks {
				if b == nil || b.Disabled || blockBaseType(b.Type) != "component.init" {
					continue
				}
				id := ComponentIDFromChoice(b.Params["component"])
				if id != "ultrasonic" {
					continue
				}
				bus := strings.ToUpper(strings.TrimSpace(b.Params["bus"]))
				if strings.HasPrefix(bus, "UART") || strings.HasPrefix(bus, "USART") || strings.HasPrefix(bus, "RS485") || strings.HasPrefix(bus, "I2C") {
					continue
				}
				model := reviewPickBlockModel(b)
				upModel := strings.ToUpper(model)
				if strings.Contains(upModel, "RCWL") || strings.Contains(upModel, "1601") || strings.Contains(upModel, "3V3") || strings.Contains(upModel, "3.3") {
					continue
				}
				echoRiskChecked++
				label := BlockLabel(b, p)
				if b.Label != "" {
					label = b.Label
				}
				trig := strings.TrimSpace(b.Params["pin"])
				echo := strings.TrimSpace(b.Params["pin2"])
				locs := []HardwareReviewLocation{}
				if echo != "" {
					locs = append(locs, HardwareReviewLocation{RoutineID: r.ID, RoutineName: r.Name, BlockID: b.ID, BlockLabel: label, ParamKey: "pin2", Pin: echo, Value: echo})
				} else if trig != "" {
					locs = append(locs, HardwareReviewLocation{RoutineID: r.ID, RoutineName: r.Name, BlockID: b.ID, BlockLabel: label, ParamKey: "pin", Pin: trig, Value: trig})
				}
				reviewAddFinding(&findings, HardwareFinding{
					RuleID: "io.5v-echo-input", Severity: hardwareReviewSeverityWarn, Category: "电平与ADC安全",
					Title:  fmt.Sprintf("%s 的 Echo 回波可能为 5V 电平", label),
					Detail: fmt.Sprintf("超声波模块「%s」（型号 %s）常见 HC-SR04 形态由 5V 供电，Echo 输出高电平接近 5V；当前主控 %s 标称 %.1fV，工程未记录分压/电平转换。", label, reviewFirstNonEmpty(model, "未填写"), chipName, chipVoltage),
					Impact: "5V 高电平灌入非 5V 容忍 GPIO 会造成过压应力，长期可能损坏 IO；电平不匹配也可能导致测距时序抖动。",
					Fix:    "在 Echo 到 MCU 之间加分压电阻（常用 1kΩ 串联 + 2kΩ 对地，约 3.3V），或改用 RCWL-1601/US-100 等 3.3V 兼容模块；若芯片该引脚确为 5V 容忍且仅作数字输入，请在硬件上注明依据。",
					Locations: locs,
				})
			}
		}
	}

	// 5) I2C address conflicts on the same bus.
	i2cDevices := reviewCollectI2CDevices(p)
	metrics.I2CDevices = len(i2cDevices)
	byI2C := map[string][]reviewI2CDevice{}
	i2cOrder := []string{}
	for _, d := range i2cDevices {
		key := strings.ToUpper(d.BusKey) + "|" + d.Address
		if _, ok := byI2C[key]; !ok {
			i2cOrder = append(i2cOrder, key)
		}
		byI2C[key] = append(byI2C[key], d)
	}
	for _, key := range i2cOrder {
		list := byI2C[key]
		uniq := map[string]bool{}
		for _, d := range list {
			uniq[d.BlockID] = true
		}
		if len(uniq) < 2 {
			continue
		}
		parts := make([]string, 0, len(list))
		locs := make([]HardwareReviewLocation, 0, len(list))
		for _, d := range list {
			parts = append(parts, fmt.Sprintf("「%s」", d.BlockLabel))
			locs = append(locs, HardwareReviewLocation{RoutineID: d.RoutineID, RoutineName: d.RoutineName, BlockID: d.BlockID, BlockLabel: d.BlockLabel, ParamKey: "address", Value: d.RawAddress})
		}
		reviewAddFinding(&findings, HardwareFinding{
			RuleID: "i2c.address-conflict", Severity: hardwareReviewSeverityError, Category: "总线安全",
			Title:  fmt.Sprintf("I2C 地址冲突：%s 上的 0x%s（%s）", list[0].BusKey, strings.TrimPrefix(list[0].Address, "0x"), strings.Join(parts, "、")),
			Detail: fmt.Sprintf("%s 共享同一总线且配置为相同 7 位地址 %s，主机无法区分两个从设备。", strings.Join(parts, " 与 "), list[0].Address),
			Impact: "初始化可能随机成功/失败，读数串台（例如两个显示屏同时响应），严重时 SDA 被同时拉低导致总线锁死。",
			Fix:    "修改其中一个模块的地址跳线/地址脚，换到另一路 I2C 总线，或加 TCA9548A 等 I2C 多路开关；修改后重新扫描总线确认地址唯一。",
			Locations: locs,
		})
	}

	// 6) SPI chip-select conflicts (shared SCLK/MOSI/MISO is normal, shared CS is not).
	spiDevices := reviewCollectSPIDevices(p)
	metrics.SPIDevices = len(spiDevices)
	byCS := map[string][]reviewSPIDevice{}
	csOrder := []string{}
	for _, d := range spiDevices {
		key := pinNorm(d.CS)
		if key == "" {
			continue
		}
		if _, ok := byCS[key]; !ok {
			csOrder = append(csOrder, key)
		}
		byCS[key] = append(byCS[key], d)
	}
	for _, csKey := range csOrder {
		list := byCS[csKey]
		uniq := map[string]bool{}
		for _, d := range list {
			uniq[d.BlockID] = true
		}
		if len(uniq) < 2 {
			continue
		}
		locs := make([]HardwareReviewLocation, 0, len(list))
		parts := make([]string, 0, len(list))
		for _, d := range list {
			parts = append(parts, fmt.Sprintf("「%s」", d.BlockLabel))
			locs = append(locs, HardwareReviewLocation{RoutineID: d.RoutineID, RoutineName: d.RoutineName, BlockID: d.BlockID, BlockLabel: d.BlockLabel, ParamKey: d.Field, Pin: d.CS, Value: d.CS})
		}
		var af *HardwareReviewFix
		last := list[len(list)-1]
		if b := func() *Block { _, bb, _ := p.FindBlock(last.BlockID); return bb }(); b != nil {
			alt := pickReviewFreePin(chip, last.Field, usedPins)
			if alt != "" && pinNorm(alt) != pinNorm(last.CS) {
				before := strings.TrimSpace(b.Params[last.Field])
				if next, ok := replacePinToken(before, last.CS, alt); ok && next != before {
					af = &HardwareReviewFix{
						Kind: "set_param", Label: fmt.Sprintf("为「%s」分配独立 CS %s", last.BlockLabel, alt),
						RoutineID: last.RoutineID, BlockID: last.BlockID, ParamKey: last.Field, Before: before, NewValue: next, Pin: last.CS, AfterPin: alt,
					}
				}
			}
		}
		reviewAddFinding(&findings, HardwareFinding{
			RuleID: "spi.cs-conflict", Severity: hardwareReviewSeverityError, Category: "总线安全",
			Title:  fmt.Sprintf("SPI 片选 CS 冲突：%s（%s）", csKey, strings.Join(parts, "、")),
			Detail: fmt.Sprintf("多个 SPI 从设备共用同一个片选引脚 %s：%s。TileMCU 把 SPI 共享总线上的同一分类视为正常复用，但片选必须一设备一线。", csKey, strings.Join(parts, " 与 ")),
			Impact: "主机会同时选中两个从设备，MISO 上发生总线争用，表现为读数错乱、初始化失败，严重时损伤推挽输出级。",
			Fix:    "为每个从设备分配独立 CS 引脚（或使用 74HC138 等译码器），未选中的 CS 保持高电平；不要只靠软件分时复用同一 CS。",
			Locations: locs, AutoFix: af,
		})
	}

	// 7) Load driver / relay coil / high-power advisory checks.
	loadDriverChecked := 0
	hasExternalDriver := false
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Disabled || blockBaseType(b.Type) != "component.init" {
				continue
			}
			switch ComponentIDFromChoice(b.Params["component"]) {
			case "board_mosfet", "board_logic", "relay", "stepper":
				hasExternalDriver = true
			}
		}
	}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Disabled || blockBaseType(b.Type) != "component.init" {
				continue
			}
			id := ComponentIDFromChoice(b.Params["component"])
			if !reviewHighPowerComponents[id] {
				continue
			}
			label := BlockLabel(b, p)
			if b.Label != "" {
				label = b.Label
			}
			model := reviewPickBlockModel(b)
			pin := strings.TrimSpace(b.Params["pin"])
			locs := []HardwareReviewLocation{}
			if pin != "" {
				locs = append(locs, HardwareReviewLocation{RoutineID: r.ID, RoutineName: r.Name, BlockID: b.ID, BlockLabel: label, ParamKey: "pin", Pin: pin, Value: pin})
			}
			if id == "relay" {
				loadDriverChecked++
				if reviewIsBareRelayModel(model) {
					reviewAddFinding(&findings, HardwareFinding{
						RuleID: "load.bare-relay-coil", Severity: hardwareReviewSeverityWarn, Category: "负载与驱动",
						Title:  fmt.Sprintf("%s 可能是裸继电器线圈，GPIO 不能直接驱动", label),
						Detail: fmt.Sprintf("继电器型号 %s 属于裸线圈器件（常见 5V 线圈数十 mA），工程未建模三极管/MOS 驱动和续流二极管。", model),
						Impact: "MCU GPIO 驱动能力不足会过流发热/损坏；线圈断电反电动势可能击穿驱动管并造成复位、死机。",
						Fix:    "使用带三极管/MOS 和续流二极管的继电器模块（或 ULN2003/光耦驱动），线圈用独立 5V 供电并与 MCU 共地；避免 GPIO 直接灌/拉线圈电流。",
						Locations: locs,
					})
				}
				continue
			}
			loadDriverChecked++
			driverNote := "工程中未检索到独立驱动器件块"
			if hasExternalDriver {
				driverNote = "工程中已检测到继电器/MOS/驱动类器件块，仍请确认与该负载对应"
			}
			reviewAddFinding(&findings, HardwareFinding{
				RuleID: "load.driver-check", Severity: hardwareReviewSeverityInfo, Category: "负载与驱动",
				Title:  fmt.Sprintf("请确认「%s」已使用外部功率驱动", label),
				Detail: fmt.Sprintf("检测到 %s 类负载（%s，预估 %.0fmA）；%s。", id, reviewFirstNonEmpty(model, "未填写型号"), reviewComponentCurrentMA(id), driverNote),
				Impact: "电机/加热/大电流 PWM 负载若直接接 GPIO，可能烧毁 IO、导致 3.3V 电源跌落和主控复位。",
				Fix:    "确认使用继电器/MOS/专用驱动模块和独立电源，感性负载并联续流二极管/RC 吸收，电源地与 MCU 地单点共地。",
				Locations: locs,
			})
		}
	}

	// 8) Power budget estimate.
	estimated := opts.MCUCurrentMA
	loadLocs := []HardwareReviewLocation{}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Disabled {
				continue
			}
			label := BlockLabel(b, p)
			if b.Label != "" {
				label = b.Label
			}
			base := blockBaseType(b.Type)
			addLoad := false
			current := 0.0
			switch base {
			case "oled.init":
				current = 20
			case "component.init":
				id := ComponentIDFromChoice(b.Params["component"])
				current = reviewComponentCurrentMA(id)
				if reviewHighPowerComponents[id] || id == "oled" || id == "tft" || id == "esp8266" || id == "esp32_at" {
					addLoad = true
				}
			case "module.init":
				current = reviewModuleCurrentMA(ModuleByName(b.Params["module"]))
				addLoad = true
			}
			if current <= 0 {
				continue
			}
			estimated += current
			if addLoad && len(loadLocs) < 8 {
				loadLocs = append(loadLocs, HardwareReviewLocation{
					RoutineID: r.ID, RoutineName: r.Name, BlockID: b.ID, BlockLabel: label,
					Value: fmt.Sprintf("%s · 约 %.0fmA", base, current),
				})
			}
		}
	}
	if activeInitBlocks > 0 {
		if estimated < 1 {
			estimated = 1
		}
		estimated = float64(int(estimated*10+0.5)) / 10
		metrics.EstimatedCurrentMA = estimated
		if estimated > opts.SupplyCurrentBudgetMA {
			metrics.CurrentHeadroomPct = (opts.SupplyCurrentBudgetMA - estimated) / opts.SupplyCurrentBudgetMA * 100
			reviewAddFinding(&findings, HardwareFinding{
				RuleID: "power.budget-over", Severity: hardwareReviewSeverityError, Category: "供电预算",
				Title: fmt.Sprintf("整板估算电流 %.0fmA 超出 %.0fmA 供电预算", estimated, opts.SupplyCurrentBudgetMA),
				Detail: fmt.Sprintf("按 MCU %.0fmA 加上各初始化器件/模组的典型工作电流估算，总电流约 %.1fmA，超过当前 %.0fmA 预算；峰值（射频发射、舵机堵转、加热满功率）还会更高。", opts.MCUCurrentMA, estimated, opts.SupplyCurrentBudgetMA),
				Impact: "USB 口/稳压器过载，3.3V 跌落导致主控反复复位、Wi-Fi/射频掉线、LDO 过热甚至损坏。",
				Fix:    "核算峰值电流并更换足额适配器/LDO/DC-DC，给电机、舵机、加热、射频等大电流负载独立供电（共地）；大电容缓冲并检查走线/接插件载流能力。",
				Locations: loadLocs,
			})
		} else if estimated > opts.SupplyCurrentBudgetMA*0.8 {
			metrics.CurrentHeadroomPct = (opts.SupplyCurrentBudgetMA - estimated) / opts.SupplyCurrentBudgetMA * 100
			reviewAddFinding(&findings, HardwareFinding{
				RuleID: "power.budget-headroom", Severity: hardwareReviewSeverityWarn, Category: "供电预算",
				Title: fmt.Sprintf("供电余量不足：估算 %.0fmA / 预算 %.0fmA", estimated, opts.SupplyCurrentBudgetMA),
				Detail: fmt.Sprintf("当前估算占供电预算的 %.0f%%，余量约 %.0fmA；启动浪涌和射频/电机峰值可能短时越限。", estimated/opts.SupplyCurrentBudgetMA*100, opts.SupplyCurrentBudgetMA-estimated),
				Impact: "峰值负载下可能出现电压跌落、复位或通信中断，LDO 长期高负载温升偏高。",
				Fix:    "提高供电预算、增加大容量储能电容，或把大电流负载改由独立电源供电并共地；实测峰值后再确认余量。",
				Locations: loadLocs,
			})
		} else {
			metrics.CurrentHeadroomPct = (opts.SupplyCurrentBudgetMA - estimated) / opts.SupplyCurrentBudgetMA * 100
		}
	}

	// 9) Transparency checks: what was evaluated, skipped or requires lab/PCB work.
	countRules := func(prefix string) (errs, warns, infos, total int) {
		for _, f := range findings {
			if !strings.HasPrefix(f.RuleID, prefix) {
				continue
			}
			total++
			switch f.Severity {
			case hardwareReviewSeverityError:
				errs++
			case hardwareReviewSeverityWarn:
				warns++
			default:
				infos++
			}
		}
		return
	}
	statusOf := func(prefix string, allowInfoAsPass bool) string {
		e, w, _, _ := countRules(prefix)
		if e > 0 {
			return "error"
		}
		if w > 0 {
			return "warn"
		}
		return "pass"
	}
	checks := []HardwareReviewCheck{}
	addCheck := func(key, name, prefix, status, note string) {
		_, _, _, total := countRules(prefix)
		checks = append(checks, HardwareReviewCheck{Key: key, Name: name, Status: status, Findings: total, Note: note})
	}
	addCheck("pin_conflict", "引脚冲突与复用检查", "pin.conflict", statusOf("pin.conflict", false), "校验同一物理引脚是否被不兼容外设占用")
	addCheck("pin_constraint", "启动/调试/仅输入引脚约束", "pin.constraint.", statusOf("pin.constraint.", false), "按芯片型号检查 SWD/晶振/JTAG/ESP 启动绑带/仅输入引脚")
	if len(i2cDevices) == 0 {
		addCheck("i2c_addr", "I2C 地址冲突检查", "i2c.address", "skip", "工程未发现显式 I2C 器件或地址")
	} else {
		addCheck("i2c_addr", "I2C 地址冲突检查", "i2c.address", statusOf("i2c.address", false), fmt.Sprintf("检查了 %d 个 I2C 器件的地址与总线归属", len(i2cDevices)))
	}
	if len(spiDevices) < 2 {
		addCheck("spi_cs", "SPI 片选冲突检查", "spi.cs", "skip", fmt.Sprintf("仅发现 %d 个显式 SPI 从设备，无需检查片选复用", len(spiDevices)))
	} else {
		addCheck("spi_cs", "SPI 片选冲突检查", "spi.cs", statusOf("spi.cs", false), fmt.Sprintf("检查了 %d 个 SPI 从设备的独立 CS", len(spiDevices)))
	}
	if chipVoltage > 3.5 {
		addCheck("adc_5v", "ADC 5V 模拟输入裕量", "adc.5v", "skip", "主控按 5V 逻辑族处理，不触发 3.3V ADC 量程检查")
	} else if analogRiskChecked == 0 {
		addCheck("adc_5v", "ADC 5V 模拟输入裕量", "adc.5v", "skip", "未发现常见 5V 模拟输出器件工作在 ADC 模式")
	} else {
		addCheck("adc_5v", "ADC 5V 模拟输入裕量", "adc.5v", statusOf("adc.5v", false), fmt.Sprintf("检查了 %d 个 ADC 模拟器件", analogRiskChecked))
	}
	if chipVoltage > 3.5 {
		addCheck("io_5v_echo", "5V 数字回传电平裕量", "io.5v", "skip", "主控按 5V 逻辑族处理，不触发 3.3V 过压提示")
	} else if echoRiskChecked == 0 {
		addCheck("io_5v_echo", "5V 数字回传电平裕量", "io.5v", "skip", "未发现常见的 5V 回波型超声波输入")
	} else {
		addCheck("io_5v_echo", "5V 数字回传电平裕量", "io.5v", statusOf("io.5v", false), fmt.Sprintf("检查了 %d 个超声波测距模块的数字回波", echoRiskChecked))
	}
	if activeInitBlocks == 0 {
		addCheck("power_budget", "供电电流预算估算", "power.budget", "skip", "工程尚无外设初始化，未估算整板电流")
	} else {
		note := fmt.Sprintf("估算 %.1fmA / 预算 %.0fmA（余量 %.0f%%）", metrics.EstimatedCurrentMA, opts.SupplyCurrentBudgetMA, metrics.CurrentHeadroomPct)
		addCheck("power_budget", "供电电流预算估算", "power.budget", statusOf("power.budget", false), note)
	}
	if loadDriverChecked == 0 {
		addCheck("load_driver", "大功率/感性负载驱动检查", "load.", "skip", "未发现继电器、电机、加热等大功率负载")
	} else {
		status := statusOf("load.", false)
		note := "检查了继电器/电机/加热/舵机等负载的驱动与续流约束"
		if status == "pass" {
			if _, _, infos, _ := countRules("load."); infos > 0 {
				note += fmt.Sprintf("；给出 %d 条硬件确认建议（不计入告警）", infos)
			}
		}
		addCheck("load_driver", "大功率/感性负载驱动检查", "load.", status, note)
	}
	if len(i2cDevices) > 0 {
		addCheck("i2c_pullup", "I2C 上拉与电平确认", "i2c.pullup", "pass", "TileMCU 不建模上拉电阻；请确认 SCL/SDA 通过 4.7kΩ 左右上拉到 3.3V，不要上拉到 5V")
	} else {
		addCheck("i2c_pullup", "I2C 上拉与电平确认", "i2c.pullup", "skip", "工程未发现 I2C 器件")
	}

	// Sort findings deterministically and assign stable display IDs.
	sevRank := map[string]int{hardwareReviewSeverityError: 0, hardwareReviewSeverityWarn: 1, hardwareReviewSeverityInfo: 2}
	sort.SliceStable(findings, func(i, j int) bool {
		ri, rj := sevRank[findings[i].Severity], sevRank[findings[j].Severity]
		if ri != rj {
			return ri < rj
		}
		if findings[i].Category != findings[j].Category {
			return findings[i].Category < findings[j].Category
		}
		if findings[i].RuleID != findings[j].RuleID {
			return findings[i].RuleID < findings[j].RuleID
		}
		return findings[i].Title < findings[j].Title
	})
	errs, warns, infos, autoFixable := 0, 0, 0, 0
	for i := range findings {
		findings[i].ID = fmt.Sprintf("HW-%03d", i+1)
		switch findings[i].Severity {
		case hardwareReviewSeverityError:
			errs++
		case hardwareReviewSeverityWarn:
			warns++
		default:
			infos++
		}
		if findings[i].AutoFix != nil {
			autoFixable++
		}
	}
	report.Findings = findings
	report.Metrics = metrics
	report.Checks = checks
	report.OK = errs == 0

	checksTotal, checksPassed := 0, 0
	for _, ck := range checks {
		if ck.Status == "skip" {
			continue
		}
		checksTotal++
		if ck.Status == "pass" {
			checksPassed++
		}
	}
	score := 100 - errs*24 - warns*8
	score = clampInt(score, 0, 100)
	if errs > 0 && score > 74 {
		score = 74
	} else if errs == 0 && warns > 0 && score > 89 {
		score = 89
	}
	grade := "D"
	switch {
	case score >= 90:
		grade = "A"
	case score >= 75:
		grade = "B"
	case score >= 60:
		grade = "C"
	}
	report.Summary = HardwareReviewSummary{
		Score: score, Grade: grade, Errors: errs, Warnings: warns, Infos: infos,
		AutoFixable: autoFixable, ChecksTotal: checksTotal, ChecksPassed: checksPassed,
	}
	return report
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func reviewFirstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// ApplyHardwareReviewFixes applies every safe auto-fix attached to the report,
// revalidates against the live project, and returns a fresh review. Unsafe
// advisory items (level shifting, external drivers, address changes) are never
// auto-applied; they remain manual findings.
func ApplyHardwareReviewFixes(p *Project) HardwareReviewFixResult {
	res := HardwareReviewFixResult{}
	if p == nil {
		res.Report = BuildHardwareReview(nil, DefaultHardwareReviewOptions())
		return res
	}
	initial := BuildHardwareReview(p, DefaultHardwareReviewOptions())
	// First resolve hard pin conflicts because later single-pin moves may
	// overlap their candidate pool.
	pinConflictsDone := false
	changedAny := false
	for _, f := range initial.Findings {
		if f.AutoFix == nil {
			continue
		}
		af := f.AutoFix
		if af.Kind == "auto_pin_conflicts" {
			if pinConflictsDone {
				continue
			}
			pinConflictsDone = true
			applied, remaining := AutoFixPinConflicts(p)
			if len(applied) > 0 {
				changedAny = true
				res.Applied = append(res.Applied, fmt.Sprintf("迁移 %d 处冲突引脚%s", len(applied), func() string {
					if remaining > 0 {
						return fmt.Sprintf("（仍有 %d 处需手动处理）", remaining)
					}
					return ""
				}()))
				res.AppliedN += len(applied)
			} else {
				res.Skipped = append(res.Skipped, f.Title+"（没有可迁移的空闲引脚）")
			}
		}
	}
	for _, f := range initial.Findings {
		if f.AutoFix == nil || f.AutoFix.Kind != "set_param" {
			continue
		}
		af := f.AutoFix
		r, b, _ := p.FindBlock(af.BlockID)
		if r == nil || b == nil {
			res.Skipped = append(res.Skipped, f.Title+"（积木已不存在）")
			continue
		}
		before := strings.TrimSpace(b.Params[af.ParamKey])
		if af.Before != "" && before != strings.TrimSpace(af.Before) {
			res.Skipped = append(res.Skipped, f.Title+"（引脚已被其他修复改动）")
			continue
		}
		if b.Params == nil {
			b.Params = map[string]string{}
		}
		b.Params[af.ParamKey] = af.NewValue
		if af.Pin != "" && af.AfterPin != "" && strings.TrimSpace(b.Label) != "" {
			if next, ok := replacePinToken(b.Label, af.Pin, af.AfterPin); ok {
				b.Label = next
			}
		}
		NormalizeBlockParams(b, ChipByName(p.Chip), p, r)
		changedAny = true
		res.Applied = append(res.Applied, af.Label)
		res.AppliedN++
	}
	res.Changed = changedAny
	res.Report = BuildHardwareReview(p, DefaultHardwareReviewOptions())
	return res
}

// RenderHardwareReviewMarkdown renders a human-readable, copy/paste friendly
// report for CLI output and the in-app copy button.
func RenderHardwareReviewMarkdown(report *HardwareReviewReport) string {
	if report == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("# TileMCU 硬件安全审查报告\n\n")
	if report.ProjectName != "" {
		b.WriteString("- 工程：" + report.ProjectName + "\n")
	}
	b.WriteString("- 主控：" + report.Chip + "\n")
	b.WriteString(fmt.Sprintf("- 评分：%d/100（%s 级）\n", report.Summary.Score, report.Summary.Grade))
	b.WriteString(fmt.Sprintf("- 发现：错误 %d · 警告 %d · 提示 %d · 可自动修复 %d 项\n", report.Summary.Errors, report.Summary.Warnings, report.Summary.Infos, report.Summary.AutoFixable))
	b.WriteString(fmt.Sprintf("- 检查覆盖：%d/%d 项通过（另有跳过项，见下表）\n\n", report.Summary.ChecksPassed, report.Summary.ChecksTotal))
	if len(report.Assumptions) > 0 {
		b.WriteString("## 审查假设与边界\n\n")
		for _, a := range report.Assumptions {
			b.WriteString("- " + a + "\n")
		}
		b.WriteString("\n")
	}
	if report.Metrics.ActiveBlocks > 0 {
		b.WriteString("## 工程度量\n\n")
		b.WriteString(fmt.Sprintf("- 积木 %d 个（初始化/总线 %d 个），引脚占用 %d 处 / %d 个物理引脚\n", report.Metrics.Blocks, report.Metrics.ActiveBlocks, report.Metrics.PinUses, report.Metrics.UsedPins))
		b.WriteString(fmt.Sprintf("- I2C 器件 %d 个，SPI 从设备 %d 个\n", report.Metrics.I2CDevices, report.Metrics.SPIDevices))
		b.WriteString(fmt.Sprintf("- 估算电流 %.1fmA / 预算 %.0fmA（余量 %.0f%%）\n\n", report.Metrics.EstimatedCurrentMA, report.Metrics.SupplyBudgetMA, report.Metrics.CurrentHeadroomPct))
	}
	if len(report.Checks) > 0 {
		b.WriteString("## 检查覆盖\n\n")
		b.WriteString("| 检查项 | 结果 | 发现 | 说明 |\n|---|---|---|---|\n")
		statusLabel := func(s string) string {
			switch s {
			case "pass":
				return "通过"
			case "warn":
				return "警告"
			case "error":
				return "错误"
			default:
				return "跳过"
			}
		}
		for _, ck := range report.Checks {
			note := strings.ReplaceAll(ck.Note, "|", "\\|")
			b.WriteString(fmt.Sprintf("| %s | %s | %d | %s |\n", ck.Name, statusLabel(ck.Status), ck.Findings, note))
		}
		b.WriteString("\n")
	}
	if len(report.Findings) == 0 {
		b.WriteString("## 审查结论\n\n未发现需要拦截或提醒的硬件风险。仍需结合原理图、PCB 与实际负载做最终验证。\n")
		return b.String()
	}
	b.WriteString("## 问题清单\n\n")
	for _, f := range report.Findings {
		sev := strings.ToUpper(f.Severity)
		b.WriteString(fmt.Sprintf("### [%s] %s · %s\n\n", sev, f.ID, f.Title))
		b.WriteString("- 规则：" + f.RuleID + "（" + f.Category + "）\n")
		if len(f.Locations) > 0 {
			parts := make([]string, 0, len(f.Locations))
			for _, loc := range f.Locations {
				seg := ""
				if loc.RoutineName != "" {
					seg += "画布「" + loc.RoutineName + "」"
				}
				if loc.BlockLabel != "" {
					seg += " / 积木「" + loc.BlockLabel + "」"
				}
				if loc.ParamKey != "" {
					seg += " / 参数 " + loc.ParamKey
					if loc.Value != "" {
						seg += " = " + loc.Value
					}
				}
				if loc.Pin != "" && loc.ParamKey != "pin" && loc.ParamKey != "pin2" && loc.ParamKey != "cs" {
					seg += " / 引脚 " + loc.Pin
				}
				if strings.TrimSpace(seg) != "" {
					parts = append(parts, strings.TrimSpace(seg))
				}
			}
			if len(parts) > 0 {
				b.WriteString("- 定位：" + strings.Join(parts, "；") + "\n")
			}
		}
		b.WriteString("- 证据：" + f.Detail + "\n")
		b.WriteString("- 影响：" + f.Impact + "\n")
		b.WriteString("- 建议：" + f.Fix + "\n")
		if f.AutoFix != nil {
			b.WriteString("- 可自动修复：" + f.AutoFix.Label + "\n")
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

// HardwareReviewAIPrompt builds a compact prompt so the conversational AI can
// explain and prioritize review findings without inventing hardware facts.
func HardwareReviewAIPrompt(report *HardwareReviewReport) string {
	md := RenderHardwareReviewMarkdown(report)
	if r := []rune(md); len(r) > 4200 {
		md = string(r[:4200]) + "\n…（报告已截断）"
	}
	return "请扮演嵌入式硬件安全审查助手，基于下面这份由 TileMCU 工程生成的硬件安全审查报告，按严重度解释最关键的 3–5 个风险，并给出在当前工程上可执行的修改步骤。不要编造报告之外的测量数据或芯片参数；涉及 PCB/实测的部分请明确标注仍需人工复核。\n\n" + md
}


