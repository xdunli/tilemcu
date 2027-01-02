//go:build js

package app

import "syscall/js"

// The browser shell fetches chunks/pinyin_dict.txt.gz in parallel with the
// main WASM module and exposes the decoded text on globalThis before go.run.
// If the chunk failed to load, return empty so literal search still works.
func pinyinDictData() string {
	v := js.Global().Get("__tilemcuPinyinDictText")
	if v.Type() == js.TypeString {
		return v.String()
	}
	return ""
}
