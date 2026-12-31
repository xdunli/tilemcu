//go:build !js

package main

import "errors"

func isBrowserRuntime() bool { return false }

func browserPickProjectFolder() (string, []ImportInput, error) {
	return "", nil, errors.New("当前环境不支持网页文件选择")
}

func browserPickSingleFile(accept string) (string, []byte, error) {
	return "", nil, errors.New("当前环境不支持网页文件选择")
}

func browserPickMultipleFiles(accept string, multiple bool) ([]ImportInput, error) {
	return nil, errors.New("当前环境不支持网页文件选择")
}

func browserDownloadFile(filename string, raw []byte, mime string) bool {
	return false
}

func browserSaveAutoSaveDraft(raw []byte) error {
	return errors.New("当前环境不支持网页存储")
}

func browserLoadAutoSaveDraft() ([]byte, error) {
	return nil, errors.New("当前环境不支持网页存储")
}

func browserRemoveAutoSaveDraft() {}
