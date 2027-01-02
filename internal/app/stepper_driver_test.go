package app

import (
	"os"
	"strings"
	"testing"
)

// TestStepperHardwareDriverCoverage verifies the STM32 BSP drives real
// STEP/DIR pulse trains and ULN2003 four-phase sequences.
func TestStepperHardwareDriverCoverage(t *testing.T) {
	raw, err := os.ReadFile("templates/bsp_stm32.c")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	for _, want := range []string{
		"static int bsp_stepper_is_four_phase(const char *md)",
		"static void bsp_stepper_step_dir(const char *step_pin, const char *dir_pin, int steps, int speed)",
		"static void bsp_stepper_four_phase(const char *p1, const char *p2, const char *p3, const char *p4,",
		"static void bsp_stepper_off(const char *p1, const char *p2, const char *p3, const char *p4)",
		"static const unsigned char seq[8] = {0x01, 0x03, 0x02, 0x06, 0x04, 0x0C, 0x08, 0x09};",
		"strstr(ch, \"speed\")",
		"bsp_stepper_step_dir(g_comp_pin, g_comp_cur->pin2, iv, speed);",
		"bsp_stepper_four_phase(g_comp_pin, g_comp_cur->pin2, g_comp_cur->pin3, g_comp_cur->pin4, iv, speed);",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("templates/bsp_stm32.c missing stepper driver marker %q", want)
		}
	}
}

func TestUxStepperPresetsUseFourPhasePins(t *testing.T) {
	count := 0
	for _, s := range uxProjects {
		for _, c := range s.Comps {
			if c.Component != "stepper" {
				continue
			}
			count++
			pins := []string{c.Pin, c.Pin2, c.Pin3, c.Pin4}
			for i, pin := range pins {
				if strings.TrimSpace(pin) == "" {
					t.Errorf("%s: stepper %s missing phase pin %d (got %v)", s.ID, c.Instance, i+1, pins)
				}
			}
			// Make sure no other component in the same preset shares a stepper pin.
			used := map[string]string{}
			for _, o := range s.Comps {
				if o.Key == c.Key {
					continue
				}
				for _, f := range []string{o.Pin, o.Pin2, o.Pin3, o.Pin4, o.TX, o.RX} {
					for _, op := range strings.Split(f, ",") {
						if op != "" && op != "-" {
							used[op] = o.Instance
						}
					}
				}
			}
			// The preset generator also adds fixed OLED I2C, UART and LED pins.
			for _, reserved := range []string{"PB6", "PB7", "PA9", "PA10", "PC13"} {
				used[reserved] = "board"
			}
			for _, pin := range pins {
				if owner, ok := used[pin]; ok {
					t.Errorf("%s: stepper pin %s collides with %s", s.ID, pin, owner)
				}
			}
		}
	}
	if count == 0 {
		t.Fatal("no ux stepper presets found to verify")
	}
	p := buildUxProject(uxSpec{ID: "stepper-ux-check", Name: "Stepper UX", Chip: "STM32F103C8T6",
		Comps: []uxComp{uxStepper("step1", "PA4", "PA5", "PA6", "PA7")}})
	gp := GenerateProjectForTarget(p)
	src := generatedFileContent(gp, "Core/Src/main.c") + generatedFileContent(gp, "Core/Src/blocks.c")
	if !strings.Contains(src, "28BYJ-48") || !strings.Contains(src, "PA4,PA5,PA6,PA7") {
		t.Fatalf("ux stepper preset did not pass four-phase pins to component init:\n%s", src)
	}
}

func TestStepperSpeedBlockAvailable(t *testing.T) {
	ensureModelBlocks()
	foundSteps, foundSpeed, foundRelease := false, false, false
	for _, def := range modelBlockList {
		if def == nil || def.FamilyID != "stepper" || def.OpType != "component.write" {
			continue
		}
		for _, p := range def.Params {
			if p.Key == "channel" && p.Locked {
				switch p.Default {
				case "steps":
					foundSteps = true
				case "speed":
					foundSpeed = true
				case "release":
					foundRelease = true
				}
			}
		}
	}
	if !foundSteps || !foundSpeed || !foundRelease {
		t.Fatalf("stepper model blocks missing ops: steps=%v speed=%v release=%v", foundSteps, foundSpeed, foundRelease)
	}
}

// TestStepperGeneratedProjectBuilds builds a real STM32F103 project with both
// a STEP/DIR driver (A4988) and a ULN2003 four-wire 28BYJ-48.
func TestStepperGeneratedProjectBuilds(t *testing.T) {
	p := NewProject("stepper_build", "STM32F103C8T6")
	p.Settings.Toolchain = "arm-none-eabi-gcc"
	main := p.Main()
	addInit := func(instance, model string, pins ...string) *Block {
		b := p.AddBlock(main, "component.init", 0, 0)
		b.Params["component"] = "stepper"
		b.Params["instance"] = instance
		b.Params["model"] = model
		for i, pin := range pins {
			key := "pin"
			if i > 0 {
				key = "pin" + string(rune('0'+i+1))
			}
			b.Params[key] = pin
		}
		b.Params["bus"] = "GPIO"
		b.Params["address"] = "-"
		return b
	}
	stepDir := addInit("stepper_sd", "A4988", "PA0", "PA1")
	uln := addInit("stepper_uln", "28BYJ-48", "PB6", "PB7", "PB8", "PB9")
	p.AddEdge(main, stepDir.ID, "out", uln.ID, "in")
	prev := uln
	for _, item := range []struct {
		instance, model, channel, value string
	}{
		{"stepper_sd", "A4988", "speed", "800"},
		{"stepper_sd", "A4988", "steps", "200"},
		{"stepper_sd", "A4988", "steps", "-50"},
		{"stepper_uln", "28BYJ-48", "speed", "600"},
		{"stepper_uln", "28BYJ-48", "steps", "128"},
		{"stepper_uln", "28BYJ-48", "release", "1"},
	} {
		w := p.AddBlock(main, "component.write", 0, 0)
		w.Params["component"] = "stepper"
		w.Params["instance"] = item.instance
		w.Params["model"] = item.model
		w.Params["channel"] = item.channel
		w.Params["value"] = item.value
		p.AddEdge(main, prev.ID, "out", w.ID, "in")
		prev = w
	}
	gp := GenerateProjectForTarget(p)
	bsp := generatedFileContent(gp, "Core/Src/bsp_stm32.c")
	for _, want := range []string{
		"static int bsp_stepper_is_four_phase",
		"static void bsp_stepper_step_dir",
		"static void bsp_stepper_four_phase",
		"bsp_stepper_step_dir(g_comp_pin, g_comp_cur->pin2, iv, speed);",
		"bsp_stepper_four_phase(g_comp_pin, g_comp_cur->pin2, g_comp_cur->pin3, g_comp_cur->pin4, iv, speed);",
	} {
		if !strings.Contains(bsp, want) {
			t.Fatalf("generated bsp_stm32.c missing %q", want)
		}
	}
	mainSrc := generatedFileContent(gp, "Core/Src/main.c") + generatedFileContent(gp, "Core/Src/blocks.c")
	if !strings.Contains(mainSrc, `"A4988", "PA0,PA1"`) || !strings.Contains(mainSrc, `"28BYJ-48", "PB6,PB7,PB8,PB9"`) {
		t.Fatalf("generated main.c did not pass correct pin lists:\n%s", mainSrc)
	}
	if !strings.Contains(mainSrc, `"speed"`) || !strings.Contains(mainSrc, `"release"`) {
		t.Fatalf("generated project missing stepper speed/release calls:\n%s", mainSrc)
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
		t.Fatalf("stepper STM32 project build failed: %+v\n%s", res, out)
	}
}
