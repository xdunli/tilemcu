//go:build !js

package main

var thesisProjectsB = []uxSpec{
	{
		ID: "thesis-car-child-presence-warning", Name: "车内滞留人员预警", Badge: "车内滞留预警", Chip: "STM32F103C8T6", Title: "CabinGuard",
		Desc:  "STM32F103C8T6 车内滞留人员监测预警：LD2410 毫米波雷达(PA0)检测车内微动/呼吸存在、DHT22(PA1)采集车内温度、MQ-135(PA4)检测 CO2/有害气体、ESP-01S WiFi(USART2 PA2/PA3)远程推送；OLED 显示存在/温度/气体，USART1 调试；检测到滞留且温度>32℃ 或 CO2 超标时全速启动排风风扇(PA6)、蜂鸣器(PB5)与警示灯(PC13)报警，并上报远程告警。",
		Comps: []uxComp{uxThesisRadar("radar1", "PA0"), uxDHT("dht1", "DHT22", "PA1"), uxMQ("mq1", "MQ-135", "PA4"), uxSCD41("scd1"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13"), uxWireless("wifi1")},
		Reads: []uxRead{{"车内存在", "radar1", "motion", "cabin_move"}, {"车内温度", "dht1", "temperature", "temp_c"}, {"CO2浓度", "scd1", "co2", "co2_ppm"}, {"异味浓度", "mq1", "ppm", "gas_ppm"}},
		Rules: []uxRule{
			{Cond: "cabin_move == 1 && temp_c > 32", Then: []uxOut{{"滞留高温报警", "buzzer1", "on_off", "1"}, {"排风全速", "fan1", "speed", "100"}, {"警示灯亮", "led1", "on_off", "1"}, {"远程滞留告警", "wifi1", "value", "CHILD_IN_CAR_ALERT"}}, Else: []uxOut{{"滞留报警关闭", "buzzer1", "on_off", "0"}, {"排风关闭", "fan1", "speed", "0"}, {"警示灯灭", "led1", "on_off", "0"}}},
			{Cond: "cabin_move == 1 && (co2_ppm > 1200 || gas_ppm > 500)", Then: []uxOut{{"缺氧换气", "fan1", "speed", "80"}, {"远程缺氧告警", "wifi1", "value", "CO2_ALERT"}}},
			{Cond: "temp_c > 38", Then: []uxOut{{"超温蜂鸣", "buzzer1", "on_off", "1"}}},
		},
	},
	{
		ID: "thesis-mmwave-collision-warning", Name: "毫米波雷达防撞预警", Badge: "毫米波防撞", Chip: "STM32F103C8T6", Title: "RadarGuard",
		Desc:  "STM32F103C8T6 毫米波雷达防撞预警系统：LD2410 毫米波雷达(PA0 OUT)判断前方目标、HC-SR04 超声波(PA1)精确测距、MPU6050(I2C1 0x68)检测车身俯仰姿态、继电器(PB12)模拟自动制动；OLED 显示目标/距离/俯仰角，USART1 上报；距离<20cm 立即声光报警并制动，20~50cm 间歇蜂鸣预警，安全距离解除报警。",
		Comps: []uxComp{uxThesisRadar("radar1", "PA0"), uxThesisUltrasonic("us1", "PA1", "PB0"), uxIMU("imu1"), uxRelay("brake1", "PB12"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"雷达目标", "radar1", "motion", "front_target"}, {"前车距离cm", "us1", "distance", "dist_cm"}, {"车身俯仰角", "imu1", "pitch", "pitch_deg"}},
		Rules: []uxRule{
			{Cond: "dist_cm > 0 && dist_cm < 20", Then: []uxOut{{"紧急防撞报警", "buzzer1", "on_off", "1"}, {"警示灯亮", "led1", "on_off", "1"}, {"自动制动", "brake1", "on_off", "1"}}, Else: []uxOut{{"紧急报警关闭", "buzzer1", "on_off", "0"}, {"警示灯灭", "led1", "on_off", "0"}, {"解除制动", "brake1", "on_off", "0"}}},
			{Cond: "dist_cm >= 20 && dist_cm < 50", Then: []uxOut{{"一级距离预警", "buzzer1", "beep", "120"}, {"预警灯亮", "led1", "on_off", "1"}}},
			{Cond: "front_target == 1 && dist_cm == 0", Then: []uxOut{{"毫米波目标告警", "buzzer1", "beep", "200"}, {"警示灯亮", "led1", "on_off", "1"}}},
			{Cond: "dist_cm >= 50", Then: []uxOut{{"安全距离关灯", "led1", "on_off", "0"}}},
		},
	},
	{
		ID: "thesis-lab-incubator-control", Name: "恒温培养箱控制", Badge: "恒温培养箱", Chip: "STM32F103C8T6", Title: "Incubator",
		Desc:  "STM32F103C8T6 实验室恒温培养箱：DS18B20 箱内温度(PA0)、SHT30 温湿度(I2C1 0x44)、加热模块(PA5/PA7)、轴流风扇(PA6)、制冷继电器(PB12)、雾化加湿器(PA4)、TTP223 门磁/按键(PA8)；OLED 显示温度/湿度/门状态，USART1 上报；温度<36℃ 加热+循环风，>38℃ 切断加热、启动制冷并报警，湿度<50% 自动加湿，开门蜂鸣提醒。",
		Comps: []uxComp{uxDS18("ds1", "PA0"), uxSHT("sht1"), uxHeater("heat1", "PA5", "PA7"), uxFan("fan1", "PA6"), uxRelay("cool1", "PB12"), uxHumidifier("humid1", "PA4"), uxTouch("door1", "PA8"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"箱内温度", "ds1", "temperature", "temp_c"}, {"箱内湿度", "sht1", "humidity", "humi_pct"}, {"门开关", "door1", "state", "door_open"}},
		Rules: []uxRule{
			{Cond: "temp_c < 36", Then: []uxOut{{"加热开启", "heat1", "high", "1"}, {"循环风机运行", "fan1", "speed", "50"}}, Else: []uxOut{{"加热关闭", "heat1", "off", "0"}}},
			{Cond: "temp_c > 38", Then: []uxOut{{"制冷开启", "cool1", "on_off", "1"}, {"风扇全速散热", "fan1", "speed", "100"}, {"超温蜂鸣", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"制冷关闭", "cool1", "on_off", "0"}, {"超温报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "humi_pct < 50", Then: []uxOut{{"加湿器开启", "humid1", "speed", "80"}}, Else: []uxOut{{"加湿器关闭", "humid1", "speed", "0"}}},
			{Cond: "door_open == 1", Then: []uxOut{{"开门提醒", "buzzer1", "beep", "200"}}},
		},
	},
	{
		ID: "thesis-adaptive-eye-care-lamp", Name: "自适应护眼台灯", Badge: "自适应护眼台灯", Chip: "STM32F103C8T6", Title: "EyeCare",
		Desc:  "STM32F103C8T6 自适应护眼台灯：BH1750 环境光(I2C1 0x23)、HC-SR04 坐姿距离(PA1)、TTP223 触摸(PA5)、SG90 舵机(PB8)自动调节灯臂角度、PA6 PWM 调光、PB5 蜂鸣器、PC13 状态灯；OLED 显示照度/距离/按键，USART1 上报；根据环境照度与坐姿距离自适应亮度与灯臂角度，距离过近或环境过暗自动补偿并提醒。",
		Comps: []uxComp{uxLux("lux1"), uxThesisUltrasonic("us1", "PA1", "PB0"), uxTouch("key1", "PA5"), uxServo("servo1", "PB8"), uxPWM("pwm1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"环境照度", "lux1", "lux", "lux_lx"}, {"坐姿距离cm", "us1", "distance", "dist_cm"}, {"触摸按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "key_state == 1 && dist_cm >= 30 && dist_cm <= 80", Then: []uxOut{{"正常护眼照明", "pwm1", "duty", "90"}, {"灯臂角度调整", "servo1", "angle", "90"}, {"状态灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"关灯待机", "pwm1", "duty", "0"}, {"灯臂收起", "servo1", "angle", "0"}, {"状态灯灭", "led1", "on_off", "0"}}},
			{Cond: "key_state == 1 && dist_cm > 0 && dist_cm < 30", Then: []uxOut{{"距离过近降亮", "pwm1", "duty", "20"}, {"坐姿过近提醒", "buzzer1", "beep", "200"}, {"灯臂后仰", "servo1", "angle", "60"}}},
			{Cond: "key_state == 1 && dist_cm >= 30 && lux_lx < 100", Then: []uxOut{{"暗环境增亮补偿", "pwm1", "duty", "100"}}},
		},
	},
	{
		ID: "thesis-bathroom-safety-alarm", Name: "浴室安全监控报警", Badge: "浴室监控报警", Chip: "STM32F103C8T6", Title: "BathGuard",
		Desc:  "STM32F103C8T6 浴室智能监控报警：DHT22(PA0)采集温湿度、MQ-135(PA1)检测燃气/异味、HC-SR501 人体红外(PB12)检测有人、水位传感器(PA5)检测地面积水、ESP-01S WiFi(USART2 PA2/PA3)推送；OLED 显示温湿度/气体/人体/水位，USART1 遥测；燃气超标强制排风(PA6)+声光报警，温湿度过高自动换气，积水与有人滞留远程预警。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-135", "PA1"), uxPIR("pir1", "PB12"), uxLevel("lvl1", "PA5"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13"), uxWireless("wifi1")},
		Reads: []uxRead{{"浴室温度", "dht1", "temperature", "temp_c"}, {"浴室湿度", "dht1", "humidity", "humi_pct"}, {"燃气异味", "mq1", "ppm", "gas_ppm"}, {"人体存在", "pir1", "motion", "bath_person"}, {"地面积水", "lvl1", "percent", "water_pct"}},
		Rules: []uxRule{
			{Cond: "gas_ppm > 500", Then: []uxOut{{"燃气报警", "buzzer1", "on_off", "1"}, {"排风扇全速", "fan1", "speed", "100"}, {"警示灯亮", "led1", "on_off", "1"}, {"远程燃气告警", "wifi1", "value", "GAS_ALERT"}}, Else: []uxOut{{"燃气报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "gas_ppm <= 500 && (temp_c > 35 || humi_pct > 90)", Then: []uxOut{{"高温高湿排风", "fan1", "speed", "80"}, {"换气提醒音", "buzzer1", "beep", "100"}}, Else: []uxOut{{"排风关闭", "fan1", "speed", "0"}}},
			{Cond: "water_pct > 85", Then: []uxOut{{"积水警示灯", "led1", "on_off", "1"}, {"远程积水告警", "wifi1", "value", "FLOOD_ALERT"}}, Else: []uxOut{{"积水警示灯灭", "led1", "on_off", "0"}}},
			{Cond: "bath_person == 1 && temp_c > 40", Then: []uxOut{{"高温滞留告警", "buzzer1", "on_off", "1"}, {"远程滞留告警", "wifi1", "value", "BATH_HELP"}}},
		},
	},
	{
		ID: "thesis-lora-agriculture-greenhouse", Name: "LoRa 农业大棚监测", Badge: "LoRa农业大棚", Chip: "STM32F103C8T6", Title: "LoRaFarm",
		Desc:  "STM32F103C8T6 LoRa 农业大棚环境监测：DHT22(PA0)温湿度、电容式土壤湿度(PA1)、BH1750(I2C1 0x23)光照、水位传感器(PA4)蓄水池、E32 433M LoRa 串口模块(USART2 PA2/PA3)远距离组网上报；OLED 显示温湿度/土壤/水位/光照，USART1 调试；土壤偏干且未降雨、蓄水池有水时自动灌溉泵(PB8)运行，高温或干旱时 LoRa 上报告警并启动通风(PA6)，补光灯(PA7 PWM)按光照自动开启。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxSoil("soil1", "PA1"), uxLux("lux1"), uxLevel("lvl1", "PA4"), uxThesisLoRa("lora1"), uxPump("pump1", "PB8"), uxFan("fan1", "PA6"), uxPWM("grow1", "PA7"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"大棚温度", "dht1", "temperature", "temp_c"}, {"空气湿度", "dht1", "humidity", "humi_pct"}, {"土壤湿度", "soil1", "moisture", "soil_pct"}, {"蓄水池水位", "lvl1", "percent", "water_pct"}, {"光照强度", "lux1", "lux", "lux_lx"}},
		Rules: []uxRule{
			{Cond: "soil_pct < 30 && water_pct > 20", Then: []uxOut{{"自动滴灌开启", "pump1", "speed", "80"}, {"LoRa远传灌溉状态", "lora1", "value", "FARM_IRRIGATE_ON"}}, Else: []uxOut{{"滴灌关闭", "pump1", "speed", "0"}}},
			{Cond: "temp_c > 32 || soil_pct < 20", Then: []uxOut{{"LoRa环境告警", "lora1", "value", "FARM_ENV_ALERT"}, {"通风降温", "fan1", "speed", "70"}, {"本地提示音", "buzzer1", "beep", "120"}}, Else: []uxOut{{"通风关闭", "fan1", "speed", "0"}}},
			{Cond: "lux_lx < 120", Then: []uxOut{{"补光灯开启", "grow1", "duty", "75"}}, Else: []uxOut{{"补光灯关闭", "grow1", "duty", "0"}}},
		},
	},
	{
		ID: "thesis-single-phase-ups", Name: "单相在线式 UPS", Badge: "在线式UPS", Chip: "STM32F103C8T6", Title: "UPS Control",
		Desc:  "STM32F103C8T6 单相在线式 UPS：ZMPT101B 交流市电采样(PA0)、INA219(I2C1 0x40)检测电池电压/电流/功率、NTC(PA1)检测功率管温度、PB12 逆变使能继电器、PA6 SPWM 驱动、PA7 散热风扇、PB5 蜂鸣器；OLED 显示市电RMS/电池电压/电流/温度，USART1 上报；市电跌落或电池低压无缝切入逆变，过温全速散热，电池过流/过温保护关断并报警。",
		Comps: []uxComp{uxPowerADC("ac1", "PA0"), uxINA219("ina1"), uxNTC("ntc1", "PA1"), uxRelay("inv1", "PB12"), uxPWM("pwm1", "PA6"), uxFan("fan1", "PA7"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"市电ADC采样", "ac1", "value", "ac_adc"}, {"电池电压mV", "ina1", "voltage", "batt_mv"}, {"电池电流mA", "ina1", "current", "batt_ma"}, {"功率管温度", "ntc1", "temperature", "temp_c"}},
		Rules: []uxRule{
			{Cond: "ac_adc < 1800 || batt_mv < 11000", Then: []uxOut{{"逆变器切入", "inv1", "on_off", "1"}, {"SPWM输出80%", "pwm1", "duty", "80"}, {"市电异常蜂鸣", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"旁路待机", "inv1", "on_off", "0"}, {"SPWM待机关闭", "pwm1", "duty", "0"}, {"报警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "temp_c > 60", Then: []uxOut{{"散热风扇全速", "fan1", "speed", "100"}}, Else: []uxOut{{"散热风扇低速", "fan1", "speed", "40"}}},
			{Cond: "batt_ma > 3000 || temp_c > 70", Then: []uxOut{{"过流过温保护关断", "inv1", "on_off", "0"}, {"保护报警", "buzzer1", "beep", "200"}}},
		},
	},
	{
		ID: "thesis-dorm-repair-terminal", Name: "校园宿舍智能报修", Badge: "宿舍智能报修", Chip: "STM32F103C8T6", Title: "DormFix",
		Desc:  "面向 SpringBoot 校园宿舍智能报修系统的 STM32F103C8T6 现场报修终端：4x4 矩阵键盘(PA0/PA1)选择故障类型、MFRC522 RFID(SPI1 CS PA4)刷宿舍门禁卡、DHT11(PA5)采集宿舍环境温度、ESP-01S WiFi(USART2 PA2/PA3)通过 AT/HTTP 上报报修工单与后端交互、继电器(PB12)驱动报修箱门锁、PB5 蜂鸣器、PC13 状态灯；OLED 显示按键编号/卡号/温度，USART1 调试；提交工单点亮状态灯并上报 REPAIR_REQ，环境超温上报 ENV_ALARM。",
		Comps: []uxComp{uxKeypad("kp1", "PA0", "PA1"), uxRFID("rfid1", "PA4"), uxDHT("dht1", "DHT11", "PA5"), uxWireless("wifi1"), uxRelay("box1", "PB12"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"报修按键编号", "kp1", "value", "key_val"}, {"宿舍卡号", "rfid1", "uid", "card_uid"}, {"宿舍温度", "dht1", "temperature", "temp_c"}},
		Rules: []uxRule{
			{Cond: "key_val > 0 || card_uid > 0", Then: []uxOut{{"上报报修工单", "wifi1", "value", "REPAIR_REQ"}, {"报修箱开锁", "box1", "on_off", "1"}, {"状态灯亮", "led1", "on_off", "1"}, {"提交提示音", "buzzer1", "beep", "100"}}, Else: []uxOut{{"报修箱关锁", "box1", "on_off", "0"}, {"状态灯灭", "led1", "on_off", "0"}}},
			{Cond: "temp_c > 35", Then: []uxOut{{"宿舍超温上报", "wifi1", "value", "ENV_ALARM"}, {"超温蜂鸣", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"超温报警关闭", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "thesis-dc-power-supply-monitor", Name: "数控直流电源与上位机监控", Badge: "数控直流电源", Chip: "STM32F103C8T6", Title: "DC Power",
		Desc:  "STM32F103C8T6 数控直流电源与上位机监控：INA219(I2C1 0x40)采集输出电压/电流/功率、NTC(PA0)检测功率管温度、TTP223(PA4)输出开关、PA6 PWM 调节 Buck 占空比、PB12 输出继电器、PB5 蜂鸣器；OLED 显示电压/电流/功率/温度，USART1 作为上位机监控协议口周期上报；按键启停电源并按输出电压闭环微调 PWM，过流/过温自动切断输出并报警。",
		Comps: []uxComp{uxINA219("ina1"), uxNTC("ntc1", "PA0"), uxTouch("key1", "PA4"), uxPWM("pwm1", "PA6"), uxRelay("out1", "PB12"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"输出电压mV", "ina1", "voltage", "vout_mv"}, {"输出电流mA", "ina1", "current", "iout_ma"}, {"输出功率mW", "ina1", "power", "pout_mw"}, {"功率管温度", "ntc1", "temperature", "temp_c"}, {"输出开关", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "key_state == 1", Then: []uxOut{{"输出继电器吸合", "out1", "on_off", "1"}}, Else: []uxOut{{"输出继电器断开", "out1", "on_off", "0"}, {"PWM关断", "pwm1", "duty", "0"}}},
			{Cond: "key_state == 1 && vout_mv > 12000", Then: []uxOut{{"降压微调PWM", "pwm1", "duty", "50"}}},
			{Cond: "key_state == 1 && vout_mv > 0 && vout_mv <= 12000", Then: []uxOut{{"稳压PWM输出", "pwm1", "duty", "75"}}},
			{Cond: "iout_ma > 2000 || temp_c > 60", Then: []uxOut{{"过流过温切断输出", "out1", "on_off", "0"}, {"PWM保护关断", "pwm1", "duty", "0"}, {"保护蜂鸣", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"保护解除", "buzzer1", "on_off", "0"}}},
		},
	},
	{
		ID: "thesis-esp32-wearable-health", Name: "ESP32 穿戴健康监测", Badge: "ESP32穿戴健康", Chip: "ESP32", Title: "WearHealth",
		Desc:  "ESP32 穿戴式健康监测终端：MAX30102(I2C 0x57)采集心率与血氧、DS18B20(GPIO4)测体温、MPU6050(I2C 0x68)检测跌倒姿态、OLED 显示心率/血氧/体温/俯仰角，串口周期上报；心率/血氧异常或跌倒时蜂鸣器与 LED 声光报警，支持低功耗穿戴式连续监测。",
		Comps: []uxComp{uxBiomed("bio1"), uxDS18("ds1", "GPIO4"), uxIMU("imu1"), uxLED("led1", "GPIO2"), uxBuzzer("buzzer1", "GPIO5")},
		Reads: []uxRead{{"心率BPM", "bio1", "heart_rate", "heart_bpm"}, {"血氧%", "bio1", "spo2", "spo2_pct"}, {"体温", "ds1", "temperature", "temp_c"}, {"俯仰角", "imu1", "pitch", "pitch_deg"}},
		Rules: []uxRule{
			{Cond: "heart_bpm > 0 && (heart_bpm < 50 || heart_bpm > 120 || spo2_pct < 92)", Then: []uxOut{{"健康异常蜂鸣", "buzzer1", "on_off", "1"}, {"报警灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"健康报警关闭", "buzzer1", "on_off", "0"}, {"报警灯灭", "led1", "on_off", "0"}}},
			{Cond: "pitch_deg > 45 || pitch_deg < -45", Then: []uxOut{{"跌倒报警蜂鸣", "buzzer1", "beep", "200"}, {"跌倒报警灯", "led1", "on_off", "1"}}},
			{Cond: "temp_c > 38", Then: []uxOut{{"体温异常蜂鸣", "buzzer1", "beep", "150"}}},
		},
	},
}