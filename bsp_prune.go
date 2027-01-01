//go:build !js || codegen_worker

package main

import (
	"strings"
)

// bspSTM32SourceForProject returns the embedded STM32 BSP template, with
// component dispatcher switch cases not used by the project removed.
//
// The template contains one dispatcher switch (read/write/init) covering every
// supported component family. Keeping all cases makes the compiler emit and
// the linker retain every driver helper even when the project only uses a DHT
// sensor, which easily blows past the 64 KB flash limit of STM32F103C8T6.
// Projects with user C sources are left untouched because those sources may
// call the generic dispatcher directly.
func bspSTM32SourceForProject(p *Project) string {
	if p == nil || bspSTM32Source == "" {
		return bspSTM32Source
	}
	if len(p.ExtraSources) > 0 || len(p.ImportedFiles) > 0 || len(p.ImportedRaw) > 0 {
		return bspSTM32Source
	}
	used := map[int]bool{}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil {
				continue
			}
			base := blockBaseType(b.Type)
			// Native C blocks may call the generic component API directly.
			if strings.HasPrefix(base, "code.") {
				return bspSTM32Source
			}
			if !strings.HasPrefix(base, "component.") {
				continue
			}
			cid, _ := blockComponentIdentity(b)
			if id := componentDriverID(cid); id > 0 {
				used[id] = true
			}
		}
	}
	out := pruneBSPComponentDispatch(bspSTM32Source, used)
	// Defensive: never hand back a mangled template if a future edit changes
	// the dispatcher shape in a way the line scanner does not understand.
	if out == "" || len(out) < len(bspSTM32Source)/4 ||
		!strings.Contains(out, "void bsp_component_init_model(") ||
		!strings.Contains(out, "int bsp_component_read_model(") ||
		!strings.Contains(out, "void bsp_component_write_model(") {
		return bspSTM32Source
	}
	if out != bspSTM32Source {
		out = quietPrunedBSPWarnings(out)
	}
	return out
}

// Pruning removes component switch arms, which can leave shared-template
// locals set-but-unused and static helper functions unreferenced. They are
// harmless (the linker drops the helpers), but Keil AC6/GCC would otherwise
// report dozens of -Wunused-* warnings for generated projects. Suppress only
// those pruning-induced diagnostics in the generated BSP source.
func quietPrunedBSPWarnings(src string) string {
	const pragmas = `
/* Pruned component dispatcher: unused helpers are expected; linker removes them. */
#if defined(__clang__)
#pragma clang diagnostic ignored "-Wunused-function"
#pragma clang diagnostic ignored "-Wunused-variable"
#pragma clang diagnostic ignored "-Wunused-but-set-variable"
#elif defined(__GNUC__)
#pragma GCC diagnostic ignored "-Wunused-function"
#pragma GCC diagnostic ignored "-Wunused-variable"
#pragma GCC diagnostic ignored "-Wunused-but-set-variable"
#endif
`
	anchor := "#include <string.h>\n"
	if idx := strings.Index(src, anchor); idx >= 0 {
		pos := idx + len(anchor)
		return src[:pos] + pragmas + src[pos:]
	}
	return pragmas + src
}

func pruneBSPComponentDispatch(src string, used map[int]bool) string {
	for _, fn := range []string{
		"void bsp_component_init_model(",
		"int bsp_component_read_model(",
		"void bsp_component_write_model(",
		"void bsp_component_power_model(",
	} {
		src = pruneBSPComponentFunction(src, fn, used)
	}
	return src
}

func pruneBSPComponentFunction(src, signature string, used map[int]bool) string {
	start := strings.Index(src, signature)
	if start < 0 {
		return src
	}
	brace := strings.Index(src[start:], "{")
	if brace < 0 {
		return src
	}
	braceAbs := start + brace
	bodyEnd := matchCBlockEnd(src, braceAbs)
	if bodyEnd <= braceAbs {
		return src
	}
	body := src[braceAbs+1 : bodyEnd]
	spans := findAllDriverSwitches(body)
	if len(spans) == 0 {
		return src
	}
	// Splice from the end so earlier offsets remain valid.
	for i := len(spans) - 1; i >= 0; i-- {
		sp := spans[i]
		body = body[:sp.bodyStart] + pruneDriverSwitchBody(body[sp.bodyStart:sp.bodyEnd], used) + body[sp.bodyEnd:]
	}
	return src[:braceAbs+1] + body + src[bodyEnd:]
}

type bspSwitchSpan struct {
	bodyStart int // index just after the switch opening brace
	bodyEnd   int // index of the matching closing brace
}

func findAllDriverSwitches(body string) []bspSwitchSpan {
	var spans []bspSwitchSpan
	idx := 0
	for {
		rel := strings.Index(body[idx:], "switch")
		if rel < 0 {
			return spans
		}
		pos := idx + rel
		after := pos + len("switch")
		// Require a word boundary before "switch" (avoid comments/identifiers).
		if pos > 0 {
			c := body[pos-1]
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
				idx = after
				continue
			}
		}
		openParen := strings.Index(body[after:], "(")
		if openParen < 0 {
			return spans
		}
		openAbs := after + openParen
		closeParen := matchCParen(body, openAbs)
		if closeParen < 0 {
			return spans
		}
		cond := strings.TrimSpace(body[openAbs+1 : closeParen])
		if cond != "driver_id" && cond != "driver" {
			idx = closeParen + 1
			continue
		}
		openBrace := strings.Index(body[closeParen:], "{")
		if openBrace < 0 {
			return spans
		}
		openAbs = closeParen + openBrace
		end := matchCBlockEnd(body, openAbs)
		if end < 0 {
			return spans
		}
		if cond == "driver_id" {
			spans = append(spans, bspSwitchSpan{bodyStart: openAbs + 1, bodyEnd: end})
		}
		idx = end + 1
	}
}

func matchCParen(s string, open int) int {
	depth := 0
	inStr := byte(0)
	for i := open; i < len(s); i++ {
		c := s[i]
		if inStr != 0 {
			if c == '\\' {
				i++
			} else if c == inStr {
				inStr = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			inStr = c
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func matchCBlockEnd(s string, open int) int {
	depth := 0
	inStr := byte(0)
	lineComment := false
	blockComment := false
	for i := open; i < len(s); i++ {
		c := s[i]
		if lineComment {
			if c == '\n' {
				lineComment = false
			}
			continue
		}
		if blockComment {
			if c == '*' && i+1 < len(s) && s[i+1] == '/' {
				blockComment = false
				i++
			}
			continue
		}
		if inStr != 0 {
			if c == '\\' {
				i++
			} else if c == inStr {
				inStr = 0
			}
			continue
		}
		if c == '/' && i+1 < len(s) {
			if s[i+1] == '/' {
				lineComment = true
				i++
				continue
			}
			if s[i+1] == '*' {
				blockComment = true
				i++
				continue
			}
		}
		if c == '"' || c == '\'' {
			inStr = c
			continue
		}
		if c == '{' {
			depth++
		} else if c == '}' {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func bspComponentIDByMacro(name string) (int, bool) {
	name = strings.ToUpper(strings.TrimSpace(name))
	for i, c := range ListComponents() {
		if strings.ToUpper(c.ID) == name {
			return i + 1, true
		}
	}
	return 0, false
}

func parseBSPCaseLabel(line string) (id int, isDefault bool, ok bool) {
	t := strings.TrimSpace(line)
	if strings.HasPrefix(t, "default") {
		rest := strings.TrimSpace(t[len("default"):])
		if strings.HasPrefix(rest, ":") {
			return 0, true, true
		}
		return 0, false, false
	}
	if !strings.HasPrefix(t, "case") {
		return 0, false, false
	}
	rest := strings.TrimSpace(t[len("case"):])
	if !strings.HasPrefix(rest, "BSP_COMP_ID_") {
		return 0, false, false
	}
	rest = strings.TrimPrefix(rest, "BSP_COMP_ID_")
	colon := strings.Index(rest, ":")
	if colon <= 0 {
		return 0, false, false
	}
	name := strings.TrimSpace(rest[:colon])
	name = strings.TrimSpace(strings.SplitN(name, "/*", 2)[0])
	if id, exists := bspComponentIDByMacro(name); exists {
		return id, false, true
	}
	return 0, false, false
}

// pruneDriverSwitchBody removes case groups whose BSP_COMP_ID_* labels are
// not in used. Consecutive labels (fallthrough groups) stay together; the
// default branch is always retained.
func pruneDriverSwitchBody(body string, used map[int]bool) string {
	lines := strings.SplitAfter(body, "\n")
	var out strings.Builder
	var seg []string
	hasLabel := false
	keep := false
	segHasBody := false
	depth := 0
	flush := func() {
		if len(seg) == 0 {
			return
		}
		if !hasLabel || keep {
			for _, l := range seg {
				out.WriteString(l)
			}
		}
		seg = nil
		hasLabel = false
		keep = false
		segHasBody = false
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if depth == 0 && trimmed != "" && !strings.HasPrefix(trimmed, "/*") && !strings.HasPrefix(trimmed, "//") {
			if id, isDefault, ok := parseBSPCaseLabel(line); ok {
				if hasLabel && segHasBody {
					flush()
				}
				if len(seg) == 0 {
					hasLabel = true
				}
				seg = append(seg, line)
				if isDefault || used[id] {
					keep = true
				}
				if strings.Contains(trimmed, "{") {
					segHasBody = true
				}
				depth += braceDeltaOutsideLiterals(line)
				continue
			}
		}
		if len(seg) == 0 {
			// Prologue or code before the first case label: always keep.
			out.WriteString(line)
		} else {
			seg = append(seg, line)
			if trimmed != "" {
				segHasBody = true
			}
		}
		depth += braceDeltaOutsideLiterals(line)
		if depth < 0 {
			depth = 0
		}
	}
	flush()
	return out.String()
}

func braceDeltaOutsideLiterals(line string) int {
	d := 0
	inStr := byte(0)
	for i := 0; i < len(line); i++ {
		c := line[i]
		if inStr != 0 {
			if c == '\\' {
				i++
			} else if c == inStr {
				inStr = 0
			}
			continue
		}
		if c == '/' && i+1 < len(line) {
			if line[i+1] == '/' {
				break
			}
			if line[i+1] == '*' {
				end := strings.Index(line[i+2:], "*/")
				if end < 0 {
					break
				}
				i += 2 + end + 1
				continue
			}
		}
		if c == '"' || c == '\'' {
			inStr = c
			continue
		}
		if c == '{' {
			d++
		} else if c == '}' {
			d--
		}
	}
	return d
}