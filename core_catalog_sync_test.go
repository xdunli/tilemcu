package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestSyncCoreCatalogAsset refreshes assets/lazy/core_catalog.json from the
// native block/chip/module catalogs. build.ps1 runs it with
// TILEMCU_SYNC_CORE_CATALOG=1 before chunkgen.
func TestSyncCoreCatalogAsset(t *testing.T) {
	if os.Getenv("TILEMCU_SYNC_CORE_CATALOG") != "1" {
		t.Skip("set TILEMCU_SYNC_CORE_CATALOG=1 to refresh assets/lazy/core_catalog.json")
	}
	payload := coreCatalogSnapshot()
	if len(payload.Blocks) == 0 || len(payload.Chips) == 0 || len(payload.Modules) == 0 {
		t.Fatalf("incomplete core catalog: blocks=%d chips=%d modules=%d", len(payload.Blocks), len(payload.Chips), len(payload.Modules))
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		t.Fatalf("encode core catalog: %v", err)
	}
	data := bytes.TrimSpace(buf.Bytes())
	path := filepath.Join("assets", "lazy", "core_catalog.json")
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	t.Logf("updated %s: blocks=%d chips=%d modules=%d bytes=%d", path, len(payload.Blocks), len(payload.Chips), len(payload.Modules), len(data))
}

func TestCoreCatalogJSONRoundTrip(t *testing.T) {
	payload := coreCatalogSnapshot()
	if len(payload.Blocks) == 0 || len(payload.Chips) == 0 || len(payload.Modules) == 0 {
		t.Fatalf("incomplete core catalog: blocks=%d chips=%d modules=%d", len(payload.Blocks), len(payload.Chips), len(payload.Modules))
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	var parsed coreCatalogPayload
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Blocks) != len(payload.Blocks) || len(parsed.Chips) != len(payload.Chips) || len(parsed.Modules) != len(payload.Modules) || len(parsed.Components) != len(payload.Components) {
		t.Fatalf("round-trip count mismatch: %d/%d/%d/%d", len(parsed.Blocks), len(parsed.Chips), len(parsed.Modules), len(parsed.Components))
	}
	if len(parsed.ComponentAliases) != len(payload.ComponentAliases) {
		t.Fatalf("round-trip componentAliases = %d, want %d", len(parsed.ComponentAliases), len(payload.ComponentAliases))
	}
	for i := range parsed.Blocks {
		if parsed.Blocks[i].Type != payload.Blocks[i].Type || parsed.Blocks[i].Name != payload.Blocks[i].Name || len(parsed.Blocks[i].Params) != len(payload.Blocks[i].Params) {
			t.Fatalf("block %d mismatch after round-trip", i)
		}
	}
	for i := range parsed.Chips {
		if parsed.Chips[i].Name != payload.Chips[i].Name || len(parsed.Chips[i].Pins) != len(payload.Chips[i].Pins) {
			t.Fatalf("chip %d mismatch after round-trip", i)
		}
	}
	for i := range parsed.Modules {
		if parsed.Modules[i].Name != payload.Modules[i].Name || len(parsed.Modules[i].Aliases) != len(payload.Modules[i].Aliases) {
			t.Fatalf("module %d mismatch after round-trip", i)
		}
	}
}
