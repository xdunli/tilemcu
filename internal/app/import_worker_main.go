//go:build import_worker

package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"syscall/js"
)

var importWorkerAssetsReady bool

func ensureImportWorkerAssets() error {
	if importWorkerAssetsReady {
		return nil
	}
	for _, kind := range []string{lazyAssetKindChipCatalog} {
		raw, err := fetchLazyAssetChunk(kind)
		if err != nil {
			return fmt.Errorf("加载资源分块 %s 失败：%w", kind, err)
		}
		if err := applyLazyAssetChunk(kind, raw); err != nil {
			return err
		}
	}
	importWorkerAssetsReady = true
	codegenWorkerAssetsReady = true
	return nil
}

func runImportWorkerRequest(req importWorkerRequest) (resp importWorkerResponse) {
	defer func() {
		if r := recover(); r != nil {
			resp = importWorkerResponse{Error: fmt.Sprintf("工程导入异常：%v", r)}
		}
	}()
	if err := ensureImportWorkerAssets(); err != nil {
		return importWorkerResponse{Error: err.Error()}
	}
	switch strings.ToLower(strings.TrimSpace(req.Mode)) {
	case "files":
		proj, report, err := ImportProjectFromFiles(req.Name, req.Files)
		if err != nil {
			return importWorkerResponse{Error: err.Error()}
		}
		return importWorkerResponse{Project: proj, Report: report}
	case "source":
		proj, report, err := ImportSourceFileFromMemory(req.Base, req.Data)
		if err != nil {
			return importWorkerResponse{Error: err.Error()}
		}
		return importWorkerResponse{Project: proj, Report: report}
	case "jlc", "eda":
		proj, report, err := ImportEDAProjectFromFiles(req.Name, req.Files)
		if err != nil {
			return importWorkerResponse{Error: err.Error()}
		}
		return importWorkerResponse{Project: proj, Report: report}
	default:
		return importWorkerResponse{Error: "未知的导入请求类型：" + req.Mode}
	}
}

func importWorkerHandler(_ js.Value, args []js.Value) any {
	if len(args) < 2 || args[0].Type() != js.TypeString || args[1].Type() != js.TypeString {
		return nil
	}
	reqID := args[0].String()
	reqJSON := args[1].String()
	go func() {
		var req importWorkerRequest
		var resp importWorkerResponse
		if err := json.Unmarshal([]byte(reqJSON), &req); err != nil {
			resp.Error = "导入请求解析失败：" + err.Error()
		} else {
			resp = runImportWorkerRequest(req)
		}
		raw, err := json.Marshal(resp)
		if err != nil {
			raw, _ = json.Marshal(importWorkerResponse{Error: "导入结果序列化失败：" + err.Error()})
		}
		js.Global().Call("tilemcuImportWorkerDone", reqID, string(raw))
	}()
	return nil
}

func main() {
	js.Global().Set("tilemcuRunImportWorker", js.FuncOf(importWorkerHandler))
	select {}
}
