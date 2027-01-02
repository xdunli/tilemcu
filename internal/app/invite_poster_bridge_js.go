//go:build js && !poster_worker

package app

import (
	"encoding/json"
	"errors"
	"image"
	"syscall/js"
)

// renderInvitePoster delegates poster rasterization to the lazy poster_worker
// WASM module. Keeping the renderer, QR encoder and OpenType rasterizer out of
// tilemcu.wasm makes the main bundle smaller; the worker is spawned only when
// the user actually opens the invite-poster dialog.
func renderInvitePoster(code string) (image.Image, []byte, error) {
	fn := js.Global().Get("tilemcuRunPosterWorker")
	if fn.Type() != js.TypeFunction {
		return nil, nil, errors.New("邀请海报模块加载器尚未就绪，请刷新页面后重试")
	}
	rawReq, err := json.Marshal(struct {
		Code string `json:"code"`
	}{Code: code})
	if err != nil {
		return nil, nil, err
	}
	value, err := awaitBrowserPromise(fn.Invoke(string(rawReq)))
	if err != nil {
		return nil, nil, err
	}
	if value.Type() != js.TypeString {
		return nil, nil, errors.New("邀请海报模块返回了无效结果")
	}
	var resp struct {
		PNG   []byte `json:"png"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(value.String()), &resp); err != nil {
		return nil, nil, errors.New("邀请海报结果解析失败：" + err.Error())
	}
	if resp.Error != "" {
		return nil, nil, errors.New(resp.Error)
	}
	if len(resp.PNG) == 0 {
		return nil, nil, errors.New("邀请海报模块没有返回图片")
	}
	return nil, resp.PNG, nil
}
