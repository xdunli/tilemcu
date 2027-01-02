//go:build !js

package app

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeTestZipBytes(t *testing.T, files map[string]string) []byte {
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

func makeTestTarGzBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		hdr := &tar.Header{
			Name: name,
			Mode: 0o644,
			Size: int64(len(content)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDesktopSDKDualSourceOfficialWithSHA256AndGitHubStrip(t *testing.T) {
	tarBytes := makeTestTarGzBytes(t, map[string]string{
		"STM32CubeF1-1.8.6/LICENSE.md":                            "ST BSD-3-Clause\n",
		"STM32CubeF1-1.8.6/Drivers/STM32F1xx_HAL_Driver/Src/a.c": "int a = 1;\n",
	})
	sum := sha256.Sum256(tarBytes)
	wantSHA := hex.EncodeToString(sum[:])

	upstreamHits := 0
	cloudHits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/upstream/STM32CubeF1-1.8.6.tar.gz":
			upstreamHits++
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(tarBytes)
		default:
			cloudHits++
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	t.Setenv("TILEMCU_SDK_CACHE_DIR", cacheDir)
	t.Setenv("TILEMCU_SDK_BASE_URL", srv.URL)
	t.Setenv("TILEMCU_SDK_SOURCE_MODE", "official-only")

	pack := &SDKPack{
		ID:              "test-stm32f1-upstream",
		Name:            "STM32CubeF1",
		UpstreamURL:     srv.URL + "/upstream/STM32CubeF1-1.8.6.tar.gz",
		UpstreamVersion: "1.8.6",
		UpstreamSHA256:  wantSHA,
	}
	if err := ensureDesktopSDKPack(pack); err != nil {
		t.Fatalf("official-only download failed: %v", err)
	}
	if upstreamHits != 1 || cloudHits != 0 {
		t.Fatalf("expected upstream=1 cloud=0, got upstream=%d cloud=%d", upstreamHits, cloudHits)
	}
	gotLicense, err := os.ReadFile(filepath.Join(cacheDir, pack.ID, "LICENSE.md"))
	if err != nil || string(gotLicense) != "ST BSD-3-Clause\n" {
		t.Fatalf("missing or altered LICENSE.md after strip: err=%v content=%q", err, string(gotLicense))
	}
	gotSrc, err := os.ReadFile(filepath.Join(cacheDir, pack.ID, "Drivers", "STM32F1xx_HAL_Driver", "Src", "a.c"))
	if err != nil || string(gotSrc) != "int a = 1;\n" {
		t.Fatalf("missing or altered source after strip: err=%v content=%q", err, string(gotSrc))
	}
}

func TestDesktopSDKDualSourceRejectsSHA256Mismatch(t *testing.T) {
	zipBytes := makeTestZipBytes(t, map[string]string{
		"LICENSE.txt": "Vendor License\n",
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(zipBytes)
	}))
	defer srv.Close()

	t.Setenv("TILEMCU_SDK_CACHE_DIR", t.TempDir())
	t.Setenv("TILEMCU_SDK_SOURCE_MODE", "official-only")

	pack := &SDKPack{
		ID:             "test-bad-sha",
		Name:           "BadSHA",
		UpstreamURL:    srv.URL + "/pack.zip",
		UpstreamSHA256: "0000000000000000000000000000000000000000000000000000000000000000",
	}
	err := ensureDesktopSDKPack(pack)
	if err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("expected SHA-256 mismatch error, got: %v", err)
	}
}

func TestDesktopSDKDualSourceCloudFallbackToOfficial(t *testing.T) {
	zipBytes := makeTestZipBytes(t, map[string]string{
		"Drivers/CMSIS/LICENSE.txt": "ARM Apache-2.0\n",
	})
	cloudHits := 0
	upstreamHits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/sdk/packs/") {
			cloudHits++
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/vendor/pack.pack" {
			upstreamHits++
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(zipBytes)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	t.Setenv("TILEMCU_SDK_CACHE_DIR", cacheDir)
	t.Setenv("TILEMCU_SDK_BASE_URL", srv.URL)
	t.Setenv("TILEMCU_SDK_SOURCE_MODE", "cloud")

	pack := &SDKPack{
		ID:          "test-fallback-pack",
		Name:        "FallbackPack",
		UpstreamURL: srv.URL + "/vendor/pack.pack",
	}
	if err := ensureDesktopSDKPack(pack); err != nil {
		t.Fatalf("cloud->official fallback failed: %v", err)
	}
	if cloudHits == 0 || upstreamHits != 1 {
		t.Fatalf("expected cloud>0 and upstream=1, got cloud=%d upstream=%d", cloudHits, upstreamHits)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, pack.ID, "Drivers", "CMSIS", "LICENSE.txt")); err != nil {
		t.Fatalf("expected extracted vendor LICENSE.txt: %v", err)
	}
}
