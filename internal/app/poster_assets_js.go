//go:build js

package app

import (
	"errors"
	"fmt"
	"strings"
	"syscall/js"
)

// readPosterAsset fetches a poster image/font from web/chunks/poster/ on
// demand. The browser bundle previously embedded ~900 KB of already-compressed
// JPG/PNG/TTF data in tilemcu.wasm; keeping it in the lazy chunk directory
// shrinks the main module and avoids paying for poster assets at startup.
func readPosterAsset(name string) ([]byte, error) {
	base := name
	if i := strings.LastIndexByte(base, '/'); i >= 0 {
		base = base[i+1:]
	}
	fn := js.Global().Get("tilemcuLoadPosterAsset")
	if fn.Type() != js.TypeFunction {
		return nil, errors.New("页面未提供海报资源加载功能，请刷新页面")
	}
	value, err := awaitBrowserPromise(fn.Invoke(base))
	if err != nil {
		msg := err.Error()
		lower := strings.ToLower(msg)
		if strings.Contains(lower, "failed to fetch") || strings.Contains(lower, "networkerror") || strings.Contains(lower, "load failed") || strings.Contains(lower, "http ") || strings.Contains(lower, "海报资源") {
			return nil, fmt.Errorf("无法获取海报资源（%s）：请确认网页版通过 HTTP/HTTPS 访问、站点已完整上传 web/chunks/poster 目录且网络正常", base)
		}
		return nil, err
	}
	if value.Type() != js.TypeObject {
		return nil, errors.New("海报资源返回格式异常")
	}
	n := value.Get("byteLength").Int()
	if n <= 0 {
		return nil, errors.New("海报资源内容为空")
	}
	out := make([]byte, n)
	js.CopyBytesToGo(out, js.Global().Get("Uint8Array").New(value))
	return out, nil
}
