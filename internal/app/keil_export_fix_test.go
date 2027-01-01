package app

import (
	"strings"
	"testing"
)

func TestKeilExportUsesScatterAndSizeOptimization(t *testing.T) {
	for _, tc := range []struct {
		opt  string
		want string
	}{
		{"-O0", "<Optim>1</Optim>"},
		{"-O2", "<Optim>3</Optim>"},
		{"-Os", "<Optim>6</Optim>"},
		{"-Oz", "<Optim>7</Optim>"},
	} {
		p := NewProject("keil-fix", "STM32F103C8T6")
		p.Settings.TargetPlatform = "keil"
		p.Settings.Toolchain = "armcc6"
		p.Settings.OptLevel = tc.opt
		gp := GenerateProjectForTarget(p)
		uv := generatedFileContent(gp, "MDK-ARM/keil-fix.uvprojx")
		if uv == "" {
			var paths []string
			for _, f := range gp.Files {
				paths = append(paths, f.Path)
			}
			t.Fatalf("missing uvprojx; files=%v", paths)
		}
		// The generated STM32F1 project ships a scatter file; Keil must be told
		// to actually use it instead of an empty target-dialog layout.
		for _, want := range []string{tc.want, "<umfTarg>0</umfTarg>", "<useFile>1</useFile>", "generated_flash.sct", "<StartAddress>0x8000000</StartAddress>"} {
			if !strings.Contains(uv, want) {
				t.Fatalf("%s: uvprojx missing %q\n%s", tc.opt, want, uv)
			}
		}
	}
}

func TestKeilDefaultOptimizationIsSize(t *testing.T) {
	if got := DefaultProjectSettings("STM32F103C8T6").OptLevel; got != "-Oz" {
		t.Fatalf("default OptLevel for 64KB chip = %q, want -Oz", got)
	}
	if got := DefaultProjectSettings("STM32F407VET6").OptLevel; got != "-Os" {
		t.Fatalf("default OptLevel for 512KB chip = %q, want -Os", got)
	}
	p := NewProject("keil-oz", "STM32F103C8T6")
	gp := GenerateProjectForTarget(p)
	uv := generatedFileContent(gp, "MDK-ARM/keil-oz.uvprojx")
	if !strings.Contains(uv, "<Optim>7</Optim>") {
		t.Fatalf("default STM32F103C8T6 Keil AC6 project should use -Oz (Optim 7), got:\n%s", uv)
	}
}

func TestBSPComponentDispatchPrunedForSingleSensor(t *testing.T) {
	p := NewProject("prune-single", "STM32F103C8T6")
	main := p.Main()
	b := p.AddBlock(main, "component.init", 0, 0)
	b.Params["component"] = "dht"
	b.Params["model"] = "DHT11"
	b.Params["pin"] = "PA0"
	r := p.AddBlock(main, "component.read", 0, 0)
	r.Params["component"] = "dht"
	r.Params["model"] = "DHT11"
	r.Params["channel"] = "temperature"
	src := pruneBSPForProject(bspSTM32Source, p)
	if src == bspSTM32Source || len(src) >= len(bspSTM32Source)/2 {
		t.Fatalf("BSP source was not meaningfully pruned: before=%d after=%d", len(bspSTM32Source), len(src))
	}
	for _, want := range []string{"case BSP_COMP_ID_DHT:", "default:", "void bsp_component_init_model(", "int bsp_component_read_model(", "void bsp_component_write_model("} {
		if !strings.Contains(src, want) {
			t.Fatalf("pruned BSP missing %q", want)
		}
	}
	for _, unwanted := range []string{"case BSP_COMP_ID_IMU:", "case BSP_COMP_ID_CO2_UART:", "case BSP_COMP_ID_ULTRASONIC:", "bsp_gap_sensor_", "bsp_t7_active_chip_", "bsp_gap_catalog_models"} {
		if strings.Contains(src, unwanted) {
			t.Fatalf("pruned BSP still contains unused driver %q", unwanted)
		}
	}
}

func TestBSPComponentDispatchPrunedInGeneratedKeilProject(t *testing.T) {
	p := NewProject("prune-keil", "STM32F103C8T6")
	p.Settings.TargetPlatform = "keil"
	p.Settings.Toolchain = "armcc6"
	main := p.Main()
	a := p.AddBlock(main, "component.init", 0, 0)
	a.Params["component"] = "dht"
	a.Params["model"] = "DHT11"
	a.Params["pin"] = "PA0"
	r := p.AddBlock(main, "component.read", 0, 0)
	r.Params["component"] = "dht"
	r.Params["model"] = "DHT11"
	r.Params["channel"] = "temperature"
	r.Params["variable"] = "temp"
	p.AddEdge(main, a.ID, "out", r.ID, "in")

	gp := GenerateProjectForTarget(p)
	bsp := generatedFileContent(gp, "Core/Src/bsp_stm32.c")
	if bsp == "" {
		t.Fatal("generated Keil project missing Core/Src/bsp_stm32.c")
	}
	if !strings.Contains(bsp, "case BSP_COMP_ID_DHT:") || strings.Contains(bsp, "case BSP_COMP_ID_IMU:") {
		t.Fatalf("generated Keil BSP was not pruned for the project's components: size=%d", len(bsp))
	}
	// Extra user C sources must not force the full 11k-line BSP template out:
	// prune to component blocks unless the custom code references explicit IDs.
	withSrc := p.DeepCopy()
	withSrc.ExtraSources = map[string]string{"Core/Src/user_extra.c": "void f(void) {}"}
	gp2 := GenerateProjectForTarget(withSrc)
	bsp2 := generatedFileContent(gp2, "Core/Src/bsp_stm32.c")
	if strings.Contains(bsp2, "case BSP_COMP_ID_IMU:") {
		t.Fatal("project with extra C sources should still prune unused BSP dispatcher cases")
	}
	if len(bsp2) >= len(bspSTM32Source)/2 {
		t.Fatalf("extra C sources should not retain the full BSP template: got %d bytes", len(bsp2))
	}
	// Explicit BSP_COMP_ID_* references in custom code keep only that arm.
	withIMU := p.DeepCopy()
	withIMU.ExtraSources = map[string]string{
		"Core/Src/user_extra.c": "void f(void) { (void)bsp_component_read_model(BSP_COMP_ID_IMU, \"\", \"\"); }",
	}
	bsp3 := generatedFileContent(GenerateProjectForTarget(withIMU), "Core/Src/bsp_stm32.c")
	if !strings.Contains(bsp3, "case BSP_COMP_ID_IMU:") || strings.Contains(bsp3, "case BSP_COMP_ID_CO2_UART:") {
		t.Fatalf("custom BSP_COMP_ID_IMU reference should keep only IMU plus block components")
	}
	// No unused gap/T7 drivers, gap catalog table or unused fallthrough labels.
	if strings.Contains(bsp2, "bsp_gap_sensor_") || strings.Contains(bsp2, "bsp_t7_active_chip_") ||
		strings.Contains(bsp2, "bsp_gap_catalog_models") {
		t.Fatal("pruned BSP still carries unused gap/T7 drivers or gap catalog")
	}
	for _, unwanted := range []string{"case BSP_COMP_ID_IMU:", "case BSP_COMP_ID_CO2_UART:", "case BSP_COMP_ID_ULTRASONIC:"} {
		if strings.Contains(bsp2, unwanted) {
			t.Fatalf("pruned BSP still contains unused case label %q", unwanted)
		}
	}
}

func TestBSPPruneDropsUnusedGapT7AndCatalogButKeepsUsedOnes(t *testing.T) {
	p := NewProject("prune-normal", "STM32F103C8T6")
	main := p.Main()
	for _, c := range []struct{ id, model, pin string }{
		{"dht", "DHT11", "PA0"},
		{"oled", "SSD1306", "PB6,PB7"},
		{"servo", "SG90", "PA1"},
	} {
		b := p.AddBlock(main, "component.init", 0, 0)
		b.Params["component"] = c.id
		b.Params["model"] = c.model
		b.Params["pin"] = c.pin
	}
	bsp := generatedFileContent(GenerateProjectForTarget(p), "Core/Src/bsp_stm32.c")
	if !cBracesOutsideLiteralsBalanced(bsp) {
		t.Fatal("pruned BSP has unbalanced braces")
	}
	for _, unwanted := range []string{
		"bsp_gap_sensor_", "bsp_t7_active_chip_", "bsp_gap_catalog_models",
		"case BSP_COMP_ID_IMU:", "case BSP_COMP_ID_CO2_UART:",
	} {
		if strings.Contains(bsp, unwanted) {
			t.Fatalf("normal project pruned BSP still contains %q", unwanted)
		}
	}
	for _, want := range []string{"case BSP_COMP_ID_DHT:", "case BSP_COMP_ID_OLED:", "case BSP_COMP_ID_SERVO:"} {
		if !strings.Contains(bsp, want) {
			t.Fatalf("normal project pruned BSP missing used case %q", want)
		}
	}

	// A project that actually uses a gap-family component keeps the gap driver
	// implementation and catalog.
	gp := NewProject("prune-gap", "STM32F103C8T6")
	gm := gp.Main()
	gb := gp.AddBlock(gm, "component.init", 0, 0)
	gb.Params["component"] = "gap_parts_s25"
	gb.Params["model"] = "NTC"
	gb.Params["pin"] = "PA0"
	bspGap := generatedFileContent(GenerateProjectForTarget(gp), "Core/Src/bsp_stm32.c")
	if !strings.Contains(bspGap, "bsp_gap_sensor_read") || !strings.Contains(bspGap, "bsp_gap_catalog_models") {
		t.Fatal("gap component project must keep gap sensor implementation and catalog")
	}
	if strings.Contains(bspGap, "bsp_t7_active_chip_") {
		t.Fatal("gap component project should not keep unused T7 drivers")
	}

	// A project using a T7 component keeps only the T7 implementation.
	tp := NewProject("prune-t7", "STM32F103C8T6")
	tm := tp.Main()
	tb := tp.AddBlock(tm, "component.init", 0, 0)
	tb.Params["component"] = "t7_eeprom"
	tb.Params["model"] = "AT24C02"
	tb.Params["pin"] = "PB6,PB7"
	bspT7 := generatedFileContent(GenerateProjectForTarget(tp), "Core/Src/bsp_stm32.c")
	if !strings.Contains(bspT7, "bsp_t7_active_chip_init") {
		t.Fatal("T7 component project must keep T7 active-chip implementation")
	}
	if strings.Contains(bspT7, "bsp_gap_sensor_") || strings.Contains(bspT7, "bsp_gap_catalog_models") {
		t.Fatal("T7 component project should not keep unused gap drivers/catalog")
	}
}
