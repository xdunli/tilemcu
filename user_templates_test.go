package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUserProjectTemplateSaveLoadBuildAndDelete(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())

	p := NewProject("环境监测底座", "STM32F103C8T6")
	p.Description = "项目原始描述"
	p.ExportDir = `D:\old-export`
	p.AIChat = []AIChatMessage{{Role: "user", Content: "hello"}}
	p.AIDebug = []AIDebugTurn{{Kind: "send"}}
	p.Variables = []VarDef{{Name: "temp_c", Type: "float", Init: "0"}}
	p.Routines[0].Blocks = append(p.Routines[0].Blocks, &Block{
		ID: "b1", Type: "gpio.init", Label: "LED 初始化",
		X: 12, Y: 24, Params: map[string]string{"pin": "PA5"},
	})

	u, list, err := SaveCurrentProjectAsUserTemplate(p, "带 LED 的底座", "可复用的底座工程")
	if err != nil {
		t.Fatalf("save user template: %v", err)
	}
	if len(list) != 1 || u.ID != "ut1" || u.Name != "带 LED 的底座" {
		t.Fatalf("unexpected saved list: %+v", list)
	}
	if u.Chip != "STM32F103C8T6" || u.Description != "可复用的底座工程" {
		t.Fatalf("unexpected metadata: %+v", u)
	}
	if u.Project == nil || u.Project.ExportDir != "" || len(u.Project.AIChat) != 0 || len(u.Project.AIDebug) != 0 {
		t.Fatalf("transient project state should be stripped from snapshot: %+v", u.Project)
	}
	if _, err := os.Stat(filepath.Join(tileMCUConfigDir(), userTemplatesConfigName)); err != nil {
		t.Fatalf("template file not written: %v", err)
	}

	// Persisted reload and template adapter should expose a usable project.
	loaded := LoadUserProjectTemplates()
	if len(loaded) != 1 || loaded[0].Name != "带 LED 的底座" {
		t.Fatalf("reload failed: %+v", loaded)
	}
	pt := UserProjectTemplateToProjectTemplate(loaded[0])
	if !ProjectTemplateIsUserTemplate(pt) || UserTemplateIDFromTemplate(pt) != "ut1" {
		t.Fatalf("unexpected template id mapping: %+v", pt)
	}
	if pt.Category != TemplateCategoryMine || pt.Badge != "我的模板" || pt.Chip != "STM32F103C8T6" {
		t.Fatalf("unexpected presentation metadata: %+v", pt)
	}
	built := pt.Build()
	if built == nil || built.Name != "带 LED 的底座" || built.Description != "可复用的底座工程" {
		t.Fatalf("unexpected built project: %+v", built)
	}
	if len(built.Routines) != 1 || len(built.Routines[0].Blocks) != 1 || built.Routines[0].Blocks[0].Params["pin"] != "PA5" {
		t.Fatalf("built project lost blocks: %+v", built.Routines)
	}
	if built.ExportDir != "" || len(built.AIChat) != 0 || len(built.Variables) != 1 {
		t.Fatalf("built project has wrong transient state: %+v", built)
	}

	// Mutating the built copy must not affect subsequent builds or stored data.
	built.Routines[0].Blocks[0].Params["pin"] = "PB12"
	builtAgain := pt.Build()
	if builtAgain.Routines[0].Blocks[0].Params["pin"] != "PA5" {
		t.Fatalf("template snapshot was mutated through built project")
	}

	// Duplicate names are rejected.
	if _, _, err := SaveCurrentProjectAsUserTemplate(p, "带 LED 的底座", ""); err == nil {
		t.Fatalf("duplicate name should fail")
	}
	if _, _, err := SaveCurrentProjectAsUserTemplate(p, "   ", ""); err == nil {
		t.Fatalf("empty name should fail")
	}
	if _, _, err := SaveCurrentProjectAsUserTemplate(p, strings.Repeat("长", maxUserTemplateName+1), ""); err == nil {
		t.Fatalf("too long name should fail")
	}

	// Metadata edit and delete.
	edited, list, err := UpdateUserProjectTemplateMeta("ut1", "重命名底座", "新说明")
	if err != nil || edited.Name != "重命名底座" || edited.Project == nil {
		t.Fatalf("update meta failed: %+v err=%v", edited, err)
	}
	if list[0].Project.Routines[0].Blocks[0].Params["pin"] != "PA5" {
		t.Fatalf("metadata edit changed project snapshot")
	}
	list, err = DeleteUserProjectTemplate("ut1")
	if err != nil || len(list) != 0 {
		t.Fatalf("delete failed: list=%+v err=%v", list, err)
	}
	if len(LoadUserProjectTemplates()) != 0 {
		t.Fatalf("delete was not persisted")
	}
	if _, err := DeleteUserProjectTemplate("missing"); err == nil {
		t.Fatalf("deleting missing template should fail")
	}
}

func TestUserProjectTemplateSummaryAndSanitize(t *testing.T) {
	base, err := cloneProjectForUserTemplate(NewProject("demo", "STM32F103C8T6"))
	if err != nil {
		t.Fatalf("clone: %v", err)
	}
	u := UserProjectTemplate{Name: "  我的工程  ", Project: base}
	if got := userTemplateSummary(u); !strings.Contains(got, "STM32F103C8T6") || !strings.Contains(got, "1 个子程序") {
		t.Fatalf("unexpected fallback summary: %q", got)
	}
	list := sanitizeUserProjectTemplates([]UserProjectTemplate{
		{ID: "dup", Name: "A", Project: base},
		{ID: "dup", Name: "B", Project: base},
		{Name: "", Project: base},
		{Name: "noProject"},
	})
	if len(list) != 2 {
		t.Fatalf("expected 2 valid templates, got %d", len(list))
	}
	if list[0].ID == list[1].ID || list[1].ID == "" {
		t.Fatalf("duplicate ids not repaired: %+v", list)
	}
	if list[0].Chip != "STM32F103C8T6" {
		t.Fatalf("chip not filled from project: %+v", list[0])
	}
}
