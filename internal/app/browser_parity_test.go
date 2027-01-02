//go:build !js

package app

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestBrowserParityCoreCatalog asserts the desktop/native catalog and the
// browser core_catalog asset agree, so the web build sees the same 2330
// modules, 152 components and 34 curated chips as the desktop build.
func TestBrowserParityCoreCatalog(t *testing.T) {
	snap := coreCatalogSnapshot()

	wantModules := len(ListModules())
	wantComponents := len(ListComponents())
	wantChips := len(chipDB)

	if len(snap.Modules) != wantModules {
		t.Fatalf("snapshot modules = %d, want len(ListModules()) = %d", len(snap.Modules), wantModules)
	}
	if len(snap.Components) != wantComponents {
		t.Fatalf("snapshot components = %d, want len(ListComponents()) = %d", len(snap.Components), wantComponents)
	}
	if len(snap.Chips) != wantChips {
		t.Fatalf("snapshot chips = %d, want len(chipDB) = %d", len(snap.Chips), wantChips)
	}
	// Sanity on the absolute floor values from the task spec.
	if len(snap.Modules) < 2330 || len(snap.Components) < 152 || len(snap.Chips) < 34 {
		t.Fatalf("catalog below expected baseline: modules=%d components=%d chips=%d (want >=2330 / >=152 / >=34)",
			len(snap.Modules), len(snap.Components), len(snap.Chips))
	}

	// The committed asset must already be refreshed to match the live snapshot.
	raw, err := os.ReadFile(filepath.Join("assets", "lazy", "core_catalog.json"))
	if err != nil {
		t.Fatalf("read core_catalog.json: %v", err)
	}
	var asset coreCatalogPayload
	if err := json.Unmarshal(raw, &asset); err != nil {
		t.Fatalf("parse core_catalog.json: %v", err)
	}
	if len(asset.Modules) != len(snap.Modules) {
		t.Fatalf("core_catalog.json modules = %d, want snapshot %d (asset not refreshed)", len(asset.Modules), len(snap.Modules))
	}
	if len(asset.Components) != len(snap.Components) {
		t.Fatalf("core_catalog.json components = %d, want snapshot %d (asset not refreshed)", len(asset.Components), len(snap.Components))
	}
	if len(asset.Chips) != len(snap.Chips) {
		t.Fatalf("core_catalog.json chips = %d, want snapshot %d (asset not refreshed)", len(asset.Chips), len(snap.Chips))
	}
	if len(asset.Blocks) == 0 {
		t.Fatalf("core_catalog.json blocks = 0, want a non-empty block catalog")
	}
	if len(asset.ComponentAliases) == 0 || len(asset.ComponentAliases) != len(snap.ComponentAliases) {
		t.Fatalf("core_catalog.json componentAliases = %d, want native alias table %d (asset not refreshed)",
			len(asset.ComponentAliases), len(snap.ComponentAliases))
	}
}

// TestBrowserParitySimulatedJS mimics the browser path: unmarshal the shipped
// core_catalog.json into coreCatalogPayload (exactly what loadPreloadedCoreCatalog
// does on GOOS=js) and check that a gap_parts sensor family and a 10,000-row
// catalog module are present.
func TestBrowserParitySimulatedJS(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("assets", "lazy", "core_catalog.json"))
	if err != nil {
		t.Fatalf("read core_catalog.json: %v", err)
	}
	var payload coreCatalogPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("json.Unmarshal core_catalog.json (js simulation): %v", err)
	}

	foundGapSensor := false
	for _, c := range payload.Components {
		if c.ID == "gap_parts_s1" {
			foundGapSensor = true
			break
		}
	}
	if !foundGapSensor {
		t.Fatalf("core_catalog.json components do not include gap_parts_s1 (the 32 gap_parts sensor families are missing)")
	}

	const wantModule = "Far-R1L_433"
	foundModule := false
	for _, m := range payload.Modules {
		if m.Name == wantModule {
			foundModule = true
			break
		}
	}
	if !foundModule {
		t.Fatalf("core_catalog.json modules do not include the 10,000-catalog module %q", wantModule)
	}
}

// TestBrowserParityGapParts asserts the standalone gap_parts assets exist and
// carry the full batch-1 (7500) + batch-2 (9000) real-device parts catalog,
// matching the native parts database (never folded into chipDB/core chips).
func TestBrowserParityGapParts(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("assets", "lazy", "gap_parts.json"))
	if err != nil {
		t.Fatalf("read assets/lazy/gap_parts.json: %v", err)
	}
	var parts []PartSpec
	if err := json.Unmarshal(raw, &parts); err != nil {
		t.Fatalf("parse assets/lazy/gap_parts.json: %v", err)
	}
	raw2, err := os.ReadFile(filepath.Join("assets", "lazy", "gap_parts_v2.json"))
	if err != nil {
		t.Fatalf("read assets/lazy/gap_parts_v2.json: %v", err)
	}
	var parts2 []PartSpec
	if err := json.Unmarshal(raw2, &parts2); err != nil {
		t.Fatalf("parse assets/lazy/gap_parts_v2.json: %v", err)
	}
	total := 0
	for _, n := range CountPartsByDomain() {
		total += n
	}
	if total == 0 {
		// CountPartsByDomain returns map even when empty; guard against a
		// regression where the native parts DB disappears.
		t.Fatalf("native CountPartsByDomain() is empty")
	}
	if len(parts) != 7500 {
		t.Fatalf("gap_parts.json parts = %d, want 7500 (batch 1)", len(parts))
	}
	if len(parts2) != 9000 {
		t.Fatalf("gap_parts_v2.json parts = %d, want 9000 (batch 2)", len(parts2))
	}
	v3Parts := GapPartsV3Catalog()
	if len(v3Parts) != 12060 {
		t.Fatalf("gap_parts_v3 catalog rows = %d, want 12060", len(v3Parts))
	}
	v4Parts := GapPartsV4Catalog()
	if len(v4Parts) != 10049 {
		t.Fatalf("gap_parts_v4 catalog rows = %d, want 10049", len(v4Parts))
	}
	if len(parts)+len(parts2)+len(v3Parts)+len(v4Parts) != len(ListParts()) {
		t.Fatalf("gap_parts assets = %d, want len(ListParts()) = %d", len(parts)+len(parts2)+len(v3Parts)+len(v4Parts), len(ListParts()))
	}

	byDomain := CountPartsByDomain()
	if byDomain["芯片"] != 9935 || byDomain["元器件"] != 27856 || byDomain["模组"] != 436 || byDomain["传感器"] != 252 || byDomain["MCU"] != 130 {
		t.Fatalf("gap_parts combined domain split = %v, want 芯片=9935 元器件=27856 模组=436 传感器=252 MCU=130", byDomain)
	}
}

// readGzipJSONChunk reads one pre-built web/chunks/*.json.gz asset through the
// same gzip + JSON path the browser DecompressionStream uses.
func readGzipJSONChunk(t *testing.T, path string) []byte {
	t.Helper()
	gz, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		t.Fatalf("gunzip %s: %v", path, err)
	}
	plain, err := io.ReadAll(zr)
	zr.Close()
	if err != nil {
		t.Fatalf("decompress %s: %v", path, err)
	}
	return plain
}

// TestBrowserParityWebChunkFieldValues asserts the built web/chunks are
// field-value identical to assets/lazy (not just equal in entry counts).
// Count-only parity missed stale SDK/URL/UsageNote snapshots in core_catalog.
func TestBrowserParityWebChunkFieldValues(t *testing.T) {
	// core_catalog.json.gz: compare blocks/chips byte-for-byte and every module
	// and component field-by-field, keyed by Name / ID.
	type coreEntry struct {
		Name        string   `json:"Name"`
		ID          string   `json:"ID"`
		Group       string   `json:"Group"`
		Interface   string   `json:"Interface"`
		DefaultBus  string   `json:"DefaultBus"`
		Summary     string   `json:"Summary"`
		OfficialSDK string   `json:"OfficialSDK"`
		OfficialURL string   `json:"OfficialURL"`
		UsageNote   string   `json:"UsageNote"`
		Protocol    string   `json:"Protocol"`
		DriverDir   string   `json:"DriverDir"`
		Category    string   `json:"Category"`
		Chip        string   `json:"Chip"`
		Profile     string   `json:"Profile"`
		Frequency   string   `json:"Frequency"`
		Vendor      string   `json:"Vendor"`
		Aliases     []string `json:"Aliases"`
		CanInit     bool     `json:"CanInit"`
		CanRead     bool     `json:"CanRead"`
		CanWrite    bool     `json:"CanWrite"`
	}
	type coreChunk struct {
		Blocks     json.RawMessage `json:"blocks"`
		Chips      json.RawMessage `json:"chips"`
		Modules    []coreEntry     `json:"modules"`
		Components []coreEntry     `json:"components"`
	}
	loadCore := func(name string) coreChunk {
		var out coreChunk
		if err := json.Unmarshal(readGzipJSONChunk(t, name), &out); err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		return out
	}
	assertEntries := func(label, keyField string, want, got []coreEntry) {
		entryKey := func(e coreEntry) string {
			if keyField == "ID" {
				return e.ID
			}
			return e.Name
		}
		if len(want) != len(got) {
			t.Fatalf("%s: len=%d, want %d", label, len(got), len(want))
		}
		byKey := make(map[string]coreEntry, len(got))
		for _, e := range got {
			k := entryKey(e)
			if _, dup := byKey[k]; dup {
				t.Fatalf("%s: duplicate %s=%q in chunk", label, keyField, k)
			}
			byKey[k] = e
		}
		diffs := 0
		for _, w := range want {
			k := entryKey(w)
			g, ok := byKey[k]
			if !ok {
				if diffs < 20 {
					t.Errorf("%s: chunk missing %s=%q", label, keyField, k)
				}
				diffs++
				continue
			}
			if !reflect.DeepEqual(w, g) {
				if diffs < 20 {
					t.Errorf("%s %s=%q differs:\n  asset=%+v\n  chunk=%+v", label, keyField, k, w, g)
				}
				diffs++
			}
		}
		if diffs > 0 {
			t.Fatalf("%s: %d differing entries out of %d", label, diffs, len(want))
		}
	}
	srcCoreRaw, err := os.ReadFile(filepath.Join("assets", "lazy", "core_catalog.json"))
	if err != nil {
		t.Fatalf("read assets/lazy/core_catalog.json: %v", err)
	}
	var srcCore coreChunk
	if err := json.Unmarshal(srcCoreRaw, &srcCore); err != nil {
		t.Fatalf("parse assets/lazy/core_catalog.json: %v", err)
	}
	chunkCore := loadCore(filepath.Join("web", "chunks", "core_catalog.json.gz"))
	if !bytes.Equal(bytes.TrimSpace(srcCore.Blocks), bytes.TrimSpace(chunkCore.Blocks)) ||
		!bytes.Equal(bytes.TrimSpace(srcCore.Chips), bytes.TrimSpace(chunkCore.Chips)) {
		t.Fatal("web/chunks/core_catalog.json.gz blocks/chips differ from assets/lazy/core_catalog.json")
	}
	assertEntries("core_catalog modules", "Name", srcCore.Modules, chunkCore.Modules)
	assertEntries("core_catalog components", "ID", srcCore.Components, chunkCore.Components)

	// gap_parts.json.gz: compare every part by name on officialSdk/officialUrl/
	// usageNote/needsSdk plus driverDir/datasheet and the existing part fields.
	type partEntry struct {
		Name        string  `json:"name"`
		Domain      string  `json:"domain"`
		Category    string  `json:"category"`
		Subcategory string  `json:"subcategory"`
		Vendor      string  `json:"vendor"`
		Package     string  `json:"package"`
		Interface   string  `json:"interface"`
		KeyParams   string  `json:"keyParams"`
		PriceUSD    float64 `json:"priceUSD"`
		Stock       int     `json:"stock"`
		LCSC        string  `json:"lcsc"`
		Preferred   bool    `json:"preferred"`
		Priority    string  `json:"priority"`
		OfficialSDK string  `json:"officialSdk"`
		OfficialURL string  `json:"officialUrl"`
		Datasheet   string  `json:"datasheet"`
		DriverDir   string  `json:"driverDir"`
		UsageNote   string  `json:"usageNote"`
		NeedsSDK    bool    `json:"needsSdk"`
	}
	for _, batch := range []struct {
		label string
		asset string
		chunk string
	}{
		{"gap_parts", "gap_parts.json", "gap_parts.json.gz"},
		{"gap_parts_v2", "gap_parts_v2.json", "gap_parts_v2.json.gz"},
		{"gap_parts_v4", "gap_parts_v4.json", "gap_parts_v4.json.gz"},
	} {
		srcPartsRaw, err := os.ReadFile(filepath.Join("assets", "lazy", batch.asset))
		if err != nil {
			t.Fatalf("read %s: %v", batch.asset, err)
		}
		var srcParts, chunkParts []partEntry
		if err := json.Unmarshal(srcPartsRaw, &srcParts); err != nil {
			t.Fatalf("parse %s: %v", batch.asset, err)
		}
		if err := json.Unmarshal(readGzipJSONChunk(t, filepath.Join("web", "chunks", batch.chunk)), &chunkParts); err != nil {
			t.Fatalf("parse web/chunks/%s: %v", batch.chunk, err)
		}
		if len(srcParts) != len(chunkParts) {
			t.Fatalf("%s chunk parts=%d, want %d", batch.label, len(chunkParts), len(srcParts))
		}
		partDiffs := 0
		for i := range srcParts {
			w, g := srcParts[i], chunkParts[i]
			if !reflect.DeepEqual(w, g) {
				if partDiffs < 20 {
					t.Errorf("%s[%d] %q differs:\n  asset=%+v\n  chunk=%+v", batch.label, i, w.Name, w, g)
				}
				partDiffs++
			}
		}
		if partDiffs > 0 {
			t.Fatalf("%s: %d differing parts out of %d", batch.label, partDiffs, len(srcParts))
		}
	}
}

// TestBrowserParityWebChunksGzip verifies the pre-built web/chunks for
// core_catalog and gap_parts exist, gunzip cleanly and parse as JSON with the
// expected counts (the browser DecompressionStream path decodes the same bytes).
func TestBrowserParityWebChunksGzip(t *testing.T) {
	check := func(name string, moduleCount, componentCount int) {
		path := filepath.Join("web", "chunks", name)
		gz, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		zr, err := gzip.NewReader(bytes.NewReader(gz))
		if err != nil {
			t.Fatalf("gunzip %s: %v", path, err)
		}
		plain, err := io.ReadAll(zr)
		zr.Close()
		if err != nil {
			t.Fatalf("decompress %s: %v", path, err)
		}
		var payload coreCatalogPayload
		if err := json.Unmarshal(plain, &payload); err != nil {
			t.Fatalf("parse %s JSON: %v", path, err)
		}
		if len(payload.Modules) != moduleCount || len(payload.Components) != componentCount {
			t.Fatalf("%s: modules=%d components=%d, want %d / %d", name, len(payload.Modules), len(payload.Components), moduleCount, componentCount)
		}
	}
	check("core_catalog.json.gz", len(ListModules()), len(ListComponents()))

	// gap_parts.json.gz / gap_parts_v2.json.gz decode to bare []PartSpec arrays.
	for name, want := range map[string]int{"gap_parts.json.gz": 7500, "gap_parts_v2.json.gz": 9000, "gap_parts_v4.json.gz": 10049} {
		path := filepath.Join("web", "chunks", name)
		gz, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		zr, err := gzip.NewReader(bytes.NewReader(gz))
		if err != nil {
			t.Fatalf("gunzip %s: %v", path, err)
		}
		plain, err := io.ReadAll(zr)
		zr.Close()
		if err != nil {
			t.Fatalf("decompress %s: %v", path, err)
		}
		var parts []PartSpec
		if err := json.Unmarshal(plain, &parts); err != nil {
			t.Fatalf("parse %s JSON: %v", path, err)
		}
		if len(parts) != want {
			t.Fatalf("%s: parts=%d, want %d", path, len(parts), want)
		}
	}
}
