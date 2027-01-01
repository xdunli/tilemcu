//go:build !js

package main

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"
)

// aiChatStartLLM runs the real LLM request off the UI thread and applies the
// parsed actions on the UI thread, so the window stays responsive.
func (a *App) aiChatStartLLM(cfg AIConfig, meta AIChatMeta) {
	if a.proj == nil {
		return
	}
	inputKind, inputText := aiDebugLastUserInput(a.proj)
	rec := newAIDebugRecorderWithSource(inputKind, inputText, cfg, a.aiSource)
	tracked := rec.wrap(aiChatDefaultCompletion)
	if a.win == nil {
		a.safelyRun("AI 回复处理", func() {
			msgs := AIChatBuildRequestMessages(a.proj, meta)
			raw, err := tracked(context.Background(), cfg, msgs)
			if err == nil {
				raw = aiChatCompletionWithRepair(context.Background(), cfg, msgs, raw, tracked)
			}
			var res AIChatResult
			if err != nil {
				res = AIChatApplyCompletionError(a.proj, err, meta)
			} else {
				res = AIChatApplyCompletion(a.proj, raw, meta)
			}
			rec.finish(a.proj, res, err)
			a.applyAIChatResult(res)
		})
		return
	}
	projRef := a.proj
	var msgs []map[string]string
	if !isBrowserRuntime() {
		msgs = AIChatBuildRequestMessages(projRef, meta)
	}
	a.aiChatBusy = true
	a.aiChatGen++
	gen := a.aiChatGen
	a.redraw()
	go func() {
		if isBrowserRuntime() {
			if err := awaitLazyAsset(lazyAssetKindAIPrompts); err != nil {
				if a.win != nil {
					a.win.Update(func() {
						if gen != a.aiChatGen {
							return
						}
						a.aiChatBusy = false
						a.aiError = "AI 提示词资源加载失败：" + err.Error() + "，请重试发送。"
						rec.finishFailure(a.proj, a.aiError)
						a.toast(a.aiError)
						a.redraw()
					})
				}
				return
			}
			if err := awaitLazyAsset(lazyAssetKindProjectTemplates); err != nil {
				if a.win != nil {
					a.win.Update(func() {
						if gen != a.aiChatGen {
							return
						}
						a.aiChatBusy = false
						a.aiError = "预设模板资源加载失败：" + err.Error() + "，请重试发送。"
						rec.finishFailure(a.proj, a.aiError)
						a.toast(a.aiError)
						a.redraw()
					})
				}
				return
			}
			msgs = AIChatBuildRequestMessages(projRef, meta)
		}
		ctx, cancel := context.WithTimeout(context.Background(), aiRequestTimeout+5*time.Second)
		defer cancel()
		raw, err := tracked(ctx, cfg, msgs)
		if err == nil {
			// If the model emitted broken tool-call markup or invalid JSON
			// that could not be recovered locally, ask it once to resend a
			// clean JSON object before touching the project.
			raw = aiChatCompletionWithRepair(ctx, cfg, msgs, raw, tracked)
		}
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.safelyRun("AI 回复处理", func() {
				if gen != a.aiChatGen {
					return
				}
				a.aiChatBusy = false
				if a.proj != projRef {
					a.redraw()
					return
				}
				var res AIChatResult
				if err != nil {
					res = AIChatApplyCompletionError(a.proj, err, meta)
				} else {
					res = AIChatApplyCompletion(a.proj, raw, meta)
				}
				rec.finish(a.proj, res, err)
				a.applyAIChatResult(res)
				if res.NeedsAISettings {
					a.aiSettingsOpen = true
				}
				a.redraw()
			})
		})
	}()
}

func (a *App) aiChatSendInner(text string) {
	text = strings.TrimSpace(text)
	if text == "" || a.aiChatBusy || a.proj == nil {
		return
	}
	a.aiInput = ""
	aiAppendMessage(a.proj, "user", text, "text", nil)
	a.aiChatScroll.Y = math.MaxFloat32
	meta := a.aiChatMeta()
	if res, handled := aiChatPreflightSend(a.proj, text, meta); handled {
		a.applyAIChatResult(res)
		a.redraw()
		return
	}
	cfg := NormalizeAIConfig(a.aiCfg)
	if aiNeedsAPIKey(cfg) {
		res := AIChatApplyCompletionError(a.proj, fmt.Errorf("未配置 AI API Key"), meta)
		a.applyAIChatResult(res)
		a.aiSettingsOpen = true
		a.redraw()
		return
	}
	a.aiChatStartLLM(cfg, meta)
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
	label := aiChatLatestCardLabel(a.proj, value)
	content := "点击：" + label
	if value != label && !strings.HasPrefix(value, "__") {
		content += "（" + value + "）"
	}
	aiAppendMessage(a.proj, "user", content, "choice", nil)
	a.aiChatScroll.Y = math.MaxFloat32
	meta := a.aiChatMeta()
	if res, handled := aiChatPreflightChoice(a.proj, value, meta); handled {
		a.applyAIChatResult(res)
		a.redraw()
		return
	}
	cfg := NormalizeAIConfig(a.aiCfg)
	if aiNeedsAPIKey(cfg) {
		res := AIChatApplyCompletionError(a.proj, fmt.Errorf("未配置 AI API Key"), meta)
		a.applyAIChatResult(res)
		a.aiSettingsOpen = true
		a.redraw()
		return
	}
	a.aiChatStartLLM(cfg, meta)
}
