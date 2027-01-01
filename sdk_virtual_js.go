//go:build js && (codegen_worker || import_worker)

package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"syscall/js"
)

type sdkVirtualWaiter struct {
	ch  chan struct{}
	err error
}

type sdkVirtualState struct {
	mu        sync.Mutex
	requested bool
	loading   bool
	loaded    bool
	files     map[string][]byte
	waiters   []*sdkVirtualWaiter
}

var (
	sdkVirtualMu    sync.Mutex
	sdkVirtualCache = map[string]*sdkVirtualState{}
)

func browserFetchSDKPack(id string) ([]byte, error) {
	fn := js.Global().Get("tilemcuFetchSDKPack")
	if fn.Type() != js.TypeFunction {
		return nil, errors.New("页面未提供芯片支持包下载功能")
	}
	quiet := id == cmsisCorePackID
	value, err := awaitBrowserPromise(fn.Invoke(id, quiet))
	if err != nil {
		return nil, err
	}
	if value.Type() != js.TypeObject {
		return nil, fmt.Errorf("芯片支持包 %s 下载结果异常", id)
	}
	sizeVal := value.Get("byteLength")
	if sizeVal.Type() != js.TypeNumber {
		return nil, fmt.Errorf("芯片支持包 %s 下载结果异常", id)
	}
	n := sizeVal.Int()
	if n <= 0 {
		return nil, fmt.Errorf("芯片支持包 %s 内容为空", id)
	}
	buf := make([]byte, n)
	js.CopyBytesToGo(buf, value)
	return buf, nil
}

func unzipSDKPack(id string, raw []byte) (map[string][]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("芯片支持包 %s 压缩格式异常：%w", id, err)
	}
	files := make(map[string][]byte, len(zr.File))
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rel := sdkNormalizeRel(f.Name)
		if rel == "" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("芯片支持包 %s 无法读取 %s：%w", id, rel, err)
		}
		data, rerr := io.ReadAll(io.LimitReader(rc, 256<<20))
		_ = rc.Close()
		if rerr != nil {
			return nil, fmt.Errorf("芯片支持包 %s 读取 %s 失败：%w", id, rel, rerr)
		}
		files[rel] = data
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("芯片支持包 %s 内容为空", id)
	}
	return files, nil
}

func virtualSDKPackState(id string) *sdkVirtualState {
	sdkVirtualMu.Lock()
	defer sdkVirtualMu.Unlock()
	st := sdkVirtualCache[id]
	if st == nil {
		st = &sdkVirtualState{}
		sdkVirtualCache[id] = st
	}
	return st
}

func ensureVirtualSDKPack(pack *SDKPack) (map[string][]byte, error) {
	if pack == nil || strings.TrimSpace(pack.ID) == "" {
		return nil, errors.New("芯片支持包编号为空")
	}
	id := pack.ID
	st := virtualSDKPackState(id)

	// Never hold st.mu while awaiting the browser fetch promise: in the WASM
	// build the UI render runs on the Go main goroutine and calls
	// virtualSDKPackLoaded() on every frame. Holding the lock across await
	// blocks the only goroutine that can deliver the JS promise callbacks,
	// which deadlocks the whole program ("all goroutines are asleep").
	st.mu.Lock()
	if st.loaded {
		files := st.files
		st.mu.Unlock()
		return files, nil
	}
	if st.loading {
		w := &sdkVirtualWaiter{ch: make(chan struct{})}
		st.waiters = append(st.waiters, w)
		st.mu.Unlock()
		<-w.ch
		if w.err != nil {
			return nil, w.err
		}
		st.mu.Lock()
		files := st.files
		loaded := st.loaded
		st.mu.Unlock()
		if !loaded {
			return nil, errors.New("芯片支持包加载未完成")
		}
		return files, nil
	}
	st.loading = true
	st.mu.Unlock()

	raw, err := browserFetchSDKPack(id)
	var files map[string][]byte
	if err == nil {
		files, err = unzipSDKPack(id, raw)
	}

	st.mu.Lock()
	st.loading = false
	if err == nil {
		st.files = files
		st.loaded = true
	} else if id == cmsisCorePackID {
		// The CMSIS core bundle is only a best-effort fallback; remember its
		// absence for this session so every preview does not retry HTTP.
		st.files = map[string][]byte{}
		st.loaded = true
	} else {
		// Allow a later edit/export to retry after a transient network error.
		st.requested = false
	}
	waiters := st.waiters
	st.waiters = nil
	for _, w := range waiters {
		w.err = err
	}
	st.mu.Unlock()
	for _, w := range waiters {
		close(w.ch)
	}
	if err != nil {
		return nil, err
	}
	return files, nil
}

func virtualSDKPackEntries(files map[string][]byte) []sdkPackEntry {
	keys := make([]string, 0, len(files))
	for rel := range files {
		keys = append(keys, rel)
	}
	sort.Strings(keys)
	out := make([]sdkPackEntry, 0, len(keys))
	for _, rel := range keys {
		out = append(out, sdkPackEntry{Rel: rel, Size: int64(len(files[rel]))})
	}
	return out
}

func virtualSDKPackLoaded(id string) bool {
	if strings.TrimSpace(id) == "" {
		return false
	}
	sdkVirtualMu.Lock()
	st := sdkVirtualCache[id]
	sdkVirtualMu.Unlock()
	if st == nil {
		return false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.loaded
}

func startVirtualSDKPackPrefetch(pack *SDKPack) bool {
	if pack == nil || strings.TrimSpace(pack.ID) == "" {
		return false
	}
	st := virtualSDKPackState(pack.ID)
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.loaded || st.requested {
		return false
	}
	st.requested = true
	return true
}

func virtualSDKPackCachedListFiles(pack *SDKPack) ([]sdkPackEntry, error) {
	if pack == nil || strings.TrimSpace(pack.ID) == "" {
		return nil, nil
	}
	sdkVirtualMu.Lock()
	st := sdkVirtualCache[pack.ID]
	sdkVirtualMu.Unlock()
	if st == nil {
		return nil, nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if !st.loaded {
		return nil, nil
	}
	return virtualSDKPackEntries(st.files), nil
}

func virtualSDKPackCachedReadFile(pack *SDKPack, rel string) ([]byte, error) {
	if pack == nil || strings.TrimSpace(pack.ID) == "" {
		return nil, os.ErrNotExist
	}
	sdkVirtualMu.Lock()
	st := sdkVirtualCache[pack.ID]
	sdkVirtualMu.Unlock()
	if st == nil {
		return nil, os.ErrNotExist
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if !st.loaded {
		return nil, os.ErrNotExist
	}
	data, ok := st.files[rel]
	if !ok {
		return nil, os.ErrNotExist
	}
	return data, nil
}

func virtualSDKPackListFiles(pack *SDKPack) ([]sdkPackEntry, error) {
	files, err := ensureVirtualSDKPack(pack)
	if err != nil {
		return nil, err
	}
	return virtualSDKPackEntries(files), nil
}

func virtualSDKPackReadFile(pack *SDKPack, rel string) ([]byte, error) {
	files, err := ensureVirtualSDKPack(pack)
	if err != nil {
		return nil, err
	}
	data, ok := files[rel]
	if !ok {
		return nil, fmt.Errorf("芯片支持包 %s 中缺少文件 %s", pack.ID, rel)
	}
	return data, nil
}

func ensureVirtualSDKPackForPrefetch(pack *SDKPack) error {
	_, err := ensureVirtualSDKPack(pack)
	return err
}
