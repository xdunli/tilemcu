//go:build js && !codegen_worker

package app

import (
	"regexp"
	"strconv"
	"strings"
)

// The browser main module no longer compiles the code generator, but several
// UI files share small C-formatting / pin helpers or define block descriptors
// alongside generator-only emit methods. These copies keep the UI compiling;
// actual generation happens in the lazy codegen WASM worker.

var fnNameRe = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\s*\([^;{}]*\)\s*$`)

func functionNameFromSignature(sig string) string {
	m := fnNameRe.FindStringSubmatch(strings.TrimSpace(sig))
	if len(m) >= 2 {
		return m[1]
	}
	return ""
}

func cExpr(v string) string {
	v = strings.TrimSpace(strings.ReplaceAll(v, "\r", ""))
	for strings.HasSuffix(v, ";") {
		v = strings.TrimSpace(strings.TrimSuffix(v, ";"))
	}
	if v == "" {
		return "0"
	}
	return v
}

func cStringLit(s string) string {
	return strconv.Quote(s)
}

func cIntValue(s string, def int) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}

func cHexValue(s string, def int) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	if n, err := strconv.ParseInt(s, 0, 64); err == nil {
		return int(n)
	}
	return def
}

var cKeywords = map[string]bool{
	"auto": true, "break": true, "case": true, "char": true, "const": true, "continue": true,
	"default": true, "do": true, "double": true, "else": true, "enum": true, "extern": true,
	"float": true, "for": true, "goto": true, "if": true, "inline": true, "int": true,
	"long": true, "register": true, "restrict": true, "return": true, "short": true,
	"signed": true, "sizeof": true, "static": true, "struct": true, "switch": true,
	"typedef": true, "union": true, "unsigned": true, "void": true, "volatile": true, "while": true,
	"bool": true, "true": true, "false": true, "NULL": true,
}

func cVarName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = "value"
	}
	var b strings.Builder
	for i, r := range s {
		ok := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9' && i > 0)
		if ok {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '.' {
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		out = "value"
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = "v_" + out
	}
	if cKeywords[out] {
		out = "v_" + out
	}
	return out
}

func uartFormatSpecPositions(s string) []int                            { return nil }
func splitUARTFormatArgs(raw string) []string                           { return nil }
func (g *genCtx) inferUARTFormatArgs(data string, specs []int) []string { return nil }

// Generator-only genCtx helpers referenced by shared block-definition files.
func (g *genCtx) warn(msg string)                                     {}
func (g *genCtx) addVar(raw string) string                            { return "" }
func (g *genCtx) addVarTyped(raw, typ, init string) string            { return "" }
func (g *genCtx) addVarAny(raw string) string                         { return "" }
func (g *genCtx) addBuffer(raw string) string                         { return "" }
func (g *genCtx) addBufferSized(raw string, size int) string          { return "" }
func (g *genCtx) bufferSize(name string) int                          { return 0 }
func (g *genCtx) addIncludeRaw(raw string)                            {}
func (g *genCtx) nextBlock(r *Routine, from, port string) string      { return "" }
func (g *genCtx) sortedOutEdges(r *Routine, from, port string) []Edge { return nil }
func (g *genCtx) emitFromEdge(r *Routine, from, port string, indent int, path map[string]bool) string {
	return ""
}
func (g *genCtx) emitChain(r *Routine, blockID string, indent int, path map[string]bool) string {
	return ""
}
func (g *genCtx) registerISR(r *Routine, b *Block, isrName, port, sig string, indent int, path map[string]bool) {
}
