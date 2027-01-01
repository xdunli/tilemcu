//go:build !js

package main

import "errors"

func isBrowserRuntime() bool { return false }

func browserPageURL() string { return "" }

func browserInstallAppPrompt() bool { return false }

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

func browserConfigGet(name string) ([]byte, bool) { return nil, false }
func browserConfigSet(name string, raw []byte) error {
	return errors.New("当前环境不支持网页存储")
}
func browserConfigRemove(name string) {}

func browserAbsoluteURL(p string) string { return p }

type browserPickPromise struct{}

func browserStartProjectFolderPick() (browserPickPromise, error) {
	return browserPickPromise{}, errors.New("当前环境不支持网页文件选择")
}

func browserAwaitProjectFolderPick(promise browserPickPromise) (string, []ImportInput, error) {
	return "", nil, errors.New("当前环境不支持网页文件选择")
}

func browserStartSingleFilePick(accept string) (browserPickPromise, error) {
	return browserPickPromise{}, errors.New("当前环境不支持网页文件选择")
}

func browserStartRawFilePick(accept string) (browserPickPromise, error) {
	return browserPickPromise{}, errors.New("当前环境不支持网页文件选择")
}

func browserAwaitSingleFilePick(promise browserPickPromise) (string, []byte, error) {
	return "", nil, errors.New("当前环境不支持网页文件选择")
}

func browserStartMultipleFilesPick(accept string, multiple bool) (browserPickPromise, error) {
	return browserPickPromise{}, errors.New("当前环境不支持网页文件选择")
}

func browserAwaitMultipleFilesPick(promise browserPickPromise) ([]ImportInput, error) {
	return nil, errors.New("当前环境不支持网页文件选择")
}
