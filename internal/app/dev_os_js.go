//go:build js

package app

import "errors"

func openPathInExplorer(path string) error {
	return errors.New("浏览器版无法打开本机文件夹")
}

func writeOutputFile(path string, data []byte) error {
	return errors.New("浏览器版无法直接写入本机文件")
}
