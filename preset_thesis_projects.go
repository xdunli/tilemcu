//go:build !js

package main

// 30 graduation / course-design example projects requested by the user.
// Every project is built natively from TileMCU block graphs through the shared
// uxSpec -> buildUxProject pipeline (no imported C dumps, no custom C blocks).

func uxThesisRadar(inst, pin string) uxComp {
	return uxComp{Key: inst, Label: "LD2410 毫米波人体存在雷达 (" + pin + " OUT)", Component: "radar", Instance: inst, Model: "LD2410", Bus: "GPIO", Address: "-", Pin: pin}
}

func uxThesisLoRa(inst string) uxComp {
	return uxComp{Key: inst, Label: "E32 433M LoRa 串口透传模块 (USART2 PA2/PA3)", Component: "wireless_uart", Instance: inst, Model: "E32-433T20D", Bus: "USART2", Address: "-", Pin: "-", TX: "PA2", RX: "PA3"}
}

func uxThesisVoice(inst string) uxComp {
	return uxComp{Key: inst, Label: "SU-03T 离线语音串口模块 (USART2 PA2/PA3)", Component: "wireless_uart", Instance: inst, Model: "SU-03T", Bus: "USART2", Address: "-", Pin: "-", TX: "PA2", RX: "PA3"}
}

func uxThesisUltrasonic(inst, trig, echo string) uxComp {
	return uxComp{Key: inst, Label: "HC-SR04 超声波 (TRIG " + trig + " / ECHO " + echo + ")", Component: "ultrasonic", Instance: inst, Model: "HC-SR04", Bus: "GPIO", Address: "-", Pin: trig, Pin2: echo}
}

func uxThesisMotor2(inst, pin, pin2 string) uxComp {
	return uxComp{Key: inst, Label: "L298N 直流电机 (" + pin + "/" + pin2 + " 正反转)", Component: "motor", Instance: inst, Model: "L298N", Bus: "TIM3", Address: "-", Pin: pin, Pin2: pin2}
}

func uxThesisButton(inst, pin string) uxComp {
	return uxTouch(inst, pin)
}

var thesisProjectsA = []uxSpec{
	{
		ID: "thesis-smart-desk-lamp", Name: "智能台灯", Badge: "智能台灯", Chip: "STM32F103C8T6", Title: "SmartLamp",
		Desc:  "STM32F103C8T6 智能护眼台灯：BH1750 光照(I2C1 PB6/PB7 0x23)、HC-SR04 坐姿测距(Trig PA1)、TTP223 触摸按键(PA4)、PA6(TIM3_CH1) PWM 调光输出、PB5 蜂鸣器；OLED 显示照度/距离/按键状态，USART1 周期遥测；触摸开灯后按照度自动调光（暗环境 100%、亮环境 45%），坐姿距离小于 30cm 蜂鸣提醒。",
		Comps: []uxComp{uxLux("lux1"), uxThesisUltrasonic("us1", "PA1", "PB0"), uxTouch("key1", "PA4"), uxPWM("pwm1", "PA6"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"环境照度", "lux1", "lux", "lux_lx"}, {"坐姿距离cm", "us1", "distance", "dist_cm"}, {"触摸状态", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "key_state == 1 && lux_lx < 300", Then: []uxOut{{"暗环境全亮调光", "pwm1", "duty", "100"}}},
			{Cond: "key_state == 1 && lux_lx >= 300", Then: []uxOut{{"亮环境节能调光", "pwm1", "duty", "45"}}},
			{Cond: "key_state == 0", Then: []uxOut{{"台灯关闭", "pwm1", "duty", "0"}}},
			{Cond: "dist_cm > 0 && dist_cm < 30", Then: []uxOut{{"坐姿过近提醒", "buzzer1", "beep", "200"}}},
		},
	},
	{
		ID: "thesis-smart-sit-cushion", Name: "智慧提醒坐垫", Badge: "智慧坐垫", Chip: "STM32F103C8T6", Title: "SitCushion",
		Desc:  "STM32F103C8T6 智慧提醒坐垫：HX711 称重传感器(PA0/PA1)检测坐姿压力与久坐、SW-420 震动传感器(PA4)判断身体活动、DHT11(PA5)采集坐垫温湿度；OLED 显示体重/活动/温湿度，USART1 上报；压力大于 400g 且长期无活动时 LED(PC13)与蜂鸣器(PB5)提醒起身，温度高于 30℃ 自动启动通风风扇(PA6)。",
		Comps: []uxComp{uxWeight("hx1", "PA0", "PA1"), uxVibration("vib1", "PA4"), uxDHT("dht1", "DHT11", "PA5"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5"), uxFan("fan1", "PA6")},
		Reads: []uxRead{{"坐垫压力g", "hx1", "weight", "weight_g"}, {"活动震动", "vib1", "value", "vib_state"}, {"坐垫温度", "dht1", "temperature", "temp_c"}, {"坐垫湿度", "dht1", "humidity", "humi_pct"}},
		Rules: []uxRule{
			{Cond: "weight_g > 400 && vib_state == 0", Then: []uxOut{{"久坐提醒蜂鸣", "buzzer1", "beep", "150"}, {"久坐指示灯", "led1", "on_off", "1"}}},
			{Cond: "weight_g <= 400", Then: []uxOut{{"离座关闭提醒", "buzzer1", "on_off", "0"}, {"离座关灯", "led1", "on_off", "0"}}},
			{Cond: "temp_c > 30", Then: []uxOut{{"坐垫通风启动", "fan1", "speed", "60"}}, Else: []uxOut{{"通风关闭", "fan1", "speed", "0"}}},
		},
	},
	{
		ID: "thesis-indoor-env-monitor", Name: "室内环境监测", Badge: "室内环境监测", Chip: "STM32F103C8T6", Title: "IndoorEnv",
		Desc:  "STM32F103C8T6 室内环境监测系统：DHT11(PA0)测温湿度、MQ-135(PA1)测空气质量、SCD41(I2C1 0x62)测 CO2、BH1750(I2C1 0x23)测光照；OLED 显示温度/湿度/CO2/空气质量/照度，USART1 周期遥测；CO2>1200ppm 或异味超标启动排风风扇(PA6)，温度>30℃ 蜂鸣报警(PB5)，照度不足 150lx 自动补光指示灯(PC13)。",
		Comps: []uxComp{uxDHT("dht1", "DHT11", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxSCD41("scd1"), uxLux("lux1"), uxLED("led1", "PC13"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"室内温度", "dht1", "temperature", "temp_c"}, {"室内湿度", "dht1", "humidity", "humi_pct"}, {"CO2浓度", "scd1", "co2", "co2_ppm"}, {"空气质量", "mq1", "ppm", "air_ppm"}, {"光照强度", "lux1", "lux", "lux_lx"}},
		Rules: []uxRule{
			{Cond: "co2_ppm > 1200 || air_ppm > 600", Then: []uxOut{{"排风风扇高速", "fan1", "speed", "80"}}, Else: []uxOut{{"排风停止", "fan1", "speed", "0"}}},
			{Cond: "temp_c > 30", Then: []uxOut{{"高温报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "lux_lx < 150", Then: []uxOut{{"补光指示开启", "led1", "on_off", "1"}}, Else: []uxOut{{"补光指示关闭", "led1", "on_off", "0"}}},
		},
	},
	{
		ID: "thesis-smart-sleep-monitor", Name: "智能睡眠监测", Badge: "睡眠监测", Chip: "STM32F103C8T6", Title: "SleepCare",
		Desc:  "STM32F103C8T6 智能睡眠监测系统：MAX30102(I2C1 0x57)采集心率与血氧、KY-037 声音传感器(PA0)识别打鼾/呼吸声、DHT22(PA1)采集卧室温湿度；OLED 显示心率/血氧/噪声/温度，USART1 上报；心率异常或血氧<92% 蜂鸣器(PB5)报警，鼾声过大点亮夜灯(PC13)，室温>27℃ 启动通风风扇(PA6)。",
		Comps: []uxComp{uxBiomed("bio1"), uxSound("sound1", "PA0"), uxDHT("dht1", "DHT22", "PA1"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5"), uxFan("fan1", "PA6")},
		Reads: []uxRead{{"心率BPM", "bio1", "heart_rate", "heart_bpm"}, {"血氧%", "bio1", "spo2", "spo2_pct"}, {"鼾声强度", "sound1", "sound", "sound_val"}, {"卧室温度", "dht1", "temperature", "temp_c"}},
		Rules: []uxRule{
			{Cond: "heart_bpm > 0 && (heart_bpm < 50 || heart_bpm > 110 || spo2_pct < 92)", Then: []uxOut{{"睡眠异常报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "sound_val > 55", Then: []uxOut{{"打鼾夜灯亮起", "led1", "on_off", "1"}}, Else: []uxOut{{"夜灯熄灭", "led1", "on_off", "0"}}},
			{Cond: "temp_c > 27", Then: []uxOut{{"卧室通风启动", "fan1", "speed", "60"}}, Else: []uxOut{{"通风关闭", "fan1", "speed", "0"}}},
		},
	},
	{
		ID: "thesis-attendance-system", Name: "考勤系统", Badge: "考勤系统", Chip: "STM32F103C8T6", Title: "Attendance",
		Desc:  "STM32F103C8T6 考勤系统：AS608 指纹模块(USART2 PA2/PA3)比对指纹、MFRC522 RFID(SPI1 CS PA4)读取工号卡、USART3(PB10/PB11) WiFi/串口模块上报考勤记录；OLED 显示指纹匹配/工号卡/指纹ID，USART1 调试输出；验证成功打开门锁继电器(PB12)、蜂鸣器提示(PB5)并点亮状态灯(PC13)。",
		Comps: []uxComp{uxFingerprint("fp1"), uxRFID("rfid1", "PA4"), uxRelay("lock1", "PB12"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13"), uxWirelessBus("wifi1", "USART3", "PB10", "PB11")},
		Reads: []uxRead{{"指纹比对", "fp1", "match", "fp_match"}, {"指纹模板ID", "fp1", "fingerprint_id", "fp_id"}, {"考勤卡号", "rfid1", "uid", "card_id"}, {"寻卡状态", "rfid1", "state", "card_state"}},
		Rules: []uxRule{
			{Cond: "fp_match > 0 || card_state > 0 || card_id > 0", Then: []uxOut{{"考勤成功开锁", "lock1", "on_off", "1"}, {"考勤提示音", "buzzer1", "beep", "100"}, {"状态灯亮", "led1", "on_off", "1"}, {"上报考勤记录", "wifi1", "value", "ATTEND_OK"}}, Else: []uxOut{{"门锁保持关闭", "lock1", "on_off", "0"}, {"状态灯灭", "led1", "on_off", "0"}}},
			{Cond: "fp_match == 0 && card_state == 0 && card_id == 0", Then: []uxOut{{"无考勤记录关闭蜂鸣", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "thesis-bluetooth-music-keyboard", Name: "蓝牙音乐频谱电子琴", Badge: "蓝牙电子琴", Chip: "STM32F103C8T6", Title: "BLE Piano",
		Desc:  "STM32F103C8T6 蓝牙音乐频谱灯式电子琴：HC-05 蓝牙串口模块(USART2 PA2/PA3)接收手机伴奏/命令、KY-037 声音传感器(PA0)采集音乐强度、TTP223 触摸琴键(PA4/PA5)、PA6 PWM 驱动频谱灯条、PB1 节拍指示灯、PB5 蜂鸣器发声；OLED 显示声强/琴键/蓝牙数据长度，USART1 遥测；声强越高频谱灯越亮，按键触发对应音阶与节拍灯。",
		Comps: []uxComp{uxSound("sound1", "PA0"), uxTouch("key1", "PA4"), uxTouch("key2", "PA5"), uxPWM("pwm1", "PA6"), uxLED("led1", "PB1"), uxBuzzer("buzzer1", "PB5"), uxWireless("ble1")},
		Reads: []uxRead{{"音乐声强", "sound1", "sound", "sound_level"}, {"琴键1", "key1", "state", "key_state"}, {"琴键2", "key2", "state", "key2_state"}, {"蓝牙接收长度", "ble1", "len", "ble_len"}},
		Rules: []uxRule{
			{Cond: "sound_level > 60", Then: []uxOut{{"频谱灯全亮", "pwm1", "duty", "100"}}, Else: []uxOut{{"频谱灯呼吸", "pwm1", "duty", "30"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"琴键1发声", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"琴键1静音", "buzzer1", "on_off", "0"}}},
			{Cond: "key2_state == 1", Then: []uxOut{{"节拍灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"节拍灯灭", "led1", "on_off", "0"}}},
			{Cond: "ble_len > 0", Then: []uxOut{{"蓝牙伴奏频谱点亮", "pwm1", "duty", "80"}}},
		},
	},
	{
		ID: "thesis-bus-gps-announcer", Name: "公交自动报站", Badge: "公交报站", Chip: "STM32F103C8T6", Title: "BusStop",
		Desc:  "STM32F103C8T6 公交车卫星定位自动报站系统：ATGM336H GNSS 模块(USART3 PB10/PB11)接收 NMEA 定位数据、USART2(PA2/PA3)接语音播报/无线模块；OLED 显示经纬度/卫星数/报站状态，USART1 上报；定位有效且卫星数≥4 时自动触发语音播报、点亮到站指示灯(PC13)并蜂鸣提示(PB5)。",
		Comps: []uxComp{uxGNSS("gnss1"), uxWirelessBus("ann1", "USART2", "PA2", "PA3"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"经度", "gnss1", "longitude", "gps_lon"}, {"纬度", "gnss1", "latitude", "gps_lat"}, {"卫星数", "gnss1", "satellites", "gps_sat"}},
		Rules: []uxRule{
			{Cond: "gps_sat >= 4 && gps_lon != 0 && gps_lat != 0", Then: []uxOut{{"语音播报下一站", "ann1", "value", "NEXT_STOP_ANNOUNCE"}, {"到站指示灯亮", "led1", "on_off", "1"}, {"到站提示音", "buzzer1", "beep", "150"}}, Else: []uxOut{{"到站指示灯灭", "led1", "on_off", "0"}}},
			{Cond: "gps_sat < 4", Then: []uxOut{{"无定位待机提示", "ann1", "value", "GPS_SEARCHING"}}},
		},
	},
	{
		ID: "thesis-headlight-tri-function", Name: "汽车前大灯三功能模拟", Badge: "车灯行为模拟", Chip: "STM32F103C8T6", Title: "Headlight",
		Desc:  "面向 MCU-less 汽车前大灯上位机行为模拟的三功能(ST tri-function)STM32 终端：光敏电阻(PA0)采集环境照度、HC-SR04(PA1)检测对向来车距离、TTP223(PA4)切换手动/自动模式；PA6 PWM 模拟近光/自适应远光输出、PB1 独立转向/示廓灯、PB5 蜂鸣提示、PC13 自动模式灯；OLED 显示照度/车距/模式，USART1 上报上位机；实现自动近光、远光切换、来车防眩警示三个功能。",
		Comps: []uxComp{uxLightADC("light1", "PA0"), uxThesisUltrasonic("us1", "PA1", "PB0"), uxTouch("key1", "PA4"), uxPWM("beam1", "PA6"), uxLED("turn1", "PB1"), uxBuzzer("buzzer1", "PB5"), uxLED("auto1", "PC13")},
		Reads: []uxRead{{"环境照度", "light1", "lux", "lux_lx"}, {"前车距离cm", "us1", "distance", "dist_cm"}, {"模式按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "lux_lx < 200 && dist_cm > 80", Then: []uxOut{{"自动近光灯60%", "beam1", "duty", "60"}, {"自动模式灯", "auto1", "on_off", "1"}}, Else: []uxOut{{"车灯待机", "beam1", "duty", "0"}, {"自动模式灯", "auto1", "on_off", "0"}}},
			{Cond: "lux_lx < 50 && (dist_cm == 0 || dist_cm > 120)", Then: []uxOut{{"远光灯全亮", "beam1", "duty", "100"}}},
			{Cond: "dist_cm > 0 && dist_cm < 60", Then: []uxOut{{"来车防眩警示灯", "turn1", "on_off", "1"}, {"来车警示音", "buzzer1", "beep", "100"}}, Else: []uxOut{{"警示灯关闭", "turn1", "on_off", "0"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"手动强制近光", "beam1", "duty", "50"}, {"手动指示灯", "turn1", "on_off", "1"}}},
		},
	},
	{
		ID: "thesis-aquaculture-env-control", Name: "养殖环境监控", Badge: "养殖环境控制", Chip: "STM32F103C8T6", Title: "AquaFarm",
		Desc:  "STM32F103C8T6 养殖环境监测与控制：DS18B20 水温(PA0)、SEN0237 溶解氧(PA1)、PH-4502C 酸碱度(PA4)、水位传感器(PA5)、ESP-01S WiFi(USART2 PA2/PA3)上报云平台；OLED 显示水温/溶氧/pH/水位，USART1 调试；溶氧<5 或水温>30℃ 启动增氧泵(PA6)并声光报警(PB5)，水温<22℃ 启动加热继电器(PB12)，pH 异常远程告警。",
		Comps: []uxComp{uxDS18("ds1", "PA0"), uxDO("do1", "PA1"), uxPH("ph1", "PA4"), uxLevel("lvl1", "PA5"), uxPump("pump1", "PA6"), uxRelay("heat1", "PB12"), uxBuzzer("buzzer1", "PB5"), uxWireless("wifi1")},
		Reads: []uxRead{{"养殖水温", "ds1", "temperature", "water_temp"}, {"溶解氧", "do1", "do", "do_mg"}, {"pH值", "ph1", "ph", "ph_val"}, {"水位%", "lvl1", "percent", "water_pct"}},
		Rules: []uxRule{
			{Cond: "do_mg < 5 || water_temp > 30", Then: []uxOut{{"增氧泵全速", "pump1", "speed", "100"}, {"增氧报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"增氧泵停止", "pump1", "speed", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "water_temp < 22", Then: []uxOut{{"开启加热", "heat1", "on_off", "1"}}, Else: []uxOut{{"关闭加热", "heat1", "on_off", "0"}}},
			{Cond: "ph_val < 6 || ph_val > 9 || do_mg < 4", Then: []uxOut{{"水质异常上报", "wifi1", "value", "WATER_ALARM"}}},
		},
	},
}