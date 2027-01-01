//go:build !js

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestSyncCodegenRuntimeSources writes the native runtime C templates into
// assets/lazy/codegen_templates.json so the browser build can drop them from
// the WASM binary and fetch them on demand with the other codegen templates.
// build.ps1 runs it with TILEMCU_SYNC_CODEGEN_RUNTIME=1 before chunkgen.
func TestSyncCodegenRuntimeSources(t *testing.T) {
	if os.Getenv("TILEMCU_SYNC_CODEGEN_RUNTIME") != "1" {
		t.Skip("set TILEMCU_SYNC_CODEGEN_RUNTIME=1 to refresh assets/lazy/codegen_templates.json")
	}
	path := filepath.Join("assets", "lazy", "codegen_templates.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]string
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	runtimeTemplates := map[string]string{
		"tileKeyRuntimeSource":           tileKeyRuntimeSource,
		"tileLockerHeader":               tileLockerHeader,
		"tileLockerSource":               tileLockerSource,
		"tileVisionRuntimeSource":        tileVisionRuntimeSource,
		"tileTDSRuntimeSource":           tileTDSRuntimeSource,
		"tileTJCRuntimeSource":           tileTJCRuntimeSource,
		"tileRF24LinkRuntimeSource":      tileRF24LinkRuntimeSource,
		"oledHeaderSource":               oledHeaderSource,
		"oledDriverSource":               oledDriverSource,
		"tileControlRuntimeHeaderSource": tileControlRuntimeHeaderTemplate,
		"bldcHeaderSource":               bldcHeaderSource,
		"bldcRuntimeSource":              bldcRuntimeSource,
		"espIDFPortHeaderSource":         espIDFPortHeaderTemplate,
		"espIDFPortSource":               espIDFPortTemplate,
		"esp8266PortHeaderSource":        esp8266PortHeaderSource,
		"esp8266PortStubSource":          esp8266PortStubSource,
		"esp8266ArduinoRuntimeHeader":    esp8266ArduinoRuntimeHeader,
		"esp8266ArduinoRuntimeSource":    esp8266ArduinoRuntimeSource,
	}
	bytes := 0
	for k, v := range runtimeTemplates {
		if v == "" {
			t.Fatalf("runtime template %q is empty", k)
		}
		doc[k] = v
		bytes += len(v)
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0644); err != nil {
		t.Fatal(err)
	}
	t.Logf("synced %d runtime templates (%d bytes) into %s (total keys=%d)", len(runtimeTemplates), bytes, path, len(doc))
}
