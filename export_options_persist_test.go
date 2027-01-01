package main

import "testing"

func TestRememberedExportOptionsPersistAndApplyToNewProject(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())

	// Nothing saved yet: a new project uses the safe default reports.
	fresh := &App{proj: NewProject("fresh", "STM32F103C8T6")}
	fresh.ensureExportOptionsReady()
	if !fresh.exportReportTXT || !fresh.exportReportPDF {
		t.Fatalf("fresh project default reports should be on: %+v", fresh.currentExportOptions())
	}
	if fresh.exportWasm || fresh.exportRTThread || fresh.exportDeviceTree {
		t.Fatalf("fresh MCU project should only default reports on: %+v", fresh.currentExportOptions())
	}

	want := ExportOptions{PinClockTXT: true, PinClockPDF: false, DeviceTree: false, WasmSim: true, RTThread: true}
	if err := SaveRememberedExportOptions(want); err != nil {
		t.Fatalf("save options: %v", err)
	}
	got, ok := LoadRememberedExportOptions()
	if !ok || got != want {
		t.Fatalf("loaded options=%+v ok=%v want=%+v", got, ok, want)
	}

	// A newly opened project inherits the last export choices instead of all off.
	np := &App{proj: NewProject("new_project", "STM32F103C8T6")}
	np.loadRememberedExportOptionsForCurrentProject()
	cur := np.currentExportOptions()
	if cur != want {
		t.Fatalf("new project options=%+v want=%+v", cur, want)
	}

	// Export dir updates must not wipe the remembered options.
	if err := SaveRememberedExportDir("", "new_project", `D:\out\new`); err != nil {
		t.Fatalf("save dir: %v", err)
	}
	got, ok = LoadRememberedExportOptions()
	if !ok || got != want {
		t.Fatalf("options lost after saving dir: %+v ok=%v", got, ok)
	}
	if dir := LoadRememberedExportDir("", "new_project"); dir != `D:\out\new` {
		t.Fatalf("dir=%q", dir)
	}

	// Combined save updates both dir and options.
	want2 := ExportOptions{PinClockTXT: false, PinClockPDF: true, DeviceTree: false, WasmSim: false, RTThread: true}
	if err := SaveRememberedExportState("", "new_project", `D:\out\next`, want2); err != nil {
		t.Fatalf("save state: %v", err)
	}
	got, ok = LoadRememberedExportOptions()
	if !ok || got != want2 {
		t.Fatalf("combined options=%+v ok=%v want=%+v", got, ok, want2)
	}
	if dir := LoadRememberedExportDir("", "new_project"); dir != `D:\out\next` {
		t.Fatalf("combined dir=%q", dir)
	}
}

func TestRememberedDeviceTreeHonoredForMPUAndHiddenForMCU(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	want := ExportOptions{PinClockTXT: true, PinClockPDF: true, DeviceTree: false, WasmSim: true}
	if err := SaveRememberedExportOptions(want); err != nil {
		t.Fatal(err)
	}
	mpu := &App{proj: NewProject("mpu", "STM32MP131AAEX")}
	mpu.loadRememberedExportOptionsForCurrentProject()
	if mpu.exportDeviceTree {
		t.Fatalf("remembered DeviceTree=false should be honored on MPU")
	}
	mcu := &App{proj: NewProject("mcu", "STM32F103C8T6")}
	mcu.loadRememberedExportOptionsForCurrentProject()
	if mcu.exportDeviceTree {
		t.Fatalf("DeviceTree must be off on non-MPU")
	}
	if !mcu.exportWasm {
		t.Fatalf("remembered WasmSim should carry over to MCU project")
	}
}
