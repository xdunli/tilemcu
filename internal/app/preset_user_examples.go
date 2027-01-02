//go:build !js

package app

import (
	"fmt"
	"strings"
)

// User-requested graduation-project style examples. Every project is a native
// TileMCU block graph built from real components, not an imported C dump.

type uxComp struct {
	Key, Label, Component, Instance, Model string
	Bus, Address, Pin, Pin2, Pin3, Pin4    string
	TX, RX, SCL, SDA                       string
}

type uxRead struct {
	Label, Comp, Channel, Var string
}

type uxOut struct {
	Label, Comp, Channel, Value string
}

type uxRule struct {
	Cond string
	Then []uxOut
	Else []uxOut
}

type uxSpec struct {
	ID, Name, Badge, Chip, Desc, Title string
	Comps                              []uxComp
	Reads                              []uxRead
	Rules                              []uxRule
}

func uxDHT(inst, model, pin string) uxComp {
	return uxComp{Key: inst, Label: model + " 温湿度 (" + pin + ")", Component: "dht", Instance: inst, Model: model, Bus: "GPIO", Address: "-", Pin: pin}
}
func uxSHT(inst string) uxComp {
	return uxComp{Key: inst, Label: "SHT30 温湿度 (I2C1 PB6/PB7)", Component: "th_i2c", Instance: inst, Model: "SHT30", Bus: "I2C1", Address: "0x44", Pin: "-", SCL: "PB6", SDA: "PB7"}
}
func uxDS18(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "DS18B20 温度 (" + pin + ")", Component: "ds18b20", Instance: inst, Model: "DS18B20", Bus: "GPIO", Address: "-", Pin: pin}
}
func uxMQ(inst, model, pin string) uxComp {
	return uxComp{Key: inst, Label: model + " 气体传感器 (" + pin + " ADC1)", Component: "mq_gas", Instance: inst, Model: model, Bus: "ADC1", Address: "-", Pin: pin}
}
func uxPIR(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "HC-SR501 人体感应 (" + pin + ")", Component: "pir", Instance: inst, Model: "HC-SR501", Bus: "GPIO", Address: "-", Pin: pin}
}
func uxFlame(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "火焰传感器 (" + pin + " ADC1)", Component: "flame", Instance: inst, Model: "火焰传感器", Bus: "ADC1", Address: "-", Pin: pin}
}
func uxLux(inst string) uxComp {
	return uxComp{Key: inst, Label: "BH1750 光照 (I2C1 PB6/PB7)", Component: "light_i2c", Instance: inst, Model: "BH1750FVI", Bus: "I2C1", Address: "0x23", Pin: "-", SCL: "PB6", SDA: "PB7"}
}
func uxLightADC(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "GL5528 光敏电阻 (" + pin + " ADC1)", Component: "light_adc", Instance: inst, Model: "GL5528", Bus: "ADC1", Address: "-", Pin: pin}
}
func uxSoil(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "FC-28 土壤湿度 (" + pin + " ADC1)", Component: "soil", Instance: inst, Model: "FC-28", Bus: "ADC1", Address: "-", Pin: pin}
}
func uxLevel(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "水位传感器 (" + pin + " ADC1)", Component: "liquid_level", Instance: inst, Model: "水位传感器", Bus: "ADC1", Address: "-", Pin: pin}
}
func uxJW01(inst string) uxComp {
	return uxComp{Key: inst, Label: "JW01 CO2 (USART3 PB10/PB11)", Component: "co2_uart", Instance: inst, Model: "JW01", Bus: "USART3", Address: "-", Pin: "-", TX: "PB10", RX: "PB11"}
}
func uxSCD41(inst string) uxComp {
	return uxComp{Key: inst, Label: "SCD41 CO2/TVOC (I2C1 0x62)", Component: "co2_i2c", Instance: inst, Model: "SCD41", Bus: "I2C1", Address: "0x62", Pin: "-", SCL: "PB6", SDA: "PB7"}
}
func uxBME680(inst string) uxComp {
	return uxComp{Key: inst, Label: "BME680 环境多合一 (I2C1 0x77)", Component: "env_multi", Instance: inst, Model: "BME680", Bus: "I2C1", Address: "0x77", Pin: "-", SCL: "PB6", SDA: "PB7"}
}
func uxSound(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "KY-037 声音传感器 (" + pin + " ADC1)", Component: "sound", Instance: inst, Model: "KY-037", Bus: "ADC1", Address: "-", Pin: pin}
}
func uxRain(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "FC-37 雨滴传感器 (" + pin + " ADC1)", Component: "rain", Instance: inst, Model: "FC-37", Bus: "ADC1", Address: "-", Pin: pin}
}
func uxFlow(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "YF-S201 水流量 (" + pin + ")", Component: "water_flow", Instance: inst, Model: "YF-S201", Bus: "GPIO", Address: "-", Pin: pin}
}
func uxWeight(inst, pin, pin2 string) uxComp {
	return uxComp{Key: inst, Label: "HX711 称重 (" + pin + "/" + pin2 + ")", Component: "weight", Instance: inst, Model: "HX711", Bus: "GPIO", Address: "-", Pin: pin, Pin2: pin2}
}
func uxIMU(inst string) uxComp {
	return uxComp{Key: inst, Label: "MPU6050 姿态 (I2C1 0x68)", Component: "imu", Instance: inst, Model: "MPU6050", Bus: "I2C1", Address: "0x68", Pin: "-", SCL: "PB6", SDA: "PB7"}
}
func uxTOF(inst string) uxComp {
	return uxComp{Key: inst, Label: "VL53L0X 激光测距 (I2C1 0x29)", Component: "tof", Instance: inst, Model: "VL53L0X", Bus: "I2C1", Address: "0x29", Pin: "-", SCL: "PB6", SDA: "PB7"}
}
func uxUltrasonic(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "HC-SR04 超声波 (" + pin + ")", Component: "ultrasonic", Instance: inst, Model: "HC-SR04", Bus: "GPIO", Address: "-", Pin: pin}
}
func uxBiomed(inst string) uxComp {
	return uxComp{Key: inst, Label: "MAX30102 心率血氧 (I2C1 0x57)", Component: "biomed", Instance: inst, Model: "MAX30102", Bus: "I2C1", Address: "0x57", Pin: "-", SCL: "PB6", SDA: "PB7"}
}
func uxINA219(inst string) uxComp {
	return uxComp{Key: inst, Label: "INA219 电压电流功率 (I2C1 0x40)", Component: "power_i2c", Instance: inst, Model: "INA219", Bus: "I2C1", Address: "0x40", Pin: "-", SCL: "PB6", SDA: "PB7"}
}
func uxTurbidity(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "TS-300B 浊度 (" + pin + " ADC1)", Component: "turbidity", Instance: inst, Model: "TS-300B", Bus: "ADC1", Address: "-", Pin: pin}
}
func uxTDS(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "SEN0244 TDS (" + pin + " ADC1)", Component: "tds", Instance: inst, Model: "SEN0244", Bus: "ADC1", Address: "-", Pin: pin}
}
func uxPH(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "PH-4502C pH (" + pin + " ADC1)", Component: "ph", Instance: inst, Model: "PH-4502C", Bus: "ADC1", Address: "-", Pin: pin}
}
func uxNTC(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "NTC 10K 温度 (" + pin + " ADC1)", Component: "ntc", Instance: inst, Model: "NTC 10K", Bus: "ADC1", Address: "-", Pin: pin}
}
func uxRelay(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "继电器 (" + pin + ")", Component: "relay", Instance: inst, Model: "SRD-05VDC-SL-C", Bus: "GPIO", Address: "-", Pin: pin}
}
func uxBuzzer(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "有源蜂鸣器 (" + pin + ")", Component: "buzzer", Instance: inst, Model: "有源蜂鸣器", Bus: "GPIO", Address: "-", Pin: pin}
}
func uxLED(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "指示灯 LED (" + pin + ")", Component: "led", Instance: inst, Model: "LED", Bus: "GPIO", Address: "-", Pin: pin}
}
func uxFan(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "风扇 (" + pin + " PWM)", Component: "fan", Instance: inst, Model: "风扇", Bus: "TIM3", Address: "-", Pin: pin}
}
func uxPump(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "水泵 (" + pin + ")", Component: "pump", Instance: inst, Model: "水泵", Bus: "GPIO", Address: "-", Pin: pin}
}
func uxHumidifier(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "雾化加湿器 (" + pin + ")", Component: "humidifier", Instance: inst, Model: "雾化加湿器", Bus: "GPIO", Address: "-", Pin: pin}
}
func uxHeater(inst, pin, pin2 string) uxComp {
	return uxComp{Key: inst, Label: "加热模块 (" + pin + "/" + pin2 + ")", Component: "heater", Instance: inst, Model: "加热模块", Bus: "GPIO", Address: "-", Pin: pin, Pin2: pin2}
}
func uxCurtain(inst, p1, p2, p3 string) uxComp {
	return uxComp{Key: inst, Label: "遮光帘 (" + p1 + "/" + p2 + "/" + p3 + ")", Component: "curtain", Instance: inst, Model: "遮光帘", Bus: "GPIO", Address: "-", Pin: p1, Pin2: p2, Pin3: p3}
}
func uxPWM(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "PWM 调光 LED (" + pin + " TIM3)", Component: "pwm_led", Instance: inst, Model: "PWM LED", Bus: "TIM3", Address: "-", Pin: pin}
}
func uxServo(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "SG90 舵机 (" + pin + " PWM)", Component: "servo", Instance: inst, Model: "SG90", Bus: "TIM3", Address: "-", Pin: pin}
}
func uxMotor(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "直流电机 L298N (" + pin + " PWM)", Component: "motor", Instance: inst, Model: "L298N", Bus: "TIM3", Address: "-", Pin: pin}
}
func uxStepper(inst string, pins ...string) uxComp {
	if len(pins) == 1 && strings.Contains(pins[0], ",") {
		pins = strings.Split(pins[0], ",")
	}
	for i := range pins {
		pins[i] = strings.TrimSpace(pins[i])
	}
	labelPins := pins
	if len(pins) == 4 {
		labelPins = []string{pins[0], pins[1], pins[2], pins[3]}
	}
	c := uxComp{Key: inst, Label: "28BYJ-48 步进电机 (" + strings.Join(labelPins, "、") + ")", Component: "stepper", Instance: inst, Model: "28BYJ-48", Bus: "GPIO", Address: "-"}
	if len(pins) > 0 {
		c.Pin = pins[0]
	}
	if len(pins) > 1 {
		c.Pin2 = pins[1]
	}
	if len(pins) > 2 {
		c.Pin3 = pins[2]
	}
	if len(pins) > 3 {
		c.Pin4 = pins[3]
	}
	return c
}
func uxTouch(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "TTP223 触摸按键 (" + pin + ")", Component: "touch", Instance: inst, Model: "TTP223", Bus: "GPIO", Address: "-", Pin: pin}
}
func uxFingerprint(inst string) uxComp {
	return uxComp{Key: inst, Label: "AS608 指纹识别 (USART2 PA2/PA3)", Component: "fingerprint", Instance: inst, Model: "AS608", Bus: "USART2", Address: "-", Pin: "-", TX: "PA2", RX: "PA3"}
}
func uxFace(inst string) uxComp {
	return uxComp{Key: inst, Label: "人脸识别模组 (USART2 PA2/PA3)", Component: "camera", Instance: inst, Model: "人脸识别模组", Bus: "USART2", Address: "-", Pin: "-", TX: "PA2", RX: "PA3"}
}
func uxVoice(inst string) uxComp {
	return uxComp{Key: inst, Label: "SU-03T 离线语音模块 (USART2 PA2/PA3)", Component: "wireless_uart", Instance: inst, Model: "无线模块", Bus: "USART2", Address: "-", Pin: "-", TX: "PA2", RX: "PA3"}
}
func uxIRSlot(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "槽型光耦测速 (" + pin + ")", Component: "ir_slot", Instance: inst, Model: "槽型光耦", Bus: "GPIO", Address: "-", Pin: pin}
}
func uxWeightSensor(inst, pin string) uxComp {
	return uxWeight(inst, pin, "PA2")
}

func uxBoard(chip string) (oledBus, scl, sda, uart, tx, rx, ledPin string) {
	if strings.EqualFold(chip, "ESP32") || strings.EqualFold(chip, "ESP32-S3") {
		return "I2C0", "GPIO22", "GPIO21", "UART0", "GPIO1", "GPIO3", "GPIO2"
	}
	return "I2C1", "PB6", "PB7", "USART1", "PA9", "PA10", "PC13"
}

func buildUxProject(s uxSpec) *Project {
	chip := s.Chip
	if chip == "" {
		chip = "STM32F103C8T6"
	}
	p := NewProject(s.ID, chip)
	p.Description = s.Desc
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
		if from != "" && to != "" {
			p.AddEdge(main, from, fromPort, to, toPort)
		}
	}
	chain := func(port string, bs ...*Block) {
		var prev *Block
		prevPort := port
		for _, b := range bs {
			if b == nil {
				continue
			}
			if prev != nil {
				link(prev.ID, prevPort, b.ID, "in")
			}
			prev = b
			prevPort = "out"
		}
	}

	compByKey := map[string]uxComp{}
	y := float32(40)
	var inits []*Block
	for _, c := range s.Comps {
		compByKey[c.Key] = c
		params := map[string]string{
			"component": c.Component, "instance": c.Instance, "model": c.Model,
			"pin": c.Pin, "bus": c.Bus, "address": c.Address,
		}
		label := c.Label
		if strings.EqualFold(chip, "ESP32") && strings.EqualFold(c.Bus, "I2C1") {
			params["bus"] = "I2C0"
			if c.SCL != "" {
				params["scl"] = "GPIO22"
			}
			if c.SDA != "" {
				params["sda"] = "GPIO21"
			}
			label = strings.ReplaceAll(label, "I2C1 PB6/PB7", "I2C0 GPIO22/GPIO21")
			label = strings.ReplaceAll(label, "I2C1 0x", "I2C0 0x")
		}
		if params["pin"] == "" {
			params["pin"] = "-"
		}
		if params["bus"] == "" {
			params["bus"] = "GPIO"
		}
		if params["address"] == "" {
			params["address"] = "-"
		}
		if c.Pin2 != "" {
			params["pin2"] = c.Pin2
		}
		if c.Pin3 != "" {
			params["pin3"] = c.Pin3
		}
		if c.Pin4 != "" {
			params["pin4"] = c.Pin4
		}
		if c.TX != "" {
			params["tx"] = c.TX
		}
		if c.RX != "" {
			params["rx"] = c.RX
		}
		if c.SCL != "" {
			params["scl"] = c.SCL
		}
		if c.SDA != "" {
			params["sda"] = c.SDA
		}
		inits = append(inits, add("component.init", label, 40, y, params))
		y += 78
	}

	oledBus, oledSCL, oledSDA, uartName, uartTX, uartRX, _ := uxBoard(chip)
	oled := add("oled.init", "OLED SSD1306 128x64 ("+oledBus+" "+oledSCL+"/"+oledSDA+")", 40, y, map[string]string{
		"instance": "ssd1306", "interface": "I2C", "bus": oledBus, "address": "0x3C", "driver": "SSD1306",
		"width": "128", "height": "64", "scl": oledSCL, "sda": oledSDA, "sck": "", "mosi": "", "miso": "", "cs": "",
	})
	inits = append(inits, oled)
	y += 78
	uart := add("uart.init", "调试串口 "+uartName+" ("+uartTX+"/"+uartRX+")", 40, y, map[string]string{
		"instance": uartName, "baud": "115200", "tx": uartTX, "rx": uartRX,
	})
	inits = append(inits, uart)
	chain("", inits...)

	loop := add("flow.loop", "主循环", 360, 40, map[string]string{"condition": "1"})
	if len(inits) > 0 {
		link(inits[len(inits)-1].ID, "out", loop.ID, "in")
	}

	var body []*Block
	xRead := float32(560)
	yRead := float32(60)
	var vars []uxRead
	seenVar := map[string]bool{}
	for _, r := range s.Reads {
		c, ok := compByKey[r.Comp]
		if !ok {
			continue
		}
		b := add("component.read", r.Label, xRead, yRead, map[string]string{
			"component": c.Component, "instance": c.Instance, "model": c.Model, "channel": r.Channel, "variable": r.Var,
		})
		if b != nil {
			body = append(body, b)
			if !seenVar[r.Var] {
				seenVar[r.Var] = true
				vars = append(vars, r)
			}
			yRead += 70
		}
	}

	title := s.Title
	if title == "" {
		title = s.Name
	}
	xDisp := float32(820)
	yDisp := float32(60)
	body = append(body, add("oled.show", "OLED 标题", xDisp, yDisp, map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "文本", "text": title, "font": "16x16", "line": "1", "col": "0",
	}))
	yDisp += 70
	for i, r := range vars {
		if i >= 3 {
			break
		}
		body = append(body, add("oled.show", "OLED 显示 "+r.Var, xDisp, yDisp, map[string]string{
			"instance": "ssd1306", "layout": "单行", "mode": "数字", "text": r.Var, "font": "16x16", "line": fmt.Sprintf("%d", i+2), "col": "0",
		}))
		yDisp += 70
	}
	sendText := title
	args := []string{}
	for i, r := range vars {
		if i >= 3 {
			break
		}
		if i == 0 {
			sendText += " "
		} else {
			sendText += " "
		}
		sendText += r.Var + "=%d"
		args = append(args, r.Var)
	}
	sendText += "\r\n"
	body = append(body, add("uart.send", "串口上报状态", xDisp, yDisp, map[string]string{
		"instance": uartName, "data": sendText, "args": strings.Join(args, ", "), "encoding": "GBK（串口助手默认）",
	}))

	var prev *Block
	for _, b := range body {
		if b == nil {
			continue
		}
		if prev == nil {
			link(loop.ID, "body", b.ID, "in")
		} else {
			link(prev.ID, "out", b.ID, "in")
		}
		prev = b
	}
	tail := prev

	var ifs []*Block
	addWrites := func(condLabel string, outs []uxOut, x, y float32) *Block {
		var first *Block
		var prevOut *Block
		for i, o := range outs {
			c, ok := compByKey[o.Comp]
			if !ok {
				continue
			}
			label := o.Label
			if label == "" {
				label = c.Label + " " + o.Channel + "=" + o.Value
			}
			b := add("component.write", label, x, y+float32(i)*66, map[string]string{
				"component": c.Component, "instance": c.Instance, "model": c.Model, "channel": o.Channel, "value": o.Value,
			})
			if b == nil {
				continue
			}
			if first == nil {
				first = b
			}
			if prevOut != nil {
				link(prevOut.ID, "out", b.ID, "in")
			}
			prevOut = b
		}
		return first
	}
	xRule := float32(1060)
	yRule := float32(50)
	for _, rule := range s.Rules {
		ifb := add("flow.if", rule.Cond+" ?", xRule, yRule, map[string]string{"condition": rule.Cond})
		if ifb == nil {
			continue
		}
		ifs = append(ifs, ifb)
		if first := addWrites(rule.Cond, rule.Then, xRule+260, yRule); first != nil {
			link(ifb.ID, "true", first.ID, "in")
		}
		if first := addWrites(rule.Cond, rule.Else, xRule+260, yRule+40); first != nil {
			link(ifb.ID, "false", first.ID, "in")
		}
		yRule += 170
	}
	for i := 0; i+1 < len(ifs); i++ {
		link(ifs[i].ID, "next", ifs[i+1].ID, "in")
	}
	delay := add("flow.delay", "采样周期 1000ms", xRule, yRule, map[string]string{"ms": "1000"})
	if len(ifs) > 0 {
		link(ifs[len(ifs)-1].ID, "next", delay.ID, "in")
	}
	if tail != nil {
		if len(ifs) > 0 {
			link(tail.ID, "out", ifs[0].ID, "in")
		} else {
			link(tail.ID, "out", delay.ID, "in")
		}
	}

	for _, r := range vars {
		p.AddVariable(r.Var, "int", "0", r.Label)
	}
	p.NormalizeVariables()
	return p
}

var uxProjects = []uxSpec{
	{
		ID: "ux-indoor-fire-alarm-stm32", Name: "小型室内火灾报警器", Badge: "室内火灾报警", Chip: "STM32F103C8T6", Title: "Fire Alarm",
		Desc:  "STM32F103C8T6 室内火灾报警器：DHT22 测温湿度(PA0)、MQ-2 烟雾(PA1)、火焰传感器(PA2)；OLED 显示温度/湿度/烟雾ppm，USART1 上报；烟雾或温度越限时启动排烟继电器(PB0)并联动蜂鸣器(PB5)，火焰触发立即报警。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-2", "PA1"), uxFlame("flame1", "PA2"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"温度", "dht1", "temperature", "temp_c"}, {"湿度", "dht1", "humidity", "humi_pct"}, {"烟雾浓度", "mq1", "ppm", "smoke_ppm"}, {"火焰状态", "flame1", "state", "flame_state"}},
		Rules: []uxRule{
			{Cond: "smoke_ppm > 300 || temp_c > 50 || flame_state == 1", Then: []uxOut{{"继电器排烟启动", "relay1", "on_off", "1"}, {"蜂鸣器报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"排烟停止", "relay1", "on_off", "0"}, {"蜂鸣器关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-esp32-smart-beehive", Name: "ESP32 智能蜂箱监控", Badge: "ESP32蜂箱", Chip: "ESP32", Title: "Beehive",
		Desc:  "ESP32 智能蜂箱监控：DHT22 采集箱内温湿度(GPIO4)、HX711 称重传感器(GPIO5/GPIO6)监测蜂箱重量、BH1750 光照(I2C0 GPIO22/GPIO21)；OLED 显示温度/湿度/重量，UART0 上报数据；高温时继电器(GPIO12)启动通风风扇，蜂鸣器(GPIO13)超限提醒。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "GPIO4"), uxWeight("hx1", "GPIO5", "GPIO6"), uxLux("lux1"), uxRelay("relay1", "GPIO12"), uxBuzzer("buzzer1", "GPIO13")},
		Reads: []uxRead{{"温度", "dht1", "temperature", "temp_c"}, {"湿度", "dht1", "humidity", "humi_pct"}, {"蜂箱重量", "hx1", "weight", "hive_weight"}, {"光照", "lux1", "lux", "lux_lx"}},
		Rules: []uxRule{
			{Cond: "temp_c > 34", Then: []uxOut{{"通风启动", "relay1", "on_off", "1"}}, Else: []uxOut{{"通风关闭", "relay1", "on_off", "0"}}},
			{Cond: "temp_c > 37 || humi_pct > 85", Then: []uxOut{{"蜂鸣提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"蜂鸣关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-smart-silkworm-room", Name: "智能蚕室", Badge: "智能蚕室", Chip: "STM32F103C8T6", Title: "Silkworm",
		Desc:  "STM32F103C8T6 智能蚕室：DHT22 温湿度(PA0)、SHT30 冗余温湿度(I2C1)、BH1750 光照(I2C1)、MQ-135 空气质量(PA1)；OLED 显示温度/湿度/空气质量，串口上报；自动控制加热模块(PA5/PA7)、雾化加湿器(PA4)、风扇(PA6)和补光/遮光继电器(PB0)。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxSHT("sht1"), uxLux("lux1"), uxMQ("mq1", "MQ-135", "PA1"), uxHeater("heat1", "PA5", "PA7"), uxHumidifier("humid1", "PA4"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0")},
		Reads: []uxRead{{"温度", "dht1", "temperature", "temp_c"}, {"湿度", "dht1", "humidity", "humi_pct"}, {"备用温度", "sht1", "temperature", "temp2_c"}, {"光照", "lux1", "lux", "lux_lx"}, {"空气质量", "mq1", "ppm", "air_ppm"}},
		Rules: []uxRule{
			{Cond: "temp_c < 20", Then: []uxOut{{"加热高档", "heat1", "high", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}}},
			{Cond: "humi_pct < 60", Then: []uxOut{{"加湿开启", "humid1", "speed", "100"}}, Else: []uxOut{{"加湿关闭", "humid1", "speed", "0"}}},
			{Cond: "temp_c > 28 || air_ppm > 500", Then: []uxOut{{"风扇通风", "fan1", "speed", "80"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "lux_lx < 80", Then: []uxOut{{"补光开启", "relay1", "on_off", "1"}}, Else: []uxOut{{"补光关闭", "relay1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-blind-guide-glasses", Name: "盲人智能避障眼镜", Badge: "盲人避障眼镜", Chip: "STM32F103C8T6", Title: "BlindGuide",
		Desc:  "STM32F103C8T6 盲人智能避障眼镜：双路 HC-SR04 超声波(PA0/PA1)检测前方与上方障碍、MPU6050 姿态检测(I2C1)、TTP223 触摸按键(PA8)切换模式；OLED 显示距离状态，串口输出提示；距离过近时蜂鸣器(PB5)分级鸣叫、振动马达/触觉电机(PA6 PWM)震动提醒，LED(PC13)夜间照明/状态指示。",
		Comps: []uxComp{uxUltrasonic("us1", "PA0"), uxUltrasonic("us2", "PA1"), uxIMU("imu1"), uxTouch("key1", "PA8"), uxBuzzer("buzzer1", "PB5"), uxMotor("motor1", "PA6"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"前方距离cm", "us1", "distance", "dist_cm"}, {"上方距离cm", "us2", "distance", "up_cm"}, {"俯仰角", "imu1", "pitch", "pitch"}, {"按键状态", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "dist_cm < 100 && dist_cm > 0", Then: []uxOut{{"蜂鸣器提醒", "buzzer1", "on_off", "1"}, {"震动提醒", "motor1", "forward", "1"}}, Else: []uxOut{{"蜂鸣关闭", "buzzer1", "on_off", "0"}, {"震动停止", "motor1", "stop", "0"}}},
			{Cond: "dist_cm < 50 && dist_cm > 0", Then: []uxOut{{"紧急蜂鸣", "buzzer1", "beep", "1"}, {"状态灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"状态灯灭", "led1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-esp32-smart-humidifier", Name: "ESP32 智能加湿器", Badge: "ESP32加湿器", Chip: "ESP32", Title: "Humidifier",
		Desc:  "ESP32 智能加湿器：DHT22 采集室内温湿度(GPIO4)、电容式水位传感器(GPIO34 ADC1)防干烧、BH1750 光照(I2C0)；OLED 显示湿度/温度/水位，UART0 上报；湿度低于阈值启动雾化加湿器(GPIO14 PWM)，缺水时继电器(GPIO12)切断并蜂鸣器(GPIO13)报警。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "GPIO4"), uxLevel("level1", "GPIO34"), uxLux("lux1"), uxHumidifier("humid1", "GPIO14"), uxRelay("relay1", "GPIO12"), uxBuzzer("buzzer1", "GPIO13")},
		Reads: []uxRead{{"湿度", "dht1", "humidity", "humi_pct"}, {"温度", "dht1", "temperature", "temp_c"}, {"水位", "level1", "percent", "water_pct"}, {"光照", "lux1", "lux", "lux_lx"}},
		Rules: []uxRule{
			{Cond: "humi_pct < 50 && water_pct > 20", Then: []uxOut{{"雾化加湿", "humid1", "speed", "100"}}, Else: []uxOut{{"停止加湿", "humid1", "speed", "0"}}},
			{Cond: "water_pct < 20", Then: []uxOut{{"切断雾化电源", "relay1", "on_off", "0"}, {"缺水报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"恢复供电", "relay1", "on_off", "1"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-smart-home-env", Name: "智能家居环境控制", Badge: "智能家居", Chip: "STM32F103C8T6", Title: "SmartHome",
		Desc:  "STM32F103C8T6 智能家居：DHT22 温湿度(PA0)、BH1750 光照(I2C1)、MQ-135 空气质量(PA1)、HC-SR501 人体感应(PB12)；OLED 显示环境参数，USART1 上报；温度高启动风扇(PA6)，空气质量差启动新风继电器(PB0)，夜间有人自动打开照明继电器(PB1)与窗帘(PA8/PA1/PA2)。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxLux("lux1"), uxMQ("mq1", "MQ-135", "PA1"), uxPIR("pir1", "PB12"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxCurtain("curtain1", "PA8", "PA1", "PA2")},
		Reads: []uxRead{{"温度", "dht1", "temperature", "temp_c"}, {"湿度", "dht1", "humidity", "humi_pct"}, {"光照", "lux1", "lux", "lux_lx"}, {"空气质量", "mq1", "ppm", "air_ppm"}, {"人体状态", "pir1", "motion", "motion"}},
		Rules: []uxRule{
			{Cond: "temp_c > 28", Then: []uxOut{{"风扇启动", "fan1", "speed", "80"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "air_ppm > 600", Then: []uxOut{{"新风开启", "relay1", "on_off", "1"}}, Else: []uxOut{{"新风关闭", "relay1", "on_off", "0"}}},
			{Cond: "lux_lx < 100 && motion == 1", Then: []uxOut{{"照明开启", "relay2", "on_off", "1"}, {"窗帘打开", "curtain1", "action", "open"}}, Else: []uxOut{{"照明关闭", "relay2", "on_off", "0"}, {"窗帘关闭", "curtain1", "action", "close"}}},
		},
	},
	{
		ID: "ux-stm32-indoor-air-quality", Name: "室内空气质量多参数监测与通风调控", Badge: "空气质量通风", Chip: "STM32F103C8T6", Title: "AirQuality",
		Desc:  "STM32F103C8T6 室内空气质量多参数监测：SCD41 采集 CO2/TVOC(I2C1 0x62)、MQ-135 采集空气质量(PA0)、DHT22 温湿度(PA1)、BME680 环境综合(I2C1 0x77)；OLED 轮显关键参数，串口上报；CO2、TVOC 或异味超限时风扇(PA6)分档通风、继电器(PB0)启动新风，严重超标蜂鸣器(PB5)报警。",
		Comps: []uxComp{uxSCD41("scd1"), uxMQ("mq1", "MQ-135", "PA0"), uxDHT("dht1", "DHT22", "PA1"), uxBME680("bme1"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"CO2浓度", "scd1", "co2", "co2_ppm"}, {"TVOC", "scd1", "tvoc", "tvoc_ppb"}, {"异味浓度", "mq1", "ppm", "air_ppm"}, {"温度", "dht1", "temperature", "temp_c"}, {"湿度", "dht1", "humidity", "humi_pct"}},
		Rules: []uxRule{
			{Cond: "co2_ppm > 1000 || tvoc_ppb > 500", Then: []uxOut{{"风扇高速通风", "fan1", "speed", "100"}, {"新风继电器开启", "relay1", "on_off", "1"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}, {"新风关闭", "relay1", "on_off", "0"}}},
			{Cond: "co2_ppm > 1500 || air_ppm > 800", Then: []uxOut{{"蜂鸣报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-rice-storage-box", Name: "家庭储米箱环境监测与除湿通风调控", Badge: "储米箱除湿", Chip: "STM32F103C8T6", Title: "RiceBox",
		Desc:  "STM32F103C8T6 家庭储米箱：DHT22 检测箱内温湿度(PA0)、SHT30 冗余检测(I2C1)、HX711 称重(PA1/PA2)统计余米重量；OLED 显示温度/湿度/余量，串口上报；湿度过高启动除湿风扇(PA6)，低温启动加热除湿(PA5/PA7)，余米不足蜂鸣器(PB5)提醒。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxSHT("sht1"), uxWeight("hx1", "PA1", "PA2"), uxFan("fan1", "PA6"), uxHeater("heat1", "PA5", "PA7"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"温度", "dht1", "temperature", "temp_c"}, {"湿度", "dht1", "humidity", "humi_pct"}, {"余米重量", "hx1", "weight", "rice_g"}, {"备用湿度", "sht1", "humidity", "humi2_pct"}},
		Rules: []uxRule{
			{Cond: "humi_pct > 65 || humi2_pct > 65", Then: []uxOut{{"除湿风扇启动", "fan1", "speed", "80"}}, Else: []uxOut{{"除湿风扇停止", "fan1", "speed", "0"}}},
			{Cond: "temp_c < 15", Then: []uxOut{{"加热除湿开启", "heat1", "high", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}}},
			{Cond: "rice_g < 500", Then: []uxOut{{"余米不足提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-adaptive-energy-lamp", Name: "自适应节能灯", Badge: "自适应节能灯", Chip: "STM32F103C8T6", Title: "EnergyLamp",
		Desc:  "STM32F103C8T6 自适应节能灯：BH1750 检测环境照度(I2C1)、HC-SR501 人体感应(PB12)、TTP223 手动开关(PA8)；OLED 显示照度/人体状态/按键状态，串口上报；有人且光照不足时 PWM 调光 LED(PA6)按环境光自动调节亮度，无人延时关闭，触摸按键切换自动/关闭模式。",
		Comps: []uxComp{uxLux("lux1"), uxPIR("pir1", "PB12"), uxTouch("key1", "PA8"), uxPWM("pwm1", "PA6")},
		Reads: []uxRead{{"环境照度", "lux1", "lux", "lux_lx"}, {"人体状态", "pir1", "motion", "motion"}, {"按键状态", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "lux_lx < 100 && motion == 1 && key_state == 0", Then: []uxOut{{"自动调光80%", "pwm1", "duty", "80"}}, Else: []uxOut{{"待机微亮10%", "pwm1", "duty", "10"}}},
			{Cond: "lux_lx > 300 || motion == 0", Then: []uxOut{{"无人/光照足关闭", "pwm1", "duty", "0"}}, Else: []uxOut{{"保持照明", "pwm1", "duty", "60"}}},
		},
	},
	{
		ID: "ux-at32-programmable-dc-power", Name: "智能可编程直流电源与负载识别及功率监测", Badge: "AT32数控电源", Chip: "AT32F435CCT7", Title: "DC Power",
		Desc:  "AT32F435CCT7 智能可编程直流电源：INA219 采集输出电压/电流/功率(I2C1 0x40)、NTC 监测功率管温度(PA0)；PWM 调光通道(PA6)作为 Buck 调压控制信号，继电器(PB0)控制输出，OLED 显示电压/电流/功率，串口接收设定值并上报；过流或过温自动切断输出并蜂鸣器(PB5)报警。",
		Comps: []uxComp{uxINA219("ina1"), uxNTC("ntc1", "PA0"), uxPWM("pwm1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"输出电压", "ina1", "voltage", "vout_mv"}, {"输出电流", "ina1", "current", "iout_ma"}, {"输出功率", "ina1", "power", "pout_mw"}, {"功率管温度", "ntc1", "temperature", "temp_c"}},
		Rules: []uxRule{
			{Cond: "iout_ma > 2000 || temp_c > 60", Then: []uxOut{{"切断输出", "relay1", "on_off", "0"}, {"过流过热报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"输出使能", "relay1", "on_off", "1"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "vout_mv < 12000", Then: []uxOut{{"Buck 占空比70%", "pwm1", "duty", "70"}}, Else: []uxOut{{"Buck 占空比40%", "pwm1", "duty", "40"}}},
		},
	},
	{
		ID: "ux-stm32-dishwasher-control", Name: "洗碗机控制", Badge: "洗碗机控制", Chip: "STM32F103C8T6", Title: "Dishwasher",
		Desc:  "STM32F103C8T6 洗碗机控制：TTP223 触摸启动按键(PA8)、DS18B20 水温(PA0)、TDS 水质(PA1)、步进电机(PA3/PA4/PA6/PA11)驱动进水阀/分配器、水泵(PB8)循环喷淋、加热模块(PA5/PA7)加热；OLED 显示水温/水质/按键状态，串口上报；按下启动键开启水泵与加热，水温超过70℃或TDS异常时蜂鸣器(PB5)报警并停止加热。",
		Comps: []uxComp{uxTouch("key1", "PA8"), uxDS18("ds1", "PA0"), uxTDS("tds1", "PA1"), uxStepper("step1", "PA3", "PA4", "PA6", "PA11"), uxPump("pump1", "PB8"), uxHeater("heat1", "PA5", "PA7"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"水温", "ds1", "temperature", "temp_c"}, {"水质TDS", "tds1", "tds", "tds_ppm"}, {"按键状态", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "key_state == 1", Then: []uxOut{{"启动循环泵", "pump1", "speed", "80"}, {"启动加热", "heat1", "high", "1"}, {"打开分配器", "step1", "steps", "512"}}, Else: []uxOut{{"停止水泵", "pump1", "speed", "0"}, {"停止加热", "heat1", "off", "0"}}},
			{Cond: "temp_c > 70 || tds_ppm > 800", Then: []uxOut{{"超温/水质报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-quadcopter", Name: "四轴无人机", Badge: "四轴无人机", Chip: "STM32F103C8T6", Title: "Quad Drone",
		Desc:  "STM32F103C8T6 四轴无人机飞控：MPU6050 采集俯仰/横滚姿态(I2C1)、HC-SR04 超声波定高(PA0)、四路电机电调(PWM)分别接 PA6/PA7/PB0/PB1；OLED 显示姿态角/高度/油门，串口上报；姿态失衡或障碍物过近时自动停桨并蜂鸣器(PB5)报警，正常时按姿态调整电机输出。",
		Comps: []uxComp{uxIMU("imu1"), uxUltrasonic("us1", "PA0"), uxMotor("m1", "PA6"), uxMotor("m2", "PA7"), uxMotor("m3", "PB0"), uxMotor("m4", "PB1"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"俯仰角", "imu1", "pitch", "pitch"}, {"横滚角", "imu1", "roll", "roll"}, {"离地高度cm", "us1", "distance", "alt_cm"}},
		Rules: []uxRule{
			{Cond: "pitch > 15 || pitch < -15 || roll > 15 || roll < -15", Then: []uxOut{{"停桨保护", "m1", "stop", "1"}, {"停桨保护2", "m2", "stop", "1"}, {"停桨保护3", "m3", "stop", "1"}, {"停桨保护4", "m4", "stop", "1"}, {"姿态报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"电机1正转", "m1", "forward", "1"}, {"电机2正转", "m2", "forward", "1"}, {"电机3正转", "m3", "forward", "1"}, {"电机4正转", "m4", "forward", "1"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "alt_cm < 20 && alt_cm > 0", Then: []uxOut{{"低空悬停保护", "m1", "brake", "1"}}, Else: []uxOut{{"恢复正常输出", "m1", "forward", "1"}}},
		},
	},
	{
		ID: "ux-stm32-portable-dmm", Name: "便携式多功能电子测量", Badge: "便携电子测量", Chip: "STM32F103C8T6", Title: "DMM",
		Desc:  "STM32F103C8T6 便携式多功能电子测量系统：INA219 测量电压/电流/功率(I2C1)、NTC 测温(PA0)、GL5528 光敏测光(PA1)、KY-023 摇杆切换测量模式(PA2 ADC)；OLED 显示电压/电流/功率，USART1 输出测量值；超量程时蜂鸣器(PB5)报警。",
		Comps: []uxComp{uxINA219("ina1"), uxNTC("ntc1", "PA0"), uxLightADC("light1", "PA1"), uxUltraInputHID("hid1", "PA2"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"电压", "ina1", "voltage", "volt_mv"}, {"电流", "ina1", "current", "curr_ma"}, {"功率", "ina1", "power", "power_mw"}, {"温度", "ntc1", "temperature", "temp_c"}, {"光照", "light1", "lux", "lux_lx"}},
		Rules: []uxRule{
			{Cond: "volt_mv > 24000 || curr_ma > 3000", Then: []uxOut{{"超量程报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-smart-ward", Name: "智慧病房监控", Badge: "智慧病房", Chip: "STM32F103C8T6", Title: "SmartWard",
		Desc:  "STM32F103C8T6 智慧病房监控：DHT22 采集病房温湿度(PA0)、MAX30102 采集病人心率/血氧(I2C1 0x57)、HC-SR501 检测病人活动(PB12)；OLED 显示温度/心率/血氧，USART1 上报护士站；心率异常、血氧过低或长时间离床时启动呼叫继电器(PB0)与蜂鸣器(PB5)，夜间有人亮起床头灯(PC13)。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxBiomed("bio1"), uxPIR("pir1", "PB12"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"病房温度", "dht1", "temperature", "temp_c"}, {"心率", "bio1", "heart_rate", "heart_rate"}, {"血氧", "bio1", "spo2", "spo2"}, {"病人活动", "pir1", "motion", "motion"}},
		Rules: []uxRule{
			{Cond: "heart_rate > 110 || heart_rate < 55 || spo2 < 92", Then: []uxOut{{"呼叫护士站", "relay1", "on_off", "1"}, {"床旁报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"呼叫取消", "relay1", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "motion == 1", Then: []uxOut{{"床头灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"床头灯灭", "led1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-garage-monitor", Name: "社区地下车库监控", Badge: "地下车库监控", Chip: "STM32F103C8T6", Title: "Garage",
		Desc:  "STM32F103C8T6 社区地下车库监控：HC-SR501 检测车辆/人员(PB12)、MQ-2 检测烟雾/CO(PA0)、水位传感器监测地面积水(PA1)、BH1750 检测照度(I2C1)；OLED 显示烟雾/水位/照度/人体，USART1 上报；有人且光照低自动开启照明继电器(PB0)，烟雾超标或积水启动排风风扇(PA6)并蜂鸣器(PB5)报警。",
		Comps: []uxComp{uxPIR("pir1", "PB12"), uxMQ("mq1", "MQ-2", "PA0"), uxLevel("level1", "PA1"), uxLux("lux1"), uxRelay("relay1", "PB0"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"烟雾浓度", "mq1", "ppm", "smoke_ppm"}, {"积水水位", "level1", "percent", "water_pct"}, {"车库照度", "lux1", "lux", "lux_lx"}, {"人员/车辆", "pir1", "motion", "motion"}},
		Rules: []uxRule{
			{Cond: "motion == 1 && lux_lx < 80", Then: []uxOut{{"车库照明开启", "relay1", "on_off", "1"}}, Else: []uxOut{{"车库照明关闭", "relay1", "on_off", "0"}}},
			{Cond: "smoke_ppm > 300 || water_pct > 80", Then: []uxOut{{"排风启动", "fan1", "speed", "100"}, {"声光报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"排风停止", "fan1", "speed", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-sleep-environment", Name: "睡眠环境监测", Badge: "睡眠环境监测", Chip: "STM32F103C8T6", Title: "SleepEnv",
		Desc:  "STM32F103C8T6 睡眠环境监测：DHT22 温湿度(PA0)、MQ-135 检测CO2/异味(PA1)、KY-037 声音传感器检测鼾声/噪声(PA2)、BH1750 检测卧室照度(I2C1)；OLED 显示温湿度/噪声/照度，串口记录夜间数据；温度高启动静音风扇(PA6)，干燥启动加湿器(PA4)，噪声过大点亮柔和夜灯(PA5 PWM)。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxSound("sound1", "PA2"), uxLux("lux1"), uxFan("fan1", "PA6"), uxHumidifier("humid1", "PA4"), uxPWM("pwm1", "PA5")},
		Reads: []uxRead{{"温度", "dht1", "temperature", "temp_c"}, {"湿度", "dht1", "humidity", "humi_pct"}, {"空气质量", "mq1", "ppm", "air_ppm"}, {"噪声值", "sound1", "sound", "sound_val"}, {"照度", "lux1", "lux", "lux_lx"}},
		Rules: []uxRule{
			{Cond: "temp_c > 26 || air_ppm > 600", Then: []uxOut{{"静音风扇低速", "fan1", "speed", "50"}}, Else: []uxOut{{"风扇关闭", "fan1", "speed", "0"}}},
			{Cond: "humi_pct < 40", Then: []uxOut{{"加湿开启", "humid1", "speed", "60"}}, Else: []uxOut{{"加湿关闭", "humid1", "speed", "0"}}},
			{Cond: "sound_val > 1500", Then: []uxOut{{"夜灯渐亮", "pwm1", "duty", "25"}}, Else: []uxOut{{"夜灯熄灭", "pwm1", "duty", "0"}}},
		},
	},
	{
		ID: "ux-stm32-farm-inspection-car", Name: "农业大棚智能巡检小车", Badge: "大棚巡检小车", Chip: "STM32F103C8T6", Title: "FarmCar",
		Desc:  "STM32F103C8T6 农业大棚智能巡检小车：MPU6050 姿态(I2C1)、VL53L0X 激光避障(I2C1 0x29)、FC-28 土壤湿度(PA0)、DHT22 温湿度(PA1)、直流电机 L298N(PA6 PWM)、SG90 云台舵机(PA7)、水泵继电器(PB0)、蜂鸣器(PB5)；OLED 显示温湿度/土壤/距离，串口上报；前方障碍自动停车，土壤偏干远程启动滴灌水泵。",
		Comps: []uxComp{uxIMU("imu1"), uxTOF("tof1"), uxSoil("soil1", "PA0"), uxDHT("dht1", "DHT22", "PA1"), uxMotor("motor1", "PA6"), uxServo("servo1", "PA7"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"前方距离mm", "tof1", "distance", "dist_mm"}, {"土壤湿度", "soil1", "moisture", "soil_moisture"}, {"温度", "dht1", "temperature", "temp_c"}, {"湿度", "dht1", "humidity", "humi_pct"}},
		Rules: []uxRule{
			{Cond: "dist_mm < 150", Then: []uxOut{{"巡检车停车", "motor1", "brake", "1"}, {"避障提醒", "buzzer1", "on_off", "1"}, {"云台转向观察", "servo1", "angle", "120"}}, Else: []uxOut{{"巡检车前进", "motor1", "forward", "1"}, {"蜂鸣关闭", "buzzer1", "on_off", "0"}, {"云台回正", "servo1", "angle", "90"}}},
			{Cond: "soil_moisture < 30", Then: []uxOut{{"启动滴灌水泵", "relay1", "on_off", "1"}}, Else: []uxOut{{"关闭滴灌水泵", "relay1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-fish-tank-care", Name: "鱼缸水质监测与自动养护", Badge: "鱼缸自动养护", Chip: "STM32F103C8T6", Title: "FishTank",
		Desc:  "STM32F103C8T6 鱼缸水质监测与自动养护：DS18B20 水温(PA0)、水位传感器(PA1)、TS-300B 浊度(PA2)、PH-4502C pH(PA3)、SEN0244 TDS(PA4)；OLED 显示温度/pH/TDS/浊度，USART1 上报；低温开启加热(PA5/PA7)，低水位启动补水泵(PB8)，水温过高启动风扇(PA6)，水质异常蜂鸣器(PB5)报警。",
		Comps: []uxComp{uxDS18("ds1", "PA0"), uxLevel("level1", "PA1"), uxTurbidity("turb1", "PA2"), uxPH("ph1", "PA3"), uxTDS("tds1", "PA4"), uxHeater("heat1", "PA5", "PA7"), uxPump("pump1", "PB8"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"水温", "ds1", "temperature", "temp_c"}, {"水位", "level1", "percent", "water_pct"}, {"浊度", "turb1", "ntu", "turb_ntu"}, {"pH值", "ph1", "ph", "ph_val"}, {"TDS", "tds1", "tds", "tds_ppm"}},
		Rules: []uxRule{
			{Cond: "temp_c < 24", Then: []uxOut{{"加热开启", "heat1", "high", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}}},
			{Cond: "water_pct < 40", Then: []uxOut{{"自动补水", "pump1", "speed", "80"}}, Else: []uxOut{{"补水泵停止", "pump1", "speed", "0"}}},
			{Cond: "temp_c > 30", Then: []uxOut{{"降温风扇开启", "fan1", "speed", "100"}}, Else: []uxOut{{"降温风扇关闭", "fan1", "speed", "0"}}},
			{Cond: "turb_ntu > 50 || ph_val < 6 || ph_val > 8 || tds_ppm > 600", Then: []uxOut{{"水质异常报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-tec-cooler", Name: "半导体制冷温控", Badge: "半导体制冷", Chip: "STM32F103C8T6", Title: "TEC Cooler",
		Desc:  "STM32F103C8T6 半导体制冷温控：NTC 检测冷端温度(PA0)、DS18B20 检测箱内温度(PA1)；半导体制冷片由继电器(PB0)控制、散热风扇(PA6 PWM)调速、PWM 调节制冷功率(PA5)；OLED 显示冷端/箱内温度，串口输出；温度高于设定值启动制冷和散热风扇，低于下限停止制冷并进入保温。",
		Comps: []uxComp{uxNTC("ntc1", "PA0"), uxDS18("ds1", "PA1"), uxRelay("relay1", "PB0"), uxFan("fan1", "PA6"), uxPWM("pwm1", "PA5")},
		Reads: []uxRead{{"冷端温度", "ntc1", "temperature", "cold_c"}, {"箱内温度", "ds1", "temperature", "box_c"}},
		Rules: []uxRule{
			{Cond: "box_c > 25", Then: []uxOut{{"制冷片启动", "relay1", "on_off", "1"}, {"散热风扇高速", "fan1", "speed", "80"}, {"制冷功率100%", "pwm1", "duty", "100"}}, Else: []uxOut{{"制冷片停止", "relay1", "on_off", "0"}, {"散热风扇停止", "fan1", "speed", "0"}, {"制冷功率0%", "pwm1", "duty", "0"}}},
			{Cond: "cold_c < 5", Then: []uxOut{{"防结冰停机", "relay1", "on_off", "0"}}, Else: []uxOut{{"允许制冷", "relay1", "on_off", "1"}}},
		},
	},
	{
		ID: "ux-stm32-smart-baby-crib", Name: "智能婴儿床监护", Badge: "智能婴儿床", Chip: "STM32F103C8T6", Title: "BabyCrib",
		Desc:  "STM32F103C8T6 智能婴儿床：DHT22 检测床内温湿度(PA0)、KY-037 检测哭声(PA1)、HC-SR501 检测婴儿活动(PB12)、DS18B20 检测床垫温度(PA3)；OLED 显示温度/湿度/声音值，串口上报；检测哭声时蜂鸣器(PB5)提醒并启动安抚摇床电机(PA6 PWM)，温度高启动风扇(PA4)，湿度过低启动加湿器(PA5)，有人活动点亮小夜灯(PC13)。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxSound("sound1", "PA1"), uxPIR("pir1", "PB12"), uxDS18("ds1", "PA3"), uxBuzzer("buzzer1", "PB5"), uxMotor("motor1", "PA6"), uxFan("fan1", "PA4"), uxHumidifier("humid1", "PA5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"床内温度", "dht1", "temperature", "temp_c"}, {"床内湿度", "dht1", "humidity", "humi_pct"}, {"哭声强度", "sound1", "sound", "sound_val"}, {"婴儿活动", "pir1", "motion", "motion"}},
		Rules: []uxRule{
			{Cond: "sound_val > 1800", Then: []uxOut{{"哭声提醒", "buzzer1", "on_off", "1"}, {"启动安抚摇床", "motor1", "forward", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}, {"摇床停止", "motor1", "stop", "0"}}},
			{Cond: "temp_c > 28", Then: []uxOut{{"通风降温", "fan1", "speed", "50"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "humi_pct < 45", Then: []uxOut{{"加湿开启", "humid1", "speed", "60"}}, Else: []uxOut{{"加湿关闭", "humid1", "speed", "0"}}},
			{Cond: "motion == 1", Then: []uxOut{{"夜灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"夜灯灭", "led1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-usb-ua-power-meter", Name: "便携式μA级USB功率计", Badge: "μA USB功率计", Chip: "STM32F103C8T6", Title: "USB Meter",
		Desc:  "STM32F103C8T6 便携式 μA 级 USB 功率计：INA219 高侧采样 USB 电压/电流/功率(I2C1 0x40)，配合低侧 μA 级采样运放/ADC 通道 NTC 测温(PA0)与GL5528 光敏(PA1)；OLED 显示电压/电流/功率/温度，USART1 上报数据；过流/过功率时继电器(PB0)切断被测 USB 输出并蜂鸣器(PB5)报警，按键(PA8)切换量程/清零。",
		Comps: []uxComp{uxINA219("ina1"), uxNTC("ntc1", "PA0"), uxLightADC("light1", "PA1"), uxTouch("key1", "PA8"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"USB电压", "ina1", "voltage", "vbus_mv"}, {"USB电流", "ina1", "current", "ibus_ua"}, {"USB功率", "ina1", "power", "pusb_uw"}, {"温度", "ntc1", "temperature", "temp_c"}},
		Rules: []uxRule{
			{Cond: "ibus_ua > 2000 || pusb_uw > 10000", Then: []uxOut{{"切断USB输出", "relay1", "on_off", "0"}, {"过载报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"USB输出正常", "relay1", "on_off", "1"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "temp_c > 55", Then: []uxOut{{"过温保护", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"温度正常", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-racetrack-stable-monitor", Name: "赛马马舍环境监测", Badge: "赛马马舍监测", Chip: "STM32F103C8T6", Title: "StableEnv",
		Desc:  "STM32F103C8T6 赛马马舍环境监测：DHT22 采集温湿度(PA0)、MQ-135 检测氨气/异味(PA1)、BH1750 检测光照(I2C1)、HC-SR501 检测马匹活动(PB12)；OLED 显示温度/湿度/空气质量/光照，USART1 上报；温度过高启动风扇(PA6)，湿度过低开启加湿器(PA4)，异味超标启动排风继电器(PB0)并蜂鸣器(PB5)提示。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxLux("lux1"), uxPIR("pir1", "PB12"), uxFan("fan1", "PA6"), uxHumidifier("humid1", "PA4"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"马舍温度", "dht1", "temperature", "temp_c"}, {"马舍湿度", "dht1", "humidity", "humi_pct"}, {"氨气/异味", "mq1", "ppm", "air_ppm"}, {"光照", "lux1", "lux", "lux_lx"}},
		Rules: []uxRule{
			{Cond: "temp_c > 30", Then: []uxOut{{"风扇通风", "fan1", "speed", "80"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "humi_pct < 40", Then: []uxOut{{"加湿开启", "humid1", "speed", "60"}}, Else: []uxOut{{"加湿关闭", "humid1", "speed", "0"}}},
			{Cond: "air_ppm > 500", Then: []uxOut{{"排风继电器开启", "relay1", "on_off", "1"}, {"异味报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"排风关闭", "relay1", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-qt-face-attendance", Name: "智能人脸识别考勤签到", Badge: "Qt人脸考勤", Chip: "STM32F103C8T6", Title: "Face CheckIn",
		Desc:  "Qt 智能人脸识别考勤签到系统的下位机终端：STM32F103C8T6 通过 USART2(PA2/PA3)连接人脸识别模组，读取识别结果/名单ID；TTP223 手动签到按键(PA8)、OLED 显示识别结果与签到状态、USART1(PA9/PA10)以文本协议同步给 Qt 上位机；识别成功驱动继电器(PB0)开闸并蜂鸣器(PB5)提示，失败保持关闭。",
		Comps: []uxComp{uxFace("face1"), uxTouch("key1", "PA8"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"人脸识别结果", "face1", "match", "face_id"}, {"按键状态", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "face_id > 0 || key_state == 1", Then: []uxOut{{"开闸继电器", "relay1", "on_off", "1"}, {"签到成功提示", "buzzer1", "beep", "1"}}, Else: []uxOut{{"闸机关闭", "relay1", "on_off", "0"}, {"提示关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-quadruped-robot", Name: "四足机器人", Badge: "四足机器人", Chip: "STM32F103C8T6", Title: "QuadRobot",
		Desc:  "STM32F103C8T6 四足机器人：MPU6050 姿态传感器(I2C1)检测身体俯仰/横滚、HC-SR04 超声波(PA4)探测障碍、四路 SG90 舵机(PA0/PA1/PA2/PA3 TIM3 PWM)驱动四肢步态、蜂鸣器(PB5)；OLED 显示姿态/距离/步态状态，USART1 上报；障碍过近停止前进并下蹲，姿态倾角过大自动调整步态。",
		Comps: []uxComp{uxIMU("imu1"), uxUltrasonic("us1", "PA4"), uxServo("servo1", "PA0"), uxServo("servo2", "PA1"), uxServo("servo3", "PA2"), uxServo("servo4", "PA3"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"俯仰角", "imu1", "pitch", "pitch"}, {"横滚角", "imu1", "roll", "roll"}, {"前方距离cm", "us1", "distance", "dist_cm"}},
		Rules: []uxRule{
			{Cond: "dist_cm < 20 && dist_cm > 0", Then: []uxOut{{"四肢下蹲停止", "servo1", "angle", "30"}, {"后肢下蹲", "servo2", "angle", "30"}, {"前肢下蹲", "servo3", "angle", "30"}, {"停止提示", "servo4", "angle", "0"}, {"障碍提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"恢复站立前进", "servo1", "angle", "90"}, {"迈步2", "servo2", "angle", "120"}, {"迈步3", "servo3", "angle", "60"}, {"迈步4", "servo4", "angle", "90"}, {"提醒关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "pitch > 20 || pitch < -20 || roll > 20 || roll < -20", Then: []uxOut{{"姿态自平衡调整", "servo1", "angle", "75"}}, Else: []uxOut{{"姿态正常", "servo1", "angle", "90"}}},
		},
	},
	{
		ID: "ux-stm32-sw3566-fast-charge", Name: "掌中快充", Badge: "SW3566快充", Chip: "STM32F103C8T6", Title: "FastCharge",
		Desc:  "掌中快充：以 SW3566 多协议快充握手机制为核心，STM32F103C8T6 负责协议配置/功率监测：INA219 采集输出电压电流功率(I2C1)、NTC 检测温度(PA0)；OLED 显示电压/电流/功率/温度，USART1 输出协议与功率信息；温度过高或过流时继电器(PB0)切断输出、风扇(PA6)散热并蜂鸣器(PB5)报警。",
		Comps: []uxComp{uxINA219("ina1"), uxNTC("ntc1", "PA0"), uxRelay("relay1", "PB0"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"快充电压", "ina1", "voltage", "vout_mv"}, {"快充电流", "ina1", "current", "iout_ma"}, {"输出功率", "ina1", "power", "pout_mw"}, {"接口温度", "ntc1", "temperature", "temp_c"}},
		Rules: []uxRule{
			{Cond: "temp_c > 55", Then: []uxOut{{"切断输出", "relay1", "on_off", "0"}, {"散热风扇启动", "fan1", "speed", "100"}, {"过温报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"输出使能", "relay1", "on_off", "1"}, {"风扇停止", "fan1", "speed", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "iout_ma > 3000", Then: []uxOut{{"过流保护", "relay1", "on_off", "0"}}, Else: []uxOut{{"电流正常", "relay1", "on_off", "1"}}},
		},
	},
	{
		ID: "ux-stm32-chicken-coop-monitor", Name: "鸡舍监测", Badge: "鸡舍监测", Chip: "STM32F103C8T6", Title: "ChickenCoop",
		Desc:  "STM32F103C8T6 鸡舍监测：DHT22 温湿度(PA0)、MQ-135 氨气/异味(PA1)、BH1750 光照(I2C1)、HC-SR501 检测鸡群活动(PB12)；OLED 显示温度/湿度/氨气/光照，串口上报；温度高启动风扇(PA6)，低温启动加热(PA5/PA7)，氨气超标启动排风继电器(PB0)并蜂鸣器(PB5)报警，光照不足自动补光继电器(PB1)。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxLux("lux1"), uxPIR("pir1", "PB12"), uxFan("fan1", "PA6"), uxHeater("heat1", "PA5", "PA7"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"鸡舍温度", "dht1", "temperature", "temp_c"}, {"鸡舍湿度", "dht1", "humidity", "humi_pct"}, {"氨气浓度", "mq1", "ppm", "air_ppm"}, {"光照", "lux1", "lux", "lux_lx"}},
		Rules: []uxRule{
			{Cond: "temp_c > 30 || air_ppm > 500", Then: []uxOut{{"风扇通风", "fan1", "speed", "80"}, {"排风开启", "relay1", "on_off", "1"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}, {"排风关闭", "relay1", "on_off", "0"}}},
			{Cond: "temp_c < 18", Then: []uxOut{{"加热开启", "heat1", "high", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}}},
			{Cond: "lux_lx < 50", Then: []uxOut{{"补光开启", "relay2", "on_off", "1"}}, Else: []uxOut{{"补光关闭", "relay2", "on_off", "0"}}},
			{Cond: "air_ppm > 700", Then: []uxOut{{"氨气超标报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-smart-incubator", Name: "智能恒温箱", Badge: "智能恒温箱", Chip: "STM32F103C8T6", Title: "Incubator",
		Desc:  "STM32F103C8T6 智能恒温箱：DS18B20 箱内温度(PA0)、SHT30 温湿度(I2C1)、TTP223 翻蛋按键(PA8)；步进电机(PA2/PA3/PA11/PA12)定时翻蛋、加热模块(PA5/PA7)恒温、雾化加湿器(PA4)控湿、风扇(PA6)均温、蜂鸣器(PB5)超温报警；OLED 显示温度/湿度/按键状态，USART1 上报；温度低于设定值加热，超温声光报警并停止加热。",
		Comps: []uxComp{uxDS18("ds1", "PA0"), uxSHT("sht1"), uxTouch("key1", "PA8"), uxStepper("step1", "PA2", "PA3", "PA11", "PA12"), uxHeater("heat1", "PA5", "PA7"), uxHumidifier("humid1", "PA4"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"箱内温度", "ds1", "temperature", "temp_c"}, {"箱内湿度", "sht1", "humidity", "humi_pct"}, {"备用温度", "sht1", "temperature", "temp2_c"}, {"按键状态", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "temp_c < 37.5", Then: []uxOut{{"加热启动", "heat1", "high", "1"}, {"均温风扇启动", "fan1", "speed", "50"}}, Else: []uxOut{{"加热停止", "heat1", "off", "0"}, {"均温风扇停止", "fan1", "speed", "0"}}},
			{Cond: "humi_pct < 55", Then: []uxOut{{"加湿启动", "humid1", "speed", "80"}}, Else: []uxOut{{"加湿停止", "humid1", "speed", "0"}}},
			{Cond: "temp_c > 38.5", Then: []uxOut{{"超温报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"步进翻蛋", "step1", "steps", "1024"}}},
		},
	},
	{
		ID: "ux-stm32-voice-shoe-cabinet", Name: "智能语音鞋柜", Badge: "智能语音鞋柜", Chip: "STM32F103C8T6", Title: "VoiceShoe",
		Desc:  "STM32F103C8T6 智能语音鞋柜：SU-03T 离线语音模块(USART2 PA2/PA3)识别开关门/烘干/除臭口令，DHT22 检测柜内温湿度(PA0)、MQ-135 检测鞋柜异味(PA1)；OLED 显示温湿度/异味/语音命令，USART1 上报；语音命令控制继电器(PB0)开柜/消毒灯，湿度过高启动除湿加热(PA5/PA7)与风扇(PA6)，异味超标蜂鸣器(PB5)提示。",
		Comps: []uxComp{uxVoice("voice1"), uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxRelay("relay1", "PB0"), uxHeater("heat1", "PA5", "PA7"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"语音命令", "voice1", "value", "voice_cmd"}, {"柜内温度", "dht1", "temperature", "temp_c"}, {"柜内湿度", "dht1", "humidity", "humi_pct"}, {"柜内异味", "mq1", "ppm", "odor_ppm"}},
		Rules: []uxRule{
			{Cond: "voice_cmd == 1", Then: []uxOut{{"打开鞋柜门/灯", "relay1", "on_off", "1"}}, Else: []uxOut{{"关闭鞋柜门/灯", "relay1", "on_off", "0"}}},
			{Cond: "humi_pct > 65", Then: []uxOut{{"除湿加热启动", "heat1", "high", "1"}, {"除湿风扇启动", "fan1", "speed", "60"}}, Else: []uxOut{{"除湿加热停止", "heat1", "off", "0"}, {"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "odor_ppm > 500", Then: []uxOut{{"异味提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux-stm32-portable-multimeter", Name: "便携式多功能仪表", Badge: "便携多功能仪表", Chip: "STM32F103C8T6", Title: "MultiMeter",
		Desc:  "STM32F103C8T6 便携式多功能仪表：INA219 测量电压/电流/功率(I2C1)、NTC 测温(PA0)、槽型光耦(PA1)测转速/脉冲、BH1750 测光(I2C1)、TTP223 按键(PA8)切换模式；OLED 显示电压/电流/功率/转速，USART1 输出；超量程或传感器异常时蜂鸣器(PB5)报警，PWM 背光(PA6)按键调节亮度。",
		Comps: []uxComp{uxINA219("ina1"), uxNTC("ntc1", "PA0"), uxIRSlot("slot1", "PA1"), uxLux("lux1"), uxTouch("key1", "PA8"), uxBuzzer("buzzer1", "PB5"), uxPWM("pwm1", "PA6")},
		Reads: []uxRead{{"电压", "ina1", "voltage", "volt_mv"}, {"电流", "ina1", "current", "curr_ma"}, {"功率", "ina1", "power", "power_mw"}, {"转速RPM", "slot1", "rpm", "rpm"}, {"环境照度", "lux1", "lux", "lux_lx"}, {"按键状态", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "volt_mv > 24000 || curr_ma > 3000 || rpm > 6000", Then: []uxOut{{"超量程报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"背光调亮", "pwm1", "duty", "100"}}, Else: []uxOut{{"背光节能", "pwm1", "duty", "35"}}},
		},
	},
}

func uxUltraInputHID(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "KY-023 双轴摇杆 (" + pin + " ADC1)", Component: "input_hid", Instance: inst, Model: "KY-023", Bus: "ADC1", Address: "-", Pin: pin}
}

var uxSpecByID = func() map[string]uxSpec {
	m := map[string]uxSpec{}
	for _, s := range uxProjects {
		m[s.ID] = s
	}
	return m
}()

func init() {
	for _, s := range uxProjects {
		s := s
		presetProjectTemplateMeta = append(presetProjectTemplateMeta, ProjectTemplate{
			ID: s.ID, Name: s.Name, Category: TemplateCategoryProjects, Badge: s.Badge, Chip: s.Chip, Description: s.Desc,
			Build: presetJSONBuilder(s.ID),
		})
	}
}
