//go:build !js || import_worker

package main

import (
	"strconv"
	"strings"
)

// classifyArduinoStatement recognizes deterministic Arduino / ESP8266 / C
// statements and maps them to real TileMCU visual blocks. Only statements whose
// arguments are fully represented by the target block's parameters are
// converted; anything dynamic falls back to lossless native code.
func (p *revParser) classifyArduinoStatement(raw string) *Block {
	stmt := strings.TrimSpace(raw)
	p.captureArduinoConst(stmt)
	if b := p.classifyArduinoCall(stmt); b != nil {
		return b
	}
	return p.classifyArduinoAssign(stmt)
}

// captureArduinoConst records simple numeric/pin constants so later calls like
// pinMode(ledPin, OUTPUT) or digitalWrite(LED_PIN, HIGH) can be mapped exactly.
func (p *revParser) captureArduinoConst(stmt string) {
	if p.arduinoConsts == nil {
		p.arduinoConsts = map[string]string{}
	}
	s := strings.TrimSpace(stmt)
	if strings.HasPrefix(s, "#define ") {
		fields := strings.Fields(s[len("#define "):])
		if len(fields) >= 2 && isCIdentifier(fields[0]) {
			p.arduinoConsts[fields[0]] = strings.TrimSpace(fields[1])
		}
		return
	}
	eq := strings.IndexByte(s, '=')
	if eq <= 0 || eq >= len(s)-1 || s[eq+1] == '=' {
		return
	}
	lhs := strings.TrimSpace(s[:eq])
	rhs := strings.Trim(strings.TrimSpace(s[eq+1:]), ";")
	if rhs == "" {
		return
	}
	// Record literal-like initializers (const or simple int/bool/pin/string).
	fields := strings.Fields(lhs)
	if len(fields) == 0 {
		return
	}
	name := fields[len(fields)-1]
	if !isCIdentifier(name) {
		return
	}
	_, isInt := parseCIntLiteral(rhs)
	_, isPin := arduinoPinName(rhs)
	_, isStr := decodeCStringExpr(rhs)
	if isInt || isPin || isStr {
		p.arduinoConsts[name] = rhs
	}
}

func (p *revParser) resolveArduinoConst(expr string) string {
	s := strings.TrimSpace(expr)
	for i := 0; i < 4; i++ {
		if v, ok := p.arduinoConsts[s]; ok && v != s {
			s = strings.TrimSpace(v)
			continue
		}
		break
	}
	return s
}

func (p *revParser) classifyArduinoCall(stmt string) *Block {
	name, args, ok := parseSimpleCallStatement(stmt)
	if !ok {
		return nil
	}
	mk := func(typ string, params map[string]string) *Block {
		p.stats.Matched++
		return p.newBlock(typ, params)
	}
	switch name {
	// ===== Arduino core GPIO =====
	case "pinMode":
		if len(args) == 2 {
			pin, ok1 := arduinoPinName(p.resolveArduinoConst(args[0]))
			mode, ok2 := arduinoPinMode(p.resolveArduinoConst(args[1]))
			if ok1 && ok2 {
				return mk("gpio.init", map[string]string{"pin": pin, "mode": mode})
			}
		}
	case "digitalWrite":
		if len(args) == 2 {
			pin, ok1 := arduinoPinName(p.resolveArduinoConst(args[0]))
			lv, ok2 := arduinoLevel(p.resolveArduinoConst(args[1]))
			if ok1 && ok2 {
				level := "低电平"
				if lv == 1 {
					level = "高电平"
				}
				return mk("gpio.write", map[string]string{"pin": pin, "level": level})
			}
		}
	case "digitalToggle":
		if len(args) == 1 {
			if pin, ok := arduinoPinName(p.resolveArduinoConst(args[0])); ok {
				return mk("gpio.toggle", map[string]string{"pin": pin})
			}
		}
	case "delay":
		if len(args) == 1 {
			if n, ok := parseCIntLiteral(args[0]); ok && n >= 0 {
				return mk("flow.delay", map[string]string{"ms": strconv.Itoa(n)})
			}
		}
	case "delayMicroseconds":
		if len(args) == 1 {
			if n, ok := parseCIntLiteral(args[0]); ok && n > 0 && n%1000 == 0 {
				return mk("flow.delay", map[string]string{"ms": strconv.Itoa(n / 1000)})
			}
		}
	case "Serial.begin":
		if len(args) >= 1 {
			if baud, ok := parseCIntLiteral(args[0]); ok && baud > 0 {
				return mk("uart.init", map[string]string{
					"instance": "UART0", "baud": strconv.Itoa(baud), "tx": "GPIO1", "rx": "GPIO3",
				})
			}
		}
	case "Serial.print", "Serial.println":
		if len(args) >= 1 {
			if data, ok := decodeCStringExpr(args[0]); ok {
				cr, lf := "0", "0"
				if name == "Serial.println" {
					cr, lf = "1", "1"
				}
				return mk("uart.send", map[string]string{
					"instance": "UART0", "data": data, "cr": cr, "lf": lf,
					"tail": "", "args": "", "encoding": "UTF-8",
				})
			}
		}

	// ===== ESP8266 native / Arduino WiFi =====
	case "WiFi.begin":
		if len(args) >= 1 {
			ssid, ok1 := decodeCStringExpr(p.resolveArduinoConst(args[0]))
			pass := ""
			if len(args) >= 2 {
				var ok2 bool
				pass, ok2 = decodeCStringExpr(p.resolveArduinoConst(args[1]))
				if !ok2 {
					pass = ""
				}
			}
			if ok1 {
				v := p.uniqueVar("wifi_ok")
				return mk("esp8266.wifi_connect", map[string]string{
					"ssid": ssid, "password": pass, "timeout_ms": "15000", "variable": v,
				})
			}
		}
	case "tile_esp8266_wifi_connect", "bsp_esp8266_wifi_connect":
		if len(args) == 3 {
			ssid, ok1 := decodeCStringExpr(args[0])
			pass, ok2 := decodeCStringExpr(args[1])
			timeout, ok3 := parseCIntLiteral(args[2])
			if ok1 && ok2 && ok3 {
				v := p.uniqueVar("wifi_ok")
				return mk("esp8266.wifi_connect", map[string]string{
					"ssid": ssid, "password": pass, "timeout_ms": strconv.Itoa(timeout), "variable": v,
				})
			}
		}
	case "tile_esp8266_tcp_connect", "bsp_esp8266_tcp_connect":
		if len(args) == 3 {
			host, ok1 := decodeCStringExpr(args[0])
			port, ok2 := parseCIntLiteral(args[1])
			timeout, ok3 := parseCIntLiteral(args[2])
			if ok1 && ok2 && ok3 {
				v := p.uniqueVar("tcp_ok")
				return mk("esp8266.tcp_connect", map[string]string{
					"host": host, "port": strconv.Itoa(port), "timeout_ms": strconv.Itoa(timeout), "variable": v,
				})
			}
		}
	case "tile_esp8266_tcp_send", "bsp_esp8266_tcp_send":
		if len(args) == 2 {
			data, ok1 := decodeCStringExpr(args[0])
			nl, ok2 := parseCIntLiteral(args[1])
			if ok1 && ok2 {
				newline := "否"
				if nl != 0 {
					newline = "是"
				}
				v := p.uniqueVar("tcp_sent")
				return mk("esp8266.tcp_send", map[string]string{
					"data": data, "newline": newline, "variable": v,
				})
			}
		}
	case "tile_esp8266_udp_send", "bsp_esp8266_udp_send":
		if len(args) == 3 {
			host, ok1 := decodeCStringExpr(args[0])
			port, ok2 := parseCIntLiteral(args[1])
			data, ok3 := decodeCStringExpr(args[2])
			if ok1 && ok2 && ok3 {
				v := p.uniqueVar("udp_ok")
				return mk("esp8266.udp_send", map[string]string{
					"host": host, "port": strconv.Itoa(port), "data": data, "variable": v,
				})
			}
		}
	case "tile_esp8266_http_request", "bsp_esp8266_http_request":
		if len(args) == 6 {
			method, ok1 := decodeCStringExpr(args[0])
			url, ok2 := decodeCStringExpr(args[1])
			body, ok3 := decodeCStringExpr(args[2])
			timeout, ok4 := parseCIntLiteral(args[3])
			if ok1 && ok2 && ok3 && ok4 {
				m := strings.ToUpper(method)
				if m != "GET" {
					m = "POST"
				}
				v := p.uniqueVar("http_ok")
				return mk("esp8266.http_request", map[string]string{
					"method": m, "url": url, "body": body, "timeout_ms": strconv.Itoa(timeout),
					"save_to": "http_resp", "variable": v,
				})
			}
		}
	case "tile_esp8266_mqtt_publish", "bsp_esp8266_mqtt_publish":
		if len(args) == 5 {
			broker, ok1 := decodeCStringExpr(args[0])
			port, ok2 := parseCIntLiteral(args[1])
			clientID, ok3 := decodeCStringExpr(args[2])
			topic, ok4 := decodeCStringExpr(args[3])
			payload, ok5 := decodeCStringExpr(args[4])
			if ok1 && ok2 && ok3 && ok4 && ok5 {
				v := p.uniqueVar("mqtt_ok")
				return mk("esp8266.mqtt_publish", map[string]string{
					"broker": broker, "port": strconv.Itoa(port), "client_id": clientID,
					"topic": topic, "payload": payload, "variable": v,
				})
			}
		}

	// ===== AT command layer (host MCU controlling external modules) =====
	case "tile_at_wifi_join", "bsp_at_wifi_join":
		if len(args) == 4 {
			inst, ok1 := decodeCStringExpr(args[0])
			ssid, ok2 := decodeCStringExpr(args[1])
			pass, ok3 := decodeCStringExpr(args[2])
			timeout, ok4 := parseCIntLiteral(args[3])
			if ok1 && ok2 && ok3 && ok4 {
				v := p.uniqueVar("wifi_ok")
				return mk("at.wifi_join", map[string]string{
					"instance": inst, "ssid": ssid, "password": pass,
					"timeout_ms": strconv.Itoa(timeout), "variable": v,
				})
			}
		}
	case "tile_at_tcp_connect", "bsp_at_tcp_connect":
		if len(args) == 4 {
			inst, ok1 := decodeCStringExpr(args[0])
			host, ok2 := decodeCStringExpr(args[1])
			port, ok3 := parseCIntLiteral(args[2])
			timeout, ok4 := parseCIntLiteral(args[3])
			if ok1 && ok2 && ok3 && ok4 {
				v := p.uniqueVar("tcp_ok")
				return mk("at.tcp_connect", map[string]string{
					"instance": inst, "host": host, "port": strconv.Itoa(port),
					"timeout_ms": strconv.Itoa(timeout), "variable": v,
				})
			}
		}
	case "tile_at_tcp_send", "bsp_at_tcp_send":
		if len(args) == 2 {
			inst, ok1 := decodeCStringExpr(args[0])
			data, ok2 := decodeCStringExpr(args[1])
			if ok1 && ok2 {
				v := p.uniqueVar("tcp_sent")
				return mk("at.tcp_send", map[string]string{"instance": inst, "data": data, "variable": v})
			}
		}
	case "tile_at_mqtt_publish", "bsp_at_mqtt_publish":
		if len(args) == 5 {
			inst, ok1 := decodeCStringExpr(args[0])
			topic, ok2 := decodeCStringExpr(args[1])
			payload, ok3 := decodeCStringExpr(args[2])
			qos, ok4 := parseCIntLiteral(args[3])
			timeout, ok5 := parseCIntLiteral(args[4])
			if ok1 && ok2 && ok3 && ok4 && ok5 {
				v := p.uniqueVar("mqtt_ok")
				return mk("at.mqtt_publish", map[string]string{
					"instance": inst, "topic": topic, "payload": payload,
					"qos": strconv.Itoa(qos), "timeout_ms": strconv.Itoa(timeout), "variable": v,
				})
			}
		}
	case "tile_at_command", "bsp_at_command":
		if len(args) >= 3 {
			inst, ok1 := decodeCStringExpr(args[0])
			cmd, ok2 := decodeCStringExpr(args[1])
			expect, ok3 := decodeCStringExpr(args[2])
			timeout := 1000
			if len(args) >= 4 {
				if n, ok := parseCIntLiteral(args[3]); ok && n > 0 {
					timeout = n
				}
			}
			if ok1 && ok2 && ok3 {
				v := p.uniqueVar("at_ok")
				return mk("at.command", map[string]string{
					"instance": inst, "command": cmd, "expect": expect,
					"timeout_ms": strconv.Itoa(timeout), "variable": v, "response": "at_resp",
				})
			}
		}
	}
	return nil
}

// classifyArduinoAssign converts `var = tile_esp8266_*(...);` style assignments
// into the corresponding visual block with the assigned variable name.
func (p *revParser) classifyArduinoAssign(stmt string) *Block {
	eq := strings.IndexByte(stmt, '=')
	if eq <= 0 || eq >= len(stmt)-1 || stmt[eq+1] == '=' {
		return nil
	}
	lhs := strings.TrimSpace(stmt[:eq])
	rhs := strings.TrimSpace(stmt[eq+1:])
	if !isCIdentifier(lhs) || !strings.HasSuffix(rhs, ";") {
		return nil
	}
	name, args, ok := parseSimpleCallStatement(rhs)
	if !ok {
		return nil
	}
	b := p.classifyArduinoCall(rhs)
	if b == nil {
		return nil
	}
	// Replace the auto-generated result variable with the actual LHS.
	for _, key := range []string{"variable"} {
		if _, exists := b.Params[key]; exists {
			b.Params[key] = lhs
		}
	}
	_ = name
	_ = args
	return b
}

func (p *revParser) uniqueVar(base string) string {
	used := map[string]bool{}
	for _, r := range p.proj.Routines {
		for _, b := range r.Blocks {
			if v := strings.TrimSpace(b.Params["variable"]); v != "" {
				used[v] = true
			}
		}
	}
	if !used[base] {
		return base
	}
	for i := 2; ; i++ {
		s := base + "_" + strconv.Itoa(i)
		if !used[s] {
			return s
		}
	}
}

// arduinoPinName maps Arduino ESP8266 / generic pin expressions to TileMCU pin names.
func arduinoPinName(expr string) (string, bool) {
	s := strings.TrimSpace(expr)
	upper := strings.ToUpper(s)
	switch {
	case strings.HasPrefix(upper, "D") && len(s) >= 2:
		if n, err := strconv.Atoi(s[1:]); err == nil && n >= 0 && n <= 15 {
			// NodeMCU D0..D8 map to GPIO16,5,4,0,2,14,12,13,15.
			mapD := []string{"GPIO16", "GPIO5", "GPIO4", "GPIO0", "GPIO2", "GPIO14", "GPIO12", "GPIO13", "GPIO15"}
			if n < len(mapD) {
				return mapD[n], true
			}
		}
	case strings.HasPrefix(upper, "GPIO"):
		if n, err := strconv.Atoi(strings.TrimPrefix(upper, "GPIO")); err == nil && n >= 0 && n <= 16 {
			return "GPIO" + strconv.Itoa(n), true
		}
	case isPlainInteger(s):
		if n, err := strconv.Atoi(s); err == nil && n >= 0 && n <= 16 {
			return "GPIO" + strconv.Itoa(n), true
		}
	case s == "A0":
		return "A0", true
	case len(s) >= 2 && (s[0] == 'P' || s[0] == 'p') && s[1] >= 'A' && s[1] <= 'G':
		if _, err := strconv.Atoi(s[2:]); err == nil {
			return upper, true
		}
	}
	return "", false
}

func arduinoPinMode(expr string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(expr)) {
	case "OUTPUT", "PIN_OUTPUT":
		return "推挽输出", true
	case "INPUT":
		return "浮空输入", true
	case "INPUT_PULLUP":
		return "上拉输入", true
	case "INPUT_PULLDOWN":
		return "下拉输入", true
	case "ANALOG":
		return "模拟输入", true
	}
	return "", false
}

func isPlainInteger(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func arduinoLevel(expr string) (int, bool) {
	switch strings.ToUpper(strings.TrimSpace(expr)) {
	case "HIGH", "TRUE", "1":
		return 1, true
	case "LOW", "FALSE", "0":
		return 0, true
	}
	return 0, false
}
