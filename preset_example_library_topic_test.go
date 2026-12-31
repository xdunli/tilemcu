package main

import (
	"os"
	"strings"
	"testing"
)

var exampleLibrary22Titles = []string{
	"智能路灯",
	"分布式电池管理",
	"物联网通用工业网关",
	"智能充电桩计费",
	"饮水机控制",
	"化学实验室安全监控",
	"智能植物养护",
	"智能温控",
	"人体健康监测手环",
	"室内环境监控",
	"小型藻类培养水体测控装置",
	"中草药存储环境监测",
	"蓝牙语音智能小车",
	"智能老人监护",
	"智能药盒",
	"蓝牙智能倒车雷达",
	"知识学习辅助",
	"智能果蔬保鲜",
	"智慧农业大棚",
	"烟雾报警器",
	"学生宿舍智能监测控制",
	"蓝牙可控智能窗帘",
}

func TestExampleLibrary22TemplatesBuildGenerateAndCompile(t *testing.T) {
	hostGCC := findCompiler("gcc")
	for _, title := range exampleLibrary22Titles {
		var found *ProjectTemplate
		for i := range presetProjectTemplateMeta {
			tpl := &presetProjectTemplateMeta[i]
			if tpl.Category == TemplateCategoryExamples && strings.TrimSpace(tpl.Name) == strings.TrimSpace(title) {
				found = tpl
				break
			}
		}
		if found == nil {
			t.Errorf("示例库缺少题目模板：%q", title)
			continue
		}
		if only := strings.TrimSpace(os.Getenv("EX22_ID")); only != "" && found.ID != only {
			continue
		}
		p := found.Build()
		if p == nil || p.Main() == nil {
			t.Errorf("%s build failed", found.ID)
			continue
		}
		if p.TotalBlocks() < 15 {
			t.Errorf("%s blocks=%d too few", found.ID, p.TotalBlocks())
		}
		if p.Chip != found.Chip {
			t.Errorf("%s chip mismatch project=%q template=%q", found.ID, p.Chip, found.Chip)
		}
		gp := GenerateProject(p)
		if len(gp.Files) == 0 {
			t.Errorf("%s generated no files", found.ID)
		}
		for _, f := range gp.Files {
			if strings.Contains(f.Content, "/*@tile:") {
				t.Errorf("%s leaks hidden tile marker in %s", found.ID, f.Path)
			}
		}
		chipUpper := strings.ToUpper(strings.TrimSpace(p.Chip))
		if strings.HasPrefix(chipUpper, "ESP32") {
			// ESP-IDF 工程依赖 IDF/LVGL/cJSON 头文件，主机 gcc 无法解析；验证导出结构完整。
			tgp := GenerateProjectForTarget(p)
			hasCMake, hasIDF := false, false
			for _, f := range tgp.Files {
				if f.Path == "CMakeLists.txt" {
					hasCMake = true
				}
				if f.Path == "main/idf_component.yml" {
					hasIDF = true
				}
			}
			if !hasCMake || !hasIDF {
				t.Errorf("%s: ESP-IDF 工程文件不完整", found.ID)
			}
			continue
		}
		if strings.HasPrefix(chipUpper, "STC32") || strings.HasPrefix(chipUpper, "STC8") || strings.HasPrefix(chipUpper, "STC15") || strings.HasPrefix(chipUpper, "STC12") || strings.HasPrefix(chipUpper, "STC89") {
			c51 := findKeilC51()
			if c51 == nil {
				// 本机没有 Keil C51 时只验证 C51 工程导出；有 C51 再执行真实编译。
				hasUVProj, hasBSP := false, false
				for _, f := range gp.Files {
					if strings.HasSuffix(strings.ToLower(f.Path), ".uvproj") {
						hasUVProj = true
					}
					if f.Path == "Core/Src/bsp_8051.c" {
						hasBSP = true
					}
				}
				if !hasUVProj || !hasBSP {
					t.Errorf("%s: C51 工程文件不完整", found.ID)
				}
				continue
			}
			t.Logf("compiling template %s (%s, %d blocks) with c51", found.ID, found.Chip, p.TotalBlocks())
			res := CompileProject(p, "c51")
			if res == nil || !res.OK {
				t.Errorf("%s failed c51 compile: %+v", found.ID, res)
			}
			continue
		}
		if hostGCC == nil {
			continue
		}
		t.Logf("compiling template %s (%s, %d blocks)", found.ID, found.Chip, p.TotalBlocks())
		res := CompileProject(p, "gcc")
		if res == nil || !res.OK {
			t.Errorf("%s failed syntax check: %+v", found.ID, res)
		}
	}
}

func TestExampleLibrary22GenerateOnly(t *testing.T) {
	for _, title := range exampleLibrary22Titles {
		var found *ProjectTemplate
		for i := range presetProjectTemplateMeta {
			tpl := &presetProjectTemplateMeta[i]
			if tpl.Category == TemplateCategoryExamples && strings.TrimSpace(tpl.Name) == strings.TrimSpace(title) {
				found = tpl
				break
			}
		}
		if found == nil {
			t.Errorf("missing %q", title)
			continue
		}
		p := found.Build()
		if p == nil || p.Main() == nil {
			t.Errorf("%s build failed", found.ID)
			continue
		}
		gp := GenerateProject(p)
		if len(gp.Files) == 0 {
			t.Errorf("%s generated no files", found.ID)
		}
		for _, f := range gp.Files {
			if strings.Contains(f.Content, "/*@tile:") {
				t.Errorf("%s leaks hidden marker in %s", found.ID, f.Path)
			}
		}
		t.Logf("%s chip=%s blocks=%d files=%d", found.ID, p.Chip, p.TotalBlocks(), len(gp.Files))
	}
}

func TestExampleLibrary22SpecialPlatformTemplates(t *testing.T) {
	wantChips := map[string]string{
		"分布式电池管理": "K32L2A41VLH1A",
		"知识学习辅助":  "ESP32-S3",
		"烟雾报警器":   "STC32G12K128",
	}
	for title, wantChip := range wantChips {
		var found *ProjectTemplate
		for i := range presetProjectTemplateMeta {
			tpl := &presetProjectTemplateMeta[i]
			if tpl.Category == TemplateCategoryExamples && tpl.Name == title {
				found = tpl
				break
			}
		}
		if found == nil {
			t.Errorf("missing template %q", title)
			continue
		}
		if found.Chip != wantChip {
			t.Errorf("%s chip=%q want %q", title, found.Chip, wantChip)
		}
		p := found.Build()
		if p == nil {
			t.Errorf("%s build nil", title)
			continue
		}
		if p.Chip != wantChip {
			t.Errorf("%s project chip=%q want %q", title, p.Chip, wantChip)
		}
	}
}
