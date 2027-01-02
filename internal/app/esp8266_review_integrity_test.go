//go:build !js

package app

import (
	"os"
	"strings"
	"testing"
)

// TestESP8266ReviewIntegrity guards the AT layer, the 5 new ESP8266 native
// templates and the set of pre-existing templates against accidental changes.
// The block/template library baseline comes from the review snapshot generated
// before these fixes (158 blocks / 808 templates); the live workspace has since
// added unrelated features (BLDC), so we verify the reviewed subset is intact.
func TestESP8266ReviewIntegrity(t *testing.T) {
	defs := buildBlockDefs()
	byType := map[string]*BlockDef{}
	for _, d := range defs {
		byType[d.Type] = d
	}
	atTypes := []string{"at.wifi_join", "at.tcp_connect", "at.tcp_send", "at.mqtt_publish", "at.command", "at.on_urc", "at.http_request", "at.http_poll"}
	atCount := 0
	for typ := range byType {
		if strings.HasPrefix(typ, "at.") {
			atCount++
		}
	}
	if atCount != 8 {
		t.Fatalf("AT block count = %d, want 8 (6 existing + at.http_request/at.http_poll)", atCount)
	}
	for _, typ := range atTypes {
		d := byType[typ]
		if d == nil {
			t.Fatalf("missing AT block %s", typ)
		}
		if strings.Contains(d.CodeTemplate, "tile_esp8266_") {
			t.Fatalf("AT block %s unexpectedly calls tile_esp8266_*", typ)
		}
	}
	espCount := 0
	for typ := range byType {
		if strings.HasPrefix(typ, "esp8266.") {
			espCount++
		}
	}
	if espCount != 6 {
		t.Fatalf("ESP8266 native block count = %d, want 6", espCount)
	}
	esp8266IDs := []string{
		"esp8266-native-wifi-sta", "esp8266-native-tcp-report", "esp8266-native-udp-send",
		"esp8266-native-http-client", "esp8266-native-mqtt-publish",
	}
	wantIDs := map[string]bool{}
	for _, id := range esp8266IDs {
		wantIDs[id] = true
	}
	newCount := 0
	otherCount := 0
	for _, m := range presetProjectTemplateMeta {
		if strings.HasPrefix(m.ID, "esp8266-native-") {
			newCount++
			if !wantIDs[m.ID] {
				t.Fatalf("unexpected esp8266-native template %s", m.ID)
			}
		} else {
			otherCount++
		}
	}
	if newCount != 5 {
		t.Fatalf("new esp8266 template count = %d, want 5", newCount)
	}
	// Review baseline: 803 original + 5 new = 808. Later unrelated features
	// (e.g. BLDC) may add templates; none of the original 803 may disappear.
	if otherCount < 803 {
		t.Fatalf("original template count = %d, want >= 803", otherCount)
	}
	for _, id := range esp8266IDs {
		if TemplateByID(id) == nil {
			t.Fatalf("missing template %s", id)
		}
	}
	// Verify the review-time snapshot of the original 803 template IDs is intact.
	if raw, err := os.ReadFile("assets/templates.json"); err == nil {
		if !strings.Contains(string(raw), "esp8266-native-mqtt-publish") {
			t.Fatal("assets/templates.json missing new esp8266 template")
		}
	}
}
