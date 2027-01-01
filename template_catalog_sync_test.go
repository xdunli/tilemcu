package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

// templateSnapshotWithAutoLayout applies AutoLayoutAll to the routines inside a
// saved template document while preserving every other field of the snapshot
// verbatim (including legacy history payloads we should not touch).
func templateSnapshotWithAutoLayout(raw string) (string, int, bool, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return raw, 0, false, err
	}
	var routines []*Routine
	if rraw, ok := doc["routines"]; ok {
		if err := json.Unmarshal(rraw, &routines); err != nil {
			return raw, 0, false, err
		}
	}
	if len(routines) == 0 {
		return raw, 0, false, nil
	}
	before, err := json.Marshal(routines)
	if err != nil {
		return raw, 0, false, err
	}
	p := &Project{Routines: routines}
	p.AutoLayoutAll()
	after, err := json.Marshal(p.Routines)
	if err != nil {
		return raw, 0, false, err
	}
	if string(before) == string(after) {
		return raw, len(p.Routines), false, nil
	}
	doc["routines"] = after
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(doc); err != nil {
		return raw, 0, false, err
	}
	return strings.TrimSpace(buf.String()), len(p.Routines), true, nil
}

// TestSyncProjectTemplateLayouts rewrites the saved graph of every built-in
// template after running AutoLayout on every routine (main + subroutines).
// Run with TILEMCU_SYNC_TEMPLATE_LAYOUT=1 whenever the layout algorithm changes
// or after adding new template snapshots.
func TestSyncProjectTemplateLayouts(t *testing.T) {
	if os.Getenv("TILEMCU_SYNC_TEMPLATE_LAYOUT") != "1" {
		t.Skip("set TILEMCU_SYNC_TEMPLATE_LAYOUT=1 to auto-layout every saved template routine")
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
	total, routines, changed := 0, 0, 0
	for id, rawProject := range payload {
		if id == templateCatalogChunkKey || strings.TrimSpace(rawProject) == "" {
			continue
		}
		updated, n, didChange, err := templateSnapshotWithAutoLayout(rawProject)
		if err != nil {
			t.Fatalf("template %s: %v", id, err)
		}
		if n == 0 {
			continue
		}
		total++
		routines += n
		if didChange {
			changed++
			payload[id] = updated
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		t.Fatalf("encode payload: %v", err)
	}
	if err := os.WriteFile(path, bytes.TrimSpace(buf.Bytes()), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	t.Logf("auto-laid out %d templates / %d routines (%d changed) in %s", total, routines, changed, path)
}

// TestProjectTemplateSnapshotsUseAutoLayout locks in the requirement that the
// saved template graphs are pre-laid-out for every routine, not just arranged
// when opened in the editor.
func TestProjectTemplateSnapshotsUseAutoLayout(t *testing.T) {
	path := filepath.Join("assets", "lazy", "project_templates.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var payload map[string]string
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	checked := 0
	for id, rawProject := range payload {
		if id == templateCatalogChunkKey || strings.TrimSpace(rawProject) == "" {
			continue
		}
		_, n, changed, err := templateSnapshotWithAutoLayout(rawProject)
		if err != nil {
			t.Fatalf("template %s: %v", id, err)
		}
		if n == 0 {
			continue
		}
		if changed {
			t.Fatalf("template %s is not saved with auto layout applied to every routine", id)
		}
		var doc map[string]json.RawMessage
		if err := json.Unmarshal([]byte(rawProject), &doc); err != nil {
			t.Fatalf("template %s: %v", id, err)
		}
		var routines []*Routine
		if err := json.Unmarshal(doc["routines"], &routines); err != nil {
			t.Fatalf("template %s routines: %v", id, err)
		}
		for _, r := range routines {
			for i := 0; i < len(r.Blocks); i++ {
				for j := i + 1; j < len(r.Blocks); j++ {
					if rectsOverlap(r.Blocks[i], r.Blocks[j]) {
						t.Fatalf("template %s routine %s: blocks overlap after auto layout: %s / %s",
							id, r.ID, r.Blocks[i].Label, r.Blocks[j].Label)
					}
				}
			}
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no saved template graphs found")
	}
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
