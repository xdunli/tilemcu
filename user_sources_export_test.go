package main

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
)

func TestBuildUserSourcesArchiveOnlyUserAddedFiles(t *testing.T) {
	p := NewProject("我的测试工程", "STM32F103C8T6")
	p.ExtraSources = map[string]string{
		"extra/user_code_1.c": "int my_added_c(void) { return 1; }\n",
		"extra/sensor.h":      "#pragma once\nint my_sensor(void);\n",
	}
	p.ImportedFiles = map[string]string{
		"Core/Src/original.c": "int imported_only(void) { return 0; }\n",
	}
	archive, err := BuildUserSourcesArchive(p)
	if err != nil {
		t.Fatalf("BuildUserSourcesArchive: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(archive.Data), int64(len(archive.Data)))
	if err != nil {
		t.Fatalf("invalid zip: %v", err)
	}
	got := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		raw, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		got[f.Name] = string(raw)
	}
	if len(got) != 2 {
		t.Fatalf("expected exactly 2 user files, got %v", got)
	}
	if got["user_code_1.c"] != p.ExtraSources["extra/user_code_1.c"] {
		t.Fatalf("user_code_1.c content mismatch: %q", got["user_code_1.c"])
	}
	if got["sensor.h"] != p.ExtraSources["extra/sensor.h"] {
		t.Fatalf("sensor.h content mismatch: %q", got["sensor.h"])
	}
	if _, ok := got["original.c"]; ok {
		t.Fatalf("imported project source must not be included in added-sources archive")
	}
	if len(archive.Result.Files) != 2 {
		t.Fatalf("Result.Files=%v, want 2 entries", archive.Result.Files)
	}
}

func TestBuildUserSourcesArchiveEmptyReturnsError(t *testing.T) {
	p := NewProject("empty", "STM32F103C8T6")
	if _, err := BuildUserSourcesArchive(p); err == nil {
		t.Fatal("expected error when no user-added sources exist")
	}
}
