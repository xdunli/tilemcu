//go:build js

package main

import (
	"errors"
	"fmt"
	"syscall/js"
)

// loadLocaleBundleExternal fetches the language file over HTTP on the web
// build. It calls a page-level helper (assets/web_index.html) so the language
// packs stay outside the WASM module and are fetched on demand.
func loadLocaleBundleExternal(locale string) (*localeBundle, error) {
	canonical := normalizeLocale(locale)
	if canonical == "" {
		return nil, fmt.Errorf("不支持的语言代码：%s", locale)
	}
	fn := js.Global().Get("tilemcuFetchLocaleFile")
	if fn.Type() != js.TypeFunction {
		return nil, errors.New("页面未提供语言文件加载功能")
	}
	value, err := awaitBrowserPromise(fn.Invoke(canonical))
	if err != nil {
		return nil, fmt.Errorf("加载语言文件 %s 失败：%w", canonical, err)
	}
	if value.Type() != js.TypeString {
		return nil, fmt.Errorf("语言文件 %s 返回内容异常", canonical)
	}
	return loadLocaleBundleFromBytes(canonical, []byte(value.String()))
}
