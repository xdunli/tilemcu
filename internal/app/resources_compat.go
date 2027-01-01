package app

import "tilemcu/internal/resources"

// Compatibility aliases for lazy asset kinds and lazy string chunks.

const (
	lazyAssetKindChipCatalog      = resources.LazyAssetKindChipCatalog
	lazyAssetKindSDKIndex         = resources.LazyAssetKindSDKIndex
	lazyAssetKindTemplates        = resources.LazyAssetKindTemplates
	lazyAssetKindSPLF1            = resources.LazyAssetKindSPLF1
	lazyAssetKindHZK16            = resources.LazyAssetKindHZK16
	lazyAssetKindAIPrompts        = resources.LazyAssetKindAIPrompts
	lazyAssetKindCodegenTemplates = resources.LazyAssetKindCodegenTemplates
	lazyAssetKindCodegenExtras    = resources.LazyAssetKindCodegenExtras
	lazyAssetKindProjectTemplates = resources.LazyAssetKindProjectTemplates
	lazyAssetKindDrivers          = resources.LazyAssetKindDrivers
	lazyAssetKindGapParts         = resources.LazyAssetKindGapParts
	lazyAssetKindGapPartsV2       = resources.LazyAssetKindGapPartsV2
	lazyAssetKindGapPartsV3       = resources.LazyAssetKindGapPartsV3
	lazyAssetKindGapPartsV4       = resources.LazyAssetKindGapPartsV4
)

var errLazyStringChunkMissing = resources.ErrLazyStringChunkMissing

func applyLazyStringChunk(kind string, raw []byte) error {
	return resources.ApplyLazyStringChunk(kind, raw)
}
func lazyStringChunkLoaded(kind string) bool { return resources.LazyStringChunkLoaded(kind) }
func lazyChunkString(kind, key string) string {
	return resources.LazyChunkString(kind, key)
}
