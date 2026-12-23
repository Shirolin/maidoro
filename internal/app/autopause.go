package app

import (
	"time"

	"maidoro/internal/timer"
)

// ShouldPauseForIdle reports whether a running round should pause because the
// user has been idle for at least the configured threshold.
func ShouldPauseForIdle(running, pauseOnIdle bool, idle, threshold time.Duration) bool {
	return running && pauseOnIdle && threshold > 0 && idle >= threshold
}

func isTimerRunning(state timer.State) bool {
	return state == timer.StateFocus || state == timer.StateShortBreak || state == timer.StateLongBreak
}

func (c *Controller) handleLockScreen() {
	c.mu.Lock()
	enabled := c.settings.AutoPause.PauseOnLock
	c.mu.Unlock()
	if !enabled {
		return
	}
	c.pauseRunningTimer()
}

func (c *Controller) maybePauseForIdle() {
	if c.idleTimeFn == nil || c.engine == nil {
		return
	}
	c.mu.Lock()
	cfg := c.settings.AutoPause
	c.mu.Unlock()
	if !cfg.PauseOnIdle {
		return
	}
	running := isTimerRunning(c.engine.Snapshot().State)
	if !running {
		return
	}
	threshold := time.Duration(cfg.IdlePauseMinutes) * time.Minute
	if !ShouldPauseForIdle(true, true, c.idleTimeFn(), threshold) {
		return
	}
	c.pauseRunningTimer()
}

func (c *Controller) pauseRunningTimer() {
	if c.engine == nil {
		return
	}
	c.engine.Pause()
}
