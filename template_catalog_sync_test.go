package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestSyncProjectTemplateCatalogChunk refreshes the reserved __catalog__ entry
// inside assets/lazy/project_templates.json from the native template metadata.
// build.ps1 runs it with TILEMCU_SYNC_TEMPLATE_CATALOG=1 before chunkgen so the
// browser catalog always matches the Go template definitions.
func TestSyncProjectTemplateCatalogChunk(t *testing.T) {
	if os.Getenv("TILEMCU_SYNC_TEMPLATE_CATALOG") != "1" {
		t.Skip("set TILEMCU_SYNC_TEMPLATE_CATALOG=1 to refresh assets/lazy/project_templates.json")
	}
	if len(presetProjectTemplateMeta) == 0 {
		t.Fatal("native template metadata is empty")
	}
	path := filepath.Join("assets", "lazy", "project_templates.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var payload map[string]string
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	seen := map[string]bool{}
	for _, tpl := range presetProjectTemplateMeta {
		if tpl.ID == "" {
			t.Fatal("template metadata has empty ID")
		}
		if seen[tpl.ID] {
			t.Fatalf("duplicate template metadata ID: %s", tpl.ID)
		}
		seen[tpl.ID] = true
		if _, ok := payload[tpl.ID]; !ok {
			t.Fatalf("assets/lazy/project_templates.json missing graph for template %s", tpl.ID)
		}
	}
	catalogJSON, err := encodeTemplateCatalogJSON()
	if err != nil {
		t.Fatalf("encode catalog: %v", err)
	}
	removed := 0
	for id := range payload {
		if id == templateCatalogChunkKey {
			continue
		}
		if !seen[id] {
			delete(payload, id)
			removed++
		}
	}
	if payload[templateCatalogChunkKey] == catalogJSON && removed == 0 {
		return
	}
	payload[templateCatalogChunkKey] = catalogJSON
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		t.Fatalf("encode payload: %v", err)
	}
	if err := os.WriteFile(path, bytes.TrimSpace(buf.Bytes()), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	t.Logf("updated %s with %d template catalog entries", path, len(presetProjectTemplateMeta))
}

func TestTemplateCatalogJSONRoundTrip(t *testing.T) {
	if len(presetProjectTemplateMeta) == 0 {
		t.Fatal("native template metadata is empty")
	}
	raw, err := encodeTemplateCatalogJSON()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := parseTemplateCatalogJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed) != len(presetProjectTemplateMeta) {
		t.Fatalf("parsed %d templates, want %d", len(parsed), len(presetProjectTemplateMeta))
	}
	for i := range parsed {
		want := presetProjectTemplateMeta[i]
		got := parsed[i]
		if got.ID != want.ID || got.Name != want.Name || got.Category != want.Category ||
			got.Badge != want.Badge || got.Chip != want.Chip || got.Description != want.Description {
			t.Fatalf("template %d mismatch: got %+v want %+v", i, got, want)
		}
		if got.Build == nil {
			t.Fatalf("template %s has nil Build after parse", got.ID)
		}
	}
}
