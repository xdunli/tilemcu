//go:build js && !codegen_worker

package app

import (
	"encoding/json"
	"errors"
	"syscall/js"
)

func runBrowserCodegenWorkerRaw(reqJSON string) (*codegenWorkerResponse, error) {
	fn := js.Global().Get("tilemcuRunCodegenWorker")
	if fn.Type() != js.TypeFunction {
		return nil, errors.New("代码生成模块加载器尚未就绪，请刷新页面后重试")
	}
	value, err := awaitBrowserPromise(fn.Invoke(reqJSON))
	if err != nil {
		return nil, err
	}
	if value.Type() != js.TypeString {
		return nil, errors.New("代码生成模块返回了无效结果")
	}
	var resp codegenWorkerResponse
	if err := json.Unmarshal([]byte(value.String()), &resp); err != nil {
		return nil, errors.New("代码生成模块返回结果解析失败：" + err.Error())
	}
	if resp.Error != "" {
		return nil, errors.New(resp.Error)
	}
	return &resp, nil
}

func runBrowserCodegenWorker(req codegenWorkerRequest) (*codegenWorkerResponse, error) {
	raw, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	return runBrowserCodegenWorkerRaw(string(raw))
}

// Browser UI callbacks must not block on the worker (that would stall the JS
// event loop). Callers either run in a goroutine or use the async preview
// cache; these helpers keep the synchronous call sites compiling.
func previewProjectInMemory(p *Project) *GeneratedProject {
	return &GeneratedProject{}
}

func generateProjectForAILayout(p *Project) *GeneratedProject {
	return nil
}

func generateProjectForUISync(p *Project) *GeneratedProject {
	return nil
}

func generateProjectForTargetForExport(p *Project) *GeneratedProject {
	return &GeneratedProject{}
}

func buildExportExtras(p *Project, opts ExportOptions, prefix string) ([]ExportExtraFile, []string) {
	return nil, nil
}
