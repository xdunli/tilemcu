package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func TestImportProjectFromFilesMatchesFolder(t *testing.T) {
	root := t.TempDir()
	projDir := filepath.Join(root, "stm32_demo")
	files := map[string]string{
		"Core/Src/main.c": "#include \"stm32f10x.h\"\n#include \"app.h\"\n\nint main(void) {\n    GPIO_Init();\n    while (1) {\n        toggle_led();\n    }\n}\n",
		"Core/Src/app.c":  "#include \"app.h\"\n\nvoid toggle_led(void) {\n    static int on = 0;\n    on = !on;\n}\n",
		"Core/Inc/app.h":  "#ifndef APP_H\n#define APP_H\nvoid toggle_led(void);\n#endif\n",
		"README.md":       "# Demo\nSTM32F103C8T6 project\n",
	}
	for rel, content := range files {
		p := filepath.Join(projDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Noise that both importers must ignore.
	noiseDir := filepath.Join(projDir, "build")
	if err := os.MkdirAll(noiseDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(noiseDir, "main.c"), []byte("int main(void){return 0;}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	folderProj, folderReport, err := ImportProjectFromFolder(projDir)
	if err != nil {
		t.Fatalf("folder import failed: %v", err)
	}
	inputs := make([]ImportInput, 0, len(files))
	for rel, content := range files {
		inputs = append(inputs, ImportInput{Path: rel, Data: []byte(content)})
	}
	// Simulate the browser payload: paths are relative to the selected folder.
	memProj, memReport, err := ImportProjectFromFiles("stm32_demo", inputs)
	if err != nil {
		t.Fatalf("memory import failed: %v", err)
	}
	if folderReport.FilesKept != memReport.FilesKept {
		t.Fatalf("files kept mismatch: folder=%d memory=%d", folderReport.FilesKept, memReport.FilesKept)
	}
	if folderReport.Functions != memReport.Functions || folderReport.Routines != memReport.Routines {
		t.Fatalf("function/routine mismatch: folder=%+v memory=%+v", folderReport, memReport)
	}
	if folderProj.Name != memProj.Name {
		t.Fatalf("project name mismatch: folder=%q memory=%q", folderProj.Name, memProj.Name)
	}
	if folderProj.Chip != memProj.Chip {
		t.Fatalf("chip mismatch: folder=%q memory=%q", folderProj.Chip, memProj.Chip)
	}
	keys := func(m map[string]string) []string {
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	if !reflect.DeepEqual(keys(folderProj.ImportedFiles), keys(memProj.ImportedFiles)) {
		t.Fatalf("imported files mismatch: folder=%v memory=%v", keys(folderProj.ImportedFiles), keys(memProj.ImportedFiles))
	}
	for _, k := range keys(folderProj.ImportedFiles) {
		if folderProj.ImportedFiles[k] != memProj.ImportedFiles[k] {
			t.Fatalf("content mismatch for %s", k)
		}
	}
	if len(memProj.Main().Blocks) == 0 {
		t.Fatalf("memory import produced empty main canvas")
	}
	if memReport.Mode != folderReport.Mode {
		t.Fatalf("mode mismatch: folder=%q memory=%q", folderReport.Mode, memReport.Mode)
	}
}

func TestImportProjectFromFilesStripsSelectedFolderPrefix(t *testing.T) {
	inputs := []ImportInput{
		{Path: "my_fw/Core/main.c", Data: []byte("#include \"stm32f103.h\"\nint main(void){while(1){}}\n")},
		{Path: "my_fw/Core/Inc/board.h", Data: []byte("#define BOARD 1\n")},
	}
	p, _, err := ImportProjectFromFiles("", inputs)
	if err != nil {
		t.Fatalf("memory import failed: %v", err)
	}
	if p.Name != "my_fw" {
		t.Fatalf("expected project name my_fw, got %q", p.Name)
	}
	if _, ok := p.ImportedFiles["Core/main.c"]; !ok {
		t.Fatalf("expected stripped relative path Core/main.c, got %v", p.ImportedFiles)
	}
	if _, ok := p.ImportedFiles["my_fw/Core/main.c"]; ok {
		t.Fatalf("folder prefix should be stripped")
	}
}

func TestImportSourceFileFromMemoryMatchesDisk(t *testing.T) {
	src := "#include \"stm32f103.h\"\n\nvoid blink(void) {\n    int n = 0;\n    n++;\n}\n\nint main(void) {\n    blink();\n    while (1) {}\n}\n"
	dir := t.TempDir()
	filePath := filepath.Join(dir, "main.c")
	if err := os.WriteFile(filePath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	diskProj, diskRep, err := ImportSourceFile(filePath)
	if err != nil {
		t.Fatalf("disk import failed: %v", err)
	}
	memProj, memRep, err := ImportSourceFileFromMemory("main.c", []byte(src))
	if err != nil {
		t.Fatalf("memory import failed: %v", err)
	}
	if diskProj.Name != memProj.Name || diskProj.Chip != memProj.Chip {
		t.Fatalf("project identity mismatch: disk=%s/%s memory=%s/%s", diskProj.Name, diskProj.Chip, memProj.Name, memProj.Chip)
	}
	if diskRep.Functions != memRep.Functions || diskRep.PatternBlocks != memRep.PatternBlocks || diskRep.FallbackBlocks != memRep.FallbackBlocks {
		t.Fatalf("report mismatch: disk=%+v memory=%+v", diskRep, memRep)
	}
	if len(diskProj.Routines) != len(memProj.Routines) {
		t.Fatalf("routine count mismatch: disk=%d memory=%d", len(diskProj.Routines), len(memProj.Routines))
	}
}

func TestImportProjectFromFilesLoadsTileMCUProjectJSON(t *testing.T) {
	p := NewDemoProject()
	p.Name = "roundtrip_demo"
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	// ImportProjectFromFiles recognizes the legacy raw project JSON filename.
	inputs := []ImportInput{{Path: "project.tilemcu.json", Data: raw}}
	got, rep, err := ImportProjectFromFiles("demo_folder", inputs)
	if err != nil {
		t.Fatalf("project json import failed: %v", err)
	}
	if rep.Mode != "TileMCU 工程文件" {
		t.Fatalf("expected direct project load, got mode %q", rep.Mode)
	}
	if got.Name != "roundtrip_demo" {
		t.Fatalf("expected project name preserved, got %q", got.Name)
	}
}
