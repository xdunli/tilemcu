//go:build ai_worker

package main

import "strconv"

func itoa(n int) string { return strconv.Itoa(n) }

func tileMCUConfigDir() string { return "" }

// UI-only helpers referenced by shared model/AI files but not reachable inside
// the AI worker request paths.
type chipUsageEntry struct{}

func chipUsageCacheRev() uint64 { return 0 }
func commonChipBriefs(history []chipUsageEntry) []chipBrief { return nil }
func loadChipUsageHistory() []chipUsageEntry { return nil }
func paginateChipBriefs(all []chipBrief, page, pageSize int) (items []chipBrief, total, pages, actualPage int) {
	return all, len(all), 1, 1
}

func encodeGBKBestEffort(text string) []byte {
	for _, r := range text {
		if r > 0x7f {
			return []byte(text)
		}
	}
	return []byte(text)
}

// Browser codegen bridge stubs: the AI worker only needs preview summaries,
// not the real code generator (which runs in its own worker).
func previewProjectInMemory(p *Project) *GeneratedProject { return &GeneratedProject{} }
func generateProjectForAILayout(p *Project) *GeneratedProject { return nil }
func applyBuiltinTemplateShareCodes(list []ProjectTemplate) {}

type chipSDKSummary struct {
	OK            bool
	PackName      string
	PackID        string
	Target        string
	Label         string
	Ready         bool
	NeedsDownload bool
}

func clearChipSDKSummaryCache()          {}
func currentChipSDKSummaryRev() uint64   { return 0 }
func ChipSDKSummary(name string) chipSDKSummary { return chipSDKSummary{} }
type SDKPack struct{}

func loadBrowserSDKPacks() []*SDKPack { return nil }

const (
	blockWidth  float32 = 212
	blockHeight float32 = 96
)

func normalizeRotation(rot int) int {
	rot %= 4
	if rot < 0 {
		rot += 4
	}
	return rot
}

func blockSizeForRotation(rot int) (float32, float32) {
	if normalizeRotation(rot)%2 == 1 {
		return blockHeight, blockWidth
	}
	return blockWidth, blockHeight
}
