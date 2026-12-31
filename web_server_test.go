package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHeadlessFlagDetection(t *testing.T) {
	if !hasHeadlessFlag([]string{"--headless"}) || !hasHeadlessFlag([]string{"--no-open", "--web"}) || !hasHeadlessFlag([]string{"--serve", "--port", "9000"}) {
		t.Fatalf("headless flags not detected")
	}
	if hasHeadlessFlag([]string{"my.tilemcu"}) || hasHeadlessFlag(nil) {
		t.Fatalf("headless mode must require an explicit flag")
	}
}

func TestHeadlessServerServesBrowserBundle(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>tilemcu-web-test</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "wasm_exec.js"), []byte("// loader"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, webEntryFile), []byte("\x00asm\x01\x00\x00\x00"), 0o644); err != nil {
		t.Fatal(err)
	}
	gotDir, err := resolveWebDir(dir)
	if err != nil || filepath.Clean(gotDir) != filepath.Clean(dir) {
		t.Fatalf("resolveWebDir=%q err=%v", gotDir, err)
	}
	h := newWebHandler(dir, filepath.Join(dir, webEntryFile))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "tilemcu-web-test") {
		t.Fatalf("index status=%d body=%q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("index content-type=%q", ct)
	}

	req = httptest.NewRequest(http.MethodGet, "/"+webEntryFile, nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Result().Body)
	if rec.Code != http.StatusOK || len(body) < 8 || rec.Header().Get("Content-Type") != "application/wasm" {
		t.Fatalf("wasm status=%d ct=%q len=%d", rec.Code, rec.Header().Get("Content-Type"), len(body))
	}

	req = httptest.NewRequest(http.MethodGet, "/wasm_exec.js", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "loader") {
		t.Fatalf("wasm_exec status=%d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("wasm_exec content-type=%q", ct)
	}
}

func TestHeadlessListenPicksFreePort(t *testing.T) {
	ln, port, err := listenHeadless("127.0.0.1", 0)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	if port <= 0 {
		t.Fatalf("expected ephemeral port, got %d", port)
	}
}
