//go:build codegen_worker && !import_worker

package main

import "strings"

func originalKeilProjectFile(files map[string]string) string {
	best := ""
	bestScore := -1 << 30
	for rel, text := range files {
		low := strings.ToLower(rel)
		if !(strings.HasSuffix(low, ".uvprojx") || strings.HasSuffix(low, ".uvproj")) || strings.TrimSpace(text) == "" {
			continue
		}
		score := -strings.Count(low, "/") * 2
		if strings.Count(low, "/") == 0 {
			score += 20
		}
		if strings.HasSuffix(low, ".uvproj") {
			score += 5
		}
		if score > bestScore || (score == bestScore && rel < best) {
			bestScore = score
			best = rel
		}
	}
	return best
}