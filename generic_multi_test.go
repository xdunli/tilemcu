package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func hostGCCPath() string {
	if p, err := exec.LookPath("gcc"); err == nil {
		return p
	}
	if _, err := os.Stat(`F:\Toolchains\mingw64\bin\gcc.exe`); err == nil {
		return `F:\Toolchains\mingw64\bin\gcc.exe`
	}
	return ""
}

func compileGeneratedHost(t *testing.T, gp *GeneratedProject) {
	t.Helper()
	gcc := hostGCCPath()
	if gcc == "" {
		t.Skip("gcc not available")
	}
	dir := t.TempDir()
	writeGeneratedProject(t, dir, gp)
	out := filepath.Join(dir, "generic_sim.exe")
	args := []string{"-std=c11", "-Wall", "-Wextra", "-ICore/Inc", "-Idrivers", "-Iextra",
		"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c"}
	if _, err := os.Stat(filepath.Join(dir, "Core", "Src", "oled.c")); err == nil {
		args = append(args, "Core/Src/oled.c")
	}
	if _, err := os.Stat(filepath.Join(dir, "Core", "Src", "oled_font.c")); err == nil {
		args = append(args, "Core/Src/oled_font.c")
	}
	if _, err := os.Stat(filepath.Join(dir, "Core", "Src", "tile_key.c")); err == nil {
		args = append(args, "Core/Src/tile_key.c")
	}
	if _, err := os.Stat(filepath.Join(dir, "Core", "Src", "tile_vision.c")); err == nil {
		args = append(args, "Core/Src/tile_vision.c")
	}
	if _, err := os.Stat(filepath.Join(dir, "Core", "Src", "tile_tds.c")); err == nil {
		args = append(args, "Core/Src/tile_tds.c")
	}
	if _, err := os.Stat(filepath.Join(dir, "Core", "Src", "tile_tjc.c")); err == nil {
		args = append(args, "Core/Src/tile_tjc.c")
	}
	if _, err := os.Stat(filepath.Join(dir, "Core", "Src", "tile_rf24.c")); err == nil {
		args = append(args, "Core/Src/tile_rf24.c")
	}
	args = append(args, "-o", out)
	cmd := exec.Command(gcc, args...)
	cmd.Dir = dir
	if dump, err := cmd.CombinedOutput(); err != nil {
		msg := string(dump)
		if len(msg) > 7000 {
			msg = msg[len(msg)-7000:]
		}
		t.Fatalf("generated C failed to compile: %v\n%s", err, msg)
	}
}

func TestGenericMultiSensorTemplateAndCompile(t *testing.T) {
	tpl := TemplateByID("multi-sensor-spi")
	if tpl == nil {
		t.Fatal("missing multi-sensor-spi template")
	}
	p := tpl.Build()
	if len(p.Variables) < 6 {
		t.Fatalf("template should predeclare user variables, got %+v", p.Variables)
	}
	gp := GenerateProject(p)
	var all, blocksSrc, headerSrc strings.Builder
	for _, f := range gp.Files {
		all.WriteString(f.Path + "\n" + f.Content + "\n")
		switch f.Path {
		case "Core/Src/blocks.c", "Core/Src/main.c":
			blocksSrc.WriteString(f.Content)
			blocksSrc.WriteByte('\n')
		case "Core/Inc/blocks.h":
			headerSrc.WriteString(f.Content)
		}
	}
	text := all.String()
	for _, want := range []string{
		"double temp_a = 0.0;",
		"double temp_b = 0.0;",
		"extern double temp_a;",
		"tile_component_select(0);",
		"tile_component_select(1);",
		"tile_component_select(2);",
		"tile_component_select(3);",
		`tile_component_init_model(13, "DHT11", "PA0", "GPIO", "-")`,
		`tile_component_init_model(13, "DHT11", "PA1", "GPIO", "-")`,
		`"MAX6675", "PA4", "SPI1"`,
		`"MAX6675", "PB12", "SPI1"`,
		"temp_a = tile_component_read_model(13, \"DHT11\", \"temperature\");",
		"hum_a = tile_component_read_model(13, \"DHT11\", \"humidity\");",
		"temp_b = tile_component_read_model(13, \"DHT11\", \"temperature\");",
		"hum_b = tile_component_read_model(13, \"DHT11\", \"humidity\");",
		"tc_a = tile_component_read_model(",
		"tc_b = tile_component_read_model(",
		"typedef struct {",
		"tile_component_select",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("multi-sensor generated project missing %q", want)
		}
	}
	// Two DHT11 init blocks must select different slots and preserve distinct CS pins.
	if strings.Count(text, `tile_component_init_model(13, "DHT11", "PA0"`) != 1 ||
		strings.Count(text, `tile_component_init_model(13, "DHT11", "PA1"`) != 1 {
		t.Errorf("DHT11 instances should keep independent pins")
	}
	if strings.Contains(blocksSrc.String(), "sensor_value") {
		t.Errorf("predeclared vars should be reused instead of auto sensor_value names:\n%s", blocksSrc.String())
	}
	_ = headerSrc
	compileGeneratedHost(t, gp)
}

func TestAutoComponentInstancesAndIndependentReadVars(t *testing.T) {
	p := NewProject("generic-auto", "STM32F103C8T6")
	main := p.Main()
	a := p.AddBlock(main, "component.init", 0, 0)
	a.Params["component"] = "dht"
	a.Params["model"] = "DHT11"
	a.Params["pin"] = "PA0"
	b := p.AddBlock(main, "component.init", 0, 0)
	b.Params["component"] = "dht"
	b.Params["model"] = "DHT11"
	b.Params["pin"] = "PA1"
	if a.Params["instance"] == "" || b.Params["instance"] == "" || a.Params["instance"] == b.Params["instance"] {
		t.Fatalf("auto component instances not unique: a=%q b=%q", a.Params["instance"], b.Params["instance"])
	}
	a.Params["instance"] = "dht_a"
	b.Params["instance"] = "dht_b"
	r1 := p.AddBlock(main, "component.read", 0, 0)
	r1.Params["component"] = "dht"
	r1.Params["model"] = "DHT11"
	r1.Params["instance"] = "dht_a"
	r1.Params["channel"] = "temperature"
	r1.Params["variable"] = "sensor_value"
	r2 := p.AddBlock(main, "component.read", 0, 0)
	r2.Params["component"] = "dht"
	r2.Params["model"] = "DHT11"
	r2.Params["instance"] = "dht_b"
	r2.Params["channel"] = "temperature"
	r2.Params["variable"] = "sensor_value"
	p.AddEdge(main, a.ID, "out", b.ID, "in")
	p.AddEdge(main, b.ID, "out", r1.ID, "in")
	p.AddEdge(main, r1.ID, "out", r2.ID, "in")

	gp := GenerateProject(p)
	var blocks, header strings.Builder
	for _, f := range gp.Files {
		if f.Path == "Core/Src/blocks.c" || f.Path == "Core/Src/main.c" {
			blocks.WriteString(f.Content)
			blocks.WriteByte('\n')
		}
		if f.Path == "Core/Inc/blocks.h" {
			header.WriteString(f.Content)
		}
	}
	src := blocks.String()
	for _, want := range []string{
		"int sensor_value_dht_a = 0;",
		"int sensor_value_dht_b = 0;",
		"sensor_value_dht_a = tile_component_read_model(13, \"DHT11\", \"temperature\");",
		"sensor_value_dht_b = tile_component_read_model(13, \"DHT11\", \"temperature\");",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generic multi-component C missing %q\n%s", want, src)
		}
	}
	if !strings.Contains(header.String(), "extern int sensor_value_dht_a;") ||
		!strings.Contains(header.String(), "extern int sensor_value_dht_b;") {
		t.Errorf("blocks.h missing independent result declarations:\n%s", header.String())
	}
	// Source order must select slot 0 before read A and slot 1 before read B.
	iA := strings.Index(src, "sensor_value_dht_a = tile_component_read_model")
	iB := strings.Index(src, "sensor_value_dht_b = tile_component_read_model")
	sel0 := strings.LastIndex(src[:iA], "tile_component_select(0);")
	sel1 := strings.LastIndex(src[:iB], "tile_component_select(1);")
	if sel0 < 0 || sel1 < 0 {
		t.Errorf("reads did not select their own component slots (sel0=%d sel1=%d)\n%s", sel0, sel1, src)
	}
	compileGeneratedHost(t, gp)
}

func TestUserVariablesAndVarDefineFlowThroughCodegen(t *testing.T) {
	p := NewProject("user-vars", "STM32F103C8T6")
	main := p.Main()
	p.AddVariable("temp_a", "double", "1.5", "A 路温度")
	vd := p.AddBlock(main, "var.define", 0, 0)
	vd.Params["name"] = "retry_count"
	vd.Params["type"] = "uint32_t"
	vd.Params["init"] = "3"
	set := p.AddBlock(main, "flow.set", 0, 0)
	set.Params["variable"] = "temp_a"
	set.Params["value"] = "2.5"
	init := p.AddBlock(main, "component.init", 0, 0)
	init.Params["component"] = "dht"
	init.Params["model"] = "DHT11"
	init.Params["instance"] = "dht_a"
	init.Params["pin"] = "PA0"
	read := p.AddBlock(main, "component.read", 0, 0)
	read.Params["component"] = "dht"
	read.Params["model"] = "DHT11"
	read.Params["instance"] = "dht_a"
	read.Params["channel"] = "temperature"
	read.Params["variable"] = "temp_a"
	read2 := p.AddBlock(main, "component.read", 0, 0)
	read2.Params["component"] = "dht"
	read2.Params["model"] = "DHT11"
	read2.Params["instance"] = "dht_a"
	read2.Params["channel"] = "humidity"
	read2.Params["variable"] = "temp_a"
	p.AddEdge(main, vd.ID, "out", set.ID, "in")
	p.AddEdge(main, set.ID, "out", init.ID, "in")
	p.AddEdge(main, init.ID, "out", read.ID, "in")
	p.AddEdge(main, read.ID, "out", read2.ID, "in")

	// Candidate list should expose predeclared and block-declared variables.
	cands := strings.Join(p.VariableCandidates(), ",")
	for _, want := range []string{"temp_a", "retry_count"} {
		if !strings.Contains(cands, want) {
			t.Errorf("VariableCandidates missing %s: %s", want, cands)
		}
	}
	// Every result/target variable param uses the unified variable editor kind.
	for _, typ := range []string{"component.read", "lora.cad", "lora.read_signal", "module.recv", "flow.set"} {
		def := BlockDefByType(typ)
		if def == nil {
			t.Fatalf("missing block def %s", typ)
		}
		found := false
		for _, pd := range def.Params {
			if isVariableParamKey(pd.Key) {
				if pd.Kind != "variable" {
					t.Errorf("%s.%s kind=%q want variable", typ, pd.Key, pd.Kind)
				}
				found = true
			}
		}
		if !found {
			t.Errorf("%s has no variable param", typ)
		}
	}
	// JSON roundtrip keeps user variables.
	raw, _ := json.Marshal(p)
	back, err := projectFromJSON(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if back.UserVar("temp_a") == nil || back.UserVar("temp_a").Type != "double" {
		t.Fatalf("user variables lost in JSON roundtrip: %+v", back.Variables)
	}

	gp := GenerateProject(p)
	var src, header strings.Builder
	for _, f := range gp.Files {
		if f.Path == "Core/Src/blocks.c" || f.Path == "Core/Src/main.c" {
			src.WriteString(f.Content)
			src.WriteByte('\n')
		}
		if f.Path == "Core/Inc/blocks.h" {
			header.WriteString(f.Content)
		}
	}
	text := src.String()
	for _, want := range []string{
		"double temp_a = 1.5;",
		"uint32_t retry_count = 3;",
		"temp_a = 2.5;",
		"temp_a = tile_component_read_model(13, \"DHT11\", \"temperature\");",
		"temp_a = tile_component_read_model(13, \"DHT11\", \"humidity\");",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("user variable C missing %q\n%s", want, text)
		}
	}
	if strings.Count(text, "temp_a = tile_component_read_model") != 2 {
		t.Errorf("predeclared variable must be reused (not renamed) across blocks:\n%s", text)
	}
	if !strings.Contains(header.String(), "extern double temp_a;") || !strings.Contains(header.String(), "extern uint32_t retry_count;") {
		t.Errorf("blocks.h missing typed user variable declarations:\n%s", header.String())
	}
	compileGeneratedHost(t, gp)
}

func TestSharedSPIComponentsKeepIndependentSlots(t *testing.T) {
	p := NewProject("shared-spi", "STM32F103C8T6")
	main := p.Main()
	addRead := func(inst, cs string) *Block {
		in := p.AddBlock(main, "component.init", 0, 0)
		in.Params["component"] = "temp_industrial"
		in.Params["model"] = "MAX6675"
		in.Params["instance"] = inst
		in.Params["pin"] = cs
		in.Params["bus"] = "SPI1"
		r := p.AddBlock(main, "component.read", 0, 0)
		r.Params["component"] = "temp_industrial"
		r.Params["model"] = "MAX6675"
		r.Params["instance"] = inst
		r.Params["channel"] = "temperature"
		r.Params["variable"] = "sensor_value"
		p.AddEdge(main, in.ID, "out", r.ID, "in")
		return r
	}
	r1 := addRead("tc_a", "PA4")
	r2 := addRead("tc_b", "PB12")
	// Connect the two chains so both are reachable from main.
	p.AddEdge(main, r1.ID, "out", r2.ID, "in")
	gp := GenerateProject(p)
	var src strings.Builder
	for _, f := range gp.Files {
		if f.Path == "Core/Src/main.c" || f.Path == "Core/Src/blocks.c" {
			src.WriteString(f.Content)
			src.WriteByte('\n')
		}
	}
	text := src.String()
	if !strings.Contains(text, "sensor_value_tc_a = tile_component_read_model") ||
		!strings.Contains(text, "sensor_value_tc_b = tile_component_read_model") {
		t.Errorf("shared SPI MAX6675 reads must have distinct variables:\n%s", text)
	}
	if !strings.Contains(text, `tile_component_init_model(20, "MAX6675", "PA4", "SPI1", "-")`) &&
		!strings.Contains(text, `"MAX6675", "PA4", "SPI1"`) {
		t.Errorf("missing MAX6675 CS=PA4 init:\n%s", text)
	}
	if !strings.Contains(text, `"MAX6675", "PB12", "SPI1"`) {
		t.Errorf("missing MAX6675 CS=PB12 init:\n%s", text)
	}
	compileGeneratedHost(t, gp)
}

func TestDedicatedOLEDBlocksSupportMultipleIndependentScreens(t *testing.T) {
	p := NewProject("dual-oled", "STM32F103C8T6")
	main := p.Main()
	b1 := p.AddBlock(main, "oled.init", 0, 0)
	b1.Params["interface"] = "I2C"
	b1.Params["bus"] = "I2C1"
	b1.Params["address"] = "0x3C"
	b1.Params["driver"] = "SSD1306"
	b2 := p.AddBlock(main, "oled.init", 0, 0)
	b2.Params["instance"] = "oled_b"
	b2.Params["interface"] = "I2C"
	b2.Params["bus"] = "I2C1"
	b2.Params["address"] = "0x3D"
	b2.Params["driver"] = "SSD1306"
	s1 := p.AddBlock(main, "oled.show", 0, 0)
	s1.Params["text"] = "screen-a"
	s2 := p.AddBlock(main, "oled.show", 0, 0)
	s2.Params["instance"] = "oled_b"
	s2.Params["text"] = "screen-b"
	p.AddEdge(main, b1.ID, "out", b2.ID, "in")
	p.AddEdge(main, b2.ID, "out", s1.ID, "in")
	p.AddEdge(main, s1.ID, "out", s2.ID, "in")
	gp := GenerateProject(p)
	var src strings.Builder
	for _, f := range gp.Files {
		if f.Path == "Core/Src/main.c" || f.Path == "Core/Src/blocks.c" {
			src.WriteString(f.Content)
			src.WriteByte('\n')
		}
	}
	text := src.String()
	if strings.Count(text, "oled_instance_select(") < 4 {
		t.Errorf("expected independent select calls for two OLED inits and two shows:\n%s", text)
	}
	if !strings.Contains(text, `oled_init("I2C", "I2C1", "0x3C", 128, 64, "SSD1306")`) ||
		!strings.Contains(text, `oled_init("I2C", "I2C1", "0x3D", 128, 64, "SSD1306")`) {
		t.Errorf("both OLED screens must keep independent addresses:\n%s", text)
	}
	if !strings.Contains(text, `oled_show_text(1, "screen-a", 16)`) ||
		!strings.Contains(text, `oled_show_text(1, "screen-b", 16)`) {
		t.Errorf("both OLED screens must receive their own content:\n%s", text)
	}
	compileGeneratedHost(t, gp)
}
