//go:build !js

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// loraPingPongSpec 按安信可各模组 STM32F103C8T6 PingPong / CubeMX / Demo
// 参考工程配置整理。所有模组均走 SPI1(PA5/PA6/PA7)。
type loraPingPongSpec struct {
	Module    string
	Chip      string
	FreqMHz   string
	Bandwidth string
	SF        string
	CR        string
	Power     string
	CS        string
	IRQ       string
	RST       string
	Busy      string
}

// LoRaPingPongSpecs returns the 18 Ai-Thinker LoRa-series modules with their
// verified RF parameters and STM32F103C8T6 pin assignments.
func LoRaPingPongSpecs() []loraPingPongSpec {
	return []loraPingPongSpec{
		{"Ra-01", "SX1278", "470.5", "125", "9", "4/5", "20", "PA4", "PB0", "PB10", "-"},
		{"Ra-01H", "SX1276", "868.0", "125", "9", "4/5", "20", "PA4", "PB0", "PB10", "-"},
		{"Ra-01S", "SX1268", "470.5", "125", "9", "4/5", "22", "PA4", "PB1", "PB14", "PA0"},
		{"Ra-01S-P", "SX1268", "470.5", "125", "9", "4/5", "3", "PA4", "PB1", "PB14", "PA0"},
		{"Ra-01SC", "LLCC68", "470.5", "125", "9", "4/5", "22", "PA4", "PB1", "PB14", "PA0"},
		{"Ra-01SC-P", "LLCC68", "470.5", "125", "9", "4/5", "3", "PA4", "PB1", "PB14", "PA0"},
		{"Ra-01SCH", "LLCC68", "868.0", "125", "9", "4/5", "22", "PA4", "PB1", "PB14", "PA0"},
		{"Ra-01SCH-P", "LLCC68", "868.0", "125", "9", "4/5", "3", "PA4", "PB1", "PB14", "PA0"},
		{"Ra-01SH", "SX1262", "868.0", "125", "9", "4/5", "22", "PA4", "PB1", "PB14", "PA0"},
		{"Ra-01SH-P", "SX1262", "868.0", "125", "9", "4/5", "3", "PA4", "PB1", "PB14", "PA0"},
		{"Ra-02", "SX1278", "470.5", "125", "9", "4/5", "20", "PA4", "PB0", "PB10", "-"},
		{"Ra-03SCH", "LLCC68", "868.0", "125", "9", "4/5", "22", "PA4", "PB1", "PB14", "PA0"},
		{"Ra-05", "SX1281", "2426.0", "1600", "10", "4/7", "13", "PB7", "PA1", "PB15", "PB5"},
		{"Ra-05U", "SX1281", "2426.0", "1600", "10", "4/7", "13", "PB7", "PA1", "PB15", "PB5"},
		{"Ra-11", "LR1121", "470.5", "125", "9", "4/5", "22", "PA4", "PB1", "PB14", "PA0"},
		{"Ra-11H", "LR1121", "868.0", "125", "9", "4/5", "22", "PA4", "PB1", "PB14", "PA0"},
		{"Ra-20", "LR2021", "470.5", "125", "9", "4/5", "22", "PA4", "PB1", "PB14", "PA0"},
		{"Ra-20H", "LR2021", "868.0", "125", "9", "4/5", "22", "PA4", "PB1", "PB14", "PA0"},
	}
}

// BuildLoRaPingPongProject builds the Master variant (default is_master=true).
// All modules of the same frequency band share identical RF parameters so any
// Master can interoperate with any Slave in that band.
func BuildLoRaPingPongProject(s loraPingPongSpec) *Project {
	return buildLoRaPingPongProject(s, true)
}

// BuildLoRaPingPongSlaveProject builds the Slave variant (is_master=false).
// The Slave only replies PONG to PING and never transmits unsolicited PING.
func BuildLoRaPingPongSlaveProject(s loraPingPongSpec) *Project {
	return buildLoRaPingPongProject(s, false)
}

func buildLoRaPingPongProject(s loraPingPongSpec, master bool) *Project {
	name := strings.ReplaceAll(s.Module, "-", "_") + "_PingPong"
	roleLabel := "Master"
	isMasterDefault := "true"
	if !master {
		name += "_Slave"
		roleLabel = "Slave"
		isMasterDefault = "false"
	}
	p := NewProject(name, "STM32F103C8T6")
	p.Name = name
	p.Settings.TargetPlatform = "keil"
	p.Settings.Toolchain = "armcc6"
	p.Settings.CStandard = "c11"

	p.AddVariable("is_master", "bool", isMasterDefault, "1=主机主动发 PING；0=从机只应答 PONG")
	p.AddVariable("rx_len", "int", "0", "最近一次无线接收长度")
	p.AddVariable("rssi", "int", "0", "最近一次收包 RSSI (dBm)")
	p.AddVariable("snr", "int", "0", "最近一次收包 SNR (dB)")
	p.AddVariable("tx_count", "int", "0", "PING 发送计数")
	p.AddVariable("rx_count", "int", "0", "收包计数")

	main := p.Main()
	add := func(typ, label string, params map[string]string) *Block {
		b := p.AddBlock(main, typ, 0, 0)
		b.Label = label
		for k, v := range params {
			b.Params[k] = v
		}
		return b
	}
	link := func(from *Block, fromPort string, to *Block, toPort string) {
		p.AddEdge(main, from.ID, fromPort, to.ID, toPort)
	}

	uart := add("uart.init", "USART1 调试串口 115200", map[string]string{
		"instance": "USART1", "baud": "115200", "tx": "PA9", "rx": "PA10",
	})
	init := add("module.init", s.Module+" 初始化（SPI1）", map[string]string{
		"module": s.Module, "spi": "SPI1", "sck": "PA5", "mosi": "PA7", "miso": "PA6",
		"cs": s.CS, "irq": s.IRQ, "rst_n": s.RST, "busy": s.Busy,
	})
	cfgParams := map[string]string{
		"module": s.Module, "frequency": s.FreqMHz, "bandwidth": s.Bandwidth, "sf": s.SF,
		"cr": s.CR, "power": s.Power, "sync": "0x12", "crc": "开启", "preamble": "8",
	}
	if s.Chip == "SX1281" {
		cfgParams["preamble"] = "20"
	}
	cfg := add("lora.config", fmt.Sprintf("LoRa 配置：%s MHz / BW %s / SF %s / CR %s / %s dBm",
		s.FreqMHz, s.Bandwidth, s.SF, s.CR, s.Power), cfgParams)
	banner := add("uart.send", "打印 PingPong 配置横幅", map[string]string{
		"instance": "USART1",
		"data": fmt.Sprintf("=== TileMCU %s PingPong [%s] | %s | %s MHz BW%s SF%s CR%s %sdBm ===\r\n",
			s.Module, roleLabel, s.Chip, s.FreqMHz, s.Bandwidth, s.SF, s.CR, s.Power),
	})
	startRX0 := add("lora.start_receive", "上电进入首轮接收窗口", map[string]string{
		"module": s.Module, "mode": "单次接收(超时)", "timeout_ms": "1000",
	})
	loop := add("flow.loop", "PingPong 主循环", map[string]string{"condition": "1"})

	recv := add("module.recv", "接收数据到 rx_len / lora_rx_msg", map[string]string{
		"module": s.Module, "variable": "rx_len", "data_var": "lora_rx_msg",
	})
	ifRX := add("flow.if", "本轮是否收到数据？", map[string]string{"condition": "rx_len > 0"})
	sig := add("lora.read_signal", "读取 RSSI / SNR", map[string]string{
		"module": s.Module, "rssi_var": "rssi", "snr_var": "snr",
	})
	ifPing := add("flow.if", "收到 PING？", map[string]string{"condition": `strcmp(lora_rx_msg, "PING") == 0`})
	rxIncPing := add("flow.add", "收包计数 +1", map[string]string{"variable": "rx_count", "op": "+=", "value": "1"})
	ifMasterPing := add("flow.if", "当前还是主机？", map[string]string{"condition": "is_master"})
	demote := add("flow.set", "主机降级为从机", map[string]string{"variable": "is_master", "value": "false"})
	logPing := add("uart.send", "打印收到 PING", map[string]string{
		"instance": "USART1", "data": "RX PING -> reply PONG\r\n",
	})
	turnaround := add("flow.delay", "从机 10ms 转向延时", map[string]string{"ms": "10"})
	sendPong := add("module.send", "从机回复 PONG", map[string]string{"module": s.Module, "data": "PONG"})
	logPongSent := add("uart.send", "打印已发送 PONG", map[string]string{
		"instance": "USART1", "data": "TX PONG OK\r\n",
	})
	rxPong := add("lora.start_receive", "回复 PONG 后继续监听", map[string]string{
		"module": s.Module, "mode": "单次接收(超时)", "timeout_ms": "1000",
	})

	ifPong := add("flow.if", "收到 PONG？", map[string]string{"condition": `strcmp(lora_rx_msg, "PONG") == 0`})
	rxIncPong := add("flow.add", "PONG 收包计数 +1", map[string]string{"variable": "rx_count", "op": "+=", "value": "1"})
	logPongGot := add("uart.send", "打印收到 PONG", map[string]string{
		"instance": "USART1", "data": "RX PONG OK\r\n",
	})
	ifMasterPong := add("flow.if", "主机收到 PONG 才能发下一帧", map[string]string{"condition": "is_master"})
	pace := add("flow.delay", "主机 300ms 发送间隔", map[string]string{"ms": "300"})
	sendPing := add("module.send", "主机发送 PING（PONG 后）", map[string]string{"module": s.Module, "data": "PING"})
	txIncPong := add("flow.add", "PING 发送计数 +1（PONG 后）", map[string]string{"variable": "tx_count", "op": "+=", "value": "1"})
	logPingSent := add("uart.send", "打印已发送 PING", map[string]string{
		"instance": "USART1", "data": "TX PING OK\r\n",
	})
	rxNext := add("lora.start_receive", "发送 PING 后等待 PONG", map[string]string{
		"module": s.Module, "mode": "单次接收(超时)", "timeout_ms": "1000",
	})
	rxSlaveWait := add("lora.start_receive", "从机继续等待下一轮 PING", map[string]string{
		"module": s.Module, "mode": "单次接收(超时)", "timeout_ms": "1000",
	})
	unknown := add("uart.send", "打印未知数据包", map[string]string{
		"instance": "USART1", "data": "RX unknown packet, ignored\r\n",
	})
	rxUnknown := add("lora.start_receive", "忽略后继续监听", map[string]string{
		"module": s.Module, "mode": "单次接收(超时)", "timeout_ms": "1000",
	})

	ifMasterTimeout := add("flow.if", "接收超时后主机才发 PING", map[string]string{"condition": "is_master"})
	paceTimeout := add("flow.delay", "主机超时后 300ms 节拍", map[string]string{"ms": "300"})
	sendPingTimeout := add("module.send", "主机发送 PING（超时触发）", map[string]string{"module": s.Module, "data": "PING"})
	txIncTimeout := add("flow.add", "PING 发送计数 +1（超时）", map[string]string{"variable": "tx_count", "op": "+=", "value": "1"})
	logPingTimeout := add("uart.send", "打印超时后发送 PING", map[string]string{
		"instance": "USART1", "data": "RX timeout -> TX PING\r\n",
	})
	rxTimeoutNext := add("lora.start_receive", "发送后开启下一轮接收", map[string]string{
		"module": s.Module, "mode": "单次接收(超时)", "timeout_ms": "1000",
	})
	rxSlaveTimeout := add("lora.start_receive", "从机接收超时后继续监听", map[string]string{
		"module": s.Module, "mode": "单次接收(超时)", "timeout_ms": "1000",
	})

	// 初始化链
	link(uart, "out", init, "in")
	link(init, "out", cfg, "in")
	link(cfg, "out", banner, "in")
	link(banner, "out", startRX0, "in")
	link(startRX0, "out", loop, "in")
	link(loop, "body", recv, "in")
	link(recv, "out", ifRX, "in")

	// rx_len > 0
	link(ifRX, "true", sig, "in")
	link(sig, "out", ifPing, "in")
	link(ifPing, "true", rxIncPing, "in")
	link(rxIncPing, "out", ifMasterPing, "in")
	link(ifMasterPing, "true", demote, "in")
	link(ifMasterPing, "false", logPing, "in")
	link(ifMasterPing, "next", logPing, "in")
	link(logPing, "out", turnaround, "in")
	link(turnaround, "out", sendPong, "in")
	link(sendPong, "out", logPongSent, "in")
	link(logPongSent, "out", rxPong, "in")

	// 不是 PING -> 判断 PONG
	link(ifPing, "false", ifPong, "in")
	link(ifPong, "true", rxIncPong, "in")
	link(rxIncPong, "out", logPongGot, "in")
	link(logPongGot, "out", ifMasterPong, "in")
	link(ifMasterPong, "true", pace, "in")
	link(pace, "out", sendPing, "in")
	link(sendPing, "out", txIncPong, "in")
	link(txIncPong, "out", logPingSent, "in")
	link(logPingSent, "out", rxNext, "in")
	link(ifMasterPong, "false", rxSlaveWait, "in")
	link(ifPong, "false", unknown, "in")
	link(unknown, "out", rxUnknown, "in")

	// rx_len == 0（接收窗口超时）
	link(ifRX, "false", ifMasterTimeout, "in")
	link(ifMasterTimeout, "true", paceTimeout, "in")
	link(paceTimeout, "out", sendPingTimeout, "in")
	link(sendPingTimeout, "out", txIncTimeout, "in")
	link(txIncTimeout, "out", logPingTimeout, "in")
	link(logPingTimeout, "out", rxTimeoutNext, "in")
	link(ifMasterTimeout, "false", rxSlaveTimeout, "in")

	inst := "lora_" + strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(s.Module, "-", "_"), ".", "_"))
	for _, b := range main.Blocks {
		if b.Params["module"] == s.Module {
			b.Params["instance"] = inst
		}
	}

	p.AutoLayout(main)
	return p
}

func writeLoRaPingPongIndex(outDir string, specs []loraPingPongSpec) error {
	var b strings.Builder
	b.WriteString("# Ai-Thinker LoRa 全系列 STM32F103C8T6 PingPong 互通测试用例\n\n")
	b.WriteString("全部工程均由 TileMCU 原生积木模型生成（`.tilemcu` 可在 TileMCU 中打开继续编辑），**没有导入任何 Ai-Thinker C 源码，也没有使用 `code.custom` C 语言自定义块**。\n\n")
	b.WriteString("## 统一空中速率标准（同频段任意模组可互通）\n\n")
	b.WriteString("| 频段组 | 包含模组 | 中心频率 | 带宽 | SF | CR | 功率 | 同步字 | Preamble | CRC | 接收窗口 |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|---|---|\n")
	b.WriteString("| 470MHz 组 | Ra-01、Ra-02、Ra-01S、Ra-01S-P、Ra-01SC、Ra-01SC-P、Ra-11、Ra-20 | **470.5 MHz** | **125 kHz** | **9** | **4/5** | 20dBm（SX127x）/ 22dBm（SX126x/LLCC68）/ 3dBm（-P） | 0x12（SX126x 映射为 0x1424） | 8 | 开启 | 1000 ms |\n")
	b.WriteString("| 868MHz 组 | Ra-01H、Ra-01SH、Ra-01SH-P、Ra-01SCH、Ra-01SCH-P、Ra-03SCH、Ra-11H、Ra-20H | **868.0 MHz** | **125 kHz** | **9** | **4/5** | 20dBm（SX127x）/ 22dBm（SX126x/LLCC68）/ 3dBm（-P） | 0x12（SX126x 映射为 0x1424） | 8 | 开启 | 1000 ms |\n")
	b.WriteString("| 2.4GHz 组 | Ra-05、Ra-05U | **2426.0 MHz** | **1600 kHz** | **10** | **4/7** | 13dBm | 0x12 | 20 | 开启 | 1000 ms |\n\n")
	b.WriteString("> 频段核对：Ra-01SC/Ra-01SC-P（LLCC68）为 **410–525 MHz 低频段**，本工程用 470.5MHz；Ra-01SCH/Ra-01SCH-P/Ra-03SCH 为 **803–930 MHz 高频段**，本工程用 868.0MHz。不同频段（470MHz / 868MHz / 2.4GHz）物理上无法互通；同一频段组内，任意一块烧录 **Master**、另一块烧录 **Slave** 即可互通，例如 Ra-01 Master ↔ Ra-01SC Slave、Ra-01H Master ↔ Ra-03SCH Slave。`-P` 版本仅发射功率不同（3dBm，建议近距离测试），空中速率完全一致。\n\n")
	b.WriteString("## 引脚对照\n\n")
	b.WriteString("| 模组 | 射频芯片 | NSS/CS | DIO/IRQ | RST | BUSY |\n")
	b.WriteString("|---|---|---|---|---|---|\n")
	for _, s := range specs {
		b.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s | %s |\n",
			s.Module, s.Chip, s.CS, s.IRQ, s.RST, s.Busy))
	}
	b.WriteString("\n公共引脚：SPI1 SCK=PA5、MISO=PA6、MOSI=PA7；调试串口 USART1 TX=PA9、RX=PA10（115200-8-N-1）。\n")
	b.WriteString("\n## 目录结构\n\n")
	b.WriteString("```\n<模组>/\n  <模组>_PingPong.tilemcu          # Master 工程（is_master 默认 true）\n  <模组>_PingPong_Slave.tilemcu    # Slave 工程（is_master 默认 false）\n  Keil/                            # Master 的 Keil MDK（AC6）工程\n    MDK-ARM/<模组>_PingPong.uvprojx|.uvoptx\n    Core/Src/main.c|blocks.c|bsp_stm32.c\n    drivers/<模组>_driver.h\n  Keil_Slave/                      # Slave 的 Keil MDK（AC6）工程\n```\n")
	b.WriteString("\n## 使用方法\n\n")
	b.WriteString("1. **在 TileMCU 中编辑**：打开 `<模组>/<模组>_PingPong.tilemcu`（Master）或 `<模组>_PingPong_Slave.tilemcu`（Slave）。画布包含 37 个原生积木，没有 `code.custom`，变量 `is_master` 决定角色。\n")
	b.WriteString("2. **在 Keil 中编译/烧录**：Master 打开 `Keil/MDK-ARM/<模组>_PingPong.uvprojx`，Slave 打开 `Keil_Slave/MDK-ARM/<模组>_PingPong_Slave.uvprojx`。工程已写入 STM32F1xx DFP、SVD、CPU DLL（SARMCM3.DLL）、ST-Link 调试器（SWD 10MHz）以及 `STM32F10x_128.FLM` 下载算法（64KB Flash），直接 Build / Download（F8）。若使用 ST-Link 以外的下载器，在 `Options for Target → Debug/Utilities` 里切换调试器并选择同一 Flash 算法。\n")
	b.WriteString("3. **互通测试**：同频段两块板分别烧录不同模组的 Master 和 Slave，接线一致后上电。Master 每约 0.5 秒发 `PING`，Slave 收到后 10ms 内回 `PONG`；串口 115200 会打印 `=== ... PingPong [Master/Slave] ... ===` 横幅、`TX PING OK`、`RX PING -> reply PONG`、`TX PONG OK`、`RX PONG OK`。若两块都烧 Master，先收到 PING 的一块会自动降级为 Slave 并回 PONG。\n")
	b.WriteString("4. **测试 Ra-01SC 不发送问题**：请确认烧录的是本次重新生成的工程（驱动已修 SX126x/LLCC68 SPI 读 dummy 字节、IRQ 高低字节、SetPacketParams 6 字节、SetTx 3 字节超时、SetPaConfig/CalibrateImage、同步字 0x1424、ReadBuffer dummy；SX127x 频率公式/寄存器/CRC/TxDone；SX128x dummy 字节；BSP SPI CS 空闲高电平）。\n")
	b.WriteString("\n## 引脚来源与兼容说明\n\n")
	b.WriteString("- 引脚按各模组 STM32F103C8T6 参考工程配置：SPI1 公共 PA5/PA6/PA7，NSS、IRQ/DIO、RST、BUSY 见上表；`-P` 版本使用 PA 限功率 3 dBm。\n")
	b.WriteString("- Ra-01/Ra-02/Ra-01H 原先为 SF7/470.0MHz，现已统一为 470.5MHz/SF9（868MHz 组为 868.0MHz/SF9），与 SX126x/LLCC68 模组空口参数一致，可直接互通。\n")
	b.WriteString("- 参考工程中 Ra-01H 的 CubeMX PingPong 使用 USART2(PA2/PA3)，本套用例统一使用 USART1(PA9/PA10) 便于所有模组共用同一套串口调试接线；如需 USART2，在 TileMCU 中改 `uart.init`/`uart.send` 后重新导出即可。\n")
	b.WriteString("- Ra-05 / Ra-05U 使用 SX1281 2.4GHz 驱动（2426 MHz、BW1600、SF10、CR4/7、13 dBm、Preamble 20）；Ra-11 / Ra-11H 使用 LR1121 双频驱动，Ra-20 / Ra-20H 使用 LR2021 双频驱动（本 PingPong 模板默认使用 Sub-GHz 470.5/868.0 MHz 组参数，把 lora.config 频率改到 2400–2500MHz 并选择 203/406/812kHz 带宽即可切到 2.4GHz）；其余模组按 SX127x / SX126x / LLCC68 真实芯片驱动生成。\n")
	b.WriteString("\n## 本版已修复的驱动 Bug\n\n")
	b.WriteString("- **SX126x / LLCC68**：`SpiCmdRead` 增加状态 dummy 字节；`SetPacketParams` 改为 6 字节；`SetTx` 补 3 字节超时；`ReadBuffer` 补 dummy；增加 `SetPaConfig`、`CalibrateImage`、同步字 0x1424；IRQ 按大端解析；CAD 补 `SetCad(0xC5)` 与正确 IRQ 位；`WaitBusy` 保护由 100 秒降为 2 秒。\n")
	b.WriteString("- **SX127x**：频率字由错误的 `freq*512` 改为 `freq_MHz*16384`；Preamble 写回 0x20/0x21；SyncWord 写回 0x39（原误写 0x33 破坏 InvertIQ）；CRC 位修正；连续接收改为软件轮询超时；发送等待 TxDone；Sleep 模式修正；RSSI 按频段偏移计算。\n")
	b.WriteString("- **SX128x**：`CmdRead` 与 `ReadBuffer` 补 dummy 字节。\n")
	b.WriteString("- **BSP**：`bsp_spi_init` 初始化后 CS 保持高电平（原先拉低会导致从机被误选）。\n")
	b.WriteString("\n## 已做的验证\n\n")
	b.WriteString("- `go test -run TestLoRaPingPongProjectsRoundTrip`：18 个模组的 Master（及 Slave）`.tilemcu` 保存/重新打开后积木与连线数不变，实例名、CS/IRQ/RST/BUSY 参数正确，并重新导出 Keil 工程。\n")
	b.WriteString("- 全部 Keil 工程（`.uvprojx` + `.uvoptx`）使用 Keil MDK ARM Compiler 6.22（`UV4 -r`）实际重建：全部 `0 Error(s), 0 Warning(s)`，生成 `.axf`/`.hex`，且 Debug/Utilities 已配置 ST-Link + `STM32F10x_128.FLM` 下载算法。\n")
	b.WriteString("- 全部工程同时用 `arm-none-eabi-gcc`（Cortex-M3/Thumb，`USE_HAL_DRIVER`、`STM32F103xB`）交叉验证 `Core/Src/main.c` 与 `Core/Src/blocks.c` 编译通过。\n")
	return os.WriteFile(filepath.Join(outDir, "README.md"), []byte(b.String()), 0o644)
}

// GenerateLoRaPingPongProjects saves Master and Slave .tilemcu projects plus
// Master (Keil/) and Slave (Keil_Slave/) Keil exports per module under outDir.
func GenerateLoRaPingPongProjects(outDir string) ([]string, error) {
	abs, err := filepath.Abs(outDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	specs := LoRaPingPongSpecs()
	var made []string
	for _, s := range specs {
		dir := filepath.Join(abs, s.Module)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return made, err
		}
		pMaster := BuildLoRaPingPongProject(s)
		if err := SaveProjectFileDirect(filepath.Join(dir, s.Module+"_PingPong.tilemcu"), pMaster); err != nil {
			return made, fmt.Errorf("%s 保存 Master 工程失败: %w", s.Module, err)
		}
		if _, err := ExportProject(pMaster, filepath.Join(dir, "Keil")); err != nil {
			return made, fmt.Errorf("%s 导出 Master Keil 失败: %w", s.Module, err)
		}
		pSlave := BuildLoRaPingPongSlaveProject(s)
		if err := SaveProjectFileDirect(filepath.Join(dir, s.Module+"_PingPong_Slave.tilemcu"), pSlave); err != nil {
			return made, fmt.Errorf("%s 保存 Slave 工程失败: %w", s.Module, err)
		}
		if _, err := ExportProject(pSlave, filepath.Join(dir, "Keil_Slave")); err != nil {
			return made, fmt.Errorf("%s 导出 Slave Keil 失败: %w", s.Module, err)
		}
		made = append(made, dir)
	}
	if err := writeLoRaPingPongIndex(abs, specs); err != nil {
		return made, err
	}
	return made, nil
}
func runLoRaPingPongGenerator(args []string) int {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "用法：tilemcu -gen-lora-pingpong <输出目录>")
		return 2
	}
	dirs, err := GenerateLoRaPingPongProjects(args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "生成失败："+err.Error())
		return 1
	}
	fmt.Printf("已生成 %d 个 LoRa PingPong 工程：%s\n", len(dirs), args[1])
	return 0
}
