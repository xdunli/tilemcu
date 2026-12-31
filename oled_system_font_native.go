//go:build !js

package main

import (
	"image"
	"os"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

var (
	oledFaceMu    sync.Mutex
	oledFaceCache = map[int]font.Face{}
	oledFaceErr   = map[int]bool{}
)

// lockedFace serializes access to a font.Face. opentype.Face keeps an internal
// glyph cache that is not goroutine-safe, so sharing one cached face across
// concurrent exports without a lock can panic inside sfnt.LoadGlyph.
type lockedFace struct {
	mu   *sync.Mutex
	face font.Face
}

func (f *lockedFace) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.face.Close()
}

func (f *lockedFace) Metrics() font.Metrics {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.face.Metrics()
}

func (f *lockedFace) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.face.Glyph(dot, r)
}

func (f *lockedFace) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.face.GlyphAdvance(r)
}

func (f *lockedFace) GlyphBounds(r rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.face.GlyphBounds(r)
}

func (f *lockedFace) Kern(r0, r1 rune) fixed.Int26_6 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.face.Kern(r0, r1)
}

var oledFontCandidates = []struct {
	path  string
	index int
}{
	{`C:\Windows\Fonts\simhei.ttf`, 0},
	{`C:\Windows\Fonts\msyh.ttc`, 0},
	{`C:\Windows\Fonts\simsun.ttc`, 0},
	{`C:\Windows\Fonts\arial.ttf`, 0},
	{`/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc`, 0},
	{`/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc`, 0},
	{`/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf`, 0},
	{`/System/Library/Fonts/PingFang.ttc`, 0},
}

// loadOLEDSystemFace returns a face wrapped in lockedFace so every caller
// shares oledFaceMu while rasterizing glyphs. basicfont.Face7x13 is a stateless
// bitmap face, so the fallback needs no lock.
func loadOLEDSystemFace(size int) font.Face {
	oledFaceMu.Lock()
	defer oledFaceMu.Unlock()
	if f, ok := oledFaceCache[size]; ok {
		return f
	}
	if oledFaceErr[size] {
		return basicfont.Face7x13
	}
	if face := openOLEDSystemFace(size); face != nil {
		locked := &lockedFace{mu: &oledFaceMu, face: face}
		oledFaceCache[size] = locked
		return locked
	}
	oledFaceErr[size] = true
	return basicfont.Face7x13
}

// openOLEDSystemFace parses the first available system font into a raw face.
func openOLEDSystemFace(size int) font.Face {
	for _, cand := range oledFontCandidates {
		raw, err := os.ReadFile(cand.path)
		if err != nil || len(raw) == 0 {
			continue
		}
		var sf *opentype.Font
		if strings.HasSuffix(strings.ToLower(cand.path), ".ttc") {
			col, err := opentype.ParseCollection(raw)
			if err != nil || col.NumFonts() == 0 {
				continue
			}
			f, err := col.Font(cand.index)
			if err != nil {
				continue
			}
			sf = f
		} else {
			f, err := opentype.Parse(raw)
			if err != nil {
				continue
			}
			sf = f
		}
		face, err := opentype.NewFace(sf, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			continue
		}
		return face
	}
	return nil
}
