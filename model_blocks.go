package main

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
var (
	modelBlockOnce        sync.Once
	modelBlockIndex       = map[string]*BlockDef{}
	modelBlockList        []*BlockDef
	moduleBlocksByName    = map[string][]*BlockDef{}
	familyBlocksByID      = map[string][]*BlockDef{}
	familyModelBlockIndex = map[string]map[string][]*BlockDef{}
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
	ops := []modelOpSpec{}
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
		add("lorawan.config", "lorawan.config", "LoRaWAN 参数配置", "通过 AT 指令配置 DevEUI/AppEUI/AppKey/DevAddr/ADR/激活方式", nil)
		add("lorawan.join", "lorawan.join", "LoRaWAN 入网", "发送 AT+JOIN 执行 OTAA 入网或 ABP 就绪", nil)
		add("lorawan.send", "lorawan.send", "LoRaWAN 发送上行", "发送 AT+SEND 上行数据", nil)
		add("lorawan.recv", "lorawan.recv", "LoRaWAN 接收下行", "读取串口下行的 LoRaWAN 数据", nil)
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
	}
	return ops
}

func moduleInitDef(m ModuleSpec) *BlockDef {
	base := blockDefIndex["module.init"]
	def := &BlockDef{
		Type: "model." + strings.ToLower(m.Slug) + ".init", Name: m.Name + " 初始化",
		Category: CatPeripheral,
		Description: fmt.Sprintf("%s 型号专属初始化：%s · %s · %s。%s", m.Name, m.Vendor, m.Chip, m.Interface, ModuleCapabilitySummary(m.Category)),
		Inputs: clonePorts(base.Inputs), Outputs: clonePorts(base.Outputs),
		CodeTemplate: "{prefix}_Init(...);", OpType: "module.init", ModelKind: "module",
		ModelName: m.Name, ModelVendor: m.Vendor, FamilyID: m.Category, FamilyName: m.CategoryName, FamilyIface: m.Interface,
		ModelIndex: 1,
	}
	params := []ParamDef{{Key: "module", Label: "模块型号（已固定）", Kind: "module", Default: m.Name, Locked: true}}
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
		Description: fmt.Sprintf("%s 型号专属积木：%s。%s", m.Name, op.Description, m.Summary),
		Inputs: clonePorts(base.Inputs), Outputs: clonePorts(base.Outputs),
		CodeTemplate: base.CodeTemplate, OpType: op.OpType, ModelKind: "module",
		ModelName: m.Name, ModelVendor: m.Vendor, FamilyID: m.Category, FamilyName: m.CategoryName, FamilyIface: m.Interface,
		ModelIndex: 2,
	}
	drop := map[string]bool{}
	for _, k := range op.DropParams {
		drop[k] = true
	}
	params := []ParamDef{{Key: "module", Label: "模块型号（已固定）", Kind: "module", Default: m.Name, Locked: true}}
	for _, pd := range base.Params {
		if pd.Key == "module" || pd.Key == "instance" || drop[pd.Key] {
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

func componentModelList(c ComponentSpec) []string {
	raw := strings.NewReplacer("、", " / ", "\n", " / ", "，", " / ", ",", " / ").Replace(c.Models)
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
		return []compOpSpec{{"read_temp", "component.read", "读取温度", "temperature", ""}, {"read_humidity", "component.read", "读取湿度", "humidity", ""}}
	case "ds18b20", "thermocouple", "ir_temp":
		return []compOpSpec{{"read_temp", "component.read", "读取温度", "temperature", ""}}
	case "env_pressure":
		return []compOpSpec{{"read_pressure", "component.read", "读取气压", "pressure", ""}, {"read_temp", "component.read", "读取温度", "temperature", ""}}
	case "co2_i2c":
		return []compOpSpec{{"read_co2", "component.read", "读取 CO2", "co2", ""}, {"read_tvoc", "component.read", "读取 TVOC", "tvoc", ""}}
	case "co2_uart":
		return []compOpSpec{{"read_co2", "component.read", "读取 CO2", "co2", ""}}
	case "mq_gas":
		return []compOpSpec{{"read_ppm", "component.read", "读取气体浓度", "ppm", ""}}
	case "dust_uart":
		return []compOpSpec{{"read_pm25", "component.read", "读取 PM2.5", "pm25", ""}, {"read_pm10", "component.read", "读取 PM10", "pm10", ""}}
	case "dust_adc":
		return []compOpSpec{{"read_dust", "component.read", "读取粉尘浓度", "value", ""}}
	case "light_i2c", "light_adc":
		return []compOpSpec{{"read_lux", "component.read", "读取光照", "lux", ""}}
	case "pir":
		return []compOpSpec{{"read_motion", "component.read", "读取人体感应", "motion", ""}}
	case "ultrasonic", "tof":
		return []compOpSpec{{"measure_distance", "component.read", "测量距离", "distance", ""}}
	case "imu":
		return []compOpSpec{{"read_accel", "component.read", "读取加速度", "accel", ""}, {"read_gyro", "component.read", "读取角速度", "gyro", ""}}
	case "touch":
		return []compOpSpec{{"read_touch", "component.read", "读取触摸状态", "state", ""}}
	case "input_hid":
		return []compOpSpec{{"read_value", "component.read", "读取按键/编码值", "value", ""}}
	case "ir":
		return []compOpSpec{{"read_ir", "component.read", "读取红外编码", "code", ""}}
	case "soil":
		return []compOpSpec{{"read_humidity", "component.read", "读取土壤/水位", "humidity", ""}}
	case "power_i2c":
		return []compOpSpec{{"read_voltage", "component.read", "读取电压", "voltage", ""}, {"read_current", "component.read", "读取电流", "current", ""}, {"read_power", "component.read", "读取功率", "power", ""}}
	case "weight":
		return []compOpSpec{{"read_weight", "component.read", "读取重量", "weight", ""}}
	case "biomed":
		return []compOpSpec{{"read_hr", "component.read", "读取心率", "heart_rate", ""}, {"read_spo2", "component.read", "读取血氧", "spo2", ""}}
	}
	if c.CanRead {
		return []compOpSpec{{"read_value", "component.read", "读取数值", "value", ""}}
	}
	return nil
}

func componentWriteOps(c ComponentSpec) []compOpSpec {
	switch c.ID {
	case "relay", "led", "buzzer":
		return []compOpSpec{{"write_switch", "component.write", "控制开关", "on_off", "1"}}
	case "servo":
		return []compOpSpec{{"write_angle", "component.write", "设置角度", "angle", "90"}}
	case "stepper":
		return []compOpSpec{{"write_steps", "component.write", "设置步数", "steps", "200"}}
	case "motor":
		return []compOpSpec{{"write_speed", "component.write", "设置速度", "speed", "50"}}
	case "oled", "lcd_char", "tft":
		return []compOpSpec{{"write_text", "component.write", "显示文本", "text", "Hello TileMCU"}}
	}
	if c.CanWrite {
		return []compOpSpec{{"write_value", "component.write", "写入控制", "value", "1"}}
	}
	return nil
}

func componentSupportsIRQ(id string) bool {
	switch id {
	case "pir", "touch", "hall", "ir", "imu", "light_i2c", "tof", "ultrasonic", "input_hid", "power_i2c", "weight", "ir_temp", "env_adc":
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
		Description: fmt.Sprintf("%s 型号专属积木：%s · %s · %s。%s", model, c.Name, c.Interface, c.Summary, op.Suffix),
		Inputs: clonePorts(base.Inputs), Outputs: clonePorts(base.Outputs),
		CodeTemplate: base.CodeTemplate, OpType: op.OpType, ModelKind: "component", ModelName: model,
		FamilyID: c.ID, FamilyName: c.Name, FamilyIface: c.Interface, ModelIndex: 2,
	}
	params := []ParamDef{
		{Key: "component", Label: "器件族（已固定）", Kind: "component", Default: c.ID, Locked: true},
		{Key: "model", Label: "具体型号（已固定）", Kind: "text", Default: model, Locked: true},
	}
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
	def.Params = params
	return def
}

func buildModelBlocks() {
	addDef := func(d *BlockDef) {
		if d == nil || d.Type == "" {
			return
		}
		if _, exists := modelBlockIndex[d.Type]; exists {
			return
		}
		modelBlockIndex[d.Type] = d
		modelBlockList = append(modelBlockList, d)
	}
	for _, m := range moduleDB {
		initDef := moduleInitDef(m)
		addDef(initDef)
		moduleBlocksByName[m.Name] = append(moduleBlocksByName[m.Name], initDef)
		for _, op := range moduleOpSpecs(m) {
			d := moduleOpDef(m, op)
			if d == nil {
				continue
			}
			addDef(d)
			moduleBlocksByName[m.Name] = append(moduleBlocksByName[m.Name], d)
		}
	}
	for _, c := range componentDB {
		if c.Group == "通信模组" {
			continue
		}
		models := componentModelList(c)
		slugSeen := map[string]int{}
		for _, model := range models {
			slug := asciiModelSlug(model)
			slugSeen[slug]++
			if n := slugSeen[slug]; n > 1 {
				slug = fmt.Sprintf("%s_%d", slug, n)
			}
			specs := componentReadOps(c)
			specs = append(specs, componentWriteOps(c)...)
			if componentSupportsIRQ(c.ID) {
				specs = append(specs, compOpSpec{Key: "on_irq", OpType: "component.on_irq", Suffix: "事件中断回调", Value: "数据就绪"})
			}
			if len(specs) == 0 {
				specs = append(specs, compOpSpec{Key: "init_only", OpType: "component.init", Suffix: "初始化"})
			}
			// init block
			initSpec := compOpSpec{Key: "init", OpType: "component.init", Suffix: "初始化"}
			initDef := componentOpDef(c, model, slug, initSpec)
			addDef(initDef)
			familyBlocksByID[c.ID] = append(familyBlocksByID[c.ID], initDef)
			if familyModelBlockIndex[c.ID] == nil {
				familyModelBlockIndex[c.ID] = map[string][]*BlockDef{}
			}
			familyModelBlockIndex[c.ID][model] = append(familyModelBlockIndex[c.ID][model], initDef)
			for _, op := range specs {
				if op.OpType == "component.init" {
					continue
				}
				d := componentOpDef(c, model, slug, op)
				if d == nil {
					continue
				}
				addDef(d)
				familyBlocksByID[c.ID] = append(familyBlocksByID[c.ID], d)
				familyModelBlockIndex[c.ID][model] = append(familyModelBlockIndex[c.ID][model], d)
			}
		}
	}
}

// ModelBlocksForModule returns the init + every operation block for a module.
func ModelBlocksForModule(name string) []*BlockDef {
	ensureModelBlocks()
	m := ModuleByName(name)
	if m == nil {
		return nil
	}
	return moduleBlocksByName[m.Name]
}

// ModelBlocksForFamily returns every model-specific block of a component family.
func ModelBlocksForFamily(id string) []*BlockDef {
	ensureModelBlocks()
	return familyBlocksByID[id]
}

// ModelBlocksForComponentModel returns init/read/write/irq blocks for one exact model.
func ModelBlocksForComponentModel(family, model string) []*BlockDef {
	ensureModelBlocks()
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

// SearchModelBlocks performs model-first search. Typing a model name (Ra-01,
// MQ-2, DHT11, ESP-01S, E22-400T22S, HC-SR501...) puts that model's own init
// and operation blocks at the top of the palette search results.
func SearchModelBlocks(query string) []*BlockDef {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	ensureModelBlocks()
	compactQ := strings.NewReplacer("-", "", "_", "", " ", "", "+", "p").Replace(q)
	results := []scoredModelBlock{}
	seeModule := map[string]bool{}
	groupFirst := map[string]int{}
	for _, d := range modelBlockList {
		modelLow := strings.ToLower(d.ModelName)
		nameLow := strings.ToLower(d.Name)
		score := 0
		switch {
		case modelLow == q:
			score = 120
		case strings.HasPrefix(modelLow, q):
			score = 100
		case strings.Contains(modelLow, q):
			score = 85
		case strings.Contains(strings.ReplaceAll(strings.ReplaceAll(modelLow, "-", ""), "_", ""), strings.ReplaceAll(compactQ, "-", "")):
			score = 78
		case strings.Contains(nameLow, q):
			score = 65
		default:
			hay := strings.ToLower(d.ModelVendor + " " + d.FamilyName + " " + d.FamilyIface + " " + d.Description)
			if d.ModelKind == "module" {
				if m := ModuleByName(d.ModelName); m != nil {
					hay += " " + strings.ToLower(m.Category+" "+m.CategoryName+" "+m.Chip+" "+m.VendorEN+" "+strings.Join(m.Aliases, " "))
				}
			}
			if strings.Contains(hay, q) {
				score = 35
			}
		}
		if score == 0 {
			continue
		}
		// Keep duplicate catalog-style entries from drowning results, but each
		// model still keeps all of its own init/config/send/recv/callback blocks.
		if d.ModelKind == "component" {
			key := strings.ToLower(d.FamilyID + "|" + d.ModelName)
			if seeModule[key] && score >= 65 {
				// already counted; all ops still appended
			}
			seeModule[key] = true
		}
		groupKey := d.ModelKind + "|" + d.FamilyID + "|" + d.ModelName
		gid, ok := groupFirst[groupKey]
		if !ok {
			gid = len(groupFirst)
			groupFirst[groupKey] = gid
		}
		results = append(results, scoredModelBlock{def: d, score: score, order: len(results), group: gid})
		if len(results) > 220 {
			break
		}
	}
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].score != results[j].score {
			return results[i].score > results[j].score
		}
		// Keep one model's init + config + send/recv + callbacks together so
		// partial queries like "Ra-0" never show only a wall of init blocks.
		if results[i].group != results[j].group {
			return results[i].group < results[j].group
		}
		// init first inside the same model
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