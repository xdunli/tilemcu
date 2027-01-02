package app

import (
	"fmt"
	"strings"
)

// PortDef describes one input or output port on a visual block.
type PortDef struct {
	ID   string
	Name string
}

// ParamDef describes one editable parameter in the inspector.
// Kind: text | number | select | checkbox | pin | module | component | routine | variable | code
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
	CatSignal     = "信号与测量"
	CatMotor      = "无刷电机"
	CatTool       = "工具逻辑"
	CatConfig     = "工程配置"
	CatNative     = "原生 C 代码"
)

var blockDefs []*BlockDef
var blockDefIndex map[string]*BlockDef

var blockCategories = []string{CatBasic, CatPeripheral, CatSignal, CatMotor, CatTool, CatConfig, CatNative}

func init() {
	// blockDefs descriptions embed module series lists, so the module catalog
	// must exist before buildBlockDefs runs (Go runs init functions in file
	// order, and blocks.go comes before module_catalog.go).
	if len(moduleDB) == 0 {
		moduleDB = buildModules()
	}
	if len(componentDB) == 0 {
		componentDB = buildComponents()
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

func boolParamValue(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func parseBoolParam(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on", "是", "开", "启用":
		return true
	}
	return false
}

func isVariableParamKey(key string) bool {
	switch key {
	case "variable", "result_var", "rssi_var", "snr_var", "payload_var", "src_var", "hops_var", "len_var":
		return true
	}
	return false
}

func isWirelessOpType(t string) bool {
	return strings.HasPrefix(t, "module.") || strings.HasPrefix(t, "lora.") || strings.HasPrefix(t, "lorawan.") || strings.HasPrefix(t, "gateway.") || t == "uwb.range"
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
	return strings.HasPrefix(t, "lora.") || strings.HasPrefix(t, "lorawan.") || strings.HasPrefix(t, "gateway.")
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
		if strings.HasPrefix(def.Type, "part.oled.") && strings.HasSuffix(def.Type, ".write_text") {
			if v := strings.TrimSpace(b.Params["value"]); v != "" {
				return def.Name + "：" + truncateText(v, 14)
			}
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
	case "var.define":
		return "新建变量 " + b.Params["name"] + " (" + b.Params["type"] + ")"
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
	case "lora.cad":
		return moduleNameOr(b.Params["module"], "Ra-01") + " CAD 信道活动检测"
	case "lorawan.config":
		return moduleNameOr(b.Params["module"], "Ra-08") + " LoRaWAN 配置"
	case "lorawan.join":
		return moduleNameOr(b.Params["module"], "Ra-08") + " LoRaWAN 入网"
	case "lorawan.send":
		return moduleNameOr(b.Params["module"], "Ra-08") + " LoRaWAN 发送"
	case "lorawan.recv":
		return moduleNameOr(b.Params["module"], "Ra-08") + " LoRaWAN 接收"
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
	case "at.http_request":
		return "AT HTTP " + truncateText(b.Params["host"]+b.Params["path"], 22)
	case "at.http_poll":
		return "轮询 JSON → " + b.Params["response"] + " · 状态→" + b.Params["variable"]
	case "flow.delay":
		if strings.TrimSpace(b.Params["ms"]) == "" {
			return "延时"
		}
		return "延时 " + strings.TrimSpace(b.Params["ms"]) + "ms"
	case "oled.init":
		return "OLED 初始化 · " + b.Params["interface"] + " · " + b.Params["bus"]
	case "oled.clear":
		return "OLED 清屏"
	case "oled.invert":
		if strings.TrimSpace(b.Params["mode"]) == "正常显示" {
			return "OLED 正常显示"
		}
		return "OLED 反色显示"
	case "oled.power":
		if strings.Contains(strings.TrimSpace(b.Params["mode"]), "关闭") {
			return "OLED 关闭显示"
		}
		return "OLED 开启显示"
	case "oled.contrast":
		val := strings.TrimSpace(b.Params["value"])
		if val == "" {
			val = "100"
		}
		return "OLED 亮度 " + val
	case "oled.show":
		prefix := "OLED 显示"
		if model := oledShowModel(b); model != "" {
			prefix = model + " OLED 显示"
		}
		if oledShowIsMultiline(b) {
			if model := oledShowModel(b); model != "" {
				prefix = model + " OLED 多行显示"
			} else {
				prefix = "OLED 多行显示"
			}
			return prefix + " " + truncateText(b.Params["text"], 14)
		}
		return prefix + " " + truncateText(b.Params["text"], 14)
	case "oled.font_ascii":
		return "导入全部 ASCII 字库"
	case "oled.font_chars":
		chars := strings.TrimSpace(b.Params["chars"])
		if chars == "" {
			return "按字符导入字库"
		}
		return "导入字库 " + truncateText(chars, 14)
	case "oled.font_pixel":
		ch := strings.TrimSpace(b.Params["char"])
		if ch == "" {
			ch = "★"
		}
		if strings.TrimSpace(b.Params["data"]) == "" {
			return "像素字模 · " + ch + " · 待绘制"
		}
		return "像素字模 · " + ch + " · " + firstNonEmpty(b.Params["size"], "16x16")
	case "oled.image":
		name := strings.TrimSpace(b.Params["symbol"])
		if name == "" {
			name = "图片"
		}
		if raw := strings.TrimSpace(b.Params["data"]); raw == "" {
			return "OLED 图片 · 待上传"
		}
		return "OLED 图片 · " + truncateText(name, 16)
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
	case "pwm.update":
		return "动态 PWM " + b.Params["frequency"] + "Hz / " + b.Params["duty"] + "%"
	case "pwm.stop":
		return "停止 PWM " + b.Params["instance"] + " " + b.Params["channel"]
	case "wave.start":
		return "波形 " + b.Params["waveform"] + " " + b.Params["freq_hz"] + "Hz"
	case "wave.update":
		return "调频调幅 " + b.Params["freq_hz"] + "Hz / " + b.Params["amp_pct"] + "%"
	case "wave.stop":
		return "停止波形输出"
	case "fourier.coeff":
		return "傅里叶 n=" + b.Params["harmonic"] + " 系数"
	case "scope.capture":
		return "示波器采集 " + b.Params["sample_count"] + " 点 " + b.Params["sample_rate_hz"] + "Hz"
	case "scope.measure":
		return "测量波形 Vpp/RMS/频率"
	case "scope.metric":
		return b.Params["variable"] + " ← " + b.Params["metric"]
	case "scope.fft":
		return "FFT 频谱分析 " + b.Params["sample_rate_hz"] + "Hz"
	case "scope.plot_oled":
		return "OLED 显示波形"
	case "scope.uart_dump":
		return "串口输出波形 " + b.Params["instance"]
	case "power.init":
		return "功耗仪初始化 VCH" + b.Params["v_channel"] + " ICH" + b.Params["i_channel"]
	case "power.measure":
		return "测量电压/电流/功率/电能"
	case "power.metric":
		return b.Params["variable"] + " ← " + b.Params["metric"]
	case "power.reset":
		return "电能累计清零"
	case "exti.attach":
		return "中断 " + b.Params["pin"] + " (" + b.Params["edge"] + ")"
	case "key.init":
		return "按键" + b.Params["index"] + " " + b.Params["pin"] + " · " + firstNonEmpty(b.Params["pull"], "上拉")
	case "key.scan":
		return "扫描按键"
	case "key.read":
		return b.Params["variable"] + " ← 按键" + b.Params["index"] + " " + truncateText(b.Params["metric"], 12)
	case "key.combo":
		return b.Params["variable"] + " ← 组合键 " + b.Params["keys"]
	case "keypad.init":
		m := strings.Split(strings.TrimSpace(b.Params["rows"]), ",")
		n := strings.Split(strings.TrimSpace(b.Params["cols"]), ",")
		return fmt.Sprintf("矩阵键盘 %d×%d", len(m), len(n))
	case "keypad.scan":
		return "扫描矩阵键盘"
	case "keypad.read":
		return b.Params["variable"] + " ← " + truncateText(b.Params["metric"], 12)
	case "uart.init":
		return b.Params["instance"] + " " + b.Params["baud"] + "bps"
	case "uart.send":
		return b.Params["instance"] + " 发送"
	case "uart.recv":
		return b.Params["instance"] + " 接收"
	case "tds.dual_poll":
		return "双路 TDS ← " + b.Params["instance"]
	case "vision.range_parse":
		return "解析 MaixCam 测距帧 ← " + b.Params["instance"]
	case "tjc.text":
		return b.Params["instance"] + " " + b.Params["object"] + ".txt"
	case "tjc.num":
		return b.Params["instance"] + " " + b.Params["object"] + ".val"
	case "tjc.pic":
		return b.Params["instance"] + " " + b.Params["object"] + ".pic"
	case "tjc.command":
		return b.Params["instance"] + " 指令 " + truncateText(b.Params["command"], 16)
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
			if def.FamilyID == "oled" && def.OpType == "component.write" {
				if v := strings.TrimSpace(b.Params["value"]); v != "" && b.Params["channel"] != "clear" && b.Params["channel"] != "brightness" {
					return "显示 " + truncateText(v, 24)
				}
			}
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
			s := "超时 " + b.Params["timeout_ms"] + "ms"
			if g := strings.TrimSpace(b.Params["grace_ms"]); g != "" && g != "500" {
				s += " · 收包宽限 " + g + "ms"
			}
			return s
		}
		s := "连续监听，收到消息触发回调"
		if w := strings.TrimSpace(b.Params["wait_ms"]); w != "" && w != "0" {
			s += " · 轮询 " + w + "ms"
		}
		if g := strings.TrimSpace(b.Params["grace_ms"]); g != "" && g != "500" {
			s += " · 收包宽限 " + g + "ms"
		}
		return s
	case "lora.sleep":
		return "模式：" + b.Params["mode"]
	case "uart.send":
		if strings.TrimSpace(b.Params["data"]) != "" || parseBoolParam(b.Params["cr"]) || parseBoolParam(b.Params["lf"]) || strings.TrimSpace(b.Params["tail"]) != "" {
			s := b.Params["data"]
			if parseBoolParam(b.Params["cr"]) {
				s += `\r`
			}
			if parseBoolParam(b.Params["lf"]) {
				s += `\n`
			}
			s += b.Params["tail"]
			return truncateText(s, 20)
		}
		return b.Params["length"] + " 字节"
	case "uart.recv":
		return "→ " + b.Params["variable"]
	case "tds.dual_poll":
		return "TDS1/TDS2 → " + b.Params["tds1_var"] + "," + b.Params["tds2_var"]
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
	case "lora.cad":
		return "信道活动 → " + b.Params["result_var"] + " · 超时 " + b.Params["timeout_ms"] + "ms"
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
	case "at.http_request":
		return b.Params["host"] + ":" + b.Params["port"] + b.Params["path"] + " · 超时 " + b.Params["timeout_ms"] + "ms → " + b.Params["variable"]
	case "at.http_poll":
		return "按行 JSON → " + b.Params["response"] + " · 0=等待 1=成功 -1=失败 → " + b.Params["variable"]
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
	case "oled.invert":
		if strings.TrimSpace(b.Params["mode"]) == "正常显示" {
			return "关闭硬件反色（0xA6），恢复白底黑字"
		}
		return "开启硬件反色（0xA7），黑底白字互换"
	case "oled.power":
		if strings.Contains(strings.TrimSpace(b.Params["mode"]), "关闭") {
			return "关闭 OLED 显示（0xAE），保留显存"
		}
		return "开启 OLED 显示（0xAF）"
	case "oled.contrast":
		val := strings.TrimSpace(b.Params["value"])
		if val == "" {
			val = "100"
		}
		return "OLED 硬件对比度 " + val + "（0~255）"
	case "oled.show":
		layout := "单行"
		if oledShowIsMultiline(b) {
			layout = "多行"
		}
		summary := layout + " · 第 " + b.Params["line"] + " 行 · " + b.Params["font"] + " · 列 " + b.Params["col"]
		if model := oledShowModel(b); model != "" {
			return model + " · " + summary
		}
		return summary
	case "oled.font_ascii":
		return "0x20 ~ 0x7E · 95 个可打印 ASCII"
	case "oled.font_chars":
		chars := strings.TrimSpace(b.Params["chars"])
		if chars == "" {
			return "输入需要导入字库的字符"
		}
		return "仅导入输入字符：" + truncateText(chars, 20)
	case "oled.font_pixel":
		ch := strings.TrimSpace(b.Params["char"])
		if ch == "" {
			ch = "★"
		}
		size := firstNonEmpty(strings.TrimSpace(b.Params["size"]), "16x16")
		if spec, ok := parseOLEDPixelFontBlock(b); ok {
			return fmt.Sprintf("自定义字模「%c」· %dx%d · %d 字节 · 写入 oled_font.c", spec.R, spec.W, spec.H, len(spec.Data))
		}
		return "自定义字模「" + ch + "」· " + size + " · 待打开像素画板绘制"
	case "oled.image":
		w := b.Params["width"]
		h := b.Params["height"]
		if w == "" {
			w = "128"
		}
		if h == "" {
			h = "64"
		}
		state := "待上传图片"
		if strings.TrimSpace(b.Params["data"]) != "" {
			state = "已生成点阵"
		}
		return w + "x" + h + " · " + state + " · 阈值 " + firstNonEmpty(b.Params["threshold"], "128")
	case "call.routine":
		if p != nil {
			if r := p.RoutineByID(b.Params["routine"]); r != nil {
				return "进入子程序 " + r.Name
			}
		}
		return "跳转到子程序画布"
	case "flow.set":
		return "首次出现时自动声明为 int"
	case "var.define":
		return b.Params["type"] + " " + b.Params["name"] + " = " + b.Params["init"]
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

// trimLiteralUARTEscape removes a trailing "\x" (backslash + esc) from s when
// that backslash is not itself escaped. It is used to migrate legacy block
// data that stored the two printable characters '\' 'r' / '\' 'n' at the end.
func trimLiteralUARTEscape(s string, esc byte) (string, bool) {
	if len(s) < 2 || s[len(s)-1] != esc {
		return s, false
	}
	j := len(s) - 2
	if s[j] != '\\' {
		return s, false
	}
	n := 1
	for k := j - 1; k >= 0 && s[k] == '\\'; k-- {
		n++
	}
	if n%2 == 0 {
		return s, false
	}
	return s[:j], true
}

func splitTrailingLineEnding(s string) (string, bool, bool) {
	if strings.HasSuffix(s, "\r\n") {
		return s[:len(s)-2], true, true
	}
	if strings.HasSuffix(s, "\n") {
		return s[:len(s)-1], false, true
	}
	if strings.HasSuffix(s, "\r") {
		return s[:len(s)-1], true, false
	}
	return s, false, false
}

func splitTrailingUARTRawLineEnding(s string) (string, bool, bool) {
	if rest, ok := trimLiteralUARTEscape(s, 'n'); ok {
		if rest2, ok2 := trimLiteralUARTEscape(rest, 'r'); ok2 {
			return rest2, true, true
		}
		return rest, false, true
	}
	if rest, ok := trimLiteralUARTEscape(s, 'r'); ok {
		return rest, true, false
	}
	return splitTrailingLineEnding(s)
}

func blockDescription(def *BlockDef) string {
	if def == nil {
		return ""
	}
	return def.Description
}
