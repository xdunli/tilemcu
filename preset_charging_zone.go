//go:build !js

package main

// buildChargingZoneTemplate builds 《基于STM32的充电区多气体热失控预警系统设计》
// completely from native TileMCU blocks (including the app protocol helpers as
// TileMCU file-scope native-code blocks, no imported source files).
//
// STM32F103C8T6 pin map:
//   DHT11 温湿度              PA0
//   MQ-7 一氧化碳 (CO)        PA1  (ADC1_IN1)
//   MQ-135 VOC/电解液蒸气     PA4  (ADC1_IN4)
//   MQ-2 烟雾/可燃气体        PA5  (ADC1_IN5)
//   火焰传感器                PA6  (ADC1_IN6)
//   HC-SR501 PIR 人体检测     PB0
//   ESP-01S WiFi (USART2)     TX PA2 / RX PA3
//   SSD1306 OLED (I2C1)       SCL PB6 / SDA PB7 / 0x3C
//   继电器1 + 水泵喷淋        PB9 (继电器) + PB10 (水泵)
//   继电器2 + 风扇通风        PB11 (继电器) + PA7 (风扇 PWM TIM3_CH2)
//   蜂鸣器                    PB12
//   LED 报警灯                PB13
//   按键 KEY1 模式/页面       PA8
//   按键 KEY2 阈值加           PA11
//   按键 KEY3 阈值减           PA12
//   按键 KEY4 确认/消音        PB1
//   按键 KEY5 布防/撤防        PB8
//   调试串口 USART1           TX PA9 / RX PA10
func buildChargingZoneTemplate() *Project {
	p := NewProject("charging-zone-gas-warning", "STM32F103C8T6")
	// 复杂综合工程默认用 -Os（体积优先优化），确保 Keil armcc5/armcc6 与 GCC 导出后代码体积能控制在 STM32F103C8T6 的 64KB Flash 内。
	p.Settings.OptLevel = "-Os"
	p.Description = "基于STM32的充电区多气体热失控预警系统：MQ-7 CO(PA1) + MQ-135 VOC(PA4) + MQ-2 烟雾(PA5) + 火焰(PA6) + DHT11 温湿度(PA0) + HC-SR501 PIR(PB0)；OLED(I2C1 PB6/PB7) 四页面显示，5 按键(PA8/PA11/PA12/PB1/PB8)设置阈值、布防撤防、确认/消音；蜂鸣器 PB12 + LED PB13 分级声光报警；继电器 PB9/PB11 + 水泵 PB10 + 风扇 PA7 喷淋降温/通风稀释联动；ESP-01S(USART2 PA2/PA3) 与 APP 双向通信（上报名项数据并接收阈值/布防/手动控制指令）；USART1(PA9/PA10) 调试日志。默认热点 TileMCU_WiFi/12345678，APP TCP 服务器 192.168.1.100:8080，可在积木参数中修改。"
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
	// nextPort returns the natural continuation port of a block in a sequence.
	nextPort := func(b *Block) string {
		if b == nil {
			return "out"
		}
		switch b.Type {
		case "flow.if":
			return "next"
		case "flow.loop":
			return "out"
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
	initSeq := []*Block{
		add("uart.init", "调试串口 USART1 (PA9/PA10)", 40, 40, map[string]string{
			"instance": "USART1", "baud": "115200", "tx": "PA9", "rx": "PA10",
		}),
		add("oled.init", "OLED SSD1306 (I2C1 PB6/PB7 0x3C 128x64)", 40, 110, map[string]string{
			"instance": "ssd1306", "interface": "I2C", "bus": "I2C1", "address": "0x3C", "driver": "SSD1306",
			"width": "128", "height": "64", "scl": "PB6", "sda": "PB7", "sck": "", "mosi": "", "miso": "", "cs": "",
		}),
		add("oled.font_chars", "按需导入 OLED 字库（页面动态文本所需字符）", 40, 180, map[string]string{
			"chars": "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ:<>+-&",
		}),
		add("component.init", "DHT11 温湿度 (PA0)", 40, 250, map[string]string{
			"component": "dht", "instance": "dht_env", "model": "DHT11", "pin": "PA0", "bus": "GPIO", "address": "-",
		}),
		add("component.init", "MQ-7 一氧化碳 CO (PA1 ADC1)", 40, 320, map[string]string{
			"component": "mq_gas", "instance": "mq_co", "model": "MQ-7", "pin": "PA1", "bus": "ADC1", "address": "-",
		}),
		add("component.init", "MQ-135 空气质量/VOC (PA4 ADC1)", 40, 390, map[string]string{
			"component": "mq_gas", "instance": "mq_voc", "model": "MQ-135", "pin": "PA4", "bus": "ADC1", "address": "-",
		}),
		add("component.init", "MQ-2 烟雾/可燃气体 (PA5 ADC1)", 40, 460, map[string]string{
			"component": "mq_gas", "instance": "mq_smoke", "model": "MQ-2", "pin": "PA5", "bus": "ADC1", "address": "-",
		}),
		add("component.init", "火焰传感器 (PA6 ADC1)", 40, 530, map[string]string{
			"component": "flame", "instance": "flame1", "model": "YG1006", "pin": "PA6", "bus": "ADC1", "address": "-",
		}),
		add("component.init", "HC-SR501 人体检测 PIR (PB0)", 40, 600, map[string]string{
			"component": "pir", "instance": "pir1", "model": "HC-SR501", "pin": "PB0", "bus": "GPIO", "address": "-",
		}),
		add("uart.init", "ESP-01S AT 串口 USART2 (PA2/PA3)", 40, 670, map[string]string{
			"instance": "USART2", "baud": "115200", "tx": "PA2", "rx": "PA3",
		}),
		add("component.init", "ESP-01S WiFi AT 模组 (USART2)", 40, 740, map[string]string{
			"component": "esp8266", "instance": "wifi1", "model": "ESP-01S", "pin": "-", "bus": "USART2", "address": "-",
		}),
		add("at.command", "ESP8266 AT 握手", 40, 810, map[string]string{
			"instance": "USART2", "command": "AT", "expect": "OK", "timeout_ms": "1000", "variable": "at_ok", "response": "at_resp",
		}),
		add("at.wifi_join", "ESP-01S 连接 WiFi 热点（按实际修改 SSID/密码）", 40, 880, map[string]string{
			"instance": "USART2", "ssid": "TileMCU_WiFi", "password": "12345678", "timeout_ms": "15000", "variable": "wifi_ok",
		}),
		add("at.tcp_connect", "连接 APP/服务器 TCP（按实际修改 IP/端口）", 40, 950, map[string]string{
			"instance": "USART2", "host": "192.168.1.100", "port": "8080", "timeout_ms": "5000", "variable": "tcp_ok",
		}),
		add("component.init", "水泵继电器 (PB9)", 40, 1020, map[string]string{
			"component": "relay", "instance": "relay_pump", "model": "继电器模块", "pin": "PB9", "bus": "GPIO", "address": "-",
		}),
		add("component.init", "喷淋水泵 (PB10)", 40, 1090, map[string]string{
			"component": "pump", "instance": "pump1", "model": "水泵", "pin": "PB10", "bus": "GPIO", "address": "-",
		}),
		add("component.init", "风扇继电器 (PB11)", 40, 1160, map[string]string{
			"component": "relay", "instance": "relay_fan", "model": "继电器模块", "pin": "PB11", "bus": "GPIO", "address": "-",
		}),
		add("component.init", "通风风扇 (PA7 TIM3_CH2 PWM)", 40, 1230, map[string]string{
			"component": "fan", "instance": "fan1", "model": "风扇", "pin": "PA7", "bus": "TIM3", "address": "-",
		}),
		add("component.init", "有源蜂鸣器 (PB12)", 40, 1300, map[string]string{
			"component": "buzzer", "instance": "buzzer1", "model": "有源蜂鸣器", "pin": "PB12", "bus": "GPIO", "address": "-",
		}),
		add("component.init", "LED 报警指示灯 (PB13)", 40, 1370, map[string]string{
			"component": "led", "instance": "led_alarm", "model": "LED", "pin": "PB13", "bus": "GPIO", "address": "-",
		}),
		add("key.init", "KEY1 模式/页面 (PA8)", 40, 1440, map[string]string{
			"index": "0", "pin": "PA8", "active": "低电平有效（按下接地）", "pull": "内部上拉", "debounce_ms": "20", "long_ms": "800", "double_ms": "250",
		}),
		add("key.init", "KEY2 阈值加 (PA11)", 40, 1510, map[string]string{
			"index": "1", "pin": "PA11", "active": "低电平有效（按下接地）", "pull": "内部上拉", "debounce_ms": "20", "long_ms": "800", "double_ms": "250",
		}),
		add("key.init", "KEY3 阈值减 (PA12)", 40, 1580, map[string]string{
			"index": "2", "pin": "PA12", "active": "低电平有效（按下接地）", "pull": "内部上拉", "debounce_ms": "20", "long_ms": "800", "double_ms": "250",
		}),
		add("key.init", "KEY4 确认/消音 (PB1)", 40, 1650, map[string]string{
			"index": "3", "pin": "PB1", "active": "低电平有效（按下接地）", "pull": "内部上拉", "debounce_ms": "20", "long_ms": "800", "double_ms": "250",
		}),
		add("key.init", "KEY5 布防/撤防 (PB8)", 40, 1720, map[string]string{
			"index": "4", "pin": "PB8", "active": "低电平有效（按下接地）", "pull": "内部上拉", "debounce_ms": "20", "long_ms": "800", "double_ms": "250",
		}),
		add("code.custom", "首次构建 OLED 页面内容", 40, 1790, map[string]string{
			"code": "app_build_screen(page, alarm_level, co_comp, voc_comp, smoke_comp, temp_c, humidity, flame_level, motion, armed, mute, setting_item, th_co, th_voc, th_smoke, th_temp, pump_on, fan_on);",
		}),
		add("oled.clear", "启动清屏", 40, 1860, map[string]string{"instance": "ssd1306"}),
		add("oled.show", "OLED 第 1 行（动态文本）", 40, 1930, map[string]string{
			"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "scr_line1", "font": "16x16", "line": "1", "col": "0",
		}),
		add("oled.show", "OLED 第 2 行（动态文本）", 40, 2000, map[string]string{
			"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "scr_line2", "font": "16x16", "line": "2", "col": "0",
		}),
		add("oled.show", "OLED 第 3 行（动态文本）", 40, 2070, map[string]string{
			"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "scr_line3", "font": "16x16", "line": "3", "col": "0",
		}),
		add("oled.show", "OLED 第 4 行（动态文本）", 40, 2140, map[string]string{
			"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "scr_line4", "font": "16x16", "line": "4", "col": "0",
		}),
	}
	seq(initSeq...)

	loop := add("flow.loop", "主循环：按键 + APP 指令 + 1s 采集/分级报警/联动/OLED/上报", 420, 40, map[string]string{
		"condition": "1",
	})
	if len(initSeq) > 0 {
		link(initSeq[len(initSeq)-1].ID, "out", loop.ID, "in")
	}

	// ======================= 主循环：50ms 按键扫描与 APP 指令 =======================
	keyScan := add("key.scan", "扫描 5 个独立按键", 660, 40, nil)
	keyReads := []*Block{
		add("key.read", "读取 KEY1 事件", 660, 100, map[string]string{"index": "0", "metric": "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "variable": "key0_event"}),
		add("key.read", "读取 KEY2 事件", 660, 160, map[string]string{"index": "1", "metric": "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "variable": "key1_event"}),
		add("key.read", "读取 KEY3 事件", 660, 220, map[string]string{"index": "2", "metric": "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "variable": "key2_event"}),
		add("key.read", "读取 KEY4 事件", 660, 280, map[string]string{"index": "3", "metric": "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "variable": "key3_event"}),
		add("key.read", "读取 KEY5 事件", 660, 340, map[string]string{"index": "4", "metric": "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "variable": "key4_event"}),
	}
	pollApp := add("code.custom", "轮询 USART2 的 APP 下行指令并更新阈值/布防/消音/手动控制", 660, 400, map[string]string{
		"code": "app_apply_remote(&th_co, &th_voc, &th_smoke, &th_temp, &armed, &mute, &manual_pump, &manual_fan);",
	})

	// KEY1: 切换 OLED 页面 0 主监控 / 1 气体详情 / 2 阈值设置 / 3 报警布防状态
	ifKey1 := add("flow.if", "KEY1 短按切换页面？", 900, 40, map[string]string{"condition": "key0_event == 3"})
	key1Set := add("flow.set", "page = (page + 1) % 4", 1140, 20, map[string]string{"variable": "page", "value": "(page + 1) % 4"})
	branch(ifKey1, "true", key1Set)

	// KEY2: 阈值设置页 page==2 时，按当前选中项加阈值
	ifKey2 := add("flow.if", "KEY2 短按阈值加？", 900, 100, map[string]string{"condition": "key1_event == 3"})
	key2AddCO := add("flow.if", "选中 CO 阈值？", 1140, 100, map[string]string{"condition": "page == 2 && setting_item == 0"})
	key2COSet := add("flow.set", "th_co += 25", 1380, 80, map[string]string{"variable": "th_co", "value": "th_co + 25"})
	branch(key2AddCO, "true", key2COSet)
	key2AddVOC := add("flow.if", "选中 VOC 阈值？", 1140, 170, map[string]string{"condition": "page == 2 && setting_item == 1"})
	key2VOCSet := add("flow.set", "th_voc += 50", 1380, 150, map[string]string{"variable": "th_voc", "value": "th_voc + 50"})
	branch(key2AddVOC, "true", key2VOCSet)
	key2AddSMK := add("flow.if", "选中 烟雾 阈值？", 1140, 240, map[string]string{"condition": "page == 2 && setting_item == 2"})
	key2SMKSet := add("flow.set", "th_smoke += 50", 1380, 220, map[string]string{"variable": "th_smoke", "value": "th_smoke + 50"})
	branch(key2AddSMK, "true", key2SMKSet)
	key2AddTMP := add("flow.if", "选中 温度 阈值？", 1140, 310, map[string]string{"condition": "page == 2 && setting_item == 3"})
	key2TMPSet := add("flow.set", "th_temp += 1", 1380, 290, map[string]string{"variable": "th_temp", "value": "th_temp + 1"})
	branch(key2AddTMP, "true", key2TMPSet)
	branch(ifKey2, "true", key2AddCO, key2AddVOC, key2AddSMK, key2AddTMP)

	// KEY3: 阈值设置页 page==2 时，按当前选中项减阈值（带下限保护）
	ifKey3 := add("flow.if", "KEY3 短按阈值减？", 900, 380, map[string]string{"condition": "key2_event == 3"})
	key3SubCO := add("flow.if", "CO 阈值可减？", 1140, 380, map[string]string{"condition": "page == 2 && setting_item == 0 && th_co > 100"})
	key3COSet := add("flow.set", "th_co -= 25", 1380, 360, map[string]string{"variable": "th_co", "value": "th_co - 25"})
	branch(key3SubCO, "true", key3COSet)
	key3SubVOC := add("flow.if", "VOC 阈值可减？", 1140, 450, map[string]string{"condition": "page == 2 && setting_item == 1 && th_voc > 150"})
	key3VOCSet := add("flow.set", "th_voc -= 50", 1380, 430, map[string]string{"variable": "th_voc", "value": "th_voc - 50"})
	branch(key3SubVOC, "true", key3VOCSet)
	key3SubSMK := add("flow.if", "烟雾阈值可减？", 1140, 520, map[string]string{"condition": "page == 2 && setting_item == 2 && th_smoke > 200"})
	key3SMKSet := add("flow.set", "th_smoke -= 50", 1380, 500, map[string]string{"variable": "th_smoke", "value": "th_smoke - 50"})
	branch(key3SubSMK, "true", key3SMKSet)
	key3SubTMP := add("flow.if", "温度阈值可减？", 1140, 590, map[string]string{"condition": "page == 2 && setting_item == 3 && th_temp > 20"})
	key3TMPSet := add("flow.set", "th_temp -= 1", 1380, 570, map[string]string{"variable": "th_temp", "value": "th_temp - 1"})
	branch(key3SubTMP, "true", key3TMPSet)
	branch(ifKey3, "true", key3SubCO, key3SubVOC, key3SubSMK, key3SubTMP)

	// KEY4: 阈值设置页确认并切换下一项；其他页面切换消音
	ifKey4 := add("flow.if", "KEY4 短按 确认/消音？", 900, 660, map[string]string{"condition": "key3_event == 3"})
	ifKey4Page2 := add("flow.if", "在阈值设置页 page==2？", 1100, 660, map[string]string{"condition": "page == 2"})
	key4NextItem := add("flow.set", "setting_item = (setting_item + 1) % 4（确认并切换阈值项）", 1340, 640, map[string]string{"variable": "setting_item", "value": "(setting_item + 1) % 4"})
	key4MuteToggle := add("flow.set", "mute = 1 - mute（消音/恢复）", 1340, 710, map[string]string{"variable": "mute", "value": "1 - mute"})
	branch(ifKey4, "true", ifKey4Page2)
	branch(ifKey4Page2, "true", key4NextItem)
	branch(ifKey4Page2, "false", key4MuteToggle)

	// KEY5: 布防/撤防切换
	ifKey5 := add("flow.if", "KEY5 短按 布防/撤防？", 900, 790, map[string]string{"condition": "key4_event == 3"})
	key5Set := add("flow.set", "armed = 1 - armed（布防/撤防）", 1140, 770, map[string]string{"variable": "armed", "value": "1 - armed"})
	branch(ifKey5, "true", key5Set)

	tickAdd := add("flow.set", "ts_tick += 1（50ms 计数）", 900, 880, map[string]string{"variable": "ts_tick", "value": "ts_tick + 1"})

	// ======================= 1 秒传感器采集/报警/联动 =======================
	ifSensor := add("flow.if", "每 20×50ms = 1s 采样周期？", 900, 960, map[string]string{"condition": "ts_tick >= 20"})

	// 采样分支内容
	sc := []*Block{
		add("flow.set", "ts_tick = 0", 1140, 960, map[string]string{"variable": "ts_tick", "value": "0"}),
		add("flow.set", "report_cnt += 1", 1140, 1020, map[string]string{"variable": "report_cnt", "value": "report_cnt + 1"}),
		add("component.read", "读取 DHT11 温度", 1140, 1080, map[string]string{
			"component": "dht", "instance": "dht_env", "model": "DHT11", "channel": "temperature", "variable": "temp_c",
		}),
		add("component.read", "读取 DHT11 湿度", 1140, 1140, map[string]string{
			"component": "dht", "instance": "dht_env", "model": "DHT11", "channel": "humidity", "variable": "humidity",
		}),
		add("component.read", "读取 MQ-7 CO ppm", 1140, 1200, map[string]string{
			"component": "mq_gas", "instance": "mq_co", "model": "MQ-7", "channel": "ppm", "variable": "co_ppm",
		}),
		add("component.read", "读取 MQ-135 VOC ppm", 1140, 1260, map[string]string{
			"component": "mq_gas", "instance": "mq_voc", "model": "MQ-135", "channel": "ppm", "variable": "voc_ppm",
		}),
		add("component.read", "读取 MQ-2 烟雾 ppm", 1140, 1320, map[string]string{
			"component": "mq_gas", "instance": "mq_smoke", "model": "MQ-2", "channel": "ppm", "variable": "smoke_ppm",
		}),
		add("component.read", "读取火焰强度 0~100", 1140, 1380, map[string]string{
			"component": "flame", "instance": "flame1", "model": "YG1006", "channel": "level", "variable": "flame_level",
		}),
		add("component.read", "读取 PIR 人体状态", 1140, 1440, map[string]string{
			"component": "pir", "instance": "pir1", "model": "HC-SR501", "channel": "motion", "variable": "motion",
		}),
		// 温湿度补偿：高温/高湿会让气敏传感器读数偏移，补偿后再做阈值比较
		add("flow.set", "CO 温湿度补偿", 1140, 1500, map[string]string{
			"variable": "co_comp", "value": "co_ppm + (temp_c - 25) * 3 + (humidity - 50) / 4",
		}),
		add("flow.set", "VOC 温湿度补偿", 1140, 1560, map[string]string{
			"variable": "voc_comp", "value": "voc_ppm + (temp_c - 25) * 4 + (humidity - 50) / 3",
		}),
		add("flow.set", "烟雾 温湿度补偿", 1140, 1620, map[string]string{
			"variable": "smoke_comp", "value": "smoke_ppm + (temp_c - 25) * 2 + (humidity - 50) / 5",
		}),
	}
	// 补偿后保持非负（避免低温低湿时出现负浓度）
	for _, pair := range []struct {
		varName string
		label   string
		y       float32
	}{
		{"co_comp", "补偿后 CO 下限钳制 0", 1680},
		{"voc_comp", "补偿后 VOC 下限钳制 0", 1740},
		{"smoke_comp", "补偿后 烟雾 下限钳制 0", 1800},
	} {
		clampIf := add("flow.if", pair.label+"？", 1380, pair.y, map[string]string{"condition": pair.varName + " < 0"})
		clampSet := add("flow.set", pair.varName+" = 0", 1620, pair.y, map[string]string{"variable": pair.varName, "value": "0"})
		branch(clampIf, "true", clampSet)
		sc = append(sc, clampIf)
	}
	// 分级报警等级：0 正常 / 1 注意 / 2 预警 / 3 危险
	sc = append(sc, add("flow.set", "alarm_level = 0", 1140, 1870, map[string]string{"variable": "alarm_level", "value": "0"}))
	ifNote := add("flow.if", "一级注意：CO/VOC/烟雾 ≥ 75% 阈值 或 温度接近阈值？", 1140, 1930, map[string]string{
		"condition": "co_comp > th_co * 3 / 4 || voc_comp > th_voc * 3 / 4 || smoke_comp > th_smoke * 3 / 4 || temp_c > th_temp - 5",
	})
	noteSet := add("flow.set", "alarm_level = 1", 1620, 1910, map[string]string{"variable": "alarm_level", "value": "1"})
	branch(ifNote, "true", noteSet)
	ifWarn := add("flow.if", "二级预警：气体/温度超阈值 或 布防时检测到人？", 1140, 2000, map[string]string{
		"condition": "co_comp > th_co || voc_comp > th_voc || smoke_comp > th_smoke || temp_c > th_temp || (armed == 1 && motion == 1)",
	})
	warnSet := add("flow.set", "alarm_level = 2", 1620, 1980, map[string]string{"variable": "alarm_level", "value": "2"})
	branch(ifWarn, "true", warnSet)
	ifCrit := add("flow.if", "三级危险：明火 或 CO/烟雾超 2 倍阈值 或 温度超阈值+15℃？", 1140, 2070, map[string]string{
		"condition": "flame_level > 50 || co_comp > th_co * 2 || smoke_comp > th_smoke * 2 || temp_c > th_temp + 15",
	})
	critSet := add("flow.set", "alarm_level = 3", 1620, 2050, map[string]string{"variable": "alarm_level", "value": "3"})
	branch(ifCrit, "true", critSet)
	sc = append(sc, ifNote, ifWarn, ifCrit)

	// 执行器状态
	sc = append(sc,
		add("flow.set", "pump_on 计算：危险级 或 APP 手动开启", 1140, 2140, map[string]string{
			"variable": "pump_on", "value": "(alarm_level >= 3 || manual_pump == 1) ? 1 : 0",
		}),
		add("flow.set", "fan_on 计算：预警/危险/超温 或 APP 手动开启", 1140, 2200, map[string]string{
			"variable": "fan_on", "value": "(alarm_level >= 2 || temp_c > th_temp || manual_fan == 1) ? 1 : 0",
		}),
		add("flow.set", "buzzer_on 计算：未消音时二级常响、一级间歇", 1140, 2260, map[string]string{
			"variable": "buzzer_on", "value": "(mute == 0 && (alarm_level >= 2 || (alarm_level == 1 && (report_cnt % 2) == 0))) ? 1 : 0",
		}),
		add("flow.set", "led_on 计算：任意报警等级亮灯", 1140, 2320, map[string]string{
			"variable": "led_on", "value": "alarm_level >= 1 ? 1 : 0",
		}),
	)
	// 水泵 + 继电器联动
	ifPump := add("flow.if", "需要喷淋降温/水泵联动？", 1140, 2380, map[string]string{"condition": "pump_on == 1"})
	pumpOnRelay := add("component.write", "吸合水泵继电器 PB9", 1400, 2360, map[string]string{
		"component": "relay", "instance": "relay_pump", "model": "继电器模块", "channel": "on_off", "value": "1",
	})
	pumpOnRun := add("component.write", "启动水泵 PB10 (80%)", 1400, 2420, map[string]string{
		"component": "pump", "instance": "pump1", "model": "水泵", "channel": "speed", "value": "80",
	})
	pumpOffRelay := add("component.write", "断开水泵继电器 PB9", 1400, 2490, map[string]string{
		"component": "relay", "instance": "relay_pump", "model": "继电器模块", "channel": "on_off", "value": "0",
	})
	pumpOffRun := add("component.write", "停止水泵 PB10", 1400, 2550, map[string]string{
		"component": "pump", "instance": "pump1", "model": "水泵", "channel": "speed", "value": "0",
	})
	branch(ifPump, "true", pumpOnRelay, pumpOnRun)
	branch(ifPump, "false", pumpOffRelay, pumpOffRun)
	sc = append(sc, ifPump)
	// 风扇 + 继电器联动
	ifFan := add("flow.if", "需要通风稀释/风扇联动？", 1140, 2630, map[string]string{"condition": "fan_on == 1"})
	fanOnRelay := add("component.write", "吸合风扇继电器 PB11", 1400, 2610, map[string]string{
		"component": "relay", "instance": "relay_fan", "model": "继电器模块", "channel": "on_off", "value": "1",
	})
	fanOnRun := add("component.write", "启动风扇 PA7 (80%)", 1400, 2670, map[string]string{
		"component": "fan", "instance": "fan1", "model": "风扇", "channel": "speed", "value": "80",
	})
	fanOffRelay := add("component.write", "断开风扇继电器 PB11", 1400, 2740, map[string]string{
		"component": "relay", "instance": "relay_fan", "model": "继电器模块", "channel": "on_off", "value": "0",
	})
	fanOffRun := add("component.write", "停止风扇 PA7", 1400, 2800, map[string]string{
		"component": "fan", "instance": "fan1", "model": "风扇", "channel": "speed", "value": "0",
	})
	branch(ifFan, "true", fanOnRelay, fanOnRun)
	branch(ifFan, "false", fanOffRelay, fanOffRun)
	sc = append(sc, ifFan)
	// 蜂鸣器
	ifBuzzer := add("flow.if", "蜂鸣器响？", 1140, 2880, map[string]string{"condition": "buzzer_on == 1"})
	buzzerOnW := add("component.write", "蜂鸣器开 PB12", 1400, 2860, map[string]string{
		"component": "buzzer", "instance": "buzzer1", "model": "有源蜂鸣器", "channel": "on_off", "value": "1",
	})
	buzzerOffW := add("component.write", "蜂鸣器关 PB12", 1400, 2930, map[string]string{
		"component": "buzzer", "instance": "buzzer1", "model": "有源蜂鸣器", "channel": "on_off", "value": "0",
	})
	branch(ifBuzzer, "true", buzzerOnW)
	branch(ifBuzzer, "false", buzzerOffW)
	sc = append(sc, ifBuzzer)
	// LED
	ifLed := add("flow.if", "报警灯亮？", 1140, 3010, map[string]string{"condition": "led_on == 1"})
	ledOnW := add("component.write", "LED 亮 PB13", 1400, 2990, map[string]string{
		"component": "led", "instance": "led_alarm", "model": "LED", "channel": "on_off", "value": "1",
	})
	ledOffW := add("component.write", "LED 灭 PB13", 1400, 3060, map[string]string{
		"component": "led", "instance": "led_alarm", "model": "LED", "channel": "on_off", "value": "0",
	})
	branch(ifLed, "true", ledOnW)
	branch(ifLed, "false", ledOffW)
	sc = append(sc, ifLed)

	// OLED 页面刷新 + 串口日志
	sc = append(sc,
		add("code.custom", "生成 4 行 OLED 页面文本（按 page/setting_item）", 1140, 3140, map[string]string{
			"code": "app_build_screen(page, alarm_level, co_comp, voc_comp, smoke_comp, temp_c, humidity, flame_level, motion, armed, mute, setting_item, th_co, th_voc, th_smoke, th_temp, pump_on, fan_on);",
		}),
		add("oled.show", "OLED 第 1 行", 1140, 3200, map[string]string{
			"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "scr_line1", "font": "16x16", "line": "1", "col": "0",
		}),
		add("oled.show", "OLED 第 2 行", 1140, 3260, map[string]string{
			"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "scr_line2", "font": "16x16", "line": "2", "col": "0",
		}),
		add("oled.show", "OLED 第 3 行", 1140, 3320, map[string]string{
			"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "scr_line3", "font": "16x16", "line": "3", "col": "0",
		}),
		add("oled.show", "OLED 第 4 行", 1140, 3380, map[string]string{
			"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "scr_line4", "font": "16x16", "line": "4", "col": "0",
		}),
		add("uart.send", "USART1 调试日志（1s 一次，GBK）", 1140, 3440, map[string]string{
			"instance": "USART1", "encoding": "GBK（串口助手默认）",
			"data": "[预警] CO=%d VOC=%d SMK=%d T=%d H=%d FLM=%d PIR=%d LV=%d ARM=%d MUTE=%d\r\n",
			"args": "co_comp, voc_comp, smoke_comp, temp_c, humidity, flame_level, motion, alarm_level, armed, mute",
		}),
	)
	// 每 3 秒向 APP 上报一次完整状态
	ifReport := add("flow.if", "每 3 秒向 APP 上报状态？", 1140, 3510, map[string]string{"condition": "report_cnt >= 3"})
	reportReset := add("flow.set", "report_cnt = 0", 1400, 3490, map[string]string{"variable": "report_cnt", "value": "0"})
	reportCall := add("code.custom", "TCP 上报 JSON 状态到 APP", 1400, 3550, map[string]string{
		"code": "app_send_status(co_comp, voc_comp, smoke_comp, temp_c, humidity, flame_level, motion, alarm_level, armed, mute, th_co, th_voc, th_smoke, th_temp, pump_on, fan_on);",
	})
	branch(ifReport, "true", reportReset, reportCall)
	sc = append(sc, ifReport)
	branch(ifSensor, "true", sc...)

	delay := add("flow.delay", "主循环 50ms 轮询周期", 900, 3660, map[string]string{"ms": "50"})

	// 主循环 body 顺序连接
	bodySeq := []*Block{
		keyScan, keyReads[0], keyReads[1], keyReads[2], keyReads[3], keyReads[4], pollApp,
		ifKey1, ifKey2, ifKey3, ifKey4, ifKey5, tickAdd, ifSensor, delay,
	}
	seq(bodySeq...)
	if loop != nil && keyScan != nil {
		link(loop.ID, "body", keyScan.ID, "in")
	}

	// ======================= 全局辅助函数（TileMCU 原生文件作用域代码块） =======================
	helperCode := `#include <stdio.h>
static char scr_line1[24] = "CHARGE ALARM";
static char scr_line2[24] = "LV:0 OK A:1";
static char scr_line3[24] = "CO:0 VOC:0";
static char scr_line4[24] = "S0 T0 H0";

static int app_cmd_int(const char *buf, const char *key, int defv)
{
    const char *p = strstr(buf, key);
    int sign = 1, v = 0;
    if (!p) return defv;
    p += strlen(key);
    if (*p == '-') { sign = -1; p++; }
    if (*p < '0' || *p > '9') return defv;
    while (*p >= '0' && *p <= '9') { v = v * 10 + (*p - '0'); p++; }
    return sign * v;
}

static void app_apply_remote(int *th_co, int *th_voc, int *th_smoke, int *th_temp,
                             int *armed, int *mute, int *manual_pump, int *manual_fan)
{
    uint8_t rx[112];
    int n = tile_uart_recv("USART2", rx, (int)sizeof(rx));
    if (n <= 0) return;
    if (n > (int)sizeof(rx)) n = (int)sizeof(rx);
    rx[n] = 0;
    {
        char *buf = (char *)rx;
        if (strstr(buf, "CO=")) *th_co = app_cmd_int(buf, "CO=", *th_co);
        if (strstr(buf, "VOC=")) *th_voc = app_cmd_int(buf, "VOC=", *th_voc);
        if (strstr(buf, "SMOKE=")) *th_smoke = app_cmd_int(buf, "SMOKE=", *th_smoke);
        if (strstr(buf, "TEMP=")) *th_temp = app_cmd_int(buf, "TEMP=", *th_temp);
        if (strstr(buf, "ARM=")) *armed = app_cmd_int(buf, "ARM=", *armed) ? 1 : 0;
        if (strstr(buf, "MUTE=")) *mute = app_cmd_int(buf, "MUTE=", *mute) ? 1 : 0;
        if (strstr(buf, "PUMP=")) *manual_pump = app_cmd_int(buf, "PUMP=", *manual_pump) ? 1 : 0;
        if (strstr(buf, "FAN=")) *manual_fan = app_cmd_int(buf, "FAN=", *manual_fan) ? 1 : 0;
    }
}

static void app_send_status(int co, int voc, int smoke, int temp, int hum, int flame,
                            int pir, int lvl, int armed, int mute,
                            int th_co, int th_voc, int th_smoke, int th_temp,
                            int pump, int fan)
{
    char json[256];
    snprintf(json, sizeof(json),
             "{\"co\":%d,\"voc\":%d,\"smoke\":%d,\"temp\":%d,\"hum\":%d,\"flame\":%d,\"pir\":%d,"
             "\"lvl\":%d,\"arm\":%d,\"mute\":%d,\"th_co\":%d,\"th_voc\":%d,\"th_smoke\":%d,\"th_temp\":%d,"
             "\"pump\":%d,\"fan\":%d}\n",
             co, voc, smoke, temp, hum, flame, pir, lvl, armed, mute,
             th_co, th_voc, th_smoke, th_temp, pump, fan);
    tile_at_tcp_send("USART2", json);
}

static void app_build_screen(int page, int lvl, int co, int voc, int smoke, int temp, int hum,
                             int flame, int pir, int armed, int mute, int item,
                             int th_co, int th_voc, int th_smoke, int th_temp, int pump, int fan)
{
    const char *st = (lvl >= 3) ? "DANGER" : (lvl == 2 ? "WARN" : (lvl == 1 ? "NOTE" : "OK"));
    if (page == 0) {
        snprintf(scr_line1, sizeof(scr_line1), "CHARGE ALARM");
        snprintf(scr_line2, sizeof(scr_line2), "L%d %s A%d", lvl, st, armed);
        snprintf(scr_line3, sizeof(scr_line3), "CO%d V%d", co, voc);
        snprintf(scr_line4, sizeof(scr_line4), "S%d T%d H%d", smoke, temp, hum);
    } else if (page == 1) {
        snprintf(scr_line1, sizeof(scr_line1), "GAS & FLAME");
        snprintf(scr_line2, sizeof(scr_line2), "CO%d V%d", co, voc);
        snprintf(scr_line3, sizeof(scr_line3), "SM%d FL%d", smoke, flame);
        snprintf(scr_line4, sizeof(scr_line4), "T%d H%d P%d", temp, hum, pir);
    } else if (page == 2) {
        const char *nm = (item == 0) ? "CO" : (item == 1 ? "VOC" : (item == 2 ? "SMOKE" : "TEMP"));
        int val = (item == 0) ? th_co : (item == 1 ? th_voc : (item == 2 ? th_smoke : th_temp));
        snprintf(scr_line1, sizeof(scr_line1), "SET TH K2+ K3-");
        snprintf(scr_line2, sizeof(scr_line2), ">%s:%d", nm, val);
        snprintf(scr_line3, sizeof(scr_line3), "CO%d V%d", th_co, th_voc);
        snprintf(scr_line4, sizeof(scr_line4), "SM%d TM%d", th_smoke, th_temp);
    } else {
        snprintf(scr_line1, sizeof(scr_line1), "ALARM & GUARD");
        snprintf(scr_line2, sizeof(scr_line2), "LV:%d %s", lvl, st);
        snprintf(scr_line3, sizeof(scr_line3), "ARM:%d MUTE:%d", armed, mute);
        snprintf(scr_line4, sizeof(scr_line4), "PUMP:%d FAN:%d", pump, fan);
    }
}
`
	add("code.global", "APP 协议/OLED 页面字符串辅助函数（文件作用域）", 420, 200, map[string]string{
		"code": helperCode,
	})

	// ======================= 项目变量定义（初始值） =======================
	type varDef struct{ name, typ, init, comment string }
	vars := []varDef{
		{"temp_c", "int", "0", "DHT11 温度 ℃"},
		{"humidity", "int", "0", "DHT11 湿度 %RH"},
		{"co_ppm", "int", "0", "MQ-7 一氧化碳原始估算 ppm"},
		{"voc_ppm", "int", "0", "MQ-135 空气质量/VOC 原始估算 ppm"},
		{"smoke_ppm", "int", "0", "MQ-2 烟雾/可燃气体原始估算 ppm"},
		{"co_comp", "int", "0", "温湿度补偿后的 CO 浓度"},
		{"voc_comp", "int", "0", "温湿度补偿后的 VOC 浓度"},
		{"smoke_comp", "int", "0", "温湿度补偿后的烟雾浓度"},
		{"flame_level", "int", "0", "火焰传感器强度 0~100"},
		{"motion", "int", "0", "HC-SR501 人体检测 0/1"},
		{"alarm_level", "int", "0", "报警等级 0正常/1注意/2预警/3危险"},
		{"page", "int", "0", "OLED 当前页面 0主监控/1气体详情/2阈值设置/3报警布防"},
		{"setting_item", "int", "0", "阈值设置选中项 0CO/1VOC/2烟雾/3温度"},
		{"th_co", "int", "300", "CO 报警阈值（补偿后 ppm）"},
		{"th_voc", "int", "500", "VOC 报警阈值（补偿后 ppm）"},
		{"th_smoke", "int", "800", "烟雾报警阈值（补偿后 ppm）"},
		{"th_temp", "int", "45", "温度报警阈值 ℃"},
		{"armed", "int", "1", "布防标志 1布防/0撤防"},
		{"mute", "int", "0", "消音标志 1消音/0允许报警"},
		{"manual_pump", "int", "0", "APP 手动水泵控制 1开/0关"},
		{"manual_fan", "int", "0", "APP 手动风扇控制 1开/0关"},
		{"pump_on", "int", "0", "水泵当前联动状态"},
		{"fan_on", "int", "0", "风扇当前联动状态"},
		{"buzzer_on", "int", "0", "蜂鸣器当前联动状态"},
		{"led_on", "int", "0", "LED 当前联动状态"},
		{"ts_tick", "int", "0", "50ms 主循环计数"},
		{"report_cnt", "int", "0", "1s 采样/3s 上报计数"},
		{"key0_event", "int", "0", "KEY1 事件"},
		{"key1_event", "int", "0", "KEY2 事件"},
		{"key2_event", "int", "0", "KEY3 事件"},
		{"key3_event", "int", "0", "KEY4 事件"},
		{"key4_event", "int", "0", "KEY5 事件"},
		{"at_ok", "int", "0", "ESP8266 AT 握手结果"},
		{"wifi_ok", "int", "0", "WiFi 连接结果"},
		{"tcp_ok", "int", "0", "TCP 连接结果"},
	}
	for _, v := range vars {
		p.AddVariable(v.name, v.typ, v.init, v.comment)
	}
	p.NormalizeVariables()
	return p
}