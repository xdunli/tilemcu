//go:build js

package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"path"
	"sync"
	"syscall/js"
)

func isBrowserRuntime() bool { return true }

func awaitBrowserPromise(promise js.Value) (js.Value, error) {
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
	out := <-ch
	return out.value, out.err
}

func decodeBrowserPickResult(value js.Value) (string, []ImportInput, error) {
	if value.Type() == js.TypeNull || value.Type() == js.TypeUndefined {
		return "", nil, nil
	}
	name := ""
	if v := value.Get("name"); v.Type() == js.TypeString {
		name = v.String()
	}
	filesVal := value.Get("files")
	if filesVal.Type() != js.TypeObject {
		return name, nil, nil
	}
	n := filesVal.Length()
	files := make([]ImportInput, 0, n)
	for i := 0; i < n; i++ {
		item := filesVal.Index(i)
		p := ""
		if v := item.Get("path"); v.Type() == js.TypeString {
			p = v.String()
		}
		b64 := ""
		if v := item.Get("data"); v.Type() == js.TypeString {
			b64 = v.String()
		}
		if p == "" || b64 == "" {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return "", nil, fmt.Errorf("读取文件内容失败：%s", p)
		}
		files = append(files, ImportInput{Path: p, Data: raw})
	}
	return name, files, nil
}

// browserPickProjectFolder opens the page's folder picker and returns the
// selected files as in-memory relative paths. A nil files slice with nil error
// means the user cancelled the picker.
func browserPickProjectFolder() (string, []ImportInput, error) {
	fn := js.Global().Get("tilemcuPickProjectFolder")
	if fn.Type() != js.TypeFunction {
		return "", nil, errors.New("页面还未准备好文件夹选择功能，请刷新页面后重试")
	}
	value, err := awaitBrowserPromise(fn.Invoke())
	if err != nil {
		return "", nil, err
	}
	return decodeBrowserPickResult(value)
}

// browserPickSingleFile opens the page's file picker and returns the selected
// file name and bytes. Empty name with nil error means cancelled.
func browserPickSingleFile(accept string) (string, []byte, error) {
	fn := js.Global().Get("tilemcuPickFiles")
	if fn.Type() != js.TypeFunction {
		return "", nil, errors.New("页面还未准备好文件选择功能，请刷新页面后重试")
	}
	value, err := awaitBrowserPromise(js.Global().Call("tilemcuPickFiles", accept, false))
	if err != nil {
		return "", nil, err
	}
	name, files, err := decodeBrowserPickResult(value)
	if err != nil {
		return "", nil, err
	}
	if len(files) == 0 {
		return "", nil, nil
	}
	base := path.Base(files[0].Path)
	if name != "" {
		base = path.Base(name)
	}
	return base, files[0].Data, nil
}

// browserPickMultipleFiles opens the page's file picker for several files.
func browserPickMultipleFiles(accept string, multiple bool) ([]ImportInput, error) {
	fn := js.Global().Get("tilemcuPickFiles")
	if fn.Type() != js.TypeFunction {
		return nil, errors.New("页面还未准备好文件选择功能，请刷新页面后重试")
	}
	value, err := awaitBrowserPromise(js.Global().Call("tilemcuPickFiles", accept, multiple))
	if err != nil {
		return nil, err
	}
	_, files, err := decodeBrowserPickResult(value)
	if err != nil {
		return nil, err
	}
	return files, nil
}

// browserDownloadFile triggers a browser download for generated artifacts.
func browserDownloadFile(filename string, raw []byte, mime string) bool {
	fn := js.Global().Get("tilemcuDownloadFile")
	if fn.Type() != js.TypeFunction {
		return false
	}
	return fn.Invoke(filename, base64.StdEncoding.EncodeToString(raw), mime).Bool()
}

const browserAutoSaveKey = "tilemcu.autosave.v1"

func browserSaveAutoSaveDraft(raw []byte) error {
	storage := js.Global().Get("tilemcuStorage")
	if storage.Type() != js.TypeObject {
		return errors.New("页面存储尚未就绪")
	}
	if !storage.Call("set", browserAutoSaveKey, string(raw)).Bool() {
		return errors.New("本机存储空间不足")
	}
	return nil
}

func browserLoadAutoSaveDraft() ([]byte, error) {
	storage := js.Global().Get("tilemcuStorage")
	if storage.Type() != js.TypeObject {
		return nil, errors.New("页面存储尚未就绪")
	}
	raw := storage.Call("get", browserAutoSaveKey)
	if raw.Type() != js.TypeString || raw.String() == "" {
		return nil, errors.New("没有恢复草稿")
	}
	return []byte(raw.String()), nil
}

func browserRemoveAutoSaveDraft() {
	storage := js.Global().Get("tilemcuStorage")
	if storage.Type() == js.TypeObject {
		storage.Call("remove", browserAutoSaveKey)
	}
}
