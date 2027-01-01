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
)