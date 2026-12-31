package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildPinoutTestProject(t *testing.T) *Project {
	t.Helper()
	p := NewProject("水质测试盒", "STM32F103C8T6")
	r := p.Main()
	oled := p.AddBlock(r, "oled.init", 0, 0)
	oled.Label = "OLED 显示屏"
	oled.Params["interface"] = "I2C"
	oled.Params["scl"] = "PB6"
	oled.Params["sda"] = "PB7"

	ds := p.AddBlock(r, "component.init", 0, 80)
	ds.Label = "DS18B20 水温"
	ds.Params["component"] = "ds18b20"
	ds.Params["instance"] = "ds1"
	ds.Params["model"] = "DS18B20"
	ds.Params["pin"] = "PB1"
	ds.Params["bus"] = "GPIO"
	ds.Params["address"] = "-"

	uart := p.AddBlock(r, "uart.init", 0, 160)
	uart.Label = "调试串口"
	uart.Params["instance"] = "USART1"
	uart.Params["tx"] = "PA9"
	uart.Params["rx"] = "PA10"

	g1 := p.AddBlock(r, "gpio.init", 0, 240)
	g1.Label = "按键输入"
	g1.Params["pin"] = "PA1"
	g1.Params["mode"] = "上拉输入"

	g2 := p.AddBlock(r, "gpio.init", 0, 320)
	g2.Label = "状态灯"
	g2.Params["pin"] = "PA0"
	g2.Params["mode"] = "推挽输出"

	// Deliberately conflict with the OLED SCL pin PB6.
	ds2 := p.AddBlock(r, "component.init", 0, 400)
	ds2.Label = "第二路 DS18B20"
	ds2.Params["component"] = "ds18b20"
	ds2.Params["instance"] = "ds2"
	ds2.Params["model"] = "DS18B20"
	ds2.Params["pin"] = "PB6"
	ds2.Params["bus"] = "GPIO"
	ds2.Params["address"] = "-"
	return p
}

func TestBuildPinoutReportIncludesOLEDAndDetectsConflict(t *testing.T) {
	p := buildPinoutTestProject(t)
	report := BuildPinoutReport(p)
	if report.ProjectName != "水质测试盒" || report.Chip != "STM32F103C8T6" {
		t.Fatalf("unexpected report header: %+v", report)
	}
	if report.UsedPinCount != 7 {
		t.Fatalf("used pins = %d, want 7 (rows=%+v)", report.UsedPinCount, report.Rows)
	}
	if report.TotalPinCount == 0 {
		t.Fatal("expected chip total pin count")
	}
	if report.ConflictCount != 1 {
		t.Fatalf("conflict count = %d, want 1", report.ConflictCount)
	}
	seen := map[string]PinoutRow{}
	for _, row := range report.Rows {
		seen[row.Pin] = row
	}
	for _, pin := range []string{"PA0", "PA1", "PA9", "PA10", "PB1", "PB6", "PB7"} {
		if _, ok := seen[pin]; !ok {
			t.Errorf("missing pin row %s", pin)
		}
	}
	if row := seen["PB7"]; row.Category != "i2c" || !strings.Contains(row.Purpose, "OLED 显示屏") {
		t.Errorf("PB7 should be OLED I2C SDA, got %+v", row)
	}
	if row := seen["PA9"]; row.Category != "uart" || len(row.Signals) == 0 || !strings.Contains(strings.Join(row.Signals, ","), "TX") {
		t.Errorf("PA9 should be UART TX, got %+v", row)
	}
	if !seen["PB6"].Conflict {
		t.Errorf("PB6 should be marked conflict, got %+v", seen["PB6"])
	}
	if seen["PB1"].Conflict {
		t.Errorf("PB1 should not be marked conflict: %+v", seen["PB1"])
	}
	// Ensure natural pin order is used.
	orderIdx := map[string]int{}
	for i, row := range report.Rows {
		orderIdx[row.Pin] = i
	}
	if !(orderIdx["PA9"] < orderIdx["PA10"] && orderIdx["PA10"] < orderIdx["PB1"]) {
		t.Errorf("unexpected pin ordering: %+v", report.Rows)
	}
	// ValidateProject should also now see the OLED pin conflict.
	conflictFound := false
	for _, issue := range ValidateProject(p) {
		if issue.Severity == "error" && strings.HasPrefix(issue.Message, "引脚 PB6 冲突") {
			conflictFound = true
		}
	}
	if !conflictFound {
		t.Errorf("ValidateProject did not report PB6 OLED conflict: %+v", ValidateProject(p))
	}
}

func TestFormatPinoutMarkdownAndCSV(t *testing.T) {
	p := buildPinoutTestProject(t)
	report := BuildPinoutReport(p)
	md := FormatPinoutMarkdown(report)
	for _, want := range []string{
		"# 水质测试盒 · 接线清单",
		"已用引脚：7 /",
		"引脚冲突：1（请先打开引脚图修复冲突）",
		"| 引脚 | 用途 | 信号/角色 | 类型 | 子程序 | 状态 |",
		"| PB6 |",
		"⚠ 冲突",
		"OLED 显示屏",
		"UART TX",
		"主程序",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q\n%s", want, md)
		}
	}
	csvText := FormatPinoutCSV(report)
	if !strings.HasPrefix(csvText, "\xEF\xBB\xBF") {
		t.Error("CSV should start with UTF-8 BOM for Excel")
	}
	for _, want := range []string{"引脚,用途,信号/角色,类型,子程序,状态,关联积木", "PB6", "冲突", "OLED 显示屏"} {
		if !strings.Contains(csvText, want) {
			t.Errorf("CSV missing %q\n%s", want, csvText)
		}
	}
}

func TestCLIPinoutMarkdownCSVAndJSON(t *testing.T) {
	p := buildPinoutTestProject(t)
	raw, err := EncodeProjectFile(p)
	if err != nil {
		t.Fatalf("encode project: %v", err)
	}
	dir := t.TempDir()
	projPath := filepath.Join(dir, "wiring.tilemcu")
	if err := os.WriteFile(projPath, raw, 0644); err != nil {
		t.Fatalf("write project: %v", err)
	}

	var out, errBuf bytes.Buffer
	if code := runCLIWithIO([]string{"pinout", projPath}, &out, &errBuf); code != 0 {
		t.Fatalf("pinout md exit=%d stderr=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "# 水质测试盒 · 接线清单") || !strings.Contains(out.String(), "⚠ 冲突") {
		t.Errorf("pinout md stdout unexpected:\n%s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := runCLIWithIO([]string{"pinout", projPath, "--json"}, &out, &errBuf); code != 0 {
		t.Fatalf("pinout json exit=%d stderr=%s", code, errBuf.String())
	}
	var report PinoutReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("pinout json invalid: %v\n%s", err, out.String())
	}
	if report.UsedPinCount != 7 || report.ConflictCount != 1 {
		t.Errorf("json report unexpected: %+v", report)
	}

	csvPath := filepath.Join(dir, "wiring.csv")
	out.Reset()
	errBuf.Reset()
	if code := runCLIWithIO([]string{"pinout", projPath, "-o", csvPath}, &out, &errBuf); code != 0 {
		t.Fatalf("pinout csv exit=%d stderr=%s", code, errBuf.String())
	}
	data, err := os.ReadFile(csvPath)
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	if !bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) || !bytes.Contains(data, []byte("PB6")) {
		t.Errorf("unexpected csv output: %q", string(data))
	}

	mdPath := filepath.Join(dir, "PINOUT.md")
	out.Reset()
	errBuf.Reset()
	if code := runCLIWithIO([]string{"pinout", projPath, "-o", mdPath}, &out, &errBuf); code != 0 {
		t.Fatalf("pinout md file exit=%d stderr=%s", code, errBuf.String())
	}
	mdData, err := os.ReadFile(mdPath)
	if err != nil || !strings.Contains(string(mdData), "# 水质测试盒 · 接线清单") {
		t.Errorf("md file not written correctly: err=%v data=%q", err, string(mdData))
	}
}
