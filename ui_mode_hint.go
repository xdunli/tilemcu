package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	modeHintOpenDuration       = 240 * time.Millisecond
	modeHintCloseDuration      = 220 * time.Millisecond
	modeHintFrameInterval      = 20 * time.Millisecond
	modeHintBannerCardHeight   = float32(136)
	modeHintMobileBannerHeight = float32(122)
)

// Kept as a variable so tests can shorten the countdown without waiting ten
// seconds; production uses the ten-second default.
var modeHintDuration = 10 * time.Second

// startFirstRunModeHintIfNeeded shows the one-time release banner only on a
// genuinely fresh launch. The "seen" flag is persisted as soon as the banner
// appears so closing the app early never asks again.
func (a *App) startFirstRunModeHintIfNeeded() {
	if a == nil || !a.modeHintEligible || a.modeHintVisible {
		return
	}
	a.modeHintEligible = false
	a.modeHintVisible = true
	a.modeHintStart = time.Now()
	a.modeHintGen++
	gen := a.modeHintGen
	a.persistModeHintSeen()
	a.modeHintTimer = time.AfterFunc(modeHintDuration, func() {
		if a.win != nil {
			a.win.Update(func() {
				if a.modeHintGen == gen {
					a.hideModeHint()
				}
			})
		} else if a.modeHintGen == gen {
			a.hideModeHint()
		}
	})
}

func (a *App) persistModeHintSeen() {
	prefs := loadUIPreferences()
	changed := false
	if !prefs.UIModeHintSeen {
		prefs.UIModeHintSeen = true
		changed = true
	}
	if strings.TrimSpace(prefs.UIMode) == "" {
		prefs.UIMode = normalizeUIMode(a.uiMode)
		changed = true
	}
	if changed {
		_ = saveUIPreferences(prefs)
	}
}

// dismissModeHint closes the banner from a user response or a manual mode
// switch; hideModeHint is the automatic countdown expiry.
func (a *App) dismissModeHint() {
	a.modeHintEligible = false
	if a.modeHintTimer != nil {
		a.modeHintTimer.Stop()
		a.modeHintTimer = nil
	}
	a.modeHintGen++
	if !a.modeHintVisible {
		return
	}
	a.modeHintVisible = false
	a.persistModeHintSeen()
	a.redraw()
}

func (a *App) hideModeHint() {
	if a.modeHintTimer != nil {
		a.modeHintTimer.Stop()
		a.modeHintTimer = nil
	}
	if !a.modeHintVisible {
		return
	}
	a.modeHintVisible = false
	a.persistModeHintSeen()
	a.redraw()
}

func (a *App) modeHintProgress(now time.Time) (remaining float64, elapsed time.Duration) {
	if a.modeHintStart.IsZero() {
		return 0, modeHintDuration
	}
	elapsed = now.Sub(a.modeHintStart)
	if elapsed < 0 {
		elapsed = 0
	}
	remaining = 1 - float64(elapsed)/float64(modeHintDuration)
	if remaining < 0 {
		remaining = 0
	} else if remaining > 1 {
		remaining = 1
	}
	return remaining, elapsed
}

// modeHintOverlay draws the first-run banner over the top of the canvas. It
// expands downward on entry, keeps a live countdown progress bar along its
// bottom edge, and retracts before the three-second timer removes it.
func (a *App) modeHintOverlay(c *ui.Context, p palette, anchor ui.Element) {
	if !a.modeHintVisible {
		return
	}
	now := time.Now()
	remaining, elapsed := a.modeHintProgress(now)
	// Ask for another frame while the banner expands, counts down and retracts.
	c.After(modeHintFrameInterval)

	winW, _ := c.Size()
	mobile := isMobileLayoutWidth(winW)
	width := float32(760)
	if winW > 0 {
		maxW := winW - 32
		if mobile {
			maxW = winW - 16
		}
		if maxW < 240 {
			maxW = 240
		}
		if width > maxW {
			width = maxW
		}
	}

	cardH := modeHintBannerCardHeight
	padV := float32(8)
	if mobile {
		cardH = modeHintMobileBannerHeight
		padV = 6
	}

	scale := float32(1)
	if elapsed < modeHintOpenDuration {
		t := float32(elapsed) / float32(modeHintOpenDuration)
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		inv := 1 - t
		scale = 1 - inv*inv*inv
	}
	closeStart := modeHintDuration - modeHintCloseDuration
	if elapsed > closeStart {
		t := float32(elapsed-closeStart) / float32(modeHintCloseDuration)
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		scale *= 1 - t
	}
	if scale <= 0 {
		return
	}
	outerH := (cardH + padV*2) * scale

	ui.Overlay(c, func() {
		ui.Box(c).Width(width).Height(outerH).Clip().Padding(padV, 0).
			AttachTo(anchor, ui.AnchorTop, ui.AnchorTop).Top(10).Children(func() {
			card := ui.Column(c).FillWidth().Height(cardH).Shrink(0).Radius(14).
				Background(p.Surface).Border(1, p.Accent.Alpha(0.55)).
				Shadow(0, 14, 34, 0, ui.RGBA(0, 0, 0, 0.28)).Clip()
			card.Children(func() {
				ui.Column(c).FillWidth().FillHeight().Padding(12, 16, 10, 16).Children(func() {
					ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Box(c).Width(30).Height(30).Radius(9).Background(p.AccentSoft).
							AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
							ui.Icon(c, remixIcon("sparkling-line")).FontSize(17).TextColor(p.Accent)
						})
						textT(c, "第一次使用？").FontSize(19).Bold().TextColor(p.Text).Grow(1).SingleLine()
						closeBtn := ui.ButtonBase(c).Width(28).Height(28).Radius(14).
							Background(p.Surface).Border(1, p.Border).
							AlignItems(ui.Center).Justify(ui.Center).
							Cursor(ui.CursorPointer).Label("关闭模式引导").Tooltip("关闭")
						if closeBtn.Hovered() {
							closeBtn = closeBtn.Background(p.Hover)
						}
						if closeBtn.Clicked() {
							a.dismissModeHint()
						}
						closeBtn.Children(func() {
							ui.Icon(c, remixIcon("close-line")).FontSize(15).TextColor(p.Text2)
						})
						_ = closeBtn
					})
					ui.Row(c).FillWidth().Grow(1).AlignItems(ui.Center).Gap(12).Children(func() {
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							textT(c, "切换模式快速上手").FontSize(14).Bold().TextColor(p.Text2).SingleLine()
							ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
								ui.Icon(c, remixIcon("information-line")).FontSize(12).TextColor(p.Text3).Shrink(0)
								textT(c, "后续可前往设置进行切换").FontSize(11).TextColor(p.Text3).SingleLine()
							})
						})
						arrow := ui.ButtonBase(c).Width(46).Height(46).Radius(23).
							Background(p.Accent).AlignItems(ui.Center).Justify(ui.Center).
							Cursor(ui.CursorPointer).Label("切换到简洁模式快速上手").Tooltip("切换到简洁模式")
						if arrow.Clicked() {
							a.setUIMode(uiModeSimple)
						}
						arrow.Children(func() {
							ui.Icon(c, remixIcon("arrow-right-s-line")).FontSize(22).TextColor(ui.Hex("#ffffff"))
						})
						_ = arrow
					})
					ui.Row(c).FillWidth().Shrink(0).Padding(6, 0, 0, 0).Children(func() {
						ui.Progress(c, remaining).FillWidth().Height(5).
							TextColor(p.Accent).Background(p.Border).Label("模式引导倒计时")
					})
				})
			})
			_ = card
		})
	})
}