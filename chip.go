package main

import (
	"fmt"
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
}

func rangePort(port string, from, to int) []string {
	out := make([]string, 0, to-from+1)
	for i := from; i <= to; i++ {
		out = append(out, fmt.Sprintf("%s%d", port, i))
	}
	return out
}

func joinPins(parts ...[]string) []string {
	out := []string{}
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func numbered(prefix string, count int) []string {
	out := make([]string, 0, count)
	for i := 0; i < count; i++ {
		out = append(out, fmt.Sprintf("%s%d", prefix, i))
	}
	return out
}

func stm32Bus(uarts, i2cs, spis, timers, adcs int) ([]string, []string, []string, []string, []string) {
	u := []string{}
	for i := 1; i <= uarts; i++ {
		u = append(u, fmt.Sprintf("USART%d", i))
	}
	i2c := []string{}
	for i := 1; i <= i2cs; i++ {
		i2c = append(i2c, fmt.Sprintf("I2C%d", i))
	}
	spi := []string{}
	for i := 1; i <= spis; i++ {
		spi = append(spi, fmt.Sprintf("SPI%d", i))
	}
	t := []string{}
	for i := 1; i <= timers; i++ {
		t = append(t, fmt.Sprintf("TIM%d", i))
	}
	a := []string{}
	for i := 1; i <= adcs; i++ {
		a = append(a, fmt.Sprintf("ADC%d", i))
	}
	return u, i2c, spi, t, a
}

func addChip(c *ChipSpec) {
	if c.DefaultBus == nil {
		c.DefaultBus = map[string]string{}
	}
	if len(c.UART) > 0 {
		c.DefaultBus["instance.uart"] = c.UART[0]
	}
	if len(c.I2C) > 0 {
		c.DefaultBus["instance.i2c"] = c.I2C[0]
	}
	if len(c.SPI) > 0 {
		c.DefaultBus["instance.spi"] = c.SPI[0]
	}
	if len(c.Timers) > 0 {
		c.DefaultBus["instance.timer"] = c.Timers[0]
	}
	if len(c.ADC) > 0 {
		c.DefaultBus["instance.adc"] = c.ADC[0]
	}
	chipDB = append(chipDB, c)
}

func buildChips() []*ChipSpec {
	var chips []*ChipSpec
	add := func(c *ChipSpec) {
		if c.DefaultBus == nil {
			c.DefaultBus = map[string]string{}
		}
		if len(c.UART) > 0 {
			c.DefaultBus["instance.uart"] = c.UART[0]
		}
		if len(c.I2C) > 0 {
			c.DefaultBus["instance.i2c"] = c.I2C[0]
		}
		if len(c.SPI) > 0 {
			c.DefaultBus["instance.spi"] = c.SPI[0]
		}
		if len(c.Timers) > 0 {
			c.DefaultBus["instance.timer"] = c.Timers[0]
		}
		if len(c.ADC) > 0 {
			c.DefaultBus["instance.adc"] = c.ADC[0]
		}
		chips = append(chips, c)
	}

	u, i2c, spi, tim, adc := stm32Bus(5, 3, 3, 14, 3)
	add(&ChipSpec{
		Name: "STM32F407VGT6", Vendor: "STMicroelectronics", Core: "ARM Cortex-M4F", Family: "STM32F4",
		Package: "LQFP100", FlashKB: 1024, RAMKB: 192,
		Pins: joinPins(rangePort("PA", 0, 15), rangePort("PB", 0, 15), rangePort("PC", 0, 15), rangePort("PD", 0, 15), rangePort("PE", 0, 15), []string{"PH0", "PH1"}),
		UART: []string{"USART1", "USART2", "USART3", "UART4", "UART5", "USART6"}, I2C: []string{"I2C1", "I2C2", "I2C3"},
		SPI: []string{"SPI1", "SPI2", "SPI3"}, Timers: tim, ADC: adc, Note: "144MHz，168MHz 高性能，带 FPU / DSP", HasPWM: true, HasEXTI: true, Popular: true,
	})
	_ = u

	u, i2c, spi, tim, adc = stm32Bus(3, 2, 2, 4, 1)
	add(&ChipSpec{
		Name: DefaultChipName, Vendor: "STMicroelectronics", Core: "ARM Cortex-M3", Family: "STM32F1",
		Package: "LQFP48", FlashKB: 64, RAMKB: 20,
		Pins: joinPins(rangePort("PA", 0, 15), rangePort("PB", 0, 15), rangePort("PC", 13, 15), rangePort("PD", 0, 1), []string{"PF0", "PF1"}),
		UART: u, I2C: i2c, SPI: spi, Timers: []string{"TIM1", "TIM2", "TIM3", "TIM4"}, ADC: adc,
		Note: "72MHz 经典入门 MCU，BluePill / 最小系统板最常用", HasPWM: true, HasEXTI: true, Popular: true,
	})

	u, i2c, spi, tim, adc = stm32Bus(2, 1, 1, 4, 1)
	add(&ChipSpec{
		Name: "STM32F030F4P6", Vendor: "STMicroelectronics", Core: "ARM Cortex-M0", Family: "STM32F0",
		Package: "TSSOP20", FlashKB: 16, RAMKB: 4,
		Pins: joinPins([]string{"PA0", "PA1", "PA2", "PA3", "PA4", "PA5", "PA6", "PA7", "PA9", "PA10", "PA13", "PA14", "PB1", "PF0", "PF1"}),
		UART: []string{"USART1", "USART2"}, I2C: []string{"I2C1"}, SPI: []string{"SPI1"},
		Timers: []string{"TIM1", "TIM3", "TIM14", "TIM16", "TIM17"}, ADC: []string{"ADC1", "ADC"}, Note: "低成本小封装 Cortex-M0", HasPWM: true, HasEXTI: true,
	})
	add(&ChipSpec{
		Name: "STM32F030C8TX", Vendor: "STMicroelectronics", Core: "ARM Cortex-M0", Family: "STM32F0",
		Package: "LQFP48", FlashKB: 64, RAMKB: 8,
		Pins: joinPins(rangePort("PA", 0, 15), rangePort("PB", 0, 15), rangePort("PC", 13, 15), []string{"PF0", "PF1", "PD2"}),
		UART: u, I2C: i2c, SPI: spi, Timers: []string{"TIM1", "TIM3", "TIM14", "TIM16", "TIM17"}, ADC: []string{"ADC1"}, Note: "Cortex-M0 通用型", HasPWM: true, HasEXTI: true,
	})

	u, i2c, spi, tim, adc = stm32Bus(2, 2, 1, 4, 1)
	add(&ChipSpec{
		Name: "STM32G030F6P6", Vendor: "STMicroelectronics", Core: "ARM Cortex-M0+", Family: "STM32G0",
		Package: "TSSOP20", FlashKB: 32, RAMKB: 8,
		Pins: joinPins([]string{"PA0", "PA1", "PA2", "PA3", "PA4", "PA5", "PA6", "PA7", "PA9", "PA10", "PA13", "PA14", "PB0", "PB1", "PB3", "PB4", "PB5", "PB6", "PB7", "PC6"}),
		UART: u, I2C: i2c, SPI: spi, Timers: []string{"TIM1", "TIM3", "TIM14", "TIM16", "TIM17"}, ADC: adc, Note: "新一代入门 Cortex-M0+", HasPWM: true, HasEXTI: true,
	})
	add(&ChipSpec{
		Name: "STM32G030C8TX", Vendor: "STMicroelectronics", Core: "ARM Cortex-M0+", Family: "STM32G0",
		Package: "LQFP48", FlashKB: 64, RAMKB: 8,
		Pins: joinPins(rangePort("PA", 0, 15), rangePort("PB", 0, 15), rangePort("PC", 0, 15), []string{"PF2"}),
		UART: u, I2C: i2c, SPI: spi, Timers: []string{"TIM1", "TIM3", "TIM14", "TIM16", "TIM17"}, ADC: adc, Note: "Cortex-M0+ 主流封装", HasPWM: true, HasEXTI: true,
	})
	add(&ChipSpec{
		Name: "STM32L412C8TX", Vendor: "STMicroelectronics", Core: "ARM Cortex-M4F", Family: "STM32L4",
		Package: "LQFP48", FlashKB: 64, RAMKB: 40,
		Pins: joinPins(rangePort("PA", 0, 15), rangePort("PB", 0, 15), rangePort("PC", 13, 15), rangePort("PD", 2, 2), []string{"PH3"}),
		UART: []string{"USART1", "USART2", "USART3", "LPUART1"}, I2C: []string{"I2C1", "I2C2", "I2C3"}, SPI: []string{"SPI1", "SPI2"}, Timers: []string{"TIM1", "TIM2", "TIM3", "TIM6", "TIM15", "TIM16"}, ADC: []string{"ADC1"}, Note: "超低功耗 Cortex-M4F", HasPWM: true, HasEXTI: true,
	})
	add(&ChipSpec{
		Name: "STM32H723VET6", Vendor: "STMicroelectronics", Core: "ARM Cortex-M7F", Family: "STM32H7",
		Package: "LQFP100", FlashKB: 512, RAMKB: 564,
		Pins: joinPins(rangePort("PA", 0, 15), rangePort("PB", 0, 15), rangePort("PC", 0, 15), rangePort("PD", 0, 15), rangePort("PE", 0, 15), []string{"PH0", "PH1"}),
		UART: []string{"USART1", "USART2", "USART3", "UART4", "UART5", "USART6"}, I2C: []string{"I2C1", "I2C2", "I2C3", "I2C4"}, SPI: []string{"SPI1", "SPI2", "SPI3", "SPI4", "SPI5"}, Timers: []string{"TIM1", "TIM2", "TIM3", "TIM4", "TIM5", "TIM6", "TIM7", "TIM8"}, ADC: []string{"ADC1", "ADC2", "ADC3"}, Note: "550MHz Cortex-M7 高性能", HasPWM: true, HasEXTI: true,
	})

	// GigaDevice GD32: pin-compatible with STM32F1/F3/F4 but faster core clock.
	add(&ChipSpec{
		Name: "GD32F103C8T6", Vendor: "GigaDevice", Core: "ARM Cortex-M3", Family: "GD32F1",
		Package: "LQFP48", FlashKB: 64, RAMKB: 20,
		Pins: joinPins(rangePort("PA", 0, 15), rangePort("PB", 0, 15), rangePort("PC", 13, 15), rangePort("PD", 0, 1), []string{"PF0", "PF1"}),
		UART: []string{"USART0", "USART1", "USART2", "UART3", "UART4"}, I2C: []string{"I2C0", "I2C1"}, SPI: []string{"SPI0", "SPI1", "SPI2"},
		Timers: []string{"TIMER0", "TIMER1", "TIMER2", "TIMER3"}, ADC: []string{"ADC0", "ADC1"},
		Note: "108MHz Cortex-M3，STM32F103 国产兼容替代", HasPWM: true, HasEXTI: true, Popular: true,
	})
	add(&ChipSpec{
		Name: "GD32F103RCT6", Vendor: "GigaDevice", Core: "ARM Cortex-M3", Family: "GD32F1",
		Package: "LQFP64", FlashKB: 256, RAMKB: 48,
		Pins: joinPins(rangePort("PA", 0, 15), rangePort("PB", 0, 15), rangePort("PC", 0, 15), rangePort("PD", 0, 2)),
		UART: []string{"USART0", "USART1", "USART2", "UART3", "UART4"}, I2C: []string{"I2C0", "I2C1"}, SPI: []string{"SPI0", "SPI1", "SPI2"},
		Timers: []string{"TIMER0", "TIMER1", "TIMER2", "TIMER3", "TIMER4", "TIMER5", "TIMER6"}, ADC: []string{"ADC0", "ADC1"},
		Note: "108MHz Cortex-M3，256KB Flash 大容量版本", HasPWM: true, HasEXTI: true,
	})
	add(&ChipSpec{
		Name: "GD32F303CCT6", Vendor: "GigaDevice", Core: "ARM Cortex-M4F", Family: "GD32F3",
		Package: "LQFP48", FlashKB: 256, RAMKB: 48,
		Pins: joinPins(rangePort("PA", 0, 15), rangePort("PB", 0, 15), rangePort("PC", 13, 15), rangePort("PD", 0, 2), []string{"PF0", "PF1"}),
		UART: []string{"USART0", "USART1", "USART2", "UART3", "UART4"}, I2C: []string{"I2C0", "I2C1"}, SPI: []string{"SPI0", "SPI1", "SPI2"},
		Timers: []string{"TIMER0", "TIMER1", "TIMER2", "TIMER3", "TIMER4"}, ADC: []string{"ADC0", "ADC1"},
		Note: "120MHz Cortex-M4F，带 FPU 的 GD32 主流型号", HasPWM: true, HasEXTI: true,
	})
	add(&ChipSpec{
		Name: "GD32F407VET6", Vendor: "GigaDevice", Core: "ARM Cortex-M4F", Family: "GD32F4",
		Package: "LQFP100", FlashKB: 512, RAMKB: 192,
		Pins: joinPins(rangePort("PA", 0, 15), rangePort("PB", 0, 15), rangePort("PC", 0, 15), rangePort("PD", 0, 15), rangePort("PE", 0, 15), []string{"PH0", "PH1"}),
		UART: []string{"USART0", "USART1", "USART2", "UART3", "UART4", "USART5"}, I2C: []string{"I2C0", "I2C1", "I2C2"},
		SPI: []string{"SPI0", "SPI1", "SPI2", "SPI3", "SPI4"}, Timers: []string{"TIMER0", "TIMER1", "TIMER2", "TIMER3", "TIMER4", "TIMER5", "TIMER6", "TIMER7"},
		ADC: []string{"ADC0", "ADC1", "ADC2"}, Note: "200MHz Cortex-M4F 高性能，兼容 STM32F407 引脚", HasPWM: true, HasEXTI: true,
	})

	add(&ChipSpec{
		Name: "ESP32", Vendor: "Espressif", Core: "Xtensa LX6 双核", Family: "ESP32", Package: "QFN48", FlashKB: 4096, RAMKB: 520,
		Pins: joinPins(rangePort("GPIO", 0, 23), rangePort("GPIO", 25, 27), rangePort("GPIO", 32, 39)),
		UART: []string{"UART0", "UART1", "UART2"}, I2C: []string{"I2C0", "I2C1"}, SPI: []string{"SPI2", "SPI3"}, Timers: []string{"TIMG0", "TIMG1"}, ADC: []string{"ADC1", "ADC2"},
		Note: "经典 Wi-Fi + BT4.2 双核 MCU（ESP32-WROOM-32 等模组核心）", HasPWM: true, HasEXTI: true, Popular: true,
	})
	add(&ChipSpec{
		Name: "ESP32-C3", Vendor: "Espressif", Core: "RISC-V 32-bit", Family: "ESP32", Package: "QFN32", FlashKB: 4096, RAMKB: 400,
		Pins: joinPins(joinPins(rangePort("GPIO", 0, 10), rangePort("GPIO", 18, 21))),
		UART: []string{"UART0", "UART1"}, I2C: []string{"I2C0"}, SPI: []string{"SPI2"}, Timers: []string{"TIMG0", "TIMG1"}, ADC: []string{"ADC1"},
		Note: "Wi-Fi + BLE5，RISC-V 单核", HasPWM: true, HasEXTI: true, Popular: true,
	})
	add(&ChipSpec{
		Name: "ESP32-S3", Vendor: "Espressif", Core: "Xtensa LX7 双核", Family: "ESP32", Package: "QFN56", FlashKB: 8192, RAMKB: 512,
		Pins: joinPins(rangePort("GPIO", 0, 21), rangePort("GPIO", 26, 48)),
		UART: []string{"UART0", "UART1", "UART2"}, I2C: []string{"I2C0", "I2C1"}, SPI: []string{"SPI2", "SPI3"}, Timers: []string{"TIMG0", "TIMG1"}, ADC: []string{"ADC1", "ADC2"},
		Note: "Wi-Fi + BLE5，AI 加速 / 摄像头接口", HasPWM: true, HasEXTI: true, Popular: true,
	})
	add(&ChipSpec{
		Name: "ESP32-C6", Vendor: "Espressif", Core: "RISC-V 32-bit", Family: "ESP32", Package: "QFN40", FlashKB: 4096, RAMKB: 512,
		Pins: joinPins(rangePort("GPIO", 0, 23), rangePort("GPIO", 26, 30)),
		UART: []string{"UART0", "UART1", "UART2"}, I2C: []string{"I2C0", "I2C1"}, SPI: []string{"SPI2"}, Timers: []string{"TIMG0", "TIMG1"}, ADC: []string{"ADC1"},
		Note: "Wi-Fi 6 + BLE + Thread / Zigbee", HasPWM: true, HasEXTI: true,
	})
	add(&ChipSpec{
		Name: "ESP32-C2", Vendor: "Espressif", Core: "RISC-V 32-bit", Family: "ESP32", Package: "QFN32", FlashKB: 4096, RAMKB: 272,
		Pins: joinPins(rangePort("GPIO", 0, 10), rangePort("GPIO", 18, 20)),
		UART: []string{"UART0", "UART1"}, I2C: []string{"I2C0"}, SPI: []string{"SPI2"}, Timers: []string{"TIMG0", "TIMG1"}, ADC: []string{"ADC1"},
		Note: "低成本 Wi-Fi + BLE5", HasPWM: true, HasEXTI: true,
	})
	add(&ChipSpec{
		Name: "ESP32-S2", Vendor: "Espressif", Core: "Xtensa LX7", Family: "ESP32", Package: "QFN56", FlashKB: 4096, RAMKB: 320,
		Pins: joinPins(rangePort("GPIO", 0, 21), rangePort("GPIO", 26, 46)),
		UART: []string{"UART0", "UART1"}, I2C: []string{"I2C0", "I2C1"}, SPI: []string{"SPI2", "SPI3"}, Timers: []string{"TIMG0", "TIMG1"}, ADC: []string{"ADC1", "ADC2"},
		Note: "Wi-Fi 单核，USB OTG", HasPWM: true, HasEXTI: true,
	})
	add(&ChipSpec{
		Name: "ESP8266EX", Vendor: "Espressif", Core: "Xtensa L106", Family: "ESP8266", Package: "QFN32", FlashKB: 4096, RAMKB: 80,
		Pins: joinPins(rangePort("GPIO", 0, 16), []string{"A0"}),
		UART: []string{"UART0", "UART1"}, I2C: []string{"I2C0"}, SPI: []string{"HSPI"}, Timers: []string{"TIM0"}, ADC: []string{"ADC0"},
		Note: "经典 Wi-Fi SoC", HasPWM: true, HasEXTI: true,
	})

	stcPins := []string{}
	for _, port := range []string{"P0", "P1", "P2", "P3", "P4", "P5", "P6", "P7"} {
		for i := 0; i < 8; i++ {
			stcPins = append(stcPins, fmt.Sprintf("%s.%d", port, i))
		}
	}
	add(&ChipSpec{
		Name: "STC8051U", Vendor: "STC", Core: "增强型 1T 8051", Family: "STC8/STC32", Package: "LQFP48", FlashKB: 64, RAMKB: 16,
		Pins: stcPins[:40], UART: []string{"UART1", "UART2", "UART3", "UART4"}, I2C: []string{"I2C"}, SPI: []string{"SPI"},
		Timers: []string{"Timer0", "Timer1", "Timer2", "Timer3", "Timer4"}, ADC: []string{"ADC1"}, Note: "STC 新一代 8051，支持 USB", HasPWM: true, HasEXTI: true,
	})
	add(&ChipSpec{
		Name: "STC32G12K128", Vendor: "STC", Core: "STC32 32-bit 8051", Family: "STC8/STC32", Package: "LQFP64", FlashKB: 128, RAMKB: 12,
		Pins: stcPins, UART: []string{"UART1", "UART2", "UART3", "UART4"}, I2C: []string{"I2C"}, SPI: []string{"SPI"},
		Timers: []string{"Timer0", "Timer1", "Timer2", "Timer3", "Timer4"}, ADC: []string{"ADC1"}, Note: "STC32 32 位 8051，CAN / USB", HasPWM: true, HasEXTI: true, Popular: true,
	})
	add(&ChipSpec{
		Name: "PY32F030K18T", Vendor: "Puya", Core: "ARM Cortex-M0+", Family: "PY32", Package: "TSSOP20", FlashKB: 64, RAMKB: 8,
		Pins: joinPins([]string{"PA0", "PA1", "PA2", "PA3", "PA4", "PA5", "PA6", "PA7", "PA9", "PA10", "PA13", "PA14", "PB0", "PB1", "PB3", "PB4", "PB5", "PB6", "PB7", "PF0", "PF1"}),
		UART: []string{"USART1", "USART2"}, I2C: []string{"I2C1"}, SPI: []string{"SPI1"}, Timers: []string{"TIM1", "TIM3", "TIM14", "TIM16", "TIM17"}, ADC: []string{"ADC1"},
		Note: "STM32F0 兼容替代，低成本", HasPWM: true, HasEXTI: true,
	})

	asrPins42 := joinPins(rangePort("PA", 0, 15), rangePort("PB", 0, 15), rangePort("PC", 0, 9))
	asrPins26 := joinPins(rangePort("PA", 0, 12), rangePort("PB", 0, 12))
	asrPins40 := joinPins(rangePort("PA", 0, 15), rangePort("PB", 0, 15), rangePort("PC", 0, 7))
	asrUART := []string{"UART0", "UART1", "UART2", "UART3"}
	asrI2C := []string{"I2C0", "I2C1", "I2C2"}
	asrSPI := []string{"SPI0", "SPI1", "SPI2"}
	asrTIM := []string{"TIM0", "TIM1", "TIM2", "TIM3"}
	asrADC := []string{"ADC0", "ADC1"}
	asrNote := "内置 LoRa 收发器（470/868/915MHz），STAR-MC1 内核"
	add(&ChipSpec{Name: "ASR6601", Vendor: "ASR Microelectronics", Core: "Arm China STAR-MC1", Family: "ASR", Package: "QFN48", FlashKB: 256, RAMKB: 64, Pins: asrPins42, UART: asrUART, I2C: asrI2C, SPI: asrSPI, Timers: asrTIM, ADC: asrADC, Note: asrNote, HasPWM: true, HasEXTI: true, HasRadio: true, Popular: true})
	add(&ChipSpec{Name: "ASR6601CB", Vendor: "ASR Microelectronics", Core: "Arm China STAR-MC1", Family: "ASR", Package: "QFN32", FlashKB: 128, RAMKB: 16, Pins: asrPins26, UART: asrUART, I2C: asrI2C, SPI: asrSPI, Timers: asrTIM, ADC: asrADC, Note: "内置 LoRa，128KB Flash / 16KB RAM", HasPWM: true, HasEXTI: true, HasRadio: true})
	add(&ChipSpec{Name: "ASR6601CBR", Vendor: "ASR Microelectronics", Core: "Arm China STAR-MC1", Family: "ASR", Package: "QFN32", FlashKB: 128, RAMKB: 16, Pins: asrPins26, UART: asrUART, I2C: asrI2C, SPI: asrSPI, Timers: asrTIM, ADC: asrADC, Note: "内置 LoRa，128KB Flash / 16KB RAM", HasPWM: true, HasEXTI: true, HasRadio: true})
	add(&ChipSpec{Name: "ASR6601SE", Vendor: "ASR Microelectronics", Core: "Arm China STAR-MC1", Family: "ASR", Package: "QFN48", FlashKB: 256, RAMKB: 64, Pins: asrPins42, UART: asrUART, I2C: asrI2C, SPI: asrSPI, Timers: asrTIM, ADC: asrADC, Note: asrNote, HasPWM: true, HasEXTI: true, HasRadio: true})
	add(&ChipSpec{Name: "ASR6601SER", Vendor: "ASR Microelectronics", Core: "Arm China STAR-MC1", Family: "ASR", Package: "QFN48", FlashKB: 256, RAMKB: 64, Pins: asrPins42, UART: asrUART, I2C: asrI2C, SPI: asrSPI, Timers: asrTIM, ADC: asrADC, Note: asrNote, HasPWM: true, HasEXTI: true, HasRadio: true})
	add(&ChipSpec{Name: "ASR6501", Vendor: "ASR Microelectronics", Core: "ARM Cortex-M0+", Family: "ASR", Package: "QFN48", FlashKB: 128, RAMKB: 16, Pins: asrPins40, UART: []string{"UART0", "UART1", "UART2"}, I2C: []string{"I2C0", "I2C1"}, SPI: []string{"SPI0"}, Timers: asrTIM, ADC: asrADC, Note: "Cortex-M0+ 内置 LoRa", HasPWM: true, HasEXTI: true, HasRadio: true})
	add(&ChipSpec{Name: "ASR6502", Vendor: "ASR Microelectronics", Core: "RISC-V", Family: "ASR", Package: "QFN48", FlashKB: 128, RAMKB: 16, Pins: asrPins40, UART: []string{"UART0", "UART1", "UART2"}, I2C: []string{"I2C0", "I2C1"}, SPI: []string{"SPI0"}, Timers: asrTIM, ADC: asrADC, Note: "RISC-V 内置 LoRa", HasPWM: true, HasEXTI: true, HasRadio: true})

	tlPins := []string{}
	for _, port := range []string{"PA", "PB", "PC", "PD", "PE"} {
		tlPins = append(tlPins, rangePort(port, 0, 7)...)
	}
	add(&ChipSpec{Name: "TL3238E1", Vendor: "Telink", Core: "RISC-V 96MHz", Family: "TL3238", Package: "QFN40", FlashKB: 1024, RAMKB: 160, Pins: tlPins,
		UART: []string{"UART0", "UART1", "UART2"}, I2C: []string{"I2C0", "I2C1"}, SPI: []string{"SPI0", "SPI1"},
		Timers: []string{"TIM0", "TIM1", "TIM2", "TIM3", "TIM4", "TIM5"}, ADC: []string{"ADC0", "ADC1"},
		Note: "Telink RISC-V，BLE 6.1 + Sub-GHz 多协议", HasPWM: true, HasEXTI: true, HasRadio: true, Popular: true})
	add(&ChipSpec{Name: "TL3238BE10T52R", Vendor: "Telink", Core: "RISC-V 96MHz", Family: "TL3238", Package: "QFN52", FlashKB: 1024, RAMKB: 160, Pins: tlPins,
		UART: []string{"UART0", "UART1", "UART2"}, I2C: []string{"I2C0", "I2C1"}, SPI: []string{"SPI0", "SPI1"},
		Timers: []string{"TIM0", "TIM1", "TIM2", "TIM3", "TIM4", "TIM5"}, ADC: []string{"ADC0", "ADC1"},
		Note: "TL3238 BLE + Sub-GHz", HasPWM: true, HasEXTI: true, HasRadio: true})
	add(&ChipSpec{Name: "TL3238CE10T40R", Vendor: "Telink", Core: "RISC-V 96MHz", Family: "TL3238", Package: "QFN40", FlashKB: 1024, RAMKB: 160, Pins: tlPins[:29],
		UART: []string{"UART0", "UART1", "UART2"}, I2C: []string{"I2C0", "I2C1"}, SPI: []string{"SPI0", "SPI1"},
		Timers: []string{"TIM0", "TIM1", "TIM2", "TIM3", "TIM4", "TIM5"}, ADC: []string{"ADC0", "ADC1"},
		Note: "TL3238 29 GPIO 封装", HasPWM: true, HasEXTI: true, HasRadio: true})
	add(&ChipSpec{Name: "TL3238CG12T40R", Vendor: "Telink", Core: "RISC-V 96MHz", Family: "TL3238", Package: "QFN40", FlashKB: 4096, RAMKB: 160, Pins: tlPins[:29],
		UART: []string{"UART0", "UART1", "UART2"}, I2C: []string{"I2C0", "I2C1"}, SPI: []string{"SPI0", "SPI1"},
		Timers: []string{"TIM0", "TIM1", "TIM2", "TIM3", "TIM4", "TIM5"}, ADC: []string{"ADC0", "ADC1"},
		Note: "TL3238 4MB Flash 版本", HasPWM: true, HasEXTI: true, HasRadio: true})

	return chips
}

func ListChips() []*ChipSpec {
	return chipDB
}

func ChipByName(name string) *ChipSpec {
	for _, c := range chipDB {
		if strings.EqualFold(c.Name, name) {
			return c
		}
	}
	return nil
}

func ChipNames() []string {
	out := make([]string, 0, len(chipDB))
	for _, c := range chipDB {
		out = append(out, c.Name)
	}
	return out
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
		for _, c := range chipDB {
			nameLow := strings.ToLower(c.Name)
			if key == "esp32" {
				// Classic ESP32 must not shadow the more specific C3/C6/S3/S2 keys.
				if nameLow == "esp32" {
					return c
				}
				continue
			}
			if nameLow == key || strings.HasPrefix(nameLow, key) {
				return c
			}
		}
	}
	return nil
}
