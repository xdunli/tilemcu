package main

import (
	"encoding/xml"
	"strings"
	"testing"
)

// TestKeilArmCC5DoesNotPassARMClangFlags guards the Keil project options for
// Arm Compiler 5: armcc rejects ARMCLANG/GCC-style -std=c11 and
// -Wno-unused-parameter in MiscControls (C3900U: Unrecognized option). AC5
// chooses C99 via <uC99>1</uC99> instead.
func TestKeilArmCC5DoesNotPassARMClangFlags(t *testing.T) {
	p := NewProject("armcc5-flags", "STM32F103C8T6")
	p.Settings.TargetPlatform = "keil"
	p.Settings.Toolchain = "armcc5"
	p.Settings.CStandard = "c11"
	gp := GenerateProjectForTarget(p)
	uv := generatedFileContent(gp, "MDK-ARM/armcc5-flags.uvprojx")
	if uv == "" {
		t.Fatal("missing armcc5 .uvprojx")
	}
	for _, want := range []string{"<uAC6>0</uAC6>", "<uC99>1</uC99>", "<MiscControls></MiscControls>"} {
		if !strings.Contains(uv, want) {
			t.Fatalf("armcc5 .uvprojx missing %q", want)
		}
	}
	for _, unwanted := range []string{"-std=c11", "-Wno-unused-parameter", "-td=c11", "-no-unused-parameter"} {
		if strings.Contains(uv, unwanted) {
			t.Fatalf("armcc5 .uvprojx must not pass %q to armcc", unwanted)
		}
	}

	p.Settings.Toolchain = "armcc6"
	gp = GenerateProjectForTarget(p)
	uv6 := generatedFileContent(gp, "MDK-ARM/armcc5-flags.uvprojx")
	if !strings.Contains(uv6, "<uAC6>1</uAC6>") || !strings.Contains(uv6, "-std=c11") {
		t.Fatalf("armcc6 .uvprojx should keep -std=c11 for C11 mode")
	}
}

// TestKeilProjectHasDebugAndFlashConfig guards the Keil Options for Target
// settings required before Download works: CPU DLLs, ST-Link debugger driver,
// SVD/pack metadata and the STM32F10x_128 flash programming algorithm.
func TestKeilProjectHasDebugAndFlashConfig(t *testing.T) {
	p := NewProject("keil-debug-test", "STM32F103C8T6")
	p.Settings.TargetPlatform = "keil"
	p.Settings.Toolchain = "armcc6"
	gp := GenerateProject(p)
	var uv, opt string
	for _, f := range gp.Files {
		switch {
		case strings.HasSuffix(f.Path, ".uvprojx"):
			uv = f.Content
		case strings.HasSuffix(f.Path, ".uvoptx"):
			opt = f.Content
		}
	}
	if uv == "" {
		t.Fatal("no .uvprojx generated")
	}
	if opt == "" {
		t.Fatal("no .uvoptx generated alongside .uvprojx")
	}
	for _, want := range []string{
		"<uAC6>1</uAC6>",
		"<PackID>Keil.STM32F1xx_DFP.2.4.1</PackID>",
		"<SFDFile>$$Device:STM32F103C8$SVD\\STM32F103xx.svd</SFDFile>",
		"<DllOption>",
		"<SimDllName>SARMCM3.DLL</SimDllName>",
		"<TargetDllName>SARMCM3.DLL</TargetDllName>",
		"<SimDlgDll>DCM.DLL</SimDlgDll>",
		"<TargetDlgDll>TCM.DLL</TargetDlgDll>",
		"<Utilities>",
		"<CreateHexFile>1</CreateHexFile>",
	} {
		if !strings.Contains(uv, want) {
			t.Fatalf(".uvprojx missing %q", want)
		}
	}
	for _, want := range []string{
		"<nTsel>6</nTsel>",
		"<pMon>STLink\\ST-LINKIII-KEIL_SWO.dll</pMon>",
		"<Key>ST-LINKIII-KEIL_SWO</Key>",
		"-FF0STM32F10x_128 ",
		"-FL010000 ",
		"STM32F10x_128.FLM",
		"<DebugDescription>",
		"<Protocol>2</Protocol>",
		"<DbgClock>10000000</DbgClock>",
	} {
		if !strings.Contains(opt, want) {
			t.Fatalf(".uvoptx missing %q", want)
		}
	}
	var dummy struct{ XMLName xml.Name }
	if err := xml.Unmarshal([]byte(uv), &dummy); err != nil {
		t.Fatalf(".uvprojx is not valid XML: %v", err)
	}
	if err := xml.Unmarshal([]byte(opt), &dummy); err != nil {
		t.Fatalf(".uvoptx is not valid XML: %v", err)
	}
}
