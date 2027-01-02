package app

import (
	"os"
	"strings"
	"testing"
)

// TestInputHIDHardwareDriverCoverage verifies the STM32 BSP has real
// quadrature encoder and analog joystick paths instead of falling back to a
// single GPIO level read for every input_hid model.
func TestInputHIDHardwareDriverCoverage(t *testing.T) {
	raw, err := os.ReadFile("templates/bsp_stm32.c")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	for _, want := range []string{
		"static int bsp_hid_is_encoder(const char *md)",
		"static int bsp_hid_is_joystick(const char *md, const char *bus)",
		"static int bsp_hid_encoder_poll(void)",
		"static int bsp_hid_button_pressed(void)",
		"g_comp_cur->hid_enc_count += d;",
		"bsp_gpio_init(g_comp_pin, BSP_GPIO_ANALOG);",
		"bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch2)",
		"case BSP_COMP_ID_INPUT_HID:",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("templates/bsp_stm32.c missing input_hid driver marker %q", want)
		}
	}
}

// TestInputHIDGeneratedProjectBuilds generates EC11 + KY-023 blocks and builds
// real STM32 firmware with arm-none-eabi-gcc when the toolchain is present.
func TestInputHIDGeneratedProjectBuilds(t *testing.T) {
	p := NewProject("input_hid_build", "STM32F103C8T6")
	p.Settings.Toolchain = "arm-none-eabi-gcc"
	main := p.Main()

	addInit := func(instance, model, pin, pin2, pin3, bus string) *Block {
		b := p.AddBlock(main, "component.init", 0, 0)
		b.Params["component"] = "input_hid"
		b.Params["instance"] = instance
		b.Params["model"] = model
		b.Params["pin"] = pin
		b.Params["pin2"] = pin2
		b.Params["pin3"] = pin3
		b.Params["bus"] = bus
		b.Params["address"] = "-"
		return b
	}
	ec := addInit("enc1", "EC11", "PA0", "PA1", "PA2", "GPIO")
	joy := addInit("joy1", "KY-023", "PA4", "PA5", "", "ADC1")
	p.AddEdge(main, ec.ID, "out", joy.ID, "in")

	var prev = joy
	for _, item := range []struct {
		instance, model, channel string
	}{
		{"enc1", "EC11", "encoder_count"},
		{"enc1", "EC11", "encoder_dir"},
		{"enc1", "EC11", "button"},
		{"joy1", "KY-023", "x"},
		{"joy1", "KY-023", "y"},
	} {
		r := p.AddBlock(main, "component.read", 0, 0)
		r.Params["component"] = "input_hid"
		r.Params["instance"] = item.instance
		r.Params["model"] = item.model
		r.Params["channel"] = item.channel
		r.Params["variable"] = "v_" + item.channel
		p.AddEdge(main, prev.ID, "out", r.ID, "in")
		prev = r
	}
	w := p.AddBlock(main, "component.write", 0, 0)
	w.Params["component"] = "input_hid"
	w.Params["instance"] = "enc1"
	w.Params["model"] = "EC11"
	w.Params["channel"] = "reset"
	w.Params["value"] = "1"
	p.AddEdge(main, prev.ID, "out", w.ID, "in")

	gp := GenerateProjectForTarget(p)
	bsp := generatedFileContent(gp, "Core/Src/bsp_stm32.c")
	for _, want := range []string{
		"static int bsp_hid_is_encoder",
		"static int bsp_hid_encoder_poll",
		"bsp_gpio_init(g_comp_pin, BSP_GPIO_ANALOG);",
		"g_comp_cur->hid_enc_count += d;",
		"g_comp_cur->hid_enc_count = 0;",
	} {
		if !strings.Contains(bsp, want) {
			t.Fatalf("generated bsp_stm32.c missing %q", want)
		}
	}
	blocks := generatedFileContent(gp, "Core/Src/blocks.c")
	mainSrc := generatedFileContent(gp, "Core/Src/main.c") + blocks
	if !strings.Contains(mainSrc, `"KY-023"`) || !strings.Contains(mainSrc, `"EC11"`) {
		t.Fatalf("generated project missing input_hid model init calls:\n%s", mainSrc)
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
		t.Fatalf("input_hid STM32 project build failed: %+v\n%s", res, out)
	}
}
