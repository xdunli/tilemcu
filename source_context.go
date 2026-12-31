package main

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var (
	reMainPrototypeLine = regexp.MustCompile(`^\s*(?:extern\s+)?(?:void|int|signed|unsigned|short|long|char|float|double|[A-Za-z_][A-Za-z0-9_]*)[A-Za-z0-9_\s\*]*\bmain\s*\([^;{}]*\)\s*;\s*$`)
	reMainPrototypeAny  = regexp.MustCompile(`(?m)^\s*(?:extern\s+)?(?:void|int|signed|unsigned|short|long|char|float|double|[A-Za-z_][A-Za-z0-9_]*(?:\s+|\s*\*+\s*))+\bmain\s*\([^;{}]*\)\s*;\s*$`)
)

// CFileContext summarizes the file-scope declarations of a C source/header.
// It backs the UI "file context" panel and keeps imported projects auditable.
type CFileContext struct {
	Includes   []string `json:"includes,omitempty"`
	Macros     []string `json:"macros,omitempty"`
	Typedefs   []string `json:"typedefs,omitempty"`
	Globals    []string `json:"globals,omitempty"`
	Prototypes []string `json:"prototypes,omitempty"`
}

func (c *CFileContext) SymbolCount() int {
	if c == nil {
		return 0
	}
	return len(c.Includes) + len(c.Macros) + len(c.Typedefs) + len(c.Globals) + len(c.Prototypes)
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
// are kept intact.
func StripCFunctionBodies(src string) string {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	n := len(src)
	var out strings.Builder
	topStart := 0  // start of text not yet copied to out
	stmtStart := 0 // start after the previous top-level ';', '}' or preprocessor line
	for i := 0; i < n; {
		c := src[i]
		if i+1 < n && c == '/' && src[i+1] == '/' {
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
			if i+1 < n {
				i += 2
			}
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
		// Preprocessor lines (including indented ones) are kept in the output
		// but never belong to a function header.
		if preprocLineAt(src, i) {
			i = skipPreprocLine(src, i)
			stmtStart = i
			continue
		}
		if c == ';' || c == '}' {
			i++
			stmtStart = i
			continue
		}
		if c == '{' {
			headerRaw := src[stmtStart:i]
			_, _, isFn := parseFuncHeader(headerRaw)
			closeIdx, found := findMatchingBrace(src, i)
			if !found {
				break
			}
			if isFn {
				// Keep the exact header plus preprocessor/declarations before it,
				// replacing the body with a prototype.
				out.WriteString(src[topStart:i])
				out.WriteString(";\n")
				i = closeIdx + 1
				topStart = i
				stmtStart = i
				continue
			}
			// Non-function braced block (typedef struct / enum / initializer):
			// keep scanning; the whole span stays in topStart.. and a following
			// ';' closes the statement.
			i = closeIdx + 1
			continue
		}
		i++
	}
	if topStart < n {
		out.WriteString(src[topStart:])
	}
	return out.String()
}

// ExtractFileScopePreamble returns the file-scope declarations (headers,
// macros, types, globals, prototypes) of a C source, without function bodies.
func ExtractFileScopePreamble(src string) string {
	stripped := StripCFunctionBodies(src)
	lines := strings.Split(stripped, "\n")
	keep := make([]string, 0, len(lines))
	lastBlank := false
	for _, ln := range lines {
		trimmed := strings.TrimRight(ln, " \t")
		// A prototype for main() would conflict with the generated int main(void).
		if reMainPrototypeLine.MatchString(trimmed) {
			continue
		}
		if strings.TrimSpace(trimmed) == "" {
			if lastBlank {
				continue
			}
			lastBlank = true
		} else {
			lastBlank = false
		}
		keep = append(keep, trimmed)
	}
	out := strings.TrimSpace(strings.Join(keep, "\n"))
	return strings.TrimSpace(reMainPrototypeAny.ReplaceAllString(out, ""))
}

// ExtractCFileContext scans includes / macros / typedefs / globals /
// prototypes at file scope.
func ExtractCFileContext(src string) *CFileContext {
	ctx := &CFileContext{}
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")

	// Preprocessor lines (handle backslash continuations).
	lines := strings.Split(src, "\n")
	var nonPP strings.Builder
	for i := 0; i < len(lines); i++ {
		ln := lines[i]
		trim := strings.TrimSpace(ln)
		if strings.HasPrefix(trim, "#") {
			full := ln
			for strings.HasSuffix(strings.TrimRight(full, " \t"), "\\") && i+1 < len(lines) {
				i++
				full = strings.TrimRight(full, " \t") + "\n" + lines[i]
			}
			low := strings.ToLower(strings.TrimSpace(full))
			if strings.HasPrefix(low, "#include") {
				ctx.Includes = appendUniqueString(ctx.Includes, strings.TrimSpace(full))
			} else if strings.HasPrefix(low, "#define") {
				rest := strings.TrimSpace(full[len("#define"):])
				name := rest
				if idx := strings.IndexAny(rest, " \t("); idx >= 0 {
					name = rest[:idx]
				}
				if name != "" {
					ctx.Macros = appendUniqueString(ctx.Macros, name)
				}
			}
			continue
		}
		nonPP.WriteString(ln)
		nonPP.WriteByte('\n')
	}

	stripped := StripCFunctionBodies(nonPP.String())
	for _, stmt := range splitTopLevelStatements(stripped) {
		s := strings.TrimSpace(stripCComments(stmt))
		if s == "" || strings.HasPrefix(s, "#") || strings.HasPrefix(s, "extern \"C\"") {
			continue
		}
		if strings.HasPrefix(s, "typedef") {
			if name := lastIdentifier(s); name != "" {
				ctx.Typedefs = appendUniqueString(ctx.Typedefs, name)
			}
			continue
		}
		if isLikelyPrototype(s) {
			if name := funcNameBeforeParen(s); name != "" {
				ctx.Prototypes = appendUniqueString(ctx.Prototypes, name)
			}
			continue
		}
		// Global variable declaration (possibly comma-separated).
		if strings.HasPrefix(s, "extern ") || !strings.Contains(s, "(") {
			for _, name := range declaredVarNames(s) {
				ctx.Globals = appendUniqueString(ctx.Globals, name)
			}
		}
	}
	if ctx.SymbolCount() == 0 {
		return ctx
	}
	return ctx
}

func appendUniqueString(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

func splitTopLevelStatements(src string) []string {
	var out []string
	depth := 0
	start := 0
	n := len(src)
	for i := 0; i < n; i++ {
		c := src[i]
		if c == '"' || c == '\'' {
			q := c
			i++
			for i < n {
				if src[i] == '\\' {
					i += 2
					continue
				}
				if src[i] == q {
					break
				}
				i++
			}
			continue
		}
		if c == '/' && i+1 < n && src[i+1] == '/' {
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		if c == '/' && i+1 < n && src[i+1] == '*' {
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			i++
			continue
		}
		switch c {
		case '{', '(', '[':
			depth++
		case '}', ')', ']':
			if depth > 0 {
				depth--
			}
		case ';':
			if depth == 0 {
				out = append(out, src[start:i])
				start = i + 1
			}
		}
	}
	if start < n {
		if tail := strings.TrimSpace(src[start:]); tail != "" {
			out = append(out, tail)
		}
	}
	return out
}

func lastIdentifier(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "; \t\n")
	// Ignore trailing array bounds.
	if idx := strings.Index(s, "["); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	i := len(s)
	for i > 0 && isSourceIdentRune(rune(s[i-1])) {
		i--
	}
	return s[i:]
}

func isSourceIdentRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func isLikelyPrototype(s string) bool {
	paren := strings.Index(s, "(")
	if paren < 0 {
		return false
	}
	eq := strings.Index(s, "=")
	if eq >= 0 && eq < paren {
		return false
	}
	if !strings.HasSuffix(strings.TrimSpace(s), ")") {
		// Allow trailing attribute macros like __attribute__((...)) / PACKED.
		return false
	}
	prefix := strings.TrimSpace(s[:paren])
	return prefix != "" && !strings.ContainsAny(prefix, "=,{}")
}

func funcNameBeforeParen(s string) string {
	paren := strings.Index(s, "(")
	if paren <= 0 {
		return ""
	}
	head := strings.TrimSpace(s[:paren])
	i := len(head)
	for i > 0 && isSourceIdentRune(rune(head[i-1])) {
		i--
	}
	return head[i:]
}

func declaredVarNames(s string) []string {
	// Strip storage qualifiers and common section/attribute decorators.
	s = strings.TrimSpace(s)
	for _, kw := range []string{"extern ", "static ", "volatile ", "const "} {
		s = strings.TrimPrefix(s, kw)
	}
	// Remove initializer parts to simplify comma splitting at top level.
	parts := []string{}
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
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
	}
	parts = append(parts, s[start:])
	names := []string{}
	for _, part := range parts {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if eq := strings.Index(p, "="); eq >= 0 {
			p = strings.TrimSpace(p[:eq])
		}
		if br := strings.Index(p, "["); br >= 0 {
			p = strings.TrimSpace(p[:br])
		}
		// Remove trailing attribute macros / bitfield colons.
		if colon := strings.Index(p, ":"); colon >= 0 {
			p = strings.TrimSpace(p[:colon])
		}
		name := lastIdentifier(p)
		if name == "" || !isASCIIIdentStart(name[0]) {
			continue
		}
		switch name {
		case "if", "for", "while", "switch", "return", "sizeof":
			continue
		}
		names = append(names, name)
	}
	return names
}

// fileContextForRoutine resolves the source file of a routine and returns its
// file-scope context summary (from imported sources or extra sources).
func fileContextForRoutine(p *Project, r *Routine) (*CFileContext, string) {
	if p == nil || r == nil || r.SourceRef == "" {
		return nil, ""
	}
	rel := strings.Split(r.SourceRef, ":")[0]
	rel = strings.ReplaceAll(rel, "\\", "/")
	if src, ok := p.ImportedFiles[rel]; ok {
		return ExtractCFileContext(src), rel
	}
	for k, src := range p.ImportedFiles {
		if strings.EqualFold(strings.ReplaceAll(k, "\\", "/"), rel) {
			return ExtractCFileContext(src), k
		}
	}
	if src, ok := p.ExtraSources[rel]; ok {
		return ExtractCFileContext(src), rel
	}
	return nil, rel
}

func sortedKeysOfContext(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
