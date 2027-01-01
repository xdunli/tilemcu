//go:build js

package i18n

import (
	"errors"
	"fmt"
	"sync"
	"syscall/js"
)

// LoadLocaleBundleExternal fetches the language file over HTTP on the web
// build. It calls a page-level helper (assets/web_index.html) so the language
// packs stay outside the WASM module and are fetched on demand.
func LoadLocaleBundleExternal(locale string) (*LocaleBundle, error) {
	canonical := NormalizeLocale(locale)
	if canonical == "" {
		return nil, fmt.Errorf("不支持的语言代码：%s", locale)
	}
	fn := js.Global().Get("tilemcuFetchLocaleFile")
	if fn.Type() != js.TypeFunction {
		return nil, errors.New("页面未提供语言文件加载功能")
	}
	value, err := awaitPromise(fn.Invoke(canonical))
	if err != nil {
		return nil, fmt.Errorf("加载语言文件 %s 失败：%w", canonical, err)
	}
	if value.Type() != js.TypeString {
		return nil, fmt.Errorf("语言文件 %s 返回内容异常", canonical)
	}
	return LoadLocaleBundleFromBytes(canonical, []byte(value.String()))
}

func awaitPromise(promise js.Value) (js.Value, error) {
	ch := make(chan struct {
		value js.Value
		err   error
	}, 1)
	var once sync.Once
	var resolveFn, rejectFn js.Func
	release := func() {
		once.Do(func() {
			resolveFn.Release()
			rejectFn.Release()
		})
	}
	resolveFn = js.FuncOf(func(_ js.Value, args []js.Value) any {
		var v js.Value
		if len(args) > 0 {
			v = args[0]
		}
		release()
		ch <- struct {
			value js.Value
			err   error
		}{value: v}
		return nil
	})
	rejectFn = js.FuncOf(func(_ js.Value, args []js.Value) any {
		msg := "操作失败"
		if len(args) > 0 {
			reason := args[0]
			if reason.Type() == js.TypeObject {
				if m := reason.Get("message"); m.Type() == js.TypeString && m.String() != "" {
					msg = m.String()
				} else {
					msg = reason.String()
				}
			} else if reason.Type() == js.TypeString {
				msg = reason.String()
			}
		}
		release()
		ch <- struct {
			value js.Value
			err   error
		}{err: errors.New(msg)}
		return nil
	})
	promise.Call("then", resolveFn, rejectFn)
	res := <-ch
	return res.value, res.err
}
