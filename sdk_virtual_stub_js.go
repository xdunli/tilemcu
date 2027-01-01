//go:build js && !codegen_worker && !import_worker

package main

import (
	"errors"
	"os"
)

// The browser main module never downloads or unpacks SDK support archives:
// the lazy codegen/import workers own the virtual SDK pack cache. These stubs
// keep shared catalogue helpers compiling and are dead-code eliminated.

func virtualSDKPackLoaded(id string) bool { return false }

func startVirtualSDKPackPrefetch(pack *SDKPack) bool { return false }

func virtualSDKPackCachedListFiles(pack *SDKPack) ([]sdkPackEntry, error) { return nil, nil }

func virtualSDKPackCachedReadFile(pack *SDKPack, rel string) ([]byte, error) {
	return nil, os.ErrNotExist
}

func virtualSDKPackListFiles(pack *SDKPack) ([]sdkPackEntry, error) {
	return nil, errors.New("浏览器主模块不提供 SDK 包解压，请使用懒加载代码生成模块")
}

func virtualSDKPackReadFile(pack *SDKPack, rel string) ([]byte, error) {
	return nil, errors.New("浏览器主模块不提供 SDK 包解压，请使用懒加载代码生成模块")
}

func ensureVirtualSDKPackForPrefetch(pack *SDKPack) error {
	return errors.New("浏览器主模块不提供 SDK 包解压，请使用懒加载代码生成模块")
}
