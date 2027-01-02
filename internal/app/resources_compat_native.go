//go:build !js

package app

import (
	"sync"

	"tilemcu/internal/resources"
)

// Compatibility layer for the external resource loader. On desktop the real
// implementation and its file discovery live in internal/resources; browser
// builds keep their chunk loaders in embed_assets_js.go / ai_worker_assets_js.go.

type desktopTemplateFS = resources.DesktopTemplateFS

var (
	// Large catalogue texts stay empty until the matching ensure*Resources
	// helper runs on first use, keeping native cold start the same as the
	// browser build (where these chunks are fetched after the first frame).
	vendorChipCatalogTSV string
	stm32ChipCatalogTSV  string
	gapPartsCatalogTSV   string
	gapPartsV2TSV        string
	oledHZK16Data        = resources.OLEDHZK16Data
	bspSTM32Source       = resources.BSPSTM32Source
	bspCMSISSource       = resources.BSPCMSISSource
	bspRiscvSoftSource   = resources.BSPRiscvSoftSource
)

var (
	chipCatalogResourcesOnce sync.Once
	gapPartsResourcesOnce    sync.Once
)

func ensureChipCatalogResources() {
	chipCatalogResourcesOnce.Do(func() {
		vendorChipCatalogTSV = resources.VendorChipCatalogTSV()
		stm32ChipCatalogTSV = resources.STM32ChipCatalogTSV()
	})
}

func ensureGapPartsResources() {
	gapPartsResourcesOnce.Do(func() {
		gapPartsCatalogTSV = resources.GapPartsCatalogTSV()
		gapPartsV2TSV = resources.GapPartsV2TSV()
		gapPartsV3TSV = resources.GapPartsV3TSV()
		gapPartsV4TSV = resources.GapPartsV4TSV()
	})
}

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
