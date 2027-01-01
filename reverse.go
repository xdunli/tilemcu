//go:build !js || import_worker

package main

import (
	"strconv"
	"strings"
)

// ReverseStats counts how many statements were converted into visual blocks and
// how many fell back to lossless native C blocks.
type ReverseStats struct {
	Matched  int
	Fallback int
}

// revChain is a parsed statement chain; tailPort is the output port of the
// tail block ("out" / "next" / "exit"). terminated means the chain ends with
// return/break/continue and has no outgoing flow port.
type revChain struct {
	entry      string
	tail       string
	tailPort   string
	terminated bool
}

type revCursor struct {
	src string
	pos int
	end int
}

type revParser struct {
	proj          *Project
	r             *Routine
	known         map[string]string // C function name -> routine ID
	arduinoConsts map[string]string // literal constants seen in current routine
	stats         ReverseStats
}

// ParseImportedBody converts a C function body into TileMCU blocks. Any
// statement that cannot be safely modeled is preserved verbatim as a native
// code.raw block, so import → export never drops logic.
func ParseImportedBody(proj *Project, r *Routine, body string, known map[string]string) ReverseStats {
	r.Blocks = []*Block{}
	r.Edges = []Edge{}
	p := &revParser{proj: proj, r: r, known: known}
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "\n")
	p.parseStatements(&revCursor{src: body, pos: 0, end: len(body)})
	if len(r.Blocks) == 0 && strings.TrimSpace(body) != "" {
		b := p.newBlock("code.raw", map[string]string{"code": strings.TrimSpace(body)})
		p.stats.Fallback++
		_ = b
	}
	return p.stats
}

func (p *revParser) newBlock(typ string, params map[string]string) *Block {
	if params == nil {
		params = map[string]string{}
	}
	b := &Block{
		ID:     p.proj.NextBlockID(),
		Type:   typ,
		Params: params,
	}
	if def := BlockDefByType(typ); def != nil {
		b.Label = def.Name
	}
	p.r.Blocks = append(p.r.Blocks, b)
	return b
}

func (p *revParser) connect(from, fromPort, to string) {
	if from == "" || to == "" || fromPort == "" {
		return
	}
	p.proj.AddEdge(p.r, from, fromPort, to, "in")
}

func (p *revParser) parseStatements(c *revCursor) revChain {
	var chain revChain
	for {
		skipRevWS(c)
		if c.pos >= c.end {
			break
		}
		if c.src[c.pos] == ';' {
			c.pos++
			continue
		}
		ch := p.parseOne(c)
		if ch.entry == "" {
			if ch.terminated {
				chain.terminated = true
				break
			}
			continue
		}
		if chain.entry == "" {
			chain = ch
		} else {
			if !chain.terminated && chain.tail != "" {
				p.connect(chain.tail, chain.tailPort, ch.entry)
			}
			chain.tail = ch.tail
			chain.tailPort = ch.tailPort
			chain.terminated = ch.terminated
		}
		if chain.terminated {
			if hasCodeContent(c.src[c.pos:c.end]) {
				// Statements after an unconditional return/break/continue are
				// unreachable; fold them verbatim into the tail block so code
				// text is preserved at the same location.
				if p.foldRemainderIntoRaw(chain.tail, strings.TrimSpace(c.src[c.pos:c.end])) {
					chain.terminated = false
					chain.tailPort = "out"
					c.pos = c.end
				}
			}
			break
		}
	}
	return chain
}

func (p *revParser) foldRemainderIntoRaw(tailID, rest string) bool {
	b := p.r.BlockByID(tailID)
	if b == nil {
		return false
	}
	raw := b.Params["_raw"]
	if raw == "" {
		return false
	}
	b.Type = "code.raw"
	b.Label = ""
	b.Params = map[string]string{"code": raw + "\n" + rest}
	return true
}

func skipRevWS(c *revCursor) {
	c.pos = skipWSComments(c.src, c.pos, c.end)
}

func skipWSComments(src string, i, end int) int {
	for i < end {
		ch := src[i]
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '\f' || ch == '\v' {
			i++
			continue
		}
		if i+1 < end && ch == '/' && src[i+1] == '/' {
			i += 2
			for i < end && src[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < end && ch == '/' && src[i+1] == '*' {
			i += 2
			for i+1 < end && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			if i+1 < end {
				i += 2
			} else {
				i = end
			}
			continue
		}
		break
	}
	return i
}

// scanBalanced starts at src[start] == open and returns the index right after
// the matching close delimiter.
func scanBalanced(src string, start, end int, open, close byte) (int, bool) {
	if start >= end || src[start] != open {
		return start, false
	}
	depth := 0
	for i := start; i < end; {
		ch := src[i]
		if i+1 < end && ch == '/' && src[i+1] == '/' {
			i += 2
			for i < end && src[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < end && ch == '/' && src[i+1] == '*' {
			i += 2
			for i+1 < end && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			if i+1 < end {
				i += 2
			} else {
				return start, false
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote := ch
			i++
			for i < end {
				if src[i] == '\\' {
					i += 2
					continue
				}
				if src[i] == quote {
					i++
					break
				}
				i++
			}
			continue
		}
		if ch == open {
			depth++
		} else if ch == close {
			depth--
			if depth == 0 {
				return i + 1, true
			}
		}
		i++
	}
	return start, false
}

func matchKeywordAt(src string, i, end int, kw string) bool {
	if i < 0 || i+len(kw) > end {
		return false
	}
	if src[i:i+len(kw)] != kw {
		return false
	}
	if i > 0 && isIdentChar(src[i-1]) {
		return false
	}
	if i+len(kw) < len(src) && isIdentChar(src[i+len(kw)]) {
		return false
	}
	return true
}

func isIdentChar(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func isCIdentifier(s string) bool {
	if s == "" || !isASCIIIdentStart(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isIdentChar(s[i]) {
			return false
		}
	}
	return !cKeywords[s]
}

// isDottedCIdent reports whether s is a dotted identifier/keyword chain such
// as Serial.begin or WiFiClient.print (used by Arduino C++ libraries).
func isDottedCIdent(s string) bool {
	if s == "" {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if !isCIdentifier(strings.TrimSpace(part)) {
			return false
		}
	}
	return true
}

// scanStatementEnd returns the index right after the next top-level ';'.
func scanStatementEnd(src string, start, end int) int {
	paren, bracket, brace := 0, 0, 0
	for i := start; i < end; {
		ch := src[i]
		if i+1 < end && ch == '/' && src[i+1] == '/' {
			i += 2
			for i < end && src[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < end && ch == '/' && src[i+1] == '*' {
			i += 2
			for i+1 < end && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			if i+1 < end {
				i += 2
			} else {
				return end
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote := ch
			i++
			for i < end {
				if src[i] == '\\' {
					i += 2
					continue
				}
				if src[i] == quote {
					i++
					break
				}
				i++
			}
			continue
		}
		switch ch {
		case '(':
			paren++
		case ')':
			if paren > 0 {
				paren--
			}
		case '[':
			bracket++
		case ']':
			if bracket > 0 {
				bracket--
			}
		case '{':
			brace++
		case '}':
			if brace > 0 {
				brace--
			}
		case ';':
			if paren == 0 && bracket == 0 && brace == 0 {
				return i + 1
			}
		}
		i++
	}
	return end
}

func hasCodeContent(s string) bool {
	clean := stripCComments(s)
	clean = strings.Trim(clean, " \t\r\n;")
	return clean != ""
}

func (p *revParser) parseOne(c *revCursor) revChain {
	skipRevWS(c)
	if c.pos >= c.end {
		return revChain{}
	}
	start := c.pos
	ch := c.src[c.pos]

	if ch == 'W' || ch == 'H' {
		if chn, ok := p.parseHTTPClientSequence(c); ok {
			return chn
		}
		c.pos = start
	}

	if ch == '{' {
		end, ok := scanBalanced(c.src, c.pos, c.end, '{', '}')
		if !ok {
			return p.consumeRaw(c)
		}
		inner := &revCursor{src: c.src, pos: c.pos + 1, end: end - 1}
		chain := p.parseStatements(inner)
		c.pos = end
		return chain
	}
	if ch == '#' {
		lineEnd := c.pos
		for lineEnd < c.end && c.src[lineEnd] != '\n' {
			lineEnd++
		}
		raw := strings.TrimSpace(c.src[c.pos:lineEnd])
		c.pos = lineEnd
		if raw == "" {
			return revChain{}
		}
		return p.rawStatement(raw)
	}

	if matchKeywordAt(c.src, c.pos, c.end, "if") {
		if chn, ok := p.parseIf(c); ok {
			return chn
		}
		c.pos = start
		return p.consumeRaw(c)
	}
	if matchKeywordAt(c.src, c.pos, c.end, "while") {
		if chn, ok := p.parseWhile(c); ok {
			return chn
		}
		c.pos = start
		return p.consumeRaw(c)
	}
	if matchKeywordAt(c.src, c.pos, c.end, "for") {
		if chn, ok := p.parseFor(c); ok {
			return chn
		}
		c.pos = start
		return p.consumeRaw(c)
	}
	if matchKeywordAt(c.src, c.pos, c.end, "switch") {
		if chn, ok := p.parseSwitch(c); ok {
			return chn
		}
		c.pos = start
		return p.consumeRaw(c)
	}
	if matchKeywordAt(c.src, c.pos, c.end, "return") {
		after := skipWSComments(c.src, c.pos+len("return"), c.end)
		semi := scanStatementEnd(c.src, after, c.end)
		if semi <= c.end && semi > after && c.src[semi-1] == ';' {
			val := strings.TrimSpace(c.src[after : semi-1])
			raw := strings.TrimSpace(c.src[start:semi])
			c.pos = semi
			b := p.newBlock("flow.return", map[string]string{"value": val, "_raw": raw})
			p.stats.Matched++
			return revChain{entry: b.ID, tail: b.ID, terminated: true}
		}
		return p.consumeRaw(c)
	}
	if matchKeywordAt(c.src, c.pos, c.end, "break") || matchKeywordAt(c.src, c.pos, c.end, "continue") {
		kw := "break"
		if matchKeywordAt(c.src, c.pos, c.end, "continue") {
			kw = "continue"
		}
		after := skipWSComments(c.src, c.pos+len(kw), c.end)
		if after < c.end && c.src[after] == ';' {
			raw := kw + ";"
			c.pos = after + 1
			typ := "flow." + kw
			b := p.newBlock(typ, map[string]string{"_raw": raw})
			p.stats.Matched++
			return revChain{entry: b.ID, tail: b.ID, terminated: true}
		}
		return p.consumeRaw(c)
	}
	if ch == 'G' {
		if chn, ok := p.parseHALGpioInit(c); ok {
			return chn
		}
	}
	return p.consumeRaw(c)
}

// parseHALGpioInit recognizes the standard CubeMX HAL GPIO initialization
// sequence:
//
//	GPIO_InitTypeDef GPIO_InitStruct = {0};
//	GPIO_InitStruct.Pin = GPIO_PIN_5;
//	GPIO_InitStruct.Mode = GPIO_MODE_OUTPUT_PP;
//	GPIO_InitStruct.Pull = GPIO_NOPULL;
//	GPIO_InitStruct.Speed = GPIO_SPEED_FREQ_LOW;
//	HAL_GPIO_Init(GPIOA, &GPIO_InitStruct);
//
// Only exact single-pin sequences are converted; anything ambiguous falls back
// to verbatim native code. The cursor is advanced only on success.
func (p *revParser) parseHALGpioInit(c *revCursor) (revChain, bool) {
	tmp := &revCursor{src: c.src, pos: c.pos, end: c.end}
	structName := ""
	fields := map[string]string{}
	sawDecl := false
	sawStmt := false
	for {
		skipRevWS(tmp)
		if tmp.pos >= tmp.end {
			return revChain{}, false
		}
		start := tmp.pos
		end := scanStatementEnd(tmp.src, start, tmp.end)
		if end <= start || end > tmp.end || tmp.src[end-1] != ';' {
			return revChain{}, false
		}
		stmt := strings.TrimSpace(tmp.src[start:end])
		if name, args, ok := parseSimpleCallStatement(stmt); ok {
			if name != "HAL_GPIO_Init" || len(args) != 2 || len(fields) == 0 || structName == "" || !sawStmt {
				return revChain{}, false
			}
			ref := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(args[1]), "&"))
			if ref != structName {
				return revChain{}, false
			}
			pin, okPin := halGpioPinName(args[0], fields["Pin"])
			mode, okMode := halGpioMode(fields["Mode"], fields["Pull"])
			if !okPin || !okMode {
				return revChain{}, false
			}
			// Require a recognized Pin + Mode assignment; Pull/Speed optional.
			if _, ok := fields["Pin"]; !ok {
				return revChain{}, false
			}
			if _, ok := fields["Mode"]; !ok {
				return revChain{}, false
			}
			tmp.pos = end
			c.pos = tmp.pos
			b := p.newBlock("gpio.init", map[string]string{"pin": pin, "mode": mode})
			p.stats.Matched++
			return revChain{entry: b.ID, tail: b.ID, tailPort: "out"}, true
		}
		// Optional declaration "GPIO_InitTypeDef GPIO_InitStruct = {0};"
		if !sawStmt && !sawDecl && strings.HasPrefix(stmt, "GPIO_InitTypeDef") && strings.Contains(stmt, "=") {
			sawDecl = true
			tmp.pos = end
			continue
		}
		if strings.HasPrefix(stmt, "GPIO_InitTypeDef") {
			return revChain{}, false
		}
		// Assignment "GPIO_InitStruct.<Field> = <expr>;"
		assign := strings.TrimSuffix(stmt, ";")
		eq := strings.IndexByte(assign, '=')
		if eq <= 0 {
			return revChain{}, false
		}
		lhs := strings.TrimSpace(assign[:eq])
		rhs := strings.TrimSpace(assign[eq+1:])
		if strings.ContainsAny(rhs, "=") && strings.Contains(rhs, "==") {
			return revChain{}, false
		}
		dot := strings.IndexByte(lhs, '.')
		if dot <= 0 || strings.Contains(lhs[dot+1:], ".") {
			return revChain{}, false
		}
		id := strings.TrimSpace(lhs[:dot])
		field := strings.TrimSpace(lhs[dot+1:])
		if !isCIdentifier(id) || !isCIdentifier(field) {
			return revChain{}, false
		}
		switch field {
		case "Pin", "Mode", "Pull", "Speed":
		default:
			return revChain{}, false
		}
		if _, dup := fields[field]; dup {
			return revChain{}, false
		}
		if structName == "" {
			structName = id
		} else if structName != id {
			return revChain{}, false
		}
		if rhs == "" {
			return revChain{}, false
		}
		fields[field] = rhs
		sawStmt = true
		tmp.pos = end
	}
}

func halGpioPinName(portExpr, pinExpr string) (string, bool) {
	port := strings.ToUpper(strings.TrimSpace(portExpr))
	if len(port) != 5 || !strings.HasPrefix(port, "GPIO") {
		return "", false
	}
	letter := port[4]
	if letter < 'A' || letter > 'K' {
		return "", false
	}
	pinExpr = strings.TrimSpace(pinExpr)
	for strings.HasPrefix(pinExpr, "(") && strings.HasSuffix(pinExpr, ")") {
		end, ok := scanBalanced(pinExpr, 0, len(pinExpr), '(', ')')
		if !ok || end != len(pinExpr) {
			break
		}
		pinExpr = strings.TrimSpace(pinExpr[1 : len(pinExpr)-1])
	}
	// Also tolerate a single cast like ((uint16_t)GPIO_PIN_5).
	if strings.HasPrefix(pinExpr, "(") {
		end, ok := scanBalanced(pinExpr, 0, len(pinExpr), '(', ')')
		if ok && end < len(pinExpr) {
			inner := strings.TrimSpace(pinExpr[1 : end-1])
			if inner != "" && !strings.ContainsAny(inner, "|&") {
				pinExpr = strings.TrimSpace(pinExpr[end:])
			}
		}
	}
	if !strings.HasPrefix(pinExpr, "GPIO_PIN_") {
		return "", false
	}
	numStr := strings.TrimPrefix(pinExpr, "GPIO_PIN_")
	if numStr == "" || strings.ContainsAny(numStr, " \t|&()") {
		return "", false
	}
	n, ok := parseCIntLiteral(numStr)
	if !ok || n < 0 || n > 15 {
		return "", false
	}
	return "P" + string(letter) + strconv.Itoa(n), true
}

func halGpioMode(modeExpr, pullExpr string) (string, bool) {
	mode := strings.TrimSpace(modeExpr)
	pull := strings.TrimSpace(pullExpr)
	for strings.HasPrefix(mode, "(") && strings.HasSuffix(mode, ")") {
		end, ok := scanBalanced(mode, 0, len(mode), '(', ')')
		if !ok || end != len(mode) {
			break
		}
		mode = strings.TrimSpace(mode[1 : len(mode)-1])
	}
	for strings.HasPrefix(pull, "(") && strings.HasSuffix(pull, ")") {
		end, ok := scanBalanced(pull, 0, len(pull), '(', ')')
		if !ok || end != len(pull) {
			break
		}
		pull = strings.TrimSpace(pull[1 : len(pull)-1])
	}
	switch mode {
	case "GPIO_MODE_OUTPUT_PP":
		return "推挽输出", true
	case "GPIO_MODE_OUTPUT_OD":
		return "开漏输出", true
	case "GPIO_MODE_ANALOG":
		return "模拟输入", true
	case "GPIO_MODE_INPUT":
		switch pull {
		case "GPIO_PULLUP":
			return "上拉输入", true
		case "GPIO_PULLDOWN":
			return "下拉输入", true
		case "", "GPIO_NOPULL":
			return "浮空输入", true
		}
	}
	return "", false
}

func (p *revParser) consumeRaw(c *revCursor) revChain {
	start := c.pos
	skipRevWS(c)
	start = c.pos
	if start >= c.end {
		return revChain{}
	}
	end := scanStatementEnd(c.src, start, c.end)
	raw := strings.TrimSpace(c.src[start:end])
	c.pos = end
	if raw == "" {
		return revChain{}
	}
	return p.rawStatement(raw)
}

func (p *revParser) rawStatement(raw string) revChain {
	if strings.TrimSpace(stripCComments(raw)) == "" {
		return revChain{}
	}
	if name, _, ok := parseSimpleCallStatement(strings.TrimSpace(raw)); ok {
		switch name {
		case "bsp_platform_init", "HAL_Init", "SystemClock_Config", "__disable_irq", "__enable_irq", "tile_platform_init":
			// Generated board boilerplate: skip without creating a raw C block.
			return revChain{}
		}
	}
	if b := p.classifyStatement(raw); b != nil {
		ch := revChain{entry: b.ID, tail: b.ID, tailPort: "out"}
		if b.Type == "flow.break" || b.Type == "flow.continue" {
			ch.terminated = true
		}
		return ch
	}
	b := p.newBlock("code.raw", map[string]string{"code": raw})
	p.stats.Fallback++
	return revChain{entry: b.ID, tail: b.ID, tailPort: "out"}
}

func (p *revParser) classifyStatement(raw string) *Block {
	stmt := strings.TrimSpace(raw)
	if b := p.classifyArduinoStatement(stmt); b != nil {
		return b
	}
	name, args, ok := parseSimpleCallStatement(stmt)
	if !ok {
		return nil
	}
	mk := func(typ string, params map[string]string) *Block {
		p.stats.Matched++
		return p.newBlock(typ, params)
	}
	switch name {
	case "tile_delay_ms", "bsp_delay_ms", "HAL_Delay":
		if len(args) != 1 {
			return nil
		}
		if n, ok := parseCIntLiteral(args[0]); ok && n >= 0 {
			return mk("flow.delay", map[string]string{"ms": strconv.Itoa(n)})
		}
	case "tile_gpio_toggle", "bsp_gpio_toggle":
		if len(args) == 1 {
			if pin, ok := decodeCStringLiteral(args[0]); ok {
				return mk("gpio.toggle", map[string]string{"pin": pin})
			}
		}
	case "tile_gpio_write", "bsp_gpio_write":
		if len(args) == 2 {
			pin, ok1 := decodeCStringLiteral(args[0])
			lv, ok2 := parseCIntLiteral(args[1])
			if !ok2 {
				if s := strings.TrimSpace(args[1]); s == "true" || s == "BSP_GPIO_HIGH" {
					lv, ok2 = 1, true
				} else if s == "false" || s == "BSP_GPIO_LOW" {
					lv, ok2 = 0, true
				}
			}
			if ok1 && ok2 && (lv == 0 || lv == 1) {
				level := "低电平"
				if lv == 1 {
					level = "高电平"
				}
				return mk("gpio.write", map[string]string{"pin": pin, "level": level})
			}
		}
	case "tile_gpio_init", "bsp_gpio_init":
		if len(args) == 2 {
			pin, ok1 := decodeCStringLiteral(args[0])
			mode := map[string]string{
				"TILE_GPIO_OUT_PP":      "推挽输出",
				"TILE_GPIO_OUT_OD":      "开漏输出",
				"TILE_GPIO_IN_PULLUP":   "上拉输入",
				"TILE_GPIO_IN_PULLDOWN": "下拉输入",
				"TILE_GPIO_IN_FLOATING": "浮空输入",
				"TILE_GPIO_ANALOG":      "模拟输入",
				"BSP_GPIO_OUT_PP":       "推挽输出",
				"BSP_GPIO_OUT_OD":       "开漏输出",
				"BSP_GPIO_IN_PULLUP":    "上拉输入",
				"BSP_GPIO_IN_PULLDOWN":  "下拉输入",
				"BSP_GPIO_IN_FLOATING":  "浮空输入",
				"BSP_GPIO_ANALOG":       "模拟输入",
			}[strings.TrimSpace(args[1])]
			if ok1 && mode != "" {
				return mk("gpio.init", map[string]string{"pin": pin, "mode": mode})
			}
		}
	case "tile_uart_send", "bsp_uart_send":
		if len(args) == 2 {
			inst, ok1 := decodeCStringLiteral(args[0])
			data, ok2 := decodeCStringLiteral(args[1])
			if ok1 && ok2 {
				return mk("uart.send", map[string]string{"instance": inst, "data": data})
			}
		}
	case "tile_uart_init", "bsp_uart_init":
		if len(args) == 4 {
			inst, ok1 := decodeCStringLiteral(args[0])
			baud, ok2 := parseCIntLiteral(args[1])
			tx, ok3 := decodeCStringLiteral(args[2])
			rx, ok4 := decodeCStringLiteral(args[3])
			if ok1 && ok2 && ok3 && ok4 {
				return mk("uart.init", map[string]string{
					"instance": inst, "baud": strconv.Itoa(baud), "tx": tx, "rx": rx,
				})
			}
		}
	case "HAL_GPIO_WritePin":
		if len(args) == 3 {
			pin, ok := halGpioPinName(args[0], args[1])
			if ok {
				level := ""
				switch strings.TrimSpace(args[2]) {
				case "GPIO_PIN_SET":
					level = "高电平"
				case "GPIO_PIN_RESET":
					level = "低电平"
				}
				if level != "" {
					return mk("gpio.write", map[string]string{"pin": pin, "level": level})
				}
			}
		}
	case "HAL_GPIO_TogglePin":
		if len(args) == 2 {
			if pin, ok := halGpioPinName(args[0], args[1]); ok {
				return mk("gpio.toggle", map[string]string{"pin": pin})
			}
		}
	case "HAL_UART_Transmit":
		if len(args) == 4 {
			if inst, ok0 := halUartInstance(args[0]); ok0 {
				if data, ok1 := decodeCStringExpr(args[1]); ok1 {
					n, ok2 := parseCIntLiteral(args[2])
					if ok2 && n == len(data) && halUartTimeoutExpr(args[3]) {
						return mk("uart.send", map[string]string{"instance": inst, "data": data})
					}
				}
			}
		}
	}
	if len(args) == 0 {
		if id, ok := p.known[name]; ok && id != "" {
			return mk("call.routine", map[string]string{"routine": id})
		}
	}
	return nil
}

// halUartInstance maps "&huart1" / "(UART_HandleTypeDef *)&huart1" to USART1.
func halUartInstance(arg string) (string, bool) {
	s := strings.TrimSpace(arg)
	s = strings.TrimPrefix(s, "&")
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "(") {
		end, ok := scanBalanced(s, 0, len(s), '(', ')')
		if ok && end < len(s) {
			s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s[end:]), "&"))
		}
	}
	low := strings.ToLower(s)
	if !strings.HasPrefix(low, "huart") {
		return "", false
	}
	num := strings.TrimPrefix(low, "huart")
	if num == "" {
		return "", false
	}
	for _, c := range num {
		if c < '0' || c > '9' {
			return "", false
		}
	}
	return "USART" + num, true
}

func halUartTimeoutExpr(arg string) bool {
	s := strings.TrimSpace(arg)
	if _, ok := parseCIntLiteral(s); ok {
		return true
	}
	switch s {
	case "HAL_MAX_DELAY", "0xFFFFFFFF", "0xffffffff", "UINT32_MAX":
		return true
	}
	return false
}

// decodeCStringExpr decodes a C string expression with optional casts, e.g.
// "(uint8_t *)\"hello\"" or "(const uint8_t *)\"a\" \"b\"".
func decodeCStringExpr(expr string) (string, bool) {
	s := strings.TrimSpace(expr)
	for {
		// Strip enclosing parentheses only if the whole expression is wrapped.
		if strings.HasPrefix(s, "(") {
			end, ok := scanBalanced(s, 0, len(s), '(', ')')
			if ok && end == len(s) {
				s = strings.TrimSpace(s[1 : len(s)-1])
				continue
			}
			// Strip a leading C cast "(uint8_t *)" or "(const char*)".
			if ok && end < len(s) {
				inner := s[1 : end-1]
				if looksLikeCTypeCast(inner) {
					s = strings.TrimSpace(s[end:])
					continue
				}
			}
		}
		break
	}
	if !strings.HasPrefix(s, `"`) {
		return "", false
	}
	out := strings.Builder{}
	for {
		s = strings.TrimSpace(s)
		if !strings.HasPrefix(s, `"`) {
			break
		}
		// Find closing quote respecting backslash escapes.
		i := 1
		for i < len(s) {
			if s[i] == '\\' {
				i += 2
				continue
			}
			if s[i] == '"' {
				break
			}
			i++
		}
		if i >= len(s) || s[i] != '"' {
			return "", false
		}
		part, ok := decodeCStringLiteral(s[:i+1])
		if !ok {
			return "", false
		}
		out.WriteString(part)
		s = s[i+1:]
	}
	if strings.TrimSpace(s) != "" {
		return "", false
	}
	return out.String(), true
}

func looksLikeCTypeCast(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	// Allow type keywords, identifiers, whitespace, stars.
	hasStar := false
	for _, r := range s {
		switch {
		case r == '*':
			hasStar = true
		case r == ' ' || r == '\t' || r == '_':
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		default:
			return false
		}
	}
	if !hasStar {
		return false
	}
	low := strings.ToLower(s)
	return strings.Contains(low, "int") || strings.Contains(low, "char") || strings.Contains(low, "uint8") || strings.Contains(low, "const")
}

// parseSimpleCallStatement parses "name(args);" where the whole statement is
// exactly one function call.
func parseSimpleCallStatement(stmt string) (string, []string, bool) {
	stmt = strings.TrimSpace(stmt)
	if !strings.HasSuffix(stmt, ";") {
		return "", nil, false
	}
	call := strings.TrimSpace(strings.TrimSuffix(stmt, ";"))
	open := strings.IndexByte(call, '(')
	if open <= 0 || !strings.HasSuffix(call, ")") {
		return "", nil, false
	}
	name := strings.TrimSpace(call[:open])
	if !isCIdentifier(name) && !isDottedCIdent(name) {
		return "", nil, false
	}
	end, ok := scanBalanced(call, open, len(call), '(', ')')
	if !ok || end != len(call) {
		return "", nil, false
	}
	inner := strings.TrimSpace(call[open+1 : len(call)-1])
	if inner == "" {
		return name, []string{}, true
	}
	parts := splitTopLevelComma(inner)
	if len(parts) == 0 {
		return "", nil, false
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
		if parts[i] == "" {
			return "", nil, false
		}
	}
	return name, parts, true
}

func splitTopLevelComma(s string) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(s); {
		ch := s[i]
		if i+1 < len(s) && ch == '/' && s[i+1] == '/' {
			i += 2
			for i < len(s) && s[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < len(s) && ch == '/' && s[i+1] == '*' {
			i += 2
			for i+1 < len(s) && !(s[i] == '*' && s[i+1] == '/') {
				i++
			}
			if i+1 < len(s) {
				i += 2
			} else {
				i = len(s)
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote := ch
			i++
			for i < len(s) {
				if s[i] == '\\' {
					i += 2
					continue
				}
				if s[i] == quote {
					i++
					break
				}
				i++
			}
			continue
		}
		switch ch {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
		i++
	}
	parts = append(parts, s[start:])
	return parts
}

func parseCIntLiteral(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		if end, ok := scanBalanced(s, 0, len(s), '(', ')'); ok && end == len(s) {
			return parseCIntLiteral(strings.TrimSpace(s[1 : len(s)-1]))
		}
	}
	for len(s) > 0 {
		last := s[len(s)-1]
		if last == 'u' || last == 'U' || last == 'l' || last == 'L' {
			s = s[:len(s)-1]
			continue
		}
		break
	}
	if s == "" {
		return 0, false
	}
	base := 10
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		base = 16
		s = s[2:]
		if s == "" {
			return 0, false
		}
	} else if len(s) > 1 && s[0] == '0' {
		base = 8
		s = s[1:]
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := false
		switch base {
		case 16:
			ok = (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		case 8:
			ok = c >= '0' && c <= '7'
		default:
			ok = c >= '0' && c <= '9'
		}
		if !ok {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(s, base, 32)
	if err != nil {
		return 0, false
	}
	return int(n), true
}

func decodeCStringLiteral(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return "", false
	}
	inner := s[1 : len(s)-1]
	// strconv.Unquote handles common C escapes; reject forms Go does not
	// understand so the statement falls back to a native block instead.
	if strings.Contains(inner, `\0`) && !strings.Contains(inner, `\0x`) {
		return "", false
	}
	u, err := strconv.Unquote(`"` + inner + `"`)
	if err != nil {
		return "", false
	}
	return u, true
}

func (p *revParser) parseIf(c *revCursor) (revChain, bool) {
	pos := skipWSComments(c.src, c.pos+2, c.end)
	if pos >= c.end || c.src[pos] != '(' {
		return revChain{}, false
	}
	afterCond, ok := scanBalanced(c.src, pos, c.end, '(', ')')
	if !ok {
		return revChain{}, false
	}
	cond := strings.TrimSpace(c.src[pos+1 : afterCond-1])
	c.pos = afterCond
	trueChain := p.parseOne(c)
	save := c.pos
	skipRevWS(c)
	var falseChain revChain
	if matchKeywordAt(c.src, c.pos, c.end, "else") {
		c.pos += len("else")
		falseChain = p.parseOne(c)
	} else {
		c.pos = save
	}
	b := p.newBlock("flow.if", map[string]string{"condition": cond})
	if trueChain.entry != "" {
		p.connect(b.ID, "true", trueChain.entry)
	}
	if falseChain.entry != "" {
		p.connect(b.ID, "false", falseChain.entry)
	}
	p.stats.Matched++
	return revChain{entry: b.ID, tail: b.ID, tailPort: "next"}, true
}

func (p *revParser) parseWhile(c *revCursor) (revChain, bool) {
	pos := skipWSComments(c.src, c.pos+len("while"), c.end)
	if pos >= c.end || c.src[pos] != '(' {
		return revChain{}, false
	}
	afterCond, ok := scanBalanced(c.src, pos, c.end, '(', ')')
	if !ok {
		return revChain{}, false
	}
	cond := strings.TrimSpace(c.src[pos+1 : afterCond-1])
	if cond == "" {
		return revChain{}, false
	}
	c.pos = afterCond
	body := p.parseOne(c)
	b := p.newBlock("flow.loop", map[string]string{"condition": cond})
	if body.entry != "" {
		p.connect(b.ID, "body", body.entry)
	}
	p.stats.Matched++
	return revChain{entry: b.ID, tail: b.ID, tailPort: "exit"}, true
}

func splitForHeader(header string) (string, string, string, bool) {
	parts := []string{}
	depth := 0
	start := 0
	for i := 0; i < len(header); {
		ch := header[i]
		if i+1 < len(header) && ch == '/' && header[i+1] == '/' {
			i += 2
			for i < len(header) && header[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < len(header) && ch == '/' && header[i+1] == '*' {
			i += 2
			for i+1 < len(header) && !(header[i] == '*' && header[i+1] == '/') {
				i++
			}
			if i+1 < len(header) {
				i += 2
			} else {
				i = len(header)
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote := ch
			i++
			for i < len(header) {
				if header[i] == '\\' {
					i += 2
					continue
				}
				if header[i] == quote {
					i++
					break
				}
				i++
			}
			continue
		}
		switch ch {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case ';':
			if depth == 0 {
				parts = append(parts, header[start:i])
				start = i + 1
			}
		}
		i++
	}
	parts = append(parts, header[start:])
	if len(parts) != 3 {
		return "", "", "", false
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2]), true
}

func (p *revParser) parseFor(c *revCursor) (revChain, bool) {
	pos := skipWSComments(c.src, c.pos+len("for"), c.end)
	if pos >= c.end || c.src[pos] != '(' {
		return revChain{}, false
	}
	afterHeader, ok := scanBalanced(c.src, pos, c.end, '(', ')')
	if !ok {
		return revChain{}, false
	}
	init, cond, step, ok := splitForHeader(c.src[pos+1 : afterHeader-1])
	if !ok || cond == "" {
		return revChain{}, false
	}
	c.pos = afterHeader
	body := p.parseOne(c)
	b := p.newBlock("flow.for", map[string]string{"init": init, "condition": cond, "step": step})
	if body.entry != "" {
		p.connect(b.ID, "body", body.entry)
	}
	p.stats.Matched++
	return revChain{entry: b.ID, tail: b.ID, tailPort: "exit"}, true
}

type switchSegment struct {
	label     string
	isDefault bool
	start     int
	end       int
}

// parseSwitchSegments splits the inside of a switch body into case/default
// segments. It returns false for complex fall-through or syntax it cannot
// safely model.
func parseSwitchSegments(src string, start, end int) ([]switchSegment, bool) {
	type labelInfo struct {
		label     string
		isDefault bool
		contentAt int
	}
	labels := []labelInfo{}
	i := start
	// Only whitespace/comments are allowed before the first label.
	for i < end {
		next := skipWSComments(src, i, end)
		if next > i {
			i = next
			continue
		}
		break
	}
	if i >= end {
		return nil, false
	}
	braceDepth := 0
	for i < end {
		ch := src[i]
		if i+1 < end && ch == '/' && src[i+1] == '/' {
			i += 2
			for i < end && src[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < end && ch == '/' && src[i+1] == '*' {
			i += 2
			for i+1 < end && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			if i+1 < end {
				i += 2
			} else {
				return nil, false
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote := ch
			i++
			for i < end {
				if src[i] == '\\' {
					i += 2
					continue
				}
				if src[i] == quote {
					i++
					break
				}
				i++
			}
			continue
		}
		if ch == '{' {
			braceDepth++
			i++
			continue
		}
		if ch == '}' {
			if braceDepth > 0 {
				braceDepth--
			}
			i++
			continue
		}
		if braceDepth == 0 && matchKeywordAt(src, i, end, "case") {
			colon, val, ok := scanCaseColon(src, i+len("case"), end)
			if !ok || strings.TrimSpace(val) == "" {
				return nil, false
			}
			if len(labels) == 0 && strings.TrimSpace(stripCComments(src[start:i])) != "" {
				return nil, false
			}
			labels = append(labels, labelInfo{label: strings.TrimSpace(val), contentAt: colon + 1})
			i = colon + 1
			continue
		}
		if braceDepth == 0 && matchKeywordAt(src, i, end, "default") {
			colon := skipWSComments(src, i+len("default"), end)
			if colon >= end || src[colon] != ':' {
				return nil, false
			}
			if len(labels) == 0 && strings.TrimSpace(stripCComments(src[start:i])) != "" {
				return nil, false
			}
			labels = append(labels, labelInfo{isDefault: true, contentAt: colon + 1})
			i = colon + 1
			continue
		}
		i++
	}
	if len(labels) == 0 {
		return nil, false
	}
	segs := make([]switchSegment, 0, len(labels))
	for idx, li := range labels {
		segEnd := end
		if idx+1 < len(labels) {
			// Find the start of the next label: we must record label positions.
			_ = segEnd
		}
		segs = append(segs, switchSegment{label: li.label, isDefault: li.isDefault, start: li.contentAt, end: segEnd})
	}
	// Recompute exact segment ends from label content positions by scanning
	// labels again (cheap and simple).
	labelPositions := []int{}
	braceDepth = 0
	for i = start; i < end; {
		ch := src[i]
		if i+1 < end && ch == '/' && src[i+1] == '/' {
			i += 2
			for i < end && src[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < end && ch == '/' && src[i+1] == '*' {
			i += 2
			for i+1 < end && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			if i+1 < end {
				i += 2
			} else {
				return nil, false
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote := ch
			i++
			for i < end {
				if src[i] == '\\' {
					i += 2
					continue
				}
				if src[i] == quote {
					i++
					break
				}
				i++
			}
			continue
		}
		if ch == '{' {
			braceDepth++
			i++
			continue
		}
		if ch == '}' {
			if braceDepth > 0 {
				braceDepth--
			}
			i++
			continue
		}
		if braceDepth == 0 {
			if matchKeywordAt(src, i, end, "case") {
				labelPositions = append(labelPositions, i)
				colon, _, ok := scanCaseColon(src, i+len("case"), end)
				if !ok {
					return nil, false
				}
				i = colon + 1
				continue
			}
			if matchKeywordAt(src, i, end, "default") {
				labelPositions = append(labelPositions, i)
				colon := skipWSComments(src, i+len("default"), end)
				if colon >= end || src[colon] != ':' {
					return nil, false
				}
				i = colon + 1
				continue
			}
		}
		i++
	}
	for idx := range segs {
		if idx+1 < len(labelPositions) {
			segs[idx].end = labelPositions[idx+1]
		} else {
			segs[idx].end = end
		}
	}
	return segs, true
}

func scanCaseColon(src string, start, end int) (int, string, bool) {
	depth := 0
	for i := start; i < end; {
		ch := src[i]
		if i+1 < end && ch == '/' && src[i+1] == '/' {
			i += 2
			for i < end && src[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < end && ch == '/' && src[i+1] == '*' {
			i += 2
			for i+1 < end && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			if i+1 < end {
				i += 2
			} else {
				return 0, "", false
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote := ch
			i++
			for i < end {
				if src[i] == '\\' {
					i += 2
					continue
				}
				if src[i] == quote {
					i++
					break
				}
				i++
			}
			continue
		}
		switch ch {
		case '(', '[':
			depth++
		case ')', ']':
			if depth > 0 {
				depth--
			}
		case ':':
			if depth == 0 {
				return i, src[start:i], true
			}
		case ';', '{', '}':
			if depth == 0 {
				return 0, "", false
			}
		}
		i++
	}
	return 0, "", false
}

func (p *revParser) parseSwitch(c *revCursor) (revChain, bool) {
	start := c.pos
	pos := skipWSComments(c.src, c.pos+len("switch"), c.end)
	if pos >= c.end || c.src[pos] != '(' {
		return revChain{}, false
	}
	afterExpr, ok := scanBalanced(c.src, pos, c.end, '(', ')')
	if !ok {
		return revChain{}, false
	}
	expr := strings.TrimSpace(c.src[pos+1 : afterExpr-1])
	if expr == "" {
		return revChain{}, false
	}
	brace := skipWSComments(c.src, afterExpr, c.end)
	if brace >= c.end || c.src[brace] != '{' {
		return revChain{}, false
	}
	afterBlock, ok := scanBalanced(c.src, brace, c.end, '{', '}')
	if !ok {
		return revChain{}, false
	}
	bodyStart, bodyEnd := brace+1, afterBlock-1
	segs, ok := parseSwitchSegments(c.src, bodyStart, bodyEnd)
	if !ok {
		return revChain{}, false
	}
	caseLabels := []string{}
	defIdx := -1
	for i, seg := range segs {
		if seg.isDefault {
			if defIdx >= 0 {
				return revChain{}, false
			}
			defIdx = i
			if i != len(segs)-1 {
				return revChain{}, false
			}
			continue
		}
		if len(caseLabels) >= 2 {
			return revChain{}, false
		}
		caseLabels = append(caseLabels, seg.label)
	}
	if len(caseLabels) == 0 {
		return revChain{}, false
	}
	for i, seg := range segs {
		if !seg.isDefault && i < len(segs)-1 {
			if !hasCodeContent(c.src[seg.start:seg.end]) {
				// Empty case falling through into the next label cannot be
				// represented safely by the two-branch switch block.
				return revChain{}, false
			}
		}
	}
	// All validation passed; now build child chains.
	chains := make([]revChain, len(segs))
	for i, seg := range segs {
		if strings.TrimSpace(stripCComments(c.src[seg.start:seg.end])) == "" {
			continue
		}
		sub := &revCursor{src: c.src, pos: seg.start, end: seg.end}
		chains[i] = p.parseStatements(sub)
	}
	params := map[string]string{
		"expression": expr,
		"case1":      caseLabels[0],
		"case2":      "",
	}
	if len(caseLabels) > 1 {
		params["case2"] = caseLabels[1]
	}
	b := p.newBlock("flow.switch", params)
	ci := 0
	var defChain revChain
	for i, seg := range segs {
		if seg.isDefault {
			defChain = chains[i]
			continue
		}
		port := "case1"
		if ci == 1 {
			port = "case2"
		}
		if chains[i].entry != "" {
			p.connect(b.ID, port, chains[i].entry)
		}
		ci++
	}
	if defChain.entry != "" {
		p.connect(b.ID, "default", defChain.entry)
	}
	p.stats.Matched++
	c.pos = afterBlock
	_ = start
	return revChain{entry: b.ID, tail: b.ID, tailPort: "next"}, true
}
