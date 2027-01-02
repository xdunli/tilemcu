//go:build !js || import_worker

package app

import (
	"os"
	"strings"
	"testing"
)

func TestJLCAutoDetectGenericI2CSPIGPIOComponents(t *testing.T) {
	doc := &JLCEDAProject{
		Name: "generic-components", Format: "eprj3", MCURef: "U1", MCUChip: "STM32F103C8T6",
		Components: []JLCEDAComponent{
			{Ref: "U1", Designator: "U1", Name: "STM32F103C8T6", Pins: []JLCEDAPin{
				{Name: "PB6", Net: "I2C1_SCL"}, {Name: "PB7", Net: "I2C1_SDA"},
				{Name: "PA5", Net: "SPI1_SCK"}, {Name: "PA6", Net: "SPI1_MISO"},
				{Name: "PA7", Net: "SPI1_MOSI"}, {Name: "PA4", Net: "FLASH_CS"},
				{Name: "PA1", Net: "US_TRIG"}, {Name: "PA0", Net: "US_ECHO"},
				{Name: "PA8", Net: "TEMP_DQ"},
			}},
			{Ref: "U2", Designator: "U2", Name: "SHT30-DIS-B", Pins: []JLCEDAPin{
				{Name: "SCL", Net: "I2C1_SCL"}, {Name: "SDA", Net: "I2C1_SDA"},
				{Name: "VDD", Net: "3V3"}, {Name: "GND", Net: "GND"},
			}},
			{Ref: "U3", Designator: "U3", Name: "BMP280", Pins: []JLCEDAPin{
				{Name: "SCL", Net: "I2C1_SCL"}, {Name: "SDA", Net: "I2C1_SDA"},
			}},
			{Ref: "U4", Designator: "U4", Name: "MPU6050", Pins: []JLCEDAPin{
				{Name: "SCL", Net: "I2C1_SCL"}, {Name: "SDA", Net: "I2C1_SDA"},
			}},
			{Ref: "U5", Designator: "U5", Name: "BH1750FVI", Pins: []JLCEDAPin{
				{Name: "SCL", Net: "I2C1_SCL"}, {Name: "SDA", Net: "I2C1_SDA"},
			}},
			{Ref: "U6", Designator: "U6", Name: "AT24C02", Pins: []JLCEDAPin{
				{Name: "SCL", Net: "I2C1_SCL"}, {Name: "SDA", Net: "I2C1_SDA"},
			}},
			{Ref: "U7", Designator: "U7", Name: "DS3231SN", Pins: []JLCEDAPin{
				{Name: "SCL", Net: "I2C1_SCL"}, {Name: "SDA", Net: "I2C1_SDA"},
			}},
			{Ref: "U8", Designator: "U8", Name: "W25Q64JVSSIQ", Pins: []JLCEDAPin{
				{Name: "SCLK", Net: "SPI1_SCK"}, {Name: "SO", Net: "SPI1_MISO"},
				{Name: "SI", Net: "SPI1_MOSI"}, {Name: "CS", Net: "FLASH_CS"},
			}},
			{Ref: "U9", Designator: "U9", Name: "HC-SR04", Pins: []JLCEDAPin{
				{Name: "VCC", Net: "5V"}, {Name: "TRIG", Net: "US_TRIG"},
				{Name: "ECHO", Net: "US_ECHO"}, {Name: "GND", Net: "GND"},
			}},
			{Ref: "U10", Designator: "U10", Name: "DS18B20", Pins: []JLCEDAPin{
				{Name: "VDD", Net: "3V3"}, {Name: "DQ", Net: "TEMP_DQ"}, {Name: "GND", Net: "GND"},
			}},
			{Ref: "U11", Designator: "U11", Name: "OLED 0.96", Value: "SSD1306", Pins: []JLCEDAPin{
				{Name: "SCL", Net: "I2C1_SCL"}, {Name: "SDA", Net: "I2C1_SDA"},
			}},
		},
	}
	proj, _ := jlcBuildProjectFromEDA(doc)
	if proj == nil {
		t.Fatal("build returned nil project")
	}
	byFamily := map[string]*Block{}
	blockCounts := map[string]int{}
	for _, b := range proj.Main().Blocks {
		if b.Type == "component.init" {
			byFamily[b.Params["component"]+":"+b.Params["model"]] = b
			blockCounts[b.Params["component"]]++
		}
	}
	expect := map[string]string{
		"th_i2c:SHT30-DIS-B":     "0x44",
		"env_pressure:BMP280":    "0x76",
		"imu:MPU6050":            "0x68",
		"light_i2c:BH1750FVI":    "0x23",
		"eeprom:AT24C02":         "0x50",
		"rtc:DS3231SN":           "0x68",
		"spi_flash:W25Q64JVSSIQ": "-",
		"ds18b20:DS18B20":        "-",
		"ultrasonic:HC-SR04":     "-",
	}
	for key, addr := range expect {
		b := byFamily[key]
		if b == nil {
			t.Fatalf("missing component.init %s; got keys=%v", key, edaTestCompKeys(byFamily))
		}
		if b.Params["address"] != addr {
			t.Errorf("%s address=%q, want %q", key, b.Params["address"], addr)
		}
		if strings.HasPrefix(key, "th_i2c:") || strings.HasPrefix(key, "env_pressure:") ||
			strings.HasPrefix(key, "imu:") || strings.HasPrefix(key, "light_i2c:") ||
			strings.HasPrefix(key, "eeprom:") || strings.HasPrefix(key, "rtc:") {
			if b.Params["bus"] != "I2C1" || b.Params["scl"] != "PB6" || b.Params["sda"] != "PB7" || b.Params["pin"] != "PB6,PB7" {
				t.Errorf("%s I2C params=%v", key, b.Params)
			}
		}
	}
	if b := byFamily["spi_flash:W25Q64JVSSIQ"]; b != nil {
		if b.Params["bus"] != "SPI1" || b.Params["pin"] != "PA4" || b.Params["sck"] != "PA5" || b.Params["mosi"] != "PA7" || b.Params["miso"] != "PA6" {
			t.Errorf("spi flash params=%v", b.Params)
		}
	}
	if b := byFamily["ultrasonic:HC-SR04"]; b != nil {
		if b.Params["pin"] != "PA1" || b.Params["pin2"] != "PA0" || b.Params["bus"] != "GPIO" {
			t.Errorf("ultrasonic params=%v", b.Params)
		}
	}
	if b := byFamily["ds18b20:DS18B20"]; b != nil {
		if b.Params["pin"] != "PA8" || b.Params["bus"] != "GPIO" {
			t.Errorf("ds18b20 params=%v", b.Params)
		}
	}
	if blockCounts["oled"] != 0 || blockCounts["th_i2c"] != 1 {
		t.Errorf("OLED/I2C misclassification: counts=%v", blockCounts)
	}
	oledFound := false
	for _, b := range proj.Main().Blocks {
		if b.Type == "oled.init" {
			oledFound = true
		}
	}
	if !oledFound {
		t.Error("named OLED device should still produce oled.init")
	}
	for _, issue := range ValidateProject(proj) {
		if issue.Severity == "error" {
			t.Errorf("validation error: %s", issue.Message)
		}
	}

	gen := GenerateProject(proj)
	mainSrc := generatedFileContent(gen, "Core/Src/main.c")
	for _, want := range []string{
		`tile_component_init_model(`,
		`"SHT30-DIS-B", "PB6,PB7", "I2C1", "0x44"`,
		`"MPU6050", "PB6,PB7", "I2C1", "0x68"`,
		`"AT24C02", "PB6,PB7", "I2C1", "0x50"`,
		`"W25Q64JVSSIQ", "PA4,PA5,PA7,PA6", "SPI1", "-"`,
		`"HC-SR04", "PA1,PA0", "GPIO", "-"`,
		`"DS18B20", "PA8", "GPIO", "-"`,
	} {
		if !strings.Contains(mainSrc, want) {
			t.Errorf("generated main.c missing %q", want)
		}
	}

	plan := BuildJLCHardwarePlan(doc, proj)
	pins := map[string]JLCPinMuxEntry{}
	for _, p := range plan.PinMux {
		pins[p.Pin] = p
	}
	for pin, want := range map[string]string{
		"PB6": "I2C_SCL", "PB7": "I2C_SDA",
		"PA5": "SPI_SCK", "PA6": "SPI_MISO", "PA7": "SPI_MOSI", "PA4": "SPI_CS",
		"PA1": "GPIO", "PA0": "GPIO", "PA8": "GPIO",
	} {
		e, ok := pins[pin]
		if !ok || e.Signal != want {
			t.Errorf("pin %s = %+v, want signal %s", pin, e, want)
		}
	}
	if len(plan.Conflicts) != 0 {
		t.Fatalf("unexpected plan conflicts: %v", plan.Conflicts)
	}
	drivers := strings.Join(plan.Drivers, "\n")
	for _, want := range []string{"I2C 温湿度传感器驱动 (SHT30-DIS-B)", "六轴 IMU 驱动 (MPU6050)", "SPI NOR Flash 驱动 (W25Q64JVSSIQ)", "超声波测距驱动 (HC-SR04)", "DS18B20 单总线温度驱动"} {
		if !strings.Contains(drivers, want) {
			t.Errorf("plan drivers missing %q in %v", want, plan.Drivers)
		}
	}
}

func TestJLCAutoDetectGenericUARTPowerColorWeightPeripherals(t *testing.T) {
	doc := &JLCEDAProject{
		Name: "generic-uart-power", Format: "eprj3", MCURef: "U1", MCUChip: "STM32F103C8T6",
		Components: []JLCEDAComponent{
			{Ref: "U1", Designator: "U1", Name: "STM32F103C8T6", Pins: []JLCEDAPin{
				{Name: "PB6", Net: "I2C1_SCL"}, {Name: "PB7", Net: "I2C1_SDA"},
				{Name: "PA9", Net: "USART1_TX"}, {Name: "PA10", Net: "USART1_RX"},
				{Name: "PA2", Net: "USART2_TX"}, {Name: "PA3", Net: "USART2_RX"},
				{Name: "PA0", Net: "HX_DT"}, {Name: "PA1", Net: "HX_SCK"},
			}},
			{Ref: "U2", Designator: "U2", Name: "MH-Z19B", Description: "NDIR CO2 sensor UART", Pins: []JLCEDAPin{
				{Name: "TX", Net: "USART1_RX"}, {Name: "RX", Net: "USART1_TX"},
			}},
			{Ref: "U3", Designator: "U3", Name: "PMS5003", Description: "PM2.5 dust sensor", Pins: []JLCEDAPin{
				{Name: "TX", Net: "USART2_RX"}, {Name: "RX", Net: "USART2_TX"},
			}},
			{Ref: "U4", Designator: "U4", Name: "INA219AIDCNR", Pins: []JLCEDAPin{
				{Name: "SCL", Net: "I2C1_SCL"}, {Name: "SDA", Net: "I2C1_SDA"},
			}},
			{Ref: "U5", Designator: "U5", Name: "TCS34725", Description: "RGB color sensor with LED backlight", Pins: []JLCEDAPin{
				{Name: "SCL", Net: "I2C1_SCL"}, {Name: "SDA", Net: "I2C1_SDA"},
			}},
			{Ref: "U6", Designator: "U6", Name: "MLX90614ESF-BAA", Pins: []JLCEDAPin{
				{Name: "SCL", Net: "I2C1_SCL"}, {Name: "SDA", Net: "I2C1_SDA"},
			}},
			{Ref: "U7", Designator: "U7", Name: "HX711", Description: "24-bit weight sensor ADC", Pins: []JLCEDAPin{
				{Name: "DT", Net: "HX_DT"}, {Name: "SCK", Net: "HX_SCK"},
			}},
		},
	}
	proj, _ := jlcBuildProjectFromEDA(doc)
	if proj == nil {
		t.Fatal("build returned nil project")
	}
	byKey := map[string]*Block{}
	for _, b := range proj.Main().Blocks {
		if b.Type == "component.init" {
			byKey[b.Params["component"]+":"+b.Params["model"]] = b
		}
	}
	expect := map[string]struct {
		bus, addr, pin, pin2, tx, rx string
	}{
		"co2_uart:MH-Z19B":        {"USART1", "-", "PA9,PA10", "", "PA9", "PA10"},
		"dust_uart:PMS5003":       {"USART2", "-", "PA2,PA3", "", "PA2", "PA3"},
		"power_i2c:INA219AIDCNR":  {"I2C1", "0x40", "PB6,PB7", "", "", ""},
		"color:TCS34725":          {"I2C1", "0x29", "PB6,PB7", "", "", ""},
		"ir_temp:MLX90614ESF-BAA": {"I2C1", "0x5A", "PB6,PB7", "", "", ""},
		"weight:HX711":            {"GPIO", "-", "PA0", "PA1", "", ""},
	}
	for key, want := range expect {
		b := byKey[key]
		if b == nil {
			t.Fatalf("missing component.init %s; got keys=%v", key, edaTestCompKeys(byKey))
		}
		if b.Params["bus"] != want.bus || b.Params["address"] != want.addr || b.Params["pin"] != want.pin {
			t.Errorf("%s params bus=%q address=%q pin=%q, want %+v", key, b.Params["bus"], b.Params["address"], b.Params["pin"], want)
		}
		if b.Params["pin2"] != want.pin2 || b.Params["tx"] != want.tx || b.Params["rx"] != want.rx {
			t.Errorf("%s pin2=%q tx=%q rx=%q, want %+v", key, b.Params["pin2"], b.Params["tx"], b.Params["rx"], want)
		}
	}
	for _, issue := range ValidateProject(proj) {
		if issue.Severity == "error" {
			t.Errorf("validation error: %s", issue.Message)
		}
	}

	gen := GenerateProject(proj)
	mainSrc := generatedFileContent(gen, "Core/Src/main.c")
	for _, want := range []string{
		`"MH-Z19B", "PA9,PA10", "USART1", "-"`,
		`"PMS5003", "PA2,PA3", "USART2", "-"`,
		`"INA219AIDCNR", "PB6,PB7", "I2C1", "0x40"`,
		`"TCS34725", "PB6,PB7", "I2C1", "0x29"`,
		`"MLX90614ESF-BAA", "PB6,PB7", "I2C1", "0x5A"`,
		`"HX711", "PA0,PA1", "GPIO", "-"`,
	} {
		if !strings.Contains(mainSrc, want) {
			t.Errorf("generated main.c missing %q", want)
		}
	}

	plan := BuildJLCHardwarePlan(doc, proj)
	pins := map[string]JLCPinMuxEntry{}
	for _, p := range plan.PinMux {
		pins[p.Pin] = p
	}
	for pin, want := range map[string]string{
		"PA9": "UART_TX", "PA10": "UART_RX", "PA2": "UART_TX", "PA3": "UART_RX",
		"PB6": "I2C_SCL", "PB7": "I2C_SDA", "PA0": "GPIO", "PA1": "GPIO",
	} {
		e, ok := pins[pin]
		if !ok || e.Signal != want {
			t.Errorf("pin %s = %+v, want signal %s", pin, e, want)
		}
	}
	if len(plan.Conflicts) != 0 {
		t.Fatalf("unexpected plan conflicts: %v", plan.Conflicts)
	}
	drivers := strings.Join(plan.Drivers, "\n")
	for _, want := range []string{
		"串口 CO2 传感器驱动 (MH-Z19B)",
		"串口颗粒物传感器驱动 (PMS5003)",
		"I2C 电流/电压监测驱动 (INA219AIDCNR)",
		"RGB 颜色传感器驱动 (TCS34725)",
		"红外测温传感器驱动 (MLX90614ESF-BAA)",
		"称重传感器驱动 (HX711)",
	} {
		if !strings.Contains(drivers, want) {
			t.Errorf("plan drivers missing %q in %v", want, plan.Drivers)
		}
	}

	raw, err := os.ReadFile("templates/bsp_stm32.c")
	if err != nil {
		t.Fatalf("read bsp_stm32.c: %v", err)
	}
	src := string(raw)
	for _, want := range []string{
		"static int bsp_hx711_read_raw(const char *dout, const char *sck)",
		`strstr(md, "PMS")`,
		`strstr(md, "TCS34725")`,
		"raw * 2 - 27315",
		"case BSP_COMP_ID_GNSS:",
		"case BSP_COMP_ID_FINGERPRINT:",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("bsp_stm32.c missing %q", want)
		}
	}
}

func TestJLCAutoDetectWarnsDuplicateI2CAddress(t *testing.T) {
	doc := &JLCEDAProject{
		Name: "dup-i2c", Format: "eprj3", MCURef: "U1", MCUChip: "STM32F103C8T6",
		Components: []JLCEDAComponent{
			{Ref: "U1", Designator: "U1", Name: "STM32F103C8T6", Pins: []JLCEDAPin{
				{Name: "PB6", Net: "I2C1_SCL"}, {Name: "PB7", Net: "I2C1_SDA"},
			}},
			{Ref: "U2", Designator: "U2", Name: "SHT30-DIS-B", Pins: []JLCEDAPin{
				{Name: "SCL", Net: "I2C1_SCL"}, {Name: "SDA", Net: "I2C1_SDA"},
			}},
			{Ref: "U3", Designator: "U3", Name: "SHT30-DIS-B", Pins: []JLCEDAPin{
				{Name: "SCL", Net: "I2C1_SCL"}, {Name: "SDA", Net: "I2C1_SDA"},
			}},
		},
	}
	proj, _ := jlcBuildProjectFromEDA(doc)
	if proj == nil {
		t.Fatal("build returned nil project")
	}
	notes := strings.Join(proj.ImportNotes, "\n")
	if !strings.Contains(notes, "地址同为 0x44") || !strings.Contains(notes, "U2") || !strings.Contains(notes, "U3") {
		t.Fatalf("duplicate I2C address warning missing: %s", notes)
	}
}

func TestSTM32RuntimeSPIInitUsesDetectedBusPins(t *testing.T) {
	raw, err := os.ReadFile("templates/bsp_stm32.c")
	if err != nil {
		t.Fatalf("read bsp_stm32.c: %v", err)
	}
	src := string(raw)
	for _, want := range []string{
		"char pbuf[5][16];",
		"bsp_spi_init(g_comp_bus, sck, mosi, miso, g_comp_pin); break;",
		"bsp_spi_init(g_comp_bus, sck, mosi, miso, g_comp_pin);\n        } else if (strstr(g_comp_bus, \"GPIO\")",
		"if (!bsp_pin_valid_name(sck)) strcpy(sck, \"PA5\");",
		"static int bsp_split_pins(const char *spec, char out[5][16])",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("bsp_stm32.c missing %q", want)
		}
	}
	// 仅剩 gap 传感器初始化中的默认 SPI 引脚兜底；component.init 的两个分支
	// 已全部使用检测到的 sck/mosi/miso。
	if got := strings.Count(src, `bsp_spi_init(g_comp_bus, "PA5", "PA7", "PA6", g_comp_pin)`); got != 1 {
		t.Errorf("remaining hardcoded component bsp_spi_init calls = %d, want 1", got)
	}
}

func TestJLCAutoDetectAnalogPWMServoThermocouplePeripherals(t *testing.T) {
	doc := &JLCEDAProject{
		Name: "generic-analog-pwm", Format: "eprj3", MCURef: "U1", MCUChip: "STM32F103C8T6",
		Components: []JLCEDAComponent{
			{Ref: "U1", Designator: "U1", Name: "STM32F103C8T6", Pins: []JLCEDAPin{
				{Name: "PA0", Net: "SOIL_AO"}, {Name: "PA1", Net: "RAIN_AO"},
				{Name: "PA2", Net: "PH_PO"}, {Name: "PA3", Net: "TDS_AO"},
				{Name: "PA4", Net: "TURB_AO"}, {Name: "PA5", Net: "NTC_AO"},
				{Name: "PA6", Net: "SERVO_PWM"}, {Name: "PA7", Net: "IR_RX"},
				{Name: "PA8", Net: "TOUCH_IO"}, {Name: "PA11", Net: "HALL_OUT"},
				{Name: "PA12", Net: "VIB_DO"}, {Name: "PB0", Net: "FLOW_SIG"},
				{Name: "PB1", Net: "SND_AO"}, {Name: "PB12", Net: "TC_CS"},
				{Name: "PB13", Net: "SPI2_SCK"}, {Name: "PB14", Net: "SPI2_MISO"},
				{Name: "PB15", Net: "SPI2_MOSI"},
			}},
			{Ref: "U2", Designator: "U2", Name: "土壤湿度传感器", Pins: []JLCEDAPin{
				{Name: "VCC", Net: "3V3"}, {Name: "GND", Net: "GND"}, {Name: "AO", Net: "SOIL_AO"},
			}},
			{Ref: "U3", Designator: "U3", Name: "雨滴传感器", Pins: []JLCEDAPin{
				{Name: "VCC", Net: "3V3"}, {Name: "GND", Net: "GND"}, {Name: "AO", Net: "RAIN_AO"},
			}},
			{Ref: "U4", Designator: "U4", Name: "PH-4502C", Pins: []JLCEDAPin{
				{Name: "PO", Net: "PH_PO"}, {Name: "DO", Net: "PH_DO"}, {Name: "TO", Net: "PH_TO"},
			}},
			{Ref: "U5", Designator: "U5", Name: "TDS 传感器", Pins: []JLCEDAPin{
				{Name: "AO", Net: "TDS_AO"},
			}},
			{Ref: "U6", Designator: "U6", Name: "浊度传感器", Pins: []JLCEDAPin{
				{Name: "OUT", Net: "TURB_AO"},
			}},
			{Ref: "U7", Designator: "U7", Name: "NTC 10K 热敏电阻模块", Pins: []JLCEDAPin{
				{Name: "AO", Net: "NTC_AO"},
			}},
			{Ref: "U8", Designator: "U8", Name: "SG90", Description: "9g舵机", Pins: []JLCEDAPin{
				{Name: "PWM", Net: "SERVO_PWM"},
			}},
			{Ref: "U9", Designator: "U9", Name: "VS1838B", Pins: []JLCEDAPin{
				{Name: "OUT", Net: "IR_RX"},
			}},
			{Ref: "U10", Designator: "U10", Name: "TTP223", Pins: []JLCEDAPin{
				{Name: "I/O", Net: "TOUCH_IO"},
			}},
			{Ref: "U11", Designator: "U11", Name: "A3144", Pins: []JLCEDAPin{
				{Name: "OUT", Net: "HALL_OUT"},
			}},
			{Ref: "U12", Designator: "U12", Name: "SW-420", Pins: []JLCEDAPin{
				{Name: "DO", Net: "VIB_DO"},
			}},
			{Ref: "U13", Designator: "U13", Name: "YF-S201", Pins: []JLCEDAPin{
				{Name: "SIG", Net: "FLOW_SIG"},
			}},
			{Ref: "U14", Designator: "U14", Name: "声音传感器模块", Pins: []JLCEDAPin{
				{Name: "AO", Net: "SND_AO"},
			}},
			{Ref: "U15", Designator: "U15", Name: "MAX6675", Pins: []JLCEDAPin{
				{Name: "SCK", Net: "SPI2_SCK"}, {Name: "SO", Net: "SPI2_MISO"}, {Name: "CS", Net: "TC_CS"},
			}},
		},
	}
	proj, _ := jlcBuildProjectFromEDA(doc)
	if proj == nil {
		t.Fatal("build returned nil project")
	}
	byKey := map[string]*Block{}
	for _, b := range proj.Main().Blocks {
		if b.Type == "component.init" {
			byKey[b.Params["component"]+":"+b.Params["model"]] = b
		}
	}
	expect := map[string]struct {
		bus, pin, sck, mosi, miso, cs string
	}{
		"soil:FC-28":           {bus: "ADC1", pin: "PA0"},
		"rain:FC-37":           {bus: "ADC1", pin: "PA1"},
		"ph:PH-4502C":          {bus: "ADC1", pin: "PA2"},
		"tds:SEN0244":          {bus: "ADC1", pin: "PA3"},
		"turbidity:SEN0189":    {bus: "ADC1", pin: "PA4"},
		"ntc:NTC 10K":          {bus: "ADC1", pin: "PA5"},
		"servo:SG90":           {bus: "PWM", pin: "PA6"},
		"ir:VS1838B":           {bus: "GPIO", pin: "PA7"},
		"touch:TTP223":         {bus: "GPIO", pin: "PA8"},
		"hall:A3144":           {bus: "GPIO", pin: "PA11"},
		"vibration:SW-420":     {bus: "GPIO", pin: "PA12"},
		"water_flow:YF-S201":   {bus: "GPIO", pin: "PB0"},
		"sound:KY-037":         {bus: "ADC1", pin: "PB1"},
		"thermocouple:MAX6675": {bus: "SPI2", pin: "PB12", sck: "PB13", miso: "PB14", cs: "PB12"},
	}
	for key, want := range expect {
		b := byKey[key]
		if b == nil {
			t.Fatalf("missing component.init %s; got keys=%v", key, edaTestCompKeys(byKey))
		}
		if b.Params["bus"] != want.bus || b.Params["pin"] != want.pin {
			t.Errorf("%s params bus=%q pin=%q, want %+v", key, b.Params["bus"], b.Params["pin"], want)
		}
		if want.sck != "" && (b.Params["sck"] != want.sck || b.Params["miso"] != want.miso || b.Params["cs"] != want.cs) {
			t.Errorf("%s SPI params sck=%q mosi=%q miso=%q cs=%q, want %+v", key, b.Params["sck"], b.Params["mosi"], b.Params["miso"], b.Params["cs"], want)
		}
	}
	for _, issue := range ValidateProject(proj) {
		if issue.Severity == "error" {
			t.Errorf("validation error: %s", issue.Message)
		}
	}

	gen := GenerateProject(proj)
	mainSrc := generatedFileContent(gen, "Core/Src/main.c")
	for _, want := range []string{
		`"FC-28", "PA0", "ADC1", "-"`,
		`"PH-4502C", "PA2", "ADC1", "-"`,
		`"SG90", "PA6", "PWM", "-"`,
		`"YF-S201", "PB0", "GPIO", "-"`,
	} {
		if !strings.Contains(mainSrc, want) {
			t.Errorf("generated main.c missing %q", want)
		}
	}

	plan := BuildJLCHardwarePlan(doc, proj)
	pins := map[string]JLCPinMuxEntry{}
	for _, p := range plan.PinMux {
		pins[p.Pin] = p
	}
	for pin, want := range map[string]string{
		"PA0": "ADC_IN", "PA1": "ADC_IN", "PA2": "ADC_IN", "PA3": "ADC_IN",
		"PA4": "ADC_IN", "PA5": "ADC_IN", "PB1": "ADC_IN",
		"PA6": "PWM", "PA7": "GPIO", "PA8": "GPIO", "PA11": "GPIO", "PA12": "GPIO", "PB0": "GPIO",
		"PB12": "SPI_CS", "PB13": "SPI_SCK", "PB14": "SPI_MISO",
	} {
		e, ok := pins[pin]
		if !ok || e.Signal != want {
			t.Errorf("pin %s = %+v, want signal %s", pin, e, want)
		}
	}
	if len(plan.Conflicts) != 0 {
		t.Fatalf("unexpected plan conflicts: %v", plan.Conflicts)
	}
	drivers := strings.Join(plan.Drivers, "\n")
	for _, want := range []string{
		"土壤湿度传感器 ADC 驱动 (FC-28)",
		"雨滴/雨量传感器 ADC 驱动 (FC-37)",
		"pH 酸碱度传感器 ADC 驱动 (PH-4502C)",
		"浊度传感器 ADC 驱动 (SEN0189)",
		"舵机 PWM 驱动 (SG90)",
		"电容触摸按键驱动 (TTP223)",
		"热电偶 SPI 驱动 (MAX6675)",
		"水流量传感器驱动 (YF-S201)",
	} {
		if !strings.Contains(drivers, want) {
			t.Errorf("plan drivers missing %q in %v", want, plan.Drivers)
		}
	}

	raw, err := os.ReadFile("templates/bsp_stm32.c")
	if err != nil {
		t.Fatalf("read bsp_stm32.c: %v", err)
	}
	bspSrc := string(raw)
	for _, want := range []string{
		"static void bsp_servo_output(const char *pin, int pulse_us)",
		`if (strcmp(pin, "PA6") == 0) { *timer = "TIM3"; *channel = "CH1"; }`,
		`else if (strcmp(pin, "PB6") == 0) { *timer = "TIM4"; *channel = "CH1"; }`,
		"bsp_pin_timer_route(pin, &timer, &channel)",
		"bsp_servo_output(g_comp_pin, 500 + (iv * 2000) / 180);",
	} {
		if !strings.Contains(bspSrc, want) {
			t.Errorf("bsp_stm32.c missing %q", want)
		}
	}
}

func TestJLCAutoDetectLCD1602GNSSAndFingerprint(t *testing.T) {
	doc := &JLCEDAProject{
		Name: "generic-lcd-gnss-fp", Format: "eprj3", MCURef: "U1", MCUChip: "STM32F103C8T6",
		Components: []JLCEDAComponent{
			{Ref: "U1", Designator: "U1", Name: "STM32F103C8T6", Pins: []JLCEDAPin{
				{Name: "PB6", Net: "I2C1_SCL"}, {Name: "PB7", Net: "I2C1_SDA"},
				{Name: "PA9", Net: "USART1_TX"}, {Name: "PA10", Net: "USART1_RX"},
				{Name: "PA2", Net: "USART2_TX"}, {Name: "PA3", Net: "USART2_RX"},
			}},
			{Ref: "U2", Designator: "U2", Name: "LCD1602-I2C", Description: "1602 液晶屏 PCF8574", Pins: []JLCEDAPin{
				{Name: "GND", Net: "GND"}, {Name: "VCC", Net: "5V"},
				{Name: "SDA", Net: "I2C1_SDA"}, {Name: "SCL", Net: "I2C1_SCL"},
			}},
			{Ref: "U3", Designator: "U3", Name: "NEO-6M", Description: "GNSS GPS 定位模块", Pins: []JLCEDAPin{
				{Name: "VCC", Net: "3V3"}, {Name: "GND", Net: "GND"},
				{Name: "TX", Net: "USART1_RX"}, {Name: "RX", Net: "USART1_TX"},
			}},
			{Ref: "U4", Designator: "U4", Name: "AS608", Description: "指纹识别模块", Pins: []JLCEDAPin{
				{Name: "VCC", Net: "3V3"}, {Name: "GND", Net: "GND"},
				{Name: "TX", Net: "USART2_RX"}, {Name: "RX", Net: "USART2_TX"},
			}},
		},
	}
	proj, _ := jlcBuildProjectFromEDA(doc)
	if proj == nil {
		t.Fatal("build returned nil project")
	}
	byKey := map[string]*Block{}
	for _, b := range proj.Main().Blocks {
		if b.Type == "component.init" {
			byKey[b.Params["component"]+":"+b.Params["model"]] = b
		}
	}
	expect := map[string]struct {
		bus, addr, pin, scl, sda, tx, rx string
	}{
		"lcd_char:LCD1602-I2C": {bus: "I2C1", addr: "0x27", pin: "PB6,PB7", scl: "PB6", sda: "PB7"},
		"gnss:NEO-6M":          {bus: "USART1", addr: "-", pin: "PA9,PA10", tx: "PA9", rx: "PA10"},
		"fingerprint:AS608":    {bus: "USART2", addr: "-", pin: "PA2,PA3", tx: "PA2", rx: "PA3"},
	}
	for key, want := range expect {
		b := byKey[key]
		if b == nil {
			t.Fatalf("missing component.init %s; got keys=%v", key, edaTestCompKeys(byKey))
		}
		if b.Params["bus"] != want.bus || b.Params["address"] != want.addr || b.Params["pin"] != want.pin {
			t.Errorf("%s params bus=%q addr=%q pin=%q, want %+v", key, b.Params["bus"], b.Params["address"], b.Params["pin"], want)
		}
		if b.Params["scl"] != want.scl || b.Params["sda"] != want.sda || b.Params["tx"] != want.tx || b.Params["rx"] != want.rx {
			t.Errorf("%s extra params scl=%q sda=%q tx=%q rx=%q, want %+v", key, b.Params["scl"], b.Params["sda"], b.Params["tx"], b.Params["rx"], want)
		}
	}
	for _, issue := range ValidateProject(proj) {
		if issue.Severity == "error" {
			t.Errorf("validation error: %s", issue.Message)
		}
	}

	gen := GenerateProject(proj)
	mainSrc := generatedFileContent(gen, "Core/Src/main.c")
	for _, line := range strings.Split(mainSrc, "\n") {
		if strings.Contains(line, "LCD1602") || strings.Contains(line, "NEO-6M") || strings.Contains(line, "AS608") {
			t.Logf("generated: %s", strings.TrimSpace(line))
		}
	}
	for _, want := range []string{
		`"LCD1602-I2C", "PB6,PB7", "I2C1", "0x27"`,
		`"NEO-6M", "PA9,PA10", "USART1", "-"`,
		`"AS608", "PA2,PA3", "USART2", "-"`,
	} {
		if !strings.Contains(mainSrc, want) {
			t.Errorf("generated main.c missing %q", want)
		}
	}

	plan := BuildJLCHardwarePlan(doc, proj)
	pins := map[string]JLCPinMuxEntry{}
	for _, p := range plan.PinMux {
		pins[p.Pin] = p
	}
	for pin, want := range map[string]string{
		"PB6": "I2C_SCL", "PB7": "I2C_SDA",
		"PA9": "UART_TX", "PA10": "UART_RX", "PA2": "UART_TX", "PA3": "UART_RX",
	} {
		e, ok := pins[pin]
		if !ok || e.Signal != want {
			t.Errorf("pin %s = %+v, want signal %s", pin, e, want)
		}
	}
	if len(plan.Conflicts) != 0 {
		t.Fatalf("unexpected plan conflicts: %v", plan.Conflicts)
	}
	drivers := strings.Join(plan.Drivers, "\n")
	for _, want := range []string{
		"字符 LCD 驱动 (LCD1602-I2C / PCF8574 I²C)",
		"GNSS 定位模块驱动 (NEO-6M)",
		"指纹识别模块驱动 (AS608)",
	} {
		if !strings.Contains(drivers, want) {
			t.Errorf("plan drivers missing %q in %v", want, plan.Drivers)
		}
	}

	raw, err := os.ReadFile("templates/bsp_stm32.c")
	if err != nil {
		t.Fatalf("read bsp_stm32.c: %v", err)
	}
	bspSrc := string(raw)
	for _, want := range []string{
		"static void bsp_lcd1602_init_i2c(const char *bus, int addr)",
		"bsp_lcd1602_init_i2c(g_comp_bus, g_comp_addr ? g_comp_addr : 0x27);",
		"bsp_lcd1602_print_i2c(g_comp_bus, lcd_addr, val);",
		"bsp_i2c_write_raw(bus, addr, &v, 1);",
	} {
		if !strings.Contains(bspSrc, want) {
			t.Errorf("bsp_stm32.c missing %q", want)
		}
	}
	// 不应再出现重复的 raw I2C 辅助函数定义。
	if got := strings.Count(bspSrc, "void bsp_i2c_write_raw(const char *instance"); got != 1 {
		t.Errorf("bsp_i2c_write_raw definitions = %d, want 1", got)
	}

	// 生成的 LCD1602(PCF8574 I²C) / GNSS / 指纹工程必须能通过真实 ARM GCC 编译。
	if findCompiler("arm-none-eabi-gcc") != nil {
		proj.Settings.Toolchain = "arm-none-eabi-gcc"
		t.Setenv("TILEMCU_FIRMWARE_DIR", t.TempDir())
		res := CompileProject(proj, "auto")
		if res == nil || !res.OK {
			out := ""
			if res != nil {
				out = res.Output
			}
			t.Fatalf("ARM firmware build failed: %+v\n%s", res, out)
		}
		if strings.Contains(strings.ToLower(res.Output), "warning:") {
			t.Fatalf("ARM firmware build emitted warnings:\n%s", res.Output)
		}
	}
}

func edaTestCompKeys(m map[string]*Block) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
