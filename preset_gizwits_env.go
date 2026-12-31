//go:build !js

package main

// buildGizwitsEnvMonitorTemplate 复刻桌面“机智云环境监测与远程窗帘”STM32 工程：
//
//	DHT11 温湿度 PB14
//	BMP280 气压 I2C1(PB6/PB7) 0x76
//	光照强度 ADC1_IN4 PA4（gz_value = 4096 - ADC）
//	MQ-7 一氧化碳 ADC1_IN5 PA5
//	MQ-135 空气质量 ADC1_IN6 PA6（m135_value = 4096 - ADC）
//	OLED SSD1306 I2C PB12/PB13 0x3C（开机标题 + 10 秒后四行实时数据）
//	LED PB0；遮光帘电机 PA11/PA12/PA15
//	USART1(PA9/PA10, 19200) 调试串口，每秒输出 W/S/Q/G/Y/K 数据帧
//	USART3(PB10/PB11) 接原是机智云 WiFi 模组的串口，改用 ESP-01S AT/TCP
//	上报原机智云数据点 JSON，并接收 MODE/CURTAIN/LED 远程控制指令。
func buildGizwitsEnvMonitorTemplate() *Project {
	p := NewProject("gizwits-env-monitor", "STM32F103C8T6")
	// 体积优先优化，避免 Keil armcc6 下 64KB FLASH 溢出（armcc5/armcc6 均需 0 Error）。
	p.Settings.OptLevel = "-Os"
	p.Description = "复刻桌面 STM32 机智云环境监测工程：DHT11 温湿度(PB14)、BMP280 气压(I2C1 PB6/PB7 0x76)、光照 ADC1_CH4(PA4，gz=4096-ADC)、MQ-7 一氧化碳(PA5)、MQ-135 空气质量(PA6，4096-ADC)，OLED(PB12/PB13 0x3C) 开机显示“环境监测 / P20220307423”，10 秒后四行显示气压/温度、光照/湿度、一氧化碳、空气质量；光照 >1000 自动关闭遮光帘(PA11/PA12/PA15)，USART1(PA9/PA10, 19200) 每秒输出 W%2dS%2dQ%4dG%4dY%4dK%4d；USART3(PB10/PB11) 通过 ESP-01S AT 模组向 TCP 服务器上报原机智云数据点 JSON（valueLED/valueCurtain/valueTemp/valueHum/valuePre/valueGZ_Value/valueMQ7_Value/valueMQ135_Value），并接收 MODE=1/0、CURTAIN=1/0、LED=1/0 远程控制指令（MODE=1 为云端控制，MODE=0 为自动模式）。"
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
	nextPort := func(b *Block) string {
		if b != nil && b.Type == "flow.if" {
			return "next"
		}
		return "out"
	}
	var seqConnect func(a, b *Block)
	seqConnect = func(a, b *Block) {
		if a == nil || b == nil {
			return
		}
		link(a.ID, nextPort(a), b.ID, "in")
	}
	seq := func(bs ...*Block) {
		for i := 0; i+1 < len(bs); i++ {
			seqConnect(bs[i], bs[i+1])
		}
	}
	branch := func(ifb *Block, port string, bs ...*Block) {
		if ifb == nil || len(bs) == 0 || bs[0] == nil {
			return
		}
		link(ifb.ID, port, bs[0].ID, "in")
		for i := 0; i+1 < len(bs); i++ {
			seqConnect(bs[i], bs[i+1])
		}
	}

	// ======================= 初始化链 =======================
	initDbgUART := add("uart.init", "调试串口 USART1 (PA9/PA10, 19200)", 40, 40, map[string]string{
		"instance": "USART1", "baud": "19200", "tx": "PA9", "rx": "PA10",
	})
	initATUART := add("uart.init", "ESP-01S AT 串口 USART3 (PB10/PB11, 115200)", 40, 110, map[string]string{
		"instance": "USART3", "baud": "115200", "tx": "PB10", "rx": "PB11",
	})
	initDHT := add("component.init", "DHT11 温湿度 (PB14)", 40, 180, map[string]string{
		"component": "dht", "instance": "dht_env", "model": "DHT11", "pin": "PB14", "bus": "GPIO", "address": "-",
	})
	initBMP := add("component.init", "BMP280 气压 (I2C1 PB6/PB7 0x76)", 40, 250, map[string]string{
		"component": "env_pressure", "instance": "bmp280", "model": "BMP280", "pin": "-", "scl": "PB6", "sda": "PB7", "bus": "I2C1", "address": "0x76",
	})
	initLight := add("component.init", "光照强度 (PA4 ADC1_CH4)", 40, 320, map[string]string{
		"component": "light_adc", "instance": "light_gz", "model": "光敏电阻", "pin": "PA4", "bus": "ADC1", "address": "-",
	})
	initMQ7 := add("component.init", "MQ-7 一氧化碳 (PA5 ADC1_CH5)", 40, 390, map[string]string{
		"component": "mq_gas", "instance": "mq7_co", "model": "MQ-7", "pin": "PA5", "bus": "ADC1", "address": "-",
	})
	initMQ135 := add("component.init", "MQ-135 空气质量 (PA6 ADC1_CH6)", 40, 460, map[string]string{
		"component": "mq_gas", "instance": "mq135_air", "model": "MQ-135", "pin": "PA6", "bus": "ADC1", "address": "-",
	})
	initLED := add("component.init", "状态指示灯 LED (PB0)", 40, 530, map[string]string{
		"component": "led", "instance": "led_status", "model": "LED", "pin": "PB0", "bus": "GPIO", "address": "-",
	})
	initCurtain := add("component.init", "遮光帘电机 (PA11/PA12/PA15)", 40, 600, map[string]string{
		"component": "curtain", "instance": "curtain1", "model": "遮光帘", "pin": "PA11", "pin2": "PA12", "pin3": "PA15", "bus": "GPIO", "address": "-",
	})
	initOLED := add("oled.init", "OLED SSD1306 (PB12/PB13 0x3C 128x64)", 40, 670, map[string]string{
		"instance": "ssd1306", "interface": "I2C", "bus": "I2C1", "address": "0x3C", "driver": "SSD1306",
		"width": "128", "height": "64", "scl": "PB12", "sda": "PB13", "sck": "", "mosi": "", "miso": "", "cs": "",
	})
	fontASCII := add("oled.font_ascii", "导入 ASCII 字库（数字/字母/符号）", 40, 740, map[string]string{})
	fontZh := add("oled.font_chars", "按需导入中文字符", 40, 810, map[string]string{
		"chars": "环境监测气压温度光照一氧化碳空气质量",
	})
	splashClear := add("oled.clear", "开机清屏", 40, 880, map[string]string{"instance": "ssd1306"})
	splashTitle := add("oled.show", "开机第 1 行：环境监测", 40, 950, map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "文本", "text": "环境监测", "font": "16x16", "line": "1", "col": "0", "align": "居中",
	})
	splashID := add("oled.show", "开机第 2 行：P20220307423", 40, 1020, map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "文本", "text": "P20220307423", "font": "16x16", "line": "2", "col": "0", "align": "居中",
	})
	initESP := add("component.init", "ESP-01S WiFi AT 模组 (USART3 PB10/PB11)", 40, 1090, map[string]string{
		"component": "esp8266", "instance": "wifi1", "model": "ESP-01S", "pin": "-", "bus": "USART3", "address": "-",
	})
	atTest := add("at.command", "ESP-01S AT 握手", 40, 1160, map[string]string{
		"instance": "USART3", "command": "AT", "expect": "OK", "timeout_ms": "1000", "variable": "at_ok", "response": "at_resp",
	})
	wifiJoin := add("at.wifi_join", "ESP-01S 连接 WiFi 热点（TileMCU_WiFi）", 40, 1230, map[string]string{
		"instance": "USART3", "ssid": "TileMCU_WiFi", "password": "12345678", "timeout_ms": "15000", "variable": "wifi_ok",
	})
	tcpConnect := add("at.tcp_connect", "ESP-01S 连接 TCP 云服务器（192.168.1.100:8080）", 40, 1300, map[string]string{
		"instance": "USART3", "host": "192.168.1.100", "port": "8080", "timeout_ms": "5000", "variable": "tcp_ok",
	})
	urcListen := add("at.on_urc", "监听云服务器下发数据（+IPD）", 40, 1370, map[string]string{
		"instance": "USART3", "keyword": "+IPD",
	})
	parseRemote := add("code.custom", "解析 MODE / CURTAIN / LED 远程控制指令", 340, 1370, map[string]string{
		"code": "{\n" +
			"    int n = len < 255 ? len : 255;\n" +
			"    memcpy(at_resp, data, (size_t)n);\n" +
			"    at_resp[n] = '\\0';\n" +
			"    if (strstr(at_resp, \"MODE=1\")) mode = 1;\n" +
			"    if (strstr(at_resp, \"MODE=0\")) mode = 0;\n" +
			"    if (strstr(at_resp, \"LED=1\")) led_state = 1;\n" +
			"    if (strstr(at_resp, \"LED=0\")) led_state = 0;\n" +
			"    if (mode == 1) {\n" +
			"        if (strstr(at_resp, \"CURTAIN=1\")) curtain_flag = 1;\n" +
			"        if (strstr(at_resp, \"CURTAIN=0\")) curtain_flag = 0;\n" +
			"    }\n" +
			"}",
	})
	globalVars := add("code.global", "云端 JSON 发送缓冲", 40, 1440, map[string]string{
		"code": "static char cloud_buf[384];",
	})
	initLoop := add("flow.loop", "主循环：1 秒采集/显示/窗帘控制/云上报", 360, 40, map[string]string{"condition": "1"})
	seq(initDbgUART, initATUART, initDHT, initBMP, initLight, initMQ7, initMQ135, initLED, initCurtain, initOLED,
		fontASCII, fontZh, splashClear, splashTitle, splashID, initESP, atTest, wifiJoin, tcpConnect, urcListen, globalVars, initLoop)
	link(urcListen.ID, "isr", parseRemote.ID, "in")

	// ======================= 主循环：采集 =======================
	readTemp := add("component.read", "读 DHT11 温度 (℃)", 560, 40, map[string]string{
		"component": "dht", "instance": "dht_env", "model": "DHT11", "channel": "temperature", "variable": "temp",
	})
	readHumi := add("component.read", "读 DHT11 湿度 (%RH)", 560, 110, map[string]string{
		"component": "dht", "instance": "dht_env", "model": "DHT11", "channel": "humidity", "variable": "humi",
	})
	readPre := add("component.read", "读 BMP280 气压 (Pa)", 560, 180, map[string]string{
		"component": "env_pressure", "instance": "bmp280", "model": "BMP280", "channel": "pressure", "variable": "pre_pa",
	})
	readLight := add("component.read", "读光照 ADC (PA4 CH4)", 560, 250, map[string]string{
		"component": "light_adc", "instance": "light_gz", "model": "光敏电阻", "channel": "raw", "variable": "light_adc",
	})
	readMQ7 := add("component.read", "读 MQ-7 ADC (PA5 CH5)", 560, 320, map[string]string{
		"component": "mq_gas", "instance": "mq7_co", "model": "MQ-7", "channel": "raw", "variable": "m7_value",
	})
	readMQ135 := add("component.read", "读 MQ-135 ADC (PA6 CH6)", 560, 390, map[string]string{
		"component": "mq_gas", "instance": "mq135_air", "model": "MQ-135", "channel": "raw", "variable": "m135_adc",
	})
	calcPre := add("math.op", "气压换算 hPa：pre_hpa = pre_pa / 100", 760, 40, map[string]string{
		"variable": "pre_hpa", "op": "/", "a": "pre_pa", "b": "100",
	})
	calcGz := add("math.op", "光照强度：gz_value = 4096 - light_adc", 760, 110, map[string]string{
		"variable": "gz_value", "op": "-", "a": "4096", "b": "light_adc",
	})
	calcM135 := add("math.op", "空气质量：m135_value = 4096 - m135_adc", 760, 180, map[string]string{
		"variable": "m135_value", "op": "-", "a": "4096", "b": "m135_adc",
	})
	tickAdd := add("math.op", "运行秒计数 tick = tick + 1", 760, 250, map[string]string{
		"variable": "tick", "op": "+", "a": "tick", "b": "1",
	})
	seq(readTemp, readHumi, readPre, readLight, readMQ7, readMQ135, calcPre, calcGz, calcM135, tickAdd)

	// ======================= 主循环：窗帘自动/云端控制 =======================
	ifAutoHigh := add("flow.if", "自动模式且光照 > 1000：关闭遮光帘？", 960, 40, map[string]string{
		"condition": "mode == 0 && gz_value > 1000",
	})
	setCurtain1 := add("flow.set", "curtain_flag = 1（关帘）", 1220, 20, map[string]string{
		"variable": "curtain_flag", "value": "1",
	})
	ifAutoLow := add("flow.if", "自动模式且光照 ≤ 1000：打开遮光帘？", 960, 120, map[string]string{
		"condition": "mode == 0 && gz_value <= 1000",
	})
	setCurtain0 := add("flow.set", "curtain_flag = 0（开帘）", 1220, 100, map[string]string{
		"variable": "curtain_flag", "value": "0",
	})
	ifCurtainChange := add("flow.if", "窗帘状态变化？", 960, 200, map[string]string{
		"condition": "curtain_flag != last_curtain_flag",
	})
	ifNeedClose := add("flow.if", "需要关闭遮光帘？", 1220, 200, map[string]string{
		"condition": "curtain_flag == 1",
	})
	curtainClose := add("component.write", "遮光帘关闭（正转）", 1480, 180, map[string]string{
		"component": "curtain", "instance": "curtain1", "model": "遮光帘", "channel": "action", "value": "close",
	})
	curtainOpen := add("component.write", "遮光帘打开（反转）", 1480, 250, map[string]string{
		"component": "curtain", "instance": "curtain1", "model": "遮光帘", "channel": "action", "value": "open",
	})
	setLastFlag := add("flow.set", "last_curtain_flag = curtain_flag", 1220, 320, map[string]string{
		"variable": "last_curtain_flag", "value": "curtain_flag",
	})
	link(tickAdd.ID, "out", ifAutoHigh.ID, "in")
	branch(ifAutoHigh, "true", setCurtain1)
	link(ifAutoHigh.ID, "next", ifAutoLow.ID, "in")
	branch(ifAutoLow, "true", setCurtain0)
	link(ifAutoLow.ID, "next", ifCurtainChange.ID, "in")
	branch(ifCurtainChange, "true", ifNeedClose)
	branch(ifNeedClose, "true", curtainClose)
	branch(ifNeedClose, "false", curtainOpen)
	link(ifNeedClose.ID, "next", setLastFlag.ID, "in")

	// ======================= 主循环：LED / OLED 显示 =======================
	ifLed := add("flow.if", "LED 点亮？", 960, 420, map[string]string{"condition": "led_state == 1"})
	ledOn := add("component.write", "LED 点亮 PB0", 1220, 400, map[string]string{
		"component": "led", "instance": "led_status", "model": "LED", "channel": "on_off", "value": "1",
	})
	ledOff := add("component.write", "LED 熄灭 PB0", 1220, 470, map[string]string{
		"component": "led", "instance": "led_status", "model": "LED", "channel": "on_off", "value": "0",
	})
	branch(ifLed, "true", ledOn)
	branch(ifLed, "false", ledOff)
	link(ifCurtainChange.ID, "next", ifLed.ID, "in")

	ifDisplay := add("flow.if", "上电 10 秒后刷新 OLED 四行数据？", 960, 560, map[string]string{"condition": "tick >= 10"})
	showLine1 := add("oled.show", "OLED 第 1 行：气压 + 温度", 1220, 540, map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "自动", "text": "气压%4d温度%2d", "args": "pre_hpa, temp", "font": "16x16", "line": "1", "col": "0",
	})
	showLine2 := add("oled.show", "OLED 第 2 行：光照 + 湿度", 1220, 610, map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "自动", "text": "光照%4d湿度%2d", "args": "gz_value, humi", "font": "16x16", "line": "2", "col": "0",
	})
	showLine3 := add("oled.show", "OLED 第 3 行：一氧化碳", 1220, 680, map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "自动", "text": "一氧化碳%4dppm", "args": "m7_value", "font": "16x16", "line": "3", "col": "0",
	})
	showLine4 := add("oled.show", "OLED 第 4 行：空气质量", 1220, 750, map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "自动", "text": "空气质量%4dppm", "args": "m135_value", "font": "16x16", "line": "4", "col": "0",
	})
	branch(ifDisplay, "true", showLine1, showLine2, showLine3, showLine4)
	link(ifLed.ID, "next", ifDisplay.ID, "in")

	// ======================= 主循环：云端上报 + 调试串口 =======================
	ifReport := add("flow.if", "TCP 已连接且每 5 秒上报机智云数据点 JSON？", 960, 850, map[string]string{
		"condition": "tcp_ok == 1 && (tick % 5 == 0)",
	})
	reportCloud := add("code.custom", "ESP-01S AT 上报 dataPoint JSON 到云服务器", 1220, 830, map[string]string{
		"code": "snprintf(cloud_buf, sizeof(cloud_buf),\n" +
			"    \"{\\\"valueLED\\\":%d,\\\"valueCurtain\\\":%d,\\\"valueTemp\\\":%d,\\\"valueHum\\\":%d,\"\n" +
			"    \"\\\"valuePre\\\":%d,\\\"valueGZ_Value\\\":%d,\\\"valueMQ7_Value\\\":%d,\"\n" +
			"    \"\\\"valueMQ135_Value\\\":%d,\\\"mode\\\":%d}\\n\",\n" +
			"    led_state, curtain_flag, temp, humi, pre_hpa, gz_value, m7_value, m135_value, mode);\n" +
			"tcp_sent = tile_at_tcp_send(\"USART3\", cloud_buf);",
	})
	debugSend := add("uart.send", "USART1 每秒输出 W/S/Q/G/Y/K 数据帧", 1220, 920, map[string]string{
		"instance": "USART1", "encoding": "GBK（串口助手默认）",
		"data": "W%2dS%2dQ%4dG%4dY%4dK%4d\r\n",
		"args": "temp, humi, pre_hpa, gz_value, m7_value, m135_value",
	})
	delayBlock := add("flow.delay", "采样周期 1000ms（复刻原工程 delay_ms(1000)）", 960, 985, map[string]string{"ms": "1000"})
	branch(ifReport, "true", reportCloud)
	link(ifReport.ID, "next", debugSend.ID, "in")
	link(debugSend.ID, "out", delayBlock.ID, "in")
	link(ifDisplay.ID, "next", ifReport.ID, "in")

	// ======================= 工程变量 =======================
	p.AddVariable("temp", "int", "0", "DHT11 温度（℃）")
	p.AddVariable("humi", "int", "0", "DHT11 相对湿度（%RH）")
	p.AddVariable("pre_pa", "int", "0", "BMP280 原始气压（Pa）")
	p.AddVariable("pre_hpa", "int", "0", "BMP280 气压（hPa，原工程 Pre）")
	p.AddVariable("light_adc", "int", "0", "光照传感器 ADC 原始值（PA4 CH4）")
	p.AddVariable("gz_value", "int", "0", "光照强度值 = 4096 - light_adc（原工程 gz_value）")
	p.AddVariable("m7_value", "int", "0", "MQ-7 一氧化碳检测值（PA5 CH5 ADC）")
	p.AddVariable("m135_adc", "int", "0", "MQ-135 ADC 原始值（PA6 CH6）")
	p.AddVariable("m135_value", "int", "0", "空气质量值 = 4096 - m135_adc（原工程 m135_value）")
	p.AddVariable("tick", "int", "0", "主循环运行秒计数（原工程 t）")
	p.AddVariable("mode", "int", "0", "0=自动窗帘模式 1=云端远程控制模式（原工程 mode）")
	p.AddVariable("curtain_flag", "int", "0", "遮光帘目标状态：1=关闭 0=打开（原工程 curtain_flag）")
	p.AddVariable("last_curtain_flag", "int", "0", "遮光帘上次执行状态")
	p.AddVariable("led_state", "int", "1", "LED 状态（原工程 valueLED=!LED0，上电默认 1）")
	p.AddVariable("at_ok", "int", "0", "ESP-01S AT 握手结果")
	p.AddVariable("wifi_ok", "int", "0", "ESP-01S WiFi 连接结果")
	p.AddVariable("tcp_ok", "int", "0", "TCP 云服务器连接结果")
	p.AddVariable("tcp_sent", "int", "0", "最近一次 TCP 上报结果")
	p.NormalizeVariables()
	return p
}

func init() {
	presetProjectTemplateMeta = append(presetProjectTemplateMeta, ProjectTemplate{
		ID:          "pro-gizwits-env-monitor",
		Name:        "机智云环境监测与远程窗帘（DHT11/BMP280/MQ-7/MQ-135 + OLED + ESP-01S）",
		Category:    TemplateCategoryProjects,
		Badge:       "机智云环境站",
		Chip:        "STM32F103C8T6",
		Description: "复刻桌面机智云环境监测工程：DHT11 温湿度(PB14)、BMP280 气压(I2C1 PB6/PB7 0x76)、光照(PA4 ADC，gz=4096-ADC)、MQ-7(PA5)、MQ-135(PA6，4096-ADC)，OLED(PB12/PB13 0x3C) 开机显示标题/编号、10 秒后四行显示全部数据；光照>1000 自动关闭遮光帘(PA11/PA12/PA15)；USART1(PA9/PA10,19200) 每秒输出 W/S/Q/G/Y/K 帧；USART3(PB10/PB11) 通过 ESP-01S AT 模组 TCP 上报原机智云数据点 JSON，并接收 MODE=1/0、CURTAIN=1/0、LED=1/0 远程控制指令。",
		Build:       presetJSONBuilder("pro-gizwits-env-monitor"),
	})
}
