//go:build js && !codegen_worker

package main

import "encoding/json"

// startBrowserGeneratedPreview asks the lazy codegen worker for the code
// preview of the current project revision. It marshals the project snapshot on
// the UI goroutine and waits for the worker off the UI goroutine.
func (a *App) startBrowserGeneratedPreview() {
	if a == nil || a.proj == nil {
		return
	}
	proj := a.proj
	rev := a.projectRev
	raw, err := json.Marshal(codegenWorkerRequest{Mode: "preview", Project: proj})
	if err != nil {
		a.genFailedProj = proj
		a.genFailedRev = rev
		a.genFailMsg = "项目序列化失败：" + err.Error()
		return
	}
	a.genLoadingProj = proj
	a.genLoadingRev = rev
	reqJSON := string(raw)
	go func() {
		resp, err := runBrowserCodegenWorkerRaw(reqJSON)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if a.genLoadingProj == proj && a.genLoadingRev == rev {
				a.genLoadingProj = nil
				a.genLoadingRev = 0
			}
			if a.proj != proj || a.projectRev != rev {
				a.redraw()
				return
			}
			if err != nil {
				a.genFailedProj = proj
				a.genFailedRev = rev
				a.genFailMsg = err.Error()
				a.toast("代码预览生成失败：" + err.Error())
			} else if resp != nil && resp.Gen != nil {
				a.genCache = resp.Gen
				a.genCacheProj = proj
				a.genCacheRev = rev
				a.genFailedProj = nil
				a.genFailedRev = 0
				a.genFailMsg = ""
			}
			a.redraw()
		})
	}()
}

// generatedPreviewLoading reports whether a browser preview request is in
// flight for the current project revision.
func (a *App) generatedPreviewLoading() bool {
	return a != nil && a.proj != nil && a.genLoadingProj == a.proj && a.genLoadingRev == a.projectRev
}

// generatedPreviewFailure returns the last preview error for the current
// project revision, if any.
func (a *App) generatedPreviewFailure() string {
	if a == nil || a.proj == nil || a.genFailedProj != a.proj || a.genFailedRev != a.projectRev {
		return ""
	}
	return a.genFailMsg
}