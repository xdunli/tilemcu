package main

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRemixIconPackLoadsAndCoversUI(t *testing.T) {
	entries, err := fs.ReadDir(remixIconFS, remixIconDir)
	if err != nil {
		t.Fatalf("read embedded remix icons: %v", err)
	}
	parsed := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".svg") {
			continue
		}
		data, err := remixIconFS.ReadFile(remixIconDir + "/" + entry.Name())
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		if _, err := ui.ParseSVG(data); err != nil {
			t.Fatalf("remix icon %s failed to parse: %v", entry.Name(), err)
		}
		parsed++
	}
	if parsed < 100 {
		t.Fatalf("expected the embedded RemixIcon subset to contain >= 100 icons, got %d", parsed)
	}
	if len(remixIconNames()) != parsed {
		t.Fatalf("loaded icon map (%d) does not match embedded SVG count (%d)", len(remixIconNames()), parsed)
	}

	// Direct references from the chrome, dialogs, menus, palette, canvas and
	// status bar. A typo here would otherwise silently fall back to "?".
	required := []string{
		"cpu-line", "arrow-go-back-line", "arrow-go-forward-line", "folder-3-line",
		"file-upload-line", "settings-3-line", "terminal-box-line", "export-line",
		"robot-2-line", "map-pin-line", "book-open-line", "sun-line", "moon-line",
		"save-line", "folder-open-line", "file-add-line", "history-line",
		"refresh-line", "close-line", "close-circle-line", "dashboard-line",
		"function-line", "node-tree", "file-code-line", "file-text-line",
		"search-line", "add-line", "delete-bin-line", "edit-line", "file-copy-line",
		"layout-grid-line", "flow-chart", "stack-line", "arrow-down-s-line",
		"arrow-up-s-line", "arrow-left-s-line", "arrow-right-s-line",
		"zoom-in-line", "zoom-out-line", "fullscreen-line", "clockwise-line",
		"sparkling-line", "magic-line", "check-line", "error-warning-line",
		"information-line", "question-line", "shield-check-line", "lightbulb-line",
		"loader-4-line", "tools-line", "radar-line", "wifi-line", "broadcast-line",
		"radio-line", "crosshair-2-line", "plug-line", "arrow-left-right-line",
		"git-commit-line", "git-branch-line", "equalizer-line", "speed-line",
		"send-plane-2-line", "lightbulb-flash-line", "time-line", "loop-left-line",
		"calculator-line", "braces-line", "code-line", "code-s-line", "terminal-line",
		"router-line", "bluetooth-line", "signal-tower-line", "smartphone-line",
		"global-line", "qr-scan-line", "fingerprint-line", "thermometer-line",
		"temp-cold-line", "sensor-line", "water-flash-line", "cloud-line", "fire-line",
		"windy-line", "compass-3-line", "heart-pulse-line", "battery-charge-line",
		"scales-3-line", "toggle-line", "settings-5-line", "volume-up-line", "tv-line",
		"tablet-line", "database-2-line", "hard-drive-2-line", "sd-card-line",
		"shape-line", "radio-button-line", "play-circle-line", "layout-masonry-line",
		"rocket-line", "shield-keyhole-line", "archive-line", "inbox-line",
		"file-list-line",
	}
	for _, name := range required {
		if !hasRemixIcon(name) {
			t.Errorf("required RemixIcon %q is not embedded", name)
		}
	}

	for _, def := range buildBlockDefs() {
		if name := blockIconName(def); !hasRemixIcon(name) {
			t.Errorf("block %s maps to missing icon %q", def.Type, name)
		}
	}
	for _, cs := range ListComponents() {
		if name := componentIconName(cs); !hasRemixIcon(name) {
			t.Errorf("component %s maps to missing icon %q", cs.ID, name)
		}
	}
	for _, cat := range []string{"lora", "g24", "rf433", "uwb"} {
		if name := moduleIconName(cat); !hasRemixIcon(name) {
			t.Errorf("module category %s maps to missing icon %q", cat, name)
		}
	}
	for _, cat := range []string{CatBasic, CatPeripheral, CatTool, CatConfig, CatNative, "module:lora", "component:传感器"} {
		if name := categoryIconName(cat); !hasRemixIcon(name) {
			t.Errorf("category %s maps to missing icon %q", cat, name)
		}
	}
	if icon := remixMenuIcon("cpu-line"); icon == nil {
		t.Fatal("remixMenuIcon failed to build a native menu icon")
	}
}
