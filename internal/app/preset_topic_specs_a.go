//go:build !js

package app

// Batch 2 of user-requested project examples: entries 1-36.
var topicProjectsPart1 = []uxSpec{
	{
		ID: "ux2-smart-fish-tank-control", Name: "智能鱼缸控制", Badge: "智能鱼缸", Chip: "STM32F103C8T6", Title: "Fish Tank",
		Desc:  "STM32F103C8T6 智能鱼缸控制：DS18B20 水温(PA0)、水位(PA1)、TS-300B 浊度(PA2)、PH-4502C pH(PA3)、SEN0244 TDS(PA4)；OLED 显示水温/水位/pH/TDS，USART1 上报；低温加热(PA5/PA7)，低水位自动补水(PB8)，高温/水质异常启动降温风扇(PA6)并蜂鸣器(PB5)报警，正常时打开过滤照明继电器(PB0)。",
		Comps: []uxComp{uxDS18("ds1", "PA0"), uxLevel("level1", "PA1"), uxTurbidity("turb1", "PA2"), uxPH("ph1", "PA3"), uxTDS("tds1", "PA4"), uxHeater("heat1", "PA5", "PA7"), uxPump("pump1", "PB8"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxRelay("relay1", "PB0")},
		Reads: []uxRead{{"水温", "ds1", "temperature", "temp_c"}, {"水位", "level1", "percent", "water_pct"}, {"浊度", "turb1", "ntu", "turb_ntu"}, {"pH", "ph1", "ph", "ph_val"}, {"TDS", "tds1", "tds", "tds_ppm"}},
		Rules: []uxRule{
			{Cond: "temp_c < 24", Then: []uxOut{{"加热开启", "heat1", "high", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}}},
			{Cond: "water_pct < 40", Then: []uxOut{{"自动补水", "pump1", "speed", "80"}}, Else: []uxOut{{"补水泵停止", "pump1", "speed", "0"}}},
			{Cond: "temp_c > 30 || turb_ntu > 50 || ph_val < 6 || ph_val > 8 || tds_ppm > 600", Then: []uxOut{{"降温风扇", "fan1", "speed", "100"}, {"水质报警", "buzzer1", "on_off", "1"}, {"关闭过滤照明", "relay1", "on_off", "0"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"过滤照明开启", "relay1", "on_off", "1"}}},
		},
	},
	{
		ID: "ux2-digital-oscilloscope", Name: "数字示波器", Badge: "数字示波器", Chip: "STM32F103C8T6", Title: "Oscilloscope",
		Desc:  "STM32F103C8T6 数字示波器：ADS1115 高速 ADC 采集波形(I2C1 0x48)、KY-023 摇杆选择量程/触发电平(PA1 ADC1)、TTP223 冻结/运行(PA8)、NTC 监测前端温度(PA0)；OLED 显示采样值与档位，USART1 上传波形数据；采样超量程蜂鸣器(PB5)提示，冻结/校准继电器(PB0)控制信号通路。",
		Comps: []uxComp{uxDACADC("adc1"), uxUltraInputHID("hid1", "PA1"), uxTouch("key1", "PA8"), uxNTC("ntc1", "PA0"), uxBuzzer("buzzer1", "PB5"), uxRelay("relay1", "PB0")},
		Reads: []uxRead{{"ADC采样值", "adc1", "raw", "adc_raw"}, {"摇杆档位", "hid1", "x", "range_sel"}, {"冻结按键", "key1", "state", "key_state"}, {"前端温度", "ntc1", "temperature", "temp_c"}},
		Rules: []uxRule{
			{Cond: "adc_raw > 3200 || temp_c > 60", Then: []uxOut{{"超量程/过温提示", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"提示关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"冻结采样/接通校准", "relay1", "on_off", "1"}}, Else: []uxOut{{"恢复采集", "relay1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-ocr-dictionary-pen", Name: "智能词典笔", Badge: "OCR词典笔", Chip: "STM32F103C8T6", Title: "OCR Pen",
		Desc:  "STM32F103C8T6 智能 OCR 词典笔：OpenMV/OCR 视觉模组(USART2)识别文字并回传结果编号、SU-03T 离线语音模块(USART3)播报释义、TTP223 扫描按键(PA8)、PWM 补光灯(PA6)；OLED 显示识别结果，USART1 调试输出；识别成功蜂鸣器(PB5)提示并点亮补光灯，待机时降低背光。",
		Comps: []uxComp{uxCamera("cam1"), uxVoiceBus("voice1", "USART3", "PB10", "PB11"), uxTouch("key1", "PA8"), uxPWM("pwm1", "PA6"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"OCR识别结果", "cam1", "match", "ocr_id"}, {"扫描按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "ocr_id > 0", Then: []uxOut{{"识别成功提示", "buzzer1", "beep", "100"}, {"补光灯常亮", "pwm1", "duty", "100"}}, Else: []uxOut{{"补光灯待机", "pwm1", "duty", "20"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"触发扫描补光", "pwm1", "duty", "100"}}},
		},
	},
	{
		ID: "ux2-home-alarm-monitor", Name: "智能家居报警监控", Badge: "家居报警监控", Chip: "STM32F103C8T6", Title: "Home Alarm",
		Desc:  "STM32F103C8T6 智能家居报警监控：DHT22 温湿度(PA0)、MQ-2 烟雾(PA1)、火焰传感器(PA2)、HC-SR501 人体感应(PB12)；OLED 显示温度/烟雾/人体状态，USART1 上报；烟雾、火焰或高温时启动排烟继电器(PB0)、蜂鸣器(PB5)和报警灯(PC13)，异常解除自动复位。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-2", "PA1"), uxFlame("flame1", "PA2"), uxPIR("pir1", "PB12"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"室内温度", "dht1", "temperature", "temp_c"}, {"室内湿度", "dht1", "humidity", "humi_pct"}, {"烟雾浓度", "mq1", "ppm", "smoke_ppm"}, {"火焰状态", "flame1", "state", "flame_state"}, {"人体状态", "pir1", "motion", "motion"}},
		Rules: []uxRule{
			{Cond: "smoke_ppm > 300 || flame_state == 1 || temp_c > 45", Then: []uxOut{{"排烟继电器开启", "relay1", "on_off", "1"}, {"声光报警", "buzzer1", "on_off", "1"}, {"报警灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"排烟关闭", "relay1", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"报警灯灭", "led1", "on_off", "0"}}},
			{Cond: "motion == 1 && smoke_ppm > 150", Then: []uxOut{{"有人烟雾预警", "led1", "on_off", "1"}}},
		},
	},
	{
		ID: "ux2-lpg-station-leak-monitor", Name: "液化气站防泄监测安防", Badge: "液化气站防泄", Chip: "STM32F103C8T6", Title: "LPG Station",
		Desc:  "STM32F103C8T6 液化气站防泄监测：MQ-5 液化气(PA0)、MQ-4 甲烷(PA1)、MQ-2 烟雾(PA2)、火焰传感器(PA3)、DHT22 温度(PA4)；OLED 显示各气体浓度，USART1 上报监控中心；任一气体超限或明火时启动排风风扇(PA6)、关闭切断阀(PB1)、开启声光报警(PB5/PB0)。",
		Comps: []uxComp{uxMQ("mq_lpg", "MQ-5", "PA0"), uxMQ("mq_ch4", "MQ-4", "PA1"), uxMQ("mq_smoke", "MQ-2", "PA2"), uxFlame("flame1", "PA3"), uxDHT("dht1", "DHT22", "PA4"), uxFan("fan1", "PA6"), uxRelay("valve1", "PB1"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"液化气浓度", "mq_lpg", "ppm", "lpg_ppm"}, {"甲烷浓度", "mq_ch4", "ppm", "ch4_ppm"}, {"烟雾浓度", "mq_smoke", "ppm", "smoke_ppm"}, {"火焰状态", "flame1", "state", "flame_state"}, {"站内温度", "dht1", "temperature", "temp_c"}},
		Rules: []uxRule{
			{Cond: "lpg_ppm > 300 || ch4_ppm > 300 || smoke_ppm > 300 || flame_state == 1", Then: []uxOut{{"排风启动", "fan1", "speed", "100"}, {"切断阀关闭", "valve1", "on_off", "0"}, {"声光报警", "buzzer1", "on_off", "1"}, {"报警继电器吸合", "relay1", "on_off", "1"}}, Else: []uxOut{{"排风关闭", "fan1", "speed", "0"}, {"切断阀开启", "valve1", "on_off", "1"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"报警继电器释放", "relay1", "on_off", "0"}}},
			{Cond: "temp_c > 50", Then: []uxOut{{"高温排风", "fan1", "speed", "100"}, {"高温报警", "buzzer1", "on_off", "1"}}},
		},
	},
	{
		ID: "ux2-rfid-highway-toll", Name: "FRID高速收费", Badge: "FRID高速收费", Chip: "STM32F103C8T6", Title: "Highway Toll",
		Desc:  "STM32F103C8T6 FRID/RFID 高速收费系统：MFRC522 读取车辆标签(SPI1)、HC-SR04 检测车距(PA0)、槽型光耦统计车轴(PA1)；OLED 显示卡号/车距/计费状态，USART1 上传收费流水；车辆靠近且刷卡成功时舵机(PA6)抬杆、指示灯(PB0)亮并蜂鸣器(PB5)提示，无卡闯入保持落杆并报警。",
		Comps: []uxComp{uxRFID("rfid1", "PA4"), uxUltrasonic("us1", "PA0"), uxIRSlot("slot1", "PA1"), uxServo("servo1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"车辆标签卡号", "rfid1", "uid", "card_id"}, {"车辆距离cm", "us1", "distance", "dist_cm"}, {"车轴计数", "slot1", "count", "axle_count"}},
		Rules: []uxRule{
			{Cond: "card_id > 0 && dist_cm < 120", Then: []uxOut{{"栏杆抬起放行", "servo1", "angle", "90"}, {"通行灯亮", "relay1", "on_off", "1"}, {"放行提示", "buzzer1", "beep", "100"}}, Else: []uxOut{{"栏杆落下", "servo1", "angle", "0"}, {"通行灯灭", "relay1", "on_off", "0"}}},
			{Cond: "card_id == 0 && dist_cm < 60 && dist_cm > 0", Then: []uxOut{{"无卡闯入报警", "buzzer1", "on_off", "1"}}},
		},
	},
	{
		ID: "ux2-smart-trash-bin", Name: "语音智能垃圾桶", Badge: "智能垃圾桶", Chip: "STM32F103C8T6", Title: "Smart Bin",
		Desc:  "STM32F103C8T6 智能垃圾桶：TCRT5000 红外感应人手(PA1)、HC-SR04 检测桶内满溢(PA0)、MQ-135 检测异味(PA2)、TTP223 手动开盖(PA8)；OLED 显示距离/异味，USART1 上报；有人或按键时舵机(PA6)自动开盖，满溢或异味超标时蜂鸣器(PB5)和指示灯(PC13)提醒。",
		Comps: []uxComp{uxIRTrack("ir1", "PA1"), uxUltrasonic("us1", "PA0"), uxMQ("mq1", "MQ-135", "PA2"), uxTouch("key1", "PA8"), uxServo("servo1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"人手感应", "ir1", "state", "hand_state"}, {"桶内距离cm", "us1", "distance", "fill_cm"}, {"异味浓度", "mq1", "ppm", "air_ppm"}, {"按键状态", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "hand_state == 1 || key_state == 1", Then: []uxOut{{"桶盖打开", "servo1", "angle", "90"}}, Else: []uxOut{{"桶盖关闭", "servo1", "angle", "0"}}},
			{Cond: "fill_cm < 10 || air_ppm > 600", Then: []uxOut{{"满溢/异味提醒", "buzzer1", "on_off", "1"}, {"指示灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}, {"指示灯灭", "led1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-mental-health-booking-terminal", Name: "大学生心理健康预约平台", Badge: "心理预约终端", Chip: "STM32F103C8T6", Title: "Campus Care",
		Desc:  "基于 SpringBoot+Vue 大学生心理健康预约平台的 TileMCU 下位机终端：STM32F103C8T6 通过 AS608 指纹(USART2)或 MFRC522 校园卡(SPI1)核验预约身份，TTP223 紧急求助按键(PA8)，OLED 显示签到结果，ESP-01S 无线串口同步预约平台；核验通过打开咨询室门锁继电器(PB0)，求助键触发蜂鸣器(PB5)并上报平台。",
		Comps: []uxComp{uxFingerprint("fp1"), uxRFID("rfid1", "PA4"), uxTouch("key1", "PA8"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxWirelessBus("wifi1", "USART3", "PB10", "PB11")},
		Reads: []uxRead{{"指纹匹配结果", "fp1", "match", "fp_match"}, {"校园卡卡号", "rfid1", "uid", "card_id"}, {"求助按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "fp_match > 0 || card_id > 0", Then: []uxOut{{"咨询室门锁打开", "relay1", "on_off", "1"}, {"签到提示", "buzzer1", "beep", "100"}, {"上报平台签到", "wifi1", "value", "CHECKIN"}}, Else: []uxOut{{"门锁保持关闭", "relay1", "on_off", "0"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"紧急求助报警", "buzzer1", "on_off", "1"}, {"上报平台求助", "wifi1", "value", "SOS"}}},
		},
	},
	{
		ID: "ux2-smart-baby-room", Name: "智能婴儿房", Badge: "智能婴儿房", Chip: "STM32F103C8T6", Title: "Baby Room",
		Desc:  "STM32F103C8T6 智能婴儿房：DHT22 采集室内温湿度(PA0)、KY-037 检测哭声(PA1)、DS18B20 检测床面温度(PA3)、HC-SR501 检测婴儿活动(PB12)；OLED 显示温度/湿度/哭声，USART1 上报；低温启动加热(PA5/PA7)，高温启动风扇(PA4)，干燥开启加湿器(PA6 经驱动)，哭声或活动时蜂鸣器(PB5)和夜灯(PC13)提醒。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxSound("sound1", "PA1"), uxDS18("ds1", "PA3"), uxPIR("pir1", "PB12"), uxHeater("heat1", "PA5", "PA7"), uxFan("fan1", "PA4"), uxHumidifier("humid1", "PB8"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"房间温度", "dht1", "temperature", "temp_c"}, {"房间湿度", "dht1", "humidity", "humi_pct"}, {"哭声强度", "sound1", "sound", "sound_val"}, {"床面温度", "ds1", "temperature", "bed_c"}, {"婴儿活动", "pir1", "motion", "motion"}},
		Rules: []uxRule{
			{Cond: "sound_val > 1800", Then: []uxOut{{"哭声提醒", "buzzer1", "on_off", "1"}, {"夜灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}, {"夜灯灭", "led1", "on_off", "0"}}},
			{Cond: "temp_c < 22 || bed_c < 22", Then: []uxOut{{"加热开启", "heat1", "high", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}}},
			{Cond: "temp_c > 28", Then: []uxOut{{"通风风扇启动", "fan1", "speed", "60"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "humi_pct < 45", Then: []uxOut{{"加湿开启", "humid1", "speed", "60"}}, Else: []uxOut{{"加湿关闭", "humid1", "speed", "0"}}},
			{Cond: "motion == 1", Then: []uxOut{{"活动夜灯", "led1", "on_off", "1"}}},
		},
	},
	{
		ID: "ux2-pet-feeder-stm32", Name: "宠物喂食控制", Badge: "宠物喂食控制", Chip: "STM32F103C8T6", Title: "Pet Feeder",
		Desc:  "STM32F103C8T6 智能宠物喂食系统：HX711 称重检测余粮(PA1/PA2)、DS18B20 检测粮仓温度(PA0)、TTP223 手动喂食(PA8)、28BYJ-48 步进出粮(PA4~PA7)、水泵控制饮水(PB8)；OLED 显示余粮/温度，USART1 上报；按键或定时触发步进出粮，缺粮或高温时蜂鸣器(PB5)提醒并启动饮水泵。",
		Comps: []uxComp{uxWeight("hx1", "PA1", "PA2"), uxDS18("ds1", "PA0"), uxTouch("key1", "PA8"), uxStepper("step1", "PA4", "PA5", "PA6", "PA7"), uxPump("pump1", "PB8"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"余粮重量g", "hx1", "weight", "food_g"}, {"粮仓温度", "ds1", "temperature", "temp_c"}, {"手动按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "key_state == 1", Then: []uxOut{{"步进出粮", "step1", "steps", "512"}, {"喂食提示", "buzzer1", "beep", "100"}, {"饮水泵工作", "pump1", "speed", "60"}}, Else: []uxOut{{"饮水泵停止", "pump1", "speed", "0"}}},
			{Cond: "food_g < 100 || temp_c > 35", Then: []uxOut{{"缺粮/高温提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-smart-riding-helmet", Name: "智能骑行头盔", Badge: "智能骑行头盔", Chip: "STM32F103C8T6", Title: "Riding Helmet",
		Desc:  "STM32F103C8T6 智能骑行头盔：MPU6050 检测跌倒姿态(I2C1)、DHT22 检测头盔温度(PA0)、BH1750 检测环境光(I2C1)、TTP223 模式键(PA8)；OLED 显示姿态/温度/光照，USART1 上报；跌倒时蜂鸣器(PB5)报警并 PWM 尾灯(PA6)爆闪，夜间自动点亮尾灯，白天按键切换转向/制动灯模式。",
		Comps: []uxComp{uxIMU("imu1"), uxDHT("dht1", "DHT22", "PA0"), uxLux("lux1"), uxTouch("key1", "PA8"), uxBuzzer("buzzer1", "PB5"), uxPWM("pwm1", "PA6")},
		Reads: []uxRead{{"俯仰角", "imu1", "pitch", "pitch"}, {"横滚角", "imu1", "roll", "roll"}, {"头盔温度", "dht1", "temperature", "temp_c"}, {"环境照度", "lux1", "lux", "lux_lx"}, {"模式按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "pitch > 45 || pitch < -45 || roll > 45 || roll < -45", Then: []uxOut{{"跌倒报警", "buzzer1", "on_off", "1"}, {"尾灯爆闪", "pwm1", "duty", "100"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "lux_lx < 80", Then: []uxOut{{"夜间尾灯点亮", "pwm1", "duty", "70"}}, Else: []uxOut{{"白天尾灯待机", "pwm1", "duty", "15"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"转向灯提示", "buzzer1", "beep", "100"}, {"尾灯高亮", "pwm1", "duty", "100"}}},
		},
	},
	{
		ID: "ux2-smart-home-garage", Name: "家庭智慧车库", Badge: "家庭智慧车库", Chip: "STM32F103C8T6", Title: "Smart Garage",
		Desc:  "STM32F103C8T6 家庭智慧车库：MFRC522 车辆标签识别(SPI1)、HC-SR04 车位距离(PA0)、MQ-2 烟雾/CO(PA1)、BH1750 照度(I2C1)；OLED 显示车距/烟雾/照度，USART1 上报；识别成功且车位空闲打开车库门继电器(PB0)，光照不足或有人自动开照明(PB1)，烟雾超标启动排风(PA6)并蜂鸣器(PB5)报警。",
		Comps: []uxComp{uxRFID("rfid1", "PA4"), uxUltrasonic("us1", "PA0"), uxMQ("mq1", "MQ-2", "PA1"), uxLux("lux1"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"车辆卡号", "rfid1", "uid", "card_id"}, {"车位距离cm", "us1", "distance", "dist_cm"}, {"烟雾浓度", "mq1", "ppm", "smoke_ppm"}, {"车库照度", "lux1", "lux", "lux_lx"}, {"人体/车辆移动", "us1", "motion", "motion"}},
		Rules: []uxRule{
			{Cond: "card_id > 0 && dist_cm > 20", Then: []uxOut{{"车库门开启", "relay1", "on_off", "1"}}, Else: []uxOut{{"车库门关闭", "relay1", "on_off", "0"}}},
			{Cond: "lux_lx < 80 || motion == 1", Then: []uxOut{{"车库照明开启", "relay2", "on_off", "1"}}, Else: []uxOut{{"车库照明关闭", "relay2", "on_off", "0"}}},
			{Cond: "smoke_ppm > 300", Then: []uxOut{{"排风启动", "fan1", "speed", "100"}, {"烟雾报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"排风停止", "fan1", "speed", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-touch-voice-curtain", Name: "触摸屏语音联控智能窗帘", Badge: "触摸语音窗帘", Chip: "STM32F103C8T6", Title: "Smart Curtain",
		Desc:  "STM32F103C8T6 触摸与语音联控智能窗帘：TTP223 触摸按键(PA8)、SU-03T 离线语音模块(USART2)、BH1750 光照(I2C1)、DHT22 温湿度(PA0)；遮光帘三线电机(PA4/PA5/PB0 经驱动)支持开/关/停；OLED 显示温湿度/光照/命令，USART1 上报；语音或触摸开合窗帘，光照过强自动关闭、光线不足自动打开。",
		Comps: []uxComp{uxTouch("key1", "PA8"), uxVoice("voice1"), uxLux("lux1"), uxDHT("dht1", "DHT22", "PA0"), uxCurtain("curtain1", "PA4", "PA5", "PB0")},
		Reads: []uxRead{{"触摸状态", "key1", "state", "key_state"}, {"语音命令", "voice1", "state", "voice_cmd"}, {"环境照度", "lux1", "lux", "lux_lx"}, {"室内温度", "dht1", "temperature", "temp_c"}, {"室内湿度", "dht1", "humidity", "humi_pct"}},
		Rules: []uxRule{
			{Cond: "voice_cmd == 1 || key_state == 1", Then: []uxOut{{"窗帘打开", "curtain1", "action", "open"}}},
			{Cond: "voice_cmd == 2", Then: []uxOut{{"窗帘关闭", "curtain1", "action", "close"}}},
			{Cond: "lux_lx > 500", Then: []uxOut{{"强光自动关帘", "curtain1", "action", "close"}}},
			{Cond: "lux_lx < 80", Then: []uxOut{{"弱光自动开帘", "curtain1", "action", "open"}}},
		},
	},
	{
		ID: "ux2-smart-humidifier-stm32", Name: "智能加湿控制", Badge: "STM32加湿器", Chip: "STM32F103C8T6", Title: "Humidifier",
		Desc:  "STM32F103C8T6 智能加湿器：DHT22 检测室内温湿度(PA0)、水位传感器防干烧(PA1)、BH1750 检测光照；OLED 显示湿度/温度/水位，USART1 上报；湿度低于阈值且水位正常时启动雾化加湿器(PA4)，缺水时切断电源继电器(PB0)并蜂鸣器(PB5)报警，温度高时小风扇(PA6)辅助扩散。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxLevel("level1", "PA1"), uxLux("lux1"), uxHumidifier("humid1", "PA4"), uxRelay("relay1", "PB0"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"室内湿度", "dht1", "humidity", "humi_pct"}, {"室内温度", "dht1", "temperature", "temp_c"}, {"水箱水位", "level1", "percent", "water_pct"}, {"环境照度", "lux1", "lux", "lux_lx"}},
		Rules: []uxRule{
			{Cond: "humi_pct < 50 && water_pct > 20", Then: []uxOut{{"雾化开启", "humid1", "speed", "100"}}, Else: []uxOut{{"雾化停止", "humid1", "speed", "0"}}},
			{Cond: "water_pct < 20", Then: []uxOut{{"切断加湿电源", "relay1", "on_off", "0"}, {"缺水报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"恢复供电", "relay1", "on_off", "1"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "temp_c > 30", Then: []uxOut{{"辅助风扇启动", "fan1", "speed", "60"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
		},
	},
	{
		ID: "ux2-multi-sensor-intrusion-alarm", Name: "多传感融合智能非法入侵报警", Badge: "多传感入侵报警", Chip: "STM32F103C8T6", Title: "Intrusion Alarm",
		Desc:  "STM32F103C8T6 多传感融合非法入侵报警：HC-SR501 人体感应(PB12)、HC-SR04 移动目标测距(PA0)、SW-420 震动传感器(PA1)、A3144 霍尔门磁(PB13)；OLED 显示人体/距离/震动/门磁，USART1 上报；多传感器加权确认后启动警笛继电器(PB0)、蜂鸣器(PB5)与警灯(PC13)，误报时保持静默。",
		Comps: []uxComp{uxPIR("pir1", "PB12"), uxUltrasonic("us1", "PA0"), uxVibration("vib1", "PA1"), uxHall("door1", "PB13"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"人体感应", "pir1", "motion", "motion"}, {"目标距离cm", "us1", "distance", "dist_cm"}, {"震动强度", "vib1", "value", "vib_val"}, {"门磁状态", "door1", "state", "door_state"}},
		Rules: []uxRule{
			{Cond: "(motion == 1 && dist_cm < 200 && dist_cm > 0) || vib_val > 1500 || door_state == 1", Then: []uxOut{{"警笛继电器启动", "relay1", "on_off", "1"}, {"报警蜂鸣器", "buzzer1", "on_off", "1"}, {"警灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"警笛关闭", "relay1", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"警灯灭", "led1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-self-balancing-car", Name: "二轮平衡车", Badge: "二轮平衡车", Chip: "STM32F103C8T6", Title: "Balance Car",
		Desc:  "STM32F103C8T6 二轮平衡车：MPU6050 采集俯仰/横滚姿态(I2C1)、HC-SR04 前方避障(PA0)、TTP223 启动/急停(PA8)、L298N 双路电机(PA6/PA7 PWM)、蜂鸣器(PB5)；OLED 显示角度/距离，USART1 上报；根据俯仰角差速驱动电机保持平衡，前方障碍立即刹停。",
		Comps: []uxComp{uxIMU("imu1"), uxUltrasonic("us1", "PA0"), uxTouch("key1", "PA8"), uxMotor("m1", "PA6"), uxMotor("m2", "PA7"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"俯仰角", "imu1", "pitch", "pitch"}, {"横滚角", "imu1", "roll", "roll"}, {"前方距离cm", "us1", "distance", "dist_cm"}, {"启动按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "key_state == 1 && !(dist_cm < 25 && dist_cm > 0)", Then: []uxOut{{"左轮驱动", "m1", "forward", "60"}, {"右轮驱动", "m2", "forward", "60"}, {"平衡提示音", "buzzer1", "off", "0"}}, Else: []uxOut{{"双轮刹停", "m1", "brake", "1"}, {"右轮刹停", "m2", "brake", "1"}}},
			{Cond: "pitch > 10", Then: []uxOut{{"前倾加速左轮", "m1", "forward", "80"}, {"前倾加速右轮", "m2", "forward", "40"}}},
			{Cond: "pitch < -10", Then: []uxOut{{"后仰调整左轮", "m1", "forward", "40"}, {"后仰调整右轮", "m2", "forward", "80"}}},
			{Cond: "dist_cm < 25 && dist_cm > 0", Then: []uxOut{{"避障急停", "m1", "brake", "1"}, {"避障急停右轮", "m2", "brake", "1"}, {"避障报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-heart-rate-oxygen", Name: "心率血氧检测", Badge: "心率血氧检测", Chip: "STM32F103C8T6", Title: "Heart O2",
		Desc:  "STM32F103C8T6 心率血氧检测：MAX30102 采集心率/血氧(I2C1 0x57)、DHT22 检测体温环境(PA0)、TTP223 测量启动(PA8)；OLED 显示心率/血氧/温度，USART1 上传健康数据；心率异常或血氧过低时蜂鸣器(PB5)与指示灯(PC13)报警，按键可启动单次测量。",
		Comps: []uxComp{uxBiomed("bio1"), uxDHT("dht1", "DHT22", "PA0"), uxTouch("key1", "PA8"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"心率BPM", "bio1", "heart_rate", "heart_rate"}, {"血氧SpO2", "bio1", "spo2", "spo2"}, {"环境温度", "dht1", "temperature", "temp_c"}, {"测量按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "heart_rate > 110 || heart_rate < 55 || spo2 < 92", Then: []uxOut{{"异常报警", "buzzer1", "on_off", "1"}, {"报警灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}, {"报警灯灭", "led1", "on_off", "0"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"开始测量提示", "buzzer1", "beep", "100"}, {"测量灯亮", "led1", "on_off", "1"}}},
		},
	},
	{
		ID: "ux2-smart-car", Name: "智能小车", Badge: "智能小车", Chip: "STM32F103C8T6", Title: "Smart Car",
		Desc:  "STM32F103C8T6 智能小车：两路 TCRT5000 红外循迹(PA1/PA2)、HC-SR04 超声波避障(PA0)、MPU6050 姿态检测(I2C1)、L298N 双电机(PA6/PA7 PWM)、SG90 云台舵机(PA4)、蜂鸣器(PB5)；OLED 显示距离/姿态，USART1 上报；自动循迹、避障停车与转向。",
		Comps: []uxComp{uxIRTrack("ir_l", "PA1"), uxIRTrack("ir_r", "PA2"), uxUltrasonic("us1", "PA0"), uxIMU("imu1"), uxMotor("m1", "PA6"), uxMotor("m2", "PA7"), uxServo("servo1", "PA4"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"左侧循迹", "ir_l", "state", "line_l"}, {"右侧循迹", "ir_r", "state", "line_r"}, {"前方距离cm", "us1", "distance", "dist_cm"}, {"俯仰角", "imu1", "pitch", "pitch"}},
		Rules: []uxRule{
			{Cond: "dist_cm < 20 && dist_cm > 0", Then: []uxOut{{"避障停车", "m1", "brake", "1"}, {"避障停车右轮", "m2", "brake", "1"}, {"避障报警", "buzzer1", "on_off", "1"}, {"云台扫描", "servo1", "angle", "90"}}, Else: []uxOut{{"正常前进左轮", "m1", "forward", "60"}, {"正常前进右轮", "m2", "forward", "60"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"云台回正", "servo1", "angle", "90"}}},
			{Cond: "line_l == 0 && line_r == 1", Then: []uxOut{{"偏右修正", "m1", "forward", "70"}, {"右轮减速", "m2", "stop", "1"}}},
			{Cond: "line_l == 1 && line_r == 0", Then: []uxOut{{"左轮减速", "m1", "stop", "1"}, {"偏左修正", "m2", "forward", "70"}}},
		},
	},
	{
		ID: "ux2-mine-gas-emergency", Name: "地下矿井气体浓度超标应急响应", Badge: "矿井气体应急", Chip: "STM32F103C8T6", Title: "Mine Safety",
		Desc:  "STM32F103C8T6 地下矿井气体应急响应：MQ-4 甲烷(PA0)、MQ-7 一氧化碳(PA1)、MQ-135 空气质量(PA4)、MQ-2 烟雾(PA5)、DHT22 温度(PA7)；OLED 显示浓度/温度，ESP-01S 无线串口(USART2 PA2/PA3)上报井上监控；任一气体超标启动主排风扇(PA6)、断电继电器(PB0)、蜂鸣器(PB5)并发送 ALARM 报文。",
		Comps: []uxComp{uxMQ("mq_ch4", "MQ-4", "PA0"), uxMQ("mq_co", "MQ-7", "PA1"), uxMQ("mq_air", "MQ-135", "PA4"), uxMQ("mq_smoke", "MQ-2", "PA5"), uxDHT("dht1", "DHT22", "PA7"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxWireless("wifi1")},
		Reads: []uxRead{{"甲烷浓度", "mq_ch4", "ppm", "ch4_ppm"}, {"一氧化碳浓度", "mq_co", "ppm", "co_ppm"}, {"空气质量", "mq_air", "ppm", "air_ppm"}, {"烟雾浓度", "mq_smoke", "ppm", "smoke_ppm"}, {"井下温度", "dht1", "temperature", "temp_c"}},
		Rules: []uxRule{
			{Cond: "ch4_ppm > 300 || co_ppm > 200 || air_ppm > 600 || smoke_ppm > 300", Then: []uxOut{{"主排风启动", "fan1", "speed", "100"}, {"应急断电", "relay1", "on_off", "0"}, {"声光报警", "buzzer1", "on_off", "1"}, {"上报井上报警", "wifi1", "value", "ALARM_GAS"}}, Else: []uxOut{{"排风关闭", "fan1", "speed", "0"}, {"恢复供电", "relay1", "on_off", "1"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "temp_c > 35", Then: []uxOut{{"高温排风", "fan1", "speed", "80"}}},
		},
	},
	{
		ID: "ux2-beverage-dispenser", Name: "自助餐饮智能饮品冲调控制", Badge: "智能饮品冲调", Chip: "STM32F103C8T6", Title: "Drink Maker",
		Desc:  "STM32F103C8T6 自助饮品冲调控制：DS18B20 检测水温(PA0)、两路水位传感器检测热水箱和糖浆箱(PA1/PA2)、TTP223 选杯确认(PA8)、水泵(PB8)、加热继电器(PB0)、28BYJ-48 步进搅拌/出杯(PA4~PA7)、蜂鸣器(PB5)；OLED 显示水温/水位，USART1 上报；水温达标且按键确认后自动出液、搅拌并提示。",
		Comps: []uxComp{uxDS18("ds1", "PA0"), uxLevel("level_hot", "PA1"), uxLevel("level_syrup", "PA2"), uxTouch("key1", "PA8"), uxPump("pump1", "PB8"), uxRelay("relay1", "PB0"), uxStepper("step1", "PA4", "PA5", "PA6", "PA7"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"水箱水温", "ds1", "temperature", "temp_c"}, {"热水箱水位", "level_hot", "percent", "hot_pct"}, {"糖浆箱水位", "level_syrup", "percent", "syrup_pct"}, {"选杯按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "key_state == 1 && temp_c >= 85 && hot_pct > 20 && syrup_pct > 10", Then: []uxOut{{"出液水泵启动", "pump1", "speed", "80"}, {"步进出杯搅拌", "step1", "steps", "512"}, {"完成提示音", "buzzer1", "beep", "100"}}, Else: []uxOut{{"水泵停止", "pump1", "speed", "0"}}},
			{Cond: "temp_c < 85", Then: []uxOut{{"加热开启", "relay1", "on_off", "1"}}, Else: []uxOut{{"加热停止", "relay1", "on_off", "0"}}},
			{Cond: "hot_pct < 20 || syrup_pct < 10", Then: []uxOut{{"缺料报警", "buzzer1", "on_off", "1"}, {"禁止出液", "pump1", "speed", "0"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-e-reader", Name: "电子阅读器", Badge: "电子阅读器", Chip: "STM32F103C8T6", Title: "E-Reader",
		Desc:  "STM32F103C8T6 电子阅读器：SPI1 TF 卡存放电子书文本(PA4)、TTP223 翻页键(PA8)与返回键(PA11)、BH1750 检测环境光(I2C1)；OLED 显示书名/页码/正文摘要，PWM 前光(PA6)自动调光；按键翻页蜂鸣器(PB5)轻提示，环境光不足自动抬升背光，休眠时关闭前光。",
		Comps: []uxComp{uxSD("sd1"), uxTouch("key1", "PA8"), uxTouch("key2", "PA11"), uxLux("lux1"), uxPWM("pwm1", "PA6"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"翻页按键", "key1", "state", "page_key"}, {"返回/休眠键", "key2", "state", "back_key"}, {"环境照度", "lux1", "lux", "lux_lx"}, {"电子书目录项", "sd1", "value", "book_size"}},
		Rules: []uxRule{
			{Cond: "page_key == 1", Then: []uxOut{{"翻页提示音", "buzzer1", "beep", "50"}, {"前光常亮", "pwm1", "duty", "90"}}},
			{Cond: "back_key == 1", Then: []uxOut{{"休眠关闭前光", "pwm1", "duty", "0"}}},
			{Cond: "lux_lx < 50", Then: []uxOut{{"自动提高背光", "pwm1", "duty", "80"}}, Else: []uxOut{{"白天降低背光", "pwm1", "duty", "25"}}},
		},
	},
	{
		ID: "ux2-voice-sorting-trash", Name: "智能语音分类垃圾桶", Badge: "语音分类垃圾桶", Chip: "STM32F103C8T6", Title: "Voice Trash",
		Desc:  "STM32F103C8T6 智能语音分类垃圾桶：SU-03T 语音识别可回收/不可回收垃圾(USART2)、TCRT5000 红外感应开盖(PA1)、HC-SR04 检测桶满(PA0)、两路 SG90 舵机(PA6/PA7)分别控制可回收与不可回收桶盖、蜂鸣器(PB5)；OLED 显示语音命令/距离，USART1 上报；语音或感应自动开对应桶盖，桶满报警。",
		Comps: []uxComp{uxVoice("voice1"), uxIRTrack("ir1", "PA1"), uxUltrasonic("us1", "PA0"), uxServo("servo1", "PA6"), uxServo("servo2", "PA7"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"语音分类命令", "voice1", "state", "voice_cmd"}, {"红外感应", "ir1", "state", "hand_state"}, {"桶内距离cm", "us1", "distance", "fill_cm"}},
		Rules: []uxRule{
			{Cond: "voice_cmd == 1", Then: []uxOut{{"可回收桶盖打开", "servo1", "angle", "90"}, {"不可回收关闭", "servo2", "angle", "0"}}},
			{Cond: "voice_cmd == 2", Then: []uxOut{{"可回收关闭", "servo1", "angle", "0"}, {"不可回收桶盖打开", "servo2", "angle", "90"}}},
			{Cond: "hand_state == 1", Then: []uxOut{{"感应开可回收桶盖", "servo1", "angle", "90"}}},
			{Cond: "fill_cm < 10", Then: []uxOut{{"桶满报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-game-community-terminal", Name: "游戏社区交流平台", Badge: "游戏社区互动终端", Chip: "STM32F103C8T6", Title: "Game Center",
		Desc:  "基于 SpringBoot + Vue 游戏社区交流网站平台的 TileMCU 下位机互动终端：STM32F103C8T6 通过 KY-023 双轴摇杆(PA0 ADC1)和 TTP223 确认键(PA8)采集玩家操作，WS2812 状态灯带(PA1)显示积分/胜负，OLED 显示战绩，蜂鸣器(PB5)提示，ESP-01S 无线串口(USART2)把成绩同步到游戏社区平台。",
		Comps: []uxComp{uxUltraInputHID("hid1", "PA0"), uxTouch("key1", "PA8"), uxWS2812("led1", "PA1"), uxBuzzer("buzzer1", "PB5"), uxWireless("wifi1")},
		Reads: []uxRead{{"摇杆X轴", "hid1", "x", "joy_x"}, {"确认按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "key_state == 1", Then: []uxOut{{"积分灯效", "led1", "on_off", "1"}, {"按键提示音", "buzzer1", "beep", "100"}, {"上传平台成绩", "wifi1", "value", "SCORE"}}, Else: []uxOut{{"灯效待机", "led1", "on_off", "0"}}},
			{Cond: "joy_x > 3000", Then: []uxOut{{"向右操作提示", "buzzer1", "beep", "50"}}},
		},
	},
	{
		ID: "ux2-building-energy-conservation", Name: "楼宇节能管理", Badge: "楼宇节能管理", Chip: "STM32F103C8T6", Title: "Building Energy",
		Desc:  "STM32F103C8T6 楼宇节能管理：DHT22 温湿度(PA0)、BH1750 照度(I2C1)、HC-SR501 人体存在(PB12)、INA219 楼层能耗监测(I2C1 0x40)；OLED 显示温湿度/照度/功率，USART1 上报能耗平台；有人且照度不足自动 PWM 调光走廊灯(PA6)并开启照明继电器(PB0)，高温且有人开启空调继电器(PB1)，功率超限蜂鸣器(PB5)告警。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxLux("lux1"), uxPIR("pir1", "PB12"), uxINA219("ina1"), uxPWM("pwm1", "PA6"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"楼层温度", "dht1", "temperature", "temp_c"}, {"楼层湿度", "dht1", "humidity", "humi_pct"}, {"环境照度", "lux1", "lux", "lux_lx"}, {"人体存在", "pir1", "motion", "motion"}, {"当前功率mW", "ina1", "power", "power_mw"}},
		Rules: []uxRule{
			{Cond: "motion == 1 && lux_lx < 120", Then: []uxOut{{"走廊灯调光80%", "pwm1", "duty", "80"}, {"照明回路开启", "relay1", "on_off", "1"}}, Else: []uxOut{{"走廊灯节能10%", "pwm1", "duty", "10"}, {"照明回路关闭", "relay1", "on_off", "0"}}},
			{Cond: "motion == 1 && temp_c > 26", Then: []uxOut{{"空调/新风开启", "relay2", "on_off", "1"}}, Else: []uxOut{{"空调关闭", "relay2", "on_off", "0"}}},
			{Cond: "power_mw > 3000", Then: []uxOut{{"能耗超限告警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"告警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-smart-home-control-stm32", Name: "智能家居控制", Badge: "STM32智能家居", Chip: "STM32F103C8T6", Title: "Smart Home",
		Desc:  "STM32F103C8T6 智能家居控制：DHT22 温湿度(PA0)、MQ-135 空气质量(PA1)、BH1750 光照(I2C1)、HC-SR501 人体感应(PB12)、TTP223 手动开关(PA8)；OLED 显示环境参数，USART1 上报；自动控制照明继电器(PB0)、空调/新风继电器(PB1)与三线窗帘(PA4/PA5/PB13 经驱动)，温度高或空气差启动通风。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxLux("lux1"), uxPIR("pir1", "PB12"), uxTouch("key1", "PA8"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxCurtain("curtain1", "PA4", "PA5", "PB13")},
		Reads: []uxRead{{"室内温度", "dht1", "temperature", "temp_c"}, {"室内湿度", "dht1", "humidity", "humi_pct"}, {"空气质量", "mq1", "ppm", "air_ppm"}, {"环境照度", "lux1", "lux", "lux_lx"}, {"人体状态", "pir1", "motion", "motion"}, {"手动开关", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "temp_c > 28 || air_ppm > 600", Then: []uxOut{{"新风/空调启动", "relay2", "on_off", "1"}}, Else: []uxOut{{"新风/空调关闭", "relay2", "on_off", "0"}}},
			{Cond: "lux_lx < 100 && motion == 1 || key_state == 1", Then: []uxOut{{"照明开启", "relay1", "on_off", "1"}, {"窗帘打开", "curtain1", "action", "open"}}, Else: []uxOut{{"照明关闭", "relay1", "on_off", "0"}, {"窗帘关闭", "curtain1", "action", "close"}}},
		},
	},
	{
		ID: "ux2-smart-blind-cane", Name: "智能导盲杖", Badge: "智能导盲杖", Chip: "STM32F103C8T6", Title: "Smart Cane",
		Desc:  "STM32F103C8T6 智能导盲杖：HC-SR04 前方障碍(PA0)、TCRT5000 低矮障碍/坑洼(PA1)、MPU6050 跌倒姿态(I2C1)、SW-420 敲击震动(PA2)、震动马达(PA6 PWM)、蜂鸣器(PB5)与照明灯(PC13)；OLED 显示距离/姿态，USART1 上报；障碍分级声振提醒，跌倒自动报警亮灯。",
		Comps: []uxComp{uxUltrasonic("us1", "PA0"), uxIRTrack("ir1", "PA1"), uxIMU("imu1"), uxVibration("vib1", "PA2"), uxMotor("motor1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"前方距离cm", "us1", "distance", "dist_cm"}, {"低矮障碍状态", "ir1", "state", "low_state"}, {"俯仰角", "imu1", "pitch", "pitch"}, {"敲击震动", "vib1", "value", "vib_val"}},
		Rules: []uxRule{
			{Cond: "dist_cm < 100 && dist_cm > 0 || low_state == 0", Then: []uxOut{{"蜂鸣提醒", "buzzer1", "on_off", "1"}, {"震动马达启动", "motor1", "forward", "1"}, {"照明灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}, {"震动停止", "motor1", "stop", "0"}, {"照明灯灭", "led1", "on_off", "0"}}},
			{Cond: "pitch > 45 || pitch < -45 || vib_val > 1800", Then: []uxOut{{"跌倒报警", "buzzer1", "on_off", "1"}, {"跌倒亮灯", "led1", "on_off", "1"}}},
		},
	},
	{
		ID: "ux2-tomato-greenhouse", Name: "西红柿大棚环境监测", Badge: "西红柿大棚", Chip: "STM32F103C8T6", Title: "Tomato House",
		Desc:  "STM32F103C8T6 西红柿大棚环境监测：SHT30 温湿度(I2C1 0x44)、BH1750 光照(I2C1 0x23)、FC-28 土壤湿度(PA0)、JW01 CO2(USART3 PB10/PB11)；OLED 显示温湿度/光照/土壤/CO2，USART1 上报；低温加热(PA5/PA7)，高温/高湿/高CO2排风(PA6)，土壤干自动滴灌(PB8)，强光关闭遮光帘(PA8/PA1/PA2)，异常蜂鸣器(PB5)告警。",
		Comps: []uxComp{uxSHT("sht1"), uxLux("lux1"), uxSoil("soil1", "PA0"), uxJW01("co2_1"), uxHeater("heat1", "PA5", "PA7"), uxFan("fan1", "PA6"), uxPump("pump1", "PB8"), uxCurtain("curtain1", "PA8", "PA1", "PA2"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"棚内温度", "sht1", "temperature", "temp_c"}, {"棚内湿度", "sht1", "humidity", "humi_pct"}, {"光照强度", "lux1", "lux", "lux_lx"}, {"土壤湿度", "soil1", "moisture", "soil_moisture"}, {"CO2浓度", "co2_1", "co2", "co2_ppm"}},
		Rules: []uxRule{
			{Cond: "temp_c < 18", Then: []uxOut{{"加热开启", "heat1", "high", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}}},
			{Cond: "temp_c > 30 || humi_pct > 80 || co2_ppm > 1000", Then: []uxOut{{"排风启动", "fan1", "speed", "80"}, {"环境告警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"排风停止", "fan1", "speed", "0"}, {"告警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "soil_moisture < 35", Then: []uxOut{{"滴灌水泵启动", "pump1", "speed", "80"}}, Else: []uxOut{{"水泵停止", "pump1", "speed", "0"}}},
			{Cond: "lux_lx > 3000", Then: []uxOut{{"遮光帘关闭", "curtain1", "action", "close"}}, Else: []uxOut{{"遮光帘打开", "curtain1", "action", "open"}}},
		},
	},
	{
		ID: "ux2-fingerprint-door-lock", Name: "指纹识别门锁", Badge: "指纹识别门锁", Chip: "STM32F103C8T6", Title: "Fingerprint Lock",
		Desc:  "STM32F103C8T6 指纹识别门锁：AS608 指纹模块(USART2)开锁、MFRC522 门禁卡备用(SPI1)、TTP223 室内手动开锁(PA8)、继电器门锁(PB0)、蜂鸣器(PB5)与状态灯(PC13)；OLED 显示验证结果，USART1 记录开锁日志；指纹或刷卡通过自动开锁，失败提示并保持锁定。",
		Comps: []uxComp{uxFingerprint("fp1"), uxRFID("rfid1", "PA4"), uxTouch("key1", "PA8"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"指纹匹配结果", "fp1", "match", "fp_match"}, {"门禁卡卡号", "rfid1", "uid", "card_id"}, {"手动开锁键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "fp_match > 0 || card_id > 0", Then: []uxOut{{"门锁开启", "relay1", "on_off", "1"}, {"开锁提示", "buzzer1", "beep", "100"}, {"状态灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"门锁保持", "relay1", "on_off", "0"}, {"状态灯灭", "led1", "on_off", "0"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"室内手动开锁", "relay1", "on_off", "1"}, {"提示音", "buzzer1", "beep", "100"}, {"状态灯亮", "led1", "on_off", "1"}}},
		},
	},
	{
		ID: "ux2-smart-home-voice", Name: "智能家居语音控制", Badge: "智能家居语音控制", Chip: "STM32F103C8T6", Title: "Voice Home",
		Desc:  "STM32F103C8T6 智能家居语音控制：SU-03T 离线语音识别(USART2)、DHT22 温湿度(PA0)、BH1750 光照(I2C1)；OLED 显示环境参数/语音命令，USART1 上报；语音命令控制照明继电器(PB0)、窗帘(PA4/PA5/PB13)与风扇(PA6)，温度过高自动通风，光照不足自动开灯。",
		Comps: []uxComp{uxVoice("voice1"), uxDHT("dht1", "DHT22", "PA0"), uxLux("lux1"), uxRelay("relay1", "PB0"), uxCurtain("curtain1", "PA4", "PA5", "PB13"), uxFan("fan1", "PA6")},
		Reads: []uxRead{{"语音命令", "voice1", "state", "voice_cmd"}, {"室内温度", "dht1", "temperature", "temp_c"}, {"室内湿度", "dht1", "humidity", "humi_pct"}, {"环境照度", "lux1", "lux", "lux_lx"}},
		Rules: []uxRule{
			{Cond: "voice_cmd == 1", Then: []uxOut{{"照明开启", "relay1", "on_off", "1"}}},
			{Cond: "voice_cmd == 2", Then: []uxOut{{"照明关闭", "relay1", "on_off", "0"}}},
			{Cond: "voice_cmd == 3", Then: []uxOut{{"窗帘打开", "curtain1", "action", "open"}}},
			{Cond: "voice_cmd == 4", Then: []uxOut{{"窗帘关闭", "curtain1", "action", "close"}}},
			{Cond: "temp_c > 29", Then: []uxOut{{"自动通风", "fan1", "speed", "80"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "lux_lx < 60", Then: []uxOut{{"自动补光", "relay1", "on_off", "1"}}},
		},
	},
	{
		ID: "ux2-pet-supplies-vending", Name: "宠物用品销售平台", Badge: "宠物用品售卖柜", Chip: "STM32F103C8T6", Title: "Pet Vending",
		Desc:  "基于微信小程序的宠物用品销售平台的 TileMCU 下位机智能售卖柜终端：STM32F103C8T6 通过 MFRC522 会员卡(SPI1)或 TTP223 选货确认(PA8)完成购买，继电器控制电子锁(PB0)，OLED 显示订单状态，蜂鸣器(PB5)提示，ESP-01S 无线串口同步销售平台并上报订单。",
		Comps: []uxComp{uxRFID("rfid1", "PA4"), uxTouch("key1", "PA8"), uxRelay("relay1", "PB0"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5"), uxWireless("wifi1")},
		Reads: []uxRead{{"会员卡卡号", "rfid1", "uid", "card_id"}, {"选货确认键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "card_id > 0 || key_state == 1", Then: []uxOut{{"售卖柜电子锁打开", "relay1", "on_off", "1"}, {"状态灯亮", "led1", "on_off", "1"}, {"订单提示音", "buzzer1", "beep", "100"}, {"上报订单", "wifi1", "value", "ORDER_OK"}}, Else: []uxOut{{"电子锁关闭", "relay1", "on_off", "0"}, {"状态灯灭", "led1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-single-phase-energy-storage", Name: "单相储能变流充放电", Badge: "单相储能变流", Chip: "STM32F103C8T6", Title: "Energy Storage",
		Desc:  "STM32F103C8T6 单相储能变流充放电：INA219 检测电池电压/电流/功率(I2C1 0x40)、ZMPT101B 交流电压采样(PA0)、NTC 监测功率管温度(PA1)；PWM 控制 Buck/Boost 占空比(PA5)、并网继电器(PB0)、散热风扇(PA6)、蜂鸣器(PB5)；OLED 显示电压/电流/功率/温度，USART1 上报；按电压自动切换充电/放电模式，过温或过流保护切断。",
		Comps: []uxComp{uxINA219("ina1"), uxPowerADC("ac1", "PA0"), uxNTC("ntc1", "PA1"), uxPWM("pwm1", "PA5"), uxRelay("relay1", "PB0"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"电池电压mV", "ina1", "voltage", "batt_mv"}, {"电池电流mA", "ina1", "current", "batt_ma"}, {"功率mW", "ina1", "power", "power_mw"}, {"功率管温度", "ntc1", "temperature", "temp_c"}, {"交流采样", "ac1", "rms", "ac_rms"}},
		Rules: []uxRule{
			{Cond: "temp_c > 60 || batt_ma > 3000", Then: []uxOut{{"保护切断并网", "relay1", "on_off", "0"}, {"散热风扇全速", "fan1", "speed", "100"}, {"过温过流报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"并网使能", "relay1", "on_off", "1"}, {"散热风扇运行", "fan1", "speed", "50"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "batt_mv < 12000", Then: []uxOut{{"充电模式PWM80%", "pwm1", "duty", "80"}}, Else: []uxOut{{"放电模式PWM40%", "pwm1", "duty", "40"}}},
		},
	},
	{
		ID: "ux2-baby-monitor", Name: "智能婴儿监护", Badge: "婴儿监护", Chip: "STM32F103C8T6", Title: "Baby Monitor",
		Desc:  "STM32F103C8T6 智能婴儿监护：DHT22 温湿度(PA0)、KY-037 哭声检测(PA1)、DS18B20 床温(PA3)、HC-SR501 体动感应(PB12)；OLED 显示温湿度/哭声/体动，USART1 上报；高温通风(PA4)、干燥加湿(PB8)、哭声或体动时蜂鸣器(PB5)与夜灯(PC13)提醒。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxSound("sound1", "PA1"), uxDS18("ds1", "PA3"), uxPIR("pir1", "PB12"), uxFan("fan1", "PA4"), uxHumidifier("humid1", "PB8"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"房间温度", "dht1", "temperature", "temp_c"}, {"房间湿度", "dht1", "humidity", "humi_pct"}, {"哭声强度", "sound1", "sound", "sound_val"}, {"床温", "ds1", "temperature", "bed_c"}, {"体动状态", "pir1", "motion", "motion"}},
		Rules: []uxRule{
			{Cond: "sound_val > 1800", Then: []uxOut{{"哭声提醒", "buzzer1", "on_off", "1"}, {"夜灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}, {"夜灯灭", "led1", "on_off", "0"}}},
			{Cond: "temp_c > 28 || bed_c > 30", Then: []uxOut{{"通风风扇启动", "fan1", "speed", "60"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "humi_pct < 45", Then: []uxOut{{"加湿开启", "humid1", "speed", "60"}}, Else: []uxOut{{"加湿关闭", "humid1", "speed", "0"}}},
			{Cond: "motion == 1", Then: []uxOut{{"体动夜灯", "led1", "on_off", "1"}}},
		},
	},
	{
		ID: "ux2-smart-speaker", Name: "家庭智能音箱", Badge: "家庭智能音箱", Chip: "STM32F103C8T6", Title: "Smart Speaker",
		Desc:  "STM32F103C8T6 家庭智能音箱：SU-03T 离线语音模块(USART2)识别播放/静音/切歌口令、DHT22 温湿度(PA0)、BH1750 光照(I2C1)；OLED 显示温湿度/语音命令，USART1 上报；语音控制功放继电器(PB0)与 PWM 氛围灯(PA6)，环境光不足自动降低氛围灯亮度。",
		Comps: []uxComp{uxVoice("voice1"), uxDHT("dht1", "DHT22", "PA0"), uxLux("lux1"), uxRelay("relay1", "PB0"), uxPWM("pwm1", "PA6")},
		Reads: []uxRead{{"语音命令", "voice1", "state", "voice_cmd"}, {"室内温度", "dht1", "temperature", "temp_c"}, {"室内湿度", "dht1", "humidity", "humi_pct"}, {"环境照度", "lux1", "lux", "lux_lx"}},
		Rules: []uxRule{
			{Cond: "voice_cmd == 1", Then: []uxOut{{"功放开启播放", "relay1", "on_off", "1"}, {"氛围灯点亮", "pwm1", "duty", "80"}}},
			{Cond: "voice_cmd == 2", Then: []uxOut{{"静音关闭功放", "relay1", "on_off", "0"}, {"氛围灯待机", "pwm1", "duty", "20"}}},
			{Cond: "lux_lx < 50", Then: []uxOut{{"夜间氛围灯", "pwm1", "duty", "30"}}, Else: []uxOut{{"白天氛围灯", "pwm1", "duty", "60"}}},
		},
	},
	{
		ID: "ux2-smart-wiper", Name: "智能雨刷器", Badge: "智能雨刷器", Chip: "STM32F103C8T6", Title: "Smart Wiper",
		Desc:  "STM32F103C8T6 智能雨刷器：FC-37 雨滴传感器检测雨量(PA0)、GL5528 光敏检测环境光(PA1)、DHT22 检测温度(PA2)；SG90 舵机(PA6)驱动雨刷摆动、玻璃水喷水继电器(PB0)、蜂鸣器(PB5)；OLED 显示雨量/温度，USART1 上报；根据雨量自动启停雨刷、喷洒玻璃水，大雨时高速摆动。",
		Comps: []uxComp{uxRain("rain1", "PA0"), uxLightADC("light1", "PA1"), uxDHT("dht1", "DHT22", "PA2"), uxServo("servo1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"雨量等级", "rain1", "percent", "rain_pct"}, {"环境光照", "light1", "lux", "lux_lx"}, {"车外温度", "dht1", "temperature", "temp_c"}, {"车外湿度", "dht1", "humidity", "humi_pct"}},
		Rules: []uxRule{
			{Cond: "rain_pct > 30", Then: []uxOut{{"雨刷高速摆动", "servo1", "angle", "120"}, {"喷玻璃水", "relay1", "on_off", "1"}}, Else: []uxOut{{"雨刷复位", "servo1", "angle", "0"}, {"喷水关闭", "relay1", "on_off", "0"}}},
			{Cond: "rain_pct > 80", Then: []uxOut{{"暴雨提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "temp_c < 5", Then: []uxOut{{"低温防冻提醒", "buzzer1", "beep", "100"}}},
		},
	},
	{
		ID: "ux2-whole-house-light", Name: "全屋智能灯控", Badge: "全屋智能灯控", Chip: "STM32F103C8T6", Title: "Whole House Light",
		Desc:  "STM32F103C8T6 全屋智能灯控：TTP223 客厅/卧室场景键(PA8/PA11)、BH1750 环境光(I2C1)、HC-SR501 人体感应(PB12)、四路 PWM 调光回路(PA6/PA7/PB0/PB1)；OLED 显示照度/人体/场景，USART1 上报；有人且暗时自动分区调光，按键切换会客/影院/睡眠场景，无人自动熄灯节能。",
		Comps: []uxComp{uxTouch("key1", "PA8"), uxTouch("key2", "PA11"), uxLux("lux1"), uxPIR("pir1", "PB12"), uxPWM("l1", "PA6"), uxPWM("l2", "PA7"), uxPWM("l3", "PB0"), uxPWM("l4", "PB1")},
		Reads: []uxRead{{"场景键1", "key1", "state", "key_state"}, {"场景键2", "key2", "state", "scene_key"}, {"环境照度", "lux1", "lux", "lux_lx"}, {"人体状态", "pir1", "motion", "motion"}},
		Rules: []uxRule{
			{Cond: "motion == 1 && lux_lx < 80", Then: []uxOut{{"客厅主灯80%", "l1", "duty", "80"}, {"餐厅灯60%", "l2", "duty", "60"}, {"走廊灯40%", "l3", "duty", "40"}, {"氛围灯30%", "l4", "duty", "30"}}, Else: []uxOut{{"客厅灯关闭", "l1", "duty", "0"}, {"餐厅灯关闭", "l2", "duty", "0"}, {"走廊灯关闭", "l3", "duty", "0"}, {"氛围灯关闭", "l4", "duty", "0"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"会客场景全亮", "l1", "duty", "100"}, {"餐厅全亮", "l2", "duty", "100"}, {"走廊全亮", "l3", "duty", "100"}, {"氛围暖光", "l4", "duty", "60"}}},
			{Cond: "scene_key == 1", Then: []uxOut{{"影院场景", "l1", "duty", "20"}, {"餐厅灯关", "l2", "duty", "0"}, {"走廊夜灯", "l3", "duty", "10"}, {"氛围灯柔光", "l4", "duty", "40"}}},
		},
	},
	{
		ID: "ux2-potted-plant-iot", Name: "盆栽智慧种养", Badge: "盆栽智慧种养", Chip: "STM32F103C8T6", Title: "Smart Pot",
		Desc:  "STM32F103C8T6 物联网盆栽智慧种养：FC-28 土壤湿度(PA0)、DHT22 温湿度(PA1)、BH1750 光照(I2C1)、水位传感器(PA4)、水泵(PB8)、PWM 补光灯(PA6)、ESP-01S 无线串口(USART2)上报云平台；OLED 显示土壤/温湿度/光照；土壤干且水箱有水自动浇水，光照不足补光，温度过高蜂鸣器(PB5)提示。",
		Comps: []uxComp{uxSoil("soil1", "PA0"), uxDHT("dht1", "DHT22", "PA1"), uxLux("lux1"), uxLevel("level1", "PA4"), uxPump("pump1", "PB8"), uxPWM("pwm1", "PA6"), uxWireless("wifi1"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"土壤湿度", "soil1", "moisture", "soil_moisture"}, {"环境温度", "dht1", "temperature", "temp_c"}, {"环境湿度", "dht1", "humidity", "humi_pct"}, {"光照强度", "lux1", "lux", "lux_lx"}, {"水箱水位", "level1", "percent", "water_pct"}},
		Rules: []uxRule{
			{Cond: "soil_moisture < 30 && water_pct > 20", Then: []uxOut{{"自动浇水", "pump1", "speed", "80"}}, Else: []uxOut{{"停止浇水", "pump1", "speed", "0"}}},
			{Cond: "lux_lx < 100", Then: []uxOut{{"补光灯开启", "pwm1", "duty", "70"}}, Else: []uxOut{{"补光灯待机", "pwm1", "duty", "10"}}},
			{Cond: "temp_c > 32 || water_pct < 15", Then: []uxOut{{"高温/缺水提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-smart-home-automation", Name: "智能家居自动化", Badge: "智能家居自动化", Chip: "STM32F103C8T6", Title: "Home Auto",
		Desc:  "STM32F103C8T6 智能家居自动化：DHT22 温湿度(PA0)、MQ-2 烟雾(PA1)、BH1750 光照(I2C1)、HC-SR501 人体感应(PB12)；OLED 显示温湿度/烟雾/光照，USART1 上报；有人且暗自动开灯并打开窗帘(PA4/PA5/PB13)，烟雾超标启动排风风扇(PA6)与新风继电器(PB1)并蜂鸣器(PB5)报警，高温通风。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-2", "PA1"), uxLux("lux1"), uxPIR("pir1", "PB12"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxCurtain("curtain1", "PA4", "PA5", "PB13"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"室内温度", "dht1", "temperature", "temp_c"}, {"室内湿度", "dht1", "humidity", "humi_pct"}, {"烟雾浓度", "mq1", "ppm", "smoke_ppm"}, {"环境照度", "lux1", "lux", "lux_lx"}, {"人体状态", "pir1", "motion", "motion"}},
		Rules: []uxRule{
			{Cond: "temp_c > 30", Then: []uxOut{{"高温通风", "fan1", "speed", "60"}}, Else: []uxOut{{"风扇待机", "fan1", "speed", "0"}}},
			{Cond: "smoke_ppm > 300", Then: []uxOut{{"排风全速", "fan1", "speed", "100"}, {"新风继电器开启", "relay2", "on_off", "1"}, {"烟雾报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"新风关闭", "relay2", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "lux_lx < 100 && motion == 1", Then: []uxOut{{"照明开启", "relay1", "on_off", "1"}, {"窗帘打开", "curtain1", "action", "open"}}, Else: []uxOut{{"照明关闭", "relay1", "on_off", "0"}, {"窗帘关闭", "curtain1", "action", "close"}}},
		},
	},
	{
		ID: "ux2-pet-feeder-simple", Name: "单片机宠物喂食", Badge: "宠物喂食单片机", Chip: "STM32F103C8T6", Title: "Pet Feeder",
		Desc:  "STM32F103C8T6 智能宠物喂食：DHT22 检测环境温湿度(PA0)、HC-SR501 感应宠物靠近(PB12)、TTP223 手动喂食(PA8)、SG90 舵机出粮门(PA6)、28BYJ-48 步进出粮(PA1/PA2/PA3/PA5)、饮水泵(PB8)、蜂鸣器(PB5)；OLED 显示温湿度/状态，USART1 上报；宠物靠近或按键时出粮并提示，湿度高时蜂鸣提醒防潮。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxPIR("pir1", "PB12"), uxTouch("key1", "PA8"), uxServo("servo1", "PA6"), uxStepper("step1", "PA1", "PA2", "PA3", "PA5"), uxPump("pump1", "PB8"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"环境温度", "dht1", "temperature", "temp_c"}, {"环境湿度", "dht1", "humidity", "humi_pct"}, {"宠物靠近", "pir1", "motion", "motion"}, {"手动按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "key_state == 1 || motion == 1", Then: []uxOut{{"出粮门打开", "servo1", "angle", "90"}, {"步进出粮", "step1", "steps", "512"}, {"喂食提示", "buzzer1", "beep", "100"}, {"饮水泵工作", "pump1", "speed", "50"}}, Else: []uxOut{{"出粮门关闭", "servo1", "angle", "0"}, {"饮水泵停止", "pump1", "speed", "0"}}},
			{Cond: "humi_pct > 80 || temp_c > 35", Then: []uxOut{{"防潮提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}}},
		},
	},
}
