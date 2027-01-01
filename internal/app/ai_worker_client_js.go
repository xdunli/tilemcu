//go:build js && !ai_worker

package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"syscall/js"
)

// runAIWorker invokes the lazy AI WASM worker in the browser. The worker
// owns prompt construction, HTTP fetch, response recovery and project action
// application, so none of that logic is linked into the main WASM module.
func runAIWorker(req AIWorkerRequest) (AIWorkerResponse, error) {
	var resp AIWorkerResponse
	rawReq, err := json.Marshal(req)
	if err != nil {
		return resp, fmt.Errorf("AI 请求序列化失败：%w", err)
	}
	fn := js.Global().Get("tilemcuRunAIWorker")
	if fn.Type() != js.TypeFunction {
		return resp, errors.New("AI 模块加载入口不可用，请刷新页面后重试")
	}
	ret := fn.Invoke(string(rawReq))
	if ret.Type() != js.TypeObject && ret.Type() != js.TypeFunction {
		return resp, errors.New("AI 模块返回格式异常")
	}
	value, err := awaitBrowserPromise(ret)
	if err != nil {
		return resp, err
	}
	if value.Type() != js.TypeString {
		return resp, errors.New("AI 模块返回内容格式异常")
	}
	if err := json.Unmarshal([]byte(value.String()), &resp); err != nil {
		return resp, fmt.Errorf("AI 模块结果解析失败：%w", err)
	}
	return resp, nil
}

func aiChatLocalFailureResult(p *Project, msg string, meta AIChatMeta) AIChatResult {
	if p == nil {
		return AIChatResult{Reply: msg}
	}
	if msg == "" {
		msg = "未知错误"
	}
	reply := "AI 请求失败：" + msg
	needsSettings := false
	if strings.Contains(msg, "API Key") || strings.Contains(msg, "未配置") {
		reply = "尚未配置 AI API Key，无法调用真实大模型。请点击右上角或 AI 面板里的「AI 设置」填写接口地址、模型和 API Key 后再发送。"
		needsSettings = true
	}
	aiAppendMessage(p, "assistant", reply, "text", nil)
	return AIChatResult{Reply: reply, NeedsSave: meta.ProjectDirty, NeedsAISettings: needsSettings}
}
