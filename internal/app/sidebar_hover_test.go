package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The collapse pill sits on top of the sidebar divider's vertical line. On
// hover/drag the line must not show through the pill button.
func TestSidebarDividerHoverLineDoesNotBleedThroughPill(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	a.uiMode = uiModePro // both desktop sidebars are visible in pro mode
	tt := ui.NewTester(a.view, 1280, 800)

	for _, label := range []string{"收起左侧栏", "收起右侧栏"} {
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatalf("divider %q not found", label)
		}
		cx := rect.X + rect.W/2
		cy := rect.Y + rect.H/2
		tt.Move(cx, cy)
		tt.Frame()

		img := tt.Image()
		// Sample a row inside the pill, above the arrow icon. The center
		// column used to contain the translucent-line bleed; a point 4px to
		// the side is always plain pill background.
		y := int(cy - 12)
		xCenter := int(cx)
		xSide := int(cx - 4)
		center := img.RGBAAt(xCenter, y)
		side := img.RGBAAt(xSide, y)
		if center != side {
			t.Fatalf("%s: hover line bleeds through collapse pill at y=%d: center=%v side=%v", label, y, center, side)
		}
		// Move away so the next hover starts from a clean state.
		tt.Move(10, 10)
		tt.Frame()
	}
}
