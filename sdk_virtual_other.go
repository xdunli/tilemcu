//go:build !js

package main

func loadBrowserSDKPacks() []*SDKPack { return nil }

func virtualSDKPackListFiles(pack *SDKPack) ([]sdkPackEntry, error) { return nil, nil }

func virtualSDKPackReadFile(pack *SDKPack, rel string) ([]byte, error) {
	return nil, nil
}

func virtualSDKPackLoaded(id string) bool { return false }

func virtualSDKPackCachedListFiles(pack *SDKPack) ([]sdkPackEntry, error) { return nil, nil }

func virtualSDKPackCachedReadFile(pack *SDKPack, rel string) ([]byte, error) { return nil, nil }

func startVirtualSDKPackPrefetch(pack *SDKPack) bool { return false }

func ensureVirtualSDKPackForPrefetch(pack *SDKPack) error { return nil }