//go:build js

package app

import (
	"encoding/json"
	"syscall/js"
	"time"
)

var browserCloseHandler js.Func

// installBrowserCloseMarker 让浏览器端在正常关闭/刷新标签页时，把当前会话标记为
// “正常关闭”并丢弃未保存的自动草稿，这样下次打开进入导览台而不是恢复编辑器。
// 只有真正异常退出（崩溃、强杀进程）才会留下未标记的活跃会话与草稿。
func installBrowserCloseMarker() {
	if browserCloseHandler.Type() != js.TypeUndefined && browserCloseHandler.Type() != js.TypeNull {
		return
	}
	browserCloseHandler = js.FuncOf(func(this js.Value, args []js.Value) any {
		markBrowserSessionClosedInStorage()
		return nil
	})
	js.Global().Call("addEventListener", "beforeunload", browserCloseHandler)
	js.Global().Call("addEventListener", "pagehide", browserCloseHandler)
}

func markBrowserSessionClosedInStorage() {
	raw, ok := browserConfigGet(lastSessionConfigName)
	if ok {
		var rec lastSessionRecord
		if err := json.Unmarshal(raw, &rec); err == nil && rec.Format == lastSessionFormat {
			rec.NormalClose = true
			rec.UpdatedAt = time.Now().Format(time.RFC3339)
			rec.Project = nil
			if out, err := json.Marshal(rec); err == nil {
				_ = browserConfigSet(lastSessionConfigName, out)
			}
		}
	}
	// 正常关闭时清理未保存草稿，避免下次启动把正常关闭误判为意外退出。
	browserRemoveAutoSaveDraft()
}
