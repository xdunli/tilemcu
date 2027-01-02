package app

import (
	"fmt"
	"reflect"
	"testing"
)

func TestSearchHighlightMemoMatchesUncached(t *testing.T) {
	cases := []struct{ text, query string }{
		{"STM32F103C8T6 电池管理模块", "stm32"},
		{"STM32F103C8T6 电池管理模块", "dianchi"},
		{"ESP32 温湿度传感器 DHT11", "wenshidu"},
		{"温湿度传感器", "温湿度"},
		{"无匹配文本", "xyz"},
		{"", "abc"},
		{"abc", ""},
	}
	for _, tc := range cases {
		want := computeSearchHighlightRanges(tc.text, tc.query)
		got := searchHighlightRanges(tc.text, tc.query)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("searchHighlightRanges(%q, %q) = %#v, want %#v", tc.text, tc.query, got, want)
		}
		again := searchHighlightRanges(tc.text, tc.query)
		if !reflect.DeepEqual(again, want) {
			t.Fatalf("cached searchHighlightRanges(%q, %q) = %#v, want %#v", tc.text, tc.query, again, want)
		}
	}
}

func TestSearchHighlightMemoBounded(t *testing.T) {
	for i := 0; i < searchHighlightMemoLimit+64; i++ {
		text := fmt.Sprintf("STM32 模块 %d", i)
		_ = searchHighlightRanges(text, "stm32")
	}
	searchHighlightMemoMu.RLock()
	n := len(searchHighlightMemo)
	searchHighlightMemoMu.RUnlock()
	if n > searchHighlightMemoLimit {
		t.Fatalf("searchHighlightMemo grew to %d entries, limit %d", n, searchHighlightMemoLimit)
	}
}
