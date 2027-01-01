//go:build js

package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"
	"syscall/js"
)

func isBrowserRuntime() bool { return true }

// browserPageURL returns the current page URL for AI diagnostic records. It
// distinguishes file:// (no same-origin AI proxy possible) from HTTP servers.
func browserPageURL() string {
	if v := js.Global().Get("tilemcuMainPageURL"); v.Type() == js.TypeString && v.String() != "" {
		return v.String()
	}
	loc := js.Global().Get("location")
	if loc.Type() == js.TypeObject {
		if h := loc.Get("href"); h.Type() == js.TypeString {
			return h.String()
		}
	}
	return ""
}

// browserInstallAppPrompt asks the web shell to show the browser's PWA
// install prompt. It returns true when the prompt was actually displayed.
func browserInstallAppPrompt() bool {
	fn := js.Global().Get("tilemcuInstallApp")
	if fn.Type() != js.TypeFunction {
		return false
	}
	return fn.Invoke().Bool()
}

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

// browserStartProjectFolderPick invokes the page's folder picker synchronously
// so the browser still sees the click as a user gesture. The returned promise
// must be awaited from a goroutine with browserAwaitProjectFolderPick; calling
// the picker from a goroutine loses the user activation in real browsers and
// makes the dialog silently fail to open.
type browserPickPromise struct{ value js.Value }

func browserStartProjectFolderPick() (browserPickPromise, error) {
	fn := js.Global().Get("tilemcuPickProjectFolder")
	if fn.Type() != js.TypeFunction {
		return browserPickPromise{}, errors.New("页面还未准备好文件夹选择功能，请刷新页面后重试")
	}
	return browserPickPromise{value: fn.Invoke()}, nil
}

func browserAwaitProjectFolderPick(promise browserPickPromise) (string, []ImportInput, error) {
	value, err := awaitBrowserPromise(promise.value)
	if err != nil {
		return "", nil, err
	}
	return decodeBrowserPickResult(value)
}

// browserStartSingleFilePick and browserStartMultipleFilesPick follow the same
// invoke-now/await-later rule as browserStartProjectFolderPick.
func browserStartSingleFilePick(accept string) (browserPickPromise, error) {
	fn := js.Global().Get("tilemcuPickFiles")
	if fn.Type() != js.TypeFunction {
		return browserPickPromise{}, errors.New("页面还未准备好文件选择功能，请刷新页面后重试")
	}
	return browserPickPromise{value: fn.Invoke(accept, false)}, nil
}

func browserStartRawFilePick(accept string) (browserPickPromise, error) {
	fn := js.Global().Get("tilemcuPickRawFile")
	if fn.Type() != js.TypeFunction {
		return browserPickPromise{}, errors.New("页面还未准备好文件选择功能，请刷新页面后重试")
	}
	return browserPickPromise{value: fn.Invoke(accept)}, nil
}

func browserAwaitSingleFilePick(promise browserPickPromise) (string, []byte, error) {
	value, err := awaitBrowserPromise(promise.value)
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

func browserStartMultipleFilesPick(accept string, multiple bool) (browserPickPromise, error) {
	fn := js.Global().Get("tilemcuPickFiles")
	if fn.Type() != js.TypeFunction {
		return browserPickPromise{}, errors.New("页面还未准备好文件选择功能，请刷新页面后重试")
	}
	return browserPickPromise{value: fn.Invoke(accept, multiple)}, nil
}

func browserAwaitMultipleFilesPick(promise browserPickPromise) ([]ImportInput, error) {
	value, err := awaitBrowserPromise(promise.value)
	if err != nil {
		return nil, err
	}
	_, files, err := decodeBrowserPickResult(value)
	if err != nil {
		return nil, err
	}
	return files, nil
}

// browserAbsoluteURL resolves a same-origin path against the current page so
// the Go HTTP client (which requires an absolute URL) can reach a same-origin
// helper endpoint without triggering cross-origin preflight.
func browserAbsoluteURL(p string) string {
	p = strings.TrimSpace(p)
	if strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://") {
		return p
	}
	loc := js.Global().Get("location")
	origin := ""
	if loc.Type() == js.TypeObject {
		if v := loc.Get("origin"); v.Type() == js.TypeString {
			origin = v.String()
		}
	}
	if origin == "" {
		return p
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return origin + p
}

// browserPickProjectFolder opens the page's folder picker and waits for the
// selected files. Prefer the Start/Await pair in UI callbacks to preserve the
// user gesture; this combined helper remains for non-UI callers.
func browserPickProjectFolder() (string, []ImportInput, error) {
	promise, err := browserStartProjectFolderPick()
	if err != nil {
		return "", nil, err
	}
	return browserAwaitProjectFolderPick(promise)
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
const browserConfigKeyPrefix = "tilemcu.config.v1."

// browserConfigGet/Set/Remove persist small per-user settings (AI service
// configuration, display preferences, chip history) in localStorage. The
// browser's Go filesystem is read-only, so os.WriteFile would always fail
// there and settings would silently fall back to defaults on every reload.
func browserConfigGet(name string) ([]byte, bool) {
	storage := js.Global().Get("tilemcuStorage")
	if storage.Type() != js.TypeObject {
		return nil, false
	}
	raw := storage.Call("get", browserConfigKeyPrefix+name)
	if raw.Type() != js.TypeString || raw.String() == "" {
		return nil, false
	}
	return []byte(raw.String()), true
}

func browserConfigSet(name string, raw []byte) error {
	storage := js.Global().Get("tilemcuStorage")
	if storage.Type() != js.TypeObject {
		return errors.New("页面存储尚未就绪")
	}
	if !storage.Call("set", browserConfigKeyPrefix+name, string(raw)).Bool() {
		return errors.New("浏览器本机存储不可用或空间不足")
	}
	return nil
}

func browserConfigRemove(name string) {
	storage := js.Global().Get("tilemcuStorage")
	if storage.Type() == js.TypeObject {
		storage.Call("remove", browserConfigKeyPrefix+name)
	}
}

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
