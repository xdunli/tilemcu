package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Motion tokens for TileMCU. Everything here goes through mygo's animation
// primitives so reduced-motion preferences are honored automatically: moving
// pose/layout changes settle instantly while pure fades still ease.
const (
	motionFast = 120 * time.Millisecond
	motionBase = 180 * time.Millisecond
)

var (
	pressSpring   = ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0.22}}
	chevronSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.06}}
	dialogSpring  = ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0.06}}
)

// colorsOnly eases color and shadow changes without making layout (window
// resize, sidebar dragging) lag behind the pointer.
func colorsOnly(e ui.Element) ui.Element {
	return e.Transition(ui.ElementTransition{
		Duration: motionFast,
		Ease:     ui.EaseOut,
		Colors:   true,
		Shadows:  true,
	})
}

// dialogMotionSuspended disables spring/press animations for the duration of
// one build. The chip picker is a very large dialog (hundreds of rows and
// category buttons); running its enter/press springs on slow GPUs or high-DPI
// software rendering keeps the main thread rebuilding frames long enough for
// Windows to mark the window "Not Responding". The picker should open, select
// and confirm instantly, so its build opts out of motion.
var dialogMotionSuspended bool

// pressState gives clickable controls a physical button feel: a quick spring
// down while held and a small overshoot back on release.
func pressState(e ui.Element, pressed bool, depth float32) ui.Element {
	if dialogMotionSuspended {
		return e
	}
	pose := ui.Pose{}
	if pressed {
		pose.Scale = 1 - depth
	}
	return e.AnimatePose(pose, pressSpring)
}

// paneTransition brings a pane in with a short slide + fade. Only colors are
// registered for ongoing property transitions; Enter/Exit still animate the
// pane itself.
func paneTransition() ui.ElementTransition {
	return ui.ElementTransition{
		Duration: motionBase,
		Ease:     ui.EaseOut,
		Colors:   true,
		Enter:    &ui.Motion{Y: 6},
		Exit:     &ui.Motion{Y: -3},
	}
}

// motionPane wraps a pane whose identity changes with key so switching tabs
// fades/slides instead of hard-cutting. The key must be stable while the pane
// stays visible.
func motionPane(c *ui.Context, key any, build func()) {
	ui.Column(c).Key(key).Grow(1).FillWidth().Transition(paneTransition()).Children(build)
}

// statusContentTransition cross-fades status text changes without bouncing
// the whole status bar.
func statusContentTransition() ui.ContentTransition {
	return ui.ContentTransition{Animation: &ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}}
}

// numberContentTransition rolls changing digits, as for zoom readouts.
func numberContentTransition() ui.ContentTransition {
	return ui.ContentTransition{Numeric: true, Animation: &ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}}
}

// dialogEnter plays a restrained spring rise when a dialog card first appears.
// The first frame poses it slightly low/transparent, the next frame lands at
// rest; AnimatePose keeps running in paint-only frames without rebuilding.
func dialogEnter(c *ui.Context, e ui.Element) ui.Element {
	if dialogMotionSuspended {
		return e
	}
	entered := ui.Local(e, "dialog-entered", func() bool { return false })
	pose := ui.Pose{}
	if entered != nil && !*entered {
		*entered = true
		pose = ui.Pose{Y: 10, Scale: 0.985, Fade: 1}
		c.Invalidate()
	}
	return e.AnimatePose(pose, dialogSpring)
}
