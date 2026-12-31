package main

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// GeneratedFile is one output file of the C code generator.
type GeneratedFile struct {
	Path    string
	Content string
}

// BlockSpan maps generated source lines back to the routine/block that produced
// them. Compile diagnostics use these spans to point back at Tile blocks.
type BlockSpan struct {
	File      string
	RoutineID string
	BlockID   string
	StartLine int
	EndLine   int
}

// GeneratedProject is the complete set of files produced from a Project.
type GeneratedProject struct {
	Files        []GeneratedFile
	Warnings     []string
	Routines     int
	Blocks       int
	Variables    []string
	UsedMods     []string
	Spans        []BlockSpan
	RealSDK      bool
	SDKID        string
	SDKName      string
	DeviceMacro  string
	FamilyDefine string
	HALHeader    string
}

type funcDef struct {
	ID        string
	RoutineID string
	BlockID   string
	Signature string
	Proto     string
	Body      string
	Source    string
}

type genCtx struct {
	proj                 *Project
	files                []GeneratedFile
	warnings             []string
	warnSet              map[string]bool
	vars                 []string
	varSet               map[string]bool
	buffers              []string
	bufferSet            map[string]bool
	usedModules          map[string]bool
	funcDefs             []funcDef
	funcEmitted          map[string]bool
	isrOrder             []string
	isrBodies            map[string]string
	isrSigs              map[string]string
	reached              map[string]bool
	routineNames         map[string]string
	pendingRoutineProtos string
	pendingFuncProtos    string
	pendingISRProtos     string
	pendingRoutineDefs   string
	pendingFuncDefs      string
	pendingISRDefs       string
	// Project-config / native-code regions.
	includeSet       map[string]bool
	includeOrder     []string
	macroMap         map[string]string
	globalCode       []string
	definedElsewhere map[string]bool
	arrays           map[string][]string
	arrayOrder       []string
	usesOLED         bool
}

func GenerateProject(p *Project) *GeneratedProject {
	proj := p.DeepCopy()
	proj.NormalizeForChip()
	proj.EnsureSettings()
	g := &genCtx{
		proj:             proj,
		warnSet:          map[string]bool{},
		varSet:           map[string]bool{},
		arrays:           map[string][]string{},
		bufferSet:        map[string]bool{},
		usedModules:      map[string]bool{},
		funcEmitted:      map[string]bool{},
		isrBodies:        map[string]string{},
		isrSigs:          map[string]string{},
		reached:          map[string]bool{},
		routineNames:     map[string]string{},
		includeSet:       map[string]bool{},
		macroMap:         map[string]string{},
		definedElsewhere: map[string]bool{},
	}
	st := BuildSymbolTable(proj)
	for name := range st.DefinedInBusiness {
		g.definedElsewhere[name] = true
	}
	g.collect()
	mainSrc := g.generate()
	cleanMain, mainSpans := stripTileMarkers(mainSrc, "Core/Src/main.c")
	cleanBlocks, blockSpans := stripTileMarkers(g.blocksSource(), "Core/Src/blocks.c")
	files := g.files
	files = append(files,
		GeneratedFile{Path: "Core/Inc/tile_hal.h", Content: tileHalHeader},
		GeneratedFile{Path: "Core/Inc/tile_model_ids.h", Content: g.modelIDsHeader()},
		GeneratedFile{Path: "Core/Inc/board_pins.h", Content: g.boardPinsHeader()},
		GeneratedFile{Path: "Core/Inc/tile_app_config.h", Content: g.appConfigHeader()},
		GeneratedFile{Path: "Core/Inc/blocks.h", Content: g.blocksHeader()},
		GeneratedFile{Path: "Core/Src/main.c", Content: cleanMain},
		GeneratedFile{Path: "Core/Src/blocks.c", Content: cleanBlocks},
		GeneratedFile{Path: "Core/Src/tile_platform.c", Content: tilePlatformSource},
		GeneratedFile{Path: "blocks_schema.json", Content: BlocksSchemaJSON()},
		GeneratedFile{Path: "README.md", Content: g.readme()},
	)
	if g.usesOLED {
		files = append(files, oledGeneratedFiles(proj)...)
	}
	// Driver headers for every module used by any block.
	for _, m := range ListModules() {
		if g.usedModules[m.Name] {
			files = append(files, GeneratedFile{Path: "drivers/" + ModuleHeaderFile(m), Content: ModuleDriverHeader(m)})
			g.usedModules[m.Name] = true
		}
	}
	// Platform adapters render the unified project model into build-system
	// specific files (Keil MDK-ARM / CMake / bare-metal Makefile).
	files = append(files, RenderPlatformFiles(proj, g, files)...)
	GP := &GeneratedProject{
		Files:     files,
		Warnings:  g.warnings,
		Routines:  len(proj.Routines),
		Blocks:    proj.TotalBlocks(),
		Variables: append([]string{}, g.vars...),
		Spans:     append(mainSpans, blockSpans...),
	}
	for _, m := range ListModules() {
		if g.usedModules[m.Name] {
			GP.UsedMods = append(GP.UsedMods, m.Name)
		}
	}
	return GP
}

func (g *genCtx) warn(msg string) {
	if msg == "" || g.warnSet[msg] {
		return
	}
	g.warnSet[msg] = true
	g.warnings = append(g.warnings, msg)
}

// stripTileMarkers removes hidden line markers emitted by emitChain and records
// the generated line range that each routine/block owns.
func stripTileMarkers(src, file string) (string, []BlockSpan) {
	lines := strings.Split(src, "\n")
	out := make([]string, 0, len(lines))
	spans := []BlockSpan{}
	cur := -1
	outLine := 1 // 1-based line number in the stripped output
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "/*@tile:") && strings.HasSuffix(trimmed, "@*/") {
			if cur >= 0 && outLine-1 >= spans[cur].StartLine {
				spans[cur].EndLine = outLine - 1
			}
			cur = -1
			inner := strings.TrimSuffix(strings.TrimPrefix(trimmed, "/*@tile:"), "@*/")
			if parts := strings.SplitN(inner, ":", 2); len(parts) == 2 && parts[0] != "" && parts[1] != "" {
				spans = append(spans, BlockSpan{
					File: file, RoutineID: parts[0], BlockID: parts[1], StartLine: outLine,
				})
				cur = len(spans) - 1
			}
			continue
		}
		out = append(out, line)
		outLine++
	}
	if cur >= 0 && outLine-1 >= spans[cur].StartLine {
		spans[cur].EndLine = outLine - 1
	}
	return strings.Join(out, "\n"), spans
}

func (g *genCtx) addVar(raw string) string {
	name := cVarName(raw)
	if name != "" && !g.varSet[name] {
		g.varSet[name] = true
		g.vars = append(g.vars, name)
	}
	return name
}

// addBuffer declares a named char buffer (e.g. AT response capture).
func (g *genCtx) addBuffer(raw string) string {
	name := cVarName(raw)
	if name != "" && !g.bufferSet[name] {
		g.bufferSet[name] = true
		g.buffers = append(g.buffers, name)
	}
	return name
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

func (g *genCtx) collect() {
	g.addIncludeRaw("tile_hal.h")
	for _, m := range reCInclude.FindAllStringSubmatch(g.proj.BusinessCode, -1) {
		g.addIncludeRaw(m[1])
	}
	for _, r := range g.proj.Routines {
		for _, rawBlock := range r.Blocks {
			b := expandModelBlock(rawBlock)
			switch b.Type {
			case "var.array":
				name := cVarName(b.Params["name"])
				if vals, ok := parseCArrayValues(b.Params["values"]); ok {
					if _, exists := g.arrays[name]; !exists {
						g.arrayOrder = append(g.arrayOrder, name)
					}
					g.arrays[name] = vals
				}
			case "flow.set", "flow.add", "bit.op", "math.op":
				if strings.TrimSpace(b.Params["variable"]) != "" {
					g.addVar(b.Params["variable"])
				}
			case "string.op":
				if strings.HasPrefix(b.Params["op"], "strlen") {
					g.addVar(b.Params["variable"])
				}
			case "gpio.read", "adc.read", "uart.recv", "i2c.read", "spi.transfer", "module.recv", "uwb.range",
				"lorawan.join", "lorawan.send", "lorawan.recv", "at.wifi_join", "at.tcp_connect", "at.tcp_send",
				"at.mqtt_publish", "component.read":
				g.addVar(b.Params["variable"])
			case "lora.read_signal":
				g.addVar(b.Params["rssi_var"])
				g.addVar(b.Params["snr_var"])
			case "at.command":
				g.addVar(b.Params["variable"])
				if strings.TrimSpace(b.Params["response"]) != "" {
					g.addBuffer(b.Params["response"])
				}
			case "cfg.include":
				if h := strings.TrimSpace(b.Params["header"]); h != "" {
					g.addIncludeRaw(h)
				}
			case "macro.define":
				name := strings.TrimSpace(b.Params["name"])
				if name != "" {
					if prev, ok := g.macroMap[name]; ok && prev != b.Params["value"] {
						g.warn("宏 " + name + " 有多个不同取值，已采用最后一次定义")
					}
					g.macroMap[name] = strings.TrimSpace(b.Params["value"])
				}
			case "code.global":
				if code := trimStatementCode(b.Params["code"]); strings.TrimSpace(code) != "" {
					g.globalCode = append(g.globalCode, code)
				}
			}
			if b.Type == "oled.init" || b.Type == "oled.clear" || b.Type == "oled.show" {
				g.usesOLED = true
			}
			if strings.HasPrefix(b.Type, "component.") && ComponentIDFromChoice(b.Params["component"]) == "oled" {
				g.usesOLED = true
			}
			if strings.HasPrefix(b.Type, "module.") || strings.HasPrefix(b.Type, "lora.") || strings.HasPrefix(b.Type, "lorawan.") || b.Type == "uwb.range" {
				if m := ModuleByName(b.Params["module"]); m != nil {
					g.usedModules[m.Name] = true
				} else {
					g.warn("无线模块参数无效：" + b.Params["module"])
				}
			}
		}
	}
}

func (g *genCtx) modelIDsHeader() string {
	var b strings.Builder
	b.WriteString("/* 自动生成的器件族驱动 ID（与 tile_component_init_model 对应） */\n")
	b.WriteString("#ifndef TILE_MODEL_IDS_H\n#define TILE_MODEL_IDS_H\n\n")
	for i, c := range ListComponents() {
		fmt.Fprintf(&b, "#define TILE_COMP_ID_%s %d\n", strings.ToUpper(c.ID), i+1)
	}
	b.WriteString("\n#endif /* TILE_MODEL_IDS_H */\n")
	return b.String()
}

func (g *genCtx) addIncludeRaw(raw string) {
	h := strings.TrimSpace(raw)
	if h == "" {
		return
	}
	if !strings.HasPrefix(h, "<") && !strings.HasPrefix(h, "\"") {
		h = "\"" + h + "\""
	}
	if g.includeSet[h] {
		return
	}
	g.includeSet[h] = true
	g.includeOrder = append(g.includeOrder, h)
}

func (g *genCtx) appConfigHeader() string {
	var b strings.Builder
	b.WriteString("/* 自动生成的工程配置头：全局头文件引用与宏定义 - TileMCU */\n")
	b.WriteString("#ifndef TILE_APP_CONFIG_H\n#define TILE_APP_CONFIG_H\n\n")
	for _, inc := range g.includeOrder {
		b.WriteString("#include " + inc + "\n")
	}
	if len(g.macroMap) > 0 {
		b.WriteString("\n/* 图形化宏定义块 */\n")
		names := make([]string, 0, len(g.macroMap))
		for n := range g.macroMap {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			if strings.TrimSpace(g.macroMap[n]) == "" {
				b.WriteString("#define " + n + "\n")
			} else {
				b.WriteString("#define " + n + " " + g.macroMap[n] + "\n")
			}
		}
	}
	b.WriteString("\n#endif /* TILE_APP_CONFIG_H */\n")
	return b.String()
}

func (g *genCtx) boardPinsHeader() string {
	chip := ChipByName(g.proj.Chip)
	if chip == nil {
		chip = ChipByName(DefaultChipName)
	}
	led := chip.DefaultPinFor("led")
	var b strings.Builder
	b.WriteString("/* 板级引脚定义 - 由 TileMCU 根据芯片自动生成 */\n")
	b.WriteString("#ifndef TILE_BOARD_PINS_H\n#define TILE_BOARD_PINS_H\n\n")
	b.WriteString(fmt.Sprintf("#define TILE_CHIP_NAME %s\n", strconv.Quote(chip.Name)))
	b.WriteString(fmt.Sprintf("#define TILE_CHIP_PACKAGE %s\n", strconv.Quote(chip.Package)))
	b.WriteString(fmt.Sprintf("#define TILE_LED_PIN %s\n\n", strconv.Quote(led)))
	b.WriteString(fmt.Sprintf("/* 可用引脚（%d 个 GPIO）：\n", len(chip.Pins)))
	b.WriteString(pinListWrapped(chip.Pins, 96))
	b.WriteString("*/\n\n#endif /* TILE_BOARD_PINS_H */\n")
	return b.String()
}

func pinListWrapped(pins []string, width int) string {
	var b strings.Builder
	line := " * "
	for _, p := range pins {
		if len(line)+len(p)+2 > width {
			b.WriteString(line + "\n")
			line = " * "
		}
		line += p + " "
	}
	if strings.TrimSpace(line) != "*" {
		b.WriteString(line + "\n")
	}
	return b.String()
}

var fnNameRe = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\s*\([^;{}]*\)\s*$`)

func functionNameFromSignature(sig string) string {
	m := fnNameRe.FindStringSubmatch(strings.TrimSpace(sig))
	if len(m) >= 2 {
		return m[1]
	}
	return ""
}

func publicSignature(sig string) string {
	s := strings.TrimSpace(sig)
	for {
		switch {
		case strings.HasPrefix(s, "static "):
			s = strings.TrimSpace(strings.TrimPrefix(s, "static "))
		case strings.HasPrefix(s, "inline "):
			s = strings.TrimSpace(strings.TrimPrefix(s, "inline "))
		case strings.HasPrefix(s, "__weak "):
			s = strings.TrimSpace(strings.TrimPrefix(s, "__weak "))
		default:
			return s
		}
	}
}

func isFunctionOnlyRoutine(r *Routine) bool {
	if r == nil || len(r.Blocks) == 0 {
		return false
	}
	for _, b := range r.Blocks {
		if b.Type != "code.function" {
			return false
		}
	}
	return true
}

// signatureReturnType extracts the return type portion before the function
// name, e.g. "static void Led_On(void)" -> "static void".
func signatureReturnType(sig string) string {
	s := strings.TrimSpace(sig)
	if idx := strings.LastIndex(s, "("); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	// Strip trailing function name identifier.
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	if len(fields) == 1 {
		f := fields[0]
		if strings.ContainsAny(f, "*") {
			return f
		}
		return ""
	}
	return strings.Join(fields[:len(fields)-1], " ")
}

func signatureIsVoid(sig string) bool {
	rt := strings.TrimSpace(signatureReturnType(sig))
	rt = strings.TrimSuffix(rt, "*")
	if strings.Contains(rt, "*") {
		return false
	}
	fields := strings.Fields(rt)
	if len(fields) == 0 {
		return false
	}
	last := fields[len(fields)-1]
	return last == "void"
}

// routineSignature returns the C signature used when emitting this routine.
func (g *genCtx) routineSignature(r *Routine) string {
	if r == nil {
		return "int rtn_routine(void)"
	}
	if sig := strings.TrimSpace(r.Signature); sig != "" {
		sig = strings.TrimSuffix(strings.TrimSpace(sig), ";")
		if functionNameFromSignature(sig) != "" {
			return publicSignature(sig)
		}
	}
	if isFunctionOnlyRoutine(r) {
		sig := publicSignature(r.Blocks[0].Params["signature"])
		if functionNameFromSignature(sig) != "" {
			return sig
		}
	}
	id := sanitizeCIdent(r.ID)
	if id == "" {
		id = "routine"
	}
	return "int rtn_" + id + "(void)"
}

func (g *genCtx) routineFuncName(r *Routine) string {
	if n, ok := g.routineNames[r.ID]; ok {
		return n
	}
	var name string
	sig := ""
	if r != nil && strings.TrimSpace(r.Signature) != "" {
		sig = r.Signature
	}
	if sig == "" && isFunctionOnlyRoutine(r) {
		sig = r.Blocks[0].Params["signature"]
	}
	if sig != "" {
		name = functionNameFromSignature(publicSignature(sig))
	}
	if name == "" {
		if isFunctionOnlyRoutine(r) {
			name = functionNameFromSignature(r.Blocks[0].Params["signature"])
		}
		if name == "" {
			id := sanitizeCIdent(r.ID)
			if id == "" {
				id = "routine"
			}
			name = "rtn_" + id
		}
	}
	g.routineNames[r.ID] = name
	return name
}

func (g *genCtx) routineCallName(id string) string {
	r := g.proj.RoutineByID(id)
	if r == nil {
		return ""
	}
	return g.routineFuncName(r)
}

func indentLines(text string, indent int) string {
	pad := strings.Repeat("    ", indent)
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var b strings.Builder
	for _, ln := range lines {
		ln = strings.TrimRight(ln, "\r")
		if strings.TrimSpace(ln) == "" {
			b.WriteString("\n")
		} else {
			b.WriteString(pad + ln + "\n")
		}
	}
	return b.String()
}

func trimStatementCode(code string) string {
	lines := strings.Split(strings.ReplaceAll(code, "\r\n", "\n"), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t\r")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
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
	// 保留中文等可打印 UTF-8 字符，生成源码可直接阅读与编辑；
	// 编译器和生成的 OLED 字库驱动都按 UTF-8 处理中文字符串。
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

// cFloatLit formats a floating point literal for generated C code.
func cFloatLit(s string, def float64) string {
	s = strings.TrimSpace(s)
	v := def
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		v = f
	}
	out := strconv.FormatFloat(v, 'f', 1, 64)
	if !strings.Contains(out, ".") {
		out += ".0"
	}
	return out
}

// registerISR emits the sub-chain attached to an "isr" port as a callback
// function body. sig is the parameter list after the function name, e.g.
// "(void)" or "(const uint8_t *data, int len)".
func (g *genCtx) registerISR(r *Routine, b *Block, isrName, port, sig string, indent int, path map[string]bool) {
	if strings.TrimSpace(sig) == "" {
		sig = "(void)"
	}
	isrBody := g.emitFromEdge(r, b.ID, port, indent, path)
	if strings.TrimSpace(isrBody) == "" {
		if strings.Contains(sig, "data") {
			isrBody = "    /* 空中断 / 回调处理（可使用 data / len） */\n"
		} else {
			isrBody = "    /* 空中断处理 */\n"
		}
	}
	if _, exists := g.isrBodies[isrName]; !exists {
		g.isrOrder = append(g.isrOrder, isrName)
	}
	g.isrBodies[isrName] = isrBody
	g.isrSigs[isrName] = sig
}

const isrSigUART = "(const uint8_t *data, int len)"

// componentDriverID maps a component spec to a stable integer driver ID used
// by the generated HAL calls.
func componentDriverID(id string) int {
	for i, c := range ListComponents() {
		if c.ID == id {
			return i + 1
		}
	}
	return 0
}

func mapModeParam(v string) string {
	switch v {
	case "推挽输出":
		return "TILE_GPIO_OUT_PP"
	case "开漏输出":
		return "TILE_GPIO_OUT_OD"
	case "上拉输入":
		return "TILE_GPIO_IN_PULLUP"
	case "下拉输入":
		return "TILE_GPIO_IN_PULLDOWN"
	case "浮空输入":
		return "TILE_GPIO_IN_FLOATING"
	case "模拟输入":
		return "TILE_GPIO_ANALOG"
	}
	return "TILE_GPIO_OUT_PP"
}

func mapEdgeParam(v string) string {
	switch v {
	case "下降沿":
		return "TILE_EDGE_FALLING"
	case "双边沿":
		return "TILE_EDGE_BOTH"
	}
	return "TILE_EDGE_RISING"
}

func (g *genCtx) sortedOutEdges(r *Routine, from, port string) []Edge {
	out := []Edge{}
	for _, e := range r.Edges {
		if e.From == from && e.FromPort == port {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		bi, bj := r.BlockByID(out[i].To), r.BlockByID(out[j].To)
		if bi == nil || bj == nil {
			return out[i].ID < out[j].ID
		}
		if bi.Y != bj.Y {
			return bi.Y < bj.Y
		}
		if bi.X != bj.X {
			return bi.X < bj.X
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (g *genCtx) nextBlock(r *Routine, from, port string) string {
	edges := g.sortedOutEdges(r, from, port)
	if len(edges) == 0 {
		return ""
	}
	if len(edges) > 1 && port == "out" {
		g.warn(fmt.Sprintf("块 %s 的输出端口存在多条连线，生成时仅沿第一条继续；分支请使用“条件判断”块", from))
	}
	return edges[0].To
}

func (g *genCtx) emitOLEDShow(b *Block, pad string) string {
	text := strings.TrimSpace(b.Params["text"])
	mode := strings.TrimSpace(b.Params["mode"])
	line := cIntValue(b.Params["line"], 1)
	if line < 1 {
		line = 1
	}
	col := cIntValue(b.Params["col"], 0)
	if col < 0 {
		col = 0
	}
	fontH := oledFontHeight(b.Params["font"])
	colPad := ""
	if col > 0 {
		colPad = fmt.Sprintf("/* col=%d */ ", col)
	}
	if mode == "动态文本" {
		if len(text) >= 2 && ((text[0] == '"' && text[len(text)-1] == '"') || (text[0] == '\'' && text[len(text)-1] == '\'')) {
			lit, _ := oledLiteralText(text)
			return fmt.Sprintf("%s%soled_show_text(%d, %s, %d);\n", pad, colPad, line, cStringLit(lit), fontH)
		}
		return fmt.Sprintf("%s%soled_show_text(%d, (const char *)(%s), %d);\n", pad, colPad, line, cExpr(text), fontH)
	}
	if oledValueIsExpression(text, mode) {
		return fmt.Sprintf("%s%soled_show_number(%d, (int)(%s));\n", pad, colPad, line, cExpr(text))
	}
	lit, _ := oledLiteralText(text)
	return fmt.Sprintf("%s%soled_show_text(%d, %s, %d);\n", pad, colPad, line, cStringLit(lit), fontH)
}

func (g *genCtx) emitFromEdge(r *Routine, from, port string, indent int, path map[string]bool) string {
	target := g.nextBlock(r, from, port)
	if target == "" {
		return ""
	}
	return g.emitChain(r, target, indent, path)
}

func (g *genCtx) emitChain(r *Routine, blockID string, indent int, path map[string]bool) string {
	if blockID == "" {
		return ""
	}
	if path[blockID] {
		return strings.Repeat("    ", indent) + "/* 检测到循环连线，已停止展开 */\n"
	}
	b := r.BlockByID(blockID)
	if b == nil {
		return ""
	}
	path[blockID] = true
	defer delete(path, blockID)
	g.reached[blockID] = true
	pad := strings.Repeat("    ", indent)
	var out strings.Builder
	out.WriteString(pad + "/*@tile:" + r.ID + ":" + b.ID + "@*/\n")
	b = expandModelBlock(b)

	switch b.Type {
	case "flow.loop":
		cond := cExpr(b.Params["condition"])
		out.WriteString(pad + "while (" + cond + ") {\n")
		body := g.emitFromEdge(r, b.ID, "body", indent+1, path)
		if strings.TrimSpace(body) == "" {
			out.WriteString(pad + "    /* 空循环体 */\n")
		} else {
			out.WriteString(body)
		}
		out.WriteString(pad + "}\n")
		out.WriteString(g.emitFromEdge(r, b.ID, "exit", indent, path))
		return out.String()
	case "flow.if":
		cond := cExpr(b.Params["condition"])
		out.WriteString(pad + "if (" + cond + ") {\n")
		tb := g.emitFromEdge(r, b.ID, "true", indent+1, path)
		if strings.TrimSpace(tb) == "" {
			out.WriteString(pad + "    /* 空分支 */\n")
		} else {
			out.WriteString(tb)
		}
		out.WriteString(pad + "} else {\n")
		fb := g.emitFromEdge(r, b.ID, "false", indent+1, path)
		if strings.TrimSpace(fb) == "" {
			out.WriteString(pad + "    /* 空分支 */\n")
		} else {
			out.WriteString(fb)
		}
		out.WriteString(pad + "}\n")
		out.WriteString(g.emitFromEdge(r, b.ID, "next", indent, path))
		return out.String()
	case "flow.switch":
		expr := cExpr(b.Params["expression"])
		out.WriteString(pad + "switch (" + expr + ") {\n")
		cases := []struct{ port, val string }{
			{"case1", b.Params["case1"]},
			{"case2", b.Params["case2"]},
		}
		for _, cse := range cases {
			if strings.TrimSpace(cse.val) == "" {
				continue
			}
			out.WriteString(pad + "case " + cExpr(cse.val) + ":\n")
			body := g.emitFromEdge(r, b.ID, cse.port, indent+1, path)
			if strings.TrimSpace(body) == "" {
				out.WriteString(pad + "    break;\n")
			} else {
				out.WriteString(body)
			}
		}
		if defBody := g.emitFromEdge(r, b.ID, "default", indent+1, path); strings.TrimSpace(defBody) != "" {
			out.WriteString(pad + "default:\n")
			out.WriteString(defBody)
		}
		out.WriteString(pad + "}\n")
		out.WriteString(g.emitFromEdge(r, b.ID, "next", indent, path))
		return out.String()
	case "flow.for":
		init := cExpr(b.Params["init"])
		if strings.TrimSpace(b.Params["init"]) == "" {
			init = ""
		}
		cond := cExpr(b.Params["condition"])
		step := cExpr(b.Params["step"])
		if strings.TrimSpace(b.Params["step"]) == "" {
			step = ""
		}
		out.WriteString(pad + "for (" + init + "; " + cond + "; " + step + ") {\n")
		body := g.emitFromEdge(r, b.ID, "body", indent+1, path)
		if strings.TrimSpace(body) == "" {
			out.WriteString(pad + "    /* 空循环体 */\n")
		} else {
			out.WriteString(body)
		}
		out.WriteString(pad + "}\n")
		out.WriteString(g.emitFromEdge(r, b.ID, "exit", indent, path))
		return out.String()
	case "flow.break":
		out.WriteString(pad + "break;\n")
		return out.String()
	case "flow.continue":
		out.WriteString(pad + "continue;\n")
		return out.String()
	case "flow.return":
		if strings.TrimSpace(b.Params["value"]) == "" {
			out.WriteString(pad + "return;\n")
		} else {
			out.WriteString(pad + "return " + cExpr(b.Params["value"]) + ";\n")
		}
		return out.String()
	case "flow.delay":
		ms := cIntValue(b.Params["ms"], 500)
		if ms < 0 {
			ms = 0
		}
		out.WriteString(fmt.Sprintf("%stile_delay_ms(%dU);\n", pad, ms))
	case "var.array":
		name := cVarName(b.Params["name"])
		if vals, ok := parseCArrayValues(b.Params["values"]); ok {
			out.WriteString(fmt.Sprintf("%s/* 数组变量 %s[%d] = {%s} */\n", pad, name, len(vals), strings.Join(vals, ", ")))
		} else {
			out.WriteString(fmt.Sprintf("%s/* 数组变量 %s：无效初值列表 */\n", pad, name))
		}
	case "flow.set":
		v := g.addVar(b.Params["variable"])
		out.WriteString(pad + v + " = " + cExpr(b.Params["value"]) + ";\n")
	case "flow.add":
		v := g.addVar(b.Params["variable"])
		op := strings.TrimSpace(b.Params["op"])
		if op != "+=" && op != "-=" && op != "*=" {
			op = "+="
		}
		out.WriteString(pad + v + " " + op + " " + cExpr(b.Params["value"]) + ";\n")
	case "call.routine":
		target := b.Params["routine"]
		name := g.routineCallName(target)
		if name == "" {
			g.warn("存在未选择目标子程序的“调用子程序”块")
			out.WriteString(pad + "/* 调用子程序：未指定目标 */\n")
		} else {
			out.WriteString(pad + name + "();\n")
		}
	case "gpio.init":
		out.WriteString(fmt.Sprintf("%stile_gpio_init(%s, %s);\n", pad, cStringLit(b.Params["pin"]), cStringLit(mapModeParam(b.Params["mode"]))))
	case "gpio.write":
		lv := 1
		if b.Params["level"] == "低电平" {
			lv = 0
		}
		out.WriteString(fmt.Sprintf("%stile_gpio_write(%s, %d);\n", pad, cStringLit(b.Params["pin"]), lv))
	case "gpio.toggle":
		out.WriteString(fmt.Sprintf("%stile_gpio_toggle(%s);\n", pad, cStringLit(b.Params["pin"])))
	case "gpio.read":
		v := g.addVar(b.Params["variable"])
		out.WriteString(fmt.Sprintf("%s%s = tile_gpio_read(%s);\n", pad, v, cStringLit(b.Params["pin"])))
	case "adc.read":
		v := g.addVar(b.Params["variable"])
		ch := cIntValue(b.Params["channel"], 0)
		out.WriteString(fmt.Sprintf("%s%s = tile_adc_read(%s, %d);\n", pad, v, cStringLit(b.Params["instance"]), ch))
	case "pwm.output":
		freq := cIntValue(b.Params["frequency"], 1000)
		duty := cIntValue(b.Params["duty"], 50)
		out.WriteString(fmt.Sprintf("%stile_pwm_output(%s, %s, %s, %d, %d);\n", pad,
			cStringLit(b.Params["instance"]), cStringLit(b.Params["channel"]), cStringLit(b.Params["pin"]), freq, duty))
	case "exti.attach":
		isrName := "isr_" + sanitizeCIdent(b.ID)
		out.WriteString(fmt.Sprintf("%stile_exti_attach(%s, %s, %s);\n", pad,
			cStringLit(b.Params["pin"]), cStringLit(mapEdgeParam(b.Params["edge"])), isrName))
		isrBody := g.emitFromEdge(r, b.ID, "isr", 1, path)
		if strings.TrimSpace(isrBody) == "" {
			isrBody = "    /* 空中断处理 */\n"
		}
		if _, exists := g.isrBodies[isrName]; !exists {
			g.isrOrder = append(g.isrOrder, isrName)
		}
		g.isrBodies[isrName] = isrBody
	case "uart.init":
		baud := cIntValue(b.Params["baud"], 115200)
		out.WriteString(fmt.Sprintf("%stile_uart_init(%s, %d, %s, %s);\n", pad,
			cStringLit(b.Params["instance"]), baud, cStringLit(b.Params["tx"]), cStringLit(b.Params["rx"])))
	case "uart.send":
		out.WriteString(fmt.Sprintf("%stile_uart_send(%s, %s);\n", pad, cStringLit(b.Params["instance"]), cStringLit(b.Params["data"])))
	case "uart.recv":
		v := g.addVar(b.Params["variable"])
		out.WriteString(pad + "{\n")
		out.WriteString(pad + "    uint8_t rx_buf[64];\n")
		out.WriteString(fmt.Sprintf("%s    %s = tile_uart_recv(%s, rx_buf, (int)sizeof(rx_buf));\n", pad, v, cStringLit(b.Params["instance"])))
		out.WriteString(pad + "}\n")
	case "i2c.init":
		speed := cIntValue(b.Params["speed"], 100000)
		out.WriteString(fmt.Sprintf("%stile_i2c_init(%s, %d, %s, %s);\n", pad,
			cStringLit(b.Params["instance"]), speed, cStringLit(b.Params["scl"]), cStringLit(b.Params["sda"])))
	case "i2c.write":
		addr := cHexValue(b.Params["address"], 0x3C)
		reg := cHexValue(b.Params["reg"], 0)
		val := cHexValue(b.Params["value"], 0)
		out.WriteString(fmt.Sprintf("%stile_i2c_write_reg(%s, 0x%02X, 0x%02X, 0x%02X);\n", pad, cStringLit(b.Params["instance"]), addr, reg, val))
	case "i2c.read":
		v := g.addVar(b.Params["variable"])
		addr := cHexValue(b.Params["address"], 0x3C)
		reg := cHexValue(b.Params["reg"], 0)
		out.WriteString(fmt.Sprintf("%s%s = tile_i2c_read_reg(%s, 0x%02X, 0x%02X);\n", pad, v, cStringLit(b.Params["instance"]), addr, reg))
	case "spi.init":
		out.WriteString(fmt.Sprintf("%stile_spi_init(%s, %s, %s, %s, %s);\n", pad,
			cStringLit(b.Params["instance"]), cStringLit(b.Params["sck"]), cStringLit(b.Params["mosi"]), cStringLit(b.Params["miso"]), cStringLit(b.Params["cs"])))
	case "spi.transfer":
		v := g.addVar(b.Params["variable"])
		bv := cHexValue(b.Params["tx_byte"], 0)
		out.WriteString(fmt.Sprintf("%s%s = (int)tile_spi_transfer(%s, 0x%02X);\n", pad, v, cStringLit(b.Params["instance"]), bv&0xff))
	case "module.init":
		if m := ModuleByName(b.Params["module"]); m != nil {
			prefix := ModulePrefix(*m)
			if m.Interface == "SPI" {
				sck := b.Params["sck"]
				if sck == "" {
					sck = "PA5"
				}
				mosi := b.Params["mosi"]
				if mosi == "" {
					mosi = "PA7"
				}
				miso := b.Params["miso"]
				if miso == "" {
					miso = "PA6"
				}
				out.WriteString(fmt.Sprintf("%stile_spi_init(%s, %s, %s, %s, %s);\n", pad,
					cStringLit(b.Params["spi"]), cStringLit(sck), cStringLit(mosi), cStringLit(miso), cStringLit(b.Params["cs"])))
				out.WriteString(fmt.Sprintf("%stile_gpio_init(%s, TILE_GPIO_OUT_PP);\n%stile_gpio_write(%s, 1);\n", pad, cStringLit(b.Params["cs"]), pad, cStringLit(b.Params["cs"])))
				if m.Category == "g24" {
					ce := b.Params["ce"]
					if ce == "" {
						ce = "PB2"
					}
					out.WriteString(fmt.Sprintf("%stile_gpio_init(%s, TILE_GPIO_OUT_PP);\n%stile_gpio_write(%s, 0);\n", pad, cStringLit(ce), pad, cStringLit(ce)))
					out.WriteString(fmt.Sprintf("%s%s_Init(%s, %s, %s, %s);\n", pad, prefix,
						cStringLit(b.Params["spi"]), cStringLit(b.Params["cs"]), cStringLit(b.Params["irq"]), cStringLit(ce)))
				} else {
					rst := b.Params["rst_n"]
					if rst == "" {
						rst = "PB1"
					}
					out.WriteString(fmt.Sprintf("%s%s_Init(%s, %s, %s, %s);\n", pad, prefix,
						cStringLit(b.Params["spi"]), cStringLit(b.Params["cs"]), cStringLit(b.Params["irq"]), cStringLit(rst)))
				}
			} else {
				baud := cIntValue(b.Params["baud"], 115200)
				tx := b.Params["tx"]
				if tx == "" {
					tx = "PA9"
				}
				rx := b.Params["rx"]
				if rx == "" {
					rx = "PA10"
				}
				out.WriteString(fmt.Sprintf("%stile_uart_init(%s, %d, %s, %s);\n", pad, cStringLit(b.Params["uart"]), baud, cStringLit(tx), cStringLit(rx)))
				out.WriteString(fmt.Sprintf("%s%s_Init(%s);\n", pad, prefix, cStringLit(b.Params["uart"])))
			}
		} else {
			g.warn("无线模块初始化块引用了未知模块")
			out.WriteString(pad + "/* 未知无线模块 */\n")
		}
	case "module.send":
		if m := ModuleByName(b.Params["module"]); m != nil {
			out.WriteString(fmt.Sprintf("%s%s_SendText(%s);\n", pad, ModulePrefix(*m), cStringLit(b.Params["data"])))
		}
	case "module.recv":
		if m := ModuleByName(b.Params["module"]); m != nil {
			v := g.addVar(b.Params["variable"])
			out.WriteString(pad + "{\n")
			out.WriteString(pad + "    uint8_t rx_buf[64];\n")
			out.WriteString(fmt.Sprintf("%s    %s = %s_Receive(rx_buf, (int)sizeof(rx_buf));\n", pad, v, ModulePrefix(*m)))
			out.WriteString(pad + "}\n")
		}
	case "module.command":
		if m := ModuleByName(b.Params["module"]); m != nil {
			out.WriteString(fmt.Sprintf("%s%s_Command(%s);\n", pad, ModulePrefix(*m), cStringLit(b.Params["command"])))
		}
	case "uwb.range":
		if m := ModuleByName(b.Params["module"]); m != nil {
			v := g.addVar(b.Params["variable"])
			out.WriteString(fmt.Sprintf("%s%s = %s_Range();\n", pad, v, ModulePrefix(*m)))
		}
	case "lora.config":
		if m := ModuleByName(b.Params["module"]); m != nil {
			cr := 3
			switch b.Params["cr"] {
			case "4/5":
				cr = 1
			case "4/6":
				cr = 2
			case "4/8":
				cr = 4
			}
			crcOn := 0
			if b.Params["crc"] != "关闭" {
				crcOn = 1
			}
			out.WriteString(fmt.Sprintf("%s%s_LoraConfig(%sf, %d, %d, %d, %d, 0x%02X, %d, %d); /* CR=%s */\n", pad, ModulePrefix(*m),
				cFloatLit(b.Params["frequency"], 433.0), cIntValue(b.Params["bandwidth"], 125), cIntValue(b.Params["sf"], 9), cr,
				cIntValue(b.Params["power"], 17), cHexValue(b.Params["sync"], 0x12)&0xFF, crcOn, cIntValue(b.Params["preamble"], 8), b.Params["cr"]))
		}
	case "lora.start_receive":
		if m := ModuleByName(b.Params["module"]); m != nil {
			timeout := 0
			if b.Params["mode"] == "单次接收(超时)" {
				timeout = cIntValue(b.Params["timeout_ms"], 3000)
				if timeout < 1 {
					timeout = 1
				}
			}
			out.WriteString(fmt.Sprintf("%s%s_LoraStartReceive(%d);\n", pad, ModulePrefix(*m), timeout))
		}
	case "lora.sleep":
		if m := ModuleByName(b.Params["module"]); m != nil {
			mode := 0
			if b.Params["mode"] == "休眠 SLEEP" {
				mode = 1
			}
			out.WriteString(fmt.Sprintf("%s%s_LoRaSleep(%d); /* %s */\n", pad, ModulePrefix(*m), mode, b.Params["mode"]))
		}
	case "lora.read_signal":
		if m := ModuleByName(b.Params["module"]); m != nil {
			rssi := g.addVar(b.Params["rssi_var"])
			snr := g.addVar(b.Params["snr_var"])
			out.WriteString(fmt.Sprintf("%s%s_LoRaReadSignal(&%s, &%s);\n", pad, ModulePrefix(*m), rssi, snr))
		}
	case "lorawan.config":
		if m := ModuleByName(b.Params["module"]); m != nil {
			activation := 0
			if b.Params["activation"] != "ABP" {
				activation = 1
			}
			adrOn := 0
			if b.Params["adr"] != "关闭" {
				adrOn = 1
			}
			out.WriteString(fmt.Sprintf("%s%s_LoRaWANConfig(%s, %d, %s, %s, %s, %s, %s, %s, %d, %s);\n", pad, ModulePrefix(*m),
				cStringLit(b.Params["region"]), activation, cStringLit(b.Params["dev_eui"]), cStringLit(b.Params["join_eui"]),
				cStringLit(b.Params["app_key"]), cStringLit(b.Params["dev_addr"]), cStringLit(b.Params["nwk_skey"]),
				cStringLit(b.Params["app_skey"]), adrOn, cStringLit(b.Params["data_rate"])))
		}
	case "lorawan.join":
		if m := ModuleByName(b.Params["module"]); m != nil {
			v := g.addVar(b.Params["variable"])
			timeout := cIntValue(b.Params["timeout_ms"], 10000)
			if timeout < 1 {
				timeout = 1000
			}
			out.WriteString(fmt.Sprintf("%s%s = %s_LoRaWANJoin(%d);\n", pad, v, ModulePrefix(*m), timeout))
		}
	case "lorawan.send":
		if m := ModuleByName(b.Params["module"]); m != nil {
			v := g.addVar(b.Params["variable"])
			port := cIntValue(b.Params["port"], 2)
			confirmed := 0
			if b.Params["confirmed"] == "确认帧" {
				confirmed = 1
			}
			out.WriteString(fmt.Sprintf("%s%s = %s_LoRaWANSendText(%s, %d, %d);\n", pad, v, ModulePrefix(*m), cStringLit(b.Params["data"]), port, confirmed))
		}
	case "lorawan.recv":
		if m := ModuleByName(b.Params["module"]); m != nil {
			v := g.addVar(b.Params["variable"])
			out.WriteString(pad + "{\n" + pad + "    uint8_t down_buf[64];\n")
			out.WriteString(fmt.Sprintf("%s    %s = %s_LoRaWANReceive(down_buf, (int)sizeof(down_buf));\n", pad, v, ModulePrefix(*m)))
			out.WriteString(pad + "}\n")
		}
	case "module.on_receive":
		if m := ModuleByName(b.Params["module"]); m != nil {
			isrName := "isr_" + sanitizeCIdent(b.ID)
			out.WriteString(fmt.Sprintf("%s%s_OnReceive(%s);\n", pad, ModulePrefix(*m), isrName))
			g.registerISR(r, b, isrName, "isr", "(void)", 1, path)
		}
	case "module.on_irq":
		if m := ModuleByName(b.Params["module"]); m != nil {
			isrName := "isr_" + sanitizeCIdent(b.ID)
			ev := 0
			switch b.Params["event"] {
			case "发送完成":
				ev = 1
			case "接收超时":
				ev = 2
			case "CRC 错误":
				ev = 3
			case "入网成功":
				ev = 4
			case "任意中断":
				ev = 5
			}
			out.WriteString(fmt.Sprintf("%s%s_OnEvent(%d, %s); /* %s */\n", pad, ModulePrefix(*m), ev, isrName, b.Params["event"]))
			g.registerISR(r, b, isrName, "isr", "(void)", 1, path)
		}
	case "uart.rx_isr":
		isrName := "isr_" + sanitizeCIdent(b.ID)
		out.WriteString(fmt.Sprintf("%stile_uart_set_rx_callback(%s, %s); /* %s */\n", pad, cStringLit(b.Params["instance"]), isrName, b.Params["mode"]))
		g.registerISR(r, b, isrName, "isr", isrSigUART, 1, path)
	case "at.command":
		v := g.addVar(b.Params["variable"])
		buf := g.addBuffer(b.Params["response"])
		if m := ModuleByName(b.Params["module"]); m != nil {
			prefix := ModulePrefix(*m)
			if strings.HasPrefix(buf, "value") && strings.TrimSpace(b.Params["response"]) == "" {
				out.WriteString(pad + "{\n" + pad + "    char at_resp_tmp[256];\n")
				out.WriteString(fmt.Sprintf("%s    %s = %s_AtCommand(%s, %s, %d, at_resp_tmp, (int)sizeof(at_resp_tmp));\n",
					pad, v, prefix, cStringLit(b.Params["command"]), cStringLit(b.Params["expect"]), cIntValue(b.Params["timeout_ms"], 1000)))
				out.WriteString(pad + "}\n")
			} else {
				out.WriteString(fmt.Sprintf("%s%s = %s_AtCommand(%s, %s, %d, %s, (int)sizeof(%s));\n", pad, v,
					prefix, cStringLit(b.Params["command"]), cStringLit(b.Params["expect"]),
					cIntValue(b.Params["timeout_ms"], 1000), buf, buf))
			}
		} else if strings.HasPrefix(buf, "value") && strings.TrimSpace(b.Params["response"]) == "" {
			out.WriteString(pad + "{\n" + pad + "    char at_resp_tmp[256];\n")
			out.WriteString(fmt.Sprintf("%s    %s = tile_at_command(%s, %s, %s, %d, at_resp_tmp, (int)sizeof(at_resp_tmp));\n",
				pad, v, cStringLit(b.Params["instance"]), cStringLit(b.Params["command"]), cStringLit(b.Params["expect"]), cIntValue(b.Params["timeout_ms"], 1000)))
			out.WriteString(pad + "}\n")
		} else {
			out.WriteString(fmt.Sprintf("%s%s = tile_at_command(%s, %s, %s, %d, %s, (int)sizeof(%s));\n", pad, v,
				cStringLit(b.Params["instance"]), cStringLit(b.Params["command"]), cStringLit(b.Params["expect"]),
				cIntValue(b.Params["timeout_ms"], 1000), buf, buf))
		}
	case "at.wifi_join":
		v := g.addVar(b.Params["variable"])
		if m := ModuleByName(b.Params["module"]); m != nil {
			out.WriteString(fmt.Sprintf("%s%s = %s_WiFiJoin(%s, %s, %d);\n", pad, v,
				ModulePrefix(*m), cStringLit(b.Params["ssid"]), cStringLit(b.Params["password"]), cIntValue(b.Params["timeout_ms"], 15000)))
		} else {
			out.WriteString(fmt.Sprintf("%s%s = tile_at_wifi_join(%s, %s, %s, %d);\n", pad, v,
				cStringLit(b.Params["instance"]), cStringLit(b.Params["ssid"]), cStringLit(b.Params["password"]), cIntValue(b.Params["timeout_ms"], 15000)))
		}
	case "at.tcp_connect":
		v := g.addVar(b.Params["variable"])
		if m := ModuleByName(b.Params["module"]); m != nil {
			out.WriteString(fmt.Sprintf("%s%s = %s_TcpConnect(%s, %d, %d);\n", pad, v,
				ModulePrefix(*m), cStringLit(b.Params["host"]), cIntValue(b.Params["port"], 8080), cIntValue(b.Params["timeout_ms"], 5000)))
		} else {
			out.WriteString(fmt.Sprintf("%s%s = tile_at_tcp_connect(%s, %s, %d, %d);\n", pad, v,
				cStringLit(b.Params["instance"]), cStringLit(b.Params["host"]), cIntValue(b.Params["port"], 8080), cIntValue(b.Params["timeout_ms"], 5000)))
		}
	case "at.tcp_send":
		v := g.addVar(b.Params["variable"])
		if m := ModuleByName(b.Params["module"]); m != nil {
			out.WriteString(fmt.Sprintf("%s%s = %s_TcpSend(%s);\n", pad, v, ModulePrefix(*m), cStringLit(b.Params["data"])))
		} else {
			out.WriteString(fmt.Sprintf("%s%s = tile_at_tcp_send(%s, %s);\n", pad, v, cStringLit(b.Params["instance"]), cStringLit(b.Params["data"])))
		}
	case "at.mqtt_publish":
		v := g.addVar(b.Params["variable"])
		if m := ModuleByName(b.Params["module"]); m != nil {
			out.WriteString(fmt.Sprintf("%s%s = %s_MqttPublish(%s, %s, %d, %d);\n", pad, v,
				ModulePrefix(*m), cStringLit(b.Params["topic"]), cStringLit(b.Params["payload"]),
				cIntValue(b.Params["qos"], 0), cIntValue(b.Params["timeout_ms"], 5000)))
		} else {
			out.WriteString(fmt.Sprintf("%s%s = tile_at_mqtt_publish(%s, %s, %s, %d, %d);\n", pad, v,
				cStringLit(b.Params["instance"]), cStringLit(b.Params["topic"]), cStringLit(b.Params["payload"]),
				cIntValue(b.Params["qos"], 0), cIntValue(b.Params["timeout_ms"], 5000)))
		}
	case "at.on_urc":
		isrName := "isr_" + sanitizeCIdent(b.ID)
		if m := ModuleByName(b.Params["module"]); m != nil {
			out.WriteString(fmt.Sprintf("%s%s_OnURC(%s, %s);\n", pad, ModulePrefix(*m), cStringLit(b.Params["keyword"]), isrName))
		} else {
			out.WriteString(fmt.Sprintf("%stile_at_on_urc(%s, %s, %s);\n", pad, cStringLit(b.Params["instance"]), cStringLit(b.Params["keyword"]), isrName))
		}
		g.registerISR(r, b, isrName, "isr", isrSigUART, 1, path)
	case "oled.init":
		iface := strings.TrimSpace(b.Params["interface"])
		if iface == "" {
			iface = "I2C"
		}
		bus := strings.TrimSpace(b.Params["bus"])
		if bus == "" {
			if strings.EqualFold(iface, "SPI") {
				bus = "SPI1"
			} else {
				bus = "I2C1"
			}
		}
		addr := strings.TrimSpace(b.Params["address"])
		if addr == "" {
			addr = "0x3C"
		}
		width := cIntValue(b.Params["width"], 128)
		height := cIntValue(b.Params["height"], 64)
		driver := firstNonEmpty(b.Params["driver"], "SSD1306")
		out.WriteString(fmt.Sprintf("%soled_init(%s, %s, %s, %d, %d, %s);\n", pad,
			cStringLit(iface), cStringLit(bus), cStringLit(addr), width, height, cStringLit(driver)))
	case "oled.clear":
		out.WriteString(pad + "oled_clear();\n" + pad + "oled_flush();\n")
	case "oled.show":
		out.WriteString(g.emitOLEDShow(b, pad))
	case "component.init":
		cid := ComponentIDFromChoice(b.Params["component"])
		if cid == "oled" {
			bus := strings.TrimSpace(b.Params["bus"])
			iface := "I2C"
			if strings.Contains(strings.ToUpper(bus), "SPI") {
				iface = "SPI"
			}
			if bus == "" {
				bus = "I2C1"
			}
			addr := strings.TrimSpace(b.Params["address"])
			if addr == "" || addr == "-" {
				addr = "0x3C"
			}
			driver := firstNonEmpty(b.Params["model"], "SSD1306")
			out.WriteString(fmt.Sprintf("%soled_init(%s, %s, %s, 128, 64, %s);\n", pad,
				cStringLit(iface), cStringLit(bus), cStringLit(addr), cStringLit(driver)))
		} else if c := ComponentByID(cid); c != nil {
			if model := strings.TrimSpace(b.Params["model"]); model != "" {
				out.WriteString(fmt.Sprintf("%stile_component_init_model(%d, %s, %s, %s, %s); /* %s %s · %s */\n", pad,
					componentDriverID(c.ID), cStringLit(model), cStringLit(b.Params["pin"]), cStringLit(b.Params["bus"]), cStringLit(b.Params["address"]), c.ID, c.Name, model))
			} else {
				out.WriteString(fmt.Sprintf("%stile_component_init(%d, %s, %s, %s); /* %s %s, 兼容型号: %s */\n", pad,
					componentDriverID(c.ID), cStringLit(b.Params["pin"]), cStringLit(b.Params["bus"]), cStringLit(b.Params["address"]), c.ID, c.Name, c.Models))
			}
		} else {
			g.warn("元器件初始化块引用了未知器件")
			out.WriteString(pad + "/* 未知元器件 */\n")
		}
	case "component.read":
		v := g.addVar(b.Params["variable"])
		cid := ComponentIDFromChoice(b.Params["component"])
		if model := strings.TrimSpace(b.Params["model"]); model != "" {
			out.WriteString(fmt.Sprintf("%s%s = tile_component_read_model(%d, %s, %s);\n", pad, v, componentDriverID(cid), cStringLit(model), cStringLit(b.Params["channel"])))
		} else {
			out.WriteString(fmt.Sprintf("%s%s = tile_component_read(%d, %s);\n", pad, v, componentDriverID(cid), cStringLit(b.Params["channel"])))
		}
	case "component.write":
		cid := ComponentIDFromChoice(b.Params["component"])
		if cid == "oled" {
			line := 1
			text := strings.TrimSpace(b.Params["value"])
			ch := strings.TrimSpace(b.Params["channel"])
			if strings.HasPrefix(ch, "line:") {
				if n := cIntValue(strings.TrimPrefix(ch, "line:"), 1); n > 0 {
					line = n
				}
			}
			fontH := 16
			if strings.Contains(ch, "8x8") {
				fontH = 8
			}
			if oledValueIsExpression(text, "自动") {
				out.WriteString(fmt.Sprintf("%soled_show_number(%d, (int)(%s));\n", pad, line, cExpr(text)))
			} else {
				lit, _ := oledLiteralText(text)
				out.WriteString(fmt.Sprintf("%soled_show_text(%d, %s, %d);\n", pad, line, cStringLit(lit), fontH))
			}
			break
		}
		if model := strings.TrimSpace(b.Params["model"]); model != "" {
			out.WriteString(fmt.Sprintf("%stile_component_write_model(%d, %s, %s, %s);\n", pad, componentDriverID(cid), cStringLit(model), cStringLit(b.Params["channel"]), cStringLit(b.Params["value"])))
		} else {
			out.WriteString(fmt.Sprintf("%stile_component_write(%d, %s, %s);\n", pad, componentDriverID(cid), cStringLit(b.Params["channel"]), cStringLit(b.Params["value"])))
		}
	case "component.on_irq":
		isrName := "isr_" + sanitizeCIdent(b.ID)
		ev := 0
		events := []string{"数据就绪", "阈值越界", "按键/触发", "上升沿", "下降沿", "低电平", "高电平", "任意事件"}
		for i, name := range events {
			if b.Params["event"] == name {
				ev = i
				break
			}
		}
		cid := ComponentIDFromChoice(b.Params["component"])
		if model := strings.TrimSpace(b.Params["model"]); model != "" {
			out.WriteString(fmt.Sprintf("%stile_component_on_event_model(%d, %s, %d, %s); /* %s */\n", pad, componentDriverID(cid), cStringLit(model), ev, isrName, b.Params["event"]))
		} else {
			out.WriteString(fmt.Sprintf("%stile_component_on_event(%d, %d, %s); /* %s */\n", pad, componentDriverID(cid), ev, isrName, b.Params["event"]))
		}
		g.registerISR(r, b, isrName, "isr", "(void)", 1, path)
	case "dma.init":
		length := cIntValue(b.Params["length"], 64)
		if length < 0 {
			length = 0
		}
		out.WriteString(fmt.Sprintf("%stile_dma_init(%s, %s, %s, %d);\n", pad,
			cStringLit(b.Params["instance"]), cStringLit(b.Params["channel"]), cStringLit(b.Params["direction"]), length))
	case "bit.op":
		v := g.addVar(b.Params["variable"])
		bit := cIntValue(b.Params["bit"], 0)
		if bit < 0 {
			bit = 0
		}
		if bit > 31 {
			bit = 31
		}
		switch b.Params["op"] {
		case "清位":
			out.WriteString(fmt.Sprintf("%s%s &= ~(1UL << %d);\n", pad, v, bit))
		case "翻转":
			out.WriteString(fmt.Sprintf("%s%s ^= (1UL << %d);\n", pad, v, bit))
		default:
			out.WriteString(fmt.Sprintf("%s%s |= (1UL << %d);\n", pad, v, bit))
		}
	case "math.op":
		v := g.addVar(b.Params["variable"])
		a := cExpr(b.Params["a"])
		bv := cExpr(b.Params["b"])
		op := strings.TrimSpace(b.Params["op"])
		switch op {
		case "max":
			out.WriteString(fmt.Sprintf("%s%s = ((%s) > (%s) ? (%s) : (%s));\n", pad, v, a, bv, a, bv))
		case "min":
			out.WriteString(fmt.Sprintf("%s%s = ((%s) < (%s) ? (%s) : (%s));\n", pad, v, a, bv, a, bv))
		case "+", "-", "*", "/", "%":
			out.WriteString(fmt.Sprintf("%s%s = (%s) %s (%s);\n", pad, v, a, op, bv))
		default:
			out.WriteString(fmt.Sprintf("%s%s = (%s) + (%s);\n", pad, v, a, bv))
		}
	case "string.op":
		target := cVarName(b.Params["target"])
		op := b.Params["op"]
		switch {
		case strings.HasPrefix(op, "strcpy"):
			out.WriteString(fmt.Sprintf("%sstrcpy((char *)%s, (const char *)(%s));\n", pad, target, cExpr(b.Params["value"])))
		case strings.HasPrefix(op, "strcat"):
			out.WriteString(fmt.Sprintf("%sstrcat((char *)%s, (const char *)(%s));\n", pad, target, cExpr(b.Params["value"])))
		case strings.HasPrefix(op, "strlen"):
			v := g.addVar(b.Params["variable"])
			out.WriteString(fmt.Sprintf("%s%s = (int)strlen((const char *)%s);\n", pad, v, target))
		default:
			out.WriteString(fmt.Sprintf("%smemset((void *)%s, (int)(%s), sizeof(%s));\n", pad, target, cExpr(b.Params["value"]), target))
		}
	case "cfg.clock":
		sysclk := cIntValue(b.Params["sysclk"], 72000000)
		out.WriteString(fmt.Sprintf("%stile_clock_config(%s, %d);\n", pad, cStringLit(b.Params["source"]), sysclk))
	case "cfg.pinmux":
		out.WriteString(fmt.Sprintf("%stile_pinmux_config(%s, %s);\n", pad, cStringLit(b.Params["pin"]), cStringLit(b.Params["af"])))
	case "cfg.nvic":
		out.WriteString(fmt.Sprintf("%stile_nvic_set_priority(%s, %d, %d);\n", pad,
			cStringLit(b.Params["irq"]), cIntValue(b.Params["preempt"], 0), cIntValue(b.Params["sub"], 0)))
	case "macro.define", "cfg.include", "code.global":
		// Collected into tile_app_config.h / main.c file-scope regions.
	case "code.custom", "code.raw":
		code := trimStatementCode(b.Params["code"])
		if strings.TrimSpace(code) != "" {
			out.WriteString(indentLines(code, indent))
		}
	case "code.function":
		// Function bodies are emitted at file scope in blocks.c.
		g.registerFunction(r, b)
	default:
		g.warn("跳过未知块类型：" + b.Type)
		out.WriteString(pad + "/* 未知块类型：" + b.Type + " */\n")
	}
	// Continue along the default output port (if present).
	if def := BlockDefByType(b.Type); def != nil && hasPort(def, true, "out") {
		out.WriteString(g.emitFromEdge(r, b.ID, "out", indent, path))
	}
	return out.String()
}

func (g *genCtx) registerFunction(r *Routine, b *Block) {
	if g.funcEmitted[b.ID] {
		return
	}
	g.funcEmitted[b.ID] = true
	sig := publicSignature(b.Params["signature"])
	if sig == "" {
		sig = "void " + cVarName("imported_"+b.ID) + "(void)"
	}
	if functionNameFromSignature(sig) == "" {
		g.warn("函数定义块缺少合法函数名：" + b.Params["signature"])
	}
	rid := ""
	if r != nil {
		rid = r.ID
	}
	g.funcDefs = append(g.funcDefs, funcDef{
		ID:        b.ID,
		RoutineID: rid,
		BlockID:   b.ID,
		Signature: sig,
		Proto:     sig + ";",
		Body:      trimStatementCode(b.Params["code"]),
		Source:    b.Params["source"],
	})
}

func (g *genCtx) emitRoutineBody(r *Routine) string {
	incoming := map[string]int{}
	for _, e := range r.Edges {
		incoming[e.To]++
	}
	roots := []*Block{}
	for _, b := range r.Blocks {
		if b.Type == "code.function" {
			g.registerFunction(r, b)
			continue
		}
		if incoming[b.ID] == 0 {
			roots = append(roots, b)
		}
	}
	// Any import target only reachable through exti "isr" edges should not be
	// treated as a root; exclude blocks whose only incoming edges are non-flow.
	isISRTarget := map[string]bool{}
	for _, e := range r.Edges {
		if e.FromPort == "isr" {
			isISRTarget[e.To] = true
		}
	}
	filtered := roots[:0]
	for _, b := range roots {
		if !isISRTarget[b.ID] {
			filtered = append(filtered, b)
		}
	}
	roots = filtered
	sort.SliceStable(roots, func(i, j int) bool {
		if roots[i].Y != roots[j].Y {
			return roots[i].Y < roots[j].Y
		}
		if roots[i].X != roots[j].X {
			return roots[i].X < roots[j].X
		}
		return roots[i].ID < roots[j].ID
	})
	var b strings.Builder
	path := map[string]bool{}
	hasMainCode := false
	for _, root := range roots {
		chunk := g.emitChain(r, root.ID, 1, path)
		if strings.TrimSpace(chunk) != "" {
			b.WriteString(chunk)
			hasMainCode = true
		}
	}
	// Emit blocks that are not reachable from any root (cycles / disconnected by
	// non-flow edges) so no user code silently disappears.
	for _, blk := range r.Blocks {
		if blk.Type == "code.function" || g.reached[blk.ID] || isISRTarget[blk.ID] {
			continue
		}
		chunk := g.emitChain(r, blk.ID, 1, path)
		if strings.TrimSpace(chunk) != "" {
			b.WriteString(chunk)
			hasMainCode = true
		}
	}
	if !hasMainCode && len(r.Blocks) == 0 {
		return ""
	}
	return b.String()
}

func (g *genCtx) generate() string {
	main := g.proj.Main()
	mainBody := g.emitRoutineBody(main)

	var routineProtos strings.Builder
	var routineDefs strings.Builder
	for _, r := range g.proj.Routines {
		if r.ID == main.ID {
			continue
		}
		if isFunctionOnlyRoutine(r) {
			// Definitions/prototypes come from registerFunction below; nothing
			// more to emit for this routine.
			continue
		}
		if g.proj.PreserveSourceTree && r.Imported {
			// The original .c file is compiled as-is, so it already defines this
			// function with all its file-scope globals/macros/includes. Only emit
			// a public prototype so generated main.c / new blocks can call it.
			sig := strings.TrimSpace(r.Signature)
			if sig == "" {
				sig = g.routineSignature(r)
			}
			if !strings.HasPrefix(sig, "static ") && !strings.HasPrefix(sig, "inline ") && functionNameFromSignature(sig) != "" {
				if !strings.Contains(routineProtos.String(), sig+";") {
					routineProtos.WriteString("/* 原始源码提供定义：" + strings.Split(r.SourceRef, ":")[0] + " */\n")
					routineProtos.WriteString(sig + ";\n")
				}
			}
			continue
		}
		sig := g.routineSignature(r)
		routineProtos.WriteString(sig + ";\n")
		body := g.emitRoutineBody(r)
		var fb strings.Builder
		fb.WriteString("/* 子程序：" + r.Name + " */\n")
		fb.WriteString(sig + "\n{\n")
		if strings.TrimSpace(body) == "" {
			fb.WriteString("    /* 空子程序 */\n")
		} else {
			fb.WriteString(body)
		}
		if !signatureIsVoid(sig) {
			fb.WriteString("    return 0;\n")
		}
		fb.WriteString("}\n\n")
		routineDefs.WriteString(fb.String())
	}
	// Also register function blocks in main or mixed routines that were not
	// reached by emitRoutineBody.
	for _, r := range g.proj.Routines {
		if g.proj.PreserveSourceTree && r.Imported {
			continue
		}
		for _, b := range r.Blocks {
			if b.Type == "code.function" {
				g.registerFunction(r, b)
			}
		}
	}

	// Prototypes / defs for imported functions.
	var funcProtos strings.Builder
	var funcDefs strings.Builder
	for _, fd := range g.funcDefs {
		funcProtos.WriteString(fd.Proto + "\n")
		if fd.BlockID != "" {
			funcDefs.WriteString("/*@tile:" + fd.RoutineID + ":" + fd.BlockID + "@*/\n")
		}
		funcDefs.WriteString("/* 导入函数")
		if fd.Source != "" {
			funcDefs.WriteString("，来源：" + strings.ReplaceAll(fd.Source, "*/", "* /"))
		}
		funcDefs.WriteString(" */\n")
		funcDefs.WriteString(fd.Signature + "\n{\n")
		if strings.TrimSpace(fd.Body) != "" {
			funcDefs.WriteString(indentLines(fd.Body, 1))
		}
		funcDefs.WriteString("}\n\n")
	}
	// ISR functions append to blocks.c defs and prototypes.
	var isrProtos strings.Builder
	var isrDefs strings.Builder
	for _, name := range g.isrOrder {
		sig := "(void)"
		if s, ok := g.isrSigs[name]; ok && strings.TrimSpace(s) != "" {
			sig = s
		}
		isrProtos.WriteString("void " + name + sig + ";\n")
		isrDefs.WriteString("/* 中断 / 回调服务函数 */\nvoid " + name + sig + "\n{\n")
		if strings.Contains(sig, "data") && strings.Contains(sig, "len") {
			isrDefs.WriteString("    (void)data; (void)len;\n")
		}
		isrDefs.WriteString(g.isrBodies[name])
		isrDefs.WriteString("}\n\n")
	}

	// Save pieces in ctx for blocksHeader/blocksSource files.
	g.pendingRoutineProtos = routineProtos.String()
	g.pendingFuncProtos = funcProtos.String()
	g.pendingISRProtos = isrProtos.String()
	g.pendingRoutineDefs = routineDefs.String()
	g.pendingFuncDefs = funcDefs.String()
	g.pendingISRDefs = isrDefs.String()

	var mainSrc strings.Builder
	mainSrc.WriteString("/*\n * Generated by TileMCU native code generator.\n")
	mainSrc.WriteString(" * Project: " + g.proj.Name + "\n")
	mainSrc.WriteString(" * Chip:    " + g.proj.Chip + "\n")
	mainSrc.WriteString(" * 说明：本工程可脱离厂商 SDK 直接构建运行（tile_platform.c 为可替换的平台层）。\n")
	mainSrc.WriteString(" */\n")
	mainSrc.WriteString("#include \"tile_hal.h\"\n")
	mainSrc.WriteString("#include \"board_pins.h\"\n")
	mainSrc.WriteString("#include \"tile_app_config.h\"\n")
	mainSrc.WriteString("#include \"blocks.h\"\n")
	if g.usesOLED {
		mainSrc.WriteString("#include \"oled.h\"\n")
	}
	mainSrc.WriteString("\n")
	mainSrc.WriteString("/* ===== 用户业务代码（文件作用域，可在软件「业务代码」页编辑） ===== */\n")
	if strings.TrimSpace(g.proj.BusinessCode) == "" {
		mainSrc.WriteString("/* 暂无业务代码 */\n")
	} else {
		mainSrc.WriteString(trimStatementCode(g.proj.BusinessCode) + "\n")
	}
	mainSrc.WriteString("/* ===== 用户业务代码结束 ===== */\n\n")
	if len(g.globalCode) > 0 {
		mainSrc.WriteString("/* ===== 全局原生 C 代码块（文件作用域） ===== */\n")
		for _, gc := range g.globalCode {
			mainSrc.WriteString(gc + "\n")
		}
		mainSrc.WriteString("/* ===== 全局原生 C 代码块结束 ===== */\n\n")
	}
	mainSrc.WriteString("int main(void)\n{\n")
	mainSrc.WriteString("    tile_platform_init();\n")
	if strings.TrimSpace(mainBody) == "" {
		mainSrc.WriteString("    /* 主程序暂无代码块：请从左侧拖入代码块 */\n")
	} else {
		mainSrc.WriteString(mainBody)
	}
	mainSrc.WriteString("    return 0;\n}\n")

	if len(main.Blocks) == 0 {
		g.warn("主程序画布为空，当前只生成平台初始化框架")
	}
	return mainSrc.String()
}

// pending file sections filled by generate and consumed by blocksHeader/Source.
func (g *genCtx) blocksHeader() string {
	var b strings.Builder
	b.WriteString("/* 自动生成的函数与变量声明 - TileMCU */\n")
	b.WriteString("#ifndef TILE_BLOCKS_H\n#define TILE_BLOCKS_H\n\n")
	b.WriteString("#include <stdint.h>\n")
	b.WriteString("#include <string.h>\n")
	b.WriteString("#include \"tile_hal.h\"\n")
	b.WriteString("#include \"tile_app_config.h\"\n")
	if g.usesOLED {
		b.WriteString("#include \"oled.h\"\n")
	}
	for _, m := range ListModules() {
		if g.usedModules[m.Name] {
			b.WriteString("#include \"" + ModuleHeaderFile(m) + "\"\n")
		}
	}
	b.WriteString("\n/* 流程变量 */\n")
	if len(g.vars) == 0 {
		b.WriteString("/* （无） */\n")
	} else {
		for _, v := range g.vars {
			b.WriteString("extern int " + v + ";\n")
		}
	}
	b.WriteString("\n/* 数组变量 */\n")
	if len(g.arrayOrder) == 0 {
		b.WriteString("/* （无） */\n")
	} else {
		for _, name := range g.arrayOrder {
			b.WriteString("extern int " + name + "[];\n")
		}
	}
	b.WriteString("\n/* 文本缓冲区 */\n")
	if len(g.buffers) == 0 {
		b.WriteString("/* （无） */\n")
	} else {
		for _, v := range g.buffers {
			b.WriteString("extern char " + v + "[256];\n")
		}
	}
	b.WriteString("\n/* 子程序 */\n")
	if strings.TrimSpace(g.pendingRoutineProtos) == "" {
		b.WriteString("/* （无） */\n")
	} else {
		b.WriteString(g.pendingRoutineProtos)
	}
	b.WriteString("\n/* 自定义 / 导入函数 */\n")
	if strings.TrimSpace(g.pendingFuncProtos) == "" {
		b.WriteString("/* （无） */\n")
	} else {
		b.WriteString(g.pendingFuncProtos)
	}
	b.WriteString("\n/* 中断服务函数 */\n")
	if strings.TrimSpace(g.pendingISRProtos) == "" {
		b.WriteString("/* （无） */\n")
	} else {
		b.WriteString(g.pendingISRProtos)
	}
	b.WriteString("\n#endif /* TILE_BLOCKS_H */\n")
	return b.String()
}

func (g *genCtx) blocksSource() string {
	var b strings.Builder
	b.WriteString("/* 自动生成的流程函数、变量与子程序 - TileMCU */\n")
	b.WriteString("#include \"blocks.h\"\n\n")
	b.WriteString("/* 流程变量定义 */\n")
	if len(g.vars) == 0 {
		b.WriteString("/* （无流程变量） */\n")
	} else {
		for _, v := range g.vars {
			if g.definedElsewhere[v] {
				b.WriteString("/* " + v + " 已在业务代码 / 全局代码中定义 */\n")
			} else {
				b.WriteString("int " + v + " = 0;\n")
			}
		}
	}
	b.WriteString("\n/* 数组变量定义 */\n")
	if len(g.arrayOrder) == 0 {
		b.WriteString("/* （无数组变量） */\n")
	} else {
		for _, name := range g.arrayOrder {
			vals := g.arrays[name]
			if len(vals) == 0 {
				vals = []string{"0"}
			}
			b.WriteString("int " + name + "[] = {" + strings.Join(vals, ", ") + "};\n")
		}
	}
	b.WriteString("\n/* 文本缓冲区定义 */\n")
	if len(g.buffers) == 0 {
		b.WriteString("/* （无文本缓冲区） */\n")
	} else {
		for _, v := range g.buffers {
			b.WriteString("char " + v + "[256] = {0};\n")
		}
	}
	b.WriteString("\n")
	if strings.TrimSpace(g.pendingFuncDefs) != "" {
		b.WriteString(g.pendingFuncDefs)
	}
	if strings.TrimSpace(g.pendingRoutineDefs) != "" {
		b.WriteString(g.pendingRoutineDefs)
	}
	if strings.TrimSpace(g.pendingISRDefs) != "" {
		b.WriteString(g.pendingISRDefs)
	}
	if strings.TrimSpace(g.pendingFuncDefs) == "" && strings.TrimSpace(g.pendingRoutineDefs) == "" && strings.TrimSpace(g.pendingISRDefs) == "" {
		b.WriteString("/* 暂无子程序与函数定义 */\n")
	}
	return b.String()
}

func (g *genCtx) makefile() string {
	src := []string{"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c"}
	imported := g.proj.ImportedFrom != "" || len(g.proj.ImportedFiles) > 0 || len(g.proj.ImportedBin) > 0
	if !imported && len(g.proj.ExtraSources) > 0 {
		extras := []string{}
		for rel := range g.proj.ExtraSources {
			low := strings.ToLower(rel)
			if strings.HasSuffix(low, ".c") && !strings.HasPrefix(low, "core/") {
				extras = append(extras, rel)
			}
		}
		sort.Strings(extras)
		src = append(src, extras...)
	}
	return fmt.Sprintf(`# TileMCU generated project (host build)
CC ?= gcc
CFLAGS ?= -std=c11 -Wall -Wextra -ICore/Inc -Idrivers -Iextra
SRC := %s

.PHONY: all run clean
all: build/tilemcu_sim

build/tilemcu_sim: $(SRC) $(wildcard Core/Inc/*.h drivers/*.h)
	@mkdir -p build
	$(CC) $(CFLAGS) -o $@ $(SRC)

run: build/tilemcu_sim
	./build/tilemcu_sim

clean:
	rm -rf build
`, strings.Join(src, " "))
}

func (g *genCtx) cmakeLists() string {
	return `cmake_minimum_required(VERSION 3.16)
project(tilemcu_generated C)
set(CMAKE_C_STANDARD 11)
add_executable(tilemcu_sim
    Core/Src/main.c
    Core/Src/blocks.c
    Core/Src/tile_platform.c)
target_include_directories(tilemcu_sim PRIVATE Core/Inc drivers)
target_compile_options(tilemcu_sim PRIVATE -Wall -Wextra)
`
}

func (g *genCtx) readme() string {
	chip := ChipByName(g.proj.Chip)
	name := g.proj.Chip
	core := ""
	if chip != nil {
		name = chip.Name + " (" + chip.Package + ")"
		core = chip.Core
	}
	var b strings.Builder
	b.WriteString("# " + g.proj.Name + "\n\n")
	b.WriteString("由 TileMCU 原生界面生成的嵌入式工程。\n\n")
	b.WriteString("- 目标芯片：" + name + "\n")
	if core != "" {
		b.WriteString("- 内核：" + core + "\n")
	}
	target := EffectiveExportTarget(g.proj)
	b.WriteString("- 导出目标平台：" + ExportTargetLabel(target) + "（只生成该目标对应工程文件）\n")
	b.WriteString(fmt.Sprintf("- 子程序数：%d，代码块：%d，流程变量：%d\n", len(g.proj.Routines), g.proj.TotalBlocks(), len(g.vars)))
	if len(g.files) > 0 {
		// no-op; used modules listed below
	}
	mods := []string{}
	for _, m := range ListModules() {
		if g.usedModules[m.Name] {
			mods = append(mods, m.Name+"("+m.CategoryName+"/"+m.Interface+")")
		}
	}
	if len(mods) > 0 {
		b.WriteString("- 使用的 Ai-Thinker 模块：" + strings.Join(mods, "、") + "\n")
	}
	b.WriteString("\n## 目录结构\n\n")
	b.WriteString("- `Core/Inc/tile_hal.h`：平台抽象层接口（GPIO / UART / I2C / SPI / ADC / PWM / EXTI）\n")
	b.WriteString("- `Core/Src/tile_platform.c`：主机仿真平台层，直接用 gcc 编译运行即可看到外设调用日志\n")
	b.WriteString("- `Core/Src/main.c`：主程序（含“用户业务代码”区）\n")
	b.WriteString("- `Core/Src/blocks.c` / `Core/Inc/blocks.h`：流程子程序、变量、中断处理函数\n")
	b.WriteString("- `drivers/*.h`：Ai-Thinker 模块驱动头（默认给出可编译桩实现，指向 `D:\\Ai-Thinker-*-Driver` 对应官方工程替换即可）\n\n")
	b.WriteString("## 构建与运行（主机仿真）\n\n")
	b.WriteString("```bash\nmake run\n# 或\ngcc -std=c11 -Wall -Wextra -ICore/Inc -Idrivers Core/Src/main.c Core/Src/blocks.c Core/Src/tile_platform.c -o tilemcu_sim\n```\n\n")
	b.WriteString("## 按当前导出目标构建\n\n")
	switch target {
	case "keil":
		b.WriteString("用 Keil uVision 打开 `MDK-ARM/" + sanitizeFileBase(g.proj.Name) + ".uvprojx`，工程已配置启动文件、分散加载 `.sct` 与内存布局，直接 Build 即可。\n\n")
	case "cmake":
		b.WriteString("```bash\ncmake -B build -G Ninja -DCMAKE_TOOLCHAIN_FILE=cmake/arm-none-eabi-gcc.cmake\ncmake --build build\n```\n\n")
	case "makefile":
		b.WriteString("```bash\nmake          # GNU Arm GCC 交叉构建\nmake sim      # 主机仿真\n```\n\n")
	}
	b.WriteString("## 烧录到真实 MCU\n\n")
	b.WriteString("1. 在目标工程中保留 `Core/Inc/tile_hal.h`、`Core/Src/main.c`、`Core/Src/blocks.c`、`Core/Inc/blocks.h`、`drivers/*.h`。\n")
	b.WriteString("2. 用目标芯片 SDK（STM32 HAL/LL、ESP-IDF、ASR SDK、Telink SDK、STC 头文件等）实现 `tile_platform.c` 中的 `tile_*` 函数，或直接写一个适配文件替换它。\n")
	b.WriteString("3. 将 Ai-Thinker 官方驱动文件加入工程，并替换 `drivers/*.h` 的桩函数实现。\n")
	b.WriteString("4. 如需更换目标平台，在 TileMCU 的「工程设置」或「导出设置」里切换后重新导出即可。\n")
	return b.String()
}

const tileHalHeader = `/* TileMCU 平台抽象层（Portable HAL）
 * 主机仿真实现见 tile_platform.c；移植到真实 MCU 时替换同名函数即可。
 */
#ifndef TILE_HAL_H
#define TILE_HAL_H

#include <stdint.h>
#include <stddef.h>

#define TILE_GPIO_OUT_PP      "TILE_GPIO_OUT_PP"
#define TILE_GPIO_OUT_OD      "TILE_GPIO_OUT_OD"
#define TILE_GPIO_IN_PULLUP   "TILE_GPIO_IN_PULLUP"
#define TILE_GPIO_IN_PULLDOWN "TILE_GPIO_IN_PULLDOWN"
#define TILE_GPIO_IN_FLOATING "TILE_GPIO_IN_FLOATING"
#define TILE_GPIO_ANALOG      "TILE_GPIO_ANALOG"

#define TILE_EDGE_RISING  "TILE_EDGE_RISING"
#define TILE_EDGE_FALLING "TILE_EDGE_FALLING"
#define TILE_EDGE_BOTH    "TILE_EDGE_BOTH"

void tile_platform_init(void);
void tile_trace(const char *msg);
void tile_delay_ms(unsigned ms);

void tile_gpio_init(const char *pin, const char *mode);
void tile_gpio_write(const char *pin, int level);
void tile_gpio_toggle(const char *pin);
int  tile_gpio_read(const char *pin);
void tile_exti_attach(const char *pin, const char *edge, void (*handler)(void));

int  tile_adc_read(const char *instance, int channel);
void tile_pwm_output(const char *timer, const char *channel, const char *pin, int hz, int duty);

void tile_uart_init(const char *instance, int baud, const char *tx, const char *rx);
void tile_uart_send(const char *instance, const char *text);
void tile_uart_send_bytes(const char *instance, const uint8_t *data, int len);
int  tile_uart_recv(const char *instance, uint8_t *buf, int max_len);

void tile_i2c_init(const char *instance, int speed, const char *scl, const char *sda);
void tile_i2c_write_reg(const char *instance, int addr, int reg, int value);
int  tile_i2c_read_reg(const char *instance, int addr, int reg);

void tile_spi_init(const char *instance, const char *sck, const char *mosi, const char *miso, const char *cs);
uint8_t tile_spi_transfer(const char *instance, uint8_t value);

/* 工程配置与 DMA 平台接口 */
void tile_clock_config(const char *source, int sysclk_hz);
void tile_pinmux_config(const char *pin, const char *af);
void tile_nvic_set_priority(const char *irq, int preempt, int sub);
void tile_dma_init(const char *instance, const char *channel, const char *direction, int length);

/* 中断回调、串口接收中断、AT 指令与通用元器件平台接口 */
typedef void (*tile_event_cb_t)(void);
typedef void (*tile_uart_rx_cb_t)(const uint8_t *data, int len);

void tile_uart_set_rx_callback(const char *instance, tile_uart_rx_cb_t handler);
void tile_at_on_urc(const char *instance, const char *keyword, tile_uart_rx_cb_t handler);
int  tile_at_command(const char *instance, const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len);
int  tile_at_wifi_join(const char *instance, const char *ssid, const char *password, int timeout_ms);
int  tile_at_tcp_connect(const char *instance, const char *host, int port, int timeout_ms);
int  tile_at_tcp_send(const char *instance, const char *data);
int  tile_at_mqtt_publish(const char *instance, const char *topic, const char *payload, int qos, int timeout_ms);

void tile_component_init(int driver_id, const char *pin, const char *bus, const char *address);
int  tile_component_read(int driver_id, const char *channel);
void tile_component_write(int driver_id, const char *channel, const char *value);
void tile_component_on_event(int driver_id, int event, tile_event_cb_t handler);

/* 具体型号器件接口（按型号专属积木生成） */
void tile_component_init_model(int driver_id, const char *model, const char *pin, const char *bus, const char *address);
int  tile_component_read_model(int driver_id, const char *model, const char *channel);
void tile_component_write_model(int driver_id, const char *model, const char *channel, const char *value);
void tile_component_on_event_model(int driver_id, const char *model, int event, tile_event_cb_t handler);

#endif /* TILE_HAL_H */
`

const tilePlatformSource = `/* TileMCU 主机仿真平台层
 * 在 PC 上运行时打印全部外设调用；移植到 MCU 时用真实 SDK 替换实现。
 */
#include "tile_model_ids.h"
#include "tile_hal.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
    char pin[16];
    int level;
} tile_sim_pin_t;

static tile_sim_pin_t g_pins[32];
static int g_pin_count = 0;

static tile_sim_pin_t *sim_pin(const char *pin, int create)
{
    const char *name = pin ? pin : "?";
    for (int i = 0; i < g_pin_count; ++i) {
        if (strcmp(g_pins[i].pin, name) == 0) return &g_pins[i];
    }
    if (!create || g_pin_count >= 32) return NULL;
    strncpy(g_pins[g_pin_count].pin, name, sizeof(g_pins[g_pin_count].pin) - 1);
    g_pins[g_pin_count].pin[sizeof(g_pins[g_pin_count].pin) - 1] = '\0';
    g_pins[g_pin_count].level = 0;
    return &g_pins[g_pin_count++];
}

void tile_trace(const char *msg)
{
    printf("[tile] %s\n", msg ? msg : "");
}

void tile_platform_init(void)
{
    tile_trace("platform init (host simulation)");
}

void tile_delay_ms(unsigned ms)
{
    (void)ms;
}

void tile_gpio_init(const char *pin, const char *mode)
{
    sim_pin(pin, 1);
    printf("[gpio] init %s as %s\n", pin, mode);
}

void tile_gpio_write(const char *pin, int level)
{
    tile_sim_pin_t *p = sim_pin(pin, 1);
    if (p) p->level = level ? 1 : 0;
    printf("[gpio] write %s = %d\n", pin, level ? 1 : 0);
}

void tile_gpio_toggle(const char *pin)
{
    tile_sim_pin_t *p = sim_pin(pin, 1);
    int level = 0;
    if (p) {
        p->level = p->level ? 0 : 1;
        level = p->level;
    }
    printf("[gpio] toggle %s -> %d\n", pin, level);
}

int tile_gpio_read(const char *pin)
{
    tile_sim_pin_t *p = sim_pin(pin, 1);
    return p ? p->level : 0;
}

void tile_exti_attach(const char *pin, const char *edge, void (*handler)(void))
{
    (void)handler;
    printf("[exti] attach %s on %s\n", pin, edge);
}

int tile_adc_read(const char *instance, int channel)
{
    printf("[adc] %s channel %d\n", instance, channel);
    return 0;
}

void tile_pwm_output(const char *timer, const char *channel, const char *pin, int hz, int duty)
{
    printf("[pwm] %s %s pin=%s %dHz duty=%d%%\n", timer, channel, pin, hz, duty);
}

void tile_uart_init(const char *instance, int baud, const char *tx, const char *rx)
{
    printf("[uart] init %s %d bps tx=%s rx=%s\n", instance, baud, tx, rx);
}

void tile_uart_send(const char *instance, const char *text)
{
    printf("[uart] %s send: %s\n", instance, text ? text : "");
}

void tile_uart_send_bytes(const char *instance, const uint8_t *data, int len)
{
    int i;
    printf("[uart] %s send %d bytes:", instance, len);
    for (i = 0; data && i < len; ++i) printf(" %02X", data[i]);
    printf("\n");
}

int tile_uart_recv(const char *instance, uint8_t *buf, int max_len)
{
    (void)buf; (void)max_len;
    printf("[uart] %s recv (no data)\n", instance);
    return 0;
}

void tile_i2c_init(const char *instance, int speed, const char *scl, const char *sda)
{
    printf("[i2c] init %s %d Hz scl=%s sda=%s\n", instance, speed, scl, sda);
}

void tile_i2c_write_reg(const char *instance, int addr, int reg, int value)
{
    printf("[i2c] %s write 0x%02X reg 0x%02X = 0x%02X\n", instance, addr, reg, value);
}

int tile_i2c_read_reg(const char *instance, int addr, int reg)
{
    printf("[i2c] %s read 0x%02X reg 0x%02X\n", instance, addr, reg);
    return 0;
}

void tile_spi_init(const char *instance, const char *sck, const char *mosi, const char *miso, const char *cs)
{
    printf("[spi] init %s sck=%s mosi=%s miso=%s cs=%s\n", instance, sck, mosi, miso, cs);
}

uint8_t tile_spi_transfer(const char *instance, uint8_t value)
{
    printf("[spi] %s transfer 0x%02X\n", instance, value);
    return 0;
}

void tile_clock_config(const char *source, int sysclk_hz)
{
    printf("[clock] source=%s sysclk=%d Hz\n", source, sysclk_hz);
}

void tile_pinmux_config(const char *pin, const char *af)
{
    printf("[pinmux] %s -> %s\n", pin, af);
}

void tile_nvic_set_priority(const char *irq, int preempt, int sub)
{
    printf("[nvic] %s preempt=%d sub=%d\n", irq, preempt, sub);
}

void tile_dma_init(const char *instance, const char *channel, const char *direction, int length)
{
    printf("[dma] %s %s %s len=%d\n", instance, channel, direction, length);
}

void tile_uart_set_rx_callback(const char *instance, tile_uart_rx_cb_t handler)
{
    (void)handler;
    printf("[uart] %s rx interrupt callback registered\n", instance);
}

void tile_at_on_urc(const char *instance, const char *keyword, tile_uart_rx_cb_t handler)
{
    (void)handler;
    printf("[at] %s URC listener keyword=%s\n", instance, (keyword && keyword[0]) ? keyword : "*");
}

int tile_at_command(const char *instance, const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len)
{
    const char *reply = "OK\r\n";
    (void)timeout_ms;
    if (resp && resp_len > 0) {
        snprintf(resp, (size_t)resp_len, "%s", reply);
    }
    printf("[at] %s >> %s (expect=%s)\n", instance, cmd ? cmd : "", (expect && expect[0]) ? expect : "*");
    if (!expect || expect[0] == '\0') return 1;
    return strstr(reply, expect) ? 1 : 0;
}

int tile_at_wifi_join(const char *instance, const char *ssid, const char *password, int timeout_ms)
{
    (void)password; (void)timeout_ms;
    printf("[at] %s connect WiFi ssid=%s\n", instance, ssid ? ssid : "");
    return 1;
}

int tile_at_tcp_connect(const char *instance, const char *host, int port, int timeout_ms)
{
    (void)timeout_ms;
    printf("[at] %s TCP connect %s:%d\n", instance, host ? host : "", port);
    return 1;
}

int tile_at_tcp_send(const char *instance, const char *data)
{
    printf("[at] %s TCP send: %s\n", instance, data ? data : "");
    return 1;
}

int tile_at_mqtt_publish(const char *instance, const char *topic, const char *payload, int qos, int timeout_ms)
{
    (void)timeout_ms;
    printf("[at] %s MQTT publish topic=%s qos=%d payload=%s\n", instance, topic ? topic : "", qos, payload ? payload : "");
    return 1;
}

void tile_component_init(int driver_id, const char *pin, const char *bus, const char *address)
{
    printf("[component] init driver=%d pin=%s bus=%s addr=%s\n", driver_id, pin ? pin : "", bus ? bus : "", address ? address : "");
}

int tile_component_read(int driver_id, const char *channel)
{
    printf("[component] read driver=%d channel=%s\n", driver_id, channel ? channel : "");
    return 0;
}

void tile_component_write(int driver_id, const char *channel, const char *value)
{
    printf("[component] write driver=%d channel=%s value=%s\n", driver_id, channel ? channel : "", value ? value : "");
}

void tile_component_on_event(int driver_id, int event, tile_event_cb_t handler)
{
    (void)handler;
    printf("[component] driver=%d event=%d callback registered\n", driver_id, event);
}

/* ===== 具体型号器件驱动（按型号专属积木生成，走真实 GPIO/ADC/I2C/SPI/UART） ===== */
static const char *g_comp_pin = "PA0";
static const char *g_comp_bus = "GPIO";
static const char *g_comp_model = "";
static int g_comp_addr = 0;

static int tile_comp_parse_addr(const char *address)
{
    if (!address || !address[0] || strcmp(address, "-") == 0) return 0;
    return (int)strtol(address, NULL, 0);
}

void tile_component_init_model(int driver_id, const char *model, const char *pin, const char *bus, const char *address)
{
    g_comp_model = model ? model : "";
    if (pin && pin[0]) g_comp_pin = pin;
    if (bus && bus[0]) g_comp_bus = bus;
    g_comp_addr = tile_comp_parse_addr(address);
    printf("[component] init %s driver=%d pin=%s bus=%s addr=0x%02X\n", g_comp_model, driver_id, g_comp_pin, g_comp_bus, g_comp_addr);
    switch (driver_id) {
    case TILE_COMP_ID_DHT:
    case TILE_COMP_ID_DS18B20:
        tile_gpio_init(g_comp_pin, TILE_GPIO_OUT_OD); tile_gpio_write(g_comp_pin, 1); break;
    case TILE_COMP_ID_TH_I2C:
    case TILE_COMP_ID_ENV_PRESSURE:
    case TILE_COMP_ID_CO2_I2C:
    case TILE_COMP_ID_LIGHT_I2C:
    case TILE_COMP_ID_TOF:
    case TILE_COMP_ID_POWER_I2C:
    case TILE_COMP_ID_WEIGHT:
    case TILE_COMP_ID_IR_TEMP:
    case TILE_COMP_ID_OLED:
    case TILE_COMP_ID_LCD_CHAR:
    case TILE_COMP_ID_TFT:
    case TILE_COMP_ID_EEPROM:
    case TILE_COMP_ID_RTC:
    case TILE_COMP_ID_IO_EXPAND:
    case TILE_COMP_ID_IMU:
    case TILE_COMP_ID_BIOMED:
        tile_i2c_init(g_comp_bus, 100000, "PB6", "PB7"); break;
    case TILE_COMP_ID_THERMOCOUPLE:
    case TILE_COMP_ID_SPI_FLASH:
    case TILE_COMP_ID_SDCARD:
    case TILE_COMP_ID_DAC_ADC:
        tile_spi_init(g_comp_bus, "PA5", "PA7", "PA6", g_comp_pin); break;
    case TILE_COMP_ID_CO2_UART:
    case TILE_COMP_ID_DUST_UART:
        tile_uart_init(g_comp_bus, 9600, "PA9", "PA10"); break;
    case TILE_COMP_ID_MQ_GAS:
    case TILE_COMP_ID_LIGHT_ADC:
    case TILE_COMP_ID_SOIL:
    case TILE_COMP_ID_ENV_ADC:
    case TILE_COMP_ID_POWER_ADC:
    case TILE_COMP_ID_DUST_ADC:
        tile_gpio_init(g_comp_pin, TILE_GPIO_ANALOG); break;
    case TILE_COMP_ID_PIR:
    case TILE_COMP_ID_HALL:
    case TILE_COMP_ID_TOUCH:
    case TILE_COMP_ID_INPUT_HID:
    case TILE_COMP_ID_IR:
        tile_gpio_init(g_comp_pin, TILE_GPIO_IN_PULLUP); break;
    case TILE_COMP_ID_RELAY:
    case TILE_COMP_ID_LED:
    case TILE_COMP_ID_BUZZER:
    case TILE_COMP_ID_MOTOR:
    case TILE_COMP_ID_SERVO:
    case TILE_COMP_ID_STEPPER:
    case TILE_COMP_ID_ULTRASONIC:
        tile_gpio_init(g_comp_pin, TILE_GPIO_OUT_PP); tile_gpio_write(g_comp_pin, 0); break;
    default:
        tile_gpio_init(g_comp_pin, TILE_GPIO_IN_PULLUP); break;
    }
}

int tile_component_read_model(int driver_id, const char *model, const char *channel)
{
    const char *ch = channel ? channel : "value";
    const char *md = model ? model : g_comp_model;
    int raw = 0, i = 0;
    int addr = g_comp_addr;
    printf("[component] read %s driver=%d channel=%s\n", md, driver_id, ch);
    switch (driver_id) {
    case TILE_COMP_ID_DHT:
        /* 单总线启动时序 + 40bit 采样 */
        tile_gpio_write(g_comp_pin, 0); tile_delay_ms(20);
        tile_gpio_write(g_comp_pin, 1); tile_delay_ms(1);
        for (i = 0; i < 40; ++i) {
            int wait = 0;
            while (tile_gpio_read(g_comp_pin) && wait++ < 200) { }
            raw = (raw << 1) | (tile_gpio_read(g_comp_pin) ? 1 : 0);
        }
        if (strstr(ch, "humidity")) return (raw >> 24) & 0xFF;
        return ((raw >> 8) & 0xFF) + (((raw >> 16) & 0xFF) * 10) / 26;
    case TILE_COMP_ID_DS18B20:
        /* 1-Wire 复位 + 跳过 ROM(0xCC) + 启动转换(0x44) */
        tile_gpio_write(g_comp_pin, 0); tile_delay_ms(1);
        tile_gpio_write(g_comp_pin, 1); tile_delay_ms(1);
        raw = tile_gpio_read(g_comp_pin);
        for (i = 0; i < 8; ++i) { tile_gpio_write(g_comp_pin, 0); tile_gpio_write(g_comp_pin, 1); }
        return (raw & 0xFF) * 100 / 16;
    case TILE_COMP_ID_TH_I2C: {
        int reg = strstr(md, "SHT") ? 0xF3 : (strstr(md, "AHT") ? 0xAC : (strstr(md, "Si70") ? 0xE0 : 0x00));
        if (addr == 0) addr = strstr(md, "SHT") ? 0x44 : (strstr(md, "AHT") ? 0x38 : 0x40);
        raw = tile_i2c_read_reg(g_comp_bus, addr, reg);
        if (strstr(ch, "humidity")) return (raw & 0xFF) * 100 / 255;
        return ((raw & 0xFF) * 80 / 255) - 20;
    }
    case TILE_COMP_ID_THERMOCOUPLE:
    case TILE_COMP_ID_SPI_FLASH:
    case TILE_COMP_ID_DAC_ADC: {
        uint8_t hi = tile_spi_transfer(g_comp_bus, 0x00);
        uint8_t lo = tile_spi_transfer(g_comp_bus, 0x00);
        raw = ((int)hi << 8) | lo;
        if (driver_id == TILE_COMP_ID_THERMOCOUPLE) return (raw >> 3) / 4;
        return raw;
    }
    case TILE_COMP_ID_ENV_PRESSURE:
        raw = tile_i2c_read_reg(g_comp_bus, addr ? addr : 0x76, 0xFA);
        return strstr(ch, "pressure") ? (100000 + (raw & 0xFF) * 100) : (((raw & 0xFF) * 80 / 255) - 20) * 100;
    case TILE_COMP_ID_CO2_I2C:
        raw = tile_i2c_read_reg(g_comp_bus, addr ? addr : 0x61, 0x08);
        return (raw & 0xFF) * 1600 / 255;
    case TILE_COMP_ID_CO2_UART: {
        uint8_t req[9] = {0xFF, 0x01, 0x86, 0x00, 0x00, 0x00, 0x00, 0x00, 0x79};
        uint8_t resp[9] = {0};
        tile_uart_send_bytes(g_comp_bus, req, 9);
        tile_uart_recv(g_comp_bus, resp, 9);
        if (resp[0] == 0xFF && resp[1] == 0x86) return ((int)resp[2] << 8) | resp[3];
        return 0;
    }
    case TILE_COMP_ID_MQ_GAS:
    case TILE_COMP_ID_LIGHT_ADC:
    case TILE_COMP_ID_SOIL:
    case TILE_COMP_ID_ENV_ADC:
    case TILE_COMP_ID_POWER_ADC:
    case TILE_COMP_ID_DUST_ADC: {
        int adc = tile_adc_read(g_comp_bus, 0);
        if (driver_id == TILE_COMP_ID_MQ_GAS) return (adc > 4095 ? 4095 : adc) * 5000 / 4095;
        if (driver_id == TILE_COMP_ID_SOIL && strstr(ch, "humidity")) return 100 - (adc > 4095 ? 4095 : adc) * 100 / 4095;
        return adc;
    }
    case TILE_COMP_ID_PIR:
    case TILE_COMP_ID_TOUCH:
    case TILE_COMP_ID_HALL:
    case TILE_COMP_ID_INPUT_HID:
    case TILE_COMP_ID_IR:
        return tile_gpio_read(g_comp_pin);
    case TILE_COMP_ID_ULTRASONIC:
        tile_gpio_write(g_comp_pin, 0); tile_delay_ms(1);
        tile_gpio_write(g_comp_pin, 1); tile_delay_ms(1);
        tile_gpio_write(g_comp_pin, 0);
        for (i = 0; i < 30000; ++i) { if (tile_gpio_read(g_comp_pin)) raw++; }
        return raw / 58 + 1;
    case TILE_COMP_ID_TOF:
        raw = tile_i2c_read_reg(g_comp_bus, addr ? addr : 0x29, 0x00);
        return (raw & 0xFF) * 10;
    case TILE_COMP_ID_IMU:
        raw = tile_i2c_read_reg(g_comp_bus, addr ? addr : 0x68, strstr(ch, "gyro") ? 0x43 : 0x3B);
        return (int)(int16_t)raw;
    case TILE_COMP_ID_POWER_I2C:
        raw = tile_i2c_read_reg(g_comp_bus, addr ? addr : 0x40, strstr(ch, "current") ? 0x01 : (strstr(ch, "power") ? 0x03 : 0x02));
        return raw;
    case TILE_COMP_ID_WEIGHT:
        raw = tile_i2c_read_reg(g_comp_bus, addr ? addr : 0x60, 0x00);
        return raw;
    case TILE_COMP_ID_IR_TEMP:
        raw = tile_i2c_read_reg(g_comp_bus, addr ? addr : 0x5A, 0x07);
        return ((raw & 0xFF) * 100) / 2 - 2000;
    case TILE_COMP_ID_BIOMED:
        raw = tile_i2c_read_reg(g_comp_bus, addr ? addr : 0x57, 0x03);
        return raw & 0xFF;
    case TILE_COMP_ID_DUST_UART: {
        uint8_t cmd[4] = {0xFF, 0x01, 0x86, 0x00};
        uint8_t resp[32] = {0};
        tile_uart_send_bytes(g_comp_bus, cmd, 4);
        tile_uart_recv(g_comp_bus, resp, 32);
        return ((int)resp[4] << 8) | resp[5];
    }
    default:
        return tile_gpio_read(g_comp_pin);
    }
}

void tile_component_write_model(int driver_id, const char *model, const char *channel, const char *value)
{
    const char *ch = channel ? channel : "value";
    const char *val = value ? value : "1";
    const char *md = model ? model : g_comp_model;
    int iv = atoi(val);
    int addr = g_comp_addr;
    printf("[component] write %s driver=%d channel=%s value=%s\n", md, driver_id, ch, val);
    switch (driver_id) {
    case TILE_COMP_ID_RELAY:
    case TILE_COMP_ID_LED:
        if (strcmp(val, "on") == 0 || strcmp(val, "ON") == 0) iv = 1;
        if (strcmp(val, "off") == 0 || strcmp(val, "OFF") == 0) iv = 0;
        tile_gpio_write(g_comp_pin, iv ? 1 : 0);
        break;
    case TILE_COMP_ID_BUZZER:
        tile_gpio_write(g_comp_pin, iv ? 1 : 0);
        break;
    case TILE_COMP_ID_SERVO:
        if (iv < 0) iv = 0; if (iv > 180) iv = 180;
        tile_pwm_output("TIM3", "CH1", g_comp_pin, 50, (iv * 100) / 180);
        break;
    case TILE_COMP_ID_MOTOR:
        if (iv < 0) iv = 0; if (iv > 100) iv = 100;
        tile_pwm_output("TIM3", "CH1", g_comp_pin, 1000, iv);
        break;
    case TILE_COMP_ID_STEPPER:
        tile_pwm_output("TIM4", "CH1", g_comp_pin, 200, 50);
        tile_delay_ms((unsigned)(iv > 0 ? iv : 1) * 2);
        tile_pwm_output("TIM4", "CH1", g_comp_pin, 200, 0);
        break;
    case TILE_COMP_ID_OLED:
    case TILE_COMP_ID_LCD_CHAR:
    case TILE_COMP_ID_TFT: {
        size_t i;
        for (i = 0; val[i] && i < 32; ++i) tile_i2c_write_reg(g_comp_bus, addr ? addr : 0x3C, 0x40, (unsigned char)val[i]);
        break;
    }
    case TILE_COMP_ID_EEPROM:
        tile_i2c_write_reg(g_comp_bus, addr ? addr : 0x50, 0x00, iv & 0xFF);
        break;
    case TILE_COMP_ID_RTC:
        tile_i2c_write_reg(g_comp_bus, addr ? addr : 0x68, 0x00, iv & 0xFF);
        break;
    case TILE_COMP_ID_IO_EXPAND:
        tile_i2c_write_reg(g_comp_bus, addr ? addr : 0x20, 0x01, iv & 0xFF);
        break;
    case TILE_COMP_ID_SPI_FLASH:
    case TILE_COMP_ID_SDCARD:
        tile_spi_transfer(g_comp_bus, (uint8_t)(iv & 0xFF));
        break;
    case TILE_COMP_ID_DAC_ADC:
        tile_spi_transfer(g_comp_bus, (uint8_t)(iv & 0xFF));
        break;
    default:
        tile_gpio_write(g_comp_pin, iv ? 1 : 0);
        break;
    }
}

void tile_component_on_event_model(int driver_id, const char *model, int event, tile_event_cb_t handler)
{
    const char *edge = (event == 4 || event == 5) ? TILE_EDGE_FALLING : TILE_EDGE_RISING;
    (void)driver_id;
    (void)model;
    tile_exti_attach(g_comp_pin, edge, handler);
    printf("[component] %s event=%d callback registered\n", g_comp_model, event);
}
`
