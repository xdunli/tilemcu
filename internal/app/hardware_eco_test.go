package app

import (
	"strings"
	"testing"
)

func TestHardwareECOPlanMigratesMissingPinsAndBus(t *testing.T) {
	p := NewProject("eco-test", "STM32F103C8T6")
	r := p.Main()
	g := p.AddBlock(r, "gpio.init", 0, 0)
	g.Params["pin"] = "PA5"
	uart := p.AddBlock(r, "uart.init", 0, 80)
	uart.Params["bus"] = "USART2"
	uart.Params["tx"] = "PA2"
	uart.Params["rx"] = "PA3"

	plan, next, err := PlanHardwareECO(p, "ESP32")
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Compatible {
		t.Fatalf("expected compatible plan: %s warnings=%v", plan.Summary, plan.Warnings)
	}
	if next.Chip != "ESP32" {
		t.Fatalf("chip not updated: %s", next.Chip)
	}
	if p.Chip != "STM32F103C8T6" {
		t.Fatalf("Plan must not mutate source project")
	}
	if len(plan.Changes) < 3 {
		t.Fatalf("expected chip/pin/bus changes, got %+v", plan.Changes)
	}
	ng := next.Main().Blocks[0]
	if ng.Params["pin"] == "PA5" {
		t.Fatalf("PA5 should be migrated")
	}
	if !ChipByName("ESP32").HasPin(ng.Params["pin"]) {
		t.Fatalf("migrated pin %q not present on ESP32", ng.Params["pin"])
	}
	nu := next.Main().Blocks[1]
	if nu.Params["bus"] != "UART1" {
		t.Fatalf("expected USART2 -> UART1 by index, got %q", nu.Params["bus"])
	}
	md := RenderHardwareECOMarkdown(plan)
	if !strings.Contains(md, "工程变更记录") || !strings.Contains(md, "PA5") {
		t.Fatalf("bad ECO markdown: %s", md)
	}
}

func TestHardwareECOApplyPreservesExistingTargetPins(t *testing.T) {
	p := NewProject("eco-keep", "STM32F103C8T6")
	r := p.Main()
	keep := p.AddBlock(r, "gpio.init", 0, 0)
	keep.Params["pin"] = "PA0"
	move := p.AddBlock(r, "gpio.init", 0, 80)
	move.Params["pin"] = "PB6"
	beforeCode := p.BusinessCode

	if _, err := ApplyHardwareECO(p, "STM32F030F4P6"); err != nil {
		t.Fatal(err)
	}
	if p.Chip != "STM32F030F4P6" {
		t.Fatalf("apply did not update chip")
	}
	if p.BusinessCode != beforeCode {
		t.Fatalf("business code should be preserved")
	}
	if !ChipByName("STM32F030F4P6").HasPin(p.Main().Blocks[0].Params["pin"]) || !ChipByName("STM32F030F4P6").HasPin(p.Main().Blocks[1].Params["pin"]) {
		t.Fatalf("pins not on target chip after apply")
	}
	if p.Main().Blocks[0].Params["pin"] != "PA0" {
		t.Fatalf("target-compatible pin PA0 should be preserved, got %q", p.Main().Blocks[0].Params["pin"])
	}
}

func TestHardwareECORejectsUnknownAndUnsupportedTargets(t *testing.T) {
	p := NewProject("eco-bad", "STM32F103C8T6")
	if _, _, err := PlanHardwareECO(p, "NOPE-XYZ"); err == nil {
		t.Fatalf("unknown chip should be rejected")
	}
	if _, _, err := PlanHardwareECO(p, p.Chip); err == nil {
		t.Fatalf("same chip should be rejected")
	}
}

func TestHardwareECOSuggestionsAndJSON(t *testing.T) {
	p := NewProject("eco-suggest", "STM32F103C8T6")
	list := SuggestHardwareECOTargets(p)
	if len(list) == 0 {
		t.Fatalf("expected suggestions")
	}
	plan, _, err := PlanHardwareECO(p, list[0].Name)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(HardwareECOJSON(plan), `"targetChip"`) {
		t.Fatalf("json missing targetChip")
	}
}
