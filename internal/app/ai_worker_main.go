//go:build ai_worker

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"syscall/js"
	"time"
)

var aiWorkerRunMu sync.Mutex

func runAIWorkerRequest(req AIWorkerRequest) (resp AIWorkerResponse) {
	defer func() {
		if r := recover(); r != nil {
			resp = AIWorkerResponse{Error: fmt.Sprintf("AI 模块异常：%v", r)}
		}
	}()
	if req.Project == nil {
		return AIWorkerResponse{Error: "缺少工程数据"}
	}
	setAICloudAuthToken(req.AuthToken)
	p := req.Project
	meta := req.Meta
	op := strings.TrimSpace(req.Op)
	switch op {
	case aiWorkerOpSend, aiWorkerOpChoose, aiWorkerOpSendLocal, aiWorkerOpChooseLocal:
		if err := ensureAIWorkerAssets(); err != nil {
			return AIWorkerResponse{Error: "AI 资源加载失败：" + err.Error()}
		}
		localOnly := op == aiWorkerOpSendLocal || op == aiWorkerOpChooseLocal
		isChoose := op == aiWorkerOpChoose || op == aiWorkerOpChooseLocal
		if isChoose {
			if res, handled := aiChatPreflightChoice(p, req.Value, meta); handled {
				return AIWorkerResponse{Result: res, Project: p, Preflight: true}
			}
		} else {
			if res, handled := aiChatPreflightSend(p, req.Text, meta); handled {
				return AIWorkerResponse{Result: res, Project: p, Preflight: true}
			}
		}
		if localOnly {
			return AIWorkerResponse{Preflight: false, Error: "工程在 AI 处理期间被修改，请重新发送本次请求。"}
		}
		cfg := NormalizeAIConfig(req.Config)
		if aiNeedsAPIKey(cfg) {
			err := errors.New("未配置 AI API Key")
			res := AIChatApplyCompletionError(p, err, meta)
			return AIWorkerResponse{Result: res, Project: p, NetworkErr: true, ErrorText: err.Error()}
		}
		inputKind, inputText := aiDebugLastUserInput(p)
		rec := newAIDebugRecorderWithSource(inputKind, inputText, cfg, req.Source)
		tracked := rec.wrap(aiChatDefaultCompletion)
		msgs := AIChatBuildRequestMessages(p, meta)
		ctx, cancel := context.WithTimeout(context.Background(), aiRequestTimeout+5*time.Second)
		defer cancel()
		raw, err := tracked(ctx, cfg, msgs)
		if err == nil {
			raw = aiChatCompletionWithRepair(ctx, cfg, msgs, raw, tracked)
		}
		var res AIChatResult
		if err != nil {
			res = AIChatApplyCompletionError(p, err, meta)
			rec.finish(p, res, err)
			return AIWorkerResponse{Result: res, Project: p, NetworkErr: true, ErrorText: err.Error()}
		}
		res = AIChatApplyCompletion(p, raw, meta)
		rec.finish(p, res, nil)
		return AIWorkerResponse{Result: res, Project: p, Raw: raw}

	case aiWorkerOpApply:
		if err := ensureAIWorkerAssets(); err != nil {
			return AIWorkerResponse{Error: "AI 资源加载失败：" + err.Error()}
		}
		res := AIChatApplyCompletion(p, req.Raw, meta)
		return AIWorkerResponse{Result: res, Project: p}

	case aiWorkerOpApplyError:
		if err := ensureAIWorkerAssets(); err != nil {
			return AIWorkerResponse{Error: "AI 资源加载失败：" + err.Error()}
		}
		res := AIChatApplyCompletionError(p, errors.New(req.ErrorText), meta)
		return AIWorkerResponse{Result: res, Project: p}

	case aiWorkerOpLayout:
		if err := ensureAIWorkerAssets(); err != nil {
			return AIWorkerResponse{Error: "AI 资源加载失败：" + err.Error()}
		}
		cfg := NormalizeAIConfig(req.Config)
		res, err := GenerateAILayout(context.Background(), cfg, req.ChipName, req.Prompt, p)
		if err != nil {
			return AIWorkerResponse{Error: err.Error()}
		}
		return AIWorkerResponse{Layout: res}

	default:
		return AIWorkerResponse{Error: "未知 AI 请求类型：" + op}
	}
}

func aiWorkerHandler(_ js.Value, args []js.Value) any {
	if len(args) < 2 || args[0].Type() != js.TypeString || args[1].Type() != js.TypeString {
		return nil
	}
	reqID := args[0].String()
	reqJSON := args[1].String()
	go func() {
		aiWorkerRunMu.Lock()
		defer aiWorkerRunMu.Unlock()
		var req AIWorkerRequest
		var resp AIWorkerResponse
		if err := json.Unmarshal([]byte(reqJSON), &req); err != nil {
			resp.Error = "AI 请求解析失败：" + err.Error()
		} else {
			resp = runAIWorkerRequest(req)
		}
		raw, err := json.Marshal(resp)
		if err != nil {
			raw, _ = json.Marshal(AIWorkerResponse{Error: "AI 结果序列化失败：" + err.Error()})
		}
		js.Global().Call("tilemcuAIWorkerDone", reqID, string(raw))
	}()
	return nil
}

func main() {
	js.Global().Set("tilemcuRunAIWorker", js.FuncOf(aiWorkerHandler))
	select {}
}
