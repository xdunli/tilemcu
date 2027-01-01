package main

// Lazy browser asset chunks. On desktop these assets are embedded in the
// binary (embed_assets_other.go) so every kind is always loaded. On js/wasm
// they are fetched as separate gzip chunks after the UI starts
// (embed_assets_js.go + web/index.html), and the lazy codegen worker loads the
// code-generation related chunks itself.
const (
	lazyAssetKindChipCatalog      = "chip_catalog"
	lazyAssetKindSDKIndex         = "sdk_index"
	lazyAssetKindTemplates        = "templates"
	lazyAssetKindSPLF1            = "spl_f1"
	lazyAssetKindHZK16            = "hzk16"
	lazyAssetKindAIPrompts        = "ai_prompts"
	lazyAssetKindCodegenTemplates = "codegen_templates"
	lazyAssetKindCodegenExtras    = "codegen_extras"
	lazyAssetKindProjectTemplates = "project_templates"
	lazyAssetKindDrivers          = "drivers"
	// lazyAssetKindGapParts carries the 7500-row real-device parts catalog
	// (4000 non-MCU chips + 3500 components) as []PartSpec. It is kept out of
	// core_catalog so the always-prefetched core chunk stays small; the browser
	// fetches it on demand for the parts/component search.
	lazyAssetKindGapParts = "gap_parts"
	// lazyAssetKindGapPartsV2 carries the second 9,000-row real-device parts
	// catalog (2996 active non-programmable chips + 6004 passive/discrete parts).
	lazyAssetKindGapPartsV2 = "gap_parts_v2"
)
