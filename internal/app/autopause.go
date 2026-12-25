package app

import (
	"log"
	"time"

	"maidoro/internal/events"
	"maidoro/internal/guard"
	"maidoro/internal/store"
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

func (c *Controller) publishLockChanged(locked bool) {
	c.publish(events.Event{Type: events.LockChanged, Locked: &locked, Snapshot: snapshotPtr(c.TimerSnapshot())})
}

func (c *Controller) handleLockScreen() {
	c.sessionLocked.Store(true)
	c.publishLockChanged(true)
	c.pauseForLock()
}

func (c *Controller) handleUnlockScreen() {
	c.sessionLocked.Store(false)
	c.publishLockChanged(false)
}

func (c *Controller) handleSuspend() {
	c.mu.Lock()
	cfg := c.settings.AutoPause
	c.mu.Unlock()
	if !cfg.PauseOnLock && !cfg.PauseOnIdle {
		return
	}
	if cfg.PauseOnIdle {
		c.maybePauseForIdle()
	}
	c.TimerPause()
}

func (c *Controller) pauseForLock() {
	c.mu.Lock()
	cfg := c.settings.AutoPause
	c.mu.Unlock()
	if !cfg.PauseOnLock {
		return
	}
	if cfg.PauseOnIdle {
		c.maybePauseForIdle()
	}
	c.TimerPause()
}

func (c *Controller) maybePauseForLock() {
	locked := c.sessionLocked.Load()
	if c.lockStateFn != nil {
		locked = locked || c.lockStateFn()
	}
	if !locked {
		return
	}
	if !c.sessionLocked.Swap(true) {
		c.publishLockChanged(true)
	}
	c.pauseForLock()
}

func (c *Controller) maybePauseForIdle() {
	if c.idleTimeFn == nil || c.engine == nil {
		return
	}
	c.mu.Lock()
	cfg := c.settings
	c.mu.Unlock()
	if !cfg.AutoPause.PauseOnIdle {
		return
	}
	if c.windowProvider != nil {
		if snap, err := c.windowProvider.ForegroundSnapshot(); err == nil && guard.ShouldSkipIdlePause(snap, cfg.AutoHide.WhitelistProcesses) {
			return
		}
	}
	idle := c.idleTimeFn()
	threshold := time.Duration(cfg.AutoPause.IdlePauseMinutes) * time.Minute
	if isTimerRunning(c.engine.Snapshot().State) {
		if !ShouldPauseForIdle(true, true, idle, threshold) {
			return
		}
	} else if idle < threshold {
		return
	}
	if undone := c.engine.PauseRewind(idle); undone != nil {
		c.undoIdleCompletion(*undone)
	}
}

func (c *Controller) undoIdleCompletion(rec store.Record) {
	if c.store == nil {
		return
	}
	if _, err := c.store.DeleteRecord(rec.ID); err != nil {
		log.Printf("maidoro: undo idle completion record: %v", err)
	}
	if rec.Phase == store.PhaseFocus && rec.Completed {
		if err := c.store.DecrementActiveTaskPomodoro(); err != nil {
			log.Printf("maidoro: undo idle task pomodoro: %v", err)
		}
	}
	if err := c.syncDailyNote(time.Now()); err != nil {
		log.Printf("maidoro: resync daily note after idle undo: %v", err)
	}
	if c.themeMgr != nil {
		c.broadcast(nil, nil)
	}
}
