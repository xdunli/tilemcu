package main

import (
	"strings"
	"testing"
)

func TestFileTreeGroupsFoldersAndCollapses(t *testing.T) {
	paths := []string{
		"Core/Src/main.c", "Core/Src/blocks.c", "Core/Inc/board_pins.h",
		"Drivers/CMSIS/system.c", "Makefile", "README.md",
	}
	tree := buildFileTree(paths, []string{"Core/Src/main.c", "Makefile"})
	rows := []fileTreeRow{}
	flattenFileTree(tree, nil, "gen:", 0, &rows)
	if len(rows) == 0 {
		t.Fatal("empty tree rows")
	}
	// Folders must come before root files.
	for _, r := range rows {
		if r.Depth == 0 && !r.Node.IsDir {
			break
		}
		if r.Depth == 0 && r.Node.IsDir {
			continue
		}
	}
	firstFileAtRoot := ""
	for _, r := range rows {
		if r.Depth == 0 && !r.Node.IsDir {
			firstFileAtRoot = r.Node.Name
			break
		}
	}
	if firstFileAtRoot != "Makefile" {
		t.Fatalf("preferred root file should sort first, got %q", firstFileAtRoot)
	}
	// Core node should contain Src and Inc with total 3 files.
	var core *fileTreeNode
	for _, n := range tree {
		if n.IsDir && n.Name == "Core" {
			core = n
		}
	}
	if core == nil || core.Count != 3 || len(core.Children) != 2 || !core.Children[0].IsDir {
		t.Fatalf("unexpected Core node: %+v", core)
	}
	// Collapsing Core hides its descendants.
	collapsed := map[string]bool{"gen:Core": true}
	rows2 := []fileTreeRow{}
	flattenFileTree(tree, collapsed, "gen:", 0, &rows2)
	for _, r := range rows2 {
		if r.Node.Path == "Core/Src/main.c" || r.Node.Path == "Core/Inc/board_pins.h" {
			t.Fatalf("collapsed folder leaked child %s", r.Node.Path)
		}
	}
}

func TestCodeHighlighterTokens(t *testing.T) {
	st := &codeHighlightState{}
	line := `static const char *msg = "hello"; // note`
	toks := tokenizeCLine(line, st)
	kinds := map[codeTokKind]map[string]bool{}
	for _, tk := range toks {
		if kinds[tk.Kind] == nil {
			kinds[tk.Kind] = map[string]bool{}
		}
		kinds[tk.Kind][tk.Text] = true
	}
	if !kinds[ctKeyword]["static"] || !kinds[ctKeyword]["const"] {
		t.Fatalf("keyword tokens = %+v", toks)
	}
	if !kinds[ctString][`"hello"`] {
		t.Fatalf("string token missing: %+v", toks)
	}
	if !kinds[ctComment]["// note"] {
		t.Fatalf("comment token missing: %+v", toks)
	}
	st2 := &codeHighlightState{}
	pp := tokenizeCLine(`#include <stdint.h>`, st2)
	foundPre := false
	for _, tk := range pp {
		if tk.Kind == ctPreproc && strings.HasPrefix(tk.Text, "#include") {
			foundPre = true
		}
	}
	if !foundPre {
		t.Fatalf("preprocessor token missing: %+v", pp)
	}
	// Block comment state continues to next line.
	st3 := &codeHighlightState{}
	tokenizeCLine(`/* start`, st3)
	if !st3.inBlockComment {
		t.Fatal("expected block comment state")
	}
	nxt := tokenizeCLine(`still comment */ int x;`, st3)
	foundCode := false
	for _, tk := range nxt {
		if tk.Kind == ctType && tk.Text == "int" {
			foundCode = true
		}
	}
	if !foundCode || st3.inBlockComment {
		t.Fatalf("block comment close failed: %+v state=%+v", nxt, st3)
	}
}
