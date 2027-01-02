//go:build !js

package app

func buildBlockDefs() []*BlockDef {
	var defs []*BlockDef
	add := func(d *BlockDef) {
		if d.Inputs == nil {
			d.Inputs = []PortDef{}
		}
		if d.Outputs == nil {
			d.Outputs = []PortDef{}
		}
		defs = append(defs, d)
	}
	ioIn, ioOut := inOut()

	// ---- 控制流程 ----
	add(&BlockDef{Type: "flow.loop", Name: "循环执行", Category: "控制流程", Description: "创建一个主循环 / while 循环，循环体从右侧“循环体”端口继续连线。",
		Inputs: ioIn, Outputs: []PortDef{{"body", "循环体"}, {"exit", "退出"}},
		Params: []ParamDef{{Key: "condition", Label: "循环条件", Kind: "text", Default: "1", Placeholder: "例如 1 或 running"}}})
	add(&BlockDef{Type: "flow.if", Name: "条件判断", Category: "控制流程", Description: "根据条件表达式把流程分流到“是”或“否”分支；“继续”端口在分支结束后接着执行。",
		Inputs: ioIn, Outputs: []PortDef{{"true", "是"}, {"false", "否"}, {"next", "继续"}},
		Params:       []ParamDef{{Key: "condition", Label: "条件表达式", Kind: "text", Default: "counter > 10", Placeholder: "例如 button_state == 0"}},
		CodeTemplate: "if ({condition}) {\n    // true branch\n} else {\n    // false branch\n}",
		MatchRules:   []string{"if (expr) stmt", "if (expr) stmt else stmt"}})
	add(&BlockDef{Type: "flow.switch", Name: "多路分支 switch", Category: CatBasic, Description: "按表达式值进入 case1 / case2 / default 分支，结束后从“继续”端口执行。",
		Inputs: ioIn, Outputs: []PortDef{{"case1", "case 1"}, {"case2", "case 2"}, {"default", "default"}, {"next", "继续"}},
		Params: []ParamDef{
			{Key: "expression", Label: "表达式", Kind: "text", Default: "mode"},
			{Key: "case1", Label: "case 1 值", Kind: "text", Default: "1"},
			{Key: "case2", Label: "case 2 值", Kind: "text", Default: "2"},
		},
		CodeTemplate: "switch ({expression}) {\ncase {case1}: /* branch */ break;\ncase {case2}: /* branch */ break;\ndefault: /* branch */ break;\n}",
		MatchRules:   []string{"switch (expr) { case const: ... }"}})
	add(&BlockDef{Type: "flow.for", Name: "for 循环", Category: CatBasic, Description: "带初始化、条件与步进的 for 循环；循环体从“循环体”端口继续，结束后走“退出”端口。",
		Inputs: ioIn, Outputs: []PortDef{{"body", "循环体"}, {"exit", "退出"}},
		Params: []ParamDef{
			{Key: "init", Label: "初始化", Kind: "text", Default: "i = 0"},
			{Key: "condition", Label: "循环条件", Kind: "text", Default: "i < 10"},
			{Key: "step", Label: "步进", Kind: "text", Default: "i++"},
		},
		CodeTemplate: "for ({init}; {condition}; {step}) {\n    // body\n}",
		MatchRules:   []string{"for (init; cond; step) stmt"}})
	add(&BlockDef{Type: "flow.break", Name: "break", Category: CatBasic, Description: "跳出当前循环或 switch 分支。",
		Inputs: []PortDef{{"in", "输入"}}, Outputs: []PortDef{}, CodeTemplate: "break;", MatchRules: []string{"break;"}})
	add(&BlockDef{Type: "flow.continue", Name: "continue", Category: CatBasic, Description: "跳过本次循环剩余代码，进入下一次迭代。",
		Inputs: []PortDef{{"in", "输入"}}, Outputs: []PortDef{}, CodeTemplate: "continue;", MatchRules: []string{"continue;"}})
	add(&BlockDef{Type: "flow.delay", Name: "延时", Category: "控制流程", Description: "阻塞延时指定毫秒数。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{{Key: "ms", Label: "毫秒", Kind: "number", Default: "500"}}})
	add(&BlockDef{Type: "flow.set", Name: "设置变量", Category: "控制流程", Description: "声明（首次使用）并赋值一个整型变量。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "variable", Label: "变量名", Kind: "variable", Default: "counter"},
			{Key: "value", Label: "值 / 表达式", Kind: "text", Default: "0"},
		}})
	add(&BlockDef{Type: "var.define", Name: "新建变量（类型 + 初值）", Category: CatBasic,
		Description: "在工程中预先新建一个有类型和初值的全局变量。放到流程前面或单独添加即可，之后所有积木的变量下拉/输入框都能直接选择或引用它，不会被自动改名。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "name", Label: "变量名", Kind: "text", Default: "my_value", Placeholder: "如 temp_a / lora_cad_a / retry_count", Help: "变量在整个工程中只声明一次；后续积木的变量输入框可直接选择同名变量复用同一个 C 变量，且不会被自动改名。"},
			{Key: "type", Label: "类型", Kind: "select", Default: "int", Options: userVarTypeOptions},
			{Key: "init", Label: "初值 / 表达式", Kind: "text", Default: "0", Placeholder: "0 / 1.5 / false"},
			{Key: "comment", Label: "备注", Kind: "text", Default: "", Placeholder: "可选，仅用于说明用途"},
		},
		CodeTemplate: "{type} {name} = {init};",
	})
	add(&BlockDef{Type: "flow.add", Name: "变量运算", Category: "控制流程", Description: "对变量做加减乘运算。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "variable", Label: "变量名", Kind: "text", Default: "counter"},
			{Key: "op", Label: "运算", Kind: "select", Default: "+=", Options: []string{"+=", "-=", "*="}},
			{Key: "value", Label: "值 / 表达式", Kind: "text", Default: "1"},
		}})
	add(&BlockDef{Type: "flow.return", Name: "返回", Category: "控制流程", Description: "从当前子程序返回。",
		Inputs: ioIn, Outputs: []PortDef{},
		Params: []ParamDef{{Key: "value", Label: "返回值", Kind: "text", Default: "0", Help: "主程序会忽略返回值"}}})
	add(&BlockDef{Type: "call.routine", Name: "调用子程序", Category: "控制流程", Description: "调用左侧“子程序”列表中的另一个流程块。",
		Inputs: ioIn, Outputs: ioOut,
		Params: []ParamDef{{Key: "routine", Label: "目标子程序", Kind: "routine", Default: ""}}})
	add(&BlockDef{Type: "macro.define", Name: "宏定义", Category: CatBasic, Description: "在生成工程的配置头文件中定义预处理宏（自动去重）。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "name", Label: "宏名称", Kind: "text", Default: "LED_BLINK_MS"},
			{Key: "value", Label: "宏值", Kind: "text", Default: "500"},
		},
		CodeTemplate: "#define {name} {value}", MatchRules: []string{"#define NAME VALUE"}})

	// ---- GPIO / 外设 ----
	add(&BlockDef{Type: "gpio.init", Name: "GPIO 初始化", Category: "GPIO / 外设", Description: "配置一个引脚的方向与上下拉模式。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			pinParam("pin", "引脚", "PA5"),
			{Key: "mode", Label: "模式", Kind: "select", Default: "推挽输出", Options: []string{"推挽输出", "开漏输出", "上拉输入", "下拉输入", "浮空输入", "模拟输入"}},
		}})
	add(&BlockDef{Type: "gpio.write", Name: "GPIO 输出", Category: "GPIO / 外设", Description: "把引脚置为高电平或低电平。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			pinParam("pin", "引脚", "PA5"),
			{Key: "level", Label: "电平", Kind: "select", Default: "高电平", Options: []string{"高电平", "低电平"}},
		}})
	add(&BlockDef{Type: "gpio.toggle", Name: "GPIO 翻转", Category: "GPIO / 外设", Description: "翻转引脚输出电平（常用于闪灯）。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{pinParam("pin", "引脚", "PA5")}})
	add(&BlockDef{Type: "gpio.read", Name: "GPIO 读取", Category: "GPIO / 外设", Description: "读取引脚电平到变量（0 或 1）。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			pinParam("pin", "引脚", "PA0"),
			{Key: "variable", Label: "保存到变量", Kind: "text", Default: "button_state"},
		}})
	add(&BlockDef{Type: "adc.read", Name: "ADC 采样", Category: "GPIO / 外设", Description: "读取 ADC 通道采样值，可选内置抗干扰滤波（默认关闭，开启后按需生成滤波代码）。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "ADC 实例", Kind: "select", Dynamic: "adc", Default: "ADC1"},
			{Key: "channel", Label: "通道", Kind: "select", Default: "0", Options: []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14", "15"}},
			{Key: "variable", Label: "保存到变量", Kind: "text", Default: "adc_value"},
			{Key: "filter_mode", Label: "抗干扰滤波", Kind: "select", Default: adcFilterOff, Options: adcFilterModeOptions, Help: "默认关闭保持旧工程完全兼容；高阻/缓变模拟传感器推荐“工业抗工频”，实时采样可选“快速去极值”。"},
			{Key: "filter_alpha", Label: "平滑系数 α（EMA）", Kind: "text", Default: "0.20", Placeholder: "0.20", Help: "仅“工业抗工频”启用 EMA 时生效，范围 0.05~1.0，推荐 0.20~0.25；越小越平滑但响应越慢。"},
		}})
	add(&BlockDef{Type: "pwm.output", Name: "PWM 输出", Category: "GPIO / 外设", Description: "配置定时器 PWM 通道并设置频率与占空比。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "定时器", Kind: "select", Dynamic: "timer", Default: "TIM2"},
			{Key: "channel", Label: "通道", Kind: "select", Default: "CH1", Options: []string{"CH1", "CH2", "CH3", "CH4"}},
			pinParam("pin", "输出引脚", "PA0"),
			{Key: "frequency", Label: "频率 (Hz)", Kind: "number", Default: "1000"},
			{Key: "duty", Label: "占空比 (%)", Kind: "number", Default: "50"},
		}})
	add(&BlockDef{Type: "pwm.update", Name: "PWM 动态调频调宽", Category: CatSignal, Description: "保持同一路 PWM 运行，在运行中动态修改频率与占空比（适合调光、调速、音频输出）。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "定时器", Kind: "select", Dynamic: "timer", Default: "TIM3"},
			{Key: "channel", Label: "通道", Kind: "select", Default: "CH1", Options: []string{"CH1", "CH2", "CH3", "CH4"}},
			pinParam("pin", "输出引脚", "PA6"),
			{Key: "frequency", Label: "频率 (Hz)", Kind: "number", Default: "1000"},
			{Key: "duty", Label: "占空比 (%)", Kind: "number", Default: "50"},
		}})
	add(&BlockDef{Type: "pwm.stop", Name: "PWM 停止输出", Category: CatSignal, Description: "停止指定定时器通道的 PWM 输出并将比较值清零。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "定时器", Kind: "select", Dynamic: "timer", Default: "TIM3"},
			{Key: "channel", Label: "通道", Kind: "select", Default: "CH1", Options: []string{"CH1", "CH2", "CH3", "CH4"}},
		}})
	waveOpts := []string{"正弦波", "余弦波", "方波", "三角波", "锯齿波", "傅里叶合成-方波", "傅里叶合成-三角波", "傅里叶合成-锯齿波", "自定义傅里叶级数"}
	add(&BlockDef{Type: "wave.start", Name: "波形发生器启动", Category: CatSignal, Description: "用定时器 PWM + 查表 DDS 产生正弦/余弦/方波/三角波/锯齿波，或按傅里叶级数实时合成波形（外接 RC 低通滤波后输出模拟波形）。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "定时器", Kind: "select", Dynamic: "timer", Default: "TIM3"},
			{Key: "channel", Label: "通道", Kind: "select", Default: "CH1", Options: []string{"CH1", "CH2", "CH3", "CH4"}},
			pinParam("pin", "输出引脚", "PA6"),
			{Key: "waveform", Label: "波形", Kind: "select", Default: "正弦波", Options: waveOpts},
			{Key: "freq_hz", Label: "输出频率 (Hz)", Kind: "number", Default: "100"},
			{Key: "carrier_hz", Label: "PWM 载波频率 (Hz)", Kind: "number", Default: "20000"},
			{Key: "harmonics", Label: "傅里叶项数", Kind: "select", Default: "5", Options: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14", "15"}},
			{Key: "amp_pct", Label: "幅度 (%)", Kind: "number", Default: "80"},
			{Key: "bias_pct", Label: "直流偏置 (%)", Kind: "number", Default: "50"},
			{Key: "phase_deg", Label: "初相位 (°)", Kind: "number", Default: "0"},
		}})
	add(&BlockDef{Type: "wave.update", Name: "波形发生器调频调幅", Category: CatSignal, Description: "运行中修改波形发生器输出频率、幅度、直流偏置与相位。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "freq_hz", Label: "输出频率 (Hz)", Kind: "number", Default: "200"},
			{Key: "amp_pct", Label: "幅度 (%)", Kind: "number", Default: "80"},
			{Key: "bias_pct", Label: "直流偏置 (%)", Kind: "number", Default: "50"},
			{Key: "phase_deg", Label: "初相位 (°)", Kind: "number", Default: "0"},
		}})
	add(&BlockDef{Type: "wave.stop", Name: "波形发生器停止", Category: CatSignal, Description: "停止波形发生器合成并关闭 PWM 调制输出。",
		Inputs: ioIn, Outputs: ioOut, Params: nil})
	add(&BlockDef{Type: "fourier.coeff", Name: "自定义傅里叶谐波系数", Category: CatSignal, Description: "设置某一谐波次数 n 的余弦/正弦系数（×1000 定点），配合“波形发生器启动 → 自定义傅里叶级数”使用。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "harmonic", Label: "谐波次数 n", Kind: "select", Default: "1", Options: []string{"1", "2", "3", "4", "5", "6", "7", "8"}},
			{Key: "cos_x1000", Label: "余弦系数 aₙ (×0.001)", Kind: "number", Default: "0"},
			{Key: "sin_x1000", Label: "正弦系数 bₙ (×0.001)", Kind: "number", Default: "1000"},
		}})
	add(&BlockDef{Type: "scope.capture", Name: "示波器 ADC 采集", Category: CatSignal, Description: "按设定采样率和触发条件连续采集一帧 ADC 波形到示波器缓冲区（最多 256 点）。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "ADC 实例", Kind: "select", Dynamic: "adc", Default: "ADC1"},
			{Key: "channel", Label: "通道", Kind: "select", Default: "0", Options: []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"}},
			{Key: "sample_count", Label: "采样点数", Kind: "select", Default: "128", Options: []string{"64", "128", "256"}},
			{Key: "sample_rate_hz", Label: "采样率 (Hz)", Kind: "number", Default: "10000"},
			{Key: "trigger", Label: "触发方式", Kind: "select", Default: "软件立即", Options: []string{"软件立即", "上升沿", "下降沿"}},
			{Key: "trigger_level_pct", Label: "触发电平 (%)", Kind: "number", Default: "50"},
		}})
	add(&BlockDef{Type: "scope.measure", Name: "示波器波形测量", Category: CatSignal, Description: "对最近一帧采集波形计算峰峰值、有效值、平均值、最大/最小值、频率、占空比并保留最近一次傅里叶分析结果。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "vref_mv", Label: "ADC 参考电压 (mV)", Kind: "number", Default: "3300"},
			{Key: "vdiv_x10", Label: "前端分压比 (×0.1)", Kind: "number", Default: "10"},
		}})
	add(&BlockDef{Type: "scope.metric", Name: "读取示波器测量值", Category: CatSignal, Description: "把波形测量结果（峰峰值/有效值/平均值/最大/最小/频率/占空比/基波频率/基波幅度/THD）保存到变量。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "metric", Label: "测量项", Kind: "select", Default: "峰峰值 (mV)", Options: []string{"峰峰值 (mV)", "有效值 (mV)", "平均值 (mV)", "最大值 (mV)", "最小值 (mV)", "频率 (Hz)", "占空比 (0.001)", "基波频率 (Hz)", "基波幅度 (mV)", "THD (0.001)"}},
			{Key: "variable", Label: "保存到变量", Kind: "text", Default: "scope_value"},
		}})
	add(&BlockDef{Type: "scope.fft", Name: "示波器 FFT / 傅里叶分析", Category: CatSignal, Description: "对最近一帧波形做 DFT/FFT 分析，求基波频率、基波幅度与 THD，并把频谱写入缓冲区。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "sample_rate_hz", Label: "采样率 (Hz)", Kind: "number", Default: "10000"},
		}})
	add(&BlockDef{Type: "scope.plot_oled", Name: "示波器波形显示到 OLED", Category: CatSignal, Description: "将最近一帧波形绘制到 128×64 OLED 屏幕（需先初始化 OLED）。",
		Inputs: ioIn, Outputs: ioOut, Params: nil})
	add(&BlockDef{Type: "scope.uart_dump", Name: "示波器波形串口输出", Category: CatSignal, Description: "把最近一帧采样值以 CSV 文本经串口输出，方便串口示波器上位机查看。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "串口", Kind: "select", Default: "USART1", Options: []string{"USART1", "USART2", "USART3"}},
			{Key: "max_points", Label: "最多输出点数", Kind: "select", Default: "32", Options: []string{"16", "32", "64", "128", "256"}},
		}})
	add(&BlockDef{Type: "power.init", Name: "功耗仪初始化", Category: CatSignal, Description: "配置功耗仪的电压/电流 ADC 通道、分压比、电流采样换算 (mV/A) 与采样参数。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "v_channel", Label: "电压 ADC 通道", Kind: "select", Default: "0", Options: []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"}},
			{Key: "i_channel", Label: "电流 ADC 通道", Kind: "select", Default: "1", Options: []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"}},
			{Key: "vref_mv", Label: "ADC 参考电压 (mV)", Kind: "number", Default: "3300"},
			{Key: "vdiv_x10", Label: "电压分压比 (×0.1)", Kind: "number", Default: "10"},
			{Key: "i_mv_per_a", Label: "电流采样 (mV/A)", Kind: "number", Default: "100"},
			{Key: "i_zero_pct", Label: "电流零点偏置 (%)", Kind: "number", Default: "0"},
			{Key: "sample_count", Label: "每帧采样点数", Kind: "select", Default: "128", Options: []string{"64", "128", "256"}},
			{Key: "sample_rate_hz", Label: "采样率 (Hz)", Kind: "number", Default: "2000"},
		}})
	add(&BlockDef{Type: "power.measure", Name: "功耗仪测量", Category: CatSignal, Description: "同步采集电压与电流波形，计算真有效值电压/电流、有功功率、视在功率、功率因数、频率并累计电能。",
		Inputs: ioIn, Outputs: ioOut, Params: nil})
	add(&BlockDef{Type: "power.metric", Name: "读取功耗仪测量值", Category: CatSignal, Description: "把最近一次功耗仪测量结果保存到变量。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "metric", Label: "测量项", Kind: "select", Default: "有功功率 (mW)", Options: []string{"电压有效值 (mV)", "电流有效值 (mA)", "有功功率 (mW)", "视在功率 (mVA)", "功率因数 (0.001)", "累计电能 (mJ)", "频率 (Hz)"}},
			{Key: "variable", Label: "保存到变量", Kind: "text", Default: "power_value"},
		}})
	add(&BlockDef{Type: "power.reset", Name: "功耗仪累计清零", Category: CatSignal, Description: "清零累计电能并重置积分时间。",
		Inputs: ioIn, Outputs: ioOut, Params: nil})
	add(&BlockDef{Type: "exti.attach", Name: "外部中断", Category: "GPIO / 外设", Description: "为引脚绑定边沿中断。从“后续”端口继续主流程；连在“中断处理”端口后的块会生成中断服务函数。",
		Inputs: ioIn, Outputs: []PortDef{{"out", "后续"}, {"isr", "中断处理"}}, Params: []ParamDef{
			pinParam("pin", "引脚", "PA0"),
			{Key: "edge", Label: "触发边沿", Kind: "select", Default: "上升沿", Options: []string{"上升沿", "下降沿", "双边沿"}},
		},
		CodeTemplate: "tile_exti_attach(\"{pin}\", TILE_EDGE_RISING, isr_handler);",
		MatchRules:   []string{"HAL_GPIO_EXTI_Callback", "exti_attach(pin, edge, isr)"}})

	// ---- 独立按键与矩阵键盘 ----
	keyIdxOptions := []string{"0", "1", "2", "3", "4", "5", "6", "7"}
	keyPullOptions := []string{"内部上拉", "内部下拉", "浮空"}
	keyActiveOptions := []string{"低电平有效（按下接地）", "高电平有效（按下接 VCC）"}
	keyMetricOptions := []string{"按下状态 (0/1)", "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "按住时长 (ms)", "上次按下时长 (ms)", "累计按下次数"}
	keypadMetricOptions := []string{"当前按键编号 (0无, 1..16)", "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "事件按键编号", "按住时长 (ms)", "上次按下时长 (ms)", "累计按下次数"}
	add(&BlockDef{Type: "key.init", Name: "按键初始化", Category: "GPIO / 外设", Description: "初始化独立按键：支持 8 个逻辑按键（序号 0-7）、有效电平、上拉/下拉/浮空、消抖时间、长按阈值与双击窗口。按键事件由非阻塞状态机扫描，无需延时。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "index", Label: "按键序号", Kind: "select", Default: "0", Options: keyIdxOptions},
			pinParam("pin", "按键引脚", "PA0"),
			{Key: "active", Label: "按下电平", Kind: "select", Default: "低电平有效（按下接地）", Options: keyActiveOptions},
			{Key: "pull", Label: "引脚上下拉", Kind: "select", Default: "内部上拉", Options: keyPullOptions},
			{Key: "debounce_ms", Label: "消抖时间 (ms)", Kind: "number", Default: "20"},
			{Key: "long_ms", Label: "长按阈值 (ms)", Kind: "number", Default: "800"},
			{Key: "double_ms", Label: "双击窗口 (ms，0=关闭)", Kind: "number", Default: "250"},
		},
		CodeTemplate: "tile_key_init({index}, \"{pin}\", 0, 0, {debounce_ms}U, {long_ms}U, {double_ms}U);",
		MatchRules:   []string{"按键初始化", "button init", "key_init", "GPIO input debounce"}})
	add(&BlockDef{Type: "key.scan", Name: "按键扫描", Category: "GPIO / 外设", Description: "非阻塞扫描全部独立按键与矩阵键盘并推进消抖、长按、双击状态机。读取积木会自动扫描，也可在主循环中主动调用一次。",
		Inputs: ioIn, Outputs: ioOut, Params: nil,
		CodeTemplate: "tile_key_scan();",
		MatchRules:   []string{"key_scan", "button scan"}})
	add(&BlockDef{Type: "key.read", Name: "读取按键", Category: "GPIO / 外设", Description: "读取独立按键状态或事件。触发事件读取后会清零避免重复触发；短按在双击窗口后确认，长按达到阈值立即触发，双击为 5。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "index", Label: "按键序号", Kind: "select", Default: "0", Options: keyIdxOptions},
			{Key: "metric", Label: "读取内容", Kind: "select", Default: "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", Options: keyMetricOptions},
			{Key: "variable", Label: "保存到变量", Kind: "text", Default: "key_event"},
		},
		CodeTemplate: "{variable} = tile_key_event({index});",
		MatchRules:   []string{"button read", "key_event", "key_read", "按键事件"}})
	add(&BlockDef{Type: "key.combo", Name: "组合键判断", Category: "GPIO / 外设", Description: "判断多个独立按键是否同时按下（填写按键序号，逗号分隔，如 0,1）。全部按下时输出 1，否则 0。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "keys", Label: "按键序号列表", Kind: "text", Default: "0,1"},
			{Key: "variable", Label: "结果保存到", Kind: "text", Default: "key_combo"},
		},
		CodeTemplate: "{variable} = tile_key_combo(\"{keys}\");",
		MatchRules:   []string{"key combo", "组合键", "multi key"}})
	add(&BlockDef{Type: "keypad.init", Name: "矩阵键盘初始化", Category: "GPIO / 外设", Description: "初始化矩阵键盘（最多 4 行 × 4 列，逐行拉低/拉高扫描，列线带上拉/下拉）。行、列引脚用英文逗号分隔，例如 PB0,PB1,PB2,PB3 与 PB4,PB5,PB6,PB7。支持消抖、短按/长按/双击。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "rows", Label: "行引脚（逗号分隔）", Kind: "text", Default: "PB0,PB1,PB2,PB3"},
			{Key: "cols", Label: "列引脚（逗号分隔）", Kind: "text", Default: "PB4,PB5,PB6,PB7"},
			{Key: "active", Label: "有效电平", Kind: "select", Default: "低电平有效（按下接地）", Options: keyActiveOptions},
			{Key: "debounce_ms", Label: "消抖时间 (ms)", Kind: "number", Default: "20"},
			{Key: "long_ms", Label: "长按阈值 (ms)", Kind: "number", Default: "800"},
			{Key: "double_ms", Label: "双击窗口 (ms，0=关闭)", Kind: "number", Default: "250"},
		},
		CodeTemplate: "tile_keypad_init(\"{rows}\", \"{cols}\", 0, {debounce_ms}U, {long_ms}U, {double_ms}U);",
		MatchRules:   []string{"matrix keypad", "矩阵键盘", "keypad_init", "4x4 keypad"}})
	add(&BlockDef{Type: "keypad.scan", Name: "矩阵键盘扫描", Category: "GPIO / 外设", Description: "非阻塞扫描矩阵键盘并推进消抖与按键事件状态机。读取积木也会自动扫描。",
		Inputs: ioIn, Outputs: ioOut, Params: nil,
		CodeTemplate: "tile_keypad_scan();",
		MatchRules:   []string{"keypad_scan", "矩阵键盘扫描"}})
	add(&BlockDef{Type: "keypad.read", Name: "读取矩阵键盘", Category: "GPIO / 外设", Description: "读取矩阵键盘当前按键编号（0=无，1..16 按行优先编号）、事件、事件按键、按住时长、上次按下时长或累计按下次数。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "metric", Label: "读取内容", Kind: "select", Default: "当前按键编号 (0无, 1..16)", Options: keypadMetricOptions},
			{Key: "variable", Label: "保存到变量", Kind: "text", Default: "keypad_value"},
		},
		CodeTemplate: "{variable} = tile_keypad_metric(0);",
		MatchRules:   []string{"keypad read", "矩阵键盘读取", "keypad_metric"}})
	add(&BlockDef{Type: "dma.init", Name: "DMA 初始化", Category: CatPeripheral, Description: "配置 DMA 通道、传输方向与数据长度，供串口 / ADC / SPI 搬运数据。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "DMA 实例", Kind: "text", Default: "DMA1"},
			{Key: "channel", Label: "通道", Kind: "select", Default: "Channel1", Options: []string{"Channel1", "Channel2", "Channel3", "Channel4", "Channel5", "Channel6", "Channel7"}},
			{Key: "direction", Label: "方向", Kind: "select", Default: "外设到内存", Options: []string{"外设到内存", "内存到外设", "内存到内存"}},
			{Key: "length", Label: "数据长度", Kind: "number", Default: "64"},
		},
		CodeTemplate: "tile_dma_init(\"{instance}\", \"{channel}\", \"{direction}\", {length});",
		MatchRules:   []string{"DMA_InitTypeDef ... DMA_Init(...)"}})

	// ---- 通信总线 ----
	add(&BlockDef{Type: "uart.init", Name: "串口初始化", Category: "通信总线", Description: "初始化 UART 实例与波特率。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART1"},
			{Key: "baud", Label: "波特率", Kind: "select", Default: "115200", Options: []string{"9600", "19200", "38400", "57600", "115200", "230400", "460800", "921600"}},
			pinParam("tx", "TX 引脚", "PA9"),
			pinParam("rx", "RX 引脚", "PA10"),
		}})
	add(&BlockDef{Type: "uart.send", Name: "串口发送", Category: "通信总线", Description: "通过 UART 发送一段字符串。发送内容里的 %d/%u/%x/%s 等占位符可配合「格式化参数」使用（多个参数用英文逗号分隔；若内容中已写明变量名如 count = %d，可自动识别）。结尾可用复选框选择是否追加 \\r 回车和/或 \\n 换行（可同时勾选）；更多结尾内容可填在「更多结尾内容」中。发送内容与结尾内容里手写的 \\r、\\n、\\t、\\\\ 等转义写法会被自动识别，生成 main.c 时只输出一次转义（不会变成 \\\\r\\\\n）。中文默认按 GBK 编码，兼容常见串口助手；如串口助手设为 UTF-8 可切换编码。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART1"},
			{Key: "data", Label: "发送内容", Kind: "text", Default: "Hello TileMCU", Placeholder: `例如 温度=25℃ 或 RX PING`},
			{Key: "cr", Label: "结尾追加 \\r（回车）", Kind: "checkbox", Default: "1"},
			{Key: "lf", Label: "结尾追加 \\n（换行）", Kind: "checkbox", Default: "1"},
			{Key: "tail", Label: "更多结尾内容（可选）", Kind: "text", Default: "", Placeholder: `例如 \t、:END 或 \r\n`, Help: "在勾选的 \\r / \\n 之后追加；支持 \\r、\\n、\\t、\\\\ 等转义写法，生成的 main.c 不会双重转义。"},
			{Key: "args", Label: "格式化参数（可选）", Kind: "text", Default: ""},
			{Key: "encoding", Label: "中文编码", Kind: "select", Default: "GBK（串口助手默认）", Options: []string{"GBK（串口助手默认）", "UTF-8"}},
		}})
	add(&BlockDef{Type: "uart.recv", Name: "串口接收", Category: "通信总线", Description: "尝试从 UART 读取数据到缓冲区，并记录字节数。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART1"},
			{Key: "variable", Label: "字节数保存到", Kind: "text", Default: "uart_rx_len"},
		}})
	add(&BlockDef{Type: "tds.dual_poll", Name: "双路 TDS 串口采集", Category: "通信总线",
		Description: "面向双路 UART TDS 水质传感器：自动发送查询命令 `A0 00 00 00 00 A0`，解析 11 字节帧 `AA TDS1_H TDS1_L TDS2_H TDS2_L xx AB TEMP1_H TEMP1_L TEMP2_H TEMP2_L`，支持拆包、粘包和坏帧重同步。输出两路 TDS(ppm)、两路温度(×100，如 2500=25.00℃)以及本次是否收到有效帧（1/0）；无效帧时保留上次有效值。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART3"},
			{Key: "send_cmd", Label: "查询命令", Kind: "select", Default: "每次读取前发送 A0 00 00 00 00 A0", Options: []string{"每次读取前发送 A0 00 00 00 00 A0", "仅解析不发送"}},
			{Key: "tds1_var", Label: "TDS1 (ppm) 保存到", Kind: "text", Default: "tds1"},
			{Key: "tds2_var", Label: "TDS2 (ppm) 保存到", Kind: "text", Default: "tds2"},
			{Key: "temp1_var", Label: "TEMP1 (×100) 保存到", Kind: "text", Default: "temp1_x100"},
			{Key: "temp2_var", Label: "TEMP2 (×100) 保存到", Kind: "text", Default: "temp2_x100"},
			{Key: "valid_var", Label: "有效帧标志保存到", Kind: "text", Default: "tds_valid"},
		}})
	add(&BlockDef{Type: "vision.range_parse", Name: "MaixCam 单目测距帧解析", Category: "通信总线",
		Description: "从串口持续接收并解析 MaixCam 单目测距帧 `$D:<距离×100>,W:<像素宽>,H:<像素高>#`。内部保存半包缓冲，支持拆包、粘包和乱码过滤；输出距离放大值、像素宽高，以及本次调用是否收到一帧有效数据（1/0）。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART1"},
			{Key: "distance_var", Label: "距离×100 保存到", Kind: "text", Default: "dist_x100"},
			{Key: "width_var", Label: "像素宽保存到", Kind: "text", Default: "object_w"},
			{Key: "height_var", Label: "像素高保存到", Kind: "text", Default: "object_h"},
			{Key: "valid_var", Label: "有效帧标志保存到", Kind: "text", Default: "range_valid"},
		}})
	add(&BlockDef{Type: "tjc.text", Name: "陶晶驰串口屏：文本控件", Category: "通信总线",
		Description: "设置陶晶驰 TJC 串口屏文本控件（如 t2.txt）并自动追加 0xFF 0xFF 0xFF 结束符。文本内容支持 %d/%s 等格式化占位符，配合「格式化参数」使用；中文默认按 GBK 发送。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART2"},
			{Key: "object", Label: "控件名", Kind: "text", Default: "t2", Placeholder: "如 t2 / t0"},
			{Key: "text", Label: "显示文本", Kind: "text", Default: "Square"},
			{Key: "args", Label: "格式化参数（可选）", Kind: "text", Default: "", Placeholder: "多个变量用英文逗号分隔"},
		}})
	add(&BlockDef{Type: "tjc.num", Name: "陶晶驰串口屏：数字/虚拟浮点控件", Category: "通信总线",
		Description: "设置陶晶驰 TJC 屏数字控件（n0.val）或虚拟浮点控件（x0.val）的数值并追加 0xFF 0xFF 0xFF。虚拟浮点控件 x0 可直接写入放大后的整数，例如小数位数 2 时写 2125 显示 21.25。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART2"},
			{Key: "object", Label: "控件名", Kind: "text", Default: "n0", Placeholder: "如 n0 / x0"},
			{Key: "value", Label: "数值 / 表达式", Kind: "text", Default: "0"},
		}})
	add(&BlockDef{Type: "tjc.pic", Name: "陶晶驰串口屏：图片控件", Category: "通信总线",
		Description: "切换陶晶驰 TJC 屏图片控件（如 p0.pic=0/1）并追加 0xFF 0xFF 0xFF。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART2"},
			{Key: "object", Label: "控件名", Kind: "text", Default: "p0"},
			{Key: "pic", Label: "图片 ID / 表达式", Kind: "text", Default: "0"},
		}})
	add(&BlockDef{Type: "tjc.command", Name: "陶晶驰串口屏：原始指令", Category: "通信总线",
		Description: "发送陶晶驰 TJC 屏原始指令（如 page 0、page 1、dim=100）并自动追加 0xFF 0xFF 0xFF 结束符。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART2"},
			{Key: "command", Label: "指令内容", Kind: "text", Default: "page 0"},
		}})
	add(&BlockDef{Type: "i2c.init", Name: "I2C 初始化", Category: "通信总线", Description: "初始化 I2C 总线及 SCL/SDA 引脚。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "I2C 实例", Kind: "select", Dynamic: "i2c", Default: "I2C1"},
			{Key: "speed", Label: "速率", Kind: "select", Default: "100000", Options: []string{"100000", "400000", "1000000"}},
			{Key: "mode", Label: "I2C 模式", Kind: "select", Default: "自动", Options: []string{"自动", "硬件 I2C", "软件 I2C"}, Help: "自动：标准硬件引脚走硬件 I2C，遇到锁死会自动复位并回退软件 I2C；也可手动强制硬件或软件 I2C"},
			pinParam("scl", "SCL 引脚", "PB6"),
			pinParam("sda", "SDA 引脚", "PB7"),
		}})
	add(&BlockDef{Type: "i2c.write", Name: "I2C 写寄存器", Category: "通信总线", Description: "向 I2C 从机地址的指定寄存器写入一个字节。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "I2C 实例", Kind: "select", Dynamic: "i2c", Default: "I2C1"},
			{Key: "address", Label: "从机地址", Kind: "text", Default: "0x3C"},
			{Key: "reg", Label: "寄存器", Kind: "text", Default: "0x00"},
			{Key: "value", Label: "写入值", Kind: "text", Default: "0x01"},
		}})
	add(&BlockDef{Type: "i2c.read", Name: "I2C 读寄存器", Category: "通信总线", Description: "读取 I2C 从机寄存器到变量。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "I2C 实例", Kind: "select", Dynamic: "i2c", Default: "I2C1"},
			{Key: "address", Label: "从机地址", Kind: "text", Default: "0x3C"},
			{Key: "reg", Label: "寄存器", Kind: "text", Default: "0x00"},
			{Key: "variable", Label: "保存到变量", Kind: "text", Default: "i2c_value"},
		}})
	add(&BlockDef{Type: "spi.init", Name: "SPI 初始化", Category: "通信总线", Description: "初始化 SPI 总线与引脚。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "SPI 实例", Kind: "select", Dynamic: "spi", Default: "SPI1"},
			pinParam("sck", "SCK 引脚", "PA5"),
			pinParam("mosi", "MOSI 引脚", "PA7"),
			pinParam("miso", "MISO 引脚", "PA6"),
			pinParam("cs", "CS 引脚", "PA4"),
		}})
	add(&BlockDef{Type: "spi.transfer", Name: "SPI 交换字节", Category: "通信总线", Description: "发送一个字节并读取返回字节到变量。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "SPI 实例", Kind: "select", Dynamic: "spi", Default: "SPI1"},
			{Key: "tx_byte", Label: "发送字节", Kind: "text", Default: "0xAA"},
			{Key: "variable", Label: "接收保存到", Kind: "text", Default: "spi_rx"},
		}})

	// ---- 工具逻辑 ----
	add(&BlockDef{Type: "bit.op", Name: "位操作", Category: CatTool, Description: "对变量执行置位、清位或翻转某一位。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "variable", Label: "变量名", Kind: "text", Default: "flags"},
			{Key: "op", Label: "操作", Kind: "select", Default: "置位", Options: []string{"置位", "清位", "翻转"}},
			{Key: "bit", Label: "位号 (0-31)", Kind: "number", Default: "0"},
		},
		CodeTemplate: "{variable} |= (1UL << {bit});", MatchRules: []string{"x |= (1 << n)", "x &= ~(1 << n)", "x ^= (1 << n)"}})
	add(&BlockDef{Type: "math.op", Name: "数学运算", Category: CatTool, Description: "计算两个表达式并把结果保存到变量（加减乘除、取余、最值）。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "variable", Label: "结果变量", Kind: "text", Default: "result"},
			{Key: "a", Label: "操作数 A", Kind: "text", Default: "a"},
			{Key: "op", Label: "运算符", Kind: "select", Default: "+", Options: []string{"+", "-", "*", "/", "%", "max", "min"}},
			{Key: "b", Label: "操作数 B", Kind: "text", Default: "b"},
		},
		CodeTemplate: "{variable} = {a} {op} {b};", MatchRules: []string{"var = a + b;", "var = a * b;"}})
	add(&BlockDef{Type: "math.clamp", Name: "数值限幅（Clamp）", Category: CatTool, Description: "把表达式或变量的结果限制在最小值与最大值之间，超出范围时取边界值。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "variable", Label: "结果变量", Kind: "text", Default: "clamped"},
			{Key: "value", Label: "输入值/表达式", Kind: "text", Default: "sensor_value"},
			{Key: "min", Label: "最小值", Kind: "text", Default: "0"},
			{Key: "max", Label: "最大值", Kind: "text", Default: "100"},
		},
		CodeTemplate: "{variable} = clamp({value}, {min}, {max});", MatchRules: []string{"if (x < min) x = min;", "fminf(fmaxf(x, min), max)"}})
	add(&BlockDef{Type: "math.map", Name: "数值映射（Map）", Category: CatTool, Description: "把输入范围 [in_min, in_max] 内的数值线性映射到输出范围 [out_min, out_max]，可按需限幅到输出范围（如 ADC 原始值换算为百分比或温度）。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "variable", Label: "结果变量", Kind: "text", Default: "mapped"},
			{Key: "value", Label: "输入值/表达式", Kind: "text", Default: "adc_value"},
			{Key: "in_min", Label: "输入下限", Kind: "text", Default: "0"},
			{Key: "in_max", Label: "输入上限", Kind: "text", Default: "4095"},
			{Key: "out_min", Label: "输出下限", Kind: "text", Default: "0"},
			{Key: "out_max", Label: "输出上限", Kind: "text", Default: "100"},
			{Key: "clamp", Label: "限幅到输出范围", Kind: "select", Default: "是", Options: []string{"是", "否"}},
		},
		CodeTemplate: "{variable} = map({value}, {in_min}, {in_max}, {out_min}, {out_max});", MatchRules: []string{"(x - in_min) * (out_max - out_min) / (in_max - in_min) + out_min"}})
	add(&BlockDef{Type: "signal.filter", Name: "信号滤波", Category: CatTool, Description: "通用模拟/传感器信号滤波积木：支持一阶低通 EMA、去极值均值、死区防抖；每个积木实例独立保存状态，多传感器互不干扰。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "variable", Label: "结果变量", Kind: "text", Default: "filtered"},
			{Key: "value", Label: "输入值/表达式", Kind: "text", Default: "sensor_value", Help: "可接任意 int/float 变量或采样表达式，如 ADC 原始值、超声波距离、DS18B20、HX711、I2C 传感器读数。"},
			{Key: "mode", Label: "滤波模式", Kind: "select", Default: "一阶低通 EMA", Options: []string{"一阶低通 EMA", "去极值均值", "死区防抖"}},
			{Key: "alpha", Label: "平滑系数 α（EMA）", Kind: "text", Default: "0.20", Placeholder: "0.20", Help: "范围 0.05~1.0，推荐 0.20~0.25；首次采样直接作为初值，避免从 0 爬坡。"},
			{Key: "threshold", Label: "死区阈值（变化量）", Kind: "text", Default: "1.0", Placeholder: "1.0", Help: "变化量小于阈值时保持原值输出，大于等于阈值才更新。"},
		},
		CodeTemplate: "{variable} = signal_filter({value}, {mode});", MatchRules: []string{"ema", "deadband", "trimmed mean"}})
	add(&BlockDef{Type: "string.op", Name: "字符串 / 数组", Category: CatTool, Description: "对字符数组或缓冲区执行复制、拼接、清零或长度统计。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "target", Label: "目标缓冲区", Kind: "text", Default: "rx_buf"},
			{Key: "op", Label: "操作", Kind: "select", Default: "memset 清零", Options: []string{"memset 清零", "strcpy 复制", "strcat 拼接", "strlen 长度"}},
			{Key: "value", Label: "源 / 填充值", Kind: "text", Default: "0"},
			{Key: "variable", Label: "结果变量（strlen）", Kind: "text", Default: "str_len"},
		},
		CodeTemplate: "memset({target}, {value}, sizeof({target}));", MatchRules: []string{"strcpy(dst, src)", "memset(buf, 0, n)"}})

	// ---- 工程配置 ----
	add(&BlockDef{Type: "cfg.clock", Name: "时钟树配置", Category: CatConfig, Description: "配置系统时钟源与目标主频，生成平台时钟初始化调用。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "source", Label: "时钟源", Kind: "select", Default: "HSE", Options: []string{"HSI", "HSE", "PLL"}},
			{Key: "sysclk", Label: "系统主频 (Hz)", Kind: "number", Default: "72000000"},
		},
		CodeTemplate: "tile_clock_config(\"{source}\", {sysclk});", MatchRules: []string{"SystemClock_Config()", "RCC_OscInitTypeDef ..."}})
	add(&BlockDef{Type: "cfg.pinmux", Name: "引脚复用", Category: CatConfig, Description: "配置引脚的复用功能（AF）或重映射。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			pinParam("pin", "引脚", "PA5"),
			{Key: "af", Label: "复用功能", Kind: "text", Default: "AF1"},
		},
		CodeTemplate: "tile_pinmux_config(\"{pin}\", \"{af}\");", MatchRules: []string{"GPIO_PinAFConfig(port, pin, af)"}})
	add(&BlockDef{Type: "cfg.nvic", Name: "中断优先级", Category: CatConfig, Description: "设置外设中断的抢占优先级与子优先级。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "irq", Label: "中断号", Kind: "text", Default: "USART1_IRQn"},
			{Key: "preempt", Label: "抢占优先级", Kind: "number", Default: "0"},
			{Key: "sub", Label: "子优先级", Kind: "number", Default: "0"},
		},
		CodeTemplate: "tile_nvic_set_priority(\"{irq}\", {preempt}, {sub});", MatchRules: []string{"HAL_NVIC_SetPriority(...)"}})
	add(&BlockDef{Type: "cfg.include", Name: "全局头文件引用", Category: CatConfig, Description: "把外部头文件加入生成工程配置头（自动去重）。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "header", Label: "头文件名", Kind: "text", Default: "math.h", Placeholder: "例如 \"sensor.h\" 或 <math.h>"},
		},
		CodeTemplate: "#include \"{header}\"", MatchRules: []string{"#include <header.h>", "#include \"header.h\""}})
	add(&BlockDef{Type: "time.millis", Name: "读取毫秒计时 (millis)", Category: CatConfig,
		Description: "读取系统上电后的毫秒计数（非阻塞）。配合 if 判断时间差可实现协作式多任务时间片：LED 500ms、串口 1000ms、传感器 200ms 各自独立触发，无需 delay 卡死 CPU。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "variable", Label: "毫秒数保存到变量", Kind: "text", Default: "now_ms", Help: "例如 now_ms；随后可用 flow.if 判断 now_ms - last_tick >= 500"},
		},
		CodeTemplate: "{variable} = tile_millis();", MatchRules: []string{"HAL_GetTick()", "tile_millis()"}})

	// ---- 无线模块 ----
	moduleParamWithDefault := func(cat, def string) ParamDef {
		return ParamDef{Key: "module", Label: "模块型号", Kind: "module", ModuleCat: cat, Default: def}
	}
	moduleParam := func(cat string) ParamDef { return moduleParamWithDefault(cat, "Ra-01") }
	instanceParam := func() ParamDef {
		return ParamDef{Key: "instance", Label: "实例名（同型号多模块区分）", Kind: "text", Default: "", Placeholder: "如 node_a / node_b", Help: "同型号接多个模块时必填不同实例名；多个模块共享 SPI 总线、各自独立 CS。留空会按顺序自动生成（如 ra_01sc、ra_01sc_2）。"}
	}
	add(&BlockDef{Type: "module.init", Name: "无线模块初始化", Category: "无线模块", Description: "按模块类型初始化 Ai-Thinker LoRa / 2.4G / RF433 / UWB 模块；同型号多模块可用实例名区分并共享 SPI、各自用独立 CS 片选。",
		Inputs: ioIn, Outputs: ioOut, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
			instanceParam(),
			{Key: "spi", Label: "SPI 实例（LoRa/2.4G）", Kind: "select", Dynamic: "spi", Default: "SPI1"},
			{Key: "uart", Label: "UART 实例（AT/串口模组）", Kind: "select", Dynamic: "uart", Default: "USART1"},
			pinParam("cs", "CS 引脚（LoRa/2.4G）", "PA4"),
			pinParam("irq", "IRQ 引脚（LoRa/2.4G）", "PB0"),
			pinParam("rst_n", "RST 引脚（LoRa）", "PB1"),
			{Key: "busy", Label: "BUSY 引脚（SX126x/LLCC68/SX1281/LR1121/LR2021）", Kind: "text", Default: "-", Placeholder: "PA0 / PB5 / -", Help: "SX126x / LLCC68 / SX1281 / LR1121 / LR2021 必填：Ra-01S/SC/SH、Ra-11、Ra-20 系列 BUSY=PA0，Ra-05/Ra-05U BUSY=PB5；SX127x 无 BUSY 引脚，保持 - 即可。"},
			pinParam("ce", "CE 引脚（2.4G）", "PB2"),
			{Key: "cps", Label: "GC1131 CPS 控制引脚（仅 Ai-SG01-P）", Kind: "text", Default: "-", Placeholder: "PB0 / -", Help: "仅 Ai-SG01-P 使用：GC1131 射频前端 CPS 控制脚，默认 PB0；可改成其它空闲引脚。"},
			{Key: "csd", Label: "GC1131 CSD 使能引脚（仅 Ai-SG01-P）", Kind: "text", Default: "-", Placeholder: "PB11 / -", Help: "仅 Ai-SG01-P 使用：GC1131 射频前端 CSD 使能脚，默认 PB11；不要与 I2C2 OLED 的 PB10/PB11 等外设复用，否则拉低 CSD 会关断射频前端。"},
			pinParam("sck", "SCK 引脚（SPI 时钟）", "PA5"),
			pinParam("mosi", "MOSI 引脚（SPI 主机输出）", "PA7"),
			pinParam("miso", "MISO 引脚（SPI 主机输入）", "PA6"),
			{Key: "baud", Label: "串口波特率（UART 模组）", Kind: "select", Default: "115200", Options: []string{"9600", "19200", "38400", "57600", "115200", "230400", "460800", "921600"}},
			pinParam("tx", "TX 引脚（UART 发送）", "PA9"),
			pinParam("rx", "RX 引脚（UART 接收）", "PA10"),
			{Key: "chip_model", Label: "模组芯片型号（可选，留空按目录）", Kind: "text", Default: "", Placeholder: "SX1262 / nRF24L01 / EC800M / 留空按目录", Help: "当目录芯片为空时由用户填写实际芯片型号，会写入生成代码注释与导出报告；目录已有芯片时留空即用目录值。"},
			{Key: "work_freq", Label: "工作频段/频率（可选，留空按目录）", Kind: "text", Default: "", Placeholder: "433MHz / 868MHz / 2.4GHz / 留空按目录", Help: "当目录频段为空时由用户填写实际工作频段，会写入生成代码注释与导出报告（LoRa 会解析 MHz 传入 LoraConfig）；目录已有频段时留空即用目录值。"},
		}})
	add(&BlockDef{Type: "module.send", Name: "无线发送", Category: "无线模块", Description: "通过选中的无线模块发送文本或字节数据。",
		Inputs: ioIn, Outputs: ioOut, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
			instanceParam(),
			{Key: "data", Label: "发送内容", Kind: "text", Default: "hello tilemcu"},
		}})
	add(&BlockDef{Type: "module.recv", Name: "无线接收", Category: "无线模块", Description: "从选中的无线模块接收数据并保存长度到变量；填写「接收文本保存到」后会同时把收到的字节拷贝到全局 char 缓冲区（自动补 \\0），可直接在条件判断里用 strcmp(rx_msg, \"PING\") == 0 比较内容。",
		Inputs: ioIn, Outputs: ioOut, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
			instanceParam(),
			{Key: "variable", Label: "长度保存到变量", Kind: "text", Default: "rx_len"},
			{Key: "data_var", Label: "接收文本保存到（可选 char 缓冲区）", Kind: "text", Default: "", Placeholder: "如 lora_rx_msg"},
		}})
	add(&BlockDef{Type: "module.command", Name: "无线指令", Category: "无线模块", Description: "向模块发送控制命令（AT 指令或寄存器配置命令）。",
		Inputs: ioIn, Outputs: ioOut, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
			instanceParam(),
			{Key: "command", Label: "指令内容", Kind: "text", Default: "AT"},
		}})
	add(&BlockDef{Type: "module.sleep", Name: "无线模组低功耗睡眠", Category: "无线模块",
		Description: "让无线模组进入轻睡眠 / 调制解调器睡眠（WiFi、蓝牙、NB-IoT、Cat.1、GSM、LoRa、LoRaWAN、RF433、UWB、2.4G 均按型号生成对应休眠指令或寄存器操作），主循环继续运行。",
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
			instanceParam(),
		}})
	add(&BlockDef{Type: "module.deep_sleep", Name: "无线模组深度睡眠", Category: "无线模块",
		Description: "让无线模组进入深度睡眠 / 省电模式（ESP8266 AT+GSLP、NB-IoT PSM/eDRX、蜂窝 CFUN=4、LoRa SLEEP、SX127x 休眠等），可按毫秒设置定时唤醒时长，主流程继续执行。",
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
			instanceParam(),
			{Key: "duration_ms", Label: "深度睡眠时长 (ms，0=不限)", Kind: "number", Default: "60000"},
		}})
	add(&BlockDef{Type: "module.wake", Name: "无线模组唤醒", Category: "无线模块",
		Description: "从睡眠 / 深度睡眠唤醒无线模组（发送唤醒 AT 指令、拉高使能、退出掉电模式或重新初始化射频），主流程继续执行。",
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
			instanceParam(),
		}})
	add(&BlockDef{Type: "uwb.range", Name: "UWB 测距", Category: "无线模块", Description: "触发一次 UWB 测距并把距离（毫米）保存到变量。",
		Inputs: ioIn, Outputs: ioOut, ModuleOnly: "uwb", Params: []ParamDef{
			moduleParam("uwb"),
			instanceParam(),
			{Key: "variable", Label: "距离保存到", Kind: "text", Default: "distance_mm"},
		}})
	// ---- LoRa / LoRaWAN 完整操作链（全部同驱动型号共用） ----
	add(&BlockDef{Type: "lora.config", Name: "LoRa 参数配置", Category: "无线模块",
		Description: "配置 LoRa 物理层参数：频率、带宽、扩频因子、编码率、发射功率、同步字、CRC 与前导码。适用同驱动全系列：" + ModuleSeriesText("lora"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora", Params: []ParamDef{
			moduleParam("lora"),
			instanceParam(),
			{Key: "frequency", Label: "载波频率 (MHz)", Kind: "text", Default: "433.0", Help: "Ra-01/Ra-02 常用 433/470；Ra-01H 等 803–930MHz 型号填 868/915；Ra-11/Ra-20 支持 Sub-GHz（470.5/868.0）与 2.4GHz（2400–2500）"},
			{Key: "bandwidth", Label: "带宽 (kHz)", Kind: "select", Default: "125", Options: []string{"125", "250", "500", "200", "400", "800", "1600", "203", "406", "812"}, Help: "SX127x/SX126x/LLCC68 常用 125/250/500；SX1281（Ra-05/Ra-05U）使用 200/400/800/1600；LR1121（Ra-11）/LR2021（Ra-20）2.4GHz 可选 203/406/812/1000"},
			{Key: "sf", Label: "扩频因子 SF", Kind: "select", Default: "9", Options: []string{"5", "6", "7", "8", "9", "10", "11", "12"}},
			{Key: "cr", Label: "编码率 CR", Kind: "select", Default: "4/7", Options: []string{"4/5", "4/6", "4/7", "4/8"}},
			{Key: "power", Label: "发射功率 (dBm)", Kind: "number", Default: "17", Help: "SX127x 通常 2–20 dBm；Ra-11 Sub-G/2.4G 最高 22/13 dBm，Ra-20 Sub-G/2.4G 最高 22/12 dBm（驱动会自动按频段限幅）"},
			{Key: "sync", Label: "同步字 SyncWord", Kind: "text", Default: "0x12", Help: "私有协议常用 0x12；LoRaWAN 常用 0x34"},
			{Key: "crc", Label: "载荷 CRC", Kind: "select", Default: "开启", Options: []string{"开启", "关闭"}},
			{Key: "preamble", Label: "前导码长度", Kind: "number", Default: "8"},
		},
		CodeTemplate: "{prefix}_LoraConfig({frequency}f, {bandwidth}, {sf}, {cr_value}, {power}, {sync}, {crc_on}, {preamble});"})
	add(&BlockDef{Type: "lora.start_receive", Name: "LoRa 进入接收", Category: "无线模块",
		Description: "让 LoRa 模块进入接收监听（连续接收或单次超时接收）。收到数据后会触发「监听消息 / 模块中断」回调子程序。适用：" + ModuleSeriesText("lora"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora", Params: []ParamDef{
			moduleParam("lora"),
			instanceParam(),
			{Key: "mode", Label: "接收模式", Kind: "select", Default: "连续接收", Options: []string{"连续接收", "单次接收(超时)"}},
			{Key: "timeout_ms", Label: "单次超时 (ms)", Kind: "number", Default: "3000"},
			{Key: "wait_ms", Label: "软件等待上限 (ms，0=默认)", Kind: "number", Default: "0", Help: "0=按接收模式默认：连续接收一直阻塞到收到包或硬件超时，单次接收按单次超时；大于 0 时覆盖软件等待上限。连续接收下填 50–200 可作为非阻塞轮询：超过等待时间先返回 0，但不会重启 RX，不会制造收包盲区"},
			{Key: "grace_ms", Label: "收包中宽限 (ms)", Kind: "number", Default: "500", Help: "软件等待到期，但芯片已检测到前导码/包头仍在收包时的额外等待毫秒数，避免把正在飞来的包掐断。0=不宽限；高 SF（SF11/SF12）或长包建议调到 1000–3000"},
		}})
	add(&BlockDef{Type: "lora.sleep", Name: "LoRa 休眠 / 待机", Category: "无线模块",
		Description: "将 LoRa 模块切换到低功耗休眠（SLEEP）或待机（STANDBY）模式。适用：" + ModuleSeriesText("lora"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora", Params: []ParamDef{
			moduleParam("lora"),
			instanceParam(),
			{Key: "mode", Label: "功耗模式", Kind: "select", Default: "待机 STANDBY", Options: []string{"待机 STANDBY", "休眠 SLEEP"}},
		}})
	add(&BlockDef{Type: "lora.read_signal", Name: "LoRa 读取 RSSI / SNR", Category: "无线模块",
		Description: "读取最近一次收包的信号强度 RSSI（dBm）与信噪比 SNR（dB），保存到两个变量。适用：" + ModuleSeriesText("lora"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora", Params: []ParamDef{
			moduleParam("lora"),
			instanceParam(),
			{Key: "rssi_var", Label: "RSSI 保存到", Kind: "text", Default: "lora_rssi"},
			{Key: "snr_var", Label: "SNR 保存到", Kind: "text", Default: "lora_snr"},
		}})
	add(&BlockDef{Type: "lora.cad", Name: "LoRa 信道活动检测 (CAD)", Category: "无线模块",
		Description: "执行一次 LoRa 信道活动检测（CAD）：检测当前信道是否存在 LoRa 前导码/信号活动，结果保存到变量（1=检测到信道活动，0=信道空闲）。适合配合「MCU 低功耗睡眠 / 唤醒」与循环实现周期 CAD 无线唤醒，绝大多数时间休眠、仅在检测到前导码后进入接收。适用：" + ModuleSeriesText("lora"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora", Params: []ParamDef{
			moduleParam("lora"),
			instanceParam(),
			{Key: "timeout_ms", Label: "CAD 等待超时 (ms)", Kind: "number", Default: "20", Help: "等待 CAD Done 的最长时间，SX126x/LLCC68 单次 CAD 通常为数毫秒"},
			{Key: "listen_ms", Label: "连续监听窗口 (ms，0=单次)", Kind: "number", Default: "0", Help: "在该时间窗口内连续执行 CAD，检测到活动立即结束；用于捕捉间隔发送、占空比很低的前导码，0 表示只执行一次 CAD"},
			{Key: "result_var", Label: "检测结果保存到 (1=有活动)", Kind: "text", Default: "lora_cad_detected"},
		},
		CodeTemplate: "{prefix}_LoRaCAD({timeout_ms});"})
	add(&BlockDef{Type: "lorawan.config", Name: "LoRaWAN 参数配置", Category: "无线模块",
		Description: "配置 LoRaWAN 区域、激活方式（OTAA/ABP）、DevEUI、AppEUI/JoinEUI、AppKey、DevAddr、NwkSKey、AppSKey、ADR 与数据速率（Ra-08: AT+CJOINMODE/+CDEVEUI/+CAPPEUI/+CAPPKEY 等；Ra-09: AT+DEUI/AT+APPEUI/AT+APPKEY/AT+DADDR 冒号格式 + AT+BAND）。适用：" + ModuleSeriesText("lora,lorawan"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora,lorawan", Params: []ParamDef{
			moduleParamWithDefault("lora,lorawan", "Ra-08"),
			instanceParam(),
			{Key: "region", Label: "区域频段", Kind: "select", Default: "CN470", Options: []string{"CN470", "CN779", "EU868", "US915", "AU915", "AS923", "KR920", "IN865"}},
			{Key: "activation", Label: "激活方式", Kind: "select", Default: "OTAA", Options: []string{"OTAA", "ABP"}},
			{Key: "dev_eui", Label: "DevEUI (16 位十六进制)", Kind: "text", Default: "0011223344556677"},
			{Key: "join_eui", Label: "AppEUI / JoinEUI", Kind: "text", Default: "70B3D57ED0000000"},
			{Key: "app_key", Label: "AppKey (32 位十六进制)", Kind: "text", Default: "2B7E151628AED2A6ABF7158809CF4F3C"},
			{Key: "dev_addr", Label: "DevAddr（ABP）", Kind: "text", Default: "26011BDA"},
			{Key: "nwk_skey", Label: "NwkSKey（ABP）", Kind: "text", Default: "2B7E151628AED2A6ABF7158809CF4F3C"},
			{Key: "app_skey", Label: "AppSKey（ABP）", Kind: "text", Default: "2B7E151628AED2A6ABF7158809CF4F3C"},
			{Key: "adr", Label: "ADR 自适应速率", Kind: "select", Default: "开启", Options: []string{"开启", "关闭"}},
			{Key: "data_rate", Label: "数据速率", Kind: "select", Default: "ADAPTIVE", Options: []string{"ADAPTIVE", "SF7BW125", "SF8BW125", "SF9BW125", "SF10BW125", "SF11BW125", "SF12BW125", "SF7BW250"}},
		}})
	add(&BlockDef{Type: "lorawan.join", Name: "LoRaWAN 入网", Category: "无线模块",
		Description: "执行 LoRaWAN 入网（OTAA 等待 +CJOIN:OK 或 +EVT:JOINED，ABP 自动就绪），超时返回结果 1/0 到变量。适用：" + ModuleSeriesText("lora,lorawan"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora,lorawan", Params: []ParamDef{
			moduleParamWithDefault("lora,lorawan", "Ra-08"),
			instanceParam(),
			{Key: "timeout_ms", Label: "入网超时 (ms)", Kind: "number", Default: "10000"},
			{Key: "variable", Label: "入网结果保存到", Kind: "text", Default: "lora_join_ok"},
		}})
	add(&BlockDef{Type: "lorawan.send", Name: "LoRaWAN 发送上行", Category: "无线模块",
		Description: "发送 LoRaWAN 上行文本帧（可设置 FPort 与确认/非确认帧，Ra-08 用 AT+DTRX，Ra-09 用 AT+SEND=port:ack:hex），结果保存到变量。适用：" + ModuleSeriesText("lora,lorawan"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora,lorawan", Params: []ParamDef{
			moduleParamWithDefault("lora,lorawan", "Ra-08"),
			instanceParam(),
			{Key: "data", Label: "上行内容", Kind: "text", Default: "hello lorawan"},
			{Key: "port", Label: "FPort (1-223)", Kind: "number", Default: "2"},
			{Key: "confirmed", Label: "帧类型", Kind: "select", Default: "非确认帧", Options: []string{"非确认帧", "确认帧"}},
			{Key: "variable", Label: "发送结果保存到", Kind: "text", Default: "lora_uplink_ok"},
		}})
	add(&BlockDef{Type: "lorawan.recv", Name: "LoRaWAN 接收下行", Category: "无线模块",
		Description: "读取 LoRaWAN 下行数据帧并保存长度到变量（Ra-08 查询 AT+DRX?，Ra-09 解析 +EVT:<port>:<len>:<hex> URC）。适用：" + ModuleSeriesText("lora,lorawan"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora,lorawan", Params: []ParamDef{
			moduleParamWithDefault("lora,lorawan", "Ra-08"),
			instanceParam(),
			{Key: "variable", Label: "长度保存到变量", Kind: "text", Default: "lora_down_len"},
		}})
	add(&BlockDef{Type: "module.on_receive", Name: "监听无线消息（接收回调）", Category: "无线模块",
		Description: "注册收到无线消息时的回调子程序（中断监听）。主流程从「后续」继续；连在「收到消息时」端口后的积木会生成回调函数，回调中可调用「无线接收 / 模组接收」或 LoRaWAN 下行接收读取数据。适用：" + ModuleSeriesText("lora") + "；2.4G：" + ModuleSeriesText("g24") + "；RF433：" + ModuleSeriesText("rf433") + "；UWB：" + ModuleSeriesText("uwb"),
		Inputs:      ioIn, Outputs: []PortDef{{"out", "后续"}, {"isr", "收到消息时"}}, ModuleOnly: "all", Params: []ParamDef{moduleParam("all"), instanceParam()}})
	add(&BlockDef{Type: "module.on_irq", Name: "模块中断事件回调", Category: "无线模块",
		Description: "注册模块事件中断回调（接收完成 / 发送完成 / 接收超时 / CRC 错误 / 入网成功等），连在「中断事件」后的积木生成回调函数。适用：" + ModuleSeriesText("lora") + "；" + ModuleSeriesText("g24") + "；" + ModuleSeriesText("rf433") + "；" + ModuleSeriesText("uwb"),
		Inputs:      ioIn, Outputs: []PortDef{{"out", "后续"}, {"isr", "中断事件"}}, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
			instanceParam(),
			{Key: "event", Label: "中断事件", Kind: "select", Default: "接收完成", Options: []string{"接收完成", "发送完成", "接收超时", "CRC 错误", "入网成功", "任意中断"}},
		}})

	// ---- 串口接收中断与 AT 指令工程 ----
	add(&BlockDef{Type: "uart.rx_isr", Name: "串口接收中断回调", Category: "通信总线",
		Description: "开启 UART 接收中断并注册回调子程序。连在「收到数据时」后面的积木生成带参回调 void handler(const uint8_t *data, int len)：可内联 C 代码里直接使用 data/len，或用串口发送 / AT 指令积木响应。是 AT 指令异步接收、URC 上报、协议帧解析的关键积木。",
		Inputs:      ioIn, Outputs: []PortDef{{"out", "后续"}, {"isr", "收到数据时"}}, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART1"},
			{Key: "mode", Label: "中断模式", Kind: "select", Default: "空闲中断", Options: []string{"空闲中断", "RxCplt 字节中断"}},
		}})
	add(&BlockDef{Type: "at.command", Name: "AT 指令收发（等待响应）", Category: "通信总线",
		Description: "发送 AT 指令并等待期望响应（如 OK / READY / >），返回成功标志 1/0 并把原始响应保存到缓冲区。适用于全部 UART AT 模组：ESP8266（ESP-01/ESP-12F 等）、ESP32 AT、NB-IoT（BC26/BC28/BC95/M5311/SIM7020 等）、4G Cat.1（EC800/Air724UG/ML307/A7670 等）、GSM/GPRS（SIM800C/SIM900A/A9G 等）、蓝牙 AT（HC-05/JDY-31 等）、LoRa 串口 AT（E22/E220/E32 等）。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART2"},
			{Key: "command", Label: "AT 指令", Kind: "text", Default: "AT", Placeholder: "例如 AT / AT+CWMODE=1 / AT+CGATT?"},
			{Key: "expect", Label: "期望响应", Kind: "text", Default: "OK", Placeholder: "OK / READY / SEND OK / >；留空表示只发送"},
			{Key: "timeout_ms", Label: "超时 (ms)", Kind: "number", Default: "1000"},
			{Key: "variable", Label: "结果保存到变量", Kind: "text", Default: "at_ok"},
			{Key: "response", Label: "响应缓冲区名", Kind: "text", Default: "at_resp", Help: "生成 char <名称>[256] 保存模组原始响应，可在内联 C 代码 / 字符串积木中读取"},
		}})
	add(&BlockDef{Type: "at.wifi_join", Name: "AT 连接 WiFi 热点", Category: "通信总线",
		Description: "组合发送 AT+CWMODE=1、AT+CWJAP 并等待 WIFI GOT IP（自动重试/超时），结果保存到变量。适用 ESP8266（ESP-01/01S/07/12E/12F/12S/12N 等）与 ESP32 AT（WROOM/WROVER/S2/S3/C2/C3/C6 等）。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART2"},
			{Key: "ssid", Label: "WiFi 名称 SSID", Kind: "text", Default: "TileMCU_WiFi"},
			{Key: "password", Label: "WiFi 密码", Kind: "text", Default: "12345678"},
			{Key: "timeout_ms", Label: "连接超时 (ms)", Kind: "number", Default: "15000"},
			{Key: "variable", Label: "结果保存到变量", Kind: "text", Default: "wifi_ok"},
		}})
	add(&BlockDef{Type: "at.tcp_connect", Name: "AT 建立 TCP 连接", Category: "通信总线",
		Description: "发送 AT+CIPSTART=\"TCP\",host,port 并等待连接成功，结果保存到变量。适用于 ESP8266 / ESP32 AT / NB-IoT / 4G Cat.1 / GSM 等支持标准 AT+CIPSTART 的模组。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART2"},
			{Key: "host", Label: "服务器地址 / IP", Kind: "text", Default: "192.168.1.100"},
			{Key: "port", Label: "端口", Kind: "number", Default: "8080"},
			{Key: "timeout_ms", Label: "超时 (ms)", Kind: "number", Default: "5000"},
			{Key: "variable", Label: "结果保存到变量", Kind: "text", Default: "tcp_ok"},
		}})
	add(&BlockDef{Type: "at.tcp_send", Name: "AT 发送 TCP 数据", Category: "通信总线",
		Description: "使用 AT+CIPSEND 发送字符串数据并等待 SEND OK，返回成功标志。适用于 ESP8266 / ESP32 AT / NB-IoT / 4G Cat.1 / GSM 等。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART2"},
			{Key: "data", Label: "发送内容", Kind: "text", Default: "hello tcp"},
			{Key: "variable", Label: "结果保存到变量", Kind: "text", Default: "tcp_sent"},
		}})
	add(&BlockDef{Type: "at.mqtt_publish", Name: "AT MQTT 发布消息", Category: "通信总线",
		Description: "通过 AT+MQTTPUB 发布 MQTT 消息并等待成功响应。适用于 ESP8266 / ESP32 AT、EC800/Air724UG/ML307/A7670 等 4G Cat.1、BC26/BC28 等 NB-IoT 模组。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART2"},
			{Key: "topic", Label: "MQTT 主题 Topic", Kind: "text", Default: "tilemcu/status"},
			{Key: "payload", Label: "消息内容 Payload", Kind: "text", Default: "{\"online\":1}"},
			{Key: "qos", Label: "QoS", Kind: "select", Default: "0", Options: []string{"0", "1", "2"}},
			{Key: "timeout_ms", Label: "超时 (ms)", Kind: "number", Default: "5000"},
			{Key: "variable", Label: "结果保存到变量", Kind: "text", Default: "mqtt_ok"},
		}})
	add(&BlockDef{Type: "at.on_urc", Name: "监听串口上报 URC（中断回调）", Category: "通信总线",
		Description: "注册串口接收中断并监听 AT 模组主动上报（URC）或任意串口数据：匹配关键字（留空=任意字节）时执行回调子程序，回调可读取 data/len 或直接调用 AT / 串口发送积木。适用于 +RECEIVE / +IPD / +MQTTSUBRECV / RING / CLOSED 等异步消息处理。",
		Inputs:      ioIn, Outputs: []PortDef{{"out", "后续"}, {"isr", "收到数据 / URC 时"}}, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART2"},
			{Key: "keyword", Label: "匹配关键字（空=任意）", Kind: "text", Default: "RECV", Placeholder: "例如 +IPD / +RECEIVE / OK；留空匹配任意串口数据"},
		}})
	add(&BlockDef{Type: "at.http_request", Name: "AT HTTP 发起请求（非阻塞）", Category: "通信总线",
		Description: "Ai-M61-32S / 安信可 AT 固件的非阻塞 HTTP 请求积木。发送 AT+HTTPCLIENTLINE=1,2,application/x-www-form-urlencoded,<host>,<port>,<path> 后立即返回，不等待响应；随后在主循环里用「AT HTTP 轮询接收」积木非阻塞收完整 JSON 并等待 OK/ERROR。GET 查询参数或上报字段可直接拼在 path 中（支持 &，例如 /post_data.php?temp=25.0&tds=300）；HTTP 80 端口可用且比 HTTPS 443 更快。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART2"},
			{Key: "host", Label: "服务器地址", Kind: "text", Default: "waterbox.mybug.cn"},
			{Key: "port", Label: "端口", Kind: "number", Default: "80"},
			{Key: "path", Label: "路径（可带 ?查询参数）", Kind: "text", Default: "/get_control.php", Placeholder: "例如 /get_control.php 或 /post_data.php?temp=25.0&tds=300"},
			{Key: "timeout_ms", Label: "超时 (ms)", Kind: "number", Default: "5000"},
			{Key: "variable", Label: "发起结果保存到变量", Kind: "text", Default: "http_started", Help: "1=已发送并等待轮询，0=上一条请求尚未结束或参数无效"},
		}})
	add(&BlockDef{Type: "at.http_poll", Name: "AT HTTP 轮询接收（按行 JSON）", Category: "通信总线",
		Description: "非阻塞轮询 AT HTTP 响应：从 UART 接收环形缓冲取数据，按行缓存模块返回的 JSON，并等待独立行 OK / ERROR 或超时。返回值 0=等待中，1=成功，-1=超时/错误；成功时原始 JSON 保存到 512 字节响应缓冲区。需与「AT HTTP 发起请求」配合使用。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART2"},
			{Key: "response", Label: "响应缓冲区名", Kind: "text", Default: "http_resp", Help: "生成 char <名称>[512] 保存模块返回的原始 JSON 行，可在内联 C 代码 / 字符串积木中解析"},
			{Key: "variable", Label: "轮询状态保存到变量", Kind: "text", Default: "http_done", Help: "0=等待中 1=成功 -1=超时或 ERROR"},
		}})

	// ---- 传感器 / 元器件通用积木 ----
	componentParam := func() ParamDef {
		return ParamDef{Key: "component", Label: "元器件 / 模组", Kind: "component", Default: "dht",
			Help: "下拉选择具体元器件；下方会列出该器件全部兼容型号，同驱动代码的不同型号完整列出不省略"}
	}
	componentInstanceParam := func() ParamDef {
		return ParamDef{Key: "instance", Label: "器件实例名（多器件区分）", Kind: "text", Default: "", Placeholder: "如 dht_a / dht_b / lora_cs1", Help: "同型号器件接多个时（例如两个 DHT11、共享 SPI 的多片 MAX6675/SPI 传感器）填不同实例名；每个实例独立保存 CS/引脚/地址和读取状态，结果变量也会自动区分。留空按型号自动命名（如 dht11、dht11_2）。"}
	}
	add(&BlockDef{Type: "component.init", Name: "元器件初始化", Category: CatPeripheral,
		Description: "初始化传感器 / 显示 / 执行器 / 存储 / 透传模组。覆盖 70+ 类常用器件与 AT 模组；每个器件在左侧面板、属性面板和提示中完整列出全部兼容型号。多片同型号可填写不同实例名，共享总线并各自独立 CS/IRQ/RST。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			componentParam(),
			componentInstanceParam(),
			pinParam("pin", "引脚（单总线/GPIO/片选 CS 等）", "PA0"),
			{Key: "bus", Label: "总线 / 实例（I2C/SPI/UART/TIM）", Kind: "text", Default: "GPIO", Placeholder: "I2C1 / SPI1 / USART2 / TIM3 / ADC1 / GPIO"},
			{Key: "address", Label: "I2C 地址 / 通道（无则填 -）", Kind: "text", Default: "-", Placeholder: "0x3C / 0x3D / -"},
		}})
	add(&BlockDef{Type: "component.read", Name: "元器件读取", Category: CatPeripheral,
		Description: "从所选传感器 / 模组读取一个通道并保存到变量（如温度、湿度、CO2、距离、电流、坐标、时间等）。多实例器件通过实例名选择具体那一片，结果变量自动独立。具体通道示例见属性面板帮助。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			componentParam(),
			componentInstanceParam(),
			{Key: "channel", Label: "读取通道", Kind: "text", Default: "value", Placeholder: "temperature / humidity / co2 / distance / current / x / time …"},
			{Key: "variable", Label: "保存到变量", Kind: "variable", Default: "sensor_value"},
			{Key: "filter_mode", Label: "抗干扰滤波（仅 ADC / 模拟传感器）", Kind: "select", Default: adcFilterOff, Options: adcFilterModeOptions, Help: "默认关闭保持旧工程完全兼容；高阻/缓变模拟传感器推荐“工业抗工频”，实时采样可选“快速去极值”。"},
			{Key: "filter_alpha", Label: "平滑系数 α（EMA）", Kind: "text", Default: "0.20", Placeholder: "0.20", Help: "仅“工业抗工频”启用 EMA 时生效，范围 0.05~1.0，推荐 0.20~0.25；越小越平滑但响应越慢。"},
		}})
	add(&BlockDef{Type: "component.write", Name: "元器件写入 / 控制", Category: CatPeripheral,
		Description: "向所选显示 / 执行器 / 模组写入通道或控制值（如继电器 on/off、舵机角度、灯带颜色、OLED 文本、EEPROM 数据等）。多实例器件通过实例名指定目标。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			componentParam(),
			componentInstanceParam(),
			{Key: "channel", Label: "写入通道", Kind: "text", Default: "value", Placeholder: "on_off / angle / speed / color / text / addr:data …"},
			{Key: "value", Label: "写入值", Kind: "text", Default: "1"},
		}})
	add(&BlockDef{Type: "component.on_irq", Name: "元器件中断 / 事件回调", Category: CatPeripheral,
		Description: "为所选元器件注册数据就绪 / 阈值越界 / 按键触发 / 电平变化等中断回调；连在「事件触发时」后面的积木生成回调函数。覆盖传感器、触摸、编码器、RFID、指纹与通信模组。",
		Inputs:      ioIn, Outputs: []PortDef{{"out", "后续"}, {"isr", "事件触发时"}}, Params: []ParamDef{
			componentParam(),
			componentInstanceParam(),
			{Key: "event", Label: "触发事件", Kind: "select", Default: "数据就绪", Options: []string{"数据就绪", "阈值越界", "按键/触发", "上升沿", "下降沿", "低电平", "高电平", "任意事件"}},
		}})
	add(&BlockDef{Type: "component.sleep", Name: "元器件低功耗睡眠", Category: CatPeripheral,
		Description: "让元器件进入低功耗睡眠 / 省电模式（I2C/SPI 寄存器休眠、显示关闭、PWM 关闭、模拟引脚高阻等），并可按毫秒设置保持时间。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			componentParam(),
			componentInstanceParam(),
			{Key: "duration_ms", Label: "睡眠时长 (ms，0=保持到唤醒)", Kind: "number", Default: "1000"},
		}})
	add(&BlockDef{Type: "component.deep_sleep", Name: "元器件深度睡眠", Category: CatPeripheral,
		Description: "让元器件进入深度睡眠 / 掉电模式（如 W25Q 深掉电 0xB9、OLED 关屏 0xAE、MPU6050 SLEEP、传感器 power-down），可按毫秒设置定时唤醒。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			componentParam(),
			componentInstanceParam(),
			{Key: "duration_ms", Label: "深度睡眠时长 (ms，0=保持到唤醒)", Kind: "number", Default: "60000"},
		}})
	add(&BlockDef{Type: "component.wake", Name: "元器件唤醒", Category: CatPeripheral,
		Description: "把元器件从睡眠 / 深度睡眠唤醒并恢复原来的配置（W25Q 释放掉电 0xAB、OLED 开屏 0xAF、MPU6050 唤醒、恢复 PWM / ADC / I2C 等）。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			componentParam(),
			componentInstanceParam(),
		}})
	add(&BlockDef{Type: "power.lowpower", Name: "MCU 低功耗睡眠 / 唤醒", Category: CatPeripheral,
		Description: "配置唤醒源并让 MCU 进入低功耗：浅睡眠 SLEEP（任意中断）、深睡眠 STOP（保留 RAM，EXTI/RTC 唤醒）、待机 STANDBY（最低功耗，复位唤醒）或仅 WFI；支持 GPIO 外部中断、RTC 定时、串口中断与任意中断唤醒，唤醒后可恢复系统时钟。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "mode", Label: "低功耗模式", Kind: "select", Default: "深睡眠 STOP（保留 RAM）", Options: []string{"浅睡眠 SLEEP（任意中断）", "深睡眠 STOP（保留 RAM）", "待机 STANDBY（最低功耗）", "仅 WFI 等待中断"}},
			{Key: "wake_source", Label: "唤醒源", Kind: "select", Default: "GPIO 外部中断", Options: []string{"GPIO 外部中断", "RTC 定时唤醒", "串口中断唤醒", "任意中断"}},
			pinParam("wake_pin", "唤醒 GPIO 引脚", "PA0"),
			{Key: "wake_edge", Label: "GPIO 触发边沿", Kind: "select", Default: "上升沿", Options: []string{"上升沿", "下降沿", "双边沿"}},
			{Key: "duration_ms", Label: "定时睡眠时长 (ms，0=不自动唤醒)", Kind: "number", Default: "5000"},
			{Key: "restore_clock", Label: "STOP 唤醒后恢复时钟", Kind: "select", Default: "是", Options: []string{"是", "否"}},
		}})

	// ---- 自定义代码 ----
	add(&BlockDef{Type: "code.custom", Name: "内联 C 代码", Category: "自定义代码", Description: "在当前流程位置插入任意 C 语句（原生 C 代码块：内联位置）。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "code", Label: "C 代码", Kind: "code", Default: "/* 在这里写自定义 C 语句 */", Multiline: true},
		},
		CodeTemplate: "{code}", MatchRules: []string{"fallback: 任意语句"}})
	add(&BlockDef{Type: "code.global", Name: "全局变量 / 文件作用域代码", Category: CatNative, Description: "插入到 main.c 文件作用域（原生 C 代码块：全局位置），可声明全局变量或辅助函数。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "code", Label: "文件作用域 C 代码", Kind: "code", Default: "static int g_sensor_value = 0;", Multiline: true},
		},
		CodeTemplate: "{code}", MatchRules: []string{"top-level variable definitions", "helper functions"}})
	add(&BlockDef{Type: "code.raw", Name: "原始语句", Category: "自定义代码", Description: "原样插入 C 语句（逆向转换无法识别的代码段会封装在这里，保证语义无损）。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "code", Label: "C 语句", Kind: "code", Default: "", Multiline: true},
		},
		CodeTemplate: "{code}", MatchRules: []string{"fallback: 原样保留源码"}})
	add(&BlockDef{Type: "code.function", Name: "自定义函数", Category: CatNative, Description: "完整 C 函数定义（原生 C 代码块：函数位置）。导入工程的函数或自定义函数都放在这里。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "signature", Label: "函数签名", Kind: "text", Default: "static void my_function(void)"},
			{Key: "code", Label: "函数体", Kind: "code", Default: "/* function body */", Multiline: true},
			{Key: "source", Label: "原始文件", Kind: "text", Default: ""},
		},
		CodeTemplate: "{signature}\n{\n{code}\n}", MatchRules: []string{"top-level function definition"}})

	// 专用 OLED 显示积木（自定义文本 / 中英文字库自动生成）。
	defs = append(defs, buildOLEDBlockDefs()...)
	defs = append(defs, buildAIChatBlockDefs()...)
	defs = append(defs, buildFuzzyControlBlockDefs()...)
	defs = append(defs, buildBLDCBlockDefs()...)
	defs = append(defs, buildLockerBlockDefs()...)
	defs = append(defs, buildCarBlockDefs()...)
	defs = append(defs, buildRF24LinkBlockDefs()...)

	// Migrate legacy palette categories onto the 5 top-level block classes.
	for _, d := range defs {
		switch d.Category {
		case "控制流程":
			if d.Type == "flow.delay" {
				d.Category = CatTool
			} else {
				d.Category = CatBasic
			}
		case "GPIO / 外设", "通信总线", "无线模块":
			d.Category = CatPeripheral
		case "自定义代码":
			d.Category = CatNative
		}
	}

	// Espressif WiFi / HTTP / cJSON / LVGL blocks.
	defs = append(defs, buildESPIDFBlockDefs()...)
	defs = append(defs, buildESP8266BlockDefs()...)
	defs = append(defs, buildWirelessMeshBlockDefs()...)

	// Every block parameter that names a result/target variable uses the unified
	// "variable" editor kind: free-form custom input plus quick-pick from the
	// project's declared variables and variables already used in the project.
	for _, d := range defs {
		for i := range d.Params {
			if isVariableParamKey(d.Params[i].Key) && d.Params[i].Kind == "text" {
				d.Params[i].Kind = "variable"
			}
		}
	}

	return defs
}
