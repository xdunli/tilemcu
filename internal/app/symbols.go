package app

import (
	"regexp"
	"sort"
	"strings"
)

// SymbolKind identifies a symbol category in the live graphic symbol table.
type SymbolKind string

const (
	SymVariable   SymbolKind = "variable"
	SymFunction   SymbolKind = "function"
	SymRoutine    SymbolKind = "subroutine"
	SymMacro      SymbolKind = "macro"
	SymModule     SymbolKind = "module"
	SymPin        SymbolKind = "pin"
	SymNativeDecl SymbolKind = "native"
)

// Symbol is one entry of the live symbol table maintained from the graphic
// model, business code, native C blocks and imported function signatures.
type Symbol struct {
	Kind   SymbolKind `json:"kind"`
	Name   string     `json:"name"`
	Detail string     `json:"detail,omitempty"`
	Source string     `json:"source,omitempty"`
}

type SymbolTable struct {
	Variables []Symbol `json:"variables"`
	Functions []Symbol `json:"functions"`
	Routines  []Symbol `json:"routines"`
	Macros    []Symbol `json:"macros"`
	Modules   []Symbol `json:"modules"`
	Pins      []Symbol `json:"pins"`
	Includes  []string `json:"includes"`
	Conflicts []string `json:"conflicts,omitempty"`
	// DefinedInBusiness marks flow variables already declared in file-scope
	// business/native code, so generated blocks.c must not define them twice.
	DefinedInBusiness map[string]bool `json:"-"`
}

var (
	reCInclude = regexp.MustCompile(`(?m)^\s*#\s*include\s*([<"][^>"]+[>"])`)
	reCDefine  = regexp.MustCompile(`(?m)^\s*#\s*define\s+([A-Za-z_][A-Za-z0-9_]*)`)
	reCVarDecl = regexp.MustCompile(`(?m)^\s*(?:static\s+|extern\s+|volatile\s+|const\s+|unsigned\s+|signed\s+|struct\s+)*[A-Za-z_][A-Za-z0-9_]*\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?:=|;|\[)`)
	reCAnyDecl = regexp.MustCompile(`(?m)^\s*(?:static\s+|extern\s+|volatile\s+|const\s+|unsigned\s+|signed\s+)*(?:void|int|char|short|long|float|double|bool|uint8_t|uint16_t|uint32_t|int8_t|int16_t|int32_t|size_t)\s+([A-Za-z_][A-Za-z0-9_]*)\s*\([^;{}]*\)\s*\{`)
)

// BuildSymbolTable derives the live symbol table from the current project.
func BuildSymbolTable(p *Project) *SymbolTable {
	st := &SymbolTable{DefinedInBusiness: map[string]bool{}}
	if p == nil {
		return st
	}
	addUnique := func(list *[]Symbol, s Symbol) {
		if s.Name == "" {
			return
		}
		for _, e := range *list {
			if e.Name == s.Name && e.Kind == s.Kind {
				return
			}
		}
		*list = append(*list, s)
	}
	seenInc := map[string]bool{}
	addInclude := func(raw string) {
		h := strings.TrimSpace(raw)
		if h == "" || seenInc[h] {
			return
		}
		seenInc[h] = true
		st.Includes = append(st.Includes, h)
	}
	scanNativeText := func(text, source string, fileScope bool) {
		if strings.TrimSpace(text) == "" {
			return
		}
		for _, m := range reCInclude.FindAllStringSubmatch(text, -1) {
			addInclude(m[1])
		}
		for _, m := range reCDefine.FindAllStringSubmatch(text, -1) {
			addUnique(&st.Macros, Symbol{Kind: SymMacro, Name: m[1], Source: source})
		}
		if fileScope {
			for _, m := range reCVarDecl.FindAllStringSubmatch(text, -1) {
				name := m[1]
				if cKeywords[name] || name == "return" {
					continue
				}
				st.DefinedInBusiness[name] = true
				addUnique(&st.Variables, Symbol{Kind: SymVariable, Name: name, Detail: "业务/原生代码中定义", Source: source})
			}
			for _, m := range reCAnyDecl.FindAllStringSubmatch(text, -1) {
				name := m[1]
				if cKeywords[name] {
					continue
				}
				addUnique(&st.Functions, Symbol{Kind: SymFunction, Name: name, Detail: "业务代码函数", Source: source})
			}
		}
	}

	scanNativeText(p.BusinessCode, "业务代码", true)
	varSet := map[string]Symbol{}
	addVar := func(name, detail, source string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		if s, ok := varSet[name]; ok {
			if detail != "" && s.Detail == "" {
				s.Detail = detail
				varSet[name] = s
			}
			return
		}
		sym := Symbol{Kind: SymVariable, Name: name, Detail: detail, Source: source}
		varSet[name] = sym
		st.Variables = append(st.Variables, sym)
	}
	macroMap := map[string]string{}
	moduleSet := map[string]Symbol{}
	funcNameSeen := map[string]string{}

	// User-declared project variables appear first in the symbol table.
	for _, v := range p.Variables {
		addVar(v.Name, normalizeVarType(v.Type)+" = "+normalizeVarInit(normalizeVarType(v.Type), v.Init), "用户变量表")
	}

	for _, r := range p.Routines {
		isMain := r.ID == p.MainRoutine
		if !isMain || strings.TrimSpace(r.Signature) != "" {
			fnName := ""
			if strings.TrimSpace(r.Signature) != "" {
				fnName = functionNameFromSignature(r.Signature)
			}
			if fnName == "" {
				fnName = r.Name
			}
			if cKeywords[fnName] {
				fnName = ""
			}
			if fnName != "" {
				kind := SymRoutine
				if r.Imported {
					kind = SymFunction
				}
				addUnique(&st.Routines, Symbol{Kind: kind, Name: fnName, Detail: r.Name, Source: r.SourceRef})
				addUnique(&st.Functions, Symbol{Kind: SymFunction, Name: fnName, Detail: strings.TrimSpace(r.Signature), Source: r.SourceRef})
				if prev, ok := funcNameSeen[fnName]; ok && prev != r.ID {
					st.Conflicts = append(st.Conflicts, "函数名重复："+fnName+"（"+prev+" 与 "+r.ID+"）")
				} else {
					funcNameSeen[fnName] = r.ID
				}
			}
		}
		for _, b := range r.Blocks {
			switch blockBaseType(b.Type) {
			case "var.define":
				addVar(b.Params["name"], normalizeVarType(b.Params["type"])+" = "+firstNonEmpty(b.Params["init"], "0"), BlockLabel(b, p))
			case "flow.set", "flow.add", "bit.op", "math.op":
				addVar(b.Params["variable"], "流程变量", BlockLabel(b, p))
			case "time.millis":
				addVar(b.Params["variable"], "毫秒计时", BlockLabel(b, p))
			case "gpio.read", "adc.read", "uart.recv", "i2c.read", "spi.transfer", "module.recv", "uwb.range",
				"lorawan.join", "lorawan.send", "lorawan.recv", "at.wifi_join", "at.tcp_connect", "at.tcp_send",
				"at.mqtt_publish", "at.http_request", "at.http_poll", "component.read":
				addVar(b.Params["variable"], "外设读取结果", BlockLabel(b, p))
			case "lora.read_signal":
				addVar(b.Params["rssi_var"], "LoRa RSSI", BlockLabel(b, p))
				addVar(b.Params["snr_var"], "LoRa SNR", BlockLabel(b, p))
			case "lora.cad":
				addVar(b.Params["result_var"], "LoRa CAD 检测结果", BlockLabel(b, p))
			case "at.command":
				addVar(b.Params["variable"], "AT 指令结果", BlockLabel(b, p))
				if resp := strings.TrimSpace(b.Params["response"]); resp != "" {
					addVar(resp, "AT 响应缓冲区", BlockLabel(b, p))
				}
			case "string.op":
				addVar(b.Params["target"], "缓冲区 / 数组", BlockLabel(b, p))
				if strings.HasPrefix(b.Params["op"], "strlen") {
					addVar(b.Params["variable"], "字符串长度", BlockLabel(b, p))
				}
			case "macro.define":
				name := strings.TrimSpace(b.Params["name"])
				if name != "" {
					val := b.Params["value"]
					addUnique(&st.Macros, Symbol{Kind: SymMacro, Name: name, Detail: val, Source: r.Name})
					if prev, ok := macroMap[name]; ok && prev != val {
						st.Conflicts = append(st.Conflicts, "宏定义冲突："+name+" = "+prev+" / "+val)
					}
					macroMap[name] = val
				}
			case "cfg.include":
				addInclude(b.Params["header"])
			case "code.global":
				scanNativeText(b.Params["code"], r.Name+" · 全局代码", true)
			case "code.custom", "code.raw":
				scanNativeText(b.Params["code"], r.Name+" · 原生代码块", false)
			case "code.function":
				sig := strings.TrimSpace(b.Params["signature"])
				if fn := functionNameFromSignature(sig); fn != "" {
					addUnique(&st.Functions, Symbol{Kind: SymFunction, Name: fn, Detail: sig, Source: b.Params["source"]})
				}
			case "call.routine":
				if tgt := p.RoutineByID(b.Params["routine"]); tgt != nil {
					addUnique(&st.Routines, Symbol{Kind: SymRoutine, Name: tgt.Name, Detail: tgt.ID, Source: r.Name})
				}
			}
			if strings.HasPrefix(b.Type, "module.") || strings.HasPrefix(b.Type, "lora.") || strings.HasPrefix(b.Type, "lorawan.") || b.Type == "uwb.range" {
				if m := ModuleByName(b.Params["module"]); m != nil {
					moduleSet[m.Name] = Symbol{Kind: SymModule, Name: m.Name, Detail: m.CategoryName + " · " + m.Interface}
				}
			}
		}
	}
	for name, sym := range moduleSet {
		_ = name
		st.Modules = append(st.Modules, sym)
	}
	sort.Slice(st.Modules, func(i, j int) bool { return st.Modules[i].Name < st.Modules[j].Name })
	for _, u := range collectPinUses(p) {
		addUnique(&st.Pins, Symbol{Kind: SymPin, Name: u.Pin, Detail: u.Role + " · " + u.BlockLabel, Source: u.RoutineName})
	}
	for name := range st.DefinedInBusiness {
		if _, ok := varSet[name]; ok {
			// Generator will treat this as an external definition; not a hard
			// conflict, but worth surfacing for awareness.
			_ = name
		}
	}
	// Scan business code macros into macroMap for duplicate diagnostics.
	for _, m := range reCDefine.FindAllStringSubmatch(p.BusinessCode, -1) {
		name := m[1]
		if _, exists := macroMap[name]; exists {
			// No value available here; skip duplicate warning if already declared
			// in graphic macro block (generated config header will dedupe).
			continue
		}
		macroMap[name] = ""
	}
	return st
}

// SymbolCount returns the total number of tracked symbols.
func (st *SymbolTable) SymbolCount() int {
	if st == nil {
		return 0
	}
	return len(st.Variables) + len(st.Functions) + len(st.Routines) + len(st.Macros) + len(st.Modules) + len(st.Pins)
}
