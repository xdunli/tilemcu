package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestChargingZoneTemplateValidateAndCodegen(t *testing.T) {
	p := buildPresetTemplateProject("charging-zone-gas-warning")
	if p == nil {
		t.Fatal("charging-zone-gas-warning template did not build")
	}
	if len(p.Variables) < 30 {
		t.Fatalf("expected pre-created variables, got %d", len(p.Variables))
	}
	for _, issue := range ValidateProject(p) {
		if issue.Severity == "error" {
			t.Errorf("template validation error: %s", issue.Message)
		}
	}
	found := false
	for _, tpl := range ListProjectTemplates() {
		if tpl.ID == "charging-zone-gas-warning" {
			found = true
			break
		}
	}
	if !found {
		t.Error("charging-zone-gas-warning missing from ListProjectTemplates")
	}

	// Verify all requested sensors/components/pins are present in init blocks.
	wantInits := []string{
		`"MQ-7", "PA1", "ADC1"`,
		`"MQ-135", "PA4", "ADC1"`,
		`"MQ-2", "PA5", "ADC1"`,
		`"YG1006", "PA6", "ADC1"`,
		`"DHT11", "PA0", "GPIO"`,
		`"HC-SR501", "PB0", "GPIO"`,
		`"ESP-01S", "PA2,PA3", "USART2"`,
		`"继电器模块", "PB9", "GPIO"`,
		`"水泵", "PB10", "GPIO"`,
		`"继电器模块", "PB11", "GPIO"`,
		`"风扇", "PA7", "TIM3"`,
		`"有源蜂鸣器", "PB12", "GPIO"`,
		`"LED", "PB13", "GPIO"`,
	}
	gp := GenerateProject(p)
	var mainC string
	for _, f := range gp.Files {
		if f.Path == "Core/Src/main.c" {
			mainC = f.Content
			break
		}
	}
	if mainC == "" {
		t.Fatal("generated project missing main.c")
	}
	for _, want := range wantInits {
		if !strings.Contains(mainC, want) {
			t.Errorf("main.c missing init %s", want)
		}
	}
	// Verify key OLED/screen/helper/AT code was generated.
	for _, want := range []string{
		"oled_set_pins(\"PB6\", \"PB7\"",
		"oled_init(\"I2C\", \"I2C1\", \"0x3C\", 128, 64, \"SSD1306\")",
		"tile_key_init(0, \"PA8\"",
		"tile_key_init(1, \"PA11\"",
		"tile_key_init(2, \"PA12\"",
		"tile_key_init(3, \"PB1\"",
		"tile_key_init(4, \"PB8\"",
		"app_build_screen(",
		"app_send_status(",
		"app_apply_remote(",
		"oled_show_text(1, (const char *)(scr_line1), 16)",
		"tile_at_wifi_join(\"USART2\"",
		"tile_at_tcp_connect(\"USART2\"",
		"th_co = th_co + 25;",
		"th_voc = th_voc + 50;",
		"th_smoke = th_smoke + 50;",
		"th_temp = th_temp + 1;",
		"setting_item = (setting_item + 1) % 4;",
		"armed = 1 - armed;",
		"mute = 1 - mute;",
		"page = (page + 1) % 4;",
		"while (1)",
	} {
		if !strings.Contains(mainC, want) {
			t.Errorf("main.c missing %q", want)
		}
	}
	// Verify on-demand OLED font block contains only the character set we requested,
	// and dynamic screen variables are not mistaken for C identifiers in font scan.
	for _, f := range gp.Files {
		if strings.HasSuffix(f.Path, "oled_font.c") {
			if strings.Contains(f.Content, "scr_line1") {
				t.Error("OLED font must not contain scr_line1 identifier")
			}
		}
	}
}

func TestChargingZoneTemplateRealExportCompile(t *testing.T) {
	arm := `D:\arm-gnu-toolchain\bin\arm-none-eabi-gcc.exe`
	makeTool := findMakeTool()
	if makeTool == "" {
		t.Skip("make tool not available")
	}
	if _, err := os.Stat(arm); err != nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	p := buildPresetTemplateProject("charging-zone-gas-warning")
	if p == nil {
		t.Fatal("charging-zone-gas-warning template did not build")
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
