//go:build !js || import_worker

package app

import (
	"strings"
	"testing"
)

func TestEDABusDetectI2CSPIUARTFromNets(t *testing.T) {
	doc := &JLCEDAProject{
		Name: "multi-bus", Format: "eprj3", MCURef: "U1", MCUChip: "STM32F103C8T6",
		Components: []JLCEDAComponent{
			{Ref: "U1", Designator: "U1", Name: "STM32F103C8T6", Pins: []JLCEDAPin{
				{Name: "PA5", Net: "SPI1_SCK"}, {Name: "PA6", Net: "SPI1_MISO"}, {Name: "PA7", Net: "SPI1_MOSI"}, {Name: "PA4", Net: "SPI1_CS"},
				{Name: "PB6", Net: "I2C1_SCL"}, {Name: "PB7", Net: "I2C1_SDA"},
				{Name: "PA9", Net: "UART1_TX"}, {Name: "PA10", Net: "UART1_RX"},
				{Name: "PA2", Net: "UART2_TX"}, {Name: "PA3", Net: "UART2_RX"},
			}},
			{Ref: "U2", Designator: "U2", Name: "SPI Sensor", Pins: []JLCEDAPin{
				{Number: "1", Net: "SPI1_SCK"}, {Number: "2", Net: "SPI1_MISO"}, {Number: "3", Net: "SPI1_MOSI"}, {Number: "4", Net: "SPI1_CS"},
			}},
			{Ref: "U3", Designator: "U3", Name: "I2C Sensor", Pins: []JLCEDAPin{
				{Number: "1", Net: "I2C1_SCL"}, {Number: "2", Net: "I2C1_SDA"},
			}},
		},
	}
	proj, _ := jlcBuildProjectFromEDA(doc)
	if proj == nil {
		t.Fatal("build returned nil project")
	}
	main := proj.Main()
	gotI2C, gotSPI, gotUART1, gotUART2, uartCount := false, false, false, false, 0
	for _, b := range main.Blocks {
		switch b.Type {
		case "i2c.init":
			if b.Params["instance"] == "I2C1" && b.Params["scl"] == "PB6" && b.Params["sda"] == "PB7" {
				gotI2C = true
			}
		case "spi.init":
			if b.Params["instance"] == "SPI1" && b.Params["sck"] == "PA5" && b.Params["mosi"] == "PA7" && b.Params["miso"] == "PA6" && b.Params["cs"] == "PA4" {
				gotSPI = true
			}
		case "uart.init":
			uartCount++
			if b.Params["instance"] == "USART1" && b.Params["tx"] == "PA9" && b.Params["rx"] == "PA10" {
				gotUART1 = true
			}
			if b.Params["instance"] == "USART2" && b.Params["tx"] == "PA2" && b.Params["rx"] == "PA3" {
				gotUART2 = true
			}
		}
	}
	if !gotI2C || !gotSPI || !gotUART1 || !gotUART2 || uartCount != 2 {
		t.Fatalf("detected buses mismatch: i2c=%v spi=%v uart1=%v uart2=%v uartCount=%d blocks=%+v", gotI2C, gotSPI, gotUART1, gotUART2, uartCount, main.Blocks)
	}
	notes := strings.Join(proj.ImportNotes, "\n")
	for _, want := range []string{"识别 I2C 总线 I2C1", "识别 SPI 总线 SPI1", "识别串口 USART1", "识别串口 USART2"} {
		if !strings.Contains(notes, want) {
			t.Errorf("import notes missing %q: %s", want, notes)
		}
	}
	for _, issue := range ValidateProject(proj) {
		if issue.Severity == "error" {
			t.Errorf("bus init project validation error: %s", issue.Message)
		}
	}
}

func TestEDABusSPIDisplayGeneratesOledAndSpiInit(t *testing.T) {
	doc := &JLCEDAProject{
		Name: "spi-oled", Format: "easyeda-std", MCURef: "U1", MCUChip: "STM32F103C8T6",
		Components: []JLCEDAComponent{
			{Ref: "U1", Designator: "U1", Name: "STM32F103C8T6", Pins: []JLCEDAPin{
				{Name: "PA5", Net: "SCLK"}, {Name: "PA7", Net: "SI"}, {Name: "PA4", Net: "SCS"},
			}},
			{Ref: "U2", Designator: "U2", Name: "OLED-SSD1306", Value: "OLED 0.96", Pins: []JLCEDAPin{
				{Number: "1", Name: "SCLK", Net: "SCLK"}, {Number: "2", Name: "SI", Net: "SI"}, {Number: "3", Name: "SCS", Net: "SCS"},
				{Number: "4", Name: "DISP", Net: "DISP"},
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
			if b.Params["interface"] == "SPI" && b.Params["bus"] == "SPI1" && b.Params["sck"] == "PA5" && b.Params["mosi"] == "PA7" && b.Params["cs"] == "PA4" {
				gotOLED = true
			}
		}
	}
	if !gotSPI || !gotOLED {
		t.Fatalf("SPI OLED missing blocks: spi=%v oled=%v blocks=%+v", gotSPI, gotOLED, proj.Main().Blocks)
	}
	for _, issue := range ValidateProject(proj) {
		if issue.Severity == "error" {
			t.Errorf("SPI OLED project validation error: %s", issue.Message)
		}
	}
}

func TestEDABusUARTComponentDirection(t *testing.T) {
	doc := &JLCEDAProject{
		Name: "uart-esp", Format: "eprj3", MCURef: "U1", MCUChip: "STM32F103C8T6",
		Components: []JLCEDAComponent{
			{Ref: "U1", Designator: "U1", Name: "STM32F103C8T6", Pins: []JLCEDAPin{
				{Name: "PA2", Net: "N$1"}, {Name: "PA3", Net: "N$2"},
			}},
			{Ref: "U2", Designator: "U2", Name: "ESP-01S", Pins: []JLCEDAPin{
				{Number: "1", Name: "TXD", Net: "N$2"}, {Number: "2", Name: "RXD", Net: "N$1"},
			}},
		},
	}
	proj, _ := jlcBuildProjectFromEDA(doc)
	if proj == nil {
		t.Fatal("build returned nil project")
	}
	gotUART, gotESP := false, false
	for _, b := range proj.Main().Blocks {
		switch b.Type {
		case "uart.init":
			if b.Params["instance"] == "USART2" && b.Params["tx"] == "PA2" && b.Params["rx"] == "PA3" {
				gotUART = true
			}
		case "component.init":
			if b.Params["component"] == "esp8266" && b.Params["bus"] == "USART2" {
				gotESP = true
			}
		}
	}
	if !gotUART || !gotESP {
		t.Fatalf("ESP UART direction mismatch: uart=%v esp=%v blocks=%+v", gotUART, gotESP, proj.Main().Blocks)
	}
	for _, issue := range ValidateProject(proj) {
		if issue.Severity == "error" {
			t.Errorf("ESP UART project validation error: %s", issue.Message)
		}
	}
}
