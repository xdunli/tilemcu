//go:build !js

package resources

import "sync"

// Desktop builds keep their data outside the executable under the standard
// install layout <install>/resources (see desktop_resources.go). Browser
// builds load the same data as independent chunks after startup
// (embed_assets_js.go).

// The large catalogues (chip TSV + four parts TSV batches, ~30 MB uncompressed)
// are decoded on first use instead of during package initialization. Only the
// small fonts/templates stay eager so the first window can open without reading
// and gunzipping every catalogue synchronously.
var (
	vendorChipCatalogTSVOnce = sync.OnceValue(func() string { return MustReadText("catalogs/chips-vendor.tsv.gz") })
	stm32ChipCatalogTSVOnce  = sync.OnceValue(func() string { return MustReadText("catalogs/chips-stm32.tsv.gz") })
	gapPartsCatalogTSVOnce   = sync.OnceValue(func() string { return MustReadText("catalogs/parts-gap.tsv.gz") })
	gapPartsV2TSVOnce        = sync.OnceValue(func() string { return MustReadText("catalogs/parts-gap-v2.tsv.gz") })
	gapPartsV3TSVOnce        = sync.OnceValue(func() string { return MustReadText("catalogs/parts-gap-v3.tsv.gz") })
	gapPartsV4TSVOnce        = sync.OnceValue(func() string { return MustReadText("catalogs/parts-gap-v4.tsv.gz") })
)

func VendorChipCatalogTSV() string { return vendorChipCatalogTSVOnce() }
func STM32ChipCatalogTSV() string  { return stm32ChipCatalogTSVOnce() }
func GapPartsCatalogTSV() string   { return gapPartsCatalogTSVOnce() }
func GapPartsV2TSV() string        { return gapPartsV2TSVOnce() }
func GapPartsV3TSV() string        { return gapPartsV3TSVOnce() }
func GapPartsV4TSV() string        { return gapPartsV4TSVOnce() }

var (
	OLEDHZK16Data      = MustReadBytes("catalogs/hzk16.bin.gz")
	BSPSTM32Source     = MustReadText("templates/bsp_stm32.c")
	BSPCMSISSource     = MustReadText("templates/bsp_cmsis.c")
	BSPRiscvSoftSource = MustReadText("templates/bsp_riscv_soft.c")
)
