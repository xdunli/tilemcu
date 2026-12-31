//go:build !js

package main

import "fmt"

// 22 个毕业设计 / 课程设计题目示例，全部由原生 TileMCU 积木搭建，
// 统一放在模板库的「示例库」分类中，可从新建工程对话框直接选择、生成代码、
// 编译并导出 Keil / ESP-IDF / STC 工程。

func exBluetooth(inst, bus, tx, rx string) uxComp {
	return uxComp{Key: inst, Label: "HC-05 蓝牙串口 (" + bus + " " + tx + "/" + rx + ")", Component: "ble_at", Instance: inst, Model: "HC-05", Bus: bus, Address: "-", Pin: "-", TX: tx, RX: rx}
}

var exampleLibraryUxSpecs = []uxSpec{
	// 01 智能路灯
	{
		ID: "ux-lib-smart-streetlight", Name: "智能路灯", Badge: "智能路灯", Chip: "STM32F103C8T6", Title: "Streetlight",
		Desc:  "STM32F103C8T6 智能路灯：BH1750 光照(I2C1 PB6/PB7)、HC-SR501 人体感应(PA0)、INA219 采集路灯母线电压电流(I2C1 0x40)；PWM 调光路灯(PA6 TIM3)、主电源继电器(PB0)、蜂鸣器(PB5)、状态灯(PC13)；OLED 显示光照/人体/电压，USART1 上报；天黑有人全亮、天黑无人半亮节能、白天关灯，过压或过流自动切断并报警。",
		Comps: []uxComp{uxLux("lux1"), uxPIR("pir1", "PA0"), uxINA219("ina1"), uxPWM("lamp1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"环境照度Lux", "lux1", "lux", "lux_lx"}, {"人体感应", "pir1", "motion", "motion"}, {"母线电压mV", "ina1", "voltage", "vbus_mv"}, {"母线电流mA", "ina1", "current", "iout_ma"}},
		Rules: []uxRule{
			{Cond: "lux_lx < 50 && motion == 1", Then: []uxOut{{"天黑有人全功率亮灯", "lamp1", "duty", "100"}, {"路灯电源接通", "relay1", "on_off", "1"}, {"告警灯灭", "buzzer1", "on_off", "0"}}, Else: []uxOut{{"天黑无人半功率节能", "lamp1", "duty", "35"}, {"路灯电源接通", "relay1", "on_off", "1"}}},
			{Cond: "lux_lx >= 50", Then: []uxOut{{"白天关灯", "lamp1", "duty", "0"}, {"路灯电源断开", "relay1", "on_off", "0"}}},
			{Cond: "vbus_mv > 26000 || iout_ma > 3000", Then: []uxOut{{"过压过流切灯", "lamp1", "duty", "0"}, {"电源保护断开", "relay1", "on_off", "0"}, {"故障蜂鸣报警", "buzzer1", "on_off", "1"}, {"故障灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"蜂鸣关闭", "buzzer1", "on_off", "0"}, {"故障灯灭", "led1", "on_off", "0"}}},
		},
	},

	// 02 NXP 分布式电池管理
	{
		ID: "ux-lib-nxp-distributed-bms", Name: "分布式电池管理", Badge: "NXP分布式BMS", Chip: "K32L2A41VLH1A", Title: "NXP BMS",
		Desc:  "NXP Kinetis K32L2A41VLH1A(Cortex-M0+) 分布式电池管理节点：INA219 采集总电压/电流/功率(I2C1 0x40)、ADS1115 采集电芯电压(I2C1 0x48)、NTC 监测电池温度(PA0)；充电继电器(PA6)、放电继电器(PA7)、被动均衡继电器(PB0)、蜂鸣器(PB5)、状态灯(PC13)，ESP-01S 无线串口(USART2 PA2/PA3) 向主控/云平台上报 BMS_OK/BMS_FAULT；OLED 显示总压/电流/电芯电压，USART1 上报；过充、过放、过流、过温保护切断充放电并报警。",
		Comps: []uxComp{uxINA219("ina1"), uxDACADC("adc1"), uxNTC("ntc1", "PA0"), uxRelay("charge1", "PA6"), uxRelay("discharge1", "PA7"), uxRelay("balance1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13"), uxWirelessBus("node1", "USART2", "PA2", "PA3")},
		Reads: []uxRead{{"电池总压mV", "ina1", "voltage", "vbus_mv"}, {"充放电电流mA", "ina1", "current", "iout_ma"}, {"单节电芯电压", "adc1", "voltage", "cell_mv"}, {"电池温度", "ntc1", "temperature", "temp_c"}},
		Rules: []uxRule{
			{Cond: "vbus_mv > 16800 || vbus_mv < 9600 || iout_ma > 5000 || temp_c > 45 || cell_mv > 3650", Then: []uxOut{{"切断充电", "charge1", "on_off", "0"}, {"切断放电", "discharge1", "on_off", "0"}, {"故障报警", "buzzer1", "on_off", "1"}, {"故障灯亮", "led1", "on_off", "1"}, {"上报故障", "node1", "value", "BMS_FAULT"}}, Else: []uxOut{{"充电恢复", "charge1", "on_off", "1"}, {"放电恢复", "discharge1", "on_off", "1"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"状态灯灭", "led1", "on_off", "0"}, {"上报正常", "node1", "value", "BMS_OK"}}},
			{Cond: "cell_mv > 3600 && temp_c <= 45", Then: []uxOut{{"开启被动均衡", "balance1", "on_off", "1"}}, Else: []uxOut{{"关闭被动均衡", "balance1", "on_off", "0"}}},
		},
	},

	// 03 物联网通用工业网关
	{
		ID: "ux-lib-industrial-gateway", Name: "物联网通用工业网关", Badge: "工业物联网网关", Chip: "STM32F103C8T6", Title: "IoT Gateway",
		Desc:  "STM32F103C8T6 物联网通用工业网关：DHT22 温湿度(PA0)、MQ-135 空气质量(PA1)、INA219 采集供电电压电流(I2C1 0x40)，ESP-01S 无线串口(USART2 PA2/PA3) 汇聚上报现场数据；继电器(PB0) 控制柜内散热/除湿，蜂鸣器(PB5)、状态灯(PC13)；OLED 显示温度/湿度/空气质量，USART1 本地调试上报；越限时继电器动作、声光报警并上报 GW_ALARM，正常周期上报 GW_ONLINE。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxINA219("ina1"), uxWireless("wifi1"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"现场温度", "dht1", "temperature", "temp_c"}, {"现场湿度", "dht1", "humidity", "humi_pct"}, {"空气质量", "mq1", "ppm", "air_ppm"}, {"母线电压mV", "ina1", "voltage", "vbus_mv"}, {"负载电流mA", "ina1", "current", "iout_ma"}},
		Rules: []uxRule{
			{Cond: "temp_c > 45 || humi_pct > 85 || air_ppm > 600 || iout_ma > 3000 || vbus_mv > 26000", Then: []uxOut{{"柜内散热除湿启动", "relay1", "on_off", "1"}, {"网关告警蜂鸣", "buzzer1", "on_off", "1"}, {"告警灯亮", "led1", "on_off", "1"}, {"上报告警", "wifi1", "value", "GW_ALARM"}}, Else: []uxOut{{"散热除湿关闭", "relay1", "on_off", "0"}, {"蜂鸣关闭", "buzzer1", "on_off", "0"}, {"告警灯灭", "led1", "on_off", "0"}, {"上报在线", "wifi1", "value", "GW_ONLINE"}}},
		},
	},

	// 04 智能充电桩计费
	{
		ID: "ux-lib-smart-charging-pile", Name: "智能充电桩计费", Badge: "充电桩计费", Chip: "STM32F103C8T6", Title: "Charge Pile",
		Desc:  "STM32F103C8T6 智能充电桩：MFRC522 RFID 刷卡计费(SPI1 CS PA4)、INA219 采集充电电压/电流/功率(I2C1 0x40)、NTC 监测充电枪温度(PA0)；主接触器继电器(PB0)、蜂鸣器(PB5)、状态灯(PC13)，ESP-01S 无线串口(USART2 PA2/PA3) 上报充电订单/状态；OLED 显示卡号/电压/电流，USART1 上报；有效刷卡且电压电流温度正常时闭合并开始计费充电，过温、过流、过压立即切断接触器并声光报警。",
		Comps: []uxComp{uxRFID("rfid1", "PA4"), uxINA219("ina1"), uxNTC("ntc1", "PA0"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13"), uxWireless("wifi1")},
		Reads: []uxRead{{"刷卡卡号", "rfid1", "uid", "card_id"}, {"充电电压mV", "ina1", "voltage", "vbus_mv"}, {"充电电流mA", "ina1", "current", "iout_ma"}, {"充电枪温度", "ntc1", "temperature", "temp_c"}},
		Rules: []uxRule{
			{Cond: "card_id > 0 && temp_c < 60 && iout_ma < 10000 && vbus_mv > 5000", Then: []uxOut{{"接触器闭合开始充电", "relay1", "on_off", "1"}, {"充电状态灯亮", "led1", "on_off", "1"}, {"计费提示音", "buzzer1", "beep", "80"}, {"上报充电开始", "wifi1", "value", "CHARGE_ON"}}, Else: []uxOut{{"接触器断开待机", "relay1", "on_off", "0"}, {"状态灯灭", "led1", "on_off", "0"}, {"上报充电空闲", "wifi1", "value", "CHARGE_IDLE"}}},
			{Cond: "temp_c > 60 || iout_ma > 10000 || vbus_mv > 26000", Then: []uxOut{{"故障切断接触器", "relay1", "on_off", "0"}, {"故障声光报警", "buzzer1", "on_off", "1"}, {"故障灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},

	// 05 智能饮水机
	{
		ID: "ux-lib-smart-water-dispenser", Name: "饮水机控制", Badge: "智能饮水机", Chip: "STM32F103C8T6", Title: "Water Dispenser",
		Desc:  "STM32F103C8T6 智能饮水机：DHT22 环境温湿度(PA0)、DS18B20 热水温度(PA1)、水位传感器(PA2 ADC1)、TTP223 取水触摸键(PA8)；加热继电器(PB0)、水泵继电器(PB1)、状态灯(PC13)、蜂鸣器(PB5)；OLED 显示环境温度/热水温度/水位，USART1 上报；水位充足且水温低于 90℃ 自动加热，达到 90℃ 停止，缺水或超温切断加热并报警，按键且水位/水温安全时启泵出水。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxDS18("ds1", "PA1"), uxLevel("lvl1", "PA2"), uxTouch("key1", "PA8"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"环境温度", "dht1", "temperature", "temp_c"}, {"热水温度", "ds1", "temperature", "water_temp"}, {"水箱水位%", "lvl1", "percent", "water_pct"}, {"取水按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "water_pct >= 20 && water_temp < 90", Then: []uxOut{{"启动加热", "relay1", "on_off", "1"}}},
			{Cond: "water_pct < 20 || water_temp >= 90", Then: []uxOut{{"停止加热防干烧", "relay1", "on_off", "0"}}},
			{Cond: "water_pct < 20 || water_temp > 95", Then: []uxOut{{"蜂鸣器报警", "buzzer1", "on_off", "1"}, {"报警灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"蜂鸣关闭", "buzzer1", "on_off", "0"}, {"报警灯灭", "led1", "on_off", "0"}}},
			{Cond: "key_state == 1 && water_pct >= 20 && water_temp < 95", Then: []uxOut{{"启动水泵出水", "relay2", "on_off", "1"}}, Else: []uxOut{{"关闭水泵", "relay2", "on_off", "0"}}},
		},
	},

	// 06 化学实验室安全监控
	{
		ID: "ux-lib-chemical-lab-safety", Name: "化学实验室安全监控", Badge: "化学实验室安全", Chip: "STM32F103C8T6", Title: "Lab Safety",
		Desc:  "STM32F103C8T6 化学实验室安全监控：DHT22 温湿度(PA0)、MQ-135 有毒气体(PA1)、MQ-2 可燃气(PA2)、火焰传感器(PA3)、液位/泄漏传感器(PA4 ADC1)；排风风扇(PA6 PWM)、排风继电器(PB0)、总电源切断继电器(PB1)、蜂鸣器(PB5)、告警灯(PC13)；OLED 显示温度/有毒气体/可燃气，USART1 上报；可燃/有毒/火焰/超温联动排风与声光报警，漏水/泄漏超限立即切断总电源。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq135", "MQ-135", "PA1"), uxMQ("mq2", "MQ-2", "PA2"), uxFlame("flame1", "PA3"), uxLevel("lvl1", "PA4"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"实验室温度", "dht1", "temperature", "temp_c"}, {"有毒气体ppm", "mq135", "ppm", "air_ppm"}, {"可燃气ppm", "mq2", "ppm", "smoke_ppm"}, {"火焰状态", "flame1", "state", "flame_state"}, {"泄漏液位%", "lvl1", "percent", "water_pct"}},
		Rules: []uxRule{
			{Cond: "smoke_ppm > 300 || air_ppm > 600 || flame_state == 1 || temp_c > 45", Then: []uxOut{{"排风换气全速", "fan1", "speed", "100"}, {"排风继电器启动", "relay1", "on_off", "1"}, {"声光报警", "buzzer1", "on_off", "1"}, {"报警灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"排风停止", "fan1", "speed", "0"}, {"排风继电器关闭", "relay1", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"报警灯灭", "led1", "on_off", "0"}}},
			{Cond: "water_pct > 80", Then: []uxOut{{"泄漏切断总电源", "relay2", "on_off", "0"}, {"泄漏报警", "buzzer1", "on_off", "1"}, {"泄漏灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"总电源正常供电", "relay2", "on_off", "1"}}},
		},
	},

	// 07 FreeRTOS + 阿里云智能植物养护
	{
		ID: "ux-lib-freertos-aliyun-plant", Name: "智能植物养护", Badge: "FreeRTOS植物养护", Chip: "STM32F103C8T6", Title: "Plant Care",
		Desc:  "基于 FreeRTOS 多任务与阿里云物联网平台的 STM32F103C8T6 智能植物养护系统：FC-28 土壤湿度(PA0)、DHT22 空气温湿度(PA1)、BH1750 光照(I2C1 PB6/PB7)、水位传感器(PA5 ADC1)；水泵(PB8)、雾化加湿器(PA4)、风扇(PA6)、补光继电器(PB0)、蜂鸣器(PB5)，ESP-01S 无线串口(USART2 PA2/PA3) 周期上报阿里云物模型遥测；OLED 显示温度/湿度/土壤湿度，USART1 上报；土壤干且水箱有水自动浇水，低湿加湿，高温高湿通风，弱光补光，缺水/超温/高湿告警上报。",
		Comps: []uxComp{uxSoil("soil1", "PA0"), uxDHT("dht1", "DHT22", "PA1"), uxLux("lux1"), uxLevel("lvl1", "PA5"), uxPump("pump1", "PB8"), uxHumidifier("humid1", "PA4"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxWireless("wifi1")},
		Reads: []uxRead{{"空气温度", "dht1", "temperature", "temp_c"}, {"空气湿度", "dht1", "humidity", "humi_pct"}, {"土壤湿度", "soil1", "moisture", "soil_moisture"}, {"光照Lux", "lux1", "lux", "lux_lx"}, {"水箱水位", "lvl1", "percent", "water_pct"}},
		Rules: []uxRule{
			{Cond: "soil_moisture < 35 && water_pct > 20", Then: []uxOut{{"自动浇水", "pump1", "speed", "70"}}, Else: []uxOut{{"停止浇水", "pump1", "speed", "0"}}},
			{Cond: "humi_pct < 50", Then: []uxOut{{"雾化加湿", "humid1", "speed", "70"}}, Else: []uxOut{{"加湿关闭", "humid1", "speed", "0"}}},
			{Cond: "temp_c > 30 || humi_pct > 85", Then: []uxOut{{"通风降温除湿", "fan1", "speed", "80"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "lux_lx < 300", Then: []uxOut{{"开启植物补光", "relay1", "on_off", "1"}}, Else: []uxOut{{"关闭补光", "relay1", "on_off", "0"}}},
			{Cond: "water_pct < 20 || temp_c > 40 || humi_pct > 95", Then: []uxOut{{"养护异常报警", "buzzer1", "on_off", "1"}, {"上报阿里云告警", "wifi1", "value", "PLANT_ALARM"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}, {"上报阿里云遥测", "wifi1", "value", "PLANT_TELEMETRY"}}},
		},
	},

	// 08 智能温控
	{
		ID: "ux-lib-smart-thermostat", Name: "智能温控", Badge: "智能温控", Chip: "STM32F103C8T6", Title: "Thermostat",
		Desc:  "STM32F103C8T6 智能温控系统：DS18B20 主温度(PA0)、NTC 10K 冗余温度(PA1 ADC1)；加热模块(PA5/PA7 双档)、散热风扇(PA6 PWM)、总电源继电器(PB0)、蜂鸣器(PB5)、状态灯(PC13)；OLED 显示主温度/NTC温度，USART1 上报；低于 20℃ 高档加热，20~30℃ 停止加热，高于 30℃ 风扇 50% 散热，高于 40℃ 或 NTC>60℃ 风扇全速并声光报警。",
		Comps: []uxComp{uxDS18("ds1", "PA0"), uxNTC("ntc1", "PA1"), uxHeater("heat1", "PA5", "PA7"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"主温度", "ds1", "temperature", "temp_c"}, {"NTC温度", "ntc1", "temperature", "ntc_c"}},
		Rules: []uxRule{
			{Cond: "temp_c < 20", Then: []uxOut{{"高档加热", "heat1", "high", "1"}, {"风扇停止", "fan1", "speed", "0"}, {"总电源接通", "relay1", "on_off", "1"}}},
			{Cond: "temp_c >= 20 && temp_c <= 30", Then: []uxOut{{"停止加热", "heat1", "off", "0"}, {"风扇停止", "fan1", "speed", "0"}, {"总电源接通", "relay1", "on_off", "1"}}},
			{Cond: "temp_c > 30", Then: []uxOut{{"停止加热", "heat1", "off", "0"}, {"风扇50%散热", "fan1", "speed", "50"}}},
			{Cond: "temp_c > 40 || ntc_c > 60", Then: []uxOut{{"风扇全速散热", "fan1", "speed", "100"}, {"超温报警", "buzzer1", "on_off", "1"}, {"超温指示灯亮", "led1", "on_off", "1"}}},
			{Cond: "temp_c <= 40 && ntc_c <= 60", Then: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}, {"超温指示灯灭", "led1", "on_off", "0"}}},
		},
	},

	// 09 人体健康监测手环
	{
		ID: "ux-lib-health-bracelet", Name: "人体健康监测手环", Badge: "健康监测手环", Chip: "STM32F103C8T6", Title: "Health Band",
		Desc:  "STM32F103C8T6 人体健康监测手环：MAX30102 心率血氧(I2C1 0x57)、MPU6050 姿态跌倒检测(I2C1 0x68)、DS18B20 皮温(PA0)、TTP223 SOS 按键(PA8)；振动电机(PA6)、蜂鸣器(PB5)、状态灯(PC13)，ESP-01S 无线串口(USART2 PA2/PA3) 向家人/平台上报；OLED 显示心率/血氧/俯仰角，USART1 上报；心率异常、血氧偏低、跌倒倾角或 SOS 按键立即振动、蜂鸣、亮灯并上报 HEALTH_SOS。",
		Comps: []uxComp{uxBiomed("bio1"), uxIMU("imu1"), uxDS18("ds1", "PA0"), uxTouch("key1", "PA8"), uxMotor("motor1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13"), uxWireless("wifi1")},
		Reads: []uxRead{{"心率BPM", "bio1", "heart_rate", "heart_rate"}, {"血氧SpO2", "bio1", "spo2", "spo2"}, {"俯仰角", "imu1", "pitch", "pitch"}, {"皮温", "ds1", "temperature", "temp_c"}, {"SOS按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "heart_rate > 120 || heart_rate < 50 || spo2 < 90 || pitch > 60 || temp_c > 38 || key_state == 1", Then: []uxOut{{"振动马达提醒", "motor1", "forward", "60"}, {"蜂鸣器报警", "buzzer1", "on_off", "1"}, {"报警灯亮", "led1", "on_off", "1"}, {"上报求助", "wifi1", "value", "HEALTH_SOS"}}, Else: []uxOut{{"振动停止", "motor1", "stop", "1"}, {"蜂鸣关闭", "buzzer1", "on_off", "0"}, {"报警灯灭", "led1", "on_off", "0"}, {"上报正常", "wifi1", "value", "HEALTH_OK"}}},
		},
	},

	// 10 蓝牙室内环境监控
	{
		ID: "ux-lib-bt-indoor-env", Name: "室内环境监控", Badge: "蓝牙室内环境", Chip: "STM32F103C8T6", Title: "Indoor Env",
		Desc:  "STM32F103C8T6 蓝牙室内环境监控：DHT22 温湿度(PA0)、BME680 环境多合一(I2C1 0x77)、MQ-135 空气质量(PA1)、BH1750 光照(I2C1 0x23)，HC-05 蓝牙串口(USART2 PA2/PA3) 供手机 APP 读取状态；风扇(PA6 PWM)、雾化加湿器(PA4)、新风继电器(PB0)、蜂鸣器(PB5)、指示灯(PC13)；OLED 显示温度/湿度/空气质量，USART1 上报；高温或空气差联动通风报警，低湿自动加湿，高湿加强排风，暗光点亮夜灯。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxBME680("bme1"), uxMQ("mq1", "MQ-135", "PA1"), uxLux("lux1"), exBluetooth("bt1", "USART2", "PA2", "PA3"), uxFan("fan1", "PA6"), uxHumidifier("humid1", "PA4"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"室内温度", "dht1", "temperature", "temp_c"}, {"室内湿度", "dht1", "humidity", "humi_pct"}, {"空气质量", "mq1", "ppm", "air_ppm"}, {"光照Lux", "lux1", "lux", "lux_lx"}},
		Rules: []uxRule{
			{Cond: "temp_c > 28 || air_ppm > 600", Then: []uxOut{{"风扇通风", "fan1", "speed", "80"}, {"新风继电器启动", "relay1", "on_off", "1"}, {"环境报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"风扇待机", "fan1", "speed", "0"}, {"新风继电器关闭", "relay1", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "humi_pct < 45", Then: []uxOut{{"低湿加湿", "humid1", "speed", "70"}}, Else: []uxOut{{"停止加湿", "humid1", "speed", "0"}}},
			{Cond: "humi_pct > 80", Then: []uxOut{{"高湿全速排风", "fan1", "speed", "100"}, {"高湿蜂鸣报警", "buzzer1", "on_off", "1"}}},
			{Cond: "lux_lx < 50", Then: []uxOut{{"暗光夜灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"夜灯灭", "led1", "on_off", "0"}}},
		},
	},

	// 11 小型藻类培养水体测控
	{
		ID: "ux-lib-algae-water-control", Name: "小型藻类培养水体测控装置", Badge: "藻类水体测控", Chip: "STM32F103C8T6", Title: "Algae Control",
		Desc:  "STM32F103C8T6 小型藻类培养水体测控装置：DS18B20 水温(PA0)、PH-4502C pH(PA1)、TS-300B 浊度(PA2 ADC1)、SEN0237 溶解氧(PA4 ADC1)、BH1750 光照(I2C1)、水位(PA5 ADC1)；循环水泵(PB8)、PWM 生长灯(PA6)、增氧泵继电器(PB0)、换水电磁阀继电器(PB1)、散热风扇(PA7)、蜂鸣器(PB5)、告警灯(PC13)，ESP-01S 无线串口(USART3 PB10/PB11) 上报水质遥测；OLED 显示水温/pH/浊度，USART1 上报；水温过高散热，溶氧低增氧，pH/浊度/水位异常换水报警，弱光补光，有水时循环。",
		Comps: []uxComp{uxDS18("ds1", "PA0"), uxPH("ph1", "PA1"), uxTurbidity("turb1", "PA2"), uxDO("do1", "PA4"), uxLux("lux1"), uxLevel("lvl1", "PA5"), uxPump("pump1", "PB8"), uxPWM("pwm1", "PA6"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxFan("fan1", "PA7"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13"), uxWirelessBus("wifi1", "USART3", "PB10", "PB11")},
		Reads: []uxRead{{"水温", "ds1", "temperature", "temp_c"}, {"pH值", "ph1", "ph", "ph_val"}, {"浊度NTU", "turb1", "ntu", "turb_ntu"}, {"溶解氧", "do1", "do", "do_mg"}, {"光照Lux", "lux1", "lux", "lux_lx"}, {"水位%", "lvl1", "percent", "water_pct"}},
		Rules: []uxRule{
			{Cond: "temp_c > 30", Then: []uxOut{{"水温过高散热", "fan1", "speed", "100"}, {"高温指示灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}, {"高温指示灯灭", "led1", "on_off", "0"}}},
			{Cond: "do_mg < 500", Then: []uxOut{{"开启增氧泵", "relay1", "on_off", "1"}, {"低氧蜂鸣报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"增氧泵关闭", "relay1", "on_off", "0"}, {"低氧报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "ph_val < 650 || ph_val > 850 || turb_ntu > 1500 || water_pct < 20", Then: []uxOut{{"开启换水调质", "relay2", "on_off", "1"}, {"上报水质告警", "wifi1", "value", "ALGAE_ALERT"}}, Else: []uxOut{{"换水关闭", "relay2", "on_off", "0"}, {"上报水质正常", "wifi1", "value", "ALGAE_OK"}}},
			{Cond: "lux_lx < 2000", Then: []uxOut{{"生长灯强补光", "pwm1", "duty", "80"}}, Else: []uxOut{{"生长灯低亮", "pwm1", "duty", "35"}}},
			{Cond: "water_pct > 25", Then: []uxOut{{"循环水泵运行", "pump1", "speed", "60"}}, Else: []uxOut{{"缺水停止循环泵", "pump1", "speed", "0"}}},
		},
	},

	// 12 中草药存储环境监测
	{
		ID: "ux-lib-herb-storage-env", Name: "中草药存储环境监测", Badge: "中草药存储监测", Chip: "STM32F103C8T6", Title: "Herb Storage",
		Desc:  "STM32F103C8T6 中草药存储环境监测：DHT22 温湿度(PA0)、MQ-135 异味(PA1)、MQ-2 烟雾/可燃气(PA2)、SCD41 CO2/TVOC(I2C1 0x62)、BH1750 光照(I2C1 0x23)；除湿风扇(PA6)、除湿/加热继电器(PB0)、告警继电器(PB1)、蜂鸣器(PB5)、告警灯(PC13)，ESP-01S 无线串口(USART3 PB10/PB11) 上报仓储环境；OLED 显示温度/湿度/CO2/异味，USART1 上报；湿度高自动除湿通风，温度过高/过低、CO2/异味/烟雾越限联动告警并上报 HERB_ALERT。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq135", "MQ-135", "PA1"), uxMQ("mq2", "MQ-2", "PA2"), uxSCD41("co2_1"), uxLux("lux1"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13"), uxWirelessBus("wifi1", "USART3", "PB10", "PB11")},
		Reads: []uxRead{{"仓储温度", "dht1", "temperature", "temp_c"}, {"仓储湿度", "dht1", "humidity", "humi_pct"}, {"CO2浓度", "co2_1", "co2", "co2_ppm"}, {"异味浓度", "mq135", "ppm", "air_ppm"}, {"烟雾/可燃气", "mq2", "ppm", "smoke_ppm"}, {"光照Lux", "lux1", "lux", "lux_lx"}},
		Rules: []uxRule{
			{Cond: "humi_pct > 65", Then: []uxOut{{"除湿通风启动", "fan1", "speed", "100"}, {"除湿继电器开启", "relay1", "on_off", "1"}, {"除湿指示灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"除湿风机关闭", "fan1", "speed", "0"}, {"除湿继电器关闭", "relay1", "on_off", "0"}, {"除湿指示灯灭", "led1", "on_off", "0"}}},
			{Cond: "temp_c > 30 || temp_c < 5 || co2_ppm > 1200 || air_ppm > 600 || smoke_ppm > 300", Then: []uxOut{{"仓储告警继电器吸合", "relay2", "on_off", "1"}, {"声光报警", "buzzer1", "on_off", "1"}, {"告警灯亮", "led1", "on_off", "1"}, {"上报仓储告警", "wifi1", "value", "HERB_ALERT"}}, Else: []uxOut{{"告警继电器释放", "relay2", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"上报仓储正常", "wifi1", "value", "HERB_OK"}}},
		},
	},

	// 13 蓝牙语音智能小车
	{
		ID: "ux-lib-bt-voice-smart-car", Name: "蓝牙语音智能小车", Badge: "蓝牙语音小车", Chip: "STM32F103C8T6", Title: "Voice BT Car",
		Desc:  "STM32F103C8T6 蓝牙语音智能小车：SU-03T 离线语音模块(USART2 PA2/PA3)、HC-05 蓝牙串口(USART3 PB10/PB11)、HC-SR04 前方测距(PA0)、TCRT5000 低矮障碍(PA1)、MPU6050 姿态(I2C1 0x68)；L298N 双路电机(PA6/PA7 PWM)、蜂鸣器(PB5)、车灯(PC13)；OLED 显示距离/障碍/倾角，USART1 上报；前方小于 30cm、检测到低矮障碍或倾角超过 45° 立即停车并声光报警，安全时双电机前进。",
		Comps: []uxComp{uxMotor("m1", "PA6"), uxMotor("m2", "PA7"), uxUltrasonic("us1", "PA0"), uxIRTrack("ir1", "PA1"), uxIMU("imu1"), uxVoice("voice1"), exBluetooth("bt1", "USART3", "PB10", "PB11"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"前方距离cm", "us1", "distance", "dist_cm"}, {"低矮障碍", "ir1", "state", "low_state"}, {"车身俯仰角", "imu1", "pitch", "pitch"}},
		Rules: []uxRule{
			{Cond: "(dist_cm > 0 && dist_cm < 30) || low_state == 1 || pitch > 45", Then: []uxOut{{"左轮停车", "m1", "stop", "1"}, {"右轮停车", "m2", "stop", "1"}, {"避障蜂鸣报警", "buzzer1", "on_off", "1"}, {"车灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"左轮前进", "m1", "forward", "60"}, {"右轮前进", "m2", "forward", "60"}, {"蜂鸣关闭", "buzzer1", "on_off", "0"}, {"车灯灭", "led1", "on_off", "0"}}},
		},
	},

	// 14 智能老人监护
	{
		ID: "ux-lib-elderly-care", Name: "智能老人监护", Badge: "智能老人监护", Chip: "STM32F103C8T6", Title: "Elderly Care",
		Desc:  "STM32F103C8T6 智能老人监护：MAX30102 心率血氧(I2C1 0x57)、MPU6050 跌倒检测(I2C1 0x68)、HC-SR501 活动感应(PB12)、DHT22 室温湿度(PA0)、TTP223 紧急SOS按键(PA8)；紧急呼叫继电器(PB0)、温控继电器(PB1)、风扇(PA6)、蜂鸣器(PB5)、告警灯(PC13)，ESP-01S 无线串口(USART3 PB10/PB11) 向家人/养老平台上报；OLED 显示心率/血氧/倾角，USART1 上报；心率异常、血氧低、跌倒或 SOS 立即吸合呼叫继电器、声光报警并上报 CARE_SOS，室温异常启动温控设备。",
		Comps: []uxComp{uxBiomed("bio1"), uxIMU("imu1"), uxPIR("pir1", "PB12"), uxDHT("dht1", "DHT22", "PA0"), uxTouch("key1", "PA8"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13"), uxWirelessBus("wifi1", "USART3", "PB10", "PB11")},
		Reads: []uxRead{{"心率BPM", "bio1", "heart_rate", "heart_rate"}, {"血氧SpO2", "bio1", "spo2", "spo2"}, {"俯仰角", "imu1", "pitch", "pitch"}, {"老人活动", "pir1", "motion", "motion"}, {"室内温度", "dht1", "temperature", "temp_c"}, {"SOS按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "heart_rate > 120 || heart_rate < 50 || spo2 < 90 || pitch > 60 || key_state == 1", Then: []uxOut{{"吸合紧急呼叫继电器", "relay1", "on_off", "1"}, {"声光报警", "buzzer1", "on_off", "1"}, {"告警灯亮", "led1", "on_off", "1"}, {"上报紧急求助", "wifi1", "value", "CARE_SOS"}}, Else: []uxOut{{"呼叫继电器释放", "relay1", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"告警灯灭", "led1", "on_off", "0"}, {"上报监护正常", "wifi1", "value", "CARE_OK"}}},
			{Cond: "temp_c > 32 || temp_c < 16", Then: []uxOut{{"启动温控设备", "relay2", "on_off", "1"}, {"风扇辅助散热", "fan1", "speed", "70"}}, Else: []uxOut{{"温控设备关闭", "relay2", "on_off", "0"}, {"风扇停止", "fan1", "speed", "0"}}},
		},
	},

	// 15 智能药盒
	{
		ID: "ux-lib-smart-pill-box", Name: "智能药盒", Badge: "智能药盒", Chip: "STM32F103C8T6", Title: "Pill Box",
		Desc:  "STM32F103C8T6 智能药盒：DS3231 RTC 实时时钟(I2C1 0x68) 提供服药定时基准、HX711 称重(PA0/PA1) 检测余药量、A3144 霍尔门磁(PB13) 检测盒盖开合、TTP223 服药确认键(PA8)；SG90 舵机开分药仓(PA6)、蜂鸣器(PB5)、状态灯(PC13)，ESP-01S 无线串口(USART3 PB10/PB11) 向家人/平台上报服药记录；OLED 显示余药重量/盒盖状态/确认键，USART1 上报；按键或开盖触发舵机分药并提示，余药不足 20g 报警并上报 PILL_LOW。",
		Comps: []uxComp{uxRTC("rtc1"), uxWeight("hx1", "PA0", "PA1"), uxHall("door1", "PB13"), uxTouch("key1", "PA8"), uxServo("servo1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13"), uxWirelessBus("wifi1", "USART3", "PB10", "PB11")},
		Reads: []uxRead{{"盒内余药重量g", "hx1", "weight", "weight_g"}, {"盒盖门磁状态", "door1", "state", "door_state"}, {"服药确认按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "key_state == 1 || door_state == 1", Then: []uxOut{{"舵机打开分药仓", "servo1", "angle", "90"}, {"服药提示音", "buzzer1", "beep", "80"}, {"状态灯亮", "led1", "on_off", "1"}, {"上报服药记录", "wifi1", "value", "PILL_TAKE"}}, Else: []uxOut{{"舵机复位关闭药仓", "servo1", "angle", "0"}, {"状态灯灭", "led1", "on_off", "0"}}},
			{Cond: "weight_g < 20", Then: []uxOut{{"余药不足声光报警", "buzzer1", "on_off", "1"}, {"缺药灯亮", "led1", "on_off", "1"}, {"上报缺药提醒", "wifi1", "value", "PILL_LOW"}}},
		},
	},

	// 16 蓝牙智能倒车雷达
	{
		ID: "ux-lib-bt-reverse-radar", Name: "蓝牙智能倒车雷达", Badge: "蓝牙倒车雷达", Chip: "STM32F103C8T6", Title: "Reverse Radar",
		Desc:  "STM32F103C8T6 蓝牙智能倒车雷达：双路 HC-SR04 后方/侧后方测距(PA0/PA1)、槽型光耦车轮测速(PA2)、HC-05 蓝牙串口(USART3 PB10/PB11) 连接手机显示倒车距离；倒车灯/刹车继电器(PB0)、PWM 警示灯条(PA6)、蜂鸣器(PB5)、状态灯(PC13)；OLED 显示两路距离/车速，USART1 上报；小于 30cm 紧急长鸣并满亮警示，30~80cm 间歇蜂鸣半亮提示，大于 80cm 安全静默。",
		Comps: []uxComp{uxUltrasonic("us1", "PA0"), uxUltrasonic("us2", "PA1"), uxIRSlot("slot1", "PA2"), exBluetooth("bt1", "USART3", "PB10", "PB11"), uxRelay("relay1", "PB0"), uxPWM("pwm1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"后方距离cm", "us1", "distance", "dist_cm"}, {"侧后方距离cm", "us2", "distance", "dist2_cm"}, {"车轮转速RPM", "slot1", "rpm", "speed_rpm"}},
		Rules: []uxRule{
			{Cond: "(dist_cm > 0 && dist_cm < 30) || (dist2_cm > 0 && dist2_cm < 30)", Then: []uxOut{{"紧急长鸣", "buzzer1", "beep", "100"}, {"倒车刹车继电器吸合", "relay1", "on_off", "1"}, {"警示灯满亮", "pwm1", "duty", "100"}, {"危险灯亮", "led1", "on_off", "1"}}},
			{Cond: "(dist_cm >= 30 && dist_cm < 80) || (dist2_cm >= 30 && dist2_cm < 80)", Then: []uxOut{{"间歇短鸣提示", "buzzer1", "beep", "50"}, {"倒车继电器释放", "relay1", "on_off", "0"}, {"警示灯半亮", "pwm1", "duty", "50"}, {"危险灯亮", "led1", "on_off", "1"}}},
			{Cond: "(dist_cm == 0 || dist_cm >= 80) && (dist2_cm == 0 || dist2_cm >= 80)", Then: []uxOut{{"蜂鸣静默", "buzzer1", "on_off", "0"}, {"倒车继电器释放", "relay1", "on_off", "0"}, {"警示灯灭", "pwm1", "duty", "0"}, {"危险灯灭", "led1", "on_off", "0"}}},
		},
	},

	// 18 智能果蔬保鲜
	{
		ID: "ux-lib-fruit-veg-preserve", Name: "智能果蔬保鲜", Badge: "智能果蔬保鲜", Chip: "STM32F103C8T6", Title: "Fresh Keeper",
		Desc:  "STM32F103C8T6 智能果蔬保鲜：DHT22 温湿度(PA0)、MQ-135 异味(PA1)、MQ-2 可燃气(PA2)、SCD41 CO2(I2C1 0x62)、NTC 库温(PA5 ADC1)；压缩机制冷继电器(PB0)、紫外杀菌/除味继电器(PB1)、循环风扇(PA6 PWM)、雾化加湿器(PA4)、加热模块(PA7)、蜂鸣器(PB5)、告警灯(PC13)，ESP-01S 无线串口(USART3 PB10/PB11) 上报保鲜库数据；OLED 显示库温/湿度/CO2，USART1 上报；高于 8℃ 启动压缩机制冷，低于 2℃ 加热防冻，低湿加湿，CO2/异味超标加强通风、杀菌并报警。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq135", "MQ-135", "PA1"), uxMQ("mq2", "MQ-2", "PA2"), uxSCD41("co2_1"), uxNTC("ntc1", "PA5"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxFan("fan1", "PA6"), uxHumidifier("humid1", "PA4"), uxHeater("heat1", "PA7", ""), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13"), uxWirelessBus("wifi1", "USART3", "PB10", "PB11")},
		Reads: []uxRead{{"保鲜库温度", "dht1", "temperature", "temp_c"}, {"保鲜库湿度", "dht1", "humidity", "humi_pct"}, {"CO2浓度", "co2_1", "co2", "co2_ppm"}, {"异味浓度", "mq135", "ppm", "air_ppm"}, {"烟雾/可燃气", "mq2", "ppm", "smoke_ppm"}, {"NTC库温", "ntc1", "temperature", "ntc_c"}},
		Rules: []uxRule{
			{Cond: "temp_c > 8 || ntc_c > 10", Then: []uxOut{{"压缩机制冷启动", "relay1", "on_off", "1"}, {"循环风扇高速", "fan1", "speed", "80"}}, Else: []uxOut{{"压缩机制冷停止", "relay1", "on_off", "0"}, {"循环风扇低速", "fan1", "speed", "30"}}},
			{Cond: "temp_c < 2", Then: []uxOut{{"低温加热防冻", "heat1", "high", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}}},
			{Cond: "humi_pct < 85", Then: []uxOut{{"加湿保鲜", "humid1", "speed", "60"}}, Else: []uxOut{{"加湿关闭", "humid1", "speed", "0"}}},
			{Cond: "co2_ppm > 1200 || air_ppm > 600 || smoke_ppm > 300 || temp_c > 15", Then: []uxOut{{"全速换气", "fan1", "speed", "100"}, {"紫外杀菌除味启动", "relay2", "on_off", "1"}, {"声光报警", "buzzer1", "on_off", "1"}, {"告警灯亮", "led1", "on_off", "1"}, {"上报保鲜告警", "wifi1", "value", "FRESH_ALERT"}}, Else: []uxOut{{"杀菌停止", "relay2", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"告警灯灭", "led1", "on_off", "0"}, {"上报保鲜正常", "wifi1", "value", "FRESH_OK"}}},
		},
	},

	// 19 智慧农业大棚
	{
		ID: "ux-lib-smart-agriculture-greenhouse", Name: "智慧农业大棚", Badge: "智慧农业大棚", Chip: "STM32F103C8T6", Title: "Agri Greenhouse",
		Desc:  "STM32F103C8T6 智慧农业大棚：DHT22 棚内温湿度(PA0)、FC-28 土壤湿度(PA1 ADC1)、水位(PA2 ADC1)、BH1750 光照(I2C1)、SCD41 CO2(I2C1 0x62)；加热模块(PA5/PA7)、通风风扇(PA6 PWM)、雾化加湿器(PA4)、补水泵(PB8)、遮光帘(PA8/PB0/PB1)、补光灯继电器(PB9)、蜂鸣器(PB5)、告警灯(PC13)，ESP-01S 无线串口(USART3 PB10/PB11) 上报大棚环境；OLED 显示温度/湿度/土壤湿度，USART1 上报；低温加热，高温/高CO2通风，土壤干且水位足自动灌溉，低湿加湿，强光关帘/弱光补光，缺水/超温/高CO2声光报警并上报。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxSoil("soil1", "PA1"), uxLevel("lvl1", "PA2"), uxLux("lux1"), uxSCD41("co2_1"), uxHeater("heat1", "PA5", "PA7"), uxFan("fan1", "PA6"), uxHumidifier("humid1", "PA4"), uxPump("pump1", "PB8"), uxCurtain("curtain1", "PA8", "PB0", "PB1"), uxRelay("relay1", "PB9"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13"), uxWirelessBus("wifi1", "USART3", "PB10", "PB11")},
		Reads: []uxRead{{"棚内温度", "dht1", "temperature", "temp_c"}, {"棚内湿度", "dht1", "humidity", "humi_pct"}, {"土壤湿度", "soil1", "moisture", "soil_moisture"}, {"光照Lux", "lux1", "lux", "lux_lx"}, {"CO2浓度", "co2_1", "co2", "co2_ppm"}, {"水箱水位%", "lvl1", "percent", "water_pct"}},
		Rules: []uxRule{
			{Cond: "temp_c < 18", Then: []uxOut{{"低温高档加热", "heat1", "high", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}}},
			{Cond: "temp_c > 30 || co2_ppm > 1000", Then: []uxOut{{"大棚通风降温", "fan1", "speed", "80"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "soil_moisture < 35 && water_pct > 20", Then: []uxOut{{"自动灌溉", "pump1", "speed", "70"}}, Else: []uxOut{{"灌溉停止", "pump1", "speed", "0"}}},
			{Cond: "humi_pct < 50", Then: []uxOut{{"棚内加湿", "humid1", "speed", "70"}}, Else: []uxOut{{"加湿关闭", "humid1", "speed", "0"}}},
			{Cond: "lux_lx > 60000", Then: []uxOut{{"强光关闭遮光帘", "curtain1", "action", "close"}}, Else: []uxOut{{"打开遮光帘采光", "curtain1", "action", "open"}}},
			{Cond: "lux_lx < 300", Then: []uxOut{{"弱光开启补光灯", "relay1", "on_off", "1"}}, Else: []uxOut{{"关闭补光灯", "relay1", "on_off", "0"}}},
			{Cond: "water_pct < 20 || temp_c > 45 || co2_ppm > 1500", Then: []uxOut{{"大棚异常声光报警", "buzzer1", "on_off", "1"}, {"告警灯亮", "led1", "on_off", "1"}, {"上报大棚告警", "wifi1", "value", "GREENHOUSE_ALERT"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}, {"告警灯灭", "led1", "on_off", "0"}, {"上报大棚正常", "wifi1", "value", "GREENHOUSE_OK"}}},
		},
	},

	// 21 学生宿舍智能监测控制
	{
		ID: "ux-lib-dorm-monitor", Name: "学生宿舍智能监测控制", Badge: "宿舍智能监测", Chip: "STM32F103C8T6", Title: "Dorm Monitor",
		Desc:  "STM32F103C8T6 学生宿舍智能监测控制：DHT22 温度(PA0)、MQ-2 烟雾(PA1)、MQ-135 空气质量(PA5)、火焰传感器(PA7)、HC-SR501 人体感应(PB12)、TTP223 确认键(PA8)、MFRC522 门禁刷卡(SPI1 CS PA4)；总电源切断继电器(PB0)、排风继电器(PB1)、风扇(PA6 PWM)、蜂鸣器(PB5)、告警灯(PC13)，ESP-01S 无线串口(USART2 PA2/PA3) 向宿管平台上报；OLED 显示温度/烟雾/空气质量，USART1 上报；烟雾、异味、火焰或超温联动切断宿舍总电源、开启排风并声光报警上报 DORM_ALARM。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq2", "MQ-2", "PA1"), uxMQ("mq135", "MQ-135", "PA5"), uxFlame("flame1", "PA7"), uxPIR("pir1", "PB12"), uxTouch("key1", "PA8"), uxRFID("rfid1", "PA4"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13"), uxWireless("wifi1")},
		Reads: []uxRead{{"宿舍温度", "dht1", "temperature", "temp_c"}, {"宿舍湿度", "dht1", "humidity", "humi_pct"}, {"烟雾浓度", "mq2", "ppm", "smoke_ppm"}, {"空气质量", "mq135", "ppm", "air_ppm"}, {"火焰状态", "flame1", "state", "flame_state"}, {"人体状态", "pir1", "motion", "motion"}, {"门禁卡号", "rfid1", "uid", "card_id"}, {"确认按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "smoke_ppm > 300 || air_ppm > 600 || flame_state == 1 || temp_c > 45", Then: []uxOut{{"切断宿舍电源", "relay1", "on_off", "0"}, {"排风继电器启动", "relay2", "on_off", "1"}, {"排风扇全速", "fan1", "speed", "100"}, {"声光报警", "buzzer1", "on_off", "1"}, {"告警灯亮", "led1", "on_off", "1"}, {"上报宿管告警", "wifi1", "value", "DORM_ALARM"}}, Else: []uxOut{{"宿舍电源恢复", "relay1", "on_off", "1"}, {"排风机关闭", "relay2", "on_off", "0"}, {"风扇停止", "fan1", "speed", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"告警灯灭", "led1", "on_off", "0"}, {"上报宿舍正常", "wifi1", "value", "DORM_OK"}}},
			{Cond: "card_id > 0 && smoke_ppm <= 300 && air_ppm <= 600 && flame_state == 0 && temp_c <= 45", Then: []uxOut{{"门禁签到提示", "buzzer1", "beep", "80"}, {"签到灯亮", "led1", "on_off", "1"}, {"上报归寝签到", "wifi1", "value", "DORM_CHECKIN"}}},
		},
	},

	// 22 蓝牙可控智能窗帘
	{
		ID: "ux-lib-bt-smart-curtain", Name: "蓝牙可控智能窗帘", Badge: "蓝牙智能窗帘", Chip: "STM32F103C8T6", Title: "BT Curtain",
		Desc:  "STM32F103C8T6 蓝牙可控智能窗帘：BH1750 光照(I2C1 0x23)、DHT22 室温湿度(PA0)、TTP223 手动停帘触摸键(PA8)，HC-05 蓝牙串口(USART2 PA2/PA3) 连接手机 APP；遮光帘三线驱动(PA11/PA12/PB12)、辅助风扇(PA6 PWM)、蜂鸣器(PB5)、状态灯(PC13)；OLED 显示光照/温度/触摸状态，USART1 上报；光照超过 60000Lux 自动关帘，否则自动开帘；触摸按键立即停帘，APP 可通过蓝牙串口下发指令控制开合；室温超过 32℃ 风扇辅助散热。",
		Comps: []uxComp{uxLux("lux1"), uxDHT("dht1", "DHT22", "PA0"), uxTouch("key1", "PA8"), exBluetooth("bt1", "USART2", "PA2", "PA3"), uxCurtain("curtain1", "PA11", "PA12", "PB12"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"环境照度Lux", "lux1", "lux", "lux_lx"}, {"室内温度", "dht1", "temperature", "temp_c"}, {"手动停帘键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "lux_lx > 60000", Then: []uxOut{{"强光自动关帘", "curtain1", "action", "close"}, {"状态灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"采光自动开帘", "curtain1", "action", "open"}, {"状态灯灭", "led1", "on_off", "0"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"触摸立即停帘", "curtain1", "action", "stop"}, {"停帘提示音", "buzzer1", "beep", "60"}}},
			{Cond: "temp_c > 32", Then: []uxOut{{"室温过高风扇散热", "fan1", "speed", "80"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
		},
	},
}

// ---------------- 特殊平台模板：ESP32-S3 Go/大模型学习终端 ----------------

func buildExampleGoAITutorProject() *Project {
	p := NewProject("ux-lib-go-ai-tutor", "ESP32-S3")
	p.Description = "基于 Go 语言与大模型 API 的知识学习辅助系统嵌入式端：ESP32-S3 + ESP-IDF 原生积木，WiFi STA 连接热点后向 Go 后端/OpenAI 兼容大模型代理接口 POST 学习提问，cJSON 解析 answer 字段，OLED SSD1306(I2C0 GPIO22/GPIO21 0x3C) 显示标题与回答摘要，UART0(GPIO1/GPIO3) 输出完整回答，失败自动提示并周期重试；可配合 Go Gin/Fiber 编写知识库检索与大模型转发服务。"
	p.Settings.TargetPlatform = "makefile"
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

	p.AddVariable("wifi_ok", "int", "0", "WiFi STA 连接结果 1=成功")
	p.AddVariable("ask_ok", "int", "0", "大模型 HTTP 请求结果 1=成功")
	p.AddVariable("ask_status", "int", "0", "回答已解析标志 1=可显示")
	p.AddVariable("json_ok", "int", "0", "cJSON 解析结果 1=成功")

	oled := add("oled.init", "OLED SSD1306 128x64（I2C0 GPIO22/GPIO21 0x3C）", 40, 40, map[string]string{
		"instance": "ssd1306", "interface": "I2C", "bus": "I2C0", "address": "0x3C", "driver": "SSD1306",
		"width": "128", "height": "64", "scl": "GPIO22", "sda": "GPIO21", "sck": "", "mosi": "", "miso": "", "cs": "",
	})
	uart := add("uart.init", "调试串口 UART0（GPIO1/GPIO3）", 40, 130, map[string]string{
		"instance": "UART0", "baud": "115200", "tx": "GPIO1", "rx": "GPIO3",
	})
	title := add("oled.show", "OLED 标题 AI Tutor", 40, 220, map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "文本", "text": "AI Tutor", "font": "16x16", "line": "1", "col": "0",
	})
	wifi := add("wifi.sta_connect", "连接 WiFi（ESP32-S3 STA）", 40, 310, map[string]string{
		"ssid": "YOUR_WIFI_SSID", "password": "YOUR_WIFI_PASSWORD", "timeout_ms": "20000", "variable": "wifi_ok",
	})
	wifiIf := add("flow.if", "WiFi 已连接？", 300, 310, map[string]string{"condition": "wifi_ok == 1"})
	waitNet := add("flow.delay", "等待 DHCP 稳定 2 秒", 560, 310, map[string]string{"ms": "2000"})
	askHTTP := add("http.request", "POST Go 后端 /api/ask 大模型问答", 560, 410, map[string]string{
		"method": "POST", "url": "http://192.168.1.100:8080/api/ask",
		"body":       `{"question":"请用一句话解释什么是嵌入式实时操作系统"}`,
		"timeout_ms": "15000", "save_to": "ask_resp", "variable": "ask_ok",
	})
	askIf := add("flow.if", "大模型请求成功？", 820, 410, map[string]string{"condition": "ask_ok == 1"})
	parseAnswer := add("json.get_string", "解析 answer → answer", 1080, 410, map[string]string{
		"json": "ask_resp", "path": "answer", "save_to": "answer", "after": "", "until": "", "variable": "json_ok",
	})
	markOK := add("flow.set", "标记回答就绪 ask_status = 1", 1340, 410, map[string]string{"variable": "ask_status", "value": "1"})
	markFail := add("flow.set", "标记回答失败 ask_status = 0", 1080, 500, map[string]string{"variable": "ask_status", "value": "0"})

	loop := add("flow.loop", "主循环（周期刷新回答）", 40, 620, map[string]string{"condition": "1"})
	statusIf := add("flow.if", "回答已就绪？", 300, 620, map[string]string{"condition": "ask_status == 1"})
	showAnswer := add("oled.show", "OLED 显示大模型回答", 560, 620, map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "answer", "font": "16x16", "line": "2", "col": "0",
	})
	showOK := add("oled.show", "OLED 状态：AI OK", 560, 700, map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "文本", "text": "AI OK", "font": "16x16", "line": "3", "col": "0",
	})
	uartAnswer := add("uart.send", "UART0 输出完整回答", 560, 780, map[string]string{
		"instance": "UART0", "data": "AI_ANSWER: %s\r\n", "args": "answer",
	})
	showFail := add("oled.show", "OLED 状态：AI offline", 820, 620, map[string]string{
		"instance": "ssd1306", "layout": "单行", "mode": "文本", "text": "AI offline", "font": "16x16", "line": "2", "col": "0",
	})
	uartFail := add("uart.send", "UART0 输出失败提示", 820, 700, map[string]string{
		"instance": "UART0", "data": "AI request failed, retrying...\r\n",
	})
	loopDelay := add("flow.delay", "循环延时 3 秒", 300, 780, map[string]string{"ms": "3000"})

	chain("", oled, uart, title, wifi)
	link(wifi.ID, "out", wifiIf.ID, "in")
	chain("true", wifiIf, waitNet, askHTTP, askIf)
	link(askIf.ID, "true", parseAnswer.ID, "in")
	chain("out", parseAnswer, markOK)
	link(askIf.ID, "false", markFail.ID, "in")
	link(wifiIf.ID, "next", loop.ID, "in")
	link(loop.ID, "body", statusIf.ID, "in")
	link(statusIf.ID, "true", showAnswer.ID, "in")
	chain("out", showAnswer, showOK, uartAnswer)
	link(statusIf.ID, "false", showFail.ID, "in")
	chain("out", showFail, uartFail)
	link(statusIf.ID, "next", loopDelay.ID, "in")

	p.NormalizeVariables()
	return p
}

// ---------------- 特殊平台模板：STC32G 51 单片机烟雾报警器 ----------------

func buildExample51SmokeAlarmProject() *Project {
	p := NewProject("ux-lib-51-smoke-alarm", "STC32G12K128")
	p.Description = "基于 51 单片机(STC32G12K128) 的烟雾报警器：MQ-2 烟雾传感器接入 P1.0(ADC1 通道 0)、DHT11 测温湿度(P0.1)；有源蜂鸣器(P2.0)、排风/电磁阀继电器(P2.1)、报警灯(P2.2)；SSD1306 OLED 128x64 软件 I2C(P0.3 SCL/P0.2 SDA 0x3C) 显示烟雾浓度/温度/报警状态，USART1(P3.7 TX/P3.6 RX 9600) 上报；主循环采样并换算烟雾 ppm，烟雾超过 350ppm 或温度超过 55℃ 立即声光报警并吸合排风继电器，正常时自动复位。"
	p.AddVariable("temp_c", "int", "0", "DHT11 温度（℃）")
	p.AddVariable("smoke_raw", "int", "0", "MQ-2 烟雾 ADC1 通道 0 原始采样")
	p.AddVariable("smoke_ppm", "int", "0", "换算后的烟雾浓度（ppm）")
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

	initBlocks := []*Block{
		add("cfg.clock", "系统时钟 12MHz（HSE）", 40, 40, map[string]string{"source": "HSE", "sysclk": "12000000"}),
		add("gpio.init", "蜂鸣器 P2.0（推挽输出）", 40, 120, map[string]string{"pin": "P2.0", "mode": "推挽输出"}),
		add("gpio.init", "排风继电器 P2.1（推挽输出）", 40, 200, map[string]string{"pin": "P2.1", "mode": "推挽输出"}),
		add("gpio.init", "报警灯 P2.2（推挽输出）", 40, 280, map[string]string{"pin": "P2.2", "mode": "推挽输出"}),
		add("gpio.write", "上电蜂鸣器关闭 P2.0 低电平", 40, 360, map[string]string{"pin": "P2.0", "level": "低电平"}),
		add("gpio.write", "上电排风继电器释放 P2.1 低电平", 40, 440, map[string]string{"pin": "P2.1", "level": "低电平"}),
		add("gpio.write", "上电报警灯熄灭 P2.2 低电平", 40, 520, map[string]string{"pin": "P2.2", "level": "低电平"}),
		add("oled.init", "OLED 128x64 SSD1306（软件 I2C P0.3/P0.2）", 40, 600, map[string]string{
			"instance": "", "interface": "I2C", "bus": "I2C1", "address": "0x3C", "driver": "SSD1306",
			"width": "128", "height": "64", "scl": "P0.3", "sda": "P0.2",
		}),
		oledShow("开机画面：Smoke Alarm", "Smoke Alarm", "", 1),
		oledShow("开机画面：STC32G 烟雾报警", " STC32G 烟雾报警", "", 2),
		add("component.init", "DHT11 温湿度（P0.1）", 40, 760, map[string]string{
			"component": "dht", "instance": "dht1", "model": "DHT11", "pin": "P0.1", "bus": "GPIO", "address": "-",
		}),
		add("uart.init", "USART1（P3.7 TXD / P3.6 RXD，9600）", 40, 840, map[string]string{
			"instance": "USART1", "baud": "9600", "tx": "P3.7", "rx": "P3.6",
		}),
	}
	for i, b := range initBlocks {
		b.X, b.Y = 40, 40+float32(i)*85
	}
	chain("", initBlocks...)

	loop := add("flow.loop", "主循环（1）", 380, 40, map[string]string{"condition": "1"})
	link(initBlocks[len(initBlocks)-1].ID, "out", loop.ID, "in")

	readTemp := add("component.read", "读取 DHT11 温度 temp_c", 620, 40, map[string]string{
		"component": "dht", "instance": "dht1", "model": "DHT11", "channel": "temperature", "variable": "temp_c",
	})
	readSmoke := add("adc.read", "采样 P1.0 MQ-2 烟雾 ADC1 通道 0", 620, 120, map[string]string{
		"instance": "ADC1", "channel": "0", "variable": "smoke_raw",
	})
	calcPPM := add("flow.set", "换算烟雾 ppm = smoke_raw * 1000 / 4095", 620, 200, map[string]string{
		"variable": "smoke_ppm", "value": "(smoke_raw * 1000) / 4095",
	})
	alarmIf := add("flow.if", "烟雾>350ppm 或 温度>55℃？", 620, 280, map[string]string{
		"condition": "smoke_ppm > 350 || temp_c > 55",
	})
	chain("", readTemp, readSmoke, calcPPM, alarmIf)
	link(loop.ID, "body", readTemp.ID, "in")

	alarmThen := []*Block{
		add("gpio.write", "报警：蜂鸣器 P2.0 高电平", 900, 280, map[string]string{"pin": "P2.0", "level": "高电平"}),
		add("gpio.write", "报警：排风继电器 P2.1 高电平", 900, 350, map[string]string{"pin": "P2.1", "level": "高电平"}),
		add("gpio.write", "报警：报警灯 P2.2 高电平", 900, 420, map[string]string{"pin": "P2.2", "level": "高电平"}),
		oledShow("OLED：报警状态", "报警中", "", 2),
		oledShow("OLED：烟雾浓度", "烟雾:%dppm", "smoke_ppm", 3),
		oledShow("OLED：温度", "温度:%dC", "temp_c", 4),
		add("uart.send", "USART1 上报报警帧", 900, 650, map[string]string{
			"instance": "USART1", "encoding": "GBK（串口助手默认）",
			"data": "[ALARM] smoke=%dppm temp=%dC\r\n", "args": "smoke_ppm, temp_c",
		}),
	}
	alarmElse := []*Block{
		add("gpio.write", "正常：蜂鸣器 P2.0 低电平", 900, 760, map[string]string{"pin": "P2.0", "level": "低电平"}),
		add("gpio.write", "正常：排风继电器 P2.1 低电平", 900, 830, map[string]string{"pin": "P2.1", "level": "低电平"}),
		add("gpio.write", "正常：报警灯 P2.2 低电平", 900, 900, map[string]string{"pin": "P2.2", "level": "低电平"}),
		oledShow("OLED：正常状态", "状态正常", "", 2),
		oledShow("OLED：烟雾浓度", "烟雾:%dppm", "smoke_ppm", 3),
		oledShow("OLED：温度", "温度:%dC", "temp_c", 4),
		add("uart.send", "USART1 上报正常帧", 900, 1130, map[string]string{
			"instance": "USART1", "encoding": "GBK（串口助手默认）",
			"data": "[OK] smoke=%dppm temp=%dC\r\n", "args": "smoke_ppm, temp_c",
		}),
	}
	chain("out", alarmThen...)
	chain("out", alarmElse...)
	link(alarmIf.ID, "true", alarmThen[0].ID, "in")
	link(alarmIf.ID, "false", alarmElse[0].ID, "in")

	delay := add("flow.delay", "采样周期 500ms", 620, 390, map[string]string{"ms": "500"})
	link(alarmIf.ID, "next", delay.ID, "in")

	p.NormalizeVariables()
	return p
}

func init() {
	// 确保「示例库」分类存在，并追加到模板库分类末尾（与并发新增的课程示例共享该分类）。
	found := false
	for _, c := range TemplateCategoryOrder {
		if c == TemplateCategoryExamples {
			found = true
			break
		}
	}
	if !found {
		TemplateCategoryOrder = append(TemplateCategoryOrder, TemplateCategoryExamples)
	}
	if uxSpecByID == nil {
		uxSpecByID = map[string]uxSpec{}
	}
	for _, s := range exampleLibraryUxSpecs {
		spec := s
		if _, exists := uxSpecByID[spec.ID]; !exists {
			uxSpecByID[spec.ID] = spec
		}
		meta := courseUxTemplate(spec.ID, spec.Name, spec.Chip, spec.Badge, spec.Title, spec.Desc, spec.Comps, spec.Reads, spec.Rules)
		presetProjectTemplateMeta = append(presetProjectTemplateMeta, meta)
	}

	presetProjectTemplateMeta = append(presetProjectTemplateMeta,
		ProjectTemplate{
			ID:          "ux-lib-uwb-keychain",
			Name:        "UWB 测距钥匙扣",
			Category:    TemplateCategoryExamples,
			Badge:       "UWB钥匙扣",
			Chip:        "STM32F103C8T6",
			Description: "STM32F103C8T6 UWB 测距钥匙扣：BU03 UWB 模组(USART1 PA9/PA10) 每 200ms 测距，SSD1306 OLED(I2C1 PB6/PB7 0x3C 128x64) 显示距离与状态，状态灯(PC13)+有源蜂鸣器(PB5) 在 1m 内靠近提醒；USART2(PA2/PA3 9600) 接 HC-08/JDY-08 等 BLE 透传模块向手机上报距离，USART1 同步输出调试帧；超距安全、靠近报警、测距超时提示信号丢失。",
			Build:       presetJSONBuilder("ux-lib-uwb-keychain"),
		},
		ProjectTemplate{
			ID:          "ux-lib-go-ai-tutor",
			Name:        "知识学习辅助",
			Category:    TemplateCategoryExamples,
			Badge:       "Go+大模型学习终端",
			Chip:        "ESP32-S3",
			Description: "面向 Go 后端 + 大模型 API 的知识学习辅助系统嵌入式端：ESP32-S3 通过 WiFi STA 连接热点，向 Go 服务(默认 http://192.168.1.100:8080/api/ask) POST 学习提问，cJSON 解析 answer 字段后用 OLED SSD1306(I2C0 GPIO22/GPIO21) 显示回答摘要、UART0 输出完整回答，失败自动提示并周期重试；配合 Go Gin/Fiber 实现知识库检索与大模型代理即可构成完整系统。",
			Build:       presetJSONBuilder("ux-lib-go-ai-tutor"),
		},
		ProjectTemplate{
			ID:          "ux-lib-51-smoke-alarm",
			Name:        "烟雾报警器",
			Category:    TemplateCategoryExamples,
			Badge:       "51烟雾报警器",
			Chip:        "STC32G12K128",
			Description: "基于 51 单片机 STC32G12K128 的烟雾报警器：MQ-2 烟雾传感器(P1.0 ADC1 通道 0)、DHT11 温度(P0.1)；蜂鸣器(P2.0)、排风继电器(P2.1)、报警灯(P2.2)；SSD1306 OLED(P0.3/P0.2 软件 I2C) 显示烟雾/温度/状态，USART1(P3.7/P3.6 9600) 上报；烟雾>350ppm 或温度>55℃ 声光报警并开启排风。",
			Build:       presetJSONBuilder("ux-lib-51-smoke-alarm"),
		},
	)
}
