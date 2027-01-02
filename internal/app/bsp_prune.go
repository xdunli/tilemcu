//go:build !js || codegen_worker

package app

import (
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// bspSTM32SourceForProject returns the embedded STM32 BSP template, with
// component dispatcher switch cases not used by the project removed.
//
// The template contains one dispatcher switch (read/write/init) covering every
// supported component family. Keeping all cases makes the compiler emit and
// the linker retain every driver helper even when the project only uses a DHT
// sensor, which easily blows past the 64 KB flash limit of STM32F103C8T6.
// Custom/imported sources may reference explicit BSP_COMP_ID_* macros; those
// arms are retained while unrelated drivers are still pruned.
func bspSTM32SourceForProject(p *Project) string {
	if p == nil || bspSTM32Source == "" {
		return bspSTM32Source
	}
	out := pruneBSPForProject(bspSTM32Source, p)
	if out == "" || len(out) < len(bspSTM32Source)/10 ||
		!strings.Contains(out, "void bsp_component_init_model(") ||
		!strings.Contains(out, "int bsp_component_read_model(") ||
		!strings.Contains(out, "void bsp_component_write_model(") {
		return bspSTM32Source
	}
	return out
}

// pruneTilePlatformForProject applies the same project-scoped pruning to the
// portable/host simulation BSP (Core/Src/tile_platform.c). That template uses
// the tile_* symbol family while the shared pruner operates on bsp_* names, so
// map the component/gap/T7 symbols to the shared namespace, prune, then map
// back. This keeps host simulation, WASM simulation and portable source
// exports from shipping the full gap/T7 driver catalog for projects that only
// use a handful of components.
func pruneTilePlatformForProject(src string, p *Project) string {
	if src == "" || p == nil {
		return src
	}
	toBSP := strings.NewReplacer(
		"TILE_COMP_ID_", "BSP_COMP_ID_",
		"tile_component_", "bsp_component_",
		"tile_gap_", "bsp_gap_",
		"tile_t7_", "bsp_t7_",
		"tile_is_gap_driver", "bsp_is_gap_driver",
	)
	toTile := strings.NewReplacer(
		"BSP_COMP_ID_", "TILE_COMP_ID_",
		"bsp_component_", "tile_component_",
		"bsp_gap_", "tile_gap_",
		"bsp_t7_", "tile_t7_",
		"bsp_is_gap_driver", "tile_is_gap_driver",
	)
	mapped := toBSP.Replace(src)
	out := pruneBSPForProject(mapped, p)
	if out == mapped || out == "" {
		return src
	}
	out = toTile.Replace(out)
	if !cBracesOutsideLiteralsBalanced(out) {
		return src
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
#pragma clang diagnostic ignored "-Wunused-parameter"
#elif defined(__GNUC__)
#pragma GCC diagnostic ignored "-Wunused-function"
#pragma GCC diagnostic ignored "-Wunused-variable"
#pragma GCC diagnostic ignored "-Wunused-but-set-variable"
#pragma GCC diagnostic ignored "-Wunused-parameter"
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
	var labels []string  // retained case/default label lines in current fallthrough group
	var pending []string // comment/blank lines before the group body starts
	var groupBody []string
	groupKeep := false
	hasLabel := false
	hasBody := false
	depth := 0

	flush := func() {
		if !hasLabel {
			return
		}
		if groupKeep {
			for _, l := range labels {
				out.WriteString(l)
			}
			for _, l := range pending {
				out.WriteString(l)
			}
			for _, l := range groupBody {
				out.WriteString(l)
			}
		}
		labels = nil
		pending = nil
		groupBody = nil
		groupKeep = false
		hasLabel = false
		hasBody = false
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		isComment := strings.HasPrefix(trimmed, "/*") || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "*")
		if depth == 0 && trimmed != "" && !isComment {
			if id, isDefault, ok := parseBSPCaseLabel(line); ok {
				if hasLabel && hasBody {
					flush()
				}
				hasLabel = true
				keepThis := isDefault || used[id]
				if keepThis {
					groupKeep = true
					labels = append(labels, line)
				}
				if bspCaseLineHasInlineBody(trimmed) {
					hasBody = true
					if !keepThis && groupKeep && braceDeltaOutsideLiterals(line) > 0 {
						// A fallthrough group may put its opening brace on a later
						// (unused) label line, e.g. `case A: case B: { ... }`.
						// Keep the brace so the retained group stays balanced.
						if bracePos := strings.Index(trimmed, "{"); bracePos >= 0 {
							lead := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
							labels = append(labels, lead+trimmed[bracePos:]+"\n")
						}
					}
				}
				depth += braceDeltaOutsideLiterals(line)
				if depth < 0 {
					depth = 0
				}
				continue
			}
		}
		if !hasLabel {
			// Prologue before the first case label: always keep.
			out.WriteString(line)
		} else if trimmed == "" || isComment {
			// Comments/blanks belong to whichever group surrounds them; keep them
			// only if that group has at least one retained label.
			pending = append(pending, line)
		} else {
			hasBody = true
			groupBody = append(groupBody, line)
		}
		depth += braceDeltaOutsideLiterals(line)
		if depth < 0 {
			depth = 0
		}
	}
	flush()
	return out.String()
}

// bspCaseLineHasInlineBody reports whether a `case ...: return ...;` line
// already carries its body on the same line (common in compact driver
// dispatchers). Without this, consecutive one-line cases were treated as one
// fallthrough group and any retained default kept the entire switch.
func bspCaseLineHasInlineBody(trimmed string) bool {
	colon := strings.Index(trimmed, ":")
	if colon < 0 {
		return false
	}
	rest := strings.TrimSpace(trimmed[colon+1:])
	if rest == "" || strings.HasPrefix(rest, "//") || strings.HasPrefix(rest, "/*") {
		return false
	}
	return true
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

// ---------------------------------------------------------------------------
// Project-scoped BSP pruning for CMSIS / RISC-V exports.
//
// The shared BSP template carries every community sensor driver and the full
// gap catalog so one template covers every board. When a generated project only
// uses a handful of components, keeping all of those static helpers referenced
// from bsp_gap_model_refine()/bsp_gap_family_base() prevents --gc-sections from
// dropping them (and blows past 64 KB flash on small MCUs). This pruner:
//   1. removes unused BSP_COMP_ID_* dispatcher arms;
//   2. keeps only model branches needed by the project in bsp_gap_model_refine();
//   3. trims the explicit gap catalog table to the project's model tokens;
//   4. performs a conservative static-function reachability pass so drivers no
//      longer referenced from kept code disappear from the generated C file.
// Explicit BSP_COMP_ID_* references in custom sources keep only those arms.
// ---------------------------------------------------------------------------

type bspPruneUsage struct {
	used                map[int]bool
	tokens              map[string]bool
	missingModelDrivers map[int]bool
}

func bspNormalizeToken(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	return b.String()
}

func bspTokensMatch(a, b string) bool {
	na, nb := bspNormalizeToken(a), bspNormalizeToken(b)
	if na == "" || nb == "" {
		return false
	}
	return strings.Contains(na, nb) || strings.Contains(nb, na)
}

func collectBSPPruneUsage(p *Project) (bspPruneUsage, bool) {
	u := bspPruneUsage{
		used:                map[int]bool{},
		tokens:              map[string]bool{},
		missingModelDrivers: map[int]bool{},
	}
	if p == nil {
		return u, false
	}
	addToken := func(s string) {
		n := bspNormalizeToken(s)
		if n != "" {
			u.tokens[n] = true
		}
	}
	collectTextUsage := func(text string) {
		// Explicit BSP_COMP_ID_* / TILE_COMP_ID_* references in custom/imported
		// sources keep only those dispatcher arms instead of dumping the whole
		// 11k-line template.
		for _, macro := range []string{"BSP_COMP_ID_", "TILE_COMP_ID_"} {
			for pos := 0; ; {
				rel := strings.Index(text[pos:], macro)
				if rel < 0 {
					break
				}
				i := pos + rel + len(macro)
				j := i
				for j < len(text) {
					c := text[j]
					if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_') {
						break
					}
					j++
				}
				name := text[i:j]
				if id, ok := bspComponentIDByMacro(name); ok {
					u.used[id] = true
					addToken(name)
				}
				pos = j
			}
		}
	}
	for _, files := range []map[string]string{p.ExtraSources, p.ImportedFiles} {
		for _, text := range files {
			collectTextUsage(text)
		}
	}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil {
				continue
			}
			base := blockBaseType(b.Type)
			// Native C blocks may explicitly reference a component ID; scan their
			// source instead of disabling pruning for any project with custom code.
			if strings.HasPrefix(base, "code.") {
				for _, v := range b.Params {
					collectTextUsage(v)
				}
				continue
			}
			if !strings.HasPrefix(base, "component.") && !strings.HasPrefix(base, "oled.") {
				continue
			}
			cid, model := blockComponentIdentity(b)
			if cid == "" && model == "" {
				continue
			}
			addToken(model)
			if len(bspNormalizeToken(cid)) >= 3 {
				addToken(cid)
			}
			driverID := componentDriverID(cid)
			if driverID > 0 {
				u.used[driverID] = true
			}
			modelMissing := bspNormalizeToken(model) == ""
			specFound := false
			for _, c := range ListComponents() {
				if strings.EqualFold(c.ID, cid) {
					specFound = true
					addToken(c.Name)
					models := componentModelList(c)
					if modelMissing {
						if len(models) > 0 && len(models) <= 32 {
							for _, m := range models {
								addToken(m)
							}
						} else if driverID > 0 {
							u.missingModelDrivers[driverID] = true
						}
					}
					break
				}
			}
			if !specFound && modelMissing && driverID > 0 {
				u.missingModelDrivers[driverID] = true
			}
		}
	}
	return u, true
}

// BSP pruning output depends only on the template and the project's component
// usage set, not on numeric parameters or routine logic. Cache recent results
// so code-preview regeneration after ordinary edits (changing a delay, pin,
// text, etc.) reuses the previously pruned multi-hundred-KB BSP.
type bspPruneCacheEntry struct {
	key uint64
	sig string
	out string
}

var bspPruneCache struct {
	mu      sync.Mutex
	entries []bspPruneCacheEntry
}

const bspPruneCacheLimit = 12

func bspPruneHash(src string, sig string) uint64 {
	const offset = 14695981039346656037
	const prime = 1099511628211
	h := uint64(offset)
	for i := 0; i < len(src); i++ {
		h ^= uint64(src[i])
		h *= prime
	}
	h ^= 0xff
	h *= prime
	for i := 0; i < len(sig); i++ {
		h ^= uint64(sig[i])
		h *= prime
	}
	return h
}

func bspPruneUsageSignature(u bspPruneUsage, p *Project) string {
	if p == nil {
		return ""
	}
	var b strings.Builder
	appendInts := func(prefix string, m map[int]bool) {
		if len(m) == 0 {
			return
		}
		ids := make([]int, 0, len(m))
		for id := range m {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		b.WriteString(prefix)
		for _, id := range ids {
			b.WriteString(strconv.Itoa(id))
			b.WriteByte(',')
		}
		b.WriteByte(';')
	}
	appendInts("u=", u.used)
	appendInts("m=", u.missingModelDrivers)
	if len(u.tokens) > 0 {
		toks := make([]string, 0, len(u.tokens))
		for tok := range u.tokens {
			toks = append(toks, tok)
		}
		sort.Strings(toks)
		b.WriteString("t=")
		for _, tok := range toks {
			b.WriteString(tok)
			b.WriteByte(',')
		}
		b.WriteByte(';')
	}
	atHTTP := false
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, blk := range r.Blocks {
			if blk == nil || blk.Disabled {
				continue
			}
			typ := blockBaseType(blk.Type)
			if typ == "at.http_request" || typ == "at.http_poll" {
				atHTTP = true
				break
			}
		}
		if atHTTP {
			break
		}
	}
	if atHTTP {
		b.WriteString("at=1")
	}
	return b.String()
}

func pruneBSPForProject(src string, p *Project) string {
	if src == "" {
		return src
	}
	usage, ok := collectBSPPruneUsage(p)
	if !ok {
		return src
	}
	sig := bspPruneUsageSignature(usage, p)
	cacheKey := bspPruneHash(src, sig)
	bspPruneCache.mu.Lock()
	for i := range bspPruneCache.entries {
		if e := bspPruneCache.entries[i]; e.key == cacheKey && e.sig == sig {
			out := e.out
			bspPruneCache.mu.Unlock()
			return out
		}
	}
	bspPruneCache.mu.Unlock()
	remember := func(out string) string {
		bspPruneCache.mu.Lock()
		if len(bspPruneCache.entries) >= bspPruneCacheLimit {
			bspPruneCache.entries = bspPruneCache.entries[1:]
		}
		bspPruneCache.entries = append(bspPruneCache.entries, bspPruneCacheEntry{key: cacheKey, sig: sig, out: out})
		bspPruneCache.mu.Unlock()
		return out
	}
	gapIDs := bspGapDriverIDs(src)
	preserveRefine := false
	for id := range usage.missingModelDrivers {
		if len(gapIDs) == 0 || gapIDs[id] {
			preserveRefine = true
			break
		}
	}
	out := pruneBSPComponentDispatch(src, usage.used)
	out = pruneBSPComponentFunction(out, "static int bsp_gap_family_base(", usage.used)
	out = pruneBSPComponentFunction(out, "static int bsp_is_gap_driver(", usage.used)
	out = pruneBSPDeadGapDispatch(out)
	out = pruneBSPGapRefine(out, usage.tokens, preserveRefine)
	if !preserveRefine {
		out = filterBSPGapCatalog(out, usage.tokens)
	}
	out = pruneBSPUnreachableStaticFunctions(out)
	out = removeBSPOrphanStaticPrototypes(out)
	if !strings.Contains(out, "static int bsp_gap_model_refine(") {
		out = removeBSPGapCatalog(out)
	}
	if !strings.Contains(out, "int bsp_t7_active_chip_init(") {
		out = removeBSPCommentLines(out, "wired to bsp_t7_active_chip_")
	}
	if out == "" || len(out) < 2048 ||
		!strings.Contains(out, "void bsp_component_init_model(") ||
		!strings.Contains(out, "int bsp_component_read_model(") ||
		!strings.Contains(out, "void bsp_component_write_model(") {
		return src
	}
	if cBracesOutsideLiteralsBalanced(out) == false {
		return src
	}
	out = pruneBSPUnusedATHTTPRuntime(out, p)
	if out != src {
		out = quietPrunedBSPWarnings(out)
	}
	return remember(out)
}

// pruneBSPUnusedATHTTPRuntime strips the Ai-M61/ESP AT HTTP helper block from
// bsp_arch.c unless the project actually uses at.http_request / at.http_poll.
// The block is non-static (called from main.c), so normal static-function
// reachability pruning would otherwise keep its 1KB state/buffers and code in
// every CH32V/CMSIS export and eat scarce 64KB Flash headroom.
func pruneBSPUnusedATHTTPRuntime(src string, p *Project) string {
	if src == "" || p == nil {
		return src
	}
	used := false
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if b.Disabled {
				continue
			}
			typ := blockBaseType(b.Type)
			if typ == "at.http_request" || typ == "at.http_poll" {
				used = true
				break
			}
		}
		if used {
			break
		}
	}
	if used {
		return src
	}
	startMarker := "/* ===== Ai-M61-32S / ESP AT HTTP 非阻塞收发 =====\n"
	start := strings.Index(src, startMarker)
	if start < 0 {
		return src
	}
	endMarker := "/* ===== I2C / SPI / ADC / PWM / system config ===== */"
	relEnd := strings.Index(src[start:], endMarker)
	if relEnd < 0 {
		return src
	}
	return src[:start] + src[start+relEnd:]
}

// pruneBSPDeadGapDispatch removes the unconditional gap dispatch calls used by
// the CMSIS/DFP template when the project uses no gap-family component. After
// bsp_is_gap_driver() has been pruned to its default return 0, its wrapper
// functions would otherwise keep the whole gap driver chain reachable from the
// public bsp_component_* entry points.
func pruneBSPDeadGapDispatch(src string) string {
	const sig = "static int bsp_is_gap_driver("
	start := strings.Index(src, sig)
	if start < 0 {
		return src
	}
	brace := strings.Index(src[start:], "{")
	if brace < 0 {
		return src
	}
	braceAbs := start + brace
	end := matchCBlockEnd(src, braceAbs)
	if end <= braceAbs {
		return src
	}
	body := src[braceAbs+1 : end]
	if strings.Contains(body, "BSP_COMP_ID_") {
		return src
	}
	lines := strings.SplitAfter(src, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if t == "bsp_gap_dispatch_init(driver_id);" ||
			t == "if (bsp_is_gap_driver(driver_id)) return bsp_gap_dispatch_read(driver_id, md, ch);" {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "")
}

func bspPrototypeName(line string) string {
	t := strings.TrimSpace(line)
	if !strings.HasSuffix(t, ";") || strings.Contains(t, "{") || strings.Contains(t, "=") {
		return ""
	}
	open := strings.Index(t, "(")
	close := strings.LastIndex(t, ")")
	if open <= 0 || close < open || strings.TrimSpace(t[close+1:len(t)-1]) != "" {
		return ""
	}
	// "static void (*handler)(void);" is a function-pointer variable, not a
	// function prototype. Its first parenthesized group starts with '*'.
	if strings.HasPrefix(strings.TrimSpace(t[open+1:close]), "*") {
		return ""
	}
	j := open - 1
	for j >= 0 && (t[j] == ' ' || t[j] == '\t') {
		j--
	}
	end := j + 1
	for j >= 0 {
		c := t[j]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			j--
			continue
		}
		break
	}
	if j+1 >= end {
		return ""
	}
	prefix := strings.TrimSpace(t[:j+1])
	if strings.HasPrefix(prefix, "return") || strings.HasPrefix(prefix, "typedef") || strings.HasPrefix(prefix, "extern") {
		return ""
	}
	return t[j+1 : end]
}

func bspStaticPrototypeName(line string) string {
	if !strings.HasPrefix(strings.TrimSpace(line), "static ") {
		return ""
	}
	return bspPrototypeName(line)
}

func isBSPT7EntryName(name string) bool {
	switch name {
	case "bsp_t7_active_chip_init", "bsp_t7_active_chip_read", "bsp_t7_active_chip_write":
		return true
	}
	return false
}

func stripBSPStaticPrototypes(text string) string {
	lines := strings.SplitAfter(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if bspStaticPrototypeName(line) != "" {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "")
}

func removeBSPOrphanStaticPrototypes(src string) string {
	defined := map[string]bool{}
	for _, f := range parseBSPTopFunctions(src) {
		if f.isStatic {
			defined[f.name] = true
		}
	}
	lines := strings.SplitAfter(src, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if name := bspStaticPrototypeName(line); name != "" && !defined[name] {
			continue
		}
		if name := bspPrototypeName(line); isBSPT7EntryName(name) && !defined[name] {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "")
}

func cBracesOutsideLiteralsBalanced(src string) bool {
	depth := 0
	inStr := byte(0)
	lineComment := false
	blockComment := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if lineComment {
			if c == '\n' {
				lineComment = false
			}
			continue
		}
		if blockComment {
			if c == '*' && i+1 < len(src) && src[i+1] == '/' {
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
		if c == '/' && i+1 < len(src) {
			if src[i+1] == '/' {
				lineComment = true
				i++
				continue
			}
			if src[i+1] == '*' {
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
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

func bspGapDriverIDs(src string) map[int]bool {
	ids := map[int]bool{}
	for _, sig := range []string{
		"static int bsp_is_gap_driver(",
		"static int bsp_gap_family_base(",
	} {
		start := strings.Index(src, sig)
		if start < 0 {
			continue
		}
		brace := strings.Index(src[start:], "{")
		if brace < 0 {
			continue
		}
		braceAbs := start + brace
		end := matchCBlockEnd(src, braceAbs)
		if end <= braceAbs {
			continue
		}
		for _, line := range strings.Split(src[braceAbs+1:end], "\n") {
			if id, _, ok := parseBSPCaseLabel(line); ok && id > 0 {
				ids[id] = true
			}
		}
	}
	return ids
}

func pruneBSPGapRefine(src string, tokens map[string]bool, preserveAll bool) string {
	const sig = "static int bsp_gap_model_refine("
	start := strings.Index(src, sig)
	if start < 0 {
		return src
	}
	brace := strings.Index(src[start:], "{")
	if brace < 0 {
		return src
	}
	braceAbs := start + brace
	end := matchCBlockEnd(src, braceAbs)
	if end <= braceAbs {
		return src
	}
	body := src[braceAbs+1 : end]
	if preserveAll {
		return src
	}
	filtered := pruneBSPRefineBody(body, tokens)
	return src[:braceAbs+1] + filtered + src[end:]
}

func pruneBSPRefineBody(body string, tokens map[string]bool) string {
	lines := strings.SplitAfter(body, "\n")
	var out strings.Builder
	for i := 0; i < len(lines); {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if !isBSPIfStatementStart(trimmed) {
			out.WriteString(line)
			i++
			continue
		}
		chunk := line
		j := i + 1
		for !completeCIfStatement(chunk) && j < len(lines) {
			chunk += lines[j]
			j++
		}
		if completeCIfStatement(chunk) && keepBSPRefineStatement(chunk, tokens) {
			out.WriteString(chunk)
		} else if !completeCIfStatement(chunk) {
			// Be conservative if the statement could not be parsed.
			out.WriteString(chunk)
		}
		i = j
	}
	return out.String()
}

func isBSPIfStatementStart(trimmed string) bool {
	if !strings.HasPrefix(trimmed, "if") {
		return false
	}
	rest := strings.TrimSpace(trimmed[2:])
	return strings.HasPrefix(rest, "(")
}

func completeCIfStatement(s string) bool {
	trimmed := strings.TrimSpace(s)
	if !strings.HasPrefix(trimmed, "if") {
		return false
	}
	open := strings.Index(trimmed, "(")
	if open < 0 {
		return false
	}
	closeParen := matchCParen(trimmed, open)
	if closeParen < 0 {
		return false
	}
	pos := closeParen + 1
	for pos < len(trimmed) {
		c := trimmed[pos]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			pos++
			continue
		}
		if c == '/' && pos+1 < len(trimmed) {
			if trimmed[pos+1] == '/' {
				nl := strings.IndexByte(trimmed[pos:], '\n')
				if nl < 0 {
					return false
				}
				pos += nl + 1
				continue
			}
			if trimmed[pos+1] == '*' {
				end := strings.Index(trimmed[pos+2:], "*/")
				if end < 0 {
					return false
				}
				pos += 2 + end + 2
				continue
			}
		}
		if c == '{' {
			return matchCBlockEnd(trimmed, pos) >= 0
		}
		// Single-statement branch: find its terminating semicolon.
		return findCTopSemicolon(trimmed, pos) >= 0
	}
	return false
}

func findCTopSemicolon(s string, start int) int {
	depth := 0
	inStr := byte(0)
	for i := start; i < len(s); i++ {
		c := s[i]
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
				nl := strings.IndexByte(s[i:], '\n')
				if nl < 0 {
					return -1
				}
				i += nl
				continue
			}
			if s[i+1] == '*' {
				end := strings.Index(s[i+2:], "*/")
				if end < 0 {
					return -1
				}
				i += 2 + end + 1
				continue
			}
		}
		if c == '"' || c == '\'' {
			inStr = c
			continue
		}
		if c == '(' || c == '[' || c == '{' {
			depth++
		} else if c == ')' || c == ']' || c == '}' {
			if depth > 0 {
				depth--
			}
		} else if c == ';' && depth == 0 {
			return i
		}
	}
	return -1
}

func keepBSPRefineStatement(chunk string, tokens map[string]bool) bool {
	trimmed := strings.TrimSpace(chunk)
	open := strings.Index(trimmed, "(")
	if open < 0 {
		return true
	}
	closeParen := matchCParen(trimmed, open)
	if closeParen < 0 {
		return true
	}
	lits := cStringLiterals(trimmed[open+1 : closeParen])
	if len(lits) == 0 {
		return true
	}
	if len(tokens) == 0 {
		return false
	}
	for _, lit := range lits {
		for tok := range tokens {
			if bspTokensMatch(lit, tok) {
				return true
			}
		}
	}
	return false
}

func cStringLiterals(s string) []string {
	var out []string
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '/' && i+1 < len(s) {
			if s[i+1] == '/' {
				nl := strings.IndexByte(s[i:], '\n')
				if nl < 0 {
					break
				}
				i += nl
				continue
			}
			if s[i+1] == '*' {
				end := strings.Index(s[i+2:], "*/")
				if end < 0 {
					break
				}
				i += 2 + end + 1
				continue
			}
		}
		if c != '"' {
			continue
		}
		var lit strings.Builder
		i++
		for i < len(s) {
			if s[i] == '\\' && i+1 < len(s) {
				lit.WriteByte(s[i])
				lit.WriteByte(s[i+1])
				i += 2
				continue
			}
			if s[i] == '"' {
				break
			}
			lit.WriteByte(s[i])
			i++
		}
		out = append(out, lit.String())
	}
	return out
}

func removeBSPCommentLines(src, needle string) string {
	lines := strings.SplitAfter(src, "\n")
	var out strings.Builder
	for _, line := range lines {
		if strings.Contains(line, needle) {
			continue
		}
		out.WriteString(line)
	}
	return out.String()
}

func removeBSPGapCatalog(src string) string {
	const sig = "static const char *const bsp_gap_catalog_models[] = {"
	start := strings.Index(src, sig)
	if start < 0 {
		return src
	}
	brace := strings.Index(src[start:], "{")
	if brace < 0 {
		return src
	}
	braceAbs := start + brace
	end := matchCBlockEnd(src, braceAbs)
	if end <= braceAbs {
		return src
	}
	endAbs := end + 1
	if semi := strings.Index(src[endAbs:], ";"); semi >= 0 {
		// Only consume the declaration terminator if nothing but whitespace sits
		// between the closing brace and the semicolon.
		if strings.TrimSpace(src[endAbs:endAbs+semi]) == "" {
			endAbs += semi + 1
		}
	}
	if endAbs < len(src) && src[endAbs] == '\n' {
		endAbs++
	}
	lineStart := strings.LastIndex(src[:start], "\n") + 1
	if strings.TrimSpace(src[lineStart:start]) != "" {
		lineStart = start
	}
	return src[:lineStart] + src[endAbs:]
}

func filterBSPGapCatalog(src string, tokens map[string]bool) string {
	const sig = "static const char *const bsp_gap_catalog_models[] = {"
	start := strings.Index(src, sig)
	if start < 0 {
		return src
	}
	brace := strings.Index(src[start:], "{")
	if brace < 0 {
		return src
	}
	braceAbs := start + brace
	end := matchCBlockEnd(src, braceAbs)
	if end <= braceAbs {
		return src
	}
	body := src[braceAbs+1 : end]
	lines := strings.SplitAfter(body, "\n")
	// Normalize each project token once instead of re-normalizing both sides
	// for every catalog entry (the catalog has thousands of model literals and
	// this loop used to dominate BSP pruning).
	normTokens := make([]string, 0, len(tokens))
	for tok := range tokens {
		if nt := bspNormalizeToken(tok); nt != "" {
			normTokens = append(normTokens, nt)
		}
	}
	var kept strings.Builder
	entries := 0
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		lits := cStringLiterals(trimmed)
		if len(lits) == 0 {
			if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/*") || strings.HasPrefix(trimmed, "*") {
				kept.WriteString(line)
			}
			continue
		}
		lit := lits[0]
		if len(normTokens) == 0 {
			continue
		}
		nl := bspNormalizeToken(lit)
		match := false
		if nl != "" {
			for _, nt := range normTokens {
				if strings.Contains(nl, nt) || strings.Contains(nt, nl) {
					match = true
					break
				}
			}
		}
		if match {
			kept.WriteString(line)
			entries++
		}
	}
	if entries == 0 {
		return src[:braceAbs+1] + "\n    \"\",\n" + src[end:]
	}
	return src[:braceAbs+1] + "\n" + kept.String() + src[end:]
}

type bspTopFunc struct {
	name      string
	isStatic  bool
	start     int // line start of declaration
	bodyStart int // first byte after '{'
	bodyEnd   int // index of matching '}'
	end       int // bodyEnd + 1
}

// pruneBSPUnreachableStaticFunctions removes top-level static function
// definitions that are not referenced (directly or transitively) from any
// public function. bsp_t7_active_chip_* are opt-in internal entry points and
// only become roots when a kept dispatcher arm still references them.
func pruneBSPUnreachableStaticFunctions(src string) string {
	funcs := parseBSPTopFunctions(src)
	if len(funcs) == 0 {
		return src
	}
	byName := map[string][]*bspTopFunc{}
	for i := range funcs {
		name := funcs[i].name
		byName[name] = append(byName[name], &funcs[i])
	}
	optIn := map[string]bool{
		"bsp_t7_active_chip_init":  true,
		"bsp_t7_active_chip_read":  true,
		"bsp_t7_active_chip_write": true,
	}
	reachable := map[string]bool{}
	var queue []string
	add := func(name string) {
		if name == "" || reachable[name] {
			return
		}
		if len(byName[name]) == 0 {
			return
		}
		// A function name can have multiple top-level definitions inside
		// #if/#else branches (e.g. STM32F1 RTC arm vs stub). Keeping one
		// branch by name must keep every same-named definition so call-graph
		// reachability follows all active branches instead of only the last
		// parsed one.
		reachable[name] = true
		queue = append(queue, name)
	}
	for i := range funcs {
		f := &funcs[i]
		if !f.isStatic && !optIn[f.name] {
			add(f.name)
		}
	}
	// Scan non-function text too, so a global initializer or table referencing
	// a static helper keeps that helper alive. Opt-in public entry points are
	// only rooted by actual references from kept function bodies, never by
	// their forward declarations.
	scanRefs := func(text string, allowOptIn bool) {
		forEachCIdentifier(text, func(id string) {
			defs := byName[id]
			if len(defs) == 0 || reachable[id] {
				return
			}
			isStatic := false
			for _, f := range defs {
				if f.isStatic {
					isStatic = true
					break
				}
			}
			if isStatic || (allowOptIn && optIn[id]) {
				add(id)
			}
		})
	}
	// Find identifiers outside function bodies for roots. Static function
	// prototypes are declarations, not references: scanning them would root
	// every static helper and defeat reachability pruning (notably the portable
	// tile_platform template declares gap helpers up front).
	last := 0
	for i := range funcs {
		if funcs[i].start > last {
			scanRefs(stripBSPStaticPrototypes(src[last:funcs[i].start]), false)
		}
		last = funcs[i].end
	}
	if last < len(src) {
		scanRefs(stripBSPStaticPrototypes(src[last:]), false)
	}
	// Traverse kept function bodies. All same-named branch definitions must be
	// scanned; otherwise a call inside the non-last #if branch is missed.
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		for _, f := range byName[name] {
			scanRefs(src[f.bodyStart:f.bodyEnd], true)
		}
	}
	// Rebuild once rather than repeatedly splicing from the end: the template is
	// large (11k+ lines) and removing many helpers with concat allocations made
	// this step quadratic in the number of dropped functions.
	var out strings.Builder
	out.Grow(len(src))
	last = 0
	for i := range funcs {
		f := funcs[i]
		if reachable[f.name] {
			continue
		}
		if !f.isStatic && !optIn[f.name] {
			continue
		}
		if f.start > last {
			out.WriteString(src[last:f.start])
		}
		if f.end > last {
			last = f.end
		}
	}
	if last < len(src) {
		out.WriteString(src[last:])
	}
	return out.String()
}

func cIdentifiers(s string) []string {
	var out []string
	forEachCIdentifier(s, func(id string) { out = append(out, id) })
	return out
}

// forEachCIdentifier invokes fn for every identifier in C source text while
// skipping comments, string/char literals and numbers. It avoids allocating a
// slice for callers that only test identifiers against a lookup table.
func forEachCIdentifier(s string, fn func(string)) {
	for i := 0; i < len(s); {
		c := s[i]
		if c == '/' && i+1 < len(s) {
			if s[i+1] == '/' {
				nl := strings.IndexByte(s[i:], '\n')
				if nl < 0 {
					return
				}
				i += nl + 1
				continue
			}
			if s[i+1] == '*' {
				end := strings.Index(s[i+2:], "*/")
				if end < 0 {
					return
				}
				i += 2 + end + 2
				continue
			}
		}
		if c == '"' || c == '\'' {
			q := c
			i++
			for i < len(s) {
				if s[i] == '\\' {
					i += 2
					continue
				}
				if s[i] == q {
					i++
					break
				}
				i++
			}
			continue
		}
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' {
			start := i
			i++
			for i < len(s) {
				d := s[i]
				if (d >= 'a' && d <= 'z') || (d >= 'A' && d <= 'Z') || (d >= '0' && d <= '9') || d == '_' {
					i++
					continue
				}
				break
			}
			fn(s[start:i])
			continue
		}
		i++
	}
}

func parseBSPTopFunctions(src string) []bspTopFunc {
	var funcs []bspTopFunc
	segStart := 0
	for i := 0; i < len(src); {
		c := src[i]
		if c == '/' && i+1 < len(src) {
			if src[i+1] == '/' {
				nl := strings.IndexByte(src[i:], '\n')
				if nl < 0 {
					break
				}
				i += nl + 1
				continue
			}
			if src[i+1] == '*' {
				end := strings.Index(src[i+2:], "*/")
				if end < 0 {
					break
				}
				i += 2 + end + 2
				continue
			}
		}
		if c == '"' || c == '\'' {
			q := c
			i++
			for i < len(src) {
				if src[i] == '\\' {
					i += 2
					continue
				}
				if src[i] == q {
					i++
					break
				}
				i++
			}
			continue
		}
		if c == '#' && isLinePreprocessor(src, i) {
			for i < len(src) {
				if src[i] == '\n' {
					i++
					break
				}
				if src[i] == '\\' && i+1 < len(src) && src[i+1] == '\n' {
					i += 2
					continue
				}
				i++
			}
			continue
		}
		if c == ';' {
			segStart = i + 1
			i++
			continue
		}
		if c == '{' {
			header := src[segStart:i]
			end := matchCBlockEnd(src, i)
			if end <= i {
				break
			}
			name, isStatic, namePos, ok := parseBSPFuncHeader(header)
			if ok {
				start := lineStartIndex(src, segStart+namePos)
				// Every prunable function declaration must start at column 0
				// with its storage specifier; leave odd formatting untouched.
				lineEnd := strings.IndexByte(src[start:], '\n')
				if lineEnd < 0 {
					lineEnd = len(src) - start
				}
				declLine := strings.TrimSpace(strings.TrimRight(src[start:start+lineEnd], "\r"))
				if strings.HasPrefix(declLine, "static") || !isStatic {
					funcs = append(funcs, bspTopFunc{
						name:      name,
						isStatic:  isStatic,
						start:     start,
						bodyStart: i + 1,
						bodyEnd:   end,
						end:       end + 1,
					})
				}
			}
			i = end + 1
			segStart = i
			continue
		}
		i++
	}
	return funcs
}

func isLinePreprocessor(src string, hash int) bool {
	for i := hash - 1; i >= 0; i-- {
		switch src[i] {
		case '\n':
			return true
		case ' ', '\t', '\r':
			continue
		default:
			return false
		}
	}
	return true
}

func lineStartIndex(src string, off int) int {
	if off > len(src) {
		off = len(src)
	}
	if off < 0 {
		off = 0
	}
	for off > 0 && src[off-1] != '\n' {
		off--
	}
	return off
}

func parseBSPFuncHeader(header string) (name string, isStatic bool, namePos int, ok bool) {
	clean, posMap := stripCCommentsAndPreproc(header)
	trimmed := strings.TrimSpace(clean)
	if trimmed == "" || strings.Contains(trimmed, ";") {
		return "", false, 0, false
	}
	end := len(clean) - 1
	for end >= 0 && (clean[end] == ' ' || clean[end] == '\t' || clean[end] == '\r' || clean[end] == '\n') {
		end--
	}
	if end < 0 || clean[end] != ')' {
		return "", false, 0, false
	}
	depth := 0
	open := -1
	for i := end; i >= 0; i-- {
		switch clean[i] {
		case ')':
			depth++
		case '(':
			depth--
			if depth == 0 {
				open = i
				i = -1
			}
		}
	}
	if open <= 0 {
		return "", false, 0, false
	}
	j := open - 1
	for j >= 0 && (clean[j] == ' ' || clean[j] == '\t' || clean[j] == '\r' || clean[j] == '\n') {
		j--
	}
	nameEnd := j + 1
	for j >= 0 {
		c := clean[j]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			j--
			continue
		}
		break
	}
	nameStart := j + 1
	if nameStart >= nameEnd || nameStart >= len(posMap) {
		return "", false, 0, false
	}
	name = clean[nameStart:nameEnd]
	prefix := strings.TrimSpace(clean[:nameStart])
	if prefix == "if" || prefix == "for" || prefix == "while" || prefix == "switch" {
		return "", false, 0, false
	}
	isStatic = false
	if strings.HasPrefix(prefix, "static") {
		rest := prefix[len("static"):]
		isStatic = rest == "" || rest[0] == ' ' || rest[0] == '\t' || rest[0] == '\n' || rest[0] == '*'
	}
	namePos = posMap[nameStart]
	return name, isStatic, namePos, true
}

// stripCCommentsAndPreproc returns a clean header and a map from byte offset
// in the clean header to the original offset in header.
func stripCCommentsAndPreproc(s string) (string, []int) {
	var b strings.Builder
	posMap := make([]int, 0, len(s))
	lineStart := true
	for i := 0; i < len(s); {
		c := s[i]
		if c == '/' && i+1 < len(s) {
			if s[i+1] == '/' {
				for i < len(s) && s[i] != '\n' {
					i++
				}
				continue
			}
			if s[i+1] == '*' {
				end := strings.Index(s[i+2:], "*/")
				if end < 0 {
					break
				}
				i += 2 + end + 2
				continue
			}
		}
		if lineStart && c == '#' {
			for i < len(s) && s[i] != '\n' {
				if s[i] == '\\' && i+1 < len(s) && s[i+1] == '\n' {
					i += 2
					continue
				}
				i++
			}
			continue
		}
		if c == '\n' {
			lineStart = true
		} else if c != ' ' && c != '\t' && c != '\r' {
			lineStart = false
		}
		b.WriteByte(c)
		posMap = append(posMap, i)
		i++
	}
	return b.String(), posMap
}
