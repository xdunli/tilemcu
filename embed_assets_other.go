//go:build !js

package main

import (
	"embed"
	"fmt"
)

// Desktop/server builds keep the chip catalogues, BSP/FreeRTOS/SPL support
// files and HZK16 font embedded in the executable. Browser builds load the
// same data as independent chunks after startup (embed_assets_js.go).

//go:embed assets/chips-vendor.tsv
var vendorChipCatalogTSV string

//go:embed assets/chips-stm32.tsv
var stm32ChipCatalogTSV string

//go:embed assets/parts-gap.tsv
var gapPartsCatalogTSV string

//go:embed assets/parts-gap-v2.tsv
var gapPartsV2TSV string

//go:embed assets/hzk16.bin
var oledHZK16Data []byte

//go:embed templates/bsp_stm32.c
var bspSTM32Source string

//go:embed templates/bsp_cmsis.c
var bspCMSISSource string

//go:embed templates/bsp_riscv_soft.c
var bspRiscvSoftSource string

//go:embed templates/freertos/gcc/arm_cm3/port.c
var freeRTOSGCCPortC string

//go:embed templates/freertos/gcc/arm_cm3/portmacro.h
var freeRTOSGCCPortmacroH string

//go:embed templates/spl_f1
var splF1Pack embed.FS

// Desktop keeps the lazy string chunks embedded as the same JSON files that
// the browser build fetches from web/chunks/*.json.gz.
//
//go:embed assets/lazy
var embeddedLazyStringsFS embed.FS

func readEmbeddedLazyStringChunk(kind string) ([]byte, error) {
	switch kind {
	case lazyAssetKindAIPrompts, lazyAssetKindCodegenTemplates, lazyAssetKindCodegenExtras, lazyAssetKindProjectTemplates, lazyAssetKindDrivers:
		return embeddedLazyStringsFS.ReadFile("assets/lazy/" + kind + ".json")
	}
	return nil, fmt.Errorf("未知的内嵌懒资源：%s", kind)
}

func fetchLazyAssetChunk(kind string) ([]byte, error) {
	return nil, errUnsupportedLazyAsset
}

func applyLazyAssetChunk(kind string, data []byte) error {
	return nil
}
