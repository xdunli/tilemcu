//go:build js

package app

import (
	"encoding/json"
	"sort"
	"sync"
	"syscall/js"
)

// Browser builds externalize the Remix Icon SVG subset to chunks/icons.json.gz
// (a JSON object of icon-name -> SVG source). index.html preloads the chunk in
// parallel with tilemcu.wasm and exposes its text as window.__tilemcuIconDataText
// before go.run(), so the UI still has all icons on its first frame.
var (
	remixIconDataMu sync.Mutex
	remixIconData   map[string]string
)

func loadRemixIconData() map[string]string {
	remixIconDataMu.Lock()
	defer remixIconDataMu.Unlock()
	if remixIconData != nil {
		return remixIconData
	}
	raw := js.Global().Get("__tilemcuIconDataText")
	if raw.Type() != js.TypeString {
		return nil
	}
	var data map[string]string
	if err := json.Unmarshal([]byte(raw.String()), &data); err != nil {
		return nil
	}
	remixIconData = data
	return remixIconData
}

func remixIconAvailableNames() []string {
	data := loadRemixIconData()
	names := make([]string, 0, len(data))
	for name := range data {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func remixIconSource(name string) ([]byte, bool) {
	data := loadRemixIconData()
	svg, ok := data[name]
	if !ok || svg == "" {
		return nil, false
	}
	return []byte(svg), true
}
