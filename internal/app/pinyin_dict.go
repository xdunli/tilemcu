package app

import (
	"strings"
	"sync"
	"unicode/utf8"
)

// Pinyin readings are generated from pypinyin heteronym data. Desktop builds
// embed assets/pinyin_dict.txt; the browser build fetches it as the lazy
// chunks/pinyin_dict.txt.gz asset so the 195 KB dictionary stays out of
// tilemcu.wasm. See pinyin_dict_embed.go / pinyin_dict_js.go.

var (
	pinyinDict   map[rune]string
	pinyinDictMu sync.Mutex
)

// ensurePinyinDict lazily builds the CJK reading lookup on the first search
// query that actually needs pinyin matching. If the browser dictionary chunk
// is unavailable it simply leaves the map empty and literal search keeps
// working; a later query retries once the chunk has arrived.
func ensurePinyinDict() {
	if pinyinDict != nil {
		return
	}
	pinyinDictMu.Lock()
	defer pinyinDictMu.Unlock()
	if pinyinDict != nil {
		return
	}
	data := pinyinDictData()
	if data == "" {
		return
	}
	m := make(map[rune]string, 21000)
	for len(data) > 0 {
		nl := strings.IndexByte(data, '\n')
		var line string
		if nl < 0 {
			line, data = data, ""
		} else {
			line, data = data[:nl], data[nl+1:]
		}
		if line == "" {
			continue
		}
		r, size := utf8.DecodeRuneInString(line)
		if size < len(line) && line[size] == ' ' {
			m[r] = line[size+1:]
		}
	}
	pinyinDict = m
}
