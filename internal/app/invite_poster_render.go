//go:build !js || poster_worker

package app

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
	"sync"

	"github.com/skip2/go-qrcode"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// The poster is rendered in-process from product screenshots and an
// OFL-licensed subset of Noto Sans SC. Desktop builds embed the assets; the
// browser build fetches them on demand via readPosterAsset. Keeping the code,
// invite code, link and QR payload together guarantees they always match the
// signed-in user.
type posterEmbeddedAssets struct {
	pc, exportPC, phoneEditor, phoneCode, logo *image.RGBA
	fonts                                      map[int]*opentype.Font
}

var (
	posterAssetsMu    sync.Mutex
	posterAssetsReady bool
	posterAssets      posterEmbeddedAssets
)

func loadPosterAssets() (*posterEmbeddedAssets, error) {
	posterAssetsMu.Lock()
	defer posterAssetsMu.Unlock()
	if posterAssetsReady {
		return &posterAssets, nil
	}
	loadJPEG := func(name, label string) (*image.RGBA, error) {
		raw, err := readPosterAsset(name)
		if err != nil {
			return nil, err
		}
		im, err := jpeg.Decode(bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		if im == nil {
			return nil, fmt.Errorf("加载海报%s失败", label)
		}
		return imageToRGBA(im), nil
	}
	pc, err := loadJPEG("assets/poster/poster_pc.jpg", "主图")
	if err != nil {
		return nil, fmt.Errorf("加载海报主图失败：%w", err)
	}
	exportPC, err := loadJPEG("assets/poster/poster_export.jpg", "导出界面")
	if err != nil {
		return nil, fmt.Errorf("加载海报导出界面失败：%w", err)
	}
	phoneEditor, err := loadJPEG("assets/poster/poster_phone_editor.jpg", "手机画布图")
	if err != nil {
		return nil, fmt.Errorf("加载海报手机图失败：%w", err)
	}
	phoneCode, err := loadJPEG("assets/poster/poster_phone_code.jpg", "手机代码图")
	if err != nil {
		return nil, fmt.Errorf("加载海报手机图失败：%w", err)
	}
	logoRaw, err := readPosterAsset("assets/icon.png")
	if err != nil {
		return nil, fmt.Errorf("加载海报 Logo 失败：%w", err)
	}
	logoImg, err := png.Decode(bytes.NewReader(logoRaw))
	if err != nil {
		return nil, fmt.Errorf("加载海报 Logo 失败：%w", err)
	}
	fonts := map[int]*opentype.Font{}
	for weight, name := range map[int]string{
		posterWeightRegular: "assets/poster/NotoSansSC-Regular-subset.ttf",
		posterWeightMedium:  "assets/poster/NotoSansSC-Medium-subset.ttf",
		posterWeightBold:    "assets/poster/NotoSansSC-Bold-subset.ttf",
		posterWeightBlack:   "assets/poster/NotoSansSC-Black-subset.ttf",
	} {
		raw, err := readPosterAsset(name)
		if err != nil {
			return nil, fmt.Errorf("加载海报字体失败：%w", err)
		}
		f, err := opentype.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("解析海报字体失败：%w", err)
		}
		fonts[weight] = f
	}
	posterAssets = posterEmbeddedAssets{
		pc:          pc,
		exportPC:    exportPC,
		phoneEditor: phoneEditor,
		phoneCode:   phoneCode,
		logo:        imageToRGBA(logoImg),
		fonts:       fonts,
	}
	posterAssetsReady = true
	return &posterAssets, nil
}

func imageToRGBA(src image.Image) *image.RGBA {
	if rgba, ok := src.(*image.RGBA); ok && rgba.Bounds().Min == (image.Point{}) {
		return rgba
	}
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.Set(x, y, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

type posterFaceKey struct {
	weight int
	size   float64
}

var (
	posterFacesMu sync.Mutex
	posterFaces   = map[posterFaceKey]font.Face{}
)

func posterFaceFor(weight int, size float64) font.Face {
	key := posterFaceKey{weight: weight, size: size}
	posterFacesMu.Lock()
	defer posterFacesMu.Unlock()
	if f, ok := posterFaces[key]; ok {
		return f
	}
	af, err := loadPosterAssets()
	if err != nil {
		return nil
	}
	otf := af.fonts[weight]
	if otf == nil {
		otf = af.fonts[posterWeightBold]
	}
	if otf == nil {
		return nil
	}
	face, err := opentype.NewFace(otf, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil
	}
	posterFaces[key] = face
	return face
}

type posterColor struct {
	r, g, b, a float64
}

func pcHex(hex uint32) posterColor {
	return posterColor{
		r: float64((hex>>16)&0xff) / 255,
		g: float64((hex>>8)&0xff) / 255,
		b: float64(hex&0xff) / 255,
		a: 1,
	}
}

func (c posterColor) withAlpha(a float64) posterColor {
	c.a = a
	return c
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func lerpF(a, b, t float64) float64 { return a + (b-a)*t }

type posterRenderer struct {
	img    *image.RGBA
	assets *posterEmbeddedAssets
	qr     [][]bool
}

// blend composites a straight-alpha color over the premultiplied RGBA canvas.
func (r *posterRenderer) blend(x, y int, c posterColor, coverage float64) {
	if x < 0 || y < 0 || x >= posterWidth || y >= posterHeight {
		return
	}
	a := clamp01(c.a * coverage)
	if a <= 0 {
		return
	}
	i := r.img.PixOffset(x, y)
	p := r.img.Pix[i : i+4]
	dr, dg, db, da := float64(p[0])/255, float64(p[1])/255, float64(p[2])/255, float64(p[3])/255
	sr, sg, sb := clamp01(c.r)*a, clamp01(c.g)*a, clamp01(c.b)*a
	or := clamp01(sr + dr*(1-a))
	og := clamp01(sg + dg*(1-a))
	ob := clamp01(sb + db*(1-a))
	oa := clamp01(a + da*(1-a))
	p[0] = uint8(math.Round(or * 255))
	p[1] = uint8(math.Round(og * 255))
	p[2] = uint8(math.Round(ob * 255))
	p[3] = uint8(math.Round(oa * 255))
}

func (r *posterRenderer) paintBackground() {
	// Vertical green gradient matching the published OG poster.
	stops := []struct {
		t float64
		c posterColor
	}{
		{0.00, pcHex(0x05130e)},
		{0.36, pcHex(0x071b14)},
		{0.72, pcHex(0x082018)},
		{1.00, pcHex(0x05120d)},
	}
	for y := 0; y < posterHeight; y++ {
		t := float64(y) / float64(posterHeight-1)
		var c posterColor
		for i := 0; i < len(stops)-1; i++ {
			if t >= stops[i].t && t <= stops[i+1].t {
				k := (t - stops[i].t) / (stops[i+1].t - stops[i].t)
				c = posterColor{
					lerpF(stops[i].c.r, stops[i+1].c.r, k),
					lerpF(stops[i].c.g, stops[i+1].c.g, k),
					lerpF(stops[i].c.b, stops[i+1].c.b, k),
					1,
				}
				break
			}
		}
		if c.a == 0 {
			c = stops[len(stops)-1].c
		}
		for x := 0; x < posterWidth; x++ {
			i := r.img.PixOffset(x, y)
			r.img.Pix[i] = uint8(math.Round(c.r * 255))
			r.img.Pix[i+1] = uint8(math.Round(c.g * 255))
			r.img.Pix[i+2] = uint8(math.Round(c.b * 255))
			r.img.Pix[i+3] = 255
		}
	}
	// Soft brand glows and the faint engineering grid.
	r.radialGlow(1000, 380, 430, 400, pcHex(0x45d6a5).withAlpha(48.0/255))
	r.radialGlow(80, 1060, 420, 400, pcHex(0x409baa).withAlpha(38.0/255))
	r.radialGlow(900, 1340, 360, 260, pcHex(0x45d6a5).withAlpha(22.0/255))
	grid := posterColor{153.0 / 255, 230.0 / 255, 198.0 / 255, 9.0 / 255}
	for x := 0; x <= posterWidth; x += 54 {
		r.fillRect(float64(x), 0, 1, posterHeight, grid)
	}
	for y := 0; y <= posterHeight; y += 54 {
		r.fillRect(0, float64(y), posterWidth, 1, grid)
	}
	// Faint circuit traces in the corners.
	trace := pcHex(0x8df2cc).withAlpha(28.0 / 255)
	r.fillRect(40, 936, 170, 2, trace)
	r.fillRect(83, 147, 69, 2, trace)
	r.fillRect(151, 147, 2, 51, trace)
	r.fillRect(41, 1146, 2, 98, trace)
	r.fillRect(41, 1243, 131, 2, trace)
	node := pcHex(0x8df2cc).withAlpha(38.0 / 255)
	r.roundRect(152-9, 198-9, 18, 18, 4, node)
	r.roundRect(42-9, 1146-9, 18, 18, 4, node)
}

type posterPoint struct {
	x, y float64
}

func (r *posterRenderer) fillRect(x, y, w, h float64, c posterColor) {
	x0 := int(math.Floor(x))
	x1 := int(math.Ceil(x + w))
	y0 := int(math.Floor(y))
	y1 := int(math.Ceil(y + h))
	for py := y0; py < y1; py++ {
		cy0 := math.Max(float64(py), y)
		cy1 := math.Min(float64(py+1), y+h)
		if cy1 <= cy0 {
			continue
		}
		for px := x0; px < x1; px++ {
			cx0 := math.Max(float64(px), x)
			cx1 := math.Min(float64(px+1), x+w)
			if cx1 <= cx0 {
				continue
			}
			r.blend(px, py, c, (cx1-cx0)*(cy1-cy0))
		}
	}
}

func (r *posterRenderer) radialGlow(cx, cy, rx, ry float64, c posterColor) {
	x0 := int(math.Max(0, math.Floor(cx-rx)))
	x1 := int(math.Min(posterWidth, math.Ceil(cx+rx)))
	y0 := int(math.Max(0, math.Floor(cy-ry)))
	y1 := int(math.Min(posterHeight, math.Ceil(cy+ry)))
	for y := y0; y < y1; y++ {
		dy := (float64(y) + 0.5 - cy) / ry
		for x := x0; x < x1; x++ {
			dx := (float64(x) + 0.5 - cx) / rx
			d2 := dx*dx + dy*dy
			if d2 >= 1 {
				continue
			}
			f := 1 - math.Sqrt(d2)
			f = f * f * (3 - 2*f)
			r.blend(x, y, c, f)
		}
	}
}

// softScrim paints a feathered dark rounded panel. It sits between the collage
// and the lower-left headline so white copy stays readable over light phone UI.
func (r *posterRenderer) softScrim(x, y, w, h, rad, feather, strength float64) {
	cx, cy := x+w/2, y+h/2
	x0 := int(math.Max(0, math.Floor(x-feather)))
	x1 := int(math.Min(posterWidth, math.Ceil(x+w+feather)))
	y0 := int(math.Max(0, math.Floor(y-feather)))
	y1 := int(math.Min(posterHeight, math.Ceil(y+h+feather)))
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			sdf := roundedBoxSDF(float64(px)+0.5, float64(py)+0.5, cx, cy, w, h, rad)
			cov := 0.5 - sdf/feather
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}
			cov = cov * cov * (3 - 2*cov)
			r.blend(px, py, posterColor{0, 0, 0, 1}, cov*strength)
		}
	}
}

func (r *posterRenderer) polygonGlow(pts []posterPoint, c posterColor) {
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, p := range pts {
		minX, minY = math.Min(minX, p.x), math.Min(minY, p.y)
		maxX, maxY = math.Max(maxX, p.x), math.Max(maxY, p.y)
	}
	for y := int(math.Max(0, minY)); y < int(math.Min(posterHeight, maxY)); y++ {
		for x := int(math.Max(0, minX)); x < int(math.Min(posterWidth, maxX)); x++ {
			if pointInPolygon(float64(x)+0.5, float64(y)+0.5, pts) {
				r.blend(x, y, c, 1)
			}
		}
	}
}

func pointInPolygon(x, y float64, pts []posterPoint) bool {
	inside := false
	j := len(pts) - 1
	for i := 0; i < len(pts); i++ {
		xi, yi := pts[i].x, pts[i].y
		xj, yj := pts[j].x, pts[j].y
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			inside = !inside
		}
		j = i
	}
	return inside
}

func roundedBoxSDF(px, py, cx, cy, w, h, rad float64) float64 {
	rad = math.Min(rad, math.Min(w, h)/2)
	qx := math.Abs(px-cx) - (w/2 - rad)
	qy := math.Abs(py-cy) - (h/2 - rad)
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - rad
}

func (r *posterRenderer) roundRect(x, y, w, h, rad float64, c posterColor) {
	if w <= 0 || h <= 0 {
		return
	}
	x0 := int(math.Floor(x)) - 1
	x1 := int(math.Ceil(x+w)) + 1
	y0 := int(math.Floor(y)) - 1
	y1 := int(math.Ceil(y+h)) + 1
	cx, cy := x+w/2, y+h/2
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			d := roundedBoxSDF(float64(px)+0.5, float64(py)+0.5, cx, cy, w, h, rad)
			cov := clamp01(0.5 - d)
			if cov > 0 {
				r.blend(px, py, c, cov)
			}
		}
	}
}

func (r *posterRenderer) roundRectStroke(x, y, w, h, rad, stroke float64, c posterColor) {
	if w <= 0 || h <= 0 || stroke <= 0 {
		return
	}
	x0 := int(math.Floor(x-stroke)) - 1
	x1 := int(math.Ceil(x+w+stroke)) + 1
	y0 := int(math.Floor(y-stroke)) - 1
	y1 := int(math.Ceil(y+h+stroke)) + 1
	cx, cy := x+w/2, y+h/2
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			d := roundedBoxSDF(float64(px)+0.5, float64(py)+0.5, cx, cy, w, h, rad)
			cov := clamp01(0.5-d) - clamp01(0.5-(d+stroke))
			if cov > 0 {
				r.blend(px, py, c, cov)
			}
		}
	}
}

func (r *posterRenderer) softShadow(x, y, w, h, rad, blur, offsetY float64, strength float64) {
	for i := 7; i >= 0; i-- {
		t := float64(i) / 7
		e := blur * t
		c := posterColor{0, 0, 0, strength * (1 - t*0.72)}
		r.roundRect(x-e, y+offsetY-e, w+2*e, h+2*e, rad+e, c)
	}
}

func (r *posterRenderer) rotatedRoundRect(cx, cy, w, h, angleDeg, rad float64, fill *posterColor, stroke *posterColor, strokeW float64) {
	rad = math.Min(rad, math.Min(w, h)/2)
	radA := angleDeg * math.Pi / 180
	cosA, sinA := math.Cos(radA), math.Sin(radA)
	extent := math.Hypot(w, h)/2 + strokeW + 2
	x0, x1 := int(math.Max(0, math.Floor(cx-extent))), int(math.Min(posterWidth, math.Ceil(cx+extent)))
	y0, y1 := int(math.Max(0, math.Floor(cy-extent))), int(math.Min(posterHeight, math.Ceil(cy+extent)))
	for py := y0; py < y1; py++ {
		dy := float64(py) + 0.5 - cy
		for px := x0; px < x1; px++ {
			dx := float64(px) + 0.5 - cx
			lx := dx*cosA + dy*sinA
			ly := -dx*sinA + dy*cosA
			qx := math.Abs(lx) - (w/2 - rad)
			qy := math.Abs(ly) - (h/2 - rad)
			d := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - rad
			if fill != nil {
				if cov := clamp01(0.5 - d); cov > 0 {
					r.blend(px, py, *fill, cov)
				}
			}
			if stroke != nil && strokeW > 0 {
				if cov := clamp01(0.5-d) - clamp01(0.5-(d+strokeW)); cov > 0 {
					r.blend(px, py, *stroke, cov)
				}
			}
		}
	}
}

func (r *posterRenderer) drawRotatedImage(src *image.RGBA, cx, cy, w, h, angleDeg, rad float64) {
	radA := angleDeg * math.Pi / 180
	cosA, sinA := math.Cos(radA), math.Sin(radA)
	extent := math.Hypot(w, h)/2 + 2
	x0, x1 := int(math.Max(0, math.Floor(cx-extent))), int(math.Min(posterWidth, math.Ceil(cx+extent)))
	y0, y1 := int(math.Max(0, math.Floor(cy-extent))), int(math.Min(posterHeight, math.Ceil(cy+extent)))
	sw, sh := float64(src.Rect.Dx()), float64(src.Rect.Dy())
	for py := y0; py < y1; py++ {
		dy := float64(py) + 0.5 - cy
		for px := x0; px < x1; px++ {
			dx := float64(px) + 0.5 - cx
			lx := dx*cosA + dy*sinA
			ly := -dx*sinA + dy*cosA
			qx := math.Abs(lx) - (w/2 - rad)
			qy := math.Abs(ly) - (h/2 - rad)
			d := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - rad
			cov := clamp01(0.5 - d)
			if cov <= 0 {
				continue
			}
			u := (lx + w/2) / w
			v := (ly + h/2) / h
			if u < 0 || u > 1 || v < 0 || v > 1 {
				continue
			}
			sr, sg, sb, sa := sampleBilinearRGBA(src, u*sw-0.5, v*sh-0.5)
			r.blend(px, py, posterColor{sr, sg, sb, sa}, cov)
		}
	}
}

func sampleBilinearRGBA(src *image.RGBA, fx, fy float64) (r, g, b, a float64) {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	if fx < 0 {
		fx = 0
	}
	if fy < 0 {
		fy = 0
	}
	if fx > float64(w-1) {
		fx = float64(w - 1)
	}
	if fy > float64(h-1) {
		fy = float64(h - 1)
	}
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	x1 := x0 + 1
	if x1 >= w {
		x1 = w - 1
	}
	y1 := y0 + 1
	if y1 >= h {
		y1 = h - 1
	}
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	// image.RGBA is premultiplied; interpolate premultiplied channels, then
	// un-premultiply so the manual blender receives straight alpha.
	sample := func(x, y int) (float64, float64, float64, float64) {
		i := src.PixOffset(x, y)
		a := float64(src.Pix[i+3]) / 255
		return float64(src.Pix[i]) / 255, float64(src.Pix[i+1]) / 255, float64(src.Pix[i+2]) / 255, a
	}
	r00, g00, b00, a00 := sample(x0, y0)
	r10, g10, b10, a10 := sample(x1, y0)
	r01, g01, b01, a01 := sample(x0, y1)
	r11, g11, b11, a11 := sample(x1, y1)
	mix := func(v00, v10, v01, v11 float64) float64 {
		top := v00 + (v10-v00)*tx
		bot := v01 + (v11-v01)*tx
		return top + (bot-top)*ty
	}
	pr, pg, pb, pa := mix(r00, r10, r01, r11), mix(g00, g10, g01, g11), mix(b00, b10, b01, b11), mix(a00, a10, a01, a11)
	if pa <= 0 {
		return 0, 0, 0, 0
	}
	return clamp01(pr / pa), clamp01(pg / pa), clamp01(pb / pa), clamp01(pa)
}

func (r *posterRenderer) drawPhotoFrame(src *image.RGBA, cx, cy, w, h, angleDeg, rad, pad float64) {
	frame := pcHex(0x0a211a)
	edge := pcHex(0x8ff7c8).withAlpha(0.38)
	// Layered dark frames give a soft rim without a heavy blur pass.
	for i := 3; i >= 1; i-- {
		r.rotatedRoundRect(cx, cy+4, w+2*pad+float64(i)*8, h+2*pad+float64(i)*8, angleDeg, rad+pad+float64(i)*4,
			&posterColor{0, 0, 0, 0.06}, nil, 0)
	}
	r.rotatedRoundRect(cx, cy, w+2*pad, h+2*pad, angleDeg, rad+pad, &frame, &edge, 1.6)
	r.drawRotatedImage(src, cx, cy, w, h, angleDeg, rad)
}

func (r *posterRenderer) measureText(s string, weight int, size float64) float64 {
	face := posterFaceFor(weight, size)
	if face == nil {
		return 0
	}
	return float64(font.MeasureString(face, s)) / 64
}

func (r *posterRenderer) drawText(s string, x, baseline, size float64, weight int, c posterColor, align string) float64 {
	w := r.measureText(s, weight, size)
	switch align {
	case "center":
		x -= w / 2
	case "right":
		x -= w
	}
	face := posterFaceFor(weight, size)
	if face == nil || c.a <= 0 {
		return w
	}
	col := color.NRGBA{
		R: uint8(math.Round(clamp01(c.r) * 255)),
		G: uint8(math.Round(clamp01(c.g) * 255)),
		B: uint8(math.Round(clamp01(c.b) * 255)),
		A: uint8(math.Round(clamp01(c.a) * 255)),
	}
	d := font.Drawer{
		Dst:  r.img,
		Src:  image.NewUniform(col),
		Face: face,
		Dot:  fixed.Point26_6{X: fixed.Int26_6(math.Round(x * 64)), Y: fixed.Int26_6(math.Round(baseline * 64))},
	}
	d.DrawString(s)
	return w
}

func (r *posterRenderer) baselineForTop(top, size float64, weight int) float64 {
	// The reference OG poster positions text by the top of its em box; CJK
	// glyphs ink from roughly the baseline upward, so the baseline sits one em
	// below the top coordinate.
	return top + size
}

func (r *posterRenderer) drawTextTop(s string, x, top, size float64, weight int, c posterColor, align string) float64 {
	return r.drawText(s, x, r.baselineForTop(top, size, weight), size, weight, c, align)
}

func (r *posterRenderer) drawTextShadow(s string, x, baseline, size float64, weight int, c posterColor, align string, shadow posterColor, dx, dy float64) float64 {
	r.drawText(s, x+dx, baseline+dy, size, weight, shadow, align)
	return r.drawText(s, x, baseline, size, weight, c, align)
}

// boxBlurAlpha applies a separable box blur to a normalized alpha mask.
func boxBlurAlpha(src []float64, w, h, radius int) []float64 {
	if radius <= 0 || w <= 0 || h <= 0 {
		out := make([]float64, len(src))
		copy(out, src)
		return out
	}
	tmp := make([]float64, len(src))
	dst := make([]float64, len(src))
	win := float64(radius*2 + 1)
	edge := func(v, max int) int {
		if v < 0 {
			return 0
		}
		if v >= max {
			return max - 1
		}
		return v
	}
	for y := 0; y < h; y++ {
		row := y * w
		sum := 0.0
		for k := -radius; k <= radius; k++ {
			sum += src[row+edge(k, w)]
		}
		for x := 0; x < w; x++ {
			tmp[row+x] = sum / win
			sum -= src[row+edge(x-radius, w)]
			sum += src[row+edge(x+radius+1, w)]
		}
	}
	for x := 0; x < w; x++ {
		sum := 0.0
		for k := -radius; k <= radius; k++ {
			sum += tmp[edge(k, h)*w+x]
		}
		for y := 0; y < h; y++ {
			dst[y*w+x] = sum / win
			sum -= tmp[edge(y-radius, h)*w+x]
			sum += tmp[edge(y+radius+1, h)*w+x]
		}
	}
	return dst
}

// drawTextSoftShadow renders a blurred, offset drop shadow for one line of text.
func (r *posterRenderer) drawTextSoftShadow(s string, x, baseline, size float64, weight int, align string, shadowAlpha, blur, dx, dy float64) {
	face := posterFaceFor(weight, size)
	textW := r.measureText(s, weight, size)
	if face == nil || textW <= 0 || shadowAlpha <= 0 {
		return
	}
	left := x
	switch align {
	case "center":
		left -= textW / 2
	case "right":
		left -= textW
	}
	pad := int(math.Ceil(blur*2)) + 2
	metrics := face.Metrics()
	ascent := metrics.Ascent.Ceil() + pad
	descent := metrics.Descent.Ceil() + pad
	maskW := int(math.Ceil(textW)) + pad*2 + 2
	maskH := ascent + descent
	if maskW <= 0 || maskH <= 0 {
		return
	}
	originX := int(math.Floor(left)) - pad
	originY := int(math.Floor(baseline)) - ascent
	mask := image.NewAlpha(image.Rect(0, 0, maskW, maskH))
	d := font.Drawer{
		Dst:  mask,
		Src:  image.Opaque,
		Face: face,
		Dot: fixed.Point26_6{
			X: fixed.Int26_6(math.Round((left - float64(originX)) * 64)),
			Y: fixed.Int26_6(math.Round((baseline - float64(originY)) * 64)),
		},
	}
	d.DrawString(s)
	alpha := make([]float64, maskW*maskH)
	for y := 0; y < maskH; y++ {
		off := mask.PixOffset(0, y)
		for x := 0; x < maskW; x++ {
			alpha[y*maskW+x] = float64(mask.Pix[off+x]) / 255
		}
	}
	radius := int(math.Round(blur * 0.6))
	if radius < 1 {
		radius = 1
	}
	alpha = boxBlurAlpha(boxBlurAlpha(alpha, maskW, maskH, radius), maskW, maskH, radius)
	sx := originX + int(math.Round(dx))
	sy := originY + int(math.Round(dy))
	shade := posterColor{0, 0, 0, 1}
	for y := 0; y < maskH; y++ {
		for x := 0; x < maskW; x++ {
			a := alpha[y*maskW+x]
			if a <= 0.002 {
				continue
			}
			r.blend(sx+x, sy+y, shade, shadowAlpha*a)
		}
	}
}

func (r *posterRenderer) drawTextTopWithSoftShadow(s string, x, top, size float64, weight int, c posterColor, align string, shadowAlpha, blur, dx, dy float64) float64 {
	baseline := r.baselineForTop(top, size, weight)
	r.drawTextSoftShadow(s, x, baseline, size, weight, align, shadowAlpha, blur, dx, dy)
	return r.drawText(s, x, baseline, size, weight, c, align)
}

func (r *posterRenderer) drawMixedLineLeftShadowed(segments []struct {
	text   string
	weight int
	size   float64
	color  posterColor
}, x, top, shadowAlpha, blur, dx, dy float64) float64 {
	total := 0.0
	for _, seg := range segments {
		total += r.measureText(seg.text, seg.weight, seg.size)
	}
	baseline := r.baselineForTop(top, segments[0].size, segments[0].weight)
	cx := x
	for _, seg := range segments {
		r.drawTextSoftShadow(seg.text, cx, baseline, seg.size, seg.weight, "left", shadowAlpha, blur, dx, dy)
		cx += r.measureText(seg.text, seg.weight, seg.size)
	}
	cx = x
	for _, seg := range segments {
		w := r.drawText(seg.text, cx, baseline, seg.size, seg.weight, seg.color, "left")
		cx += w
	}
	return total
}

func (r *posterRenderer) drawMixedLineLeft(segments []struct {
	text   string
	weight int
	size   float64
	color  posterColor
}, x, top float64) float64 {
	total := 0.0
	for _, seg := range segments {
		total += r.measureText(seg.text, seg.weight, seg.size)
	}
	baseline := r.baselineForTop(top, segments[0].size, segments[0].weight)
	cx := x
	for _, seg := range segments {
		w := r.drawText(seg.text, cx, baseline, seg.size, seg.weight, seg.color, "left")
		cx += w
	}
	return total
}

func (r *posterRenderer) drawMixedLineCentered(segments []struct {
	text   string
	weight int
	size   float64
	color  posterColor
}, centerX, top float64) float64 {
	total := 0.0
	for _, seg := range segments {
		total += r.measureText(seg.text, seg.weight, seg.size)
	}
	baseline := r.baselineForTop(top, segments[0].size, segments[0].weight)
	cx := centerX - total/2
	for _, seg := range segments {
		w := r.drawText(seg.text, cx, baseline, seg.size, seg.weight, seg.color, "left")
		cx += w
	}
	return total
}

// drawRotatedText draws a short label rotated around (cx, cy). It is used for
// the tilted callout pills in the device collage.
func (r *posterRenderer) drawRotatedText(s string, cx, cy, size float64, weight int, c posterColor, angleDeg float64) {
	face := posterFaceFor(weight, size)
	if face == nil || c.a <= 0 {
		return
	}
	textW := r.measureText(s, weight, size)
	tmpW := int(math.Ceil(textW)) + 8
	tmpH := int(math.Ceil(size*1.45)) + 4
	if tmpW <= 0 || tmpH <= 0 {
		return
	}
	tmp := image.NewRGBA(image.Rect(0, 0, tmpW, tmpH))
	col := color.NRGBA{
		R: uint8(math.Round(clamp01(c.r) * 255)),
		G: uint8(math.Round(clamp01(c.g) * 255)),
		B: uint8(math.Round(clamp01(c.b) * 255)),
		A: uint8(math.Round(clamp01(c.a) * 255)),
	}
	d := font.Drawer{
		Dst:  tmp,
		Src:  image.NewUniform(col),
		Face: face,
		Dot: fixed.Point26_6{
			X: fixed.Int26_6(math.Round(4 * 64)),
			Y: fixed.Int26_6(math.Round((float64(tmpH)/2 + size*0.36) * 64)),
		},
	}
	d.DrawString(s)
	r.drawRotatedImage(tmp, cx, cy, float64(tmpW), float64(tmpH), angleDeg, 0)
}

// drawRotatedWindow composites a screenshot (optionally framed) with a soft
// drop shadow at an arbitrary center and angle.
func (r *posterRenderer) drawRotatedWindow(src *image.RGBA, cx, cy, w, h, angleDeg, rad, borderW float64, borderColor posterColor, shadowStrength, shadowDy float64) {
	if shadowStrength > 0 {
		for i := 6; i >= 1; i-- {
			grow := float64(i) * 7
			r.rotatedRoundRect(cx, cy+shadowDy, w+2*borderW+grow, h+2*borderW+grow, angleDeg, rad+float64(i)*3.5,
				&posterColor{0, 0, 0, shadowStrength * 0.13}, nil, 0)
		}
	}
	if borderW > 0 {
		r.rotatedRoundRect(cx, cy, w+2*borderW, h+2*borderW, angleDeg, rad+borderW, &borderColor, nil, 0)
	}
	r.drawRotatedImage(src, cx, cy, w, h, angleDeg, rad)
}

// drawPhoneFrame wraps a mobile screenshot in a dark rounded phone frame with
// a subtle rim highlight, matching the original OG collage.
func (r *posterRenderer) drawPhoneFrame(src *image.RGBA, screenW, angleDeg, cx, cy float64) {
	sw := screenW
	sh := sw * float64(src.Rect.Dy()) / float64(src.Rect.Dx())
	bezel, topExtra := 5.0, 8.0
	fw, fh := sw+bezel*2, sh+bezel*2+topExtra
	for i := 6; i >= 1; i-- {
		grow := float64(i) * 6
		r.rotatedRoundRect(cx+2, cy+16, fw+grow, fh+grow, angleDeg, 28+float64(i)*3,
			&posterColor{0, 0, 0, 0.085}, nil, 0)
	}
	frame := posterColor{18.0 / 255, 32.0 / 255, 26.0 / 255, 1}
	rim := pcHex(0xd6f7e9).withAlpha(72.0 / 255)
	r.rotatedRoundRect(cx, cy, fw, fh, angleDeg, 27, &frame, &rim, 1)
	radA := angleDeg * math.Pi / 180
	// The screen sits 4px below the frame center because the top bezel is
	// slightly thicker than the side bezels.
	sx := cx - 4*math.Sin(radA)
	sy := cy + 4*math.Cos(radA)
	r.drawRotatedImage(src, sx, sy, sw, sh, angleDeg, 21)
}

func (r *posterRenderer) drawRotatedCapsule(x, top float64, label string, bg, fg posterColor, angleDeg float64) float64 {
	size := 29.0
	textW := r.measureText(label, posterWeightBold, size)
	w := math.Round(textW) + 46
	h := 54.0
	cx, cy := x+w/2, top+h/2
	for i := 5; i >= 1; i-- {
		r.rotatedRoundRect(cx+2, cy+8, w+float64(i)*7, h+float64(i)*6, angleDeg, h/2+float64(i)*3,
			&posterColor{0, 0, 0, 0.08}, nil, 0)
	}
	outline := posterColor{13.0 / 255, 31.0 / 255, 24.0 / 255, 36.0 / 255}
	r.rotatedRoundRect(cx, cy, w, h, angleDeg, h/2, &bg, &outline, 1)
	r.drawRotatedText(label, cx, cy, size, posterWeightBold, fg, angleDeg)
	return w
}

func trimQRQuietZone(bitmap [][]bool) [][]bool {
	n := len(bitmap)
	if n == 0 {
		return bitmap
	}
	top, bottom, left, right := n, -1, n, -1
	for y := 0; y < n; y++ {
		for x := 0; x < len(bitmap[y]); x++ {
			if bitmap[y][x] {
				if y < top {
					top = y
				}
				if y > bottom {
					bottom = y
				}
				if x < left {
					left = x
				}
				if x > right {
					right = x
				}
			}
		}
	}
	if bottom < top || right < left {
		return bitmap
	}
	out := make([][]bool, bottom-top+1)
	for y := top; y <= bottom; y++ {
		out[y-top] = append([]bool(nil), bitmap[y][left:right+1]...)
	}
	return out
}

func (r *posterRenderer) drawQRCode(x, y, boxSize float64) {
	if len(r.qr) == 0 {
		return
	}
	n := len(r.qr)
	module := int(math.Floor(boxSize / float64(n)))
	if module < 1 {
		module = 1
	}
	side := module * n
	startX := int(math.Round(x + (boxSize-float64(side))/2))
	startY := int(math.Round(y + (boxSize-float64(side))/2))
	ink := pcHex(0x082d22)
	for row := 0; row < n; row++ {
		for col := 0; col < n; col++ {
			if !r.qr[row][col] {
				continue
			}
			r.fillRect(float64(startX+col*module), float64(startY+row*module), float64(module), float64(module), ink)
		}
	}
}

func (r *posterRenderer) paintHeader() {
	white := pcHex(0xf4fbf7)
	// Centered brand mark + wordmark, matching the published OG poster.
	logoSize := 60.0
	wordSize := 46.0
	wordW := r.measureText("TileMCU", posterWeightBold, wordSize)
	gap := 16.0
	startX := (posterWidth - (logoSize + gap + wordW)) / 2
	r.drawRotatedImage(r.assets.logo, startX+logoSize/2, 30+logoSize/2, logoSize, logoSize, 0, 15)
	r.drawText("TileMCU", startX+logoSize+gap, 64+wordSize*0.35, wordSize, posterWeightBold, white, "left")
	r.fillRect(72, 102, 936, 1, white.withAlpha(28.0/255))
}

func (r *posterRenderer) paintHero() {
	white := pcHex(0xf4fbf7)
	mint := pcHex(0x8df2cc)
	// Centered two-line hero title, with mint emphasis on 搭积木.
	r.drawTextTop("让单片机毕设", posterWidth/2, 98, 84, posterWeightBlack, white, "center")
	r.drawMixedLineCentered([]struct {
		text   string
		weight int
		size   float64
		color  posterColor
	}{
		{"像", posterWeightBlack, 84, white},
		{"搭积木", posterWeightBlack, 84, mint},
		{"一样简单", posterWeightBlack, 84, white},
	}, posterWidth/2, 186)

	// Main PC window, narrowed slightly so the 3:4 composition keeps breathing room.
	mainW := 860.0
	mainH := mainW * float64(r.assets.pc.Rect.Dy()) / float64(r.assets.pc.Rect.Dx())
	mainX, mainY := 110.0, 300.0
	r.radialGlow(540, mainY+mainH/2, 480, 280, pcHex(0x45d6a5).withAlpha(0.10))
	r.drawRotatedWindow(r.assets.pc, mainX+mainW/2, mainY+mainH/2, mainW, mainH, 0, 20, 2,
		pcHex(0x8df2cc).withAlpha(90.0/255), 0.62, 24)

	// Secondary PC export window tucked on the lower right.
	exportW := 560.0
	exportH := exportW * float64(r.assets.exportPC.Rect.Dy()) / float64(r.assets.exportPC.Rect.Dx())
	r.drawRotatedWindow(r.assets.exportPC, 650, 828, exportW, exportH, -2.0, 15, 4,
		white, 0.62, 22)

	// Two phone UI previews overlapping the PC windows: code phone behind,
	// canvas phone on top at the left.
	r.drawPhoneFrame(r.assets.phoneCode, 152, -3.5, 330, 836)
	r.drawPhoneFrame(r.assets.phoneEditor, 156, 4.0, 170, 856)

	// Darken the light phone bottoms behind the headline while keeping pills crisp.
	r.softScrim(16, 952, 680, 192, 44, 72, 0.86)

	// Three selling-point pills laid across the bottom of the collage, kept
	// clear of the larger QR card on the right.
	px := 30.0
	px += r.drawRotatedCapsule(px, 908, "手机随时修改", mint, pcHex(0x0d1f18), -2.5) + 8
	px += r.drawRotatedCapsule(px, 908, "连接 AI 编写", pcHex(0x102c23), white, 1.5) + 8
	r.drawRotatedCapsule(px, 908, "海量毕设模板", white, pcHex(0x0d1f18), 2.0)
}

func (r *posterRenderer) paintFooter(code string) {
	white := pcHex(0xf4fbf7)
	mint := pcHex(0x8df2cc)
	ink := pcHex(0x0d1f18)
	faint := pcHex(0xffffff).withAlpha(0.42)

	// Invite code card in the earlier panel style, bottom aligned with the QR card.
	cardX, cardY, cardW, cardH := 64.0, 1158.0, 620.0, 174.0

	r.softShadow(cardX, cardY, cardW, cardH, 24, 26, 10, 0.22)
	r.roundRect(cardX, cardY, cardW, cardH, 24, pcHex(0xffffff).withAlpha(0.075))
	r.roundRectStroke(cardX, cardY, cardW, cardH, 24, 2, pcHex(0x8df2cc).withAlpha(0.55))
	r.roundRect(cardX+26, cardY, 132, 3, 1.5, pcHex(0xb5ffdf).withAlpha(0.85))

	r.drawTextTop("好友专属邀请码", cardX+28, cardY+18, 25, posterWeightBold, mint, "left")

	codeRunes := []rune(strings.ToUpper(strings.TrimSpace(code)))
	if len(codeRunes) > 12 {
		codeRunes = codeRunes[:12]
	}
	if len(codeRunes) == 0 {
		codeRunes = []rune("------")
	}
	gap := 12.0
	tileW, tileH := 84.0, 86.0
	if len(codeRunes) > 6 {
		tileW = math.Max(40, (cardW-56-gap*float64(len(codeRunes)-1))/float64(len(codeRunes)))
	}
	tileY := cardY + 60
	tileX := cardX + 28
	fontSize := math.Min(56, tileW*0.72)
	for i, ch := range codeRunes {
		x := tileX + float64(i)*(tileW+gap)
		r.roundRect(x, tileY, tileW, tileH, 16, pcHex(0xeffff7))
		r.roundRectStroke(x, tileY, tileW, tileH, 16, 1.2, pcHex(0xffffff).withAlpha(0.85))
		r.drawText(string(ch), x+tileW/2, tileY+tileH/2+fontSize*0.36, fontSize, posterWeightBlack, pcHex(0x083b2b), "center")
	}

	// QR card: quiet-zone-trimmed QR code filling the card width, with a more
	// spacious, larger caption pair lifted higher; bottom aligns with invite card.
	qx, qy, qw, qh := 696.0, 924.0, 312.0, 408.0
	r.softShadow(qx, qy, qw, qh, 22, 28, 18, 0.34)
	r.roundRect(qx, qy, qw, qh, 22, pcHex(0xf8fcfa))
	qrSide := 290.0
	qrX := qx + (qw-qrSide)/2
	qrY := qy + 8
	r.drawQRCode(qrX, qrY, qrSide)
	r.drawTextTop("扫码开始做毕设", qx+qw/2, qrY+qrSide+8, 34, posterWeightBold, ink, "center")
	r.drawTextTop("好友邀你享云备份", qx+qw/2, 1283, 22, posterWeightBold, pcHex(0x5a7067), "center")

	// Lower-left copy block is painted after the cards so the QR card's soft
	// shadow cannot dim the last glyph of the second line. The first line is
	// smaller and centered over the invite card; the second line grows to meet
	// the invite card's right border, with a clear gap between the two lines.
	r.drawTextTopWithSoftShadow("拖完连线，直接导出", cardX+cardW/2, 1000, 48, posterWeightBold, white, "center", 0.68, 7, 0, 4)
	line2Size := 47.9
	line2W := r.measureText("可编译的", posterWeightBold, line2Size) +
		r.measureText("单片机毕设", posterWeightBold, line2Size) +
		r.measureText("完整工程", posterWeightBold, line2Size)
	line2X := cardX + cardW - line2W + 2.4
	r.drawMixedLineLeftShadowed([]struct {
		text   string
		weight int
		size   float64
		color  posterColor
	}{
		{"可编译的", posterWeightBold, line2Size, white},
		{"单片机毕设", posterWeightBold, line2Size, mint},
		{"完整工程", posterWeightBold, line2Size, white},
	}, line2X, 1070, 0.68, 6, 0, 3)

	// Footer: one quiet row matching the old closing slogan's tone, under the
	// same long divider used at the top of the poster.
	r.fillRect(72, 1360, 936, 1, white.withAlpha(28.0/255))
	r.drawTextTop("Tilemcu.com", 72, 1364, 44, posterWeightBold, faint, "left")
	r.drawTextTop("拖拽一下 开发如此简单", 1008, 1378, 30, posterWeightBold, faint, "right")
}

func renderInvitePoster(code string) (image.Image, []byte, error) {
	code = normalizeInviteCodeInput(code)
	if code == "" {
		return nil, nil, errors.New("当前账号暂无可用邀请码，请稍后重试")
	}
	assets, err := loadPosterAssets()
	if err != nil {
		return nil, nil, err
	}
	qr, err := qrcode.New(invitePosterLink(code), qrcode.Medium)
	if err != nil {
		return nil, nil, fmt.Errorf("生成邀请二维码失败：%w", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, posterWidth, posterHeight))
	r := &posterRenderer{img: img, assets: assets, qr: trimQRQuietZone(qr.Bitmap())}
	r.paintBackground()
	r.paintHeader()
	r.paintHero()
	r.paintFooter(code)

	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, nil, fmt.Errorf("编码海报 PNG 失败：%w", err)
	}
	return img, buf.Bytes(), nil
}
