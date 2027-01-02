package app

import (
	"os"
	"strings"
	"testing"
)

// TestBuzzerHardwareDriverCoverage verifies the STM32 BSP distinguishes
// passive buzzers from active buzzers and provides a real tone generator.
func TestBuzzerHardwareDriverCoverage(t *testing.T) {
	raw, err := os.ReadFile("templates/bsp_stm32.c")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	for _, want := range []string{
		"static int bsp_buzzer_is_passive(const char *md)",
		"static int bsp_pin_timer_route(const char *pin, const char **timer, const char **channel)",
		"static void bsp_buzzer_software_tone(const char *pin, int hz, int ms)",
		"static void bsp_buzzer_tone(const char *pin, int hz, int ms, int hold)",
		"bsp_buzzer_tone(g_comp_pin, 2000, ms, 0);",
		"strstr(ch, \"tone\")",
		"bsp_pin_timer_route(pin, &timer, &channel)",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("templates/bsp_stm32.c missing buzzer driver marker %q", want)
		}
	}
}

func TestJLCBuzzerModelDetection(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"无源蜂鸣器", "无源蜂鸣器"},
		{"5V PASSIVE BUZZER", "无源蜂鸣器"},
		{"KY-006 蜂鸣器", "无源蜂鸣器"},
		{"压电蜂鸣器", "无源蜂鸣器"},
		{"有源蜂鸣器", "有源蜂鸣器"},
		{"5V ACTIVE BUZZER", "有源蜂鸣器"},
		{"BUZZER", "有源蜂鸣器"},
	}
	for _, tc := range cases {
		if got := jlcBuzzerModelFromText(tc.text); got != tc.want {
			t.Errorf("jlcBuzzerModelFromText(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestBuzzerToneBlockAvailable(t *testing.T) {
	ensureModelBlocks()
	found := false
	for _, def := range modelBlockList {
		if def == nil || def.FamilyID != "buzzer" || def.OpType != "component.write" {
			continue
		}
		for _, p := range def.Params {
			if p.Key == "channel" && p.Default == "tone" && p.Locked {
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		t.Fatal("buzzer model blocks missing tone write operation")
	}
}

// TestPassiveBuzzerGeneratedProjectBuilds generates a project using both a
// timer-capable pin (hardware PWM) and a plain GPIO pin (software square wave)
// and builds real STM32 firmware with arm-none-eabi-gcc when available.
func TestPassiveBuzzerGeneratedProjectBuilds(t *testing.T) {
	p := NewProject("buzzer_build", "STM32F103C8T6")
	p.Settings.Toolchain = "arm-none-eabi-gcc"
	main := p.Main()
	addInit := func(instance, model, pin, bus string) *Block {
		b := p.AddBlock(main, "component.init", 0, 0)
		b.Params["component"] = "buzzer"
		b.Params["instance"] = instance
		b.Params["model"] = model
		b.Params["pin"] = pin
		b.Params["bus"] = bus
		b.Params["address"] = "-"
		return b
	}
	b1 := addInit("buzzer1", "无源蜂鸣器", "PA6", "GPIO")
	b2 := addInit("buzzer2", "无源蜂鸣器", "PB12", "GPIO")
	p.AddEdge(main, b1.ID, "out", b2.ID, "in")
	prev := b2
	for _, item := range []struct {
		instance, channel, value string
	}{
		{"buzzer1", "beep", "100"},
		{"buzzer1", "tone", "2000:100"},
		{"buzzer2", "tone", "1500:80"},
		{"buzzer2", "beep", "60"},
		{"buzzer2", "on_off", "0"},
	} {
		w := p.AddBlock(main, "component.write", 0, 0)
		w.Params["component"] = "buzzer"
		w.Params["instance"] = item.instance
		w.Params["model"] = "无源蜂鸣器"
		w.Params["channel"] = item.channel
		w.Params["value"] = item.value
		p.AddEdge(main, prev.ID, "out", w.ID, "in")
		prev = w
	}
	gp := GenerateProjectForTarget(p)
	bsp := generatedFileContent(gp, "Core/Src/bsp_stm32.c")
	for _, want := range []string{
		"static int bsp_buzzer_is_passive",
		"static void bsp_buzzer_software_tone",
		"static void bsp_buzzer_tone",
		"bsp_pin_timer_route(pin, &timer, &channel)",
	} {
		if !strings.Contains(bsp, want) {
			t.Fatalf("generated bsp_stm32.c missing %q", want)
		}
	}
	mainSrc := generatedFileContent(gp, "Core/Src/main.c") + generatedFileContent(gp, "Core/Src/blocks.c")
	if !strings.Contains(mainSrc, `"无源蜂鸣器"`) || !strings.Contains(mainSrc, `"tone"`) {
		t.Fatalf("generated project missing passive buzzer calls:\n%s", mainSrc)
	}
	if findCompiler("arm-none-eabi-gcc") == nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	fwBase := t.TempDir()
	t.Setenv("TILEMCU_FIRMWARE_DIR", fwBase)
	res := CompileProject(p, "auto")
	if res == nil || !res.OK {
		out := ""
		if res != nil {
			out = res.Output
		}
		t.Fatalf("passive buzzer STM32 project build failed: %+v\n%s", res, out)
	}
}
