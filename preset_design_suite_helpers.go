//go:build !js

package main

import "fmt"

// designSuiteBuilder is a small native-block mini DSL used by the 21 STM32
// course-design templates. It only emits ordinary TileMCU blocks and edges so
// every generated project stays fully editable and compilable.
type designSuiteBuilder struct {
	p    *Project
	r    *Routine
	init []*Block
}

type designSuiteFlow struct {
	d     *designSuiteBuilder
	first *Block
	last  *Block
	port  string
}

func newDesignSuiteBuilder(id, desc string) *designSuiteBuilder {
	p := NewProject(id, "STM32F103C8T6")
	p.Description = desc
	return &designSuiteBuilder{p: p, r: p.Main()}
}

func (d *designSuiteBuilder) link(from, fromPort, to, toPort string) {
	if from != "" && to != "" {
		d.p.AddEdge(d.r, from, fromPort, to, toPort)
	}
}

func (d *designSuiteBuilder) block(typ, label string, params map[string]string) *Block {
	b := d.p.AddBlock(d.r, typ, 0, 0)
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

func (d *designSuiteBuilder) addInit(typ, label string, params map[string]string) *Block {
	b := d.block(typ, label, params)
	if b != nil {
		d.init = append(d.init, b)
	}
	return b
}

func (d *designSuiteBuilder) varInt(name, init, desc string) {
	d.p.AddVariable(name, "int", init, desc)
}

func (d *designSuiteBuilder) comp(label, cid, inst, model string, kv map[string]string) *Block {
	params := map[string]string{
		"component": cid, "instance": inst, "model": model,
		"pin": "-", "bus": "GPIO", "address": "-",
	}
	for k, v := range kv {
		params[k] = v
	}
	return d.addInit("component.init", label, params)
}

func (d *designSuiteBuilder) gpio(label, cid, inst, model, pin string) *Block {
	return d.comp(label, cid, inst, model, map[string]string{"pin": pin, "bus": "GPIO"})
}

func (d *designSuiteBuilder) adc(label, cid, inst, model, pin string) *Block {
	return d.comp(label, cid, inst, model, map[string]string{"pin": pin, "bus": "ADC1"})
}

func (d *designSuiteBuilder) i2c(label, cid, inst, model, addr string) *Block {
	return d.comp(label, cid, inst, model, map[string]string{
		"pin": "-", "bus": "I2C1", "scl": "PB6", "sda": "PB7", "address": addr,
	})
}

func (d *designSuiteBuilder) uartComp(label, cid, inst, model, bus, tx, rx string) *Block {
	return d.comp(label, cid, inst, model, map[string]string{
		"pin": "-", "bus": bus, "tx": tx, "rx": rx,
	})
}

func (d *designSuiteBuilder) multiPin(label, cid, inst, model, pin, pin2, pin3 string) *Block {
	return d.comp(label, cid, inst, model, map[string]string{
		"pin": pin, "pin2": pin2, "pin3": pin3, "bus": "GPIO",
	})
}

func (d *designSuiteBuilder) oled() {
	d.addInit("oled.init", "OLED SSD1306 (I2C1 PB6/PB7 0x3C)", map[string]string{
		"instance": "oled1", "interface": "I2C", "bus": "I2C1", "address": "0x3C",
		"driver": "SSD1306", "width": "128", "height": "64",
		"scl": "PB6", "sda": "PB7",
	})
}

func (d *designSuiteBuilder) debugUART() {
	d.addInit("uart.init", "调试串口 USART1 (PA9/PA10 115200)", map[string]string{
		"instance": "USART1", "baud": "115200", "tx": "PA9", "rx": "PA10",
	})
}

func (d *designSuiteBuilder) wifi(bus, tx, rx, ssid, password, host, port string) {
	d.uartComp("WiFi 模块 ESP-01S ("+bus+")", "esp8266", "wifi1", "ESP-01S", bus, tx, rx)
	d.varInt("at_ok", "0", "ESP8266 AT 握手结果")
	d.varInt("wifi_ok", "0", "WiFi 连接结果")
	d.varInt("tcp_ok", "0", "TCP 服务器连接结果")
	d.varInt("tcp_sent", "0", "TCP 发送结果")
	d.addInit("at.command", "ESP8266: AT 握手", map[string]string{
		"instance": bus, "command": "AT", "expect": "OK", "timeout_ms": "1000", "variable": "at_ok", "response": "at_resp",
	})
	d.addInit("at.command", "ESP8266: 关闭回显", map[string]string{
		"instance": bus, "command": "ATE0", "expect": "OK", "timeout_ms": "1000", "variable": "at_ok",
	})
	d.addInit("at.wifi_join", "ESP8266: 连接路由器 "+ssid, map[string]string{
		"instance": bus, "ssid": ssid, "password": password, "timeout_ms": "8000", "variable": "wifi_ok",
	})
	d.addInit("at.tcp_connect", "ESP8266: 连接 TCP 服务器", map[string]string{
		"instance": bus, "host": host, "port": port, "timeout_ms": "4000", "variable": "tcp_ok",
	})
}

func (d *designSuiteBuilder) startLoop() *designSuiteFlow {
	var prev *Block
	for _, b := range d.init {
		if prev != nil {
			d.link(prev.ID, "out", b.ID, "in")
		}
		prev = b
	}
	loop := d.addInit("flow.loop", "主循环（上电初始化后周期执行）", map[string]string{"condition": "1"})
	if prev != nil && loop != nil {
		d.link(prev.ID, "out", loop.ID, "in")
	}
	return &designSuiteFlow{d: d, last: loop, port: "body"}
}

func (d *designSuiteBuilder) finish() *Project {
	d.p.AutoLayoutAll()
	d.p.NormalizeVariables()
	return d.p
}

func (s *designSuiteFlow) add(typ, label string, params map[string]string) *Block {
	b := s.d.block(typ, label, params)
	if b == nil {
		return nil
	}
	if s.last != nil {
		s.d.link(s.last.ID, s.port, b.ID, "in")
	} else {
		s.first = b
	}
	s.last = b
	s.port = "out"
	return b
}

func (s *designSuiteFlow) read(cid, inst, model, ch, varName string) *Block {
	return s.add("component.read", fmt.Sprintf("读取 %s（%s / %s）", varName, model, ch), map[string]string{
		"component": cid, "instance": inst, "model": model, "channel": ch, "variable": varName,
	})
}

func (s *designSuiteFlow) write(cid, inst, model, ch, value, label string) *Block {
	if label == "" {
		label = fmt.Sprintf("%s 输出（%s=%s）", inst, ch, value)
	}
	return s.add("component.write", label, map[string]string{
		"component": cid, "instance": inst, "model": model, "channel": ch, "value": value,
	})
}

func (s *designSuiteFlow) set(varName, expr string) *Block {
	return s.add("flow.set", fmt.Sprintf("计算 %s = %s", varName, expr), map[string]string{
		"variable": varName, "value": expr,
	})
}

func (s *designSuiteFlow) delay(ms string) *Block {
	return s.add("flow.delay", "延时 "+ms+" ms", map[string]string{"ms": ms})
}

func (s *designSuiteFlow) millis(varName string) *Block {
	return s.add("time.millis", "读取系统毫秒计时 "+varName, map[string]string{"variable": varName})
}

func (s *designSuiteFlow) oled(line int, text, args string) *Block {
	mode := "文本"
	if args != "" {
		mode = "自动"
	}
	return s.add("oled.show", fmt.Sprintf("OLED 第 %d 行：%s", line, text), map[string]string{
		"instance": "oled1", "line": fmt.Sprintf("%d", line), "col": "0",
		"text": text, "args": args, "mode": mode, "layout": "单行",
		"font": "16x16", "align": "左对齐",
	})
}

func (s *designSuiteFlow) log(format, args string) *Block {
	return s.add("uart.send", "串口上报状态", map[string]string{
		"instance": "USART1", "data": format, "args": args, "encoding": "GBK（串口助手默认）",
	})
}

func (s *designSuiteFlow) uartTo(inst, label, format, args string) *Block {
	return s.add("uart.send", label, map[string]string{
		"instance": inst, "data": format, "args": args, "encoding": "GBK（串口助手默认）",
	})
}

func (s *designSuiteFlow) wireless(inst, model, msg string) *Block {
	return s.write("wireless_uart", inst, model, "send", msg, "无线模块发送："+msg)
}

func (s *designSuiteFlow) tcpSend(bus, msg string) *Block {
	return s.add("at.tcp_send", "ESP8266 TCP 上报："+msg, map[string]string{
		"instance": bus, "data": msg, "variable": "tcp_sent",
	})
}

func (s *designSuiteFlow) ifDo(cond, label string, yes func(*designSuiteFlow), no func(*designSuiteFlow)) *Block {
	ifb := s.add("flow.if", label, map[string]string{"condition": cond})
	if yes != nil {
		y := &designSuiteFlow{d: s.d}
		yes(y)
		if y.first != nil {
			s.d.link(ifb.ID, "true", y.first.ID, "in")
		}
	}
	if no != nil {
		n := &designSuiteFlow{d: s.d}
		no(n)
		if n.first != nil {
			s.d.link(ifb.ID, "false", n.first.ID, "in")
		}
	}
	s.port = "next"
	return ifb
}

func (s *designSuiteFlow) fuzzy(out, setpoint, feedback, direction, kp, ki, kd string) *Block {
	return s.add("fuzzy_pid.step", "模糊 PID 控制 → "+out, map[string]string{
		"output_var": out, "setpoint": setpoint, "feedback": feedback,
		"direction": direction, "kp": kp, "ki": ki, "kd": kd,
		"out_min": "0", "out_max": "100", "integral_limit": "100",
		"deadband": "5", "e_range": "50", "ec_range": "20", "fuzzy_pct": "30", "sample_ms": "500",
	})
}

func (s *designSuiteFlow) pwmDynamic(timer, ch, pin, freq, dutyExpr string) *Block {
	return s.add("pwm.dynamic", "PWM 动态更新 "+timer+" "+ch+" ("+pin+")", map[string]string{
		"instance": timer, "channel": ch, "pin": pin, "frequency": freq, "duty": dutyExpr,
	})
}

func (d *designSuiteBuilder) pwmInit(timer, ch, pin, freq, duty string) *Block {
	return d.addInit("pwm.output", "PWM 初始化 "+timer+" "+ch+" ("+pin+")", map[string]string{
		"instance": timer, "channel": ch, "pin": pin, "frequency": freq, "duty": duty,
	})
}

func (s *designSuiteFlow) relayHyst(pin, input, on, off, activeHigh, minMs string) *Block {
	return s.add("relay.hysteresis", "继电器回差控制 "+pin, map[string]string{
		"pin": pin, "input": input, "on_threshold": on, "off_threshold": off,
		"active_high": activeHigh, "min_interval_ms": minMs,
	})
}
