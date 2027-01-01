//go:build !js

package app

import "fmt"

// buildSTC32GSmartLockerTemplate recreates the STC32G12K128 DWQBOX smart
// locker course project using native TileMCU blocks.
//
// Original hardware / behaviour:
//
//	OLED SSD1306 128x64  I2C  SCL P0.3 / SDA P0.2 (software I2C 0x3C)
//	DHT11 温湿度         DATA P0.1
//	ADC 12-bit 光照      P1.3（ADC 通道 3，结果取 4095 - 原始值）
//	6 路双线脉冲锁控     1: P1.7/P2.0, 2: P1.6/P2.1, 3: P1.5/P2.2,
//	                     4: P1.4/P2.3, 5: P1.1/P2.6, 6: P1.0/P2.7
//	门磁 / 到位检测      P5.4（高电平触发锁定状态 7，5s 后回空闲）
//	指示灯              P6.6（串口命令 '7' 翻转）
//	USART1               P3.6 RXD / P3.7 TXD，19200，命令 '0'~'7'
//	遥测帧               W%02d%dS%02d%dG%04d（温度整数/小数、湿度整数/小数、光照）
//
// 原工程还对 TM1650 段码管做了初始化，但从未写入任何段码显示数据，且其
// P1.4/P1.5 与 4 号/3 号锁控引脚复用；模板保留该说明，不启用冲突的 TM1650。
func buildSTC32GSmartLockerTemplate() *Project {
	p := NewProject("stc32g-smart-locker", "STC32G12K128")
	p.Description = "复刻 STC32G12K128 智能储物柜 DWQBOX：SSD1306 OLED(P0.3/P0.2) 中文显示状态/光照/温湿度并按光照<2000 反色；DHT11(P0.1)；P1.3 ADC 光照；6 路双线脉冲锁控 P1.7/P2.0、P1.6/P2.1、P1.5/P2.2、P1.4/P2.3、P1.1/P2.6、P1.0/P2.7 六步时序，P5.4 门磁到位锁定 5s；USART1(P3.6/P3.7,19200) 接收 0~7 命令（1~6 开柜、7 翻转 P6.6、0 置蓝牙标志）并每秒发送 W%02d%dS%02d%dG%04d。"
	main := p.Main()

	seq := 0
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
		seq++
		return b
	}
	link := func(from, fromPort, to, toPort string) {
		if from != "" && to != "" {
			p.AddEdge(main, from, fromPort, to, toPort)
		}
	}
	chain := func(blocks ...*Block) {
		for i := 0; i+1 < len(blocks); i++ {
			if blocks[i] != nil && blocks[i+1] != nil {
				link(blocks[i].ID, "out", blocks[i+1].ID, "in")
			}
		}
	}
	flowSet := func(label, variable, value string) *Block {
		return add("flow.set", label, 0, 0, map[string]string{"variable": variable, "value": value})
	}
	oledShow := func(label, text, args string, line int) *Block {
		params := map[string]string{
			"instance": "", "layout": "单行", "text": text, "args": args,
			"mode": "自动", "font": "16x16", "line": fmt.Sprintf("%d", line), "col": "0", "align": "左对齐",
		}
		if args == "" {
			params["mode"] = "文本"
		}
		return add("oled.show", label, 0, 0, params)
	}

	// ================= 初始化链 =================
	initBlocks := []*Block{
		add("cfg.clock", "系统时钟 12MHz", 40, 40, map[string]string{"source": "HSE", "sysclk": "12000000"}),
		add("gpio.init", "门磁/到位检测 P5.4（上拉输入）", 40, 120, map[string]string{"pin": "P5.4", "mode": "上拉输入"}),
		add("gpio.init", "指示灯 P6.6（推挽输出）", 40, 200, map[string]string{"pin": "P6.6", "mode": "推挽输出"}),
		add("gpio.write", "P6.6 初始高电平", 40, 280, map[string]string{"pin": "P6.6", "level": "高电平"}),
		add("oled.init", "OLED 128x64 SSD1306（软件 I2C P0.3/P0.2）", 40, 360, map[string]string{
			"instance": "", "interface": "I2C", "bus": "I2C1", "address": "0x3C", "driver": "SSD1306",
			"width": "128", "height": "64", "scl": "P0.3", "sda": "P0.2",
		}),
		oledShow("开机画面：锁定 DWQBOX 阳", "锁定 DWQBOX阳", "", 1),
		oledShow("开机画面：智能储物柜", "  智能储物柜", "", 2),
		oledShow("开机画面：邓炜强", "  邓炜强", "", 3),
		oledShow("开机画面：P20220307403", " P20220307403", "", 4),
		add("component.init", "DHT11 温湿度（P0.1）", 40, 440, map[string]string{
			"component": "dht", "instance": "dht1", "model": "DHT11", "pin": "P0.1", "bus": "GPIO", "address": "-",
		}),
		add("gpio.init", "执行器端口 P1/P2 准双向输出初始化", 40, 520, map[string]string{"pin": "P1.7", "mode": "推挽输出"}),
		add("uart.init", "USART1（P3.6 RXD / P3.7 TXD，19200）", 40, 600, map[string]string{
			"instance": "USART1", "baud": "19200", "tx": "P3.7", "rx": "P3.6",
		}),
	}
	// 初始化块纵向排列，保持开机画面四行紧挨 OLED 初始化块。
	for i, b := range initBlocks {
		if b == nil {
			continue
		}
		b.X = 40
		b.Y = 40 + float32(i)*85
	}
	chain(initBlocks...)

	rxISR := add("uart.rx_isr", "USART1 接收中断：命令分发（0~7）", 40, 1200, map[string]string{
		"instance": "USART1", "mode": "RxCplt 字节中断",
	})
	if last := initBlocks[len(initBlocks)-1]; last != nil && rxISR != nil {
		link(last.ID, "out", rxISR.ID, "in")
	}

	loop := add("flow.loop", "主循环（1）", 360, 40, map[string]string{"condition": "1"})
	if rxISR != nil && loop != nil {
		link(rxISR.ID, "out", loop.ID, "in")
	}

	// ================= UART 命令分发（中断回调） =================
	if rxISR != nil {
		firstIF := add("flow.if", "收到 '0'（0x30）：置蓝牙标志", 60, 1450, map[string]string{"condition": "len > 0 && data[0] == 48"})
		link(rxISR.ID, "isr", firstIF.ID, "in")
		setBT := flowSet("bluetooth = 1", "bluetooth", "1")
		setBT.X, setBT.Y = 300, 1450
		link(firstIF.ID, "true", setBT.ID, "in")

		prevIf := firstIF
		lockerStates := []string{"B1Open", "B2Open", "B3Open", "B4Open", "B5Open", "B6Open"}
		for i := range lockerStates {
			cmdCh := byte('1' + i)
			cmdLabel := fmt.Sprintf("收到 '%c'：打开 %d 号柜", cmdCh, i+1)
			cond := fmt.Sprintf("len > 0 && data[0] == %d", cmdCh)
			ifBlock := add("flow.if", cmdLabel, 60, 1530+float32(i)*190, map[string]string{"condition": cond})
			link(prevIf.ID, "next", ifBlock.ID, "in")
			var sets []*Block
			for j, name := range lockerStates {
				val := "0"
				if j == i {
					val = "1"
				}
				sb := flowSet(fmt.Sprintf("%s = %s", name, val), name, val)
				sb.X, sb.Y = 300, float32(1530+i*190)+float32(j)*62
				sets = append(sets, sb)
			}
			chain(sets...)
			link(ifBlock.ID, "true", sets[0].ID, "in")
			prevIf = ifBlock
		}
		lastIF := add("flow.if", "收到 '7'：翻转 P6.6 指示灯", 60, 1530+6*190, map[string]string{"condition": "len > 0 && data[0] == 55"})
		link(prevIf.ID, "next", lastIF.ID, "in")
		toggleVar := flowSet("lamp_on = 1 - lamp_on", "lamp_on", "1 - lamp_on")
		toggleVar.X, toggleVar.Y = 300, 1530+6*190
		togglePin := add("gpio.toggle", "翻转 P6.6 指示灯", 560, 1530+6*190, map[string]string{"pin": "P6.6"})
		chain(toggleVar, togglePin)
		link(lastIF.ID, "true", toggleVar.ID, "in")
	}

	// ================= 主循环：6 路锁控状态机 =================
	lockerDefs := []struct {
		label, dir, pulse, state string
	}{
		{"1 号柜锁控 P1.7/P2.0", "P1.7", "P2.0", "B1Open"},
		{"2 号柜锁控 P1.6/P2.1", "P1.6", "P2.1", "B2Open"},
		{"3 号柜锁控 P1.5/P2.2", "P1.5", "P2.2", "B3Open"},
		{"4 号柜锁控 P1.4/P2.3", "P1.4", "P2.3", "B4Open"},
		{"5 号柜锁控 P1.1/P2.6", "P1.1", "P2.6", "B5Open"},
		{"6 号柜锁控 P1.0/P2.7", "P1.0", "P2.7", "B6Open"},
	}
	var lockerBlocks []*Block
	for i, ld := range lockerDefs {
		b := add("locker.step", ld.label, 620, 40+float32(i)*105, map[string]string{
			"dir_pin": ld.dir, "pulse_pin": ld.pulse, "door_pin": "P5.4", "state_var": ld.state,
		})
		lockerBlocks = append(lockerBlocks, b)
	}
	chain(lockerBlocks...)
	if loop != nil && len(lockerBlocks) > 0 {
		link(loop.ID, "body", lockerBlocks[0].ID, "in")
	}

	// ================= 主循环：1 秒时间片采集/显示/上报 =================
	millis := add("time.millis", "读取当前毫秒 now_ms", 620, 700, map[string]string{"variable": "now_ms"})
	if len(lockerBlocks) > 0 {
		link(lockerBlocks[len(lockerBlocks)-1].ID, "out", millis.ID, "in")
	}
	ifSample := add("flow.if", "1 秒时间片：now_ms - last_ms >= 1000", 620, 780, map[string]string{"condition": "now_ms - last_ms >= 1000"})
	link(millis.ID, "out", ifSample.ID, "in")

	delay := add("flow.delay", "主循环节拍 20ms", 620, 900, map[string]string{"ms": "20"})
	link(ifSample.ID, "next", delay.ID, "in")

	setLast := flowSet("last_ms = now_ms", "last_ms", "now_ms")
	readTemp := add("component.read", "读温度整数（℃）", 0, 0, map[string]string{
		"component": "dht", "instance": "dht1", "model": "DHT11", "channel": "temperature", "variable": "temp_int",
	})
	readTempDec := add("component.read", "读温度小数", 0, 0, map[string]string{
		"component": "dht", "instance": "dht1", "model": "DHT11", "channel": "temperature_dec", "variable": "temp_dec",
	})
	readHum := add("component.read", "读湿度整数（%RH）", 0, 0, map[string]string{
		"component": "dht", "instance": "dht1", "model": "DHT11", "channel": "humidity", "variable": "humidity_int",
	})
	readHumDec := add("component.read", "读湿度小数", 0, 0, map[string]string{
		"component": "dht", "instance": "dht1", "model": "DHT11", "channel": "humidity_dec", "variable": "humidity_dec",
	})
	readLight := add("adc.read", "读 P1.3 光照 ADC（通道 3）", 0, 0, map[string]string{
		"instance": "ADC1", "channel": "3", "variable": "light_raw",
	})
	invLight := flowSet("light_value = 4095 - light_raw", "light_value", "4095 - light_raw")
	sampleChain := []*Block{setLast, readTemp, readTempDec, readHum, readHumDec, readLight, invLight}
	for i, b := range sampleChain {
		b.X = 620
		b.Y = 880 + float32(i)*85
	}
	chain(sampleChain...)
	link(ifSample.ID, "true", setLast.ID, "in")

	ifLight := add("flow.if", "光照 < 2000：夜间/遮挡 → 正常显示", 900, 880, map[string]string{"condition": "light_value < 2000"})
	link(invLight.ID, "out", ifLight.ID, "in")
	invertNormal := add("oled.invert", "OLED 正常显示", 1150, 860, map[string]string{"instance": "", "mode": "正常显示"})
	setNight := flowSet("is_night = 1", "is_night", "1")
	setNight.X, setNight.Y = 1360, 860
	chain(invertNormal, setNight)
	link(ifLight.ID, "true", invertNormal.ID, "in")
	invertReverse := add("oled.invert", "OLED 反色显示（强光）", 1150, 960, map[string]string{"instance": "", "mode": "反色显示"})
	setDay := flowSet("is_night = 0", "is_night", "0")
	setDay.X, setDay.Y = 1360, 960
	chain(invertReverse, setDay)
	link(ifLight.ID, "false", invertReverse.ID, "in")

	// ================= 主循环：OLED 第 1 行状态栏 =================
	headerEntry := (*Block)(nil)
	prevHeader := (*Block)(nil)
	openLabels := []string{"开锁1-1号柜", "开锁1-2号柜", "开锁1-3号柜", "开锁2-1号柜", "开锁2-2号柜", "开锁2-3号柜"}
	for i := range lockerDefs {
		state := lockerDefs[i].state
		ifB := add("flow.if", fmt.Sprintf("%s != 0：显示开锁状态", state), 1620, 860+float32(i)*135, map[string]string{"condition": state + " != 0"})
		ifNight := add("flow.if", "显示模式：夜间/正常", 1880, 820+float32(i)*135, map[string]string{"condition": "is_night == 1"})
		showMoon := oledShow("状态栏："+openLabels[i]+"月", openLabels[i]+"月", "", 1)
		showSun := oledShow("状态栏："+openLabels[i]+"阳", openLabels[i]+"阳", "", 1)
		showMoon.X, showMoon.Y = 2140, 800+float32(i)*135
		showSun.X, showSun.Y = 2140, 850+float32(i)*135
		link(ifB.ID, "true", ifNight.ID, "in")
		link(ifNight.ID, "true", showMoon.ID, "in")
		link(ifNight.ID, "false", showSun.ID, "in")
		if prevHeader != nil {
			link(prevHeader.ID, "next", ifB.ID, "in")
		} else {
			headerEntry = ifB
		}
		prevHeader = ifB
	}
	ifIdle := add("flow.if", "所有柜门空闲：显示锁定", 1620, 860+6*135, map[string]string{
		"condition": "B1Open == 0 && B2Open == 0 && B3Open == 0 && B4Open == 0 && B5Open == 0 && B6Open == 0",
	})
	ifNightIdle := add("flow.if", "显示模式：夜间/正常", 1880, 860+6*135, map[string]string{"condition": "is_night == 1"})
	showIdleMoon := oledShow("状态栏：锁定 DWQBOX月", "锁定 DWQBOX月", "", 1)
	showIdleSun := oledShow("状态栏：锁定 DWQBOX阳", "锁定 DWQBOX阳", "", 1)
	showIdleMoon.X, showIdleMoon.Y = 2140, 860+6*135
	showIdleSun.X, showIdleSun.Y = 2140, 920+6*135
	link(ifIdle.ID, "true", ifNightIdle.ID, "in")
	link(ifNightIdle.ID, "true", showIdleMoon.ID, "in")
	link(ifNightIdle.ID, "false", showIdleSun.ID, "in")
	if prevHeader != nil {
		link(prevHeader.ID, "next", ifIdle.ID, "in")
	}

	// 光照判断结束后，无论正常/反色都继续执行状态栏与数据刷新。
	if headerEntry != nil {
		link(ifLight.ID, "next", headerEntry.ID, "in")
	}

	// ================= 主循环：OLED 第 2~4 行 + 串口遥测 =================
	showLight := oledShow("OLED：光照值", "光照:%04dLux", "light_value", 2)
	showTemp := oledShow("OLED：温度", "温度:%02d.%d℃", "temp_int, temp_dec", 3)
	showHum := oledShow("OLED：湿度", "湿度:%02d.%d%%", "humidity_int, humidity_dec", 4)
	telemetry := add("uart.send", "串口上报遥测帧 W..S..G....", 0, 0, map[string]string{
		"instance": "USART1", "data": "W%02d%dS%02d%dG%04d",
		"args":     "temp_int, temp_dec, humidity_int, humidity_dec, light_value",
		"encoding": "GBK（串口助手默认）",
	})
	displayChain := []*Block{showLight, showTemp, showHum, telemetry}
	for i, b := range displayChain {
		b.X = 2420
		b.Y = 860 + float32(i)*90
	}
	chain(displayChain...)
	link(ifIdle.ID, "next", showLight.ID, "in")

	// Pre-created variables so users can inspect or bind them from any block.
	p.AddVariable("B1Open", "int", "0", "1 号柜锁状态：0 空闲 / 1~6 六步动作 / 7 锁定等待")
	p.AddVariable("B2Open", "int", "0", "2 号柜锁状态：0 空闲 / 1~6 六步动作 / 7 锁定等待")
	p.AddVariable("B3Open", "int", "0", "3 号柜锁状态：0 空闲 / 1~6 六步动作 / 7 锁定等待")
	p.AddVariable("B4Open", "int", "0", "4 号柜锁状态：0 空闲 / 1~6 六步动作 / 7 锁定等待")
	p.AddVariable("B5Open", "int", "0", "5 号柜锁状态：0 空闲 / 1~6 六步动作 / 7 锁定等待")
	p.AddVariable("B6Open", "int", "0", "6 号柜锁状态：0 空闲 / 1~6 六步动作 / 7 锁定等待")
	p.AddVariable("bluetooth", "int", "0", "收到串口命令 '0' 后置 1（原工程蓝牙标志）")
	p.AddVariable("lamp_on", "int", "0", "P6.6 指示灯翻转计数")
	p.AddVariable("temp_int", "int", "0", "DHT11 温度整数部分（℃）")
	p.AddVariable("temp_dec", "int", "0", "DHT11 温度小数部分")
	p.AddVariable("humidity_int", "int", "0", "DHT11 湿度整数部分（%RH）")
	p.AddVariable("humidity_dec", "int", "0", "DHT11 湿度小数部分")
	p.AddVariable("light_raw", "int", "0", "ADC 通道 3 原始 12 位采样")
	p.AddVariable("light_value", "int", "0", "光照值：4095 - light_raw")
	p.AddVariable("is_night", "int", "0", "0=强光（反色+阳） 1=弱光（正常+月）")
	p.AddVariable("now_ms", "uint32_t", "0", "当前毫秒时间戳")
	p.AddVariable("last_ms", "uint32_t", "0", "上一次采集/上报毫秒时间戳")
	p.NormalizeVariables()
	_ = seq
	return p
}
