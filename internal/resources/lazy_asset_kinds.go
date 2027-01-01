package resources

// Lazy browser asset chunks. On desktop these assets are external files under
// resources/ (embed_assets_other.go) so every kind is always loaded. On
// js/wasm they are fetched as separate gzip chunks after the UI starts
// (embed_assets_js.go + web/index.html), and the lazy codegen worker loads the
// code-generation related chunks itself.
const (
	LazyAssetKindChipCatalog      = "chip_catalog"
	LazyAssetKindSDKIndex         = "sdk_index"
	LazyAssetKindTemplates        = "templates"
	LazyAssetKindSPLF1            = "spl_f1"
	LazyAssetKindHZK16            = "hzk16"
	LazyAssetKindAIPrompts        = "ai_prompts"
	LazyAssetKindCodegenTemplates = "codegen_templates"
	LazyAssetKindCodegenExtras    = "codegen_extras"
	LazyAssetKindProjectTemplates = "project_templates"
	LazyAssetKindDrivers          = "drivers"
	// LazyAssetKindGapParts carries the 7500-row real-device parts catalog
	// (4000 non-MCU chips + 3500 components) as []PartSpec. It is kept out of
	// core_catalog so the always-prefetched core chunk stays small; the browser
	// fetches it on demand for the parts/component search.
	LazyAssetKindGapParts = "gap_parts"
	// LazyAssetKindGapPartsV2 carries the second 9,000-row real-device parts
	// catalog (2996 active non-programmable chips + 6004 passive/discrete parts).
	LazyAssetKindGapPartsV2 = "gap_parts_v2"
	// LazyAssetKindGapPartsV3 carries the 12,060-row third real-device parts
	// catalog (2026-12-28 expansion, each row has a real datasheet/spec source).
	LazyAssetKindGapPartsV3 = "gap_parts_v3"
	// LazyAssetKindGapPartsV4 carries the 10,309-row fourth real-device parts
	// catalog (N_EXPANSION_V4, 2026-12-28).
	LazyAssetKindGapPartsV4 = "gap_parts_v4"
)
