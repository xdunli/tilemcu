package main

import (
	"os"
	"strings"
	"testing"
)

var designSuiteExpectedTitles = []struct {
	ID    string
	Title string
}{
	{"design-pet-collar", "宠物智能项圈"},
	{"design-dragonfruit-greenhouse", "火龙果种植智能温室大棚"},
	{"design-health-bracelet", "可穿戴式人体运动状态监测健康手环"},
	{"design-park-env-monitor", "公园环境智能监测"},
	{"design-garment-factory-fire", "制衣厂火灾预警与控制"},
	{"design-water-purifier", "净水机控制"},
	{"design-desktop-health", "桌面健康检测"},
	{"design-passionfruit-env", "百香果环境监测"},
	{"design-cotton-fire-monitor", "棉纺厂火灾监测"},
	{"design-smart-warehouse", "智能仓储控制"},
	{"design-bus-safety", "客运大巴安全预警"},
	{"design-home-health-wifi", "家庭健康监控"},
	{"design-aquaculture-monitor", "水产养殖环境实时监测"},
	{"ux-stm32-dishwasher-control", "洗碗机控制"},
	{"design-pet-boarding-cabin", "宠物寄养舱环境调控与自动喂养"},
	{"design-freertos-irrigation", "植物智能灌溉"},
	{"design-bionic-butterfly", "仿生蝴蝶姿态检测与控制"},
	{"design-tilapia-pond-water", "茂南区罗非鱼鱼塘水质监测"},
	{"design-bedridden-care", "卧床老人智能护理设备"},
	{"design-mushroom-env", "食用菌生长环境智能控制"},
	{"design-studyroom-light", "自习室光照自适应调节"},
}

func TestDesignSuiteTemplatesPresentAndCompile(t *testing.T) {
	all := ListProjectTemplates()
	byID := map[string]ProjectTemplate{}
	for _, tpl := range all {
		byID[tpl.ID] = tpl
	}
	hostGCC := findCompiler("gcc")
	for _, want := range designSuiteExpectedTitles {
		want := want
		t.Run(want.ID, func(t *testing.T) {
			tpl, ok := byID[want.ID]
			if !ok {
				t.Fatalf("template %s missing from ListProjectTemplates()", want.ID)
			}
			if tpl.Name != want.Title {
				t.Fatalf("template name = %q, want %q", tpl.Name, want.Title)
			}
			wantCategory := TemplateCategoryExamples
			if want.ID == "ux-stm32-dishwasher-control" {
				wantCategory = TemplateCategoryProjects
			}
			if tpl.Category != wantCategory {
				t.Fatalf("category = %q, want %q", tpl.Category, wantCategory)
			}
			if tpl.Chip != "STM32F103C8T6" {
				t.Fatalf("chip = %q, want STM32F103C8T6", tpl.Chip)
			}
			p := tpl.Build()
			if p == nil || p.Main() == nil {
				t.Fatal("template build returned empty project")
			}
			if p.TotalBlocks() < 20 {
				t.Fatalf("template looks too shallow: %d blocks", p.TotalBlocks())
			}
			if p.Description == "" {
				t.Fatal("template description is empty")
			}
			gp := GenerateProject(p)
			for _, f := range gp.Files {
				if strings.Contains(f.Content, "/*@tile:") {
					t.Fatalf("%s leaks hidden tile marker", f.Path)
				}
			}
			mainC := ""
			for _, f := range gp.Files {
				if f.Path == "Core/Src/main.c" {
					mainC = f.Content
				}
			}
			if !strings.Contains(mainC, "while (1)") {
				t.Fatalf("generated main.c missing main loop")
			}
			if hostGCC != nil && os.Getenv("TILEMCU_DESIGN_SKIP_GCC") == "" {
				res := CompileProject(p, "gcc")
				if res == nil || !res.OK {
					t.Fatalf("template failed syntax check: %+v\n%s", res, mainC)
				}
			}
		})
	}
}

func TestDesignSuiteTitlesSearchable(t *testing.T) {
	all := ListProjectTemplates()
	for _, want := range designSuiteExpectedTitles {
		if got := filterTemplatesByQuery(all, want.Title); len(got) == 0 {
			t.Errorf("search %q did not find %s", want.Title, want.ID)
		}
	}
}