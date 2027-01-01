package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
)

// Large C templates, AI system prompts, preset project graphs and peripheral
// driver templates are stored in separate lazy chunks. Callers read them via
// lazyChunkString at use time (never in package-level variable initializers),
// so the browser build only needs the chunk to be loaded before the feature
// that consumes it runs. Desktop builds read the embedded JSON on first use.
var (
	lazyStringMu     sync.RWMutex
	lazyStringChunks = map[string]map[string]string{}
)

func applyLazyStringChunk(kind string, raw []byte) error {
	var payload map[string]string
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("解析资源分块 %s 失败：%w", kind, err)
	}
	if len(payload) == 0 {
		return fmt.Errorf("资源分块 %s 内容为空", kind)
	}
	lazyStringMu.Lock()
	lazyStringChunks[kind] = payload
	lazyStringMu.Unlock()
	return nil
}

func lazyStringChunkLoaded(kind string) bool {
	if !isBrowserRuntime() {
		return true
	}
	lazyStringMu.RLock()
	_, ok := lazyStringChunks[kind]
	lazyStringMu.RUnlock()
	return ok
}

// lazyChunkString returns one string from a lazy chunk. In desktop builds the
// embedded JSON is loaded on first access; in browser builds it returns ""
// until applyLazyAssetChunk has populated the chunk (callers gate UI/actions).
func lazyChunkString(kind, key string) string {
	lazyStringMu.RLock()
	chunk := lazyStringChunks[kind]
	if chunk != nil {
		value := chunk[key]
		lazyStringMu.RUnlock()
		return value
	}
	lazyStringMu.RUnlock()

	raw, err := readEmbeddedLazyStringChunk(kind)
	if err != nil || len(raw) == 0 {
		return ""
	}
	if err := applyLazyStringChunk(kind, raw); err != nil {
		return ""
	}
	lazyStringMu.RLock()
	value := lazyStringChunks[kind][key]
	lazyStringMu.RUnlock()
	return value
}

var errLazyStringChunkMissing = errors.New("当前环境没有可用的内嵌资源分块")
