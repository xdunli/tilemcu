package main

import (
	"strings"
	"testing"
)

func TestUserRequested29ProjectsRegistered(t *testing.T) {
	if len(uxProjects) != 29 {
		t.Fatalf("expected 29 user projects, got %d", len(uxProjects))
	}
	byID := map[string]ProjectTemplate{}
	for _, tpl := range ListProjectTemplates() {
		byID[tpl.ID] = tpl
	}
	seen := map[string]bool{}
	for _, spec := range uxProjects {
		if seen[spec.ID] {
			t.Fatalf("duplicate project id %q", spec.ID)
		}
		seen[spec.ID] = true
		tpl, ok := byID[spec.ID]
		if !ok {
			t.Fatalf("%s is missing from ListProjectTemplates()", spec.ID)
		}
		if tpl.Category != TemplateCategoryProjects {
			t.Fatalf("%s category = %q, want %q", spec.ID, tpl.Category, TemplateCategoryProjects)
		}
		p := tpl.Build()
		if p == nil || p.Main() == nil || p.TotalBlocks() == 0 {
			t.Fatalf("%s Build() returned empty project", spec.ID)
		}
		if got := buildPresetTemplateProject(spec.ID); got == nil || got.Main() == nil {
			t.Fatalf("%s buildPresetTemplateProject() returned nil", spec.ID)
		}
	}
}

func TestUserRequested29ProjectsBuildAndCompile(t *testing.T) {
	if len(uxProjects) != 29 {
		t.Fatalf("expected 29 user projects, got %d", len(uxProjects))
	}
	hostGCC := findCompiler("gcc")
	for _, spec := range uxProjects {
		p := buildPresetTemplateProject(spec.ID)
		if p == nil || p.Main() == nil {
			t.Fatalf("%s: project not built", spec.ID)
		}
		if p.TotalBlocks() < 8 {
			t.Fatalf("%s: expected a complete block graph, got %d blocks", spec.ID, p.TotalBlocks())
		}
		gp := GenerateProject(p)
		if len(gp.Files) == 0 {
			t.Fatalf("%s: no generated files", spec.ID)
		}
		if strings.EqualFold(spec.Chip, "ESP32") {
			// ESP32 targets export an ESP-IDF project; host gcc cannot parse
			// ESP-IDF/LVGL headers without the IDF toolchain, so verify export
			// structure instead of a misleading host syntax failure.
			tgp := GenerateProjectForTarget(p)
			ok := false
			for _, f := range tgp.Files {
				if f.Path == "CMakeLists.txt" || f.Path == "main/idf_component.yml" {
					ok = true
				}
			}
			if !ok {
				t.Fatalf("%s: ESP-IDF project files were not generated", spec.ID)
			}
			continue
		}
		if hostGCC != nil {
			if res := CompileProject(p, "gcc"); res == nil || !res.OK {
				t.Fatalf("%s: syntax check failed: %+v", spec.ID, res)
			}
		}
	}
}
