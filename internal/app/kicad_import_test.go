//go:build !js

package app

import (
	"math"
	"strings"
	"testing"
)

func kicadTestSchematic() string {
	return `(kicad_sch (version 20250114) (generator "eeschema") (generator_version "9.0")
  (uuid "00000000-0000-0000-0000-000000000001")
  (paper "A4")
  (lib_symbols
    (symbol "MCU_ST_STM32F1:STM32F103C8Tx"
      (exclude_from_sim no) (in_bom yes) (on_board yes)
      (property "Reference" "U" (at 0 0 0) (effects (font (size 1.27 1.27))))
      (property "Value" "STM32F103C8Tx" (at 0 0 0) (effects (font (size 1.27 1.27))))
      (property "Footprint" "Package_QFP:LQFP-48_7x7mm_P0.5mm" (at 0 0 0) (effects (font (size 1.27 1.27))))
      (property "Description" "ARM Cortex-M3 MCU" (at 0 0 0) (effects (font (size 1.27 1.27))))
      (symbol "STM32F103C8Tx_1_1"
        (pin bidirectional line (at 15.24 5.08 180) (length 2.54)
          (name "PA0" (effects (font (size 1.27 1.27))))
          (number "10" (effects (font (size 1.27 1.27)))))
        (pin bidirectional line (at 15.24 2.54 180) (length 2.54)
          (name "PA9" (effects (font (size 1.27 1.27))))
          (number "30" (effects (font (size 1.27 1.27)))))
        (pin bidirectional line (at 15.24 0 180) (length 2.54)
          (name "PA10" (effects (font (size 1.27 1.27))))
          (number "31" (effects (font (size 1.27 1.27)))))
        (pin bidirectional line (at -15.24 5.08 0) (length 2.54)
          (name "PB6" (effects (font (size 1.27 1.27))))
          (number "42" (effects (font (size 1.27 1.27)))))
        (pin bidirectional line (at -15.24 2.54 0) (length 2.54)
          (name "PB7" (effects (font (size 1.27 1.27))))
          (number "43" (effects (font (size 1.27 1.27)))))
      )
    )
    (symbol "Sensor:DHT11"
      (exclude_from_sim no) (in_bom yes) (on_board yes)
      (property "Reference" "U" (at 0 0 0) (effects (font (size 1.27 1.27))))
      (property "Value" "DHT11" (at 0 0 0) (effects (font (size 1.27 1.27))))
      (property "Description" "Temperature and humidity sensor" (at 0 0 0) (effects (font (size 1.27 1.27))))
      (symbol "DHT11_1_1"
        (pin bidirectional line (at -7.62 0 0) (length 2.54)
          (name "DATA" (effects (font (size 1.27 1.27))))
          (number "1" (effects (font (size 1.27 1.27)))))
      )
    )
    (symbol "Display:SSD1306"
      (exclude_from_sim no) (in_bom yes) (on_board yes)
      (property "Reference" "U" (at 0 0 0) (effects (font (size 1.27 1.27))))
      (property "Value" "SSD1306" (at 0 0 0) (effects (font (size 1.27 1.27))))
      (property "Description" "OLED Display 128x64 I2C" (at 0 0 0) (effects (font (size 1.27 1.27))))
      (symbol "SSD1306_1_1"
        (pin input line (at -7.62 2.54 0) (length 2.54)
          (name "SCL" (effects (font (size 1.27 1.27))))
          (number "3" (effects (font (size 1.27 1.27)))))
        (pin bidirectional line (at -7.62 0 0) (length 2.54)
          (name "SDA" (effects (font (size 1.27 1.27))))
          (number "4" (effects (font (size 1.27 1.27)))))
      )
    )
    (symbol "Device:R"
      (exclude_from_sim no) (in_bom yes) (on_board yes)
      (property "Reference" "R" (at 0 0 0) (effects (font (size 1.27 1.27))))
      (property "Value" "10k" (at 0 0 0) (effects (font (size 1.27 1.27))))
      (symbol "R_1_1"
        (pin passive line (at 0 3.81 270) (length 1.27)
          (name "~" (effects (font (size 1.27 1.27))))
          (number "1" (effects (font (size 1.27 1.27)))))
        (pin passive line (at 0 -3.81 90) (length 1.27)
          (name "~" (effects (font (size 1.27 1.27))))
          (number "2" (effects (font (size 1.27 1.27)))))
      )
    )
  )
  (symbol
    (lib_id "MCU_ST_STM32F1:STM32F103C8Tx")
    (at 100 100 0) (unit 1)
    (exclude_from_sim no) (in_bom yes) (on_board yes) (dnp no)
    (uuid "00000000-0000-0000-0000-000000000101")
    (property "Reference" "U1" (at 100 90 0) (effects (font (size 1.27 1.27))))
    (property "Value" "STM32F103C8T6" (at 100 92 0) (effects (font (size 1.27 1.27))))
    (property "Footprint" "Package_QFP:LQFP-48_7x7mm_P0.5mm" (at 100 94 0) (effects (font (size 1.27 1.27))))
    (property "Datasheet" "" (at 100 96 0) (effects (font (size 1.27 1.27))))
    (instances (project "demo" (path "/00000000-0000-0000-0000-000000000001" (reference "U1") (unit 1))))
  )
  (symbol
    (lib_id "Sensor:DHT11")
    (at 150 105.08 0) (unit 1)
    (exclude_from_sim no) (in_bom yes) (on_board yes) (dnp no)
    (uuid "00000000-0000-0000-0000-000000000102")
    (property "Reference" "U2" (at 150 100 0) (effects (font (size 1.27 1.27))))
    (property "Value" "DHT11" (at 150 102 0) (effects (font (size 1.27 1.27))))
    (property "Footprint" "" (at 150 104 0) (effects (font (size 1.27 1.27))))
    (property "Datasheet" "" (at 150 106 0) (effects (font (size 1.27 1.27))))
  )
  (symbol
    (lib_id "Display:SSD1306")
    (at 150 115 0) (unit 1)
    (exclude_from_sim no) (in_bom yes) (on_board yes) (dnp no)
    (uuid "00000000-0000-0000-0000-000000000104")
    (property "Reference" "U3" (at 150 110 0) (effects (font (size 1.27 1.27))))
    (property "Value" "SSD1306" (at 150 112 0) (effects (font (size 1.27 1.27))))
    (property "Footprint" "" (at 150 114 0) (effects (font (size 1.27 1.27))))
    (property "Datasheet" "" (at 150 116 0) (effects (font (size 1.27 1.27))))
  )
  (symbol
    (lib_id "Device:R")
    (at 130 120 0) (unit 1)
    (exclude_from_sim no) (in_bom no) (on_board yes) (dnp yes)
    (uuid "00000000-0000-0000-0000-000000000103")
    (property "Reference" "R1" (at 130 118 0) (effects (font (size 1.27 1.27))))
    (property "Value" "10k" (at 130 122 0) (effects (font (size 1.27 1.27))))
  )
  (wire (pts (xy 115.24 105.08) (xy 120.65 105.08)) (stroke (width 0) (type default)) (uuid "w1"))
  (wire (pts (xy 142.38 105.08) (xy 137.16 105.08)) (stroke (width 0) (type default)) (uuid "w2"))
  (wire (pts (xy 115.24 102.54) (xy 120.65 102.54)) (stroke (width 0) (type default)) (uuid "w3"))
  (wire (pts (xy 115.24 100) (xy 120.65 100)) (stroke (width 0) (type default)) (uuid "w4"))
  (wire (pts (xy 84.76 105.08) (xy 80.01 105.08)) (stroke (width 0) (type default)) (uuid "w5"))
  (wire (pts (xy 84.76 102.54) (xy 80.01 102.54)) (stroke (width 0) (type default)) (uuid "w6"))
  (wire (pts (xy 142.38 117.54) (xy 137.16 117.54)) (stroke (width 0) (type default)) (uuid "w7"))
  (wire (pts (xy 142.38 115) (xy 137.16 115)) (stroke (width 0) (type default)) (uuid "w8"))
  (label "DHT11" (at 120.65 105.08 0) (effects (font (size 1.27 1.27))) (uuid "l1"))
  (label "DHT11" (at 137.16 105.08 0) (effects (font (size 1.27 1.27))) (uuid "l2"))
  (label "USART1_TX" (at 120.65 102.54 0) (effects (font (size 1.27 1.27))) (uuid "l3"))
  (label "USART1_RX" (at 120.65 100 0) (effects (font (size 1.27 1.27))) (uuid "l4"))
  (label "OLED_SCL" (at 80.01 105.08 0) (effects (font (size 1.27 1.27))) (uuid "l5"))
  (label "OLED_SDA" (at 80.01 102.54 0) (effects (font (size 1.27 1.27))) (uuid "l6"))
  (label "OLED_SCL" (at 137.16 117.54 0) (effects (font (size 1.27 1.27))) (uuid "l7"))
  (label "OLED_SDA" (at 137.16 115 0) (effects (font (size 1.27 1.27))) (uuid "l8"))
  (sheet_instances (path "/" (page "1")))
)`
}

func TestKiCadImportMCUAndBlocks(t *testing.T) {
	files := []ImportInput{{Path: "demo/demo.kicad_sch", Data: []byte(kicadTestSchematic())}}
	if kind := detectEDAProjectKind(files); kind != "kicad" {
		t.Fatalf("detectEDAProjectKind = %q, want kicad", kind)
	}
	doc, err := extractEDAFromFiles("demo", files)
	if err != nil {
		t.Fatalf("extractEDAFromFiles: %v", err)
	}
	if doc.MCURef != "U1" || !strings.HasPrefix(doc.MCUChip, "STM32F103C8") {
		t.Fatalf("MCU = %q / %q, want U1 / STM32F103C8*", doc.MCURef, doc.MCUChip)
	}
	if len(doc.Components) != 3 {
		t.Fatalf("components = %d, want 3 (DNP R1 skipped): %+v", len(doc.Components), doc.Components)
	}
	for _, c := range doc.Components {
		if c.Ref == "R1" {
			t.Fatal("DNP R1 should be skipped")
		}
	}
	notes := strings.Join(doc.Notes, "\n")
	if !strings.Contains(notes, "已跳过标记为 DNP 的器件 R1") {
		t.Fatalf("missing DNP note: %s", notes)
	}
	proj, report, err := ImportEDAProjectFromFiles("demo", files)
	if err != nil {
		t.Fatalf("ImportEDAProjectFromFiles: %v", err)
	}
	if proj.Chip != "STM32F103C8T6" || proj.ImportedFrom != "KiCad工程" {
		t.Fatalf("project chip/importedFrom = %q / %q", proj.Chip, proj.ImportedFrom)
	}
	if report == nil || report.Mode != "KiCad工程" {
		t.Fatalf("report = %+v, want KiCad工程", report)
	}
	main := proj.Main()
	if main == nil || len(main.Blocks) == 0 {
		t.Fatal("no generated blocks")
	}
	foundDHT, foundUART, foundOLED := false, false, false
	for _, b := range main.Blocks {
		t.Logf("block %s %q params=%v", b.Type, b.Label, b.Params)
		switch b.Type {
		case "component.init":
			if b.Params["component"] == "dht" && b.Params["pin"] == "PA0" && b.Params["model"] == "DHT11" {
				foundDHT = true
			}
		case "uart.init":
			if b.Params["instance"] == "USART1" && b.Params["tx"] == "PA9" && b.Params["rx"] == "PA10" {
				foundUART = true
			}
		case "oled.init":
			if b.Params["scl"] == "PB6" && b.Params["sda"] == "PB7" {
				foundOLED = true
			}
		}
	}
	if !foundDHT || !foundUART || !foundOLED {
		t.Errorf("missing generated init: dht=%v uart=%v oled=%v", foundDHT, foundUART, foundOLED)
	}
	for _, issue := range ValidateProject(proj) {
		if issue.Severity == "error" {
			t.Errorf("validation error: %s", issue.Message)
		}
	}
	// U2 的 DHT11 DATA 与 U1 PA0 通过同名标签连接，应出现在同一网络。
	foundNet := false
	for _, n := range doc.Nets {
		if n.Name == "DHT11" && strings.Contains(strings.Join(n.Pins, " "), "U1.10") && strings.Contains(strings.Join(n.Pins, " "), "U2.1") {
			foundNet = true
		}
	}
	if !foundNet {
		t.Errorf("DHT11 net missing U1.10/U2.1: %+v", doc.Nets)
	}
}

func TestKiCadTransformMatchesKiCadMatrix(t *testing.T) {
	cases := []struct {
		name   string
		px, py float64
		rot    float64
		mirror string
		wx, wy float64
	}{
		{"identity", 3.81, 0, 0, "", 3.81, 0},
		{"rot90-right-up", 3.81, 0, 90, "", 0, -3.81},
		{"rot180", 3.81, 2.54, 180, "", -3.81, -2.54},
		{"rot270", 3.81, 0, 270, "", 0, 3.81},
		{"mirror-x-flip-y", 0, 5.08, 0, "x", 0, -5.08},
		{"mirror-y-flip-x", 5.08, 0, 0, "y", -5.08, 0},
		{"rot90-mirror-x", 3.81, 0, 90, "x", 0, 3.81},
	}
	for _, tc := range cases {
		x, y := kicadTransformPin(tc.px, tc.py, 0, 0, tc.rot, tc.mirror)
		if math.Abs(x-tc.wx) > 0.001 || math.Abs(y-tc.wy) > 0.001 {
			t.Errorf("%s: got (%.2f,%.2f), want (%.2f,%.2f)", tc.name, x, y, tc.wx, tc.wy)
		}
	}
}

func TestEDAImportLegacyAndDispatch(t *testing.T) {
	if kind := detectEDAProjectKind([]ImportInput{{Path: "demo.eprj3"}}); kind != "jlc" {
		t.Fatalf("eprj3 kind = %q, want jlc", kind)
	}
	if kind := detectEDAProjectKind([]ImportInput{{Path: "old.sch"}}); kind != "kicad" {
		t.Fatalf("legacy .sch kind = %q, want kicad for conversion hint", kind)
	}
	_, _, err := ImportEDAProjectFromFiles("old", []ImportInput{{Path: "old.sch", Data: []byte("EESchema Schematic File Version 4")}})
	if err == nil || !strings.Contains(err.Error(), "旧版 .sch") {
		t.Fatalf("legacy .sch error = %v", err)
	}
	if _, _, err := ImportEDAProjectFromFiles("none", []ImportInput{{Path: "readme.txt", Data: []byte("hi")}}); err == nil {
		t.Fatal("expected unrecognized EDA error")
	}
}
