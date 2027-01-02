package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMyTemplatesPickerSaveDialogAndReuse(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.proj = NewProject("测试底板", "STM32F103C8T6")
	a.proj.Description = "带 LED 的测试底板"
	a.proj.Routines[0].Blocks = append(a.proj.Routines[0].Blocks, &Block{
		ID: "b1", Type: "gpio.init", Label: "LED 初始化",
		Params: map[string]string{"pin": "PA5"},
	})
	a.userTemplates = LoadUserProjectTemplates()
	a.templateOpen = true
	a.templateCategory = TemplateCategoryAll

	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	for _, want := range []string{TemplateCategoryMine, "存为我的模板", "模板分类"} {
		if !tt.HasText(want) && !testerContainsText(tt, want) {
			t.Fatalf("template picker missing %q; texts=%v", want, tt.Texts())
		}
	}
	if err := tt.Click("存为我的模板"); err != nil {
		t.Fatalf("click save as my template: %v", err)
	}
	tt.Frame()
	if !a.myTemplateSaveOpen || a.templateOpen {
		t.Fatalf("save dialog state wrong: open=%v picker=%v", a.myTemplateSaveOpen, a.templateOpen)
	}
	for _, want := range []string{"保存为我的模板", "模板名称", "保存模板", "测试底板"} {
		if !tt.HasText(want) && !testerContainsText(tt, want) {
			t.Fatalf("save template dialog missing %q; texts=%v", want, tt.Texts())
		}
	}
	a.myTemplateSaveName = "我的底座模板"
	a.myTemplateSaveDesc = "快速开始新项目"
	if err := tt.Click("保存模板"); err != nil {
		t.Fatalf("click save template: %v", err)
	}
	tt.Frame()
	if a.myTemplateSaveOpen {
		t.Fatalf("save dialog should close after saving")
	}
	if len(a.userTemplates) != 1 || a.userTemplates[0].Name != "我的底座模板" {
		t.Fatalf("saved templates mismatch: %+v", a.userTemplates)
	}
	if !a.templateOpen || a.templateCategory != TemplateCategoryMine {
		t.Fatalf("should return to my templates category: open=%v cat=%q", a.templateOpen, a.templateCategory)
	}
	// Returned picker should show the saved card and allow creating a project.
	tt.Frame()
	if !tt.HasText("我的底座模板") && !testerContainsText(tt, "我的底座模板") {
		t.Fatalf("my template card not shown; texts=%v", tt.Texts())
	}
	all := a.templateCatalogForUI()
	var mine *ProjectTemplate
	for i := range all {
		if all[i].ID == "user-ut1" {
			mine = &all[i]
			break
		}
	}
	if mine == nil || mine.Category != TemplateCategoryMine || mine.Chip != "STM32F103C8T6" {
		t.Fatalf("user template not in picker catalog: %+v", mine)
	}
	built := mine.Build()
	if built == nil || built.Name != "我的底座模板" || built.Description != "快速开始新项目" || len(built.Routines[0].Blocks) != 1 {
		t.Fatalf("built project mismatch: %+v", built)
	}

	// Edit metadata through the dialog.
	a.openTemplateEditDialog("user-ut1")
	if !a.myTemplateSaveOpen || a.myTemplateSaveName != "我的底座模板" {
		t.Fatalf("edit dialog not prefilled: %+v", a)
	}
	a.myTemplateSaveName = "我的底座模板 V2"
	a.confirmTemplateSaveDialog()
	if len(a.userTemplates) != 1 || a.userTemplates[0].Name != "我的底座模板 V2" {
		t.Fatalf("metadata edit did not persist: %+v", a.userTemplates)
	}
	if a.userTemplates[0].Project == nil || len(a.userTemplates[0].Project.Routines[0].Blocks) != 1 {
		t.Fatalf("metadata edit lost project snapshot: %+v", a.userTemplates[0])
	}

	// Delete from the picker menu and verify persistence.
	updated := a.templateCatalogForUI()
	var target ProjectTemplate
	for _, tpl := range updated {
		if tpl.ID == "user-ut1" {
			target = tpl
		}
	}
	a.deleteUserTemplateFromPicker(target)
	if len(a.userTemplates) != 0 || len(LoadUserProjectTemplates()) != 0 {
		t.Fatalf("delete did not clear my templates: %+v", a.userTemplates)
	}
}

func TestMyTemplatesCommandPaletteAndMobileRender(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.userTemplates = nil
	hasCmd := false
	for _, cmd := range a.quickCommandList() {
		if cmd.ID == "save-template" {
			hasCmd = true
			break
		}
	}
	if !hasCmd {
		t.Fatalf("command palette missing save-template command")
	}
	if !a.runQuickCommand("save-template") {
		t.Fatalf("runQuickCommand(save-template) should succeed")
	}
	if !a.myTemplateSaveOpen {
		t.Fatalf("save-template command did not open dialog")
	}
	a.cancelTemplateSaveDialog()

	a.templateOpen = true
	a.templateCategory = TemplateCategoryMine
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if !tt.HasText("存为我的模板") && !testerContainsText(tt, "存为我的模板") {
		t.Fatalf("mobile template picker missing save button; texts=%v", tt.Texts())
	}
	if !tt.HasText("还没有我的模板") && !testerContainsText(tt, "还没有我的模板") {
		t.Fatalf("mobile empty my-templates state missing; texts=%v", tt.Texts())
	}
}

func testerContainsText(tt *ui.Tester, want string) bool {
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, want) {
			return true
		}
	}
	return false
}
