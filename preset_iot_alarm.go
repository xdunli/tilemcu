//go:build !js

package main

// buildESP8266AlarmTemplate builds a complete STM32 + ESP-01S IoT smoke alarm
// reference project. ESP8266 is used as a UART AT Wi-Fi module here (not as the
// main MCU), which is the most common role when an STM32 is the main controller.
func buildESP8266AlarmTemplate() *Project {
	p := NewProject("iot-smoke-alarm", "STM32F103C8T6")
	p.Description = "物联网烟雾报警系统：STM32F103 主控，MQ-2 烟雾/可燃气体 + DHT11 温湿度 + HC-SR501 人体感应，OLED 显示，TTP223 按键消音，LED + 蜂鸣器分级声光报警；ESP-01S 作为 UART2（PA2/PA3）AT Wi-Fi 模组接入网络并上报报警。默认热点 TileMCU_WiFi / 12345678，TCP 服务器 192.168.1.100:8080，可在积木参数里直接修改。"
	main := p.Main()

	add := func(typ, label string, x, y float32, params map[string]string) *Block {
		b := p.AddBlock(main, typ, x, y)
		if b == nil {
			return nil
		}
		if label != "" {
			b.Label = label
		}
		for k, v := range params {
			b.Params[k] = v
		}
		return b
	}
	link := func(from, fromPort, to, toPort string) {
		if from == "" || to == "" {
			return
		}
		p.AddEdge(main, from, fromPort, to, toPort)
	}
	chain := func(port string, bs ...*Block) {
		for i := 0; i+1 < len(bs); i++ {
			if bs[i] == nil || bs[i+1] == nil {
				continue
			}
			fromPort := "out"
			if i == 0 && port != "" {
				fromPort = port
			}
			link(bs[i].ID, fromPort, bs[i+1].ID, "in")
		}
	}

	// ---------------- 初始化链 ----------------
	initDHT := add("component.init", "DHT11 温湿度 (PA0)", 40, 40, map[string]string{
		"component": "dht", "instance": "dht_room", "model": "DHT11", "pin": "PA0", "bus": "GPIO", "address": "-",
	})
	initMQ := add("component.init", "MQ-2 烟雾/可燃气体 (PA1 ADC1)", 40, 110, map[string]string{
		"component": "mq_gas", "instance": "mq_smoke", "model": "MQ-2", "pin": "PA1", "bus": "ADC1", "address": "-",
	})
	initPIR := add("component.init", "HC-SR501 人体感应 (PB12)", 40, 180, map[string]string{
		"component": "pir", "instance": "pir_room", "model": "HC-SR501", "pin": "PB12", "bus": "GPIO", "address": "-",
	})
	initKey := add("component.init", "TTP223 消音/确认按键 (PB13)", 40, 250, map[string]string{
		"component": "touch", "instance": "key_mute", "model": "TTP223", "pin": "PB13", "bus": "GPIO", "address": "-",
	})
	initBuzzer := add("component.init", "有源蜂鸣器 (PB0)", 40, 320, map[string]string{
		"component": "buzzer", "instance": "buzzer_alarm", "model": "有源蜂鸣器", "pin": "PB0", "bus": "GPIO", "address": "-",
	})
	initLED := add("component.init", "报警指示灯 LED (PA5)", 40, 390, map[string]string{
		"component": "led", "instance": "led_alarm", "model": "LED", "pin": "PA5", "bus": "GPIO", "address": "-",
	})
	initOLED := add("oled.init", "OLED SSD1306 (I2C1 0x3C 128x64)", 40, 460, map[string]string{
		"instance": "ssd1306", "interface": "I2C", "bus": "I2C1", "address": "0x3C", "driver": "SSD1306",
		"width": "128", "height": "64", "scl": "", "sda": "", "sck": "", "mosi": "", "miso": "", "cs": "",
	})
	initDbgUART := add("uart.init", "调试串口 USART1 (PA9/PA10)", 40, 530, map[string]string{
		"instance": "USART1", "baud": "115200", "tx": "PA9", "rx": "PA10",
	})
	initATUART := add("uart.init", "ESP-01S AT 串口 USART2 (PA2/PA3)", 40, 600, map[string]string{
		"instance": "USART2", "baud": "115200", "tx": "PA2", "rx": "PA3",
	})
	initESP := add("component.init", "ESP-01S WiFi AT 模组 (USART2)", 40, 670, map[string]string{
		"component": "esp8266", "instance": "wifi1", "model": "ESP-01S", "pin": "-", "bus": "USART2", "address": "-",
	})
	atTest := add("at.command", "ESP8266 AT 握手", 40, 740, map[string]string{
		"instance": "USART2", "command": "AT", "expect": "OK", "timeout_ms": "1000", "variable": "at_ok", "response": "at_resp",
	})
	initWiFi := add("at.wifi_join", "ESP-01S 连接 WiFi 热点", 40, 810, map[string]string{
		"instance": "USART2", "ssid": "TileMCU_WiFi", "password": "12345678", "timeout_ms": "15000", "variable": "wifi_ok",
	})
	initTCP := add("at.tcp_connect", "ESP-01S 建立 TCP 连接", 40, 880, map[string]string{
		"instance": "USART2", "host": "192.168.1.100", "port": "8080", "timeout_ms": "5000", "variable": "tcp_ok",
	})
	initLoop := add("flow.loop", "主循环：采集 + 分级报警 + 联网上报", 360, 40, map[string]string{"condition": "1"})
	initSeq := []*Block{initDHT, initMQ, initPIR, initKey, initBuzzer, initLED, initOLED, initDbgUART, initATUART, initESP, atTest, initWiFi, initTCP, initLoop}
	chain("", initSeq...)

	// ---------------- 主循环：采集与显示 ----------------
	readTemp := add("component.read", "读取 DHT11 温度 ×10", 560, 40, map[string]string{
		"component": "dht", "instance": "dht_room", "model": "DHT11", "channel": "temperature_x10", "variable": "temp_x10",
	})
	readHumi := add("component.read", "读取 DHT11 湿度", 560, 110, map[string]string{
		"component": "dht", "instance": "dht_room", "model": "DHT11", "channel": "humidity", "variable": "humi",
	})
	readSmoke := add("component.read", "读取 MQ-2 烟雾浓度 ppm", 560, 180, map[string]string{
		"component": "mq_gas", "instance": "mq_smoke", "model": "MQ-2", "channel": "ppm", "variable": "smoke_ppm",
	})
	readPIR := add("component.read", "读取 HC-SR501 人员状态", 560, 250, map[string]string{
		"component": "pir", "instance": "pir_room", "model": "HC-SR501", "channel": "motion", "variable": "motion_state",
	})
	readKey := add("component.read", "读取 TTP223 按键状态", 560, 320, map[string]string{
		"component": "touch", "instance": "key_mute", "model": "TTP223", "channel": "state", "variable": "key_state",
	})
	showTitle := add("oled.show", "OLED 第 1 行：标题", 800, 40, map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "文本", "text": "IoT Alarm", "font": "16x16", "line": "1", "col": "0",
	})
	showSmoke := add("oled.show", "OLED 第 2 行：烟雾浓度", 800, 110, map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "数字", "text": "smoke_ppm", "font": "16x16", "line": "2", "col": "0",
	})
	showTemp := add("oled.show", "OLED 第 3 行：温度 ×10", 800, 180, map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "数字", "text": "temp_x10", "font": "16x16", "line": "3", "col": "0",
	})
	showLevel := add("oled.show", "OLED 第 4 行：报警等级", 800, 250, map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "数字", "text": "alarm_level", "font": "16x16", "line": "4", "col": "0",
	})
	logAlarm := add("uart.send", "USART1 输出报警数据日志", 800, 320, map[string]string{
		"instance": "USART1", "data": "ALARM smoke=%d temp_x10=%d motion=%d level=%d\r\n",
		"args": "smoke_ppm, temp_x10, motion_state, alarm_level", "encoding": "GBK（串口助手默认）",
	})
	chain("body", readTemp, readHumi, readSmoke, readPIR, readKey, showTitle, showSmoke, showTemp, showLevel, logAlarm)

	// ---------------- 主循环：消音、分级报警与联网上报 ----------------
	ifKey := add("flow.if", "按下消音键？", 1060, 40, map[string]string{"condition": "key_state == 1"})
	muteSet := add("flow.set", "本地消音确认 mute_flag = 1", 1320, 20, map[string]string{"variable": "mute_flag", "value": "1"})

	ifSevere := add("flow.if", "重度报警：烟雾 ≥ 600 或温度 ≥ 60℃？", 1060, 140, map[string]string{
		"condition": "smoke_ppm >= smoke_high_threshold || temp_x10 >= 600",
	})
	levelSevere := add("flow.set", "alarm_level = 2", 1320, 120, map[string]string{"variable": "alarm_level", "value": "2"})
	levelClear := add("flow.set", "alarm_level = 0（未达重度）", 1320, 190, map[string]string{"variable": "alarm_level", "value": "0"})

	ifMild := add("flow.if", "轻度报警：烟雾 ≥ 300 或温度 ≥ 45℃ 或有人？", 1060, 270, map[string]string{
		"condition": "alarm_level < 2 && (smoke_ppm >= smoke_threshold || temp_x10 >= 450 || motion_state == 1)",
	})
	levelMild := add("flow.set", "alarm_level = 1", 1320, 250, map[string]string{"variable": "alarm_level", "value": "1"})

	ifSafe := add("flow.if", "警情解除则清除消音状态？", 1060, 370, map[string]string{
		"condition": "alarm_level == 0 && smoke_ppm < smoke_threshold && motion_state == 0",
	})
	muteClear := add("flow.set", "mute_flag = 0", 1320, 350, map[string]string{"variable": "mute_flag", "value": "0"})

	ifLED := add("flow.if", "报警指示灯控制", 1060, 470, map[string]string{"condition": "alarm_level > 0"})
	ledOn := add("component.write", "LED 报警亮", 1320, 450, map[string]string{
		"component": "led", "instance": "led_alarm", "model": "LED", "channel": "on_off", "value": "1",
	})
	ledOff := add("component.write", "LED 正常灭", 1320, 520, map[string]string{
		"component": "led", "instance": "led_alarm", "model": "LED", "channel": "on_off", "value": "0",
	})

	ifBuzzer := add("flow.if", "蜂鸣器控制（消音时只亮灯不响）", 1060, 590, map[string]string{
		"condition": "alarm_level > 0 && mute_flag == 0",
	})
	buzzerOn := add("component.write", "蜂鸣器报警响", 1320, 570, map[string]string{
		"component": "buzzer", "instance": "buzzer_alarm", "model": "有源蜂鸣器", "channel": "on_off", "value": "1",
	})
	buzzerOff := add("component.write", "蜂鸣器静音", 1320, 640, map[string]string{
		"component": "buzzer", "instance": "buzzer_alarm", "model": "有源蜂鸣器", "channel": "on_off", "value": "0",
	})

	ifUpload := add("flow.if", "报警且 TCP 在线：通过 ESP-01S 上报", 1060, 710, map[string]string{
		"condition": "alarm_level > 0 && tcp_ok == 1",
	})
	tcpSend := add("at.tcp_send", "ESP-01S AT 发送报警数据", 1320, 690, map[string]string{
		"instance": "USART2", "data": "ALARM:smoke/temp/motion", "variable": "tcp_sent",
	})
	delay := add("flow.delay", "采样周期 1000ms", 1060, 810, map[string]string{"ms": "1000"})

	// 主循环末尾 → 第一个判断
	link(logAlarm.ID, "out", ifKey.ID, "in")
	// 判断之间的“继续”链
	link(ifKey.ID, "true", muteSet.ID, "in")
	link(ifKey.ID, "next", ifSevere.ID, "in")
	link(ifSevere.ID, "true", levelSevere.ID, "in")
	link(ifSevere.ID, "false", levelClear.ID, "in")
	link(ifSevere.ID, "next", ifMild.ID, "in")
	link(ifMild.ID, "true", levelMild.ID, "in")
	link(ifMild.ID, "next", ifSafe.ID, "in")
	link(ifSafe.ID, "true", muteClear.ID, "in")
	link(ifSafe.ID, "next", ifLED.ID, "in")
	link(ifLED.ID, "true", ledOn.ID, "in")
	link(ifLED.ID, "false", ledOff.ID, "in")
	link(ifLED.ID, "next", ifBuzzer.ID, "in")
	link(ifBuzzer.ID, "true", buzzerOn.ID, "in")
	link(ifBuzzer.ID, "false", buzzerOff.ID, "in")
	link(ifBuzzer.ID, "next", ifUpload.ID, "in")
	link(ifUpload.ID, "true", tcpSend.ID, "in")
	link(ifUpload.ID, "next", delay.ID, "in")

	p.AddVariable("smoke_ppm", "int", "0", "MQ-2 烟雾/可燃气体估算浓度 ppm")
	p.AddVariable("temp_x10", "int", "0", "DHT11 温度 ×10（250 = 25.0℃）")
	p.AddVariable("humi", "int", "0", "DHT11 相对湿度 %RH")
	p.AddVariable("motion_state", "int", "0", "HC-SR501 人员感应 1=有人 0=无人")
	p.AddVariable("key_state", "int", "0", "TTP223 消音/确认按键 1=按下")
	p.AddVariable("smoke_threshold", "int", "300", "轻度报警烟雾阈值（可远程或手动修改）")
	p.AddVariable("smoke_high_threshold", "int", "600", "重度报警烟雾阈值")
	p.AddVariable("alarm_level", "int", "0", "当前报警等级 0=正常 1=轻度 2=重度")
	p.AddVariable("mute_flag", "int", "0", "本地消音标志 1=蜂鸣器静音但保持灯光")
	p.NormalizeVariables()
	return p
}

func init() {
	presetProjectTemplateMeta = append(presetProjectTemplateMeta, ProjectTemplate{
		ID:          "pro-iot-smoke-alarm-esp8266",
		Name:        "物联网烟雾报警系统（STM32 + ESP-01S AT 联网）",
		Category:    TemplateCategoryProjects,
		Badge:       "IoT报警",
		Chip:        "STM32F103C8T6",
		Description: "STM32F103 主控：MQ-2 烟雾 + DHT11 温湿度 + HC-SR501 人体感应，OLED 显示，TTP223 按键消音，LED + 蜂鸣器分级报警；ESP-01S 作为 UART2 AT Wi-Fi 模组（不是主控芯片）连接热点并 TCP 上报报警。",
		Build:       presetJSONBuilder("pro-iot-smoke-alarm-esp8266"),
	})
}
