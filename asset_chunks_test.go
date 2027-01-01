package main

import "testing"

func TestProjectNeedsHZK(t *testing.T) {
	p := NewProject("hzk-test", DefaultChipName)
	main := p.Main()
	show := p.AddBlock(main, "oled.show", 0, 0)
	show.Params["text"] = "Hello 123"
	if projectNeedsHZK(p) {
		t.Fatal("ASCII OLED text should not require HZK16")
	}
	show.Params["text"] = "温度：25℃"
	if !projectNeedsHZK(p) {
		t.Fatal("Chinese OLED text should require HZK16")
	}
	show.Params["text"] = "123"
	p.AddBlock(main, "oled.font_chars", 0, 0).Params["chars"] = "你好"
	if !projectNeedsHZK(p) {
		t.Fatal("Chinese oled.font_chars should require HZK16")
	}
}

// TestReloadChipCatalogData verifies the lazy catalog path can start with only
// curated chips (as the browser does before the chunk arrives) and then reload
// the full TSV catalogues in place.
func TestReloadChipCatalogData(t *testing.T) {
	savedVendor, savedSTM32 := vendorChipCatalogTSV, stm32ChipCatalogTSV
	defer func() {
		vendorChipCatalogTSV, stm32ChipCatalogTSV = savedVendor, savedSTM32
		reloadChipCatalogData()
	}()
	vendorChipCatalogTSV, stm32ChipCatalogTSV = "", ""
	reloadChipCatalogData()
	if ChipByName("STM32F103C8T6") == nil {
		t.Fatal("curated chip should remain available without catalogue chunks")
	}
	if ChipByName("STM32L476RETX") != nil {
		t.Fatal("catalogue-only chip should be absent before catalogue chunk loads")
	}
	vendorChipCatalogTSV, stm32ChipCatalogTSV = savedVendor, savedSTM32
	reloadChipCatalogData()
	if ChipByName("STM32L476RETX") == nil {
		t.Fatal("catalogue-only chip should resolve after catalogue chunk reload")
	}
}

func TestProjectNeedsSPLF1Fallback(t *testing.T) {
	p := NewProject("legacy-spl-f1", "STM32F103C8T6")
	p.PreserveSourceTree = true
	p.ImportedFiles = map[string]string{"Core/Inc/stm32f10x.h": ""}
	if !usesSPLF1Fallback(p) {
		t.Fatal("legacy StdPeriph STM32F1 project should require the SPL F1 chunk")
	}
	p.Chip = "STM32F407VGT6"
	if usesSPLF1Fallback(p) {
		t.Fatal("legacy StdPeriph STM32F4 project should not require the SPL F1 chunk")
	}
	p.Chip = "STM32F103C8T6"
	p.PreserveSourceTree = false
	if usesSPLF1Fallback(p) {
		t.Fatal("normal block project should not require the SPL F1 chunk")
	}
}

func TestProjectNeedsCodegenExtras(t *testing.T) {
	p := NewProject("normal", "STM32F103C8T6")
	if projectNeedsC51Codegen(p) {
		t.Fatal("STM32 project should not require C51 templates")
	}
	if projectNeedsCodegenExtras(p, ExportOptions{}) {
		t.Fatal("plain STM32 export should not require codegen extras")
	}
	if !projectNeedsCodegenExtras(p, ExportOptions{WasmSim: true}) {
		t.Fatal("WASM simulation export should require codegen extras")
	}
	if !projectNeedsCodegenExtras(p, ExportOptions{RTThread: true}) {
		t.Fatal("RT-Thread export should require codegen extras")
	}
	c51 := NewProject("c51", "STC32G12K128")
	if !projectNeedsC51Codegen(c51) {
		t.Fatal("8051 chip project should require C51 templates")
	}
	if !projectNeedsCodegenExtras(c51, ExportOptions{}) {
		t.Fatal("8051 project preview/export should require codegen extras")
	}
}

func TestCodegenTemplateChunksArePartitioned(t *testing.T) {
	coreKeys := []string{
		"tileHalHeader", "tilePlatformSource",
		"tileKeyRuntimeSource", "tileLockerHeader", "tileLockerSource",
		"tileVisionRuntimeSource", "tileTDSRuntimeSource", "tileTJCRuntimeSource", "tileRF24LinkRuntimeSource",
		"oledHeaderSource", "oledDriverSource",
		"tileControlRuntimeHeaderSource", "espIDFPortHeaderSource", "espIDFPortSource",
		"realGCCLegacyCompatHeader", "realGCCARMCCLibCompat", "realGCCCMSISIntrinsics", "realGCCSyscallsSource",
	}
	extraKeys := []string{
		"c51TileHalHeader", "c51PlatformTemplate",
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

func TestEmbeddedSPLF1PackAvailable(t *testing.T) {
	entries, err := splF1Pack.ReadDir("templates/spl_f1/inc")
	if err != nil || len(entries) == 0 {
		t.Fatalf("embedded SPL F1 pack should contain headers: entries=%d err=%v", len(entries), err)
	}
}
