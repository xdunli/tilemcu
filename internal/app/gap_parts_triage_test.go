package app

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestGapPartTriageFields ensures every catalog row carries an explicit
// per-item type/driver/doc classification, and every blocked row names the
// exact model/vendor/bus/LCSC and the missing official material.
//
// Batch1 (7500, 首批10000 芯片/元器件) status source is the 2026-12-28
// TileMCU_20000新增型号逐项状态清单.csv: no_sdk_required=5869, blocked=1327,
// runtime_supported=263, verified_chip=41. verified_chip rows (STM32 T6→TX
// chip-selector 可生成工程但外设寄存器级驱动未移植) are mapped to
// blocked_unported with an explicit blockedReason, so blocked_unported=1368.
func TestGapPartTriageFields(t *testing.T) {
	for _, f := range []struct {
		path    string
		want    int
		blocked int
		runtime int
	}{
		{"assets/lazy/gap_parts.json", 7500, 1368, 263},
		// Batch-2 verification 2026-12-28: 51 serial-interface display/RTC/PLL/
		// stepper parts that had been mislabeled no_sdk_required are now
		// blocked_unported with concrete missing register/command details.
		{"assets/lazy/gap_parts_v2.json", 9000, 114, 8},
	} {
		raw, err := os.ReadFile(f.path)
		if err != nil {
			t.Fatalf("read %s: %v", f.path, err)
		}
		var items []PartSpec
		if err := json.Unmarshal(raw, &items); err != nil {
			t.Fatalf("unmarshal %s: %v", f.path, err)
		}
		if len(items) != f.want {
			t.Fatalf("%s rows = %d, want %d", f.path, len(items), f.want)
		}
		blocked := 0
		runtime := 0
		for _, p := range items {
			if p.TypeClass == "" || p.DriverStatus == "" || p.OfficialDocStatus == "" {
				t.Errorf("%s: missing triage fields on %s (%q/%q/%q)", f.path, p.Name, p.TypeClass, p.DriverStatus, p.OfficialDocStatus)
			}
			switch p.DriverStatus {
			case "blocked_unported":
				blocked++
				if p.BlockedReason == "" {
					t.Errorf("%s: blocked row %s has empty BlockedReason", f.path, p.Name)
					continue
				}
				for _, want := range []string{p.Name, p.Vendor, p.LCSC, "专用驱动未移植", "原厂"} {
					if want != "" && !strings.Contains(p.BlockedReason, want) {
						t.Errorf("%s: %s BlockedReason missing %q: %q", f.path, p.Name, want, p.BlockedReason)
					}
				}
				if strings.Contains(f.path, "gap_parts_v2.json") {
					// Batch-2 blockers must name the concrete missing item
					// (register/command/frame/timing/firmware/SDK), never a
					// generic "official material unavailable" sentence.
					specific := false
					for _, tok := range []string{"寄存器", "命令", "帧", "时序", "固件", "初始化", "配置", "SDK", "协议"} {
						if strings.Contains(p.BlockedReason, tok) {
							specific = true
							break
						}
					}
					if !specific {
						t.Errorf("%s: %s BlockedReason lacks concrete missing-item detail: %q", f.path, p.Name, p.BlockedReason)
					}
				}
			case "no_sdk_required":
				if p.BlockedReason != "" {
					t.Errorf("%s: no_sdk row %s should not carry BlockedReason", f.path, p.Name)
				}
			case "runtime_supported":
				runtime++
				if p.BlockedReason != "" {
					t.Errorf("%s: runtime_supported row %s should not carry BlockedReason", f.path, p.Name)
				}
				// Runtime-supported rows come from real, wired sources: T7 active-chip
				// codegen (tile_t7_active_chip), DFP/MCU chip-catalog lookup
				// (chip_catalog.go / sdks/...), or RF T7 components (gap_t7_rf_components.go).
				d := p.DriverDir
				if !strings.Contains(d, "tile_t7_active_chip") &&
					!strings.Contains(d, "chip_catalog.go") &&
					!strings.Contains(d, "gap_t7_rf_components.go") {
					t.Errorf("%s: runtime_supported row %s missing known runtime driverDir: %q", f.path, p.Name, p.DriverDir)
				}
			default:
				t.Errorf("%s: %s unexpected DriverStatus %q", f.path, p.Name, p.DriverStatus)
			}
		}
		if blocked != f.blocked {
			t.Errorf("%s blocked_unported = %d, want %d", f.path, blocked, f.blocked)
		}
		if runtime != f.runtime {
			t.Errorf("%s runtime_supported = %d, want %d", f.path, runtime, f.runtime)
		}
	}
}

// TestGapSensorAnalogPhotodiodesMovedToADC guards the s9/s25 split: analog
// photodiodes/phototransistors must not stay in the I2C family.
func TestGapSensorAnalogPhotodiodesMovedToADC(t *testing.T) {
	by := map[string]ComponentSpec{}
	for _, c := range gapPartsSensorFamilies {
		by[c.ID] = c
	}
	s9, s25, s14 := by["gap_parts_s9"], by["gap_parts_s25"], by["gap_parts_s14"]
	if s9.Interface != "I2C" || s25.Interface != "ADC" || s25.DefaultBus != "ADC1" {
		t.Fatalf("s9/s25 interfaces = %q/%q/%q, want I2C/ADC/ADC1", s9.Interface, s25.Interface, s25.DefaultBus)
	}
	analog := []string{"BH1680FVC-TR", "BH1620FVC-TR", "IS486E", "SMD1206-30", "HLPTSMD021B", "ALS-PDIC243-3B", "XYC-PT19C-L1", "TEPT5700"}
	for _, m := range analog {
		if strings.Contains(s9.Models, m) {
			t.Errorf("analog photodiode %s still listed in I2C s9", m)
		}
		if !strings.Contains(s25.Models, m) {
			t.Errorf("analog photodiode %s missing from ADC s25", m)
		}
	}
	for _, m := range []string{"BH1750FVI-TR", "AS7341-DLGM", "LTR-308ALS-01", "OPT3004DTSR", "VEML7700-TT", "W1160"} {
		if !strings.Contains(s9.Models, m) {
			t.Errorf("digital I2C light sensor %s missing from s9", m)
		}
	}
	if strings.Contains(s9.Models, "EG4003C") || !strings.Contains(s14.Models, "EG4003C") {
		t.Errorf("EG4003C should be in GPIO s14 (PIR processing IC), not I2C s9")
	}
	if !strings.Contains(s9.Summary, "环境光传感器") || !strings.Contains(s9.Summary, "lux") {
		t.Errorf("s9 summary lost required wording: %q", s9.Summary)
	}
	if !strings.Contains(s25.Summary, "光敏电阻") || !strings.Contains(s25.Summary, "分压") || !strings.Contains(s25.Summary, "ADC") {
		t.Errorf("s25 summary missing required wording: %q", s25.Summary)
	}
}
