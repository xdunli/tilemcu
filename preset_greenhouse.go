//go:build !js

package main

// buildGreenhouseControlTemplate creates a full STM32F103C8T6 greenhouse
// controller preset using the exact pin map requested by the user:
//
//   DHT11 温湿        PA11
//   CO2 / JW01 UART   USART3: TX PB10, RX PB11
//   BH1750 光照       I2C1: SCL PB6, SDA PB7, addr 0x23
//   风扇              PA6 (TIM3_CH1 PWM)
//   遮光帘            PA8 / PA1 / PA2 (正转 / 反转 / 使能)
//   加热模块          PA5 / PA7 (加热1 / 加热2 两档)
//   无线模块          USART1: TX PA9, RX PA10
//   土壤传感器        PA0 (ADC1_CH0)
//   水位传感器        PB0 (ADC1_CH8)  ← 用户未给出 PA 号，暂用空闲 ADC 引脚
//   雾化加湿器        PA4
//   水泵              PB8              ← 用户未给出 PA 号，暂用空闲 GPIO/PWM 引脚
//   空气质量传感器    PA3 (ADC1_CH3)
func buildGreenhouseControlTemplate() *Project {
	p := NewProject("greenhouse-control", "STM32F103C8T6")
	p.Description = "智能温室/大棚环境控制：温湿度、CO2、光照、土壤、水位、空气质量采集，模糊/阈值控制风扇、加热、加湿、水泵、遮光帘与无线告警。引脚按用户给定接线：DHT11 PA11、CO2 PB10/PB11(USART3)、BH1750 PB6/PB7(I2C1)、风扇 PA6、遮光帘 PA8/PA1/PA2、加热 PA5/PA7、无线 PA9/PA10(USART1)、土壤 PA0、水位 PB0、加湿 PA4、水泵 PB8、空气质量 PA3。"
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

	// Initialization chain
	seq := []*Block{
		add("component.init", "温湿度 DHT11 (PA11)", 40, 40, map[string]string{
			"component": "dht", "instance": "dht1", "model": "DHT11", "pin": "PA11", "bus": "GPIO", "address": "-",
		}),
		add("component.init", "CO2 传感器 (USART3 PB10/PB11)", 40, 120, map[string]string{
			"component": "co2_uart", "instance": "co2_1", "model": "JW01", "pin": "-", "tx": "PB10", "rx": "PB11", "bus": "USART3", "address": "-",
		}),
		add("component.init", "光照 BH1750 (I2C1 PB6/PB7)", 40, 200, map[string]string{
			"component": "light_i2c", "instance": "light1", "model": "BH1750FVI", "pin": "-", "scl": "PB6", "sda": "PB7", "bus": "I2C1", "address": "0x23",
		}),
		add("component.init", "风扇 (PA6 PWM)", 40, 280, map[string]string{
			"component": "fan", "instance": "fan1", "model": "风扇", "pin": "PA6", "bus": "TIM3", "address": "-",
		}),
		add("component.init", "遮光帘 (PA8/PA1/PA2)", 40, 360, map[string]string{
			"component": "curtain", "instance": "curtain1", "model": "遮光帘", "pin": "PA8", "pin2": "PA1", "pin3": "PA2", "bus": "GPIO", "address": "-",
		}),
		add("component.init", "加热模块 (PA5/PA7)", 40, 440, map[string]string{
			"component": "heater", "instance": "heater1", "model": "加热模块", "pin": "PA5", "pin2": "PA7", "bus": "GPIO", "address": "-",
		}),
		add("component.init", "无线模块 (USART1 PA9/PA10)", 40, 520, map[string]string{
			"component": "wireless_uart", "instance": "wireless1", "model": "无线模块", "pin": "-", "tx": "PA9", "rx": "PA10", "bus": "USART1", "address": "-",
		}),
		add("component.init", "土壤传感器 (PA0 ADC)", 40, 600, map[string]string{
			"component": "soil", "instance": "soil1", "model": "电容式土壤湿度传感器", "pin": "PA0", "bus": "ADC1", "address": "-",
		}),
		add("component.init", "水位传感器 (PB0 ADC)", 40, 680, map[string]string{
			"component": "liquid_level", "instance": "water1", "model": "水位传感器", "pin": "PB0", "bus": "ADC1", "address": "-",
		}),
		add("component.init", "雾化加湿器 (PA4)", 40, 760, map[string]string{
			"component": "humidifier", "instance": "humid1", "model": "雾化加湿器", "pin": "PA4", "bus": "GPIO", "address": "-",
		}),
		add("component.init", "水泵 (PB8)", 40, 840, map[string]string{
			"component": "pump", "instance": "pump1", "model": "水泵", "pin": "PB8", "bus": "GPIO", "address": "-",
		}),
		add("component.init", "空气质量传感器 (PA3 ADC)", 40, 920, map[string]string{
			"component": "air_quality", "instance": "air1", "model": "空气质量传感器", "pin": "PA3", "bus": "ADC1", "address": "-",
		}),
	}
	for i := 0; i+1 < len(seq); i++ {
		if seq[i] != nil && seq[i+1] != nil {
			link(seq[i].ID, "out", seq[i+1].ID, "in")
		}
	}
	first := seq[0]
	lastInit := seq[len(seq)-1]

	loop := add("flow.loop", "主循环", 360, 40, map[string]string{"condition": "1"})
	if first != nil && loop != nil {
		link(lastInit.ID, "out", loop.ID, "in")
	}

	reads := []*Block{
		add("component.read", "读温度 x10", 560, 60, map[string]string{"component": "dht", "instance": "dht1", "model": "DHT11", "channel": "temperature_x10", "variable": "temp_x10"}),
		add("component.read", "读湿度", 560, 130, map[string]string{"component": "dht", "instance": "dht1", "model": "DHT11", "channel": "humidity", "variable": "humi"}),
		add("component.read", "读 CO2", 560, 200, map[string]string{"component": "co2_uart", "instance": "co2_1", "model": "JW01", "channel": "co2", "variable": "co2_ppm"}),
		add("component.read", "读光照", 560, 270, map[string]string{"component": "light_i2c", "instance": "light1", "model": "BH1750FVI", "channel": "lux", "variable": "lux"}),
		add("component.read", "读土壤湿度", 560, 340, map[string]string{"component": "soil", "instance": "soil1", "model": "电容式土壤湿度传感器", "channel": "moisture", "variable": "soil_pct"}),
		add("component.read", "读水位", 560, 410, map[string]string{"component": "liquid_level", "instance": "water1", "model": "水位传感器", "channel": "percent", "variable": "water_pct"}),
		add("component.read", "读空气质量", 560, 480, map[string]string{"component": "air_quality", "instance": "air1", "model": "空气质量传感器", "channel": "ppm", "variable": "air_ppm"}),
	}
	if loop != nil && len(reads) > 0 && reads[0] != nil {
		link(loop.ID, "body", reads[0].ID, "in")
	}
	for i := 0; i+1 < len(reads); i++ {
		if reads[i] != nil && reads[i+1] != nil {
			link(reads[i].ID, "out", reads[i+1].ID, "in")
		}
	}

	// 1) 高温开风扇，低温关风扇 + 低温开加热
	ifT := add("flow.if", "温度 > 28℃ ?", 820, 60, map[string]string{"condition": "temp_x10 > 280"})
	fanOn := add("component.write", "风扇 70%", 1080, 20, map[string]string{"component": "fan", "instance": "fan1", "model": "风扇", "channel": "speed", "value": "70"})
	fanOff := add("component.write", "风扇停止", 1080, 90, map[string]string{"component": "fan", "instance": "fan1", "model": "风扇", "channel": "speed", "value": "0"})

	ifHeat := add("flow.if", "温度 < 18℃ ?", 820, 180, map[string]string{"condition": "temp_x10 < 180"})
	heatOn := add("component.write", "加热两档", 1080, 160, map[string]string{"component": "heater", "instance": "heater1", "model": "加热模块", "channel": "high", "value": "1"})
	heatOff := add("component.write", "加热关闭", 1080, 230, map[string]string{"component": "heater", "instance": "heater1", "model": "加热模块", "channel": "off", "value": "0"})

	ifH := add("flow.if", "湿度 < 45% ?", 820, 320, map[string]string{"condition": "humi < 45"})
	humOn := add("component.write", "加湿器开", 1080, 300, map[string]string{"component": "humidifier", "instance": "humid1", "model": "雾化加湿器", "channel": "speed", "value": "100"})
	humOff := add("component.write", "加湿器关", 1080, 370, map[string]string{"component": "humidifier", "instance": "humid1", "model": "雾化加湿器", "channel": "speed", "value": "0"})

	ifSoil := add("flow.if", "土壤干且水位正常 ?", 820, 460, map[string]string{"condition": "soil_pct < 35 && water_pct > 20"})
	pumpOn := add("component.write", "水泵浇水", 1080, 440, map[string]string{"component": "pump", "instance": "pump1", "model": "水泵", "channel": "speed", "value": "80"})
	pumpOff := add("component.write", "水泵停止", 1080, 510, map[string]string{"component": "pump", "instance": "pump1", "model": "水泵", "channel": "speed", "value": "0"})

	ifLight := add("flow.if", "光照 > 45000 lx ?", 820, 600, map[string]string{"condition": "lux > 45000"})
	curClose := add("component.write", "遮光帘关闭", 1080, 580, map[string]string{"component": "curtain", "instance": "curtain1", "model": "遮光帘", "channel": "action", "value": "close"})
	curOpen := add("component.write", "遮光帘打开", 1080, 650, map[string]string{"component": "curtain", "instance": "curtain1", "model": "遮光帘", "channel": "action", "value": "open"})

	ifAir := add("flow.if", "CO2/空气超标 ?", 820, 740, map[string]string{"condition": "co2_ppm > 1200 || air_ppm > 1000"})
	alert := add("component.write", "无线模块发送告警", 1080, 720, map[string]string{"component": "wireless_uart", "instance": "wireless1", "model": "无线模块", "channel": "send", "value": "ALERT_AIR_CO2"})
	noAlert := add("flow.delay", "10ms", 1080, 790, map[string]string{"ms": "10"})
	delay := add("flow.delay", "1000ms 采样周期", 820, 860, map[string]string{"ms": "1000"})

	if len(reads) > 0 && reads[len(reads)-1] != nil && ifT != nil {
		link(reads[len(reads)-1].ID, "out", ifT.ID, "in")
	}
	// 温度分支
	if ifT != nil && fanOn != nil && fanOff != nil && ifHeat != nil {
		link(ifT.ID, "true", fanOn.ID, "in")
		link(ifT.ID, "false", fanOff.ID, "in")
		link(ifT.ID, "next", ifHeat.ID, "in")
	}
	if ifHeat != nil && heatOn != nil && heatOff != nil && ifH != nil {
		link(ifHeat.ID, "true", heatOn.ID, "in")
		link(ifHeat.ID, "false", heatOff.ID, "in")
		link(ifHeat.ID, "next", ifH.ID, "in")
	}
	if ifH != nil && humOn != nil && humOff != nil && ifSoil != nil {
		link(ifH.ID, "true", humOn.ID, "in")
		link(ifH.ID, "false", humOff.ID, "in")
		link(ifH.ID, "next", ifSoil.ID, "in")
	}
	if ifSoil != nil && pumpOn != nil && pumpOff != nil && ifLight != nil {
		link(ifSoil.ID, "true", pumpOn.ID, "in")
		link(ifSoil.ID, "false", pumpOff.ID, "in")
		link(ifSoil.ID, "next", ifLight.ID, "in")
	}
	if ifLight != nil && curClose != nil && curOpen != nil && ifAir != nil {
		link(ifLight.ID, "true", curClose.ID, "in")
		link(ifLight.ID, "false", curOpen.ID, "in")
		link(ifLight.ID, "next", ifAir.ID, "in")
	}
	if ifAir != nil && alert != nil && noAlert != nil && delay != nil {
		link(ifAir.ID, "true", alert.ID, "in")
		link(ifAir.ID, "false", noAlert.ID, "in")
		link(ifAir.ID, "next", delay.ID, "in")
	}

	// Pre-created variables so users can select them directly or create more.
	p.AddVariable("temp_x10", "int", "0", "DHT11 温度 ×10（250 = 25.0℃）")
	p.AddVariable("humi", "int", "0", "DHT11 湿度 %RH")
	p.AddVariable("co2_ppm", "int", "0", "JW01 二氧化碳浓度 ppm")
	p.AddVariable("lux", "int", "0", "BH1750 光照强度 lx")
	p.AddVariable("soil_pct", "int", "0", "土壤湿度 0~100%")
	p.AddVariable("water_pct", "int", "0", "水位百分比 0~100%")
	p.AddVariable("air_ppm", "int", "0", "空气质量传感器估算 ppm")
	p.NormalizeVariables()
	return p
}