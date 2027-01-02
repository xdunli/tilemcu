//go:build poster_worker

package app

import (
	"encoding/json"
	"fmt"
	"syscall/js"
)

type posterWorkerRequest struct {
	Code string `json:"code"`
}

type posterWorkerResponse struct {
	PNG   []byte `json:"png,omitempty"`
	Error string `json:"error,omitempty"`
}

func runPosterWorkerRequest(req posterWorkerRequest) (resp posterWorkerResponse) {
	defer func() {
		if r := recover(); r != nil {
			resp = posterWorkerResponse{Error: fmt.Sprintf("生成邀请海报异常：%v", r)}
		}
	}()
	_, raw, err := renderInvitePoster(req.Code)
	if err != nil {
		return posterWorkerResponse{Error: err.Error()}
	}
	return posterWorkerResponse{PNG: raw}
}

func posterWorkerHandler(_ js.Value, args []js.Value) any {
	if len(args) < 2 || args[0].Type() != js.TypeString || args[1].Type() != js.TypeString {
		return nil
	}
	reqID := args[0].String()
	reqJSON := args[1].String()
	go func() {
		var req posterWorkerRequest
		var resp posterWorkerResponse
		if err := json.Unmarshal([]byte(reqJSON), &req); err != nil {
			resp.Error = "邀请海报请求解析失败：" + err.Error()
		} else {
			resp = runPosterWorkerRequest(req)
		}
		raw, err := json.Marshal(resp)
		if err != nil {
			raw, _ = json.Marshal(posterWorkerResponse{Error: "邀请海报结果序列化失败：" + err.Error()})
		}
		js.Global().Call("tilemcuPosterWorkerDone", reqID, string(raw))
	}()
	return nil
}

func main() {
	js.Global().Set("tilemcuRunPosterWorker", js.FuncOf(posterWorkerHandler))
	select {}
}
