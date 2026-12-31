package main

import (
	"os"
	"strings"
	"testing"
)

var topicTemplateTitles = []string{
	"智能鱼缸控制",
	"数字示波器",
	"智能词典笔",
	"智能家居报警监控",
	"液化气站防泄监测安防",
	"FRID高速收费",
	"语音智能垃圾桶",
	"大学生心理健康预约平台",
	"智能婴儿房",
	"宠物喂食控制",
	"智能骑行头盔",
	"家庭智慧车库",
	"触摸屏语音联控智能窗帘",
	"智能加湿控制",
	"多传感融合智能非法入侵报警",
	"二轮平衡车",
	"心率血氧检测",
	"智能小车",
	"地下矿井气体浓度超标应急响应",
	"自助餐饮智能饮品冲调控制",
	"电子阅读器",
	"智能语音分类垃圾桶",
	"游戏社区交流平台",
	"楼宇节能管理",
	"智能家居控制",
	"智能导盲杖",
	"西红柿大棚环境监测",
	"指纹识别门锁",
	"智能家居语音控制",
	"宠物用品销售平台",
	"单相储能变流充放电",
	"智能婴儿监护",
	"家庭智能音箱",
	"智能雨刷器",
	"全屋智能灯控",
	"盆栽智慧种养",
	"智能家居自动化",
	"单片机宠物喂食",
	"婴儿床智能监测",
	"宠物领养救助管理",
	"中小学家校协作平台",
	"防火防盗报警器",
	"集装箱智能检测",
	"智慧助老智能家居",
	"太阳能电池板智能追光控制",
	"家用健康检测",
	"智能花园灌溉",
	"五子棋游戏装置",
	"智能仓库环境监测",
	"智能家庭安防",
	"高校课堂考勤管理",
	"智能粮仓环境检测",
	"智慧农业体感控制与采集",
	"医疗垃圾处理小车",
	"宠物猫屋智能喂养",
	"智能红外感应垃圾桶",
	"蔬菜智能灌溉",
	"智能手表",
	"无线五轴仿生机械臂",
	"智能学习台灯",
	"温室大棚环境监控",
	"多光谱光源控制",
	"校园快递代取平台",
	"智能水产养殖",
	"濒危动物 AR 互动",
	"自动追光太阳能充电监测",
	"智能喂食",
	"公寓租赁平台",
	"红外热成像温度监测",
	"视觉追踪小车",
	"智能导盲",
	"智能草莓大棚控制",
}

func TestTopicTemplatesCompleteAndListed(t *testing.T) {
	if len(topicProjects) != len(topicTemplateTitles) {
		t.Fatalf("topic template count = %d, want %d", len(topicProjects), len(topicTemplateTitles))
	}
	seen := map[string]bool{}
	for _, spec := range topicProjects {
		if seen[spec.Name] {
			t.Errorf("duplicate topic template title: %s", spec.Name)
		}
		seen[spec.Name] = true
		tpl := TemplateByID(spec.ID)
		if tpl == nil {
			t.Errorf("template %s (%s) missing from ListProjectTemplates", spec.ID, spec.Name)
			continue
		}
		if TemplateCategoryOf(*tpl) != TemplateCategoryProjects {
			t.Errorf("%s category = %q", spec.ID, TemplateCategoryOf(*tpl))
		}
		if strings.TrimSpace(spec.Desc) == "" {
			t.Errorf("%s has empty description", spec.ID)
		}
		p := tpl.Build()
		if p == nil || p.Main() == nil {
			t.Errorf("%s build returned nil project", spec.ID)
			continue
		}
		if p.TotalBlocks() < 12 {
			t.Errorf("%s only has %d blocks; expected a complete example", spec.ID, p.TotalBlocks())
		}
		hasInit, hasLoop, hasRead, hasRule, hasOut := false, false, false, false, false
		for _, r := range p.Routines {
			for _, b := range r.Blocks {
				switch b.Type {
				case "component.init":
					hasInit = true
				case "flow.loop":
					hasLoop = true
				case "component.read":
					hasRead = true
				case "flow.if":
					hasRule = true
				case "component.write":
					hasOut = true
				}
			}
		}
		if !hasInit || !hasLoop || !hasRead || !hasRule || !hasOut {
			t.Errorf("%s missing core block types init=%v loop=%v read=%v rule=%v out=%v", spec.ID, hasInit, hasLoop, hasRead, hasRule, hasOut)
		}
		for _, issue := range ValidateProject(p) {
			if issue.Severity == "error" {
				t.Errorf("%s validation error: %s", spec.ID, issue.Message)
			}
		}
		gp := GenerateProject(p)
		hasMain := false
		for _, f := range gp.Files {
			if f.Path == "Core/Src/main.c" && strings.Contains(f.Content, "int main(") {
				hasMain = true
			}
			if strings.Contains(f.Content, "/*@tile:") {
				t.Errorf("%s leaks hidden tile marker in %s", spec.ID, f.Path)
			}
		}
		if !hasMain {
			t.Errorf("%s did not generate Core/Src/main.c", spec.ID)
		}
	}
	for _, title := range topicTemplateTitles {
		if !seen[title] {
			t.Errorf("requested title not found in example library: %s", title)
		}
	}
}

func TestTopicTemplatesRealCompile(t *testing.T) {
	if os.Getenv("TILEMCU_TOPIC_COMPILE") != "1" {
		t.Skip("set TILEMCU_TOPIC_COMPILE=1 to compile all 72 topic templates with host gcc")
	}
	if findCompiler("gcc") == nil {
		t.Skip("host gcc not found")
	}
	for _, spec := range topicProjects {
		spec := spec
		t.Run(spec.ID, func(t *testing.T) {
			t.Parallel()
			res := CompileProject(buildUxProject(spec), "gcc")
			if res == nil || !res.OK {
				t.Fatalf("compile failed: %+v", res)
			}
		})
	}
}
