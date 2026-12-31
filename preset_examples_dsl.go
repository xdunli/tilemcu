//go:build !js

package main

import "fmt"

// The "示例库" project templates are real TileMCU block projects built from
// declarative specs. Every spec compiles to native blocks (no custom C blocks)
// and targets STM32F103C8T6 with the common pin map:
//
//	USART1 PA9/PA10  debug log (115200)
//	I2C1   PB6/PB7   SSD1306 OLED 0x3C + I2C sensors
//	USART2 PA2/PA3   WiFi / camera / second UART sensor
//	USART3 PB10/PB11 UART sensors / second UART module

type exVar struct {
	Name, Type, Init, Comment string
}

type exComp struct {
	Component, Instance, Model string
	Pin, Pin2, Pin3            string
	Bus, Address               string
	SCL, SDA                   string
	TX, RX                     string
	Label                      string
}

type exRead struct {
	Component, Instance, Model string
	Channel, Variable          string
	Comment, Label             string
}

type exAct struct {
	Type   string
	Label  string
	Params map[string]string
}

type exCond struct {
	Label, Condition string
	True, False      []exAct
}

type exKey struct {
	Index int
	Pin   string
	Label string
}

type exESP struct {
	Bus       string
	SSID      string
	Password  string
	Host      string
	Port      string
	CloudData string
}

type exLine struct {
	Text string
	Args string
}

type exSpec struct {
	ID            string
	Name          string
	Badge         string
	Desc          string
	NoDebugUART   bool
	Comps         []exComp
	Keys          []exKey
	Reads         []exRead
	ExtraReads    []exAct
	InitActs      []exAct
	PreActs       []exAct
	Conditions    []exCond
	OLED          []exLine
	Telemetry     string
	TelemetryArgs string
	PeriodMs      string
	Vars          []exVar
	ESP           *exESP
	KeypadRows    string
	KeypadCols    string
}

type exTpl struct {
	p     *Project
	r     *Routine
	vars  map[string]bool
	initY float32
	loopY float32
}

func newExTpl(id string) *exTpl {
	p := NewProject(id, "STM32F103C8T6")
	return &exTpl{p: p, r: p.Main(), vars: map[string]bool{}}
}

func (e *exTpl) add(typ, label string, x, y float32, params map[string]string) *Block {
	b := e.p.AddBlock(e.r, typ, x, y)
	if b == nil {
		return nil
	}
	if label != "" {
		b.Label = label
	}
	for k, v := range params {
		b.Params[k] = v
	}
	return b
}

func (e *exTpl) link(from, fromPort string, to *Block) {
	if to == nil {
		return
	}
	e.p.AddEdge(e.r, from, fromPort, to.ID, "in")
}

func (e *exTpl) chain(blocks ...*Block) {
	for i := 0; i+1 < len(blocks); i++ {
		if blocks[i] != nil && blocks[i+1] != nil {
			e.p.AddEdge(e.r, blocks[i].ID, "out", blocks[i+1].ID, "in")
		}
	}
}

func (e *exTpl) variable(name, typ, init, comment string) {
	name = trimSpace(name)
	if name == "" || e.vars[name] {
		return
	}
	e.vars[name] = true
	if typ == "" {
		typ = "int"
	}
	if init == "" {
		init = "0"
	}
	e.p.AddVariable(name, typ, init, comment)
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n' || s[start] == '\r') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n' || s[end-1] == '\r') {
		end--
	}
	return s[start:end]
}

func actBlock(typ, label string, params map[string]string) exAct {
	return exAct{Type: typ, Label: label, Params: params}
}

func actWrite(comp, inst, model, channel, value, label string) exAct {
	return exAct{Type: "component.write", Label: label, Params: map[string]string{
		"component": comp, "instance": inst, "model": model, "channel": channel, "value": value,
	}}
}

func actTcpSend(instance, data, label string) exAct {
	return exAct{Type: "at.tcp_send", Label: label, Params: map[string]string{
		"instance": instance, "data": data, "variable": "tcp_sent",
	}}
}

func (e *exTpl) blockForAct(a exAct, x, y float32) *Block {
	typ := a.Type
	if typ == "" {
		typ = "component.write"
	}
	return e.add(typ, a.Label, x, y, a.Params)
}

func (e *exTpl) initComponent(c exComp) *Block {
	pin := c.Pin
	if pin == "" {
		pin = "-"
	}
	bus := c.Bus
	if bus == "" {
		bus = "GPIO"
	}
	addr := c.Address
	if addr == "" {
		addr = "-"
	}
	params := map[string]string{
		"component": c.Component, "instance": c.Instance, "model": c.Model,
		"pin": pin, "bus": bus, "address": addr,
	}
	if c.Pin2 != "" {
		params["pin2"] = c.Pin2
	}
	if c.Pin3 != "" {
		params["pin3"] = c.Pin3
	}
	if c.SCL != "" {
		params["scl"] = c.SCL
	}
	if c.SDA != "" {
		params["sda"] = c.SDA
	}
	if c.TX != "" {
		params["tx"] = c.TX
	}
	if c.RX != "" {
		params["rx"] = c.RX
	}
	label := c.Label
	if label == "" {
		label = fmt.Sprintf("%s %s (%s)", c.Instance, c.Model, pin)
	}
	e.initY += 76
	return e.add("component.init", label, 40, e.initY, params)
}

func (e *exTpl) buildBranch(ifBlock *Block, port string, acts []exAct, startY float32) {
	if ifBlock == nil {
		return
	}
	if len(acts) == 0 {
		e.loopY += 72
		noop := e.add("flow.delay", "无需动作（10ms）", 1040, e.loopY, map[string]string{"ms": "10"})
		e.link(ifBlock.ID, port, noop)
		return
	}
	var prev *Block
	for i, a := range acts {
		e.loopY += 72
		b := e.blockForAct(a, 1040+float32(i%2)*320, e.loopY)
		if i == 0 {
			e.link(ifBlock.ID, port, b)
		} else {
			e.chain(prev, b)
		}
		prev = b
	}
}

func buildExampleTemplate(spec exSpec) *Project {
	if spec.ID == "" {
		return nil
	}
	e := newExTpl(spec.ID)
	e.p.Description = spec.Desc
	desc := func(n, t, init, c string) { e.variable(n, t, init, c) }
	for _, v := range spec.Vars {
		desc(v.Name, v.Type, v.Init, v.Comment)
	}

	var initBlocks []*Block
	addInit := func(b *Block) {
		if b != nil {
			initBlocks = append(initBlocks, b)
		}
	}

	// ---- Debug UART ----
	if !spec.NoDebugUART {
		e.initY += 76
		addInit(e.add("uart.init", "USART1 调试串口 115200 (PA9/PA10)", 40, e.initY, map[string]string{
			"instance": "USART1", "baud": "115200", "tx": "PA9", "rx": "PA10",
		}))
	}

	// ---- OLED (I2C1 PB6/PB7, same bus as I2C sensors) ----
	e.initY += 76
	addInit(e.add("oled.init", "OLED SSD1306 128x64 (I2C1 PB6/PB7 0x3C)", 40, e.initY, map[string]string{
		"instance": "ssd1306", "interface": "I2C", "bus": "I2C1", "address": "0x3C", "driver": "SSD1306",
		"width": "128", "height": "64", "scl": "PB6", "sda": "PB7", "sck": "", "mosi": "", "miso": "", "cs": "",
	}))
	e.initY += 76
	addInit(e.add("oled.font_ascii", "导入 ASCII 字库（数字/字母/符号）", 40, e.initY, map[string]string{}))
	e.initY += 76
	addInit(e.add("oled.clear", "开机清屏", 40, e.initY, map[string]string{"instance": "ssd1306"}))

	// ---- ESP8266 WiFi AT (optional) ----
	if spec.ESP != nil {
		esp := spec.ESP
		bus := esp.Bus
		if bus == "" {
			bus = "USART2"
		}
		tx, rx := "PA2", "PA3"
		if bus == "USART3" {
			tx, rx = "PB10", "PB11"
		}
		if bus == "USART1" {
			tx, rx = "PA9", "PA10"
		}
		e.initY += 76
		addInit(e.add("uart.init", "ESP-01S AT 串口 "+bus+" 115200 ("+tx+"/"+rx+")", 40, e.initY, map[string]string{
			"instance": bus, "baud": "115200", "tx": tx, "rx": rx,
		}))
		e.initY += 76
		addInit(e.add("component.init", "ESP-01S WiFi AT 模组 ("+bus+")", 40, e.initY, map[string]string{
			"component": "esp8266", "instance": "wifi1", "model": "ESP-01S", "pin": "-", "bus": bus, "address": "-",
		}))
		ssid := esp.SSID
		if ssid == "" {
			ssid = "TileMCU_WiFi"
		}
		pwd := esp.Password
		if pwd == "" {
			pwd = "12345678"
		}
		host := esp.Host
		if host == "" {
			host = "192.168.1.100"
		}
		port := esp.Port
		if port == "" {
			port = "8080"
		}
		e.initY += 76
		addInit(e.add("at.command", "ESP8266 AT 握手", 40, e.initY, map[string]string{
			"instance": bus, "command": "AT", "expect": "OK", "timeout_ms": "1000", "variable": "at_ok", "response": "at_resp",
		}))
		e.initY += 76
		addInit(e.add("at.wifi_join", "ESP-01S 连接 WiFi 热点", 40, e.initY, map[string]string{
			"instance": bus, "ssid": ssid, "password": pwd, "timeout_ms": "15000", "variable": "wifi_ok",
		}))
		e.initY += 76
		addInit(e.add("at.tcp_connect", "连接服务器 TCP（按实际修改 IP/端口）", 40, e.initY, map[string]string{
			"instance": bus, "host": host, "port": port, "timeout_ms": "5000", "variable": "tcp_ok",
		}))
		desc("at_ok", "int", "0", "ESP8266 AT 握手结果")
		desc("wifi_ok", "int", "0", "WiFi 连接结果")
		desc("tcp_ok", "int", "0", "TCP 连接结果")
		desc("tcp_sent", "int", "0", "最近一次 TCP 上报结果")
	}

	// ---- Keypad (optional) ----
	if spec.KeypadRows != "" && spec.KeypadCols != "" {
		e.initY += 76
		addInit(e.add("keypad.init", "4x4 矩阵键盘初始化", 40, e.initY, map[string]string{
			"rows": spec.KeypadRows, "cols": spec.KeypadCols,
			"active": "低电平有效（按下接地）", "debounce_ms": "20", "long_ms": "800", "double_ms": "0",
		}))
	}

	// ---- Independent keys ----
	for _, k := range spec.Keys {
		idx := k.Index
		e.initY += 76
		label := k.Label
		if label == "" {
			label = fmt.Sprintf("独立按键 KEY%d (%s)", idx+1, k.Pin)
		}
		addInit(e.add("key.init", label, 40, e.initY, map[string]string{
			"index": fmt.Sprintf("%d", idx), "pin": k.Pin,
			"active": "低电平有效（按下接地）", "pull": "内部上拉",
			"debounce_ms": "20", "long_ms": "800", "double_ms": "0",
		}))
	}

	// ---- Components ----
	for _, c := range spec.Comps {
		addInit(e.initComponent(c))
	}
	// ---- Extra init blocks (power.init, keypad, etc.) ----
	for _, a := range spec.InitActs {
		e.initY += 76
		addInit(e.blockForAct(a, 40, e.initY))
	}

	for _, b := range initBlocks {
		if b != nil {
			// chain in order
		}
	}
	e.chain(initBlocks...)
	lastInit := initBlocks[len(initBlocks)-1]

	// ---- Main loop ----
	loop := e.add("flow.loop", "主循环（周期采集 / 控制 / 显示 / 上报）", 420, 40, map[string]string{"condition": "1"})
	if lastInit != nil && loop != nil {
		e.link(lastInit.ID, "out", loop)
	}

	var body []*Block
	// Reads
	for _, r := range spec.Reads {
		e.loopY += 70
		params := map[string]string{
			"component": r.Component, "instance": r.Instance, "model": r.Model,
			"channel": r.Channel, "variable": r.Variable,
		}
		label := r.Label
		if label == "" {
			label = "读取 " + r.Instance + " " + r.Channel + " → " + r.Variable
		}
		body = append(body, e.add("component.read", label, 620, e.loopY, params))
		desc(r.Variable, "int", "0", r.Comment)
	}
	// Key reads
	for _, k := range spec.Keys {
		e.loopY += 70
		v := fmt.Sprintf("key%d_event", k.Index)
		params := map[string]string{
			"index":    fmt.Sprintf("%d", k.Index),
			"metric":   "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)",
			"variable": v,
		}
		body = append(body, e.add("key.read", fmt.Sprintf("读取 KEY%d 事件", k.Index+1), 620, e.loopY, params))
		desc(v, "int", "0", fmt.Sprintf("KEY%d 触发事件", k.Index+1))
	}
	// Extra reads (keypad.read, etc.)
	for _, a := range spec.ExtraReads {
		e.loopY += 70
		b := e.blockForAct(a, 620, e.loopY)
		body = append(body, b)
		if v := a.Params["variable"]; v != "" {
			desc(v, "int", "0", a.Label)
		}
	}
	// Pre-loop actions (fuzzy PID, scope capture/FFT, power measure, car.init? no init)
	for _, a := range spec.PreActs {
		e.loopY += 72
		body = append(body, e.blockForAct(a, 860, e.loopY))
		if v := a.Params["output_var"]; v != "" {
			desc(v, "int", "0", a.Label)
		}
		if v := a.Params["variable"]; v != "" {
			desc(v, "int", "0", a.Label)
		}
	}

	// Chain body first: loop.body -> first body block
	if len(body) > 0 {
		e.link(loop.ID, "body", body[0])
		e.chain(body...)
	}

	// Conditions
	conds := append([]exCond{}, spec.Conditions...)
	if spec.ESP != nil && spec.ESP.CloudData != "" {
		espBus := spec.ESP.Bus
		if espBus == "" {
			espBus = "USART2"
		}
		conds = append(conds, exCond{
			Label: "ESP-01S 周期性上报云端", Condition: "tcp_ok == 1",
			True: []exAct{actTcpSend(espBus, spec.ESP.CloudData, "ESP-01S 上报云端数据")},
		})
	}
	var prevCond *Block
	var lastCond *Block
	for _, c := range conds {
		e.loopY += 76
		ifB := e.add("flow.if", c.Label, 1120, e.loopY, map[string]string{"condition": c.Condition})
		if prevCond == nil {
			if len(body) > 0 {
				e.link(body[len(body)-1].ID, "out", ifB)
			} else {
				e.link(loop.ID, "body", ifB)
			}
		} else {
			e.link(prevCond.ID, "next", ifB)
		}
		e.buildBranch(ifB, "true", c.True, 0)
		e.buildBranch(ifB, "false", c.False, 0)
		prevCond = ifB
		lastCond = ifB
	}

	// OLED display blocks
	baseY := e.loopY + 90
	var oledBlocks []*Block
	if len(spec.OLED) > 0 {
		for i, l := range spec.OLED {
			mode := "自动"
			if l.Args == "" && !containsFormatVerb(l.Text) {
				mode = "文本"
			}
			b := e.add("oled.show", fmt.Sprintf("OLED 第 %d 行：%s", i+1, l.Text), 620, baseY+float32(i)*68, map[string]string{
				"instance": "", "layout": "单行", "text": l.Text, "args": l.Args,
				"mode": mode, "font": "8x16", "line": fmt.Sprintf("%d", i+1), "col": "0", "align": "左对齐",
			})
			oledBlocks = append(oledBlocks, b)
		}
	} else {
		title := spec.Badge
		if title == "" {
			title = spec.ID
		}
		oledBlocks = append(oledBlocks, e.add("oled.show", "OLED 标题", 620, baseY, map[string]string{
			"instance": "", "layout": "单行", "mode": "文本", "text": title, "font": "8x16", "line": "1", "col": "0", "align": "左对齐",
		}))
	}

	// Telemetry
	var telBlocks []*Block
	if spec.Telemetry != "" {
		telBlocks = append(telBlocks, e.add("uart.send", "USART1 周期上报数据", 620, baseY+float32(len(oledBlocks))*68+30, map[string]string{
			"instance": "USART1", "encoding": "GBK（串口助手默认）",
			"data": spec.Telemetry + "\r\n", "args": spec.TelemetryArgs,
		}))
	}

	delayMs := spec.PeriodMs
	if delayMs == "" {
		delayMs = "1000"
	}
	delay := e.add("flow.delay", delayMs+"ms 周期", 620, baseY+float32(len(oledBlocks)+len(telBlocks))*68+70, map[string]string{"ms": delayMs})

	tail := append([]*Block{}, oledBlocks...)
	tail = append(tail, telBlocks...)
	tail = append(tail, delay)
	if len(tail) > 0 {
		if lastCond != nil {
			e.link(lastCond.ID, "next", tail[0])
		} else if len(body) > 0 {
			e.link(body[len(body)-1].ID, "out", tail[0])
		} else {
			e.link(loop.ID, "body", tail[0])
		}
		e.chain(tail...)
	}

	e.p.NormalizeVariables()
	return e.p
}

func containsFormatVerb(s string) bool {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '%' {
			c := s[i+1]
			if c == 'd' || c == 'u' || c == 'x' || c == 's' || c == 'f' || c == '%' {
				return true
			}
		}
	}
	return false
}
