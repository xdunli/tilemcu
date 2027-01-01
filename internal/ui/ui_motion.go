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
	PressSpring   = myui.Animation{Spring: myui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0.22}}
	ChevronSpring = myui.Animation{Spring: myui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.06}}
	DialogSpring  = myui.Animation{Spring: myui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0.06}}
)

// colorsOnly eases color and shadow changes without making layout (window
// resize, sidebar dragging) lag behind the pointer.
func ColorsOnly(e myui.Element) myui.Element {
	return e.Transition(myui.ElementTransition{
		Duration: MotionFast,
		Ease:     myui.EaseOut,
		Colors:   true,
		Shadows:  true,
	})
}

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
	if dialogMotionSuspended {
		return e
	}
	pose := myui.Pose{}
	if pressed {
		pose.Scale = 1 - depth
	}
	return e.AnimatePose(pose, PressSpring)
}

// paneTransition brings a pane in with a short slide + fade. Only colors are
// registered for ongoing property transitions; Enter/Exit still animate the
// pane itself.
func PaneTransition() myui.ElementTransition {
	return myui.ElementTransition{
		Duration: MotionBase,
		Ease:     myui.EaseOut,
		Colors:   true,
		Enter:    &myui.Motion{Y: 6},
		Exit:     &myui.Motion{Y: -3},
	}
}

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

// dialogEnter plays a restrained spring rise when a dialog card first appears.
// The first frame poses it slightly low/transparent, the next frame lands at
// rest; AnimatePose keeps running in paint-only frames without rebuilding.
func DialogEnter(c *myui.Context, e myui.Element) myui.Element {
	if dialogMotionSuspended {
		return e
	}
	entered := myui.Local(e, "dialog-entered", func() bool { return false })
	pose := myui.Pose{}
	if entered != nil && !*entered {
		*entered = true
		pose = myui.Pose{Y: 10, Scale: 0.985, Fade: 1}
		c.Invalidate()
	}
	return e.AnimatePose(pose, DialogSpring)
}
