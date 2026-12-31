package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var exampleLibraryTitles = []string{
	"智能头盔",
	"家庭智能门禁",
	"Hi-Fi 音频解码器",
	"路面积水检测与远程预警",
	"适老化乒乓球拾取机器人",
	"儿童防走失",
	"厨房安全监测报警",
	"智能宠物项圈",
	"多功能逗猫机器人",
	"车载酒精浓度检测及启动干预",
	"仓储货位电子标签拣货指示",
	"鱼缸养殖",
	"音频采集与 AI 识别",
	"智慧农田远程数据采集及管理",
	"宿舍安全监测预警",
	"宿舍环境监测与语音交互",
	"门禁系统",
	"电子负载",
	"多传感器融合智能小车",
	"PID恒温控制器",
	"以太网摄像识别",
	"健身房会员管理",
	"红外热成像测温",
	"卧室智能窗帘",
	"心率血氧手环",
	"刷卡式智能停车场管理",
	"老年人智能服药提醒与药量监测",
	"校园二手物品平台",
	"乌龟养殖环境图像检测",
	"室内智能通风",
	"便携式数控可调直流电源",
	"智能导盲设备",
	"睡眠质量检测",
	"智能垃圾桶",
	"V2G 单相双向 AC-DC 变换器",
	"智能盲人导航助行",
	"教室环境多参数采集与智能报警",
	"智能饮水机",
	"智能加湿器",
	"智能家居环境监控",
}

func countFmtVerbs(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] != '%' || i+1 >= len(s) {
			continue
		}
		if s[i+1] == '%' {
			i++
			continue
		}
		n++
	}
	return n
}

func countTopLevelArgs(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	depth, n := 0, 1
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				n++
			}
		}
	}
	return n
}

func TestExampleLibraryFormatArgsMatch(t *testing.T) {
	all := append(append(append([]exSpec{}, exampleSpecs01...), exampleSpecs02...), exampleSpecs03...)
	all = append(all, exampleSpecs04...)
	if len(all) != 40 {
		t.Fatalf("example specs = %d want 40", len(all))
	}
	for _, spec := range all {
		for _, line := range spec.OLED {
			if got, want := countFmtVerbs(line.Text), countTopLevelArgs(line.Args); got != want {
				t.Errorf("%s OLED %q: %d verbs but %d args (%q)", spec.ID, line.Text, got, want, line.Args)
			}
		}
		if got, want := countFmtVerbs(spec.Telemetry), countTopLevelArgs(spec.TelemetryArgs); got != want {
			t.Errorf("%s telemetry %q: %d verbs but %d args (%q)", spec.ID, spec.Telemetry, got, want, spec.TelemetryArgs)
		}
	}
}

func TestExampleLibrary40BuildGenerateAndHostCompile(t *testing.T) {
	for _, title := range exampleLibraryTitles {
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
		if found.Chip != "STM32F103C8T6" {
			t.Errorf("%s chip=%q", found.ID, found.Chip)
		}
		p := found.Build()
		if p == nil || p.Main() == nil {
			t.Errorf("%s build failed", found.ID)
			continue
		}
		if p.TotalBlocks() < 12 {
			t.Errorf("%s blocks=%d too few", found.ID, p.TotalBlocks())
			continue
		}
		for _, issue := range ValidateProject(p) {
			if issue.Severity == "error" {
				t.Errorf("%s validation error: %s", found.ID, issue.Message)
			}
		}
		gp := GenerateProject(p)
		if len(gp.Files) == 0 {
			t.Errorf("%s generated no files", found.ID)
			continue
		}
		mainC := ""
		for _, f := range gp.Files {
			if f.Path == "Core/Src/main.c" {
				mainC = f.Content
				break
			}
		}
		if mainC == "" {
			t.Errorf("%s missing main.c", found.ID)
		}
		if strings.Contains(mainC, "/* C 自定义代码 */") {
			t.Errorf("%s should use native blocks only", found.ID)
		}
	}
}

func TestExampleLibraryExportProjectFiles(t *testing.T) {
	outDir := strings.TrimSpace(os.Getenv("TILEMCU_EXAMPLE_EXPORT_DIR"))
	if outDir == "" {
		t.Skip("set TILEMCU_EXAMPLE_EXPORT_DIR to export .tilemcu files")
	}
	for _, spec := range append(append(append(exampleSpecs01, exampleSpecs02...), exampleSpecs03...), exampleSpecs04...) {
		p := buildExampleTemplate(spec)
		if p == nil {
			t.Fatalf("%s build failed", spec.ID)
		}
		data, err := EncodeProjectFile(p)
		if err != nil {
			t.Fatalf("%s encode failed: %v", spec.ID, err)
		}
		filename := filepath.Join(outDir, spec.Name+".tilemcu")
		if err := os.WriteFile(filename, data, 0644); err != nil {
			t.Fatalf("%s write failed: %v", spec.ID, err)
		}
		decoded, err := DecodeProjectFile(data)
		if err != nil || decoded == nil || decoded.Name != p.Name || decoded.TotalBlocks() != p.TotalBlocks() {
			t.Fatalf("%s round-trip check failed: %v", spec.ID, err)
		}
		t.Logf("exported %s", filename)
	}
}

func TestExampleLibraryRealArmCompile(t *testing.T) {
	arm := `D:\arm-gnu-toolchain\bin\arm-none-eabi-gcc.exe`
	makeTool := findMakeTool()
	if makeTool == "" {
		t.Skip("make tool not available")
	}
	if _, err := os.Stat(arm); err != nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	env := append(os.Environ(), "PATH="+filepath.Dir(arm)+string(os.PathListSeparator)+os.Getenv("PATH"))
	only := strings.TrimSpace(os.Getenv("TILEMCU_EXAMPLE_ONLY"))
	if only == "" && os.Getenv("TILEMCU_EXAMPLE_FULL_COMPILE") != "1" {
		// 默认编译覆盖 OLED/ESP8266/模糊 PID/矩阵键盘/示波器/功耗仪等主要积木路径的
		// 代表工程，保持测试速度；设置 TILEMCU_EXAMPLE_FULL_COMPILE=1 可全量编译 40 个工程。
		only = "example-smart-helmet,example-audio-ai,example-pid-thermostat,example-gym-member,example-v2g-converter"
	}
	for _, spec := range append(append(append(exampleSpecs01, exampleSpecs02...), exampleSpecs03...), exampleSpecs04...) {
		if only != "" && !strings.Contains(","+only+",", ","+spec.ID+",") {
			continue
		}
		t.Logf("compiling %s", spec.ID)
		p := buildExampleTemplate(spec)
		if p == nil {
			t.Fatalf("%s build failed", spec.ID)
		}
		p.Settings.TargetPlatform = "makefile"
		gen := GenerateProjectForTarget(p)
		if !gen.RealSDK {
			t.Errorf("%s expected real SDK project, warnings=%v", spec.ID, gen.Warnings)
			continue
		}
		dir := t.TempDir()
		if out := os.Getenv("TILEMCU_EXAMPLE_OUT"); out != "" {
			dir = filepath.Join(out, spec.ID)
			_ = os.MkdirAll(dir, 0755)
		}
		writeGeneratedProject(t, dir, gen)
		cmd := exec.Command(makeTool, "-j4")
		cmd.Dir = dir
		cmd.Env = env
		if dump, err := cmd.CombinedOutput(); err != nil {
			lines := strings.Split(string(dump), "\n")
			if len(lines) > 25 {
				lines = lines[len(lines)-25:]
			}
			t.Errorf("%s ARM export build failed: %v\n%s", spec.ID, err, strings.Join(lines, "\n"))
		} else {
			t.Logf("compiled OK: %s", spec.ID)
		}
	}
}
