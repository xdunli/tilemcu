package main

import (
	"golang.org/x/text/encoding/simplifiedchinese"
)

// oledHZK16Data is embedded on desktop builds and delivered as the separate
// web chunk hzk16.bin.gz on browser builds (see embed_assets_*.go).
// oledHZKGlyph16 returns the 32-byte 16x16 bitmap for a GB2312 rune.
// The byte order matches oledGlyph: row-major, MSB on the left, 2 bytes/row.
func oledHZKGlyph16(r rune) ([]byte, bool) {
	if r < 0x80 || len(oledHZK16Data) < 32 {
		return nil, false
	}
	b, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(string(r)))
	if err != nil || len(b) != 2 {
		return nil, false
	}
	area := int(b[0]) - 0xA1
	pos := int(b[1]) - 0xA1
	if area < 0 || area >= 87 || pos < 0 || pos >= 94 {
		return nil, false
	}
	off := (area*94 + pos) * 32
	if off+32 > len(oledHZK16Data) {
		return nil, false
	}
	out := make([]byte, 32)
	copy(out, oledHZK16Data[off:off+32])
	return out, true
}