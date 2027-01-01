package app

import (
	"strings"
	"testing"
)

// TestGapPartsInterfaceQuality guards the real gap_parts entries (batch1 7500 +
// batch2 9000 + batch3 12060 + batch4 10049) against raw LCSC spec blobs
// ("Interface=SPI", "Output Type=CMOS") leaking into the interface field and
// against empty/"-"/"--" placeholders in vendor, package or keyParams. Non-bus
// parts carry an explicit non-bus label; records that did not state a host bus
// stay marked "待核实" instead of guessing I2C/UART.
func TestGapPartsInterfaceQuality(t *testing.T) {
	parts := ListParts()
	const wantTotal = 7500 + 9000 + 12060 + 10049 // 38609
	if len(parts) != wantTotal {
		t.Fatalf("gap parts = %d, want %d (batch1 7500 + batch2 9000 + batch3 12060 + batch4 10049)", len(parts), wantTotal)
	}
	nonBus := map[string]bool{
		"物理连接器": true, "GPIO": true, "PWM": true, "模拟": true, "PWM/模拟": true,
		"GPIO/PWM": true, "无源": true, "ADC": true, "DAC": true,
		"无总线（分立功率）": true, "无总线（保护）": true, "无总线（滤波磁性）": true,
		"无总线（射频）": true, "无总线（光电）": true, "无总线（时钟）": true,
		"无总线（隔离）": true, "无总线（电源）": true, "无总线（电源复位）": true,
		"待核实（原始记录未标注接口）": true, "自定义串行": true,
	}
	busTokens := map[string]bool{
		"SPI": true, "I2C": true, "UART": true, "RS485": true, "RS422": true,
		"RS232": true, "CAN": true, "USB": true, "I2S": true, "1-Wire": true,
		"SDIO": true, "Ethernet": true, "PCIe": true, "MIPI": true, "LVDS": true,
		"Parallel": true, "ADC": true, "DAC": true, "PWM": true, "GPIO": true,
		"JTAG": true, "SWD": true, "RF": true, "RSD": true, "模拟": true,
		// TI BQ 系列电量计/监测芯片（如 BQ27542/BQ76952）的 HDQ 单总线协议，来自原厂规格字段（"I2C/HDQ"）。
		"HDQ": true,
		// v3 规格字段中的单总线传感器原始接口写法：DHT11 用 GPIO 位操作的单线协议。
		"GPIO (1-Wire single bus)": true,
	}
	bad := 0
	report := func(p PartSpec, field, val string) {
		if bad < 20 {
			t.Errorf("%s (%s): %s=%q", p.Name, p.Domain, field, val)
		}
		bad++
	}
	for _, p := range parts {
		v := strings.TrimSpace(p.Interface)
		if v == "" || v == "-" || v == "--" {
			report(p, "interface", p.Interface)
		} else if strings.ContainsAny(v, "=:") || strings.HasPrefix(v, "Output") {
			report(p, "interface-raw-spec", p.Interface)
		} else if !nonBus[v] {
			for _, tok := range strings.Split(v, "/") {
				if !busTokens[tok] {
					report(p, "interface-token", p.Interface)
					break
				}
			}
		}
		for field, val := range map[string]string{
			"vendor": p.Vendor, "package": p.Package, "keyParams": p.KeyParams,
		} {
			trimmed := strings.TrimSpace(val)
			if trimmed == "" || trimmed == "-" || trimmed == "--" {
				report(p, field, val)
			}
		}
	}
	if bad > 0 {
		t.Fatalf("gap_parts field quality: %d defect(s)", bad)
	}
	// Spot-check the most frequent legacy blobs are gone from the loaded data.
	for _, p := range parts {
		if p.Name == "ATSHA204A-SSHDA-T" && p.Interface != "I2C/UART" {
			t.Fatalf("ATSHA204A interface = %q, want I2C/UART", p.Interface)
		}
		if p.Name == "TAJA106K016RNJ" && p.Vendor == "--" {
			t.Fatalf("TAJA106K016RNJ vendor placeholder not normalized: %q", p.Vendor)
		}
		// Batch-2 LCSC output-type specs must not leak through as host buses.
		if p.Name == "PN8366SSC-R1M" && p.Interface != "无总线（电源）" {
			t.Fatalf("PN8366SSC-R1M interface = %q, want 无总线（电源）", p.Interface)
		}
		if p.Name == "TAJE108M006RNJ" && strings.HasPrefix(strings.TrimSpace(p.Vendor), "-") {
			t.Fatalf("TAJE108M006RNJ vendor placeholder not normalized: %q", p.Vendor)
		}
	}
}
