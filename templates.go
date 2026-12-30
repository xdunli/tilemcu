package main

import "strings"

// ProjectTemplate describes a starter project that can be created from the
// native project template dialog.
type ProjectTemplate struct {
	ID          string
	Name        string
	Badge       string
	Chip        string
	Description string
	Build       func() *Project
}

// ListProjectTemplates returns the built-in starter templates. The list is
// intentionally backed by real, compilable block graphs (not mock screenshots).
func ListProjectTemplates() []ProjectTemplate {
	return []ProjectTemplate{
		{
			ID: "blank", Name: "空白工程", Badge: "STM32F103", Chip: "STM32F103C8T6",
			Description: "只有空白主程序画布和工程设置，适合从零搭建项目。",
			Build: func() *Project {
				p := NewProject("untitled", "STM32F103C8T6")
				p.BusinessCode = "/* 在这里编写文件作用域的业务代码（全局变量、辅助函数等）。 */\n"
				return p
			},
		},
		{
			ID: "blink", Name: "LED 闪烁", Badge: "GPIO", Chip: "STM32F103C8T6",
			Description: "PA5 推挽输出 + 主循环翻转 LED + 500ms 延时，最小验收入门工程。",
			Build: func() *Project {
				p := NewProject("blink", "STM32F103C8T6")
				main := p.Main()
				init := p.AddBlock(main, "gpio.init", 100, 110)
				init.Label = "LED 初始化"
				init.Params["pin"] = "PA5"
				init.Params["mode"] = "推挽输出"
				loop := p.AddBlock(main, "flow.loop", 360, 110)
				loop.Params["condition"] = "1"
				toggle := p.AddBlock(main, "gpio.toggle", 630, 70)
				toggle.Params["pin"] = "PA5"
				delay := p.AddBlock(main, "flow.delay", 630, 210)
				delay.Params["ms"] = "500"
				p.AddEdge(main, init.ID, "out", loop.ID, "in")
				p.AddEdge(main, loop.ID, "body", toggle.ID, "in")
				p.AddEdge(main, toggle.ID, "out", delay.ID, "in")
				p.AutoLayout(main)
				return p
			},
		},
		{
			ID: "uart", Name: "UART 串口输出", Badge: "UART", Chip: "STM32F103C8T6",
			Description: "USART1 115200 初始化，主循环每秒打印一次心跳字符串。",
			Build: func() *Project {
				p := NewProject("uart-heartbeat", "STM32F103C8T6")
				main := p.Main()
				init := p.AddBlock(main, "uart.init", 100, 110)
				init.Label = "串口初始化"
				init.Params["instance"] = "USART1"
				init.Params["baud"] = "115200"
				init.Params["tx"] = "PA9"
				init.Params["rx"] = "PA10"
				sendBoot := p.AddBlock(main, "uart.send", 360, 110)
				sendBoot.Label = "上电提示"
				sendBoot.Params["instance"] = "USART1"
				sendBoot.Params["data"] = "TileMCU UART ready\r\n"
				loop := p.AddBlock(main, "flow.loop", 620, 110)
				loop.Params["condition"] = "1"
				sendTick := p.AddBlock(main, "uart.send", 900, 60)
				sendTick.Label = "发送心跳"
				sendTick.Params["instance"] = "USART1"
				sendTick.Params["data"] = "tick\r\n"
				delay := p.AddBlock(main, "flow.delay", 900, 200)
				delay.Params["ms"] = "1000"
				p.AddEdge(main, init.ID, "out", sendBoot.ID, "in")
				p.AddEdge(main, sendBoot.ID, "out", loop.ID, "in")
				p.AddEdge(main, loop.ID, "body", sendTick.ID, "in")
				p.AddEdge(main, sendTick.ID, "out", delay.ID, "in")
				p.AutoLayout(main)
				return p
			},
		},
		{
			ID: "i2c", Name: "I2C 读取传感器", Badge: "I2C", Chip: "STM32F103C8T6",
			Description: "I2C1 初始化（PB6/PB7），循环读取 0x3C 地址 0x00 寄存器并延时。",
			Build: func() *Project {
				p := NewProject("i2c-sensor", "STM32F103C8T6")
				main := p.Main()
				init := p.AddBlock(main, "i2c.init", 100, 110)
				init.Params["instance"] = "I2C1"
				init.Params["speed"] = "100000"
				init.Params["scl"] = "PB6"
				init.Params["sda"] = "PB7"
				loop := p.AddBlock(main, "flow.loop", 360, 110)
				loop.Params["condition"] = "1"
				read := p.AddBlock(main, "i2c.read", 630, 60)
				read.Label = "读取传感器寄存器"
				read.Params["instance"] = "I2C1"
				read.Params["address"] = "0x3C"
				read.Params["reg"] = "0x00"
				read.Params["variable"] = "sensor_value"
				delay := p.AddBlock(main, "flow.delay", 630, 200)
				delay.Params["ms"] = "100"
				p.AddEdge(main, init.ID, "out", loop.ID, "in")
				p.AddEdge(main, loop.ID, "body", read.ID, "in")
				p.AddEdge(main, read.ID, "out", delay.ID, "in")
				p.AutoLayout(main)
				return p
			},
		},
		{
			ID: "spi", Name: "SPI 字节收发", Badge: "SPI", Chip: "STM32F103C8T6",
			Description: "SPI1 初始化（PA5/PA6/PA7/PA4），主循环交换 0xA5 并保存返回值。",
			Build: func() *Project {
				p := NewProject("spi-loopback", "STM32F103C8T6")
				main := p.Main()
				init := p.AddBlock(main, "spi.init", 100, 110)
				init.Params["instance"] = "SPI1"
				init.Params["sck"] = "PA5"
				init.Params["mosi"] = "PA7"
				init.Params["miso"] = "PA6"
				init.Params["cs"] = "PA4"
				loop := p.AddBlock(main, "flow.loop", 360, 110)
				loop.Params["condition"] = "1"
				xfer := p.AddBlock(main, "spi.transfer", 630, 60)
				xfer.Params["instance"] = "SPI1"
				xfer.Params["tx_byte"] = "0xA5"
				xfer.Params["variable"] = "spi_rx"
				delay := p.AddBlock(main, "flow.delay", 630, 200)
				delay.Params["ms"] = "50"
				p.AddEdge(main, init.ID, "out", loop.ID, "in")
				p.AddEdge(main, loop.ID, "body", xfer.ID, "in")
				p.AddEdge(main, xfer.ID, "out", delay.ID, "in")
				p.AutoLayout(main)
				return p
			},
		},
		{
			ID: "adc", Name: "ADC 周期采样", Badge: "ADC", Chip: "STM32F103C8T6",
			Description: "上电先采样一次 ADC1 通道 0，再在主循环里持续采样并延时。",
			Build: func() *Project {
				p := NewProject("adc-sampling", "STM32F103C8T6")
				main := p.Main()
				first := p.AddBlock(main, "adc.read", 100, 110)
				first.Label = "上电采样"
				first.Params["instance"] = "ADC1"
				first.Params["channel"] = "0"
				first.Params["variable"] = "adc_value"
				loop := p.AddBlock(main, "flow.loop", 370, 110)
				loop.Params["condition"] = "1"
				sample := p.AddBlock(main, "adc.read", 640, 60)
				sample.Params["instance"] = "ADC1"
				sample.Params["channel"] = "0"
				sample.Params["variable"] = "adc_value"
				delay := p.AddBlock(main, "flow.delay", 640, 200)
				delay.Params["ms"] = "10"
				p.AddEdge(main, first.ID, "out", loop.ID, "in")
				p.AddEdge(main, loop.ID, "body", sample.ID, "in")
				p.AddEdge(main, sample.ID, "out", delay.ID, "in")
				p.AutoLayout(main)
				return p
			},
		},
		{
			ID: "lora", Name: "LoRa 点对点收发", Badge: "Ra-01", Chip: "STM32F103C8T6",
			Description: "初始化 Ra-01（SPI1）与调试串口，循环接收 LoRa 数据并回发心跳。",
			Build: func() *Project {
				p := NewProject("lora-pingpong", "STM32F103C8T6")
				main := p.Main()
				loraInit := p.AddBlock(main, "module.init", 100, 100)
				loraInit.Params["module"] = "Ra-01"
				loraInit.Params["spi"] = "SPI1"
				loraInit.Params["cs"] = "PA4"
				loraInit.Params["irq"] = "PB0"
				loraInit.Params["rst_n"] = "PB1"
				uartInit := p.AddBlock(main, "uart.init", 390, 100)
				uartInit.Params["instance"] = "USART1"
				uartInit.Params["baud"] = "115200"
				loop := p.AddBlock(main, "flow.loop", 650, 100)
				loop.Params["condition"] = "1"
				recv := p.AddBlock(main, "module.recv", 940, 40)
				recv.Params["module"] = "Ra-01"
				recv.Params["variable"] = "lora_rx_len"
				send := p.AddBlock(main, "module.send", 940, 145)
				send.Params["module"] = "Ra-01"
				send.Params["data"] = "pong"
				delay := p.AddBlock(main, "flow.delay", 940, 245)
				delay.Params["ms"] = "200"
				p.AddEdge(main, loraInit.ID, "out", uartInit.ID, "in")
				p.AddEdge(main, uartInit.ID, "out", loop.ID, "in")
				p.AddEdge(main, loop.ID, "body", recv.ID, "in")
				p.AddEdge(main, recv.ID, "out", send.ID, "in")
				p.AddEdge(main, send.ID, "out", delay.ID, "in")
				p.AutoLayout(main)
				return p
			},
		},
		{
			ID: "uwb", Name: "UWB 周期测距", Badge: "BU03", Chip: "STM32F103C8T6",
			Description: "初始化 BU03 UWB 模块（USART1），主循环触发测距并将距离写入 distance_mm。",
			Build: func() *Project {
				p := NewProject("uwb-ranging", "STM32F103C8T6")
				main := p.Main()
				init := p.AddBlock(main, "module.init", 100, 110)
				init.Params["module"] = "BU03"
				init.Params["uart"] = "USART1"
				loop := p.AddBlock(main, "flow.loop", 380, 110)
				loop.Params["condition"] = "1"
				rangeBlk := p.AddBlock(main, "uwb.range", 650, 60)
				rangeBlk.Params["module"] = "BU03"
				rangeBlk.Params["variable"] = "distance_mm"
				delay := p.AddBlock(main, "flow.delay", 650, 200)
				delay.Params["ms"] = "200"
				p.AddEdge(main, init.ID, "out", loop.ID, "in")
				p.AddEdge(main, loop.ID, "body", rangeBlk.ID, "in")
				p.AddEdge(main, rangeBlk.ID, "out", delay.ID, "in")
				p.AutoLayout(main)
				return p
			},
		},
	}
}

// TemplateByID looks up a built-in template.
func TemplateByID(id string) *ProjectTemplate {
	all := ListProjectTemplates()
	for i := range all {
		if strings.EqualFold(all[i].ID, id) {
			t := all[i]
			return &t
		}
	}
	return nil
}
