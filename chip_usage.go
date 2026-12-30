package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// chipUsageEntry records how recently / how often a chip was chosen by the
// user. The "常用" picker category starts with the curated list and lets each
// newly used chip replace the tail of that list, ordered by last use time.
type chipUsageEntry struct {
	Name     string `json:"name"`
	Count    int    `json:"count"`
	LastUsed int64  `json:"last_used"` // Unix nanoseconds
}

var chipUsageMu sync.Mutex

func chipUsageFilePath() string {
	return filepath.Join(tileMCUConfigDir(), "chip_usage.json")
}

func normalizeChipUsage(in []chipUsageEntry) []chipUsageEntry {
	byKey := map[string]chipUsageEntry{}
	for _, e := range in {
		name := strings.TrimSpace(e.Name)
		if name == "" {
			continue
		}
		canonical := chipPickDefault(name)
		if canonical == "" {
			continue
		}
		key := strings.ToLower(canonical)
		e.Name = canonical
		if e.Count <= 0 {
			e.Count = 1
		}
		if prev, ok := byKey[key]; ok {
			if e.Count > prev.Count {
				prev.Count = e.Count
			}
			if e.LastUsed > prev.LastUsed {
				prev.LastUsed = e.LastUsed
			}
			byKey[key] = prev
			continue
		}
		byKey[key] = e
	}
	out := make([]chipUsageEntry, 0, len(byKey))
	for _, e := range byKey {
		out = append(out, e)
	}
	// Most recently used first; count/tie-breaker keeps stable ordering.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].LastUsed != out[j].LastUsed {
			return out[i].LastUsed > out[j].LastUsed
		}
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func loadChipUsageHistory() []chipUsageEntry {
	chipUsageMu.Lock()
	defer chipUsageMu.Unlock()
	return loadChipUsageHistoryLocked()
}

func loadChipUsageHistoryLocked() []chipUsageEntry {
	raw, err := os.ReadFile(chipUsageFilePath())
	if err != nil {
		return nil
	}
	var stored []chipUsageEntry
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil
	}
	return normalizeChipUsage(stored)
}

// recordChipUsage bumps a chip in the persisted "常用" history. It is called
// only after a chip was actually activated/staged in the editor.
func recordChipUsage(name string) {
	canonical := chipPickDefault(name)
	if canonical == "" {
		return
	}
	chipUsageMu.Lock()
	defer chipUsageMu.Unlock()
	history := loadChipUsageHistoryLocked()
	now := time.Now().UnixNano()
	found := false
	for i := range history {
		if strings.EqualFold(history[i].Name, canonical) {
			history[i].Name = canonical
			history[i].Count++
			history[i].LastUsed = now
			found = true
			break
		}
	}
	if !found {
		history = append(history, chipUsageEntry{Name: canonical, Count: 1, LastUsed: now})
	}
	history = normalizeChipUsage(history)
	// Keep the history bounded; common-chips only needs the recent window,
	// while count/last-use for older entries is not user-visible.
	if max := chipCommonLimit() * 3; max > 0 && len(history) > max {
		history = history[:max]
	}
	path := chipUsageFilePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	raw, err := json.MarshalIndent(history, "", "  ")
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

func chipCommonLimit() int {
	n := len(chipDB)
	if n == 0 {
		return 33
	}
	return n
}

func briefByName(name string) (chipBrief, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	for _, b := range chipBriefs {
		if b.ModelLower == key {
			return b, true
		}
	}
	return chipBrief{}, false
}

// commonChipBriefs builds the "常用" list: recently used chips sorted by last
// use time first, then curated chips in their hand-tuned order filling the
// remaining slots. With empty history it is exactly the curated list.
func commonChipBriefs(history []chipUsageEntry) []chipBrief {
	limit := chipCommonLimit()
	out := make([]chipBrief, 0, limit)
	seen := map[string]bool{}
	for _, e := range normalizeChipUsage(history) {
		if len(out) >= limit {
			break
		}
		b, ok := briefByName(e.Name)
		if !ok {
			continue
		}
		key := strings.ToLower(b.Name)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, b)
	}
	for _, b := range chipBriefs {
		if len(out) >= limit {
			break
		}
		if !b.Curated {
			continue
		}
		key := strings.ToLower(b.Name)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, b)
	}
	return out
}

// paginateChipBriefs is a tiny helper used for the "常用" list which is built
// dynamically rather than scanned from the catalogue index.
func paginateChipBriefs(all []chipBrief, page, pageSize int) (items []chipBrief, total, pages, actualPage int) {
	if pageSize <= 0 {
		pageSize = chipPickerPageSize
	}
	total = len(all)
	pages = (total + pageSize - 1) / pageSize
	if pages == 0 {
		return nil, 0, 0, 0
	}
	actualPage = page
	if actualPage < 0 {
		actualPage = 0
	}
	if actualPage >= pages {
		actualPage = pages - 1
	}
	start := actualPage * pageSize
	end := start + pageSize
	if end > total {
		end = total
	}
	items = append([]chipBrief(nil), all[start:end]...)
	return items, total, pages, actualPage
}
