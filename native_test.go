package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPathWithin(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "a", "b", "file.c")
	if err := os.MkdirAll(filepath.Dir(nested), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nested, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !pathWithin(root, nested) {
		t.Fatalf("nested %q should be within %q", nested, root)
	}
	if !pathWithin(root, root) {
		t.Fatalf("root should be within itself")
	}
	sibling := root + "-sibling"
	if pathWithin(root, sibling) {
		t.Fatalf("prefix sibling %q must not be within %q", sibling, root)
	}
	if pathWithin(root, filepath.Dir(root)) {
		t.Fatalf("parent must not be within root")
	}
}

func TestResolveExistingAncestor(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "new", "deep", "file.c")
	resolved, err := resolveExistingAncestor(target)
	if err != nil {
		t.Fatal(err)
	}
	if !samePath(resolved, target) {
		t.Fatalf("resolved = %q want %q", resolved, target)
	}
	if _, err := resolveExistingAncestor("   "); err == nil {
		t.Fatal("empty path should fail")
	}
}

func TestOptionHelpers(t *testing.T) {
	opts := map[string]any{
		"title":   "hello",
		"multi":   true,
		"width":   json.Number("440"),
		"height":  640.0,
		"buttons": []any{"Yes", "No", 3},
		"list":    []string{"a", "b"},
	}
	if got := optString(opts, "title"); got != "hello" {
		t.Errorf("optString = %q", got)
	}
	if !optBool(opts, "multi") || optBool(opts, "missing") {
		t.Errorf("optBool mismatch")
	}
	if got := optNumber(opts, "width", 0); got != 440 {
		t.Errorf("optNumber number = %v", got)
	}
	if got := optNumber(opts, "height", 0); got != 640 {
		t.Errorf("optNumber float = %v", got)
	}
	if got := optNumber(opts, "missing", 7); got != 7 {
		t.Errorf("optNumber fallback = %v", got)
	}
	if got := optStrings(opts["buttons"]); len(got) != 2 || got[0] != "Yes" || got[1] != "No" {
		t.Errorf("optStrings []any = %v", got)
	}
	if got := optStrings(opts["list"]); len(got) != 2 {
		t.Errorf("optStrings []string = %v", got)
	}
}

func TestNormalizeRoute(t *testing.T) {
	cases := map[string]string{
		"":          "/",
		"/":         "/",
		"login":     "/login",
		"/pinout":   "/pinout",
		"  admin  ": "/admin",
	}
	for in, want := range cases {
		if got := normalizeRoute(in); got != want {
			t.Errorf("normalizeRoute(%q) = %q want %q", in, got, want)
		}
	}
}

func TestPreloadScriptFlagsShell(t *testing.T) {
	script := preloadScript(7)
	for _, want := range []string{"__MCU_DESKTOP__ = true", "__rosetackWindowId = 7"} {
		if !strings.Contains(script, want) {
			t.Errorf("preload script missing %q: %s", want, script)
		}
	}
}

func TestFSRenameAndRemoveGuards(t *testing.T) {
	app := newApp(nil)
	root := t.TempDir()
	app.setRoot(root)

	from := filepath.Join(root, "a.txt")
	if !app.fsWrite(from, "data") {
		t.Fatal("write failed")
	}
	if app.fsRename(root, filepath.Join(root, "x")) {
		t.Fatal("renaming root must be refused")
	}
	if app.fsRemove(root) {
		t.Fatal("removing root must be refused")
	}
	if app.fsWrite(filepath.Join(root, "..", "outside.txt"), "no") {
		t.Fatal("outside write must be refused")
	}
}
