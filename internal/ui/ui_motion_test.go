package ui

import "testing"

func TestSidebarTransitionDoesNotRelayoutGeometry(t *testing.T) {
	for _, left := range []bool{true, false} {
		tr := SidebarTransition(left)
		if !tr.Colors {
			t.Fatalf("SidebarTransition(%v) must opt into color transitions so the toolkit does not animate Position/Size/Shadows", left)
		}
		if tr.Position || tr.Size || tr.Shadows {
			t.Fatalf("SidebarTransition(%v) must not animate geometry/shadows: %+v", left, tr)
		}
		if tr.Enter == nil || tr.Exit == nil {
			t.Fatalf("SidebarTransition(%v) should keep enter/exit slide motion", left)
		}
	}
}

func TestBackdropFadeIsShortAndEased(t *testing.T) {
	if BackdropFade.Duration <= 0 || BackdropFade.Ease == nil {
		t.Fatalf("backdrop fade should be a short eased tween: %+v", BackdropFade)
	}
}

func TestPaneTransitionOnlyAnimatesColorsAndFades(t *testing.T) {
	tr := PaneTransition()
	if !tr.Colors || tr.Position || tr.Size || tr.Shadows {
		t.Fatalf("PaneTransition should only animate colors (no relayout geometry): %+v", tr)
	}
	if tr.Enter == nil || tr.Exit == nil {
		t.Fatalf("PaneTransition should animate enter and exit")
	}
	if tr.ExitDuration <= 0 || tr.ExitDuration >= tr.Duration {
		t.Fatalf("PaneTransition should leave faster than it enters so tabs feel snappy: exit=%v enter=%v", tr.ExitDuration, tr.Duration)
	}
}
