package main

import (
	"errors"
	"fmt"
	"strings"
)

// validProjectVariableName checks the C identifier rules used by generated
// code (ASCII letters, digits and underscore; no leading digit or C keyword).
func validProjectVariableName(name string) bool {
	if name == "" || cKeywords[name] {
		return false
	}
	for i := 0; i < len(name); i++ {
		ch := name[i]
		if ch >= 0x80 {
			return false
		}
		if i == 0 {
			if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_') {
				return false
			}
			continue
		}
		if !isCIdentPartByte(ch) {
			return false
		}
	}
	return true
}

func isCIdentStartByte(ch byte) bool {
	return ch == '_' || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

func isCIdentPartByte(ch byte) bool {
	return isCIdentStartByte(ch) || (ch >= '0' && ch <= '9')
}

// replaceCIdentTokens replaces identifier tokens while leaving substrings of
// longer identifiers (and comments/string contents other than token matches)
// untouched. It returns the new string and the number of replacements.
func replaceCIdentTokens(s, oldName, newName string) (string, int) {
	if s == "" || oldName == "" || oldName == newName {
		return s, 0
	}
	if !strings.Contains(s, oldName) {
		return s, 0
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	changed := 0
	for i := 0; i < len(s); {
		if !isCIdentStartByte(s[i]) {
			b.WriteByte(s[i])
			i++
			continue
		}
		j := i + 1
		for j < len(s) && isCIdentPartByte(s[j]) {
			j++
		}
		tok := s[i:j]
		if tok == oldName {
			b.WriteString(newName)
			changed++
		} else {
			b.WriteString(tok)
		}
		i = j
	}
	if changed == 0 {
		return s, 0
	}
	return b.String(), changed
}

func validateProjectVariableRename(p *Project, oldName, newName string) error {
	if p == nil {
		return errors.New("当前没有打开工程")
	}
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if oldName == "" {
		return errors.New("原变量名不能为空")
	}
	if newName == "" {
		return errors.New("新变量名不能为空")
	}
	exists := false
	for i := range p.Variables {
		if p.Variables[i].Name == oldName {
			exists = true
		}
		if p.Variables[i].Name != oldName && p.Variables[i].Name == newName {
			return fmt.Errorf("已存在同名变量：%s", newName)
		}
	}
	if !exists {
		return fmt.Errorf("工程变量不存在：%s", oldName)
	}
	if oldName == newName {
		return nil
	}
	if !validProjectVariableName(newName) {
		return errors.New("变量名只能包含字母、数字、下划线，不能以数字开头，也不能使用 C 关键字")
	}
	for _, cand := range p.VariableCandidates() {
		if cand == newName && cand != oldName {
			return fmt.Errorf("与现有变量或积木结果变量重名：%s", newName)
		}
	}
	return nil
}

func variableRenameParamMayHoldReference(blockType, key, value, oldName string) bool {
	if value == oldName {
		return true
	}
	if strings.HasSuffix(key, "_var") {
		return true
	}
	switch key {
	case "variable", "variable_name", "from_var", "to_var", "target_var", "save_to",
		"args", "condition", "value", "expression", "expr", "init", "step",
		"data", "code", "text", "target", "response", "signature", "source",
		"global_code", "case1", "case2", "data1", "data2", "data3", "data4",
		"threshold", "timeout_ms", "duration_ms", "ms", "a", "b", "c":
		return true
	case "name":
		return blockType == "var.define"
	}
	return false
}

// renameProjectVariable renames a declared project variable and updates every
// referencing block parameter, expression, variable initializer, business code
// snippet and extra source file. It returns the number of replaced references.
func renameProjectVariable(p *Project, oldName, newName string) (int, error) {
	if err := validateProjectVariableRename(p, oldName, newName); err != nil {
		return 0, err
	}
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if oldName == newName {
		return 0, nil
	}
	replaced := 0
	for i := range p.Variables {
		v := &p.Variables[i]
		if v.Name == oldName {
			v.Name = newName
		}
		if nv, n := replaceCIdentTokens(v.Init, oldName, newName); n > 0 {
			v.Init = nv
			replaced += n
		}
	}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Params == nil {
				continue
			}
			for k, v := range b.Params {
				if !variableRenameParamMayHoldReference(b.Type, k, v, oldName) {
					continue
				}
				if nv, n := replaceCIdentTokens(v, oldName, newName); n > 0 {
					b.Params[k] = nv
					replaced += n
				}
			}
		}
	}
	if nv, n := replaceCIdentTokens(p.BusinessCode, oldName, newName); n > 0 {
		p.BusinessCode = nv
		replaced += n
	}
	for path, content := range p.ExtraSources {
		if nv, n := replaceCIdentTokens(content, oldName, newName); n > 0 {
			p.ExtraSources[path] = nv
			replaced += n
		}
	}
	return replaced, nil
}

// variableReferenceCount counts identifier references to name across the
// variable table initializers, every block parameter, business code and extra
// source files, using the same rules as renameProjectVariable.
func variableReferenceCount(p *Project, name string) int {
	if p == nil {
		return 0
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return 0
	}
	probe := name + "__probe__"
	total := 0
	for _, v := range p.Variables {
		if _, n := replaceCIdentTokens(v.Init, name, probe); n > 0 {
			total += n
		}
	}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Params == nil {
				continue
			}
			for k, v := range b.Params {
				if !variableRenameParamMayHoldReference(b.Type, k, v, name) {
					continue
				}
				if _, n := replaceCIdentTokens(v, name, probe); n > 0 {
					total += n
				}
			}
		}
	}
	if _, n := replaceCIdentTokens(p.BusinessCode, name, probe); n > 0 {
		total += n
	}
	for _, content := range p.ExtraSources {
		if _, n := replaceCIdentTokens(content, name, probe); n > 0 {
			total += n
		}
	}
	return total
}

// firstVariableReference returns the first routine/block that references name.
func firstVariableReference(p *Project, name string) (string, string) {
	if p == nil {
		return "", ""
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", ""
	}
	probe := name + "__probe__"
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Params == nil {
				continue
			}
			for k, v := range b.Params {
				if !variableRenameParamMayHoldReference(b.Type, k, v, name) {
					continue
				}
				if _, n := replaceCIdentTokens(v, name, probe); n > 0 {
					return r.ID, b.ID
				}
			}
		}
	}
	return "", ""
}

// applyVariableRename applies the inline rename editor in the variable panel.
func (a *App) applyVariableRename() {
	if a == nil || a.proj == nil || strings.TrimSpace(a.varRenameOld) == "" {
		return
	}
	oldName := strings.TrimSpace(a.varRenameOld)
	newName := strings.TrimSpace(a.varRenameValue)
	if newName == oldName {
		a.varRenameOld = ""
		a.varRenameError = ""
		a.varRenameValue = ""
		return
	}
	if err := validateProjectVariableRename(a.proj, oldName, newName); err != nil {
		a.varRenameError = err.Error()
		return
	}
	a.pushUndoWithHistory("重命名变量：" + oldName + " → " + newName)
	n, err := renameProjectVariable(a.proj, oldName, newName)
	if err != nil {
		a.varRenameError = err.Error()
		return
	}
	a.invalidateProjectCaches()
	a.symDirty = true
	a.projectDirty = true
	a.editSessionActive = false
	a.varRenameOld = ""
	a.varRenameValue = ""
	a.varRenameError = ""
	a.refreshBlockBuffersKeepLabel()
	if n > 0 {
		a.status = fmt.Sprintf("已重命名变量 %s → %s，同步更新 %d 处引用", oldName, newName, n)
	} else {
		a.status = fmt.Sprintf("已重命名变量 %s → %s（暂无引用）", oldName, newName)
	}
}

func (a *App) beginVariableRename(oldName string) {
	if a == nil {
		return
	}
	a.varRenameOld = oldName
	a.varRenameValue = oldName
	a.varRenameError = ""
}

func (a *App) cancelVariableRename() {
	if a == nil {
		return
	}
	a.varRenameOld = ""
	a.varRenameValue = ""
	a.varRenameError = ""
}
