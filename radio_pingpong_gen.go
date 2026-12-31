//go:build !js

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type radioPingPongSpec struct {
	Module string
	Chip   string
	Family string // "2.4G" 或 "RF433"
	CS     string
	IRQ    string
	RST    string
	CE     string
	Busy   string
	Band   string
}

// RadioPingPongSpecs returns the four nRF24-compatible 2.4GHz modules and the
// two PAN3120 RF433 modules, all on STM32F103C8T6 / SPI1.
func RadioPingPongSpecs() []radioPingPongSpec {
	return []radioPingPongSpec{
		{"BK2425", "BK2425", "2.4G", "PA4", "PB0", "-", "PA11", "-", "2440MHz 2Mbps 0dBm CH40 32B CRC16"},
		{"CI24R1", "CI24R1", "2.4G", "PA4", "PB0", "-", "PA11", "-", "2440MHz 2Mbps 0dBm CH40 32B CRC16"},
		{"NRF24L01P", "nRF24L01+", "2.4G", "PA4", "PB0", "-", "PA11", "-", "2440MHz 2Mbps 0dBm CH40 32B CRC16"},
		{"SI24R1", "SI24R1", "2.4G", "PA4", "PB0", "-", "PA11", "-", "2440MHz 2Mbps 0dBm CH40 32B CRC16"},
		{"Ai-SG01", "PAN3120", "RF433", "PA4", "PB1", "PB0", "-", "-", "490.3MHz 2FSK 50kbps ±25kHz 20dBm"},
		{"Ai-SG01-P", "PAN3120", "RF433", "PA4", "PB1", "PB14", "-", "-", "490.3MHz 2FSK 50kbps ±25kHz 芯片侧-5dBm（DCDC 0402，外置GC1131放大）"},
	}
}

func buildRadioPingPongProject(s radioPingPongSpec, master bool) *Project {
	base := strings.ReplaceAll(s.Module, "-", "_")
	name := base + "_PingPong"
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
	initParams := map[string]string{
		"module": s.Module, "spi": "SPI1", "sck": "PA5", "mosi": "PA7", "miso": "PA6",
		"cs": s.CS, "irq": s.IRQ,
	}
	if s.Family == "2.4G" {
		initParams["ce"] = s.CE
	} else {
		initParams["rst_n"] = s.RST
		initParams["busy"] = s.Busy
		if s.Module == "Ai-SG01-P" {
			initParams["cps"] = pan3120GcCpsDefault
			initParams["csd"] = pan3120GcCsdDefault
		}
	}
	init := add("module.init", s.Module+" 初始化（SPI1）", initParams)
	banner := add("uart.send", "打印 PingPong 配置横幅", map[string]string{
		"instance": "USART1",
		"data": fmt.Sprintf("=== TileMCU %s PingPong [%s] | %s | %s ===\r\n",
			s.Module, roleLabel, s.Chip, s.Band),
	})
	loop := add("flow.loop", "PingPong 主循环", map[string]string{"condition": "1"})

	recv := add("module.recv", "轮询接收数据到 rx_len / radio_rx_msg", map[string]string{
		"module": s.Module, "variable": "rx_len", "data_var": "radio_rx_msg",
	})
	ifRX := add("flow.if", "本轮是否收到数据？", map[string]string{"condition": "rx_len > 0"})
	ifPing := add("flow.if", "收到 PING？", map[string]string{"condition": `strcmp(radio_rx_msg, "PING") == 0`})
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

	ifPong := add("flow.if", "收到 PONG？", map[string]string{"condition": `strcmp(radio_rx_msg, "PONG") == 0`})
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
	slaveQuietPong := add("flow.delay", "从机继续监听（2ms 轮询间隔）", map[string]string{"ms": "2"})
	unknown := add("uart.send", "打印未知数据包", map[string]string{
		"instance": "USART1", "data": "RX unknown packet, ignored\r\n",
	})

	ifMasterTimeout := add("flow.if", "接收超时/空闲后主机才发 PING", map[string]string{"condition": "is_master"})
	paceTimeout := add("flow.delay", "主机 300ms 节拍", map[string]string{"ms": "300"})
	sendPingTimeout := add("module.send", "主机发送 PING（空闲触发）", map[string]string{"module": s.Module, "data": "PING"})
	txIncTimeout := add("flow.add", "PING 发送计数 +1（空闲）", map[string]string{"variable": "tx_count", "op": "+=", "value": "1"})
	logPingTimeout := add("uart.send", "打印空闲后发送 PING", map[string]string{
		"instance": "USART1", "data": "RX idle -> TX PING\r\n",
	})
	slaveQuiet := add("flow.delay", "从机空闲轮询等待（2ms）", map[string]string{"ms": "2"})

	link(uart, "out", init, "in")
	link(init, "out", banner, "in")
	link(banner, "out", loop, "in")
	link(loop, "body", recv, "in")
	link(recv, "out", ifRX, "in")

	// rx_len > 0
	link(ifRX, "true", ifPing, "in")
	link(ifPing, "true", rxIncPing, "in")
	link(rxIncPing, "out", ifMasterPing, "in")
	link(ifMasterPing, "true", demote, "in")
	link(ifMasterPing, "false", logPing, "in")
	link(ifMasterPing, "next", logPing, "in")
	link(logPing, "out", turnaround, "in")
	link(turnaround, "out", sendPong, "in")
	link(sendPong, "out", logPongSent, "in")

	link(ifPing, "false", ifPong, "in")
	link(ifPong, "true", rxIncPong, "in")
	link(rxIncPong, "out", logPongGot, "in")
	link(logPongGot, "out", ifMasterPong, "in")
	link(ifMasterPong, "true", pace, "in")
	link(pace, "out", sendPing, "in")
	link(sendPing, "out", txIncPong, "in")
	link(txIncPong, "out", logPingSent, "in")
	link(ifMasterPong, "false", slaveQuietPong, "in")
	link(ifPong, "false", unknown, "in")

	// rx_len == 0
	link(ifRX, "false", ifMasterTimeout, "in")
	link(ifMasterTimeout, "true", paceTimeout, "in")
	link(paceTimeout, "out", sendPingTimeout, "in")
	link(sendPingTimeout, "out", txIncTimeout, "in")
	link(txIncTimeout, "out", logPingTimeout, "in")
	link(ifMasterTimeout, "false", slaveQuiet, "in")

	p.AutoLayout(main)
	return p
}

func GenerateRadioPingPongProjects(outDir string) ([]string, error) {
	abs, err := filepath.Abs(outDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	specs := RadioPingPongSpecs()
	var made []string
	for _, s := range specs {
		dir := filepath.Join(abs, s.Module)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return made, err
		}
		pMaster := buildRadioPingPongProject(s, true)
		if err := SaveProjectFileDirect(filepath.Join(dir, s.Module+"_PingPong.tilemcu"), pMaster); err != nil {
			return made, fmt.Errorf("%s 保存 Master 工程失败: %w", s.Module, err)
		}
		if _, err := ExportProject(pMaster, filepath.Join(dir, "Keil")); err != nil {
			return made, fmt.Errorf("%s 导出 Master Keil 失败: %w", s.Module, err)
		}
		pSlave := buildRadioPingPongProject(s, false)
		if err := SaveProjectFileDirect(filepath.Join(dir, s.Module+"_PingPong_Slave.tilemcu"), pSlave); err != nil {
			return made, fmt.Errorf("%s 保存 Slave 工程失败: %w", s.Module, err)
		}
		if _, err := ExportProject(pSlave, filepath.Join(dir, "Keil_Slave")); err != nil {
			return made, fmt.Errorf("%s 导出 Slave Keil 失败: %w", s.Module, err)
		}
		made = append(made, dir)
	}
	if err := writeRadioPingPongIndex(abs, specs); err != nil {
		return made, err
	}
	return made, nil
}

func writeRadioPingPongIndex(outDir string, specs []radioPingPongSpec) error {
	var b strings.Builder
	b.WriteString("# 2.4G（BK2425/CI24R1/NRF24L01P/SI24R1）与 RF433（Ai-SG01/Ai-SG01-P）STM32F103C8T6 PingPong 互通测试用例\n\n")
	b.WriteString("全部工程均由 TileMCU 原生积木模型生成（`.tilemcu` 可继续在 TileMCU 中打开编辑），**未导入厂商 C 源码，也未使用 `code.custom` C 语言块**。\n\n")
	b.WriteString("## 统一空中参数\n\n")
	b.WriteString("| 频段组 | 模组 | 射频芯片 | 频率/调制 | 速率/带宽 | 地址/同步字 | 载荷 | CRC |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|\n")
	b.WriteString("| 2.4G | BK2425、CI24R1、NRF24L01P、SI24R1 | nRF24L01+ 兼容 | 2440 MHz（CH40） | 2 Mbps / 0 dBm | 5 字节地址 `0A 01 07 0E 01`，pipe0 自动应答 15 次重发 | 固定 32 字节，明文 `PING`/`PONG`，尾部补 0 | CRC16 |\n")
	b.WriteString("| RF433 | Ai-SG01、Ai-SG01-P | PAN3120 | 490.3 MHz 2FSK，±25 kHz | 50 kbps / 20 dBm（LDO 0402）；Ai-SG01-P 芯片侧 -5 dBm（DCDC 0402，经 GC1131 放大） | Syncword `0x2DD42DD4`，Preamble 4/0101，无 Manchester/FEC/白化 | 可变包长（最大 64 字节）`PING`/`PONG` | CRC16（poly 0x90D9，seed 0，MSB first） |\n\n")
	b.WriteString("> 同组内任意模组可互通：2.4G 四款芯片寄存器体系兼容，RF433 两款均为 PAN3120（仅 nRST 引脚不同，Ai-SG01-P 额外带 GC1131 前端控制，默认 CPS=PB0/CSD=PB11，可在初始化积木中改到空闲引脚）。不同频段物理上不能互通。\n\n")
	b.WriteString("## 引脚对照（STM32F103C8T6）\n\n")
	b.WriteString("| 模组 | 芯片 | CS/CSN | IRQ | RST | CE/其他 |\n|---|---|---|---|---|---|\n")
	for _, s := range specs {
		extra := s.CE
		if s.Family == "RF433" {
			extra = "-"
			if s.Module == "Ai-SG01-P" {
				extra = "GC1131: CPS=PB0, CSD=PB11"
			}
		}
		b.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s | %s |\n", s.Module, s.Chip, s.CS, s.IRQ, s.RST, extra))
	}
	b.WriteString("\n公共引脚：SPI1 SCK=PA5、MISO=PA6、MOSI=PA7；USART1 TX=PA9、RX=PA10（115200-8-N-1）。\n\n")
	b.WriteString("## 目录结构\n\n```\n<模组>/\n  <模组>_PingPong.tilemcu          # Master 工程（is_master=true）\n  <模组>_PingPong_Slave.tilemcu    # Slave 工程（is_master=false）\n  Keil/                            # Master Keil MDK（AC6）工程\n  Keil_Slave/                      # Slave Keil MDK（AC6）工程\n```\n\n")
	b.WriteString("## 使用方法\n\n")
	b.WriteString("1. 在 TileMCU 打开 `.tilemcu` 可查看/修改积木；Master 主动发 `PING`，Slave 收到 `PING` 后回 `PONG`，串口 115200 打印 `RX PING -> reply PONG`、`TX PONG OK`、`RX PONG OK`、`TX PING OK`。\n")
	b.WriteString("2. Keil 打开 `Keil/MDK-ARM/<模组>_PingPong.uvprojx`（Master）或 `Keil_Slave/MDK-ARM/..._Slave.uvprojx`（Slave），已配置 STM32F1xx DFP、CPU DLL、ST-Link SWD 与 `STM32F10x_128.FLM`，直接 Build/Download。\n")
	b.WriteString("3. 2.4G 使用轮询接收（读 STATUS.RX_DR + R_RX_PAYLOAD），发送后自动切回 RX；CI24R1 生成代码自动发送 SELSPI 私有命令与 CE_ON/CE_OFF 控制 CE。RF433 使用命令 0x21 轮询 IRQ 状态并读 FIFO，发送后自动恢复 RX；Ai-SG01-P 自动按收发切换 GC1131。\n")
	return os.WriteFile(filepath.Join(outDir, "README.md"), []byte(b.String()), 0o644)
}

func runRadioPingPongGenerator(args []string) int {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "用法：tilemcu -gen-radio-pingpong <输出目录>")
		return 2
	}
	dirs, err := GenerateRadioPingPongProjects(args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "生成失败："+err.Error())
		return 1
	}
	fmt.Printf("已生成 %d 个 2.4G/RF433 PingPong 工程：%s\n", len(dirs), args[1])
	return 0
}
