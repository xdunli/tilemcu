//go:build !js

package app

import (
	"strings"
	"testing"
)

func generatedFileByPath(gp *GeneratedProject, path string) string {
	if gp == nil {
		return ""
	}
	for _, f := range gp.Files {
		if f.Path == path {
			return f.Content
		}
	}
	return ""
}

func TestOLEDSlotsFollowOLEDInstancesOnly(t *testing.T) {
	p := NewProject("oled_slots_regression", "STM32F103C8T6")
	main := p.Main()
	var blocks []*Block
	for i, cid := range []string{"dht", "pir", "flame", "mq_gas", "soil", "ldr", "buzzer", "relay", "servo"} {
		b := p.AddBlock(main, "component.init", float32(i), 0)
		b.Params["component"] = cid
		blocks = append(blocks, b)
	}
	oledInit := p.AddBlock(main, "oled.init", 10, 0)
	oledShow := p.AddBlock(main, "oled.show", 11, 0)
	oledShow.Params["text"] = "OK"
	blocks = append(blocks, oledInit, oledShow)
	for i := 0; i+1 < len(blocks); i++ {
		p.AddEdge(main, blocks[i].ID, "out", blocks[i+1].ID, "in")
	}

	gp := GenerateProject(p)
	oledC := generatedFileByPath(gp, "Core/Src/oled.c")
	if !strings.Contains(oledC, "#define OLED_SLOT_COUNT 1") {
		t.Fatalf("expected OLED_SLOT_COUNT 1 for a single OLED instance, got:\n%s", firstLines(oledC, 25))
	}
	if !strings.Contains(oledC, "static oled_ctx_t g_oled_ctx[OLED_SLOT_COUNT];") {
		t.Fatalf("OLED framebuffer array is not sized by OLED_SLOT_COUNT:\n%s", firstLines(oledC, 25))
	}
	if strings.Contains(oledC, "g_oled_ctx[8]") {
		t.Fatal("fixed 8-slot OLED framebuffer array must be gone")
	}
	mainC := generatedFileByPath(gp, "Core/Src/main.c")
	if !strings.Contains(mainC, "oled_instance_select(0);") {
		t.Fatalf("OLED blocks should select OLED slot 0 independent of other components:\n%s", mainC)
	}

	p2 := NewProject("oled_slots_two", "STM32F103C8T6")
	main2 := p2.Main()
	o1 := p2.AddBlock(main2, "oled.init", 0, 0)
	o1.Params["instance"] = "screen_a"
	o2 := p2.AddBlock(main2, "oled.init", 1, 0)
	o2.Params["instance"] = "screen_b"
	s1 := p2.AddBlock(main2, "oled.show", 2, 0)
	s1.Params["instance"] = "screen_a"
	s1.Params["text"] = "A"
	s2 := p2.AddBlock(main2, "oled.show", 3, 0)
	s2.Params["instance"] = "screen_b"
	s2.Params["text"] = "B"
	p2.AddEdge(main2, o1.ID, "out", s1.ID, "in")
	p2.AddEdge(main2, o2.ID, "out", s2.ID, "in")
	gp2 := GenerateProject(p2)
	oledC2 := generatedFileByPath(gp2, "Core/Src/oled.c")
	if !strings.Contains(oledC2, "#define OLED_SLOT_COUNT 2") || !strings.Contains(oledC2, "static oled_ctx_t g_oled_ctx[OLED_SLOT_COUNT];") {
		t.Fatalf("expected 2 OLED slots for two OLED instances:\n%s", firstLines(oledC2, 25))
	}
	mainC2 := generatedFileByPath(gp2, "Core/Src/main.c")
	for _, want := range []string{"oled_instance_select(0);", "oled_instance_select(1);"} {
		if !strings.Contains(mainC2, want) {
			t.Fatalf("missing %q in generated OLED instance selects:\n%s", want, mainC2)
		}
	}
}

func firstLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}

func TestSTM32HardwareFixesInGeneratedProject(t *testing.T) {
	p := NewProject("stm32_hw_fixes", "STM32F103C8T6")
	p.Settings.TargetPlatform = "keil"
	p.Settings.Toolchain = "armcc6"
	main := p.Main()
	var blocks []*Block
	for i, cid := range []string{"flame", "pir", "mq_gas"} {
		b := p.AddBlock(main, "component.init", float32(i), 0)
		b.Params["component"] = cid
		if cid == "mq_gas" {
			b.Params["model"] = "MQ-7"
			b.Params["clean_air_zero"] = "开启"
		}
		blocks = append(blocks, b)
	}
	ol := p.AddBlock(main, "oled.init", 5, 0)
	sh := p.AddBlock(main, "oled.show", 6, 0)
	sh.Params["text"] = "ok"
	blocks = append(blocks, ol, sh)
	for i := 0; i+1 < len(blocks); i++ {
		p.AddEdge(main, blocks[i].ID, "out", blocks[i+1].ID, "in")
	}

	gp := GenerateProjectForTarget(p)
	mainC := generatedFileByPath(gp, "Core/Src/main.c")
	if !strings.Contains(mainC, `component_write_model(`) || !strings.Contains(mainC, `"auto_zero"`) || !strings.Contains(mainC, `"1"`) {
		t.Fatalf("MQ clean-air auto-zero switch was not emitted after init:\n%s", mainC)
	}
	bsp := generatedFileByPath(gp, "Core/Src/bsp_stm32.c")
	if bsp == "" {
		t.Fatal("missing generated Core/Src/bsp_stm32.c")
	}
	checks := []string{
		"ctx->rx_armed = 0;\n    bsp_uart_irq_enable(ctx->name);\n    bsp_uart_arm_rx(ctx);",
		"case BSP_COMP_ID_PIR:\n        /* HC-SR501",
		"bsp_gpio_init(g_comp_pin, BSP_GPIO_IN_PULLDOWN); break;",
		"int inv = 4095 - bsp_clamp(adc, 0, 4095);",
		"return inv * 100 / 4095;",
		"inv > g_comp_threshold",
		"mq_auto_zero",
		"mq_baseline",
		"BSP_FAMILY_F1",
		": 100000);",
	}
	for _, want := range checks {
		if !strings.Contains(bsp, want) {
			t.Fatalf("generated bsp_stm32.c missing %q", want)
		}
	}
	if strings.Contains(bsp, "HAL_UART_Receive(&ctx->handle") {
		t.Fatal("bsp_uart_recv still contains the blocking HAL_UART_Receive(..., 50) fallback")
	}
	if !strings.Contains(bspSTM32Source, "bsp_uart_recv_wait(const char *instance") ||
		strings.Contains(bspSTM32Source, "HAL_UART_Receive(&ctx->handle") {
		t.Fatal("raw BSP template missing non-blocking RX ring helper or still has blocking recv fallback")
	}

	def := BlockDefByType("component.init")
	if def == nil {
		t.Fatal("missing component.init block definition")
	}
	c := ComponentByID("mq_gas")
	if c == nil {
		t.Fatal("missing mq_gas component definition")
	}
	mqBlock := &Block{Type: "component.init", Params: map[string]string{"component": "mq_gas"}}
	params := componentInitVisibleParams(def.Params, *c, mqBlock)
	found := false
	for _, pd := range params {
		if pd.Key == "clean_air_zero" {
			found = true
			if pd.Default != "关闭" || len(pd.Options) != 2 {
				t.Fatalf("unexpected clean_air_zero param definition: %+v", pd)
			}
		}
	}
	if !found {
		t.Fatal("component.init UI params for mq_gas missing clean_air_zero switch")
	}
}
