//go:build !js

package main

// 31 个课程设计 / 毕业设计题目示例，全部由原生 TileMCU 积木搭建，
// 统一放在模板库的「示例库」分类中，可直接新建、生成代码并导出 Keil/ESP-IDF 工程。

// ---- 额外组件构造辅助（复用 preset_user_examples.go 的 uxSpec 框架） ----

func uxCourseWirelessSerial(inst, model string) uxComp {
	return uxComp{Key: inst, Label: "无线串口 " + inst + " " + model + " (USART3 PB10/PB11)", Component: "wireless_uart", Instance: inst, Model: model, Bus: "USART3", Address: "-", Pin: "-", TX: "PB10", RX: "PB11"}
}

func uxCourseRFIDCard(inst string) uxComp {
	return uxComp{Key: inst, Label: "RC522 RFID " + inst + " (SPI1 PA4/PA5/PA6/PA7)", Component: "rfid", Instance: inst, Model: "RC522", Bus: "SPI1", Address: "-", Pin: "PA4"}
}

func uxCoursePowerADC(inst, model, pin string) uxComp {
	return uxComp{Key: inst, Label: model + " 交流采样 (" + pin + " ADC1)", Component: "power_adc", Instance: inst, Model: model, Bus: "ADC1", Address: "-", Pin: pin}
}

func uxCoursePressureADC(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "压力变送器 (" + pin + " ADC1)", Component: "pressure_industrial", Instance: inst, Model: "压力变送器", Bus: "ADC1", Address: "-", Pin: pin}
}

func uxCourseTiltSwitch(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "SW-520D 倾倒开关 (" + pin + ")", Component: "tilt", Instance: inst, Model: "SW-520D", Bus: "GPIO", Address: "-", Pin: pin}
}

func uxCourseESP32IMU(inst string) uxComp {
	return uxComp{Key: inst, Label: "MPU6050 姿态 (I2C0 GPIO22/GPIO21 0x68)", Component: "imu", Instance: inst, Model: "MPU6050", Bus: "I2C0", Address: "0x68", Pin: "-", SCL: "GPIO22", SDA: "GPIO21"}
}

func uxCourseFaceESP32(inst string) uxComp {
	return uxComp{Key: inst, Label: "人脸识别模组 (UART1 TX GPIO17 / RX GPIO18)", Component: "camera", Instance: inst, Model: "人脸识别模组", Bus: "UART1", Address: "-", Pin: "GPIO17", TX: "GPIO17", RX: "GPIO18"}
}

func buildCourseUxProject(s uxSpec) *Project {
	p := buildUxProject(s)
	if p == nil {
		return nil
	}
	// RC522 需要完整 SPI1 四线参数；uxComp 未直接暴露这些字段，这里统一补齐。
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if b.Type == "component.init" && b.Params["component"] == "rfid" {
				cs := b.Params["pin"]
				if cs == "" || cs == "-" {
					cs = "PA4"
				}
				if b.Params["cs"] == "" {
					b.Params["cs"] = cs
				}
				if b.Params["sck"] == "" {
					b.Params["sck"] = "PA5"
				}
				if b.Params["miso"] == "" {
					b.Params["miso"] = "PA6"
				}
				if b.Params["mosi"] == "" {
					b.Params["mosi"] = "PA7"
				}
			}
		}
	}
	return p
}

func courseUxTemplate(id, name, chip, badge, title, desc string, comps []uxComp, reads []uxRead, rules []uxRule) ProjectTemplate {
	return ProjectTemplate{
		ID:          id,
		Name:        name,
		Category:    TemplateCategoryExamples,
		Badge:       badge,
		Chip:        chip,
		Description: desc,
		Build:       presetJSONBuilder(id),
	}
}

var courseExampleTemplates = []ProjectTemplate{
	// 01 电子鼻
	courseUxTemplate("ux-course-electronic-nose", "电子鼻", "STM32F103C8T6", "传感器阵列电子鼻", "E-Nose",
		"STM32F103C8T6 电子鼻：MQ-2(PA0)/MQ-3(PA1)/MQ-4(PA2)/MQ-135(PA3)/MQ-137(PA4)/MQ-138(PA5) 六路气体传感器阵列 + DHT22 温湿度(PA11)，ADC1 循环采样，OLED 显示异味/烟雾/酒精浓度，USART1 上报；浓度越限时排风风扇(PA6)高速换气、净化/报警继电器(PB0)动作、蜂鸣器(PB5)报警。",
		[]uxComp{uxMQ("mq2", "MQ-2", "PA0"), uxMQ("mq3", "MQ-3", "PA1"), uxMQ("mq4", "MQ-4", "PA2"), uxMQ("mq135", "MQ-135", "PA3"), uxMQ("mq137", "MQ-137", "PA4"), uxMQ("mq138", "MQ-138", "PA5"), uxDHT("dht1", "DHT22", "PA11"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		[]uxRead{{"MQ-135 异味", "mq135", "ppm", "mq135_ppm"}, {"MQ-2 烟雾", "mq2", "ppm", "mq2_ppm"}, {"MQ-3 酒精", "mq3", "ppm", "mq3_ppm"}, {"温度", "dht1", "temperature", "temp_c"}, {"湿度", "dht1", "humidity", "humi_pct"}, {"MQ-4 甲烷", "mq4", "ppm", "mq4_ppm"}, {"MQ-137 氨气", "mq137", "ppm", "mq137_ppm"}, {"MQ-138 燃气", "mq138", "ppm", "mq138_ppm"}},
		[]uxRule{
			{Cond: "mq135_ppm > 800 || mq2_ppm > 500 || mq3_ppm > 500 || mq4_ppm > 500 || mq137_ppm > 300 || mq138_ppm > 200 || temp_c > 45", Then: []uxOut{{"排风换气", "fan1", "speed", "100"}, {"净化继电器动作", "relay1", "on_off", "1"}, {"异味报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}, {"继电器关闭", "relay1", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "humi_pct > 80", Then: []uxOut{{"除湿排风", "fan1", "speed", "70"}}, Else: []uxOut{{"排风待机", "fan1", "speed", "0"}}},
		},
	),

	// 02 直流电机调速与智能保护
	courseUxTemplate("ux-course-dc-motor-speed-protect", "直流电机调速与智能保护", "STM32F103C8T6", "直流电机调速保护", "DCMotor Protect",
		"STM32F103C8T6 直流电机调速与保护系统：L298N 驱动电机(PA6 TIM3 PWM)，槽型光耦(PA11)测转速，INA219 采集母线电压/电流/功率(I2C1 0x40)，NTC 测电机温度(PA0)，TTP223 启停/加档按键(PA8)；OLED 显示转速/电流/电压，USART1 上报；过流/过压/过温时自动刹车、继电器(PB0)切断电源并声光报警，正常运行按按键调速。",
		[]uxComp{uxMotor("motor1", "PA6"), uxIRSlot("slot1", "PA11"), uxINA219("ina1"), uxNTC("ntc1", "PA0"), uxTouch("key1", "PA8"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"电机转速RPM", "slot1", "rpm", "rpm"}, {"母线电流mA", "ina1", "current", "iout_ma"}, {"母线电压mV", "ina1", "voltage", "vbus_mv"}, {"电机温度", "ntc1", "temperature", "temp_c"}, {"调速按键", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "key_state == 1", Then: []uxOut{{"高速运行", "motor1", "forward", "100"}}, Else: []uxOut{{"额定运行", "motor1", "forward", "45"}}},
			{Cond: "iout_ma > 3000 || vbus_mv > 24000 || temp_c > 65", Then: []uxOut{{"电机刹车", "motor1", "brake", "1"}, {"切断电机电源", "relay1", "on_off", "0"}, {"保护报警", "buzzer1", "on_off", "1"}, {"故障指示灯", "led1", "on_off", "1"}}, Else: []uxOut{{"电源正常", "relay1", "on_off", "1"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"指示灯灭", "led1", "on_off", "0"}}},
		},
	),

	// 03 桌面微环境加湿
	courseUxTemplate("ux-course-desktop-humidifier", "桌面微环境加湿", "STM32F103C8T6", "桌面微环境加湿", "DeskHumid",
		"STM32F103C8T6 桌面微环境加湿系统：DHT22 检测桌面温湿度(PA0)、水位传感器检测水箱余量(PA1 ADC1)、TTP223 按键(PA8)切换档位；OLED 显示温度/湿度/水位，USART1 上报；湿度低于 50% 且水位充足时雾化加湿器(PA4)工作，湿度偏高或温度偏高启动风扇(PA6)；缺水时继电器(PB0)切断雾化电源并由蜂鸣器(PB5)提醒。",
		[]uxComp{uxDHT("dht1", "DHT22", "PA0"), uxLevel("lvl1", "PA1"), uxTouch("key1", "PA8"), uxHumidifier("humid1", "PA4"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"环境湿度", "dht1", "humidity", "humi_pct"}, {"水箱水位", "lvl1", "percent", "water_pct"}, {"环境温度", "dht1", "temperature", "temp_c"}, {"档位按键", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "humi_pct < 50 && water_pct > 20", Then: []uxOut{{"雾化加湿", "humid1", "speed", "80"}, {"加湿指示", "led1", "on_off", "1"}}, Else: []uxOut{{"加湿停止", "humid1", "speed", "0"}, {"加湿指示灭", "led1", "on_off", "0"}}},
			{Cond: "humi_pct > 70 || temp_c > 30", Then: []uxOut{{"通风除湿", "fan1", "speed", "70"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"强力加湿", "humid1", "speed", "100"}}},
			{Cond: "water_pct < 20", Then: []uxOut{{"切断雾化电源", "relay1", "on_off", "0"}, {"加湿停止", "humid1", "speed", "0"}, {"缺水报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"雾化电源正常", "relay1", "on_off", "1"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	),

	// 04 蓝牙自动售货机
	courseUxTemplate("ux-course-bluetooth-vending", "蓝牙自动售货机", "STM32F103C8T6", "蓝牙自动售货机", "BT Vending",
		"STM32F103C8T6 蓝牙自动售货机：HC-05 蓝牙串口(USART3 PB10/PB11)接收手机选货/支付指令，RC522 刷卡模块(SPI1 PA4/PA5/PA6/PA7)读取卡号，HX711 称重(PA1/PA2)检测货道出货，TTP223 确认键(PA8)；OLED 显示刷卡/重量/按键状态，USART1 打印出货日志；刷卡或按键确认后继电器(PB0)驱动出货电机、指示灯(PB1)点亮、蜂鸣器(PB5)提示，重量异常时报警。",
		[]uxComp{uxCourseWirelessSerial("bt1", "HC-05"), uxCourseRFIDCard("rfid1"), uxWeight("hx1", "PA1", "PA2"), uxTouch("key1", "PA8"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxBuzzer("buzzer1", "PB5")},
		[]uxRead{{"刷卡状态", "rfid1", "state", "card_state"}, {"卡片UID", "rfid1", "uid", "card_uid"}, {"货道重量g", "hx1", "weight", "goods_g"}, {"确认按键", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "card_state == 1 || key_state == 1", Then: []uxOut{{"出货电机启动", "relay1", "on_off", "1"}, {"出货指示灯", "relay2", "on_off", "1"}, {"出货提示音", "buzzer1", "beep", "1"}}, Else: []uxOut{{"出货电机停止", "relay1", "on_off", "0"}, {"指示灯灭", "relay2", "on_off", "0"}, {"提示音关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "goods_g > 500", Then: []uxOut{{"货道卡货报警", "buzzer1", "on_off", "1"}, {"停止出货电机", "relay1", "on_off", "0"}}},
		},
	),

	// 05 智能桌宠
	courseUxTemplate("ux-course-smart-desktop-pet", "智能桌宠", "STM32F103C8T6", "智能桌宠", "DesktopPet",
		"STM32F103C8T6 智能桌宠：OLED 显示表情/状态，TTP223 摸头按键(PA8)触发开心互动，MPU6050 姿态(I2C1 0x68)检测摇晃/倾倒，DHT11 感知环境温湿度(PA11)；摸头时舵机(PA6)抬头摆尾、指示灯(PC13)闪烁、蜂鸣器(PB5)轻叫，摇晃时眼部 PWM 灯(PB0)快速闪烁提醒，温湿度实时显示并串口上报。",
		[]uxComp{uxTouch("touch1", "PA8"), uxIMU("imu1"), uxDHT("dht1", "DHT11", "PA11"), uxServo("servo1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13"), uxPWM("pwm1", "PB0")},
		[]uxRead{{"摸头按键", "touch1", "state", "touch_state"}, {"俯仰角", "imu1", "pitch", "pitch"}, {"环境温度", "dht1", "temperature", "temp_c"}, {"环境湿度", "dht1", "humidity", "humi_pct"}},
		[]uxRule{
			{Cond: "touch_state == 1", Then: []uxOut{{"开心抬头摆尾", "servo1", "angle", "120"}, {"开心指示灯", "led1", "on_off", "1"}, {"轻叫一声", "buzzer1", "beep", "1"}}, Else: []uxOut{{"日常姿态", "servo1", "angle", "60"}, {"指示灯灭", "led1", "on_off", "0"}, {"安静待机", "buzzer1", "on_off", "0"}}},
			{Cond: "pitch > 25 || pitch < -25", Then: []uxOut{{"摇晃提醒闪灯", "pwm1", "duty", "100"}}, Else: []uxOut{{"呼吸灯待机", "pwm1", "duty", "25"}}},
		},
	),

	// 06 Python + OpenCV 智能停车场
	courseUxTemplate("ux-course-opencv-parking", "智能停车场管理", "STM32F103C8T6", "OpenCV停车场终端", "SmartParking",
		"Python+OpenCV 智能停车场管理系统的嵌入式终端：STM32F103C8T6 用两路 HC-SR04 超声波检测入口来车(PA0)与车位占用(PA1)，SG90 舵机(PA6)控制道闸，ESP-01S 无线串口(USART3 PB10/PB11)将车位/道闸状态发给 Python+OpenCV 上位机做车牌识别与计费；OLED 显示两路距离与道闸状态，USART1 输出调试信息；来车自动抬杆，车位占用时点亮指示灯(PB0)并蜂鸣提示(PB5)。",
		[]uxComp{uxUltrasonic("us1", "PA0"), uxUltrasonic("us2", "PA1"), uxServo("servo1", "PA6"), uxRelay("relay1", "PB0"), uxCourseWirelessSerial("wifi1", "ESP-01S"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"入口车距cm", "us1", "distance", "entry_cm"}, {"车位距离cm", "us2", "distance", "slot_cm"}, {"车位状态", "us2", "state", "slot_state"}},
		[]uxRule{
			{Cond: "entry_cm < 80 && entry_cm > 0", Then: []uxOut{{"道闸抬杆", "servo1", "angle", "90"}, {"入口提示", "led1", "on_off", "1"}}, Else: []uxOut{{"道闸落下", "servo1", "angle", "0"}, {"入口提示灭", "led1", "on_off", "0"}}},
			{Cond: "slot_cm < 30 && slot_cm > 0", Then: []uxOut{{"车位占用指示", "relay1", "on_off", "1"}, {"占用提示音", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"车位空闲", "relay1", "on_off", "0"}, {"提示音关闭", "buzzer1", "on_off", "0"}}},
		},
	),

	// 07 叶类蔬菜大棚
	courseUxTemplate("ux-course-leafy-greenhouse", "叶类蔬菜大棚环境监测与控制", "STM32F103C8T6", "叶菜大棚环控", "Leafy Greenhouse",
		"STM32F103C8T6 叶类蔬菜大棚环境监测与控制：DHT22 温湿度(PA0)、FC-28 土壤湿度(PA3)、BH1750 光照(I2C1 0x23)、SCD41 CO2 浓度(I2C1 0x62)；OLED 显示温度/湿度/土壤湿度，USART1 上报；土壤干启动水泵(PB8)，低温开启加热模块(PA5/PA7)，高温或 CO2 偏高启动风扇(PA6)，湿度不足开雾化加湿器(PA4)，强光关闭遮光帘(PA8/PB0/PB1)，环境异常蜂鸣器(PB5)报警。",
		[]uxComp{uxDHT("dht1", "DHT22", "PA0"), uxSoil("soil1", "PA3"), uxLux("lux1"), uxSCD41("co2_1"), uxFan("fan1", "PA6"), uxHeater("heat1", "PA5", "PA7"), uxPump("pump1", "PB8"), uxHumidifier("humid1", "PA4"), uxCurtain("curtain1", "PA8", "PB0", "PB1"), uxBuzzer("buzzer1", "PB5")},
		[]uxRead{{"大棚温度", "dht1", "temperature", "temp_c"}, {"大棚湿度", "dht1", "humidity", "humi_pct"}, {"土壤湿度", "soil1", "moisture", "soil_pct"}, {"光照度", "lux1", "lux", "lux_lx"}, {"CO2浓度", "co2_1", "co2", "co2_ppm"}},
		[]uxRule{
			{Cond: "soil_pct < 35", Then: []uxOut{{"水泵灌溉", "pump1", "speed", "80"}}, Else: []uxOut{{"水泵停止", "pump1", "speed", "0"}}},
			{Cond: "temp_c < 18", Then: []uxOut{{"加热升温", "heat1", "high", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}}},
			{Cond: "temp_c > 32 || co2_ppm > 1200", Then: []uxOut{{"风扇通风", "fan1", "speed", "100"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "humi_pct < 55", Then: []uxOut{{"雾化加湿", "humid1", "speed", "80"}}, Else: []uxOut{{"加湿停止", "humid1", "speed", "0"}}},
			{Cond: "lux_lx > 50000", Then: []uxOut{{"遮光帘关闭", "curtain1", "action", "close"}}, Else: []uxOut{{"遮光帘打开", "curtain1", "action", "open"}}},
			{Cond: "temp_c > 38 || humi_pct > 90 || co2_ppm > 1500", Then: []uxOut{{"环境异常报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	),

	// 08 阳台自动收衣防雨
	courseUxTemplate("ux-course-balcony-clothes-rain", "阳台自动收衣防雨", "STM32F103C8T6", "阳台自动收衣", "Balcony Rain",
		"STM32F103C8T6 阳台自动收衣防雨系统：FC-37 雨滴传感器(PA0)、DHT22 温湿度(PA1)、BH1750 光照(I2C1)、TTP223 手动按键(PA8)；OLED 显示雨量/湿度/光照，USART1 上报；检测到下雨或湿度偏高时电机(PA6)正转收衣并蜂鸣器(PB5)提醒、指示灯(PC13)点亮；天气转好或按键手动控制电机反转晾衣，湿度高且未下雨时继电器(PB0)启动风干。",
		[]uxComp{uxRain("rain1", "PA0"), uxDHT("dht1", "DHT22", "PA1"), uxLux("lux1"), uxTouch("key1", "PA8"), uxMotor("motor1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"雨量百分比", "rain1", "rain", "rain_pct"}, {"环境湿度", "dht1", "humidity", "humi_pct"}, {"光照度", "lux1", "lux", "lux_lx"}, {"环境温度", "dht1", "temperature", "temp_c"}, {"手动按键", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "key_state == 1", Then: []uxOut{{"手动晾衣", "motor1", "reverse", "50"}}},
			{Cond: "rain_pct > 30 || humi_pct > 85", Then: []uxOut{{"电机正转收衣", "motor1", "forward", "60"}, {"收衣提醒", "buzzer1", "on_off", "1"}, {"收衣指示", "led1", "on_off", "1"}}, Else: []uxOut{{"电机反转晾衣", "motor1", "reverse", "45"}, {"提醒关闭", "buzzer1", "on_off", "0"}, {"指示关闭", "led1", "on_off", "0"}}},
			{Cond: "humi_pct > 80 && rain_pct <= 30", Then: []uxOut{{"启动风干", "relay1", "on_off", "1"}}, Else: []uxOut{{"风干关闭", "relay1", "on_off", "0"}}},
		},
	),

	// 09 育苗盒恒温
	courseUxTemplate("ux-course-seedling-incubator", "育苗盒恒温控制", "STM32F103C8T6", "育苗盒恒温", "SeedlingBox",
		"STM32F103C8T6 育苗盒恒温控制：DS18B20 测盒内温度(PA0)、DHT22 测湿度(PA1)、FC-28 测基质湿度(PA2)、BH1750 测光照(I2C1)；OLED 显示温度/湿度/土壤湿度，USART1 上报；低温开启加热模块(PA5/PA7)，超温启动风扇(PA6)，湿度不足开雾化加湿器(PA4)，基质偏干启动水泵(PB8)，光照不足 PWM 补光灯(PB0)增亮，超温蜂鸣器(PB5)报警。",
		[]uxComp{uxDS18("ds1", "PA0"), uxDHT("dht1", "DHT22", "PA1"), uxSoil("soil1", "PA2"), uxLux("lux1"), uxHeater("heat1", "PA5", "PA7"), uxFan("fan1", "PA6"), uxHumidifier("humid1", "PA4"), uxPump("pump1", "PB8"), uxPWM("pwm1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		[]uxRead{{"盒内温度", "ds1", "temperature", "temp_c"}, {"盒内湿度", "dht1", "humidity", "humi_pct"}, {"基质湿度", "soil1", "moisture", "soil_pct"}, {"光照度", "lux1", "lux", "lux_lx"}},
		[]uxRule{
			{Cond: "temp_c < 25", Then: []uxOut{{"加热恒温", "heat1", "high", "1"}}, Else: []uxOut{{"加热停止", "heat1", "off", "0"}}},
			{Cond: "temp_c > 30", Then: []uxOut{{"风扇降温", "fan1", "speed", "80"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "humi_pct < 60", Then: []uxOut{{"雾化加湿", "humid1", "speed", "70"}}, Else: []uxOut{{"加湿停止", "humid1", "speed", "0"}}},
			{Cond: "soil_pct < 40", Then: []uxOut{{"水泵补水", "pump1", "speed", "70"}}, Else: []uxOut{{"水泵停止", "pump1", "speed", "0"}}},
			{Cond: "lux_lx < 150", Then: []uxOut{{"补光灯增亮", "pwm1", "duty", "80"}}, Else: []uxOut{{"补光灯节能", "pwm1", "duty", "20"}}},
			{Cond: "temp_c > 34", Then: []uxOut{{"超温报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	),

	// 10 货物运输环境监测
	courseUxTemplate("ux-course-transport-env-monitor", "货物运输环境监测", "STM32F103C8T6", "货物运输环境监测", "Cargo Monitor",
		"STM32F103C8T6 货物运输环境监测：DHT22 温湿度(PA0)、MQ-2 烟雾(PA1)、SHT30 备选温湿度(I2C1)、MPU6050 检测颠簸/倾角(I2C1 0x68)、SW-520D 倾倒开关(PB12)；OLED 显示温度/湿度/烟雾，USART1 上报，ESP-01S(USART3)可向物流平台同步定位节点数据；温度或烟雾超标启动风扇(PA6)通风、继电器(PB0)制冷除湿并报警，颠簸/倾倒时蜂鸣器(PB5)与指示灯(PC13)报警。",
		[]uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq2", "MQ-2", "PA1"), uxSHT("sht1"), uxIMU("imu1"), uxCourseTiltSwitch("tilt1", "PB12"), uxCourseWirelessSerial("wifi1", "ESP-01S"), uxRelay("relay1", "PB0"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"货箱温度", "dht1", "temperature", "temp_c"}, {"货箱湿度", "dht1", "humidity", "humi_pct"}, {"烟雾浓度", "mq2", "ppm", "smoke_ppm"}, {"俯仰角", "imu1", "pitch", "pitch"}, {"横滚角", "imu1", "roll", "roll"}, {"倾倒状态", "tilt1", "state", "tilt_state"}},
		[]uxRule{
			{Cond: "temp_c > 30 || humi_pct > 75", Then: []uxOut{{"制冷除湿", "relay1", "on_off", "1"}}, Else: []uxOut{{"制冷除湿关闭", "relay1", "on_off", "0"}}},
			{Cond: "temp_c > 30 || smoke_ppm > 300", Then: []uxOut{{"通风排烟", "fan1", "speed", "100"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "pitch > 25 || pitch < -25 || roll > 25 || roll < -25 || tilt_state == 1", Then: []uxOut{{"颠簸倾倒提醒", "buzzer1", "on_off", "1"}, {"状态指示", "led1", "on_off", "1"}}, Else: []uxOut{{"状态正常", "buzzer1", "on_off", "0"}, {"指示灯灭", "led1", "on_off", "0"}}},
			{Cond: "smoke_ppm > 300", Then: []uxOut{{"烟雾报警", "buzzer1", "on_off", "1"}}},
		},
	),

	// 11 智能衣柜
	courseUxTemplate("ux-course-smart-wardrobe", "智能衣柜检测", "STM32F103C8T6", "智能衣柜检测", "Smart Wardrobe",
		"STM32F103C8T6 智能衣柜检测：DHT22 柜内温湿度(PA0)、MQ-135 异味(PA1)、BH1750 光照(I2C1)、HC-SR501 人体感应(PB12)、TTP223 柜门按键(PA8)；OLED 显示温度/湿度/异味，USART1 上报；湿度过高启动 PTC 加热(PA5/PA7)除湿、风扇(PA6)循环并打开除湿继电器(PB0)，开门且光线暗时点亮照明 LED(PC13)，异味超标蜂鸣器(PB5)提醒。",
		[]uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxLux("lux1"), uxPIR("pir1", "PB12"), uxTouch("key1", "PA8"), uxHeater("heat1", "PA5", "PA7"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"柜内温度", "dht1", "temperature", "temp_c"}, {"柜内湿度", "dht1", "humidity", "humi_pct"}, {"异味浓度", "mq1", "ppm", "air_ppm"}, {"人体感应", "pir1", "motion", "motion"}, {"光照度", "lux1", "lux", "lux_lx"}},
		[]uxRule{
			{Cond: "humi_pct > 65 || temp_c > 35", Then: []uxOut{{"加热除湿", "heat1", "high", "1"}, {"循环风扇", "fan1", "speed", "80"}, {"除湿继电器", "relay1", "on_off", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}, {"风扇停止", "fan1", "speed", "0"}, {"除湿关闭", "relay1", "on_off", "0"}}},
			{Cond: "motion == 1 && lux_lx < 100", Then: []uxOut{{"衣柜照明亮", "led1", "on_off", "1"}}, Else: []uxOut{{"衣柜照明灭", "led1", "on_off", "0"}}},
			{Cond: "air_ppm > 600", Then: []uxOut{{"异味提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}}},
		},
	),

	// 12 厨房环境安全监测与报警
	courseUxTemplate("ux-course-kitchen-safety-alarm", "厨房环境安全监测与报警", "STM32F103C8T6", "厨房安全报警", "Kitchen Alarm",
		"STM32F103C8T6 厨房环境安全监测报警：DHT22 温湿度(PA0)、MQ-2 烟雾/燃气(PA1)、MQ-135 油烟异味(PA2)、火焰传感器(PA3)、TTP223 消音/自检按键(PA8)；OLED 显示烟雾/异味/温度，USART1 上报；烟雾、燃气、火焰或高温任一越限时排烟风扇(PA6)全速运行、燃气电磁阀继电器(PB0)断电关闭、蜂鸣器(PB5)与指示灯(PC13)声光报警；正常时恢复供气。",
		[]uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq2", "MQ-2", "PA1"), uxMQ("mq135", "MQ-135", "PA2"), uxFlame("flame1", "PA3"), uxTouch("key1", "PA8"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"烟雾浓度", "mq2", "ppm", "smoke_ppm"}, {"油烟异味", "mq135", "ppm", "air_ppm"}, {"厨房温度", "dht1", "temperature", "temp_c"}, {"厨房湿度", "dht1", "humidity", "humi_pct"}, {"火焰状态", "flame1", "state", "flame_state"}},
		[]uxRule{
			{Cond: "smoke_ppm > 300 || air_ppm > 600 || flame_state == 1 || temp_c > 60", Then: []uxOut{{"排烟风扇全速", "fan1", "speed", "100"}, {"关闭燃气阀", "relay1", "on_off", "0"}, {"声光报警", "buzzer1", "on_off", "1"}, {"报警指示灯", "led1", "on_off", "1"}}, Else: []uxOut{{"风扇待机", "fan1", "speed", "0"}, {"燃气阀开启", "relay1", "on_off", "1"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"指示灯灭", "led1", "on_off", "0"}}},
		},
	),

	// 13 ESP32 机械臂作业小车
	courseUxTemplate("ux-course-esp32-arm-car", "环境感知型机械臂作业小车", "ESP32", "ESP32机械臂小车", "Arm Car",
		"ESP32 环境感知机械臂作业小车：DHT22 温湿度(GPIO4)、HC-SR04 超声波避障(GPIO5)、MPU6050 姿态(I2C0 GPIO22/GPIO21)、三路 SG90 舵机(GPIO12/13/14)构成机械臂底座/大臂/夹爪、L298N 双电机(GPIO25/GPIO26)驱动小车、蜂鸣器(GPIO15)、指示灯(GPIO2)；OLED 显示距离/姿态/温度，串口上报；前方障碍自动停车并收回机械臂，姿态倾角过大立即停车报警，否则巡航并执行夹取动作。",
		[]uxComp{uxDHT("dht1", "DHT22", "GPIO4"), uxUltrasonic("us1", "GPIO5"), uxCourseESP32IMU("imu1"), uxServo("servo1", "GPIO12"), uxServo("servo2", "GPIO13"), uxServo("servo3", "GPIO14"), uxMotor("motor1", "GPIO25"), uxMotor("motor2", "GPIO26"), uxBuzzer("buzzer1", "GPIO15"), uxLED("led1", "GPIO2")},
		[]uxRead{{"前方距离cm", "us1", "distance", "dist_cm"}, {"俯仰角", "imu1", "pitch", "pitch"}, {"横滚角", "imu1", "roll", "roll"}, {"环境温度", "dht1", "temperature", "temp_c"}, {"环境湿度", "dht1", "humidity", "humi_pct"}},
		[]uxRule{
			{Cond: "1", Then: []uxOut{{"左轮前进", "motor1", "forward", "60"}, {"右轮前进", "motor2", "forward", "60"}, {"底座居中", "servo1", "angle", "90"}, {"大臂作业", "servo2", "angle", "60"}, {"夹爪张开", "servo3", "angle", "90"}, {"蜂鸣器静音", "buzzer1", "on_off", "0"}}},
			{Cond: "pitch > 25 || pitch < -25 || roll > 25 || roll < -25", Then: []uxOut{{"倾倒停车", "motor1", "brake", "1"}, {"倾倒停车2", "motor2", "brake", "1"}, {"姿态报警", "buzzer1", "on_off", "1"}, {"状态灯亮", "led1", "on_off", "1"}}},
			{Cond: "dist_cm < 25 && dist_cm > 0", Then: []uxOut{{"左轮刹车", "motor1", "brake", "1"}, {"右轮刹车", "motor2", "brake", "1"}, {"收回大臂", "servo2", "angle", "120"}, {"闭合夹爪", "servo3", "angle", "30"}, {"避障提示", "buzzer1", "on_off", "1"}}},
		},
	),

	// 14 档案库房环境多参数监测及云端预警
	courseUxTemplate("ux-course-archive-warehouse-cloud", "档案库房环境与云端预警", "STM32F103C8T6", "档案库房云端预警", "Archive Cloud",
		"STM32F103C8T6 档案库房多参数监测与云端预警：DHT22 温湿度(PA0)、MQ-135 空气质量(PA1)、BH1750 光照(I2C1)、SCD41 CO2(I2C1 0x62)、ESP-01S 无线串口(USART3 PB10/PB11)上报云平台；OLED 显示温度/湿度/空气质量，USART1 调试输出；温湿度/CO2/光照/空气质量越限时启动风扇(PA6)、除湿空调继电器(PB0)并声光报警，正常时自动恢复。",
		[]uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxLux("lux1"), uxSCD41("co2_1"), uxCourseWirelessSerial("wifi1", "ESP-01S"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"库房温度", "dht1", "temperature", "temp_c"}, {"库房湿度", "dht1", "humidity", "humi_pct"}, {"空气质量", "mq1", "ppm", "air_ppm"}, {"CO2浓度", "co2_1", "co2", "co2_ppm"}, {"光照度", "lux1", "lux", "lux_lx"}},
		[]uxRule{
			{Cond: "temp_c > 28 || humi_pct > 70 || co2_ppm > 1000 || air_ppm > 600 || lux_lx > 300", Then: []uxOut{{"通风换气", "fan1", "speed", "80"}, {"除湿空调开启", "relay1", "on_off", "1"}, {"云端预警报警", "buzzer1", "on_off", "1"}, {"报警指示灯", "led1", "on_off", "1"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}, {"除湿关闭", "relay1", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"指示灯灭", "led1", "on_off", "0"}}},
		},
	),

	// 15 智能宠物生活舱
	courseUxTemplate("ux-course-smart-pet-cabin", "智能宠物生活舱", "STM32F103C8T6", "智能宠物生活舱", "Pet Cabin",
		"STM32F103C8T6 智能宠物生活舱：DHT22 舱内温湿度(PA0)、MQ-135 异味(PA1)、HX711 称重(PA2/PA3)监测食盆余量、HC-SR501 检测宠物活动(PB12)；OLED 显示温度/湿度/异味，USART1 上报；温度过低或过高开启温控继电器(PB0)与风扇(PA7)，异味超标加强排风并报警，食盆重量偏低时舵机(PA6)开盖自动投喂，检测到宠物活动时水泵(PB8)短时供水并点亮指示灯(PC13)。",
		[]uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxWeight("hx1", "PA2", "PA3"), uxPIR("pir1", "PB12"), uxServo("servo1", "PA6"), uxFan("fan1", "PA7"), uxPump("pump1", "PB8"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"舱内温度", "dht1", "temperature", "temp_c"}, {"舱内湿度", "dht1", "humidity", "humi_pct"}, {"舱内异味", "mq1", "ppm", "air_ppm"}, {"食盆重量g", "hx1", "weight", "food_g"}, {"宠物活动", "pir1", "motion", "motion"}},
		[]uxRule{
			{Cond: "temp_c < 18 || temp_c > 28", Then: []uxOut{{"温控继电器启动", "relay1", "on_off", "1"}, {"通风风扇启动", "fan1", "speed", "70"}}, Else: []uxOut{{"温控关闭", "relay1", "on_off", "0"}, {"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "air_ppm > 600", Then: []uxOut{{"加强排风", "fan1", "speed", "100"}, {"异味报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"异味报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "food_g < 200", Then: []uxOut{{"自动投喂开盖", "servo1", "angle", "120"}}, Else: []uxOut{{"投喂盖闭合", "servo1", "angle", "90"}}},
			{Cond: "motion == 1", Then: []uxOut{{"自动供水", "pump1", "speed", "40"}, {"活动指示", "led1", "on_off", "1"}}, Else: []uxOut{{"停止供水", "pump1", "speed", "0"}, {"活动指示灭", "led1", "on_off", "0"}}},
		},
	),

	// 16 桌面护眼智能监测与控制
	courseUxTemplate("ux-course-eye-care-desk", "桌面护眼智能监测与控制", "STM32F103C8T6", "桌面护眼", "Eye Care Desk",
		"STM32F103C8T6 桌面护眼监测与控制：BH1750 检测环境光照(I2C1)、VL53L0X 检测眼睛与桌面距离(I2C1 0x29)、MPU6050 检测坐姿倾角(I2C1 0x68)、TTP223 按键(PA8)；OLED 显示光照/距离/俯仰角，USART1 上报；环境光照不足自动调亮 PWM 台灯(PA6)，过近、低头或歪斜时蜂鸣器(PB5)提醒并点亮警示 LED(PC13)，按键可强制高亮台灯。",
		[]uxComp{uxLux("lux1"), uxTOF("tof1"), uxIMU("imu1"), uxTouch("key1", "PA8"), uxPWM("pwm1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxRelay("relay1", "PB0"), uxLED("led1", "PC13")},
		[]uxRead{{"环境光照", "lux1", "lux", "lux_lx"}, {"眼部距离mm", "tof1", "distance", "dist_mm"}, {"俯仰角", "imu1", "pitch", "pitch"}, {"横滚角", "imu1", "roll", "roll"}, {"按键状态", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "lux_lx < 300", Then: []uxOut{{"台灯自动增亮", "pwm1", "duty", "80"}, {"台灯电源", "relay1", "on_off", "1"}}, Else: []uxOut{{"台灯节能调光", "pwm1", "duty", "20"}, {"台灯电源", "relay1", "on_off", "1"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"手动全亮", "pwm1", "duty", "100"}}},
			{Cond: "dist_mm < 350 && dist_mm > 0", Then: []uxOut{{"距离过近提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"距离提醒关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "pitch > 20 || pitch < -20 || roll > 20 || roll < -20", Then: []uxOut{{"坐姿警示灯", "led1", "on_off", "1"}, {"坐姿提醒", "buzzer1", "beep", "1"}}, Else: []uxOut{{"坐姿灯灭", "led1", "on_off", "0"}}},
		},
	),

	// 17 智能厨房安全检测
	courseUxTemplate("ux-course-smart-kitchen-safety", "智能厨房安全检测", "STM32F103C8T6", "智能厨房安全", "Kitchen Safety",
		"STM32F103C8T6 智能厨房安全检测：MQ-2 燃气/烟雾(PA0)、MQ-135 油烟(PA1)、火焰传感器(PA2)、FC-37 水浸传感器(PA3)、DHT22 温度(PA4)；OLED 显示烟雾/油烟/火焰，USART1 上报；燃气、烟雾、火焰或高温时排烟风扇(PA6)全速、燃气阀继电器(PB0)关闭、声光报警(PB5/PC13)，检测到漏水时排水泵(PB8)启动并报警。",
		[]uxComp{uxMQ("mq2", "MQ-2", "PA0"), uxMQ("mq135", "MQ-135", "PA1"), uxFlame("flame1", "PA2"), uxRain("leak1", "PA3"), uxDHT("dht1", "DHT22", "PA4"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxPump("pump1", "PB8"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"烟雾浓度", "mq2", "ppm", "smoke_ppm"}, {"油烟浓度", "mq135", "ppm", "air_ppm"}, {"火焰状态", "flame1", "state", "flame_state"}, {"水浸比例", "leak1", "rain", "leak_pct"}, {"厨房温度", "dht1", "temperature", "temp_c"}, {"厨房湿度", "dht1", "humidity", "humi_pct"}},
		[]uxRule{
			{Cond: "smoke_ppm > 300 || air_ppm > 600 || flame_state == 1 || temp_c > 55", Then: []uxOut{{"排烟风机全速", "fan1", "speed", "100"}, {"关闭燃气电磁阀", "relay1", "on_off", "0"}, {"排水泵停止", "pump1", "speed", "0"}, {"火灾声光报警", "buzzer1", "on_off", "1"}, {"报警灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"风机待机", "fan1", "speed", "0"}, {"燃气阀开启", "relay1", "on_off", "1"}, {"排水泵停止2", "pump1", "speed", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"报警灯灭", "led1", "on_off", "0"}}},
			{Cond: "leak_pct > 40", Then: []uxOut{{"排水泵启动", "pump1", "speed", "80"}, {"水浸报警", "buzzer1", "on_off", "1"}}},
		},
	),

	// 18 空压机储气罐压力超限预警
	courseUxTemplate("ux-course-air-tank-pressure", "空压机储气罐压力预警", "STM32F103C8T6", "储气罐压力预警", "Air Tank Guard",
		"STM32F103C8T6 空压机储气罐压力超限预警：压力变送器(PA0 ADC1)采集储气罐量程百分比、NTC(PA1)监测罐体温度、TTP223 紧急停机按键(PA8)；OLED 显示压力/温度/按键状态，USART1 上报；压力超限或罐温过高时继电器(PB0)切断空压机电源、风扇(PA6)强制散热、蜂鸣器(PB5)与警示灯(PC13)报警；按键可手动紧急停机，压力正常后自动恢复。",
		[]uxComp{uxCoursePressureADC("pressure1", "PA0"), uxNTC("ntc1", "PA1"), uxTouch("key1", "PA8"), uxRelay("relay1", "PB0"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"储气罐压力%", "pressure1", "percent", "pressure_pct"}, {"罐体温度", "ntc1", "temperature", "temp_c"}, {"紧急停机键", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "pressure_pct > 80 || temp_c > 70", Then: []uxOut{{"切断空压机", "relay1", "on_off", "0"}, {"强制散热风扇", "fan1", "speed", "100"}, {"超限声光报警", "buzzer1", "on_off", "1"}, {"警示灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"空压机允许运行", "relay1", "on_off", "1"}, {"风扇停止", "fan1", "speed", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"警示灯灭", "led1", "on_off", "0"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"手动紧急停机", "relay1", "on_off", "0"}, {"停机报警", "buzzer1", "on_off", "1"}}},
		},
	),

	// 19 校园共享雨伞
	courseUxTemplate("ux-course-campus-umbrella", "校园共享雨伞", "STM32F103C8T6", "校园共享雨伞", "Campus Umbrella",
		"STM32F103C8T6 校园共享雨伞：RC522 刷卡(SPI1 PA4/PA5/PA6/PA7)、FC-37 雨滴传感器(PA0)、TTP223 确认按键(PA8)、ESP-01S 无线串口(USART3)上传借还记录；OLED 显示刷卡状态/卡号/雨量，USART1 上报；刷卡或按键确认后继电器(PB0)打开伞柜电控锁、指示灯(PB1)点亮、蜂鸣器(PB5)提示，下雨时雨伞借用指示灯提醒并蜂鸣提示。",
		[]uxComp{uxCourseRFIDCard("rfid1"), uxRain("rain1", "PA0"), uxTouch("key1", "PA8"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxCourseWirelessSerial("wifi1", "ESP-01S"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"刷卡状态", "rfid1", "state", "card_state"}, {"卡片UID", "rfid1", "uid", "card_uid"}, {"雨量百分比", "rain1", "rain", "rain_pct"}, {"确认按键", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "card_state == 1 || key_state == 1", Then: []uxOut{{"打开伞柜锁", "relay1", "on_off", "1"}, {"借还指示灯", "relay2", "on_off", "1"}, {"借还提示音", "buzzer1", "beep", "1"}, {"借还LED", "led1", "on_off", "1"}}, Else: []uxOut{{"伞柜锁闭合", "relay1", "on_off", "0"}, {"借还指示灯灭", "relay2", "on_off", "0"}, {"提示音关闭", "buzzer1", "on_off", "0"}, {"借还LED灭", "led1", "on_off", "0"}}},
			{Cond: "rain_pct > 40", Then: []uxOut{{"下雨提醒指示灯", "relay2", "on_off", "1"}, {"下雨提示音", "buzzer1", "beep", "1"}}},
		},
	),

	// 20 单相 Boost PFC
	courseUxTemplate("ux-course-single-phase-boost-pfc", "Boost PFC 电路", "STM32F103C8T6", "Boost PFC 数字控制", "Boost PFC",
		"单相 Boost PFC 功率因数校正电路的数字控制与仿真验证平台：STM32F103C8T6 用 ACS712 采样电感/输入端交流电流(PA0 ADC1)、ZMPT101B 采样整流后交流电压(PA1 ADC1)，INA219 采集直流母线电压/电流/功率(I2C1 0x40)，NTC 监测功率管温度(PA2)，TTP223 启停按键(PA8)；OLED 显示输入电流/电压/母线电压，USART1 上报仿真分析用的采样数据；PWM(PA6)输出 Boost 开关驱动，过压/过流/过温时继电器(PB0)切断输出并声光报警。",
		[]uxComp{uxCoursePowerADC("iac1", "ACS712-30A", "PA0"), uxCoursePowerADC("uac1", "ZMPT101B", "PA1"), uxNTC("ntc1", "PA2"), uxINA219("ina1"), uxTouch("key1", "PA8"), uxPWM("pwm1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"交流电流采样", "iac1", "raw", "iac_raw"}, {"交流电压采样", "uac1", "raw", "uac_raw"}, {"直流母线电压mV", "ina1", "voltage", "vout_mv"}, {"母线电流mA", "ina1", "current", "iout_ma"}, {"母线功率mW", "ina1", "power", "pout_mw"}, {"功率管温度", "ntc1", "temperature", "temp_c"}, {"启停按键", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "vout_mv > 42000 || iout_ma > 3000 || temp_c > 65", Then: []uxOut{{"切断Boost输出", "relay1", "on_off", "0"}, {"PWM封锁", "pwm1", "duty", "0"}, {"过压过流保护报警", "buzzer1", "on_off", "1"}, {"故障灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"输出使能", "relay1", "on_off", "1"}, {"PFC开关运行", "pwm1", "duty", "35"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"故障灯灭", "led1", "on_off", "0"}}},
			{Cond: "key_state == 1 && vout_mv <= 42000 && iout_ma <= 3000 && temp_c <= 65", Then: []uxOut{{"满载占空比", "pwm1", "duty", "65"}}},
		},
	),

	// 21 SpringBoot + Vue 校园二手交易平台
	courseUxTemplate("ux-course-springboot-vue-secondhand", "校园二手交易平台", "STM32F103C8T6", "二手平台智能寄存柜终端", "Campus Market",
		"SpringBoot+Vue 校园二手交易平台的智能寄存柜终端：STM32F103C8T6 通过 RC522(SPI1)刷取订单/学生卡、TTP223 确认键(PA8)确认取件，ESP-01S(USART3 PB10/PB11)把订单号/柜门状态同步到 SpringBoot 后端并接收 Vue 前端指令；OLED 显示刷卡/卡号/按键状态，USART1 打印调试日志；验证通过后继电器(PB0)打开柜锁、指示灯(PC13)点亮、蜂鸣器(PB5)提示。",
		[]uxComp{uxCourseRFIDCard("rfid1"), uxTouch("key1", "PA8"), uxRelay("relay1", "PB0"), uxCourseWirelessSerial("wifi1", "ESP-01S"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"刷卡状态", "rfid1", "state", "card_state"}, {"卡片UID", "rfid1", "uid", "card_uid"}, {"确认按键", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "card_state == 1 || key_state == 1", Then: []uxOut{{"打开寄存柜锁", "relay1", "on_off", "1"}, {"取件提示音", "buzzer1", "beep", "1"}, {"柜门指示灯", "led1", "on_off", "1"}}, Else: []uxOut{{"寄存柜上锁", "relay1", "on_off", "0"}, {"提示音关闭", "buzzer1", "on_off", "0"}, {"指示灯灭", "led1", "on_off", "0"}}},
		},
	),

	// 22 ESP32-S3 人脸识别智能门锁
	courseUxTemplate("ux-course-esp32s3-face-doorlock", "端侧人脸识别智能门锁", "ESP32-S3", "ESP32-S3人脸门锁", "Face DoorLock",
		"ESP32-S3 端侧人脸识别智能门锁：人脸识别模组通过 UART1(GPIO17/GPIO18)输出匹配结果，TTP223 触摸按键(GPIO4)作为备用开锁，OLED(I2C0)显示识别/按键状态，UART0 上报日志；识别成功或按键确认后继电器(GPIO12)驱动门锁开锁、蜂鸣器(GPIO13)提示、指示灯(GPIO2)点亮；断网时仍可本地离线开锁。",
		[]uxComp{uxCourseFaceESP32("face1"), uxTouch("key1", "GPIO4"), uxRelay("relay1", "GPIO12"), uxBuzzer("buzzer1", "GPIO13"), uxLED("led1", "GPIO2")},
		[]uxRead{{"人脸匹配结果", "face1", "match", "face_id"}, {"触摸按键", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "face_id > 0 || key_state == 1", Then: []uxOut{{"门锁继电器开锁", "relay1", "on_off", "1"}, {"开锁提示音", "buzzer1", "beep", "1"}, {"开锁指示灯", "led1", "on_off", "1"}}, Else: []uxOut{{"门锁闭合", "relay1", "on_off", "0"}, {"提示音关闭", "buzzer1", "on_off", "0"}, {"指示灯灭", "led1", "on_off", "0"}}},
		},
	),

	// 23 分布式复杂波形采集与智能解析
	courseUxTemplate("ux-course-distributed-waveform-acquisition", "分布式波形信号采集与解析", "STM32F103C8T6", "分布式波形采集", "Waveform Node",
		"面向复杂波形的分布式信号采集与智能解析系统采集节点：STM32F103C8T6 用 KY-037 声音/振动模拟波形传感器(PA0 ADC1)采集波形幅值、槽型光耦(PA1)测量信号频率/转速、NTC(PA2)监测节点温度、INA219 采集供电电压/电流(I2C1 0x40)；OLED 显示波形幅值/频率/温度，USART1 上报，ESP-01S(USART3)把采集帧发送给分布式上位机做 FFT/特征解析；幅值、频率、温度或供电异常时继电器(PB0)切断负载并声光报警。",
		[]uxComp{uxSound("wave1", "PA0"), uxIRSlot("freq1", "PA1"), uxNTC("ntc1", "PA2"), uxINA219("ina1"), uxTouch("key1", "PA8"), uxCourseWirelessSerial("wifi1", "ESP-01S"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"波形幅值", "wave1", "sound", "wave_val"}, {"信号频率RPM", "freq1", "rpm", "freq_hz"}, {"节点温度", "ntc1", "temperature", "temp_c"}, {"供电电压mV", "ina1", "voltage", "vbus_mv"}, {"供电电流mA", "ina1", "current", "iout_ma"}, {"同步按键", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "wave_val > 2500 || freq_hz > 5000 || temp_c > 60 || vbus_mv > 24000 || iout_ma > 2000", Then: []uxOut{{"切断负载电源", "relay1", "on_off", "0"}, {"采集异常报警", "buzzer1", "on_off", "1"}, {"异常指示灯", "led1", "on_off", "1"}}, Else: []uxOut{{"节点供电正常", "relay1", "on_off", "1"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"指示灯灭", "led1", "on_off", "0"}}},
		},
	),

	// 24 Unity 智能仓储三维虚拟监控
	courseUxTemplate("ux-course-unity-warehouse-3d", "智能仓储三维虚拟监控", "STM32F103C8T6", "Unity仓储三维监控", "Unity Warehouse",
		"Unity 智能仓储三维虚拟监控系统的现场采集终端：STM32F103C8T6 用 DHT22 采集库房温湿度(PA0)、MQ-2 烟雾(PA1)、火焰传感器(PA2)、HC-SR501 人员活动(PB12)、BH1750 光照(I2C1)，ESP-01S(USART3 PB10/PB11)把仓储环境遥测帧上传给 Unity 三维监控画面实时映射；OLED 显示温度/湿度/烟雾，USART1 输出遥测；烟雾/火焰/高温时排风继电器(PB0)与消防联动继电器(PB1)动作、蜂鸣器(PB5)报警。",
		[]uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq2", "MQ-2", "PA1"), uxFlame("flame1", "PA2"), uxPIR("pir1", "PB12"), uxLux("lux1"), uxCourseWirelessSerial("wifi1", "ESP-01S"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"库房温度", "dht1", "temperature", "temp_c"}, {"库房湿度", "dht1", "humidity", "humi_pct"}, {"烟雾浓度", "mq2", "ppm", "smoke_ppm"}, {"火焰状态", "flame1", "state", "flame_state"}, {"人员活动", "pir1", "motion", "motion"}, {"光照度", "lux1", "lux", "lux_lx"}},
		[]uxRule{
			{Cond: "smoke_ppm > 300 || flame_state == 1 || temp_c > 45", Then: []uxOut{{"排风联动", "relay1", "on_off", "1"}, {"消防联动", "relay2", "on_off", "1"}, {"仓储报警", "buzzer1", "on_off", "1"}, {"报警灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"排风关闭", "relay1", "on_off", "0"}, {"消防联动关闭", "relay2", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"报警灯灭", "led1", "on_off", "0"}}},
		},
	),

	// 25 电子元器件参数检测
	courseUxTemplate("ux-course-component-parameter-tester", "电子元器件参数检测", "STM32F103C8T6", "元器件参数检测", "Component Tester",
		"STM32F103C8T6 电子元器件参数检测仪：INA219 测量被测件电压/电流/功率(I2C1 0x40)、NTC 监测测试座温度(PA0)、TTP223 启动测试按键(PA8)；PWM(PA6)输出测试激励信号、继电器(PB0)接入被测元器件；OLED 显示电压/电流/功率，USART1 上报；按键启动测试回路，过流或超温时自动断开继电器、封锁激励并声光报警(PB5/PC13)。",
		[]uxComp{uxINA219("ina1"), uxNTC("ntc1", "PA0"), uxTouch("key1", "PA8"), uxPWM("pwm1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"被测电压mV", "ina1", "voltage", "vdut_mv"}, {"被测电流mA", "ina1", "current", "idut_ma"}, {"被测功率mW", "ina1", "power", "pdut_mw"}, {"测试座温度", "ntc1", "temperature", "temp_c"}, {"测试按键", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "key_state == 1", Then: []uxOut{{"接入被测件", "relay1", "on_off", "1"}, {"输出测试激励", "pwm1", "duty", "80"}}, Else: []uxOut{{"断开被测件", "relay1", "on_off", "0"}, {"激励关闭", "pwm1", "duty", "0"}}},
			{Cond: "idut_ma > 2000 || temp_c > 65", Then: []uxOut{{"断开测试回路", "relay1", "on_off", "0"}, {"封锁激励", "pwm1", "duty", "0"}, {"过流过温报警", "buzzer1", "on_off", "1"}, {"报警灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}, {"报警灯灭", "led1", "on_off", "0"}}},
		},
	),

	// 26 四管 Buck-Boost 恒压恒流数控电源
	courseUxTemplate("ux-course-quad-buck-boost-cvcc", "恒压恒流数控电源", "STM32F103C8T6", "四管Buck-Boost数控电源", "BuckBoost PSU",
		"基于四管 Buck-Boost 拓扑的恒压恒流数控电源：STM32F103C8T6 通过 INA219 采集输出电压/电流/功率(I2C1 0x40)、NTC 监测功率级温度(PA0)、TTP223 按键(PA8)切换设定档位；PWM(PA6)驱动四管 Buck-Boost 功率级，继电器(PB0)控制输出使能，指示灯(PC13)指示恒流/故障状态；OLED 显示电压/电流/功率，USART1 上报；按输出电流/电压反馈实现恒压恒流切换，过压/过流/过温时切断输出并报警(PB5)。",
		[]uxComp{uxINA219("ina1"), uxNTC("ntc1", "PA0"), uxTouch("key1", "PA8"), uxPWM("pwm1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"输出功率档", "ina1", "voltage", "vout_mv"}, {"输出电流mA", "ina1", "current", "iout_ma"}, {"输出功率mW", "ina1", "power", "pout_mw"}, {"功率级温度", "ntc1", "temperature", "temp_c"}, {"档位按键", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "key_state == 1", Then: []uxOut{{"高设定档", "pwm1", "duty", "70"}}, Else: []uxOut{{"标准设定档", "pwm1", "duty", "45"}}},
			{Cond: "iout_ma > 3000 || vout_mv > 30000 || temp_c > 65", Then: []uxOut{{"切断电源输出", "relay1", "on_off", "0"}, {"封锁PWM", "pwm1", "duty", "0"}, {"恒流/故障指示", "led1", "on_off", "1"}, {"电源保护报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"输出使能", "relay1", "on_off", "1"}, {"恒流灯灭", "led1", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	),

	// 27 分布式充电间环境与安全监测
	courseUxTemplate("ux-course-distributed-charging-room", "分布式充电间环境与安全监测", "STM32F103C8T6", "充电间安全监测", "Charging Room",
		"STM32F103C8T6 分布式充电间环境与安全监测节点：DHT22 温湿度(PA0)、MQ-2 烟雾/可燃气(PA1)、MQ-135 异味(PA2)、火焰传感器(PA3)、NTC 电池/充电器温度(PA4)，ESP-01S(USART3 PB10/PB11)把节点数据上传到分布式监控主机；OLED 显示温度/湿度/烟雾，USART1 上报；烟雾、可燃气、火焰、高温或充电器超温时排风风扇(PA6)全速、排风继电器(PB0)开启、充电电源继电器(PB1)切断、声光报警(PB5/PC13)。",
		[]uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq2", "MQ-2", "PA1"), uxMQ("mq135", "MQ-135", "PA2"), uxFlame("flame1", "PA3"), uxNTC("ntc1", "PA4"), uxCourseWirelessSerial("wifi1", "ESP-01S"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"充电间温度", "dht1", "temperature", "temp_c"}, {"充电间湿度", "dht1", "humidity", "humi_pct"}, {"烟雾浓度", "mq2", "ppm", "smoke_ppm"}, {"异味浓度", "mq135", "ppm", "air_ppm"}, {"电池温度", "ntc1", "temperature", "temp2_c"}, {"火焰状态", "flame1", "state", "flame_state"}},
		[]uxRule{
			{Cond: "smoke_ppm > 300 || air_ppm > 600 || flame_state == 1 || temp_c > 45 || temp2_c > 60", Then: []uxOut{{"排风风扇全速", "fan1", "speed", "100"}, {"排风继电器", "relay1", "on_off", "1"}, {"切断充电电源", "relay2", "on_off", "0"}, {"安全报警", "buzzer1", "on_off", "1"}, {"报警灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"风扇待机", "fan1", "speed", "0"}, {"排风关闭", "relay1", "on_off", "0"}, {"充电电源正常", "relay2", "on_off", "1"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"报警灯灭", "led1", "on_off", "0"}}},
		},
	),

	// 28 FreeRTOS 消防面罩
	courseUxTemplate("ux-course-freertos-firefighter-mask", "单兵消防面罩环境与生命体征监测", "STM32F103C8T6", "消防面罩生命监测", "Fire Mask",
		"基于 FreeRTOS 任务架构的单兵消防面罩环境与生命体征监测（采集/显示/报警周期任务）：STM32F103C8T6 用 DHT22 监测面罩内温湿度(PA0)、MQ-135 检测烟雾毒气(PA1)、火焰传感器(PA2)、MAX30102 采集心率血氧(I2C1 0x57)、TTP223 紧急呼救键(PA8)；OLED 显示温度/湿度/毒气，USART1 上报；毒气、火焰、心率异常、血氧过低或高温时呼吸风扇(PA6)全速、报警继电器(PB0)动作、蜂鸣器(PB5)与呼救灯(PC13)报警。",
		[]uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxFlame("flame1", "PA2"), uxBiomed("bio1"), uxTouch("key1", "PA8"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"面罩温度", "dht1", "temperature", "temp_c"}, {"面罩湿度", "dht1", "humidity", "humi_pct"}, {"烟雾毒气", "mq1", "ppm", "air_ppm"}, {"火焰状态", "flame1", "state", "flame_state"}, {"心率BPM", "bio1", "heart_rate", "heart_rate"}, {"血氧饱和度", "bio1", "spo2", "spo2"}, {"呼救按键", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "air_ppm > 600 || flame_state == 1 || heart_rate > 130 || heart_rate < 50 || spo2 < 90 || temp_c > 50 || key_state == 1", Then: []uxOut{{"呼吸风扇全速", "fan1", "speed", "100"}, {"报警继电器", "relay1", "on_off", "1"}, {"声光报警", "buzzer1", "on_off", "1"}, {"呼救灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"呼吸风扇低速", "fan1", "speed", "30"}, {"报警继电器关闭", "relay1", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"呼救灯灭", "led1", "on_off", "0"}}},
		},
	),

	// 29 STM32 + FreeRTOS 农业智能检测控制
	courseUxTemplate("ux-course-freertos-agriculture", "农业智能检测控制", "STM32F103C8T6", "农业智能检测控制", "Agri Control",
		"基于 STM32 + FreeRTOS 任务架构的农业智能检测控制系统：DHT22 温湿度(PA0)、FC-28 土壤湿度(PA1)、BH1750 光照(I2C1)、SCD41 CO2(I2C1 0x62)、TTP223 手动补光/换气按键(PA8)；OLED 显示温度/湿度/土壤湿度，USART1 上报；低温加热(PA5/PA7)、高温或 CO2 偏高排风(PA6)、土壤干启动水泵(PB8)、湿度低开加湿器(PA4)、光照不足或按键点亮补光继电器(PB0)，异常蜂鸣器(PB5)报警。",
		[]uxComp{uxDHT("dht1", "DHT22", "PA0"), uxSoil("soil1", "PA1"), uxLux("lux1"), uxSCD41("co2_1"), uxTouch("key1", "PA8"), uxFan("fan1", "PA6"), uxHeater("heat1", "PA5", "PA7"), uxPump("pump1", "PB8"), uxHumidifier("humid1", "PA4"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		[]uxRead{{"农田温度", "dht1", "temperature", "temp_c"}, {"农田湿度", "dht1", "humidity", "humi_pct"}, {"土壤湿度", "soil1", "moisture", "soil_pct"}, {"光照度", "lux1", "lux", "lux_lx"}, {"CO2浓度", "co2_1", "co2", "co2_ppm"}, {"按键状态", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "temp_c < 20", Then: []uxOut{{"加热升温", "heat1", "high", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}}},
			{Cond: "temp_c > 32 || co2_ppm > 1000", Then: []uxOut{{"通风降温", "fan1", "speed", "80"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "soil_pct < 35", Then: []uxOut{{"水泵灌溉", "pump1", "speed", "70"}}, Else: []uxOut{{"水泵停止", "pump1", "speed", "0"}}},
			{Cond: "humi_pct < 55", Then: []uxOut{{"雾化加湿", "humid1", "speed", "70"}}, Else: []uxOut{{"加湿停止", "humid1", "speed", "0"}}},
			{Cond: "lux_lx < 200 || key_state == 1", Then: []uxOut{{"补光开启", "relay1", "on_off", "1"}}, Else: []uxOut{{"补光关闭", "relay1", "on_off", "0"}}},
			{Cond: "temp_c > 38 || co2_ppm > 1500", Then: []uxOut{{"环境报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	),

	// 30 Python Flask 纺织厂计件管理
	courseUxTemplate("ux-course-flask-textile-piecework", "纺织厂计件管理", "STM32F103C8T6", "Flask计件终端", "Textile Counter",
		"Python Flask 纺织厂计件管理系统的产线计数终端：STM32F103C8T6 用槽型光耦(PA0)统计布匹/工件计件脉冲、第二路槽型光耦(PA1)测量设备转速RPM，TTP223 换班确认键(PA8)、ESP-01S(USART3 PB10/PB11)把计件数与转速上传 Flask 服务器；OLED 显示计件数/转速/按键状态，USART1 上报；输送电机(PA6)正常运行，达到目标产量或超速时停止电机并由继电器(PB0)与蜂鸣器(PB5)提醒。",
		[]uxComp{uxIRSlot("count1", "PA0"), uxIRSlot("rpm1", "PA1"), uxTouch("key1", "PA8"), uxMotor("motor1", "PA6"), uxRelay("relay1", "PB0"), uxCourseWirelessSerial("wifi1", "ESP-01S"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"计件数量", "count1", "count", "piece_count"}, {"设备转速RPM", "rpm1", "rpm", "machine_rpm"}, {"换班按键", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "piece_count > 1000 || machine_rpm > 3000", Then: []uxOut{{"停止输送电机", "motor1", "brake", "1"}, {"产量/超速提醒继电器", "relay1", "on_off", "1"}, {"产量提醒音", "buzzer1", "on_off", "1"}, {"提醒指示", "led1", "on_off", "1"}}, Else: []uxOut{{"输送电机运行", "motor1", "forward", "50"}, {"提醒继电器关闭", "relay1", "on_off", "0"}, {"提醒音关闭", "buzzer1", "on_off", "0"}, {"指示灯灭", "led1", "on_off", "0"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"换班指示灯", "led1", "on_off", "1"}}},
		},
	),

	// 31 智能鞋柜除湿除臭
	courseUxTemplate("ux-course-shoe-cabinet-deodorize", "智能鞋柜除湿除臭控制", "STM32F103C8T6", "智能鞋柜除湿除臭", "Shoe Cabinet",
		"STM32F103C8T6 智能鞋柜除湿除臭：DHT22 检测柜内温湿度(PA0)、MQ-135 检测鞋柜异味(PA1)、HC-SR501 检测取放鞋活动(PB12)、TTP223 强制除臭按键(PA8)；OLED 显示温度/湿度/异味，USART1 上报；湿度过高或按键按下时 PTC 加热(PA5/PA7)除湿、风扇(PA6)循环、除臭/UV 继电器(PB0)启动、指示灯(PC13)点亮；异味超标或超温时风扇全速、蜂鸣器(PB5)报警。",
		[]uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxPIR("pir1", "PB12"), uxTouch("key1", "PA8"), uxHeater("heat1", "PA5", "PA7"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		[]uxRead{{"鞋柜温度", "dht1", "temperature", "temp_c"}, {"鞋柜湿度", "dht1", "humidity", "humi_pct"}, {"柜内异味", "mq1", "ppm", "air_ppm"}, {"取放鞋活动", "pir1", "motion", "motion"}, {"强制按键", "key1", "state", "key_state"}},
		[]uxRule{
			{Cond: "humi_pct > 65 || key_state == 1", Then: []uxOut{{"加热除湿", "heat1", "high", "1"}, {"循环风扇启动", "fan1", "speed", "80"}, {"除臭UV继电器", "relay1", "on_off", "1"}, {"工作指示灯", "led1", "on_off", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}, {"风扇停止", "fan1", "speed", "0"}, {"除臭关闭", "relay1", "on_off", "0"}, {"指示灯灭", "led1", "on_off", "0"}}},
			{Cond: "air_ppm > 600 || temp_c > 45", Then: []uxOut{{"异味排风全速", "fan1", "speed", "100"}, {"除臭加强", "relay1", "on_off", "1"}, {"异味/超温报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	),
}

func init() {
	if len(TemplateCategoryOrder) > 0 && TemplateCategoryOrder[len(TemplateCategoryOrder)-1] != TemplateCategoryExamples {
		TemplateCategoryOrder = append(TemplateCategoryOrder, TemplateCategoryExamples)
	}
	presetProjectTemplateMeta = append(presetProjectTemplateMeta, courseExampleTemplates...)
}
