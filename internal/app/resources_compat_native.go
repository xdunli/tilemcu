//go:build !js

package app

import "tilemcu/internal/resources"

// Compatibility layer for the external resource loader. On desktop the real
// implementation and its file discovery live in internal/resources; browser
// builds keep their chunk loaders in embed_assets_js.go / ai_worker_assets_js.go.

type desktopTemplateFS = resources.DesktopTemplateFS

var (
	vendorChipCatalogTSV  = resources.VendorChipCatalogTSV
	stm32ChipCatalogTSV   = resources.STM32ChipCatalogTSV
	gapPartsCatalogTSV    = resources.GapPartsCatalogTSV
	gapPartsV2TSV         = resources.GapPartsV2TSV
	oledHZK16Data         = resources.OLEDHZK16Data
	bspSTM32Source        = resources.BSPSTM32Source
	bspCMSISSource        = resources.BSPCMSISSource
	bspRiscvSoftSource    = resources.BSPRiscvSoftSource
	freeRTOSGCCPortC      = resources.FreeRTOSGCCPortC
	freeRTOSGCCPortmacroH = resources.FreeRTOSGCCPortmacroH
	splF1Pack             = resources.SPLF1Pack
)

func readDesktopResourceBytes(name string) ([]byte, error) {
	return resources.ReadDesktopResourceBytes(name)
}
func mustDesktopResourceBytes(name string) []byte { return resources.MustReadBytes(name) }
func mustDesktopResourceText(name string) string  { return resources.MustReadText(name) }
func desktopTemplatesFS() desktopTemplateFS       { return resources.TemplatesFS() }

func readEmbeddedLazyStringChunk(kind string) ([]byte, error) {
	return resources.ReadEmbeddedLazyStringChunk(kind)
}

func fetchLazyAssetChunk(kind string) ([]byte, error) {
	return nil, errUnsupportedLazyAsset
}

func applyLazyAssetChunk(kind string, data []byte) error {
	return nil
}
