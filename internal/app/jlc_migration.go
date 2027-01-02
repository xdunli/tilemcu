//go:build !js

package app

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// JLC 自研硬件资源规划与跨平台换型分析。
//
// 这里不依赖任何外部 EDA 命令行工具：资源规划直接来自 TileMCU 对 .eprj3
// 工程的解析结果和已经生成的初始化积木，迁移分析则基于内置的目标芯片档案
// 对比时钟树、引脚复用、中断/DMA 与 RTOS 任务，输出可执行的迁移补丁和
// 回归清单。目标芯片不在档案中时会明确标记为 blocked，提示先补充芯片资料，
// 不会假装可以自动迁移。

type JLCClockPlan struct {
	Source          string `json:"source"`
	SYSCLKHz        int    `json:"sysclkHz"`
	AHBHz           int    `json:"ahbHz"`
	APB1Hz          int    `json:"apb1Hz"`
	APB2Hz          int    `json:"apb2Hz"`
	ADCHz           int    `json:"adcHz"`
	FlashWaitStates int    `json:"flashWaitStates"` // -1 表示需按目标芯片手册重算
}

type JLCPinMuxEntry struct {
	Pin        string `json:"pin"`
	Signal     string `json:"signal"`
	Peripheral string `json:"peripheral"`
	AF         string `json:"af"`
	Net        string `json:"net"`
	Component  string `json:"component"`
}

type JLCIRQAlloc struct {
	Source   string `json:"source"`
	IRQ      string `json:"irq"`
	Priority int    `json:"priority"`
	Note     string `json:"note"`
}

type JLCDMAAlloc struct {
	Peripheral string `json:"peripheral"`
	Request    string `json:"request"`
	Channel    string `json:"channel"`
	Enabled    bool   `json:"enabled"`
	Note       string `json:"note"`
}

type JLCTask struct {
	Name       string `json:"name"`
	Priority   int    `json:"priority"`
	PeriodMs   int    `json:"periodMs"`
	StackWords int    `json:"stackWords"`
	Note       string `json:"note"`
}

type JLCHardwarePlan struct {
	ProjectName string           `json:"projectName"`
	SourceChip  string           `json:"sourceChip"`
	SourceRef   string           `json:"sourceRef"`
	Format      string           `json:"format"`
	Components  int              `json:"components"`
	Nets        int              `json:"nets"`
	Clocks      JLCClockPlan     `json:"clocks"`
	PinMux      []JLCPinMuxEntry `json:"pinMux"`
	IRQs        []JLCIRQAlloc    `json:"irqs"`
	DMAs        []JLCDMAAlloc    `json:"dmas"`
	Tasks       []JLCTask        `json:"tasks"`
	Drivers     []string         `json:"drivers"`
	Conflicts   []string         `json:"conflicts,omitempty"`
	Warnings    []string         `json:"warnings,omitempty"`
	SourceNotes []string         `json:"sourceNotes,omitempty"`
}

type JLCAnalysisConflict struct {
	Level  string `json:"level"`
	Area   string `json:"area"`
	Detail string `json:"detail"`
}

type JLCHardwareMigration struct {
	SourceChip   string                `json:"sourceChip"`
	TargetChip   string                `json:"targetChip"`
	Status       string                `json:"status"` // none / patch-ready / review / blocked
	TargetKnown  bool                  `json:"targetKnown"`
	Affected     []string              `json:"affected"`
	Conflicts    []JLCAnalysisConflict `json:"conflicts,omitempty"`
	Patches      []string              `json:"patches"`
	Checklist    []string              `json:"checklist"`
	Summary      string                `json:"summary"`
	TargetFamily string                `json:"targetFamily,omitempty"`
	TargetArch   string                `json:"targetArch,omitempty"`
	TargetPkg    string                `json:"targetPackage,omitempty"`
}

type jlcChipProfile struct {
	Name             string
	Family           string
	Arch             string
	Toolchain        string
	Package          string
	PinMapKey        string
	DefaultSysclkHz  int
	MaxSysclkHz      int
	ClockSource      string
	FlashWaitStates  int // -1 = 按目标手册重算
	RTOSPort         string
	IRQFamily        string
	DMAFamily        string
	ClockNote        string
	MigrationWarning string
}

var jlcChipProfiles = map[string]jlcChipProfile{
	"STM32F103C8T6": {
		Name: "STM32F103C8T6", Family: "STM32F1", Arch: "Arm Cortex-M3", Toolchain: "arm-none-eabi-gcc",
		Package: "LQFP48", PinMapKey: "lqfp48-f103", DefaultSysclkHz: 72000000, MaxSysclkHz: 72000000,
		ClockSource: "HSE+PLL", FlashWaitStates: 2, RTOSPort: "ARM_CM3", IRQFamily: "stm32f1", DMAFamily: "stm32f1",
	},
	"GD32F103C8T6": {
		Name: "GD32F103C8T6", Family: "GD32F1", Arch: "Arm Cortex-M3", Toolchain: "arm-none-eabi-gcc",
		Package: "LQFP48", PinMapKey: "lqfp48-f103", DefaultSysclkHz: 72000000, MaxSysclkHz: 108000000,
		ClockSource: "HSE+PLL", FlashWaitStates: -1, RTOSPort: "ARM_CM3", IRQFamily: "gd32f1", DMAFamily: "gd32f1",
		ClockNote: "建议先保持 72MHz 以沿用原外设时序，再按 GD32F103 手册评估提升到 108MHz 后的 Flash 等待周期与分频",
	},
	"CH32V303CBT6": {
		Name: "CH32V303CBT6", Family: "CH32V3", Arch: "RISC-V QingKe V4F", Toolchain: "riscv-none-embed-gcc",
		Package: "LQFP48", PinMapKey: "lqfp48-f103", DefaultSysclkHz: 72000000, MaxSysclkHz: 144000000,
		ClockSource: "HSE+PLL", FlashWaitStates: -1, RTOSPort: "RISC-V QingKe V4F 移植层", IRQFamily: "ch32v", DMAFamily: "ch32v",
		ClockNote:        "建议先保持 72MHz 以沿用原外设时序，再按 CH32V303 时钟树评估提升到 144MHz 后的 Flash 等待周期与分频",
		MigrationWarning: "跨架构迁移：启动文件、链接脚本、中断向量表、RTOS 移植层和调试工具链都需要替换为 CH32V303 / RISC-V 版本，原 ARM CMSIS 或 NVIC 内联汇编需重写",
	},
	"STM32F407VET6": {
		Name: "STM32F407VET6", Family: "STM32F4", Arch: "Arm Cortex-M4F", Toolchain: "arm-none-eabi-gcc",
		Package: "LQFP100", PinMapKey: "lqfp100-f407", DefaultSysclkHz: 168000000, MaxSysclkHz: 168000000,
		ClockSource: "HSE+PLL", FlashWaitStates: -1, RTOSPort: "ARM_CM4F", IRQFamily: "stm32f4", DMAFamily: "stm32f4",
		ClockNote:        "目标为 LQFP100 封装且主频/APB 分频与 STM32F1 不同，必须按 STM32F407 数据手册重新分配引脚与时钟",
		MigrationWarning: "引脚封装不同，不能自动沿用原 LQFP48 引脚分配，需要按 STM32F407VET6 引脚定义逐项重映射",
	},
}

func jlcLookupChipProfile(chip string) (jlcChipProfile, bool) {
	name := strings.ToUpper(strings.TrimSpace(chip))
	if p, ok := jlcChipProfiles[name]; ok {
		return p, true
	}
	return jlcChipProfile{}, false
}

func jlcGenericChipProfile(chip string) jlcChipProfile {
	name := strings.ToUpper(strings.TrimSpace(chip))
	if name == "" {
		name = "UNKNOWN"
	}
	return jlcChipProfile{
		Name: name, Family: "generic", Arch: "unknown", Toolchain: "待确认", Package: "unknown",
		PinMapKey: "unknown:" + name, DefaultSysclkHz: 72000000, MaxSysclkHz: 72000000,
		ClockSource: "HSE+PLL", FlashWaitStates: -1, RTOSPort: "待确认", IRQFamily: "generic", DMAFamily: "generic",
	}
}

func jlcSourceProfile(chip string) jlcChipProfile {
	if p, ok := jlcLookupChipProfile(chip); ok {
		return p
	}
	return jlcGenericChipProfile(chip)
}

func jlcFormatMHz(hz int) string {
	if hz <= 0 {
		return "未配置"
	}
	if hz%1000000 == 0 {
		return fmt.Sprintf("%d MHz", hz/1000000)
	}
	return fmt.Sprintf("%.3f MHz", float64(hz)/1000000)
}

func jlcNormalizeParamName(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func jlcIsUSART(periph string) bool {
	up := strings.ToUpper(strings.TrimSpace(periph))
	return strings.HasPrefix(up, "USART") || strings.HasPrefix(up, "UART")
}

func jlcIsI2C(periph string) bool {
	return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(periph)), "I2C")
}

func jlcIsADC(periph string) bool {
	return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(periph)), "ADC")
}

func jlcPinSortKey(pin string) (string, int) {
	pin = strings.ToUpper(strings.TrimSpace(pin))
	if len(pin) >= 3 && pin[0] == 'P' {
		if n, err := strconv.Atoi(pin[2:]); err == nil {
			return pin[:2], n
		}
	}
	return pin, 0
}

func jlcBlockPin(b *Block, key string) string {
	if b == nil || b.Params == nil {
		return ""
	}
	return strings.ToUpper(strings.TrimSpace(b.Params[key]))
}

func jlcComponentDriverName(compID, model string) string {
	id := jlcNormalizeParamName(compID)
	switch id {
	case "dht":
		if model == "" {
			model = "DHT11"
		}
		return "DHT 温湿度驱动 (" + model + ")"
	case "mq_gas":
		if model == "" {
			model = "MQ"
		}
		return "MQ 气体传感器 ADC 驱动 (" + model + ")"
	case "flame":
		return "火焰传感器 ADC 驱动 (YG1006)"
	case "pir":
		return "HC-SR501 人体感应驱动"
	case "relay":
		return "继电器 GPIO 驱动"
	case "buzzer":
		return "蜂鸣器 GPIO 驱动"
	case "esp8266":
		return "ESP8266 WiFi AT 模组驱动"
	case "esp32_at":
		return "ESP32 WiFi AT 模组驱动"
	case "led":
		return "LED GPIO 驱动"
	default:
		if id == "" {
			return "外设驱动"
		}
		return "外设驱动 (" + id + ")"
	}
}

func jlcDeriveClockPlan(profile jlcChipProfile, sourceOverride string, sysclkOverride int) (JLCClockPlan, []string) {
	source := profile.ClockSource
	if source == "" {
		source = "HSE+PLL"
	}
	if s := strings.TrimSpace(sourceOverride); s != "" {
		source = s
	}
	sysclk := profile.DefaultSysclkHz
	if sysclk <= 0 {
		sysclk = 72000000
	}
	if sysclkOverride > 0 {
		sysclk = sysclkOverride
	}
	clk := JLCClockPlan{
		Source: source, SYSCLKHz: sysclk, AHBHz: sysclk,
		APB1Hz: sysclk / 2, APB2Hz: sysclk, FlashWaitStates: profile.FlashWaitStates,
	}
	if profile.Family == "STM32F4" {
		clk.AHBHz = sysclk
		clk.APB1Hz = sysclk / 4
		clk.APB2Hz = sysclk / 2
		clk.ADCHz = clk.APB2Hz / 4
	} else {
		clk.ADCHz = clk.APB2Hz / 6
	}
	var warnings []string
	if profile.MaxSysclkHz > 0 && sysclk > profile.MaxSysclkHz {
		warnings = append(warnings, fmt.Sprintf("SYSCLK %s 超过内置芯片档案上限 %s，请核对时钟配置", jlcFormatMHz(sysclk), jlcFormatMHz(profile.MaxSysclkHz)))
	}
	if profile.FlashWaitStates < 0 {
		warnings = append(warnings, "目标芯片 Flash 等待周期未内置，需按目标芯片数据手册与供电电压重算")
	}
	return clk, warnings
}

func jlcIRQSpecs(peripheral, irqFamily string) ([]JLCIRQAlloc, bool) {
	up := strings.ToUpper(strings.TrimSpace(peripheral))
	prio := 5
	switch {
	case strings.HasPrefix(up, "USART") || strings.HasPrefix(up, "UART"):
		irq := up + "_IRQn"
		return []JLCIRQAlloc{{Source: up, IRQ: irq, Priority: prio, Note: "串口收发中断"}}, true
	case strings.HasPrefix(up, "I2C"):
		return []JLCIRQAlloc{
			{Source: up, IRQ: up + "_EV_IRQn", Priority: 6, Note: "I2C 事件中断"},
			{Source: up, IRQ: up + "_ER_IRQn", Priority: 6, Note: "I2C 错误中断"},
		}, true
	case strings.HasPrefix(up, "ADC"):
		irq := "ADC1_2_IRQn"
		if strings.HasPrefix(up, "ADC3") {
			irq = "ADC3_IRQn"
		}
		return []JLCIRQAlloc{{Source: up, IRQ: irq, Priority: 4, Note: "ADC 转换完成中断"}}, true
	}
	return nil, false
}

func jlcEXTIForPin(pin string) (string, bool) {
	_, n := jlcPinSortKey(pin)
	if n < 0 || n > 15 {
		return "", false
	}
	switch {
	case n <= 4:
		return fmt.Sprintf("EXTI%d_IRQn", n), true
	case n <= 9:
		return "EXTI9_5_IRQn", true
	default:
		return "EXTI15_10_IRQn", true
	}
}

func jlcDMASpecs(peripheral, dmaFamily string) []JLCDMAAlloc {
	up := strings.ToUpper(strings.TrimSpace(peripheral))
	channel := func(name string) string {
		if dmaFamily == "stm32f1" || dmaFamily == "gd32f1" {
			return "DMA1 " + name
		}
		return "待按目标芯片 DMA 控制器映射"
	}
	mk := func(req, ch string) JLCDMAAlloc {
		return JLCDMAAlloc{Peripheral: up, Request: req, Channel: ch, Enabled: false, Note: "保留分配建议；当前生成代码默认轮询/中断，启用 DMA 时按此通道配置"}
	}
	switch up {
	case "USART1":
		return []JLCDMAAlloc{mk("TX", channel("Channel 4")), mk("RX", channel("Channel 5"))}
	case "USART2":
		return []JLCDMAAlloc{mk("TX", channel("Channel 7")), mk("RX", channel("Channel 6"))}
	case "USART3":
		return []JLCDMAAlloc{mk("TX", channel("Channel 2")), mk("RX", channel("Channel 3"))}
	case "I2C1":
		return []JLCDMAAlloc{mk("TX", channel("Channel 6")), mk("RX", channel("Channel 7"))}
	case "I2C2":
		return []JLCDMAAlloc{mk("TX", channel("Channel 4")), mk("RX", channel("Channel 5"))}
	case "ADC1":
		return []JLCDMAAlloc{mk("ADC1", channel("Channel 1"))}
	case "ADC2":
		return []JLCDMAAlloc{mk("ADC2", channel("Channel 2"))}
	}
	return nil
}

var jlcTaskCreateRe = regexp.MustCompile(`xTaskCreate\s*\(\s*[^,]+,\s*"([^"]+)"\s*,\s*(\d+)\s*,\s*[^,]+,\s*(\d+)\s*,`)

// BuildJLCHardwarePlan 根据解析结果和生成后的初始化积木汇总硬件资源规划。
func BuildJLCHardwarePlan(doc *JLCEDAProject, proj *Project) *JLCHardwarePlan {
	plan := &JLCHardwarePlan{}
	if doc != nil {
		plan.ProjectName = doc.Name
		plan.SourceRef = doc.MCURef
		plan.Format = doc.Format
		plan.Components = len(doc.Components)
		plan.Nets = len(doc.Nets)
		plan.SourceNotes = append(plan.SourceNotes, doc.Notes...)
	}
	if proj != nil {
		plan.SourceChip = strings.ToUpper(strings.TrimSpace(proj.Chip))
		if strings.TrimSpace(plan.ProjectName) == "" {
			plan.ProjectName = proj.Name
		}
	} else if doc != nil {
		plan.SourceChip = strings.ToUpper(strings.TrimSpace(doc.MCUChip))
	}
	if plan.SourceChip == "" {
		plan.SourceChip = DefaultChipName
	}
	profile := jlcSourceProfile(plan.SourceChip)

	// MCU 引脚 -> 网络名，用于让资源表能追溯到原理图网络。
	mcuPinNet := map[string]string{}
	if doc != nil {
		for _, c := range doc.Components {
			for _, pin := range c.Pins {
				gpio := jlcGPIOPinName(pin.Name)
				if gpio == "" || pin.Net == "" || jlcPinLooksPowerOrNoise(pin.Net) {
					continue
				}
				if _, exists := mcuPinNet[gpio]; !exists {
					mcuPinNet[gpio] = strings.TrimSpace(pin.Net)
				}
			}
		}
	}

	seenPin := map[string]JLCPinMuxEntry{}
	driverSeen := map[string]bool{}
	peripheralOrder := make([]string, 0, 8)
	peripheralSeen := map[string]bool{}
	driverOrder := make([]string, 0, 8)
	irqOverride := map[string]int{}
	keyPins := make([]string, 0, 8)
	clockSource := ""
	clockSysclk := 0

	addDriver := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || driverSeen[name] {
			return
		}
		driverSeen[name] = true
		driverOrder = append(driverOrder, name)
	}
	addPeripheral := func(p string) {
		p = strings.ToUpper(strings.TrimSpace(p))
		if p == "" || peripheralSeen[p] {
			return
		}
		peripheralSeen[p] = true
		peripheralOrder = append(peripheralOrder, p)
	}
	addPin := func(pin, signal, peripheral, component, af string) {
		pin = strings.ToUpper(strings.TrimSpace(pin))
		if pin == "" || pin == "-" || pin == "NONE" {
			return
		}
		e := JLCPinMuxEntry{
			Pin: pin, Signal: strings.ToUpper(strings.TrimSpace(signal)),
			Peripheral: strings.ToUpper(strings.TrimSpace(peripheral)), AF: strings.TrimSpace(af),
			Net: mcuPinNet[pin], Component: strings.TrimSpace(component),
		}
		if e.Net == "" {
			e.Net = "-"
		}
		if e.Component == "" {
			e.Component = "-"
		}
		if e.AF == "" {
			e.AF = "GPIO"
		}
		if old, exists := seenPin[pin]; exists {
			if old.Signal != e.Signal || old.Peripheral != e.Peripheral {
				plan.Conflicts = append(plan.Conflicts, fmt.Sprintf("引脚冲突：%s 同时分配给 %s/%s 与 %s/%s", pin, old.Peripheral, old.Signal, e.Peripheral, e.Signal))
			}
			return
		}
		seenPin[pin] = e
		plan.PinMux = append(plan.PinMux, e)
		addPeripheral(e.Peripheral)
	}

	if proj != nil {
		for _, r := range proj.Routines {
			if r == nil {
				continue
			}
			for _, b := range r.Blocks {
				if b == nil || b.Disabled || b.Params == nil {
					continue
				}
				switch b.Type {
				case "cfg.clock":
					if s := strings.TrimSpace(b.Params["source"]); s != "" {
						clockSource = s
					}
					if n, err := strconv.Atoi(strings.TrimSpace(b.Params["sysclk"])); err == nil && n > 0 {
						clockSysclk = n
					}
				case "cfg.pinmux":
					pin := jlcBlockPin(b, "pin")
					if pin != "" && pin != "-" {
						if old, ok := seenPin[pin]; ok {
							old.AF = strings.TrimSpace(b.Params["af"])
							seenPin[pin] = old
							for i := range plan.PinMux {
								if plan.PinMux[i].Pin == pin {
									plan.PinMux[i].AF = old.AF
								}
							}
						} else {
							addPin(pin, "PINMUX", "CFG", b.Label, b.Params["af"])
						}
					}
				case "cfg.nvic":
					irq := strings.ToUpper(strings.TrimSpace(b.Params["irq"]))
					if irq != "" {
						prio, _ := strconv.Atoi(strings.TrimSpace(b.Params["preempt"]))
						irqOverride[irq] = prio
					}
				case "uart.init":
					inst := strings.ToUpper(strings.TrimSpace(b.Params["instance"]))
					if inst == "" {
						inst = "USART1"
					}
					addPin(b.Params["tx"], "UART_TX", inst, b.Label, "默认复用/按芯片 AF 表核对")
					addPin(b.Params["rx"], "UART_RX", inst, b.Label, "默认复用/按芯片 AF 表核对")
					addDriver("BSP 串口驱动 (" + inst + ")")
					addPeripheral(inst)
				case "oled.init":
					bus := strings.ToUpper(strings.TrimSpace(b.Params["bus"]))
					if bus == "" {
						bus = "I2C1"
					}
					addPin(b.Params["scl"], "I2C_SCL", bus, b.Label, "默认复用/按芯片 AF 表核对")
					addPin(b.Params["sda"], "I2C_SDA", bus, b.Label, "默认复用/按芯片 AF 表核对")
					addDriver("OLED 显示驱动 (" + bus + ")")
					addPeripheral(bus)
				case "key.init":
					pin := jlcBlockPin(b, "pin")
					if pin != "" && pin != "-" {
						addPin(pin, "GPIO_KEY", "GPIO_EXTI", b.Label, "GPIO 输入/上拉")
						keyPins = append(keyPins, pin)
					}
					addDriver("按键驱动 (GPIO 消抖/EXTI)")
				case "gpio.init":
					mode := strings.ToLower(strings.TrimSpace(b.Params["mode"]))
					sig := "GPIO_OUT"
					if strings.Contains(mode, "输入") || strings.Contains(strings.ToLower(mode), "input") {
						sig = "GPIO_IN"
					}
					addPin(b.Params["pin"], sig, "GPIO", b.Label, "GPIO")
					addDriver("GPIO 驱动")
				case "component.init":
					compID := jlcNormalizeParamName(b.Params["component"])
					model := strings.TrimSpace(b.Params["model"])
					bus := strings.ToUpper(strings.TrimSpace(b.Params["bus"]))
					pin := jlcBlockPin(b, "pin")
					switch {
					case jlcIsADC(bus):
						addPin(pin, "ADC_IN", bus, b.Label, "模拟输入")
						addPeripheral(bus)
					case jlcIsUSART(bus):
						addPeripheral(bus)
					case jlcIsI2C(bus):
						addPeripheral(bus)
					case bus == "GPIO" || bus == "":
						if pin != "" && pin != "-" {
							sig := "GPIO"
							if compID == "dht" || compID == "pir" || compID == "flame" {
								sig = "GPIO_IN"
							}
							addPin(pin, sig, "GPIO", b.Label, "GPIO")
						}
					}
					if compID == "relay" || compID == "buzzer" || compID == "led" {
						addDriver("GPIO 输出驱动 (" + compID + ")")
					} else {
						addDriver(jlcComponentDriverName(compID, model))
					}
				}
			}
		}
	}

	// 按键 EXTI 中断（去重）。
	pendingIRQ := map[string]JLCIRQAlloc{}
	addIRQ := func(a JLCIRQAlloc) {
		if a.IRQ == "" {
			return
		}
		if _, exists := pendingIRQ[a.IRQ]; exists {
			return
		}
		if p, ok := irqOverride[strings.ToUpper(a.IRQ)]; ok {
			a.Priority = p
		}
		pendingIRQ[a.IRQ] = a
	}
	for _, p := range peripheralOrder {
		if specs, ok := jlcIRQSpecs(p, profile.IRQFamily); ok {
			for _, a := range specs {
				addIRQ(a)
			}
		}
	}
	for _, pin := range keyPins {
		if irq, ok := jlcEXTIForPin(pin); ok {
			addIRQ(JLCIRQAlloc{Source: "按键 " + pin, IRQ: irq, Priority: 2, Note: "按键外部中断（可按轮询方案简化）"})
		}
	}
	irqNames := make([]string, 0, len(pendingIRQ))
	for n := range pendingIRQ {
		irqNames = append(irqNames, n)
	}
	sort.Strings(irqNames)
	for _, n := range irqNames {
		plan.IRQs = append(plan.IRQs, pendingIRQ[n])
	}

	// DMA 分配建议（当前默认不启用 DMA，仅保留资源规划）。
	seenDMA := map[string]bool{}
	for _, p := range peripheralOrder {
		for _, d := range jlcDMASpecs(p, profile.DMAFamily) {
			key := d.Peripheral + ":" + d.Request + ":" + d.Channel
			if seenDMA[key] {
				continue
			}
			seenDMA[key] = true
			plan.DMAs = append(plan.DMAs, d)
		}
	}

	sort.Slice(plan.PinMux, func(i, j int) bool {
		pi, ni := jlcPinSortKey(plan.PinMux[i].Pin)
		pj, nj := jlcPinSortKey(plan.PinMux[j].Pin)
		if pi != pj {
			return pi < pj
		}
		return ni < nj
	})
	plan.Drivers = driverOrder

	clk, clockWarnings := jlcDeriveClockPlan(profile, clockSource, clockSysclk)
	plan.Clocks = clk
	plan.Warnings = append(plan.Warnings, clockWarnings...)
	if len(plan.Conflicts) > 0 {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("检测到 %d 个引脚分配冲突，请先修复后再生成固件", len(plan.Conflicts)))
	}

	// RTOS 任务：优先读取自定义代码中的 xTaskCreate；没有则记录主循环节拍。
	plan.Tasks = jlcExtractTasks(proj)
	if len(plan.Tasks) == 0 {
		plan.Tasks = append(plan.Tasks, JLCTask{Name: "main", Priority: 0, PeriodMs: jlcMainLoopPeriodMs(proj), Note: "裸机主循环（未检测到 xTaskCreate）"})
	}
	sort.Strings(plan.Warnings)
	return plan
}

func jlcExtractTasks(proj *Project) []JLCTask {
	if proj == nil {
		return nil
	}
	var sources []string
	if strings.TrimSpace(proj.BusinessCode) != "" {
		sources = append(sources, proj.BusinessCode)
	}
	for _, r := range proj.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Params == nil {
				continue
			}
			if b.Type == "code.custom" {
				if code := strings.TrimSpace(b.Params["code"]); code != "" {
					sources = append(sources, code)
				}
			}
		}
	}
	seen := map[string]bool{}
	var tasks []JLCTask
	for _, src := range sources {
		for _, m := range jlcTaskCreateRe.FindAllStringSubmatch(src, -1) {
			name := strings.TrimSpace(m[1])
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			stack, _ := strconv.Atoi(m[2])
			prio, _ := strconv.Atoi(m[3])
			tasks = append(tasks, JLCTask{Name: name, Priority: prio, StackWords: stack, PeriodMs: 0, Note: "周期由任务内 vTaskDelay / 定时器决定，需在迁移后核对"})
		}
	}
	return tasks
}

func jlcMainLoopPeriodMs(proj *Project) int {
	if proj == nil {
		return 0
	}
	period := 0
	for _, r := range proj.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Disabled || b.Type != "flow.delay" || b.Params == nil {
				continue
			}
			ms, err := strconv.Atoi(strings.TrimSpace(b.Params["ms"]))
			if err == nil && ms > period {
				period = ms
			}
		}
	}
	return period
}

func jlcPatchPair(oldLine, newLine, note string) string {
	var b strings.Builder
	b.WriteString("- ")
	b.WriteString(oldLine)
	b.WriteString("\n+ ")
	b.WriteString(newLine)
	if note != "" {
		b.WriteString("  // ")
		b.WriteString(note)
	}
	return b.String()
}

// AnalyzeJLCHardwareMigration 对比源芯片与目标芯片档案，输出受影响项、冲突、
// 迁移补丁和回归清单。targetChip 为空或等于源芯片时只输出基线检查。
func AnalyzeJLCHardwareMigration(plan *JLCHardwarePlan, targetChip string) *JLCHardwareMigration {
	out := &JLCHardwareMigration{Status: "none"}
	if plan == nil {
		out.Status = "blocked"
		out.Conflicts = []JLCAnalysisConflict{{Level: "error", Area: "input", Detail: "缺少硬件资源规划，无法分析迁移"}}
		return out
	}
	srcName := strings.ToUpper(strings.TrimSpace(plan.SourceChip))
	targetName := strings.ToUpper(strings.TrimSpace(targetChip))
	if targetName == "" {
		targetName = srcName
	}
	out.SourceChip = srcName
	out.TargetChip = targetName
	src := jlcSourceProfile(srcName)
	out.Checklist = jlcRegressionChecklist(plan, src, targetName)

	if targetName == srcName {
		out.TargetKnown = true
		out.TargetFamily = src.Family
		out.TargetArch = src.Arch
		out.TargetPkg = src.Package
		out.Summary = "目标芯片与源芯片一致，无需迁移；可执行基线回归清单检查当前工程。"
		out.Affected = []string{"无（同一芯片）"}
		out.Patches = []string{"- chip = \"" + srcName + "\"\n+ chip = \"" + srcName + "\"  // 保持当前芯片，无需迁移补丁"}
		return out
	}

	dst, known := jlcLookupChipProfile(targetName)
	out.TargetKnown = known
	if !known {
		out.Status = "blocked"
		out.Summary = "目标芯片不在内置迁移档案中，无法保证自动迁移；请先补充目标芯片的数据手册档案。"
		out.Conflicts = append(out.Conflicts, JLCAnalysisConflict{Level: "error", Area: "芯片档案", Detail: fmt.Sprintf("未找到 %s 的时钟树、引脚复用、中断/DMA 与 RTOS 移植档案", targetName)})
		out.Affected = append(out.Affected, fmt.Sprintf("目标芯片 %s 的时钟树、引脚复用、中断/DMA 与 RTOS 任务时序均需人工核对", targetName))
		out.Patches = append(out.Patches, jlcPatchPair("chip = \""+srcName+"\"", "chip = \""+targetName+"\"", "需先补充目标芯片档案"))
		return out
	}
	out.TargetFamily = dst.Family
	out.TargetArch = dst.Arch
	out.TargetPkg = dst.Package

	// 基线自身的引脚冲突在迁移前就必须解决。
	for _, c := range plan.Conflicts {
		out.Conflicts = append(out.Conflicts, JLCAnalysisConflict{Level: "error", Area: "基线引脚分配", Detail: c})
	}

	pinMapCompatible := src.PinMapKey != "" && src.PinMapKey == dst.PinMapKey
	archSame := src.Arch == dst.Arch
	toolchainSame := src.Toolchain == dst.Toolchain
	rtosPortSame := src.RTOSPort == dst.RTOSPort
	if !pinMapCompatible {
		out.Status = "blocked"
		if len(out.Conflicts) == 0 || out.Conflicts[0].Area != "封装/引脚映射" {
			out.Conflicts = append([]JLCAnalysisConflict{{Level: "error", Area: "封装/引脚映射", Detail: fmt.Sprintf("%s（%s）与 %s（%s）封装/引脚映射不兼容，共 %d 个已分配引脚需要重新映射", srcName, src.Package, targetName, dst.Package, len(plan.PinMux))}}, out.Conflicts...)
		}
	} else if archSame && toolchainSame && rtosPortSame && len(out.Conflicts) == 0 {
		out.Status = "patch-ready"
	} else {
		out.Status = "review"
	}
	if dst.MigrationWarning != "" {
		level := "warn"
		if out.Status == "blocked" {
			level = "error"
		}
		out.Conflicts = append(out.Conflicts, JLCAnalysisConflict{Level: level, Area: "架构/移植", Detail: dst.MigrationWarning})
	}

	// 受影响项。
	if pinMapCompatible {
		out.Affected = append(out.Affected, fmt.Sprintf("引脚复用：%s 与 %s 同属 %s 引脚映射，可保留 %d 个引脚；AF/重映射编号必须按目标芯片手册重新生成并核对", src.Package, dst.Package, src.PinMapKey, len(plan.PinMux)))
	} else {
		out.Affected = append(out.Affected, fmt.Sprintf("引脚复用：%s（%s）→ %s（%s），%d 个引脚全部需要重新分配", src.Package, srcPackageShort(src), dst.Package, targetName, len(plan.PinMux)))
	}
	out.Affected = append(out.Affected, fmt.Sprintf("时钟树：%s / SYSCLK %s → %s / 建议 %s（上限 %s），HSE/PLL 分频、AHB/APB 分频与 Flash 等待周期需重算", src.ClockSource, jlcFormatMHz(plan.Clocks.SYSCLKHz), dst.ClockSource, jlcFormatMHz(dst.DefaultSysclkHz), jlcFormatMHz(dst.MaxSysclkHz)))
	out.Affected = append(out.Affected, fmt.Sprintf("Flash 等待周期：源 %s → 目标 %s", jlcFlashWaitText(plan.Clocks.FlashWaitStates), jlcFlashWaitText(dst.FlashWaitStates)))
	if !archSame || !toolchainSame {
		out.Affected = append(out.Affected, fmt.Sprintf("CPU 架构与工具链：%s / %s → %s / %s，启动文件、链接脚本、系统初始化和编译参数需替换", src.Arch, src.Toolchain, dst.Arch, dst.Toolchain))
	} else {
		out.Affected = append(out.Affected, fmt.Sprintf("BSP 与平台库：%s 平台库/启动文件/系统初始化需替换为 %s 对应版本并重新生成", src.Family, dst.Family))
	}
	if src.IRQFamily != dst.IRQFamily {
		out.Affected = append(out.Affected, fmt.Sprintf("中断向量表：%s 中断命名/向量序号 → %s，共 %d 个中断分配需要重新映射", src.IRQFamily, dst.IRQFamily, len(plan.IRQs)))
	} else {
		out.Affected = append(out.Affected, "中断向量表：中断命名体系一致，但仍需核对目标芯片向量表与优先级分组")
	}
	if src.DMAFamily != dst.DMAFamily {
		out.Affected = append(out.Affected, fmt.Sprintf("DMA 分配：%s DMA 控制器/通道 → %s，%d 条 DMA 资源建议需要重新映射", src.DMAFamily, dst.DMAFamily, len(plan.DMAs)))
	} else {
		out.Affected = append(out.Affected, fmt.Sprintf("DMA 分配：%d 条资源建议需核对目标芯片请求映射", len(plan.DMAs)))
	}
	if !rtosPortSame {
		out.Affected = append(out.Affected, fmt.Sprintf("RTOS 任务时序：%s → %s；任务栈、tick、优先级和阻塞延时需要重新标定", src.RTOSPort, dst.RTOSPort))
	} else {
		out.Affected = append(out.Affected, "RTOS 任务时序：移植层同架构，但任务周期/延时依赖的新主频需重新标定")
	}
	out.Affected = append(out.Affected, fmt.Sprintf("外设驱动时序：%d 个 UART/I2C/ADC 等外设的波特率、SCL 频率、采样时间与超时阈值需按新主频重算", len(plan.PinMux)))

	// 迁移补丁。
	out.Patches = append(out.Patches,
		jlcPatchPair("chip = \""+srcName+"\"", "chip = \""+targetName+"\"", "切换目标芯片"),
		jlcPatchPair("toolchain = \""+src.Toolchain+"\"", "toolchain = \""+dst.Toolchain+"\"", "目标工具链"),
		jlcPatchPair("clock.source = \""+plan.Clocks.Source+"\"; clock.sysclk = "+strconv.Itoa(plan.Clocks.SYSCLKHz), "clock.source = \""+dst.ClockSource+"\"; clock.sysclk = "+strconv.Itoa(dst.DefaultSysclkHz), dst.ClockNote),
		jlcPatchPair("flash.wait_states = "+jlcFlashWaitText(plan.Clocks.FlashWaitStates), "flash.wait_states = "+jlcFlashWaitText(dst.FlashWaitStates), "按目标芯片手册重算"),
	)
	if pinMapCompatible {
		out.Patches = append(out.Patches, jlcPatchPair("pinmux = 由 "+srcName+" AF 表生成", "pinmux = 由 "+targetName+" AF 表重新生成，保留 "+strconv.Itoa(len(plan.PinMux))+" 个引脚编号", "逐项核对复用功能"))
	} else {
		count := 0
		for _, p := range plan.PinMux {
			if count >= 24 {
				out.Patches = append(out.Patches, "- // 其余引脚按目标封装继续重映射")
				break
			}
			out.Patches = append(out.Patches, jlcPatchPair("pinmux["+p.Pin+"] = "+p.Signal+" ("+p.Peripheral+")", "pinmux[?] = "+p.Signal+" ("+p.Peripheral+")", "在 "+dst.Package+" 上重新选择引脚并更新网络"))
			count++
		}
	}
	out.Patches = append(out.Patches,
		jlcPatchPair("bsp = \""+src.Family+"\"", "bsp = \""+dst.Family+"\"", "重新生成时钟/引脚/外设初始化"),
		jlcPatchPair("irq_table = \""+src.IRQFamily+"\"", "irq_table = \""+dst.IRQFamily+"\"", "按目标向量表重排中断"),
		jlcPatchPair("dma_map = \""+src.DMAFamily+"\"", "dma_map = \""+dst.DMAFamily+"\"", "按目标 DMA 控制器重排请求/通道"),
		jlcPatchPair("rtos_port = \""+src.RTOSPort+"\"", "rtos_port = \""+dst.RTOSPort+"\"", "重新标定 tick、任务栈与优先级"),
	)

	// 目标特有回归项。
	if !archSame || !toolchainSame {
		out.Checklist = append([]string{fmt.Sprintf("目标工具链 %s 编译通过，0 error；核对启动文件、链接脚本与向量表", dst.Toolchain)}, out.Checklist...)
	}
	if !rtosPortSame {
		out.Checklist = append(out.Checklist, "RTOS：替换移植层后核对任务创建、优先级、tick、阻塞延时和栈溢出")
	}
	if !pinMapCompatible {
		out.Checklist = append(out.Checklist, fmt.Sprintf("按 %s 数据手册完成全部引脚重映射，并再次运行引脚冲突检查", targetName))
	}

	switch out.Status {
	case "patch-ready":
		out.Summary = "封装与 CPU 架构兼容，可自动生成迁移补丁；仍需按回归清单完成编译、静态检查和软硬件在环验证。"
	case "review":
		out.Summary = "引脚封装兼容，但存在架构/工具链/中断/DMA/RTOS 移植差异，需要人工复核迁移补丁并完成回归清单。"
	case "blocked":
		out.Summary = "存在硬冲突或缺少目标芯片档案，不能直接自动迁移；请先修复冲突或补充目标芯片资料。"
	}
	return out
}

func srcPackageShort(p jlcChipProfile) string {
	if p.Family != "" {
		return p.Family
	}
	return p.Package
}

func jlcFlashWaitText(v int) string {
	if v < 0 {
		return "按手册重算"
	}
	return fmt.Sprintf("%d WS", v)
}

func jlcRegressionChecklist(plan *JLCHardwarePlan, src jlcChipProfile, target string) []string {
	items := []string{
		"自动编译：使用目标工具链重新导出并编译，0 error，检查关键 warning",
		"静态检查：重新运行引脚占用冲突、未接线网络、重复分配检查",
		fmt.Sprintf("时钟树：核对 HSE/PLL、SYSCLK、AHB/APB 分频和 Flash 等待周期（目标 %s）", target),
	}
	seenUART := map[string]bool{}
	seenI2C := map[string]bool{}
	seenADC := map[string]bool{}
	seenGPIO := false
	if plan != nil {
		for _, p := range plan.PinMux {
			switch {
			case jlcIsUSART(p.Peripheral) && !seenUART[p.Peripheral]:
				seenUART[p.Peripheral] = true
				items = append(items, fmt.Sprintf("串口 %s：核对波特率误差（建议 <2%%）、TX/RX 收发与超时重试", p.Peripheral))
			case jlcIsI2C(p.Peripheral) && !seenI2C[p.Peripheral]:
				seenI2C[p.Peripheral] = true
				items = append(items, fmt.Sprintf("I2C %s：核对 SCL 频率、上拉电阻、从机地址与 ACK", p.Peripheral))
			case jlcIsADC(p.Peripheral) && !seenADC[p.Peripheral]:
				seenADC[p.Peripheral] = true
				items = append(items, fmt.Sprintf("ADC %s：核对采样时钟上限、采样时间、参考电压与转换值", p.Peripheral))
			case strings.HasPrefix(p.Peripheral, "GPIO"):
				seenGPIO = true
			}
		}
	}
	if seenGPIO {
		items = append(items, "GPIO：核对上电默认电平、按键上拉/消抖、继电器与蜂鸣器动作时序")
	}
	if plan != nil && len(plan.IRQs) > 0 {
		items = append(items, fmt.Sprintf("中断：核对 %d 个中断的向量号、抢占/子优先级与临界区延迟", len(plan.IRQs)))
	}
	if plan != nil && len(plan.DMAs) > 0 {
		items = append(items, fmt.Sprintf("DMA：如启用 %d 条 DMA 建议，核对请求映射、通道冲突与传输完成中断", len(plan.DMAs)))
	}
	items = append(items, "RTOS：如有任务，核对 tick、任务优先级、周期/阻塞延时和栈使用")
	items = append(items, "软硬件在环：串口回环、传感器读数、继电器/蜂鸣器动作、断线/超时故障自恢复")
	return items
}

func jlcStatusLabel(status string) string {
	switch status {
	case "none":
		return "无需迁移（同一芯片）"
	case "patch-ready":
		return "可生成迁移补丁（patch-ready）"
	case "review":
		return "需要人工复核（review）"
	case "blocked":
		return "存在阻塞项（blocked）"
	default:
		return status
	}
}

// RenderJLCHardwareReport 输出可读的 Markdown 报告（资源规划 + 迁移分析）。
func RenderJLCHardwareReport(plan *JLCHardwarePlan, migration *JLCHardwareMigration) string {
	var b strings.Builder
	if plan == nil {
		return "# TileMCU 硬件资源与迁移报告\n\n缺少硬件资源规划。\n"
	}
	if migration == nil {
		migration = AnalyzeJLCHardwareMigration(plan, plan.SourceChip)
	}
	b.WriteString("# TileMCU 嘉立创EDA硬件资源与跨平台迁移报告\n\n")
	b.WriteString("> 由 TileMCU 自研解析与迁移分析器生成，不调用外部 EDA 命令行工具。\n\n")
	b.WriteString("## 1. 工程基线\n\n")
	fmt.Fprintf(&b, "- 工程：%s\n- 格式：%s\n- 主控：%s（%s）\n- 元器件：%d 个\n- 网络：%d 条\n- 引脚分配：%d 个\n- 已识别驱动/BSP：%d 项\n\n",
		plan.ProjectName, plan.Format, plan.SourceChip, plan.SourceRef, plan.Components, plan.Nets, len(plan.PinMux), len(plan.Drivers))

	b.WriteString("## 2. 引脚复用配置\n\n")
	if len(plan.PinMux) == 0 {
		b.WriteString("未识别到可用引脚分配。\n\n")
	} else {
		b.WriteString("| 引脚 | 信号 | 外设 | AF/复用 | 原理图网络 | 来源 |\n|---|---|---|---|---|---|\n")
		for _, p := range plan.PinMux {
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", p.Pin, p.Signal, p.Peripheral, p.AF, p.Net, p.Component)
		}
		b.WriteString("\n")
	}

	b.WriteString("## 3. 时钟树\n\n")
	fmt.Fprintf(&b, "- 时钟源：%s\n- SYSCLK：%s\n- AHB：%s\n- APB1：%s\n- APB2：%s\n- ADC 时钟：%s\n- Flash 等待周期：%s\n\n",
		plan.Clocks.Source, jlcFormatMHz(plan.Clocks.SYSCLKHz), jlcFormatMHz(plan.Clocks.AHBHz), jlcFormatMHz(plan.Clocks.APB1Hz), jlcFormatMHz(plan.Clocks.APB2Hz), jlcFormatMHz(plan.Clocks.ADCHz), jlcFlashWaitText(plan.Clocks.FlashWaitStates))

	b.WriteString("## 4. DMA 与中断分配\n\n")
	if len(plan.IRQs) == 0 {
		b.WriteString("未识别到中断分配。\n\n")
	} else {
		b.WriteString("### 4.1 中断\n\n| 来源 | 中断向量 | 优先级 | 说明 |\n|---|---|---|---|\n")
		for _, irq := range plan.IRQs {
			fmt.Fprintf(&b, "| %s | %s | %d | %s |\n", irq.Source, irq.IRQ, irq.Priority, irq.Note)
		}
		b.WriteString("\n")
	}
	if len(plan.DMAs) == 0 {
		b.WriteString("### 4.2 DMA\n\n未识别到需要 DMA 的外设。\n\n")
	} else {
		b.WriteString("### 4.2 DMA 分配建议\n\n| 外设 | 方向/请求 | 通道 | 当前启用 | 说明 |\n|---|---|---|---|---|\n")
		for _, d := range plan.DMAs {
			enabled := "否"
			if d.Enabled {
				enabled = "是"
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", d.Peripheral, d.Request, d.Channel, enabled, d.Note)
		}
		b.WriteString("\n")
	}

	b.WriteString("## 5. RTOS 任务时序\n\n")
	if len(plan.Tasks) == 0 {
		b.WriteString("未识别到任务。\n\n")
	} else {
		b.WriteString("| 任务 | 优先级 | 周期 (ms) | 栈 (words) | 说明 |\n|---|---|---|---|---|\n")
		for _, t := range plan.Tasks {
			fmt.Fprintf(&b, "| %s | %d | %d | %d | %s |\n", t.Name, t.Priority, t.PeriodMs, t.StackWords, t.Note)
		}
		b.WriteString("\n")
	}

	b.WriteString("## 6. 驱动与 BSP 清单\n\n")
	if len(plan.Drivers) == 0 {
		b.WriteString("无。\n\n")
	} else {
		for _, d := range plan.Drivers {
			fmt.Fprintf(&b, "- %s\n", d)
		}
		b.WriteString("\n")
	}

	if len(plan.Conflicts) > 0 || len(plan.Warnings) > 0 {
		b.WriteString("## 7. 基线静态检查\n\n")
		for _, c := range plan.Conflicts {
			fmt.Fprintf(&b, "- [error] %s\n", c)
		}
		for _, w := range plan.Warnings {
			fmt.Fprintf(&b, "- [warn] %s\n", w)
		}
		b.WriteString("\n")
	}

	fmt.Fprintf(&b, "## 8. 跨平台换型分析（%s → %s）\n\n", migration.SourceChip, migration.TargetChip)
	fmt.Fprintf(&b, "**状态：%s**\n\n%s\n\n", jlcStatusLabel(migration.Status), migration.Summary)
	b.WriteString("### 8.1 受影响项\n\n")
	for _, a := range migration.Affected {
		fmt.Fprintf(&b, "- %s\n", a)
	}
	b.WriteString("\n### 8.2 冲突报告\n\n")
	if len(migration.Conflicts) == 0 {
		b.WriteString("未发现硬冲突。\n\n")
	} else {
		for _, c := range migration.Conflicts {
			fmt.Fprintf(&b, "- [%s][%s] %s\n", c.Level, c.Area, c.Detail)
		}
		b.WriteString("\n")
	}
	b.WriteString("### 8.3 迁移补丁（建议）\n\n```diff\n")
	for _, p := range migration.Patches {
		b.WriteString(p)
		b.WriteString("\n")
	}
	b.WriteString("```\n\n### 8.4 回归清单\n\n")
	for _, item := range migration.Checklist {
		fmt.Fprintf(&b, "- [ ] %s\n", item)
	}
	b.WriteString("\n### 8.5 自动编译 / 静态检查 / 软硬件在环\n\n")
	b.WriteString("- 自动编译：由 TileMCU 导出工程调用本机工具链编译（当前默认 arm-none-eabi-gcc）；跨架构目标需切换对应工具链后重新验证。\n")
	b.WriteString("- 静态检查：基于本报告第 7 节的引脚冲突、未连接网络与重复分配检查；生成代码前再次执行。\n")
	b.WriteString("- 软硬件在环：编译产物烧录到目标板后，通过串口日志、传感器读数、继电器/蜂鸣器动作和故障注入逐项验证第 8.4 节清单。\n")
	return b.String()
}
