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
	proj  *Project
	r     *Routine
	known map[string]string // C function name -> routine ID
	stats ReverseStats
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
	return p.consumeRaw(c)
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
	name, args, ok := parseSimpleCallStatement(stmt)
	if !ok {
		return nil
	}
	mk := func(typ string, params map[string]string) *Block {
		p.stats.Matched++
		return p.newBlock(typ, params)
	}
	switch name {
	case "tile_delay_ms", "HAL_Delay":
		if len(args) != 1 {
			return nil
		}
		if n, ok := parseCIntLiteral(args[0]); ok && n >= 0 {
			return mk("flow.delay", map[string]string{"ms": strconv.Itoa(n)})
		}
	case "tile_gpio_toggle":
		if len(args) == 1 {
			if pin, ok := decodeCStringLiteral(args[0]); ok {
				return mk("gpio.toggle", map[string]string{"pin": pin})
			}
		}
	case "tile_gpio_write":
		if len(args) == 2 {
			pin, ok1 := decodeCStringLiteral(args[0])
			lv, ok2 := parseCIntLiteral(args[1])
			if ok1 && ok2 && (lv == 0 || lv == 1) {
				level := "低电平"
				if lv == 1 {
					level = "高电平"
				}
				return mk("gpio.write", map[string]string{"pin": pin, "level": level})
			}
		}
	case "tile_gpio_init":
		if len(args) == 2 {
			pin, ok1 := decodeCStringLiteral(args[0])
			mode := map[string]string{
				"TILE_GPIO_OUT_PP":      "推挽输出",
				"TILE_GPIO_OUT_OD":      "开漏输出",
				"TILE_GPIO_IN_PULLUP":   "上拉输入",
				"TILE_GPIO_IN_PULLDOWN": "下拉输入",
				"TILE_GPIO_IN_FLOATING": "浮空输入",
				"TILE_GPIO_ANALOG":      "模拟输入",
			}[strings.TrimSpace(args[1])]
			if ok1 && mode != "" {
				return mk("gpio.init", map[string]string{"pin": pin, "mode": mode})
			}
		}
	case "tile_uart_send":
		if len(args) == 2 {
			inst, ok1 := decodeCStringLiteral(args[0])
			data, ok2 := decodeCStringLiteral(args[1])
			if ok1 && ok2 {
				return mk("uart.send", map[string]string{"instance": inst, "data": data})
			}
		}
	case "tile_uart_init":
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
	}
	if len(args) == 0 {
		if id, ok := p.known[name]; ok && id != "" {
			return mk("call.routine", map[string]string{"routine": id})
		}
	}
	return nil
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
	if !isCIdentifier(name) {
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
