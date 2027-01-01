//go:build !js

package resources

// Desktop builds keep their data outside the executable in the standard
// install layout <install>/resources (see desktop_resources.go). Browser
// builds load the same data as independent chunks after startup.

// These variables mirror the compatibility aliases in
// internal/app/resources_compat_native.go.
var (
	VendorChipCatalogTSV  string
	STM32ChipCatalogTSV   string
	GapPartsCatalogTSV    string
	GapPartsV2TSV         string
	OLEDHZK16Data         []byte
	BSPSTM32Source        string
	BSPCMSISSource        string
	BSPRiscvSoftSource    string
	FreeRTOSGCCPortC      string
	FreeRTOSGCCPortmacroH string
	SPLF1Pack             = TemplatesFS()
)

func init() {
	VendorChipCatalogTSV = MustReadText("catalogs/chips-vendor.tsv.gz")
	STM32ChipCatalogTSV = MustReadText("catalogs/chips-stm32.tsv.gz")
	GapPartsCatalogTSV = MustReadText("catalogs/parts-gap.tsv.gz")
	GapPartsV2TSV = MustReadText("catalogs/parts-gap-v2.tsv.gz")
	OLEDHZK16Data = MustReadBytes("catalogs/hzk16.bin.gz")
	BSPSTM32Source = MustReadText("templates/bsp_stm32.c")
	BSPCMSISSource = MustReadText("templates/bsp_cmsis.c")
	BSPRiscvSoftSource = MustReadText("templates/bsp_riscv_soft.c")
	FreeRTOSGCCPortC = MustReadText("templates/freertos/gcc/arm_cm3/port.c")
	FreeRTOSGCCPortmacroH = MustReadText("templates/freertos/gcc/arm_cm3/portmacro.h")
}
