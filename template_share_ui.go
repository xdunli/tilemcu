package main

import (
	"fmt"
	"strings"
)

// copyTemplateShareLink copies a ready-to-open share URL for the template card
// or context menu. Built-in templates use a short ?tpl=CODE link; personal
// templates embed their snapshot in the URL fragment so they work cross-device.
func (a *App) copyTemplateShareLink(t ProjectTemplate) {
	link, err := a.TemplateShareLinkForTemplate(t)
	if err != nil {
		msg := "无法生成分享链接：" + err.Error()
		a.status = msg
		a.toast(fitRunes(msg, 90))
		a.redraw()
		return
	}
	code := templateShareCode(t)
	label := "模板分享链接"
	if code != "" {
		label = "模板分享链接（模板码 " + code + "）"
	}
	a.copyTextValue(label, link)
	if ProjectTemplateIsUserTemplate(t) {
		if code != "" {
			a.status = "已复制分享链接（模板码 " + code + "）：链接包含模板快照，在浏览器打开即可直接加载"
		}
		a.toast("已复制分享链接" + templateShareToastSuffix(code) + "（含模板内容）")
	} else {
		if code != "" {
			a.status = "已复制分享链接（模板码 " + code + "）：在浏览器打开即可直接加载模板"
		}
		a.toast("已复制分享链接" + templateShareToastSuffix(code))
	}
	a.redraw()
}

func templateShareToastSuffix(code string) string {
	if strings.TrimSpace(code) == "" {
		return ""
	}
	return " · 模板码 " + code
}

func (a *App) showTemplateShareError(err error) {
	if err == nil {
		return
	}
	msg := "打开分享模板失败：" + err.Error()
	a.status = msg
	a.toast(fitRunes(msg, 96))
	a.redraw()
}

// applyIncomingSharedTemplate replaces the current project with the shared
// template, asking for confirmation first when the current project has unsaved
// edits. It is also the single place that reports the result to the user.
func (a *App) applyIncomingSharedTemplate(t ProjectTemplate) {
	if t.Build == nil {
		a.templateOpen = false
		a.showTemplateShareError(fmt.Errorf("该模板缺少完整的工程内容"))
		return
	}
	p := t.Build()
	if p == nil {
		a.templateOpen = false
		a.showTemplateShareError(fmt.Errorf("该模板的工程数据加载失败，请稍后重试"))
		return
	}
	code := templateShareCode(t)
	a.templateOpen = false
	apply := func() {
		a.pushUndo()
		a.adoptProject(p, "", "已从模板新建工程：「"+t.Name+"」", 0)
		a.templateOpen = false
		if code != "" {
			a.status = "已从分享链接加载模板：「" + t.Name + "」（模板码 " + code + "）"
			a.toast("已加载分享模板 · 模板码 " + code)
		} else {
			a.status = "已从分享链接加载模板：「" + t.Name + "」"
			a.toast("已加载分享模板")
		}
		a.redraw()
	}
	if a.projectDirty {
		a.status = "分享模板「" + t.Name + "」已就绪：确认替换当前未保存的工程后将直接加载"
		a.guardUnsaved("从分享模板新建工程「"+t.Name+"」（会替换当前工程）", apply)
		a.redraw()
		return
	}
	apply()
}

// consumeTemplateShareTarget handles a parsed share target. Built-in code-only
// links may need the browser lazy template catalogue first; while waiting, the
// normal template-picker loading view is shown so the click never feels dead.
func (a *App) consumeTemplateShareTarget(target TemplateShareTarget) {
	if strings.TrimSpace(target.Payload) != "" {
		t, err := UserTemplateFromSharePayload(target.Payload, target.Code)
		if err != nil {
			a.showTemplateShareError(err)
			return
		}
		a.applyIncomingSharedTemplate(t)
		return
	}
	code := normalizeTemplateShareCode(target.Code)
	if code == "" {
		a.showTemplateShareError(fmt.Errorf("分享链接缺少有效的模板码"))
		return
	}
	if t, err := ResolveTemplateShareCode(code); err == nil {
		a.applyIncomingSharedTemplate(t)
		return
	}
	if isUserTemplateShareCode(code) {
		a.templateOpen = false
		a.showTemplateShareError(fmt.Errorf("未找到模板分享码「%s」对应的模板；我的模板分享链接需完整复制（包含 #td= 后的模板内容）", code))
		return
	}
	if isBrowserRuntime() && !lazyAssetIsLoaded(lazyAssetKindProjectTemplates) {
		a.templateOpen = true
		a.status = "正在加载分享模板（模板码 " + code + "）…"
		a.redraw()
		requestLazyAsset(lazyAssetKindProjectTemplates, func(err error) {
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				if err != nil {
					a.templateOpen = false
					a.showTemplateShareError(fmt.Errorf("加载预设模板失败：%w", err))
					return
				}
				t, err := ResolveTemplateShareCode(code)
				if err != nil {
					a.templateOpen = false
					a.showTemplateShareError(err)
					return
				}
				a.applyIncomingSharedTemplate(t)
			})
		})
		return
	}
	_, err := ResolveTemplateShareCode(code)
	a.templateOpen = false
	a.showTemplateShareError(err)
}

// openTemplateShareFromURL is called once on web startup. It reads the current
// page URL, clears the share parameters from the address bar immediately, and
// loads the referenced template (or snapshot). Returns true when the URL
// carried share parameters, even if resolving them failed.
func (a *App) openTemplateShareFromURL() bool {
	raw := browserPageURL()
	if raw == "" {
		return false
	}
	target, found, parseErr := ParseTemplateShareLink(raw)
	if !found {
		return false
	}
	if cleaned, changed := StripTemplateShareParams(raw); changed {
		browserReplaceLocation(cleaned)
	}
	if parseErr != nil {
		a.showTemplateShareError(parseErr)
		return true
	}
	a.consumeTemplateShareTarget(target)
	return true
}
