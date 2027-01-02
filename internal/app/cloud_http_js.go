//go:build js

package app

import (
	"errors"
	"fmt"
	"syscall/js"
)

// cloudHTTPRequest sends one API request through the browser fetch API. It is
// intentionally implemented with syscall/js so the main WASM build keeps
// net/http and the TLS stack out of the binary.
func cloudHTTPRequest(method, fullURL, token string, body []byte) (int, []byte, error) {
	headers := js.Global().Get("Object").New()
	headers.Set("Accept", "application/json")
	headers.Set("Cache-Control", "no-store")
	if body != nil {
		headers.Set("Content-Type", "application/json")
	}
	if token != "" {
		headers.Set("Authorization", "Bearer "+token)
	}
	opts := js.Global().Get("Object").New()
	opts.Set("method", method)
	opts.Set("headers", headers)
	if body != nil {
		jsBody := js.Global().Get("Uint8Array").New(len(body))
		js.CopyBytesToJS(jsBody, body)
		opts.Set("body", jsBody)
	}
	opts.Set("mode", "cors")
	opts.Set("cache", "no-store")
	opts.Set("credentials", "omit")

	respVal, err := awaitBrowserPromise(js.Global().Call("fetch", fullURL, opts))
	if err != nil {
		return 0, nil, err
	}
	if respVal.Type() != js.TypeObject {
		return 0, nil, errors.New("云端返回了异常响应")
	}
	status := respVal.Get("status").Int()
	// 204 No Content 没有可读取的正文。
	if status == 204 {
		return status, nil, nil
	}
	bufVal, err := awaitBrowserPromise(respVal.Call("arrayBuffer"))
	if err != nil {
		return status, nil, fmt.Errorf("读取云端响应失败：%w", err)
	}
	if bufVal.Type() != js.TypeObject {
		return status, nil, nil
	}
	n := bufVal.Get("byteLength").Int()
	if n < 0 {
		n = 0
	}
	limit := maxCloudJSONResponse
	if method == "GET" && len(fullURL) > 0 && containsDownloadPath(fullURL) {
		limit = 32 * 1024 * 1024
	}
	if n > limit {
		return status, nil, errCloudResponseTooLarge
	}
	out := make([]byte, n)
	if n > 0 {
		js.CopyBytesToGo(out, js.Global().Get("Uint8Array").New(bufVal))
	}
	return status, out, nil
}

func cloudDownloadUpdateFile(fullURL, destPath string) error {
	return errors.New("网页版始终使用最新版本，无需下载安装包")
}

func containsDownloadPath(fullURL string) bool {
	const suffix = "/download"
	if len(fullURL) < len(suffix) {
		return false
	}
	return fullURL[len(fullURL)-len(suffix):] == suffix
}
