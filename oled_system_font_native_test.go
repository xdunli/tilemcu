//go:build !js

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// oledConcurrentFontProjects returns a mix of real templates and a synthetic
// project covering both 8px/16px sizes and Chinese/ASCII/punctuation glyphs.
func oledConcurrentFontProjects(t *testing.T) []*Project {
	t.Helper()
	var projects []*Project
	for _, id := range []string{"blink", "dht11-oled", "charging-zone-gas-warning"} {
		tpl := TemplateByID(id)
		if tpl == nil || tpl.Build == nil {
			t.Fatalf("missing built-in template %q", id)
		}
		p := tpl.Build()
		if p == nil {
			t.Fatalf("template %q built nil project", id)
		}
		projects = append(projects, p)
	}
	// 8px + 16px with ASCII, Chinese and Chinese punctuation.
	p := NewProject("oled_concurrent_font_test", "STM32F103C8T6")
	main := p.Main()
	initB := p.AddBlock(main, "oled.init", 0, 0)
	show16 := p.AddBlock(main, "oled.show", 0, 0)
	show16.Params["text"] = "温度？！Hello, 123%"
	show16.Params["mode"] = "文本"
	show16.Params["font"] = "16x16"
	show8 := p.AddBlock(main, "oled.show", 0, 0)
	show8.Params["text"] = "AB9?:!@"
	show8.Params["mode"] = "文本"
	show8.Params["font"] = "8x8"
	p.AddEdge(main, initB.ID, "out", show16.ID, "in")
	p.AddEdge(main, show16.ID, "out", show8.ID, "in")
	projects = append(projects, p)
	return projects
}

func oledFontCFromGenerated(files []GeneratedFile) ([]byte, bool) {
	for _, f := range files {
		if f.Path == "Core/Src/oled_font.c" {
			return []byte(f.Content), true
		}
	}
	return nil, false
}

// TestOLEDSystemFontConcurrentLoadGlyph reproduces the concurrent ExportProject
// panic in sfnt.(*Font).LoadGlyph: 12 goroutines call buildOLEDFontTables,
// oledGeneratedFiles, GenerateProject and ExportProject on mixed projects, and
// every generated oled_font.c must be byte-identical to the serial baseline.
func TestOLEDSystemFontConcurrentLoadGlyph(t *testing.T) {
	projects := oledConcurrentFontProjects(t)
	const workers = 12

	// Serial baseline first (also warms oledGlyphCache for part of the glyphs).
	wantFontC := make([][]byte, len(projects))
	for i, p := range projects {
		_, fc := buildOLEDFontTables(p)
		files := oledGeneratedFiles(p)
		got, ok := oledFontCFromGenerated(files)
		if !ok {
			t.Fatalf("project %d: missing Core/Src/oled_font.c", i)
		}
		if !bytes.Equal(got, []byte(fc)) {
			t.Fatalf("project %d: oledGeneratedFiles oled_font.c differs from buildOLEDFontTables", i)
		}
		wantFontC[i] = got
	}

	// Start all goroutines together on a barrier to maximize contention on the
	// shared opentype.Face cache.
	start := make(chan struct{})
	var wg sync.WaitGroup
	errCh := make(chan string, workers*4)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			<-start
			proj := projects[worker%len(projects)]
			switch worker % 4 {
			case 0:
				_, fc := buildOLEDFontTables(proj)
				if !bytes.Equal([]byte(fc), wantFontC[worker%len(projects)]) {
					errCh <- fmt.Sprintf("buildOLEDFontTables worker %d: oled_font.c mismatch", worker)
				}
			case 1:
				files := oledGeneratedFiles(proj)
				fc, ok := oledFontCFromGenerated(files)
				if !ok || !bytes.Equal(fc, wantFontC[worker%len(projects)]) {
					errCh <- fmt.Sprintf("oledGeneratedFiles worker %d: oled_font.c mismatch", worker)
				}
			case 2:
				gen := GenerateProject(proj)
				fc, ok := oledFontCFromGenerated(gen.Files)
				if !ok || !bytes.Equal(fc, wantFontC[worker%len(projects)]) {
					errCh <- fmt.Sprintf("GenerateProject worker %d: oled_font.c mismatch", worker)
				}
			case 3:
				// ExportProject builds a target-specific SDK project; its
				// oled_font.c comes from the same rasterizer (see
				// generateProjectForTargetBase -> GenerateProject).
				dest := filepath.Join(t.TempDir(), fmt.Sprintf("export_%d", worker))
				if _, err := ExportProject(proj, dest); err != nil {
					errCh <- fmt.Sprintf("ExportProject worker %d: %v", worker, err)
					return
				}
				fc, err := os.ReadFile(filepath.Join(dest, "Core", "Src", "oled_font.c"))
				if err != nil {
					errCh <- fmt.Sprintf("ExportProject worker %d: read oled_font.c: %v", worker, err)
					return
				}
				if !bytes.Equal(fc, wantFontC[worker%len(projects)]) {
					errCh <- fmt.Sprintf("ExportProject worker %d: oled_font.c mismatch", worker)
				}
			}
		}(w)
	}
	close(start)
	wg.Wait()
	close(errCh)
	for msg := range errCh {
		t.Error(msg)
	}
}
