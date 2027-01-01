//go:build !js

package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func buildTestSDKZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func findSDKPackByID(packs []*SDKPack, id string) *SDKPack {
	for _, p := range packs {
		if p != nil && p.ID == id {
			return p
		}
	}
	return nil
}

func TestDesktopRemoteSDKIndexAndPackDownload(t *testing.T) {
	dfpZip := buildTestSDKZip(t, map[string]string{
		"device/test.h": "#define TEST_DEVICE 1\n",
		"startup.s":     ".global _start\n_start:\n",
	})
	splitZip := buildTestSDKZip(t, map[string]string{
		"device/split.h": "#define SPLIT_DEVICE 1\n",
	})
	splitAt := len(splitZip) / 2
	indexData, err := json.Marshal([]map[string]any{
		{
			"id":     "test-remote-dfp",
			"name":   "测试远程设备包",
			"vendor": "Test",
			"arch":   "cmsis-dfp",
			"targets": map[string]any{
				"TESTDEV": map[string]any{
					"header":      "device/test.h",
					"core":        "Cortex-M4",
					"gcc_startup": "startup.s",
					"arm_startup": "startup.s",
					"device":      "TESTDEV",
					"flash_kb":    64,
					"ram_kb":      16,
				},
			},
		},
		{
			"id":     "test-remote-split",
			"name":   "测试分段设备包",
			"vendor": "Test",
			"arch":   "cmsis-dfp",
			"targets": map[string]any{
				"TESTSPLIT": map[string]any{
					"header":      "device/split.h",
					"core":        "Cortex-M4",
					"gcc_startup": "startup.s",
					"device":      "TESTSPLIT",
					"flash_kb":    64,
					"ram_kb":      16,
				},
			},
		},
		{
			"id":         "test-remote-synth",
			"name":       "测试合成架构包",
			"vendor":     "Test",
			"arch":       "riscv-gcc",
			"hal_family": "riscv-gcc",
			"targets": map[string]any{
				"TESTRV": map[string]any{
					"header":      "device.h",
					"core":        "RISC-V",
					"gcc_startup": "startup_riscv.s",
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	if _, err := gw.Write(indexData); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}

	var dfpZipHits, splitZipHits, splitPartHits, synthZipHits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sdk/index.json.gz":
			w.Header().Set("Content-Type", "application/gzip")
			_, _ = w.Write(gzBuf.Bytes())
		case "/sdk/index.json":
			_, _ = w.Write(indexData)
		case "/sdk/packs/test-remote-dfp.zip":
			atomic.AddInt32(&dfpZipHits, 1)
			_, _ = w.Write(dfpZip)
		case "/sdk/packs/test-remote-split.zip":
			atomic.AddInt32(&splitZipHits, 1)
			http.NotFound(w, r)
		case "/sdk/packs/test-remote-split.zip.part01":
			atomic.AddInt32(&splitPartHits, 1)
			_, _ = w.Write(splitZip[:splitAt])
		case "/sdk/packs/test-remote-split.zip.part02":
			atomic.AddInt32(&splitPartHits, 1)
			_, _ = w.Write(splitZip[splitAt:])
		case "/sdk/packs/test-remote-synth.zip":
			atomic.AddInt32(&synthZipHits, 1)
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	t.Setenv("TILEMCU_SDK_CACHE_DIR", cacheDir)
	t.Setenv("TILEMCU_SDK_BASE_URL", srv.URL)
	ResetSDKPackCache()
	clearChipSDKSummaryCache()
	defer func() {
		ResetSDKPackCache()
		clearChipSDKSummaryCache()
	}()

	if err := ensureDesktopRemoteSDKIndexCached(); err != nil {
		t.Fatalf("ensure index: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, "index.json")); err != nil {
		t.Fatalf("index cache missing: %v", err)
	}
	packs := LoadSDKPacks()
	dfp := findSDKPackByID(packs, "test-remote-dfp")
	if dfp == nil {
		t.Fatal("remote DFP manifest not loaded into SDK catalogue")
	}
	if !sdkPackIsVirtual(dfp) {
		t.Fatal("remote pack should start as virtual before download")
	}
	// Preview/no-fetch mode must not trigger a network download.
	if entries, err := sdkPackListFilesOpts(dfp, false); err != nil || len(entries) != 0 {
		t.Fatalf("no-fetch listing = %v, %v; want empty nil", entries, err)
	}
	if atomic.LoadInt32(&dfpZipHits) != 0 {
		t.Fatal("no-fetch preview unexpectedly downloaded pack")
	}
	entries, err := sdkPackListFiles(dfp)
	if err != nil {
		t.Fatalf("download/list remote pack: %v", err)
	}
	if len(entries) == 0 || sdkCachePackDir(dfp.ID) == "" {
		t.Fatalf("remote pack was not extracted: entries=%v dir=%q", entries, sdkCachePackDir(dfp.ID))
	}
	if sdkPackIsVirtual(dfp) {
		t.Fatal("downloaded pack should no longer be virtual")
	}
	header, err := sdkPackReadFile(dfp, "device/test.h")
	if err != nil || !strings.Contains(string(header), "TEST_DEVICE") {
		t.Fatalf("read downloaded header = %q, %v", header, err)
	}
	if _, err := os.Stat(filepath.Join(sdkCachePackDir(dfp.ID), "manifest.json")); err != nil {
		t.Fatalf("cached pack missing manifest.json: %v", err)
	}
	if atomic.LoadInt32(&dfpZipHits) != 1 {
		t.Fatalf("dfp zip hits = %d, want 1", dfpZipHits)
	}

	split := findSDKPackByID(packs, "test-remote-split")
	if split == nil {
		t.Fatal("split remote manifest missing")
	}
	splitHeader, err := sdkPackReadFile(split, "device/split.h")
	if err != nil || !strings.Contains(string(splitHeader), "SPLIT_DEVICE") {
		t.Fatalf("read split pack header = %q, %v", splitHeader, err)
	}
	if atomic.LoadInt32(&splitZipHits) != 1 || atomic.LoadInt32(&splitPartHits) != 2 {
		t.Fatalf("split fetch counts zip=%d parts=%d, want 1 and 2", splitZipHits, splitPartHits)
	}

	synth := findSDKPackByID(packs, "test-remote-synth")
	if synth == nil || !sdkPackUsesSynthesizedSupport(synth) {
		t.Fatal("synthesized arch manifest missing or not detected")
	}
	if entries, err := sdkPackListFiles(synth); err != nil || len(entries) != 0 {
		t.Fatalf("synthesized pack listing = %v, %v", entries, err)
	}
	if atomic.LoadInt32(&synthZipHits) != 0 {
		t.Fatal("synthesized pack should never request a zip archive")
	}

	// Offline reload: the extracted pack and cached index remain usable without
	// any network access.
	srv.Close()
	t.Setenv("TILEMCU_SDK_BASE_URL", "http://127.0.0.1:1")
	ResetSDKPackCache()
	clearChipSDKSummaryCache()
	offlinePacks := LoadSDKPacks()
	offlineDFP := findSDKPackByID(offlinePacks, "test-remote-dfp")
	if offlineDFP == nil || sdkPackIsVirtual(offlineDFP) {
		t.Fatalf("offline cached pack not loaded as local: %+v", offlineDFP)
	}
	if data, err := sdkPackReadFile(offlineDFP, "device/test.h"); err != nil || !strings.Contains(string(data), "TEST_DEVICE") {
		t.Fatalf("offline cached header = %q, %v", data, err)
	}
}

func TestDesktopRemoteSDKIndexPlainJSONFallback(t *testing.T) {
	indexData := []byte(`[{"id":"test-plain-dfp","name":"测试明文索引","vendor":"Test","arch":"cmsis-dfp","targets":{"PLAIN":{"header":"device.h","core":"Cortex-M0"}}}]`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sdk/index.json":
			_, _ = w.Write(indexData)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	t.Setenv("TILEMCU_SDK_CACHE_DIR", cacheDir)
	t.Setenv("TILEMCU_SDK_BASE_URL", srv.URL)
	ResetSDKPackCache()
	defer ResetSDKPackCache()

	if err := ensureDesktopRemoteSDKIndexCached(); err != nil {
		t.Fatalf("fallback index fetch failed: %v", err)
	}
	p := findSDKPackByID(LoadSDKPacks(), "test-plain-dfp")
	if p == nil {
		t.Fatal("plain JSON remote catalogue entry not loaded")
	}
}
