//go:build js

package resources

import "fmt"

// ReadEmbeddedLazyStringChunk is a no-op on js/wasm: browser builds populate
// lazy chunks through fetchLazyAssetChunk / applyLazyAssetChunk instead.
func ReadEmbeddedLazyStringChunk(kind string) ([]byte, error) {
	return nil, fmt.Errorf("当前环境没有可用的内嵌资源分块：%s", kind)
}
