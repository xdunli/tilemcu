//go:build !js || codegen_worker

package app

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func GenerateProject(p *Project) *GeneratedProject {
	return generateProjectInternal(p, false)
}

// generateProjectInternal is GenerateProject with an escape hatch for SDK
// targets that replace the portable host-simulation platform with their own
// BSP. Pruning the large portable platform template is expensive and its
// output is discarded in those real-SDK paths.
func generateProjectInternal(p *Project, skipHostPlatform bool) *GeneratedProject {
	proj := p.DeepCopy()
	// Legacy full-peripheral projects add lorawan.* blocks with the newer Ra-08
	// block default while initializing a different SPI LoRa module (e.g. Ra-01).
	// Inherit that initialized module for lorawan.* blocks whose module param was
	// never explicitly set by the user (empty string), matching the lora.* branch behaviour.
	lorawanInitModule := ""
	for _, r := range proj.Routines {
		for _, b := range r.Blocks {
			if blockBaseType(b.Type) == "module.init" {
				if m := ModuleByName(b.Params["module"]); m != nil && m.Category == "lora" {
					lorawanInitModule = m.Name
					break
				}
			}
		}
		if lorawanInitModule != "" {
			break
		}
	}
	if lorawanInitModule != "" {
		for _, r := range proj.Routines {
			for _, b := range r.Blocks {
				if strings.HasPrefix(blockBaseType(b.Type), "lorawan"+".") {
					if strings.TrimSpace(b.Params["module"]) == "" {
						b.Params["module"] = lorawanInitModule
					}
				}
			}
		}
	}
	proj.NormalizeForChip()
	proj.EnsureSettings()
	g := &genCtx{
		proj:                     proj,
		warnSet:                  map[string]bool{},
		varSet:                   map[string]bool{},
		arrays:                   map[string][]string{},
		bufferSet:                map[string]bool{},
		bufferSizes:              map[string]int{},
		usedModules:              map[string]bool{},
		funcEmitted:              map[string]bool{},
		isrBodies:                map[string]string{},
		isrSigs:                  map[string]string{},
		reached:                  map[string]bool{},
		routineNames:             map[string]string{},
		includeSet:               map[string]bool{},
		macroMap:                 map[string]string{},
		definedElsewhere:         map[string]bool{},
		blockInstances:           map[string]string{},
		modelDefaultInstance:     map[string]string{},
		componentSlots:           map[string]int{},
		componentDefaultInstance: map[string]string{},
		componentModelDefault:    map[string]string{},
		componentInitCount:       map[string]int{},
		moduleInitCount:          map[string]int{},
		varTypes:                 map[string]string{},
		varInits:                 map[string]string{},
	}
	st := BuildSymbolTable(proj)
	for name := range st.DefinedInBusiness {
		g.definedElsewhere[name] = true
	}
	g.prepareLoRaInstances()
	g.collect()
	for _, r := range proj.Routines {
		for _, b := range r.Blocks {
			if b.Disabled {
				continue
			}
			if msg := oled8x8ChineseWarning(b); msg != "" {
				g.warn(fmt.Sprintf("OLED 字库提示（%s）：%s", BlockLabel(b, proj), msg))
			}
		}
	}
	g.collectOLEDImages(proj)
	mainSrc := g.generate()
	cleanMain, mainSpans := stripTileMarkers(mainSrc, "Core/Src/main.c")
	cleanBlocks, blockSpans := stripTileMarkers(g.blocksSource(), "Core/Src/blocks.c")
	files := g.files
	files = append(files,
		GeneratedFile{Path: "Core/Inc/tile_hal.h", Content: lazyChunkString(lazyAssetKindCodegenTemplates, "tileHalHeader")},
		GeneratedFile{Path: "Core/Inc/tile_model_ids.h", Content: g.modelIDsHeader()},
		GeneratedFile{Path: "Core/Inc/board_pins.h", Content: g.boardPinsHeader()},
		GeneratedFile{Path: "Core/Inc/tile_app_config.h", Content: g.appConfigHeader()},
		GeneratedFile{Path: "Core/Inc/blocks.h", Content: g.blocksHeader()},
		GeneratedFile{Path: "Core/Src/main.c", Content: cleanMain},
		GeneratedFile{Path: "Core/Src/blocks.c", Content: cleanBlocks},
	)
	if !skipHostPlatform {
		files = append(files, GeneratedFile{Path: "Core/Src/tile_platform.c", Content: pruneTilePlatformForProject(lazyChunkString(lazyAssetKindCodegenTemplates, "tilePlatformSource"), proj) + atHTTPHostRuntimeSuffix(g)})
	}
	files = append(files,
		GeneratedFile{Path: "blocks_schema.json", Content: BlocksSchemaJSON()},
		GeneratedFile{Path: "README.md", Content: g.readme()},
	)
	if g.usesKey {
		files = append(files, GeneratedFile{Path: "Core/Src/tile_key.c", Content: lazyChunkString(lazyAssetKindCodegenTemplates, "tileKeyRuntimeSource")})
	}
	if g.usesBLDC {
		files = append(files,
			GeneratedFile{Path: "Core/Inc/tile_bldc.h", Content: lazyChunkString(lazyAssetKindCodegenTemplates, "bldcHeaderSource")},
			GeneratedFile{Path: "Core/Src/tile_bldc.c", Content: lazyChunkString(lazyAssetKindCodegenTemplates, "bldcRuntimeSource")},
		)
	}
	if g.usesLocker {
		files = append(files,
			GeneratedFile{Path: "Core/Inc/tile_locker.h", Content: lazyChunkString(lazyAssetKindCodegenTemplates, "tileLockerHeader")},
			GeneratedFile{Path: "Core/Src/tile_locker.c", Content: lazyChunkString(lazyAssetKindCodegenTemplates, "tileLockerSource")},
		)
	}
	if g.usesVision {
		files = append(files, GeneratedFile{Path: "Core/Src/tile_vision.c", Content: lazyChunkString(lazyAssetKindCodegenTemplates, "tileVisionRuntimeSource")})
	}
	if g.usesTDS {
		files = append(files, GeneratedFile{Path: "Core/Src/tile_tds.c", Content: lazyChunkString(lazyAssetKindCodegenTemplates, "tileTDSRuntimeSource")})
	}
	if g.usesTJC {
		files = append(files, GeneratedFile{Path: "Core/Src/tile_tjc.c", Content: lazyChunkString(lazyAssetKindCodegenTemplates, "tileTJCRuntimeSource")})
	}
	if g.usesRF24Link {
		files = append(files, GeneratedFile{Path: "Core/Src/tile_rf24.c", Content: lazyChunkString(lazyAssetKindCodegenTemplates, "tileRF24LinkRuntimeSource")})
	}
	if g.usesESP8266Net {
		files = append(files,
			GeneratedFile{Path: "Core/Inc/tile_esp8266_port.h", Content: esp8266PortHeaderSource},
		)
		if !projectIsESP8266Chip(proj) {
			// Only the Arduino ESP8266 export provides the real WiFi
			// implementation; all other targets keep portable stubs.
			files = append(files, GeneratedFile{Path: "Core/Src/tile_esp8266_port.c", Content: esp8266PortStubSource})
		}
	}
	if g.usesOLED {
		files = append(files, oledGeneratedFilesWithSlots(proj, g.oledSlotCount())...)
	}
	if len(g.oledImages) > 0 {
		files = append(files, g.oledImageGeneratedFiles()...)
	}
	if g.usesLoRaMulti {
		files = append(files, GeneratedFile{Path: "Core/Inc/tilemcu_lora_multi.h", Content: loraMultiDriverHeaderSource()})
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
	if chip := ChipByName(proj.Chip); chip != nil && (chipIs8051(chip.Core) || strings.Contains(strings.ToUpper(chip.Name), "STC") || strings.Contains(strings.ToUpper(chip.Name), "8051")) {
		files = adaptGeneratedForC51(proj, files)
	}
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

// lorawanNeedsSinglePrefix guards SPI LoRa modules that only ship their
// LoRaWAN API in the per-model driver header (drivers/<slug>_driver.h) and not
// in the shared tilemcu_lora_multi.h runtime. When such a model is used more
// than once, the LoRaWAN blocks still emit <prefix>_LoRaWAN* calls so the
// generated C stays compilable and backwards compatible; multi-instance
// tilemcu_lora_* dispatch remains active for modules that support it.
func lorawanNeedsSinglePrefix(m *ModuleSpec) bool {
	if m == nil || !isSPILoRaModule(m) {
		return false
	}
	return m.Profile == "sx127x" || m.Profile == "sx126x"
}

// moduleWorkFreqMHz returns the user-entered work_freq (MHz) for the module.init
// block that initializes the named module, or 0 when none was supplied. It lets
// a gap module with no catalog frequency drive LoRaConfig's freq_mhz argument
// without changing the driver header choice.
func (g *genCtx) moduleWorkFreqMHz(moduleName string) float64 {
	if g == nil || g.proj == nil {
		return 0
	}
	for _, r := range g.proj.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || blockBaseType(b.Type) != "module.init" {
				continue
			}
			if !strings.EqualFold(strings.TrimSpace(b.Params["module"]), strings.TrimSpace(moduleName)) {
				continue
			}
			if mhz := parseModuleFreqMHz(b.Params["work_freq"]); mhz > 0 {
				return mhz
			}
		}
	}
	return 0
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
	if name != "" {
		if !g.varSet[name] {
			g.varSet[name] = true
			g.vars = append(g.vars, name)
		}
		if g.varTypes == nil {
			g.varTypes = map[string]string{}
		}
		if g.varTypes[name] == "" {
			g.varTypes[name] = "int"
		}
	}
	return name
}

// addVarTyped declares a variable with an explicit C type and initializer.
// Called for project-level user variables and var.define blocks; plain addVar
// keeps the earlier declared type instead of overriding it.
func (g *genCtx) addVarTyped(raw, typ, init string) string {
	name := g.addVar(raw)
	if name == "" {
		return ""
	}
	typ = normalizeVarType(typ)
	init = normalizeVarInit(typ, init)
	if g.varTypes == nil {
		g.varTypes = map[string]string{}
	}
	if g.varInits == nil {
		g.varInits = map[string]string{}
	}
	g.varTypes[name] = typ
	g.varInits[name] = init
	return name
}

func (g *genCtx) varCType(name string) string {
	if g.varTypes != nil {
		if t := g.varTypes[name]; t != "" {
			return t
		}
	}
	return "int"
}

func (g *genCtx) varCInit(name string) string {
	if g.varInits != nil {
		if v, ok := g.varInits[name]; ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	if g.varCType(name) == "bool" {
		return "false"
	}
	return "0"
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

// addBufferSized declares a named char buffer with a custom capacity. Existing
// callers keep the default 256-byte buffer; HTTP responses request more room.
func (g *genCtx) addBufferSized(raw string, size int) string {
	name := g.addBuffer(raw)
	if name != "" && size > 0 {
		if g.bufferSizes == nil {
			g.bufferSizes = map[string]int{}
		}
		if size > g.bufferSizes[name] {
			g.bufferSizes[name] = size
		}
	}
	return name
}

func (g *genCtx) bufferSize(name string) int {
	if g.bufferSizes != nil {
		if n := g.bufferSizes[name]; n > 0 {
			return n
		}
	}
	return 256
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
	// Project-level user variables are declared before any block variables so
	// every block that references them by name shares the same typed storage.
	for _, v := range g.proj.Variables {
		g.addVarTyped(v.Name, v.Type, v.Init)
	}
	for _, r := range g.proj.Routines {
		for _, rawBlock := range r.Blocks {
			b := expandModelBlock(rawBlock)
			switch blockBaseType(b.Type) {
			case "var.define":
				name := g.addVarTyped(b.Params["name"], b.Params["type"], b.Params["init"])
				if name != "" {
					g.userVarOrder = append(g.userVarOrder, name)
				}
			case "var.array":
				name := cVarName(b.Params["name"])
				if vals, ok := parseCArrayValues(b.Params["values"]); ok {
					if _, exists := g.arrays[name]; !exists {
						g.arrayOrder = append(g.arrayOrder, name)
					}
					g.arrays[name] = vals
				}
			case "flow.set", "flow.add", "bit.op", "math.op", "math.clamp", "math.map":
				if strings.TrimSpace(b.Params["variable"]) != "" {
					g.addVar(b.Params["variable"])
				}
			case "time.millis":
				g.addVar(b.Params["variable"])
			case "string.op":
				if strings.HasPrefix(b.Params["op"], "strlen") {
					g.addVar(b.Params["variable"])
				}
			case "vision.range_parse":
				g.addVar(b.Params["distance_var"])
				g.addVar(b.Params["width_var"])
				g.addVar(b.Params["height_var"])
				g.addVar(b.Params["valid_var"])
			case "tds.dual_poll":
				g.addVar(b.Params["tds1_var"])
				g.addVar(b.Params["tds2_var"])
				g.addVar(b.Params["temp1_var"])
				g.addVar(b.Params["temp2_var"])
				g.addVar(b.Params["valid_var"])
			case "gpio.read", "adc.read", "uart.recv", "i2c.read", "spi.transfer", "module.recv", "uwb.range",
				"lorawan.join", "lorawan.send", "lorawan.recv", "at.wifi_join", "at.tcp_connect", "at.tcp_send",
				"at.mqtt_publish", "component.read", "scope.metric", "power.metric", "key.read", "key.combo", "keypad.read":
				if b.Type == "module.recv" {
					if m := ModuleByName(b.Params["module"]); m != nil && m.Profile == "none" {
						break
					}
				}
				g.addVar(b.Params["variable"])
				if b.Type == "module.recv" && strings.TrimSpace(b.Params["data_var"]) != "" {
					g.addBuffer(b.Params["data_var"])
				}
			case "lora.read_signal":
				g.addVar(b.Params["rssi_var"])
				g.addVar(b.Params["snr_var"])
			case "lora.cad":
				g.addVar(b.Params["result_var"])
			case "at.command":
				g.addVar(b.Params["variable"])
				if strings.TrimSpace(b.Params["response"]) != "" {
					g.addBuffer(b.Params["response"])
				}
			case "at.http_request":
				g.addVar(b.Params["variable"])
			case "at.http_poll":
				g.addVar(b.Params["variable"])
				g.addBufferSized(firstNonEmpty(b.Params["response"], "http_resp"), 512)
			case "esp8266.wifi_connect", "esp8266.tcp_connect", "esp8266.tcp_send", "esp8266.udp_send", "esp8266.mqtt_publish":
				g.addVar(b.Params["variable"])
				g.usesESP8266Net = true
			case "esp8266.http_request":
				g.addVar(b.Params["variable"])
				g.addBufferSized(firstNonEmpty(b.Params["save_to"], "http_resp"), 1024)
				g.usesESP8266Net = true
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
			switch blockBaseType(b.Type) {
			case "fuzzy_pid.step", "pid.step":
				g.usesControlRuntime = true
				g.addVar(fuzzyPIDOutputVar(b))
			case "bldc.init", "bldc.hall_read", "bldc.encoder_init", "bldc.encoder_read",
				"bldc.sixstep_hall", "bldc.sixstep_sensorless", "bldc.sixstep_openloop",
				"bldc.sine_run", "bldc.esc_throttle", "bldc.align", "bldc.stop",
				"bldc.foc_config", "bldc.foc_calibrate", "bldc.foc_pid", "bldc.foc_align",
				"bldc.foc_sensorless_tune", "bldc.hfi_step", "bldc.foc_run":
				g.usesBLDC = true
				g.collectBLDCBlock(b)
			case "relay.hysteresis", "stepper.move":
				g.usesControlRuntime = true
			case "key.init", "key.scan", "key.read", "key.combo", "keypad.init", "keypad.scan", "keypad.read":
				g.usesKey = true
			case "locker.step":
				g.usesLocker = true
				g.addVar(b.Params["state_var"])
			case "vision.range_parse":
				g.usesVision = true
			case "tds.dual_poll":
				g.usesTDS = true
			case "tjc.text", "tjc.num", "tjc.pic", "tjc.command":
				g.usesTJC = true
			case "rf24.link_init", "rf24.link_send", "rf24.link_poll", "rf24.link_read":
				g.usesRF24Link = true
			}
			if b.Type == "at.http_request" || b.Type == "at.http_poll" {
				g.usesATHTTP = true
			}
			g.collectWirelessMeshBlock(b)
			if b.Type == "oled.init" || b.Type == "oled.clear" || b.Type == "oled.invert" || b.Type == "oled.power" || b.Type == "oled.contrast" || b.Type == "oled.show" || b.Type == "oled.image" ||
				b.Type == "oled.font_ascii" || b.Type == "oled.font_chars" || b.Type == "oled.font_pixel" || b.Type == "scope.plot_oled" {
				g.usesOLED = true
			}
			if strings.HasPrefix(b.Type, "component.") && ComponentIDFromChoice(b.Params["component"]) == "oled" {
				g.usesOLED = true
			}
			if strings.HasPrefix(b.Type, "module.") || strings.HasPrefix(b.Type, "lora.") || strings.HasPrefix(b.Type, "lorawan.") || strings.HasPrefix(b.Type, "gateway.") || b.Type == "uwb.range" {
				if m := ModuleByName(b.Params["module"]); m != nil {
					// Profile=none 模组无主机侧驱动：不产出驱动头，也不生成调用。
					if m.Profile != "none" {
						g.usedModules[m.Name] = true
					}
				} else {
					g.warn("无线模块参数无效：" + b.Params["module"])
				}
			}
			// Native C blocks can call generated driver helpers directly. Detect
			// the TileMCU_<slug>_ prefix so the matching driver header is emitted
			// even without a dedicated wireless block in the routine.
			if b.Type == "code.custom" || b.Type == "code.raw" || b.Type == "code.global" || b.Type == "code.function" {
				native := b.Params["code"] + "\n" + b.Params["signature"] + "\n" + b.Params["source"]
				for _, m := range ListModules() {
					if strings.Contains(native, ModulePrefix(m)+"_") {
						g.usedModules[m.Name] = true
					}
				}
			}
		}
	}
}

func (g *genCtx) modelIDsHeader() string {
	var b strings.Builder
	b.WriteString("/* 器件族驱动 ID */\n")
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
	b.WriteString("/* 工程配置头 */\n")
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
	if g.usesWiFiMesh {
		b.WriteString("\n/* 启用 ESP-WIFI-MESH 运行时 */\n#define TILE_USES_WIFI_MESH 1\n")
	}
	if g.usesBLEMesh {
		b.WriteString("\n/* 启用 ESP-BLE-MESH 运行时 */\n#define TILE_USES_BLE_MESH 1\n")
	}
	if g.usesESP8266Net {
		b.WriteString("\n/* 启用 ESP8266 原生网络运行时（Arduino WiFi / esp8266.* 块，非 AT 层） */\n#define TILE_USES_ESP8266_NET 1\n")
	}
	if mode := g.ds18b20OneWireMode(); mode != "" {
		b.WriteString("\n/* DS18B20 1-Wire 总线模式 */\n")
		switch {
		case strings.Contains(mode, "推挽"):
			b.WriteString("#define TILE_DS18B20_PP_MODE 1\n#define TILE_DS18B20_OD_PULLUP 1\n")
		case strings.Contains(mode, "外置"):
			b.WriteString("#define TILE_DS18B20_PP_MODE 0\n#define TILE_DS18B20_OD_PULLUP 0\n")
		default:
			b.WriteString("#define TILE_DS18B20_PP_MODE 0\n#define TILE_DS18B20_OD_PULLUP 1\n")
		}
	}
	b.WriteString("\n#endif /* TILE_APP_CONFIG_H */\n")
	return b.String()
}

// ds18b20OneWireMode returns the selected DS18B20 bus mode from any component
// block so app config can emit compile-time defaults for the STM32 driver.
func (g *genCtx) ds18b20OneWireMode() string {
	if g == nil || g.proj == nil {
		return ""
	}
	found := false
	for _, r := range g.proj.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Disabled {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(b.Params["component"]), "ds18b20") ||
				strings.Contains(strings.ToUpper(b.Params["model"]), "DS18B20") {
				found = true
				if mode := strings.TrimSpace(b.Params["onewire_mode"]); mode != "" {
					return mode
				}
			}
		}
	}
	if found {
		return "开漏+上拉（默认）"
	}
	return ""
}

func (g *genCtx) boardPinsHeader() string {
	chip := ChipByName(g.proj.Chip)
	if chip == nil {
		chip = ChipByName(DefaultChipName)
	}
	led := chip.DefaultPinFor("led")
	var b strings.Builder
	b.WriteString("/* 板级引脚定义 */\n")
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

// fixExcessArrayInitializers corrects a C array dimension that is smaller than
// its initializer list in user/global C code blocks. Some built-in templates
// embed global C code with a hard-coded row count that does not match the
// glyph table, which triggers GCC's "excess elements in array initializer"
// warning. Only the declared dimension is widened; the original block content
// is left untouched.
// stripCCommentsAndStrings removes string/char literals and C comments so that
// brace counting sees only real initializer syntax.
func stripCCommentsAndStrings(s string) string {
	var b strings.Builder
	inLine, inBlock, inStr, inChar := false, false, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		next := byte(0)
		if i+1 < len(s) {
			next = s[i+1]
		}
		switch {
		case inLine:
			if c == '\n' {
				inLine = false
				b.WriteByte(c)
			}
		case inBlock:
			if c == '*' && next == '/' {
				inBlock = false
				b.WriteByte(' ')
				i++
			}
		case inStr:
			if c == '\\' && next != 0 {
				i++
			} else if c == '"' {
				inStr = false
			}
		case inChar:
			if c == '\\' && next != 0 {
				i++
			} else if c == '\'' {
				inChar = false
			}
		case c == '/' && next == '/':
			inLine = true
			b.WriteByte(' ')
			i++
		case c == '/' && next == '*':
			inBlock = true
			b.WriteByte(' ')
			i++
		case c == '"':
			inStr = true
			b.WriteByte(' ')
		case c == '\'':
			inChar = true
			b.WriteByte(' ')
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func fixExcessArrayInitializers(code string) string {
	lines := strings.Split(code, "\n")
	decl := regexp.MustCompile(`^([^;{}]*?)\[(\d+)\]((?:\[\d+\])*)\s*=\s*\{\s*$`)
	for i, line := range lines {
		m := decl.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[2])
		if err != nil || n <= 0 {
			continue
		}
		depth := 1
		count := 0
		for j := i + 1; j < len(lines); j++ {
			t := stripCCommentsAndStrings(lines[j])
			for k := 0; k < len(t) && depth > 0; k++ {
				switch t[k] {
				case '{':
					if depth == 1 {
						count++
					}
					depth++
				case '}':
					depth--
				}
			}
			if depth <= 0 {
				break
			}
		}
		if count > n {
			lines[i] = m[1] + "[" + strconv.Itoa(count) + "]" + m[3] + " = {"
		}
	}
	return strings.Join(lines, "\n")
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

// uartStringLit returns a C string literal for UART transmission. Most Windows
// serial assistants (SSCOM/XCOM/串口助手) decode received bytes as GBK, so Chinese
// text sent as raw UTF-8 bytes turns into mojibake. Encode UART text as GBK by
// default and emit non-ASCII bytes as 3-digit octal escapes so the C compiler
// emits the exact GBK bytes while the generated source stays valid UTF-8.
func uartStringLit(s, encoding string) string {
	enc := strings.ToUpper(strings.TrimSpace(encoding))
	if strings.Contains(enc, "UTF-8") || strings.Contains(enc, "UTF8") {
		return cStringLit(s)
	}
	raw, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(s))
	if err != nil {
		raw = encodeGBKBestEffort(s)
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, c := range raw {
		switch c {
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
			if c >= 0x20 && c < 0x7f {
				b.WriteByte(c)
			} else {
				// 三位八进制转义不会像 \x 那样吞掉后续十六进制字符。
				fmt.Fprintf(&b, `\%03o`, c)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// decodeUARTEscapes interprets user-typed escape sequences such as \r, \n and
// \t as real control characters. Without this, a user typing \r\n into the
// send-content field would reach uartStringLit as a literal backslash and be
// emitted as "\\r\\n" (printing backslashes instead of a newline).
func decodeUARTEscapes(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 >= len(s) {
			b.WriteByte(c)
			continue
		}
		switch s[i+1] {
		case 'r':
			b.WriteByte('\r')
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case '\\':
			b.WriteByte('\\')
		case '"':
			b.WriteByte('"')
		case '\'':
			b.WriteByte('\'')
		default:
			b.WriteByte(c)
			continue
		}
		i++
	}
	return b.String()
}

// uartSendPayload builds the final text for a uart.send block: decoded text
// plus the endings selected by the \r / \n checkboxes and the optional custom
// tail. A trailing newline already embedded in the text is merged with the
// checkbox choice so migrating legacy blocks or typing \r\n manually never
// sends a doubled line break.
func uartSendPayload(b *Block) string {
	if b == nil {
		return ""
	}
	data := decodeUARTEscapes(b.Params["data"])
	tail := decodeUARTEscapes(b.Params["tail"])
	_, hasCR := b.Params["cr"]
	_, hasLF := b.Params["lf"]
	if !hasCR && !hasLF {
		return data + tail
	}
	cr := parseBoolParam(b.Params["cr"])
	lf := parseBoolParam(b.Params["lf"])
	data, dataCR, dataLF := splitTrailingLineEnding(data)
	if cr || lf {
		if cr {
			data += "\r"
		}
		if lf {
			data += "\n"
		}
	} else if dataCR || dataLF {
		if dataCR {
			data += "\r"
		}
		if dataLF {
			data += "\n"
		}
	}
	return data + tail
}

// uartFormatSpecPositions returns byte offsets of printf-style conversion
// specifiers in s (%% is treated as a literal percent and skipped).
func uartFormatSpecPositions(s string) []int {
	var pos []int
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		if i+1 < len(s) && s[i+1] == '%' {
			i++
			continue
		}
		j := i + 1
		for j < len(s) && strings.ContainsRune("-+#0", rune(s[j])) {
			j++
		}
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j < len(s) && s[j] == '.' {
			j++
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
		}
		for j < len(s) && strings.ContainsRune("hlLzjt", rune(s[j])) {
			j++
		}
		if j < len(s) && strings.ContainsRune("diuoxXfFeEgGaAcspn", rune(s[j])) {
			pos = append(pos, i)
			i = j
		}
	}
	return pos
}

func splitUARTFormatArgs(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// inferUARTFormatArgs finds the variable mentioned just before each format
// specifier, e.g. "rx_len = %d" -> ["rx_len"]. This lets AI-authored blocks
// that embed "%d" in the text still print the actual value.
func (g *genCtx) inferUARTFormatArgs(data string, specs []int) []string {
	re := regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
	matches := re.FindAllStringIndex(data, -1)
	used := map[string]bool{}
	args := make([]string, 0, len(specs))
	for _, sp := range specs {
		pick := ""
		for i := len(matches) - 1; i >= 0; i-- {
			m := matches[i]
			if m[1] > sp {
				continue
			}
			name := data[m[0]:m[1]]
			if name == "" || used[name] {
				continue
			}
			if g.varSet[name] || g.arrays[name] != nil || g.bufferSet[name] || g.definedElsewhere[name] {
				pick = name
				break
			}
		}
		if pick == "" {
			return nil
		}
		used[pick] = true
		args = append(args, pick)
	}
	return args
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

// cNodeExpr accepts either a numeric literal or a project variable/expression
// (for example "node_id") so a copied A/B slave project only changes one
// variable instead of editing every nRF24 block.
func cNodeExpr(s string, def int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return strconv.Itoa(def)
	}
	if n, err := strconv.Atoi(s); err == nil {
		if n < 0 {
			n = 0
		}
		return strconv.Itoa(n)
	}
	return "(int)(" + cExpr(s) + ")"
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
	if alias, ok := componentDriverAliasFor(id); ok {
		id = alias
	}
	for i, c := range ListComponents() {
		if c.ID == id {
			return i + 1
		}
	}
	return 0
}

// componentPinSpec combines the component's configured pins into a single
// comma-separated string understood by the runtime initializer:
//
//	I2C:  "SCL,SDA"
//	UART: "TX,RX"
//	multi-pin actuator: "PIN,PIN2,PIN3"
//
// Single-pin components keep the plain pin string so existing generated output
// and tests stay unchanged.
func componentPinSpec(b *Block, c *ComponentSpec) string {
	if b == nil || c == nil {
		return ""
	}
	p := func(k string) string {
		v := strings.TrimSpace(b.Params[k])
		if v == "-" {
			return ""
		}
		return v
	}
	switch componentPrimaryInterface(*c) {
	case "I2C":
		scl, sda := p("scl"), p("sda")
		if scl == "" {
			scl = firstNonEmpty(c.DefaultPin, "PB6")
		}
		if sda == "" {
			sda = firstNonEmpty(c.DefaultPin2, "PB7")
		}
		return scl + "," + sda
	case "UART":
		bus := p("bus")
		if bus == "" {
			bus = c.DefaultBus
		}
		tx, rx := p("tx"), p("rx")
		dtx, drx := uartPinsForBus(bus)
		if tx == "" {
			tx = dtx
		}
		if rx == "" {
			rx = drx
		}
		return tx + "," + rx
	case "SPI":
		// SPI 器件：pin=CS；若初始化块带了总线的 SCK/MOSI/MISO，一并传给
		// 运行时，让 SPI Flash / 以太网等器件在 SPI2 或非默认引脚上也能
		// 正确初始化，而不是退回硬编码的 PA5/PA7/PA6。
		pin := p("pin")
		if pin == "" {
			pin = c.DefaultPin
		}
		parts := []string{pin}
		for _, k := range []string{"sck", "mosi", "miso"} {
			if v := p(k); v != "" {
				parts = append(parts, v)
			}
		}
		return strings.Join(parts, ",")
	}
	if c.ID == "stepper" {
		pin := p("pin")
		if pin == "" {
			pin = c.DefaultPin
		}
		// 已经带了逗号列表（EDA 导入 / 旧工程 / 批量配置）原样透传，避免被默认引脚覆盖。
		if strings.Contains(pin, ",") {
			return pin
		}
		if stepperModelNeedsFourPins(blockModelName(b)) {
			p2 := firstNonEmpty(p("pin2"), "PA1")
			p3 := firstNonEmpty(p("pin3"), "PA2")
			p4 := firstNonEmpty(p("pin4"), "PA3")
			return strings.Join([]string{pin, p2, p3, p4}, ",")
		}
		// A4988 / TMC / TB6600 等 STEP/DIR 驱动器只需要 STEP 与 DIR 两路。
		return pin + "," + firstNonEmpty(p("pin2"), "PA1")
	}
	pin := p("pin")
	if pin == "" {
		pin = c.DefaultPin
	}
	parts := []string{pin}
	if p2 := firstNonEmpty(p("pin2"), c.DefaultPin2); p2 != "" {
		parts = append(parts, p2)
	}
	if p3 := firstNonEmpty(p("pin3"), c.DefaultPin3); p3 != "" {
		parts = append(parts, p3)
	}
	return strings.Join(parts, ",")
}

// stepperModelNeedsFourPins reports whether the selected stepper model is a
// four-phase / ULN2003-style motor (or a generic stepper that has no STEP/DIR
// driver chip selected). Known STEP/DIR driver modules only take STEP + DIR.
func stepperModelNeedsFourPins(model string) bool {
	u := strings.ToUpper(strings.TrimSpace(model))
	if u == "" {
		return true
	}
	for _, kw := range []string{
		"A4988", "DRV8825", "DRV8880", "DRV8824", "DRV8823", "DRV8811", "DRV8825",
		"TMC2100", "TMC2130", "TMC2208", "TMC2209", "TMC2225", "TMC2226", "TMC2160", "TMC5160", "TMC4671",
		"TB6600", "TB6560", "TB67", "LV8729", "ST820", "DM542", "DM556", "DM860", "EM542", "STEP/DIR",
	} {
		if strings.Contains(u, kw) {
			return false
		}
	}
	return true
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

func emitOLEDPins(out *strings.Builder, pad string, b *Block) {
	if out == nil || b == nil {
		return
	}
	scl := strings.TrimSpace(b.Params["scl"])
	sda := strings.TrimSpace(b.Params["sda"])
	sck := strings.TrimSpace(b.Params["sck"])
	mosi := strings.TrimSpace(b.Params["mosi"])
	miso := strings.TrimSpace(b.Params["miso"])
	cs := strings.TrimSpace(b.Params["cs"])
	if scl == "" && sda == "" && sck == "" && mosi == "" && miso == "" && cs == "" {
		return
	}
	out.WriteString(fmt.Sprintf("%soled_set_pins(%s, %s, %s, %s, %s, %s);\n", pad,
		cStringLit(scl), cStringLit(sda), cStringLit(sck), cStringLit(mosi), cStringLit(miso), cStringLit(cs)))
}

func i2cModeValue(s string) int {
	switch strings.TrimSpace(s) {
	case "硬件 I2C", "硬件I2C", "硬件", "hardware", "hw", "1":
		return 1
	case "软件 I2C", "软件I2C", "软件", "software", "sw", "2":
		return 2
	default:
		return 0
	}
}

func mqAutoZeroEnabled(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on", "是", "开启":
		return true
	}
	return false
}

func emitOLEDInitBlock(out *strings.Builder, pad string, g *genCtx, b *Block) {
	if out == nil || g == nil {
		return
	}
	ib := oledEffectiveInitBlock(b)
	if ib == nil {
		return
	}
	out.WriteString(fmt.Sprintf("%soled_instance_select(%d);\n", pad, g.oledSlotFor(b)))
	iface := strings.TrimSpace(ib.Params["interface"])
	if iface == "" {
		iface = "I2C"
	}
	bus := strings.TrimSpace(ib.Params["bus"])
	if bus == "" {
		if strings.EqualFold(iface, "SPI") {
			bus = "SPI1"
		} else {
			bus = "I2C1"
		}
	}
	addr := strings.TrimSpace(ib.Params["address"])
	if addr == "" || addr == "-" {
		addr = "0x3C"
	}
	width := cIntValue(ib.Params["width"], 128)
	height := cIntValue(ib.Params["height"], 64)
	driver := firstNonEmpty(ib.Params["driver"], oledDriverForModel(ib.Params["model"]))
	emitOLEDPins(out, pad, ib)
	if !strings.EqualFold(iface, "SPI") {
		if mode := i2cModeValue(ib.Params["mode"]); mode > 0 {
			out.WriteString(fmt.Sprintf("%soled_set_i2c_mode(%d);\n", pad, mode))
		}
		if speed := cIntValue(ib.Params["speed"], 0); speed > 0 && speed <= 4000000 {
			out.WriteString(fmt.Sprintf("%soled_set_i2c_speed(%d);\n", pad, speed))
		}
	}
	out.WriteString(fmt.Sprintf("%soled_init(%s, %s, %s, %d, %d, %s);\n", pad,
		cStringLit(iface), cStringLit(bus), cStringLit(addr), width, height, cStringLit(driver)))
}

func (g *genCtx) emitOLEDShow(b *Block, pad string) string {
	rawText := b.Params["text"]
	text := strings.TrimSpace(rawText)
	mode := strings.TrimSpace(b.Params["mode"])
	multiline := oledShowIsMultiline(b)
	line := cIntValue(b.Params["line"], 1)
	if line < 1 {
		line = 1
	}
	col := cIntValue(b.Params["col"], 0)
	if col < 0 {
		col = 0
	}
	center := strings.TrimSpace(b.Params["align"]) == "居中"
	fontH := oledFontHeight(b.Params["font"])
	textCall := func(indent, arg string) string {
		if center {
			return fmt.Sprintf("%soled_show_text_center(%d, %s, %d);\n", indent, line, arg, fontH)
		}
		if col > 0 {
			return fmt.Sprintf("%soled_show_text_col(%d, %d, %s, %d);\n", indent, line, col, arg, fontH)
		}
		return fmt.Sprintf("%soled_show_text(%d, %s, %d);\n", indent, line, arg, fontH)
	}
	if argsStr := strings.TrimSpace(b.Params["args"]); argsStr != "" {
		specs := uartFormatSpecPositions(text)
		if len(specs) > 0 {
			args := splitUARTFormatArgs(argsStr)
			if len(args) == 0 {
				args = g.inferUARTFormatArgs(text, specs)
			}
			if len(args) == len(specs) {
				g.usesSnprintf = true
				newText, newArgs, decls, _, _ := rewriteOneDecimalFloatFormat(text, args)
				if len(decls) > 0 {
					g.usesFloatX10Format = true
				}
				var sb strings.Builder
				sb.WriteString(pad + "{\n")
				sb.WriteString(pad + "    static char fmt_buf[128];\n")
				for _, d := range decls {
					sb.WriteString(pad + "    " + d + "\n")
				}
				sb.WriteString(fmt.Sprintf("%s    snprintf(fmt_buf, sizeof(fmt_buf), %s, %s);\n", pad, cStringLit(newText), strings.Join(newArgs, ", ")))
				sb.WriteString(textCall(pad+"    ", "fmt_buf"))
				sb.WriteString(pad + "}\n")
				return sb.String()
			}
			g.warn("OLED 格式化文本的占位符与参数数量不匹配，已按普通文本显示：" + truncateText(text, 40))
		}
	}
	if mode == "动态文本" {
		if lit, isLiteral := oledDynamicTextLiteral(b); isLiteral {
			return textCall(pad, cStringLit(lit))
		}
		return textCall(pad, fmt.Sprintf("(const char *)(%s)", cExpr(text)))
	}
	isExpr := oledValueIsExpression(text, mode)
	if multiline && mode != "数字" {
		// 多行模式默认按文本原样渲染，保留换行/缩进，不让 % ( ) 等字符误触发表达式。
		isExpr = false
	}
	if isExpr {
		if fontH <= 8 {
			return fmt.Sprintf("%soled_show_number_font(%d, (int)(%s), 8);\n", pad, line, cExpr(text))
		}
		return fmt.Sprintf("%soled_show_number(%d, (int)(%s));\n", pad, line, cExpr(text))
	}
	if multiline {
		lit := oledMultilineLiteralText(rawText)
		return textCall(pad, cStringLit(lit))
	}
	lit, _ := oledLiteralText(text)
	return textCall(pad, cStringLit(lit))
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

	// A disabled block is kept on the canvas for easy re-enabling, but its
	// statement is skipped and the generated chain continues from its normal
	// continuation port. Bodies/branches hanging off non-continuation ports
	// (if true/false, loop body, ISR callback) are muted together with it.
	if b.Disabled {
		bypassPort, hasBypass := disabledBlockBypassPort(b)
		if hasBypass {
			g.markSkippedOutputs(r, blockID, bypassPort)
		}
		out.WriteString(disabledBlockCodeComment(b, g.proj, pad))
		if hasBypass {
			out.WriteString(g.emitFromEdge(r, blockID, bypassPort, indent, path))
		}
		return out.String()
	}

	matchedFirst := true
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
	case "time.millis":
		v := g.addVar(b.Params["variable"])
		if g.varCType(v) == "uint32_t" {
			out.WriteString(fmt.Sprintf("%s%s = tile_millis(); /* 非阻塞毫秒计时 */\n", pad, v))
		} else {
			out.WriteString(fmt.Sprintf("%s%s = (int)tile_millis(); /* 非阻塞毫秒计时 */\n", pad, v))
		}
	case "var.define":
		name := g.addVarTyped(b.Params["name"], b.Params["type"], b.Params["init"])
		out.WriteString(fmt.Sprintf("%s/* 全局变量 %s（%s = %s）已声明，后续积木可直接读写 */\n", pad, name, g.varCType(name), g.varCInit(name)))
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
	case "car.init":
		val := func(k, def string) string {
			v := strings.TrimSpace(b.Params[k])
			if v == "" {
				return def
			}
			return v
		}
		out.WriteString(fmt.Sprintf("%stile_car_init(%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %d);\n", pad,
			cStringLit(val("pwm1", "PA6")), cStringLit(val("pwm2", "PA7")), cStringLit(val("pwm3", "PB0")), cStringLit(val("pwm4", "PB1")),
			cStringLit(val("in1_1", "PE4")), cStringLit(val("in2_1", "PE5")),
			cStringLit(val("in1_2", "PE3")), cStringLit(val("in2_2", "PE2")),
			cStringLit(val("in1_3", "PD12")), cStringLit(val("in2_3", "PD13")),
			cStringLit(val("in1_4", "PD14")), cStringLit(val("in2_4", "PD15")),
			cStringLit(val("en", "PC4")), cIntValue(b.Params["hz"], 1000)))
	case "car.motor":
		motorIdx := 0
		switch strings.TrimSpace(b.Params["motor"]) {
		case "右后":
			motorIdx = 1
		case "左前":
			motorIdx = 2
		case "左后":
			motorIdx = 3
		}
		out.WriteString(fmt.Sprintf("%stile_car_set_motor(%d, (int)(%s));\n", pad, motorIdx, cExpr(b.Params["speed"])))
	case "car.move":
		action := 0
		switch strings.TrimSpace(b.Params["action"]) {
		case "前进":
			action = 1
		case "后退":
			action = 2
		case "左转":
			action = 3
		case "右转":
			action = 4
		}
		out.WriteString(fmt.Sprintf("%stile_car_move(%d, (int)(%s));\n", pad, action, cExpr(b.Params["speed"])))
	case "car.led_flash":
		pin := strings.TrimSpace(b.Params["pin"])
		if pin == "" {
			pin = "PB13"
		}
		out.WriteString(fmt.Sprintf("%stile_car_flash_led(%s, %d, %d);\n", pad, cStringLit(pin), cIntValue(b.Params["times"], 3), cIntValue(b.Params["ms"], 150)))
	case "car.avoidance":
		pin := strings.TrimSpace(b.Params["led_pin"])
		if pin == "" {
			pin = "PB13"
		}
		out.WriteString(fmt.Sprintf("%stile_car_avoidance((int)(%s), (int)(%s), (int)(%s), (int)(%s), %s);\n", pad,
			cExpr(b.Params["distance"]), cExpr(b.Params["threshold"]), cExpr(b.Params["forward_speed"]), cExpr(b.Params["backward_speed"]), cStringLit(pin)))
	case "gpio.read":
		v := g.addVar(b.Params["variable"])
		out.WriteString(fmt.Sprintf("%s%s = tile_gpio_read(%s);\n", pad, v, cStringLit(b.Params["pin"])))
	case "adc.read":
		v := g.addVar(b.Params["variable"])
		ch := cIntValue(b.Params["channel"], 0)
		if mode := filterModeCode(b.Params["filter_mode"]); mode > 0 {
			slot := g.filterSlot(b)
			alpha := cFloatValue(b.Params["filter_alpha"], 0.20)
			out.WriteString(fmt.Sprintf("%s%s = tile_adc_read_filtered(%s, %d, %d, %s, &g_tile_filter_states[%d]);\n",
				pad, v, cStringLit(b.Params["instance"]), ch, mode, alpha, slot))
		} else {
			out.WriteString(fmt.Sprintf("%s%s = tile_adc_read(%s, %d);\n", pad, v, cStringLit(b.Params["instance"]), ch))
		}
	case "pwm.output":
		freq := cIntValue(b.Params["frequency"], 1000)
		duty := cIntValue(b.Params["duty"], 50)
		out.WriteString(fmt.Sprintf("%stile_pwm_output(%s, %s, %s, %d, %d);\n", pad,
			cStringLit(b.Params["instance"]), cStringLit(b.Params["channel"]), cStringLit(b.Params["pin"]), freq, duty))
	case "pwm.update":
		freq := cIntValue(b.Params["frequency"], 1000)
		duty := cIntValue(b.Params["duty"], 50)
		out.WriteString(fmt.Sprintf("%stile_pwm_update(%s, %s, %s, %d, %d);\n", pad,
			cStringLit(b.Params["instance"]), cStringLit(b.Params["channel"]), cStringLit(b.Params["pin"]), freq, duty))
	case "pwm.stop":
		out.WriteString(fmt.Sprintf("%stile_pwm_stop(%s, %s);\n", pad,
			cStringLit(b.Params["instance"]), cStringLit(b.Params["channel"])))
	case "fuzzy_pid.step", "pid.step", "pwm.dynamic", "relay.hysteresis", "stepper.move":
		out.WriteString(g.emitFuzzyControlBlock(b, pad))
	default:
		matchedFirst = false
	}
	if strings.HasPrefix(b.Type, "bldc.") {
		out.WriteString(g.emitBLDCControlBlock(b, pad))
		matchedFirst = true
	}
	switch b.Type {
	case "wave.start":
		waveform := waveKindCode(b.Params["waveform"])
		out.WriteString(fmt.Sprintf("%stile_wave_start(%s, %s, %s, %s, %d, %d, %d, %d, %d, %d);\n", pad,
			cStringLit(b.Params["instance"]), cStringLit(b.Params["channel"]), cStringLit(b.Params["pin"]),
			waveform, cIntValue(b.Params["freq_hz"], 100), cIntValue(b.Params["carrier_hz"], 20000),
			cIntValue(b.Params["harmonics"], 5), cIntValue(b.Params["amp_pct"], 80),
			cIntValue(b.Params["bias_pct"], 50), cIntValue(b.Params["phase_deg"], 0)))
	case "wave.update":
		out.WriteString(fmt.Sprintf("%stile_wave_update(%d, %d, %d, %d);\n", pad,
			cIntValue(b.Params["freq_hz"], 100), cIntValue(b.Params["amp_pct"], 80),
			cIntValue(b.Params["bias_pct"], 50), cIntValue(b.Params["phase_deg"], 0)))
	case "wave.stop":
		out.WriteString(pad + "tile_wave_stop();\n")
	case "fourier.coeff":
		out.WriteString(fmt.Sprintf("%stile_fourier_set_coeff(%d, %d, %d);\n", pad,
			cIntValue(b.Params["harmonic"], 3), cIntValue(b.Params["cos_x1000"], 0), cIntValue(b.Params["sin_x1000"], 333)))
	case "scope.capture":
		out.WriteString(fmt.Sprintf("%stile_scope_capture(%s, %d, %d, %d, %s, %d);\n", pad,
			cStringLit(b.Params["instance"]), cIntValue(b.Params["channel"], 0),
			cIntValue(b.Params["sample_count"], 128), cIntValue(b.Params["sample_rate_hz"], 10000),
			scopeTriggerCode(b.Params["trigger"]), cIntValue(b.Params["trigger_level_pct"], 50)))
	case "scope.measure":
		out.WriteString(fmt.Sprintf("%stile_scope_measure(%d, %d);\n", pad,
			cIntValue(b.Params["vref_mv"], 3300), cIntValue(b.Params["vdiv_x10"], 10)))
	case "scope.metric":
		v := g.addVar(b.Params["variable"])
		out.WriteString(fmt.Sprintf("%s%s = tile_scope_metric(%d);\n", pad, v, scopeMetricCode(b.Params["metric"])))
	case "scope.fft":
		out.WriteString(fmt.Sprintf("%stile_scope_fft(%d);\n", pad, cIntValue(b.Params["sample_rate_hz"], 10000)))
	case "scope.plot_oled":
		buf := "scope_bmp_" + sanitizeCIdent(b.ID)
		out.WriteString(fmt.Sprintf("%sstatic uint8_t %s[1024];\n", pad, buf))
		out.WriteString(fmt.Sprintf("%stile_scope_render_bitmap(%s, 128, 64);\n", pad, buf))
		out.WriteString(fmt.Sprintf("%soled_show_image(0, 0, 128, 64, %s);\n", pad, buf))
	case "scope.uart_dump":
		out.WriteString(fmt.Sprintf("%stile_scope_uart_dump(%s, %d);\n", pad,
			cStringLit(b.Params["instance"]), cIntValue(b.Params["max_points"], 32)))
	case "power.init":
		out.WriteString(fmt.Sprintf("%stile_power_init(%d, %d, %d, %d, %d, %d, %d, %d);\n", pad,
			cIntValue(b.Params["v_channel"], 0), cIntValue(b.Params["i_channel"], 1),
			cIntValue(b.Params["vref_mv"], 3300), cIntValue(b.Params["vdiv_x10"], 10),
			cIntValue(b.Params["i_mv_per_a"], 100), cIntValue(b.Params["i_zero_pct"], 0),
			cIntValue(b.Params["sample_count"], 128), cIntValue(b.Params["sample_rate_hz"], 2000)))
	case "power.measure":
		out.WriteString(pad + "tile_power_measure();\n")
	case "power.metric":
		v := g.addVar(b.Params["variable"])
		out.WriteString(fmt.Sprintf("%s%s = tile_power_metric(%d);\n", pad, v, powerMetricCode(b.Params["metric"])))
	case "power.reset":
		out.WriteString(pad + "tile_power_reset();\n")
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
	case "key.init":
		idx := keyIndexParam(b.Params["index"])
		active := keyActiveHighParam(b.Params["active"])
		pull := keyPullModeParam(b.Params["pull"])
		debounce := keyLimitParam(b.Params["debounce_ms"], 20, 1, 10000)
		longMS := keyLimitParam(b.Params["long_ms"], 800, 50, 60000)
		doubleMS := keyLimitParam(b.Params["double_ms"], 250, 0, 10000)
		out.WriteString(fmt.Sprintf("%stile_key_init(%d, %s, %d, %d, %dU, %dU, %dU);\n", pad,
			idx, cStringLit(b.Params["pin"]), active, pull, debounce, longMS, doubleMS))
	case "key.scan":
		out.WriteString(pad + "tile_key_scan();\n")
	case "key.read":
		v := g.addVar(b.Params["variable"])
		out.WriteString(fmt.Sprintf("%s%s = %s;\n", pad, v, keyMetricCall(b.Params["metric"], keyIndexParam(b.Params["index"]))))
	case "key.combo":
		v := g.addVar(b.Params["variable"])
		out.WriteString(fmt.Sprintf("%s%s = tile_key_combo(%s);\n", pad, v, cStringLit(b.Params["keys"])))
	case "keypad.init":
		active := keyActiveHighParam(b.Params["active"])
		debounce := keyLimitParam(b.Params["debounce_ms"], 20, 1, 10000)
		longMS := keyLimitParam(b.Params["long_ms"], 800, 50, 60000)
		doubleMS := keyLimitParam(b.Params["double_ms"], 250, 0, 10000)
		out.WriteString(fmt.Sprintf("%stile_keypad_init(%s, %s, %d, %dU, %dU, %dU);\n", pad,
			cStringLit(b.Params["rows"]), cStringLit(b.Params["cols"]), active, debounce, longMS, doubleMS))
	case "keypad.scan":
		out.WriteString(pad + "tile_keypad_scan();\n")
	case "keypad.read":
		v := g.addVar(b.Params["variable"])
		out.WriteString(fmt.Sprintf("%s%s = tile_keypad_metric(%d);\n", pad, v, keypadMetricCode(b.Params["metric"])))
	case "locker.step":
		state := g.addVar(b.Params["state_var"])
		dirPin := strings.TrimSpace(b.Params["dir_pin"])
		if dirPin == "" {
			dirPin = "P1.7"
		}
		pulsePin := strings.TrimSpace(b.Params["pulse_pin"])
		if pulsePin == "" {
			pulsePin = "P2.0"
		}
		doorPin := strings.TrimSpace(b.Params["door_pin"])
		if state == "" {
			state = "lock_state"
			g.addVar(state)
		}
		out.WriteString(fmt.Sprintf("%stile_locker_step(%s, %s, %s, &%s);\n", pad,
			cStringLit(dirPin), cStringLit(pulsePin), cStringLit(doorPin), state))
	case "uart.init":
		baud := cIntValue(b.Params["baud"], 115200)
		out.WriteString(fmt.Sprintf("%stile_uart_init(%s, %d, %s, %s);\n", pad,
			cStringLit(b.Params["instance"]), baud, cStringLit(b.Params["tx"]), cStringLit(b.Params["rx"])))
	case "uart.send":
		enc := b.Params["encoding"]
		data := uartSendPayload(b)
		specs := uartFormatSpecPositions(data)
		if len(specs) == 0 {
			out.WriteString(fmt.Sprintf("%stile_uart_send(%s, %s);\n", pad, cStringLit(b.Params["instance"]), uartStringLit(data, enc)))
			break
		}
		args := splitUARTFormatArgs(b.Params["args"])
		if len(args) == 0 {
			args = g.inferUARTFormatArgs(data, specs)
		}
		if len(args) != len(specs) {
			g.warn("串口发送内容含格式化占位符，但未提供对应参数变量，已按原样输出：" + truncateText(data, 40))
			out.WriteString(fmt.Sprintf("%stile_uart_send(%s, %s);\n", pad, cStringLit(b.Params["instance"]), uartStringLit(data, enc)))
			break
		}
		g.usesSnprintf = true
		bufSize := uartFormatBufferSize(data, args)
		newData, newArgs, decls, _, _ := rewriteOneDecimalFloatFormat(data, args)
		if len(decls) > 0 {
			g.usesFloatX10Format = true
		}
		if altSize := uartFormatBufferSize(newData, newArgs); altSize > bufSize {
			bufSize = altSize
		}
		instLit := cStringLit(b.Params["instance"])
		out.WriteString(pad + "{\n")
		out.WriteString(fmt.Sprintf("%s    static char fmt_buf[%d];\n", pad, bufSize))
		for _, d := range decls {
			out.WriteString(pad + "    " + d + "\n")
		}
		out.WriteString(fmt.Sprintf("%s    int fmt_len = snprintf(fmt_buf, sizeof(fmt_buf), %s, %s);\n", pad, uartStringLit(newData, enc), strings.Join(newArgs, ", ")))
		out.WriteString(fmt.Sprintf("%s    if (fmt_len < 0 || fmt_len >= (int)sizeof(fmt_buf)) {\n", pad))
		out.WriteString(fmt.Sprintf("%s        tile_uart_send(%s, \"[UART_FMT_OVERFLOW]\");\n", pad, instLit))
		out.WriteString(pad + "    } else {\n")
		out.WriteString(fmt.Sprintf("%s        tile_uart_send(%s, fmt_buf);\n", pad, instLit))
		out.WriteString(pad + "    }\n")
		out.WriteString(pad + "}\n")
	case "uart.recv":
		v := g.addVar(b.Params["variable"])
		out.WriteString(pad + "{\n")
		out.WriteString(pad + "    uint8_t rx_buf[64];\n")
		out.WriteString(fmt.Sprintf("%s    %s = tile_uart_recv(%s, rx_buf, (int)sizeof(rx_buf));\n", pad, v, cStringLit(b.Params["instance"])))
		out.WriteString(pad + "}\n")
	case "vision.range_parse":
		d := g.addVar(b.Params["distance_var"])
		w := g.addVar(b.Params["width_var"])
		h := g.addVar(b.Params["height_var"])
		valid := g.addVar(b.Params["valid_var"])
		out.WriteString(fmt.Sprintf("%s%s = tile_vision_range_poll(%s, &%s, &%s, &%s);\n", pad,
			valid, cStringLit(b.Params["instance"]), d, w, h))
	case "tds.dual_poll":
		t1 := g.addVar(b.Params["tds1_var"])
		t2 := g.addVar(b.Params["tds2_var"])
		tp1 := g.addVar(b.Params["temp1_var"])
		tp2 := g.addVar(b.Params["temp2_var"])
		valid := g.addVar(b.Params["valid_var"])
		inst := cStringLit(b.Params["instance"])
		if !strings.Contains(b.Params["send_cmd"], "仅解析") {
			out.WriteString(fmt.Sprintf("%stile_tds_dual_send(%s);\n", pad, inst))
		}
		out.WriteString(fmt.Sprintf("%s%s = tile_tds_dual_poll(%s, &%s, &%s, &%s, &%s);\n", pad,
			valid, inst, t1, t2, tp1, tp2))
	case "tjc.text":
		obj := strings.TrimSpace(b.Params["object"])
		if obj == "" {
			obj = "t2"
		}
		text := b.Params["text"]
		if text == "" {
			text = " "
		}
		specs := uartFormatSpecPositions(text)
		if len(specs) == 0 {
			out.WriteString(fmt.Sprintf("%stile_tjc_text(%s, %s, %s);\n", pad,
				cStringLit(b.Params["instance"]), cStringLit(obj), uartStringLit(text, "")))
			break
		}
		args := splitUARTFormatArgs(b.Params["args"])
		if len(args) == 0 {
			args = g.inferUARTFormatArgs(text, specs)
		}
		if len(args) != len(specs) {
			g.warn("TJC 文本含格式化占位符，但未提供对应参数变量，已按原样输出：" + truncateText(text, 40))
			out.WriteString(fmt.Sprintf("%stile_tjc_text(%s, %s, %s);\n", pad,
				cStringLit(b.Params["instance"]), cStringLit(obj), uartStringLit(text, "")))
			break
		}
		g.usesSnprintf = true
		out.WriteString(pad + "{\n")
		out.WriteString(pad + "    char tjc_fmt_buf[192];\n")
		out.WriteString(fmt.Sprintf("%s    snprintf(tjc_fmt_buf, sizeof(tjc_fmt_buf), %s, %s);\n", pad, uartStringLit(text, ""), strings.Join(args, ", ")))
		out.WriteString(fmt.Sprintf("%s    tile_tjc_text(%s, %s, tjc_fmt_buf);\n", pad, cStringLit(b.Params["instance"]), cStringLit(obj)))
		out.WriteString(pad + "}\n")
	case "tjc.num":
		obj := strings.TrimSpace(b.Params["object"])
		if obj == "" {
			obj = "n0"
		}
		out.WriteString(fmt.Sprintf("%stile_tjc_num(%s, %s, (int)(%s));\n", pad,
			cStringLit(b.Params["instance"]), cStringLit(obj), cExpr(b.Params["value"])))
	case "tjc.pic":
		obj := strings.TrimSpace(b.Params["object"])
		if obj == "" {
			obj = "p0"
		}
		out.WriteString(fmt.Sprintf("%stile_tjc_pic(%s, %s, (int)(%s));\n", pad,
			cStringLit(b.Params["instance"]), cStringLit(obj), cExpr(b.Params["pic"])))
	case "tjc.command":
		out.WriteString(fmt.Sprintf("%stile_tjc_cmd(%s, %s);\n", pad,
			cStringLit(b.Params["instance"]), uartStringLit(b.Params["command"], "")))
	case "i2c.init":
		speed := cIntValue(b.Params["speed"], 100000)
		mode := i2cModeValue(b.Params["mode"])
		out.WriteString(fmt.Sprintf("%stile_i2c_set_mode(%s, %d);\n", pad, cStringLit(b.Params["instance"]), mode))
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
	case "lora.mesh_init", "lora.mesh_send", "lora.mesh_poll", "lora.mesh_read",
		"gateway.lora_wifi_init", "gateway.lora_wifi_poll", "gateway.lora_wifi_reply",
		"wifimesh.init", "wifimesh.send", "wifimesh.poll", "wifimesh.read",
		"ble_mesh.init", "ble_mesh.server_set", "ble_mesh.client_set", "ble_mesh.read":
		g.emitWirelessMeshBlock(b, pad, &out)
	case "rf24.link_init":
		role := 0
		if strings.TrimSpace(b.Params["role"]) == "主机" {
			role = 1
		}
		nodeRaw := strings.TrimSpace(b.Params["node_id"])
		nodeExpr := cNodeExpr(nodeRaw, 1)
		if role == 1 {
			if nodeRaw == "" {
				nodeExpr = "0"
			}
		}
		spi := firstNonEmpty(b.Params["spi"], "SPI1")
		sck := firstNonEmpty(b.Params["sck"], "PA5")
		mosi := firstNonEmpty(b.Params["mosi"], "PA7")
		miso := firstNonEmpty(b.Params["miso"], "PA6")
		cs := firstNonEmpty(b.Params["cs"], "PA4")
		ce := firstNonEmpty(b.Params["ce"], "PB0")
		ch := cIntValue(b.Params["channel"], 40)
		if ch < 0 || ch > 125 {
			ch = 40
		}
		out.WriteString(fmt.Sprintf("%stile_rf24_link_init(%d, %s, %s, %s, %s, %s, %s, %s, %d);\n", pad,
			role, nodeExpr, cStringLit(spi), cStringLit(sck), cStringLit(mosi), cStringLit(miso), cStringLit(cs), cStringLit(ce), ch))
	case "rf24.link_send":
		typeCode := 1
		switch strings.TrimSpace(b.Params["type"]) {
		case "充电间数据":
			typeCode = 2
		case "心跳":
			typeCode = 4
		}
		nodeExpr := cNodeExpr(b.Params["node_id"], 1)
		d1 := cExpr(b.Params["data1"])
		d2 := cExpr(b.Params["data2"])
		d3 := cExpr(b.Params["data3"])
		d4 := cExpr(b.Params["data4"])
		resVar := strings.TrimSpace(b.Params["variable"])
		if resVar != "" {
			v := g.addVar(resVar)
			out.WriteString(fmt.Sprintf("%s%s = tile_rf24_link_send(%s, %d, (int)(%s), (int)(%s), (int)(%s), (int)(%s));\n",
				pad, v, nodeExpr, typeCode, d1, d2, d3, d4))
		} else {
			out.WriteString(fmt.Sprintf("%s(void)tile_rf24_link_send(%s, %d, (int)(%s), (int)(%s), (int)(%s), (int)(%s));\n",
				pad, nodeExpr, typeCode, d1, d2, d3, d4))
		}
	case "rf24.link_poll":
		v := g.addVar(b.Params["variable"])
		out.WriteString(fmt.Sprintf("%s%s = tile_rf24_link_poll();\n", pad, v))
	case "rf24.link_read":
		v := g.addVar(b.Params["variable"])
		nodeExpr := cNodeExpr(b.Params["node_id"], 1)
		fieldCode := map[string]int{
			"字段1": 0, "字段2": 1, "字段3": 2, "字段4": 3,
			"帧序号": 4, "在线状态": 5, "信号质量": 6, "距上次上报(ms)": 7,
			"帧类型": 8, "接收计数": 9, "发送未应答次数": 10, "最近发送ACK": 11, "状态标志": 12,
		}[strings.TrimSpace(b.Params["field"])]
		out.WriteString(fmt.Sprintf("%s%s = tile_rf24_link_value(%s, %d);\n", pad, v, nodeExpr, fieldCode))
	case "module.init":
		if m := ModuleByName(b.Params["module"]); m != nil {
			chipFreqComment := moduleChipFreqComment(b, m)
			if m.Profile == "none" {
				out.WriteString(fmt.Sprintf("%s/* %s（%s）为板级/电源/显示/裸SoC模组，无主机侧驱动：跳过初始化调用 · %s */\n", pad, m.Name, m.Interface, chipFreqComment))
				break
			}
			prefix := ModulePrefix(*m)
			if g.useMultiLoRa(m) {
				inst := g.loraInstanceFor(b, m)
				profile := 0
				if m.Profile == "sx126x" {
					profile = 1
				} else if m.Profile == "sx128x" {
					profile = 2
				} else if m.Profile == "lr1121" {
					profile = 3
				} else if m.Profile == "lr2021" {
					profile = 4
				}
				sck := firstNonEmpty(b.Params["sck"], "PA5")
				mosi := firstNonEmpty(b.Params["mosi"], "PA7")
				miso := firstNonEmpty(b.Params["miso"], "PA6")
				// Pass empty CS to the bus initializer: each LoRa instance owns
				// its own CS pin and toggles it in the shared driver.
				out.WriteString(fmt.Sprintf("%stile_spi_init(%s, %s, %s, %s, \"\");\n", pad,
					cStringLit(b.Params["spi"]), cStringLit(sck), cStringLit(mosi), cStringLit(miso)))
				rst := firstNonEmpty(b.Params["rst_n"], "PB1")
				busy := firstNonEmpty(b.Params["busy"], "-")
				if profile == 0 {
					busy = "-"
				}
				out.WriteString(fmt.Sprintf("%stilemcu_lora_init(%s, %d, %s, %s, %s, %s, %s, %s); /* 实例 %s · %s · %s */\n", pad,
					cStringLit(inst), profile, cStringLit(b.Params["spi"]), cStringLit(b.Params["cs"]), cStringLit(b.Params["irq"]), cStringLit(rst), cStringLit(busy), cStringLit(m.Name), inst, m.Name, chipFreqComment))
				break
			}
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
					out.WriteString(fmt.Sprintf("%s%s_Init(%s, %s, %s, %s); /* %s */\n", pad, prefix,
						cStringLit(b.Params["spi"]), cStringLit(b.Params["cs"]), cStringLit(b.Params["irq"]), cStringLit(ce), chipFreqComment))
				} else {
					rst := b.Params["rst_n"]
					if rst == "" {
						if m.Profile == "pan3120" {
							if isPan3120PModule(m) {
								rst = "PB14"
							} else {
								rst = "PB0"
							}
						} else {
							rst = "PB1"
						}
					}
					busy := firstNonEmpty(b.Params["busy"], "-")
					if m.Profile == "sx127x" {
						busy = "-"
					}
					if m.Profile == "pan3120" {
						cps, csd := "-", "-"
						if isPan3120PModule(m) {
							cps = pan3120GcPin(b, "cps")
							csd = pan3120GcPin(b, "csd")
						}
						out.WriteString(fmt.Sprintf("%s%s_Init(%s, %s, %s, %s, %s, %s, %s); /* %s */\n", pad, prefix,
							cStringLit(b.Params["spi"]), cStringLit(b.Params["cs"]), cStringLit(b.Params["irq"]), cStringLit(rst), cStringLit(busy), cStringLit(cps), cStringLit(csd), chipFreqComment))
					} else {
						if m.Profile == "cmt2300" || hasChipToken(*m, "CMT2300") {
							fcsb := firstNonEmpty(b.Params["fcsb"], b.Params["rst_n"])
							if fcsb == "" {
								fcsb = "PB1"
							}
							sckPin := firstNonEmpty(b.Params["sck"], "PA5")
							sdioPin := firstNonEmpty(b.Params["mosi"], "PA7")
							out.WriteString(fmt.Sprintf("%s%s_ConfigPins(%s, %s, %s);\n", pad, prefix,
								cStringLit(sckPin), cStringLit(sdioPin), cStringLit(fcsb)))
						}
						out.WriteString(fmt.Sprintf("%s%s_Init(%s, %s, %s, %s, %s); /* %s */\n", pad, prefix,
							cStringLit(b.Params["spi"]), cStringLit(b.Params["cs"]), cStringLit(b.Params["irq"]), cStringLit(rst), cStringLit(busy), chipFreqComment))
					}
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
				out.WriteString(fmt.Sprintf("%s%s_Init(%s); /* %s */\n", pad, prefix, cStringLit(b.Params["uart"]), chipFreqComment))
			}
		} else {
			g.warn("无线模块初始化块引用了未知模块")
			out.WriteString(pad + "/* 未知无线模块 */\n")
		}
	case "module.send":
		if m := ModuleByName(b.Params["module"]); m != nil {
			if m.Profile == "none" {
				out.WriteString(fmt.Sprintf("%s/* %s 无主机侧驱动（Profile=none）：跳过发送调用 */\n", pad, m.Name))
				break
			}
			if g.useMultiLoRa(m) {
				out.WriteString(fmt.Sprintf("%stilemcu_lora_send_text(%s, %s);\n", pad,
					cStringLit(g.loraInstanceFor(b, m)), cStringLit(b.Params["data"])))
				break
			}
			out.WriteString(fmt.Sprintf("%s%s_SendText(%s);\n", pad, ModulePrefix(*m), cStringLit(b.Params["data"])))
		}
	case "module.recv":
		if m := ModuleByName(b.Params["module"]); m != nil {
			if m.Profile == "none" {
				out.WriteString(fmt.Sprintf("%s/* %s 无主机侧驱动（Profile=none）：跳过接收调用 */\n", pad, m.Name))
				break
			}
			v := g.addVar(b.Params["variable"])
			dataVar := ""
			if strings.TrimSpace(b.Params["data_var"]) != "" {
				dataVar = g.addBuffer(b.Params["data_var"])
			}
			out.WriteString(pad + "{\n")
			out.WriteString(pad + "    uint8_t rx_buf[64];\n")
			if g.useMultiLoRa(m) {
				out.WriteString(fmt.Sprintf("%s    %s = tilemcu_lora_receive(%s, rx_buf, (int)sizeof(rx_buf));\n", pad, v, cStringLit(g.loraInstanceFor(b, m))))
			} else {
				out.WriteString(fmt.Sprintf("%s    %s = %s_Receive(rx_buf, (int)sizeof(rx_buf));\n", pad, v, ModulePrefix(*m)))
			}
			if dataVar != "" {
				out.WriteString(fmt.Sprintf("%s    if (%s < 0) %s = 0;\n%s    if (%s > (int)sizeof(rx_buf)) %s = (int)sizeof(rx_buf);\n", pad, v, v, pad, v, v))
				out.WriteString(fmt.Sprintf("%s    memcpy(%s, rx_buf, (size_t)%s);\n%s    %s[%s] = '\\0';\n", pad, dataVar, v, pad, dataVar, v))
			}
			out.WriteString(pad + "}\n")
		}
	case "module.command":
		if m := ModuleByName(b.Params["module"]); m != nil {
			if m.Profile == "none" {
				out.WriteString(fmt.Sprintf("%s/* %s 无主机侧驱动（Profile=none）：跳过指令调用 */\n", pad, m.Name))
				break
			}
			if g.useMultiLoRa(m) {
				out.WriteString(fmt.Sprintf("%stilemcu_lora_command(%s, %s);\n", pad,
					cStringLit(g.loraInstanceFor(b, m)), cStringLit(b.Params["command"])))
				break
			}
			out.WriteString(fmt.Sprintf("%s%s_Command(%s);\n", pad, ModulePrefix(*m), cStringLit(b.Params["command"])))
		}
	case "module.sleep":
		if m := ModuleByName(b.Params["module"]); m != nil {
			if m.Profile == "none" {
				out.WriteString(fmt.Sprintf("%s/* %s 无主机侧驱动（Profile=none）：跳过睡眠调用 */\n", pad, m.Name))
				break
			}
			if g.useMultiLoRa(m) {
				out.WriteString(fmt.Sprintf("%stilemcu_lora_sleep(%s, 1); /* 低功耗睡眠 SLEEP */\n", pad, cStringLit(g.loraInstanceFor(b, m))))
				break
			}
			if m.Category == "lora" {
				out.WriteString(fmt.Sprintf("%s%s_LoRaSleep(1); /* 低功耗睡眠 SLEEP */\n", pad, ModulePrefix(*m)))
			} else {
				out.WriteString(fmt.Sprintf("%s%s_Sleep(); /* 低功耗睡眠 */\n", pad, ModulePrefix(*m)))
			}
		}
	case "module.deep_sleep":
		if m := ModuleByName(b.Params["module"]); m != nil {
			if m.Profile == "none" {
				out.WriteString(fmt.Sprintf("%s/* %s 无主机侧驱动（Profile=none）：跳过深度睡眠调用 */\n", pad, m.Name))
				break
			}
			ms := cIntValue(b.Params["duration_ms"], 60000)
			if ms < 0 {
				ms = 0
			}
			if g.useMultiLoRa(m) {
				out.WriteString(fmt.Sprintf("%stilemcu_lora_deep_sleep(%s, %d); /* 深度睡眠 */\n", pad, cStringLit(g.loraInstanceFor(b, m)), ms))
				break
			}
			if m.Category == "lora" {
				out.WriteString(fmt.Sprintf("%s%s_LoRaDeepSleep(%d); /* 深度睡眠 */\n", pad, ModulePrefix(*m), ms))
			} else {
				out.WriteString(fmt.Sprintf("%s%s_DeepSleep(%d); /* 深度睡眠 */\n", pad, ModulePrefix(*m), ms))
			}
		}
	case "module.wake":
		if m := ModuleByName(b.Params["module"]); m != nil {
			if m.Profile == "none" {
				out.WriteString(fmt.Sprintf("%s/* %s 无主机侧驱动（Profile=none）：跳过唤醒调用 */\n", pad, m.Name))
				break
			}
			if g.useMultiLoRa(m) {
				out.WriteString(fmt.Sprintf("%stilemcu_lora_wake(%s); /* 唤醒 */\n", pad, cStringLit(g.loraInstanceFor(b, m))))
				break
			}
			if m.Category == "lora" {
				out.WriteString(fmt.Sprintf("%s%s_LoRaWake(); /* 唤醒 */\n", pad, ModulePrefix(*m)))
			} else {
				out.WriteString(fmt.Sprintf("%s%s_Wake(); /* 唤醒 */\n", pad, ModulePrefix(*m)))
			}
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
			// A user-supplied work_freq on the matching module.init block lets a
			// gap module without catalog frequency drive LoRaConfig's freq_mhz.
			// It only fills in when the block's own frequency was left at the
			// generic 433.0 default (so an explicit lora.config frequency wins).
			freqStr := b.Params["frequency"]
			if strings.TrimSpace(freqStr) == "" || strings.TrimSpace(freqStr) == "433.0" || strings.TrimSpace(freqStr) == "433" {
				if mhz := g.moduleWorkFreqMHz(m.Name); mhz > 0 {
					freqStr = strconv.FormatFloat(mhz, 'f', -1, 64)
				}
			}
			freqLit := cFloatLit(freqStr, 433.0)
			if g.useMultiLoRa(m) {
				out.WriteString(fmt.Sprintf("%stilemcu_lora_config(%s, %sf, %d, %d, %d, %d, 0x%02X, %d, %d); /* 实例 %s CR=%s */\n", pad,
					cStringLit(g.loraInstanceFor(b, m)), freqLit, cIntValue(b.Params["bandwidth"], 125),
					cIntValue(b.Params["sf"], 9), cr, cIntValue(b.Params["power"], 17), cHexValue(b.Params["sync"], 0x12)&0xFF, crcOn,
					cIntValue(b.Params["preamble"], 8), g.loraInstanceFor(b, m), b.Params["cr"]))
				break
			}
			out.WriteString(fmt.Sprintf("%s%s_LoraConfig(%sf, %d, %d, %d, %d, 0x%02X, %d, %d); /* CR=%s */\n", pad, ModulePrefix(*m),
				freqLit, cIntValue(b.Params["bandwidth"], 125), cIntValue(b.Params["sf"], 9), cr,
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
			waitMs := cIntValue(b.Params["wait_ms"], 0)
			if waitMs < 0 {
				waitMs = 0
			}
			if waitMs > 600000 {
				waitMs = 600000
			}
			graceMs := cIntValue(b.Params["grace_ms"], 500)
			if graceMs < 0 {
				graceMs = 0
			}
			if graceMs > 10000 {
				graceMs = 10000
			}
			if g.useMultiLoRa(m) {
				inst := g.loraInstanceFor(b, m)
				out.WriteString(fmt.Sprintf("%stilemcu_lora_start_receive(%s, %d);\n", pad, cStringLit(inst), timeout))
				if waitMs > 0 {
					out.WriteString(fmt.Sprintf("%stilemcu_lora_set_rx_wait_ms(%s, %d);\n", pad, cStringLit(inst), waitMs))
				}
				if graceMs != 500 {
					out.WriteString(fmt.Sprintf("%stilemcu_lora_set_rx_grace_ms(%s, %d);\n", pad, cStringLit(inst), graceMs))
				}
				break
			}
			prefix := ModulePrefix(*m)
			out.WriteString(fmt.Sprintf("%s%s_LoraStartReceive(%d);\n", pad, prefix, timeout))
			if waitMs > 0 {
				out.WriteString(fmt.Sprintf("%s%s_LoraSetRxWaitMs(%d);\n", pad, prefix, waitMs))
			}
			if graceMs != 500 {
				out.WriteString(fmt.Sprintf("%s%s_LoraSetRxGraceMs(%d);\n", pad, prefix, graceMs))
			}
		}
	case "lora.sleep":
		if m := ModuleByName(b.Params["module"]); m != nil {
			mode := 0
			if b.Params["mode"] == "休眠 SLEEP" {
				mode = 1
			}
			if g.useMultiLoRa(m) {
				out.WriteString(fmt.Sprintf("%stilemcu_lora_sleep(%s, %d); /* %s */\n", pad, cStringLit(g.loraInstanceFor(b, m)), mode, b.Params["mode"]))
				break
			}
			out.WriteString(fmt.Sprintf("%s%s_LoRaSleep(%d); /* %s */\n", pad, ModulePrefix(*m), mode, b.Params["mode"]))
		}
	case "lora.read_signal":
		if m := ModuleByName(b.Params["module"]); m != nil {
			rssi := g.addVar(b.Params["rssi_var"])
			snr := g.addVar(b.Params["snr_var"])
			if g.useMultiLoRa(m) {
				out.WriteString(fmt.Sprintf("%stilemcu_lora_read_signal(%s, &%s, &%s);\n", pad, cStringLit(g.loraInstanceFor(b, m)), rssi, snr))
				break
			}
			out.WriteString(fmt.Sprintf("%s%s_LoRaReadSignal(&%s, &%s);\n", pad, ModulePrefix(*m), rssi, snr))
		}
	case "lora.cad":
		if m := ModuleByName(b.Params["module"]); m != nil {
			v := g.addVar(b.Params["result_var"])
			timeout := cIntValue(b.Params["timeout_ms"], 20)
			if timeout < 1 {
				timeout = 20
			}
			listen := cIntValue(b.Params["listen_ms"], 0)
			emitCAD := func(expr string) {
				if listen <= 0 {
					out.WriteString(fmt.Sprintf("%s%s = %s; /* 1=检测到信道活动，0=信道空闲 */\n", pad, v, expr))
					return
				}
				out.WriteString(fmt.Sprintf("%s{\n", pad))
				out.WriteString(fmt.Sprintf("%s\tuint32_t cad_start = tile_millis();\n", pad))
				out.WriteString(fmt.Sprintf("%s\t%s = 0;\n", pad, v))
				out.WriteString(fmt.Sprintf("%s\tdo {\n", pad))
				out.WriteString(fmt.Sprintf("%s\t\t%s = %s;\n", pad, v, expr))
				out.WriteString(fmt.Sprintf("%s\t\tif (%s) break;\n", pad, v))
				out.WriteString(fmt.Sprintf("%s\t} while ((uint32_t)(tile_millis() - cad_start) < %dU);\n", pad, listen))
				out.WriteString(fmt.Sprintf("%s}\n", pad))
			}
			if g.useMultiLoRa(m) {
				inst := g.loraInstanceFor(b, m)
				emitCAD(fmt.Sprintf("tilemcu_lora_cad(%s, %d)", cStringLit(inst), timeout))
				break
			}
			emitCAD(fmt.Sprintf("%s_LoRaCAD(%d)", ModulePrefix(*m), timeout))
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
			if g.useMultiLoRa(m) && !lorawanNeedsSinglePrefix(m) {
				out.WriteString(fmt.Sprintf("%stilemcu_lora_lorawan_config(%s, %s, %d, %s, %s, %s, %s, %s, %s, %d, %s);\n", pad,
					cStringLit(g.loraInstanceFor(b, m)), cStringLit(b.Params["region"]), activation, cStringLit(b.Params["dev_eui"]), cStringLit(b.Params["join_eui"]),
					cStringLit(b.Params["app_key"]), cStringLit(b.Params["dev_addr"]), cStringLit(b.Params["nwk_skey"]),
					cStringLit(b.Params["app_skey"]), adrOn, cStringLit(b.Params["data_rate"])))
				break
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
			if g.useMultiLoRa(m) && !lorawanNeedsSinglePrefix(m) {
				out.WriteString(fmt.Sprintf("%s%s = tilemcu_lora_lorawan_join(%s, %d);\n", pad, v, cStringLit(g.loraInstanceFor(b, m)), timeout))
				break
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
			if g.useMultiLoRa(m) && !lorawanNeedsSinglePrefix(m) {
				out.WriteString(fmt.Sprintf("%s%s = tilemcu_lora_lorawan_send_text(%s, %s, %d, %d);\n", pad, v, cStringLit(g.loraInstanceFor(b, m)), cStringLit(b.Params["data"]), port, confirmed))
				break
			}
			out.WriteString(fmt.Sprintf("%s%s = %s_LoRaWANSendText(%s, %d, %d);\n", pad, v, ModulePrefix(*m), cStringLit(b.Params["data"]), port, confirmed))
		}
	case "lorawan.recv":
		if m := ModuleByName(b.Params["module"]); m != nil {
			v := g.addVar(b.Params["variable"])
			out.WriteString(pad + "{\n" + pad + "    uint8_t down_buf[64];\n")
			if g.useMultiLoRa(m) && !lorawanNeedsSinglePrefix(m) {
				out.WriteString(fmt.Sprintf("%s    %s = tilemcu_lora_lorawan_receive(%s, down_buf, (int)sizeof(down_buf));\n", pad, v, cStringLit(g.loraInstanceFor(b, m))))
			} else {
				out.WriteString(fmt.Sprintf("%s    %s = %s_LoRaWANReceive(down_buf, (int)sizeof(down_buf));\n", pad, v, ModulePrefix(*m)))
			}
			out.WriteString(pad + "}\n")
		}
	case "module.on_receive":
		if m := ModuleByName(b.Params["module"]); m != nil {
			isrName := "isr_" + sanitizeCIdent(b.ID)
			if g.useMultiLoRa(m) {
				out.WriteString(fmt.Sprintf("%stilemcu_lora_on_receive(%s, %s);\n", pad, cStringLit(g.loraInstanceFor(b, m)), isrName))
			} else {
				out.WriteString(fmt.Sprintf("%s%s_OnReceive(%s);\n", pad, ModulePrefix(*m), isrName))
			}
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
			if g.useMultiLoRa(m) {
				out.WriteString(fmt.Sprintf("%stilemcu_lora_on_event(%s, %d, %s); /* %s */\n", pad, cStringLit(g.loraInstanceFor(b, m)), ev, isrName, b.Params["event"]))
			} else {
				out.WriteString(fmt.Sprintf("%s%s_OnEvent(%d, %s); /* %s */\n", pad, ModulePrefix(*m), ev, isrName, b.Params["event"]))
			}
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
	case "at.http_request":
		v := g.addVar(b.Params["variable"])
		out.WriteString(fmt.Sprintf("%s%s = tile_at_http_request(%s, %s, %d, %s, %d);\n", pad, v,
			cStringLit(firstNonEmpty(b.Params["instance"], "USART2")),
			cStringLit(firstNonEmpty(b.Params["host"], "waterbox.mybug.cn")),
			cIntValue(b.Params["port"], 80),
			cStringLit(firstNonEmpty(b.Params["path"], "/")),
			cIntValue(b.Params["timeout_ms"], 5000)))
	case "at.http_poll":
		v := g.addVar(b.Params["variable"])
		buf := g.addBufferSized(b.Params["response"], 512)
		out.WriteString(fmt.Sprintf("%s%s = tile_at_http_poll(%s, %s, (int)sizeof(%s));\n", pad, v,
			cStringLit(firstNonEmpty(b.Params["instance"], "USART2")), buf, buf))
	case "oled.init":
		if ib := oledEffectiveInitBlock(b); ib != nil {
			emitOLEDInitBlock(&out, pad, g, ib)
		}
	case "oled.clear":
		out.WriteString(fmt.Sprintf("%soled_instance_select(%d);\n", pad, g.oledSlotFor(b)))
		out.WriteString(pad + "oled_clear();\n" + pad + "oled_flush();\n")
	case "oled.invert":
		out.WriteString(fmt.Sprintf("%soled_instance_select(%d);\n", pad, g.oledSlotFor(b)))
		inv := 1
		rawMode := b.Params["mode"]
		if legacy := strings.TrimSpace(b.Params["value"]); legacy != "" {
			rawMode = legacy
		}
		mode := strings.ToLower(strings.TrimSpace(rawMode))
		if mode == "正常显示" || mode == "正常" || mode == "关闭" || mode == "关" || mode == "0" || mode == "false" || mode == "off" || mode == "normal" {
			inv = 0
		}
		out.WriteString(fmt.Sprintf("%soled_invert(%d);\n", pad, inv))
	case "oled.power":
		out.WriteString(fmt.Sprintf("%soled_instance_select(%d);\n", pad, g.oledSlotFor(b)))
		on := 1
		rawMode := b.Params["mode"]
		if legacy := strings.TrimSpace(b.Params["value"]); legacy != "" {
			rawMode = legacy
		}
		mode := strings.ToLower(strings.TrimSpace(rawMode))
		if strings.Contains(mode, "关闭") || strings.Contains(mode, "关") || mode == "0" || mode == "false" || mode == "off" || strings.Contains(mode, "display off") {
			on = 0
		}
		out.WriteString(fmt.Sprintf("%soled_power(%d);\n", pad, on))
	case "oled.contrast":
		out.WriteString(fmt.Sprintf("%soled_instance_select(%d);\n", pad, g.oledSlotFor(b)))
		out.WriteString(fmt.Sprintf("%soled_set_contrast(%d);\n", pad, cIntValue(firstNonEmpty(b.Params["value"], b.Params["mode"]), 100)))
	case "oled.show":
		out.WriteString(fmt.Sprintf("%soled_instance_select(%d);\n", pad, g.oledSlotFor(b)))
		out.WriteString(g.emitOLEDShow(b, pad))
	case "oled.font_ascii", "oled.font_chars", "oled.font_pixel":
		out.WriteString(pad + "/* 字库配置块：字库/自定义字模内容在生成阶段写入 oled_font.c，无运行时操作 */\n")
	case "oled.image":
		out.WriteString(fmt.Sprintf("%soled_instance_select(%d);\n", pad, g.oledSlotFor(b)))
		if asset := g.oledImageByBlock[b.ID]; asset != nil {
			out.WriteString(fmt.Sprintf("%soled_show_image(%d, %d, %d, %d, %s);\n", pad, asset.X, asset.Y, asset.W, asset.H, asset.Symbol))
		} else {
			out.WriteString(pad + "/* OLED 图片块尚未上传图片，已跳过显示 */\n")
		}
	case "component.init":
		cid, model := blockComponentIdentity(b)
		if cid == "oled" {
			emitOLEDInitBlock(&out, pad, g, b)
			break
		}
		out.WriteString(fmt.Sprintf("%stile_component_select(%d);\n", pad, g.componentSlotFor(b)))
		if c := ComponentByID(cid); c != nil {
			pinSpec := componentPinSpec(b, c)
			busSpec := strings.TrimSpace(b.Params["bus"])
			if busSpec == "" || busSpec == "-" {
				busSpec = c.DefaultBus
			}
			addrSpec := strings.TrimSpace(b.Params["address"])
			if addrSpec == "" {
				addrSpec = firstNonEmpty(c.DefaultAddr, "-")
			}
			if m, ok := componentModelOverride(firstNonEmpty(model, blockModelName(b))); ok {
				if strings.HasPrefix(m.bus, "SPI") && !strings.Contains(strings.ToUpper(busSpec), "SPI") {
					busSpec = m.bus
					pinSpec = m.pin
				} else if strings.HasPrefix(m.bus, "I2C") {
					if !strings.Contains(strings.ToUpper(busSpec), "I2C") {
						busSpec = m.bus
					}
					addrSpec = m.addr
					if pinSpec == "" || strings.EqualFold(pinSpec, "GPIO") || pinSpec == "PA0" || pinSpec == c.DefaultPin {
						pinSpec = m.pin + "," + m.pin2
					}
				}
			}
			if model != "" {
				out.WriteString(fmt.Sprintf("%stile_component_init_model(%d, %s, %s, %s, %s); /* %s %s · %s */\n", pad,
					componentDriverID(c.ID), cStringLit(model), cStringLit(pinSpec), cStringLit(busSpec), cStringLit(addrSpec), c.ID, c.Name, model))
			} else {
				out.WriteString(fmt.Sprintf("%stile_component_init(%d, %s, %s, %s); /* %s %s, 兼容型号: %s */\n", pad,
					componentDriverID(c.ID), cStringLit(pinSpec), cStringLit(busSpec), cStringLit(addrSpec), c.ID, c.Name, c.Models))
			}
		} else {
			g.warn("元器件初始化块引用了未知器件")
			out.WriteString(pad + "/* 未知元器件 */\n")
		}
		if cid == "mq_gas" && mqAutoZeroEnabled(b.Params["clean_air_zero"]) {
			out.WriteString(fmt.Sprintf("%stile_component_select(%d);\n", pad, g.componentSlotFor(b)))
			if model != "" {
				out.WriteString(fmt.Sprintf("%stile_component_write_model(%d, %s, %s, %s);\n", pad,
					componentDriverID(cid), cStringLit(model), cStringLit("auto_zero"), cStringLit("1")))
			} else {
				out.WriteString(fmt.Sprintf("%stile_component_write(%d, %s, %s);\n", pad,
					componentDriverID(cid), cStringLit("auto_zero"), cStringLit("1")))
			}
		}
	case "component.read":
		v := g.addVar(b.Params["variable"])
		cid, model := blockComponentIdentity(b)
		out.WriteString(fmt.Sprintf("%stile_component_select(%d);\n", pad, g.componentSlotFor(b)))
		if mode := filterModeCode(b.Params["filter_mode"]); mode > 0 {
			slot := g.filterSlot(b)
			alpha := cFloatValue(b.Params["filter_alpha"], 0.20)
			out.WriteString(fmt.Sprintf("%s%s = tile_component_read_filtered(%d, %s, %s, %d, %s, &g_tile_filter_states[%d]);\n",
				pad, v, componentDriverID(cid), cStringLit(model), cStringLit(b.Params["channel"]), mode, alpha, slot))
		} else if model != "" {
			out.WriteString(fmt.Sprintf("%s%s = tile_component_read_model(%d, %s, %s);\n", pad, v, componentDriverID(cid), cStringLit(model), cStringLit(b.Params["channel"])))
		} else {
			out.WriteString(fmt.Sprintf("%s%s = tile_component_read(%d, %s);\n", pad, v, componentDriverID(cid), cStringLit(b.Params["channel"])))
		}
	case "component.write":
		cid, model := blockComponentIdentity(b)
		if cid == "oled" {
			ch := strings.ToLower(strings.TrimSpace(b.Params["channel"]))
			text := strings.TrimSpace(b.Params["value"])
			out.WriteString(fmt.Sprintf("%soled_instance_select(%d);\n", pad, g.oledSlotFor(b)))
			switch ch {
			case "clear":
				out.WriteString(pad + "oled_clear();\n" + pad + "oled_flush();\n")
			case "brightness":
				out.WriteString(fmt.Sprintf("%soled_set_contrast(%d);\n", pad, cIntValue(text, 100)))
			case "on_off", "power", "display", "display_on", "display_off", "on", "off":
				on := 1
				low := strings.ToLower(text)
				if low == "0" || low == "off" || low == "false" || low == "关" || low == "关闭" || low == "关闭显示" || strings.Contains(low, "display off") {
					on = 0
				}
				out.WriteString(fmt.Sprintf("%soled_power(%d);\n", pad, on))
			case "invert":
				inv := 1
				low := strings.ToLower(text)
				if low == "0" || low == "off" || low == "false" || low == "关" || low == "正常" || low == "正常显示" || low == "normal" {
					inv = 0
				}
				out.WriteString(fmt.Sprintf("%soled_invert(%d);\n", pad, inv))
			default:
				if show := oledShowBlockFromWrite(b); show != nil {
					out.WriteString(g.emitOLEDShow(show, pad))
				}
			}
			break
		}
		out.WriteString(fmt.Sprintf("%stile_component_select(%d);\n", pad, g.componentSlotFor(b)))
		if model != "" {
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
		cid, model := blockComponentIdentity(b)
		out.WriteString(fmt.Sprintf("%stile_component_select(%d);\n", pad, g.componentSlotFor(b)))
		if model != "" {
			out.WriteString(fmt.Sprintf("%stile_component_on_event_model(%d, %s, %d, %s); /* %s */\n", pad, componentDriverID(cid), cStringLit(model), ev, isrName, b.Params["event"]))
		} else {
			out.WriteString(fmt.Sprintf("%stile_component_on_event(%d, %d, %s); /* %s */\n", pad, componentDriverID(cid), ev, isrName, b.Params["event"]))
		}
		g.registerISR(r, b, isrName, "isr", "(void)", 1, path)
	case "component.sleep", "component.deep_sleep", "component.wake":
		out.WriteString(fmt.Sprintf("%stile_component_select(%d);\n", pad, g.componentSlotFor(b)))
		action := 0
		switch blockBaseType(b.Type) {
		case "component.deep_sleep":
			action = 1
		case "component.wake":
			action = 2
		}
		ms := 0
		if action == 0 {
			ms = cIntValue(b.Params["duration_ms"], 1000)
		} else if action == 1 {
			ms = cIntValue(b.Params["duration_ms"], 60000)
		}
		if ms < 0 {
			ms = 0
		}
		cid, model := blockComponentIdentity(b)
		if c := ComponentByID(cid); c == nil {
			g.warn("元器件低功耗块引用了未知器件")
			out.WriteString(pad + "/* 未知元器件低功耗操作 */\n")
		} else {
			pin := strings.TrimSpace(b.Params["pin"])
			if pin == "" {
				pin = c.DefaultPin
			}
			bus := strings.TrimSpace(b.Params["bus"])
			if bus == "" {
				bus = firstNonEmpty(c.DefaultBus, "GPIO")
			}
			addr := strings.TrimSpace(b.Params["address"])
			if addr == "" {
				addr = firstNonEmpty(c.DefaultAddr, "-")
			}
			label := map[int]string{0: "低功耗睡眠", 1: "深度睡眠", 2: "唤醒"}[action]
			if model != "" {
				out.WriteString(fmt.Sprintf("%stile_component_power_model(%d, %s, %d, %s, %s, %s, %d); /* %s %s */\n", pad,
					componentDriverID(c.ID), cStringLit(model), action, cStringLit(pin), cStringLit(bus), cStringLit(addr), ms, label, model))
			} else {
				out.WriteString(fmt.Sprintf("%stile_component_power(%d, %d, %s, %s, %s, %d); /* %s */\n", pad,
					componentDriverID(c.ID), action, cStringLit(pin), cStringLit(bus), cStringLit(addr), ms, label))
			}
		}
	case "power.lowpower":
		mode := 1
		switch b.Params["mode"] {
		case "浅睡眠 SLEEP（任意中断）":
			mode = 0
		case "待机 STANDBY（最低功耗）":
			mode = 2
		case "仅 WFI 等待中断":
			mode = 3
		}
		wake := 0
		switch b.Params["wake_source"] {
		case "RTC 定时唤醒":
			wake = 1
		case "串口中断唤醒":
			wake = 2
		case "任意中断":
			wake = 3
		}
		edge := 0
		switch b.Params["wake_edge"] {
		case "下降沿":
			edge = 1
		case "双边沿":
			edge = 2
		}
		ms := cIntValue(b.Params["duration_ms"], 5000)
		if ms < 0 {
			ms = 0
		}
		restore := 0
		if b.Params["restore_clock"] != "否" {
			restore = 1
		}
		pin := strings.TrimSpace(b.Params["wake_pin"])
		if pin == "" {
			pin = "PA0"
		}
		out.WriteString(fmt.Sprintf("%stile_mcu_low_power_enter(%d, %d, %d, %s, %du, %d); /* %s · %s */\n", pad, mode, wake, edge, cStringLit(pin), ms, restore, b.Params["mode"], b.Params["wake_source"]))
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
	case "math.clamp":
		id := sanitizeCIdent(b.ID)
		v := g.addVar(b.Params["variable"])
		out.WriteString(fmt.Sprintf("%s{\n%s    double clamp_v_%s = (double)(%s);\n%s    double clamp_lo_%s = (double)(%s);\n%s    double clamp_hi_%s = (double)(%s);\n%s    if (clamp_lo_%s > clamp_hi_%s) { double t = clamp_lo_%s; clamp_lo_%s = clamp_hi_%s; clamp_hi_%s = t; }\n%s    if (clamp_v_%s < clamp_lo_%s) clamp_v_%s = clamp_lo_%s;\n%s    if (clamp_v_%s > clamp_hi_%s) clamp_v_%s = clamp_hi_%s;\n%s    %s = (int)(clamp_v_%s + (clamp_v_%s >= 0.0 ? 0.5 : -0.5));\n%s}\n",
			pad, pad, id, cExpr(b.Params["value"]), pad, id, cExpr(b.Params["min"]), pad, id, cExpr(b.Params["max"]),
			pad, id, id, id, id, id, id,
			pad, id, id, id, id,
			pad, id, id, id, id,
			pad, v, id, id, pad))
	case "math.map":
		id := sanitizeCIdent(b.ID)
		v := g.addVar(b.Params["variable"])
		out.WriteString(fmt.Sprintf("%s{\n%s    double map_span_%s = (double)(%s) - (double)(%s);\n%s    double map_v_%s = (double)(%s);\n%s    double map_omin_%s = (double)(%s);\n%s    double map_omax_%s = (double)(%s);\n%s    if (map_span_%s == 0.0) map_span_%s = 1.0;\n%s    map_v_%s = ((map_v_%s - (double)(%s)) * (map_omax_%s - map_omin_%s) / map_span_%s) + map_omin_%s;\n%s    if (map_omin_%s > map_omax_%s) { double t = map_omin_%s; map_omin_%s = map_omax_%s; map_omax_%s = t; }\n",
			pad, pad, id, cExpr(b.Params["in_max"]), cExpr(b.Params["in_min"]), pad, id, cExpr(b.Params["value"]),
			pad, id, cExpr(b.Params["out_min"]), pad, id, cExpr(b.Params["out_max"]),
			pad, id, id,
			pad, id, id, cExpr(b.Params["in_min"]), id, id, id, id,
			pad, id, id, id, id, id, id))
		if !strings.HasPrefix(strings.TrimSpace(b.Params["clamp"]), "否") {
			out.WriteString(fmt.Sprintf("%s    if (map_v_%s < map_omin_%s) map_v_%s = map_omin_%s;\n%s    if (map_v_%s > map_omax_%s) map_v_%s = map_omax_%s;\n",
				pad, id, id, id, id, pad, id, id, id, id))
		}
		out.WriteString(fmt.Sprintf("%s    %s = (int)(map_v_%s + (map_v_%s >= 0.0 ? 0.5 : -0.5));\n%s}\n", pad, v, id, id, pad))
	case "signal.filter":
		v := g.addFilterResultVar(b.Params["variable"])
		expr := cExpr(b.Params["value"])
		modeLabel := strings.TrimSpace(b.Params["mode"])
		if modeLabel == "" {
			modeLabel = "一阶低通 EMA"
		}
		alpha := cFloatValue(b.Params["alpha"], 0.20)
		threshold := cFloatValue(b.Params["threshold"], 1.0)
		id := sanitizeCIdent(b.ID)
		switch {
		case strings.Contains(modeLabel, "死区") || strings.Contains(strings.ToLower(modeLabel), "deadband"):
			slot := g.filterSlot(b)
			out.WriteString(fmt.Sprintf("%s%s = tile_filter_deadband((float)(%s), %s, &g_tile_filter_states[%d]);\n",
				pad, v, expr, threshold, slot))
		case strings.Contains(modeLabel, "去极值") || strings.Contains(modeLabel, "均值") || strings.Contains(strings.ToLower(modeLabel), "trim"):
			out.WriteString(fmt.Sprintf("%s{\n%s    float filt_s_%s[8];\n%s    int filt_i_%s;\n%s    for (filt_i_%s = 0; filt_i_%s < 8; ++filt_i_%s) { filt_s_%s[filt_i_%s] = (float)(%s); }\n%s    %s = tile_filter_trimmed(filt_s_%s, 8, 2);\n%s}\n",
				pad, pad, id, pad, id, pad, id, id, id, id, id, expr, pad, v, id, pad))
		default:
			slot := g.filterSlot(b)
			out.WriteString(fmt.Sprintf("%s%s = tile_filter_ema((float)(%s), %s, &g_tile_filter_states[%d]);\n",
				pad, v, expr, alpha, slot))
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
	case "wifi.sta_connect", "http.request", "json.get_string", "json.get_number", "lvgl.init", "lvgl.image", "lvgl.label", "lvgl.label_set":
		emitESPIDFBlock(&out, g, b, pad)
	case "esp8266.wifi_connect", "esp8266.tcp_connect", "esp8266.tcp_send", "esp8266.udp_send", "esp8266.http_request", "esp8266.mqtt_publish":
		emitESP8266Block(&out, g, b, pad)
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
		if matchedFirst {
			break
		}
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
	mainSrc.WriteString("/*\n")
	mainSrc.WriteString(" * Project: " + g.proj.Name + "\n")
	mainSrc.WriteString(" * Chip:    " + g.proj.Chip + "\n")
	mainSrc.WriteString(" */\n")
	mainSrc.WriteString("#include \"tile_hal.h\"\n")
	mainSrc.WriteString("#include \"board_pins.h\"\n")
	mainSrc.WriteString("#include \"tile_app_config.h\"\n")
	mainSrc.WriteString("#include \"blocks.h\"\n")
	if g.usesOLED {
		mainSrc.WriteString("#include \"oled.h\"\n")
	}
	if g.usesLocker {
		mainSrc.WriteString("#include \"tile_locker.h\"\n")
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
		/* Built-in templates embed shared helper functions in global C
		 * blocks; a template may include both greenhouse and charging
		 * filters while only calling one of them. */
		mainSrc.WriteString("#if defined(__GNUC__) || defined(__clang__)\n#pragma GCC diagnostic push\n#pragma GCC diagnostic ignored \"-Wunused-function\"\n#endif\n")
		for _, gc := range g.globalCode {
			mainSrc.WriteString(fixExcessArrayInitializers(gc) + "\n")
		}
		mainSrc.WriteString("#if defined(__GNUC__) || defined(__clang__)\n#pragma GCC diagnostic pop\n#endif\n")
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
	b.WriteString("#ifndef TILE_BLOCKS_H\n#define TILE_BLOCKS_H\n\n")
	b.WriteString("#include <stdint.h>\n")
	b.WriteString("#include <stdbool.h>\n")
	b.WriteString("#include <string.h>\n")
	if g.usesSnprintf {
		b.WriteString("#include <stdio.h>\n")
	}
	b.WriteString("#include \"tile_hal.h\"\n")
	b.WriteString("#include \"tile_app_config.h\"\n")
	if g.usesSignalFilter {
		b.WriteString(signalFilterHeaderSource())
		if len(g.filterSlotOrder) > 0 {
			b.WriteString(fmt.Sprintf("extern tile_filter_state_t g_tile_filter_states[%d];\n", len(g.filterSlotOrder)))
		}
	}
	if g.usesOLED {
		b.WriteString("#include \"oled.h\"\n")
	}
	if g.usesLocker {
		b.WriteString("#include \"tile_locker.h\"\n")
	}
	if g.usesESP8266Net {
		// updated 2026-12-26: esp8266.* 积木调用 tile_esp8266_* API，需在 blocks.h 包含端口声明
		b.WriteString("#include \"tile_esp8266_port.h\"\n")
	}
	if len(g.oledImages) > 0 {
		b.WriteString("#include \"oled_image.h\"\n")
	}
	if g.usesControlRuntime {
		b.WriteString(tileControlRuntimeHeader())
	}
	if g.usesBLDC {
		b.WriteString("#include \"tile_bldc.h\"\n")
	}
	if g.usesLoRaMulti {
		b.WriteString("#include \"tilemcu_lora_multi.h\"\n")
	}
	for _, m := range ListModules() {
		if g.usedModules[m.Name] {
			b.WriteString("#include \"" + ModuleHeaderFile(m) + "\"\n")
		}
	}
	if g.usesLoRaMeshRuntime {
		b.WriteString(g.loraMeshRuntimeHeader())
	}
	b.WriteString(floatX10HeaderHelper)
	if g.usesATHTTP {
		b.WriteString("\n/* Ai-M61-32S / ESP AT HTTP 非阻塞接口（RX 环形缓冲 + 按行 JSON 接收） */\n")
		b.WriteString("int tile_at_http_request(const char *instance, const char *host, int port, const char *path, int timeout_ms);\n")
		b.WriteString("int tile_at_http_poll(const char *instance, char *resp, int resp_len);\n")
	}
	b.WriteString("\n/* 流程变量 */\n")
	if len(g.vars) == 0 {
		b.WriteString("/* （无） */\n")
	} else {
		for _, v := range g.vars {
			b.WriteString("extern " + g.varCType(v) + " " + v + ";\n")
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
			b.WriteString(fmt.Sprintf("extern char %s[%d];\n", v, g.bufferSize(v)))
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
	b.WriteString("#include \"blocks.h\"\n\n")
	if g.usesSignalFilter {
		b.WriteString(signalFilterRuntimeSource())
		b.WriteString("\n")
		if len(g.filterSlotOrder) > 0 {
			b.WriteString(fmt.Sprintf("tile_filter_state_t g_tile_filter_states[%d];\n\n", len(g.filterSlotOrder)))
		}
	}
	b.WriteString("/* 流程变量定义 */\n")
	if len(g.vars) == 0 {
		b.WriteString("/* （无流程变量） */\n")
	} else {
		for _, v := range g.vars {
			if g.definedElsewhere[v] {
				b.WriteString("/* " + v + " 已在业务代码 / 全局代码中定义 */\n")
			} else {
				b.WriteString(g.varCType(v) + " " + v + " = " + g.varCInit(v) + ";\n")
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
			b.WriteString(fmt.Sprintf("char %s[%d] = {0};\n", v, g.bufferSize(v)))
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
	if g.usesKey {
		src = append(src, "Core/Src/tile_key.c")
	}
	if g.usesVision {
		src = append(src, "Core/Src/tile_vision.c")
	}
	if g.usesTDS {
		src = append(src, "Core/Src/tile_tds.c")
	}
	if g.usesTJC {
		src = append(src, "Core/Src/tile_tjc.c")
	}
	if g.usesRF24Link {
		src = append(src, "Core/Src/tile_rf24.c")
	}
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
	return fmt.Sprintf(`# Host simulation build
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
	extra := ""
	if g.usesKey {
		extra += "\n    Core/Src/tile_key.c"
	}
	if g.usesVision {
		extra += "\n    Core/Src/tile_vision.c"
	}
	if g.usesTDS {
		extra += "\n    Core/Src/tile_tds.c"
	}
	if g.usesTJC {
		extra += "\n    Core/Src/tile_tjc.c"
	}
	if g.usesRF24Link {
		extra += "\n    Core/Src/tile_rf24.c"
	}
	return `cmake_minimum_required(VERSION 3.16)
project(tilemcu_generated C)
set(CMAKE_C_STANDARD 11)
add_executable(tilemcu_sim
    Core/Src/main.c
    Core/Src/blocks.c
    Core/Src/tile_platform.c` + extra + `)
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
	b.WriteString("- 目标芯片：" + name + "\n")
	if core != "" {
		b.WriteString("- 内核：" + core + "\n")
	}
	target := EffectiveExportTarget(g.proj)
	b.WriteString("- 导出目标平台：" + ExportTargetLabel(target) + "（只生成该目标对应工程文件）\n")
	b.WriteString(fmt.Sprintf("- 子程序数：%d，代码块：%d，流程变量：%d\n", len(g.proj.Routines), g.proj.TotalBlocks(), len(g.vars)))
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
	b.WriteString("- `drivers/*.h`：对应模块的硬件驱动头文件。\n")
	if g.usesKey {
		b.WriteString("- `Core/Src/tile_key.c`：独立按键 / 矩阵键盘运行时（软件消抖、短按/长按/双击、组合键）\n")
	}
	if g.usesVision {
		b.WriteString("- `Core/Src/tile_vision.c`：MaixCam 单目测距帧解析运行时（拆包/粘包缓冲、非法帧过滤）\n")
	}
	if g.usesTDS {
		b.WriteString("- `Core/Src/tile_tds.c`：双路 UART TDS 传感器运行时（查询命令发送、11 字节 AA..AB 帧解析、拆包/粘包与坏帧重同步）\n")
	}
	if g.usesTJC {
		b.WriteString("- `Core/Src/tile_tjc.c`：陶晶驰 TJC 串口屏指令运行时（自动附加 0xFF 0xFF 0xFF 结束符）\n")
	}
	if g.usesRF24Link {
		b.WriteString("- `Core/Src/tile_rf24.c`：nRF24L01 可靠链路运行时（CRC16 帧、ACK、重试、节点表、信号质量）\n")
	}
	b.WriteString("\n## 构建与运行（主机仿真）\n\n")
	hostSrc := "Core/Src/main.c Core/Src/blocks.c Core/Src/tile_platform.c"
	if g.usesKey {
		hostSrc += " Core/Src/tile_key.c"
	}
	if g.usesVision {
		hostSrc += " Core/Src/tile_vision.c"
	}
	if g.usesTDS {
		hostSrc += " Core/Src/tile_tds.c"
	}
	if g.usesTJC {
		hostSrc += " Core/Src/tile_tjc.c"
	}
	if g.usesRF24Link {
		hostSrc += " Core/Src/tile_rf24.c"
	}
	b.WriteString("```bash\nmake run\n# 或\ngcc -std=c11 -Wall -Wextra -ICore/Inc -Idrivers " + hostSrc + " -o tilemcu_sim\n```\n\n")
	b.WriteString("## 按当前导出目标构建\n\n")
	switch target {
	case "keil":
		b.WriteString("用 Keil uVision 打开 `MDK-ARM/" + sanitizeFileBase(g.proj.Name) + ".uvprojx`，工程已配置启动文件、分散加载 `.sct` 与内存布局，直接 Build 即可。\n\n")
	case "cmake":
		b.WriteString("```bash\ncmake -B build -G Ninja -DCMAKE_TOOLCHAIN_FILE=cmake/arm-none-eabi-gcc.cmake\ncmake --build build\n```\n\n")
	case "makefile":
		b.WriteString("```bash\nmake          # GNU Arm GCC 交叉构建\nmake sim      # 主机仿真\n```\n\n")
	case "iar":
		b.WriteString("用 IAR Embedded Workbench 打开 `EWARM/" + sanitizeFileBase(g.proj.Name) + ".eww`（工作区）和 `EWARM/" + sanitizeFileBase(g.proj.Name) + ".ewp`（工程），已配置芯片、宏、IncludePath、启动文件与 `.icf` 链接配置，直接 Make 即可。\n\n")
	case "stm32cubeide":
		b.WriteString("用 STM32CubeIDE 通过 File → Open Projects from File System 打开本目录（`.project` + `.cproject`），工程已配置 MCU ARM GCC 工具链、IncludePath、宏、优化等级与链接脚本，直接 Build 即可。\n\n")
	case "mounriver":
		b.WriteString("用 MounRiver Studio 2/3 打开 `" + sanitizeFileBase(g.proj.Name) + ".wvproj`（或 Import Existing Projects into Workspace），工程已配置 GNU MCU RISC-V GCC 工具链、IncludePath、宏、优化等级与 RISC-V 链接脚本，直接 Build 后在 `obj/` 生成 `.elf` / `.hex`，并可通过 `.template` 用 WCH-Link 下载。\n\n")
	case "platformio":
		b.WriteString("用 VSCode 安装 PlatformIO IDE 扩展后打开本目录，或执行 `pio run` / `pio run -t upload`；配置文件为 `platformio.ini`。\n\n")
	case "vscode":
		b.WriteString("用 VS Code 打开本目录，安装 C/C++ 扩展后按 `Ctrl+Shift+B` 执行 `.vscode/tasks.json` 中的编译任务；Cortex-M 可配合 Cortex-Debug 按 F5 调试。\n\n")
	case "ses":
		b.WriteString("用 SEGGER Embedded Studio 打开 `" + sanitizeFileBase(g.proj.Name) + ".emProject`，选择 Debug / Release 直接 Build（F7），默认使用 J-Link + SWD 调试。\n\n")
	case "eclipse-cdt":
		b.WriteString("在 Eclipse CDT / MCUXpresso IDE / e² studio / RT-Thread Studio / CCS 中通过 File → Import → Existing Projects into Workspace 导入本目录（`.project` + `.cproject` + `Makefile`）。\n\n")
	case "microchipstudio":
		b.WriteString("用 Microchip Studio 7 打开 `" + sanitizeFileBase(g.proj.Name) + ".atsln`，选择 Debug / Release 后 Build（F7）。\n\n")
	case "source":
		b.WriteString("当前为「仅源码」导出：不包含任何 IDE 工程文件。将 `Core/Inc`、`Core/Src`、`Drivers`（或 SDK）与 `.ld` 链接脚本导入 VSCode + STM32VSCode / CMake / 自建 Make 等环境即可编译。\n\n")
	}
	b.WriteString("## 烧录到真实 MCU\n\n")
	b.WriteString("1. 在目标工程中保留 `Core/Inc/tile_hal.h`、`Core/Src/main.c`、`Core/Src/blocks.c`、`Core/Inc/blocks.h`、`drivers/*.h`。\n")
	b.WriteString("2. 用目标芯片 SDK（STM32 HAL/LL、ESP-IDF、ASR SDK、Telink SDK、STC 头文件等）实现 `tile_platform.c` 中的 `tile_*` 函数，或直接写一个适配文件替换它。\n")
	b.WriteString("3. 将 Ai-Thinker 官方驱动文件加入工程，并替换 `drivers/*.h` 的桩函数实现。\n")
	b.WriteString("4. 如需更换目标平台，在 TileMCU 的「工程设置」或「导出设置」里切换后重新导出即可。\n")
	return b.String()
}
