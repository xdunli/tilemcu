package main

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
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
