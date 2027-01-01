package app

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGapAnalogSensorDefaults verifies that analog-output temperature sensors
// resolve to ADC1/PA0 while digital I2C temperature sensors resolve to I2C1.
func TestGapAnalogSensorDefaults(t *testing.T) {
	for _, m := range []string{"LM50CIM3X/NOPB", "MCP9700AT-E/LT", "TMP235A2DCKR", "TMP36GRTZ(UMW)", "LM35DZ/NOPB", "KTY82/110,215"} {
		d, ok := componentModelOverride(m)
		if !ok || d.bus != "ADC1" || d.pin != "PA0" {
			t.Errorf("%s defaults = %+v ok=%v, want ADC1/PA0", m, d, ok)
		}
	}
	for _, m := range []string{"TMP1075DGKR", "TMP112AIDRLR(UMW)", "TMP432BDGSR", "TMP75AIDR", "PCT2075DP,118"} {
		d, ok := componentModelOverride(m)
		if !ok || d.bus != "I2C1" || d.pin != "PB6" || d.pin2 != "PB7" {
			t.Errorf("%s defaults = %+v ok=%v, want I2C1/PB6/PB7", m, d, ok)
		}
	}
}

// TestGapLedgerAnalogInterfaceConsistency checks the delivered 20k ledger has
// no analog sensor row stuck on I2C/SPI mixed interface or I2C1/PB6/PB7.
func TestGapLedgerAnalogInterfaceConsistency(t *testing.T) {
	p := filepath.Join("..", "tilemcu-gap-catalog", "reports", "TileMCU_20000新增型号逐项状态清单.csv")
	f, err := os.Open(p)
	if err != nil {
		t.Skipf("ledger not present: %v", err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) < 20001 {
		t.Fatalf("ledger rows = %d, want >= 20001", len(rows))
	}
	hdr := rows[0]
	idx := func(name string) int {
		for i, h := range hdr {
			if h == name {
				return i
			}
		}
		t.Fatalf("missing column %s", name)
		return -1
	}
	iCat, iReason, iBasis, iModel := idx("分类/家族"), idx("未补齐/阻塞确切原因"), idx("官方资料/数据依据"), idx("型号")
	bad := 0
	for _, row := range rows[1:] {
		cat := row[iCat]
		analog := strings.Contains(cat, "光敏") || strings.Contains(cat, "NTC") || strings.Contains(cat, "线性霍尔") || strings.Contains(cat, "霍尔开关")
		if !analog {
			continue
		}
		if strings.Contains(row[iBasis], "接口=I2C/SPI") || strings.Contains(row[iBasis], "默认总线=I2C1") {
			bad++
			if bad <= 5 {
				t.Errorf("%s basis still I2C: %s", row[iModel], row[iBasis][:min(160, len(row[iBasis]))])
			}
		}
		if strings.Contains(row[iReason], "接口=I2C/SPI") {
			bad++
			if bad <= 5 {
				t.Errorf("%s reason still mixed: %s", row[iModel], row[iReason][:min(160, len(row[iReason]))])
			}
		}
	}
	if bad != 0 {
		t.Fatalf("analog rows with inconsistent I2C/mixed interface: %d", bad)
	}
}
