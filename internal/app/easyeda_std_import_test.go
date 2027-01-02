//go:build !js || import_worker

package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func easyedaStdTestPin(number, name string, x, y float64) string {
	f := make([]string, 15)
	f[0] = "P"
	f[1] = "show"
	f[2] = "0"
	f[3] = number
	f[4] = fmt.Sprintf("%g", x)
	f[5] = fmt.Sprintf("%g", y)
	f[6] = "180"
	f[7] = "ggePin" + number
	f[8] = fmt.Sprintf("0^^%g", x)
	f[9] = fmt.Sprintf("0^^%g^^M 0 0", y)
	f[14] = name
	return strings.Join(f, "~")
}

func easyedaStdTestLib(ref, value, pkg string, x, y float64, pins []string) string {
	attrs := strings.Join([]string{
		"package", pkg,
		"spicePre", ref,
		"spiceSymbolName", value,
		"BOM_Manufacturer Part", value,
		"nameAlias", value,
	}, "`")
	parts := []string{
		fmt.Sprintf("LIB~%g~%g~%s~0~ggeLib~sym~dev~0", x, y, attrs),
		fmt.Sprintf("T~P~10~10~0~#000080~Arial~0~0~0~0~0~0~comment~%s~0~start~ggeP~0~", ref),
		fmt.Sprintf("T~N~10~20~0~#000080~Arial~0~0~0~0~0~0~comment~%s~0~start~ggeN~0~", value),
	}
	parts = append(parts, pins...)
	return strings.Join(parts, "#@$")
}

func easyedaStdTestWire(x1, y1, x2, y2 float64) string {
	return fmt.Sprintf("W~%g %g %g %g~#008800~1~0~none~ggeW~0", x1, y1, x2, y2)
}

func easyedaStdTestLabel(name string, x, y float64) string {
	return fmt.Sprintf("F~part_netLabel_netPort~%g~%g~0~ggeF~~0^^%g~%g^^%s~#0000FF~0~0~12~start~1~Arial~8pt~flag_gge55^^PL~0 0 0 0", x, y, x, y, name)
}

func easyedaStdTestShape() []string {
	mcuPins := []string{
		easyedaStdTestPin("10", "PA9", 100, 100),
		easyedaStdTestPin("11", "PA10", 100, 110),
		easyedaStdTestPin("42", "PB6", 100, 120),
		easyedaStdTestPin("43", "PB7", 100, 130),
	}
	dhtPins := []string{
		easyedaStdTestPin("1", "VCC", 200, 110),
		easyedaStdTestPin("2", "DATA", 200, 100),
		easyedaStdTestPin("2", "DATA", 200, 100),
		easyedaStdTestPin("4", "GND", 200, 120),
	}
	oledPins := []string{
		easyedaStdTestPin("1", "GND", 300, 120),
		easyedaStdTestPin("2", "VCC", 300, 130),
		easyedaStdTestPin("3", "SCL", 300, 100),
		easyedaStdTestPin("4", "SDA", 300, 110),
	}
	// 去重 DHT 重复脚位仅用于避免误加；真实器件一个脚只出现一次。
	dhtPins = append(dhtPins[:2], dhtPins[3])
	shape := []string{
		"CA~1000~1000~0~none~gge0~",
		easyedaStdTestLib("U1", "STM32F103C8T6", "LQFP48", 100, 90, mcuPins),
		easyedaStdTestLib("U2", "DHT11", "DHT11", 200, 90, dhtPins),
		easyedaStdTestLib("U3", "OLED-SSD1306", "OLED_0.96", 300, 90, oledPins),
		// 图框（无电气引脚）应被忽略。
		easyedaStdTestLib("A", "A", "NONE", 0, 0, nil),
		// DHT11 DATA <-> MCU PA9 直连导线。
		easyedaStdTestWire(100, 100, 200, 100),
		// SCL 网络：MCU PB6 到网络标签 SCL，OLED SCL 到同名网络标签 SCL。
		easyedaStdTestWire(100, 120, 150, 120),
		easyedaStdTestLabel("SCL", 150, 120),
		easyedaStdTestWire(250, 100, 300, 100),
		easyedaStdTestLabel("SCL", 250, 100),
		// SDA 网络：MCU PB7 到网络标签 SDA，OLED SDA 到同名网络标签 SDA。
		easyedaStdTestWire(100, 130, 150, 130),
		easyedaStdTestLabel("SDA", 150, 130),
		easyedaStdTestWire(250, 110, 300, 110),
		easyedaStdTestLabel("SDA", 250, 110),
	}
	return shape
}

func easyedaStdTestProjectJSON(t *testing.T) []byte {
	t.Helper()
	dataStr, err := json.Marshal(map[string]any{
		"head":   map[string]any{"docType": "1", "title": "充电预警主板"},
		"canvas": "CA~1000~1000~0~none~gge0~",
		"shape":  easyedaStdTestShape(),
	})
	if err != nil {
		t.Fatal(err)
	}
	project, err := json.Marshal(map[string]any{
		"editorVersion": "6.4.25",
		"docType":       "5",
		"title":         "充电区热失控预警",
		"schematics": []map[string]any{
			{"docType": "1", "title": "充电预警主板", "dataStr": json.RawMessage(dataStr)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return project
}

func findStdComponent(t *testing.T, doc *JLCEDAProject, ref string) JLCEDAComponent {
	t.Helper()
	for _, c := range doc.Components {
		if c.Ref == ref {
			return c
		}
	}
	t.Fatalf("component %s not found in %+v", ref, doc.Components)
	return JLCEDAComponent{}
}

func findStdPin(c JLCEDAComponent, name string) (JLCEDAPin, bool) {
	for _, p := range c.Pins {
		if strings.EqualFold(strings.TrimSpace(p.Name), name) {
			return p, true
		}
	}
	return JLCEDAPin{}, false
}

func TestEasyEDAStandardJSONParseAndBuild(t *testing.T) {
	files := []ImportInput{{Path: "charge/SCH_charge_board.json", Data: easyedaStdTestProjectJSON(t)}}
	if got := detectEDAProjectKind(files); got != "jlc" {
		t.Fatalf("detectEDAProjectKind = %q, want jlc", got)
	}
	doc, err := extractEDAFromFiles("充电区热失控预警", files)
	if err != nil {
		t.Fatalf("extractEDAFromFiles: %v", err)
	}
	if doc.Format != "easyeda-std" || doc.Sheets != 1 {
		t.Fatalf("format/sheets = %q / %d, want easyeda-std / 1", doc.Format, doc.Sheets)
	}
	if doc.MCURef != "U1" || doc.MCUChip != "STM32F103C8T6" {
		t.Fatalf("MCU = %q / %q, want U1 / STM32F103C8T6", doc.MCURef, doc.MCUChip)
	}
	if len(doc.Components) != 3 {
		t.Fatalf("components = %d (%+v), want 3 (frame LIB must be skipped)", len(doc.Components), doc.Components)
	}
	u1 := findStdComponent(t, doc, "U1")
	u2 := findStdComponent(t, doc, "U2")
	u3 := findStdComponent(t, doc, "U3")
	if len(u1.Pins) != 4 {
		t.Fatalf("U1 pins = %d, want 4", len(u1.Pins))
	}
	dhtData, ok := findStdPin(u2, "DATA")
	if !ok || dhtData.Net == "" {
		t.Fatalf("DHT11 DATA pin net = %q, want connected wire net", dhtData.Net)
	}
	pa9, _ := findStdPin(u1, "PA9")
	if pa9.Net != dhtData.Net || !strings.HasPrefix(dhtData.Net, "N$") {
		t.Fatalf("DHT11 wire net mismatch: PA9=%q DATA=%q", pa9.Net, dhtData.Net)
	}
	oledSCL, _ := findStdPin(u3, "SCL")
	oledSDA, _ := findStdPin(u3, "SDA")
	pb6, _ := findStdPin(u1, "PB6")
	pb7, _ := findStdPin(u1, "PB7")
	if oledSCL.Net != "SCL" || pb6.Net != "SCL" || oledSDA.Net != "SDA" || pb7.Net != "SDA" {
		t.Fatalf("I2C nets: OLED SCL=%q SDA=%q, MCU PB6=%q PB7=%q", oledSCL.Net, oledSDA.Net, pb6.Net, pb7.Net)
	}
	foundSCLNet, foundSDANet := false, false
	for _, n := range doc.Nets {
		joined := strings.Join(n.Pins, " ")
		if n.Name == "SCL" && strings.Contains(joined, "U1.42") && strings.Contains(joined, "U3.3") {
			foundSCLNet = true
		}
		if n.Name == "SDA" && strings.Contains(joined, "U1.43") && strings.Contains(joined, "U3.4") {
			foundSDANet = true
		}
	}
	if !foundSCLNet || !foundSDANet {
		t.Fatalf("SCL/SDA nets missing pins: %+v", doc.Nets)
	}

	proj, report, err := ImportEDAProjectFromFiles("充电区热失控预警", files)
	if err != nil {
		t.Fatalf("ImportEDAProjectFromFiles: %v", err)
	}
	if proj.Chip != "STM32F103C8T6" || proj.ImportedFrom != "嘉立创EDA工程" {
		t.Fatalf("project chip/importedFrom = %q / %q", proj.Chip, proj.ImportedFrom)
	}
	if report == nil || report.Mode != "嘉立创EDA工程" {
		t.Fatalf("report = %+v", report)
	}
	main := proj.Main()
	if main == nil || len(main.Blocks) == 0 {
		t.Fatal("no generated blocks")
	}
	foundDHT, foundOLED, foundI2C, foundDebugUART := false, false, false, false
	for _, b := range main.Blocks {
		switch b.Type {
		case "component.init":
			if b.Params["component"] == "dht" && b.Params["pin"] == "PA9" && b.Params["model"] == "DHT11" {
				foundDHT = true
			}
		case "oled.init":
			if b.Params["scl"] == "PB6" && b.Params["sda"] == "PB7" && b.Params["bus"] == "I2C1" {
				foundOLED = true
			}
		case "i2c.init":
			if b.Params["instance"] == "I2C1" && b.Params["scl"] == "PB6" && b.Params["sda"] == "PB7" {
				foundI2C = true
			}
		case "uart.init":
			// PA9 已被 DHT11 占用，不能再自动补一个 PA9/PA10 调试串口制造引脚冲突。
			if b.Params["tx"] == "PA9" || b.Params["rx"] == "PA9" {
				foundDebugUART = true
			}
		}
	}
	if !foundDHT || !foundOLED || !foundI2C || foundDebugUART {
		t.Fatalf("missing/invalid generated init blocks: dht=%v oled=%v i2c=%v debugUART=%v blocks=%+v", foundDHT, foundOLED, foundI2C, foundDebugUART, main.Blocks)
	}
	for _, issue := range ValidateProject(proj) {
		if issue.Severity == "error" {
			t.Errorf("generated project validation error: %s", issue.Message)
		}
	}
}

func TestEasyEDAStandardSinglePageAndPlainJSON(t *testing.T) {
	single, err := json.Marshal(map[string]any{
		"editorVersion": "6.5.0",
		"docType":       "1",
		"title":         "单页原理图",
		"head":          map[string]any{"docType": "1", "title": "单页原理图"},
		"canvas":        "CA~1000~1000~0~none~gge0~",
		"shape": []string{
			easyedaStdTestLib("U1", "STM32F103C8T6", "LQFP48", 100, 90, []string{
				easyedaStdTestPin("10", "PA9", 100, 100),
				easyedaStdTestPin("11", "PA10", 100, 110),
			}),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte(`{"name":"not-eda","dependencies":{"x":"1.0.0"}}`)
	if got := detectEDAProjectKind([]ImportInput{{Path: "package.json", Data: plain}}); got != "" {
		t.Fatalf("plain package.json detected as %q", got)
	}
	files := []ImportInput{
		{Path: "single/SCH_Single.json", Data: single},
		{Path: "single/package.json", Data: plain},
	}
	doc, err := extractEDAFromFiles("单页", files)
	if err != nil {
		t.Fatalf("extract single page: %v", err)
	}
	if doc.Format != "easyeda-std" || doc.Sheets != 1 || doc.MCURef != "U1" {
		t.Fatalf("single doc = %+v", doc)
	}
	if len(doc.Components) != 1 || len(doc.Components[0].Pins) != 2 {
		t.Fatalf("single components = %+v", doc.Components)
	}
}
