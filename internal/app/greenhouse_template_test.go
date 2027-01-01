package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGreenhouseControlTemplatePinMapAndCodegen(t *testing.T) {
	p := buildPresetTemplateProject("greenhouse-control")
	if p == nil {
		t.Fatal("greenhouse-control template did not build")
	}
	if len(p.Variables) < 7 {
		t.Fatalf("expected pre-created variables, got %d", len(p.Variables))
	}
	if issues := ValidateProject(p); len(issues) > 0 {
		for _, issue := range issues {
			if issue.Severity == "error" {
				t.Errorf("template validation error: %s", issue.Message)
			}
		}
	}
	// Verify the template is exposed in the preset list.
	found := false
	for _, tpl := range ListProjectTemplates() {
		if tpl.ID == "greenhouse-control" {
			found = true
			break
		}
	}
	if !found {
		t.Error("greenhouse-control missing from ListProjectTemplates")
	}
	// Make sure every requested pin appears in component.init blocks.
	wantPins := []string{"PA11", "PB10", "PB11", "PB6", "PB7", "PA6", "PA8", "PA1", "PA2", "PA5", "PA7", "PA9", "PA10", "PA0", "PB0", "PA4", "PB8", "PA3"}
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
		if f.Path == "Core/Src/main.c" {
			mainC = f.Content
		}
		if f.Path == "Core/Inc/blocks.h" {
			blocksH = f.Content
		}
	}
	if mainC == "" {
		t.Fatalf("generated project missing main.c")
	}
	// Driver IDs are resolved dynamically to keep existing IDs stable.
	id := func(cid string) string {
		c := ComponentByID(cid)
		if c == nil {
			return "?"
		}
		return fmt.Sprintf("%d", componentDriverID(c.ID))
	}
	mainChecks := []string{
		`"DHT11", "PA11", "GPIO", "-"`,
		`"JW01", "PB10,PB11", "USART3", "-"`,
		`"BH1750FVI", "PB6,PB7", "I2C1", "0x23"`,
		`"风扇", "PA6", "TIM3", "-"`,
		`"遮光帘", "PA8,PA1,PA2", "GPIO", "-"`,
		`"加热模块", "PA5,PA7", "GPIO", "-"`,
		`"无线模块", "PA9,PA10", "USART1", "-"`,
		`"电容式土壤湿度传感器", "PA0", "ADC1", "-"`,
		`"水位传感器", "PB0", "ADC1", "-"`,
		`"雾化加湿器", "PA4", "GPIO", "-"`,
		`"水泵", "PB8", "GPIO", "-"`,
		`"空气质量传感器", "PA3", "ADC1", "-"`,
	}
	for _, want := range mainChecks {
		if !strings.Contains(mainC, want) {
			t.Errorf("main.c missing init %s", want)
		}
	}
	if !strings.Contains(mainC, "tile_component_init_model("+id("fan")+", \"风扇\"") {
		t.Errorf("fan should use motor driver id %s", id("fan"))
	}
	rawBsp, err := os.ReadFile("templates/bsp_stm32.c")
	if err != nil {
		t.Fatal(err)
	}
	bspC := string(rawBsp)
	for _, want := range []string{
		"bsp_uart_init_bus", "bsp_pin_pwm_bind", "BSP_COMP_ID_CURTAIN", "BSP_COMP_ID_HEATER",
		"BSP_COMP_ID_WIRELESS_UART", "g_comp_cur->scl", "g_comp_cur->sda", "g_comp_cur->pin2",
	} {
		if !strings.Contains(bspC, want) {
			t.Errorf("bsp_stm32.c missing %s", want)
		}
	}
	_ = blocksH
}

func TestRequestedGreenhouseComponentNamesResolve(t *testing.T) {
	allowed := map[string][]string{
		"温湿传感器":   {"dht"},
		"二氧化碳传感器": {"co2_uart"},
		"光照传感器":   {"light_i2c"},
		"风扇":      {"fan", "motor"},
		"遮光帘":     {"curtain"},
		"加热模块":    {"heater"},
		"无线模块":    {"wireless_uart"},
		"土壤传感器":   {"soil"},
		"水位传感器":   {"liquid_level"},
		"雾化加湿器":   {"humidifier", "motor"},
		"水泵":      {"pump", "motor"},
		"空气质量传感器": {"air_quality", "mq_gas"},
	}
	for name, wantIDs := range allowed {
		id := ComponentIDFromChoice(name)
		if id == "" {
			t.Errorf("%q did not resolve to any component", name)
			continue
		}
		ok := false
		for _, want := range wantIDs {
			if id == want {
				ok = true
				break
			}
		}
		if !ok {
			t.Errorf("%q resolved to %q, want one of %v", name, id, wantIDs)
		}
	}
}

func TestGreenhouseControlTemplateRealExportCompile(t *testing.T) {
	arm := `D:\arm-gnu-toolchain\bin\arm-none-eabi-gcc.exe`
	makeTool := findMakeTool()
	if makeTool == "" {
		t.Skip("make tool not available")
	}
	if _, err := os.Stat(arm); err != nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	p := buildPresetTemplateProject("greenhouse-control")
	if p == nil {
		t.Fatal("greenhouse-control template did not build")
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
