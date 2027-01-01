//go:build !js

package main

// STC32G12K128 差速小车复刻模板（原生积木，不含 code.custom 降级块）
//
// 复刻仓库：remote-car-line-track-obstacle-avoid-temperature-stc32g
// 主控：STC32G12K128 @24MHz
// 硬件引脚：
//
//	L298N 方向/软件PWM：RQ_F=P1.4  RQ_B=P1.5  LQ_F=P1.6  LQ_B=P1.7
//	红外循迹：MR=P0.6  ML=P3.2
//	HC-SR04：TRIG=P1.3  ECHO=P4.0
//	DS18B20：DQ=P4.7
//	OLED SSD1306 128x64 软件I2C：SCL=P4.5  SDA=P4.4  地址0x3C
//	左转向灯=P4.2  右转向灯=P4.3  有源蜂鸣器=P4.1
//	UART1：RXD=P3.6  TXD=P3.7  19200 8N1（Timer2 波特率）
//	ADC 电压采集：P0.1 / ADC 通道 9（外部 3 倍分压）
//
// UART1 单字节协议：
//
//	0x01 前进  0x02 停止  0x03 后退  0x04 右转  0x05 左转
//	0x06 加速（20->40->60->80->100）
//	0x07 减速（100->80->60->40->20）
//	0x08 切换超声波避障  0x09 切换红外循迹
//	0x10 翻转左转向灯 P4.2  0x11 翻转右转向灯 P4.3
//	0x12 蜂鸣器响 P4.1=1    0x13 蜂鸣器停 P4.1=0
//	0x14 立即刷新 ADC 电压
func buildRemoteCarSTC32GTemplate() *Project {
	const id = "remote-car-line-track-obstacle-avoid-temperature-stc32g"
	p := NewProject(id, "STC32G12K128")
	p.Description = "复刻 remote-car-line-track-obstacle-avoid-temperature-stc32g 开源工程：STC32G12K128 差速小车，UART1（P3.6/P3.7，19200）单字节遥控 0x01~0x14；L298N 四方向脚 P1.4~P1.7 由 Timer4 中断 40Hz 软件 PWM 多档调速（20/40/60/80/100）；P3.2/P0.6 两路红外循迹；HC-SR04（TRIG P1.3/ECHO P4.0）自动避障（15cm/10cm/5cm 三级后退转向+蜂鸣）；DS18B20（P4.7）测温；P0.1 ADC 通道9 外部电压采集（3 倍分压换算 mV）；SSD1306 OLED 128x64 软件 I2C（SCL P4.5/SDA P4.4）4 行实时显示电压/状态档位/距离/温度；P4.2/P4.3 左右转向灯、P4.1 有源蜂鸣器；每秒通过 UART1 输出 12 位 ASCII 遥测帧（电压4位+距离4位+温度×100四位）。全部使用 TileMCU 原生积木，未使用 C 自定义降级块。"

	// ---- 工程变量（用户可在变量面板继续自定义/引用）----
	vars := []struct{ name, typ, init, comment string }{
		{"car_state", "int", "5", "运动状态：1前进 2后退 3左转 4右转 5停止"},
		{"state", "int", "2", "显示状态：1Go 2Stop 3Back 4Right 5Left"},
		{"cmd", "int", "0", "本轮回调取出的命令字节"},
		{"pwm", "int", "20", "PWM 占空比档位：20/40/60/80/100，循迹时15"},
		{"gear", "int", "1", "显示档位 = pwm/20"},
		{"csb_toggle", "int", "0", "超声波避障开关：0x08 切换"},
		{"hwxj_toggle", "int", "0", "红外循迹开关：0x09 切换"},
		{"uart_cmd", "int", "0", "UART1 中断收到的单字节命令"},
		{"ir_ml", "int", "0", "左红外循迹 P3.2"},
		{"ir_mr", "int", "0", "右红外循迹 P0.6"},
		{"distance_cm", "int", "0", "HC-SR04 测距 cm"},
		{"temp_x10", "int", "0", "DS18B20 温度×10（如253=25.3℃）"},
		{"temp_whole", "int", "0", "温度整数部分"},
		{"temp_frac", "int", "0", "温度小数部分"},
		{"temp_x100", "int", "0", "温度×100 用于串口遥测"},
		{"adc_raw", "int", "0", "ADC 通道9 原始值 0~4095"},
		{"voltage_mv", "int", "0", "外部电压 mV（3倍分压换算）"},
		{"now_ms", "uint32_t", "0", "当前毫秒计时"},
		{"last_tick_ms", "uint32_t", "0", "上次 1s 遥测/OLED 刷新时间"},
		{"last_avoid_ms", "uint32_t", "0", "上次 100ms 避障测距时间"},
	}
	for _, v := range vars {
		p.AddVariable(v.name, v.typ, v.init, v.comment)
	}
	p.NormalizeVariables()

	main := p.Main()
	yCur := map[float32]float32{}
	place := func(col, hint float32) float32 {
		if hint <= 0 {
			hint = 20
		}
		if cur, ok := yCur[col]; ok && cur > hint {
			hint = cur
		}
		yCur[col] = hint + 90
		return hint
	}
	addAt := func(col, hint float32, typ, label string, params map[string]string) *Block {
		b := p.AddBlock(main, typ, col, place(col, hint))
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
		if b == nil {
			return "out"
		}
		if b.Type == "flow.if" {
			return "next"
		}
		return "out"
	}
	seqConnect := func(a, b *Block) {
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
	branch := func(parent *Block, port string, bs ...*Block) {
		if parent == nil || len(bs) == 0 {
			return
		}
		link(parent.ID, port, bs[0].ID, "in")
		seq(bs...)
	}
	set := func(col, hint float32, label, variable, expr string) *Block {
		return addAt(col, hint, "flow.set", label, map[string]string{"variable": variable, "value": expr})
	}
	gpioInit := func(col, hint float32, pin, mode, label string) *Block {
		return addAt(col, hint, "gpio.init", label, map[string]string{"pin": pin, "mode": mode})
	}
	gpioWrite := func(col, hint float32, pin, level, label string) *Block {
		return addAt(col, hint, "gpio.write", label, map[string]string{"pin": pin, "level": level})
	}
	ifBlock := func(col, hint float32, label, cond string) *Block {
		return addAt(col, hint, "flow.if", label, map[string]string{"condition": cond})
	}
	delay := func(col, hint float32, ms, label string) *Block {
		return addAt(col, hint, "flow.delay", label, map[string]string{"ms": ms})
	}

	// ================= 初始化链（列 x=40）=================
	const initCol float32 = 40
	const isrCol float32 = 360
	const loopCol float32 = 700
	const bodyCol float32 = 980
	const branchCol float32 = 1320
	const branch2Col float32 = 1660
	const branch3Col float32 = 2000
	initSeq := []*Block{}
	initSeq = append(initSeq,
		gpioInit(initCol, 20, "P0.1", "模拟输入", "P0.1 ADC 模拟输入（电压采样通道9）"),
		// HC-SR04 的 TRIG(P1.3 推挽输出/初始低) 与 ECHO(P4.0 浮空输入) 由下面 component.init 统一初始化，
		// 避免重复 GPIO 初始化触发引脚冲突校验。
		gpioInit(initCol, 0, "P1.4", "推挽输出", "P1.4 RQ_F 右前方向"),
		gpioWrite(initCol, 0, "P1.4", "低电平", "RQ_F 初始低"),
		gpioInit(initCol, 0, "P1.5", "推挽输出", "P1.5 RQ_B 右后方向/PWM"),
		gpioWrite(initCol, 0, "P1.5", "低电平", "RQ_B 初始低"),
		gpioInit(initCol, 0, "P1.6", "推挽输出", "P1.6 LQ_F 左前方向/PWM"),
		gpioWrite(initCol, 0, "P1.6", "低电平", "LQ_F 初始低"),
		gpioInit(initCol, 0, "P1.7", "推挽输出", "P1.7 LQ_B 左后方向/PWM"),
		gpioWrite(initCol, 0, "P1.7", "低电平", "LQ_B 初始低"),
		gpioInit(initCol, 0, "P4.1", "推挽输出", "P4.1 有源蜂鸣器输出"),
		gpioWrite(initCol, 0, "P4.1", "低电平", "蜂鸣器初始关闭"),
		gpioInit(initCol, 0, "P4.2", "推挽输出", "P4.2 左转向灯输出"),
		gpioWrite(initCol, 0, "P4.2", "低电平", "左转向灯初始关闭"),
		gpioInit(initCol, 0, "P4.3", "推挽输出", "P4.3 右转向灯输出"),
		gpioWrite(initCol, 0, "P4.3", "低电平", "右转向灯初始关闭"),
		gpioInit(initCol, 0, "P3.2", "浮空输入", "P3.2 左红外循迹 ML 输入"),
		gpioInit(initCol, 0, "P0.6", "浮空输入", "P0.6 右红外循迹 MR 输入"),
	)
	dsInit := addAt(initCol, 0, "component.init", "初始化 DS18B20 单总线温度（P4.7）", map[string]string{
		"component": "ds18b20", "instance": "temp1", "model": "DS18B20", "pin": "P4.7",
	})
	ultraInit := addAt(initCol, 0, "component.init", "初始化 HC-SR04 超声波（TRIG P1.3 / ECHO P4.0）", map[string]string{
		"component": "ultrasonic", "instance": "ultra1", "model": "HC-SR04", "pin": "P1.3", "pin2": "P4.0",
	})
	initSeq = append(initSeq, dsInit, ultraInit)
	adcInit := addAt(initCol, 0, "adc.read", "初始化并采样 ADC1 通道9（P0.1）", map[string]string{
		"instance": "ADC1", "channel": "9", "variable": "adc_raw",
	})
	initSeq = append(initSeq, adcInit,
		set(initCol, 0, "换算初始外部电压 mV（3倍分压）", "voltage_mv", "(int)(((unsigned long)adc_raw * 7500UL) / 4096UL)"),
	)
	oledInit := addAt(initCol, 0, "oled.init", "初始化 OLED 128x64（软件 I2C：SCL P4.5 / SDA P4.4 / 0x3C）", map[string]string{
		"instance": "ssd1306", "interface": "I2C", "bus": "I2C1", "address": "0x3C",
		"driver": "SSD1306", "width": "128", "height": "64", "scl": "P4.5", "sda": "P4.4",
	})
	initSeq = append(initSeq, oledInit,
		addAt(initCol, 0, "oled.font_ascii", "导入全部 ASCII 字库（数字/字母/符号）", nil),
		addAt(initCol, 0, "oled.clear", "OLED 清屏", map[string]string{"instance": "ssd1306"}),
		addAt(initCol, 0, "oled.show", "OLED 启动画面第1行", map[string]string{
			"instance": "ssd1306", "layout": "单行", "mode": "文本", "text": "Car STC32G", "font": "16x16", "line": "1", "col": "0",
		}),
		addAt(initCol, 0, "oled.show", "OLED 启动画面第2行", map[string]string{
			"instance": "ssd1306", "layout": "单行", "mode": "文本", "text": "UART1 19200", "font": "16x16", "line": "2", "col": "0",
		}),
		addAt(initCol, 0, "oled.show", "OLED 启动画面第3行", map[string]string{
			"instance": "ssd1306", "layout": "单行", "mode": "文本", "text": "TileMCU", "font": "16x16", "line": "3", "col": "0",
		}),
	)
	uartInit := addAt(initCol, 0, "uart.init", "初始化 UART1（P3.7 TX / P3.6 RX，19200 8N1）", map[string]string{
		"instance": "UART1", "baud": "19200", "tx": "P3.7", "rx": "P3.6",
	})
	rxISR := addAt(initCol, 0, "uart.rx_isr", "注册 UART1 接收中断回调", map[string]string{
		"instance": "UART1", "mode": "RxCplt 字节中断",
	})
	isrSet := addAt(isrCol, rxISR.Y, "flow.set", "中断内保存命令字节 data[0]", map[string]string{
		"variable": "uart_cmd", "value": "data[0]",
	})
	link(rxISR.ID, "isr", isrSet.ID, "in")
	initSeq = append(initSeq, uartInit, rxISR)
	seq(initSeq...)

	// ================= 主循环（列 x=700，循环体列 x=980）=================
	loop := addAt(loopCol, 20, "flow.loop", "主循环（10ms 周期）", map[string]string{"condition": "1"})
	link(initSeq[len(initSeq)-1].ID, "out", loop.ID, "in")

	bodyFirst := set(bodyCol, 20, "取出本轮回调命令并清空", "cmd", "uart_cmd")
	cmdClear := set(bodyCol, 0, "清空命令缓冲，避免重复执行", "uart_cmd", "0")
	link(loop.ID, "body", bodyFirst.ID, "in")
	seqConnect(bodyFirst, cmdClear)
	bodyTail := cmdClear

	// ---- 命令处理：0x01 ~ 0x14（顺序 if 链，经 next 端口串联）----
	appendBodyIf := func(cond, title string) *Block {
		b := ifBlock(bodyCol, 0, title, cond)
		seqConnect(bodyTail, b)
		bodyTail = b
		return b
	}
	toggleCmdBody := func(parent *Block, flag string) {
		col := branchCol
		setFlag := set(col, parent.Y, "切换 "+flag+" 开关", flag, "1 - "+flag)
		ifOff := ifBlock(col, 0, flag+" == 0 关闭时停车延时1.5s并清灯/蜂鸣器", flag+" == 0")
		stopR := addAt(col, 0, "pwm.stop", "停止右电机 PWM", map[string]string{"instance": "T4", "channel": "CH1"})
		stopL := addAt(col, 0, "pwm.stop", "停止左电机 PWM", map[string]string{"instance": "T4", "channel": "CH2"})
		stopState := set(col, 0, "停车 car_state=5", "car_state", "5")
		dl := delay(col, 0, "1500", "延时 1500ms（与原关机流程一致）")
		stopState2 := set(col, 0, "保持停车状态", "car_state", "5")
		ledL0 := gpioWrite(col, 0, "P4.2", "低电平", "左转向灯灭")
		ledR0 := gpioWrite(col, 0, "P4.3", "低电平", "右转向灯灭")
		buz0 := gpioWrite(col, 0, "P4.1", "低电平", "蜂鸣器停")
		seqConnect(setFlag, ifOff)
		branch(ifOff, "true", stopR, stopL, stopState, dl, stopState2, ledL0, ledR0, buz0)
		branch(parent, "true", setFlag)
	}

	// 0x01 前进
	ifCmd := appendBodyIf("cmd == 0x01", "0x01 前进")
	b1 := set(branchCol, ifCmd.Y, "显示状态 Go(1)", "state", "1")
	b2 := set(branchCol, 0, "运动状态前进 car_state=1", "car_state", "1")
	branch(ifCmd, "true", b1, b2)

	// 0x02 停止
	ifCmd = appendBodyIf("cmd == 0x02", "0x02 停止")
	b1 = set(branchCol, ifCmd.Y, "显示状态 Stop(2)", "state", "2")
	b2 = set(branchCol, 0, "运动状态停止 car_state=5", "car_state", "5")
	branch(ifCmd, "true", b1, b2)

	// 0x03 后退
	ifCmd = appendBodyIf("cmd == 0x03", "0x03 后退")
	b1 = set(branchCol, ifCmd.Y, "显示状态 Back(3)", "state", "3")
	b2 = set(branchCol, 0, "运动状态后退 car_state=2", "car_state", "2")
	branch(ifCmd, "true", b1, b2)

	// 0x04 右转
	ifCmd = appendBodyIf("cmd == 0x04", "0x04 右转")
	b1 = set(branchCol, ifCmd.Y, "显示状态 Right(4)", "state", "4")
	b2 = set(branchCol, 0, "运动状态右转 car_state=4", "car_state", "4")
	branch(ifCmd, "true", b1, b2)

	// 0x05 左转
	ifCmd = appendBodyIf("cmd == 0x05", "0x05 左转")
	b1 = set(branchCol, ifCmd.Y, "显示状态 Left(5)", "state", "5")
	b2 = set(branchCol, 0, "运动状态左转 car_state=3", "car_state", "3")
	branch(ifCmd, "true", b1, b2)

	// 0x06 加速
	ifCmd = appendBodyIf("cmd == 0x06", "0x06 加速档位")
	branch(ifCmd, "true", set(branchCol, ifCmd.Y, "加速：20->40->60->80->100", "pwm",
		"(pwm == 20) ? 40 : ((pwm == 40) ? 60 : ((pwm == 60) ? 80 : ((pwm == 80) ? 100 : pwm)))"))

	// 0x07 减速
	ifCmd = appendBodyIf("cmd == 0x07", "0x07 减速档位")
	branch(ifCmd, "true", set(branchCol, ifCmd.Y, "减速：100->80->60->40->20", "pwm",
		"(pwm == 100) ? 80 : ((pwm == 80) ? 60 : ((pwm == 60) ? 40 : ((pwm == 40) ? 20 : pwm)))"))

	// 0x08 超声波避障开关
	ifCmd = appendBodyIf("cmd == 0x08", "0x08 切换超声波避障")
	toggleCmdBody(ifCmd, "csb_toggle")

	// 0x09 红外循迹开关
	ifCmd = appendBodyIf("cmd == 0x09", "0x09 切换红外循迹")
	toggleCmdBody(ifCmd, "hwxj_toggle")

	// 0x10 / 0x11 转向灯翻转
	ifCmd = appendBodyIf("cmd == 0x10", "0x10 翻转左转向灯 P4.2")
	branch(ifCmd, "true", addAt(branchCol, ifCmd.Y, "gpio.toggle", "翻转 P4.2 左转向灯", map[string]string{"pin": "P4.2"}))
	ifCmd = appendBodyIf("cmd == 0x11", "0x11 翻转右转向灯 P4.3")
	branch(ifCmd, "true", addAt(branchCol, ifCmd.Y, "gpio.toggle", "翻转 P4.3 右转向灯", map[string]string{"pin": "P4.3"}))

	// 0x12 / 0x13 蜂鸣器
	ifCmd = appendBodyIf("cmd == 0x12", "0x12 蜂鸣器响")
	branch(ifCmd, "true", gpioWrite(branchCol, ifCmd.Y, "P4.1", "高电平", "P4.1 蜂鸣器高电平"))
	ifCmd = appendBodyIf("cmd == 0x13", "0x13 蜂鸣器停")
	branch(ifCmd, "true", gpioWrite(branchCol, ifCmd.Y, "P4.1", "低电平", "P4.1 蜂鸣器低电平"))

	// 0x14 刷新 ADC
	ifCmd = appendBodyIf("cmd == 0x14", "0x14 刷新 ADC 电压")
	adcRefresh := addAt(branchCol, ifCmd.Y, "adc.read", "采样 ADC1 通道9", map[string]string{"instance": "ADC1", "channel": "9", "variable": "adc_raw"})
	adcCalc := set(branchCol, 0, "换算电压 mV = ADC*7500/4096", "voltage_mv", "(int)(((unsigned long)adc_raw * 7500UL) / 4096UL)")
	branch(ifCmd, "true", adcRefresh, adcCalc)

	// 读取毫秒计时，作为协作式时间片基准
	nowBlock := addAt(bodyCol, 0, "time.millis", "读取毫秒计时 now_ms", map[string]string{"variable": "now_ms"})
	seqConnect(bodyTail, nowBlock)
	bodyTail = nowBlock

	// ---- 红外循迹模式（hwxj_toggle）----
	const subCol float32 = branchCol
	const sub2Col float32 = branch2Col
	trackIf := appendBodyIf("hwxj_toggle == 1", "红外循迹模式使能？")
	trackReadML := addAt(subCol, trackIf.Y, "gpio.read", "读左红外 ML（P3.2）", map[string]string{"pin": "P3.2", "variable": "ir_ml"})
	trackReadMR := addAt(subCol, 0, "gpio.read", "读右红外 MR（P0.6）", map[string]string{"pin": "P0.6", "variable": "ir_mr"})
	trackStraight := ifBlock(subCol, 0, "两侧都在黑线或都离线 -> 直行", "(ir_ml == 1 && ir_mr == 1) || (ir_ml == 0 && ir_mr == 0)")
	trackLeft := ifBlock(subCol, 0, "ML=1 MR=0 -> 左转", "ir_ml == 1 && ir_mr == 0")
	trackRight := ifBlock(subCol, 0, "ML=0 MR=1 -> 右转", "ir_ml == 0 && ir_mr == 1")
	seq(trackReadML, trackReadMR, trackStraight, trackLeft, trackRight)
	ts1 := set(sub2Col, trackStraight.Y, "循迹直行占空比 15", "pwm", "15")
	ts2 := set(sub2Col, 0, "循迹直行 car_state=1", "car_state", "1")
	branch(trackStraight, "true", ts1, ts2)
	tl1 := set(sub2Col, trackLeft.Y, "循迹转向占空比 15", "pwm", "15")
	tl2 := set(sub2Col, 0, "循迹左转 car_state=3", "car_state", "3")
	branch(trackLeft, "true", tl1, tl2)
	tr1 := set(sub2Col, trackRight.Y, "循迹转向占空比 15", "pwm", "15")
	tr2 := set(sub2Col, 0, "循迹右转 car_state=4", "car_state", "4")
	branch(trackRight, "true", tr1, tr2)

	// ---- 超声波自动避障（csb_toggle，每 100ms 测距一次）----
	avoidIf := appendBodyIf("csb_toggle == 1 && (uint32_t)(now_ms - last_avoid_ms) >= 100", "超声波避障使能且 100ms 到？")
	avoidStamp := set(subCol, avoidIf.Y, "记录本次避障时间", "last_avoid_ms", "now_ms")
	avoidRead := addAt(subCol, 0, "component.read", "读取 HC-SR04 距离 cm", map[string]string{
		"component": "ultrasonic", "instance": "ultra1", "model": "HC-SR04", "channel": "distance", "variable": "distance_cm",
	})
	avoidFar := ifBlock(subCol, 0, "距离 >=15cm：前进并关蜂鸣器", "distance_cm >= 15")
	avoidMid := ifBlock(subCol, 0, "10~14cm：后退+蜂鸣750ms后右转750ms", "distance_cm >= 10 && distance_cm < 15")
	avoidNear := ifBlock(subCol, 0, "5~9cm：后退+蜂鸣1500ms后左转1500ms", "distance_cm >= 5 && distance_cm < 10")
	avoidClose := ifBlock(subCol, 0, "<5cm：持续后退+蜂鸣", "distance_cm < 5")
	seq(avoidStamp, avoidRead, avoidFar, avoidMid, avoidNear, avoidClose)
	{
		col := branch3Col
		f1 := gpioWrite(col, avoidFar.Y, "P4.1", "低电平", "距离安全：蜂鸣器关")
		f2 := set(col, 0, "安全距离前进 car_state=1", "car_state", "1")
		branch(avoidFar, "true", f1, f2)
		m1 := set(col, avoidMid.Y, "后退 car_state=2", "car_state", "2")
		m2 := gpioWrite(col, 0, "P4.1", "高电平", "蜂鸣器响")
		m3 := delay(col, 0, "750", "后退+蜂鸣 750ms")
		m4 := gpioWrite(col, 0, "P4.1", "低电平", "蜂鸣器关")
		m5 := gpioWrite(col, 0, "P4.2", "高电平", "左转向灯亮（P4.2）")
		m6 := set(col, 0, "左转 car_state=3", "car_state", "3")
		m7 := delay(col, 0, "750", "左转 750ms")
		m8 := gpioWrite(col, 0, "P4.2", "低电平", "左转向灯灭")
		branch(avoidMid, "true", m1, m2, m3, m4, m5, m6, m7, m8)
		n1 := set(col, avoidNear.Y, "后退 car_state=2", "car_state", "2")
		n2 := gpioWrite(col, 0, "P4.1", "高电平", "蜂鸣器响")
		n3 := delay(col, 0, "1500", "后退+蜂鸣 1500ms")
		n4 := gpioWrite(col, 0, "P4.1", "低电平", "蜂鸣器关")
		n5 := gpioWrite(col, 0, "P4.3", "高电平", "右转向灯亮（P4.3）")
		n6 := set(col, 0, "右转 car_state=4", "car_state", "4")
		n7 := delay(col, 0, "1500", "右转 1500ms")
		n8 := gpioWrite(col, 0, "P4.3", "低电平", "右转向灯灭")
		branch(avoidNear, "true", n1, n2, n3, n4, n5, n6, n7, n8)
		c1 := set(col, avoidClose.Y, "危险距离后退 car_state=2", "car_state", "2")
		c2 := gpioWrite(col, 0, "P4.1", "高电平", "蜂鸣器持续响")
		branch(avoidClose, "true", c1, c2)
	}

	// ---- 每秒遥测：温度/ADC/OLED 4 行 + 12 位 ASCII 串口帧 ----
	telIf := appendBodyIf("(uint32_t)(now_ms - last_tick_ms) >= 1000", "1 秒遥测与 OLED 刷新时间到？")
	tStamp := set(subCol, telIf.Y, "记录本次遥测时间", "last_tick_ms", "now_ms")
	tTemp := addAt(subCol, 0, "component.read", "读取 DS18B20 温度×10（P4.7）", map[string]string{
		"component": "ds18b20", "instance": "temp1", "model": "DS18B20", "channel": "temperature_x10", "variable": "temp_x10",
	})
	tADC := addAt(subCol, 0, "adc.read", "采样 ADC1 通道9（P0.1）", map[string]string{"instance": "ADC1", "channel": "9", "variable": "adc_raw"})
	tCalcV := set(subCol, 0, "计算外部电压 mV = ADC*7500/4096", "voltage_mv", "(int)(((unsigned long)adc_raw * 7500UL) / 4096UL)")
	tCalcGear := set(subCol, 0, "计算档位 gear = pwm / 20", "gear", "pwm / 20")
	tWhole := set(subCol, 0, "温度整数 temp_x10/10", "temp_whole", "temp_x10 / 10")
	tFrac := set(subCol, 0, "温度小数 abs(temp_x10)%10", "temp_frac", "(temp_x10 < 0 ? -temp_x10 : temp_x10) % 10")
	tX100 := set(subCol, 0, "串口遥测温度×100", "temp_x100", "temp_x10 * 10")
	tClear := addAt(subCol, 0, "oled.clear", "清屏准备刷新 4 行", map[string]string{"instance": "ssd1306"})
	tLine1 := addAt(subCol, 0, "oled.show", "第1行：ADC 电压", map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "自动", "text": "ADC:%04dmV", "args": "voltage_mv", "font": "16x16", "line": "1", "col": "0",
	})
	tLine2 := addAt(subCol, 0, "oled.show", "第2行：状态/档位/模式/红外", map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "自动", "text": "S%d L%d W%d T%d M%d%d",
		"args": "state, gear, csb_toggle, hwxj_toggle, ir_mr, ir_ml", "font": "16x16", "line": "2", "col": "0",
	})
	tLine3 := addAt(subCol, 0, "oled.show", "第3行：HC-SR04 距离", map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "自动", "text": "Range:%03dcm", "args": "distance_cm", "font": "16x16", "line": "3", "col": "0",
	})
	tLine4 := addAt(subCol, 0, "oled.show", "第4行：DS18B20 温度", map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "自动", "text": "Temp:%d.%d C", "args": "temp_whole, temp_frac", "font": "16x16", "line": "4", "col": "0",
	})
	tUART := addAt(subCol, 0, "uart.send", "串口发送 12 位遥测帧（电压4+距离4+温度4）", map[string]string{
		"instance": "UART1", "data": "%04d%04d%04d", "args": "voltage_mv, distance_cm, temp_x100", "encoding": "GBK（串口助手默认）",
	})
	seq(tStamp, tTemp, tADC, tCalcV, tCalcGear, tWhole, tFrac, tX100, tClear, tLine1, tLine2, tLine3, tLine4, tUART)
	branch(telIf, "true", tStamp)

	// ---- L298N 电机 PWM 输出：按 car_state 切换方向脚，同一通道自动关旧引脚 ----
	motorIf := appendBodyIf("car_state == 1", "前进：右 P1.5 / 左 P1.7 PWM")
	{
		w1 := addAt(subCol, motorIf.Y, "pwm.dynamic", "右轮前进 PWM P1.5", map[string]string{
			"instance": "T4", "channel": "CH1", "pin": "P1.5", "frequency": "40", "duty": "pwm",
		})
		w2 := addAt(subCol, 0, "pwm.dynamic", "左轮前进 PWM P1.7", map[string]string{
			"instance": "T4", "channel": "CH2", "pin": "P1.7", "frequency": "40", "duty": "pwm",
		})
		branch(motorIf, "true", w1, w2)
	}
	motorBack := appendBodyIf("car_state == 2", "后退：右 P1.4 / 左 P1.6 PWM")
	{
		w1 := addAt(subCol, motorBack.Y, "pwm.dynamic", "右轮后退 PWM P1.4", map[string]string{
			"instance": "T4", "channel": "CH1", "pin": "P1.4", "frequency": "40", "duty": "pwm",
		})
		w2 := addAt(subCol, 0, "pwm.dynamic", "左轮后退 PWM P1.6", map[string]string{
			"instance": "T4", "channel": "CH2", "pin": "P1.6", "frequency": "40", "duty": "pwm",
		})
		branch(motorBack, "true", w1, w2)
	}
	motorLeft := appendBodyIf("car_state == 3", "左转：右 P1.5 / 左 P1.6 PWM")
	{
		w1 := addAt(subCol, motorLeft.Y, "pwm.dynamic", "右轮前进 PWM P1.5", map[string]string{
			"instance": "T4", "channel": "CH1", "pin": "P1.5", "frequency": "40", "duty": "pwm",
		})
		w2 := addAt(subCol, 0, "pwm.dynamic", "左轮后退 PWM P1.6", map[string]string{
			"instance": "T4", "channel": "CH2", "pin": "P1.6", "frequency": "40", "duty": "pwm",
		})
		branch(motorLeft, "true", w1, w2)
	}
	motorRight := appendBodyIf("car_state == 4", "右转：右 P1.4 / 左 P1.7 PWM")
	{
		w1 := addAt(subCol, motorRight.Y, "pwm.dynamic", "右轮后退 PWM P1.4", map[string]string{
			"instance": "T4", "channel": "CH1", "pin": "P1.4", "frequency": "40", "duty": "pwm",
		})
		w2 := addAt(subCol, 0, "pwm.dynamic", "左轮前进 PWM P1.7", map[string]string{
			"instance": "T4", "channel": "CH2", "pin": "P1.7", "frequency": "40", "duty": "pwm",
		})
		branch(motorRight, "true", w1, w2)
	}
	motorStop := appendBodyIf("car_state == 5", "停止：两路 PWM 停输出并拉低方向脚")
	{
		s1 := addAt(subCol, motorStop.Y, "pwm.stop", "停止右轮 PWM CH1", map[string]string{"instance": "T4", "channel": "CH1"})
		s2 := addAt(subCol, 0, "pwm.stop", "停止左轮 PWM CH2", map[string]string{"instance": "T4", "channel": "CH2"})
		branch(motorStop, "true", s1, s2)
	}

	// 10ms 主循环节拍
	loopDelay := delay(bodyCol, 0, "10", "主循环节拍 10ms")
	seqConnect(bodyTail, loopDelay)

	return p
}
