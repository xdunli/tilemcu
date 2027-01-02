//go:build js

package app

import "testing"

// splF1Pack only exists in the browser (js) build, so this check lives in a
// js-tagged file; the desktop test binary would not compile otherwise.
func TestEmbeddedSPLF1PackAvailable(t *testing.T) {
	entries, err := splF1Pack.ReadDir("templates/spl_f1/inc")
	if err != nil || len(entries) == 0 {
		t.Fatalf("embedded SPL F1 pack should contain headers: entries=%d err=%v", len(entries), err)
	}
}
