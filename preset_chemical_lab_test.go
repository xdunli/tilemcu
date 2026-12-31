package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestChemicalLabMQBoxTemplateBuildsAndGenerates(t *testing.T) {
	tpl := TemplateByID("chemical-lab-mq-box")
	if tpl == nil {
		t.Fatal("chemical-lab-mq-box missing from example library")
	}
	if tpl.Category != TemplateCategoryProjects {
		t.Fatalf("category = %q, want %q", tpl.Category, TemplateCategoryProjects)
	}
	for _, query := range []string{"化学", "贮运箱", "MQ", "OLED"} {
		found := false
		for _, item := range filterTemplatesByQuery(ListProjectTemplates(), query) {
			if item.ID == "chemical-lab-mq-box" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("search %q did not find chemical-lab-mq-box", query)
		}
	}

	p := tpl.Build()
	if p == nil || p.Main() == nil {
		t.Fatal("chemical-lab-mq-box did not build")
	}
	if p.Chip != "STM32F103C8T6" {
		t.Fatalf("chip = %q, want STM32F103C8T6", p.Chip)
	}
	if len(p.Variables) < 11 {
		t.Fatalf("expected 9 MQ + alarm_flag + page variables, got %d", len(p.Variables))
	}
	if issues := ValidateProject(p); len(issues) > 0 {
		for _, issue := range issues {
			if issue.Severity == "error" {
				t.Errorf("validation error: %s", issue.Message)
			}
		}
	}

	// Confirm all 9 requested MQ models and every pin exist in initialization blocks.
	wantPins := []string{"PA0", "PA1", "PA2", "PA3", "PA4", "PA5", "PA7", "PB0", "PB1", "PA6", "PB6", "PB7"}
	var allParams strings.Builder
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if b.Type == "component.init" || b.Type == "oled.init" {
				for _, k := range []string{"pin", "scl", "sda"} {
					allParams.WriteString(b.Params[k] + ",")
				}
			}
		}
	}
	for _, pin := range wantPins {
		if !strings.Contains(allParams.String(), pin) {
			t.Errorf("template missing pin %s", pin)
		}
	}

	gp := GenerateProject(p)
	for _, w := range gp.Warnings {
		if strings.Contains(w, "OLED") || strings.Contains(w, "元器件") {
			t.Errorf("unexpected generation warning: %s", w)
		}
	}
	var mainC, blocksH, oledC string
	for _, f := range gp.Files {
		switch f.Path {
		case "Core/Src/main.c":
			mainC = f.Content
		case "Core/Inc/blocks.h":
			blocksH = f.Content
		case "Core/Src/oled.c":
			oledC = f.Content
		}
	}
	if mainC == "" || blocksH == "" || oledC == "" {
		t.Fatalf("missing generated files: main=%d blocks=%d oled=%d", len(mainC), len(blocksH), len(oledC))
	}

	mainChecks := []string{
		`"MQ-2", "PA0", "ADC1", "-"`,
		`"MQ-3", "PA1", "ADC1", "-"`,
		`"MQ-4", "PA2", "ADC1", "-"`,
		`"MQ-5", "PA3", "ADC1", "-"`,
		`"MQ-6", "PA4", "ADC1", "-"`,
		`"MQ-7", "PA5", "ADC1", "-"`,
		`"MQ-8", "PA7", "ADC1", "-"`,
		`"MQ-9", "PB0", "ADC1", "-"`,
		`"MQ-135", "PB1", "ADC1", "-"`,
		`"有源蜂鸣器", "PA6", "GPIO", "-"`,
		`oled_set_pins("PB6", "PB7", "", "", "", "");`,
		`oled_init("I2C", "I2C1", "0x3C", 128, 64, "SSD1306");`,
		`mq2_ppm = tile_component_read_model(`,
		`mq7_ppm = tile_component_read_model(`,
		`mq135_ppm = tile_component_read_model(`,
		`mq7_ppm > 500`,
		`mq135_ppm > 1000`,
		`alarm_flag = (`,
		`if (alarm_flag != 0)`,
		`"有源蜂鸣器", "on_off", "1"`,
		`"有源蜂鸣器", "on_off", "0"`,
		`switch (page)`,
		`case 1:`,
		`case 2:`,
		`default:`,
		`oled_clear();`,
		`"实验贮运箱 1/3"`,
		`"实验贮运箱 2/3"`,
		`"实验贮运箱 3/3"`,
		`"MQ2:%d", mq2_ppm`,
		`"MQ5:%d", mq5_ppm`,
		`"MQ7:%d", mq7_ppm`,
		`"MQ9:%d", mq9_ppm`,
		`"MQ135:%d", mq135_ppm`,
		`page = (page + 1) % 3;`,
		`tile_delay_ms(2000U);`,
	}
	for _, want := range mainChecks {
		if !strings.Contains(mainC, want) {
			t.Errorf("generated main.c missing %q", want)
		}
	}
	if got := strings.Count(mainC, "tile_component_read_model("); got != 9 {
		t.Errorf("generated main.c has %d component reads, want 9", got)
	}
	if got := strings.Count(mainC, "break;"); got < 3 {
		t.Errorf("generated switch has %d break statements, want at least 3", got)
	}
	if got := strings.Count(mainC, "oled_show_text("); got < 12 {
		t.Errorf("generated main.c has %d OLED text calls, want at least 12", got)
	}
	if !strings.Contains(oledC, "SSD1306") {
		t.Error("generated oled.c missing SSD1306 driver")
	}

	if findCompiler("gcc") != nil {
		if res := CompileProject(p, "gcc"); res == nil || !res.OK {
			t.Fatalf("host compile failed: %+v", res)
		}
	}
}

func TestChemicalLabMQBoxTemplateRealExportCompile(t *testing.T) {
	arm := `D:\arm-gnu-toolchain\bin\arm-none-eabi-gcc.exe`
	makeTool := findMakeTool()
	if makeTool == "" {
		t.Skip("make tool not available")
	}
	if _, err := os.Stat(arm); err != nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	p := buildPresetTemplateProject("chemical-lab-mq-box")
	if p == nil {
		t.Fatal("chemical-lab-mq-box did not build")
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

func TestChemicalLabMQBoxProjectFileRoundTrip(t *testing.T) {
	p := buildPresetTemplateProject("chemical-lab-mq-box")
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
