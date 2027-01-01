package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestExportTargetPersistsIntoProjectFileAndSurvivesReopen(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	root := t.TempDir()
	path := filepath.Join(root, "demo.tilemcu")
	outDir := filepath.Join(root, "arduino-out")

	p := NewProject("demo", "STM32F103C8T6")
	p.Settings.TargetPlatform = "keil"
	if err := SaveProjectFileDirect(path, p); err != nil {
		t.Fatalf("save project: %v", err)
	}
	a := &App{proj: p, projectPath: path}
	a.markProjectSaved()

	if err := a.rememberExportTargetInProject("arduino", outDir); err != nil {
		t.Fatalf("remember export target: %v", err)
	}
	if a.projectDirty {
		t.Fatalf("clean project should stay clean after export metadata is written to disk")
	}
	if p.Settings.TargetPlatform != "arduino" {
		t.Fatalf("live target=%q want arduino", p.Settings.TargetPlatform)
	}

	reopened, err := OpenProjectFile(path)
	if err != nil {
		t.Fatalf("reopen project: %v", err)
	}
	if reopened.Settings.TargetPlatform != "arduino" {
		t.Fatalf("reopened target=%q want arduino", reopened.Settings.TargetPlatform)
	}
	if reopened.ExportDir != outDir {
		t.Fatalf("reopened exportDir=%q want %q", reopened.ExportDir, outDir)
	}
}

func TestExportTargetPersistKeepsUnsavedCanvasEditsOutOfProjectFile(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	root := t.TempDir()
	path := filepath.Join(root, "dirty.tilemcu")
	outDir := filepath.Join(root, "makefile-out")

	p := NewProject("dirty", "STM32F103C8T6")
	p.Settings.TargetPlatform = "keil"
	if err := SaveProjectFileDirect(path, p); err != nil {
		t.Fatalf("save project: %v", err)
	}
	a := &App{proj: p, projectPath: path}
	a.markProjectSaved()

	// Simulate a canvas edit that has not been saved yet.
	p.Name = "unsaved-rename"
	a.syncDirtyFromBaseline()
	if !a.projectDirty {
		t.Fatalf("test setup: project should be dirty before export")
	}
	if err := a.rememberExportTargetInProject("makefile", outDir); err != nil {
		t.Fatalf("remember export target: %v", err)
	}
	if !a.projectDirty {
		t.Fatalf("unsaved canvas edit must remain dirty after export")
	}
	if a.proj.Name != "unsaved-rename" {
		t.Fatalf("live unsaved edit should be preserved, got %q", a.proj.Name)
	}

	onDisk, err := OpenProjectFile(path)
	if err != nil {
		t.Fatalf("reopen project: %v", err)
	}
	if onDisk.Settings.TargetPlatform != "makefile" {
		t.Fatalf("on-disk target=%q want makefile", onDisk.Settings.TargetPlatform)
	}
	if onDisk.Name != "dirty" {
		t.Fatalf("metadata patch must not save unsaved canvas edit: name=%q", onDisk.Name)
	}
	if onDisk.ExportDir != outDir {
		t.Fatalf("on-disk exportDir=%q want %q", onDisk.ExportDir, outDir)
	}
}

func TestPersistProjectExportMetaSupportsLegacyRawProjectJSON(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "legacy.tilemcu")
	p := NewProject("legacy", "STM32F103C8T6")
	p.Settings.TargetPlatform = "keil"
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(root, "out")
	if err := PersistProjectExportMeta(path, "arduino", outDir); err != nil {
		t.Fatalf("persist metadata: %v", err)
	}
	reopened, err := OpenProjectFile(path)
	if err != nil {
		t.Fatalf("reopen legacy project: %v", err)
	}
	if reopened.Settings.TargetPlatform != "arduino" || reopened.ExportDir != outDir {
		t.Fatalf("legacy metadata not persisted: target=%q exportDir=%q", reopened.Settings.TargetPlatform, reopened.ExportDir)
	}
}
