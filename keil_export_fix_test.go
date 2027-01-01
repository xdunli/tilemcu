package main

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
	if got := DefaultProjectSettings("STM32F103C8T6").OptLevel; got != "-Os" {
		t.Fatalf("default OptLevel = %q, want -Os", got)
	}
}

func TestBSPComponentDispatchPrunedForSingleSensor(t *testing.T) {
	src := pruneBSPComponentDispatch(bspSTM32Source, map[int]bool{13: true}) // DHT
	if src == bspSTM32Source || len(src) >= len(bspSTM32Source)*9/10 {
		t.Fatalf("BSP source was not meaningfully pruned: before=%d after=%d", len(bspSTM32Source), len(src))
	}
	for _, want := range []string{"case BSP_COMP_ID_DHT:", "default:", "void bsp_component_init_model(", "int bsp_component_read_model(", "void bsp_component_write_model("} {
		if !strings.Contains(src, want) {
			t.Fatalf("pruned BSP missing %q", want)
		}
	}
	for _, unwanted := range []string{"case BSP_COMP_ID_IMU:", "case BSP_COMP_ID_CO2_UART:", "case BSP_COMP_ID_ULTRASONIC:"} {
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
	// User extra C sources may call any dispatcher case, so those projects keep
	// the full BSP template.
	withSrc := p.DeepCopy()
	withSrc.ExtraSources = map[string]string{"Core/Src/user_extra.c": "void f(void) {}"}
	gp2 := GenerateProjectForTarget(withSrc)
	bsp2 := generatedFileContent(gp2, "Core/Src/bsp_stm32.c")
	if !strings.Contains(bsp2, "case BSP_COMP_ID_IMU:") {
		t.Fatal("project with extra C sources should keep the complete BSP dispatcher")
	}
}