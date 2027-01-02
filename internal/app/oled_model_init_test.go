package app

import (
	"strings"
	"testing"
)

func findOLEDModelOp(t *testing.T, suffix string) *BlockDef {
	t.Helper()
	var fallback *BlockDef
	for _, d := range ModelBlocksForFamily("oled") {
		if !strings.HasSuffix(d.Type, suffix) {
			continue
		}
		if strings.Contains(strings.ToLower(d.Name), "ssd1306") && strings.Contains(strings.ToUpper(d.Name), "I2C") {
			return d
		}
		if fallback == nil {
			fallback = d
		}
	}
	if fallback == nil {
		t.Fatalf("missing OLED model block %s", suffix)
	}
	return fallback
}

func generatedOLEDCode(p *Project) string {
	gp := GenerateProject(p)
	var all strings.Builder
	for _, f := range gp.Files {
		if strings.Contains(f.Path, "oled") || f.Path == "Core/Src/main.c" || f.Path == "Core/Src/blocks.c" {
			all.WriteString("\n/* " + f.Path + " */\n")
			all.WriteString(f.Content)
		}
	}
	return all.String()
}

func TestOLEDModelInitMatchesNativeInitAndDrivesFramebuffer(t *testing.T) {
	initDef := findOLEDModelOp(t, ".init")
	want := map[string]bool{"interface": false, "driver": false, "width": false, "height": false, "scl": false, "sda": false, "sck": false, "mosi": false, "cs": false}
	for _, pd := range initDef.Params {
		if _, ok := want[pd.Key]; ok {
			want[pd.Key] = true
		}
	}
	for k, ok := range want {
		if !ok {
			t.Fatalf("OLED model init missing param %q", k)
		}
	}

	p := NewProject("oled_model_init", "STM32F103C8T6")
	r := p.Main()
	initB := p.AddBlock(r, initDef.Type, 0, 0)
	initB.Params["width"] = "160"
	initB.Params["height"] = "80"
	initB.Params["interface"] = "I2C"
	initB.Params["scl"] = "PB8"
	initB.Params["sda"] = "PB9"
	writeB := p.AddBlock(r, findOLEDWriteTextDef(t).Type, 0, 0)
	p.AddEdge(r, initB.ID, "out", writeB.ID, "in")
	writeB.Params["value"] = "OK"

	a := newApp()
	a.dismissModeHint()
	a.proj = p
	a.curRoutineID = p.MainRoutine
	if w, h := oledDisplaySizeForBlock(p, initB); w != 160 || h != 80 {
		t.Fatalf("model init display size = %dx%d, want 160x80", w, h)
	}
	if w, h := oledFramebufferSizeForProject(p); w != 160 || h != 80 {
		t.Fatalf("model init framebuffer size = %dx%d, want 160x80", w, h)
	}
	i2cParams := a.visibleParams(initB)
	hasKey := func(ps []ParamDef, key string) bool {
		for _, pd := range ps {
			if pd.Key == key {
				return true
			}
		}
		return false
	}
	if !hasKey(i2cParams, "scl") || !hasKey(i2cParams, "sda") || hasKey(i2cParams, "sck") || hasKey(i2cParams, "pin") {
		t.Fatalf("I2C OLED model init visible params wrong: %+v", i2cParams)
	}
	initB.Params["interface"] = "SPI"
	initB.Params["bus"] = "SPI1"
	spiParams := a.visibleParams(initB)
	if !hasKey(spiParams, "sck") || !hasKey(spiParams, "mosi") || !hasKey(spiParams, "cs") || hasKey(spiParams, "scl") || hasKey(spiParams, "address") {
		t.Fatalf("SPI OLED model init visible params wrong: %+v", spiParams)
	}

	initB.Params["interface"] = "I2C"
	initB.Params["bus"] = "I2C1"
	initB.Params["sck"] = ""
	initB.Params["mosi"] = ""
	initB.Params["miso"] = ""
	initB.Params["cs"] = ""
	all := generatedOLEDCode(p)
	if !strings.Contains(all, `oled_set_pins("PB8", "PB9", "", "", "", "");`) {
		t.Fatalf("model init did not emit OLED pins:\n%s", all)
	}
	if !strings.Contains(all, `oled_init("I2C", "I2C1", "0x3C", 160, 80, "SSD1306");`) {
		t.Fatalf("model init did not emit custom resolution/driver:\n%s", all)
	}
	if !strings.Contains(all, "void oled_set_contrast(int contrast)") {
		t.Fatalf("generated OLED driver missing oled_set_contrast:\n%s", all)
	}
}

func TestOLEDModelWriteControlBlocksUseDedicatedDriver(t *testing.T) {
	p := NewProject("oled_model_control", "STM32F103C8T6")
	r := p.Main()
	initB := p.AddBlock(r, findOLEDModelOp(t, ".init").Type, 0, 0)
	prev := initB.ID
	power := p.AddBlock(r, findOLEDModelOp(t, ".write_power").Type, 0, 0)
	power.Params["value"] = "0"
	p.AddEdge(r, prev, "out", power.ID, "in")
	prev = power.ID
	invert := p.AddBlock(r, findOLEDModelOp(t, ".write_invert").Type, 0, 0)
	invert.Params["value"] = "正常显示"
	p.AddEdge(r, prev, "out", invert.ID, "in")
	prev = invert.ID
	bright := p.AddBlock(r, findOLEDModelOp(t, ".write_brightness").Type, 0, 0)
	bright.Params["value"] = "80"
	p.AddEdge(r, prev, "out", bright.ID, "in")
	prev = bright.ID
	clear := p.AddBlock(r, findOLEDModelOp(t, ".write_clear").Type, 0, 0)
	p.AddEdge(r, prev, "out", clear.ID, "in")

	all := generatedOLEDCode(p)
	for _, want := range []string{"oled_power(0);", "oled_invert(0);", "oled_set_contrast(80);", "oled_clear();", "oled_flush();"} {
		if !strings.Contains(all, want) {
			t.Fatalf("OLED model control codegen missing %q:\n%s", want, all)
		}
	}
	if strings.Contains(all, "tile_component_write_model") {
		t.Fatalf("OLED model control block leaked generic component runtime:\n%s", all)
	}
}

func TestGenericComponentInitOLEDUsesNativeParams(t *testing.T) {
	p := NewProject("oled_generic_init", "STM32F103C8T6")
	r := p.Main()
	initB := p.AddBlock(r, "component.init", 0, 0)
	initB.Params["component"] = "oled"
	initB.Params["model"] = "SSD1306"
	initB.Params["interface"] = "SPI"
	initB.Params["bus"] = "SPI1"
	initB.Params["width"] = "96"
	initB.Params["height"] = "32"
	initB.Params["sck"] = "PA5"
	initB.Params["mosi"] = "PA7"
	initB.Params["cs"] = "PA4"
	writeB := p.AddBlock(r, "component.write", 0, 0)
	p.AddEdge(r, initB.ID, "out", writeB.ID, "in")
	writeB.Params["component"] = "oled"
	writeB.Params["model"] = "SSD1306"
	writeB.Params["channel"] = "text"
	writeB.Params["value"] = "Hi"
	writeB.Params["font"] = "8x16"
	writeB.Params["line"] = "1"

	all := generatedOLEDCode(p)
	if !strings.Contains(all, `oled_set_pins("", "", "PA5", "PA7", "", "PA4");`) {
		t.Fatalf("generic OLED init missing SPI pins:\n%s", all)
	}
	if !strings.Contains(all, `oled_init("SPI", "SPI1", "0x3C", 96, 32, "SSD1306");`) {
		t.Fatalf("generic OLED init missing custom size/interface:\n%s", all)
	}
	if !strings.Contains(all, `oled_show_text(1, "Hi", 16);`) {
		t.Fatalf("generic OLED write text not routed to dedicated driver:\n%s", all)
	}
}
