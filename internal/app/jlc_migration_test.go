//go:build !js

package app

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

var jlcMigrationDemo = testDataPath("jlc-eda/Demo")

func loadDemoPlan(t *testing.T) (*JLCEDAProject, *Project, *JLCHardwarePlan) {
	t.Helper()
	if _, err := os.Stat(jlcMigrationDemo); err != nil {
		t.Skip("Demo 示例工程不存在")
	}
	doc, proj, _, err := LoadJLCEDAProjectFromFolder(jlcMigrationDemo)
	if err != nil {
		t.Fatalf("load Demo: %v", err)
	}
	return doc, proj, BuildJLCHardwarePlan(doc, proj)
}

func TestJLCDemoHardwarePlan(t *testing.T) {
	_, _, plan := loadDemoPlan(t)
	if plan.SourceChip != "STM32F103C8T6" {
		t.Fatalf("chip=%q", plan.SourceChip)
	}
	if len(plan.Conflicts) != 0 {
		t.Fatalf("unexpected pin conflicts: %v", plan.Conflicts)
	}
	if len(plan.PinMux) < 12 {
		t.Fatalf("pinmux entries=%d, want >= 12", len(plan.PinMux))
	}
	if plan.Clocks.SYSCLKHz != 72000000 || plan.Clocks.APB1Hz != 36000000 || plan.Clocks.FlashWaitStates != 2 {
		t.Fatalf("clock plan=%+v", plan.Clocks)
	}
	wantPins := map[string]string{
		"PA2": "UART_TX", "PA3": "UART_RX", "PB6": "I2C_SCL", "PB7": "I2C_SDA",
		"PA0": "GPIO_IN", "PA1": "ADC_IN", "PA4": "ADC_IN", "PA5": "ADC_IN",
		"PA6": "ADC_IN", "PB0": "GPIO_IN", "PB9": "GPIO", "PB11": "GPIO",
		"PB12": "GPIO", "PA8": "GPIO_KEY", "PA11": "GPIO_KEY", "PA12": "GPIO_KEY", "PB1": "GPIO_KEY",
	}
	got := map[string]JLCPinMuxEntry{}
	for _, p := range plan.PinMux {
		got[p.Pin] = p
	}
	for pin, signal := range wantPins {
		e, ok := got[pin]
		if !ok {
			t.Errorf("missing pin %s", pin)
			continue
		}
		if e.Signal != signal {
			t.Errorf("pin %s signal=%q want %q", pin, e.Signal, signal)
		}
	}
	if got["PA2"].Peripheral != "USART2" || got["PB6"].Peripheral != "I2C1" || got["PA1"].Peripheral != "ADC1" {
		t.Fatalf("peripheral mapping wrong: PA2=%+v PB6=%+v PA1=%+v", got["PA2"], got["PB6"], got["PA1"])
	}
	irqs := map[string]bool{}
	for _, irq := range plan.IRQs {
		irqs[irq.IRQ] = true
	}
	for _, want := range []string{"USART1_IRQn", "USART2_IRQn", "I2C1_EV_IRQn", "I2C1_ER_IRQn", "ADC1_2_IRQn", "EXTI1_IRQn", "EXTI9_5_IRQn", "EXTI15_10_IRQn"} {
		if !irqs[want] {
			t.Errorf("missing IRQ %s in %v", want, irqs)
		}
	}
	if len(plan.DMAs) == 0 {
		t.Fatal("expected DMA allocation suggestions")
	}
	if len(plan.Tasks) == 0 || plan.Tasks[0].Name != "main" || plan.Tasks[0].PeriodMs != 1000 {
		t.Fatalf("tasks=%+v", plan.Tasks)
	}
	if len(plan.Drivers) < 8 {
		t.Fatalf("drivers=%v", plan.Drivers)
	}
	report := RenderJLCHardwareReport(plan, nil)
	for _, want := range []string{"## 2. 引脚复用配置", "## 3. 时钟树", "## 4. DMA 与中断分配", "## 5. RTOS 任务时序", "## 8. 跨平台换型分析", "回归清单"} {
		if !strings.Contains(report, want) {
			t.Errorf("report missing %q", want)
		}
	}
}

func TestJLCDemoMigrationTargets(t *testing.T) {
	_, _, plan := loadDemoPlan(t)

	gd := AnalyzeJLCHardwareMigration(plan, "GD32F103C8T6")
	if gd.Status != "patch-ready" {
		t.Fatalf("GD32 status=%s conflicts=%+v", gd.Status, gd.Conflicts)
	}
	if len(gd.Conflicts) != 0 {
		t.Fatalf("GD32 unexpected conflicts: %+v", gd.Conflicts)
	}
	if !strings.Contains(strings.Join(gd.Affected, "\n"), "时钟树") {
		t.Fatalf("GD32 affected missing clock tree: %v", gd.Affected)
	}
	if !strings.Contains(strings.Join(gd.Patches, "\n"), "GD32F103C8T6") {
		t.Fatalf("GD32 patches missing chip: %v", gd.Patches)
	}
	gdReport := RenderJLCHardwareReport(plan, gd)
	for _, want := range []string{"GD32F103C8T6", "### 8.2 冲突报告", "### 8.3 迁移补丁", "### 8.4 回归清单", "arm-none-eabi-gcc"} {
		if !strings.Contains(gdReport, want) {
			t.Errorf("GD32 report missing %q", want)
		}
	}

	ch := AnalyzeJLCHardwareMigration(plan, "CH32V303CBT6")
	if ch.Status != "review" {
		t.Fatalf("CH32 status=%s", ch.Status)
	}
	if len(ch.Conflicts) == 0 {
		t.Fatal("CH32 expected architecture warning")
	}
	if !strings.Contains(strings.Join(ch.Patches, "\n"), "riscv-none-embed-gcc") {
		t.Fatalf("CH32 patches missing RISC-V toolchain: %v", ch.Patches)
	}
	if !strings.Contains(strings.Join(ch.Checklist, "\n"), "CH32V303CBT6") && !strings.Contains(strings.Join(ch.Checklist, "\n"), "riscv-none-embed-gcc") {
		t.Fatalf("CH32 checklist missing target toolchain: %v", ch.Checklist)
	}

	f4 := AnalyzeJLCHardwareMigration(plan, "STM32F407VET6")
	if f4.Status != "blocked" {
		t.Fatalf("F407 status=%s", f4.Status)
	}
	if len(f4.Conflicts) == 0 || f4.Conflicts[0].Area != "封装/引脚映射" {
		t.Fatalf("F407 conflicts=%+v", f4.Conflicts)
	}

	unknown := AnalyzeJLCHardwareMigration(plan, "UNKNOWN_MCU_XYZ")
	if unknown.Status != "blocked" || unknown.TargetKnown {
		t.Fatalf("unknown status=%s known=%v", unknown.Status, unknown.TargetKnown)
	}
}

func TestJLCHardwarePlanDetectsPinConflictAndTasks(t *testing.T) {
	p := NewProject("conflict-demo", "STM32F103C8T6")
	main := p.Main()
	u := p.AddBlock(main, "uart.init", 0, 0)
	u.Params["instance"] = "USART2"
	u.Params["tx"] = "PA2"
	u.Params["rx"] = "PA3"
	o := p.AddBlock(main, "oled.init", 0, 80)
	o.Params["bus"] = "I2C1"
	o.Params["scl"] = "PA2"
	o.Params["sda"] = "PB7"
	p.BusinessCode = "void app_start(void){ xTaskCreate(sensor_task, \"sensor\", 256, NULL, 3, NULL); }"
	plan := BuildJLCHardwarePlan(nil, p)
	if len(plan.Conflicts) == 0 || !strings.Contains(plan.Conflicts[0], "PA2") {
		t.Fatalf("expected PA2 conflict, got %v", plan.Conflicts)
	}
	if len(plan.Tasks) != 1 || plan.Tasks[0].Name != "sensor" || plan.Tasks[0].Priority != 3 || plan.Tasks[0].StackWords != 256 {
		t.Fatalf("tasks=%+v", plan.Tasks)
	}
}

func TestCLIJLCAnalyzeDemo(t *testing.T) {
	if _, err := os.Stat(jlcMigrationDemo); err != nil {
		t.Skip("Demo 示例工程不存在")
	}
	var out, errBuf bytes.Buffer
	if code := cliRunJLC([]string{"analyze", jlcMigrationDemo, "--target", "GD32F103C8T6"}, &out, &errBuf); code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "GD32F103C8T6") || !strings.Contains(out.String(), "回归清单") {
		t.Fatalf("unexpected report: %s", out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := cliRunJLC([]string{"analyze", jlcMigrationDemo, "--target", "CH32V303CBT6", "--json"}, &out, &errBuf); code != 0 {
		t.Fatalf("json exit=%d stderr=%s", code, errBuf.String())
	}
	var payload struct {
		OK        bool                  `json:"ok"`
		Migration *JLCHardwareMigration `json:"migration"`
		Plan      *JLCHardwarePlan      `json:"plan"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	if !payload.OK || payload.Migration == nil || payload.Migration.TargetChip != "CH32V303CBT6" || payload.Plan == nil || len(payload.Plan.PinMux) == 0 {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}
