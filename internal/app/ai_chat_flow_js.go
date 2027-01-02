//go:build js && !ai_worker

package app

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
)

func (a *App) runAIWorkerOnUI(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

func (a *App) aiChatSendInner(text string) {
	text = strings.TrimSpace(text)
	if text == "" || a.aiChatBusy || a.proj == nil {
		return
	}
	a.aiInput = ""
	aiAppendMessage(a.proj, "user", text, "text", nil)
	a.aiChatScroll.Y = math.MaxFloat32
	a.startBrowserAIChatTurn(aiWorkerOpSend, text, "")
}

func (a *App) aiChatChooseInner(value string) {
	value = strings.TrimSpace(value)
	if value == "" || a.proj == nil {
		return
	}
	if a.aiChatBusy {
		a.toast("AI 正在思考，请稍候…")
		a.redraw()
		return
	}
	label := aiChatChoiceLabelLite(a.proj, value)
	content := "点击：" + label
	if value != label && !strings.HasPrefix(value, "__") {
		content += "（" + value + "）"
	}
	aiAppendMessage(a.proj, "user", content, "choice", nil)
	a.aiChatScroll.Y = math.MaxFloat32
	a.startBrowserAIChatTurn(aiWorkerOpChoose, "", value)
}

func (a *App) startBrowserAIChatTurn(op, text, value string) {
	projRef := a.proj
	meta := a.aiChatMeta()
	cfg := NormalizeAIConfig(a.aiCfg)
	before, _ := json.Marshal(projRef)
	req := AIWorkerRequest{
		Op:        op,
		Project:   projRef,
		Config:    cfg,
		Meta:      meta,
		Text:      text,
		Value:     value,
		Source:    a.aiSource,
		AuthToken: aiCloudAuthToken(),
	}
	a.aiChatBusy = true
	a.aiChatGen++
	gen := a.aiChatGen
	a.redraw()
	go func() {
		resp, err := runAIWorker(req)
		if err != nil {
			resp = AIWorkerResponse{Error: err.Error()}
		}
		a.runAIWorkerOnUI(func() {
			a.finishBrowserAIWorkerTurn(gen, projRef, meta, op, text, value, before, resp, 0)
		})
	}()
}

func (a *App) finishBrowserAIWorkerTurn(gen int, projRef *Project, meta AIChatMeta, op, text, value string, before []byte, resp AIWorkerResponse, replayDepth int) {
	if gen != a.aiChatGen {
		return
	}
	if a.proj != projRef {
		a.aiChatBusy = false
		a.redraw()
		return
	}
	if resp.Error != "" && resp.Project == nil && resp.Layout == nil {
		a.aiChatBusy = false
		res := aiChatLocalFailureResult(a.proj, resp.Error, meta)
		a.applyAIChatResult(res)
		if res.NeedsAISettings {
			a.aiSettingsOpen = true
		}
		a.redraw()
		return
	}
	current, _ := json.Marshal(a.proj)
	if !bytes.Equal(current, before) {
		// The user edited the project while the worker was waiting for the
		// model. Replay the already-computed result (or a local preflight)
		// against the latest project instead of overwriting those edits.
		if replay := a.buildAIWorkerReplay(op, text, value, meta, resp); replay != nil && replayDepth < 2 {
			go func() {
				r2, err := runAIWorker(*replay)
				if err != nil {
					r2 = AIWorkerResponse{Error: err.Error()}
				}
				a.runAIWorkerOnUI(func() {
					a.finishBrowserAIWorkerTurn(gen, projRef, meta, op, text, value, current, r2, replayDepth+1)
				})
			}()
			return
		}
		a.aiChatBusy = false
		msg := "工程在 AI 处理期间被修改，请重新发送本次请求。"
		if resp.Error != "" {
			msg = resp.Error
		}
		res := aiChatLocalFailureResult(a.proj, msg, meta)
		a.applyAIChatResult(res)
		if res.NeedsAISettings {
			a.aiSettingsOpen = true
		}
		a.redraw()
		return
	}
	if resp.Project != nil {
		*a.proj = *resp.Project
	}
	a.aiChatBusy = false
	res := resp.Result
	if res.Reply == "" && res.Summary == "" && resp.Error != "" {
		res = aiChatLocalFailureResult(a.proj, resp.Error, meta)
	}
	a.applyAIChatResult(res)
	if res.NeedsAISettings {
		a.aiSettingsOpen = true
	}
	a.redraw()
}

func (a *App) buildAIWorkerReplay(op, text, value string, meta AIChatMeta, resp AIWorkerResponse) *AIWorkerRequest {
	req := &AIWorkerRequest{
		Project:   a.proj,
		Config:    NormalizeAIConfig(a.aiCfg),
		Meta:      meta,
		Text:      text,
		Value:     value,
		Source:    a.aiSource,
		AuthToken: aiCloudAuthToken(),
	}
	switch {
	case resp.Raw != "":
		req.Op = aiWorkerOpApply
		req.Raw = resp.Raw
		return req
	case resp.NetworkErr && resp.ErrorText != "":
		req.Op = aiWorkerOpApplyError
		req.ErrorText = resp.ErrorText
		return req
	case resp.Preflight:
		if op == aiWorkerOpChoose {
			req.Op = aiWorkerOpChooseLocal
		} else {
			req.Op = aiWorkerOpSendLocal
		}
		return req
	default:
		return nil
	}
}
