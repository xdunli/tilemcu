//go:build js

package app

import (
	"encoding/json"
	"strings"
	"syscall/js"
)

func loadBrowserSDKPacks() []*SDKPack {
	fn := js.Global().Get("tilemcuGetSDKIndex")
	if fn.Type() != js.TypeFunction {
		return nil
	}
	raw := fn.Invoke().String()
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
	if raw == "" {
		return nil
	}
	var list []SDKPack
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil
	}
	out := make([]*SDKPack, 0, len(list))
	for i := range list {
		p := normalizeSDKPack(&list[i])
		if p != nil {
			out = append(out, p)
		}
	}
	return out
}

// Desktop-only SDK cache/download hooks are no-ops in the browser build,
// which uses tilemcuFetchSDKPack and IndexedDB-backed memory packs instead.
func sdkCacheDir() string { return "" }

func sdkCachePackDir(id string) string { return "" }

func loadDesktopRemoteSDKIndexPacks(seen map[string]bool) []*SDKPack { return nil }

func ensureDesktopSDKPack(pack *SDKPack) error { return nil }

func ensureDesktopRemoteSDKIndexCached() error { return nil }
