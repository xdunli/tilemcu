//go:build !js

package main

// buildEdibleFungiControlTemplate creates a complete STM32F103C8T6 edible-fungi
// growth environment controller using only native TileMCU blocks.
//
// Pin map from the requested design:
//
//	DHT11 温湿度        PA11
//	JW01 CO2            USART3 TX PB10 / RX PB11
//	BH1750FVI 光照      I2C1 SCL PB6 / SDA PB7 (0x23)
//	电化学氧气 KE-25    PB1 (ADC1_IN9, 原描述未给引脚，使用空闲 ADC 通道)
//	电容式土壤湿度      PA0 (ADC1_IN0)
//	水位传感器          PB0 (ADC1_IN8, 原描述未给独立引脚，沿用温室模板预留)
//	MQ-135 空气质量     PA3 (ADC1_IN3)
//	散热风扇            PA6 (TIM3_CH1 PWM)
//	遮光帘              PA8 / PA1 / PA2 (正转 / 反转 / 使能)
//	加热模块            PA5 / PA7 (两档加热)
//	雾化加湿器          PA4
//	水泵                PB8 (原描述未给独立引脚，沿用温室模板预留)
//	无线/上位机串口     USART1 TX PA9 / RX PA10 (115200)
func buildEdibleFungiControlTemplate() *Project {
	p := NewProject("edible-fungi-control", "STM32F103C8T6")
	p.Description = "食用菌生长环境智能控制系统：DHT11 温湿度(PA11)、JW01 CO2(USART3 PB10/PB11)、BH1750FVI 光照(I2C1 PB6/PB7)、电化学氧气 KE-25(PB1)、电容式土壤湿度(PA0)、水位(PB0)、MQ-135 空气质量(PA3)实时采集；5 路模糊 PID 调速散热风扇(PA6)、两档加热(PA5/PA7)、雾化加湿器(PA4)、遮光帘(PA8/PA1/PA2)、水泵(PB8，带水位互锁)；USART1(PA9/PA10)输出 $F 遥测帧与 $A 告警帧给上位机/无线模块。"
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

	// ---------------- 初始化链 ----------------
	inits := []*Block{
		add("component.init", "DHT11 温湿度 (PA11)", 40, 40, map[string]string{
			"component": "dht", "instance": "dht1", "model": "DHT11", "pin": "PA11", "bus": "GPIO", "address": "-",
		}),
		add("component.init", "JW01 CO2 (USART3 PB10/PB11)", 40, 120, map[string]string{
			"component": "co2_uart", "instance": "co2_1", "model": "JW01", "pin": "-", "tx": "PB10", "rx": "PB11", "bus": "USART3", "address": "-",
		}),
		add("component.init", "BH1750FVI 光照 (I2C1 PB6/PB7)", 40, 200, map[string]string{
			"component": "light_i2c", "instance": "light1", "model": "BH1750FVI", "pin": "-", "scl": "PB6", "sda": "PB7", "bus": "I2C1", "address": "0x23",
		}),
		add("component.init", "电化学氧气 KE-25 (PB1 ADC1)", 40, 280, map[string]string{
			"component": "gas_electrochem", "instance": "o2_1", "model": "KE-25", "pin": "PB1", "bus": "ADC1", "address": "-",
		}),
		add("component.init", "电容式土壤湿度 (PA0 ADC1)", 40, 360, map[string]string{
			"component": "soil", "instance": "soil1", "model": "电容式土壤湿度传感器", "pin": "PA0", "bus": "ADC1", "address": "-",
		}),
		add("component.init", "水位传感器 (PB0 ADC1)", 40, 440, map[string]string{
			"component": "liquid_level", "instance": "water1", "model": "水位传感器", "pin": "PB0", "bus": "ADC1", "address": "-",
		}),
		add("component.init", "MQ-135 空气质量 (PA3 ADC1)", 40, 520, map[string]string{
			"component": "mq_gas", "instance": "air1", "model": "MQ-135", "pin": "PA3", "bus": "ADC1", "address": "-",
		}),
		add("component.init", "散热风扇 (PA6 TIM3_CH1 PWM)", 40, 600, map[string]string{
			"component": "fan", "instance": "fan1", "model": "风扇", "pin": "PA6", "bus": "TIM3", "address": "-",
		}),
		add("component.init", "遮光帘 (PA8/PA1/PA2)", 40, 680, map[string]string{
			"component": "curtain", "instance": "curtain1", "model": "遮光帘", "pin": "PA8", "pin2": "PA1", "pin3": "PA2", "bus": "GPIO", "address": "-",
		}),
		add("component.init", "加热模块两档 (PA5/PA7)", 40, 760, map[string]string{
			"component": "heater", "instance": "heater1", "model": "加热模块", "pin": "PA5", "pin2": "PA7", "bus": "GPIO", "address": "-",
		}),
		add("component.init", "雾化加湿器 (PA4)", 40, 840, map[string]string{
			"component": "humidifier", "instance": "humid1", "model": "雾化加湿器", "pin": "PA4", "bus": "GPIO", "address": "-",
		}),
		add("component.init", "水泵 (PB8)", 40, 920, map[string]string{
			"component": "pump", "instance": "pump1", "model": "水泵", "pin": "PB8", "bus": "GPIO", "address": "-",
		}),
		add("component.init", "无线/上位机串口 (USART1 PA9/PA10)", 40, 1000, map[string]string{
			"component": "wireless_uart", "instance": "wireless1", "model": "无线模块", "pin": "-", "tx": "PA9", "rx": "PA10", "bus": "USART1", "address": "-",
		}),
	}
	for i := 0; i+1 < len(inits); i++ {
		if inits[i] != nil && inits[i+1] != nil {
			link(inits[i].ID, "out", inits[i+1].ID, "in")
		}
	}

	loop := add("flow.loop", "主循环（1 秒采集与控制）", 360, 40, map[string]string{"condition": "1"})
	if inits[len(inits)-1] != nil && loop != nil {
		link(inits[len(inits)-1].ID, "out", loop.ID, "in")
	}

	// ---------------- 多参数采集 ----------------
	reads := []*Block{
		add("component.read", "读温度 ×10", 560, 40, map[string]string{
			"component": "dht", "instance": "dht1", "model": "DHT11", "channel": "temperature_x10", "variable": "temp_x10",
		}),
		add("component.read", "读湿度 %RH", 560, 110, map[string]string{
			"component": "dht", "instance": "dht1", "model": "DHT11", "channel": "humidity", "variable": "humi",
		}),
		add("component.read", "读 CO2 ppm", 560, 180, map[string]string{
			"component": "co2_uart", "instance": "co2_1", "model": "JW01", "channel": "co2", "variable": "co2_ppm",
		}),
		add("component.read", "读光照 lx", 560, 250, map[string]string{
			"component": "light_i2c", "instance": "light1", "model": "BH1750FVI", "channel": "lux", "variable": "lux",
		}),
		add("component.read", "读氧气浓度 ×10", 560, 320, map[string]string{
			"component": "gas_electrochem", "instance": "o2_1", "model": "KE-25", "channel": "o2_x10", "variable": "o2_x10",
		}),
		add("component.read", "读土壤湿度 %", 560, 390, map[string]string{
			"component": "soil", "instance": "soil1", "model": "电容式土壤湿度传感器", "channel": "moisture", "variable": "soil_pct",
		}),
		add("component.read", "读水位 %", 560, 460, map[string]string{
			"component": "liquid_level", "instance": "water1", "model": "水位传感器", "channel": "percent", "variable": "water_pct",
		}),
		add("component.read", "读 MQ-135 空气质量 ppm", 560, 530, map[string]string{
			"component": "mq_gas", "instance": "air1", "model": "MQ-135", "channel": "ppm", "variable": "air_ppm",
		}),
	}
	if loop != nil && len(reads) > 0 {
		link(loop.ID, "body", reads[0].ID, "in")
	}
	for i := 0; i+1 < len(reads); i++ {
		if reads[i] != nil && reads[i+1] != nil {
			link(reads[i].ID, "out", reads[i+1].ID, "in")
		}
	}

	// ---------------- 5 路模糊 PID 闭环 ----------------
	// DHT11 温度使用 ×10 单位：250 = 25.0℃；e_range=100 对应 ±10℃。
	fpidFan := add("fuzzy_pid.step", "模糊PID 降温风扇（反作用）", 800, 40, map[string]string{
		"output_var": "fan_pid", "setpoint": "250", "feedback": "temp_x10",
		"direction": "反作用（散热/降温：反馈高→输出增大）",
		"kp":        "2.4", "ki": "0.08", "kd": "0.20", "out_min": "0", "out_max": "100", "integral_limit": "100",
		"deadband": "8", "e_range": "100", "ec_range": "50", "fuzzy_pct": "35", "sample_ms": "1000",
	})
	fpidHeat := add("fuzzy_pid.step", "模糊PID 两档加热（正作用）", 800, 150, map[string]string{
		"output_var": "heat_pid", "setpoint": "250", "feedback": "temp_x10",
		"direction": "正作用（加热/加湿/水泵：反馈低→输出增大）",
		"kp":        "2.0", "ki": "0.08", "kd": "0.15", "out_min": "0", "out_max": "100", "integral_limit": "100",
		"deadband": "8", "e_range": "100", "ec_range": "50", "fuzzy_pct": "30", "sample_ms": "1000",
	})
	fpidHumid := add("fuzzy_pid.step", "模糊PID 雾化加湿（正作用）", 800, 260, map[string]string{
		"output_var": "humi_pid", "setpoint": "85", "feedback": "humi",
		"direction": "正作用（加热/加湿/水泵：反馈低→输出增大）",
		"kp":        "3.0", "ki": "0.12", "kd": "0.10", "out_min": "0", "out_max": "100", "integral_limit": "100",
		"deadband": "2", "e_range": "30", "ec_range": "10", "fuzzy_pct": "30", "sample_ms": "1000",
	})
	fpidShade := add("fuzzy_pid.step", "模糊PID 遮光帘（反作用）", 800, 370, map[string]string{
		"output_var": "shade_pid", "setpoint": "5000", "feedback": "lux",
		"direction": "反作用（散热/降温：反馈高→输出增大）",
		"kp":        "0.03", "ki": "0.002", "kd": "0.005", "out_min": "0", "out_max": "100", "integral_limit": "100",
		"deadband": "100", "e_range": "6000", "ec_range": "2000", "fuzzy_pct": "30", "sample_ms": "1000",
	})
	fpidSoil := add("fuzzy_pid.step", "模糊PID 土壤灌溉（正作用）", 800, 480, map[string]string{
		"output_var": "soil_pid", "setpoint": "60", "feedback": "soil_pct",
		"direction": "正作用（加热/加湿/水泵：反馈低→输出增大）",
		"kp":        "3.0", "ki": "0.15", "kd": "0.10", "out_min": "0", "out_max": "100", "integral_limit": "100",
		"deadband": "2", "e_range": "40", "ec_range": "10", "fuzzy_pct": "30", "sample_ms": "1000",
	})
	fpids := []*Block{fpidFan, fpidHeat, fpidHumid, fpidShade, fpidSoil}
	if len(reads) > 0 && reads[len(reads)-1] != nil && fpids[0] != nil {
		link(reads[len(reads)-1].ID, "out", fpids[0].ID, "in")
	}
	for i := 0; i+1 < len(fpids); i++ {
		if fpids[i] != nil && fpids[i+1] != nil {
			link(fpids[i].ID, "out", fpids[i+1].ID, "in")
		}
	}

	// ---------------- 执行机构输出 ----------------
	fanPWM := add("pwm.dynamic", "风扇 PWM：温度 PID + CO2/低氧/异味强制换气", 1080, 30, map[string]string{
		"instance": "TIM3", "channel": "CH1", "pin": "PA6", "frequency": "1000",
		"duty": "(co2_ppm > 1200 || o2_x10 < 195 || air_ppm > 1000) ? 100 : fan_pid",
	})
	heat1 := add("relay.hysteresis", "加热一档 (PA5)：PID 回差", 1080, 110, map[string]string{
		"pin": "PA5", "input": "heat_pid", "on_threshold": "40", "off_threshold": "15",
		"active_high": "高电平有效", "min_interval_ms": "2000",
	})
	heat2 := add("relay.hysteresis", "加热二档 (PA7)：PID 回差", 1080, 190, map[string]string{
		"pin": "PA7", "input": "heat_pid", "on_threshold": "75", "off_threshold": "45",
		"active_high": "高电平有效", "min_interval_ms": "2000",
	})
	humidRelay := add("relay.hysteresis", "雾化加湿器 (PA4)：PID 回差", 1080, 270, map[string]string{
		"pin": "PA4", "input": "humi_pid", "on_threshold": "60", "off_threshold": "25",
		"active_high": "高电平有效", "min_interval_ms": "3000",
	})
	pumpRelay := add("relay.hysteresis", "水泵 (PB8)：土壤 PID + 水位互锁", 1080, 350, map[string]string{
		"pin": "PB8", "input": "(water_pct > 20 ? soil_pid : 0)", "on_threshold": "60", "off_threshold": "25",
		"active_high": "高电平有效", "min_interval_ms": "3000",
	})
	driveChain := []*Block{fanPWM, heat1, heat2, humidRelay, pumpRelay}
	if fpids[len(fpids)-1] != nil && driveChain[0] != nil {
		link(fpids[len(fpids)-1].ID, "out", driveChain[0].ID, "in")
	}
	for i := 0; i+1 < len(driveChain); i++ {
		link(driveChain[i].ID, "out", driveChain[i+1].ID, "in")
	}

	// 遮光帘：shade_pid ≥ 70 关闭；≤ 30 打开；中间区间停止，避免电机堵转。
	ifShadeClose := add("flow.if", "光照 PID ≥ 70：关闭遮光帘", 1080, 430, map[string]string{"condition": "shade_pid >= 70"})
	ifShadeOpen := add("flow.if", "光照 PID ≤ 30：打开遮光帘", 1320, 500, map[string]string{"condition": "shade_pid <= 30"})
	curtainClose := add("component.write", "遮光帘关闭", 1320, 430, map[string]string{
		"component": "curtain", "instance": "curtain1", "model": "遮光帘", "channel": "action", "value": "close",
	})
	curtainOpen := add("component.write", "遮光帘打开", 1560, 500, map[string]string{
		"component": "curtain", "instance": "curtain1", "model": "遮光帘", "channel": "action", "value": "open",
	})
	curtainStop := add("component.write", "遮光帘停止（PID 回差区）", 1560, 570, map[string]string{
		"component": "curtain", "instance": "curtain1", "model": "遮光帘", "channel": "action", "value": "stop",
	})
	if driveChain[len(driveChain)-1] != nil && ifShadeClose != nil {
		link(driveChain[len(driveChain)-1].ID, "out", ifShadeClose.ID, "in")
	}
	link(ifShadeClose.ID, "true", curtainClose.ID, "in")
	link(ifShadeClose.ID, "false", ifShadeOpen.ID, "in")
	link(ifShadeOpen.ID, "true", curtainOpen.ID, "in")
	link(ifShadeOpen.ID, "false", curtainStop.ID, "in")

	// 空气/CO2/氧气告警 + 串口上位机协议。
	ifAlert := add("flow.if", "CO2/低氧/异味告警判断", 1320, 650, map[string]string{
		"condition": "(co2_ppm > 1200 || o2_x10 < 195 || air_ppm > 1000)",
	})
	uartAlert := add("uart.send", "上位机告警帧 $A", 1560, 650, map[string]string{
		"instance": "USART1", "encoding": "GBK（串口助手默认）",
		"data": "$A,co2=%d,o2x10=%d,air=%d\r\n",
		"args": "co2_ppm, o2_x10, air_ppm",
	})
	noAlert := add("flow.delay", "10ms", 1560, 720, map[string]string{"ms": "10"})
	uartTelemetry := add("uart.send", "上位机遥测帧 $F", 1800, 600, map[string]string{
		"instance": "USART1", "encoding": "GBK（串口助手默认）",
		"data": "$F,tx10=%d,rh=%d,co2=%d,lux=%d,o2x10=%d,soil=%d,water=%d,air=%d,fan=%d,heat=%d,hum=%d,shade=%d,pump=%d\r\n",
		"args": "temp_x10, humi, co2_ppm, lux, o2_x10, soil_pct, water_pct, air_ppm, fan_pid, heat_pid, humi_pid, shade_pid, soil_pid",
	})
	delay := add("flow.delay", "1000ms 采样控制周期", 2040, 600, map[string]string{"ms": "1000"})
	if ifShadeClose != nil {
		link(ifShadeClose.ID, "next", ifAlert.ID, "in")
	}
	if ifAlert != nil {
		link(ifAlert.ID, "true", uartAlert.ID, "in")
		link(ifAlert.ID, "false", noAlert.ID, "in")
		link(ifAlert.ID, "next", uartTelemetry.ID, "in")
	}
	link(uartTelemetry.ID, "out", delay.ID, "in")

	// Pre-created variables so users can inspect or bind them from any block.
	p.AddVariable("temp_x10", "int", "0", "DHT11 温度 ×10（250 = 25.0℃）")
	p.AddVariable("humi", "int", "0", "DHT11 相对湿度 %RH")
	p.AddVariable("co2_ppm", "int", "0", "JW01 二氧化碳浓度 ppm")
	p.AddVariable("lux", "int", "0", "BH1750FVI 光照强度 lx")
	p.AddVariable("o2_x10", "int", "0", "电化学氧气浓度 ×10（209 = 20.9%）")
	p.AddVariable("soil_pct", "int", "0", "电容式土壤湿度 0~100%")
	p.AddVariable("water_pct", "int", "0", "水位百分比 0~100%")
	p.AddVariable("air_ppm", "int", "0", "MQ-135 空气质量估算 ppm")
	p.AddVariable("fan_pid", "int", "0", "模糊 PID 散热风扇输出 0~100")
	p.AddVariable("heat_pid", "int", "0", "模糊 PID 加热输出 0~100")
	p.AddVariable("humi_pid", "int", "0", "模糊 PID 加湿输出 0~100")
	p.AddVariable("shade_pid", "int", "0", "模糊 PID 遮光帘输出 0~100")
	p.AddVariable("soil_pid", "int", "0", "模糊 PID 土壤灌溉输出 0~100")
	p.NormalizeVariables()
	return p
}
