//go:build !js

package app

import "strings"

// inlineESP8266BusinessGlobals adds C++17 `inline` to file-scope business
// variable definitions so bsp_app_config.h can be included by multiple .cpp
// translation units without duplicate-definition errors.
//
// Only brace depth 0 is eligible. Struct/class fields, function locals,
// comments, string/char literals and preprocessor continuation lines are
// scanned/skipped safely and never rewritten.
func inlineESP8266BusinessGlobals(body string) string {
	lines := strings.Split(body, "\n")
	out := make([]string, 0, len(lines))
	depth := 0
	inBlockComment := false
	preprocCont := false
	inExternC := false

	for _, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		cr := raw[len(line):]
		trimmed := strings.TrimSpace(line)

		if !inBlockComment && (preprocCont || strings.HasPrefix(trimmed, "#")) {
			preprocCont = lineContinuesWithBackslash(line)
			out = append(out, raw)
			continue
		}

		startInComment := inBlockComment
		topLevel := depth == 0 || (inExternC && depth == 1)
		code := stripBusinessTrailingComment(trimmed)
		eligible := !startInComment && topLevel &&
			(isBusinessGlobalDefinition(code) || isBusinessGlobalFunctionDefinition(code))
		if eligible {
			lead := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
			out = append(out, lead+"inline "+trimmed+cr)
		} else {
			out = append(out, raw)
		}

		// Update brace depth and block-comment state from the original line,
		// ignoring braces inside comments and literals.
		wasExternStart := !inExternC && depth == 0 && isExternCBlockStart(trimmed)
		inBlockComment = scanBusinessBraces(line, &depth, inBlockComment)
		if wasExternStart {
			inExternC = true
		}
		if inExternC && depth == 0 {
			// Extern block closed (or was a one-line declaration/definition).
			inExternC = false
		}
	}
	return strings.Join(out, "\n")
}

// stripBusinessTrailingComment removes a trailing // or /* comment outside
// string/char literals so declaration detection is not confused by comments.
func stripBusinessTrailingComment(tr string) string {
	var quote byte
	for i := 0; i < len(tr); i++ {
		c := tr[i]
		if quote != 0 {
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '/' && i+1 < len(tr) && (tr[i+1] == '/' || tr[i+1] == '*') {
			return strings.TrimSpace(tr[:i])
		}
	}
	return tr
}

func isExternCBlockStart(trimmed string) bool {
	if !strings.HasPrefix(trimmed, "extern \"C\"") {
		return false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "extern \"C\""))
	return strings.HasPrefix(rest, "{") && !strings.Contains(rest, "}")
}

func lineContinuesWithBackslash(line string) bool {
	s := strings.TrimRight(line, " \t\r")
	n := 0
	for i := len(s) - 1; i >= 0 && s[i] == '\\'; i-- {
		n++
	}
	return n%2 == 1
}

// isBusinessDecorationLeader reports keywords/lines that start constructs
// which must never receive an injected `inline` prefix.
func isBusinessDecorationLeader(tr string) bool {
	for _, kw := range []string{
		"#", "//", "/*", "*/", "*",
		"using", "typedef", "template", "namespace", "extern", "static",
		"struct", "class", "enum", "union", "friend", "operator",
		"return", "if", "else", "for", "while", "do", "switch", "case",
		"default", "goto", "break", "continue", "try", "catch", "throw",
		"new", "delete", "asm", "__asm", "__attribute__", "inline",
		"public", "private", "protected", "constexpr", // constexpr handled as var below though
	} {
		if kw == "constexpr" {
			continue
		}
		if tr == kw || strings.HasPrefix(tr, kw+" ") || strings.HasPrefix(tr, kw+"\t") ||
			strings.HasPrefix(tr, kw+"(") || strings.HasPrefix(tr, kw+"<") ||
			strings.HasPrefix(tr, kw+":") || strings.HasPrefix(tr, kw+",") ||
			strings.HasPrefix(tr, kw+";") || strings.HasPrefix(tr, kw+"{") {
			return true
		}
	}
	return false
}

func isValidCIdentifierToken(s string) bool {
	s = strings.TrimLeft(s, "*&")
	s = strings.TrimPrefix(s, "~")
	if s == "" || (s[0] >= '0' && s[0] <= '9') {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == ':') {
			return false
		}
	}
	return true
}

func isTaggedTypeVariableDeclaration(tr string) bool {
	for _, tag := range []string{"struct", "union"} {
		if !(strings.HasPrefix(tr, tag+" ") || strings.HasPrefix(tr, tag+"\t")) {
			continue
		}
		rest := strings.TrimSpace(tr[len(tag):])
		end := len(rest)
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case '{', '=', ';', '(', '[':
				end = i
			}
			if end != len(rest) {
				break
			}
		}
		head := strings.TrimSpace(rest[:end])
		if head == "" || strings.Contains(head, ":") {
			return false
		}
		// `struct Tag var;` / `struct Tag *var;` / `struct Tag var{...};`
		// has two tokens before the initializer. `struct Tag { ... };` has
		// only the tag and is a type definition, not a variable.
		return len(strings.Fields(head)) == 2
	}
	return false
}

// isBusinessGlobalDefinition reports whether a trimmed line at depth 0 is a
// top-level variable definition (with initializer or bare declaration).
// It accepts any type name, including Arduino classes (WiFiClient, String).
func isBusinessGlobalDefinition(tr string) bool {
	if tr == "" || (isBusinessDecorationLeader(tr) && !isTaggedTypeVariableDeclaration(tr)) {
		return false
	}
	assign := simpleAssignmentIndex(tr)
	if assign >= 0 {
		before := strings.TrimSpace(tr[:assign])
		if before == "" || strings.ContainsAny(before, "(){};") {
			return false
		}
		fields := strings.Fields(before)
		if len(fields) < 2 {
			return false
		}
		// Reject statement-like prefixes/suffixes; require a plausible name.
		for _, f := range fields {
			for _, kw := range []string{"using", "typedef", "return", "if", "for", "while", "switch", "case", "goto", "extern", "static"} {
				if f == kw {
					return false
				}
			}
		}
		// Strip array dimensions from the declarator: `buf[8]` / `buf[]`.
		return isValidCIdentifierToken(stripCDeclaratorArray(fields[len(fields)-1]))
	}
	if strings.HasSuffix(tr, ";") && !strings.Contains(tr, "(") {
		if open := strings.IndexByte(tr, '{'); open > 0 {
			head := strings.TrimSpace(tr[:open])
			if !strings.ContainsAny(head, "=;(){}") {
				fields := strings.Fields(head)
				if len(fields) >= 2 {
					for _, f := range fields {
						if f == "using" || f == "typedef" || f == "return" || f == "static" || f == "extern" {
							return false
						}
					}
					return isValidCIdentifierToken(stripCDeclaratorArray(fields[len(fields)-1]))
				}
			}
		}
	}
	// Bare variable declarations: `int counter;` / `WiFiClient client;` /
	// `char buf[8];`. Function prototypes and calls contain '(' and are handled
	// by isBusinessGlobalFunctionDefinition instead.
	if strings.ContainsAny(tr, "()") || !strings.HasSuffix(tr, ";") {
		return false
	}
	body := strings.TrimSpace(strings.TrimSuffix(tr, ";"))
	fields := strings.Fields(body)
	if len(fields) < 2 {
		return false
	}
	last := stripCDeclaratorArray(fields[len(fields)-1])
	return isValidCIdentifierToken(last)
}

func stripCDeclaratorArray(token string) string {
	token = strings.TrimSpace(token)
	if i := strings.IndexByte(token, '['); i > 0 {
		token = token[:i]
	}
	return token
}

// isBusinessGlobalFunctionDefinition reports whether a depth-0 line starts a
// function definition or prototype (e.g. `void parse_line(const char *s) {`)
// or a constructor-style global (`WiFiServer server(80);`) that must be inline
// when placed in a header shared by several translation units. Macro calls with
// a single identifier (BUILD_TAG("x")) are rejected.
func isBusinessGlobalFunctionDefinition(tr string) bool {
	if tr == "" || isBusinessDecorationLeader(tr) {
		return false
	}
	open := strings.IndexByte(tr, '(')
	if open <= 0 {
		return false
	}
	// Variable initializers with calls (`int x = foo();`) are handled by
	// isBusinessGlobalDefinition, not here.
	if simpleAssignmentIndex(tr[:open]) >= 0 || strings.Contains(tr[:open], "=") {
		return false
	}
	head := strings.TrimSpace(tr[:open])
	if head == "" || strings.ContainsAny(head, "={}") {
		return false
	}
	for _, kw := range []string{
		"if", "for", "while", "switch", "return", "catch", "sizeof",
		"new", "delete", "throw", "operator",
	} {
		if head == kw || strings.HasPrefix(head, kw+" ") || strings.HasPrefix(head, kw+"<") {
			return false
		}
	}
	fields := strings.Fields(head)
	if len(fields) == 0 {
		return false
	}
	// Require `<type> <function-name>` before '('; allow qualified class
	// methods (`Foo::Foo()`, `Foo::~Foo()`) which are a single token.
	if len(fields) == 1 && !strings.Contains(fields[0], "::") {
		return false
	}
	name := fields[len(fields)-1]
	name = strings.TrimPrefix(name, "~")
	if !isValidCIdentifierToken(name) {
		return false
	}
	// A line ending with ';' and containing no '{' is either a prototype or a
	// constructor-style variable; inline is valid for both. A bare macro call
	// was already rejected above by the one-identifier check.
	return true
}

// simpleAssignmentIndex returns the index of a standalone assignment '='
// outside strings/char literals, or -1 for ==/<=/>=/compound operators.
func simpleAssignmentIndex(line string) int {
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quote != 0 {
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c != '=' {
			continue
		}
		prev := byte(0)
		if i > 0 {
			prev = line[i-1]
		}
		next := byte(0)
		if i+1 < len(line) {
			next = line[i+1]
		}
		if next == '=' || strings.ContainsRune("=!<>+-*/%&|^", rune(prev)) {
			continue
		}
		return i
	}
	return -1
}

// scanBusinessBraces advances brace depth across one line while ignoring
// line/block comments and quoted literals. It returns the updated block
// comment state.
func scanBusinessBraces(line string, depth *int, inBlockComment bool) bool {
	for i := 0; i < len(line); {
		c := line[i]
		if inBlockComment {
			if c == '*' && i+1 < len(line) && line[i+1] == '/' {
				inBlockComment = false
				i += 2
				continue
			}
			i++
			continue
		}
		if c == '/' && i+1 < len(line) && line[i+1] == '/' {
			break
		}
		if c == '/' && i+1 < len(line) && line[i+1] == '*' {
			inBlockComment = true
			i += 2
			continue
		}
		if c == '"' || c == '\'' {
			quote := c
			i++
			for i < len(line) {
				if line[i] == '\\' {
					i += 2
					continue
				}
				if line[i] == quote {
					i++
					break
				}
				i++
			}
			continue
		}
		switch c {
		case '{':
			(*depth)++
		case '}':
			if *depth > 0 {
				(*depth)--
			}
		}
		i++
	}
	return inBlockComment
}
