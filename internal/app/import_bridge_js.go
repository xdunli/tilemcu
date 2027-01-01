//go:build js && !import_worker

package app

import (
	"encoding/json"
	"errors"
	"syscall/js"
)

func runBrowserImportWorker(req importWorkerRequest) (*importWorkerResponse, error) {
	fn := js.Global().Get("tilemcuRunImportWorker")
	if fn.Type() != js.TypeFunction {
		return nil, errors.New("工程导入模块加载器尚未就绪，请刷新页面后重试")
	}
	rawReq, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	value, err := awaitBrowserPromise(fn.Invoke(string(rawReq)))
	if err != nil {
		return nil, err
	}
	if value.Type() != js.TypeString {
		return nil, errors.New("工程导入模块返回了无效结果")
	}
	var resp importWorkerResponse
	if err := json.Unmarshal([]byte(value.String()), &resp); err != nil {
		return nil, errors.New("工程导入结果解析失败：" + err.Error())
	}
	if resp.Error != "" {
		return nil, errors.New(resp.Error)
	}
	if resp.Project == nil {
		return nil, errors.New("工程导入模块没有返回工程")
	}
	if resp.Report == nil {
		resp.Report = &ImportReport{Folder: resp.Project.Name, Chip: resp.Project.Chip, Routines: len(resp.Project.Routines)}
	}
	return &resp, nil
}

// ImportProjectFromFiles imports a browser-picked folder in the lazy worker so
// the parser/keil/reverse-engineering code stays out of the main WASM module.
func ImportProjectFromFiles(displayName string, files []ImportInput) (*Project, *ImportReport, error) {
	resp, err := runBrowserImportWorker(importWorkerRequest{Mode: "files", Name: displayName, Files: files})
	if err != nil {
		return nil, nil, err
	}
	return resp.Project, resp.Report, nil
}

// ImportSourceFileFromMemory imports a single browser-picked source file in
// the lazy worker.
func ImportSourceFileFromMemory(base string, raw []byte) (*Project, *ImportReport, error) {
	resp, err := runBrowserImportWorker(importWorkerRequest{Mode: "source", Base: base, Data: raw})
	if err != nil {
		return nil, nil, err
	}
	return resp.Project, resp.Report, nil
}

// Desktop-only import entry points are referenced by shared UI code but never
// called in the browser build.
func ImportProjectFromFolder(root string) (*Project, *ImportReport, error) {
	return nil, nil, errors.New("浏览器版请通过文件夹选择导入工程")
}

func ImportSourceFile(path string) (*Project, *ImportReport, error) {
	return nil, nil, errors.New("浏览器版请通过文件选择导入源码")
}
