//go:build !js || codegen_worker || ide_writer_worker

package app

import (
	"regexp"
	"strings"
)

// cFindMatchingBrace returns the index of the '}' matching src[openIdx],
// skipping comments and string/char literals. It is self-contained so the
// helper also works in WASM workers that do not include export_rtthread.go.
func cFindMatchingBrace(src string, openIdx int) int {
	depth := 0
	inString, inChar, inLineComment, inBlockComment := false, false, false, false
	for i := openIdx; i < len(src); i++ {
		c := src[i]
		if inLineComment {
			if c == '\n' {
				inLineComment = false
			}
			continue
		}
		if inBlockComment {
			if c == '*' && i+1 < len(src) && src[i+1] == '/' {
				inBlockComment = false
				i++
			}
			continue
		}
		if inString {
			if c == '\\' {
				i++
				continue
			}
			if c == '"' {
				inString = false
			}
			continue
		}
		if inChar {
			if c == '\\' {
				i++
				continue
			}
			if c == '\'' {
				inChar = false
			}
			continue
		}
		switch c {
		case '/':
			if i+1 < len(src) && src[i+1] == '/' {
				inLineComment = true
				i++
				continue
			}
			if i+1 < len(src) && src[i+1] == '*' {
				inBlockComment = true
				i++
				continue
			}
		case '"':
			inString = true
		case '\'':
			inChar = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// patchMainFunctionBody rewrites return statements only inside the body of the
// function header matched by mainRE. headerFn may rewrite the matched header
// line (return "" to keep it unchanged). Comments and string/char literals are
// never modified, and the matching closing brace is found with literal-aware
// brace matching.
func patchMainFunctionBody(src string, mainRE *regexp.Regexp, headerFn func(string) string, oldReturn, newReturn string) (string, bool) {
	loc := mainRE.FindStringSubmatchIndex(src)
	if loc == nil {
		return src, false
	}
	headStart, headEnd := loc[0], loc[1]
	openRel := strings.IndexByte(src[headEnd:], '{')
	if openRel < 0 {
		return src, false
	}
	open := headEnd + openRel
	close := cFindMatchingBrace(src, open)
	if close < 0 {
		return src, false
	}
	header := src[headStart:headEnd]
	if headerFn != nil {
		if h := headerFn(header); h != "" {
			header = h
		}
	}
	body := src[open+1 : close]
	body = rewriteReturnStatements(body, oldReturn, newReturn)
	return src[:headStart] + header + src[headEnd:open+1] + body + src[close:], true
}

// rewriteReturnStatements replaces bare `return;` / `return 0;` statements in
// a C function body while skipping comments, string literals and char literals.
// A return is only matched when the keyword is followed by optional whitespace,
// the exact return operand and a semicolon; `return 0;` inside an expression or
// a nested helper is left untouched unless it is the requested statement.
func rewriteReturnStatements(body, oldReturn, newReturn string) string {
	if body == "" || oldReturn == newReturn {
		return body
	}
	var b strings.Builder
	b.Grow(len(body) + 16)
	for i := 0; i < len(body); {
		c := body[i]
		if c == '/' && i+1 < len(body) && body[i+1] == '/' {
			j := i + 2
			for j < len(body) && body[j] != '\n' {
				j++
			}
			b.WriteString(body[i:j])
			i = j
			continue
		}
		if c == '/' && i+1 < len(body) && body[i+1] == '*' {
			j := i + 2
			for j+1 < len(body) && !(body[j] == '*' && body[j+1] == '/') {
				j++
			}
			if j+1 < len(body) {
				j += 2
			} else {
				j = len(body)
			}
			b.WriteString(body[i:j])
			i = j
			continue
		}
		if c == '"' || c == '\'' {
			q := c
			j := i + 1
			for j < len(body) {
				if body[j] == '\\' {
					j += 2
					if j > len(body) {
						j = len(body)
					}
					continue
				}
				if body[j] == q {
					j++
					break
				}
				j++
			}
			b.WriteString(body[i:j])
			i = j
			continue
		}
		if isCIdentByte(c) {
			j := i + 1
			for j < len(body) && isCIdentByte(body[j]) {
				j++
			}
			word := body[i:j]
			if word == "return" && (i == 0 || !isCIdentByte(body[i-1])) {
				k := j
				for k < len(body) && (body[k] == ' ' || body[k] == '\t' || body[k] == '\r' || body[k] == '\n') {
					k++
				}
				end := k
				matched := false
				if strings.HasPrefix(oldReturn, "return ") {
					operand := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(oldReturn, "return "), ";"))
					if strings.HasPrefix(body[end:], operand) {
						end += len(operand)
						for end < len(body) && (body[end] == ' ' || body[end] == '\t' || body[end] == '\r' || body[end] == '\n') {
							end++
						}
						if end < len(body) && body[end] == ';' {
							matched = true
						}
					}
				} else if strings.TrimSpace(oldReturn) == "return;" || strings.TrimSuffix(strings.TrimSpace(oldReturn), ";") == "return" {
					if end < len(body) && body[end] == ';' {
						matched = true
					}
				}
				if matched {
					b.WriteString(newReturn)
					i = end + 1 // consume semicolon
					continue
				}
			}
			b.WriteString(word)
			i = j
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

func isCIdentByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}
