package app

import "github.com/egoist/mygo/ui"

// canvasBlockStyle holds the expensive, position-independent lookups for a
// block: its definition pointer, category colour and Remix icon.
type canvasBlockStyle struct {
	ready bool
	def   *BlockDef
	color ui.Color
	icon  *ui.SVG
}

// canvasBlockText holds the fully computed, untruncated canvas strings. Fit
// to the card width is still done while drawing because it depends on zoom.
type canvasBlockText struct {
	ready    bool
	title    string
	typeText string
	summary  string
	footer   string
}

type canvasBlockVisual struct {
	style canvasBlockStyle
	text  canvasBlockText
}

// ensureCanvasVisualCache resets the lazily-filled cache whenever the project,
// its edit revision or the theme polarity changes. Block coordinates are not
// cached here, so dragging a block does not invalidate any text or icon.
func (a *App) ensureCanvasVisualCache(pal palette) {
	if a.canvasVisualProj == a.proj && a.canvasVisualRev == a.projectRev && a.canvasVisualDark == pal.Dark && a.canvasVisualMap != nil {
		return
	}
	if a.canvasVisualMap == nil {
		a.canvasVisualMap = make(map[*Block]*canvasBlockVisual, 128)
	} else {
		clear(a.canvasVisualMap)
	}
	a.canvasVisualProj = a.proj
	a.canvasVisualRev = a.projectRev
	a.canvasVisualDark = pal.Dark
}

// canvasMiniCardFill blends a card's category accent into the surface colour
// for the single-op dense-overview tile. Kept opaque so hardware/software
// compositing does not need an extra layer for hundreds of tiny cards.
func canvasMiniCardFill(surface, accent ui.Color) ui.Color {
	mix := func(a, b uint8) uint8 {
		return uint8((int(a)*82 + int(b)*18 + 50) / 100)
	}
	return ui.RGB(mix(surface.R, accent.R), mix(surface.G, accent.G), mix(surface.B, accent.B))
}

// canvasFastInteraction reports whether the canvas is mid-gesture, where
// dropping secondary text detail keeps pointer tracking responsive.
func (a *App) canvasFastInteraction() bool {
	return a.panning || a.pinchActive || a.pinchLatch || a.minimapDrag ||
		(a.dragBlockID != "" && a.dragMoved) || a.marqueeActive
}

func (a *App) canvasVisualFor(b *Block, pal palette) *canvasBlockVisual {
	if b == nil {
		return nil
	}
	a.ensureCanvasVisualCache(pal)
	e := a.canvasVisualMap[b]
	if e == nil {
		e = &canvasBlockVisual{}
		a.canvasVisualMap[b] = e
	}
	return e
}

func (a *App) canvasStyleForBlock(b *Block, pal palette) *canvasBlockStyle {
	e := a.canvasVisualFor(b, pal)
	if e == nil {
		return nil
	}
	if !e.style.ready {
		def := BlockDefByType(b.Type)
		e.style.def = def
		if def != nil {
			e.style.color = blockColorForBlock(b, def, pal)
			e.style.icon = remixIcon(blockIconForBlock(b))
		}
		e.style.ready = true
	}
	return &e.style
}

func (a *App) canvasTextForBlock(b *Block, pal palette) *canvasBlockText {
	e := a.canvasVisualFor(b, pal)
	if e == nil {
		return nil
	}
	if !e.text.ready {
		typeText := ""
		if style := a.canvasStyleForBlock(b, pal); style != nil && style.def != nil {
			typeText = style.def.Name
			if b.Type == "code.function" {
				typeText = "导入函数"
			}
		}
		e.text.title = BlockLabel(b, a.proj)
		e.text.typeText = typeText
		e.text.summary = BlockSummary(b, a.proj)
		e.text.footer = blockFooter(b)
		e.text.ready = true
	}
	return &e.text
}
