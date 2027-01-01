//go:build !js

package main

import "strconv"

// buildChemicalLabMQBoxTemplate creates a chemical-laboratory storage/transport
// box gas monitor using STM32F103C8T6 and only native TileMCU blocks.
//
// Nine common MQ gas modules occupy all safe ADC inputs; OLED uses I2C1 and a
// buzzer uses PA6. The 128x64 OLED rotates three pages every 2 seconds because
// 16x16 font fits four lines (one title + three sensor readings) per page.
//
//	MQ-2   烟雾/可燃气体    PA0 (ADC1_IN0)
//	MQ-3   酒精/乙醇        PA1 (ADC1_IN1)
//	MQ-4   甲烷/天然气      PA2 (ADC1_IN2)
//	MQ-5   LPG/液化气       PA3 (ADC1_IN3)
//	MQ-6   丁烷/液化石油气  PA4 (ADC1_IN4)
//	MQ-7   一氧化碳 CO      PA5 (ADC1_IN5)
//	MQ-8   氢气 H2          PA7 (ADC1_IN7)
//	MQ-9   可燃气体/CO      PB0 (ADC1_IN8)
//	MQ-135 空气质量/异味    PB1 (ADC1_IN9)
//	有源蜂鸣器              PA6
//	SSD1306 OLED 128x64     I2C1 SCL PB6 / SDA PB7 (0x3C)
func buildChemicalLabMQBoxTemplate() *Project {
	p := NewProject("chemical-lab-mq-box", "STM32F103C8T6")
	p.Description = "化学实验贮运箱：9 路 MQ 气体传感器（MQ-2/3/4/5/6/7/8/9/135）实时采集，覆盖烟雾、酒精、甲烷、液化气、丁烷、CO、氢气、可燃气体、空气质量；SSD1306 OLED（I2C1 PB6/PB7）以 16x16 字体分 3 页每 2 秒轮播全部读数；任一气体超过阈值时 PA6 有源蜂鸣器报警。"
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

	type mqSensor struct {
		name, model, pin, varName, desc string
	}
	sensors := []mqSensor{
		{"mq2", "MQ-2", "PA0", "mq2_ppm", "烟雾/可燃气体"},
		{"mq3", "MQ-3", "PA1", "mq3_ppm", "酒精/乙醇"},
		{"mq4", "MQ-4", "PA2", "mq4_ppm", "甲烷/天然气"},
		{"mq5", "MQ-5", "PA3", "mq5_ppm", "LPG/液化气"},
		{"mq6", "MQ-6", "PA4", "mq6_ppm", "丁烷/液化石油气"},
		{"mq7", "MQ-7", "PA5", "mq7_ppm", "一氧化碳 CO"},
		{"mq8", "MQ-8", "PA7", "mq8_ppm", "氢气 H2"},
		{"mq9", "MQ-9", "PB0", "mq9_ppm", "可燃气体/CO"},
		{"mq135", "MQ-135", "PB1", "mq135_ppm", "空气质量/异味"},
	}

	// ---------------- 初始化链：9 路 MQ + 蜂鸣器 + OLED ----------------
	var inits []*Block
	for i, s := range sensors {
		inits = append(inits, add("component.init", fmtMQLabel(s.model, s.desc, s.pin), 40, float32(40+i*80), map[string]string{
			"component": "mq_gas", "instance": s.name, "model": s.model, "pin": s.pin, "bus": "ADC1", "address": "-",
		}))
	}
	inits = append(inits,
		add("component.init", "有源蜂鸣器报警 (PA6)", 40, 40+float32(len(sensors))*80, map[string]string{
			"component": "buzzer", "instance": "buzzer1", "model": "有源蜂鸣器", "pin": "PA6", "bus": "GPIO", "address": "-",
		}),
		add("oled.init", "SSD1306 OLED 128x64 (I2C1 PB6/PB7)", 40, 40+float32(len(sensors)+1)*80, map[string]string{
			"instance": "oled1", "interface": "I2C", "bus": "I2C1", "address": "0x3C",
			"driver": "SSD1306", "width": "128", "height": "64",
			"scl": "PB6", "sda": "PB7", "sck": "", "mosi": "", "miso": "", "cs": "",
		}),
	)
	for i := 0; i+1 < len(inits); i++ {
		if inits[i] != nil && inits[i+1] != nil {
			link(inits[i].ID, "out", inits[i+1].ID, "in")
		}
	}

	loop := add("flow.loop", "主循环：采集 / 报警 / OLED 翻页", 360, 40, map[string]string{"condition": "1"})
	if inits[len(inits)-1] != nil && loop != nil {
		link(inits[len(inits)-1].ID, "out", loop.ID, "in")
	}

	// ---------------- 9 路 MQ 实时采集 ----------------
	var reads []*Block
	for i, s := range sensors {
		reads = append(reads, add("component.read", "读 "+s.model+" "+s.desc, 560, float32(40+i*70), map[string]string{
			"component": "mq_gas", "instance": s.name, "model": s.model, "channel": "ppm", "variable": s.varName,
		}))
	}
	if loop != nil && len(reads) > 0 {
		link(loop.ID, "body", reads[0].ID, "in")
	}
	for i := 0; i+1 < len(reads); i++ {
		if reads[i] != nil && reads[i+1] != nil {
			link(reads[i].ID, "out", reads[i+1].ID, "in")
		}
	}

	// ---------------- 超限报警判断 + 蜂鸣器 ----------------
	alarmCond := "(mq2_ppm > 1000 || mq3_ppm > 1000 || mq4_ppm > 1000 || mq5_ppm > 1000 || mq6_ppm > 1000 || mq7_ppm > 500 || mq8_ppm > 1000 || mq9_ppm > 1000 || mq135_ppm > 1000)"
	setAlarm := add("flow.set", "计算报警标志", 800, 40, map[string]string{
		"variable": "alarm_flag", "value": alarmCond + " ? 1 : 0",
	})
	ifAlarm := add("flow.if", "任一气体超限？", 1020, 40, map[string]string{"condition": "alarm_flag != 0"})
	buzzerOn := add("component.write", "蜂鸣器报警开", 1240, 20, map[string]string{
		"component": "buzzer", "instance": "buzzer1", "model": "有源蜂鸣器", "channel": "on_off", "value": "1",
	})
	buzzerOff := add("component.write", "蜂鸣器关闭", 1240, 100, map[string]string{
		"component": "buzzer", "instance": "buzzer1", "model": "有源蜂鸣器", "channel": "on_off", "value": "0",
	})
	if len(reads) > 0 && reads[len(reads)-1] != nil && setAlarm != nil {
		link(reads[len(reads)-1].ID, "out", setAlarm.ID, "in")
	}
	link(setAlarm.ID, "out", ifAlarm.ID, "in")
	link(ifAlarm.ID, "true", buzzerOn.ID, "in")
	link(ifAlarm.ID, "false", buzzerOff.ID, "in")

	// ---------------- OLED 三页轮播（每页 1 行标题 + 3 路气体） ----------------
	pageSwitch := add("flow.switch", "OLED 页选择 (1/2/3)", 1460, 40, map[string]string{
		"expression": "page", "case1": "1", "case2": "2",
	})
	link(ifAlarm.ID, "next", pageSwitch.ID, "in")

	// 每页：清屏 + 4 行 16x16 文本 + break，防止 switch 串联进入下一页。
	pageBlocks := make([][]*Block, 3)
	pageDefs := []struct {
		title  string
		lines  [3]string
		vars   [3]string
		labels [3]string
		baseY  float32
	}{
		{"实验贮运箱 1/3", [3]string{"MQ2:%d", "MQ3:%d", "MQ4:%d"}, [3]string{"mq2_ppm", "mq3_ppm", "mq4_ppm"}, [3]string{"MQ-2 烟雾", "MQ-3 酒精", "MQ-4 甲烷"}, 120},
		{"实验贮运箱 2/3", [3]string{"MQ5:%d", "MQ6:%d", "MQ7:%d"}, [3]string{"mq5_ppm", "mq6_ppm", "mq7_ppm"}, [3]string{"MQ-5 液化气", "MQ-6 丁烷", "MQ-7 CO"}, 420},
		{"实验贮运箱 3/3", [3]string{"MQ8:%d", "MQ9:%d", "MQ135:%d"}, [3]string{"mq8_ppm", "mq9_ppm", "mq135_ppm"}, [3]string{"MQ-8 氢气", "MQ-9 可燃气体", "MQ-135 空气质量"}, 720},
	}
	for pi, pd := range pageDefs {
		x := float32(1680 + pi*340)
		clear := add("oled.clear", "OLED 清屏 第"+fmtInt(pi+1)+"页", x, pd.baseY, map[string]string{"instance": "oled1"})
		title := add("oled.show", "页标题 "+pd.title, x, pd.baseY+75, map[string]string{
			"instance": "oled1", "layout": "单行", "font": "16x16", "line": "1", "col": "0", "align": "左对齐",
			"mode": "文本", "text": pd.title,
		})
		pageBlocks[pi] = []*Block{clear, title}
		for li := 0; li < 3; li++ {
			show := add("oled.show", pd.labels[li]+" 显示", x, pd.baseY+150+float32(li)*75, map[string]string{
				"instance": "oled1", "layout": "单行", "font": "16x16", "line": fmtInt(li + 2), "col": "0", "align": "左对齐",
				"mode": "文本", "text": pd.lines[li], "args": pd.vars[li],
			})
			pageBlocks[pi] = append(pageBlocks[pi], show)
		}
		brk := add("flow.break", "结束第"+fmtInt(pi+1)+"页", x, pd.baseY+375, nil)
		pageBlocks[pi] = append(pageBlocks[pi], brk)
		for i := 0; i+1 < len(pageBlocks[pi]); i++ {
			link(pageBlocks[pi][i].ID, "out", pageBlocks[pi][i+1].ID, "in")
		}
	}
	// flow.switch: case1=1, case2=2, default=0 → pages 1/2/3。
	link(pageSwitch.ID, "case1", pageBlocks[0][0].ID, "in")
	link(pageSwitch.ID, "case2", pageBlocks[1][0].ID, "in")
	link(pageSwitch.ID, "default", pageBlocks[2][0].ID, "in")

	nextPage := add("flow.set", "页码循环 1→2→3→1", 2800, 40, map[string]string{
		"variable": "page", "value": "(page + 1) % 3",
	})
	delay := add("flow.delay", "2000ms 翻页间隔", 3000, 40, map[string]string{"ms": "2000"})
	link(pageSwitch.ID, "next", nextPage.ID, "in")
	link(nextPage.ID, "out", delay.ID, "in")

	// 预建变量，方便在 OLED/报警/F9 数据排查中直接复用。
	for _, s := range sensors {
		p.AddVariable(s.varName, "int", "0", s.model+" "+s.desc+" 浓度估算值 ppm")
	}
	p.AddVariable("alarm_flag", "int", "0", "任一 MQ 气体超限标志：1=报警")
	p.AddVariable("page", "int", "1", "OLED 当前页：1/2/3 自动循环")
	p.NormalizeVariables()
	return p
}

func fmtMQLabel(model, desc, pin string) string {
	return model + " " + desc + " (" + pin + ")"
}

func fmtInt(v int) string {
	return strconv.Itoa(v)
}
