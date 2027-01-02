package app

import (
	"strings"
	"testing"
)

func TestOLEDI2CSpeedParamAndBatchFlushCodegen(t *testing.T) {
	p := NewProject("oled_i2c_speed", "STM32F103C8T6")
	r := p.Main()
	initB := p.AddBlock(r, "oled.init", 0, 0)
	initB.Params["interface"] = "I2C"
	initB.Params["bus"] = "I2C2"
	initB.Params["speed"] = "100000"
	show := p.AddBlock(r, "oled.show", 0, 0)
	show.Params["text"] = "OK"
	show.Params["line"] = "1"
	p.AddEdge(r, initB.ID, "out", show.ID, "in")

	gp := GenerateProject(p)
	byPath := map[string]string{}
	for _, f := range gp.Files {
		byPath[f.Path] = f.Content
	}
	all := byPath["Core/Src/main.c"] + byPath["Core/Src/blocks.c"]
	if !strings.Contains(all, "oled_set_i2c_speed(100000);") {
		t.Fatalf("OLED speed override was not emitted into generated code:\n%s", all)
	}
	driver := byPath["Core/Src/oled.c"]
	if strings.Contains(driver, "400000") {
		t.Fatalf("oled.c still hardcodes 400000:\n%s", driver)
	}
	for _, want := range []string{
		"tile_i2c_write_bytes(g_oled_bus, g_oled_addr, 0x40, data, len);",
		"static void oled_flush_pages(int first, int last)",
		"oled_set_i2c_speed(int hz)",
		"tile_i2c_init(g_oled_bus, speed, g_oled_scl, g_oled_sda);",
	} {
		if !strings.Contains(driver, want) {
			t.Fatalf("oled.c missing %q", want)
		}
	}
	if !strings.Contains(byPath["Core/Inc/oled.h"], "oled_set_i2c_speed(int hz);") {
		t.Fatal("oled.h missing oled_set_i2c_speed declaration")
	}
}

func TestOLEDI2CSpeedDefaultsToFollowBus(t *testing.T) {
	def := BlockDefByType("oled.init")
	if def == nil {
		t.Fatal("oled.init block definition missing")
	}
	found := false
	for _, pd := range def.Params {
		if pd.Key == "speed" {
			found = true
			if pd.Default != "跟随总线" {
				t.Fatalf("oled.init speed default = %q, want 跟随总线", pd.Default)
			}
		}
	}
	if !found {
		t.Fatal("oled.init missing speed parameter")
	}
	p := NewProject("oled_i2c_default_speed", "STM32F103C8T6")
	r := p.Main()
	initB := p.AddBlock(r, "oled.init", 0, 0)
	initB.Params["interface"] = "I2C"
	initB.Params["bus"] = "I2C2"
	show := p.AddBlock(r, "oled.show", 0, 0)
	show.Params["text"] = "OK"
	p.AddEdge(r, initB.ID, "out", show.ID, "in")
	gp := GenerateProject(p)
	all := ""
	for _, f := range gp.Files {
		if f.Path == "Core/Src/main.c" || f.Path == "Core/Src/blocks.c" {
			all += f.Content
		}
	}
	if strings.Contains(all, "oled_set_i2c_speed(") {
		t.Fatalf("follow-bus OLED init should not force a speed:\n%s", all)
	}
	if !strings.Contains(all, `oled_init("I2C", "I2C2",`) {
		t.Fatalf("generated code missing I2C2 oled_init:\n%s", all)
	}
}

func TestOLEDModelInitVisibleSpeedParam(t *testing.T) {
	initDef := findOLEDModelOp(t, ".init")
	p := NewProject("oled_model_speed", "STM32F103C8T6")
	r := p.Main()
	b := p.AddBlock(r, initDef.Type, 0, 0)
	b.Params["interface"] = "I2C"
	a := newApp()
	a.dismissModeHint()
	a.proj = p
	hasSpeed := false
	for _, pd := range a.visibleParams(b) {
		if pd.Key == "speed" {
			hasSpeed = true
		}
	}
	if !hasSpeed {
		t.Fatal("I2C OLED model init should expose speed parameter")
	}
	b.Params["interface"] = "I2C"
	b.Params["speed"] = "400000"
	gp := GenerateProject(p)
	all := ""
	for _, f := range gp.Files {
		if f.Path == "Core/Src/main.c" || f.Path == "Core/Src/blocks.c" {
			all += f.Content
		}
	}
	if !strings.Contains(all, "oled_set_i2c_speed(400000);") {
		t.Fatalf("model init did not emit speed override:\n%s", all)
	}
	b.Params["interface"] = "SPI"
	for _, pd := range a.visibleParams(b) {
		if pd.Key == "speed" {
			t.Fatal("SPI OLED model init should hide I2C speed parameter")
		}
	}
}

func TestI2CModeSwitchParamAndCodegen(t *testing.T) {
	p := NewProject("i2c_mode_switch", "STM32F103C8T6")
	r := p.Main()
	i2c := p.AddBlock(r, "i2c.init", 0, 0)
	i2c.Params["instance"] = "I2C2"
	i2c.Params["mode"] = "软件 I2C"
	oled := p.AddBlock(r, "oled.init", 0, 0)
	oled.Params["interface"] = "I2C"
	oled.Params["bus"] = "I2C2"
	oled.Params["mode"] = "硬件 I2C"
	p.AddEdge(r, i2c.ID, "out", oled.ID, "in")

	gp := GenerateProject(p)
	all := ""
	for _, f := range gp.Files {
		if f.Path == "Core/Src/main.c" || f.Path == "Core/Src/blocks.c" {
			all += f.Content
		}
	}
	if !strings.Contains(all, "tile_i2c_set_mode(\"I2C2\", 2);") {
		t.Fatalf("i2c.init mode codegen missing set_mode:\n%s", all)
	}
	if !strings.Contains(all, "oled_set_i2c_mode(1);") {
		t.Fatalf("oled.init mode override missing:\n%s", all)
	}

	a := newApp()
	a.dismissModeHint()
	a.proj = p
	for _, pd := range a.visibleParams(oled) {
		if pd.Key == "mode" {
			if pd.Default != "跟随总线" {
				t.Fatalf("oled.init mode default = %q", pd.Default)
			}
			return
		}
	}
	t.Fatal("oled.init should expose I2C mode parameter")
}

func TestI2CModeParamHiddenForSPIAndAutoDefault(t *testing.T) {
	i2cDef := BlockDefByType("i2c.init")
	if i2cDef == nil {
		t.Fatal("i2c.init block definition missing")
	}
	found := false
	for _, pd := range i2cDef.Params {
		if pd.Key == "mode" {
			found = true
			if pd.Default != "自动" {
				t.Fatalf("i2c.init mode default = %q, want 自动", pd.Default)
			}
		}
	}
	if !found {
		t.Fatal("i2c.init missing mode parameter")
	}
	initDef := findOLEDModelOp(t, ".init")
	p := NewProject("oled_spi_mode", "STM32F103C8T6")
	r := p.Main()
	b := p.AddBlock(r, initDef.Type, 0, 0)
	b.Params["interface"] = "SPI"
	a := newApp()
	a.dismissModeHint()
	a.proj = p
	for _, pd := range a.visibleParams(b) {
		if pd.Key == "mode" {
			t.Fatal("SPI OLED init should hide I2C mode parameter")
		}
	}
}
