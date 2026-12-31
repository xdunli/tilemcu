package main

import "strings"

// CFunc is one function extracted from a C/C++ source file.
type CFunc struct {
	Name      string
	Signature string
	Body      string
	File      string
	Line      int
}
// preprocLineAt reports whether src[i] is the '#' of a preprocessor directive
// line, allowing leading spaces/tabs before '#'.
func preprocLineAt(src string, i int) bool {
	if i < 0 || i >= len(src) || src[i] != '#' {
		return false
	}
	for j := i - 1; j >= 0; j-- {
		switch src[j] {
		case ' ', '\t', '\r':
			continue
		case '\n':
			return true
		default:
			return false
		}
	}
	return true
}

// skipPreprocLine advances past one preprocessor line, joining backslash-continued lines.
func skipPreprocLine(src string, i int) int {
	n := len(src)
	for i < n {
		if src[i] == '\\' && i+1 < n && src[i+1] == '\n' {
			i += 2
			continue
		}
		if src[i] == '\n' {
			return i + 1
		}
		i++
	}
	return n
}

// StripCFunctionBodies removes top-level function definitions (including their
// bodies) while preserving preprocessor lines, typedefs, globals and
// prototypes. Braced non-function blocks (typedef struct, enum, initializer)

// ---- Lightweight C function parser ----


func stripCComments(s string) string {
	var b strings.Builder
	n := len(s)
	for i := 0; i < n; {
		if i+1 < n && s[i] == '/' && s[i+1] == '/' {
			i += 2
			for i < n && s[i] != '\n' {
				i++
			}
			b.WriteByte(' ')
			continue
		}
		if i+1 < n && s[i] == '/' && s[i+1] == '*' {
			i += 2
			for i+1 < n && !(s[i] == '*' && s[i+1] == '/') {
				i++
			}
			if i+1 < n {
				i += 2
			}
			b.WriteByte(' ')
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func collapseSpaces(s string) string {
	fields := strings.Fields(s)
	return strings.Join(fields, " ")
}

func findMatchingBrace(src string, openIdx int) (int, bool) {
	if openIdx < 0 || openIdx >= len(src) || src[openIdx] != '{' {
		return -1, false
	}
	depth := 0
	n := len(src)
	for i := openIdx; i < n; {
		c := src[i]
		if i+1 < n && c == '/' && src[i+1] == '/' {
			i += 2
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < n && c == '/' && src[i+1] == '*' {
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			i += 2
			continue
		}
		if c == '"' || c == '\'' {
			quote := c
			i++
			for i < n {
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
		if c == '{' {
			depth++
		} else if c == '}' {
			depth--
			if depth == 0 {
				return i, true
			}
		}
		i++
	}
	return -1, false
}

func isASCIIIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func parseFuncHeader(raw string) (string, string, bool) {
	h := collapseSpaces(stripCComments(raw))
	if h == "" || len(h) > 600 {
		return "", "", false
	}
	if strings.ContainsAny(h, "#=<>|") {
		return "", "", false
	}
	if strings.HasPrefix(h, "typedef ") || strings.HasPrefix(h, "using ") || strings.HasPrefix(h, "namespace ") || strings.HasPrefix(h, "template") {
		return "", "", false
	}
	if !strings.HasSuffix(h, ")") || !strings.Contains(h, "(") {
		return "", "", false
	}
	name := functionNameFromSignature(h)
	if name == "" {
		return "", "", false
	}
	switch name {
	case "if", "for", "while", "switch", "catch", "return", "sizeof", "do", "else":
		return "", "", false
	}
	if !isASCIIIdentStart(name[0]) {
		return "", "", false
	}
	// Must have a return type / storage prefix before the function name.
	idx := strings.LastIndex(h, name)
	if idx <= 0 {
		return "", "", false
	}
	prefix := strings.TrimSpace(h[:idx])
	if prefix == "" {
		return "", "", false
	}
	return name, h, true
}

// ExtractCFunctions finds top-level C/C++ function definitions and returns
// their normalized signatures and bodies (without outer braces).
func ExtractCFunctions(src string) []CFunc {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	n := len(src)
	funcs := []CFunc{}
	topStart := 0
	for i := 0; i < n; {
		c := src[i]
		// Skip line comments at top level.
		if i+1 < n && c == '/' && src[i+1] == '/' {
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		// Skip block comments at top level.
		if i+1 < n && c == '/' && src[i+1] == '*' {
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			if i+1 < n {
				i += 2
			}
			continue
		}
		// Skip string/char literals at top level.
		if c == '"' || c == '\'' {
			quote := c
			i++
			for i < n {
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
		// Skip preprocessor lines at top level (including indented directives).
		if preprocLineAt(src, i) {
			i = skipPreprocLine(src, i)
			topStart = i
			continue
		}
		if c == ';' {
			topStart = i + 1
			i++
			continue
		}
		if c == '}' {
			topStart = i + 1
			i++
			continue
		}
		if c == '{' {
			headerRaw := src[topStart:i]
			name, sig, ok := parseFuncHeader(headerRaw)
			closeIdx, found := findMatchingBrace(src, i)
			if !found {
				break
			}
			if ok {
				body := src[i+1 : closeIdx]
				body = strings.Trim(body, "\n")
				// Trim trailing whitespace on each line.
				lines := strings.Split(body, "\n")
				for li := range lines {
					lines[li] = strings.TrimRight(lines[li], " \t\r")
				}
				body = strings.Join(lines, "\n")
				line := 1 + strings.Count(src[:topStart], "\n")
				lead := src[topStart:i]
				line += strings.Count(lead, "\n") - strings.Count(strings.TrimLeft(lead, " \t\n"), "\n")
				funcs = append(funcs, CFunc{
					Name:      name,
					Signature: sig,
					Body:      strings.ToValidUTF8(body, "?"),
					Line:      line,
				})
				if len(funcs) >= 2000 {
					return funcs
				}
			}
			// Skip whole top-level block (function body or extern "C" { ... }).
			i = closeIdx + 1
			topStart = i
			continue
		}
		i++
	}
	return funcs
}

