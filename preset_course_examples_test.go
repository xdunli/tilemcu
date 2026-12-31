package main

import (
	"strings"
	"testing"
)

var courseExampleExpectedNames = []string{
	"电子鼻",
	"直流电机调速与智能保护",
	"桌面微环境加湿",
	"蓝牙自动售货机",
	"智能桌宠",
	"智能停车场管理",
	"叶类蔬菜大棚环境监测与控制",
	"阳台自动收衣防雨",
	"育苗盒恒温控制",
	"货物运输环境监测",
	"智能衣柜检测",
	"厨房环境安全监测与报警",
	"环境感知型机械臂作业小车",
	"档案库房环境与云端预警",
	"智能宠物生活舱",
	"桌面护眼智能监测与控制",
	"智能厨房安全检测",
	"空压机储气罐压力预警",
	"校园共享雨伞",
	"Boost PFC 电路",
	"校园二手交易平台",
	"端侧人脸识别智能门锁",
	"分布式波形信号采集与解析",
	"智能仓储三维虚拟监控",
	"电子元器件参数检测",
	"恒压恒流数控电源",
	"分布式充电间环境与安全监测",
	"单兵消防面罩环境与生命体征监测",
	"农业智能检测控制",
	"纺织厂计件管理",
	"智能鞋柜除湿除臭控制",
}

func TestCourseExamplesCatalogAndBlockGraphs(t *testing.T) {
	if len(courseExampleTemplates) != len(courseExampleExpectedNames) {
		t.Fatalf("example count = %d, want %d", len(courseExampleTemplates), len(courseExampleExpectedNames))
	}
	seenID := map[string]bool{}
	seenName := map[string]bool{}
	for _, tpl := range ListProjectTemplates() {
		if seenID[tpl.ID] {
			t.Fatalf("duplicate template ID: %s", tpl.ID)
		}
		seenID[tpl.ID] = true
	}
	for _, tpl := range courseExampleTemplates {
		if seenName[tpl.Name] {
			t.Fatalf("duplicate course template name: %s", tpl.Name)
		}
		seenName[tpl.Name] = true
	}
	foundCategory := false
	for _, c := range TemplateCategoryOrder {
		if c == TemplateCategoryExamples {
			foundCategory = true
		}
	}
	if !foundCategory {
		t.Fatal("示例库 category missing from TemplateCategoryOrder")
	}
	if got := len(TemplatesByCategory(ListProjectTemplates(), TemplateCategoryExamples)); got < len(courseExampleExpectedNames) {
		t.Fatalf("category 示例库 count = %d, want at least %d", got, len(courseExampleExpectedNames))
	}
	inExamples := map[string]bool{}
	for _, tpl := range TemplatesByCategory(ListProjectTemplates(), TemplateCategoryExamples) {
		inExamples[tpl.Name] = true
	}
	for _, name := range courseExampleExpectedNames {
		if !inExamples[name] {
			t.Errorf("missing example in 示例库 category: %s", name)
		}
	}

	for i, name := range courseExampleExpectedNames {
		spec := courseExampleTemplates[i]
		if spec.Name != name {
			t.Errorf("example %d name = %q, want %q", i, spec.Name, name)
		}
		if spec.Category != TemplateCategoryExamples {
			t.Errorf("%s category = %q, want %q", spec.Name, spec.Category, TemplateCategoryExamples)
		}
		p := spec.Build()
		if p == nil || p.Main() == nil {
			t.Fatalf("%s returned empty project", name)
		}
		if p.TotalBlocks() < 8 {
			t.Errorf("%s has only %d blocks", name, p.TotalBlocks())
		}
		if !strings.EqualFold(p.Chip, spec.Chip) {
			t.Errorf("%s chip = %q, want %q", name, p.Chip, spec.Chip)
		}
		// 原生积木约束：不允许用自定义 C 块绕过生成器。
		for _, r := range p.Routines {
			for _, b := range r.Blocks {
				if b.Type == "code.custom" || b.Type == "code.function" || b.Type == "code.global" {
					t.Errorf("%s contains non-native block %s", name, b.Type)
				}
			}
		}
		gp := GenerateProject(p)
		if gp == nil || len(gp.Files) == 0 {
			t.Fatalf("%s generated no files", name)
		}
		for _, f := range gp.Files {
			if strings.Contains(f.Content, "/*@tile:") {
				t.Fatalf("%s leaked hidden tile marker in %s", name, f.Path)
			}
		}
	}
}
