//go:build !js

package main

// buildMonocularRangeTemplate recreates the STM32 side of the
// `monocular-ranging-maixcam-stm32-tjc-screen` project using native blocks:
//
//	MaixCam 视觉端  -> USART1 (PA9 TX / PA10 RX, 115200) -> STM32F103C8T6
//	STM32F103C8T6   -> USART2 (PA2 TX / PA3 RX, 115200) -> 陶晶驰 TJC 串口屏
//	LED             -> PC13 (高电平点亮)
//	按键            -> PB4 / PB5 / PB8 / PB9 (内部上拉，低电平有效)
//
// MaixCam sends `$D:<distance_cm_x100>,W:<pixel_width>,H:<pixel_height>#\r\n`
// every 200 ms. The TJC HMI uses a virtual float widget x0 (2 decimals) that
// renders x0.val=2125 as 21.25, plus text widget t2 and picture widget p0.
func buildMonocularRangeTemplate() *Project {
	p := NewProject("monocular-range-maixcam-tjc", "STM32F103C8T6")
	p.Description = "复刻 MaixCam 单目测距 + STM32F103C8T6 + 陶晶驰 TJC 串口屏工程：USART1(PA9/PA10,115200) 接 MaixCam，原生测距帧解析积木跨调用缓存并按 `$D:距离×100,W:宽,H:高#` 拆包解析，支持拆包/粘包/乱码过滤；USART2(PA2/PA3,115200) 驱动 TJC 屏刷新模式文本 t2、虚拟浮点距离 x0.val 与数字控件 n0.val（自动追加 0xFF 0xFF 0xFF）；PC13 LED 与 PB4/PB5/PB8/PB9 四个按键分别控制开关灯及 p0.pic=0/1 页面图片切换。"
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

	// ---------------- 初始化链 ----------------
	ledInit := add("gpio.init", "LED PC13 推挽输出", 40, 40, map[string]string{
		"pin": "PC13", "mode": "推挽输出",
	})
	maixUART := add("uart.init", "MaixCam 视觉串口 USART1 (PA9/PA10)", 40, 120, map[string]string{
		"instance": "USART1", "baud": "115200", "tx": "PA9", "rx": "PA10",
	})
	tjcUART := add("uart.init", "陶晶驰 TJC 串口屏 USART2 (PA2/PA3)", 40, 200, map[string]string{
		"instance": "USART2", "baud": "115200", "tx": "PA2", "rx": "PA3",
	})
	key0Init := add("key.init", "按键0 PB4：开灯", 40, 280, map[string]string{
		"index": "0", "pin": "PB4", "active": "低电平有效（按下接地）", "pull": "内部上拉",
		"debounce_ms": "20", "long_ms": "800", "double_ms": "250",
	})
	key1Init := add("key.init", "按键1 PB5：关灯", 40, 350, map[string]string{
		"index": "1", "pin": "PB5", "active": "低电平有效（按下接地）", "pull": "内部上拉",
		"debounce_ms": "20", "long_ms": "800", "double_ms": "250",
	})
	key2Init := add("key.init", "按键2 PB8：切换图片0并刷新距离", 40, 420, map[string]string{
		"index": "2", "pin": "PB8", "active": "低电平有效（按下接地）", "pull": "内部上拉",
		"debounce_ms": "20", "long_ms": "800", "double_ms": "250",
	})
	key3Init := add("key.init", "按键3 PB9：切换图片1", 40, 490, map[string]string{
		"index": "3", "pin": "PB9", "active": "低电平有效（按下接地）", "pull": "内部上拉",
		"debounce_ms": "20", "long_ms": "800", "double_ms": "250",
	})
	page0 := add("tjc.command", "TJC 启动进入第 0 页", 40, 560, map[string]string{
		"instance": "USART2", "command": "page 0",
	})
	initChain := []*Block{ledInit, maixUART, tjcUART, key0Init, key1Init, key2Init, key3Init, page0}
	for i := 0; i+1 < len(initChain); i++ {
		if initChain[i] != nil && initChain[i+1] != nil {
			link(initChain[i].ID, "out", initChain[i+1].ID, "in")
		}
	}

	loop := add("flow.loop", "主循环：20ms 测距解析与按键处理", 360, 40, map[string]string{"condition": "1"})
	if page0 != nil && loop != nil {
		link(page0.ID, "out", loop.ID, "in")
	}

	// ---------------- 测距帧解析 + TJC 刷新 ----------------
	parse := add("vision.range_parse", "解析 MaixCam 测距帧", 560, 40, map[string]string{
		"instance":     "USART1",
		"distance_var": "dist_x100",
		"width_var":    "object_w",
		"height_var":   "object_h",
		"valid_var":    "range_valid",
	})
	ifValid := add("flow.if", "收到有效测距帧？", 560, 120, map[string]string{"condition": "range_valid"})
	setCm := add("flow.set", "距离厘米 = 距离×100 / 100", 800, 120, map[string]string{
		"variable": "dist_cm", "value": "dist_x100 / 100",
	})
	showMode := add("tjc.text", "TJC 模式文本 t2 = Square", 800, 190, map[string]string{
		"instance": "USART2", "object": "t2", "text": "Square", "args": "",
	})
	showDistance := add("tjc.num", "TJC 虚拟浮点距离 x0.val = 距离×100", 800, 260, map[string]string{
		"instance": "USART2", "object": "x0", "value": "dist_x100",
	})
	showNum := add("tjc.num", "TJC 数字控件 n0.val = 距离 cm", 800, 330, map[string]string{
		"instance": "USART2", "object": "n0", "value": "dist_cm",
	})
	if loop != nil && parse != nil {
		link(loop.ID, "body", parse.ID, "in")
	}
	if parse != nil && ifValid != nil {
		link(parse.ID, "out", ifValid.ID, "in")
	}
	link(ifValid.ID, "true", setCm.ID, "in")
	link(setCm.ID, "out", showMode.ID, "in")
	link(showMode.ID, "out", showDistance.ID, "in")
	link(showDistance.ID, "out", showNum.ID, "in")

	// ---------------- 四个独立按键 ----------------
	key0Read := add("key.read", "读按键0 短按事件", 560, 300, map[string]string{
		"index": "0", "metric": "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "variable": "key0_event",
	})
	ifKey0 := add("flow.if", "按键0 短按？", 560, 370, map[string]string{"condition": "key0_event == 3"})
	ledOn := add("gpio.write", "开灯 PC13 高电平", 800, 370, map[string]string{"pin": "PC13", "level": "高电平"})

	key1Read := add("key.read", "读按键1 短按事件", 560, 450, map[string]string{
		"index": "1", "metric": "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "variable": "key1_event",
	})
	ifKey1 := add("flow.if", "按键1 短按？", 560, 520, map[string]string{"condition": "key1_event == 3"})
	ledOff := add("gpio.write", "关灯 PC13 低电平", 800, 520, map[string]string{"pin": "PC13", "level": "低电平"})

	key2Read := add("key.read", "读按键2 短按事件", 560, 600, map[string]string{
		"index": "2", "metric": "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "variable": "key2_event",
	})
	ifKey2 := add("flow.if", "按键2 短按？", 560, 670, map[string]string{"condition": "key2_event == 3"})
	pic0 := add("tjc.pic", "TJC 图片控件 p0.pic = 0", 800, 670, map[string]string{
		"instance": "USART2", "object": "p0", "pic": "0",
	})
	key2Num := add("tjc.num", "TJC 数字控件 n0.val = 距离 cm", 800, 740, map[string]string{
		"instance": "USART2", "object": "n0", "value": "dist_cm",
	})

	key3Read := add("key.read", "读按键3 短按事件", 560, 750, map[string]string{
		"index": "3", "metric": "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "variable": "key3_event",
	})
	ifKey3 := add("flow.if", "按键3 短按？", 560, 820, map[string]string{"condition": "key3_event == 3"})
	pic1 := add("tjc.pic", "TJC 图片控件 p0.pic = 1", 800, 820, map[string]string{
		"instance": "USART2", "object": "p0", "pic": "1",
	})

	delay := add("flow.delay", "20ms 轮询周期", 560, 900, map[string]string{"ms": "20"})

	link(ifValid.ID, "next", key0Read.ID, "in")
	link(key0Read.ID, "out", ifKey0.ID, "in")
	link(ifKey0.ID, "true", ledOn.ID, "in")
	link(ifKey0.ID, "next", key1Read.ID, "in")
	link(key1Read.ID, "out", ifKey1.ID, "in")
	link(ifKey1.ID, "true", ledOff.ID, "in")
	link(ifKey1.ID, "next", key2Read.ID, "in")
	link(key2Read.ID, "out", ifKey2.ID, "in")
	link(ifKey2.ID, "true", pic0.ID, "in")
	link(pic0.ID, "out", key2Num.ID, "in")
	link(ifKey2.ID, "next", key3Read.ID, "in")
	link(key3Read.ID, "out", ifKey3.ID, "in")
	link(ifKey3.ID, "true", pic1.ID, "in")
	link(ifKey3.ID, "next", delay.ID, "in")

	// Pre-created variables so users can inspect or bind them from any block.
	p.AddVariable("dist_x100", "int", "0", "MaixCam 测距值 ×100（2125 = 21.25 cm）")
	p.AddVariable("object_w", "int", "0", "视觉识别目标像素宽度")
	p.AddVariable("object_h", "int", "0", "视觉识别目标像素高度")
	p.AddVariable("range_valid", "int", "0", "本次测距帧有效标志（1=收到有效帧）")
	p.AddVariable("dist_cm", "int", "0", "换算后的厘米距离（dist_x100 / 100）")
	p.AddVariable("key0_event", "int", "0", "PB4 按键事件（3=短按，开灯）")
	p.AddVariable("key1_event", "int", "0", "PB5 按键事件（3=短按，关灯）")
	p.AddVariable("key2_event", "int", "0", "PB8 按键事件（3=短按，p0.pic=0 并刷新 n0）")
	p.AddVariable("key3_event", "int", "0", "PB9 按键事件（3=短按，p0.pic=1）")
	p.NormalizeVariables()
	return p
}
