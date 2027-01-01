//go:build !js

package main

// buildMecanumCarTemplate reconstructs the reference project
// mecanum-wheel-car-ble-voice-stm32 with native TileMCU blocks only.
//
// Reference wiring (STM32F407VET6):
//   - 4 wheel L298N style driver: TIM3 CH1..CH4 on PA6/PA7/PB0/PB1,
//     direction pins PE4/PE5 (RF), PE3/PE2 (RR), PD12/PD13 (LF), PD14/PD15 (LR),
//     common enable PC4.
//   - Status LED: PB13 (active high).
//   - HC-SR04: TRIG PD11, ECHO PD10.
//   - USART1: PA9/PA10 115200 debug.
//   - USART3: PD8/PD9 115200 BLE module, enable PB15 high.
//   - UART4: PC10/PC11 9600 SU-03T offline voice, enable PC12 high.
func buildMecanumCarTemplate() *Project {
	p := NewProject("mecanum-wheel-car-ble-voice-stm32", "STM32F407VET6")
	p.Description = "复刻 mecanum-wheel-car-ble-voice-stm32：STM32F407VET6 四轮小车（TIM3 四路 PWM：PA6/PA7/PB0/PB1 + 方向 PE4/PE5、PE3/PE2、PD12/PD13、PD14/PD15 + 使能 PC4）；LED PB13；HC-SR04（TRIG PD11 / ECHO PD10）自动避障 6 步巡逻；USART1(PA9/PA10) 调试回显；USART3(PD8/PD9，使能 PB15) 蓝牙 AT 初始化与 G/B/L/R/P/D/U/O/I/S/A 指令；UART4(PC10/PC11，使能 PC12，9600) SU-03T 离线语音 0x0A/0xA0/0x43/0x44/U/O/I/S 指令。全部使用原生积木实现。"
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
	chain := func(blocks ...*Block) {
		for i := 0; i+1 < len(blocks); i++ {
			if blocks[i] != nil && blocks[i+1] != nil {
				link(blocks[i].ID, "out", blocks[i+1].ID, "in")
			}
		}
	}

	// ---------------- Initialization chain ----------------
	ledInit := add("gpio.init", "LED PB13 推挽输出", 40, 40, map[string]string{
		"pin": "PB13", "mode": "推挽输出",
	})
	ledInitLow := add("gpio.write", "LED PB13 初始熄灭", 40, 80, map[string]string{
		"pin": "PB13", "level": "低电平",
	})
	ultraInit := add("component.init", "HC-SR04 超声波 (TRIG PD11 / ECHO PD10)", 40, 120, map[string]string{
		"component": "ultrasonic", "instance": "ultrasonic1", "model": "HC-SR04",
		"pin": "PD11", "pin2": "PD10", "bus": "GPIO", "address": "-",
	})
	uart1Init := add("uart.init", "USART1 调试串口 (PA9/PA10 115200)", 40, 200, map[string]string{
		"instance": "USART1", "baud": "115200", "tx": "PA9", "rx": "PA10",
	})
	uart3Init := add("uart.init", "USART3 蓝牙串口 (PD8/PD9 115200)", 40, 280, map[string]string{
		"instance": "USART3", "baud": "115200", "tx": "PD8", "rx": "PD9",
	})
	bleEnInit := add("gpio.init", "蓝牙模块使能 PB15 输出", 40, 320, map[string]string{
		"pin": "PB15", "mode": "推挽输出",
	})
	bleEnHigh := add("gpio.write", "蓝牙模块使能拉高", 40, 336, map[string]string{
		"pin": "PB15", "level": "高电平",
	})
	bleAT1 := add("uart.send", "BLE：ATE1", 40, 360, map[string]string{
		"instance": "USART3", "data": "ATE1\r\n", "encoding": "UTF-8",
	})
	d1 := add("flow.delay", "延时 2000ms", 40, 440, map[string]string{"ms": "2000"})
	bleAT2 := add("uart.send", "BLE：AT+BLEMODE=0", 40, 520, map[string]string{
		"instance": "USART3", "data": "AT+BLEMODE=0\r\n", "encoding": "UTF-8",
	})
	d2 := add("flow.delay", "延时 2000ms", 40, 600, map[string]string{"ms": "2000"})
	bleAT3 := add("uart.send", "BLE：AT+GMR", 40, 680, map[string]string{
		"instance": "USART3", "data": "AT+GMR\r\n", "encoding": "UTF-8",
	})
	d3 := add("flow.delay", "延时 1000ms", 40, 760, map[string]string{"ms": "1000"})
	uart4Init := add("uart.init", "UART4 语音串口 (PC10/PC11 9600)", 40, 840, map[string]string{
		"instance": "UART4", "baud": "9600", "tx": "PC10", "rx": "PC11",
	})
	voiceEnInit := add("gpio.init", "SU-03T 使能 PC12 输出", 40, 920, map[string]string{
		"pin": "PC12", "mode": "推挽输出",
	})
	voiceEnHigh := add("gpio.write", "SU-03T 使能拉高", 40, 1000, map[string]string{
		"pin": "PC12", "level": "高电平",
	})
	carInit := add("car.init", "四轮小车驱动初始化 (TIM3 4×PWM)", 40, 1080, map[string]string{
		"pwm1": "PA6", "pwm2": "PA7", "pwm3": "PB0", "pwm4": "PB1",
		"in1_1": "PE4", "in2_1": "PE5",
		"in1_2": "PE3", "in2_2": "PE2",
		"in1_3": "PD12", "in2_3": "PD13",
		"in1_4": "PD14", "in2_4": "PD15",
		"en": "PC4", "hz": "1000",
	})

	// ---------------- BLE USART3 command callback ----------------
	bleISR := add("uart.rx_isr", "USART3 接收中断：蓝牙指令分发", 40, 1220, map[string]string{
		"instance": "USART3", "mode": "RxCplt 字节中断",
	})
	bleEcho := add("uart.send", "回显收到的字节到 USART1", 300, 1300, map[string]string{
		"instance": "USART1", "data": "%c", "args": "data[0]", "encoding": "UTF-8",
	})
	if bleISR != nil && bleEcho != nil {
		link(bleISR.ID, "isr", bleEcho.ID, "in")
	}
	prev := bleEcho
	prevPort := "out"

	bleIf := func(label, cond string, y float32, actions ...*Block) {
		ifb := add("flow.if", label, 60, y, map[string]string{"condition": cond})
		if ifb == nil {
			return
		}
		if prev != nil {
			link(prev.ID, prevPort, ifb.ID, "in")
		}
		chain(actions...)
		if len(actions) > 0 && actions[0] != nil {
			link(ifb.ID, "true", actions[0].ID, "in")
		}
		prev = ifb
		prevPort = "next"
	}

	bleIf("G：前进", "len > 0 && data[0] == 'G'", 1400,
		add("car.move", "前进（speed=run_speed）", 320, 1480, map[string]string{"action": "前进", "speed": "run_speed"}))
	bleIf("B：后退", "len > 0 && data[0] == 'B'", 1560,
		add("car.move", "后退（speed=run_speed）", 320, 1640, map[string]string{"action": "后退", "speed": "run_speed"}))
	bleIf("L：左转", "len > 0 && data[0] == 'L'", 1720,
		add("car.move", "左转（speed=run_speed）", 320, 1800, map[string]string{"action": "左转", "speed": "run_speed"}))
	bleIf("R：右转", "len > 0 && data[0] == 'R'", 1880,
		add("car.move", "右转（speed=run_speed）", 320, 1960, map[string]string{"action": "右转", "speed": "run_speed"}))
	bleIf("P：停止", "len > 0 && data[0] == 'P'", 2040,
		add("car.move", "停止", 320, 2120, map[string]string{"action": "停止", "speed": "0"}))
	bleIf("D：加速 +50", "len > 0 && data[0] == 'D'", 2200,
		add("flow.add", "run_speed += 50", 320, 2280, map[string]string{"variable": "run_speed", "op": "+=", "value": "50"}))
	bleIf("U：减速 -50", "len > 0 && data[0] == 'U'", 2360,
		add("flow.add", "run_speed -= 50", 320, 2440, map[string]string{"variable": "run_speed", "op": "-=", "value": "50"}))
	bleIf("O：LED 亮", "len > 0 && data[0] == 'O'", 2520,
		add("gpio.write", "LED 亮", 320, 2600, map[string]string{"pin": "PB13", "level": "高电平"}))
	bleIf("I：LED 灭", "len > 0 && data[0] == 'I'", 2680,
		add("gpio.write", "LED 灭", 320, 2760, map[string]string{"pin": "PB13", "level": "低电平"}))
	bleIf("S：LED 闪 3 次", "len > 0 && data[0] == 'S'", 2840,
		add("car.led_flash", "LED 闪 3 次", 320, 2920, map[string]string{"pin": "PB13", "times": "3", "ms": "150"}))

	// A：翻转自动避障开关；关闭时停车并清计数（参考工程未发送串口提示）
	aIf := add("flow.if", "A：切换自动避障", 60, 3000, map[string]string{"condition": "len > 0 && data[0] == 'A'"})
	if prev != nil && aIf != nil {
		link(prev.ID, prevPort, aIf.ID, "in")
	}
	aToggle := add("flow.set", "auto_avoid_flag = !auto_avoid_flag", 320, 3080, map[string]string{
		"variable": "auto_avoid_flag", "value": "!auto_avoid_flag",
	})
	aStateIf := add("flow.if", "auto_avoid_flag == 1 ?", 520, 3080, map[string]string{"condition": "auto_avoid_flag == 1"})
	if aIf != nil && aToggle != nil && aStateIf != nil {
		link(aIf.ID, "true", aToggle.ID, "in")
		link(aToggle.ID, "out", aStateIf.ID, "in")
	}
	offStop := add("car.move", "关闭避障时停车", 760, 3200, map[string]string{"action": "停止", "speed": "0"})
	offReset := add("flow.set", "avoid_time_cnt = 0", 760, 3280, map[string]string{"variable": "avoid_time_cnt", "value": "0"})
	chain(offStop, offReset)
	if aStateIf != nil && offStop != nil {
		link(aStateIf.ID, "false", offStop.ID, "in")
	}

	// ---------------- SU-03T UART4 voice command callback ----------------
	voiceISR := add("uart.rx_isr", "UART4 接收中断：语音指令分发", 40, 3500, map[string]string{
		"instance": "UART4", "mode": "RxCplt 字节中断",
	})
	var voicePrev *Block
	voicePrevPort := "isr"
	voiceIf := func(label, cond string, y float32, actions ...*Block) {
		ifb := add("flow.if", label, 60, y, map[string]string{"condition": cond})
		if ifb == nil {
			return
		}
		if voicePrev == nil {
			if voiceISR != nil {
				link(voiceISR.ID, voicePrevPort, ifb.ID, "in")
			}
		} else {
			link(voicePrev.ID, voicePrevPort, ifb.ID, "in")
		}
		chain(actions...)
		if len(actions) > 0 && actions[0] != nil {
			link(ifb.ID, "true", actions[0].ID, "in")
		}
		voicePrev = ifb
		voicePrevPort = "next"
	}
	voiceIf("0x0A：前进", "len > 0 && data[0] == 0x0A", 3580,
		add("car.move", "前进（speed=run1_speed）", 320, 3660, map[string]string{"action": "前进", "speed": "run1_speed"}))
	voiceIf("0xA0：后退", "len > 0 && data[0] == 0xA0", 3740,
		add("car.move", "后退（speed=run1_speed）", 320, 3820, map[string]string{"action": "后退", "speed": "run1_speed"}))
	voiceIf("0x43：左转", "len > 0 && data[0] == 0x43", 3900,
		add("car.move", "左转（speed=run1_speed）", 320, 3980, map[string]string{"action": "左转", "speed": "run1_speed"}))
	voiceIf("0x44：右转", "len > 0 && data[0] == 0x44", 4060,
		add("car.move", "右转（speed=run1_speed）", 320, 4140, map[string]string{"action": "右转", "speed": "run1_speed"}))
	voiceIf("U：减速 -50", "len > 0 && data[0] == 'U'", 4220,
		add("flow.add", "run1_speed -= 50", 320, 4300, map[string]string{"variable": "run1_speed", "op": "-=", "value": "50"}))
	voiceIf("O：LED 亮", "len > 0 && data[0] == 'O'", 4380,
		add("gpio.write", "LED 亮", 320, 4460, map[string]string{"pin": "PB13", "level": "高电平"}))
	voiceIf("I：LED 灭", "len > 0 && data[0] == 'I'", 4540,
		add("gpio.write", "LED 灭", 320, 4620, map[string]string{"pin": "PB13", "level": "低电平"}))
	voiceIf("S：LED 闪 3 次", "len > 0 && data[0] == 'S'", 4700,
		add("car.led_flash", "LED 闪 3 次", 320, 4780, map[string]string{"pin": "PB13", "times": "3", "ms": "150"}))

	// ---------------- Startup flash + main loop ----------------
	flashBoot := add("car.led_flash", "上电 LED 闪 3 次", 40, 4900, map[string]string{
		"pin": "PB13", "times": "3", "ms": "150",
	})

	initSeq := []*Block{
		ledInit, ledInitLow, ultraInit, uart1Init, uart3Init, bleEnInit, bleEnHigh, bleAT1, d1, bleAT2, d2, bleAT3, d3,
		uart4Init, voiceEnInit, voiceEnHigh, carInit, bleISR, voiceISR, flashBoot,
	}
	chain(initSeq...)

	loop := add("flow.loop", "主循环", 680, 40, map[string]string{"condition": "1"})
	if flashBoot != nil && loop != nil {
		link(flashBoot.ID, "out", loop.ID, "in")
	}

	outerIf := add("flow.if", "自动避障已开启？", 920, 60, map[string]string{"condition": "auto_avoid_flag == 1"})
	if loop != nil && outerIf != nil {
		link(loop.ID, "body", outerIf.ID, "in")
	}
	incTick := add("flow.add", "avoid_time_cnt++", 1180, 60, map[string]string{
		"variable": "avoid_time_cnt", "op": "+=", "value": "1",
	})
	if outerIf != nil && incTick != nil {
		link(outerIf.ID, "true", incTick.ID, "in")
	}
	innerIf := add("flow.if", "计数达到 100？", 1380, 60, map[string]string{"condition": "avoid_time_cnt >= 100"})
	if incTick != nil && innerIf != nil {
		link(incTick.ID, "out", innerIf.ID, "in")
	}
	readUltra := add("component.read", "读取 HC-SR04 距离 (cm)", 1620, 60, map[string]string{
		"component": "ultrasonic", "instance": "ultrasonic1", "model": "HC-SR04",
		"channel": "distance", "variable": "distance_cm",
	})
	avoid := add("car.avoidance", "超声波避障动作（阈值 25cm）", 1860, 60, map[string]string{
		"distance": "distance_cm", "threshold": "25", "forward_speed": "500", "backward_speed": "600", "led_pin": "PB13",
	})
	resetTick := add("flow.set", "avoid_time_cnt = 0", 2120, 60, map[string]string{
		"variable": "avoid_time_cnt", "value": "0",
	})
	if innerIf != nil && readUltra != nil {
		link(innerIf.ID, "true", readUltra.ID, "in")
	}
	chain(readUltra, avoid, resetTick)
	loopDelay := add("flow.delay", "自动避障分支延时 10ms", 1620, 260, map[string]string{"ms": "10"})
	if innerIf != nil && loopDelay != nil {
		link(innerIf.ID, "next", loopDelay.ID, "in")
	}

	// Pre-created variables visible in the variable pickers.
	p.AddVariable("run_speed", "int", "300", "蓝牙 BLE 控制默认速度（D +50 / U -50）")
	p.AddVariable("run1_speed", "int", "300", "离线语音 SU-03T 默认速度（U -50）")
	p.AddVariable("auto_avoid_flag", "int", "0", "自动避障开关（A 指令翻转）")
	p.AddVariable("avoid_time_cnt", "int", "0", "自动避障 10ms 计数（达到 100 触发一次测距避障）")
	p.AddVariable("distance_cm", "int", "0", "HC-SR04 测得距离（cm）")
	p.NormalizeVariables()
	return p
}
