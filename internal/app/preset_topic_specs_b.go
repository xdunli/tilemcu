//go:build !js

package app

// Batch 2 of user-requested project examples: entries 37-72.
var topicProjectsPart2 = []uxSpec{
	{
		ID: "ux2-baby-crib-monitor", Name: "婴儿床智能监测", Badge: "婴儿床监测", Chip: "STM32F103C8T6", Title: "Baby Crib",
		Desc:  "STM32F103C8T6 婴儿床智能监测：DHT22 床周温湿度(PA0)、KY-037 哭声检测(PA1)、HC-SR501 婴儿活动(PB12)、HX711 称重监测床垫压力(PA2/PA3)；OLED 显示温湿度/哭声/活动，USART1 上报；哭声触发安抚摇床电机(PA6)、蜂鸣器(PB5)与夜灯(PC13)，高温通风(PA4)、干燥加湿(PA5)。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxSound("sound1", "PA1"), uxPIR("pir1", "PB12"), uxWeight("hx1", "PA2", "PA3"), uxMotor("motor1", "PA6"), uxFan("fan1", "PA4"), uxHumidifier("humid1", "PA5"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"床周温度", "dht1", "temperature", "temp_c"}, {"床周湿度", "dht1", "humidity", "humi_pct"}, {"哭声强度", "sound1", "sound", "sound_val"}, {"婴儿活动", "pir1", "motion", "motion"}, {"床垫压力g", "hx1", "weight", "baby_g"}},
		Rules: []uxRule{
			{Cond: "sound_val > 1800", Then: []uxOut{{"安抚摇床启动", "motor1", "forward", "1"}, {"哭声提醒", "buzzer1", "beep", "100"}, {"夜灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"摇床停止", "motor1", "stop", "0"}}},
			{Cond: "temp_c > 28", Then: []uxOut{{"通风风扇启动", "fan1", "speed", "50"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "humi_pct < 45", Then: []uxOut{{"加湿开启", "humid1", "speed", "60"}}, Else: []uxOut{{"加湿关闭", "humid1", "speed", "0"}}},
			{Cond: "motion == 1", Then: []uxOut{{"活动夜灯", "led1", "on_off", "1"}}},
		},
	},
	{
		ID: "ux2-pet-adoption-terminal", Name: "宠物领养救助管理", Badge: "宠物领养终端", Chip: "STM32F103C8T6", Title: "Pet Rescue",
		Desc:  "基于 Springboot 宠物领养救助管理系统的 TileMCU 下位机救助站笼舍终端：DHT22 温湿度(PA0)、MQ-135 异味(PA1)、HC-SR501 活动感应(PB12)、水位传感器(PA4)；OLED 显示温湿度/异味/水位，ESP-01S 无线串口(USART2 PA2/PA3)同步救助管理平台；饮水不足自动补水泵(PB8)，高温或异味启动排风风扇(PA6)并蜂鸣器(PB5)提示。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxPIR("pir1", "PB12"), uxLevel("level1", "PA4"), uxPump("pump1", "PB8"), uxFan("fan1", "PA6"), uxWireless("wifi1"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"笼舍温度", "dht1", "temperature", "temp_c"}, {"笼舍湿度", "dht1", "humidity", "humi_pct"}, {"异味浓度", "mq1", "ppm", "air_ppm"}, {"饮水水位", "level1", "percent", "water_pct"}, {"宠物活动", "pir1", "motion", "motion"}},
		Rules: []uxRule{
			{Cond: "water_pct < 30", Then: []uxOut{{"自动补水", "pump1", "speed", "80"}}, Else: []uxOut{{"补水泵停止", "pump1", "speed", "0"}}},
			{Cond: "air_ppm > 500 || temp_c > 30", Then: []uxOut{{"排风启动", "fan1", "speed", "80"}, {"环境提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"排风关闭", "fan1", "speed", "0"}, {"提醒关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-school-home-collab", Name: "中小学家校协作平台", Badge: "家校协作终端", Chip: "STM32F103C8T6", Title: "School Link",
		Desc:  "基于微信小程序中小学家校协作综合管理平台的 TileMCU 下位机校园终端：STM32F103C8T6 通过 MFRC522 学生卡签到(SPI1)、TTP223 家长留言确认(PA8)；OLED 显示签到/留言状态，蜂鸣器(PB5)提示，状态灯(PC13)指示，ESP-01S 无线串口(USART2)把考勤与留言确认同步到微信小程序家校平台。",
		Comps: []uxComp{uxRFID("rfid1", "PA4"), uxTouch("key1", "PA8"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5"), uxWireless("wifi1")},
		Reads: []uxRead{{"学生卡卡号", "rfid1", "uid", "card_id"}, {"家长确认键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "card_id > 0", Then: []uxOut{{"签到提示音", "buzzer1", "beep", "100"}, {"状态灯亮", "led1", "on_off", "1"}, {"上报家校平台签到", "wifi1", "value", "CHECKIN"}}, Else: []uxOut{{"状态灯灭", "led1", "on_off", "0"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"留言确认提示", "buzzer1", "beep", "100"}, {"上报留言确认", "wifi1", "value", "MSG_ACK"}}},
		},
	},
	{
		ID: "ux2-fire-theft-alarm", Name: "防火防盗报警器", Badge: "防火防盗报警器", Chip: "STM32F103C8T6", Title: "Fire & Theft",
		Desc:  "STM32F103C8T6 防火防盗报警器：MQ-2 烟雾(PA0)、火焰传感器(PA1)、DHT22 温度(PA2)、HC-SR501 人体感应(PB12)、A3144 霍尔门磁(PB13)；OLED 显示烟雾/温度/人体/门磁，USART1 上报；烟雾、明火或高温启动警笛继电器(PB0)、蜂鸣器(PB5)与警灯(PC13)，布防状态下非法开门或有人闯入同样报警。",
		Comps: []uxComp{uxMQ("mq1", "MQ-2", "PA0"), uxFlame("flame1", "PA1"), uxDHT("dht1", "DHT22", "PA2"), uxPIR("pir1", "PB12"), uxHall("door1", "PB13"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"烟雾浓度", "mq1", "ppm", "smoke_ppm"}, {"火焰状态", "flame1", "state", "flame_state"}, {"室内温度", "dht1", "temperature", "temp_c"}, {"人体感应", "pir1", "motion", "motion"}, {"门磁状态", "door1", "state", "door_state"}},
		Rules: []uxRule{
			{Cond: "smoke_ppm > 300 || flame_state == 1 || temp_c > 55", Then: []uxOut{{"警笛继电器启动", "relay1", "on_off", "1"}, {"火灾蜂鸣报警", "buzzer1", "on_off", "1"}, {"警灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"警笛关闭", "relay1", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"警灯灭", "led1", "on_off", "0"}}},
			{Cond: "motion == 1 && door_state == 1", Then: []uxOut{{"防盗警笛启动", "relay1", "on_off", "1"}, {"防盗蜂鸣报警", "buzzer1", "on_off", "1"}, {"防盗警灯", "led1", "on_off", "1"}}},
		},
	},
	{
		ID: "ux2-container-inspection", Name: "集装箱智能检测", Badge: "集装箱智能检测", Chip: "STM32F103C8T6", Title: "Container",
		Desc:  "STM32F103C8T6 集装箱智能检测：DHT22 箱内温湿度(PA0)、MQ-2 烟雾(PA1)、A3144 箱门霍尔(PA4)、MPU6050 箱体倾斜/震动(I2C1)、ATGM336H GPS 定位(USART3 PB10/PB11)、ESP-01S 无线串口(USART2 PA2/PA3)；OLED 显示温湿度/门磁/姿态，蜂鸣器(PB5)、报警继电器(PB0)；开门、超温、烟雾或异常倾斜时报警并上报平台。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-2", "PA1"), uxHall("door1", "PA4"), uxIMU("imu1"), uxGNSS("gps1"), uxWireless("wifi1"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"箱内温度", "dht1", "temperature", "temp_c"}, {"箱内湿度", "dht1", "humidity", "humi_pct"}, {"烟雾浓度", "mq1", "ppm", "smoke_ppm"}, {"箱门状态", "door1", "state", "door_state"}, {"箱体俯仰角", "imu1", "pitch", "pitch"}, {"GPS纬度", "gps1", "latitude", "gps_lat"}},
		Rules: []uxRule{
			{Cond: "door_state == 1 || smoke_ppm > 300 || temp_c > 50 || pitch > 20 || pitch < -20", Then: []uxOut{{"报警继电器启动", "relay1", "on_off", "1"}, {"蜂鸣报警", "buzzer1", "on_off", "1"}, {"上报异常", "wifi1", "value", "CONTAINER_ALARM"}}, Else: []uxOut{{"报警关闭", "relay1", "on_off", "0"}, {"蜂鸣关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "humi_pct > 80", Then: []uxOut{{"高湿提醒", "buzzer1", "beep", "100"}, {"上报高湿", "wifi1", "value", "HIGH_HUMI"}}},
		},
	},
	{
		ID: "ux2-ai-elderly-home", Name: "智慧助老智能家居", Badge: "智慧助老", Chip: "STM32F103C8T6", Title: "Elderly Care",
		Desc:  "STM32F103C8T6 智慧助老智能家居：HC-SR501 活动感应(PB12)、MPU6050 跌倒姿态(I2C1)、DHT22 温湿度(PA0)、MQ-135 空气质量(PA1)、MAX30102 心率血氧(I2C1 0x57)、TTP223 紧急呼叫(PA8)；OLED 显示心率/血氧/姿态，ESP-01S 无线串口(USART2)上报家属平台；跌倒、心率异常、血氧低或按键立即启动呼叫继电器(PB0)、蜂鸣器(PB5)并发送 SOS，空气差启动新风风扇(PA6)。",
		Comps: []uxComp{uxPIR("pir1", "PB12"), uxIMU("imu1"), uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxBiomed("bio1"), uxTouch("key1", "PA8"), uxRelay("relay1", "PB0"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxWireless("wifi1")},
		Reads: []uxRead{{"老人活动", "pir1", "motion", "motion"}, {"俯仰角", "imu1", "pitch", "pitch"}, {"室内温度", "dht1", "temperature", "temp_c"}, {"空气质量", "mq1", "ppm", "air_ppm"}, {"心率BPM", "bio1", "heart_rate", "heart_rate"}, {"血氧SpO2", "bio1", "spo2", "spo2"}, {"紧急按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "key_state == 1 || pitch > 45 || pitch < -45 || heart_rate > 110 || heart_rate < 55 || spo2 < 92", Then: []uxOut{{"紧急呼叫继电器", "relay1", "on_off", "1"}, {"本地声光报警", "buzzer1", "on_off", "1"}, {"上报SOS", "wifi1", "value", "SOS_ELDERLY"}}, Else: []uxOut{{"呼叫撤防", "relay1", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "air_ppm > 600 || temp_c > 30", Then: []uxOut{{"新风风扇启动", "fan1", "speed", "80"}}, Else: []uxOut{{"新风风扇关闭", "fan1", "speed", "0"}}},
		},
	},
	{
		ID: "ux2-solar-tracker", Name: "太阳能电池板智能追光控制", Badge: "太阳能追光", Chip: "STM32F103C8T6", Title: "Solar Tracker",
		Desc:  "STM32F103C8T6 太阳能智能追光：东西两路 GL5528 光敏电阻(PA0/PA1)检测光强差、INA219 监测电池板电压/电流/功率(I2C1 0x40)、NTC 监测面板温度(PA2)；两路 SG90 舵机(PA6/PA7)分别控制方位与俯仰，OLED 显示光强/电压/电流/温度，USART1 上报；根据两侧光强差自动追光，面板过温放平保护。",
		Comps: []uxComp{uxLightADC("light_e", "PA0"), uxLightADC("light_w", "PA1"), uxINA219("ina1"), uxNTC("ntc1", "PA2"), uxServo("servo_az", "PA6"), uxServo("servo_el", "PA7")},
		Reads: []uxRead{{"东侧光强", "light_e", "lux", "lux_e"}, {"西侧光强", "light_w", "lux", "lux_w"}, {"电池板电压mV", "ina1", "voltage", "panel_mv"}, {"输出电流mA", "ina1", "current", "panel_ma"}, {"面板温度", "ntc1", "temperature", "temp_c"}},
		Rules: []uxRule{
			{Cond: "lux_e > lux_w + 50", Then: []uxOut{{"方位舵机向东追光", "servo_az", "angle", "120"}}},
			{Cond: "lux_w > lux_e + 50", Then: []uxOut{{"方位舵机向西追光", "servo_az", "angle", "60"}}},
			{Cond: "temp_c > 60", Then: []uxOut{{"面板过温放平", "servo_az", "angle", "90"}, {"俯仰舵机放平", "servo_el", "angle", "0"}}},
			{Cond: "temp_c <= 60 && panel_mv < 12000", Then: []uxOut{{"俯仰舵机调整", "servo_el", "angle", "45"}}, Else: []uxOut{{"俯仰保持高效", "servo_el", "angle", "135"}}},
		},
	},
	{
		ID: "ux2-freertos-lvgl-health", Name: "家用健康检测", Badge: "FreeRTOS健康检测", Chip: "STM32F103C8T6", Title: "Health Panel",
		Desc:  "STM32F103C8T6 FreeRTOS+LVGL 家用健康检测：MAX30102 心率血氧(I2C1 0x57)、DS18B20 体温(PA0)、DHT22 环境温湿度(PA1)、HX711 体重称重(PA2/PA3)；OLED 轻量界面显示心率/血氧/体温/体重，USART1 上传健康档案；心率血氧异常或体温过高蜂鸣器(PB5)与指示灯(PC13)报警。",
		Comps: []uxComp{uxBiomed("bio1"), uxDS18("ds1", "PA0"), uxDHT("dht1", "DHT22", "PA1"), uxWeight("hx1", "PA2", "PA3"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"心率BPM", "bio1", "heart_rate", "heart_rate"}, {"血氧SpO2", "bio1", "spo2", "spo2"}, {"体温", "ds1", "temperature", "temp_c"}, {"环境温度", "dht1", "temperature", "env_c"}, {"体重g", "hx1", "weight", "weight_g"}},
		Rules: []uxRule{
			{Cond: "heart_rate > 110 || heart_rate < 55 || spo2 < 92 || temp_c > 38", Then: []uxOut{{"健康异常报警", "buzzer1", "on_off", "1"}, {"报警灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}, {"报警灯灭", "led1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-garden-irrigation", Name: "智能花园灌溉", Badge: "花园智能灌溉", Chip: "STM32F103C8T6", Title: "Garden Water",
		Desc:  "STM32F103C8T6 智能花园灌溉：FC-28 土壤湿度(PA0)、FC-37 雨滴传感器(PA1)、DHT22 温湿度(PA2)、BH1750 光照(I2C1)、YF-S201 水流量(PA3)；水泵(PB8)、主水阀继电器(PB0)、蜂鸣器(PB5)；OLED 显示土壤/雨量/温湿度/流量，USART1 上报；土壤干且未下雨自动灌溉并开阀，低流量/异常蜂鸣提醒。",
		Comps: []uxComp{uxSoil("soil1", "PA0"), uxRain("rain1", "PA1"), uxDHT("dht1", "DHT22", "PA2"), uxLux("lux1"), uxFlow("flow1", "PA3"), uxPump("pump1", "PB8"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"土壤湿度", "soil1", "moisture", "soil_moisture"}, {"雨量等级", "rain1", "percent", "rain_pct"}, {"环境温度", "dht1", "temperature", "temp_c"}, {"环境湿度", "dht1", "humidity", "humi_pct"}, {"水流量L/min", "flow1", "flow_lpm", "flow_lpm"}},
		Rules: []uxRule{
			{Cond: "soil_moisture < 35 && rain_pct < 30", Then: []uxOut{{"灌溉水泵启动", "pump1", "speed", "80"}, {"主水阀打开", "relay1", "on_off", "1"}}, Else: []uxOut{{"灌溉停止", "pump1", "speed", "0"}, {"主水阀关闭", "relay1", "on_off", "0"}}},
			{Cond: "rain_pct > 70", Then: []uxOut{{"雨天停止灌溉", "pump1", "speed", "0"}, {"雨天关阀", "relay1", "on_off", "0"}}},
			{Cond: "temp_c > 34", Then: []uxOut{{"高温提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-gomoku-game", Name: "五子棋游戏装置", Badge: "五子棋游戏装置", Chip: "STM32F103C8T6", Title: "Gomoku",
		Desc:  "STM32F103C8T6 五子棋游戏装置：4x4 矩阵键盘(PA0/PA1)选择落子坐标、TTP223 确认落子(PA8)、OLED 显示 15x15 棋盘与胜负提示、双色状态灯(PC13)指示黑白方、蜂鸣器(PB5)落子/获胜提示、USART1 输出棋谱；内置落子合法性判断与五连胜负逻辑。",
		Comps: []uxComp{uxKeypad("keypad1", "PA0", "PA1"), uxTouch("key1", "PA8"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"矩阵键盘键值", "keypad1", "key", "key_val"}, {"落子确认键", "key1", "state", "confirm_key"}},
		Rules: []uxRule{
			{Cond: "key_val > 0", Then: []uxOut{{"落子光标移动", "led1", "on_off", "1"}, {"按键提示音", "buzzer1", "beep", "50"}}, Else: []uxOut{{"灯灭", "led1", "on_off", "0"}}},
			{Cond: "confirm_key == 1", Then: []uxOut{{"确认落子提示", "buzzer1", "beep", "100"}, {"落子指示灯", "led1", "on_off", "1"}}},
		},
	},
	{
		ID: "ux2-warehouse-monitor", Name: "智能仓库环境监测", Badge: "智能仓库环境", Chip: "STM32F103C8T6", Title: "Warehouse",
		Desc:  "STM32F103C8T6 智能仓库环境监测：DHT22 温湿度(PA0)、MQ-135 空气质量(PA1)、火焰传感器(PA2)、HC-SR501 人员活动(PB12)、BH1750 光照(I2C1)；OLED 显示温湿度/空气质量/光照，USART1 上报仓储平台；高温高湿、空气差或明火启动排风风扇(PA6)与排风继电器(PB0)并蜂鸣器(PB5)报警，有人自动开启仓库照明(PB1)。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxFlame("flame1", "PA2"), uxPIR("pir1", "PB12"), uxLux("lux1"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxRelay("relay2", "PB1"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"仓库温度", "dht1", "temperature", "temp_c"}, {"仓库湿度", "dht1", "humidity", "humi_pct"}, {"空气质量", "mq1", "ppm", "air_ppm"}, {"火焰状态", "flame1", "state", "flame_state"}, {"人员活动", "pir1", "motion", "motion"}, {"仓库照度", "lux1", "lux", "lux_lx"}},
		Rules: []uxRule{
			{Cond: "temp_c > 30 || humi_pct > 75 || air_ppm > 600 || flame_state == 1", Then: []uxOut{{"排风风扇启动", "fan1", "speed", "100"}, {"排风继电器开启", "relay1", "on_off", "1"}, {"环境报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"排风停止", "fan1", "speed", "0"}, {"排风继电器关闭", "relay1", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "motion == 1", Then: []uxOut{{"仓库照明开启", "relay2", "on_off", "1"}}, Else: []uxOut{{"仓库照明关闭", "relay2", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-smart-home-security", Name: "智能家庭安防", Badge: "智能家庭安防", Chip: "STM32F103C8T6", Title: "Home Security",
		Desc:  "STM32F103C8T6 智能家庭安防：HC-SR501 人体感应(PB12)、A3144 门窗磁(PB13)、MQ-2 烟雾(PA0)、火焰传感器(PA1)、SW-420 震动(PA2)；OLED 显示人体/门磁/烟雾/震动，USART1 上报；布防状态下闯入、门窗异常、烟雾、明火或持续震动启动警笛继电器(PB0)、蜂鸣器(PB5)与警灯(PC13)。",
		Comps: []uxComp{uxPIR("pir1", "PB12"), uxHall("door1", "PB13"), uxMQ("mq1", "MQ-2", "PA0"), uxFlame("flame1", "PA1"), uxVibration("vib1", "PA2"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"人体感应", "pir1", "motion", "motion"}, {"门窗磁状态", "door1", "state", "door_state"}, {"烟雾浓度", "mq1", "ppm", "smoke_ppm"}, {"火焰状态", "flame1", "state", "flame_state"}, {"震动强度", "vib1", "value", "vib_val"}},
		Rules: []uxRule{
			{Cond: "(motion == 1 && door_state == 1) || smoke_ppm > 300 || flame_state == 1 || vib_val > 1500", Then: []uxOut{{"警笛继电器启动", "relay1", "on_off", "1"}, {"蜂鸣报警", "buzzer1", "on_off", "1"}, {"警灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"警笛关闭", "relay1", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}, {"警灯灭", "led1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-classroom-attendance", Name: "高校课堂考勤管理", Badge: "课堂考勤终端", Chip: "STM32F103C8T6", Title: "Class CheckIn",
		Desc:  "基于微信小程序高校课堂考勤管理系统的 TileMCU 下位机终端：MFRC522 刷校园卡(SPI1)、AS608 指纹签到(USART2)、TTP223 教师开始上课确认(PA8)；OLED 显示卡号/指纹结果/状态，蜂鸣器(PB5)与状态灯(PC13)提示，ESP-01S 无线串口(USART3)把考勤记录同步到微信小程序课堂考勤平台。",
		Comps: []uxComp{uxRFID("rfid1", "PA4"), uxFingerprint("fp1"), uxTouch("key1", "PA8"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5"), uxWirelessBus("wifi1", "USART3", "PB10", "PB11")},
		Reads: []uxRead{{"校园卡卡号", "rfid1", "uid", "card_id"}, {"指纹匹配结果", "fp1", "match", "fp_match"}, {"上课确认键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "card_id > 0 || fp_match > 0", Then: []uxOut{{"签到成功提示", "buzzer1", "beep", "100"}, {"状态灯亮", "led1", "on_off", "1"}, {"上报课堂签到", "wifi1", "value", "ATTEND_OK"}}, Else: []uxOut{{"状态灯灭", "led1", "on_off", "0"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"教师开课确认", "buzzer1", "beep", "100"}, {"状态灯亮", "led1", "on_off", "1"}, {"上报开课", "wifi1", "value", "CLASS_START"}}},
		},
	},
	{
		ID: "ux2-granary-monitor", Name: "智能粮仓环境检测", Badge: "智能粮仓环境", Chip: "STM32F103C8T6", Title: "Granary",
		Desc:  "STM32F103C8T6 智能粮仓环境检测：DHT22 仓内温湿度(PA0)、NTC 粮堆温度(PA1)、MQ-135 异味/磷化氢(PA2)、JW01 CO2(USART3)、HC-SR501 人员活动(PB12)；OLED 显示温湿度/粮温/CO2，USART1 上报粮库平台；高温、高湿或 CO2 超标启动排风扇(PA6)与通风窗继电器(PB0)并蜂鸣器(PB5)报警，粮温过低开启加热(PA5/PA7)。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxNTC("ntc1", "PA1"), uxMQ("mq1", "MQ-135", "PA2"), uxJW01("co2_1"), uxPIR("pir1", "PB12"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0"), uxHeater("heat1", "PA5", "PA7"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"仓内温度", "dht1", "temperature", "temp_c"}, {"仓内湿度", "dht1", "humidity", "humi_pct"}, {"粮堆温度", "ntc1", "temperature", "grain_c"}, {"异味浓度", "mq1", "ppm", "air_ppm"}, {"CO2浓度", "co2_1", "co2", "co2_ppm"}, {"人员活动", "pir1", "motion", "motion"}},
		Rules: []uxRule{
			{Cond: "temp_c > 28 || humi_pct > 70 || co2_ppm > 1000 || air_ppm > 500", Then: []uxOut{{"排风风扇启动", "fan1", "speed", "100"}, {"通风窗继电器开启", "relay1", "on_off", "1"}, {"粮情报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"排风停止", "fan1", "speed", "0"}, {"通风窗关闭", "relay1", "on_off", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "grain_c < 10", Then: []uxOut{{"粮温过低加热", "heat1", "high", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}}},
		},
	},
	{
		ID: "ux2-agri-motion-data", Name: "智慧农业体感控制与采集", Badge: "体感农业采集", Chip: "STM32F103C8T6", Title: "Agri Motion",
		Desc:  "STM32F103C8T6 智慧农业体感控制与数据采集：MPU6050 采集手势姿态(I2C1)、FC-28 土壤湿度(PA0)、DHT22 温湿度(PA1)、BH1750 光照(I2C1)、ESP-01S 无线串口(USART2)上传数据；OLED 显示姿态/土壤/温湿度，USART1 调试输出；左右倾手势控制遮光帘(PA4/PA5/PB13)开合，土壤干自动滴灌(PB8)，高温自动通风(PA6)。",
		Comps: []uxComp{uxIMU("imu1"), uxSoil("soil1", "PA0"), uxDHT("dht1", "DHT22", "PA1"), uxLux("lux1"), uxPump("pump1", "PB8"), uxFan("fan1", "PA6"), uxCurtain("curtain1", "PA4", "PA5", "PB13"), uxWireless("wifi1")},
		Reads: []uxRead{{"手势俯仰角", "imu1", "pitch", "pitch"}, {"手势横滚角", "imu1", "roll", "roll"}, {"土壤湿度", "soil1", "moisture", "soil_moisture"}, {"空气温度", "dht1", "temperature", "temp_c"}, {"空气湿度", "dht1", "humidity", "humi_pct"}},
		Rules: []uxRule{
			{Cond: "roll > 20", Then: []uxOut{{"体感打开遮光帘", "curtain1", "action", "open"}}},
			{Cond: "roll < -20", Then: []uxOut{{"体感关闭遮光帘", "curtain1", "action", "close"}}},
			{Cond: "soil_moisture < 30", Then: []uxOut{{"自动滴灌", "pump1", "speed", "80"}}, Else: []uxOut{{"滴灌停止", "pump1", "speed", "0"}}},
			{Cond: "temp_c > 30", Then: []uxOut{{"高温通风", "fan1", "speed", "80"}}, Else: []uxOut{{"通风停止", "fan1", "speed", "0"}}},
		},
	},
	{
		ID: "ux2-medical-waste-car", Name: "医疗垃圾处理小车", Badge: "医疗垃圾处理小车", Chip: "STM32F103C8T6", Title: "Medical Waste Car",
		Desc:  "STM32F103C8T6 医疗垃圾处理小车：两路 TCRT5000 巡线(PA0/PA1)、HC-SR04 避障(PA8)、三路 SG90 舵机(PB0/PB1/PB8)组成机械臂夹取、L298N 双电机(PA6/PA7 PWM)、ESP-01S 无线串口(USART2 PA2/PA3)接收遥控指令、蜂鸣器(PB5)；OLED 显示距离/循迹状态，USART1 上报；自动巡线到医疗垃圾处停车，机械臂抓取并送入收集箱，障碍自动停车。",
		Comps: []uxComp{uxIRTrack("ir_l", "PA0"), uxIRTrack("ir_r", "PA1"), uxUltrasonic("us1", "PA8"), uxServo("arm1", "PB0"), uxServo("arm2", "PB1"), uxServo("arm3", "PB8"), uxMotor("m1", "PA6"), uxMotor("m2", "PA7"), uxWireless("wifi1"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"左侧巡线", "ir_l", "state", "line_l"}, {"右侧巡线", "ir_r", "state", "line_r"}, {"前方距离cm", "us1", "distance", "dist_cm"}, {"遥控指令", "wifi1", "value", "remote_cmd"}},
		Rules: []uxRule{
			{Cond: "dist_cm < 20 && dist_cm > 0", Then: []uxOut{{"小车停车", "m1", "brake", "1"}, {"小车停车右轮", "m2", "brake", "1"}, {"机械臂下降抓取", "arm1", "angle", "30"}, {"夹爪闭合", "arm2", "angle", "30"}, {"动力臂回收", "arm3", "angle", "120"}, {"到位提示", "buzzer1", "beep", "100"}}, Else: []uxOut{{"巡线前进左轮", "m1", "forward", "60"}, {"巡线前进右轮", "m2", "forward", "60"}, {"机械臂巡航位", "arm1", "angle", "90"}, {"夹爪待机", "arm2", "angle", "90"}, {"动力臂待机", "arm3", "angle", "90"}}},
			{Cond: "line_l == 0 && line_r == 1", Then: []uxOut{{"向右修正", "m1", "forward", "70"}, {"右轮停", "m2", "stop", "1"}}},
			{Cond: "line_l == 1 && line_r == 0", Then: []uxOut{{"左轮停", "m1", "stop", "1"}, {"向左修正", "m2", "forward", "70"}}},
		},
	},
	{
		ID: "ux2-cat-house-feeder", Name: "宠物猫屋智能喂养", Badge: "宠物猫屋喂养", Chip: "STM32F103C8T6", Title: "Cat House",
		Desc:  "STM32F103C8T6 宠物猫屋智能喂养：DHT22 猫屋温湿度(PA0)、MQ-135 异味(PA1)、HC-SR501 猫咪靠近(PB12)、HX711 余粮称重(PA2/PA3)、28BYJ-48 步进出粮(PA5/PA7/PA8/PA11)、排风风扇(PA6)、蜂鸣器(PB5)；OLED 显示温湿度/异味/余粮，USART1 上报；猫咪靠近自动出粮并提示，高温或异味排风，缺粮蜂鸣提醒。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxPIR("pir1", "PB12"), uxWeight("hx1", "PA2", "PA3"), uxStepper("step1", "PA5", "PA7", "PA8", "PA11"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"猫屋温度", "dht1", "temperature", "temp_c"}, {"猫屋湿度", "dht1", "humidity", "humi_pct"}, {"异味浓度", "mq1", "ppm", "air_ppm"}, {"余粮重量g", "hx1", "weight", "food_g"}, {"猫咪靠近", "pir1", "motion", "motion"}},
		Rules: []uxRule{
			{Cond: "motion == 1", Then: []uxOut{{"步进出粮", "step1", "steps", "512"}, {"喂食提示", "buzzer1", "beep", "100"}}},
			{Cond: "temp_c > 30 || air_ppm > 500", Then: []uxOut{{"猫屋排风启动", "fan1", "speed", "80"}}, Else: []uxOut{{"排风停止", "fan1", "speed", "0"}}},
			{Cond: "food_g < 100", Then: []uxOut{{"余粮不足提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-ir-trash-bin", Name: "智能红外感应垃圾桶", Badge: "红外感应垃圾桶", Chip: "STM32F103C8T6", Title: "IR Trash Bin",
		Desc:  "STM32F103C8T6 智能红外感应垃圾桶：TCRT5000 红外感应人手(PA0)、第二路红外检测桶满(PA1)、SG90 舵机开盖(PA6)、PWM 紫外杀菌灯(PA7)、蜂鸣器(PB5)；OLED 显示感应/满载状态，USART1 上报；手靠近自动开盖，离开自动闭合，满溢报警，关盖后自动开启短时杀菌。",
		Comps: []uxComp{uxIRTrack("ir_hand", "PA0"), uxIRTrack("ir_full", "PA1"), uxServo("servo1", "PA6"), uxPWM("uv1", "PA7"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"人手感应", "ir_hand", "state", "hand_state"}, {"满载检测", "ir_full", "state", "full_state"}},
		Rules: []uxRule{
			{Cond: "hand_state == 1", Then: []uxOut{{"桶盖打开", "servo1", "angle", "90"}, {"关闭杀菌灯", "uv1", "duty", "0"}}, Else: []uxOut{{"桶盖关闭", "servo1", "angle", "0"}, {"延时杀菌灯开启", "uv1", "duty", "60"}}},
			{Cond: "full_state == 0", Then: []uxOut{{"满载提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-vegetable-irrigation", Name: "蔬菜智能灌溉", Badge: "蔬菜智能灌溉", Chip: "STM32F103C8T6", Title: "Veg Irrigation",
		Desc:  "STM32F103C8T6 蔬菜智能灌溉：FC-28 土壤湿度(PA0)、DHT22 温湿度(PA1)、BH1750 光照(I2C1)、水位传感器(PA2)、YF-S201 水流量(PA3)；水泵(PB8)、水肥阀继电器(PB0)、蜂鸣器(PB5)；OLED 显示土壤/温湿度/水位/流量，USART1 上报；土壤偏干且水箱有水自动灌溉并开水肥阀，缺水蜂鸣报警。",
		Comps: []uxComp{uxSoil("soil1", "PA0"), uxDHT("dht1", "DHT22", "PA1"), uxLux("lux1"), uxLevel("level1", "PA2"), uxFlow("flow1", "PA3"), uxPump("pump1", "PB8"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"土壤湿度", "soil1", "moisture", "soil_moisture"}, {"空气温度", "dht1", "temperature", "temp_c"}, {"空气湿度", "dht1", "humidity", "humi_pct"}, {"水箱水位", "level1", "percent", "water_pct"}, {"水流量L/min", "flow1", "flow_lpm", "flow_lpm"}},
		Rules: []uxRule{
			{Cond: "soil_moisture < 35 && water_pct > 20", Then: []uxOut{{"灌溉水泵启动", "pump1", "speed", "80"}, {"水肥阀打开", "relay1", "on_off", "1"}}, Else: []uxOut{{"水泵停止", "pump1", "speed", "0"}, {"水肥阀关闭", "relay1", "on_off", "0"}}},
			{Cond: "water_pct < 20", Then: []uxOut{{"缺水报警", "buzzer1", "on_off", "1"}, {"禁止灌溉", "pump1", "speed", "0"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "temp_c > 34 && humi_pct < 40", Then: []uxOut{{"高温干燥提醒", "buzzer1", "beep", "100"}}},
		},
	},
	{
		ID: "ux2-rtos-lvgl-smartwatch", Name: "智能手表", Badge: "RTOS智能手表", Chip: "STM32F103C8T6", Title: "Smart Watch",
		Desc:  "STM32F103C8T6 RTOS+LVGL 智能手表：DS3231 RTC 实时时钟(I2C1 0x68)、MAX30102 心率血氧(I2C1 0x57)、TTP223 翻页/亮屏键(PA8)、OLED 显示时间/心率/血氧、PWM 背光(PA6)、蜂鸣器(PB5)；按键点亮/翻页，心率血氧异常提醒。",
		Comps: []uxComp{uxRTC("rtc1"), uxBiomed("bio1"), uxTouch("key1", "PA8"), uxPWM("pwm1", "PA6"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"当前小时", "rtc1", "hour", "hour"}, {"心率BPM", "bio1", "heart_rate", "heart_rate"}, {"血氧SpO2", "bio1", "spo2", "spo2"}, {"翻页按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "key_state == 1", Then: []uxOut{{"背光点亮", "pwm1", "duty", "100"}}, Else: []uxOut{{"背光节能", "pwm1", "duty", "15"}}},
			{Cond: "heart_rate > 110 || heart_rate < 55 || spo2 < 92", Then: []uxOut{{"健康提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-wireless-five-axis-arm", Name: "无线五轴仿生机械臂", Badge: "无线五轴机械臂", Chip: "STM32F103C8T6", Title: "5-Axis Arm",
		Desc:  "STM32F103C8T6 无线五轴仿生机械臂：五路 SG90/MG996R 舵机(PA4/PA5/PA6/PA7/PB0)驱动底座、大臂、小臂、腕部与夹爪，ESP-01S 无线串口(USART2)接收 APP/遥控指令，TTP223 示教按键(PA8)，INA219 监测舵机总电流(I2C1 0x40)，蜂鸣器(PB5)；OLED 显示电流/命令，USART1 上报；过流自动停止并报警。",
		Comps: []uxComp{uxServo("s1", "PA4"), uxServo("s2", "PA5"), uxServo("s3", "PA6"), uxServo("s4", "PA7"), uxServo("s5", "PB0"), uxWireless("wifi1"), uxTouch("key1", "PA8"), uxINA219("ina1"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"无线遥控命令", "wifi1", "value", "remote_cmd"}, {"示教按键", "key1", "state", "key_state"}, {"舵机总电流mA", "ina1", "current", "servo_ma"}},
		Rules: []uxRule{
			{Cond: "key_state == 1", Then: []uxOut{{"底座旋转", "s1", "angle", "90"}, {"大臂抬起", "s2", "angle", "120"}, {"小臂前伸", "s3", "angle", "60"}, {"腕部俯仰", "s4", "angle", "90"}, {"夹爪闭合", "s5", "angle", "30"}}, Else: []uxOut{{"底座待机", "s1", "angle", "90"}, {"大臂待机", "s2", "angle", "90"}, {"小臂待机", "s3", "angle", "90"}, {"腕部待机", "s4", "angle", "90"}, {"夹爪张开", "s5", "angle", "90"}}},
			{Cond: "servo_ma > 2500", Then: []uxOut{{"过流保护停机", "s1", "angle", "90"}, {"大臂保护", "s2", "angle", "90"}, {"小臂保护", "s3", "angle", "90"}, {"过流报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-study-desk-lamp", Name: "智能学习台灯", Badge: "智能学习台灯", Chip: "STM32F103C8T6", Title: "Study Lamp",
		Desc:  "STM32F103C8T6 智能学习台灯：BH1750 环境光(I2C1)、HC-SR04 坐姿距离(PA0)、HC-SR501 人体存在(PB12)、TTP223 触摸调光(PA8)；双路 PWM 主灯/暖光辅灯(PA6/PA7)、蜂鸣器(PB5)；OLED 显示照度/距离/人体状态，USART1 上报；有人且环境暗自动开灯随环境光调光，距离过近提醒纠正坐姿，无人自动关灯。",
		Comps: []uxComp{uxLux("lux1"), uxUltrasonic("us1", "PA0"), uxPIR("pir1", "PB12"), uxTouch("key1", "PA8"), uxPWM("main1", "PA6"), uxPWM("warm1", "PA7"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"环境照度", "lux1", "lux", "lux_lx"}, {"坐姿距离cm", "us1", "distance", "dist_cm"}, {"人体存在", "pir1", "motion", "motion"}, {"调光按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "motion == 1 && lux_lx < 100", Then: []uxOut{{"主灯80%", "main1", "duty", "80"}, {"暖光辅灯50%", "warm1", "duty", "50"}}, Else: []uxOut{{"主灯关闭", "main1", "duty", "0"}, {"暖光关闭", "warm1", "duty", "0"}}},
			{Cond: "dist_cm < 30 && dist_cm > 0", Then: []uxOut{{"坐姿过近提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"最大亮度学习模式", "main1", "duty", "100"}, {"暖光辅助", "warm1", "duty", "70"}}},
		},
	},
	{
		ID: "ux2-greenhouse-env-monitor", Name: "温室大棚环境监控", Badge: "温室大棚监控", Chip: "STM32F103C8T6", Title: "Greenhouse",
		Desc:  "STM32F103C8T6 温室大棚环境监控：SHT30 温湿度(I2C1 0x44)、BH1750 光照(I2C1 0x23)、FC-28 土壤湿度(PA0)、JW01 CO2(USART3)；OLED 显示温湿度/光照/土壤/CO2，USART1 上报；高温/高CO2排风(PA6)、低温加热(PA5/PA7)、土壤干滴灌(PB8)、强光关遮光帘(PA8/PA1/PA2)，异常蜂鸣器(PB5)报警。",
		Comps: []uxComp{uxSHT("sht1"), uxLux("lux1"), uxSoil("soil1", "PA0"), uxJW01("co2_1"), uxFan("fan1", "PA6"), uxHeater("heat1", "PA5", "PA7"), uxPump("pump1", "PB8"), uxCurtain("curtain1", "PA8", "PA1", "PA2"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"大棚温度", "sht1", "temperature", "temp_c"}, {"大棚湿度", "sht1", "humidity", "humi_pct"}, {"光照强度", "lux1", "lux", "lux_lx"}, {"土壤湿度", "soil1", "moisture", "soil_moisture"}, {"CO2浓度", "co2_1", "co2", "co2_ppm"}},
		Rules: []uxRule{
			{Cond: "temp_c > 30 || co2_ppm > 1000", Then: []uxOut{{"排风启动", "fan1", "speed", "100"}, {"环境报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"排风停止", "fan1", "speed", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "temp_c < 18", Then: []uxOut{{"加热开启", "heat1", "high", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}}},
			{Cond: "soil_moisture < 35", Then: []uxOut{{"滴灌启动", "pump1", "speed", "80"}}, Else: []uxOut{{"滴灌停止", "pump1", "speed", "0"}}},
			{Cond: "lux_lx > 3000", Then: []uxOut{{"遮光帘关闭", "curtain1", "action", "close"}}, Else: []uxOut{{"遮光帘打开", "curtain1", "action", "open"}}},
		},
	},
	{
		ID: "ux2-multispectral-light", Name: "多光谱光源控制", Badge: "多光谱光源控制", Chip: "STM32F103C8T6", Title: "Spectrum Light",
		Desc:  "STM32F103C8T6 多光谱光源控制：四路 PWM 驱动红光(PA6)、蓝光(PA7)、白光(PB0)、远红/UV光(PB1)，BH1750 光照(I2C1)、DHT22 温湿度(PA0)、TTP223 模式键(PA8)；OLED 显示照度/温湿度，USART1 上报；按键切换育苗/开花/生长/节能光谱配比，环境光过强自动降低输出，实现多光谱补光控制。",
		Comps: []uxComp{uxPWM("red1", "PA6"), uxPWM("blue1", "PA7"), uxPWM("white1", "PB0"), uxPWM("farred1", "PB1"), uxLux("lux1"), uxDHT("dht1", "DHT22", "PA0"), uxTouch("key1", "PA8")},
		Reads: []uxRead{{"环境照度", "lux1", "lux", "lux_lx"}, {"环境温度", "dht1", "temperature", "temp_c"}, {"环境湿度", "dht1", "humidity", "humi_pct"}, {"模式按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "key_state == 1", Then: []uxOut{{"红光80%", "red1", "duty", "80"}, {"蓝光60%", "blue1", "duty", "60"}, {"白光70%", "white1", "duty", "70"}, {"远红光40%", "farred1", "duty", "40"}}, Else: []uxOut{{"红光60%", "red1", "duty", "60"}, {"蓝光40%", "blue1", "duty", "40"}, {"白光50%", "white1", "duty", "50"}, {"远红光20%", "farred1", "duty", "20"}}},
			{Cond: "lux_lx > 3000", Then: []uxOut{{"强光红光降低", "red1", "duty", "10"}, {"强光蓝光降低", "blue1", "duty", "10"}, {"强光白光降低", "white1", "duty", "10"}, {"强光远红光降低", "farred1", "duty", "5"}}},
		},
	},
	{
		ID: "ux2-campus-express-platform", Name: "校园快递代取平台", Badge: "快递代取平台终端", Chip: "STM32F103C8T6", Title: "Campus Express",
		Desc:  "基于 Springboot+Vue 大学校园快递代取平台的 TileMCU 下位机取件柜终端：MFRC522 校园卡/取件码验证(SPI1)、TTP223 确认取件(PA8)、继电器控制柜门锁(PB0)、状态灯(PC13)、蜂鸣器(PB5)、ESP-01S 无线串口(USART2)同步快递代取平台；验证通过开锁并提示，超时未取自动关锁。",
		Comps: []uxComp{uxRFID("rfid1", "PA4"), uxTouch("key1", "PA8"), uxRelay("relay1", "PB0"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5"), uxWireless("wifi1")},
		Reads: []uxRead{{"取件卡号", "rfid1", "uid", "card_id"}, {"确认取件键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "card_id > 0 || key_state == 1", Then: []uxOut{{"快递柜门锁打开", "relay1", "on_off", "1"}, {"取件提示音", "buzzer1", "beep", "100"}, {"状态灯亮", "led1", "on_off", "1"}, {"上报取件完成", "wifi1", "value", "PICKUP_OK"}}, Else: []uxOut{{"柜门锁关闭", "relay1", "on_off", "0"}, {"状态灯灭", "led1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-smart-aquaculture", Name: "智能水产养殖", Badge: "智能水产养殖", Chip: "STM32F103C8T6", Title: "Aquaculture",
		Desc:  "STM32F103C8T6 智能水产养殖：DS18B20 水温(PA0)、PH-4502C pH(PA1)、SEN0244 TDS(PA2)、TS-300B 浊度(PA3)、SEN0237 溶解氧(PA4)；加热模块(PA5/PA7)、增氧风扇(PA6)、换水泵(PB8)、增氧继电器(PB0)、蜂鸣器(PB5)；OLED 显示水温/pH/TDS/溶解氧，USART1 上报；低温加热，高温或低溶氧开启增氧，水质异常换水并报警。",
		Comps: []uxComp{uxDS18("ds1", "PA0"), uxPH("ph1", "PA1"), uxTDS("tds1", "PA2"), uxTurbidity("turb1", "PA3"), uxDO("do1", "PA4"), uxHeater("heat1", "PA5", "PA7"), uxFan("fan1", "PA6"), uxPump("pump1", "PB8"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"养殖水温", "ds1", "temperature", "temp_c"}, {"水体pH", "ph1", "ph", "ph_val"}, {"TDS", "tds1", "tds", "tds_ppm"}, {"浊度", "turb1", "ntu", "turb_ntu"}, {"溶解氧", "do1", "do", "do_mg"}},
		Rules: []uxRule{
			{Cond: "temp_c < 22", Then: []uxOut{{"加热开启", "heat1", "high", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}}},
			{Cond: "temp_c > 30 || do_mg < 4", Then: []uxOut{{"增氧风扇启动", "fan1", "speed", "100"}, {"增氧继电器开启", "relay1", "on_off", "1"}}, Else: []uxOut{{"增氧风扇低速", "fan1", "speed", "20"}, {"增氧继电器关闭", "relay1", "on_off", "0"}}},
			{Cond: "ph_val < 6 || ph_val > 8 || tds_ppm > 800 || turb_ntu > 50", Then: []uxOut{{"换水泵启动", "pump1", "speed", "80"}, {"水质报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"换水泵停止", "pump1", "speed", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-endangered-animal-ar", Name: "濒危动物 AR 互动", Badge: "AR虚拟仿真展台", Chip: "STM32F103C8T6", Title: "AR Wildlife",
		Desc:  "基于 Vue+Koa+UnityAR 濒危动物 AR 互动系统的 TileMCU 下位机交互终端：STM32F103C8T6 通过 HC-SR501 人体感应(PB12)、HC-SR04 测距手势(PA0)、MPU6050 体感姿态(I2C1)、WS2812 互动灯效(PB0)；OLED 显示交互提示，ESP-01S 无线串口(USART2)与 UnityAR 上位机同步观众动作；观众靠近自动启动 AR 场景并变换灯效。",
		Comps: []uxComp{uxPIR("pir1", "PB12"), uxUltrasonic("us1", "PA0"), uxIMU("imu1"), uxWS2812("led1", "PB0"), uxWireless("wifi1")},
		Reads: []uxRead{{"观众感应", "pir1", "motion", "motion"}, {"观众距离cm", "us1", "distance", "dist_cm"}, {"体感俯仰角", "imu1", "pitch", "pitch"}, {"体感横滚角", "imu1", "roll", "roll"}},
		Rules: []uxRule{
			{Cond: "motion == 1 && dist_cm < 150 && dist_cm > 0", Then: []uxOut{{"互动灯效启动", "led1", "on_off", "1"}, {"通知AR启动场景", "wifi1", "value", "START_AR"}}, Else: []uxOut{{"互动灯效待机", "led1", "on_off", "0"}}},
			{Cond: "pitch > 30 || roll > 30", Then: []uxOut{{"通知AR切换视角", "wifi1", "value", "VIEW_SWITCH"}}},
		},
	},
	{
		ID: "ux2-auto-tracking-solar-charge", Name: "自动追光太阳能充电监测", Badge: "追光太阳能充电", Chip: "STM32F103C8T6", Title: "Solar Charge",
		Desc:  "STM32F103C8T6 自动追光太阳能充电监测：东西两路 GL5528 光敏(PA0/PA1)、INA219 充电电压/电流/功率监测(I2C1 0x40)、NTC 电池温度(PA2)、SG90 追光舵机(PA6)、充电接入继电器(PB0)、蜂鸣器(PB5)；OLED 显示光强/充电电压/电流/温度，USART1 上报；追光舵机对准最强光，电池过压/过温切断充电并报警。",
		Comps: []uxComp{uxLightADC("light_e", "PA0"), uxLightADC("light_w", "PA1"), uxINA219("ina1"), uxNTC("ntc1", "PA2"), uxServo("servo1", "PA6"), uxRelay("relay1", "PB0"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"东侧光强", "light_e", "lux", "lux_e"}, {"西侧光强", "light_w", "lux", "lux_w"}, {"充电电压mV", "ina1", "voltage", "chg_mv"}, {"充电电流mA", "ina1", "current", "chg_ma"}, {"电池温度", "ntc1", "temperature", "temp_c"}},
		Rules: []uxRule{
			{Cond: "lux_e > lux_w + 50", Then: []uxOut{{"舵机向东追光", "servo1", "angle", "120"}}},
			{Cond: "lux_w > lux_e + 50", Then: []uxOut{{"舵机向西追光", "servo1", "angle", "60"}}},
			{Cond: "chg_mv > 14400 || temp_c > 55", Then: []uxOut{{"切断充电接入", "relay1", "on_off", "0"}, {"过压过温报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"充电接入使能", "relay1", "on_off", "1"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-smart-feeding-system", Name: "智能喂食", Badge: "智能喂食系统", Chip: "STM32F103C8T6", Title: "Smart Feeding",
		Desc:  "STM32F103C8T6 智能喂食系统：DHT22 环境温湿度(PA0)、HX711 余粮称重(PA1/PA2)、HC-SR501 靠近感应(PB12)、TTP223 手动喂食(PA8)；28BYJ-48 步进出粮(PA3/PA5/PA11/PA12)、SG90 出粮门(PA6)、饮水泵(PB8)、排风风扇(PA7)、蜂鸣器(PB5)；OLED 显示温湿度/余粮，USART1 上报；靠近或按键自动出粮开门，缺粮/高温/高湿提醒并排风。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxWeight("hx1", "PA1", "PA2"), uxPIR("pir1", "PB12"), uxTouch("key1", "PA8"), uxStepper("step1", "PA3", "PA5", "PA11", "PA12"), uxServo("servo1", "PA6"), uxPump("pump1", "PB8"), uxFan("fan1", "PA7"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"环境温度", "dht1", "temperature", "temp_c"}, {"环境湿度", "dht1", "humidity", "humi_pct"}, {"余粮重量g", "hx1", "weight", "food_g"}, {"靠近感应", "pir1", "motion", "motion"}, {"手动按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "key_state == 1 || motion == 1", Then: []uxOut{{"步进出粮", "step1", "steps", "512"}, {"出粮门打开", "servo1", "angle", "90"}, {"饮水泵工作", "pump1", "speed", "50"}, {"喂食提示", "buzzer1", "beep", "100"}}, Else: []uxOut{{"出粮门关闭", "servo1", "angle", "0"}, {"饮水泵停止", "pump1", "speed", "0"}}},
			{Cond: "temp_c > 32 || humi_pct > 80", Then: []uxOut{{"排风风扇启动", "fan1", "speed", "60"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}}},
			{Cond: "food_g < 100", Then: []uxOut{{"缺粮报警", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-apartment-rental", Name: "公寓租赁平台", Badge: "公寓租赁门禁终端", Chip: "STM32F103C8T6", Title: "Apartment Lock",
		Desc:  "基于 Springboot+Vue 公寓租赁系统的 TileMCU 下位机智能门禁终端：STM32F103C8T6 通过 AS608 指纹(USART2)或 MFRC522 门禁卡(SPI1)验证租客权限，TTP223 呼叫管理员(PA8)，继电器门锁(PB0)、状态灯(PC13)、蜂鸣器(PB5)、ESP-01S 无线串口(USART3)与租赁平台同步开门记录和权限。",
		Comps: []uxComp{uxFingerprint("fp1"), uxRFID("rfid1", "PA4"), uxTouch("key1", "PA8"), uxRelay("relay1", "PB0"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5"), uxWirelessBus("wifi1", "USART3", "PB10", "PB11")},
		Reads: []uxRead{{"指纹匹配结果", "fp1", "match", "fp_match"}, {"门禁卡卡号", "rfid1", "uid", "card_id"}, {"呼叫管理员键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "fp_match > 0 || card_id > 0", Then: []uxOut{{"门锁打开", "relay1", "on_off", "1"}, {"开门提示", "buzzer1", "beep", "100"}, {"状态灯亮", "led1", "on_off", "1"}, {"上报开门记录", "wifi1", "value", "DOOR_OPEN"}}, Else: []uxOut{{"门锁关闭", "relay1", "on_off", "0"}, {"状态灯灭", "led1", "on_off", "0"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"呼叫管理员提示", "buzzer1", "beep", "100"}, {"上报呼叫请求", "wifi1", "value", "CALL_ADMIN"}}},
		},
	},
	{
		ID: "ux2-ir-thermal-imaging", Name: "红外热成像温度监测", Badge: "红外热成像测温", Chip: "STM32F103C8T6", Title: "Thermal Imaging",
		Desc:  "STM32F103C8T6 红外热成像温度监测：MLX90640 热成像阵列(I2C1 0x33)采集目标/环境温度、DHT22 环境温湿度(PA0)、TTP223 模式键(PA8)；OLED 显示最高温度/环境温度，USART1 输出温度帧；目标超温时蜂鸣器(PB5)与报警灯(PC13)提示，严重超温启动散热风扇(PA6)与切断继电器(PB0)保护。",
		Comps: []uxComp{uxMLX("mlx1"), uxDHT("dht1", "DHT22", "PA0"), uxTouch("key1", "PA8"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5"), uxFan("fan1", "PA6"), uxRelay("relay1", "PB0")},
		Reads: []uxRead{{"目标最高温度", "mlx1", "temperature", "obj_c"}, {"环境温度", "mlx1", "ambient", "amb_c"}, {"环境湿度", "dht1", "humidity", "humi_pct"}, {"模式按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "obj_c > 38", Then: []uxOut{{"超温蜂鸣", "buzzer1", "on_off", "1"}, {"报警灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}, {"报警灯灭", "led1", "on_off", "0"}}},
			{Cond: "obj_c > 60", Then: []uxOut{{"散热风扇全速", "fan1", "speed", "100"}, {"切断加热回路", "relay1", "on_off", "0"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}, {"回路使能", "relay1", "on_off", "1"}}},
			{Cond: "key_state == 1", Then: []uxOut{{"切换测温模式", "buzzer1", "beep", "50"}}},
		},
	},
	{
		ID: "ux2-openmv-tracking-car", Name: "视觉追踪小车", Badge: "OpenMV视觉追踪小车", Chip: "STM32F103C8T6", Title: "Vision Car",
		Desc:  "STM32F103C8T6 + OpenMV 视觉追踪小车：OpenMV 通过 USART2(PA2/PA3)回传目标坐标/识别标志，L298N 双电机(PA6/PA7 PWM)差速驱动，SG90 云台舵机(PA4)跟踪目标，HC-SR04 避障(PA0)，蜂鸣器(PB5)；OLED 显示目标坐标/距离，USART1 上报；视觉目标丢失时原地搜索，目标居中时前进，避障立即停车。",
		Comps: []uxComp{uxCamera("cam1"), uxMotor("m1", "PA6"), uxMotor("m2", "PA7"), uxServo("servo1", "PA4"), uxUltrasonic("us1", "PA0"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"目标识别标志", "cam1", "match", "target_ok"}, {"目标X坐标", "cam1", "x", "target_x"}, {"前方距离cm", "us1", "distance", "dist_cm"}},
		Rules: []uxRule{
			{Cond: "target_ok > 0 && !(dist_cm < 20 && dist_cm > 0)", Then: []uxOut{{"双轮前进追踪", "m1", "forward", "70"}, {"右轮前进追踪", "m2", "forward", "70"}, {"云台跟踪", "servo1", "angle", "90"}}, Else: []uxOut{{"双轮停止", "m1", "stop", "1"}, {"右轮停止", "m2", "stop", "1"}}},
			{Cond: "target_x < 100", Then: []uxOut{{"云台左转跟踪", "servo1", "angle", "120"}}},
			{Cond: "target_x > 220", Then: []uxOut{{"云台右转跟踪", "servo1", "angle", "60"}}},
			{Cond: "dist_cm < 20 && dist_cm > 0", Then: []uxOut{{"避障停车", "m1", "brake", "1"}, {"避障停车右轮", "m2", "brake", "1"}, {"避障蜂鸣", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"蜂鸣关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "ux2-smart-guide-system", Name: "智能导盲", Badge: "智能导盲系统", Chip: "STM32F103C8T6", Title: "Guide System",
		Desc:  "STM32F103C8T6 智能导盲系统：HC-SR04 前方障碍(PA0)、TCRT5000 低矮障碍(PA1)、MPU6050 跌倒姿态(I2C1)、ATGM336H GPS 定位(USART3)、震动马达(PA6)、蜂鸣器(PB5)、LED 照明(PC13)、ESP-01S 无线串口(USART2)；OLED 显示距离/姿态，USART1 上报；障碍声振提醒，跌倒自动发送 SOS 求助。",
		Comps: []uxComp{uxUltrasonic("us1", "PA0"), uxIRTrack("ir1", "PA1"), uxIMU("imu1"), uxGNSS("gps1"), uxMotor("motor1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13"), uxWireless("wifi1")},
		Reads: []uxRead{{"前方距离cm", "us1", "distance", "dist_cm"}, {"低矮障碍状态", "ir1", "state", "low_state"}, {"俯仰角", "imu1", "pitch", "pitch"}, {"GPS纬度", "gps1", "latitude", "gps_lat"}},
		Rules: []uxRule{
			{Cond: "dist_cm < 100 && dist_cm > 0 || low_state == 0", Then: []uxOut{{"蜂鸣提醒", "buzzer1", "on_off", "1"}, {"震动提醒", "motor1", "forward", "1"}, {"照明灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"提醒关闭", "buzzer1", "on_off", "0"}, {"震动停止", "motor1", "stop", "0"}, {"照明灯灭", "led1", "on_off", "0"}}},
			{Cond: "pitch > 45 || pitch < -45", Then: []uxOut{{"跌倒蜂鸣报警", "buzzer1", "on_off", "1"}, {"发送SOS定位", "wifi1", "value", "SOS_GUIDE"}}},
		},
	},
	{
		ID: "ux2-strawberry-greenhouse", Name: "智能草莓大棚控制", Badge: "草莓大棚控制", Chip: "STM32F103C8T6", Title: "Strawberry House",
		Desc:  "STM32F103C8T6 智能草莓大棚控制：SHT30 温湿度(I2C1 0x44)、BH1750 光照(I2C1 0x23)、FC-28 土壤湿度(PA0)、JW01 CO2(USART3)；加热模块(PA5/PA7)、风扇(PA6)、雾化加湿器(PA4)、滴灌水泵(PB8)、遮光帘(PA8/PA1/PA2)、蜂鸣器(PB5)；OLED 显示温湿度/光照/土壤/CO2，USART1 上报；低温加热、高温/高CO2通风、土壤干滴灌、干燥加湿、强光遮帘。",
		Comps: []uxComp{uxSHT("sht1"), uxLux("lux1"), uxSoil("soil1", "PA0"), uxJW01("co2_1"), uxHeater("heat1", "PA5", "PA7"), uxFan("fan1", "PA6"), uxHumidifier("humid1", "PA4"), uxPump("pump1", "PB8"), uxCurtain("curtain1", "PA8", "PA1", "PA2"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"大棚温度", "sht1", "temperature", "temp_c"}, {"大棚湿度", "sht1", "humidity", "humi_pct"}, {"光照强度", "lux1", "lux", "lux_lx"}, {"土壤湿度", "soil1", "moisture", "soil_moisture"}, {"CO2浓度", "co2_1", "co2", "co2_ppm"}},
		Rules: []uxRule{
			{Cond: "temp_c < 15", Then: []uxOut{{"加热开启", "heat1", "high", "1"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}}},
			{Cond: "temp_c > 28 || co2_ppm > 900", Then: []uxOut{{"通风风扇启动", "fan1", "speed", "80"}, {"环境提醒", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"风扇停止", "fan1", "speed", "0"}, {"提醒关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "soil_moisture < 40", Then: []uxOut{{"滴灌启动", "pump1", "speed", "70"}}, Else: []uxOut{{"滴灌停止", "pump1", "speed", "0"}}},
			{Cond: "humi_pct < 50", Then: []uxOut{{"雾化加湿开启", "humid1", "speed", "60"}}, Else: []uxOut{{"加湿关闭", "humid1", "speed", "0"}}},
			{Cond: "lux_lx > 2500", Then: []uxOut{{"遮光帘关闭", "curtain1", "action", "close"}}, Else: []uxOut{{"遮光帘打开", "curtain1", "action", "open"}}},
		},
	},
}
