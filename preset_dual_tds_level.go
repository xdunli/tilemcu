//go:build !js

package main

// buildDualTDSLevelTemplate replicates the "冠拓电子 双路 TDS + YW01 液位"
// STM32F103C8T6 project using native TileMCU blocks.
//
// Original hardware / pin map:
//
//	Dual-channel UART TDS : USART3, 9600, TX PB10 / RX PB11
//	YW01 liquid level     : PA1 / ADC1 channel 1 (ADC 145 = 0%, 245 = 100%)
//	SSD1306 OLED          : I2C1, SCL PB6 / SDA PB7, address 0x3C, 128x64
//	Full-water LED        : PB5, active high
//	Buzzer                : PB1, active low
//	Mute key              : PA0, active low with internal pull-up
//	Host telemetry UART   : USART2, 9600, TX PA2 / RX PA3
//	Debug / printf UART   : USART1, 115200, TX PA9 / RX PA10
//
// Behavior replicated from the reference main.c / control.c:
//   - every 1 s send A0 00 00 00 00 A0 to the dual TDS module on USART3 and
//     parse the 11-byte AA..AB frame into TDS1/TDS2/TEMP1/TEMP2;
//   - measure YW01 level on PA1 with 145..245 -> 0..100% calibration;
//   - OLED shows TEMP1, TEMP2, TDS1, TDS2 in 8x16 ASCII font;
//   - water == 100% turns on PB5 LED; buzzer PB1 sounds (low) until muted;
//   - PA0 short press mutes when full; drops below 100% clears mute;
//   - USART2 emits TEMPA%.2fTEMPB%.2fTDSA%dTDSB%dLEVEL%d\r\n every second;
//   - USART1 prints the original "Send TDS Cmd[i]" debug lines.
func buildDualTDSLevelTemplate() *Project {
	p := NewProject("dual-tds-level-monitor", "STM32F103C8T6")
	p.Description = "复刻 STM32F103C8T6 双路 TDS + YW01 液位监测工程：USART3(PB10/PB11,9600) 每秒发送 A0 00 00 00 00 A0 并解析 AA..AB 11 字节帧，得到 TDS1/TDS2 ppm 与 TEMP1/TEMP2(×100)；PA1(ADC1_CH1) 读取 YW01 液位并按 145~245 换算 0~100%；SSD1306 OLED(I2C1 PB6/PB7,0x3C) 显示 TEMP1/TEMP2/TDS1/TDS2；水位 100% 点亮 PB5 满水灯，PB1 低电平蜂鸣器报警，PA0 按键消抖后静音，水位下降自动解除静音；USART2(PA2/PA3,9600) 每秒发送 TEMPA..TEMPB..TDSA..TDSB..LEVEL..；USART1(PA9/PA10,115200) 输出原工程调试日志。"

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
		p.AddEdge(main, from, fromPort, to, toPort)
	}
	chain := func(blocks ...*Block) *Block {
		for i := 0; i+1 < len(blocks); i++ {
			if blocks[i] != nil && blocks[i+1] != nil {
				link(blocks[i].ID, "out", blocks[i+1].ID, "in")
			}
		}
		if len(blocks) > 0 {
			return blocks[0]
		}
		return nil
	}

	// ---------------- 初始化链 ----------------
	oledInit := add("oled.init", "OLED 128x64 SSD1306 (I2C1 PB6/PB7)", 40, 40, map[string]string{
		"instance": "", "interface": "I2C", "bus": "I2C1", "address": "0x3C", "driver": "SSD1306",
		"width": "128", "height": "64", "scl": "PB6", "sda": "PB7",
	})
	oledFont := add("oled.font_chars", "OLED 8x16 ASCII 字库", 40, 116, map[string]string{
		"chars": "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz .,:+-/%()`",
	})
	oledClear := add("oled.clear", "OLED 清屏", 40, 192, nil)

	ledInit := add("gpio.init", "满水指示灯 PB5 推挽输出", 40, 268, map[string]string{"pin": "PB5", "mode": "推挽输出"})
	ledOffInit := add("gpio.write", "上电满水灯灭 (PB5=低)", 40, 340, map[string]string{"pin": "PB5", "level": "低电平"})
	buzzerInit := add("gpio.init", "蜂鸣器 PB1 推挽输出", 40, 412, map[string]string{"pin": "PB1", "mode": "推挽输出"})
	buzzerOffInit := add("gpio.write", "上电蜂鸣器关闭 (PB1=高，低电平有效)", 40, 484, map[string]string{"pin": "PB1", "level": "高电平"})

	keyInit := add("key.init", "静音按键 PA0（低电平有效/内部上拉）", 40, 556, map[string]string{
		"index": "0", "pin": "PA0", "active": "低电平有效（按下接地）", "pull": "内部上拉",
		"debounce_ms": "20", "long_ms": "800", "double_ms": "0",
	})

	uart1 := add("uart.init", "USART1 调试串口 115200 (PA9/PA10)", 40, 628, map[string]string{
		"instance": "USART1", "baud": "115200", "tx": "PA9", "rx": "PA10",
	})
	uart2 := add("uart.init", "USART2 上位机遥测 9600 (PA2/PA3)", 40, 700, map[string]string{
		"instance": "USART2", "baud": "9600", "tx": "PA2", "rx": "PA3",
	})
	uart3 := add("uart.init", "USART3 双路 TDS 传感器 9600 (PB10/PB11)", 40, 772, map[string]string{
		"instance": "USART3", "baud": "9600", "tx": "PB10", "rx": "PB11",
	})

	levelInit := add("component.init", "YW01 液位传感器 (PA1 / ADC1_CH1)", 40, 844, map[string]string{
		"component": "liquid_level", "instance": "water1", "model": "YW01", "pin": "PA1", "bus": "ADC1", "address": "-",
	})
	calZero := add("component.write", "YW01 零点校准 ADC=145", 40, 916, map[string]string{
		"component": "liquid_level", "instance": "water1", "model": "YW01", "channel": "cal_zero", "value": "145",
	})
	calSpan := add("component.write", "YW01 满量程校准 ADC=245", 40, 988, map[string]string{
		"component": "liquid_level", "instance": "water1", "model": "YW01", "channel": "cal_span", "value": "245",
	})

	chain(oledInit, oledFont, oledClear, ledInit, ledOffInit, buzzerInit, buzzerOffInit,
		keyInit, uart1, uart2, uart3, levelInit, calZero, calSpan)
	loop := add("flow.loop", "主循环（1 秒采样/显示/遥测）", 360, 40, map[string]string{"condition": "1"})
	if calSpan != nil && loop != nil {
		link(calSpan.ID, "out", loop.ID, "in")
	}

	// ---------------- 主循环：采样 ----------------
	tdsPoll := add("tds.dual_poll", "发送查询并解析双路 TDS 帧 (AA..AB)", 580, 40, map[string]string{
		"instance": "USART3", "send_cmd": "每次读取前发送 A0 00 00 00 00 A0",
		"tds1_var": "tds1", "tds2_var": "tds2", "temp1_var": "temp1_x100", "temp2_var": "temp2_x100", "valid_var": "tds_valid",
	})
	readLevel := add("component.read", "读取 YW01 液位百分比", 580, 112, map[string]string{
		"component": "liquid_level", "instance": "water1", "model": "YW01", "channel": "percent", "variable": "water_pct",
	})

	// ---------------- USART1 调试日志（复刻原 main 的 printf） ----------------
	debugUart1 := add("uart.send", "USART1 调试：TDS 查询命令日志", 580, 184, map[string]string{
		"instance": "USART1", "encoding": "GBK（串口助手默认）",
		"data": "Send TDS Cmd[0]: 0xA0\r\nSend TDS Cmd[1]: 0x00\r\nSend TDS Cmd[2]: 0x00\r\nSend TDS Cmd[3]: 0x00\r\nSend TDS Cmd[4]: 0x00\r\nSend TDS Cmd[5]: 0xA0\r\n",
	})

	// ---------------- USART2 上位机遥测 ----------------
	telemetry := add("uart.send", "USART2 遥测帧 TEMPA/TEMPB/TDSA/TDSB/LEVEL", 580, 256, map[string]string{
		"instance": "USART2", "encoding": "GBK（串口助手默认）",
		"data": "TEMPA%.2fTEMPB%.2fTDSA%dTDSB%dLEVEL%d\r\n",
		"args": "(temp1_x100 / 100.0f), (temp2_x100 / 100.0f), tds1, tds2, water_pct",
	})

	// ---------------- OLED 实时显示（8x16） ----------------
	showParams := func(line, text, args string) map[string]string {
		return map[string]string{
			"instance": "", "layout": "单行", "text": text, "args": args,
			"mode": "自动", "font": "8x16", "line": line, "col": "0", "align": "左对齐",
		}
	}
	show1 := add("oled.show", "OLED 行1：TEMP1", 580, 328, showParams("1", "TEMP1:%5.2f`C", "(temp1_x100 / 100.0f)"))
	show2 := add("oled.show", "OLED 行2：TEMP2", 580, 400, showParams("2", "TEMP2:%5.2f`C", "(temp2_x100 / 100.0f)"))
	show3 := add("oled.show", "OLED 行3：TDS1", 580, 472, showParams("3", "TDS1:%4d ppm", "tds1"))
	show4 := add("oled.show", "OLED 行4：TDS2", 580, 544, showParams("4", "TDS2:%4d ppm", "tds2"))

	// ---------------- 按键扫描与满水声光控制 ----------------
	readKey := add("key.read", "读取按键 PA0 状态", 580, 616, map[string]string{
		"index": "0", "metric": "按下状态 (0/1)", "variable": "key_down",
	})
	ifKeyMute := add("flow.if", "满水且未静音时按键 → 静音", 860, 110, map[string]string{
		"condition": "(key_down == 1 && water_pct == 100 && mute_flag == 0)",
	})
	setMute := add("flow.set", "按键静音 mute_flag=1", 1120, 80, map[string]string{
		"variable": "mute_flag", "value": "1",
	})
	ifFull := add("flow.if", "水位是否达到 100%？", 860, 250, map[string]string{
		"condition": "water_pct == 100",
	})
	ledOn := add("gpio.write", "满水灯亮 (PB5=高)", 1120, 220, map[string]string{"pin": "PB5", "level": "高电平"})
	ifMute := add("flow.if", "是否已按键静音？", 1320, 290, map[string]string{
		"condition": "mute_flag == 0",
	})
	buzzerOn := add("gpio.write", "蜂鸣器报警 (PB1=低)", 1580, 260, map[string]string{"pin": "PB1", "level": "低电平"})
	buzzerOffMuted := add("gpio.write", "已静音：蜂鸣器关闭 (PB1=高)", 1580, 330, map[string]string{"pin": "PB1", "level": "高电平"})

	ledOff := add("gpio.write", "水位不足：满水灯灭 (PB5=低)", 1120, 430, map[string]string{"pin": "PB5", "level": "低电平"})
	buzzerOff := add("gpio.write", "水位不足：蜂鸣器关闭 (PB1=高)", 1320, 500, map[string]string{"pin": "PB1", "level": "高电平"})
	clearMute := add("flow.set", "水位低于 100%：自动解除静音 mute_flag=0", 1540, 570, map[string]string{
		"variable": "mute_flag", "value": "0",
	})

	delay := add("flow.delay", "1000ms 采样周期", 900, 700, map[string]string{"ms": "1000"})

	// 主链连接
	if loop != nil && tdsPoll != nil {
		link(loop.ID, "body", tdsPoll.ID, "in")
	}
	chain(tdsPoll, readLevel, debugUart1, telemetry, show1, show2, show3, show4, readKey, ifKeyMute)

	// 按键静音分支
	link(ifKeyMute.ID, "true", setMute.ID, "in")
	link(ifKeyMute.ID, "next", ifFull.ID, "in")

	// 满水分支
	link(ifFull.ID, "true", ledOn.ID, "in")
	link(ledOn.ID, "out", ifMute.ID, "in")
	link(ifMute.ID, "true", buzzerOn.ID, "in")
	link(ifMute.ID, "false", buzzerOffMuted.ID, "in")
	link(ifFull.ID, "false", ledOff.ID, "in")
	link(ledOff.ID, "out", buzzerOff.ID, "in")
	link(buzzerOff.ID, "out", clearMute.ID, "in")
	link(ifFull.ID, "next", delay.ID, "in")

	// 预建变量，方便用户后续从变量下拉中直接引用。
	p.AddVariable("tds1", "int", "0", "双路 TDS 第一路浓度 ppm")
	p.AddVariable("tds2", "int", "0", "双路 TDS 第二路浓度 ppm")
	p.AddVariable("temp1_x100", "int", "0", "双路 TDS 第一路温度 ×100（2500 = 25.00℃）")
	p.AddVariable("temp2_x100", "int", "0", "双路 TDS 第二路温度 ×100")
	p.AddVariable("tds_valid", "int", "0", "本轮是否收到有效 TDS 帧（1=有效，0=无新帧/坏帧）")
	p.AddVariable("water_pct", "int", "0", "YW01 液位百分比 0~100%")
	p.AddVariable("key_down", "int", "0", "PA0 静音按键按下状态（消抖后 0/1）")
	p.AddVariable("mute_flag", "int", "0", "满水报警静音标志（1=已静音，水位下降自动清零）")
	p.NormalizeVariables()
	return p
}
