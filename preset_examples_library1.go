//go:build !js

package main

// 示例库 01-10：智能头盔、家庭门禁、Hi-Fi 音频、路面积水、乒乓球机器人、儿童防走失、厨房安全、宠物项圈、逗猫机器人、酒精检测。

var exampleSpecs01 = []exSpec{
	{
		ID: "example-smart-helmet", Name: "智能头盔", Badge: "智能头盔",
		Desc: "STM32F103C8T6 智能骑行头盔：MPU6050(I2C1 0x68) 检测跌倒/撞击，DHT11(PA11) 采集头盔内温湿度，SW-420 震动传感器(PA1) 辅助碰撞确认，SOS 按键(PA8 短按报警/长按解除)，有源蜂鸣器(PB12) 与头灯 LED(PC13) 声光求救；OLED(I2C1 PB6/PB7 0x3C) 显示温度/姿态/报警状态，USART1(PA9/PA10) 周期输出遥测，USART2(PA2/PA3) 通过 ESP-01S AT 模组把跌倒/SOS 位置告警上报家人手机。",
		Comps: []exComp{
			{Component: "imu", Instance: "imu1", Model: "MPU6050", Bus: "I2C1", Address: "0x68", SCL: "PB6", SDA: "PB7", Label: "姿态传感器 MPU6050 (I2C1 0x68)"},
			{Component: "dht", Instance: "dht1", Model: "DHT11", Pin: "PA11", Bus: "GPIO", Label: "头盔内温湿度 DHT11 (PA11)"},
			{Component: "vibration", Instance: "vib1", Model: "SW-420", Pin: "PA1", Bus: "GPIO", Label: "碰撞震动传感器 SW-420 (PA1)"},
			{Component: "buzzer", Instance: "buzzer1", Model: "有源蜂鸣器", Pin: "PB12", Bus: "GPIO", Label: "求救蜂鸣器 (PB12)"},
			{Component: "led", Instance: "led1", Model: "LED", Pin: "PC13", Bus: "GPIO", Label: "求救头灯 LED (PC13)"},
		},
		Keys: []exKey{{Index: 0, Pin: "PA8", Label: "SOS/解除按键 (PA8)"}},
		ESP:  &exESP{Bus: "USART2", CloudData: "HELMET_OK"},
		Reads: []exRead{
			{Component: "imu", Instance: "imu1", Model: "MPU6050", Channel: "accel", Variable: "acc_raw", Comment: "MPU6050 加速度原始值（跌倒检测）"},
			{Component: "imu", Instance: "imu1", Model: "MPU6050", Channel: "gyro", Variable: "gyro_raw", Comment: "MPU6050 角速度原始值"},
			{Component: "dht", Instance: "dht1", Model: "DHT11", Channel: "temperature_x10", Variable: "temp_x10", Comment: "头盔内温度 ×10 ℃"},
			{Component: "dht", Instance: "dht1", Model: "DHT11", Channel: "humidity", Variable: "humi", Comment: "头盔内湿度 %RH"},
			{Component: "vibration", Instance: "vib1", Model: "SW-420", Channel: "state", Variable: "vib_state", Comment: "震动触发 0/1"},
		},
		Conditions: []exCond{
			{Label: "跌倒/剧烈撞击？", Condition: "acc_raw > 14000 || gyro_raw > 10000 || vib_state == 1",
				True: []exAct{
					actBlock("flow.set", "alarm_flag = 1", map[string]string{"variable": "alarm_flag", "value": "1"}),
					actWrite("buzzer", "buzzer1", "有源蜂鸣器", "on_off", "1", "蜂鸣器求救"),
					actWrite("led", "led1", "LED", "on_off", "1", "头灯闪烁求救"),
					actTcpSend("USART2", "HELMET_FALL_ALERT", "上报跌倒告警"),
				}},
			{Label: "SOS 短按？", Condition: "key0_event == 3 && alarm_flag == 0",
				True: []exAct{
					actBlock("flow.set", "alarm_flag = 1", map[string]string{"variable": "alarm_flag", "value": "1"}),
					actWrite("buzzer", "buzzer1", "有源蜂鸣器", "on_off", "1", "蜂鸣器求救"),
					actWrite("led", "led1", "LED", "on_off", "1", "头灯求救"),
					actTcpSend("USART2", "HELMET_SOS", "上报 SOS 告警"),
				}},
			{Label: "长按解除报警？", Condition: "key0_event == 4",
				True: []exAct{
					actBlock("flow.set", "alarm_flag = 0", map[string]string{"variable": "alarm_flag", "value": "0"}),
					actWrite("buzzer", "buzzer1", "有源蜂鸣器", "on_off", "0", "关闭蜂鸣器"),
					actWrite("led", "led1", "LED", "on_off", "0", "关闭头灯"),
				}},
			{Label: "无报警时保持静默？", Condition: "alarm_flag == 0 && key0_event != 4",
				True: []exAct{
					actWrite("buzzer", "buzzer1", "有源蜂鸣器", "on_off", "0", "保持静默"),
					actWrite("led", "led1", "LED", "on_off", "0", "保持头灯关闭"),
				}},
		},
		OLED: []exLine{
			{Text: "SMART HELMET"},
			{Text: "T:%d.%dC H:%d%%", Args: "(temp_x10 / 10), (temp_x10 % 10), humi"},
			{Text: "ACC:%d VIB:%d", Args: "acc_raw, vib_state"},
			{Text: "ALARM:%d", Args: "alarm_flag"},
		},
		Telemetry: "T=%d H=%d ACC=%d GYRO=%d VIB=%d ALM=%d", TelemetryArgs: "temp_x10, humi, acc_raw, gyro_raw, vib_state, alarm_flag",
		Vars: []exVar{
			{Name: "alarm_flag", Init: "0", Comment: "跌倒/SOS 报警锁存标志 1=报警"},
		},
	},
	{
		ID: "example-home-access", Name: "家庭智能门禁", Badge: "智能门禁",
		Desc: "现代家庭智能门禁：4x4 矩阵键盘(PB0~PB3 行 / PB4/PB5/PB8/PB9 列) 输入 4 位密码，SSD1306 OLED(I2C1 PB6/PB7) 显示输入与门锁状态；继电器(PB12) 驱动电磁门锁，有源蜂鸣器(PB13) 按键音/错误报警，PIR(PA0) 检测门后尾随并联动报警，DHT11(PA11) 监测玄关温湿度，ESP-01S(USART2 PA2/PA3) 上报开锁记录到家庭服务器；密码 1234 开锁，按键 12 清除/复位。",
		Comps: []exComp{
			{Component: "relay", Instance: "lock", Model: "继电器模块", Pin: "PB12", Bus: "GPIO", Label: "电磁门锁继电器 (PB12)"},
			{Component: "buzzer", Instance: "buzzer1", Model: "有源蜂鸣器", Pin: "PB13", Bus: "GPIO", Label: "门禁蜂鸣器 (PB13)"},
			{Component: "pir", Instance: "pir1", Model: "HC-SR501", Pin: "PA0", Bus: "GPIO", Label: "门后尾随 PIR (PA0)"},
			{Component: "dht", Instance: "dht1", Model: "DHT11", Pin: "PA11", Bus: "GPIO", Label: "玄关温湿度 DHT11 (PA11)"},
		},
		KeypadRows: "PB0,PB1,PB2,PB3", KeypadCols: "PB4,PB5,PB8,PB9",
		ExtraReads: []exAct{
			actBlock("keypad.read", "读取当前按键编号", map[string]string{"metric": "当前按键编号 (0无, 1..16)", "variable": "key_val"}),
			actBlock("keypad.read", "读取按键短按事件", map[string]string{"metric": "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "variable": "key_ev"}),
		},
		ESP: &exESP{Bus: "USART2", CloudData: "ACCESS_ONLINE"},
		Reads: []exRead{
			{Component: "pir", Instance: "pir1", Model: "HC-SR501", Channel: "motion", Variable: "motion", Comment: "PIR 人体感应 0/1"},
			{Component: "dht", Instance: "dht1", Model: "DHT11", Channel: "temperature_x10", Variable: "temp_x10", Comment: "玄关温度 ×10 ℃"},
			{Component: "dht", Instance: "dht1", Model: "DHT11", Channel: "humidity", Variable: "humi", Comment: "玄关湿度 %RH"},
		},
		Conditions: []exCond{
			{Label: "数字键 1~9 短按？", Condition: "key_ev == 3 && key_val >= 1 && key_val <= 9",
				True: []exAct{
					actBlock("flow.set", "pass = (pass * 10 + key_val) % 10000", map[string]string{"variable": "pass", "value": "(pass * 10 + key_val) % 10000"}),
					actWrite("buzzer", "buzzer1", "有源蜂鸣器", "beep", "60", "按键提示音"),
				}},
			{Label: "密码等于 1234？", Condition: "pass == 1234 && key_ev == 3",
				True: []exAct{
					actBlock("flow.set", "unlock_flag = 1", map[string]string{"variable": "unlock_flag", "value": "1"}),
					actWrite("relay", "lock", "继电器模块", "on_off", "1", "打开电磁门锁"),
					actTcpSend("USART2", "HOME_UNLOCK", "上报开锁事件"),
				}},
			{Label: "按键 12 清除/复位？", Condition: "key_ev == 3 && key_val == 12",
				True: []exAct{
					actBlock("flow.set", "pass = 0", map[string]string{"variable": "pass", "value": "0"}),
					actBlock("flow.set", "unlock_flag = 0", map[string]string{"variable": "unlock_flag", "value": "0"}),
					actWrite("relay", "lock", "继电器模块", "on_off", "0", "关闭电磁门锁"),
				}},
			{Label: "未开锁却检测到尾随？", Condition: "motion == 1 && unlock_flag == 0",
				True: []exAct{
					actWrite("buzzer", "buzzer1", "有源蜂鸣器", "beep", "150", "尾随报警"),
					actTcpSend("USART2", "HOME_TAILGATE_ALERT", "上报尾随告警"),
				}},
		},
		OLED: []exLine{
			{Text: "HOME ACCESS"},
			{Text: "PASS:%04d", Args: "pass"},
			{Text: "LOCK:%d PIR:%d", Args: "unlock_flag, motion"},
			{Text: "T:%dC H:%d%%", Args: "(temp_x10 / 10), humi"},
		},
		Telemetry: "PASS=%d LOCK=%d EV=%d KEY=%d T=%d H=%d", TelemetryArgs: "pass, unlock_flag, key_ev, key_val, temp_x10, humi",
		Vars: []exVar{
			{Name: "pass", Init: "0", Comment: "输入的 4 位密码"},
			{Name: "unlock_flag", Init: "0", Comment: "门锁开启标志"},
		},
	},
	{
		ID: "example-hifi-audio", Name: "Hi-Fi 音频解码器", Badge: "Hi-Fi 音频",
		Desc: "STM32F103C8T6 Hi-Fi 音频解码/播放原型：TIM3_CH1(PA6) 波形发生器 DDS 合成正弦波音频信号，经外接 RC 低通滤波与功放输出，可接 PCM5102 等 I2S/PCM DAC 作高保真回放；三个按键(PA8 上一曲/PA11 下一曲/PB12 静音) 切换曲目频率(440Hz/1kHz/2kHz/4kHz) 与幅度，OLED(I2C1 PB6/PB7) 显示曲目、频率、幅度与状态，USART1(PA9/PA10) 打印播放状态。",
		Keys: []exKey{{Index: 0, Pin: "PA8", Label: "上一曲/降频 (PA8)"}, {Index: 1, Pin: "PA11", Label: "下一曲/升频 (PA11)"}, {Index: 2, Pin: "PB12", Label: "静音/播放 (PB12)"}},
		InitActs: []exAct{
			actBlock("wave.start", "启动 DDS 波形发生器 TIM3_CH1 PA6 1kHz", map[string]string{
				"instance": "TIM3", "channel": "CH1", "pin": "PA6", "waveform": "正弦波", "freq_hz": "1000",
				"carrier_hz": "20000", "harmonics": "5", "amp_pct": "60", "bias_pct": "50", "phase_deg": "0",
			}),
		},
		Conditions: []exCond{
			{Label: "下一曲（KEY2 短按）？", Condition: "key1_event == 3",
				True: []exAct{
					actBlock("flow.set", "track = (track + 1) % 4", map[string]string{"variable": "track", "value": "(track + 1) % 4"}),
					actBlock("wave.update", "切换第 2 首 2kHz", map[string]string{"freq_hz": "2000", "amp_pct": "60", "bias_pct": "50", "phase_deg": "0"}),
				}},
			{Label: "上一曲（KEY1 短按）？", Condition: "key0_event == 3",
				True: []exAct{
					actBlock("flow.set", "track = (track + 3) % 4", map[string]string{"variable": "track", "value": "(track + 3) % 4"}),
					actBlock("wave.update", "切换低频曲目 440Hz", map[string]string{"freq_hz": "440", "amp_pct": "60", "bias_pct": "50", "phase_deg": "0"}),
				}},
			{Label: "静音/播放（KEY3 短按）？", Condition: "key2_event == 3",
				True: []exAct{
					actBlock("flow.set", "mute = 1 - mute", map[string]string{"variable": "mute", "value": "1 - mute"}),
				}},
			{Label: "当前静音？", Condition: "mute == 1",
				True: []exAct{
					actBlock("wave.stop", "停止音频输出", map[string]string{}),
				},
				False: []exAct{
					actBlock("wave.update", "恢复播放幅度", map[string]string{"freq_hz": "1000", "amp_pct": "60", "bias_pct": "50", "phase_deg": "0"}),
				}},
		},
		OLED: []exLine{
			{Text: "HIFI AUDIO"},
			{Text: "TRACK:%d/4", Args: "track"},
			{Text: "FREQ:1000Hz"},
			{Text: "MUTE:%d", Args: "mute"},
		},
		Telemetry: "TRACK=%d FREQ=1000 MUTE=%d KEY=%d/%d/%d", TelemetryArgs: "track, mute, key0_event, key1_event, key2_event",
		Vars: []exVar{
			{Name: "track", Init: "1", Comment: "当前曲目 0~3"},
			{Name: "mute", Init: "0", Comment: "静音标志 1=静音"},
		},
	},
	{
		ID: "example-road-flood", Name: "路面积水检测与远程预警", Badge: "路面积水",
		Desc: "路面积水监测终端：雨滴传感器(PA0 ADC1_CH0) 检测降雨强度，接触式水位/积水深度传感器(PA1 ADC1_CH1) 换算积水百分比，DHT11(PA11) 采集环境温湿度；积水超过阈值时点亮警示 LED(PC13)、蜂鸣器(PB12) 声光报警并驱动排水泵/闸机继电器(PB8)，ESP-01S(USART2 PA2/PA3) 通过 TCP 上报积水告警到市政平台；OLED(I2C1 0x3C) 实时显示雨量/水位/温度，USART1 输出遥测帧。",
		Comps: []exComp{
			{Component: "rain", Instance: "rain1", Model: "雨滴传感器", Pin: "PA0", Bus: "ADC1", Label: "雨滴传感器 (PA0 ADC1_CH0)"},
			{Component: "liquid_level", Instance: "water1", Model: "水位传感器", Pin: "PA1", Bus: "ADC1", Label: "积水水位传感器 (PA1 ADC1_CH1)"},
			{Component: "dht", Instance: "dht1", Model: "DHT11", Pin: "PA11", Bus: "GPIO", Label: "环境温湿度 DHT11 (PA11)"},
			{Component: "led", Instance: "led1", Model: "LED", Pin: "PC13", Bus: "GPIO", Label: "积水警示灯 (PC13)"},
			{Component: "buzzer", Instance: "buzzer1", Model: "有源蜂鸣器", Pin: "PB12", Bus: "GPIO", Label: "声光报警蜂鸣器 (PB12)"},
			{Component: "relay", Instance: "pump_relay", Model: "继电器模块", Pin: "PB8", Bus: "GPIO", Label: "排水泵继电器 (PB8)"},
		},
		ESP: &exESP{Bus: "USART2", CloudData: "ROAD_FLOOD_STATUS"},
		Reads: []exRead{
			{Component: "rain", Instance: "rain1", Model: "雨滴传感器", Channel: "percent", Variable: "rain_pct", Comment: "降雨强度 0~100%"},
			{Component: "liquid_level", Instance: "water1", Model: "水位传感器", Channel: "percent", Variable: "water_pct", Comment: "积水水位 0~100%"},
			{Component: "dht", Instance: "dht1", Model: "DHT11", Channel: "temperature_x10", Variable: "temp_x10", Comment: "环境温度 ×10 ℃"},
			{Component: "dht", Instance: "dht1", Model: "DHT11", Channel: "humidity", Variable: "humi", Comment: "环境湿度 %RH"},
		},
		Conditions: []exCond{
			{Label: "路面积水超限？", Condition: "water_pct > 40 || (rain_pct > 60 && water_pct > 20)",
				True: []exAct{
					actWrite("led", "led1", "LED", "on_off", "1", "点亮警示灯"),
					actWrite("buzzer", "buzzer1", "有源蜂鸣器", "beep", "200", "蜂鸣器告警"),
					actWrite("relay", "pump_relay", "继电器模块", "on_off", "1", "启动排水泵"),
					actTcpSend("USART2", "ROAD_FLOOD_ALERT", "上报积水告警"),
					actBlock("flow.set", "flood_flag = 1", map[string]string{"variable": "flood_flag", "value": "1"}),
				}},
			{Label: "积水解除？", Condition: "water_pct <= 20 && rain_pct <= 40",
				True: []exAct{
					actWrite("led", "led1", "LED", "on_off", "0", "关闭警示灯"),
					actWrite("relay", "pump_relay", "继电器模块", "on_off", "0", "停止排水泵"),
					actBlock("flow.set", "flood_flag = 0", map[string]string{"variable": "flood_flag", "value": "0"}),
				}},
		},
		OLED: []exLine{
			{Text: "ROAD FLOOD"},
			{Text: "RAIN:%d%% WATER:%d%%", Args: "rain_pct, water_pct"},
			{Text: "T:%d.%dC H:%d%%", Args: "(temp_x10 / 10), (temp_x10 % 10), humi"},
			{Text: "ALARM:%d", Args: "flood_flag"},
		},
		Telemetry: "RAIN=%d WATER=%d T=%d H=%d ALM=%d", TelemetryArgs: "rain_pct, water_pct, temp_x10, humi, flood_flag",
		Vars: []exVar{{Name: "flood_flag", Init: "0", Comment: "积水报警标志"}},
	},
	{
		ID: "example-pingpong-robot", Name: "适老化乒乓球拾取机器人", Badge: "拾球机器人",
		Desc: "适老化乒乓球拾取机器人：HC-SR04 超声波(PB14 TRIG/PB15 ECHO) 测距寻找球，红外避障(PA0) 检测桌腿/障碍；SG90 舵机(PA6) 带动拾取手臂扫球，L298N(PA7/PB0) 驱动底盘前进/后退，吸球风扇/负压电机(PB8) 吸起乒乓球，OLED 显示距离/状态，按键(PA8 启动/PB12 停止) 控制，LED(PC13) 指示工作；接近目标后停车、舵机下探并开启负压吸球，完成后返回巡航。",
		Comps: []exComp{
			{Component: "ultrasonic", Instance: "us1", Model: "HC-SR04", Pin: "PB14", Pin2: "PB15", Bus: "GPIO", Label: "超声波 HC-SR04 (TRIG PB14/ECHO PB15)"},
			{Component: "ir_obstacle", Instance: "ir1", Model: "红外避障模块", Pin: "PA0", Bus: "ADC1", Label: "红外避障 (PA0)"},
			{Component: "servo", Instance: "arm", Model: "SG90", Pin: "PA6", Bus: "PWM", Label: "拾取手臂舵机 SG90 (PA6)"},
			{Component: "motor", Instance: "drive", Model: "L298N", Pin: "PA7", Pin2: "PB0", Bus: "PWM", Label: "底盘电机 L298N (PA7/PB0)"},
			{Component: "fan", Instance: "suction", Model: "风扇", Pin: "PB8", Bus: "TIM4", Label: "负压吸球风扇 (PB8)"},
			{Component: "led", Instance: "led1", Model: "LED", Pin: "PC13", Bus: "GPIO", Label: "工作指示灯 (PC13)"},
		},
		Keys: []exKey{{Index: 0, Pin: "PA8", Label: "启动/暂停 (PA8)"}, {Index: 1, Pin: "PB12", Label: "急停 (PB12)"}},
		Reads: []exRead{
			{Component: "ultrasonic", Instance: "us1", Model: "HC-SR04", Channel: "distance", Variable: "dist_cm", Comment: "前方目标距离 cm"},
			{Component: "ir_obstacle", Instance: "ir1", Model: "红外避障模块", Channel: "alarm", Variable: "obstacle", Comment: "红外避障触发 0/1"},
		},
		Conditions: []exCond{
			{Label: "急停或遇到障碍？", Condition: "key1_event == 3 || obstacle == 1",
				True: []exAct{
					actWrite("motor", "drive", "L298N", "stop", "0", "底盘停止"),
					actWrite("fan", "suction", "风扇", "speed", "0", "关闭负压"),
					actWrite("led", "led1", "LED", "on_off", "0", "指示灯灭"),
					actBlock("flow.set", "run_flag = 0", map[string]string{"variable": "run_flag", "value": "0"}),
				}},
			{Label: "按键启动？", Condition: "key0_event == 3",
				True: []exAct{
					actBlock("flow.set", "run_flag = 1", map[string]string{"variable": "run_flag", "value": "1"}),
				}},
			{Label: "发现近处乒乓球且运行中？", Condition: "run_flag == 1 && dist_cm > 0 && dist_cm < 18",
				True: []exAct{
					actWrite("motor", "drive", "L298N", "stop", "0", "停车"),
					actWrite("servo", "arm", "SG90", "angle", "90", "手臂下探拾球"),
					actWrite("fan", "suction", "风扇", "speed", "100", "负压吸球"),
					actWrite("led", "led1", "LED", "on_off", "1", "拾取指示"),
				}},
			{Label: "巡航前进？", Condition: "run_flag == 1 && dist_cm >= 18",
				True: []exAct{
					actWrite("servo", "arm", "SG90", "angle", "30", "手臂抬起"),
					actWrite("motor", "drive", "L298N", "speed", "55", "缓慢前进"),
					actWrite("fan", "suction", "风扇", "speed", "0", "关闭负压"),
					actWrite("led", "led1", "LED", "on_off", "1", "巡航指示"),
				}},
		},
		OLED: []exLine{
			{Text: "BALL PICKER"},
			{Text: "DIST:%dcm", Args: "dist_cm"},
			{Text: "OBST:%d RUN:%d", Args: "obstacle, run_flag"},
			{Text: "ARM:%d KEY:%d", Args: "key0_event, key1_event"},
		},
		Telemetry: "DIST=%d OBST=%d RUN=%d KEY=%d/%d", TelemetryArgs: "dist_cm, obstacle, run_flag, key0_event, key1_event",
		Vars: []exVar{{Name: "run_flag", Init: "0", Comment: "机器人运行标志"}},
	},
	{
		ID: "example-child-tracker", Name: "儿童防走失", Badge: "儿童防走失",
		Desc: "儿童防走失系统：手环端与监护端通过 2.4G/433M 无线串口模块(USART3 PB10 TX/PB11 RX，9600/115200) 通信，监护端周期读取无线串口接收长度判断手环是否在范围内；连续多个周期收不到信标判断儿童走失，蜂鸣器(PB12) 与双色指示灯 LED(PC13) 报警，SOS 按键(PA8) 可手动求助，ESP-01S(USART2 PA2/PA3) 将走失告警和状态上传家长手机；OLED 显示信号/丢失计数/报警状态。",
		Comps: []exComp{
			{Component: "wireless_uart", Instance: "beacon", Model: "无线模块", Bus: "USART3", TX: "PB10", RX: "PB11", Pin: "-", Label: "手环无线信标接收 (USART3 PB10/PB11)"},
			{Component: "buzzer", Instance: "buzzer1", Model: "有源蜂鸣器", Pin: "PB12", Bus: "GPIO", Label: "走失蜂鸣器 (PB12)"},
			{Component: "led", Instance: "led1", Model: "LED", Pin: "PC13", Bus: "GPIO", Label: "走失指示灯 (PC13)"},
		},
		Keys: []exKey{{Index: 0, Pin: "PA8", Label: "SOS 求助按键 (PA8)"}},
		ESP:  &exESP{Bus: "USART2", CloudData: "CHILD_TRACKER_ONLINE"},
		Reads: []exRead{
			{Component: "wireless_uart", Instance: "beacon", Model: "无线模块", Channel: "len", Variable: "rx_len", Comment: "无线串口接收字节数"},
		},
		Conditions: []exCond{
			{Label: "收到手环信标？", Condition: "rx_len > 0",
				True: []exAct{
					actBlock("flow.set", "lost_count = 0", map[string]string{"variable": "lost_count", "value": "0"}),
				},
				False: []exAct{
					actBlock("flow.set", "lost_count = lost_count + 1", map[string]string{"variable": "lost_count", "value": "lost_count + 1"}),
				}},
			{Label: "连续丢失超阈值或 SOS？", Condition: "lost_count > 5 || key0_event == 3",
				True: []exAct{
					actBlock("flow.set", "lost_flag = 1", map[string]string{"variable": "lost_flag", "value": "1"}),
					actWrite("buzzer", "buzzer1", "有源蜂鸣器", "beep", "200", "走失报警"),
					actWrite("led", "led1", "LED", "on_off", "1", "走失指示"),
					actTcpSend("USART2", "CHILD_LOST_ALERT", "上报儿童走失告警"),
				}},
			{Label: "重新收到信标并解除？", Condition: "lost_count == 0 && key0_event != 3",
				True: []exAct{
					actBlock("flow.set", "lost_flag = 0", map[string]string{"variable": "lost_flag", "value": "0"}),
					actWrite("buzzer", "buzzer1", "有源蜂鸣器", "on_off", "0", "关闭蜂鸣器"),
					actWrite("led", "led1", "LED", "on_off", "0", "关闭指示灯"),
				}},
		},
		OLED: []exLine{
			{Text: "KID TRACKER"},
			{Text: "RX:%d LOST:%d", Args: "rx_len, lost_count"},
			{Text: "ALARM:%d", Args: "lost_flag"},
			{Text: "SOS KEY:%d", Args: "key0_event"},
		},
		Telemetry: "RX=%d LOST=%d ALM=%d KEY=%d", TelemetryArgs: "rx_len, lost_count, lost_flag, key0_event",
		Vars: []exVar{
			{Name: "lost_count", Init: "0", Comment: "连续未收到信标的周期数"},
			{Name: "lost_flag", Init: "0", Comment: "走失报警标志"},
		},
	},
	{
		ID: "example-kitchen-safety", Name: "厨房安全监测报警", Badge: "厨房安全",
		Desc: "厨房安全监测报警：MQ-2 可燃气体/烟雾传感器(PA0 ADC1_CH0) 采集气体浓度，火焰传感器(PA1 ADC1_CH1) 检测明火强度，DHT11(PA11) 监测厨房温湿度；气体超限或明火时蜂鸣器(PB12) 声光报警、排风风扇(PA6 TIM3_CH1 PWM 100%) 强排、燃气电磁阀继电器(PB8) 切断气源，OLED 显示气体/火焰/温度；ESP-01S(USART2) 将厨房告警上传家人手机。",
		Comps: []exComp{
			{Component: "mq_gas", Instance: "mq2", Model: "MQ-2", Pin: "PA0", Bus: "ADC1", Label: "MQ-2 可燃气体/烟雾 (PA0 ADC1_CH0)"},
			{Component: "flame", Instance: "flame1", Model: "火焰传感器", Pin: "PA1", Bus: "ADC1", Label: "火焰传感器 (PA1 ADC1_CH1)"},
			{Component: "dht", Instance: "dht1", Model: "DHT11", Pin: "PA11", Bus: "GPIO", Label: "厨房温湿度 DHT11 (PA11)"},
			{Component: "buzzer", Instance: "buzzer1", Model: "有源蜂鸣器", Pin: "PB12", Bus: "GPIO", Label: "报警蜂鸣器 (PB12)"},
			{Component: "fan", Instance: "fan1", Model: "风扇", Pin: "PA6", Bus: "TIM3", Label: "排风风扇 (PA6 TIM3_CH1)"},
			{Component: "relay", Instance: "valve", Model: "继电器模块", Pin: "PB8", Bus: "GPIO", Label: "燃气电磁阀继电器 (PB8)"},
		},
		ESP: &exESP{Bus: "USART2", CloudData: "KITCHEN_STATUS_OK"},
		Reads: []exRead{
			{Component: "mq_gas", Instance: "mq2", Model: "MQ-2", Channel: "ppm", Variable: "gas_ppm", Comment: "可燃气体/烟雾浓度 ppm 估算"},
			{Component: "flame", Instance: "flame1", Model: "火焰传感器", Channel: "percent", Variable: "flame_pct", Comment: "火焰强度 0~100"},
			{Component: "dht", Instance: "dht1", Model: "DHT11", Channel: "temperature_x10", Variable: "temp_x10", Comment: "厨房温度 ×10 ℃"},
			{Component: "dht", Instance: "dht1", Model: "DHT11", Channel: "humidity", Variable: "humi", Comment: "厨房湿度 %RH"},
		},
		Conditions: []exCond{
			{Label: "燃气泄漏或明火？", Condition: "gas_ppm > 500 || flame_pct > 30 || temp_x10 > 550",
				True: []exAct{
					actBlock("flow.set", "alarm_flag = 1", map[string]string{"variable": "alarm_flag", "value": "1"}),
					actWrite("buzzer", "buzzer1", "有源蜂鸣器", "beep", "250", "声光报警"),
					actWrite("fan", "fan1", "风扇", "speed", "100", "排风风扇全速"),
					actWrite("relay", "valve", "继电器模块", "on_off", "0", "切断燃气电磁阀"),
					actTcpSend("USART2", "KITCHEN_GAS_FIRE_ALERT", "上报厨房告警"),
				}},
			{Label: "环境恢复正常？", Condition: "gas_ppm <= 300 && flame_pct <= 10 && temp_x10 <= 500",
				True: []exAct{
					actBlock("flow.set", "alarm_flag = 0", map[string]string{"variable": "alarm_flag", "value": "0"}),
					actWrite("buzzer", "buzzer1", "有源蜂鸣器", "on_off", "0", "关闭蜂鸣器"),
					actWrite("fan", "fan1", "风扇", "speed", "0", "关闭排风"),
					actWrite("relay", "valve", "继电器模块", "on_off", "1", "恢复燃气阀"),
				}},
		},
		OLED: []exLine{
			{Text: "KITCHEN SAFE"},
			{Text: "GAS:%dppm", Args: "gas_ppm"},
			{Text: "FLAME:%d%% T:%dC", Args: "flame_pct, (temp_x10 / 10)"},
			{Text: "ALARM:%d", Args: "alarm_flag"},
		},
		Telemetry: "GAS=%d FLAME=%d T=%d H=%d ALM=%d", TelemetryArgs: "gas_ppm, flame_pct, temp_x10, humi, alarm_flag",
		Vars: []exVar{{Name: "alarm_flag", Init: "0", Comment: "厨房报警标志"}},
	},
	{
		ID: "example-pet-collar", Name: "智能宠物项圈", Badge: "宠物项圈",
		Desc: "智能宠物项圈：DHT11(PA11) 采集体表/环境温度湿度，MPU6050(I2C1 0x68) 采集三轴加速度与角速度计算活动量并检测异常静止/剧烈运动；体温过热或长时间异常时蜂鸣器(PB12) 提醒、LED(PC13) 闪烁，ESP-01S(USART2) 上报宠物状态到主人手机；按键(PA8) 触发寻宠蜂鸣，OLED 显示体温/湿度/活动量/状态，USART1 输出遥测。",
		Comps: []exComp{
			{Component: "dht", Instance: "dht1", Model: "DHT11", Pin: "PA11", Bus: "GPIO", Label: "体表温湿度 DHT11 (PA11)"},
			{Component: "imu", Instance: "imu1", Model: "MPU6050", Bus: "I2C1", Address: "0x68", SCL: "PB6", SDA: "PB7", Label: "活动检测 MPU6050 (I2C1 0x68)"},
			{Component: "buzzer", Instance: "buzzer1", Model: "有源蜂鸣器", Pin: "PB12", Bus: "GPIO", Label: "寻宠/告警蜂鸣器 (PB12)"},
			{Component: "led", Instance: "led1", Model: "LED", Pin: "PC13", Bus: "GPIO", Label: "夜间警示 LED (PC13)"},
		},
		Keys: []exKey{{Index: 0, Pin: "PA8", Label: "寻宠按键 (PA8)"}},
		ESP:  &exESP{Bus: "USART2", CloudData: "PET_COLLAR_ONLINE"},
		Reads: []exRead{
			{Component: "dht", Instance: "dht1", Model: "DHT11", Channel: "temperature_x10", Variable: "temp_x10", Comment: "宠物周围温度 ×10 ℃"},
			{Component: "dht", Instance: "dht1", Model: "DHT11", Channel: "humidity", Variable: "humi", Comment: "湿度 %RH"},
			{Component: "imu", Instance: "imu1", Model: "MPU6050", Channel: "accel", Variable: "acc_raw", Comment: "活动量加速度原始值"},
			{Component: "imu", Instance: "imu1", Model: "MPU6050", Channel: "gyro", Variable: "gyro_raw", Comment: "角速度原始值"},
		},
		Conditions: []exCond{
			{Label: "体温/活动异常？", Condition: "temp_x10 > 390 || acc_raw > 13000 || gyro_raw > 11000",
				True: []exAct{
					actWrite("led", "led1", "LED", "on_off", "1", "LED 闪烁提示"),
					actWrite("buzzer", "buzzer1", "有源蜂鸣器", "beep", "120", "健康提醒蜂鸣"),
					actTcpSend("USART2", "PET_HEALTH_ALERT", "上报宠物异常"),
					actBlock("flow.set", "alert_flag = 1", map[string]string{"variable": "alert_flag", "value": "1"}),
				}},
			{Label: "状态恢复？", Condition: "temp_x10 <= 380 && acc_raw <= 10000 && gyro_raw <= 8000",
				True: []exAct{
					actWrite("led", "led1", "LED", "on_off", "0", "指示灯灭"),
					actBlock("flow.set", "alert_flag = 0", map[string]string{"variable": "alert_flag", "value": "0"}),
				}},
			{Label: "主人寻宠按键？", Condition: "key0_event == 3",
				True: []exAct{
					actWrite("buzzer", "buzzer1", "有源蜂鸣器", "beep", "300", "寻宠鸣叫"),
					actWrite("led", "led1", "LED", "on_off", "1", "寻宠闪灯"),
				}},
		},
		OLED: []exLine{
			{Text: "PET COLLAR"},
			{Text: "T:%d.%dC H:%d%%", Args: "(temp_x10 / 10), (temp_x10 % 10), humi"},
			{Text: "ACC:%d GYRO:%d", Args: "acc_raw, gyro_raw"},
			{Text: "ALERT:%d", Args: "alert_flag"},
		},
		Telemetry: "T=%d H=%d ACC=%d GYRO=%d ALM=%d", TelemetryArgs: "temp_x10, humi, acc_raw, gyro_raw, alert_flag",
		Vars: []exVar{{Name: "alert_flag", Init: "0", Comment: "宠物健康异常标志"}},
	},
	{
		ID: "example-cat-robot", Name: "多功能逗猫机器人", Badge: "逗猫机器人",
		Desc: "多功能逗猫机器人：PIR(PA0) 检测猫咪靠近，HC-SR04 超声波(PB14/PB15) 防撞；检测到猫时 SG90 舵机(PA6) 挥动逗猫杆、LED/激光灯(PC13) 闪烁吸引、底盘电机 L298N(PA7/PB0) 缓慢巡游；长时间无猫自动待机省电，OLED 显示距离/状态/逗猫次数，按键(PA8) 切换手动/自动模式，USART1 输出状态。",
		Comps: []exComp{
			{Component: "pir", Instance: "pir1", Model: "HC-SR501", Pin: "PA0", Bus: "GPIO", Label: "猫咪靠近 PIR (PA0)"},
			{Component: "ultrasonic", Instance: "us1", Model: "HC-SR04", Pin: "PB14", Pin2: "PB15", Bus: "GPIO", Label: "防撞超声波 HC-SR04 (PB14/PB15)"},
			{Component: "servo", Instance: "arm", Model: "SG90", Pin: "PA6", Bus: "PWM", Label: "逗猫杆舵机 SG90 (PA6)"},
			{Component: "motor", Instance: "drive", Model: "L298N", Pin: "PA7", Pin2: "PB0", Bus: "PWM", Label: "底盘电机 L298N (PA7/PB0)"},
			{Component: "led", Instance: "led1", Model: "LED", Pin: "PC13", Bus: "GPIO", Label: "激光/羽毛灯 LED (PC13)"},
			{Component: "buzzer", Instance: "buzzer1", Model: "有源蜂鸣器", Pin: "PB12", Bus: "GPIO", Label: "互动提示蜂鸣器 (PB12)"},
		},
		Keys: []exKey{{Index: 0, Pin: "PA8", Label: "自动/手动模式按键 (PA8)"}},
		Reads: []exRead{
			{Component: "pir", Instance: "pir1", Model: "HC-SR501", Channel: "motion", Variable: "motion", Comment: "猫咪靠近 0/1"},
			{Component: "ultrasonic", Instance: "us1", Model: "HC-SR04", Channel: "distance", Variable: "dist_cm", Comment: "前方障碍距离 cm"},
		},
		Conditions: []exCond{
			{Label: "切换自动/手动？", Condition: "key0_event == 3",
				True: []exAct{actBlock("flow.set", "manual = 1 - manual", map[string]string{"variable": "manual", "value": "1 - manual"})}},
			{Label: "检测到猫且距离安全？", Condition: "motion == 1 && dist_cm >= 12",
				True: []exAct{
					actWrite("servo", "arm", "SG90", "angle", "110", "挥动逗猫杆"),
					actWrite("led", "led1", "LED", "on_off", "1", "点亮吸引灯"),
					actWrite("motor", "drive", "L298N", "speed", "35", "缓慢巡游"),
					actBlock("flow.set", "play_count = play_count + 1", map[string]string{"variable": "play_count", "value": "play_count + 1"}),
				}},
			{Label: "障碍太近？", Condition: "dist_cm < 12 && dist_cm > 0",
				True: []exAct{
					actWrite("motor", "drive", "L298N", "reverse", "45", "后退避障"),
					actWrite("servo", "arm", "SG90", "angle", "40", "收回逗猫杆"),
				}},
			{Label: "无猫或手动待机？", Condition: "motion == 0 || manual == 1",
				True: []exAct{
					actWrite("servo", "arm", "SG90", "angle", "30", "待机姿态"),
					actWrite("led", "led1", "LED", "on_off", "0", "关闭吸引灯"),
					actWrite("motor", "drive", "L298N", "stop", "0", "底盘停止"),
				}},
		},
		OLED: []exLine{
			{Text: "CAT ROBOT"},
			{Text: "DIST:%dcm", Args: "dist_cm"},
			{Text: "MOTION:%d MODE:%d", Args: "motion, manual"},
			{Text: "PLAY:%d", Args: "play_count"},
		},
		Telemetry: "DIST=%d MOTION=%d MODE=%d PLAY=%d", TelemetryArgs: "dist_cm, motion, manual, play_count",
		Vars: []exVar{
			{Name: "manual", Init: "0", Comment: "手动待机标志 1=手动"},
			{Name: "play_count", Init: "0", Comment: "逗猫互动次数"},
		},
	},
	{
		ID: "example-alcohol-lock", Name: "车载酒精浓度检测及启动干预", Badge: "酒精锁",
		Desc: "车载酒精检测与启动干预：MQ-3 酒精传感器(PA0 ADC1_CH0) 采集驾驶员呼气酒精浓度并换算 ppm，启动按键(PA8) 模拟点火请求；酒精浓度超过阈值时继电器(PB8) 断开起动机/点火回路并保持锁定，蜂鸣器(PB12) 与红色 LED(PC13) 报警，OLED 显示酒精浓度/允许启动状态；ESP-01S(USART2) 可把酒驾拦截记录上传车队管理平台。",
		Comps: []exComp{
			{Component: "mq_gas", Instance: "mq3", Model: "MQ-3", Pin: "PA0", Bus: "ADC1", Label: "MQ-3 酒精传感器 (PA0 ADC1_CH0)"},
			{Component: "relay", Instance: "ign", Model: "继电器模块", Pin: "PB8", Bus: "GPIO", Label: "起动机/点火继电器 (PB8)"},
			{Component: "buzzer", Instance: "buzzer1", Model: "有源蜂鸣器", Pin: "PB12", Bus: "GPIO", Label: "酒驾报警蜂鸣器 (PB12)"},
			{Component: "led", Instance: "led1", Model: "LED", Pin: "PC13", Bus: "GPIO", Label: "酒驾报警灯 (PC13)"},
		},
		Keys: []exKey{{Index: 0, Pin: "PA8", Label: "启动检测按键 (PA8)"}},
		ESP:  &exESP{Bus: "USART2", CloudData: "ALCOHOL_LOCK_STATUS"},
		Reads: []exRead{
			{Component: "mq_gas", Instance: "mq3", Model: "MQ-3", Channel: "ppm", Variable: "alcohol_ppm", Comment: "酒精浓度 ppm 估算"},
		},
		Conditions: []exCond{
			{Label: "酒精浓度超限？", Condition: "alcohol_ppm > 200",
				True: []exAct{
					actBlock("flow.set", "lock_flag = 1", map[string]string{"variable": "lock_flag", "value": "1"}),
					actWrite("relay", "ign", "继电器模块", "on_off", "0", "断开点火回路"),
					actWrite("buzzer", "buzzer1", "有源蜂鸣器", "beep", "200", "酒驾声光报警"),
					actWrite("led", "led1", "LED", "on_off", "1", "酒驾报警灯亮"),
					actTcpSend("USART2", "ALCOHOL_LOCK_ALERT", "上报酒驾拦截"),
				}},
			{Label: "启动请求且未酒驾？", Condition: "key0_event == 3 && alcohol_ppm <= 200",
				True: []exAct{
					actBlock("flow.set", "lock_flag = 0", map[string]string{"variable": "lock_flag", "value": "0"}),
					actWrite("relay", "ign", "继电器模块", "on_off", "1", "允许启动点火"),
					actWrite("buzzer", "buzzer1", "有源蜂鸣器", "beep", "60", "启动提示音"),
					actWrite("led", "led1", "LED", "on_off", "0", "报警灯灭"),
				}},
			{Label: "酒精浓度恢复正常？", Condition: "alcohol_ppm <= 100",
				True: []exAct{
					actBlock("flow.set", "lock_flag = 0", map[string]string{"variable": "lock_flag", "value": "0"}),
					actWrite("buzzer", "buzzer1", "有源蜂鸣器", "on_off", "0", "关闭报警"),
					actWrite("led", "led1", "LED", "on_off", "0", "关闭报警灯"),
				}},
		},
		OLED: []exLine{
			{Text: "ALCOHOL LOCK"},
			{Text: "ALC:%dppm", Args: "alcohol_ppm"},
			{Text: "LOCK:%d", Args: "lock_flag"},
			{Text: "KEY:%d", Args: "key0_event"},
		},
		Telemetry: "ALC=%d LOCK=%d KEY=%d", TelemetryArgs: "alcohol_ppm, lock_flag, key0_event",
		Vars: []exVar{{Name: "lock_flag", Init: "0", Comment: "酒驾锁定标志 1=禁止启动"}},
	},
}
