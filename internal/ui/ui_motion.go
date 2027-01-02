package ui

import (
	"time"

	myui "github.com/egoist/mygo/ui"
)

// Motion tokens for TileMCU. Everything here goes through mygo's animation
// primitives so reduced-motion preferences are honored automatically: moving
// pose/layout changes settle instantly while pure fades still ease.
const (
	MotionFast = 120 * time.Millisecond
	MotionBase = 180 * time.Millisecond
)

var (
	// PressSpring is short and nearly critically damped: buttons should answer
	// the pointer immediately without a long, repaint-heavy bounce tail.
	PressSpring   = myui.Animation{Spring: myui.SpringOptions{Duration: 150 * time.Millisecond, Bounce: 0.08}}
	ChevronSpring = myui.Animation{Spring: myui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.05}}
	DialogSpring  = myui.Animation{Spring: myui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0.10}}
)

// ColorsOnly keeps hover and state colors immediate. Animating color changes
// on every hover forces the toolkit to repaint the whole scene for several
// frames while the pointer travels across toolbars and lists; professional
// desktop tools keep hover feedback instantaneous for the same reason.
func ColorsOnly(e myui.Element) myui.Element { return e }

// DialogMotionSuspended disables spring/press animations for the duration of
// one build. The chip picker is a very large dialog (hundreds of rows and
// category buttons); running its enter/press springs on slow GPUs or high-DPI
// software rendering keeps the main thread rebuilding frames long enough for
// Windows to mark the window "Not Responding". The picker should open, select
// and confirm instantly, so its build opts out of motion.
var dialogMotionSuspended bool

// DialogMotionSuspended reports whether dialog animations are currently muted.
func DialogMotionSuspended() bool { return dialogMotionSuspended }

// SetDialogMotionSuspended toggles dialog animation suppression.
func SetDialogMotionSuspended(v bool) { dialogMotionSuspended = v }

// pressState gives clickable controls a physical button feel: a quick spring
// down while held and a small overshoot back on release.
func PressState(e myui.Element, pressed bool, depth float32) myui.Element {
	return PressHoverState(e, pressed, false, depth)
}

// PressHoverState combines press feedback with hover awareness. Only the
// pressed state changes the pose: animating a scale lift on every pointer enter
// makes dense toolbars and lists repaint continuously as the cursor moves.
// Hover is still announced by the immediate background change, while press
// gets the physical spring. The target pose is set on every build (including
// release back to Pose{}), otherwise the toolkit cannot spring from the
// current scaled frame and the button snaps back abruptly.
func PressHoverState(e myui.Element, pressed, hovered bool, depth float32) myui.Element {
	if dialogMotionSuspended {
		return e
	}
	target := myui.Pose{}
	if pressed {
		target.Scale = 1 - depth
	}
	return e.AnimatePose(target, PressSpring)
}

// paneTransition brings a pane in with a short slide + fade. Only colors are
// registered for ongoing property transitions; Enter/Exit still animate the
// pane itself.
func PaneTransition() myui.ElementTransition {
	return myui.ElementTransition{
		Duration:     MotionBase,
		ExitDuration: MotionFast,
		Ease:         myui.EaseOut,
		Colors:       true,
		Enter:        &myui.Motion{Y: 6},
		Exit:         &myui.Motion{Y: -3},
	}
}

// SidebarTransition slides and fades a collapsible sidebar in the direction
// it docks to, and fades the old sidebar out when it is hidden. Transform and
// opacity only: the workspace column does not relayout frame by frame while
// the sidebar opens or closes, keeping the transition cheap on software
// rendering and high-DPI screens.
func SidebarTransition(left bool) myui.ElementTransition {
	enterX, exitX := float32(-14), float32(-9)
	if !left {
		enterX, exitX = 14, 9
	}
	return myui.ElementTransition{
		Duration:     MotionBase,
		ExitDuration: MotionFast,
		Ease:         myui.EaseOut,
		// Set at least one property explicitly: an ElementTransition with
		// every property flag false asks the toolkit to animate geometry too
		// (Position/Size/Shadows), which relayouts the workspace every frame
		// while dragging the sidebar divider or resizing the window. Colors
		// only keeps drag tracking immediate; Enter/Exit still slide the pane.
		Colors: true,
		Enter:  &myui.Motion{X: enterX},
		Exit:   &myui.Motion{X: exitX},
	}
}

// BackdropFade is kept as the design token for a short eased backdrop tween.
var BackdropFade = myui.Animation{Duration: 160 * time.Millisecond, Ease: myui.EaseOut}

// BackdropEnter intentionally leaves the dim layer instant. A group opacity
// fade wraps the whole dialog subtree in an offscreen layer and repaints the
// full window every frame; the cached dialog card plays the enter motion on
// its own instead.
func BackdropEnter(c *myui.Context, e myui.Element) myui.Element { return e }

// motionPane wraps a pane whose identity changes with key so switching tabs
// fades/slides instead of hard-cutting. The key must be stable while the pane
// stays visible.
func MotionPane(c *myui.Context, key any, build func()) {
	myui.Column(c).Key(key).Grow(1).FillWidth().Transition(PaneTransition()).Children(build)
}

// statusContentTransition cross-fades status text changes without bouncing
// the whole status bar.
func StatusContentTransition() myui.ContentTransition {
	return myui.ContentTransition{Animation: &myui.Animation{Duration: 160 * time.Millisecond, Ease: myui.EaseOut}}
}

// numberContentTransition rolls changing digits, as for zoom readouts.
func NumberContentTransition() myui.ContentTransition {
	return myui.ContentTransition{Numeric: true, Animation: &myui.Animation{Duration: 200 * time.Millisecond, Ease: myui.EaseOut}}
}

// dialogEnter plays a restrained spring rise/scale when a dialog card first
// appears. The card is cached as a bitmap by the dialog host, so animating this
// pose moves one layer instead of repainting the whole panel every frame. No
// group opacity is used: opacity layers force an offscreen composite over the
// full dialog area on every frame.
func DialogEnter(c *myui.Context, e myui.Element) myui.Element {
	if dialogMotionSuspended {
		return e
	}
	entered := myui.Local(e, "dialog-entered", func() bool { return false })
	pose := myui.Pose{}
	if entered != nil && !*entered {
		*entered = true
		pose = myui.Pose{Y: 12, Scale: 0.97}
		c.Invalidate()
	}
	return e.AnimatePose(pose, DialogSpring)
}
