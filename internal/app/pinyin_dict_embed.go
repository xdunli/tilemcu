//go:build !js

package app

import _ "embed"

// Desktop/CLI builds keep the full pinyin dictionary inside the executable so
// search works offline without external files.
//
//go:embed assets/pinyin_dict.txt
var pinyinDictEmbedded string

func pinyinDictData() string {
	return pinyinDictEmbedded
}
