//go:build !js

package main

// Helpers and registration for the second batch of user-requested graduation
// project examples. Every example is built from native TileMCU block graphs via
// buildUxProject (see preset_user_examples.go), never from imported C dumps.

func uxRFID(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "MFRC522 RFID 读卡 (SPI1 CS " + pin + ")", Component: "rfid", Instance: inst, Model: "MFRC522", Bus: "SPI1", Address: "-", Pin: pin}
}

func uxGNSS(inst string) uxComp {
	return uxComp{Key: inst, Label: "ATGM336H GPS 定位 (USART3 PB10/PB11)", Component: "gnss", Instance: inst, Model: "ATGM336H", Bus: "USART3", Address: "-", Pin: "-", TX: "PB10", RX: "PB11"}
}

func uxMLX(inst string) uxComp {
	return uxComp{Key: inst, Label: "MLX90640 红外热成像 (I2C1 0x33)", Component: "ir_temp", Instance: inst, Model: "MLX90640", Bus: "I2C1", Address: "0x33", Pin: "-", SCL: "PB6", SDA: "PB7"}
}

func uxIRTrack(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "TCRT5000 红外感应/循迹 (" + pin + ")", Component: "ir_obstacle", Instance: inst, Model: "TCRT5000", Bus: "GPIO", Address: "-", Pin: pin}
}

func uxHall(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "A3144 霍尔门磁 (" + pin + ")", Component: "hall", Instance: inst, Model: "A3144", Bus: "GPIO", Address: "-", Pin: pin}
}

func uxRTC(inst string) uxComp {
	return uxComp{Key: inst, Label: "DS3231 RTC 实时时钟 (I2C1 0x68)", Component: "rtc", Instance: inst, Model: "DS3231", Bus: "I2C1", Address: "0x68", Pin: "-", SCL: "PB6", SDA: "PB7"}
}

func uxSD(inst string) uxComp {
	return uxComp{Key: inst, Label: "TF/SD 卡电子书存储 (SPI1 CS PA4)", Component: "sdcard", Instance: inst, Model: "TF Card", Bus: "SPI1", Address: "-", Pin: "PA4"}
}

func uxWireless(inst string) uxComp {
	return uxComp{Key: inst, Label: "ESP-01S 无线串口模组 (USART2 PA2/PA3)", Component: "wireless_uart", Instance: inst, Model: "ESP-01S", Bus: "USART2", Address: "-", Pin: "-", TX: "PA2", RX: "PA3"}
}

func uxWirelessBus(inst, bus, tx, rx string) uxComp {
	return uxComp{Key: inst, Label: "ESP-01S 无线串口模组 (" + bus + " " + tx + "/" + rx + ")", Component: "wireless_uart", Instance: inst, Model: "ESP-01S", Bus: bus, Address: "-", Pin: "-", TX: tx, RX: rx}
}

func uxCamera(inst string) uxComp {
	return uxComp{Key: inst, Label: "OpenMV/OCR 视觉模组 (USART2 PA2/PA3)", Component: "camera", Instance: inst, Model: "OpenMV", Bus: "USART2", Address: "-", Pin: "-", TX: "PA2", RX: "PA3"}
}

func uxVoiceBus(inst, bus, tx, rx string) uxComp {
	return uxComp{Key: inst, Label: "SU-03T 离线语音模块 (" + bus + " " + tx + "/" + rx + ")", Component: "sound", Instance: inst, Model: "SU-03T", Bus: bus, Address: "-", Pin: "-", TX: tx, RX: rx}
}

func uxDO(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "SEN0237 溶解氧传感器 (" + pin + " ADC1)", Component: "dissolved_oxygen", Instance: inst, Model: "SEN0237", Bus: "ADC1", Address: "-", Pin: pin}
}

func uxWS2812(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "WS2812B 状态灯带 (" + pin + ")", Component: "led", Instance: inst, Model: "WS2812B", Bus: "GPIO", Address: "-", Pin: pin}
}

func uxDust(inst string) uxComp {
	return uxComp{Key: inst, Label: "PMS5003 粉尘传感器 (USART3 PB10/PB11)", Component: "dust_uart", Instance: inst, Model: "PMS5003", Bus: "USART3", Address: "-", Pin: "-", TX: "PB10", RX: "PB11"}
}

func uxDACADC(inst string) uxComp {
	return uxComp{Key: inst, Label: "ADS1115 16位 ADC 采集 (I2C1 0x48)", Component: "dac_adc", Instance: inst, Model: "ADS1115", Bus: "I2C1", Address: "0x48", Pin: "-", SCL: "PB6", SDA: "PB7"}
}

func uxVibration(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "SW-420 震动传感器 (" + pin + ")", Component: "vibration", Instance: inst, Model: "SW-420", Bus: "GPIO", Address: "-", Pin: pin}
}

func uxPowerADC(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "ZMPT101B 交流电压采样 (" + pin + " ADC1)", Component: "power_adc", Instance: inst, Model: "ZMPT101B", Bus: "ADC1", Address: "-", Pin: pin}
}

func uxKeypad(inst, pin, pin2 string) uxComp {
	return uxComp{Key: inst, Label: "4x4 矩阵键盘 (" + pin + "/" + pin2 + ")", Component: "input_hid", Instance: inst, Model: "4x4 矩阵键盘", Bus: "GPIO", Address: "-", Pin: pin, Pin2: pin2}
}

var topicProjects = append(append([]uxSpec{}, topicProjectsPart1...), topicProjectsPart2...)

func init() {
	for _, s := range topicProjects {
		s := s
		presetProjectTemplateMeta = append(presetProjectTemplateMeta, ProjectTemplate{
			ID: s.ID, Name: s.Name, Category: TemplateCategoryProjects, Badge: s.Badge, Chip: s.Chip, Description: s.Desc,
			Build: presetJSONBuilder(s.ID),
		})
	}
}

var topicSpecByID = func() map[string]uxSpec {
	m := map[string]uxSpec{}
	for _, s := range topicProjects {
		m[s.ID] = s
	}
	return m
}()
