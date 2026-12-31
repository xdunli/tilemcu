package main

import "strings"

// PortDef describes one input or output port on a visual block.
type PortDef struct {
	ID   string
	Name string
}

// ParamDef describes one editable parameter in the inspector.
// Kind: text | number | select | pin | module | component | routine | code
type ParamDef struct {
	Key         string
	Label       string
	Kind        string // text, number, pin, select, module, routine, code
	Default     string
	Options     []string
	Dynamic     string // uart, i2c, spi, timer, adc
	ModuleCat   string
	Placeholder string
	Help        string
	Multiline   bool
	Important   bool
	Locked      bool // preset by a model-specific block; read-only in inspector
}

// BlockDef defines a block type in the visual language.
type BlockDef struct {
	Type        string
	Name        string
	Category    string
	Description string
	Inputs      []PortDef
	Outputs     []PortDef
	Params      []ParamDef
	Hidden      bool
	ModuleOnly  string // restrict module param to lora/g24/rf433/uwb/all
	Accent      string // optional UI colour token
	// CodeTemplate is the forward-generation template description (also
	// exported in the block JSON schema for tooling/extensions).
	CodeTemplate string
	// MatchRules lists reverse-engineered C patterns handled by the parser.
	MatchRules []string
	// Model-specific block metadata. OpType points at the shared operation
	// implementation, while ModelName/ModelKind pin the exact module or
	// component so blocks are truly per-model and searchable by model name.
	OpType      string
	ModelKind   string // "module" | "component"
	ModelName   string
	ModelVendor string
	FamilyID    string
	FamilyName  string
	FamilyIface string
	ModelIndex  int // 1-based position in catalog for UI grouping
}

const (
	CatBasic      = "基础语法"
	CatPeripheral = "外设驱动"
	CatTool       = "工具逻辑"
	CatConfig     = "工程配置"
	CatNative     = "原生 C 代码"
)

var blockDefs []*BlockDef
var blockDefIndex map[string]*BlockDef

var blockCategories = []string{CatBasic, CatPeripheral, CatTool, CatConfig, CatNative}

func init() {
	// blockDefs descriptions embed module series lists, so the module catalog
	// must exist before buildBlockDefs runs (Go runs init functions in file
	// order, and blocks.go comes before module_catalog.go).
	if len(moduleDB) == 0 {
		moduleDB = buildModules()
	}
	blockDefIndex = map[string]*BlockDef{}
	blockDefs = buildBlockDefs()
	for _, d := range blockDefs {
		blockDefIndex[d.Type] = d
	}
}

func inOut() ([]PortDef, []PortDef) {
	return []PortDef{{"in", "输入"}}, []PortDef{{"out", "输出"}}
}

func pinParam(key, label, def string) ParamDef {
	return ParamDef{Key: key, Label: label, Kind: "pin", Default: def}
}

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
			{Key: "variable", Label: "变量名", Kind: "text", Default: "counter"},
			{Key: "value", Label: "值 / 表达式", Kind: "text", Default: "0"},
		}})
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
	add(&BlockDef{Type: "adc.read", Name: "ADC 采样", Category: "GPIO / 外设", Description: "读取 ADC 通道采样值。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "ADC 实例", Kind: "select", Dynamic: "adc", Default: "ADC1"},
			{Key: "channel", Label: "通道", Kind: "select", Default: "0", Options: []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14", "15"}},
			{Key: "variable", Label: "保存到变量", Kind: "text", Default: "adc_value"},
		}})
	add(&BlockDef{Type: "pwm.output", Name: "PWM 输出", Category: "GPIO / 外设", Description: "配置定时器 PWM 通道并设置频率与占空比。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "定时器", Kind: "select", Dynamic: "timer", Default: "TIM2"},
			{Key: "channel", Label: "通道", Kind: "select", Default: "CH1", Options: []string{"CH1", "CH2", "CH3", "CH4"}},
			pinParam("pin", "输出引脚", "PA0"),
			{Key: "frequency", Label: "频率 (Hz)", Kind: "number", Default: "1000"},
			{Key: "duty", Label: "占空比 (%)", Kind: "number", Default: "50"},
		}})
	add(&BlockDef{Type: "exti.attach", Name: "外部中断", Category: "GPIO / 外设", Description: "为引脚绑定边沿中断。从“后续”端口继续主流程；连在“中断处理”端口后的块会生成中断服务函数。",
		Inputs: ioIn, Outputs: []PortDef{{"out", "后续"}, {"isr", "中断处理"}}, Params: []ParamDef{
			pinParam("pin", "引脚", "PA0"),
			{Key: "edge", Label: "触发边沿", Kind: "select", Default: "上升沿", Options: []string{"上升沿", "下降沿", "双边沿"}},
		},
		CodeTemplate: "tile_exti_attach(\"{pin}\", TILE_EDGE_RISING, isr_handler);",
		MatchRules:   []string{"HAL_GPIO_EXTI_Callback", "exti_attach(pin, edge, isr)"}})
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
	add(&BlockDef{Type: "uart.send", Name: "串口发送", Category: "通信总线", Description: "通过 UART 发送一段字符串。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART1"},
			{Key: "data", Label: "发送内容", Kind: "text", Default: "Hello TileMCU\r\n"},
		}})
	add(&BlockDef{Type: "uart.recv", Name: "串口接收", Category: "通信总线", Description: "尝试从 UART 读取数据到缓冲区，并记录字节数。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART1"},
			{Key: "variable", Label: "字节数保存到", Kind: "text", Default: "uart_rx_len"},
		}})
	add(&BlockDef{Type: "i2c.init", Name: "I2C 初始化", Category: "通信总线", Description: "初始化 I2C 总线及 SCL/SDA 引脚。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "instance", Label: "I2C 实例", Kind: "select", Dynamic: "i2c", Default: "I2C1"},
			{Key: "speed", Label: "速率", Kind: "select", Default: "100000", Options: []string{"100000", "400000", "1000000"}},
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

	// ---- 无线模块 ----
	moduleParam := func(cat string) ParamDef {
		return ParamDef{Key: "module", Label: "模块型号", Kind: "module", ModuleCat: cat, Default: "Ra-01"}
	}
	add(&BlockDef{Type: "module.init", Name: "无线模块初始化", Category: "无线模块", Description: "按模块类型初始化 Ai-Thinker LoRa / 2.4G / RF433 / UWB 模块。",
		Inputs: ioIn, Outputs: ioOut, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
			{Key: "spi", Label: "SPI 实例（LoRa/2.4G）", Kind: "select", Dynamic: "spi", Default: "SPI1"},
			{Key: "uart", Label: "UART 实例（AT/串口模组）", Kind: "select", Dynamic: "uart", Default: "USART1"},
			pinParam("cs", "CS 引脚（LoRa/2.4G）", "PA4"),
			pinParam("irq", "IRQ 引脚（LoRa/2.4G）", "PB0"),
			pinParam("rst_n", "RST 引脚（LoRa）", "PB1"),
			pinParam("ce", "CE 引脚（2.4G）", "PB2"),
			pinParam("sck", "SCK 引脚（SPI 时钟）", "PA5"),
			pinParam("mosi", "MOSI 引脚（SPI 主机输出）", "PA7"),
			pinParam("miso", "MISO 引脚（SPI 主机输入）", "PA6"),
			{Key: "baud", Label: "串口波特率（UART 模组）", Kind: "select", Default: "115200", Options: []string{"9600", "19200", "38400", "57600", "115200", "230400", "460800", "921600"}},
			pinParam("tx", "TX 引脚（UART 发送）", "PA9"),
			pinParam("rx", "RX 引脚（UART 接收）", "PA10"),
		}})
	add(&BlockDef{Type: "module.send", Name: "无线发送", Category: "无线模块", Description: "通过选中的无线模块发送文本或字节数据。",
		Inputs: ioIn, Outputs: ioOut, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
			{Key: "data", Label: "发送内容", Kind: "text", Default: "hello tilemcu"},
		}})
	add(&BlockDef{Type: "module.recv", Name: "无线接收", Category: "无线模块", Description: "从选中的无线模块接收数据并保存长度到变量。",
		Inputs: ioIn, Outputs: ioOut, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
			{Key: "variable", Label: "长度保存到变量", Kind: "text", Default: "rx_len"},
		}})
	add(&BlockDef{Type: "module.command", Name: "无线指令", Category: "无线模块", Description: "向模块发送控制命令（AT 指令或寄存器配置命令）。",
		Inputs: ioIn, Outputs: ioOut, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
			{Key: "command", Label: "指令内容", Kind: "text", Default: "AT"},
		}})
	add(&BlockDef{Type: "module.sleep", Name: "无线模组低功耗睡眠", Category: "无线模块",
		Description: "让无线模组进入轻睡眠 / 调制解调器睡眠（WiFi、蓝牙、NB-IoT、Cat.1、GSM、LoRa、LoRaWAN、RF433、UWB、2.4G 均按型号生成对应休眠指令或寄存器操作），主循环继续运行。",
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
		}})
	add(&BlockDef{Type: "module.deep_sleep", Name: "无线模组深度睡眠", Category: "无线模块",
		Description: "让无线模组进入深度睡眠 / 省电模式（ESP8266 AT+GSLP、NB-IoT PSM/eDRX、蜂窝 CFUN=4、LoRa SLEEP、SX127x 休眠等），可按毫秒设置定时唤醒时长，主流程继续执行。",
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
			{Key: "duration_ms", Label: "深度睡眠时长 (ms，0=不限)", Kind: "number", Default: "60000"},
		}})
	add(&BlockDef{Type: "module.wake", Name: "无线模组唤醒", Category: "无线模块",
		Description: "从睡眠 / 深度睡眠唤醒无线模组（发送唤醒 AT 指令、拉高使能、退出掉电模式或重新初始化射频），主流程继续执行。",
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
		}})
	add(&BlockDef{Type: "uwb.range", Name: "UWB 测距", Category: "无线模块", Description: "触发一次 UWB 测距并把距离（毫米）保存到变量。",
		Inputs: ioIn, Outputs: ioOut, ModuleOnly: "uwb", Params: []ParamDef{
			moduleParam("uwb"),
			{Key: "variable", Label: "距离保存到", Kind: "text", Default: "distance_mm"},
		}})
	// ---- LoRa / LoRaWAN 完整操作链（全部同驱动型号共用） ----
	add(&BlockDef{Type: "lora.config", Name: "LoRa 参数配置", Category: "无线模块",
		Description: "配置 LoRa 物理层参数：频率、带宽、扩频因子、编码率、发射功率、同步字、CRC 与前导码。适用同驱动全系列：" + ModuleSeriesText("lora"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora", Params: []ParamDef{
			moduleParam("lora"),
			{Key: "frequency", Label: "载波频率 (MHz)", Kind: "text", Default: "433.0", Help: "Ra-01/Ra-02 常用 433/470；Ra-01H/Ra-02 等 803–930MHz 型号填 868/915 等"},
			{Key: "bandwidth", Label: "带宽 (kHz)", Kind: "select", Default: "125", Options: []string{"125", "250", "500"}},
			{Key: "sf", Label: "扩频因子 SF", Kind: "select", Default: "9", Options: []string{"7", "8", "9", "10", "11", "12"}},
			{Key: "cr", Label: "编码率 CR", Kind: "select", Default: "4/7", Options: []string{"4/5", "4/6", "4/7", "4/8"}},
			{Key: "power", Label: "发射功率 (dBm)", Kind: "number", Default: "17", Help: "SX127x 通常 2–20 dBm；高功率型号按模组规格填写"},
			{Key: "sync", Label: "同步字 SyncWord", Kind: "text", Default: "0x12", Help: "私有协议常用 0x12；LoRaWAN 常用 0x34"},
			{Key: "crc", Label: "载荷 CRC", Kind: "select", Default: "开启", Options: []string{"开启", "关闭"}},
			{Key: "preamble", Label: "前导码长度", Kind: "number", Default: "8"},
		},
		CodeTemplate: "{prefix}_LoraConfig({frequency}f, {bandwidth}, {sf}, {cr_value}, {power}, {sync}, {crc_on}, {preamble});"})
	add(&BlockDef{Type: "lora.start_receive", Name: "LoRa 进入接收", Category: "无线模块",
		Description: "让 LoRa 模块进入接收监听（连续接收或单次超时接收）。收到数据后会触发「监听消息 / 模块中断」回调子程序。适用：" + ModuleSeriesText("lora"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora", Params: []ParamDef{
			moduleParam("lora"),
			{Key: "mode", Label: "接收模式", Kind: "select", Default: "连续接收", Options: []string{"连续接收", "单次接收(超时)"}},
			{Key: "timeout_ms", Label: "单次超时 (ms)", Kind: "number", Default: "3000"},
		}})
	add(&BlockDef{Type: "lora.sleep", Name: "LoRa 休眠 / 待机", Category: "无线模块",
		Description: "将 LoRa 模块切换到低功耗休眠（SLEEP）或待机（STANDBY）模式。适用：" + ModuleSeriesText("lora"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora", Params: []ParamDef{
			moduleParam("lora"),
			{Key: "mode", Label: "功耗模式", Kind: "select", Default: "待机 STANDBY", Options: []string{"待机 STANDBY", "休眠 SLEEP"}},
		}})
	add(&BlockDef{Type: "lora.read_signal", Name: "LoRa 读取 RSSI / SNR", Category: "无线模块",
		Description: "读取最近一次收包的信号强度 RSSI（dBm）与信噪比 SNR（dB），保存到两个变量。适用：" + ModuleSeriesText("lora"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora", Params: []ParamDef{
			moduleParam("lora"),
			{Key: "rssi_var", Label: "RSSI 保存到", Kind: "text", Default: "lora_rssi"},
			{Key: "snr_var", Label: "SNR 保存到", Kind: "text", Default: "lora_snr"},
		}})
	add(&BlockDef{Type: "lorawan.config", Name: "LoRaWAN 参数配置", Category: "无线模块",
		Description: "配置 LoRaWAN 区域、激活方式（OTAA/ABP）、DevEUI、AppEUI/JoinEUI、AppKey、DevAddr、NwkSKey、AppSKey、ADR 与数据速率。适用：" + ModuleSeriesText("lora"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora", Params: []ParamDef{
			moduleParam("lora"),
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
		Description: "执行 LoRaWAN 入网（OTAA Join 或 ABP 自动就绪），超时返回结果 1/0 到变量。适用：" + ModuleSeriesText("lora"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora", Params: []ParamDef{
			moduleParam("lora"),
			{Key: "timeout_ms", Label: "入网超时 (ms)", Kind: "number", Default: "10000"},
			{Key: "variable", Label: "入网结果保存到", Kind: "text", Default: "lora_join_ok"},
		}})
	add(&BlockDef{Type: "lorawan.send", Name: "LoRaWAN 发送上行", Category: "无线模块",
		Description: "发送 LoRaWAN 上行数据帧（可设置 FPort 与确认/非确认帧），结果保存到变量。适用：" + ModuleSeriesText("lora"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora", Params: []ParamDef{
			moduleParam("lora"),
			{Key: "data", Label: "上行内容", Kind: "text", Default: "hello lorawan"},
			{Key: "port", Label: "FPort (1-223)", Kind: "number", Default: "2"},
			{Key: "confirmed", Label: "帧类型", Kind: "select", Default: "非确认帧", Options: []string{"非确认帧", "确认帧"}},
			{Key: "variable", Label: "发送结果保存到", Kind: "text", Default: "lora_uplink_ok"},
		}})
	add(&BlockDef{Type: "lorawan.recv", Name: "LoRaWAN 接收下行", Category: "无线模块",
		Description: "尝试读取 LoRaWAN 下行数据帧并保存长度到变量。适用：" + ModuleSeriesText("lora"),
		Inputs:      ioIn, Outputs: ioOut, ModuleOnly: "lora", Params: []ParamDef{
			moduleParam("lora"),
			{Key: "variable", Label: "长度保存到变量", Kind: "text", Default: "lora_down_len"},
		}})
	add(&BlockDef{Type: "module.on_receive", Name: "监听无线消息（接收回调）", Category: "无线模块",
		Description: "注册收到无线消息时的回调子程序（中断监听）。主流程从「后续」继续；连在「收到消息时」端口后的积木会生成回调函数，回调中可调用「无线接收 / 模组接收」或 LoRaWAN 下行接收读取数据。适用：" + ModuleSeriesText("lora") + "；2.4G：" + ModuleSeriesText("g24") + "；RF433：" + ModuleSeriesText("rf433") + "；UWB：" + ModuleSeriesText("uwb"),
		Inputs:      ioIn, Outputs: []PortDef{{"out", "后续"}, {"isr", "收到消息时"}}, ModuleOnly: "all", Params: []ParamDef{moduleParam("all")}})
	add(&BlockDef{Type: "module.on_irq", Name: "模块中断事件回调", Category: "无线模块",
		Description: "注册模块事件中断回调（接收完成 / 发送完成 / 接收超时 / CRC 错误 / 入网成功等），连在「中断事件」后的积木生成回调函数。适用：" + ModuleSeriesText("lora") + "；" + ModuleSeriesText("g24") + "；" + ModuleSeriesText("rf433") + "；" + ModuleSeriesText("uwb"),
		Inputs:      ioIn, Outputs: []PortDef{{"out", "后续"}, {"isr", "中断事件"}}, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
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

	// ---- 传感器 / 元器件通用积木 ----
	componentParam := func() ParamDef {
		return ParamDef{Key: "component", Label: "元器件 / 模组", Kind: "component", Default: "dht",
			Help: "下拉选择具体元器件；下方会列出该器件全部兼容型号，同驱动代码的不同型号完整列出不省略"}
	}
	add(&BlockDef{Type: "component.init", Name: "元器件初始化", Category: CatPeripheral,
		Description: "初始化传感器 / 显示 / 执行器 / 存储 / 透传模组。覆盖 70+ 类常用器件与 AT 模组；每个器件在左侧面板、属性面板和提示中完整列出全部兼容型号。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			componentParam(),
			pinParam("pin", "引脚（单总线/GPIO/片选等）", "PA0"),
			{Key: "bus", Label: "总线 / 实例（I2C/SPI/UART/TIM）", Kind: "text", Default: "GPIO", Placeholder: "I2C1 / SPI1 / USART2 / TIM3 / ADC1 / GPIO"},
			{Key: "address", Label: "I2C 地址 / 通道（无则填 -）", Kind: "text", Default: "-", Placeholder: "0x3C / 0x3D / -"},
		}})
	add(&BlockDef{Type: "component.read", Name: "元器件读取", Category: CatPeripheral,
		Description: "从所选传感器 / 模组读取一个通道并保存到变量（如温度、湿度、CO2、距离、电流、坐标、时间等）。具体通道示例见属性面板帮助。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			componentParam(),
			{Key: "channel", Label: "读取通道", Kind: "text", Default: "value", Placeholder: "temperature / humidity / co2 / distance / current / x / time …"},
			{Key: "variable", Label: "保存到变量", Kind: "text", Default: "sensor_value"},
		}})
	add(&BlockDef{Type: "component.write", Name: "元器件写入 / 控制", Category: CatPeripheral,
		Description: "向所选显示 / 执行器 / 模组写入通道或控制值（如继电器 on/off、舵机角度、灯带颜色、OLED 文本、EEPROM 数据等）。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			componentParam(),
			{Key: "channel", Label: "写入通道", Kind: "text", Default: "value", Placeholder: "on_off / angle / speed / color / text / addr:data …"},
			{Key: "value", Label: "写入值", Kind: "text", Default: "1"},
		}})
	add(&BlockDef{Type: "component.on_irq", Name: "元器件中断 / 事件回调", Category: CatPeripheral,
		Description: "为所选元器件注册数据就绪 / 阈值越界 / 按键触发 / 电平变化等中断回调；连在「事件触发时」后面的积木生成回调函数。覆盖传感器、触摸、编码器、RFID、指纹与通信模组。",
		Inputs:      ioIn, Outputs: []PortDef{{"out", "后续"}, {"isr", "事件触发时"}}, Params: []ParamDef{
			componentParam(),
			{Key: "event", Label: "触发事件", Kind: "select", Default: "数据就绪", Options: []string{"数据就绪", "阈值越界", "按键/触发", "上升沿", "下降沿", "低电平", "高电平", "任意事件"}},
		}})
	add(&BlockDef{Type: "component.sleep", Name: "元器件低功耗睡眠", Category: CatPeripheral,
		Description: "让元器件进入低功耗睡眠 / 省电模式（I2C/SPI 寄存器休眠、显示关闭、PWM 关闭、模拟引脚高阻等），并可按毫秒设置保持时间。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			componentParam(),
			{Key: "duration_ms", Label: "睡眠时长 (ms，0=保持到唤醒)", Kind: "number", Default: "1000"},
		}})
	add(&BlockDef{Type: "component.deep_sleep", Name: "元器件深度睡眠", Category: CatPeripheral,
		Description: "让元器件进入深度睡眠 / 掉电模式（如 W25Q 深掉电 0xB9、OLED 关屏 0xAE、MPU6050 SLEEP、传感器 power-down），可按毫秒设置定时唤醒。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			componentParam(),
			{Key: "duration_ms", Label: "深度睡眠时长 (ms，0=保持到唤醒)", Kind: "number", Default: "60000"},
		}})
	add(&BlockDef{Type: "component.wake", Name: "元器件唤醒", Category: CatPeripheral,
		Description: "把元器件从睡眠 / 深度睡眠唤醒并恢复原来的配置（W25Q 释放掉电 0xAB、OLED 开屏 0xAF、MPU6050 唤醒、恢复 PWM / ADC / I2C 等）。",
		Inputs:      ioIn, Outputs: ioOut, Params: []ParamDef{
			componentParam(),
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

	return defs
}

func isWirelessOpType(t string) bool {
	return strings.HasPrefix(t, "module.") || strings.HasPrefix(t, "lora.") || strings.HasPrefix(t, "lorawan.") || t == "uwb.range"
}

func isATOpType(t string) bool {
	return strings.HasPrefix(t, "at.") || t == "uart.rx_isr"
}

func isComponentOpType(t string) bool {
	return strings.HasPrefix(t, "component.")
}

// isLoRaFamilyOp reports whether the block references a LoRa/LoRaWAN module
// param and therefore needs a LoRa driver header and symbol-table module entry.
func isLoRaFamilyOp(t string) bool {
	return strings.HasPrefix(t, "lora.") || strings.HasPrefix(t, "lorawan.")
}

func BlockDefByType(t string) *BlockDef {
	if d := blockDefIndex[t]; d != nil {
		return d
	}
	return modelBlockByType(t)
}

func BlocksForCategory(cat string) []*BlockDef {
	out := []*BlockDef{}
	for _, d := range blockDefs {
		if d.Category == cat && !d.Hidden {
			out = append(out, d)
		}
	}
	return out
}

func BlockLabel(b *Block, p *Project) string {
	if b == nil {
		return ""
	}
	if def := BlockDefByType(b.Type); def != nil && def.OpType != "" {
		if b.Label != "" && b.Label != def.Name {
			return b.Label
		}
		return def.Name
	}
	if b.Label != "" && b.Label != "undefined" {
		// User custom labels win; otherwise use dynamic readable labels.
		if def := BlockDefByType(b.Type); def != nil && b.Label != def.Name {
			return b.Label
		}
	}
	switch b.Type {
	case "module.init", "module.send", "module.recv", "module.command", "module.sleep", "module.deep_sleep", "module.wake", "uwb.range":
		if m := ModuleByName(b.Params["module"]); m != nil {
			action := map[string]string{"module.init": "初始化", "module.send": "发送", "module.recv": "接收", "module.command": "指令", "module.sleep": "低功耗睡眠", "module.deep_sleep": "深度睡眠", "module.wake": "唤醒", "uwb.range": "测距"}[b.Type]
			return m.Name + " " + action
		}
	case "lora.config":
		return moduleNameOr(b.Params["module"], "Ra-01") + " LoRa 参数配置"
	case "lora.start_receive":
		return moduleNameOr(b.Params["module"], "Ra-01") + " 进入接收"
	case "lora.sleep":
		return moduleNameOr(b.Params["module"], "Ra-01") + " " + b.Params["mode"]
	case "lora.read_signal":
		return moduleNameOr(b.Params["module"], "Ra-01") + " 读 RSSI/SNR"
	case "lorawan.config":
		return moduleNameOr(b.Params["module"], "Ra-01") + " LoRaWAN 配置"
	case "lorawan.join":
		return moduleNameOr(b.Params["module"], "Ra-01") + " LoRaWAN 入网"
	case "lorawan.send":
		return moduleNameOr(b.Params["module"], "Ra-01") + " LoRaWAN 发送"
	case "lorawan.recv":
		return moduleNameOr(b.Params["module"], "Ra-01") + " LoRaWAN 接收"
	case "module.on_receive":
		return moduleNameOr(b.Params["module"], "Ra-01") + " 监听消息"
	case "module.on_irq":
		return moduleNameOr(b.Params["module"], "Ra-01") + " 中断·" + b.Params["event"]
	case "uart.rx_isr":
		return b.Params["instance"] + " 接收中断"
	case "at.command":
		return "AT: " + truncateText(b.Params["command"], 18)
	case "at.wifi_join":
		return "WiFi 连接 " + truncateText(b.Params["ssid"], 16)
	case "at.tcp_connect":
		return "TCP 连接 " + b.Params["host"] + ":" + b.Params["port"]
	case "at.tcp_send":
		return "TCP 发送 " + truncateText(b.Params["data"], 16)
	case "at.mqtt_publish":
		return "MQTT 发布 " + truncateText(b.Params["topic"], 16)
	case "at.on_urc":
		return b.Params["instance"] + " 监听 URC"
	case "flow.delay":
		if strings.TrimSpace(b.Params["ms"]) == "" {
			return "延时"
		}
		return "延时 " + strings.TrimSpace(b.Params["ms"]) + "ms"
	case "oled.init":
		return "OLED 初始化 · " + b.Params["interface"] + " · " + b.Params["bus"]
	case "oled.clear":
		return "OLED 清屏"
	case "oled.show":
		return "OLED 显示 " + truncateText(b.Params["text"], 14)
	case "component.init", "component.read", "component.write", "component.on_irq", "component.sleep", "component.deep_sleep", "component.wake":
		if c := ComponentByID(b.Params["component"]); c != nil {
			switch b.Type {
			case "component.init":
				return c.Name + " 初始化"
			case "component.read":
				return c.Name + " 读 " + b.Params["channel"]
			case "component.write":
				return c.Name + " 写 " + truncateText(b.Params["value"], 12)
			case "component.on_irq":
				return c.Name + " 中断·" + b.Params["event"]
			case "component.sleep":
				return c.Name + " 低功耗睡眠"
			case "component.deep_sleep":
				return c.Name + " 深度睡眠"
			case "component.wake":
				return c.Name + " 唤醒"
			}
		}
	case "power.lowpower":
		return b.Params["mode"] + " · " + b.Params["wake_source"]
	case "call.routine":
		if p != nil {
			if r := p.RoutineByID(b.Params["routine"]); r != nil {
				return "调用 " + r.Name
			}
		}
		return "调用子程序"
	case "flow.loop":
		return "循环 while(" + strings.TrimSpace(b.Params["condition"]) + ")"
	case "flow.if":
		return "如果 " + strings.TrimSpace(b.Params["condition"])
	case "flow.set":
		return b.Params["variable"] + " = " + b.Params["value"]
	case "flow.add":
		return b.Params["variable"] + " " + b.Params["op"] + " " + b.Params["value"]
	case "gpio.init":
		return "初始化 " + b.Params["pin"] + " (" + b.Params["mode"] + ")"
	case "gpio.write":
		return b.Params["pin"] + " ← " + b.Params["level"]
	case "gpio.toggle":
		return "翻转 " + b.Params["pin"]
	case "gpio.read":
		return b.Params["variable"] + " ← 读 " + b.Params["pin"]
	case "adc.read":
		return b.Params["variable"] + " ← " + b.Params["instance"] + " CH" + b.Params["channel"]
	case "pwm.output":
		return b.Params["instance"] + " " + b.Params["channel"] + " PWM " + b.Params["frequency"] + "Hz"
	case "exti.attach":
		return "中断 " + b.Params["pin"] + " (" + b.Params["edge"] + ")"
	case "uart.init":
		return b.Params["instance"] + " " + b.Params["baud"] + "bps"
	case "uart.send":
		return b.Params["instance"] + " 发送"
	case "uart.recv":
		return b.Params["instance"] + " 接收"
	case "i2c.init":
		return b.Params["instance"] + " 初始化"
	case "i2c.write":
		return b.Params["instance"] + " 写 " + b.Params["address"]
	case "i2c.read":
		return b.Params["instance"] + " 读 " + b.Params["address"]
	case "spi.init":
		return b.Params["instance"] + " 初始化"
	case "spi.transfer":
		return b.Params["instance"] + " 交换 " + b.Params["tx_byte"]
	case "flow.switch":
		return "switch(" + strings.TrimSpace(b.Params["expression"]) + ")"
	case "flow.for":
		return "for(" + strings.TrimSpace(b.Params["condition"]) + ")"
	case "flow.break":
		return "break"
	case "flow.continue":
		return "continue"
	case "macro.define":
		return "#define " + b.Params["name"] + " " + b.Params["value"]
	case "dma.init":
		return b.Params["instance"] + " " + b.Params["channel"]
	case "bit.op":
		return b.Params["variable"] + " " + b.Params["op"] + " bit" + b.Params["bit"]
	case "math.op":
		return b.Params["variable"] + " = " + b.Params["a"] + " " + b.Params["op"] + " " + b.Params["b"]
	case "string.op":
		return b.Params["target"] + " · " + b.Params["op"]
	case "cfg.clock":
		return "时钟 " + b.Params["source"] + " " + b.Params["sysclk"] + "Hz"
	case "cfg.pinmux":
		return "复用 " + b.Params["pin"] + " → " + b.Params["af"]
	case "cfg.nvic":
		return "中断 " + b.Params["irq"] + " (" + b.Params["preempt"] + "," + b.Params["sub"] + ")"
	case "cfg.include":
		return "#include " + b.Params["header"]
	case "code.global":
		return "全局代码"
	case "code.raw":
		return "原始语句"
	case "code.custom":
		return "内联 C 代码"
	case "code.function":
		if n := functionNameFromSignature(b.Params["signature"]); n != "" {
			return "函数 " + n + "()"
		}
		return "自定义函数"
	}
	if def := BlockDefByType(b.Type); def != nil {
		if b.Label != "" {
			return b.Label
		}
		return def.Name
	}
	return b.Type
}

// BlockSummary returns a short second line for block cards.
func BlockSummary(b *Block, p *Project) string {
	if b == nil {
		return ""
	}
	if def := BlockDefByType(b.Type); def != nil && def.OpType != "" && def.ModelKind == "component" {
		if b.Type != "" && strings.HasPrefix(b.Type, "part.") {
			channel := b.Params["channel"]
			if channel != "" && (def.OpType == "component.read" || def.OpType == "component.write") {
				return truncateText(channel+" · "+def.FamilyName, 30)
			}
			return def.FamilyName + " · " + def.ModelName
		}
	}
	baseType := blockBaseType(b.Type)
	switch baseType {
	case "module.init":
		if m := ModuleByName(b.Params["module"]); m != nil {
			if m.Interface == "SPI" {
				return m.CategoryName + " · " + m.Interface + " · " + b.Params["cs"]
			}
			return m.CategoryName + " · " + m.Interface + " · " + b.Params["uart"]
		}
	case "module.send":
		return truncateText(b.Params["data"], 22)
	case "module.recv":
		return "→ " + b.Params["variable"]
	case "module.command":
		return truncateText(b.Params["command"], 22)
	case "uwb.range":
		return "→ " + b.Params["variable"] + " (mm)"
	case "lora.config":
		return b.Params["frequency"] + "MHz · SF" + b.Params["sf"] + " · BW" + b.Params["bandwidth"] + "k · " + b.Params["power"] + "dBm"
	case "lora.start_receive":
		if b.Params["mode"] == "单次接收(超时)" {
			return "超时 " + b.Params["timeout_ms"] + "ms"
		}
		return "连续监听，收到消息触发回调"
	case "lora.sleep":
		return "模式：" + b.Params["mode"]
	case "uart.send":
		if strings.TrimSpace(b.Params["data"]) != "" {
			return truncateText(b.Params["data"], 20)
		}
		return b.Params["length"] + " 字节"
	case "uart.recv":
		return "→ " + b.Params["variable"]
	case "i2c.write":
		return b.Params["address"] + " ← " + truncateText(b.Params["data"], 16)
	case "i2c.read":
		return b.Params["address"] + " → " + b.Params["variable"]
	case "spi.transfer":
		return "发送 " + truncateText(b.Params["tx_byte"], 14) + " → " + b.Params["rx_variable"]
	case "flow.delay":
		return "阻塞等待 " + strings.TrimSpace(b.Params["ms"]) + "ms"
	case "lora.read_signal":
		return b.Params["rssi_var"] + " / " + b.Params["snr_var"]
	case "lorawan.config":
		return b.Params["region"] + " · " + b.Params["activation"] + " · DR " + b.Params["data_rate"] + " · ADR " + b.Params["adr"]
	case "lorawan.join":
		return "超时 " + b.Params["timeout_ms"] + "ms → " + b.Params["variable"]
	case "lorawan.send":
		return "FPort " + b.Params["port"] + " · " + b.Params["confirmed"] + " → " + b.Params["variable"]
	case "lorawan.recv":
		return "下行长度 → " + b.Params["variable"]
	case "module.on_receive":
		return "注册收到消息回调子程序"
	case "module.on_irq":
		return "事件：" + b.Params["event"]
	case "module.sleep":
		return "轻睡眠 / 省电模式，可按型号生成休眠 AT 指令或寄存器操作"
	case "module.deep_sleep":
		if strings.TrimSpace(b.Params["duration_ms"]) != "" && b.Params["duration_ms"] != "0" {
			return "深度睡眠 " + b.Params["duration_ms"] + "ms 后唤醒"
		}
		return "深度睡眠，保持到调用唤醒"
	case "module.wake":
		return "退出睡眠并恢复模组通信"
	case "uart.rx_isr":
		return b.Params["mode"] + " · 回调读取 data/len"
	case "at.command":
		return "期望 " + truncateText(b.Params["expect"], 14) + " · 响应→" + b.Params["response"] + " · 结果→" + b.Params["variable"]
	case "at.wifi_join":
		return b.Params["ssid"] + " → " + b.Params["variable"]
	case "at.tcp_connect":
		return b.Params["host"] + ":" + b.Params["port"] + " → " + b.Params["variable"]
	case "at.tcp_send":
		return truncateText(b.Params["data"], 20) + " → " + b.Params["variable"]
	case "at.mqtt_publish":
		return b.Params["topic"] + " · QoS" + b.Params["qos"] + " → " + b.Params["variable"]
	case "at.on_urc":
		if strings.TrimSpace(b.Params["keyword"]) == "" {
			return "匹配任意串口数据并触发回调"
		}
		return "关键字 " + b.Params["keyword"] + " → 回调"
	case "component.init":
		if c := ComponentByID(b.Params["component"]); c != nil {
			return c.Interface + " · " + b.Params["bus"] + " · " + b.Params["pin"]
		}
	case "component.read":
		return b.Params["channel"] + " → " + b.Params["variable"]
	case "component.write":
		return b.Params["channel"] + " ← " + truncateText(b.Params["value"], 18)
	case "component.on_irq":
		return "事件：" + b.Params["event"]
	case "component.sleep":
		return "低功耗睡眠 " + b.Params["duration_ms"] + "ms"
	case "component.deep_sleep":
		return "深度睡眠 " + b.Params["duration_ms"] + "ms"
	case "component.wake":
		return "退出睡眠并恢复器件配置"
	case "power.lowpower":
		return b.Params["mode"] + " · " + b.Params["wake_source"] + " · " + b.Params["wake_pin"] + " · " + b.Params["duration_ms"] + "ms"
	case "code.custom", "code.raw":
		line := strings.TrimSpace(strings.Split(b.Params["code"], "\n")[0])
		if line == "" {
			line = "(空)"
		}
		return truncateText(line, 26)
	case "code.function":
		return truncateText(b.Params["signature"], 28)
	case "oled.init":
		return b.Params["interface"] + " · " + b.Params["bus"] + " · " + b.Params["address"] + " · " + b.Params["width"] + "x" + b.Params["height"] + " " + b.Params["driver"]
	case "oled.clear":
		return "清空显存并刷新到屏幕"
	case "oled.show":
		return "第 " + b.Params["line"] + " 行 · " + b.Params["font"] + " · 列 " + b.Params["col"]
	case "call.routine":
		if p != nil {
			if r := p.RoutineByID(b.Params["routine"]); r != nil {
				return "进入子程序 " + r.Name
			}
		}
		return "跳转到子程序画布"
	case "flow.set":
		return "首次出现时自动声明为 int"
	case "flow.add":
		return "整型自增 / 自减"
	case "gpio.init":
		return "生成 pinMode 对应配置"
	case "gpio.write":
		return "输出电平"
	case "flow.loop":
		return "从“循环体”端口继续"
	case "flow.if":
		return "是 / 否 分支，结束后走“继续”端口"
	case "flow.switch":
		return "case1 / case2 / default 分支"
	case "flow.for":
		return b.Params["init"] + " ; " + b.Params["step"]
	case "macro.define":
		return "写入生成工程配置头"
	case "dma.init":
		return b.Params["direction"] + " · " + b.Params["length"] + " 项"
	case "bit.op":
		return "位运算"
	case "math.op":
		return "结果保存到 " + b.Params["variable"]
	case "string.op":
		return truncateText(b.Params["value"], 22)
	case "cfg.clock":
		return "生成时钟初始化"
	case "cfg.pinmux":
		return "引脚复用配置"
	case "cfg.nvic":
		return "NVIC 优先级分组"
	case "cfg.include":
		return "自动去重加入配置头"
	case "code.global":
		return "插入 main.c 文件作用域"
	}
	if def := BlockDefByType(b.Type); def != nil {
		return def.Description
	}
	return ""
}

func truncateText(s string, max int) string {
	r := []rune(strings.ReplaceAll(strings.ReplaceAll(s, "\n", " "), "\r", " "))
	if len(r) <= max {
		return string(r)
	}
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}

func moduleNameOr(name, fallback string) string {
	if m := ModuleByName(name); m != nil {
		return m.Name
	}
	if strings.TrimSpace(name) != "" {
		return name
	}
	return fallback
}

func blockDescription(def *BlockDef) string {
	if def == nil {
		return ""
	}
	return def.Description
}
