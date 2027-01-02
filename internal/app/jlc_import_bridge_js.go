//go:build js && !import_worker

package app

import "errors"

// importJLCEDAProjectFromPicked 把浏览器文件夹选择得到的文件交给懒加载 import worker 解析（自动识别嘉立创EDA / KiCad）。
func importJLCEDAProjectFromPicked(displayName string, files []ImportInput) (*Project, *ImportReport, error) {
	resp, err := runBrowserImportWorker(importWorkerRequest{Mode: "eda", Name: displayName, Files: files})
	if err != nil {
		return nil, nil, err
	}
	return resp.Project, resp.Report, nil
}

func ImportJLCEDAProjectFromFolder(root string) (*Project, *ImportReport, error) {
	return nil, nil, errors.New("浏览器版请通过文件夹选择导入嘉立创EDA / KiCad 工程")
}

func ImportEDAProjectFromFolder(root string) (*Project, *ImportReport, error) {
	return nil, nil, errors.New("浏览器版请通过文件夹选择导入嘉立创EDA / KiCad 工程")
}
