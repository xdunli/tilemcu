package app

import (
	"strings"
	"testing"
)

func reviewTestProject(chip string) (*Project, *Routine) {
	p := NewProject("review-test", chip)
	return p, p.Main()
}

func hasFinding(report *HardwareReviewReport, ruleID string) bool {
	if report == nil {
		return false
	}
	for _, f := range report.Findings {
		if f.RuleID == ruleID {
			return true
		}
	}
	return false
}

func TestHardwareReviewFlags5VADCSensor(t *testing.T) {
	p, r := reviewTestProject("STM32F103C8T6")
	b := p.AddBlock(r, "component.init", 0, 0)
	b.Params["component"] = "mq_gas"
	b.Params["model"] = "MQ-7"
	b.Params["bus"] = "ADC1"
	b.Params["pin"] = "PA0"
	report := BuildHardwareReview(p, DefaultHardwareReviewOptions())
	if !hasFinding(report, "adc.5v-analog-input") {
		t.Fatalf("expected 5V ADC finding, got %+v", report.Findings)
	}
	if report.Summary.Score >= 100 {
		t.Fatalf("expected score deduction, got %d", report.Summary.Score)
	}
	md := RenderHardwareReviewMarkdown(report)
	if !strings.Contains(md, "5V") || !strings.Contains(md, "PA0") {
		t.Fatalf("markdown report missing evidence: %s", md)
	}
}

func TestHardwareReviewFlagsUltrasonicEcho(t *testing.T) {
	p, r := reviewTestProject("STM32F103C8T6")
	b := p.AddBlock(r, "component.init", 0, 0)
	b.Params["component"] = "ultrasonic"
	b.Params["model"] = "HC-SR04"
	b.Params["pin"] = "PA0"
	b.Params["pin2"] = "PA1"
	report := BuildHardwareReview(p, DefaultHardwareReviewOptions())
	if !hasFinding(report, "io.5v-echo-input") {
		t.Fatalf("expected HC-SR04 echo finding, got %+v", report.Findings)
	}
}

func TestHardwareReviewAutoFixesSystemPinToSafePin(t *testing.T) {
	p, r := reviewTestProject("STM32F103C8T6")
	b := p.AddBlock(r, "gpio.init", 0, 0)
	b.Params["pin"] = "PA13"
	report := BuildHardwareReview(p, DefaultHardwareReviewOptions())
	if !hasFinding(report, "pin.constraint.system") {
		t.Fatalf("expected system pin finding, got %+v", report.Findings)
	}
	if report.Summary.AutoFixable == 0 {
		t.Fatalf("expected auto-fixable finding")
	}
	res := ApplyHardwareReviewFixes(p)
	if !res.Changed || res.AppliedN == 0 {
		t.Fatalf("expected applied fix, got %+v", res)
	}
	if hasFinding(res.Report, "pin.constraint.system") {
		t.Fatalf("system pin should be moved after fix: %+v", res.Report.Findings)
	}
	if strings.EqualFold(strings.TrimSpace(b.Params["pin"]), "PA13") {
		t.Fatalf("pin was not moved")
	}
}

func TestHardwareReviewAutoFixesConflictAndSPICS(t *testing.T) {
	p, r := reviewTestProject("STM32F103C8T6")
	g1 := p.AddBlock(r, "gpio.init", 0, 0)
	g1.Params["pin"] = "PA5"
	g2 := p.AddBlock(r, "gpio.init", 0, 80)
	g2.Params["pin"] = "PA5"
	spi1 := p.AddBlock(r, "spi.init", 0, 160)
	spi1.Params["bus"] = "SPI1"
	spi1.Params["sck"] = "PA5"
	spi1.Params["mosi"] = "PA7"
	spi1.Params["miso"] = "PA6"
	spi1.Params["cs"] = "PA4"
	report := BuildHardwareReview(p, DefaultHardwareReviewOptions())
	if !hasFinding(report, "pin.conflict") {
		t.Fatalf("expected pin conflict, got %+v", report.Findings)
	}
	res := ApplyHardwareReviewFixes(p)
	if res.Report.Summary.Errors > 0 {
		t.Fatalf("expected errors cleared, got %+v findings=%+v", res.Report.Summary, res.Report.Findings)
	}
}

func TestHardwareReviewFlagsI2CAddressConflict(t *testing.T) {
	p, r := reviewTestProject("STM32F103C8T6")
	for i := 0; i < 2; i++ {
		b := p.AddBlock(r, "component.init", float32(i*200), 0)
		b.Params["component"] = "oled"
		b.Params["model"] = "SSD1306"
		b.Params["bus"] = "I2C1"
		b.Params["scl"] = "PB6"
		b.Params["sda"] = "PB7"
		b.Params["address"] = "0x3C"
	}
	report := BuildHardwareReview(p, DefaultHardwareReviewOptions())
	if !hasFinding(report, "i2c.address-conflict") {
		t.Fatalf("expected I2C address conflict, got %+v", report.Findings)
	}
}

func TestHardwareReviewFlagsSPIChipSelectConflict(t *testing.T) {
	p, r := reviewTestProject("STM32F103C8T6")
	for i := 0; i < 2; i++ {
		b := p.AddBlock(r, "oled.init", float32(i*200), 0)
		b.Params["interface"] = "SPI"
		b.Params["bus"] = "SPI1"
		b.Params["sck"] = "PA5"
		b.Params["mosi"] = "PA7"
		b.Params["miso"] = "PA6"
		b.Params["cs"] = "PA4"
	}
	report := BuildHardwareReview(p, DefaultHardwareReviewOptions())
	if !hasFinding(report, "spi.cs-conflict") {
		t.Fatalf("expected SPI CS conflict, got %+v", report.Findings)
	}
}
