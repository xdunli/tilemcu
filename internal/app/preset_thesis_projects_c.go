//go:build !js

package app

var thesisProjectsC = []uxSpec{
	{
		ID: "thesis-server-room-wifi-monitor", Name: "机房 WiFi 智能监控", Badge: "机房智能监控", Chip: "STM32F103C8T6", Title: "ServerRoom",
		Desc:  "STM32F103C8T6 + WiFi 机房智能监控：DHT22(PA0)采集机房温湿度、MQ-2(PA1)检测烟雾、水位传感器(PA4)检测漏水、ESP-01S WiFi(USART2 PA2/PA3)上报云平台/APP；OLED 显示温度/湿度/烟雾/漏水，USART1 调试；温度>28℃ 或湿度>70% 启动排风(PA6)，烟雾或漏水触发蜂鸣报警(PB5)+除湿继电器(PB12)+远程告警，超温额外远程推送。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxMQ("mq1", "MQ-2", "PA1"), uxLevel("lvl1", "PA4"), uxFan("fan1", "PA6"), uxBuzzer("buzzer1", "PB5"), uxRelay("dehum1", "PB12"), uxLED("led1", "PC13"), uxWireless("wifi1")},
		Reads: []uxRead{{"机房温度", "dht1", "temperature", "temp_c"}, {"机房湿度", "dht1", "humidity", "humi_pct"}, {"烟雾浓度", "mq1", "ppm", "smoke_ppm"}, {"漏水水位", "lvl1", "percent", "water_pct"}},
		Rules: []uxRule{
			{Cond: "temp_c > 28 || humi_pct > 70", Then: []uxOut{{"机房排风启动", "fan1", "speed", "80"}}, Else: []uxOut{{"排风关闭", "fan1", "speed", "0"}}},
			{Cond: "smoke_ppm > 300 || water_pct > 80", Then: []uxOut{{"机房声光报警", "buzzer1", "on_off", "1"}, {"警示灯亮", "led1", "on_off", "1"}, {"除湿/断水继电器", "dehum1", "on_off", "1"}, {"远程机房告警", "wifi1", "value", "SERVER_ROOM_ALARM"}}, Else: []uxOut{{"报警关闭", "buzzer1", "on_off", "0"}, {"警示灯灭", "led1", "on_off", "0"}, {"除湿继电器关闭", "dehum1", "on_off", "0"}}},
			{Cond: "temp_c > 35", Then: []uxOut{{"超温远程上报", "wifi1", "value", "SERVER_OVER_TEMP"}}},
		},
	},
	{
		ID: "thesis-foc-self-balancing", Name: "FOC 两轮自平衡车", Badge: "FOC自平衡车", Chip: "STM32F103C8T6", Title: "FOC Balance",
		Desc:  "STM32F103C8T6 基于 FOC 无刷驱动与可变重心的两轮自平衡车：MPU6050(I2C1 0x68)检测俯仰/横滚姿态、TTP223(PA4)启动/急停、两路 L298N/无刷驱动器模拟电机(PA6/PA7 与 PB0/PB1 正反转)、PB5 蜂鸣器、PC13 运行灯；OLED 显示俯仰/横滚/按键，USART1 遥测；按下启动后根据俯仰角闭环驱动左右轮正反转维持平衡，倾角过大触发刹车与声光保护。",
		Comps: []uxComp{uxIMU("imu1"), uxTouch("key1", "PA4"), uxThesisMotor2("m1", "PA6", "PA7"), uxThesisMotor2("m2", "PB0", "PB1"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13")},
		Reads: []uxRead{{"车身俯仰角", "imu1", "pitch", "pitch_deg"}, {"车身横滚角", "imu1", "roll", "roll_deg"}, {"启动按键", "key1", "state", "key_state"}},
		Rules: []uxRule{
			{Cond: "key_state == 1 && pitch_deg > 8", Then: []uxOut{{"左轮正转右轮反转回正", "m1", "forward", "60"}, {"右轮反转", "m2", "reverse", "60"}, {"运行灯亮", "led1", "on_off", "1"}}},
			{Cond: "key_state == 1 && pitch_deg < -8", Then: []uxOut{{"左轮反转", "m1", "reverse", "60"}, {"右轮正转", "m2", "forward", "60"}, {"运行灯亮", "led1", "on_off", "1"}}},
			{Cond: "key_state == 1 && pitch_deg >= -8 && pitch_deg <= 8", Then: []uxOut{{"平衡保持刹车", "m1", "brake", "1"}, {"右轮保持", "m2", "brake", "1"}, {"运行灯亮", "led1", "on_off", "1"}}},
			{Cond: "key_state == 0", Then: []uxOut{{"急停左轮", "m1", "stop", "0"}, {"急停右轮", "m2", "stop", "0"}, {"运行灯灭", "led1", "on_off", "0"}}},
			{Cond: "pitch_deg > 30 || pitch_deg < -30", Then: []uxOut{{"倾角过大保护停车", "m1", "stop", "0"}, {"保护停车", "m2", "stop", "0"}, {"倾倒报警", "buzzer1", "beep", "200"}}},
		},
	},
	{
		ID: "thesis-farmland-env-monitor", Name: "农田环境监测", Badge: "农田环境监测", Chip: "STM32F103C8T6", Title: "FarmLand",
		Desc:  "STM32F103C8T6 农田环境监测系统：电容式土壤湿度(PA0)、DHT22 空气温湿度(PA1)、BH1750 光照(I2C1 0x23)、雨滴传感器(PA4)、蓄水池水位(PA5)、ESP-01S WiFi(USART2 PA2/PA3)；OLED 显示土壤/温度/湿度/光照/水位，USART1 调试；土壤偏干且未降雨、蓄水池有水时启动灌溉水泵(PB8)，高温或空气干燥时远程告警并蜂鸣提示(PB5)。",
		Comps: []uxComp{uxSoil("soil1", "PA0"), uxDHT("dht1", "DHT22", "PA1"), uxLux("lux1"), uxRain("rain1", "PA4"), uxLevel("lvl1", "PA5"), uxPump("pump1", "PB8"), uxBuzzer("buzzer1", "PB5"), uxWireless("wifi1")},
		Reads: []uxRead{{"土壤湿度", "soil1", "moisture", "soil_pct"}, {"空气温度", "dht1", "temperature", "temp_c"}, {"空气湿度", "dht1", "humidity", "humi_pct"}, {"降雨量", "rain1", "percent", "rain_pct"}, {"蓄水池水位", "lvl1", "percent", "water_pct"}},
		Rules: []uxRule{
			{Cond: "soil_pct < 30 && rain_pct < 40 && water_pct > 20", Then: []uxOut{{"农田灌溉泵开启", "pump1", "speed", "80"}}, Else: []uxOut{{"灌溉泵关闭", "pump1", "speed", "0"}}},
			{Cond: "temp_c > 35 || humi_pct < 25", Then: []uxOut{{"农田旱情告警", "buzzer1", "on_off", "1"}, {"远程旱情上报", "wifi1", "value", "FARM_DROUGHT_ALERT"}}, Else: []uxOut{{"旱情告警关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "water_pct < 15", Then: []uxOut{{"蓄水池缺水上报", "wifi1", "value", "FARM_WATER_LOW"}}},
		},
	},
	{
		ID: "thesis-garden-env-monitor", Name: "花园环境监测", Badge: "花园环境监测", Chip: "STM32F103C8T6", Title: "Garden",
		Desc:  "STM32F103C8T6 花园环境监测系统：土壤湿度(PA0)、BH1750 光照(I2C1 0x23)、DHT22 温湿度(PA1)、雨滴传感器(PA4)、灌溉水泵(PB8)、PA6 PWM 花园氛围补光灯、加热继电器(PB12)、状态灯(PC13)、蜂鸣器(PB5)；OLED 显示土壤/光照/温湿度/降雨，USART1 遥测；土壤偏干且未下雨自动灌溉，夜间低照度自动开灯，低温启动加热防冻。",
		Comps: []uxComp{uxSoil("soil1", "PA0"), uxLux("lux1"), uxDHT("dht1", "DHT22", "PA1"), uxRain("rain1", "PA4"), uxPump("pump1", "PB8"), uxPWM("lamp1", "PA6"), uxRelay("heat1", "PB12"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"花园土壤湿度", "soil1", "moisture", "soil_pct"}, {"花园光照", "lux1", "lux", "lux_lx"}, {"花园温度", "dht1", "temperature", "temp_c"}, {"花园湿度", "dht1", "humidity", "humi_pct"}, {"降雨量", "rain1", "percent", "rain_pct"}},
		Rules: []uxRule{
			{Cond: "soil_pct < 35 && rain_pct < 50", Then: []uxOut{{"花园自动灌溉", "pump1", "speed", "70"}}, Else: []uxOut{{"灌溉关闭", "pump1", "speed", "0"}}},
			{Cond: "lux_lx < 80", Then: []uxOut{{"花园补光灯开启", "lamp1", "duty", "70"}, {"夜灯指示", "led1", "on_off", "1"}}, Else: []uxOut{{"补光灯关闭", "lamp1", "duty", "0"}, {"夜灯指示关闭", "led1", "on_off", "0"}}},
			{Cond: "temp_c < 8", Then: []uxOut{{"花园防冻加热", "heat1", "on_off", "1"}, {"低温蜂鸣提示", "buzzer1", "beep", "120"}}, Else: []uxOut{{"防冻加热关闭", "heat1", "on_off", "0"}}},
		},
	},
	{
		ID: "thesis-grid-tied-inverter", Name: "单相并网逆变器", Badge: "单相并网逆变", Chip: "STM32F103C8T6", Title: "GridInv",
		Desc:  "STM32F103C8T6 锁相环+准 PR 控制单相并网逆变器：ZMPT101B(PA0)采样电网电压、ZLAC8015/分压采样(PA1)检测逆变输出、NTC(PA4)检测功率管温度、PA6 输出 SPWM(PWM)、PB12 并网继电器、PA7 散热风扇、PB5 蜂鸣器；OLED 显示电网RMS/输出RMS/温度，USART1 上报；电网电压和输出在正常窗口且温度正常时继电器并网、SPWM 50% 占空运行，异常时脱网保护并报警。",
		Comps: []uxComp{uxPowerADC("grid1", "PA0"), uxPowerADC("inv1", "PA1"), uxNTC("ntc1", "PA4"), uxPWM("spwm1", "PA6"), uxRelay("gridRelay", "PB12"), uxFan("fan1", "PA7"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"电网ADC采样", "grid1", "value", "grid_adc"}, {"逆变输出ADC", "inv1", "value", "inv_adc"}, {"功率管温度", "ntc1", "temperature", "temp_c"}},
		Rules: []uxRule{
			{Cond: "grid_adc > 1800 && grid_adc < 2800 && inv_adc > 1800 && temp_c < 65", Then: []uxOut{{"并网继电器闭合", "gridRelay", "on_off", "1"}, {"SPWM输出50%", "spwm1", "duty", "50"}, {"散热风扇运行", "fan1", "speed", "50"}, {"并网正常", "buzzer1", "on_off", "0"}}, Else: []uxOut{{"脱网保护断开", "gridRelay", "on_off", "0"}, {"SPWM封锁", "spwm1", "duty", "0"}, {"脱网蜂鸣报警", "buzzer1", "on_off", "1"}}},
			{Cond: "temp_c > 65", Then: []uxOut{{"过温风扇全速", "fan1", "speed", "100"}}},
			{Cond: "grid_adc < 1500 || grid_adc > 3000", Then: []uxOut{{"电网异常脱网", "gridRelay", "on_off", "0"}, {"电网异常报警", "buzzer1", "beep", "200"}}},
		},
	},
	{
		ID: "thesis-dk065g-65w-charger", Name: "65W 1C1A 宽压反激充电器", Badge: "65W反激充电器", Chip: "STM32F103C8T6", Title: "Charger 65W",
		Desc:  "STM32F103C8T6 基于 DK065G 的 65W 1C1A 宽压反激充电器数字控制：INA219(I2C1 0x40)监测输出协议口电压/电流/功率、NTC(PA0)监测变压器温度、AC 输入电压采样(PA1)、PA6 输出原边 PWM 调频/限流驱动、PB12 输出 MOS/继电器控制、PC13 输出状态灯、PB5 蜂鸣器；OLED 显示电压/电流/功率/温度，USART1 上报；支持 5V~20V 宽压输出限流，过流、过压、过温、欠压保护关断输出并报警。",
		Comps: []uxComp{uxINA219("ina1"), uxNTC("ntc1", "PA0"), uxPowerADC("ac1", "PA1"), uxPWM("pwm1", "PA6"), uxRelay("out1", "PB12"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"充电输出电压mV", "ina1", "voltage", "vout_mv"}, {"充电输出电流mA", "ina1", "current", "iout_ma"}, {"输出功率mW", "ina1", "power", "pout_mw"}, {"变压器温度", "ntc1", "temperature", "temp_c"}, {"交流输入ADC", "ac1", "value", "ac_adc"}},
		Rules: []uxRule{
			{Cond: "temp_c > 75 || iout_ma > 3500 || vout_mv > 21000 || ac_adc < 800", Then: []uxOut{{"反激保护关断", "out1", "on_off", "0"}, {"PWM封锁", "pwm1", "duty", "0"}, {"故障报警", "buzzer1", "on_off", "1"}, {"状态灯灭", "led1", "on_off", "0"}}, Else: []uxOut{{"输出开启", "out1", "on_off", "1"}, {"故障解除", "buzzer1", "on_off", "0"}, {"状态灯亮", "led1", "on_off", "1"}}},
			{Cond: "iout_ma > 3000 && temp_c <= 75 && vout_mv <= 21000 && ac_adc >= 800", Then: []uxOut{{"满载限流PWM", "pwm1", "duty", "85"}}},
			{Cond: "iout_ma <= 3000 && temp_c <= 75 && vout_mv <= 21000 && ac_adc >= 800", Then: []uxOut{{"常规反激PWM", "pwm1", "duty", "55"}}},
		},
	},
	{
		ID: "thesis-medicine-monitor-reminder", Name: "药品监测与服药提醒", Badge: "药品监测提醒", Chip: "STM32F103C8T6", Title: "MedRemind",
		Desc:  "STM32F103C8T6 药品监测与服药提醒系统：DHT22(PA0)监测药箱温湿度、HX711(PA1/PA5)监测药盒余量重量、TTP223(PA4)检测取药开盖、DS3231 RTC(I2C1 0x68)提供服药提醒时钟、SG90 舵机(PB8)自动开盒、ESP-01S WiFi(USART2 PA2/PA3)远程提醒、PB5 蜂鸣器、PC13 提醒灯；OLED 显示温湿度/药量/开盖，USART1 调试；药箱温湿度超标报警，到点/取药舵机开盒并蜂鸣，余量不足远程补药提醒。",
		Comps: []uxComp{uxDHT("dht1", "DHT22", "PA0"), uxWeight("hx1", "PA1", "PA5"), uxTouch("key1", "PA4"), uxRTC("rtc1"), uxServo("servo1", "PB8"), uxBuzzer("buzzer1", "PB5"), uxLED("led1", "PC13"), uxWireless("wifi1")},
		Reads: []uxRead{{"药箱温度", "dht1", "temperature", "temp_c"}, {"药箱湿度", "dht1", "humidity", "humi_pct"}, {"药品余量g", "hx1", "weight", "pill_g"}, {"开盖检测", "key1", "state", "lid_state"}},
		Rules: []uxRule{
			{Cond: "lid_state == 1", Then: []uxOut{{"药盒舵机打开", "servo1", "angle", "90"}, {"服药提醒蜂鸣", "buzzer1", "beep", "150"}, {"提醒灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"药盒舵机关闭", "servo1", "angle", "0"}}},
			{Cond: "temp_c > 25 || humi_pct > 70", Then: []uxOut{{"药品温湿度报警", "buzzer1", "on_off", "1"}, {"提醒灯亮", "led1", "on_off", "1"}}, Else: []uxOut{{"药品报警关闭", "buzzer1", "on_off", "0"}, {"提醒灯灭", "led1", "on_off", "0"}}},
			{Cond: "pill_g < 50", Then: []uxOut{{"余量不足远程提醒", "wifi1", "value", "PILL_REFILL"}}},
		},
	},
	{
		ID: "thesis-smart-restroom", Name: "智慧厕所", Badge: "智慧厕所", Chip: "STM32F103C8T6", Title: "Smart WC",
		Desc:  "STM32F103C8T6 智慧厕所：HC-SR501 人体红外(PB12)检测有人、霍尔/门磁(PA4)检测隔间门锁、MQ-135(PA0)检测氨气异味、DHT22(PA1)温湿度、PA6 排风扇、PB13 冲水电磁阀继电器、PC13 照明灯、PB5 蜂鸣器；OLED 显示有人/门锁/异味/温湿度，USART1 上报；有人或门锁闭合自动开灯，异味超标或高温高湿自动排风，有人开门离开触发冲水。",
		Comps: []uxComp{uxPIR("pir1", "PB12"), uxHall("door1", "PA4"), uxMQ("mq1", "MQ-135", "PA0"), uxDHT("dht1", "DHT22", "PA1"), uxFan("fan1", "PA6"), uxRelay("flush1", "PB13"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"隔间有人", "pir1", "motion", "wc_person"}, {"门锁状态", "door1", "state", "door_state"}, {"异味浓度", "mq1", "ppm", "odor_ppm"}, {"厕所温度", "dht1", "temperature", "temp_c"}, {"厕所湿度", "dht1", "humidity", "humi_pct"}},
		Rules: []uxRule{
			{Cond: "wc_person == 1 || door_state == 1", Then: []uxOut{{"厕所照明开启", "led1", "on_off", "1"}}, Else: []uxOut{{"厕所照明关闭", "led1", "on_off", "0"}}},
			{Cond: "odor_ppm > 300 || temp_c > 30 || humi_pct > 80", Then: []uxOut{{"异味排风开启", "fan1", "speed", "80"}}, Else: []uxOut{{"排风关闭", "fan1", "speed", "0"}}},
			{Cond: "wc_person == 1 && door_state == 0", Then: []uxOut{{"离厕自动冲水", "flush1", "on_off", "1"}, {"冲水提示音", "buzzer1", "beep", "100"}}, Else: []uxOut{{"冲水阀关闭", "flush1", "on_off", "0"}}},
		},
	},
	{
		ID: "thesis-bluetooth-voice-desk-pet", Name: "蓝牙语音桌宠", Badge: "蓝牙语音桌宠", Chip: "STM32F103C8T6", Title: "DeskPet",
		Desc:  "STM32F103C8T6 蓝牙语音桌宠小狗：SU-03T 离线语音模块(USART2 PA2/PA3)识别“坐下/握手/前进”等指令、HC-05 蓝牙串口(USART3 PB10/PB11)接收手机互动指令、HC-SR04(PA4)检测主人靠近、两路 SG90 舵机(PA6/PA7)驱动头尾/耳朵、PC13 眼睛 LED、PB5 蜂鸣器；OLED 显示语音指令/蓝牙长度/距离，USART1 调试；语音或蓝牙唤醒时桌宠摆动互动并发声，主人靠近主动卖萌，静止超时进入待机。",
		Comps: []uxComp{uxThesisVoice("voice1"), uxWirelessBus("ble1", "USART3", "PB10", "PB11"), uxThesisUltrasonic("us1", "PA4", "PB0"), uxServo("servo1", "PA6"), uxServo("servo2", "PA7"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"语音识别指令", "voice1", "value", "voice_cmd"}, {"蓝牙数据长度", "ble1", "len", "ble_len"}, {"主人距离cm", "us1", "distance", "dist_cm"}},
		Rules: []uxRule{
			{Cond: "voice_cmd > 0 || ble_len > 0", Then: []uxOut{{"桌宠点头互动", "servo1", "angle", "90"}, {"桌宠摇尾互动", "servo2", "angle", "45"}, {"眼睛灯亮", "led1", "on_off", "1"}, {"互动提示音", "buzzer1", "beep", "120"}}, Else: []uxOut{{"桌宠待机复位", "servo1", "angle", "0"}, {"桌宠待机", "servo2", "angle", "0"}, {"眼睛灯灭", "led1", "on_off", "0"}}},
			{Cond: "dist_cm > 0 && dist_cm < 15", Then: []uxOut{{"主人靠近开心叫", "buzzer1", "beep", "80"}, {"桌宠摇尾", "servo2", "angle", "70"}, {"眼睛闪烁", "led1", "on_off", "1"}}},
		},
	},
	{
		ID: "thesis-smart-balcony-drying-rack", Name: "阳台智能晾衣架", Badge: "阳台智能晾衣架", Chip: "STM32F103C8T6", Title: "Balcony",
		Desc:  "STM32F103C8T6 阳台智能晾衣架与远程监控：雨滴传感器(PA0)检测降雨、BH1750(I2C1 0x23)光照、DHT22(PA1)温湿度、L298N 卷扬电机(PA6/PA7 正反转)升降/收展衣架、PB12 照明/烘干继电器、ESP-01S WiFi(USART2 PA2/PA3)远程监控、PB5 蜂鸣器；OLED 显示雨量/光照/温湿度，USART1 遥测；下雨或湿度过高自动收衣并报警，晴天光照足够自动伸展晾晒，夜间开照明，APP 指令远程操作。",
		Comps: []uxComp{uxRain("rain1", "PA0"), uxLux("lux1"), uxDHT("dht1", "DHT22", "PA1"), uxThesisMotor2("m1", "PA6", "PA7"), uxRelay("light1", "PB12"), uxWireless("wifi1"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"阳台降雨量", "rain1", "percent", "rain_pct"}, {"阳台光照", "lux1", "lux", "lux_lx"}, {"阳台温度", "dht1", "temperature", "temp_c"}, {"阳台湿度", "dht1", "humidity", "humi_pct"}},
		Rules: []uxRule{
			{Cond: "rain_pct > 30 || humi_pct > 85", Then: []uxOut{{"衣架自动收回", "m1", "forward", "80"}, {"收衣提示音", "buzzer1", "beep", "150"}, {"远程收衣状态", "wifi1", "value", "RACK_RETRACT"}}},
			{Cond: "rain_pct <= 30 && humi_pct <= 85 && lux_lx > 120", Then: []uxOut{{"衣架自动伸展", "m1", "reverse", "80"}, {"远程伸展状态", "wifi1", "value", "RACK_EXTEND"}}},
			{Cond: "lux_lx < 50", Then: []uxOut{{"阳台照明开启", "light1", "on_off", "1"}}, Else: []uxOut{{"阳台照明关闭", "light1", "on_off", "0"}}},
		},
	},
	{
		ID: "thesis-smart-pet-feeder", Name: "智能宠物喂食", Badge: "智能宠物喂食", Chip: "STM32F103C8T6", Title: "PetFeeder",
		Desc:  "STM32F103C8T6 智能宠物喂食系统：HX711 称重(PA0/PA1)监测余粮重量、DS18B20(PA4)监测饮水温度、HC-SR501 人体/宠物红外(PB12)识别靠近、SG90 舵机(PA6)开粮仓门、步进电机(PA2/PA3/PA5/PA7)定量出粮、小水泵(PB9)循环饮水运行，饮水温度异常时蜂鸣提醒。",
		Comps: []uxComp{uxWeight("hx1", "PA0", "PA1"), uxDS18("ds1", "PA4"), uxPIR("pir1", "PB12"), uxServo("servo1", "PA6"), uxStepper("step1", "PA2", "PA3", "PA5", "PA7"), uxPump("pump1", "PB9"), uxLED("led1", "PC13"), uxBuzzer("buzzer1", "PB5")},
		Reads: []uxRead{{"余粮重量g", "hx1", "weight", "food_g"}, {"饮水温度", "ds1", "temperature", "water_temp"}, {"宠物靠近", "pir1", "motion", "pet_near"}},
		Rules: []uxRule{
			{Cond: "pet_near == 1", Then: []uxOut{{"打开粮仓门", "servo1", "angle", "90"}, {"步进定量出粮", "step1", "steps", "512"}, {"饮水泵循环", "pump1", "speed", "50"}, {"喂食提示音", "buzzer1", "beep", "100"}}, Else: []uxOut{{"关闭粮仓门", "servo1", "angle", "0"}, {"饮水泵关闭", "pump1", "speed", "0"}}},
			{Cond: "food_g < 300", Then: []uxOut{{"余粮不足提醒灯", "led1", "on_off", "1"}, {"余粮不足蜂鸣", "buzzer1", "on_off", "1"}}, Else: []uxOut{{"余粮提醒关闭", "led1", "on_off", "0"}, {"余粮蜂鸣关闭", "buzzer1", "on_off", "0"}}},
			{Cond: "water_temp < 10 || water_temp > 35", Then: []uxOut{{"饮水温度异常提醒", "buzzer1", "beep", "150"}}},
		},
	},
}
