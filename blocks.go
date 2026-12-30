package main

import "strings"

// PortDef describes one input or output port on a visual block.
type PortDef struct {
	ID   string
	Name string
}

// ParamDef describes one editable parameter in the inspector.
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
}

var blockDefs []*BlockDef
var blockDefIndex map[string]*BlockDef

var blockCategories = []string{"控制流程", "GPIO / 外设", "通信总线", "无线模块", "自定义代码"}

func init() {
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
	add(&BlockDef{Type: "flow.if", Name: "条件判断", Category: "控制流程", Description: "根据条件表达式把流程分流到“是”或“否”分支。",
		Inputs: ioIn, Outputs: []PortDef{{"true", "是"}, {"false", "否"}},
		Params: []ParamDef{{Key: "condition", Label: "条件表达式", Kind: "text", Default: "counter > 10", Placeholder: "例如 button_state == 0"}}})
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
		Params:  []ParamDef{{Key: "value", Label: "返回值", Kind: "text", Default: "0", Help: "主程序会忽略返回值"}}})
	add(&BlockDef{Type: "call.routine", Name: "调用子程序", Category: "控制流程", Description: "调用左侧“子程序”列表中的另一个流程块。",
		Inputs: ioIn, Outputs: ioOut,
		Params:  []ParamDef{{Key: "routine", Label: "目标子程序", Kind: "routine", Default: ""}}})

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
		}})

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

	// ---- 无线模块 ----
	moduleParam := func(cat string) ParamDef {
		return ParamDef{Key: "module", Label: "模块型号", Kind: "module", ModuleCat: cat, Default: "Ra-01"}
	}
	add(&BlockDef{Type: "module.init", Name: "无线模块初始化", Category: "无线模块", Description: "按模块类型初始化 Ai-Thinker LoRa / 2.4G / RF433 / UWB 模块。",
		Inputs: ioIn, Outputs: ioOut, ModuleOnly: "all", Params: []ParamDef{
			moduleParam("all"),
			{Key: "spi", Label: "SPI 实例（LoRa/2.4G）", Kind: "select", Dynamic: "spi", Default: "SPI1"},
			{Key: "uart", Label: "UART 实例（RF433/UWB）", Kind: "select", Dynamic: "uart", Default: "USART1"},
			pinParam("cs", "CS 引脚（LoRa/2.4G）", "PA4"),
			pinParam("irq", "IRQ 引脚（LoRa/2.4G）", "PB0"),
			pinParam("rst_n", "RST 引脚（LoRa/2.4G）", "PB1"),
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
	add(&BlockDef{Type: "uwb.range", Name: "UWB 测距", Category: "无线模块", Description: "触发一次 UWB 测距并把距离（毫米）保存到变量。",
		Inputs: ioIn, Outputs: ioOut, ModuleOnly: "uwb", Params: []ParamDef{
			moduleParam("uwb"),
			{Key: "variable", Label: "距离保存到", Kind: "text", Default: "distance_mm"},
		}})

	// ---- 自定义代码 ----
	add(&BlockDef{Type: "code.custom", Name: "自定义代码", Category: "自定义代码", Description: "在当前流程位置插入任意 C 语句。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "code", Label: "C 代码", Kind: "code", Default: "/* 在这里写自定义 C 语句 */", Multiline: true},
		}})
	add(&BlockDef{Type: "code.raw", Name: "原始语句", Category: "自定义代码", Description: "原样插入 C 语句（导入工程时保留原 main 函数体）。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "code", Label: "C 语句", Kind: "code", Default: "", Multiline: true},
		}})
	add(&BlockDef{Type: "code.function", Name: "函数定义", Category: "自定义代码", Hidden: true, Description: "完整 C 函数定义（由导入工程生成，可直接在右侧修改）。",
		Inputs: ioIn, Outputs: ioOut, Params: []ParamDef{
			{Key: "signature", Label: "函数签名", Kind: "text", Default: "static void my_function(void)"},
			{Key: "code", Label: "函数体", Kind: "code", Default: "/* function body */", Multiline: true},
			{Key: "source", Label: "原始文件", Kind: "text", Default: ""},
		}})

	return defs
}

func BlockDefByType(t string) *BlockDef {
	return blockDefIndex[t]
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
	if b.Label != "" && b.Label != "undefined" {
		// User custom labels win; otherwise use dynamic readable labels.
		if def := BlockDefByType(b.Type); def != nil && b.Label != def.Name {
			return b.Label
		}
	}
	switch b.Type {
	case "module.init", "module.send", "module.recv", "module.command", "uwb.range":
		if m := ModuleByName(b.Params["module"]); m != nil {
			action := map[string]string{"module.init": "初始化", "module.send": "发送", "module.recv": "接收", "module.command": "指令", "uwb.range": "测距"}[b.Type]
			return m.Name + " " + action
		}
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
	case "flow.delay":
		return "延时 " + b.Params["ms"] + "ms"
	case "code.custom":
		return "自定义代码"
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
	switch b.Type {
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
	case "code.custom", "code.raw":
		line := strings.TrimSpace(strings.Split(b.Params["code"], "\n")[0])
		if line == "" {
			line = "(空)"
		}
		return truncateText(line, 26)
	case "code.function":
		return truncateText(b.Params["signature"], 28)
	case "call.routine":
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
		return "是 / 否 两个分支"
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