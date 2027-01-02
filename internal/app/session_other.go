//go:build !js

package app

// 桌面端通过窗口 OnClose 回调调用 markLastSessionClosedCleanly，
// 不依赖浏览器 pagehide 标记。
func installBrowserCloseMarker() {}
