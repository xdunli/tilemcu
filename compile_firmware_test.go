package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompileProjectBuildsFirmwareWithoutTouchingExportDir(t *testing.T) {
	if !hasLocalSDKPack("stm32f1-hal") {
		t.Skip("local stm32f1-hal SDK pack is not installed")
	}
	if findCompiler("arm-none-eabi-gcc") == nil || findMakeTool() == "" {
		t.Skip("arm-none-eabi-gcc / make not available")
	}
	fwBase := t.TempDir()
	t.Setenv("TILEMCU_FIRMWARE_DIR", fwBase)

	exportDir := t.TempDir()
	marker := filepath.Join(exportDir, "keep_me.txt")
	if err := os.WriteFile(marker, []byte("my working export"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := NewDemoProject()
	p.Name = "fw_build_demo"
	p.ExportDir = exportDir
	before, _ := os.ReadDir(exportDir)

	res := CompileProject(p, "auto")
	if res == nil {
		t.Fatal("nil compile result")
	}
	if !res.OK {
		t.Fatalf("firmware build failed: %+v\noutput:\n%s\ncmd=%s", res, res.Output, res.Command)
	}
	want := map[string]bool{"elf": false, "bin": false, "hex": false}
	for _, a := range res.Firmware {
		if a.Bytes <= 0 {
			t.Errorf("empty firmware artifact %+v", a)
		}
		if _, ok := want[a.Kind]; ok {
			want[a.Kind] = true
		}
		if st, err := os.Stat(a.Path); err != nil || st.Size() == 0 {
			t.Errorf("artifact missing on disk: %+v", a)
		}
	}
	for k, ok := range want {
		if !ok {
			t.Errorf("missing firmware artifact kind %s: %+v", k, res.Firmware)
		}
	}
	if !strings.Contains(res.OutputDir, filepath.Base(res.OutputDir)) || !strings.Contains(res.OutputDir, fwBase) {
		t.Errorf("unexpected firmware dir %q", res.OutputDir)
	}
	// The export directory must not be touched at all.
	after, _ := os.ReadDir(exportDir)
	if len(after) != len(before) {
		t.Fatalf("compile modified export directory: before=%d after=%d", len(before), len(after))
	}
	if b, err := os.ReadFile(marker); err != nil || string(b) != "my working export" {
		t.Fatalf("export marker changed: %v %q", err, string(b))
	}
	// And no source snapshot should leak into the firmware directory.
	for _, a := range res.Firmware {
		if strings.HasSuffix(a.Name, ".c") || strings.HasSuffix(a.Name, ".h") {
			t.Errorf("source file leaked into firmware dir: %s", a.Name)
		}
	}
}
