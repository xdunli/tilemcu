package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestRefreshDesktopSDKIndexForResolutionRefreshesStaleCache(t *testing.T) {
	const newIndex = `[{"id":"test-refreshed-pack","name":"刷新后的支持包","vendor":"Test","series":"STM32F4","hal_family":"stm32f4xx","targets":{"STM32F407xx":{"header":"device.h","core":"Cortex-M4"}}}]`
	var indexHits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sdk/index.json":
			atomic.AddInt32(&indexHits, 1)
			_, _ = w.Write([]byte(newIndex))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	t.Setenv("TILEMCU_SDK_CACHE_DIR", cacheDir)
	t.Setenv("TILEMCU_SDK_BASE_URL", srv.URL)
	stale := []byte(`[{"id":"test-stale-pack","name":"旧缓存包","vendor":"Test","series":"STM32F4","hal_family":"stm32f4xx","targets":{"STM32F407xx":{"header":"device.h","core":"Cortex-M4"}}}]`)
	if err := os.WriteFile(filepath.Join(cacheDir, "index.json"), stale, 0o644); err != nil {
		t.Fatal(err)
	}
	ResetSDKPackCache()
	clearChipSDKSummaryCache()
	defer func() {
		ResetSDKPackCache()
		clearChipSDKSummaryCache()
	}()

	if err := refreshDesktopSDKIndexForResolution(); err != nil {
		t.Fatalf("刷新失败：%v", err)
	}
	if atomic.LoadInt32(&indexHits) == 0 {
		t.Fatal("缓存存在时没有重新请求 SDK 目录")
	}
	packs := LoadSDKPacks()
	if findSDKPackByID(packs, "test-refreshed-pack") == nil {
		t.Fatal("刷新后未加载新的支持包清单")
	}
	if findSDKPackByID(packs, "test-stale-pack") != nil {
		t.Fatal("刷新后仍带着过期缓存支持包")
	}
}
