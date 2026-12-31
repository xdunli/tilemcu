package main

// buildCarBlockDefs adds native four-wheel car control blocks used by the
// mecanum-wheel-car-ble-voice-stm32 template. All logic lives in the BSP
// runtime (bsp_car_*), so generated projects never need inline C blocks.
func buildCarBlockDefs() []*BlockDef {
	in := []PortDef{{"in", "输入"}}
	out := []PortDef{{"out", "输出"}}
	return []*BlockDef{
		{
			Type:     "car.init",
			Name:     "四轮小车驱动初始化（4×PWM + 8×方向 + 使能）",
			Category: CatPeripheral,
			Description: "初始化 L298N / TB6612 等双 H 桥四轮小车：4 路 TIM3 通道 PWM（默认 PA6/PA7/PB0/PB1）、" +
				"8 路 IN1/IN2 方向引脚（默认 PE4/PE5、PE3/PE2、PD12/PD13、PD14/PD15）以及公共使能脚（默认 PC4 拉高），" +
				"PWM 1kHz / 1000 级调速，速度范围 -1000~1000。",
			Inputs: in, Outputs: out,
			Params: []ParamDef{
				pinParam("pwm1", "右前 PWM（TIM3_CH1）", "PA6"),
				pinParam("pwm2", "右后 PWM（TIM3_CH2）", "PA7"),
				pinParam("pwm3", "左前 PWM（TIM3_CH3）", "PB0"),
				pinParam("pwm4", "左后 PWM（TIM3_CH4）", "PB1"),
				pinParam("in1_1", "右前 IN1", "PE4"),
				pinParam("in2_1", "右前 IN2", "PE5"),
				pinParam("in1_2", "右后 IN1", "PE3"),
				pinParam("in2_2", "右后 IN2", "PE2"),
				pinParam("in1_3", "左前 IN1", "PD12"),
				pinParam("in2_3", "左前 IN2", "PD13"),
				pinParam("in1_4", "左后 IN1", "PD14"),
				pinParam("in2_4", "左后 IN2", "PD15"),
				pinParam("en", "公共使能 EN", "PC4"),
				{Key: "hz", Label: "PWM 频率 (Hz)", Kind: "number", Default: "1000"},
			},
		},
		{
			Type:     "car.motor",
			Name:     "小车单轮调速",
			Category: CatPeripheral,
			Description: "单独设置一个车轮的转速与方向（-1000~1000，0 停止，正负号对应正反转）；" +
				"速度支持变量/表达式，可用于四轮独立差速或机械臂底盘控制。",
			Inputs: in, Outputs: out,
			Params: []ParamDef{
				{Key: "motor", Label: "车轮位置", Kind: "select", Default: "右前", Options: []string{"右前", "右后", "左前", "左后"}},
				{Key: "speed", Label: "速度（-1000~1000 / 变量）", Kind: "text", Default: "500"},
			},
		},
		{
			Type:        "car.move",
			Name:        "小车运动控制（前进/后退/左转/右转/停止）",
			Category:    CatPeripheral,
			Description: "按参考工程的方向映射控制四轮：前进=右前/右后反转、左前/左后正转；后退相反；左转四轮同向反转、右转四轮同向正转；停止四轮输出 0。速度支持变量/表达式。",
			Inputs:      in, Outputs: out,
			Params: []ParamDef{
				{Key: "action", Label: "动作", Kind: "select", Default: "前进", Options: []string{"停止", "前进", "后退", "左转", "右转"}},
				{Key: "speed", Label: "速度（0~1000 / 变量）", Kind: "text", Default: "500"},
			},
		},
		{
			Type:        "car.led_flash",
			Name:        "小车 LED 闪烁 N 次",
			Category:    CatPeripheral,
			Description: "让指定 LED 按「亮 ms → 灭 ms」循环闪烁指定次数（默认 PB13、3 次、150ms，对应参考工程 LED_Flash_3Times）。",
			Inputs:      in, Outputs: out,
			Params: []ParamDef{
				pinParam("pin", "LED 引脚", "PB13"),
				{Key: "times", Label: "闪烁次数", Kind: "number", Default: "3"},
				{Key: "ms", Label: "亮/灭时长 (ms)", Kind: "number", Default: "150"},
			},
		},
		{
			Type:     "car.avoidance",
			Name:     "超声波避障动作（后退 + 6 步巡逻）",
			Category: CatPeripheral,
			Description: "按参考工程 HCSR04_Avoidance 的状态机执行：距离 >0 且 < 阈值时停车 2s、后退 0.5s；" +
				"否则前进 0.5s 后按内部 ver(0~5) 循环执行「前/左/前/右+闪灯/前/左」巡逻动作与 LED 指示。",
			Inputs: in, Outputs: out,
			Params: []ParamDef{
				{Key: "distance", Label: "距离变量 (cm)", Kind: "variable", Default: "distance_cm"},
				{Key: "threshold", Label: "避障阈值 (cm)", Kind: "text", Default: "25"},
				{Key: "forward_speed", Label: "前进/转向速度", Kind: "text", Default: "500"},
				{Key: "backward_speed", Label: "后退速度", Kind: "text", Default: "600"},
				pinParam("led_pin", "状态 LED 引脚", "PB13"),
			},
		},
	}
}
