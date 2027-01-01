package main

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildExportArchiveMatchesFolderExport(t *testing.T) {
	p := NewDemoProject()
	p.Name = "archive_demo"
	dest := t.TempDir()
	res, err := ExportProject(p, dest)
	if err != nil {
		t.Fatalf("ExportProject failed: %v", err)
	}
	archive, err := BuildExportArchive(p)
	if err != nil {
		t.Fatalf("BuildExportArchive failed: %v", err)
	}
	if len(archive.Data) == 0 || archive.Filename == "" {
		t.Fatalf("empty archive: %+v", archive)
	}
	if archive.Result.Target != res.Target || archive.Result.Routines != res.Routines || archive.Result.Blocks != res.Blocks {
		t.Fatalf("result mismatch: folder=%+v archive=%+v", res, archive.Result)
	}
	zr, err := zip.NewReader(bytes.NewReader(archive.Data), int64(len(archive.Data)))
	if err != nil {
		t.Fatalf("archive is not a valid zip: %v", err)
	}
	zipFiles := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		zipFiles[f.Name] = data
	}
	if _, ok := zipFiles["project.tilemcu.json"]; !ok {
		t.Fatalf("archive missing project.tilemcu.json; entries=%v", archive.Result.Files)
	}
	diskFiles := map[string][]byte{}
	err = filepath.WalkDir(dest, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		rel, err := filepath.Rel(dest, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == exportManifestFile || rel == "project.tilemcu.json" {
			// Manifest is desktop-only; project JSON contains a timestamp and
			// is checked by structure instead of byte equality.
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		diskFiles[rel] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for rel, want := range diskFiles {
		got, ok := zipFiles[rel]
		if !ok {
			t.Fatalf("archive missing %s (archive entries: %v)", rel, archive.Result.Files)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("archive content mismatch for %s: got %d bytes want %d bytes", rel, len(got), len(want))
		}
	}
	// Extra files only expected in archive: project.tilemcu.json.
	for rel := range zipFiles {
		if rel == "project.tilemcu.json" {
			continue
		}
		if _, ok := diskFiles[rel]; !ok {
			t.Fatalf("archive has unexpected extra file %s", rel)
		}
	}
	if _, err := DecodeProjectFile(zipFiles["project.tilemcu.json"]); err != nil {
		t.Fatalf("archived project.tilemcu.json is not loadable: %v", err)
	}
}

func TestBuildSourceArchivePreservesProjectDocForRoundTrip(t *testing.T) {
	p := NewDemoProject()
	p.Name = "source_demo"
	archive, err := BuildSourceArchive(p)
	if err != nil {
		t.Fatalf("BuildSourceArchive failed: %v", err)
	}
	if !strings.HasSuffix(archive.Filename, "-source.zip") {
		t.Fatalf("unexpected source archive name: %s", archive.Filename)
	}
	if len(archive.Data) == 0 {
		t.Fatal("source archive is empty")
	}
	zr, err := zip.NewReader(bytes.NewReader(archive.Data), int64(len(archive.Data)))
	if err != nil {
		t.Fatalf("source archive is not a valid zip: %v", err)
	}
	hasC, hasH, hasDoc := false, false, false
	inputs := make([]ImportInput, 0, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, ImportInput{Path: f.Name, Data: data})
		if f.Name == "project.tilemcu.json" {
			hasDoc = true
		}
		if strings.HasSuffix(f.Name, ".c") {
			hasC = true
		}
		if strings.HasSuffix(f.Name, ".h") {
			hasH = true
		}
	}
	if !hasC || !hasH {
		t.Fatalf("source archive missing sources: hasC=%v hasH=%v files=%v", hasC, hasH, archive.Result.Files)
	}
	if !hasDoc {
		t.Fatalf("source archive must keep project.tilemcu.json for re-import; entries=%v", archive.Result.Files)
	}
	// Re-importing the downloaded source archive must restore the visual
	// project instead of falling back to C source reverse-engineering.
	got, rep, err := ImportProjectFromFiles("source_demo", inputs)
	if err != nil {
		t.Fatalf("re-import source archive failed: %v", err)
	}
	if rep.Mode != "TileMCU 工程文件" {
		t.Fatalf("expected TileMCU project restore, got mode %q", rep.Mode)
	}
	if got.Name != p.Name || got.Chip != p.Chip {
		t.Fatalf("project identity changed: got %q/%q want %q/%q", got.Name, got.Chip, p.Name, p.Chip)
	}
	if got.TotalBlocks() != p.TotalBlocks() || len(got.Main().Blocks) != len(p.Main().Blocks) {
		t.Fatalf("block count mismatch: got %d want %d", got.TotalBlocks(), p.TotalBlocks())
	}
	for i, b := range p.Main().Blocks {
		if i >= len(got.Main().Blocks) {
			t.Fatalf("missing block %d (%s)", i, b.Type)
		}
		gb := got.Main().Blocks[i]
		if gb.ID != b.ID || gb.Type != b.Type || gb.Label != b.Label || gb.X != b.X || gb.Y != b.Y {
			t.Fatalf("block %d changed after round trip: got %+v want %+v", i, gb, b)
		}
		for k, v := range b.Params {
			if gb.Params[k] != v {
				t.Fatalf("block %d param %s changed: got %q want %q", i, k, gb.Params[k], v)
			}
		}
	}
	if len(got.Main().Edges) != len(p.Main().Edges) {
		t.Fatalf("edge count mismatch: got %d want %d", len(got.Main().Edges), len(p.Main().Edges))
	}
}

func TestImportExportedProjectDocPaths(t *testing.T) {
	p := NewDemoProject()
	p.Name = "nested_roundtrip"
	wrapped, err := EncodeProjectFile(p)
	if err != nil {
		t.Fatalf("EncodeProjectFile failed: %v", err)
	}
	// Imported projects export under TileMCU/, and .tilemcu containers are the
	// regular single-file format; both must restore the visual model directly.
	cases := []struct {
		name string
		path string
		data []byte
	}{
		{name: "nested exported json", path: "TileMCU/project.tilemcu.json", data: wrapped},
		{name: "single tilemcu container", path: "my_project.tilemcu", data: wrapped},
	}
	for _, tc := range cases {
		got, rep, err := ImportProjectFromFiles("folder", []ImportInput{
			{Path: tc.path, Data: tc.data},
			{Path: "Core/Src/main.c", Data: []byte("int main(void){while(1){}}")},
		})
		if err != nil {
			t.Fatalf("%s: import failed: %v", tc.name, err)
		}
		if rep.Mode != "TileMCU 工程文件" {
			t.Fatalf("%s: expected TileMCU project restore, got mode %q", tc.name, rep.Mode)
		}
		if got.TotalBlocks() != p.TotalBlocks() {
			t.Fatalf("%s: block count mismatch: got %d want %d", tc.name, got.TotalBlocks(), p.TotalBlocks())
		}
	}
}
