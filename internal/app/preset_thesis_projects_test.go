package app

import (
	"strings"
	"testing"
)

func TestThesisProjectsRegisteredAndNative(t *testing.T) {
	wantIDs := []string{
		"thesis-smart-desk-lamp", "thesis-smart-sit-cushion", "thesis-indoor-env-monitor",
		"thesis-smart-sleep-monitor", "thesis-attendance-system", "thesis-bluetooth-music-keyboard",
		"thesis-bus-gps-announcer", "thesis-headlight-tri-function", "thesis-aquaculture-env-control",
		"thesis-car-child-presence-warning", "thesis-mmwave-collision-warning", "thesis-lab-incubator-control",
		"thesis-adaptive-eye-care-lamp", "thesis-bathroom-safety-alarm", "thesis-lora-agriculture-greenhouse",
		"thesis-single-phase-ups", "thesis-dorm-repair-terminal", "thesis-dc-power-supply-monitor",
		"thesis-esp32-wearable-health", "thesis-server-room-wifi-monitor", "thesis-foc-self-balancing",
		"thesis-farmland-env-monitor", "thesis-garden-env-monitor", "thesis-grid-tied-inverter",
		"thesis-dk065g-65w-charger", "thesis-medicine-monitor-reminder", "thesis-smart-restroom",
		"thesis-bluetooth-voice-desk-pet", "thesis-smart-balcony-drying-rack", "thesis-smart-pet-feeder",
	}
	if len(wantIDs) != 30 || len(thesisProjects) != 30 {
		t.Fatalf("want 30 thesis projects, got specs=%d", len(thesisProjects))
	}
	metaByID := map[string]ProjectTemplate{}
	for _, meta := range ListProjectTemplates() {
		metaByID[meta.ID] = meta
	}
	for _, id := range wantIDs {
		meta, ok := metaByID[id]
		if !ok {
			t.Fatalf("template %s missing from ListProjectTemplates", id)
		}
		if meta.Badge == "" || meta.Name == "" || meta.Description == "" {
			t.Errorf("%s metadata incomplete", id)
		}
		p := meta.Build()
		if p == nil {
			t.Fatalf("%s Build returned nil", id)
		}
		if p.Name != id {
			t.Errorf("%s project name=%q", id, p.Name)
		}
		r := p.Main()
		if len(r.Blocks) < 10 {
			t.Errorf("%s only has %d blocks", id, len(r.Blocks))
		}
		var hasInit, hasLoop, hasOLED, hasUART, hasRule, hasWrite bool
		for _, b := range r.Blocks {
			if strings.Contains(strings.ToLower(b.Type), "custom") || strings.Contains(strings.ToLower(b.Type), "imported") {
				t.Errorf("%s contains non-native block type %s", id, b.Type)
			}
			switch b.Type {
			case "component.init":
				hasInit = true
			case "flow.loop":
				hasLoop = true
			case "oled.show":
				hasOLED = true
			case "uart.send":
				hasUART = true
			case "flow.if":
				hasRule = true
			case "component.write":
				hasWrite = true
			}
		}
		if !(hasInit && hasLoop && hasOLED && hasUART && hasRule && hasWrite) {
			t.Errorf("%s missing core blocks init=%v loop=%v oled=%v uart=%v rule=%v write=%v", id, hasInit, hasLoop, hasOLED, hasUART, hasRule, hasWrite)
		}
		if len(r.Edges) == 0 {
			t.Errorf("%s has no edges", id)
		}
	}
}
