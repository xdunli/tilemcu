package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Lazy browser asset runtime. Asset kinds live in lazy_asset_kinds.go so the
// lazy codegen WASM worker can share them without compiling the UI loader.

type lazyAssetRuntimeState struct {
	loaded  bool
	loading bool
	err     error
	waiters []func(error)
}

var (
	lazyAssetRuntimeMu     sync.Mutex
	lazyAssetRuntimeStates = map[string]*lazyAssetRuntimeState{}
)

func lazyAssetRuntimeLocked(kind string) *lazyAssetRuntimeState {
	st := lazyAssetRuntimeStates[kind]
	if st == nil {
		st = &lazyAssetRuntimeState{}
		lazyAssetRuntimeStates[kind] = st
	}
	return st
}

func lazyAssetIsLoaded(kind string) bool {
	if !isBrowserRuntime() {
		return true
	}
	lazyAssetRuntimeMu.Lock()
	defer lazyAssetRuntimeMu.Unlock()
	return lazyAssetRuntimeLocked(kind).loaded
}

func lazyAssetIsLoading(kind string) bool {
	if !isBrowserRuntime() {
		return false
	}
	lazyAssetRuntimeMu.Lock()
	defer lazyAssetRuntimeMu.Unlock()
	return lazyAssetRuntimeLocked(kind).loading
}

func lazyAssetError(kind string) error {
	if !isBrowserRuntime() {
		return nil
	}
	lazyAssetRuntimeMu.Lock()
	defer lazyAssetRuntimeMu.Unlock()
	return lazyAssetRuntimeLocked(kind).err
}

func clearLazyAssetError(kind string) {
	if !isBrowserRuntime() {
		return
	}
	lazyAssetRuntimeMu.Lock()
	lazyAssetRuntimeLocked(kind).err = nil
	lazyAssetRuntimeMu.Unlock()
}

// requestLazyAsset starts fetching/applying one chunk (or joins an in-flight
// load) and invokes cb when it finishes. It never blocks the UI goroutine.
func requestLazyAsset(kind string, cb func(error)) {
	if !isBrowserRuntime() {
		if cb != nil {
			cb(nil)
		}
		return
	}
	lazyAssetRuntimeMu.Lock()
	st := lazyAssetRuntimeLocked(kind)
	if st.loaded {
		lazyAssetRuntimeMu.Unlock()
		if cb != nil {
			cb(nil)
		}
		return
	}
	if cb != nil {
		st.waiters = append(st.waiters, cb)
	}
	if st.loading {
		lazyAssetRuntimeMu.Unlock()
		return
	}
	st.loading = true
	st.err = nil
	lazyAssetRuntimeMu.Unlock()

	go func() {
		data, err := fetchLazyAssetChunk(kind)
		if err == nil {
			err = applyLazyAssetChunk(kind, data)
		}
		if err != nil {
			err = fmt.Errorf("加载资源分块 %s 失败：%w", kind, err)
		}
		lazyAssetRuntimeMu.Lock()
		st := lazyAssetRuntimeLocked(kind)
		st.loading = false
		if err == nil {
			st.loaded = true
			st.err = nil
		} else {
			st.err = err
		}
		waiters := st.waiters
		st.waiters = nil
		lazyAssetRuntimeMu.Unlock()
		for _, w := range waiters {
			if w != nil {
				w(err)
			}
		}
	}()
}

// awaitLazyAsset blocks the calling goroutine (not the JS event loop) until
// the chunk is loaded. Only call it from background goroutines such as export
// tasks, never from a UI render/callback path.
func awaitLazyAsset(kind string) error {
	if !isBrowserRuntime() {
		return nil
	}
	ch := make(chan error, 1)
	requestLazyAsset(kind, func(err error) { ch <- err })
	return <-ch
}

// requestBrowserAsset starts a lazy chunk load once and schedules a redraw
// when it completes. If a previous attempt failed it waits for an explicit
// retryBrowserAsset call instead of flooding retries on every frame.
func (a *App) requestBrowserAsset(kind string) {
	if !isBrowserRuntime() || lazyAssetIsLoaded(kind) || lazyAssetIsLoading(kind) || lazyAssetError(kind) != nil {
		return
	}
	requestLazyAsset(kind, func(err error) {
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if err != nil {
				a.status = "加载后台资源失败：" + err.Error()
				a.redraw()
				return
			}
			a.invalidateProjectCaches()
			a.redraw()
		})
	})
}

func (a *App) retryBrowserAsset(kind string) {
	if !isBrowserRuntime() {
		return
	}
	clearLazyAssetError(kind)
	a.requestBrowserAsset(kind)
	a.redraw()
}

var (
	browserSDKIndexRetryMu   sync.Mutex
	browserSDKIndexRetryLast time.Time
)

const browserSDKIndexAutoRetryInterval = 5 * time.Second

// retryBrowserSDKIndexOnDemand asks for the SDK catalogue again when a
// previous attempt failed or was never made. Explicit user operations pass
// force=true so they always get a fresh request; repeated UI frames share a
// short cooldown so an offline machine is not flooded with requests.
func (a *App) retryBrowserSDKIndexOnDemand(force bool) {
	if !isBrowserRuntime() || lazyAssetIsLoaded(lazyAssetKindSDKIndex) || lazyAssetIsLoading(lazyAssetKindSDKIndex) {
		return
	}
	now := time.Now()
	browserSDKIndexRetryMu.Lock()
	if !force && !browserSDKIndexRetryLast.IsZero() && now.Sub(browserSDKIndexRetryLast) < browserSDKIndexAutoRetryInterval {
		browserSDKIndexRetryMu.Unlock()
		return
	}
	browserSDKIndexRetryLast = now
	browserSDKIndexRetryMu.Unlock()
	clearLazyAssetError(lazyAssetKindSDKIndex)
	a.requestBrowserAsset(lazyAssetKindSDKIndex)
}

// projectNeedsHZK reports whether any OLED block contains non-ASCII text or
// characters that require the 16x16 GB2312 bitmap font chunk.
func projectNeedsHZK(p *Project) bool {
	if p == nil {
		return false
	}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil {
				continue
			}
			typ := strings.ToLower(strings.TrimSpace(b.Type))
			switch typ {
			case "oled.show", "component.write":
				if textNeedsHZK(b.Params["text"]) {
					return true
				}
			case "oled.font_chars":
				if textNeedsHZK(b.Params["chars"]) {
					return true
				}
			}
		}
	}
	return false
}

func textNeedsHZK(s string) bool {
	for _, r := range s {
		if r >= 0x80 {
			return true
		}
	}
	return false
}

// projectNeedsC51Codegen reports whether code generation for p relies on the
// C51 adapter templates (split into codegen_extras on browser builds).
func projectNeedsC51Codegen(p *Project) bool {
	if p == nil {
		return false
	}
	if chip := ChipByName(p.Chip); chip != nil && (chipIs8051(chip.Core) || strings.Contains(strings.ToUpper(chip.Name), "STC") || strings.Contains(strings.ToUpper(chip.Name), "8051")) {
		return true
	}
	return false
}

// projectNeedsCodegenExtras reports whether an export/generation needs the
// target-specific template chunk (C51, WASM simulation, RT-Thread).
func projectNeedsCodegenExtras(p *Project, opts ExportOptions) bool {
	return opts.WasmSim || opts.RTThread || projectNeedsC51Codegen(p)
}

// awaitBrowserCodegenAssets ensures chunks required to generate code/export are
// present. Called inside export goroutines on the browser build.
func awaitBrowserCodegenAssets(p *Project, opts ExportOptions) error {
	if !isBrowserRuntime() {
		return nil
	}
	if p == nil || !fallbackSDKResolvesChipName(p.Chip) {
		if err := awaitLazyAsset(lazyAssetKindSDKIndex); err != nil {
			return err
		}
	}
	if err := awaitLazyAsset(lazyAssetKindTemplates); err != nil {
		return err
	}
	if usesSPLF1Fallback(p) {
		if err := awaitLazyAsset(lazyAssetKindSPLF1); err != nil {
			return err
		}
	}
	if err := awaitLazyAsset(lazyAssetKindCodegenTemplates); err != nil {
		return err
	}
	if projectNeedsCodegenExtras(p, opts) {
		if err := awaitLazyAsset(lazyAssetKindCodegenExtras); err != nil {
			return err
		}
	}
	if err := awaitLazyAsset(lazyAssetKindDrivers); err != nil {
		return err
	}
	if projectNeedsHZK(p) || opts.PinClockPDF {
		if err := awaitLazyAsset(lazyAssetKindHZK16); err != nil {
			return err
		}
	}
	return nil
}

var errUnsupportedLazyAsset = errors.New("当前构建不支持按需加载资源")
