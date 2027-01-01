//go:build !js || import_worker

package main

import (
	"strings"
)

// parseHTTPClientSequence recognizes an ESP8266HTTPClient request block and
// replaces it with the esp8266.http_request visual block.
//
// Supported pattern:
//
//	WiFiClient client;                    // or WiFiClientSecure + setInsecure()
//	HTTPClient http;
//	http.begin(client, URL);              // URL string literal or const char* literal
//	int code = http.GET();                // or http.GET(); or http.POST("body");
//	... statements not using http or reassigning code ...
//	http.end();
//
// The status code variable (if any) is preserved via
// `code = tile_esp8266_http_last_status();`, so subsequent checks like
// `if (code == 200)` remain semantically identical. Any use of the http object
// after begin() (getString, headers, getSize, etc.) or reassignment of code
// disables the conversion so the original code is kept losslessly.
func (p *revParser) parseHTTPClientSequence(c *revCursor) (revChain, bool) {
	start := c.pos
	stmts, ends := scanRevStatements(c.src, start, c.end)
	if len(stmts) < 4 || len(stmts) > 16 {
		return revChain{}, false
	}
	obj := ""
	cli := ""
	url := ""
	method := ""
	body := ""
	codeVar := ""
	idx := 0
	used := make([]bool, len(stmts))

	for idx < len(stmts) {
		decl, name := revSimpleDecl(strings.TrimSpace(stmts[idx]))
		switch decl {
		case "HTTPClient":
			if obj == "" {
				obj = name
				used[idx] = true
				idx++
				continue
			}
		case "WiFiClient", "WiFiClientSecure":
			if cli == "" {
				cli = name
				used[idx] = true
				idx++
				continue
			}
		}
		break
	}
	if obj == "" || cli == "" || idx >= len(stmts) {
		return revChain{}, false
	}
	// Optional setInsecure() on WiFiClientSecure.
	if name, args, ok := parseSimpleCallStatement(strings.TrimSpace(stmts[idx])); ok &&
		name == cli+".setInsecure" && len(args) == 0 {
		used[idx] = true
		idx++
	}
	if idx >= len(stmts) {
		return revChain{}, false
	}
	// http.begin(cli, URL)
	name, args, ok := parseSimpleCallStatement(strings.TrimSpace(stmts[idx]))
	if !ok || name != obj+".begin" || len(args) < 2 || strings.TrimSpace(args[0]) != cli {
		return revChain{}, false
	}
	u, okU := revStringValue(p, args[1])
	if !okU || u == "" {
		return revChain{}, false
	}
	url = u
	used[idx] = true
	idx++
	if idx >= len(stmts) {
		return revChain{}, false
	}
	// GET() or POST(literal), optionally assigning the status code.
	name, args, ok = parseSimpleCallStatement(strings.TrimSpace(stmts[idx]))
	if !ok {
		eq := strings.IndexByte(stmts[idx], '=')
		if eq <= 0 {
			return revChain{}, false
		}
		lhs := strings.Fields(strings.TrimSpace(stmts[idx][:eq]))
		if len(lhs) < 2 || lhs[0] != "int" || !isCIdentifier(lhs[len(lhs)-1]) {
			return revChain{}, false
		}
		codeVar = lhs[len(lhs)-1]
		name, args, ok = parseSimpleCallStatement(strings.TrimSpace(stmts[idx][eq+1:]))
		if !ok {
			return revChain{}, false
		}
	}
	switch name {
	case obj + ".GET":
		if len(args) != 0 {
			return revChain{}, false
		}
		method = "GET"
	case obj + ".POST":
		if len(args) != 1 {
			return revChain{}, false
		}
		var okB bool
		body, okB = revStringValue(p, args[0])
		if !okB {
			return revChain{}, false
		}
		method = "POST"
	default:
		return revChain{}, false
	}
	used[idx] = true
	requestIdx := idx
	idx++

	// Find http.end() while rejecting any intermediate statement that uses the
	// http object or modifies codeVar.
	endIdx := -1
	for j := idx; j < len(stmts); j++ {
		s := strings.TrimSpace(stmts[j])
		if n, a, okCall := parseSimpleCallStatement(s); okCall && n == obj+".end" && len(a) == 0 {
			endIdx = j
			used[j] = true
			break
		}
		if revUsesHTTPObject(s, obj) || (codeVar != "" && revAssignsIdent(s, codeVar)) {
			return revChain{}, false
		}
	}
	if endIdx < 0 {
		return revChain{}, false
	}
	_ = requestIdx

	// Intermediate statements (already validated to not use http or reassign
	// codeVar) remain in the generated flow after the HTTP request block.
	okVar := p.uniqueVar("http_ok")
	// Build call with literal string values.
	b := p.classifyArduinoCall("tile_esp8266_http_request(\"" + method + "\", \"" +
		escapeCString(url) + "\", \"" + escapeCString(body) + "\", 10000, http_resp, 1024);")
	if b == nil {
		return revChain{}, false
	}
	b.Params["variable"] = okVar
	if codeVar != "" {
		b.Params["status_var"] = codeVar
	}
	p.stats.Matched++
	chain := revChain{entry: b.ID, tail: b.ID, tailPort: "out"}

	// Re-parse the intermediate statements (between the request and http.end())
	// so control flow such as `if (code == 200)` is preserved as visual blocks.
	if endIdx > requestIdx+1 {
		interStart := ends[requestIdx]
		interEnd := ends[endIdx-1]
		tmp := &revCursor{src: c.src, pos: interStart, end: interEnd}
		rest := p.parseStatements(tmp)
		if rest.entry != "" {
			p.connect(chain.tail, chain.tailPort, rest.entry)
			chain.tail = rest.tail
			chain.tailPort = rest.tailPort
			chain.terminated = rest.terminated
		}
	}
	// Skip through http.end() (cleanup is implicit in the HTTP block).
	c.pos = ends[endIdx]
	return chain, true
}

// revStringValue decodes a string literal or a resolved constant literal.
func revStringValue(p *revParser, expr string) (string, bool) {
	s := strings.TrimSpace(expr)
	if v, ok := decodeCStringLiteral(s); ok {
		return v, true
	}
	v := p.resolveArduinoConst(s)
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		if u, ok := decodeCStringLiteral(v); ok {
			return u, true
		}
	}
	if v == "" || strings.ContainsAny(v, " \t\n;()") || v == s {
		return "", false
	}
	return v, true
}

// revUsesHTTPObject reports whether s references obj.method(...) or obj.field.
func revUsesHTTPObject(s, obj string) bool {
	for i := 0; i < len(s); i++ {
		if !isASCIIIdentStart(s[i]) || s[i:i+len(obj)] != obj {
			continue
		}
		j := i + len(obj)
		if j < len(s) && (isIdentChar(s[j]) || s[j] == '_') {
			continue
		}
		for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
			j++
		}
		if j < len(s) && s[j] == '.' {
			return true
		}
	}
	return false
}

// revAssignsIdent reports whether s contains a top-level assignment to ident
// (excluding ==, !=, <=, >=, +=, etc.).
func revAssignsIdent(s, ident string) bool {
	for i := 0; i < len(s); i++ {
		if !isASCIIIdentStart(s[i]) || s[i:i+len(ident)] != ident {
			continue
		}
		j := i + len(ident)
		if j < len(s) && isIdentChar(s[j]) {
			continue
		}
		for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
			j++
		}
		if j < len(s) && s[j] == '=' && (j+1 >= len(s) || (s[j+1] != '=')) {
			return true
		}
	}
	return false
}

// scanRevStatements splits src[start:end] into top-level statements and their
// end offsets, stopping at a closing brace (end of current block).
func scanRevStatements(src string, start, end int) ([]string, []int) {
	var stmts []string
	var ends []int
	pos := start
	for pos < end {
		pos = skipWSComments(src, pos, end)
		if pos >= end || src[pos] == '}' {
			break
		}
		e := scanStatementEnd(src, pos, end)
		if e <= pos || e > end {
			break
		}
		// If a compound statement (if/while/for) closed with '}' and the
		// scanner kept going past it to a following ';', stop at the '}'.
		if braceEnd := revCompoundEnd(src, pos, end); braceEnd > 0 && braceEnd < e {
			e = braceEnd
		}
		stmts = append(stmts, strings.TrimSpace(src[pos:e]))
		ends = append(ends, e)
		pos = e
		if len(stmts) > 20 {
			break
		}
	}
	return stmts, ends
}

// revCompoundEnd returns the index just after the matching '}' when the
// statement starts with if/while/for/else, otherwise 0.
func revCompoundEnd(src string, start, end int) int {
	s := strings.TrimSpace(src[start:end])
	if !matchKeywordAt(s, 0, len(s), "if") &&
		!matchKeywordAt(s, 0, len(s), "while") &&
		!matchKeywordAt(s, 0, len(s), "for") {
		return 0
	}
	open := strings.IndexByte(s, '{')
	if open < 0 {
		return 0
	}
	closeIdx, ok := scanBalanced(s, open, len(s), '{', '}')
	if !ok {
		return 0
	}
	return start + closeIdx
}

func revSimpleDecl(stmt string) (string, string) {
	s := strings.TrimSpace(stmt)
	if !strings.HasSuffix(s, ";") {
		return "", ""
	}
	body := strings.TrimSpace(strings.TrimSuffix(s, ";"))
	fields := strings.Fields(body)
	if len(fields) == 2 && isCIdentifier(fields[1]) {
		return fields[0], fields[1]
	}
	return "", ""
}

func escapeCString(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
