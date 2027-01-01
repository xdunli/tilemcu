package main

import (
	"fmt"
	"strings"
)

// VarDef is a user-created project variable. Variables are declared once at
// file scope in blocks.c and can then be picked (or typed by hand) in every
// block that writes a result variable.
type VarDef struct {
	Name    string `json:"name"`
	Type    string `json:"type,omitempty"`
	Init    string `json:"init,omitempty"`
	Comment string `json:"comment,omitempty"`
}

var userVarTypeOptions = []string{"int", "uint32_t", "int32_t", "float", "double", "bool"}

func normalizeVarType(raw string) string {
	t := strings.TrimSpace(raw)
	switch strings.ToLower(t) {
	case "", "int", "int32", "整型", "整数", "有符号整型":
		return "int"
	case "uint", "uint32", "uint32_t", "unsigned", "unsigned int", "无符号", "无符号整型":
		return "uint32_t"
	case "int32_t", "signed", "signed int", "有符号32位":
		return "int32_t"
	case "float", "float32", "浮点", "单精度浮点":
		return "float"
	case "double", "float64", "双精度浮点":
		return "double"
	case "bool", "_bool", "boolean", "布尔":
		return "bool"
	}
	return "int"
}

// cType returns a safe C type for a project variable.
func normalizeVarInit(typ, raw string) string {
	v := strings.TrimSpace(raw)
	if typ == "bool" {
		if v == "" {
			return "false"
		}
		switch strings.ToLower(v) {
		case "0", "false", "off":
			return "false"
		case "1", "true", "on":
			return "true"
		default:
			return cExpr(v)
		}
	}
	if v == "" {
		if typ == "float" || typ == "double" {
			return "0.0"
		}
		return "0"
	}
	if typ == "float" && !strings.HasSuffix(strings.ToLower(v), "f") {
		return "(" + cExpr(v) + ")"
	}
	return cExpr(v)
}

// NormalizeVariables sanitizes names/types of project-level user variables.
func (p *Project) NormalizeVariables() {
	if p == nil {
		return
	}
	seen := map[string]bool{}
	out := make([]VarDef, 0, len(p.Variables))
	for _, v := range p.Variables {
		name := sanitizeInstanceName(v.Name)
		if name == "" {
			name = cVarName(v.Name)
		}
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		v.Name = name
		v.Type = normalizeVarType(v.Type)
		v.Init = normalizeVarInit(v.Type, v.Init)
		v.Comment = strings.TrimSpace(v.Comment)
		out = append(out, v)
	}
	p.Variables = out
}

// AddVariable creates (or updates) a project-level user variable.
func (p *Project) AddVariable(name, typ, init, comment string) (*VarDef, bool) {
	if p == nil {
		return nil, false
	}
	clean := sanitizeInstanceName(name)
	if clean == "" {
		return nil, false
	}
	typ = normalizeVarType(typ)
	init = normalizeVarInit(typ, init)
	for i := range p.Variables {
		if p.Variables[i].Name == clean {
			p.Variables[i].Type = typ
			p.Variables[i].Init = init
			p.Variables[i].Comment = strings.TrimSpace(comment)
			return &p.Variables[i], false
		}
	}
	p.Variables = append(p.Variables, VarDef{Name: clean, Type: typ, Init: init, Comment: strings.TrimSpace(comment)})
	return &p.Variables[len(p.Variables)-1], true
}

// RemoveVariable deletes a project-level variable declaration. Blocks that
// still reference it keep compiling because codegen falls back to `int`.
func (p *Project) RemoveVariable(name string) bool {
	if p == nil {
		return false
	}
	clean := sanitizeInstanceName(name)
	out := p.Variables[:0]
	found := false
	for _, v := range p.Variables {
		if v.Name == clean {
			found = true
			continue
		}
		out = append(out, v)
	}
	p.Variables = out
	return found
}

// UserVar returns the declared variable definition by name.
func (p *Project) UserVar(name string) *VarDef {
	if p == nil {
		return nil
	}
	clean := sanitizeInstanceName(name)
	for i := range p.Variables {
		if p.Variables[i].Name == clean {
			return &p.Variables[i]
		}
	}
	return nil
}

// VariableCandidates lists every variable name available in the project:
// project-level variables first, then var.define blocks and block result
// variables. The list is deduplicated in discovery order.
func (p *Project) VariableCandidates() []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(raw string) {
		n := sanitizeInstanceName(raw)
		if n == "" {
			n = cVarName(raw)
		}
		if n == "" || seen[n] {
			return
		}
		seen[n] = true
		out = append(out, n)
	}
	if p == nil {
		return out
	}
	for _, v := range p.Variables {
		add(v.Name)
	}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			base := blockBaseType(b.Type)
			if base == "var.define" {
				add(b.Params["name"])
			}
			for _, k := range blockResultVarKeys(base) {
				add(b.Params[k])
			}
			switch base {
			case "flow.set", "flow.add", "bit.op", "math.op", "time.millis":
				add(b.Params["variable"])
			case "string.op":
				if strings.HasPrefix(b.Params["op"], "strlen") {
					add(b.Params["variable"])
				}
			}
		}
	}
	return out
}

// variableDisplayHint is shown in the inspector under variable fields.
func variableDisplayHint(p *Project, current string) string {
	if p == nil {
		return ""
	}
	if v := p.UserVar(current); v != nil {
		return fmt.Sprintf("已声明：%s %s = %s", v.Type, v.Name, v.Init)
	}
	if strings.TrimSpace(current) == "" {
		return ""
	}
	return "未声明，将按 int 生成"
}

// lookupUserVarType returns the C type/initializer for a predeclared variable.
func (p *Project) lookupUserVarType(name string) (string, string, bool) {
	if p == nil {
		return "", "", false
	}
	clean := sanitizeInstanceName(name)
	for _, v := range p.Variables {
		if v.Name == clean {
			return normalizeVarType(v.Type), v.Init, true
		}
	}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if blockBaseType(b.Type) == "var.define" && sanitizeInstanceName(b.Params["name"]) == clean {
				typ := normalizeVarType(b.Params["type"])
				return typ, normalizeVarInit(typ, b.Params["init"]), true
			}
		}
	}
	return "", "", false
}
