//go:build js

package main

import (
	"net/url"
	"syscall/js"
)

// browserReplaceLocation rewrites the address bar without reloading or adding
// a history entry. Used after consuming a ?tpl=... share link at startup.
// It uses a relative path and swallows browser errors so cleaning the URL can
// never break startup (e.g. when the page is opened via file://).
func browserReplaceLocation(rawURL string) {
	defer func() { _ = recover() }()
	if rawURL == "" {
		return
	}
	hist := js.Global().Get("history")
	if hist.Type() != js.TypeObject {
		return
	}
	path := rawURL
	if u, err := url.Parse(rawURL); err == nil {
		path = u.EscapedPath()
		if path == "" {
			path = "/"
		}
		if u.RawQuery != "" {
			path += "?" + u.RawQuery
		}
		if u.Fragment != "" {
			path += "#" + u.EscapedFragment()
		}
	}
	hist.Call("replaceState", js.Null(), "", path)
}
