package app

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// Model-specific block registry. Generic operation implementations live in
// blocks.go (blockDefIndex), while every module/component model gets its own
// concrete block types (model.<slug>.<op> / part.<family>.<model>.<op>).
const adcFilterOff = "关闭（原始单次）"

var adcFilterModeOptions = []string{
	adcFilterOff,
	"快速去极值（8次无延时）",
	"工业抗工频（16次×2ms 去极值 + EMA）",
}

func componentIsAnalogFamily(c ComponentSpec) bool {
	s := strings.ToUpper(c.Interface + " " + c.DefaultBus)
	return strings.Contains(s, "ADC") || strings.Contains(s, "模拟") || strings.Contains(s, "电化学") || strings.Contains(s, "ANALOG")
}

func adcFilterParams() []ParamDef {
	return []ParamDef{
		{Key: "filter_mode", Label: "抗干扰滤波", Kind: "select", Default: adcFilterOff, Options: adcFilterModeOptions, Help: "默认关闭保持旧工程完全兼容；高阻/缓变模拟传感器推荐“工业抗工频”，实时采样可选“快速去极值”。"},
		{Key: "filter_alpha", Label: "平滑系数 α（EMA）", Kind: "text", Default: "0.20", Placeholder: "0.20", Help: "仅“工业抗工频”启用 EMA 时生效，范围 0.05~1.0，推荐 0.20~0.25；越小越平滑但响应越慢。"},
	}
}

var (
	modelBlockOnce        sync.Once
	modelBlockMu          sync.Mutex
	modelBlockIndex       = map[string]*BlockDef{}
	modelBlockList        []*BlockDef
	moduleBlocksByName    = map[string][]*BlockDef{}
	familyBlocksByID      = map[string][]*BlockDef{}
	familyModelBlockIndex = map[string]map[string][]*BlockDef{}
	moduleBlocksBuilt     = map[string]bool{}
	familyBlocksBuilt     = map[string]bool{}
)

type modelOpSpec struct {
	Key         string // unique suffix within a model
	OpType      string // base operation type in blockDefIndex
	Suffix      string // readable suffix appended after model name
	Description string
	ParamPatch  map[string]string // default overrides
	DropParams  []string          // base params omitted (e.g. instance)
}

func asciiModelSlug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r == '+' {
			b.WriteString("p")
		} else if r == '-' || r == '_' || r == '.' || r == ' ' || r == '/' {
			b.WriteByte('_')
		} else if r > unicode.MaxASCII {
			// keep non-ASCII model names deterministic via hash below
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" || !containsASCIIAlnum(out) {
		h := fnv.New32a()
		_, _ = h.Write([]byte(s))
		return fmt.Sprintf("m%08x", h.Sum32())
	}
	return out
}

func containsASCIIAlnum(s string) bool {
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return true
		}
	}
	return false
}

func clonePorts(in []PortDef) []PortDef {
	if len(in) == 0 {
		return []PortDef{}
	}
	out := make([]PortDef, len(in))
	copy(out, in)
	return out
}

func cloneParams(in []ParamDef) []ParamDef {
	out := make([]ParamDef, len(in))
	for i, p := range in {
		p.Options = append([]string(nil), p.Options...)
		out[i] = p
	}
	return out
}

func ensureModelBlocks() {
	modelBlockOnce.Do(buildModelBlocks)
}

func modelBlockByType(t string) *BlockDef {
	if !strings.HasPrefix(t, "model.") && !strings.HasPrefix(t, "part.") {
		return nil
	}
	ensureModelBlocks()
	return modelBlockIndex[t]
}

// blockBaseType maps a model-specific block type back to the shared operation
// type so codegen, summaries and reverse tools can reuse one implementation.
func blockBaseType(t string) string {
	if !strings.HasPrefix(t, "model.") && !strings.HasPrefix(t, "part.") {
		return t
	}
	if d := modelBlockByType(t); d != nil && d.OpType != "" {
		return d.OpType
	}
	return t
}

// expandModelBlock returns an effective copy with Type=OpType and pinned model
// params for codegen. Non-model blocks are returned unchanged.
func expandModelBlock(b *Block) *Block {
	if b == nil {
		return nil
	}
	def := modelBlockByType(b.Type)
	if def == nil {
		return b
	}
	cp := *b
	cp.Type = def.OpType
	cp.Params = map[string]string{}
	for k, v := range b.Params {
		cp.Params[k] = v
	}
	if def.ModelKind == "module" && def.ModelName != "" {
		cp.Params["module"] = def.ModelName
	}
	if def.ModelKind == "component" {
		cp.Params["component"] = def.FamilyID
		cp.Params["model"] = def.ModelName
	}
	return &cp
}

func moduleOpSpecs(m ModuleSpec) []modelOpSpec {
	// 大多数模块有 10~16 个操作，按典型规模预分配可避免每个模块多次扩容复制。
	ops := make([]modelOpSpec, 0, 16)
	add := func(key, opType, suffix, desc string, patch map[string]string) {
		ops = append(ops, modelOpSpec{Key: key, OpType: opType, Suffix: suffix, Description: desc, ParamPatch: patch})
	}
	switch m.Category {
	case "lora":
		add("lora.config", "lora.config", "LoRa 参数配置", "通过 SPI 寄存器配置频率、带宽、扩频因子、编码率、功率、同步字、CRC 和前导码", nil)
		add("lora.start_receive", "lora.start_receive", "LoRa 进入接收", "配置并进入连续/单次超时接收，收到数据触发回调", nil)
		add("module.send", "module.send", "LoRa 发送", "通过 SPI FIFO 发送 LoRa 数据包", nil)
		add("module.recv", "module.recv", "LoRa 接收", "检查 DIO0/中断标志并通过 SPI 读取 FIFO 数据", nil)
		add("lora.sleep", "lora.sleep", "LoRa 休眠/待机", "切换 SX127x/SX126x 休眠或待机模式", nil)
		add("lora.read_signal", "lora.read_signal", "读取 RSSI/SNR", "读取最近一次收包信号强度与信噪比", nil)
		add("lora.cad", "lora.cad", "LoRa 信道活动检测 (CAD)", "低功耗周期检测 LoRa 前导码/信道活动，用于无线唤醒（1=检测到活动）", nil)
		add("lora.mesh_init", "lora.mesh_init", "LoRa Mesh 组网初始化", "在任意 SPI LoRa 模组上启用多跳 Mesh 协议（节点号、TTL、自动中继）", nil)
		add("lora.mesh_send", "lora.mesh_send", "LoRa Mesh 发送数据", "向指定节点或广播发送 Mesh 数据，可选 ACK 应答", nil)
		add("lora.mesh_poll", "lora.mesh_poll", "LoRa Mesh 轮询接收 / 中继", "轮询接收并自动去重、ACK 应答和多跳中继", nil)
		add("lora.mesh_read", "lora.mesh_read", "LoRa Mesh 读取状态", "读取 Mesh 节点状态、来源、跳数、RSSI 与统计计数", nil)
		add("module.on_receive", "module.on_receive", "监听消息（接收回调）", "注册 DIO0/IRQ 引脚中断，收到 LoRa 包时执行回调子程序", nil)
		add("module.on_irq", "module.on_irq", "中断事件回调", "注册模块 IRQ 中断事件回调子程序", nil)
		add("lorawan.config", "lorawan.config", "LoRaWAN 参数配置", "配置区域、OTAA/ABP、DevEUI、JoinEUI、AppKey、DevAddr 与数据速率", nil)
		add("lorawan.join", "lorawan.join", "LoRaWAN 入网", "通过本型号射频通道发起 OTAA 入网/ABP 就绪", nil)
		add("lorawan.send", "lorawan.send", "LoRaWAN 发送上行", "封装 LoRaWAN 上行帧并通过 SPI 射频发送", nil)
		add("lorawan.recv", "lorawan.recv", "LoRaWAN 接收下行", "通过 SPI 接收 LoRaWAN 下行帧", nil)
	case "lora_uart":
		add("lora.config", "lora.config", "LoRa 参数配置", "通过 UART AT 指令配置频率、SF、带宽、编码率、功率、同步字、CRC、前导码", nil)
		add("lora.start_receive", "lora.start_receive", "LoRa 进入接收", "发送 AT+RX 让模块进入接收监听", nil)
		add("module.send", "module.send", "LoRa 发送", "通过 UART 发送 LoRa 数据", nil)
		add("module.recv", "module.recv", "LoRa 接收", "从 UART 读取模块接收到的数据", nil)
		add("module.command", "module.command", "AT 指令", "向本型号发送任意 AT 配置/查询指令", map[string]string{"command": "AT"})
		add("lora.sleep", "lora.sleep", "LoRa 休眠/待机", "发送 AT+SLEEP / AT+STANDBY 切换低功耗状态", nil)
		add("lora.read_signal", "lora.read_signal", "读取 RSSI/SNR", "发送 AT+RSSI? 解析信号强度与信噪比", nil)
		add("module.on_receive", "module.on_receive", "监听消息（接收回调）", "注册 UART 接收中断，串口收到数据时执行回调子程序", nil)
		add("module.on_irq", "module.on_irq", "中断事件回调", "注册模块接收/事件中断回调子程序", nil)
	case "lorawan":
		add("lorawan.config", "lorawan.config", "LoRaWAN 参数配置", "通过 AT 指令配置 DevEUI/AppEUI/AppKey/DevAddr/ADR/激活方式（Ra-08 为 +CJOINMODE/+CDEVEUI 等，Ra-09 为 AT+DEUI 冒号格式 + AT+BAND）", nil)
		add("lorawan.join", "lorawan.join", "LoRaWAN 入网", "Ra-08 发送 AT+CJOIN 等待 +CJOIN:OK/FAIL；Ra-09 发送 AT+JOIN=<0|1> 等待 +EVT:JOINED/JOIN FAILED", nil)
		add("lorawan.send", "lorawan.send", "LoRaWAN 发送上行", "Ra-08 发送 AT+DTRX=confirm,1,len,hex；Ra-09 发送 AT+SEND=port:ack:hex", nil)
		add("lorawan.recv", "lorawan.recv", "LoRaWAN 接收下行", "Ra-08 查询 AT+DRX? 解析 +DRX:<len>,<hex>；Ra-09 解析 UART +EVT:<port>:<len>:<hex> 下行 URC", nil)
		add("lora.config", "lora.config", "LoRa 物理层配置", "发送 AT 指令配置信道、SF、带宽、功率等 LoRa 参数", nil)
		add("module.command", "module.command", "AT 指令", "向本型号发送任意 AT 指令", map[string]string{"command": "AT"})
		add("module.send", "module.send", "串口发送", "通过 UART 直接发送字符串", nil)
		add("module.recv", "module.recv", "串口接收", "从 UART 读取返回数据", nil)
		add("module.on_receive", "module.on_receive", "监听消息（接收回调）", "注册 UART 接收中断，串口收到数据时执行回调子程序", nil)
		add("module.on_irq", "module.on_irq", "中断事件回调", "注册模块事件中断回调子程序", nil)
	case "wifi":
		add("at.command", "at.command", "AT 指令收发", "通过本型号 UART 发送 AT 指令并等待响应", map[string]string{"command": "AT", "expect": "OK"})
		add("at.wifi_join", "at.wifi_join", "连接 WiFi 热点", "发送 AT+CWMODE/AT+CWJAP 连接 WiFi 热点", nil)
		add("at.tcp_connect", "at.tcp_connect", "建立 TCP 连接", "发送 AT+CIPSTART 建立 TCP 连接", nil)
		add("at.tcp_send", "at.tcp_send", "发送 TCP 数据", "通过 AT+CIPSEND 发送 TCP 数据", nil)
		add("at.mqtt_publish", "at.mqtt_publish", "MQTT 发布消息", "通过 AT+MQTTPUB 发布 MQTT 消息", nil)
		add("at.http_request", "at.http_request", "AT HTTP 发起请求（非阻塞）", "Ai-M61/ESP AT：发送 AT+HTTPCLIENTLINE 后立即返回，GET/POST 参数可拼在 path 中", nil)
		add("at.http_poll", "at.http_poll", "AT HTTP 轮询接收（JSON）", "非阻塞按行接收 HTTP JSON 响应并等待 OK/ERROR，0=等待 1=成功 -1=失败", nil)
		add("module.send", "module.send", "串口发送", "直接通过 UART 发送文本", nil)
		add("module.recv", "module.recv", "串口接收", "从 UART 读取接收数据", nil)
		add("at.on_urc", "at.on_urc", "监听 URC / 收到消息", "注册串口接收中断监听 +IPD/+RECV 等 URC 并执行回调", nil)
		add("module.on_irq", "module.on_irq", "中断事件回调", "注册模块中断/串口事件回调子程序", nil)
	case "nbiot", "cat1", "gsm":
		add("at.attach", "at.command", "注网注册", "发送 AT+CGATT=1 附着网络（可按模组改为 AT+CFUN=1）", map[string]string{"command": "AT+CGATT=1", "expect": "OK"})
		add("at.sim", "at.command", "检查 SIM 卡", "发送 AT+CPIN? 检查 SIM 卡就绪状态", map[string]string{"command": "AT+CPIN?", "expect": "READY"})
		add("at.signal", "at.command", "读取信号质量", "发送 AT+CSQ 查询 CSQ 信号质量", map[string]string{"command": "AT+CSQ", "expect": "OK"})
		add("at.command", "at.command", "AT 指令收发", "通过本型号 UART 发送任意 AT 指令并等待响应", map[string]string{"command": "AT", "expect": "OK"})
		add("at.tcp_connect", "at.tcp_connect", "建立 TCP 连接", "发送 AT+CIPSTART 建立 TCP 连接", nil)
		add("at.tcp_send", "at.tcp_send", "发送 TCP 数据", "通过 AT+CIPSEND 发送数据", nil)
		add("at.mqtt_publish", "at.mqtt_publish", "MQTT 发布消息", "通过 AT+MQTTPUB 发布 MQTT 消息", nil)
		add("at.http_request", "at.http_request", "AT HTTP 发起请求（非阻塞）", "Ai-M61/ESP AT：发送 AT+HTTPCLIENTLINE 后立即返回，GET/POST 参数可拼在 path 中", nil)
		add("at.http_poll", "at.http_poll", "AT HTTP 轮询接收（JSON）", "非阻塞按行接收 HTTP JSON 响应并等待 OK/ERROR，0=等待 1=成功 -1=失败", nil)
		add("module.send", "module.send", "串口发送", "直接通过 UART 发送文本", nil)
		add("module.recv", "module.recv", "串口接收", "从 UART 读取接收数据", nil)
		add("at.on_urc", "at.on_urc", "监听 URC / 收到消息", "注册串口接收中断监听 +RECEIVE/+IPD 等 URC 并执行回调", nil)
		add("module.on_irq", "module.on_irq", "中断事件回调", "注册模块中断/串口事件回调子程序", nil)
	case "ble":
		add("at.command", "at.command", "AT 指令收发", "发送蓝牙配置 AT 指令（名称、波特率、主从模式等）", map[string]string{"command": "AT", "expect": "OK"})
		add("module.send", "module.send", "串口发送", "通过 UART 发送蓝牙透传数据", nil)
		add("module.recv", "module.recv", "串口接收", "从 UART 读取蓝牙接收数据", nil)
		add("module.on_receive", "module.on_receive", "监听消息（接收回调）", "注册串口接收中断，收到蓝牙数据时执行回调子程序", nil)
		add("module.on_irq", "module.on_irq", "中断事件回调", "注册模块事件中断回调子程序", nil)
	case "gnss":
		add("module.recv", "module.recv", "接收 NMEA 数据", "从 UART 读取 NMEA-0183 语句（GGA/RMC 等）", nil)
		add("module.command", "module.command", "发送配置指令", "向 GNSS 模组发送 PMTK/UBX 等配置指令", map[string]string{"command": "$PMTK220,1000*1F\r\n"})
		add("module.on_receive", "module.on_receive", "监听定位数据（接收回调）", "注册串口接收中断，收到 NMEA 数据时执行回调子程序", nil)
		add("module.on_irq", "module.on_irq", "中断事件回调", "注册模块事件中断回调子程序", nil)
	case "rf433":
		add("module.command", "module.command", "AT 指令", "向本型号发送 AT 配置指令", map[string]string{"command": "AT"})
		add("module.send", "module.send", "发送数据", "通过 UART 发送 RF433 数据", nil)
		add("module.recv", "module.recv", "接收数据", "从 UART 读取接收数据", nil)
		add("module.on_receive", "module.on_receive", "监听消息（接收回调）", "注册串口接收中断，收到数据时执行回调子程序", nil)
		add("module.on_irq", "module.on_irq", "中断事件回调", "注册模块事件中断回调子程序", nil)
	case "uwb":
		add("uwb.range", "uwb.range", "UWB 测距", "发送 AT+RANGE 触发一次 UWB 测距并返回距离", nil)
		add("module.command", "module.command", "AT 指令", "向本型号发送 AT 配置指令", map[string]string{"command": "AT"})
		add("module.send", "module.send", "发送数据", "通过 UART 发送 UWB 数据", nil)
		add("module.recv", "module.recv", "接收数据", "从 UART 读取接收数据", nil)
		add("module.on_receive", "module.on_receive", "监听消息（接收回调）", "注册串口接收中断，收到数据时执行回调子程序", nil)
		add("module.on_irq", "module.on_irq", "中断事件回调", "注册模块事件中断回调子程序", nil)
	case "g24":
		add("module.command", "module.command", "寄存器配置指令", "发送 CH=76 / PWR=7 / PW=32 或数据内容，经 SPI 写寄存器", map[string]string{"command": "CH=76"})
		add("module.send", "module.send", "2.4G 发送", "通过 SPI W_TX_PAYLOAD 发送数据", nil)
		add("module.recv", "module.recv", "2.4G 接收", "通过 SPI R_RX_PAYLOAD 读取接收数据", nil)
		add("module.on_receive", "module.on_receive", "监听消息（接收回调）", "注册 IRQ 引脚中断，收到数据时执行回调子程序", nil)
		add("module.on_irq", "module.on_irq", "中断事件回调", "注册模块 IRQ 中断事件回调子程序", nil)
	case "sub1g", "nfc_rfid":
		// 射频/Sub-1GHz 与 RFID 模组：SPI 走通用 SPI 透传，UART 走通用 AT；
		// 两者都提供 指令/发送/接收，不暴露 MQTT/UART 专属的高层 AT 积木。
		add("module.command", "module.command", "指令 / 配置", "向本型号下发配置指令（SPI 为原始命令帧，UART 为 AT 指令）", map[string]string{"command": "AT"})
		add("module.send", "module.send", "发送数据", "通过本型号接口发送数据（SPI 原始帧或 UART 串口）", nil)
		add("module.recv", "module.recv", "接收数据", "通过本型号接口接收数据", nil)
	}
	add("module.sleep", "module.sleep", "低功耗睡眠", "进入轻睡眠/省电模式（按型号生成 AT 休眠指令或射频寄存器休眠）", nil)
	add("module.deep_sleep", "module.deep_sleep", "深度睡眠", "进入深度睡眠/掉电省电模式（可配置时长）", map[string]string{"duration_ms": "60000"})
	add("module.wake", "module.wake", "唤醒", "从睡眠/深度睡眠唤醒并恢复模组通信", nil)
	return ops
}

func moduleInitDef(m ModuleSpec) *BlockDef {
	base := blockDefIndex["module.init"]
	def := &BlockDef{
		Type: "model." + strings.ToLower(m.Slug) + ".init", Name: m.Name + " 初始化",
		Category:    CatPeripheral,
		Description: fmt.Sprintf("%s 型号专属初始化：%s · %s · %s。%s", m.Name, m.Vendor, m.Chip, m.Interface, ModuleCapabilitySummary(m.Category)),
		Inputs:      clonePorts(base.Inputs), Outputs: clonePorts(base.Outputs),
		CodeTemplate: "{prefix}_Init(...);", OpType: "module.init", ModelKind: "module",
		ModelName: m.Name, ModelVendor: m.Vendor, FamilyID: m.Category, FamilyName: m.CategoryName, FamilyIface: m.Interface,
		ModelIndex: 1,
	}
	params := make([]ParamDef, 0, 24)
	params = append(params, ParamDef{Key: "module", Label: "模块型号（已固定）", Kind: "module", Default: m.Name, Locked: true})
	if m.Profile == "lr1121" || m.Profile == "lr2021" {
		for i := range params {
			switch params[i].Key {
			case "irq":
				params[i].Default = "PB1"
			case "rst_n":
				params[i].Default = "PB14"
			}
		}
		params = append(params, pinParam("busy", "BUSY 忙状态引脚", "PA0"))
	}
	if m.Interface == "SPI" {
		params = append(params,
			ParamDef{Key: "spi", Label: "SPI 实例", Kind: "select", Dynamic: "spi", Default: "SPI1"},
			pinParam("cs", "CS 片选引脚", "PA4"),
			pinParam("irq", "IRQ 中断引脚", "PB0"),
		)
		if m.Category == "g24" {
			params = append(params, pinParam("ce", "CE 使能引脚", "PB2"))
		} else {
			params = append(params, pinParam("rst_n", "RST/NRESET 复位引脚", "PB1"))
		}
		params = append(params,
			pinParam("sck", "SCK 时钟引脚", "PA5"),
			pinParam("mosi", "MOSI 主机输出", "PA7"),
			pinParam("miso", "MISO 主机输入", "PA6"),
		)
	} else {
		baud := "115200"
		if m.Category == "lora_uart" || m.Category == "lorawan" || m.Category == "ble" || m.Category == "gnss" {
			baud = "9600"
		} else if m.Category == "rf433" || m.Category == "uwb" {
			baud = "115200"
		}
		params = append(params,
			ParamDef{Key: "uart", Label: "UART 实例", Kind: "select", Dynamic: "uart", Default: "USART2"},
			ParamDef{Key: "baud", Label: "串口波特率", Kind: "select", Default: baud, Options: []string{"9600", "19200", "38400", "57600", "115200", "230400", "460800", "921600"}},
			pinParam("tx", "TX 发送引脚", "PA9"),
			pinParam("rx", "RX 接收引脚", "PA10"),
		)
	}
	if m.Profile == "pan3120" {
		// PAN3120 模组实物接线：CS=PA4、IRQ=PB1；Ai-SG01 nRST=PB0，
		// Ai-SG01-P nRST=PB14，并额外带 GC1131 前端控制 CPS=PB0 / CSD=PB11。
		// 默认值与实物一致，避免模块一拖入就与 CPS 或其它外设默认引脚冲突。
		isP := isPan3120PModule(&m)
		for i := range params {
			switch params[i].Key {
			case "irq":
				params[i].Default = "PB1"
			case "rst_n":
				if isP {
					params[i].Default = "PB14"
				} else {
					params[i].Default = "PB0"
				}
			}
		}
		if isP {
			params = append(params,
				pinParam("cps", "GC1131 CPS 控制引脚", pan3120GcCpsDefault),
				pinParam("csd", "GC1131 CSD 使能引脚（勿与 I2C/OLED 等复用）", pan3120GcCsdDefault),
			)
		}
	}
	// Optional user overrides for the two pieces of metadata that the gap
	// catalog leaves empty for ~620 modules (pure modules / isolated power /
	// displays). Empty means "use the catalog value"; when the catalog value is
	// also empty the field is still editable so the user can add real info.
	chipPH, freqPH := buildModuleInitPlaceholders(&m)
	params = append(params,
		ParamDef{Key: "chip_model", Label: "模组芯片型号（可选，留空按目录）", Kind: "text", Default: "", Placeholder: chipPH, Help: "当目录芯片为空时由用户填写实际芯片型号，会写入生成代码注释与导出报告；目录已有芯片时留空即用目录值。"},
		ParamDef{Key: "work_freq", Label: "工作频段/频率（可选，留空按目录）", Kind: "text", Default: "", Placeholder: freqPH, Help: "当目录频段为空时由用户填写实际工作频段，会写入生成代码注释与导出报告（LoRa 会解析 MHz 传入 LoraConfig）；目录已有频段时留空即用目录值。"},
	)
	def.Params = params
	return def
}

func moduleOpDef(m ModuleSpec, op modelOpSpec) *BlockDef {
	base := blockDefIndex[op.OpType]
	if base == nil {
		return nil
	}
	def := &BlockDef{
		Type: "model." + strings.ToLower(m.Slug) + "." + op.Key,
		Name: m.Name + " " + op.Suffix, Category: CatPeripheral,
		Description: m.Name + " 型号专属积木：" + op.Description + "。" + m.Summary,
		Inputs:      clonePorts(base.Inputs), Outputs: clonePorts(base.Outputs),
		CodeTemplate: base.CodeTemplate, OpType: op.OpType, ModelKind: "module",
		ModelName: m.Name, ModelVendor: m.Vendor, FamilyID: m.Category, FamilyName: m.CategoryName, FamilyIface: m.Interface,
		ModelIndex: 2,
	}
	params := make([]ParamDef, 0, len(base.Params)+1)
	params = append(params, ParamDef{Key: "module", Label: "模块型号（已固定）", Kind: "module", Default: m.Name, Locked: true})
	for _, pd := range base.Params {
		if pd.Key == "module" || pd.Key == "instance" {
			continue
		}
		dropped := false
		for _, k := range op.DropParams {
			if k == pd.Key {
				dropped = true
				break
			}
		}
		if dropped {
			continue
		}
		if op.ParamPatch != nil {
			if v, ok := op.ParamPatch[pd.Key]; ok {
				pd.Default = v
			}
		}
		params = append(params, pd)
	}
	// Ensure patched defaults exist even if the base op doesn't declare them.
	if op.ParamPatch != nil {
		for k, v := range op.ParamPatch {
			found := false
			for _, pd := range params {
				if pd.Key == k {
					found = true
					break
				}
			}
			if !found {
				params = append(params, ParamDef{Key: k, Label: k, Kind: "text", Default: v})
			}
		}
	}
	def.Params = params
	return def
}

var componentModelSeparatorReplacer = strings.NewReplacer("、", " / ", "\n", " / ", "，", " / ", ",", " / ")

func componentModelList(c ComponentSpec) []string {
	raw := componentModelSeparatorReplacer.Replace(c.Models)
	seen := map[string]bool{}
	out := []string{}
	for _, part := range strings.Split(raw, "/") {
		p := strings.TrimSpace(part)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

type compOpSpec struct {
	Key     string
	OpType  string
	Suffix  string
	Channel string
	Value   string
}

func componentReadOps(c ComponentSpec) []compOpSpec {
	switch c.ID {
	case "dht", "th_i2c":
		return []compOpSpec{{"read_temp", "component.read", "读取温度", "temperature", ""}, {"read_humidity", "component.read", "读取湿度", "humidity", ""}, {"read_heat_index", "component.read", "读取体感温度", "heat_index", ""}}
	case "ds18b20", "thermocouple", "ir_temp", "ntc":
		return []compOpSpec{{"read_temp", "component.read", "读取温度", "temperature", ""}, {"read_raw", "component.read", "读取原始 ADC/US", "raw", ""}}
	case "env_pressure":
		return []compOpSpec{{"read_pressure", "component.read", "读取气压", "pressure", ""}, {"read_temp", "component.read", "读取温度", "temperature", ""}, {"read_humidity", "component.read", "读取湿度", "humidity", ""}, {"read_altitude", "component.read", "读取海拔", "altitude", ""}}
	case "env_multi":
		return []compOpSpec{{"read_temp", "component.read", "读取温度", "temperature", ""}, {"read_humidity", "component.read", "读取湿度", "humidity", ""}, {"read_pressure", "component.read", "读取气压", "pressure", ""}, {"read_light", "component.read", "读取光照", "light", ""}, {"read_co2", "component.read", "读取 CO2", "co2", ""}, {"read_tvoc", "component.read", "读取 TVOC", "tvoc", ""}, {"read_aqi", "component.read", "读取空气质量", "aqi", ""}}
	case "co2_i2c":
		return []compOpSpec{{"read_co2", "component.read", "读取 CO2", "co2", ""}, {"read_tvoc", "component.read", "读取 TVOC", "tvoc", ""}}
	case "co2_uart":
		return []compOpSpec{{"read_co2", "component.read", "读取 CO2", "co2", ""}}
	case "mq_gas":
		return []compOpSpec{{"read_ppm", "component.read", "读取气体浓度", "ppm", ""}, {"read_voltage", "component.read", "读取电压", "voltage", ""}, {"read_raw", "component.read", "读取原始 ADC", "raw", ""}, {"read_alarm", "component.read", "读取报警状态", "alarm", ""}}
	case "dust_uart":
		return []compOpSpec{{"read_pm25", "component.read", "读取 PM2.5", "pm25", ""}, {"read_pm10", "component.read", "读取 PM10", "pm10", ""}, {"read_pm1", "component.read", "读取 PM1.0", "pm1", ""}}
	case "dust_adc":
		return []compOpSpec{{"read_dust", "component.read", "读取粉尘浓度", "value", ""}, {"read_raw", "component.read", "读取原始 ADC", "raw", ""}}
	case "light_i2c", "light_adc":
		return []compOpSpec{{"read_lux", "component.read", "读取光照", "lux", ""}, {"read_raw", "component.read", "读取原始值", "raw", ""}}
	case "photo_lm393":
		return []compOpSpec{{"read_lux", "component.read", "读取光照强度", "lux", ""}, {"read_light", "component.read", "读取光照百分比", "light", ""}, {"read_raw", "component.read", "读取原始 ADC", "raw", ""}, {"read_state", "component.read", "读取 DO 数字输出", "state", ""}, {"read_alarm", "component.read", "读取越限报警", "alarm", ""}}
	case "ir_obstacle":
		return []compOpSpec{{"read_state", "component.read", "读取避障状态", "state", ""}, {"read_raw", "component.read", "读取反射强度 ADC", "raw", ""}, {"read_distance", "component.read", "读取接近距离", "distance", ""}, {"read_alarm", "component.read", "读取报警状态", "alarm", ""}}
	case "ir_slot":
		return []compOpSpec{{"read_state", "component.read", "读取遮挡状态", "state", ""}, {"read_count", "component.read", "读取脉冲计数", "count", ""}, {"read_rpm", "component.read", "读取转速 RPM", "rpm", ""}, {"read_speed", "component.read", "读取线速度", "speed", ""}}
	case "pir":
		return []compOpSpec{{"read_motion", "component.read", "读取人体感应", "motion", ""}}
	case "ultrasonic":
		return []compOpSpec{{"measure_distance", "component.read", "测量距离 cm", "distance", ""}, {"measure_distance_mm", "component.read", "测量距离 mm", "distance_mm", ""}, {"read_pulse", "component.read", "读取回波脉宽 us", "pulse_us", ""}}
	case "tof":
		return []compOpSpec{{"measure_distance", "component.read", "测量距离", "distance", ""}, {"read_signal", "component.read", "读取信号强度", "signal", ""}}
	case "imu":
		return []compOpSpec{{"read_accel", "component.read", "读取三轴加速度", "accel", ""}, {"read_gyro", "component.read", "读取三轴角速度", "gyro", ""}, {"read_accel_x", "component.read", "读取 X 轴加速度", "accel_x", ""}, {"read_accel_y", "component.read", "读取 Y 轴加速度", "accel_y", ""}, {"read_accel_z", "component.read", "读取 Z 轴加速度", "accel_z", ""}, {"read_gyro_x", "component.read", "读取 X 轴角速度", "gyro_x", ""}, {"read_gyro_y", "component.read", "读取 Y 轴角速度", "gyro_y", ""}, {"read_gyro_z", "component.read", "读取 Z 轴角速度", "gyro_z", ""}, {"read_temp", "component.read", "读取温度", "temperature", ""}, {"read_pitch", "component.read", "读取俯仰角 Pitch", "pitch", ""}, {"read_roll", "component.read", "读取横滚角 Roll", "roll", ""}}
	case "touch":
		return []compOpSpec{{"read_touch", "component.read", "读取触摸状态", "state", ""}}
	case "input_hid":
		return []compOpSpec{{"read_value", "component.read", "读取按键/编码值", "value", ""}, {"read_encoder_count", "component.read", "读取编码器计数", "encoder_count", ""}, {"read_encoder_dir", "component.read", "读取编码器方向", "encoder_dir", ""}, {"read_button", "component.read", "读取按键状态", "button", ""}}
	case "ir":
		return []compOpSpec{{"read_ir", "component.read", "读取红外编码", "code", ""}}
	case "soil":
		return []compOpSpec{{"read_humidity", "component.read", "读取土壤/水位", "humidity", ""}, {"read_moisture", "component.read", "读取土壤含水量", "moisture", ""}, {"read_temp", "component.read", "读取土壤温度", "temperature", ""}, {"read_ec", "component.read", "读取土壤 EC", "ec", ""}, {"read_ph", "component.read", "读取土壤 pH", "ph", ""}, {"read_npk", "component.read", "读取氮磷钾 NPK", "npk", ""}, {"read_conductivity", "component.read", "读取盐分电导率", "conductivity", ""}, {"read_raw", "component.read", "读取原始 ADC", "raw", ""}}
	case "ph":
		return []compOpSpec{{"read_ph", "component.read", "读取 pH 值", "ph", ""}, {"read_voltage", "component.read", "读取电极电压", "voltage", ""}, {"read_raw", "component.read", "读取原始 ADC", "raw", ""}, {"read_state", "component.read", "读取 pH 报警状态", "state", ""}}
	case "tds":
		return []compOpSpec{{"read_tds", "component.read", "读取 TDS ppm", "tds", ""}, {"read_ec", "component.read", "读取电导率 EC", "ec", ""}, {"read_voltage", "component.read", "读取电压", "voltage", ""}, {"read_raw", "component.read", "读取原始 ADC", "raw", ""}, {"read_temp", "component.read", "读取补偿温度", "temperature", ""}}
	case "turbidity":
		return []compOpSpec{{"read_turbidity", "component.read", "读取浊度百分比", "turbidity", ""}, {"read_ntu", "component.read", "读取 NTU", "ntu", ""}, {"read_voltage", "component.read", "读取电压", "voltage", ""}, {"read_raw", "component.read", "读取原始 ADC", "raw", ""}}
	case "liquid_level":
		return []compOpSpec{{"read_level", "component.read", "读取液位高度", "level", ""}, {"read_percent", "component.read", "读取液位百分比", "percent", ""}, {"read_state", "component.read", "读取开关状态", "state", ""}, {"read_leak", "component.read", "读取漏水报警", "leak", ""}, {"read_distance", "component.read", "读取超声液位距离", "distance", ""}, {"read_raw", "component.read", "读取原始 ADC", "raw", ""}}
	case "water_flow":
		return []compOpSpec{{"read_flow", "component.read", "读取瞬时流量", "flow", ""}, {"read_total", "component.read", "读取累计流量", "total", ""}, {"read_pulses", "component.read", "读取脉冲计数", "pulses", ""}}
	case "rain":
		return []compOpSpec{{"read_rain", "component.read", "读取雨量强度", "rain", ""}, {"read_raw", "component.read", "读取原始 ADC", "raw", ""}, {"read_state", "component.read", "读取 DO 数字状态", "state", ""}}
	case "flame":
		return []compOpSpec{{"read_flame", "component.read", "读取火焰强度", "flame", ""}, {"read_raw", "component.read", "读取原始 ADC", "raw", ""}, {"read_state", "component.read", "读取火焰报警", "state", ""}}
	case "sound":
		return []compOpSpec{{"read_sound", "component.read", "读取声音强度", "sound", ""}, {"read_raw", "component.read", "读取原始 ADC", "raw", ""}, {"read_state", "component.read", "读取声音触发", "state", ""}}
	case "vibration":
		return []compOpSpec{{"read_state", "component.read", "读取震动状态", "state", ""}, {"read_count", "component.read", "读取震动次数", "count", ""}}
	case "tilt":
		return []compOpSpec{{"read_state", "component.read", "读取倾斜状态", "state", ""}}
	case "color":
		return []compOpSpec{{"read_rgb", "component.read", "读取 RGB 颜色", "rgb", ""}, {"read_color_temp", "component.read", "读取色温", "color_temp", ""}, {"read_lux", "component.read", "读取光照", "lux", ""}, {"read_proximity", "component.read", "读取接近距离", "proximity", ""}}
	case "dissolved_oxygen":
		return []compOpSpec{{"read_do", "component.read", "读取溶解氧", "do", ""}, {"read_voltage", "component.read", "读取电压", "voltage", ""}, {"read_temp", "component.read", "读取温度", "temperature", ""}}
	case "orp":
		return []compOpSpec{{"read_orp", "component.read", "读取 ORP mV", "orp", ""}, {"read_voltage", "component.read", "读取电压", "voltage", ""}, {"read_raw", "component.read", "读取原始 ADC", "raw", ""}}
	case "power_i2c":
		return []compOpSpec{{"read_voltage", "component.read", "读取电压", "voltage", ""}, {"read_current", "component.read", "读取电流", "current", ""}, {"read_power", "component.read", "读取功率", "power", ""}}
	case "weight":
		return []compOpSpec{{"read_weight", "component.read", "读取重量", "weight", ""}, {"read_raw", "component.read", "读取原始值", "raw", ""}}
	case "biomed":
		return []compOpSpec{{"read_hr", "component.read", "读取心率", "heart_rate", ""}, {"read_spo2", "component.read", "读取血氧", "spo2", ""}}
	case "rfid":
		return []compOpSpec{{"read_uid", "component.read", "读取卡片 UID", "uid", ""}, {"read_block", "component.read", "读取扇区数据", "block", ""}, {"read_state", "component.read", "读取寻卡状态", "state", ""}}
	case "fingerprint":
		return []compOpSpec{{"read_id", "component.read", "读取指纹模板 ID", "fingerprint_id", ""}, {"read_match", "component.read", "读取比对结果", "match", ""}, {"read_state", "component.read", "读取模块状态", "state", ""}}
	case "spi_flash":
		return []compOpSpec{{"read_id", "component.read", "读取 JEDEC ID", "id", ""}, {"read_status", "component.read", "读取状态寄存器", "status", ""}}
	case "temp_digital":
		return []compOpSpec{{"read_temp", "component.read", "读取温度", "temperature", ""}, {"read_humidity", "component.read", "读取湿度", "humidity", ""}, {"read_heat_index", "component.read", "读取体感/露点", "heat_index", ""}, {"read_raw", "component.read", "读取原始值", "raw", ""}}
	case "temp_industrial":
		return []compOpSpec{{"read_temp", "component.read", "读取温度", "temperature", ""}, {"read_voltage", "component.read", "读取变送器电压/电流", "voltage", ""}, {"read_raw", "component.read", "读取原始 ADC/热电势", "raw", ""}, {"read_state", "component.read", "读取断偶/报警状态", "state", ""}}
	case "gas_electrochem":
		return []compOpSpec{{"read_ppm", "component.read", "读取气体浓度 ppm", "ppm", ""}, {"read_voltage", "component.read", "读取传感器电压", "voltage", ""}, {"read_raw", "component.read", "读取原始 ADC/串口值", "raw", ""}, {"read_state", "component.read", "读取报警状态", "state", ""}, {"read_temp", "component.read", "读取温度补偿", "temperature", ""}, {"read_humidity", "component.read", "读取湿度补偿", "humidity", ""}}
	case "weather":
		return []compOpSpec{{"read_wind_speed", "component.read", "读取风速", "wind_speed", ""}, {"read_wind_dir", "component.read", "读取风向", "wind_dir", ""}, {"read_rain", "component.read", "读取雨量/降雨强度", "rain", ""}, {"read_radiation", "component.read", "读取太阳辐射", "radiation", ""}, {"read_par", "component.read", "读取光合有效辐射 PAR", "par", ""}, {"read_uv", "component.read", "读取紫外线强度", "uv", ""}, {"read_temp", "component.read", "读取温度", "temperature", ""}, {"read_humidity", "component.read", "读取湿度", "humidity", ""}, {"read_pressure", "component.read", "读取气压", "pressure", ""}, {"read_raw", "component.read", "读取原始 ADC", "raw", ""}}
	case "photoelectric":
		return []compOpSpec{{"read_state", "component.read", "读取开关状态", "state", ""}, {"read_count", "component.read", "读取脉冲/遮挡计数", "count", ""}, {"read_raw", "component.read", "读取模拟量/接收强度", "raw", ""}, {"read_code", "component.read", "读取红外编码", "code", ""}, {"read_alarm", "component.read", "读取火焰/遮挡报警", "alarm", ""}}
	case "proximity":
		return []compOpSpec{{"read_state", "component.read", "读取接近/到位状态", "state", ""}, {"read_distance", "component.read", "读取接近距离", "distance", ""}, {"read_raw", "component.read", "读取原始 ADC", "raw", ""}, {"read_alarm", "component.read", "读取报警状态", "alarm", ""}}
	case "radar":
		return []compOpSpec{{"read_motion", "component.read", "读取运动/存在状态", "motion", ""}, {"read_distance", "component.read", "读取目标距离", "distance", ""}, {"read_speed", "component.read", "读取目标速度", "speed", ""}, {"read_breath", "component.read", "读取呼吸率", "breath", ""}, {"read_heart", "component.read", "读取心率", "heart_rate", ""}, {"read_raw", "component.read", "读取原始数据", "raw", ""}}
	case "camera":
		return []compOpSpec{{"read_result", "component.read", "读取识别结果", "result", ""}, {"read_width", "component.read", "读取图像宽度", "width", ""}, {"read_height", "component.read", "读取图像高度", "height", ""}, {"read_id", "component.read", "读取模块 ID/状态", "id", ""}, {"read_raw", "component.read", "读取原始像素/寄存器", "raw", ""}}
	case "encoder":
		return []compOpSpec{{"read_count", "component.read", "读取编码器计数", "encoder_count", ""}, {"read_dir", "component.read", "读取方向", "encoder_dir", ""}, {"read_angle", "component.read", "读取角度", "angle", ""}, {"read_distance", "component.read", "读取位移/行程", "distance", ""}, {"read_state", "component.read", "读取限位开关状态", "state", ""}, {"read_raw", "component.read", "读取原始值", "raw", ""}}
	case "pressure_industrial":
		return []compOpSpec{{"read_pressure", "component.read", "读取压力", "pressure", ""}, {"read_level", "component.read", "读取液位/水位", "level", ""}, {"read_flow", "component.read", "读取瞬时流量", "flow", ""}, {"read_total", "component.read", "读取累计流量", "total", ""}, {"read_percent", "component.read", "读取液位百分比", "percent", ""}, {"read_voltage", "component.read", "读取变送器电压/电流", "voltage", ""}, {"read_state", "component.read", "读取开关/报警状态", "state", ""}, {"read_raw", "component.read", "读取原始 ADC", "raw", ""}}
	case "board_dht":
		return []compOpSpec{{"read_temp", "component.read", "读取温度", "temperature", ""}, {"read_humidity", "component.read", "读取湿度", "humidity", ""}, {"read_heat_index", "component.read", "读取体感温度", "heat_index", ""}}
	case "board_opamp":
		return []compOpSpec{{"read_voltage", "component.read", "读取模拟电压", "voltage", ""}, {"read_raw", "component.read", "读取原始 ADC", "raw", ""}, {"read_state", "component.read", "读取比较器状态", "state", ""}}
	case "board_logic":
		return []compOpSpec{{"read_state", "component.read", "读取端口状态", "state", ""}, {"read_value", "component.read", "读取输出锁存", "value", ""}, {"read_input", "component.read", "读取输入通道", "input", ""}}
	case "board_adc_dac":
		return []compOpSpec{{"read_voltage", "component.read", "读取转换电压", "voltage", ""}, {"read_raw", "component.read", "读取原始码值", "raw", ""}, {"read_channel", "component.read", "读取通道值", "channel", ""}, {"read_id", "component.read", "读取芯片 ID", "id", ""}}
	case "board_interface_spi":
		return []compOpSpec{{"read_status", "component.read", "读取接口状态", "status", ""}, {"read_id", "component.read", "读取芯片 ID", "id", ""}, {"read_data", "component.read", "读取接收数据", "data", ""}}
	case "board_interface_uart":
		return []compOpSpec{{"read_data", "component.read", "读取接收字节", "data", ""}, {"read_count", "component.read", "读取接收长度", "count", ""}, {"read_state", "component.read", "读取接口状态", "state", ""}}
	case "board_display_driver":
		return []compOpSpec{{"read_brightness", "component.read", "读取亮度", "brightness", ""}, {"read_key", "component.read", "读取按键键值", "key", ""}, {"read_status", "component.read", "读取驱动状态", "state", ""}}
	case "board_env_sensor":
		return []compOpSpec{{"read_temp", "component.read", "读取温度", "temperature", ""}, {"read_humidity", "component.read", "读取湿度", "humidity", ""}, {"read_pressure", "component.read", "读取气压", "pressure", ""}, {"read_altitude", "component.read", "读取海拔", "altitude", ""}, {"read_co2", "component.read", "读取 CO2", "co2", ""}, {"read_tvoc", "component.read", "读取 TVOC/气体", "tvoc", ""}, {"read_raw", "component.read", "读取原始值", "raw", ""}}
	}
	if c.CanRead {
		return []compOpSpec{{"read_value", "component.read", "读取数值", "value", ""}}
	}
	return nil
}

func componentWriteOps(c ComponentSpec) []compOpSpec {
	switch c.ID {
	case "relay", "led":
		return []compOpSpec{{"write_switch", "component.write", "控制开关", "on_off", "1"}}
	case "buzzer":
		return []compOpSpec{
			{"write_switch", "component.write", "开关蜂鸣器", "on_off", "1"},
			{"write_beep", "component.write", "鸣叫指定毫秒", "beep", "200"},
			{"write_tone", "component.write", "按频率鸣叫（频率:毫秒）", "tone", "2000:200"},
		}
	case "servo":
		return []compOpSpec{{"write_angle", "component.write", "设置角度", "angle", "90"}, {"write_pulse", "component.write", "设置脉宽 us", "pulse_us", "1500"}, {"write_release", "component.write", "释放舵机力矩", "release", "1"}}
	case "stepper":
		return []compOpSpec{
			{"write_steps", "component.write", "设置步数（负值反转）", "steps", "200"},
			{"write_speed", "component.write", "设置速度（步/秒）", "speed", "500"},
			{"write_release", "component.write", "释放线圈 / 停止", "release", "1"},
		}
	case "motor":
		return []compOpSpec{{"write_speed", "component.write", "设置速度", "speed", "50"}, {"write_forward", "component.write", "正转", "forward", "50"}, {"write_reverse", "component.write", "反转", "reverse", "50"}, {"write_brake", "component.write", "刹车", "brake", "1"}, {"write_stop", "component.write", "停止", "stop", "1"}}
	case "oled":
		return []compOpSpec{
			{"write_text", "component.write", "显示文本", "text", "Hello TileMCU"},
			{"write_clear", "component.write", "清屏", "clear", "1"},
			{"write_brightness", "component.write", "设置亮度", "brightness", "100"},
			{"write_power", "component.write", "显示开关", "on_off", "1"},
			{"write_invert", "component.write", "反色显示", "invert", "1"},
		}
	case "lcd_char", "tft":
		return []compOpSpec{{"write_text", "component.write", "显示文本", "text", "Hello TileMCU"}, {"write_clear", "component.write", "清屏", "clear", "1"}, {"write_brightness", "component.write", "设置背光亮度", "brightness", "100"}}
	case "sevenseg":
		return []compOpSpec{{"write_number", "component.write", "显示数字", "number", "1234"}, {"write_hex", "component.write", "显示十六进制", "hex", "1A2B"}, {"write_brightness", "component.write", "设置亮度", "brightness", "7"}, {"write_blank", "component.write", "消隐 / 关闭", "blank", "1"}}
	case "pwm_led":
		return []compOpSpec{{"write_duty", "component.write", "设置占空比", "duty", "50"}, {"write_dimming", "component.write", "渐变调光", "dimming", "50"}, {"write_switch", "component.write", "开关", "on_off", "1"}}
	case "ph", "tds", "liquid_level", "soil", "turbidity", "dissolved_oxygen", "orp":
		return []compOpSpec{{"write_calibrate", "component.write", "校准传感器", "calibrate", "1"}, {"write_threshold", "component.write", "设置报警阈值", "threshold", "1"}}
	case "photo_lm393", "ntc", "ir_obstacle", "rain", "flame", "sound":
		return []compOpSpec{{"write_calibrate", "component.write", "阈值 / 基准校准", "calibrate", "1"}, {"write_threshold", "component.write", "设置报警阈值", "threshold", "2048"}}
	case "ir_slot", "vibration", "water_flow":
		return []compOpSpec{{"write_reset", "component.write", "复位计数", "reset", "1"}, {"write_calibrate", "component.write", "校准阈值 / 系数", "calibrate", "1"}}
	case "color":
		return []compOpSpec{{"write_gain", "component.write", "设置增益/积分", "gain", "1"}, {"write_calibrate", "component.write", "白平衡校准", "calibrate", "1"}}
	case "rfid":
		return []compOpSpec{{"write_block", "component.write", "写入扇区数据", "block", "0:1"}, {"write_led", "component.write", "控制读卡器指示灯", "led", "1"}}
	case "spi_flash":
		return []compOpSpec{{"write_erase", "component.write", "擦除扇区", "erase", "0"}, {"write_byte", "component.write", "写入字节", "byte", "0x55"}}
	case "imu":
		return []compOpSpec{{"write_range", "component.write", "配置量程", "range", "2"}, {"write_calibrate", "component.write", "零偏校准", "calibrate", "1"}}
	case "weight":
		return []compOpSpec{{"write_tare", "component.write", "去皮归零", "tare", "1"}, {"write_calibrate", "component.write", "砝码校准", "calibrate", "1000"}}
	case "input_hid":
		return []compOpSpec{{"write_reset", "component.write", "复位编码器计数", "reset", "1"}}
	case "fingerprint":
		return []compOpSpec{{"write_enroll", "component.write", "录入指纹模板", "enroll", "1"}, {"write_delete", "component.write", "删除指纹模板", "delete", "1"}, {"write_reset", "component.write", "复位/清空", "reset", "1"}}
	case "temp_digital", "temp_industrial", "gas_electrochem", "weather", "photoelectric", "proximity", "radar", "camera", "encoder", "pressure_industrial":
		return []compOpSpec{{"write_threshold", "component.write", "设置报警阈值", "threshold", "2048"}, {"write_calibrate", "component.write", "校准 / 基准设置", "calibrate", "1"}, {"write_reset", "component.write", "复位 / 清零", "reset", "1"}, {"write_mode", "component.write", "配置模式 / 量程", "mode", "1"}}
	case "board_dht":
		return []compOpSpec{{"write_threshold", "component.write", "设置报警阈值", "threshold", "30"}, {"write_calibrate", "component.write", "校准偏移", "calibrate", "0"}, {"write_reset", "component.write", "复位 / 清零", "reset", "1"}}
	case "board_opamp":
		return []compOpSpec{{"write_threshold", "component.write", "设置比较阈值", "threshold", "2048"}, {"write_gain", "component.write", "设置增益", "gain", "1"}, {"write_calibrate", "component.write", "校准零点", "calibrate", "1"}, {"write_reset", "component.write", "复位", "reset", "1"}}
	case "board_logic":
		return []compOpSpec{{"write_value", "component.write", "设置输出电平", "value", "1"}, {"write_channel", "component.write", "选择通道", "channel", "0"}, {"write_direction", "component.write", "设置方向", "direction", "1"}, {"write_toggle", "component.write", "翻转输出", "toggle", "1"}, {"write_reset", "component.write", "复位 / 清零", "reset", "1"}}
	case "board_adc_dac":
		return []compOpSpec{{"write_value", "component.write", "输出数值", "value", "2048"}, {"write_channel", "component.write", "选择通道", "channel", "0"}, {"write_gain", "component.write", "设置增益 / 量程", "gain", "1"}, {"write_calibrate", "component.write", "校准", "calibrate", "1"}, {"write_reset", "component.write", "复位", "reset", "1"}}
	case "board_mosfet":
		return []compOpSpec{{"write_switch", "component.write", "开关输出", "on_off", "1"}, {"write_duty", "component.write", "设置 PWM 占空比", "duty", "50"}, {"write_pulse", "component.write", "点动脉冲 ms", "pulse_ms", "100"}, {"write_reset", "component.write", "关闭输出", "reset", "1"}}
	case "board_power":
		return []compOpSpec{{"write_switch", "component.write", "开关电源轨", "on_off", "1"}, {"write_enable", "component.write", "使能 / 软启动", "enable", "1"}, {"write_reset", "component.write", "复位 / 关断", "reset", "1"}}
	case "board_interface_spi":
		return []compOpSpec{{"write_config", "component.write", "写寄存器 / 配置", "config", "0x00"}, {"write_data", "component.write", "发送数据", "data", "0x55"}, {"write_reset", "component.write", "复位", "reset", "1"}}
	case "board_interface_uart":
		return []compOpSpec{{"write_data", "component.write", "发送字符串", "data", "AT"}, {"write_byte", "component.write", "发送单字节", "byte", "0x55"}, {"write_baud", "component.write", "设置波特率", "baud", "115200"}, {"write_reset", "component.write", "复位", "reset", "1"}}
	case "board_display_driver":
		return []compOpSpec{{"write_number", "component.write", "显示数字", "number", "1234"}, {"write_text", "component.write", "显示文本", "text", "1234"}, {"write_brightness", "component.write", "设置亮度", "brightness", "7"}, {"write_clear", "component.write", "清屏 / 关闭", "clear", "1"}}
	case "board_env_sensor":
		return []compOpSpec{{"write_threshold", "component.write", "设置报警阈值", "threshold", "100"}, {"write_calibrate", "component.write", "校准", "calibrate", "1"}, {"write_mode", "component.write", "配置模式", "mode", "1"}, {"write_reset", "component.write", "复位", "reset", "1"}}
	}
	if c.CanWrite {
		return []compOpSpec{{"write_value", "component.write", "写入控制", "value", "1"}}
	}
	return nil
}

var componentPowerOpSpecs = []compOpSpec{
	{"power_sleep", "component.sleep", "低功耗睡眠", "", ""},
	{"power_deep_sleep", "component.deep_sleep", "深度睡眠", "", ""},
	{"power_wake", "component.wake", "唤醒", "", ""},
}

func componentPowerOps() []compOpSpec {
	// Callers only read/append these elements into their own slice, never mutate
	// this shared definition slice.
	return componentPowerOpSpecs
}

func componentSupportsIRQ(id string) bool {
	switch id {
	case "pir", "touch", "hall", "ir", "imu", "light_i2c", "tof", "ultrasonic", "input_hid", "power_i2c", "weight", "ir_temp", "env_adc",
		"radar", "photoelectric", "proximity", "encoder",
		"board_opamp", "board_logic", "board_interface_spi", "board_interface_uart", "board_display_driver", "board_env_sensor":
		return true
	}
	return false
}

func componentOpDef(c ComponentSpec, model, modelSlug string, op compOpSpec) *BlockDef {
	base := blockDefIndex[op.OpType]
	if base == nil {
		return nil
	}
	def := &BlockDef{
		Type: "part." + strings.ToLower(c.ID) + "." + modelSlug + "." + op.Key,
		Name: model + " " + op.Suffix, Category: CatPeripheral,
		Description: model + " 型号专属积木：" + c.Name + " · " + c.Interface + " · " + c.Summary + "。" + op.Suffix,
		Inputs:      clonePorts(base.Inputs), Outputs: clonePorts(base.Outputs),
		CodeTemplate: base.CodeTemplate, OpType: op.OpType, ModelKind: "component", ModelName: model,
		FamilyID: c.ID, FamilyName: c.Name, FamilyIface: c.Interface, ModelIndex: 2,
	}
	if isOLEDModelTextAliasDef(def) {
		def.Description = fmt.Sprintf("%s 显示快捷入口：拖入后生成「OLED 显示」块并自动选择型号 %s。", model, model)
	}
	params := make([]ParamDef, 0, len(base.Params)+3)
	params = append(params,
		ParamDef{Key: "component", Label: "器件族（已固定）", Kind: "component", Default: c.ID, Locked: true},
		ParamDef{Key: "model", Label: "具体型号（已固定）", Kind: "text", Default: model, Locked: true},
	)
	for _, pd := range base.Params {
		if pd.Key == "component" {
			continue
		}
		switch pd.Key {
		case "pin":
			if c.DefaultPin != "" {
				pd.Default = c.DefaultPin
			}
		case "bus":
			if c.DefaultBus != "" {
				pd.Default = c.DefaultBus
			}
		case "address":
			if c.DefaultAddr != "" {
				pd.Default = c.DefaultAddr
			} else {
				pd.Default = "-"
			}
		case "filter_mode", "filter_alpha":
			// Analog-only filter params are appended below only for analog families.
			continue
		case "channel":
			if op.Channel != "" {
				pd.Default = op.Channel
				pd.Locked = true
			}
		case "value":
			if op.Value != "" {
				pd.Default = op.Value
			}
		case "event":
			pd.Default = "数据就绪"
		}
		params = append(params, pd)
	}
	if c.ID == "oled" && op.Key == "write_text" && op.OpType == "component.write" {
		for i := range params {
			if params[i].Key == "value" {
				params[i].Label = "显示内容 / 表达式"
				params[i].Placeholder = "如 123 / Hello / temp / buf"
			}
		}
		params = append(params,
			ParamDef{Key: "line", Label: "显示第几行", Kind: "number", Default: "1"},
			ParamDef{Key: "font", Label: "字库尺寸", Kind: "select", Default: "16x16", Options: []string{"16x16", "8x16", "8x8"}},
			ParamDef{Key: "mode", Label: "内容类型", Kind: "select", Default: "自动", Options: []string{"自动", "文本", "数字", "动态文本"}},
			ParamDef{Key: "align", Label: "对齐方式", Kind: "select", Default: "左对齐", Options: []string{"左对齐", "居中"}},
			ParamDef{Key: "col", Label: "起始列（像素）", Kind: "number", Default: "0"},
		)
	}
	if c.ID == "oled" && op.OpType == "component.init" {
		defaultIface := "I2C"
		if strings.Contains(strings.ToUpper(model), "SPI") {
			defaultIface = "SPI"
		}
		for i := range params {
			if params[i].Key == "bus" {
				params[i].Default = "I2C1"
				params[i].Placeholder = "I2C1 / SPI1"
			}
		}
		params = append(params,
			ParamDef{Key: "interface", Label: "接口", Kind: "select", Default: defaultIface, Options: []string{"I2C", "SPI"}},
			ParamDef{Key: "speed", Label: "I2C 速率", Kind: "select", Default: "跟随总线", Options: []string{"跟随总线", "100000", "400000", "1000000"}, Help: "跟随总线时沿用 i2c.init 的速率；未单独配置 I2C 总线时默认 400 kHz，可按模块稳定性选 100 kHz"},
			ParamDef{Key: "mode", Label: "I2C 模式", Kind: "select", Default: "跟随总线", Options: []string{"跟随总线", "硬件 I2C", "软件 I2C"}, Help: "跟随总线时沿用 i2c.init 的模式；选硬件/软件可覆盖当前总线模式"},
			ParamDef{Key: "driver", Label: "驱动芯片", Kind: "select", Default: oledDriverForModel(model), Options: []string{"SSD1306", "SH1106", "SSD1309"}},
			ParamDef{Key: "width", Label: "像素宽度", Kind: "number", Default: "128", Help: "可自定义屏幕分辨率宽度（1-512），例如 128 / 96 / 160；模拟屏与生成驱动会按该尺寸生成"},
			ParamDef{Key: "height", Label: "像素高度", Kind: "number", Default: "64", Help: "可自定义屏幕分辨率高度（1-512），例如 64 / 32 / 80 / 128；模拟屏与生成驱动会按该尺寸生成"},
			pinParam("scl", "SCL 引脚（I2C，留空沿用总线配置）", ""),
			pinParam("sda", "SDA 引脚（I2C，留空沿用总线配置）", ""),
			pinParam("sck", "SCK 引脚（SPI，留空沿用总线配置）", ""),
			pinParam("mosi", "MOSI 引脚（SPI，留空沿用总线配置）", ""),
			pinParam("miso", "MISO 引脚（SPI，留空沿用总线配置）", ""),
			pinParam("cs", "CS 引脚（SPI，留空沿用总线配置）", ""),
		)
	}
	if op.OpType == "component.sleep" || op.OpType == "component.deep_sleep" || op.OpType == "component.wake" {
		params = append(params,
			pinParam("pin", "引脚（与初始化保持一致）", firstNonEmpty(c.DefaultPin, "PA0")),
			ParamDef{Key: "bus", Label: "总线 / 实例（与初始化保持一致）", Kind: "text", Default: firstNonEmpty(c.DefaultBus, "GPIO"), Placeholder: "I2C1 / SPI1 / USART2 / TIM3 / ADC1 / GPIO"},
			ParamDef{Key: "address", Label: "I2C 地址 / 通道（无则填 -）", Kind: "text", Default: firstNonEmpty(c.DefaultAddr, "-"), Placeholder: "0x3C / 0x3D / -"},
		)
	}
	if c.ID == "ds18b20" && (op.OpType == "component.init" || op.OpType == "component.read") {
		params = append(params, ParamDef{
			Key: "onewire_mode", Label: "1-Wire 总线模式", Kind: "select", Default: "开漏+上拉（默认）",
			Options: []string{"开漏+上拉（默认）", "开漏+外置 4.7k 上拉", "推挽+上拉输入（裸探头推荐）"},
			Help:    "带 4.7k 上拉的模块选默认即可；无外置上拉的裸探头选推挽+上拉输入；已有外置 4.7k 且想关闭内部上拉可选第二项。",
		})
	}
	if op.OpType == "component.read" && componentIsAnalogFamily(c) {
		params = append(params, adcFilterParams()...)
	}
	def.Params = params
	return def
}

func addModelBlockDef(d *BlockDef) {
	if d == nil || d.Type == "" {
		return
	}
	if _, exists := modelBlockIndex[d.Type]; exists {
		return
	}
	modelBlockIndex[d.Type] = d
	modelBlockList = append(modelBlockList, d)
}

// addModelBlockDefWithVisibility keeps hidden legacy definitions resolvable
// for already-saved projects (modelBlockByType / expandModelBlock) while
// excluding them from palette search, counts and model block listings.
func addModelBlockDefWithVisibility(d *BlockDef, visible bool) {
	if d == nil || d.Type == "" {
		return
	}
	if _, exists := modelBlockIndex[d.Type]; exists {
		return
	}
	if !visible {
		d.Hidden = true
	}
	modelBlockIndex[d.Type] = d
	if !d.Hidden {
		modelBlockList = append(modelBlockList, d)
	}
}

func buildModuleBlocksLocked(m ModuleSpec) {
	if moduleBlocksBuilt[m.Name] {
		return
	}
	moduleBlocksBuilt[m.Name] = true
	visible := moduleModelBlocksAvailable(m)
	initDef := moduleInitDef(m)
	addModelBlockDefWithVisibility(initDef, visible)
	if visible {
		moduleBlocksByName[m.Name] = append(moduleBlocksByName[m.Name], initDef)
	}
	// Disabled/directory-only/blocked modules keep hidden legacy definitions in
	// the index so old projects still expand, but expose no palette blocks.
	if m.Profile == "none" {
		return
	}
	for _, op := range moduleOpSpecs(m) {
		d := moduleOpDef(m, op)
		if d == nil {
			continue
		}
		addModelBlockDefWithVisibility(d, visible)
		if visible {
			moduleBlocksByName[m.Name] = append(moduleBlocksByName[m.Name], d)
		}
	}
}

func buildFamilyBlocksLocked(c ComponentSpec) {
	if familyBlocksBuilt[c.ID] {
		return
	}
	familyBlocksBuilt[c.ID] = true
	models := componentModelList(c)
	// 操作列表与具体型号无关，提前一次性算好，避免在数百个型号的循环里
	// 反复分配读写/低功耗操作切片。
	specs := componentReadOps(c)
	specs = append(specs, componentWriteOps(c)...)
	if componentSupportsIRQ(c.ID) {
		specs = append(specs, compOpSpec{Key: "on_irq", OpType: "component.on_irq", Suffix: "事件中断回调", Value: "数据就绪"})
	}
	if c.Group != BoardComponentGroup {
		specs = append(specs, componentPowerOps()...)
	}
	if len(specs) == 0 {
		specs = append(specs, compOpSpec{Key: "init_only", OpType: "component.init", Suffix: "初始化"})
	}
	perModel := 1
	for _, op := range specs {
		if op.OpType != "component.init" {
			perModel++
		}
	}
	slugSeen := map[string]int{}
	familyBlocksByID[c.ID] = make([]*BlockDef, 0, len(models)*perModel)
	if familyModelBlockIndex[c.ID] == nil {
		familyModelBlockIndex[c.ID] = make(map[string][]*BlockDef, len(models))
	}
	for _, model := range models {
		slug := asciiModelSlug(model)
		slugSeen[slug]++
		if n := slugSeen[slug]; n > 1 {
			slug = fmt.Sprintf("%s_%d", slug, n)
		}
		// init block
		initSpec := compOpSpec{Key: "init", OpType: "component.init", Suffix: "初始化"}
		initDef := componentOpDef(c, model, slug, initSpec)
		addModelBlockDef(initDef)
		familyBlocksByID[c.ID] = append(familyBlocksByID[c.ID], initDef)
		familyModelBlockIndex[c.ID][model] = append(familyModelBlockIndex[c.ID][model], initDef)
		for _, op := range specs {
			if op.OpType == "component.init" {
				continue
			}
			d := componentOpDef(c, model, slug, op)
			if d == nil {
				continue
			}
			addModelBlockDef(d)
			familyBlocksByID[c.ID] = append(familyBlocksByID[c.ID], d)
			familyModelBlockIndex[c.ID][model] = append(familyModelBlockIndex[c.ID][model], d)
		}
	}
}

func buildModelBlocks() {
	modelBlockMu.Lock()
	defer modelBlockMu.Unlock()
	if cap(modelBlockList) < 80000 {
		modelBlockList = make([]*BlockDef, 0, 80000)
	}
	for _, m := range moduleDB {
		buildModuleBlocksLocked(m)
	}
	for _, c := range componentDB {
		if c.Group == "通信模组" {
			continue
		}
		buildFamilyBlocksLocked(c)
	}
	modelBlockList = canonicalModelBlockListLocked()
}

func registeredModelBlocks(defs []*BlockDef) []*BlockDef {
	out := make([]*BlockDef, 0, len(defs))
	for _, d := range defs {
		if d == nil || d.Hidden {
			continue
		}
		if modelBlockIndex[d.Type] == d {
			out = append(out, d)
		}
	}
	return out
}

// canonicalModelBlockListLocked restores catalog order after lazily
// materialized search hits may have already appended a few families early.
func canonicalModelBlockListLocked() []*BlockDef {
	out := make([]*BlockDef, 0, len(modelBlockIndex))
	for _, m := range moduleDB {
		out = append(out, registeredModelBlocks(moduleBlocksByName[m.Name])...)
	}
	for _, c := range componentDB {
		if c.Group == "通信模组" {
			continue
		}
		out = append(out, registeredModelBlocks(familyBlocksByID[c.ID])...)
	}
	return out
}

// ModelBlocksForModule returns the init + every operation block for a module.
// Only that module's blocks are built on demand, keeping first paint fast.
func ModelBlocksForModule(name string) []*BlockDef {
	m := ModuleByName(name)
	if m == nil {
		return nil
	}
	modelBlockMu.Lock()
	defer modelBlockMu.Unlock()
	buildModuleBlocksLocked(*m)
	return moduleBlocksByName[m.Name]
}

// ModelBlocksForFamily returns every model-specific block of a component family.
func ModelBlocksForFamily(id string) []*BlockDef {
	c := ComponentByID(id)
	modelBlockMu.Lock()
	defer modelBlockMu.Unlock()
	if c != nil {
		buildFamilyBlocksLocked(*c)
	}
	return familyBlocksByID[id]
}

// ModelBlocksForComponentModel returns init/read/write/irq blocks for one exact model.
func ModelBlocksForComponentModel(family, model string) []*BlockDef {
	modelBlockMu.Lock()
	defer modelBlockMu.Unlock()
	if c := ComponentByID(family); c != nil {
		buildFamilyBlocksLocked(*c)
	}
	if m := familyModelBlockIndex[family]; m != nil {
		return m[model]
	}
	return nil
}

// ModelBlockCount reports generated model-specific block definitions.
func ModelBlockCount() int {
	ensureModelBlocks()
	return len(modelBlockList)
}

// ModelBlockDefs returns all generated model-specific definitions in stable order.
func ModelBlockDefs() []*BlockDef {
	ensureModelBlocks()
	out := make([]*BlockDef, len(modelBlockList))
	copy(out, modelBlockList)
	return out
}

type scoredModelBlock struct {
	def   *BlockDef
	score int
	order int
	group int
}

var modelBlockSearchReplacer = strings.NewReplacer("-", "", "_", "", " ", "", "+", "p", "/", "", "／", "")

// The model-block catalog is huge (~77k generated definitions), so building
// every definition up front just to search is wasteful: it costs hundreds of
// MB and a few hundred ms while an idle app needs none of it. The search
// templates below only keep lightweight metadata (model names and static
// operation/keyword text). A query materializes just the modules/families it
// actually touches, which keeps palette search both fast and memory-light.
type lazyModelSearchModel struct {
	modelLow     string
	compactModel string
}

type lazyModuleSearchTemplate struct {
	spec         ModuleSpec
	modelLow     string
	compactModel string
	hayLow       string
	prefilter    string
}

type lazyComponentSearchTemplate struct {
	spec      ComponentSpec
	hayLow    string
	prefilter string
	models    []lazyModelSearchModel
	suffixes  []string
}

var (
	modelSearchTemplatesOnce     sync.Once
	lazyModuleSearchTemplates    []lazyModuleSearchTemplate
	lazyComponentSearchTemplates []lazyComponentSearchTemplate
)

func ensureModelSearchTemplates() {
	modelSearchTemplatesOnce.Do(func() {
		capLow := make(map[string]string, 24)
		for i := range moduleDB {
			m := moduleDB[i]
			if !moduleModelBlocksAvailable(m) {
				continue
			}
			modelLow := strings.ToLower(m.Name)
			compact := modelBlockSearchReplacer.Replace(modelLow)
			hayLow := strings.ToLower(m.Vendor + " " + m.CategoryName + " " + m.Interface)
			hayLow += " " + strings.ToLower(m.Category+" "+m.CategoryName+" "+m.Chip+" "+m.VendorEN+" "+strings.Join(m.Aliases, " "))
			capSummary := ModuleCapabilitySummary(m.Category)
			capLower, ok := capLow[m.Category]
			if !ok {
				capLower = strings.ToLower(capSummary)
				capLow[m.Category] = capLower
			}
			summaryLow := strings.ToLower(m.Summary)
			ops := moduleOpSpecs(m)
			var b strings.Builder
			b.Grow(len(hayLow) + len(modelLow)*2 + len(summaryLow) + len(capLower) + len(ops)*96 + 128)
			b.WriteString(hayLow)
			b.WriteString(" ")
			b.WriteString(modelLow)
			b.WriteString(" 初始化 型号专属初始化 型号专属积木 ")
			b.WriteString(summaryLow)
			b.WriteString(" ")
			b.WriteString(capLower)
			b.WriteString(" ")
			b.WriteString(modelLow + " 型号专属初始化")
			for _, op := range ops {
				// 每个操作保留「型号 + 操作名 / 描述」的组合，供带空格的完整
				// 检索词命中；但不再在每条操作里重复追加整段 summary，
				// summary 在上方已写入一次，避免模板膨胀数倍。
				b.WriteString(" ")
				b.WriteString(strings.ToLower(op.Suffix))
				b.WriteString(" ")
				b.WriteString(modelLow + " " + strings.ToLower(op.Suffix))
				b.WriteString(" ")
				b.WriteString(modelLow + " " + strings.ToLower(op.Description))
			}
			lazyModuleSearchTemplates = append(lazyModuleSearchTemplates, lazyModuleSearchTemplate{
				spec:         m,
				modelLow:     modelLow,
				compactModel: compact,
				hayLow:       hayLow,
				prefilter:    b.String(),
			})
		}
		for i := range componentDB {
			c := componentDB[i]
			if c.Group == "通信模组" {
				continue
			}
			models := componentModelList(c)
			if len(models) == 0 {
				continue
			}
			baseHay := strings.ToLower("" + " " + c.Name + " " + c.Interface)
			specs := componentReadOps(c)
			specs = append(specs, componentWriteOps(c)...)
			if componentSupportsIRQ(c.ID) {
				specs = append(specs, compOpSpec{Key: "on_irq", OpType: "component.on_irq", Suffix: "事件中断回调", Value: "数据就绪"})
			}
			if c.Group != BoardComponentGroup {
				specs = append(specs, componentPowerOps()...)
			}
			if len(specs) == 0 {
				specs = append(specs, compOpSpec{Key: "init_only", OpType: "component.init", Suffix: "初始化"})
			}
			var b strings.Builder
			b.Grow(len(baseHay) + len(c.Name) + len(c.Summary) + len(specs)*32 + 128)
			b.WriteString(baseHay)
			b.WriteString(" ")
			b.WriteString(strings.ToLower(c.Name + " " + c.Interface + " " + c.Summary + " 初始化 型号专属积木"))
			if c.ID == "oled" {
				// 只有 OLED 才需要「显示快捷入口」检索词；此前把这句话加到所有
				// 元器件族模板里，导致搜索 oled 时命中全部族并物化上万个积木。
				b.WriteString(" 显示快捷入口 拖入后生成 OLED 显示块并自动选择型号")
			}
			suffixes := make([]string, 0, len(specs)+1)
			suffixes = append(suffixes, "初始化")
			for _, op := range specs {
				lower := strings.ToLower(op.Suffix)
				suffixes = append(suffixes, lower)
				b.WriteString(" ")
				b.WriteString(lower)
			}
			modelBases := make([]lazyModelSearchModel, 0, len(models))
			for _, model := range models {
				low := strings.ToLower(model)
				modelBases = append(modelBases, lazyModelSearchModel{
					modelLow:     low,
					compactModel: modelBlockSearchReplacer.Replace(low),
				})
			}
			lazyComponentSearchTemplates = append(lazyComponentSearchTemplates, lazyComponentSearchTemplate{
				spec:      c,
				hayLow:    baseHay,
				prefilter: b.String(),
				models:    modelBases,
				suffixes:  suffixes,
			})
		}
	})
}

// Search result cache. Results are immutable *BlockDef pointers; callers
// receive a copied slice.
var (
	modelSearchCacheMu    sync.Mutex
	modelSearchCacheMap   map[string][]*BlockDef
	modelSearchCacheOrder []string
)

func cachedModelSearchResult(q string) ([]*BlockDef, bool) {
	modelSearchCacheMu.Lock()
	defer modelSearchCacheMu.Unlock()
	if modelSearchCacheMap == nil {
		return nil, false
	}
	cached, ok := modelSearchCacheMap[q]
	if !ok {
		return nil, false
	}
	out := make([]*BlockDef, len(cached))
	copy(out, cached)
	return out, true
}

func storeModelSearchResult(q string, out []*BlockDef) {
	modelSearchCacheMu.Lock()
	defer modelSearchCacheMu.Unlock()
	if modelSearchCacheMap == nil {
		modelSearchCacheMap = make(map[string][]*BlockDef, 64)
	}
	if _, exists := modelSearchCacheMap[q]; exists {
		return
	}
	if len(modelSearchCacheOrder) >= 64 {
		oldest := modelSearchCacheOrder[0]
		modelSearchCacheOrder = modelSearchCacheOrder[1:]
		delete(modelSearchCacheMap, oldest)
	}
	cached := make([]*BlockDef, len(out))
	copy(cached, out)
	modelSearchCacheMap[q] = cached
	modelSearchCacheOrder = append(modelSearchCacheOrder, q)
}

func materializeModuleBlocksForSearch(m ModuleSpec) []*BlockDef {
	modelBlockMu.Lock()
	defer modelBlockMu.Unlock()
	buildModuleBlocksLocked(m)
	return registeredModelBlocks(moduleBlocksByName[m.Name])
}

func materializeFamilyBlocksForSearch(c ComponentSpec) []*BlockDef {
	modelBlockMu.Lock()
	defer modelBlockMu.Unlock()
	buildFamilyBlocksLocked(c)
	return registeredModelBlocks(familyBlocksByID[c.ID])
}

func scoreLazyModelDefPinyin(d *BlockDef, tokens []string) int {
	if d == nil {
		return 0
	}
	if searchTokensMatchText(d.Name, tokens) || searchTokensMatchText(d.ModelName, tokens) {
		return 65
	}
	if searchTokensMatchText(d.Description, tokens) {
		return 35
	}
	// The module/family metadata already matched (for example a pinyin query
	// for a category or vendor), so keep the family's init/operation blocks
	// discoverable instead of dropping them all.
	return 30
}

func scoreLazyModelDef(d *BlockDef, modelLow, compactModel, baseHay, q, compactQ string, spaceQuery bool) int {
	switch {
	case modelLow == q:
		return 120
	case strings.HasPrefix(modelLow, q):
		return 100
	case strings.Contains(modelLow, q):
		return 85
	case strings.Contains(compactModel, compactQ):
		return 78
	}
	if strings.Contains(strings.ToLower(d.Name), q) {
		return 65
	}
	descLow := strings.ToLower(d.Description)
	if strings.Contains(baseHay, q) || strings.Contains(descLow, q) {
		return 35
	}
	if spaceQuery && strings.Contains(baseHay+" "+descLow, q) {
		return 35
	}
	return 0
}

// WarmModelBlockSearchIndex prepares only the lightweight search templates
// off the UI thread. Actual model block definitions are materialized on
// demand by the first matching search, avoiding the former ~300MB startup
// allocation while still keeping the first search instant.
func WarmModelBlockSearchIndex() {
	ensureModelSearchTemplates()
}

// SearchModelBlocks performs model-first search. Typing a model name (Ra-01,
// MQ-2, DHT11, ESP-01S, E22-400T22S, HC-SR501...) puts that model's own init
// and operation blocks at the top of the palette search results.
func SearchModelBlocks(query string) []*BlockDef {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	if cached, ok := cachedModelSearchResult(q); ok {
		return cached
	}
	ensureModelSearchTemplates()
	tokens := searchQueryTokens(q)
	compactQ := modelBlockSearchReplacer.Replace(q)
	spaceQuery := strings.ContainsAny(q, " \t")
	results := make([]scoredModelBlock, 0, 64)
	groupFirst := make(map[string]int, 32)
	add := func(d *BlockDef, score int) {
		if d == nil || score == 0 {
			return
		}
		groupKey := d.ModelKind + "|" + d.FamilyID + "|" + d.ModelName
		gid, ok := groupFirst[groupKey]
		if !ok {
			gid = len(groupFirst)
			groupFirst[groupKey] = gid
		}
		results = append(results, scoredModelBlock{def: d, score: score, order: len(results), group: gid})
	}
	stopped := false
	// Modules are first in the canonical model-block order.
	for i := range lazyModuleSearchTemplates {
		if stopped {
			break
		}
		t := &lazyModuleSearchTemplates[i]
		literalHit := strings.Contains(t.prefilter, q) ||
			strings.Contains(t.modelLow, q) ||
			strings.Contains(t.compactModel, compactQ)
		pinyinHit := false
		if !literalHit {
			// Keep pinyin prefilter narrow (names/vendor/aliases) so broad
			// pinyin queries do not materialize hundreds of unrelated families;
			// summaries remain searchable through the lightweight palette index.
			meta := strings.ToLower(t.spec.Name + " " + t.modelLow + " " + t.spec.Vendor + " " +
				strings.Join(t.spec.Aliases, " "))
			if !searchTokensMatchText(meta, tokens) {
				continue
			}
			pinyinHit = true
		}
		for _, d := range materializeModuleBlocksForSearch(t.spec) {
			if d == nil || d.Hidden {
				continue
			}
			score := 0
			if pinyinHit {
				score = scoreLazyModelDefPinyin(d, tokens)
			} else {
				score = scoreLazyModelDef(d, t.modelLow, t.compactModel, t.hayLow, q, compactQ, spaceQuery)
			}
			if score == 0 {
				continue
			}
			add(d, score)
			if len(results) > 220 {
				stopped = true
				break
			}
		}
	}
	// Components follow modules. A family is materialized only when the query
	// matches its static metadata or one of its model names.
	if !stopped {
		for i := range lazyComponentSearchTemplates {
			if stopped {
				break
			}
			t := &lazyComponentSearchTemplates[i]
			matches := strings.Contains(t.prefilter, q) || strings.Contains(t.spec.Name, q)
			pinyinHit := false
			if !matches {
				for j := range t.models {
					mb := &t.models[j]
					if strings.Contains(mb.modelLow, q) || strings.Contains(mb.compactModel, compactQ) {
						matches = true
						break
					}
					if spaceQuery {
						for _, suffix := range t.suffixes {
							if strings.Contains(mb.modelLow+" "+suffix, q) {
								matches = true
								break
							}
						}
						if matches {
							break
						}
					}
				}
			}
			if !matches {
				meta := strings.ToLower(t.spec.Name + " " + t.spec.Models)
				if searchTokensMatchText(meta, tokens) {
					pinyinHit = true
				} else {
					continue
				}
			}
			for _, d := range materializeFamilyBlocksForSearch(t.spec) {
				if d == nil || d.Hidden {
					continue
				}
				score := 0
				if pinyinHit {
					score = scoreLazyModelDefPinyin(d, tokens)
				} else {
					modelLow := strings.ToLower(d.ModelName)
					compactModel := modelBlockSearchReplacer.Replace(modelLow)
					score = scoreLazyModelDef(d, modelLow, compactModel, t.hayLow, q, compactQ, spaceQuery)
				}
				if score == 0 {
					continue
				}
				add(d, score)
				if len(results) > 220 {
					stopped = true
					break
				}
			}
		}
	}
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].score != results[j].score {
			return results[i].score > results[j].score
		}
		if results[i].group != results[j].group {
			return results[i].group < results[j].group
		}
		oi := opRank(results[i].def)
		oj := opRank(results[j].def)
		if oi != oj {
			return oi < oj
		}
		return results[i].order < results[j].order
	})
	if len(results) > 160 {
		results = results[:160]
	}
	out := make([]*BlockDef, 0, len(results))
	for _, r := range results {
		out = append(out, r.def)
	}
	storeModelSearchResult(q, out)
	return out
}

func opRank(d *BlockDef) int {
	if d.OpType == "module.init" || d.OpType == "component.init" {
		return 0
	}
	if d.ModelKind == "module" {
		return 1
	}
	return 2
}
