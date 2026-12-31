package main

import (
	"strings"
	"testing"
)

func TestRenameProjectVariableUpdatesAllReferences(t *testing.T) {
	p := NewProject("rename-test", "STM32F103C8T6")
	p.AddVariable("temp_c", "int", "0", "温度")
	p.AddVariable("limit", "int", "temp_c + 10", "上限")
	r := p.Main()
	add := func(typ string, params map[string]string) *Block {
		b := p.AddBlock(r, typ, 0, 0)
		if b == nil {
			t.Fatalf("add block %s failed", typ)
		}
		for k, v := range params {
			b.Params[k] = v
		}
		return b
	}
	cond := add("flow.if", map[string]string{"condition": "temp_c > limit && temperature > 0"})
	cond.Label = "判断 temp_c 是否过高"
	set := add("flow.set", map[string]string{"variable": "temp_c", "value": "temp_c + 1"})
	show := add("oled.show", map[string]string{"text": "temp_c", "mode": "动态文本"})
	send := add("uart.send", map[string]string{"data": "temp_c=%d\r\n", "args": "temp_c, limit"})
	loop := add("flow.for", map[string]string{"init": "temp_c = 0", "condition": "temp_c < limit", "step": "temp_c++"})
	def := add("var.define", map[string]string{"name": "temp_c", "type": "int", "init": "1"})
	_ = set
	p.BusinessCode = "int helper(int temp_c) { return temp_c + 1; }\nint other = temp_c_extra;"
	p.ExtraSources = map[string]string{
		"extra/main.c": "int read_temp(void) { return temp_c + temp_c_backup; }\n",
	}

	n, err := renameProjectVariable(p, "temp_c", "board_temp")
	if err != nil {
		t.Fatalf("rename failed: %v", err)
	}
	if n == 0 {
		t.Fatal("expected references to be replaced")
	}
	if p.Variables[0].Name != "board_temp" {
		t.Fatalf("variable not renamed: %+v", p.Variables[0])
	}
	if p.Variables[1].Init != "board_temp + 10" {
		t.Fatalf("variable initializer not updated: %q", p.Variables[1].Init)
	}
	if got := cond.Params["condition"]; got != "board_temp > limit && temperature > 0" {
		t.Fatalf("condition = %q", got)
	}
	if cond.Label != "判断 temp_c 是否过高" {
		t.Fatalf("display label should stay unchanged, got %q", cond.Label)
	}
	if got := set.Params["variable"]; got != "board_temp" {
		t.Fatalf("flow.set variable = %q", got)
	}
	if got := set.Params["value"]; got != "board_temp + 1" {
		t.Fatalf("flow.set value = %q", got)
	}
	if got := show.Params["text"]; got != "board_temp" {
		t.Fatalf("oled text = %q", got)
	}
	if got := send.Params["data"]; got != "board_temp=%d\r\n" {
		t.Fatalf("uart data = %q", got)
	}
	if got := send.Params["args"]; got != "board_temp, limit" {
		t.Fatalf("uart args = %q", got)
	}
	if got := loop.Params["condition"]; got != "board_temp < limit" {
		t.Fatalf("for condition = %q", got)
	}
	if got := def.Params["name"]; got != "board_temp" {
		t.Fatalf("var.define name = %q", got)
	}
	if !strings.Contains(p.BusinessCode, "int helper(int board_temp) { return board_temp + 1; }") {
		t.Fatalf("business code not updated: %q", p.BusinessCode)
	}
	if !strings.Contains(p.BusinessCode, "temp_c_extra") {
		t.Fatalf("business code partial identifier was overwritten: %q", p.BusinessCode)
	}
	if got := p.ExtraSources["extra/main.c"]; got != "int read_temp(void) { return board_temp + temp_c_backup; }\n" {
		t.Fatalf("extra source not updated safely: %q", got)
	}
	// A second rename must continue to work and the old references must not be
	// matched partially.
	if _, err := renameProjectVariable(p, "board_temp", "temp_avg"); err != nil {
		t.Fatalf("second rename failed: %v", err)
	}
	if got := cond.Params["condition"]; got != "temp_avg > limit && temperature > 0" {
		t.Fatalf("condition after second rename = %q", got)
	}
}

func TestValidateProjectVariableRenameRejectsInvalidNames(t *testing.T) {
	p := NewProject("rename-validate", "STM32F103C8T6")
	p.AddVariable("temp_c", "int", "0", "")
	p.AddVariable("limit", "int", "10", "")
	cases := []struct {
		oldName, newName string
	}{
		{"temp_c", ""},
		{"temp_c", "1bad"},
		{"temp_c", "bad-name"},
		{"temp_c", "int"},
		{"temp_c", "limit"},
		{"missing", "x"},
	}
	for _, tc := range cases {
		if err := validateProjectVariableRename(p, tc.oldName, tc.newName); err == nil {
			t.Errorf("expected error for %q -> %q", tc.oldName, tc.newName)
		}
	}
	if err := validateProjectVariableRename(p, "temp_c", "temp_avg_2"); err != nil {
		t.Errorf("valid name rejected: %v", err)
	}
	if err := validateProjectVariableRename(p, "temp_c", "temp_c"); err != nil {
		t.Errorf("unchanged name should be allowed as no-op: %v", err)
	}
}

func TestAppApplyVariableRenameUpdatesStatus(t *testing.T) {
	p := NewProject("rename-app", "STM32F103C8T6")
	p.AddVariable("count", "int", "0", "")
	r := p.Main()
	if b := p.AddBlock(r, "flow.set", 0, 0); b == nil {
		t.Fatal("add flow.set failed")
	} else {
		b.Params["variable"] = "count"
		b.Params["value"] = "count + 1"
	}
	a := &App{proj: p, curRoutineID: r.ID}
	a.beginVariableRename("count")
	a.varRenameValue = "retry_count"
	a.applyVariableRename()
	if p.Variables[0].Name != "retry_count" {
		t.Fatalf("variable not renamed: %+v", p.Variables[0])
	}
	if !strings.Contains(a.status, "retry_count") {
		t.Fatalf("status not updated: %q", a.status)
	}
	if a.varRenameOld != "" {
		t.Fatalf("rename editor should close after success, got %q", a.varRenameOld)
	}
}
