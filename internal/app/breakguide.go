package app

import (
	"time"

	"github.com/egoist/mygo"
	"maidoro/internal/assets"
	"maidoro/internal/i18n"
	"maidoro/internal/store"
	"maidoro/internal/timer"
)

const (
	breakGuideCardWidth  = 380
	breakGuideCardHeight = 368
	breakGuideCardBottom = 28
	breakGuideMaskMinH   = 380
	breakGuideSnoozeDef  = 120
	breakGuideSnoozeMin  = 10
	breakGuideSnoozeMax  = 600
)

// BreakGuideState is the live rest-guide overlay pushed to the frontend.
type BreakGuideState struct {
	Active    bool   `json:"active"`
	SessionID string `json:"sessionId,omitempty"`
	Mode      string `json:"mode"`
	Kind      string `json:"kind"`
	Preview   bool   `json:"preview,omitempty"`
	Snoozed   bool   `json:"snoozed,omitempty"`
}

// BreakGuideWindowBounds returns the rest-guide window rectangle in the primary work area.
// Card mode sits bottom-center so it never overlaps the bottom-right pet window.
// Mask mode covers the bottom half of the work area with a soft veil.
func BreakGuideWindowBounds(primary mygo.Rectangle, mode string) mygo.Rectangle {
	if mode == store.BreakGuideModeMask {
		h := max(breakGuideMaskMinH, primary.Height/2)
		if primary.Height > 0 && h > primary.Height {
			h = primary.Height
		}
		if h < 1 {
			h = 1
		}
		w := primary.Width
		if w < 1 {
			w = 1
		}
		return mygo.Rectangle{
			X:      primary.X,
			Y:      primary.Y + primary.Height - h,
			Width:  w,
			Height: h,
		}
	}

	w := breakGuideCardWidth
	h := breakGuideCardHeight
	if primary.Width > 0 && w > primary.Width {
		w = primary.Width
	}
	if primary.Height > 0 && h > primary.Height {
		h = primary.Height
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	x := primary.X + (primary.Width-w)/2
	y := primary.Y + primary.Height - h - breakGuideCardBottom
	if primary.Height > 0 && y < primary.Y {
		y = primary.Y
	}
	return mygo.Rectangle{X: x, Y: y, Width: w, Height: h}
}

func clampBreakGuideSnoozeSeconds(seconds int) int {
	if seconds <= 0 {
		seconds = breakGuideSnoozeDef
	}
	return min(max(seconds, breakGuideSnoozeMin), breakGuideSnoozeMax)
}

func shouldResumeBreakGuide(gen, currentGen uint64, timerState timer.State, mode string, autoHideActive bool) bool {
	if gen != currentGen {
		return false
	}
	if mode != store.BreakGuideModeCard && mode != store.BreakGuideModeMask {
		return false
	}
	if autoHideActive {
		return false
	}
	return timerState == timer.StateShortBreak || timerState == timer.StateLongBreak
}

func (c *Controller) showBreakGuide(mode, kind string, preview bool) {
	if mode != store.BreakGuideModeCard && mode != store.BreakGuideModeMask {
		mode = store.BreakGuideModeCard
	}
	if kind != store.BreakGuideKindEyeRest {
		kind = store.BreakGuideKindBreathing
	}

	c.mu.Lock()
	if c.breakGuideSnoozeTimer != nil {
		c.breakGuideSnoozeTimer.Stop()
		c.breakGuideSnoozeTimer = nil
	}
	c.breakGuideGen++
	c.breakGuide = BreakGuideState{
		Active:    true,
		SessionID: c.nextID("bg"),
		Mode:      mode,
		Kind:      kind,
		Preview:   preview,
		Snoozed:   false,
	}
	locale := i18n.Resolve(c.settings.Language)
	win := c.breakGuideWin
	c.mu.Unlock()

	if win == nil || win.IsDestroyed() {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:         i18n.T(locale, "window.breakGuide.title"),
			URL:           "/#/break-guide",
			Width:         breakGuideCardWidth,
			Height:        breakGuideCardHeight,
			Hidden:        true,
			Frameless:     true,
			Transparent:   true,
			AlwaysOnTop:   true,
			SkipTaskbar:   true,
			DisableFocus:  true,
			DisableShadow: true,
			DisableResize: true,
		})
		_ = win.SetIcon(assets.AppIcon)
		win.OnReadyToShow(func() {
			c.mu.Lock()
			active := c.breakGuide.Active
			c.mu.Unlock()
			if active {
				win.Show()
			}
		})
		win.OnClose(func(e *mygo.CloseEvent) {
			if !e.Quitting {
				e.PreventDefault()
				win.Hide()
				c.dismissBreakGuide(true)
			}
		})
		c.mu.Lock()
		c.breakGuideWin = win
		c.mu.Unlock()
	} else {
		win.SetTitle(i18n.T(locale, "window.breakGuide.title"))
	}

	primary := mygo.Screen.PrimaryDisplay().WorkArea
	b := BreakGuideWindowBounds(primary, mode)
	win.SetSize(b.Width, b.Height)
	win.SetPosition(b.X, b.Y)
	win.Show()
	c.broadcast(nil, nil)
}

func (c *Controller) dismissBreakGuide(clearSnooze bool) {
	c.mu.Lock()
	inactive := !c.breakGuide.Active && !c.breakGuide.Preview && (!c.breakGuide.Snoozed || !clearSnooze)
	if inactive && (c.breakGuideSnoozeTimer == nil || !clearSnooze) {
		c.mu.Unlock()
		return
	}
	if clearSnooze && c.breakGuideSnoozeTimer != nil {
		c.breakGuideSnoozeTimer.Stop()
		c.breakGuideSnoozeTimer = nil
	}
	c.breakGuideGen++
	c.breakGuide.Active = false
	c.breakGuide.Preview = false
	if clearSnooze {
		c.breakGuide.Snoozed = false
	}
	win := c.breakGuideWin
	c.mu.Unlock()
	hideIfAlive(win)
	c.broadcast(nil, nil)
}

func (c *Controller) dismissBreakGuideIfNotPreview() {
	c.mu.Lock()
	preview := c.breakGuide.Active && c.breakGuide.Preview
	c.mu.Unlock()
	if preview {
		return
	}
	c.dismissBreakGuide(true)
}

func (c *Controller) snoozeBreakGuide(seconds int) {
	dur := time.Duration(clampBreakGuideSnoozeSeconds(seconds)) * time.Second

	c.mu.Lock()
	if c.breakGuideSnoozeTimer != nil {
		c.breakGuideSnoozeTimer.Stop()
		c.breakGuideSnoozeTimer = nil
	}
	c.breakGuide.Active = false
	c.breakGuide.Preview = false
	c.breakGuide.Snoozed = true
	c.breakGuideGen++
	gen := c.breakGuideGen
	win := c.breakGuideWin
	c.breakGuideSnoozeTimer = time.AfterFunc(dur, func() {
		c.onBreakGuideSnoozeFire(gen)
	})
	c.mu.Unlock()

	hideIfAlive(win)
	c.broadcast(nil, nil)
}

func (c *Controller) onBreakGuideSnoozeFire(gen uint64) {
	snap := c.engine.Snapshot()
	c.mu.Lock()
	if c.breakGuideSnoozeTimer != nil {
		c.breakGuideSnoozeTimer = nil
	}
	mode := c.settings.BreakGuide.Mode
	kind := c.settings.BreakGuide.Kind
	autoHide := c.vis.AutoHideActive()
	currentGen := c.breakGuideGen
	c.mu.Unlock()

	if shouldResumeBreakGuide(gen, currentGen, snap.State, mode, autoHide) {
		c.showBreakGuide(mode, kind, false)
		return
	}

	c.mu.Lock()
	if gen == c.breakGuideGen {
		c.breakGuide.Snoozed = false
	}
	c.mu.Unlock()
	c.broadcast(nil, nil)
}

func (c *Controller) stopBreakGuideSnoozeTimer() {
	c.mu.Lock()
	if c.breakGuideSnoozeTimer != nil {
		c.breakGuideSnoozeTimer.Stop()
		c.breakGuideSnoozeTimer = nil
	}
	c.mu.Unlock()
}

func (c *Controller) applyBreakGuideSettings(prev, cfg store.BreakGuideSettings) {
	if cfg.Mode == store.BreakGuideModeOff {
		c.dismissBreakGuide(true)
		return
	}
	c.mu.Lock()
	active := c.breakGuide.Active
	prevMode := c.breakGuide.Mode
	if active {
		c.breakGuide.Mode = cfg.Mode
		c.breakGuide.Kind = cfg.Kind
	}
	win := c.breakGuideWin
	c.mu.Unlock()
	if !active || prev.Mode == cfg.Mode && prev.Kind == cfg.Kind {
		return
	}
	if prevMode != cfg.Mode && win != nil && !win.IsDestroyed() {
		b := BreakGuideWindowBounds(mygo.Screen.PrimaryDisplay().WorkArea, cfg.Mode)
		win.SetSize(b.Width, b.Height)
		win.SetPosition(b.X, b.Y)
	}
	c.broadcast(nil, nil)
}
