package app

import "testing"

func TestProjectNeedsSPLF1Fallback(t *testing.T) {
	p := NewProject("spl_legacy", "STM32F103C8T6")
	p.PreserveSourceTree = true
	p.Settings.Defines = []string{"USE_STDPERIPH_DRIVER"}
	p.ImportedFiles = map[string]string{
		"USER/main.c": "#include \"stm32f10x.h\"\nint main(void){return 0;}\n",
	}
	if !usesSPLF1Fallback(p) {
		t.Fatalf("expected legacy STM32F10x imported project to need SPL F1 fallback")
	}

	pF4 := p.DeepCopy()
	pF4.Chip = "STM32F407VGT6"
	if usesSPLF1Fallback(pF4) {
		t.Fatalf("STM32F4 project should not use SPL F1 fallback")
	}

	p2 := NewProject("fresh", "STM32F103C8T6")
	if usesSPLF1Fallback(p2) {
		t.Fatalf("fresh project should not need SPL F1 fallback")
	}
}

func TestCodegenChunkSplit(t *testing.T) {
	coreKeys := []string{
		"tileHalHeader", "realGCCSyscallsSource", "realGCCCMSISIntrinsics",
	}
	extraKeys := []string{
		"wasmSimIndexHTML", "wasmSimMakefile", "wasmSimBuildBat", "wasmSimServeBat", "wasmSimReadme",
		"rtThreadReadmeTemplate",
	}
	for _, k := range coreKeys {
		if lazyChunkString(lazyAssetKindCodegenTemplates, k) == "" {
			t.Fatalf("core codegen template %q missing from codegen_templates chunk", k)
		}
		if lazyChunkString(lazyAssetKindCodegenExtras, k) != "" {
			t.Fatalf("core codegen template %q should not be duplicated in codegen_extras", k)
		}
	}
	for _, k := range extraKeys {
		if lazyChunkString(lazyAssetKindCodegenExtras, k) == "" {
			t.Fatalf("target-specific codegen template %q missing from codegen_extras chunk", k)
		}
		if lazyChunkString(lazyAssetKindCodegenTemplates, k) != "" {
			t.Fatalf("target-specific codegen template %q should not stay in codegen_templates chunk", k)
		}
	}
}

func TestNoEmbeddedVendorSDKsInTemplates(t *testing.T) {
	// Vendor SDKs (ST SPL F1, FreeRTOS) must not be embedded in templates/;
	// they are declared as external SDK packs with official upstream metadata.
	if _, err := desktopTemplatesFS().ReadDir("templates/spl_f1/inc"); err == nil {
		t.Fatalf("templates/spl_f1 should not be embedded in templates/")
	}
	if _, err := desktopTemplatesFS().ReadDir("templates/freertos/gcc/arm_cm3"); err == nil {
		t.Fatalf("templates/freertos should not be embedded in templates/")
	}
	spl := externalSPLF1Pack()
	if spl.ID != "st-spl-f1" || spl.EffectiveUpstreamURL() == "" {
		t.Fatalf("externalSPLF1Pack missing id/upstream_url: %+v", spl)
	}
	rtos := externalFreeRTOSCM3Pack()
	if rtos.ID != "freertos-kernel-cm3" || rtos.EffectiveUpstreamURL() == "" {
		t.Fatalf("externalFreeRTOSCM3Pack missing id/upstream_url: %+v", rtos)
	}
}
