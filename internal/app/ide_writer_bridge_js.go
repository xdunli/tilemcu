//go:build js

package app

import (
	"encoding/json"
	"errors"
	"syscall/js"
)

// runBrowserIDEWriterWorker invokes the lazy IDE writer worker and returns the
// generated files. It is called from the browser export goroutine, where
// blocking on the JS promise is safe because Go yields to the JS event loop.
func runBrowserIDEWriterWorker(req ideWriterRequest) (*ideWriterResponse, error) {
	raw, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	result, err := browserCallIDEWriterWorker(string(raw))
	if err != nil {
		return nil, err
	}
	var resp ideWriterResponse
	if err := json.Unmarshal([]byte(result), &resp); err != nil {
		return nil, err
	}
	if resp.Error != "" {
		return nil, &ideWriterWorkerError{msg: resp.Error}
	}
	return &resp, nil
}

type ideWriterWorkerError struct{ msg string }

func (e *ideWriterWorkerError) Error() string { return e.msg }

func snapshotIDEChip(p *Project) *ideChipSnapshot {
	if p == nil {
		return nil
	}
	chip := ChipByName(p.Chip)
	if chip == nil {
		return nil
	}
	return &ideChipSnapshot{Name: chip.Name, Core: chip.Core, Vendor: chip.Vendor, FlashKB: chip.FlashKB, RAMKB: chip.RAMKB}
}

func browserCallIDEWriterWorker(reqJSON string) (string, error) {
	fn := js.Global().Get("tilemcuRunIDEWriter")
	if fn.Type() != js.TypeFunction {
		return "", errors.New("IDE 导出模块加载器尚未就绪，请刷新页面后重试")
	}
	value, err := awaitBrowserPromise(fn.Invoke(reqJSON))
	if err != nil {
		return "", err
	}
	if value.Type() != js.TypeString {
		return "", errors.New("IDE 导出模块返回了无效结果")
	}
	return value.String(), nil
}
