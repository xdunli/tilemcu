//go:build !js

package app

import (
	"strings"
	"testing"
)

func TestEDABusSPIMultiDevicePerChipSelect(t *testing.T) {
	doc := &JLCEDAProject{
		Name: "spi-multi-device", Format: "eprj3", MCURef: "U1", MCUChip: "STM32F103C8T6",
		Components: []JLCEDAComponent{
			{Ref: "U1", Designator: "U1", Name: "STM32F103C8T6", Pins: []JLCEDAPin{
				{Name: "PA5", Net: "SCK"}, {Name: "PA6", Net: "MISO"}, {Name: "PA7", Net: "MOSI"},
				{Name: "PA4", Net: "FLASH_CS"}, {Name: "PB0", Net: "OLED_CS"},
			}},
			{Ref: "U2", Designator: "U2", Name: "W25Q64 Flash", Pins: []JLCEDAPin{
				{Number: "1", Name: "SCLK", Net: "SCK"}, {Number: "2", Name: "SO", Net: "MISO"},
				{Number: "3", Name: "SI", Net: "MOSI"}, {Number: "4", Name: "CS", Net: "FLASH_CS"},
			}},
			{Ref: "U3", Designator: "U3", Name: "OLED-SSD1306", Value: "OLED 0.96", Pins: []JLCEDAPin{
				{Number: "1", Name: "SCLK", Net: "SCK"}, {Number: "2", Name: "SI", Net: "MOSI"},
				{Number: "3", Name: "CS", Net: "OLED_CS"},
			}},
		},
	}
	proj, _ := jlcBuildProjectFromEDA(doc)
	if proj == nil {
		t.Fatal("build returned nil project")
	}
	gotSPI, gotOLED := false, false
	for _, b := range proj.Main().Blocks {
		switch b.Type {
		case "spi.init":
			if b.Params["instance"] == "SPI1" && b.Params["sck"] == "PA5" && b.Params["mosi"] == "PA7" && b.Params["cs"] == "PA4" {
				gotSPI = true
			}
		case "oled.init":
			if b.Params["interface"] == "SPI" && b.Params["bus"] == "SPI1" && b.Params["sck"] == "PA5" && b.Params["mosi"] == "PA7" && b.Params["cs"] == "PB0" {
				gotOLED = true
			}
		}
	}
	if !gotSPI || !gotOLED {
		t.Fatalf("multi-device SPI CS mismatch: spi=%v oled=%v blocks=%+v", gotSPI, gotOLED, proj.Main().Blocks)
	}
	for _, issue := range ValidateProject(proj) {
		if issue.Severity == "error" {
			t.Errorf("multi-device SPI project validation error: %s", issue.Message)
		}
	}

	plan := BuildJLCHardwarePlan(doc, proj)
	got := map[string]JLCPinMuxEntry{}
	for _, p := range plan.PinMux {
		got[p.Pin] = p
	}
	for pin, want := range map[string]string{"PA5": "SPI_SCK", "PA7": "SPI_MOSI", "PA4": "SPI_CS", "PB0": "SPI_CS"} {
		e, ok := got[pin]
		if !ok || e.Signal != want || e.Peripheral != "SPI1" {
			t.Errorf("pin %s = %+v, want %s/SPI1", pin, e, want)
		}
	}
	if len(plan.Conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %v", plan.Conflicts)
	}
	drivers := strings.Join(plan.Drivers, "\n")
	for _, want := range []string{"SPI 总线驱动 (SPI1)", "OLED 显示驱动 (SPI1 SPI)"} {
		if !strings.Contains(drivers, want) {
			t.Errorf("missing driver %q in %v", want, plan.Drivers)
		}
	}
	irqs := map[string]bool{}
	for _, irq := range plan.IRQs {
		irqs[irq.IRQ] = true
	}
	if !irqs["SPI1_IRQn"] {
		t.Errorf("missing SPI1_IRQn in %+v", plan.IRQs)
	}
	dma := map[string]string{}
	for _, d := range plan.DMAs {
		dma[d.Peripheral+":"+d.Request] = d.Channel
	}
	if dma["SPI1:TX"] != "DMA1 Channel 3" || dma["SPI1:RX"] != "DMA1 Channel 2" {
		t.Errorf("SPI1 DMA mapping = %+v", plan.DMAs)
	}
}

func TestJLCHardwarePlanCoversI2CPwmAdc(t *testing.T) {
	p := NewProject("bus-plan", "STM32F103C8T6")
	main := p.Main()

	i2c := p.AddBlock(main, "i2c.init", 0, 0)
	i2c.Params["instance"] = "I2C2"
	i2c.Params["scl"] = "PB10"
	i2c.Params["sda"] = "PB11"

	pwm := p.AddBlock(main, "pwm.output", 0, 80)
	pwm.Params["instance"] = "TIM3"
	pwm.Params["channel"] = "CH2"
	pwm.Params["pin"] = "PA7"

	adc := p.AddBlock(main, "adc.read", 0, 160)
	adc.Params["instance"] = "ADC1"
	adc.Params["channel"] = "1"

	plan := BuildJLCHardwarePlan(nil, p)
	if len(plan.Conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %v", plan.Conflicts)
	}
	got := map[string]JLCPinMuxEntry{}
	for _, e := range plan.PinMux {
		got[e.Pin] = e
	}
	for pin, want := range map[string]JLCPinMuxEntry{
		"PB10": {Pin: "PB10", Signal: "I2C_SCL", Peripheral: "I2C2"},
		"PB11": {Pin: "PB11", Signal: "I2C_SDA", Peripheral: "I2C2"},
		"PA7":  {Pin: "PA7", Signal: "PWM_CH2", Peripheral: "TIM3"},
	} {
		e, ok := got[pin]
		if !ok || e.Signal != want.Signal || e.Peripheral != want.Peripheral {
			t.Errorf("pin %s = %+v, want %+v", pin, e, want)
		}
	}
	drivers := strings.Join(plan.Drivers, "\n")
	for _, want := range []string{"I2C 总线驱动 (I2C2)", "PWM 定时器驱动 (TIM3/CH2)", "ADC 采样驱动 (ADC1/CH1)"} {
		if !strings.Contains(drivers, want) {
			t.Errorf("missing driver %q in %v", want, plan.Drivers)
		}
	}
	irqs := map[string]bool{}
	for _, irq := range plan.IRQs {
		irqs[irq.IRQ] = true
	}
	for _, want := range []string{"I2C2_EV_IRQn", "I2C2_ER_IRQn", "ADC1_2_IRQn"} {
		if !irqs[want] {
			t.Errorf("missing IRQ %s in %+v", want, plan.IRQs)
		}
	}
	dma := map[string]string{}
	for _, d := range plan.DMAs {
		dma[d.Peripheral+":"+d.Request] = d.Channel
	}
	if dma["I2C2:TX"] != "DMA1 Channel 4" || dma["I2C2:RX"] != "DMA1 Channel 5" || dma["ADC1:ADC1"] != "DMA1 Channel 1" {
		t.Errorf("DMA mapping = %+v", plan.DMAs)
	}
	report := RenderJLCHardwareReport(plan, AnalyzeJLCHardwareMigration(plan, "STM32F103C8T6"))
	for _, want := range []string{"I2C2", "PWM 定时器驱动 (TIM3/CH2)", "ADC 采样驱动 (ADC1/CH1)"} {
		if !strings.Contains(report, want) {
			t.Errorf("report missing %q", want)
		}
	}
}

func TestJLCDMAMappingSTM32F4(t *testing.T) {
	p := NewProject("f4-plan", "STM32F407VET6")
	main := p.Main()
	spi := p.AddBlock(main, "spi.init", 0, 0)
	spi.Params["instance"] = "SPI1"
	spi.Params["sck"] = "PA5"
	spi.Params["mosi"] = "PA7"
	spi.Params["miso"] = "PA6"
	spi.Params["cs"] = "PA4"
	plan := BuildJLCHardwarePlan(nil, p)
	dma := map[string]string{}
	for _, d := range plan.DMAs {
		dma[d.Peripheral+":"+d.Request] = d.Channel
	}
	if dma["SPI1:TX"] != "DMA2 Stream 3 Channel 3" || dma["SPI1:RX"] != "DMA2 Stream 0 Channel 3" {
		t.Fatalf("F4 SPI DMA mapping = %+v", plan.DMAs)
	}
}
