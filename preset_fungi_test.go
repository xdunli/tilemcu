package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestEdibleFungiTemplateBuildsAndGenerates(t *testing.T) {
	tpl := TemplateByID("edible-fungi-control")
	if tpl == nil {
		t.Fatal("edible-fungi-control template missing from ListProjectTemplates")
	}
	if tpl.Category != TemplateCategoryProjects {
		t.Fatalf("category = %q, want %q", tpl.Category, TemplateCategoryProjects)
	}
	if !strings.Contains(tpl.Name, "食用菌") {
		t.Fatalf("template name should be searchable by 食用菌: %q", tpl.Name)
	}
	p := tpl.Build()
	if p == nil || p.Main() == nil {
		t.Fatal("edible-fungi-control template did not build")
	}
	if p.Chip != "STM32F103C8T6" {
		t.Fatalf("chip = %q, want STM32F103C8T6", p.Chip)
	}
	if len(p.Variables) < 13 {
		t.Fatalf("expected pre-created variables, got %d", len(p.Variables))
	}
	if issues := ValidateProject(p); len(issues) > 0 {
		for _, issue := range issues {
			if issue.Severity == "error" {
				t.Errorf("template validation error: %s", issue.Message)
			}
		}
	}

	// Verify the template is exposed in the example library and searchable.
	if got := filterTemplatesByQuery(ListProjectTemplates(), "食用菌"); len(got) == 0 {
		t.Fatal("search 食用菌 did not find edible-fungi-control")
	}
	found := false
	for _, item := range ListProjectTemplates() {
		if item.ID == "edible-fungi-control" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("edible-fungi-control missing from ListProjectTemplates")
	}

	// Every requested pin must appear in component initialization blocks.
	wantPins := []string{
		"PA11", "PB10", "PB11", "PB6", "PB7", "PB1", "PA0", "PB0", "PA3",
		"PA6", "PA8", "PA1", "PA2", "PA5", "PA7", "PA4", "PB8", "PA9", "PA10",
	}
	var allParams strings.Builder
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if b.Type == "component.init" {
				for _, k := range []string{"pin", "pin2", "pin3", "tx", "rx", "scl", "sda"} {
					allParams.WriteString(b.Params[k] + ",")
				}
			}
		}
	}
	for _, pin := range wantPins {
		if !strings.Contains(allParams.String(), pin) {
			t.Errorf("template missing requested pin %s", pin)
		}
	}

	gp := GenerateProject(p)
	var mainC, blocksH string
	for _, f := range gp.Files {
		switch f.Path {
		case "Core/Src/main.c":
			mainC = f.Content
		case "Core/Inc/blocks.h":
			blocksH = f.Content
		}
	}
	if mainC == "" {
		t.Fatal("generated project missing Core/Src/main.c")
	}
	if blocksH == "" {
		t.Fatal("generated project missing Core/Inc/blocks.h")
	}
	mainChecks := []string{
		`"DHT11", "PA11", "GPIO", "-"`,
		`"JW01", "PB10,PB11", "USART3", "-"`,
		`"BH1750FVI", "PB6,PB7", "I2C1", "0x23"`,
		`"KE-25", "PB1", "ADC1", "-"`,
		`"电容式土壤湿度传感器", "PA0", "ADC1", "-"`,
		`"水位传感器", "PB0", "ADC1", "-"`,
		`"MQ-135", "PA3", "ADC1", "-"`,
		`"风扇", "PA6", "TIM3", "-"`,
		`"遮光帘", "PA8,PA1,PA2", "GPIO", "-"`,
		`"加热模块", "PA5,PA7", "GPIO", "-"`,
		`"雾化加湿器", "PA4", "GPIO", "-"`,
		`"水泵", "PB8", "GPIO", "-"`,
		`"无线模块", "PA9,PA10", "USART1", "-"`,
		`tile_fuzzy_pid_step(&fpid_state_`,
		`fan_pid = (int)(fpid_out_`,
		`heat_pid = (int)(fpid_out_`,
		`humi_pid = (int)(fpid_out_`,
		`shade_pid = (int)(fpid_out_`,
		`soil_pid = (int)(fpid_out_`,
		`tile_pwm_update("TIM3", "CH1", "PA6", 1000, pwm_duty_`,
		`co2_ppm > 1200 || o2_x10 < 195 || air_ppm > 1000`,
		`"PA5"`,
		`"PA7"`,
		`"PA4"`,
		`"PB8"`,
		`water_pct > 20 ? soil_pid : 0`,
		`"close"`,
		`"open"`,
		`"stop"`,
		`$F,tx10=%d,rh=%d,co2=%d,lux=%d,o2x10=%d,soil=%d,water=%d,air=%d,fan=%d,heat=%d,hum=%d,shade=%d,pump=%d`,
		`$A,co2=%d,o2x10=%d,air=%d`,
		`tile_uart_send("USART1", fmt_buf);`,
	}
	for _, want := range mainChecks {
		if !strings.Contains(mainC, want) {
			t.Errorf("generated main.c missing %q", want)
		}
	}
	if got := strings.Count(mainC, "tile_fuzzy_pid_step(&fpid_state_"); got != 5 {
		t.Errorf("generated main.c has %d fuzzy PID calls, want 5", got)
	}
	for _, want := range []string{"tile_fuzzy_pid_step", "rule_p[3][3]", "tile_millis"} {
		if !strings.Contains(blocksH, want) {
			t.Errorf("generated blocks.h missing %q", want)
		}
	}

	if findCompiler("gcc") != nil {
		if res := CompileProject(p, "gcc"); res == nil || !res.OK {
			t.Fatalf("host compile failed: %+v", res)
		}
	}
}

func TestEdibleFungiTemplateRealExportCompile(t *testing.T) {
	arm := `D:\arm-gnu-toolchain\bin\arm-none-eabi-gcc.exe`
	makeTool := findMakeTool()
	if makeTool == "" {
		t.Skip("make tool not available")
	}
	if _, err := os.Stat(arm); err != nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	p := buildPresetTemplateProject("edible-fungi-control")
	if p == nil {
		t.Fatal("edible-fungi-control template did not build")
	}
	p.Settings.TargetPlatform = "makefile"
	gen := GenerateProjectForTarget(p)
	if !gen.RealSDK {
		t.Fatalf("expected real SDK project, warnings=%v", gen.Warnings)
	}
	dir := t.TempDir()
	writeGeneratedProject(t, dir, gen)
	env := append(os.Environ(), "PATH="+filepath.Dir(arm)+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd := exec.Command(makeTool, "-j4")
	cmd.Dir = dir
	cmd.Env = env
	if dump, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("real export build failed: %v\n%s", err, string(dump))
	}
}

func TestEdibleFungiProjectFileRoundTrip(t *testing.T) {
	p := buildPresetTemplateProject("edible-fungi-control")
	if p == nil {
		t.Fatal("template build failed")
	}
	data, err := EncodeProjectFile(p)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeProjectFile(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded == nil || decoded.Name != p.Name || decoded.Chip != p.Chip {
		t.Fatalf("round trip lost project identity: %+v", decoded)
	}
	if decoded.TotalBlocks() != p.TotalBlocks() {
		t.Fatalf("round trip blocks = %d, want %d", decoded.TotalBlocks(), p.TotalBlocks())
	}
}
