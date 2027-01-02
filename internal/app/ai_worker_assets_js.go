//go:build ai_worker

package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"syscall/js"
)

var vendorChipCatalogTSV, stm32ChipCatalogTSV string
var oledHZK16Data []byte

var (
	aiWorkerChunkMu   sync.Mutex
	aiWorkerChunkDone = map[string]bool{}
)

// Worker builds populate the catalog variables from lazy chunks at runtime.
func ensureChipCatalogResources() {}

func readEmbeddedLazyStringChunk(kind string) ([]byte, error) {
	return nil, errLazyStringChunkMissing
}

func readPreloadedCoreCatalogText() string {
	v := js.Global().Get("__tilemcuCoreCatalogText")
	if v.Type() == js.TypeString {
		return v.String()
	}
	return ""
}

func lazyAssetIsLoaded(kind string) bool {
	if kind == lazyAssetKindAIPrompts || kind == lazyAssetKindProjectTemplates {
		return lazyStringChunkLoaded(kind)
	}
	if kind == lazyAssetKindChipCatalog {
		aiWorkerChunkMu.Lock()
		defer aiWorkerChunkMu.Unlock()
		return aiWorkerChunkDone[kind]
	}
	return false
}

func fetchLazyAssetChunk(kind string) ([]byte, error) {
	fn := js.Global().Get("tilemcuLoadAssetChunk")
	if fn.Type() != js.TypeFunction {
		return nil, errors.New("AI 资源加载入口不可用")
	}
	value, err := awaitBrowserPromise(fn.Invoke(kind))
	if err != nil {
		return nil, err
	}
	if value.Type() != js.TypeObject {
		return nil, errors.New("AI 资源分块返回格式异常")
	}
	n := value.Get("byteLength").Int()
	if n <= 0 {
		return nil, errors.New("AI 资源分块内容为空")
	}
	out := make([]byte, n)
	js.CopyBytesToGo(out, js.Global().Get("Uint8Array").New(value))
	return out, nil
}

func applyLazyAssetChunk(kind string, raw []byte) error {
	switch kind {
	case lazyAssetKindAIPrompts, lazyAssetKindProjectTemplates:
		return applyLazyStringChunk(kind, raw)
	case lazyAssetKindChipCatalog:
		var payload struct {
			Vendor string `json:"vendor"`
			STM32  string `json:"stm32"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			return fmt.Errorf("解析芯片目录失败：%w", err)
		}
		if payload.Vendor == "" && payload.STM32 == "" {
			return errors.New("芯片目录内容为空")
		}
		vendorChipCatalogTSV = payload.Vendor
		stm32ChipCatalogTSV = payload.STM32
		reloadChipCatalogData()
		return nil
	default:
		return fmt.Errorf("AI Worker 不支持的资源分块：%s", kind)
	}
}

func ensureAIWorkerChunk(kind string) error {
	aiWorkerChunkMu.Lock()
	done := aiWorkerChunkDone[kind]
	aiWorkerChunkMu.Unlock()
	if done {
		return nil
	}
	if kind == lazyAssetKindAIPrompts || kind == lazyAssetKindProjectTemplates {
		if lazyStringChunkLoaded(kind) {
			return nil
		}
	}
	raw, err := fetchLazyAssetChunk(kind)
	if err == nil {
		err = applyLazyAssetChunk(kind, raw)
	}
	if err != nil {
		return fmt.Errorf("加载资源分块 %s 失败：%w", kind, err)
	}
	aiWorkerChunkMu.Lock()
	aiWorkerChunkDone[kind] = true
	aiWorkerChunkMu.Unlock()
	return nil
}

func awaitLazyAsset(kind string) error {
	return ensureAIWorkerChunk(kind)
}

func requestLazyAsset(kind string, cb func(error)) {
	go func() {
		err := ensureAIWorkerChunk(kind)
		if cb != nil {
			cb(err)
		}
	}()
}

func ensureAIWorkerAssets() error {
	for _, kind := range []string{
		lazyAssetKindChipCatalog,
		lazyAssetKindAIPrompts,
		lazyAssetKindProjectTemplates,
	} {
		if err := ensureAIWorkerChunk(kind); err != nil {
			return err
		}
	}
	return nil
}
