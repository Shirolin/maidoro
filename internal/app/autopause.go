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

func (c *Controller) handleLockScreen() {
	c.sessionLocked.Store(true)
	locked := true
	c.publish(events.Event{Type: events.LockChanged, Locked: &locked, Snapshot: snapshotPtr(c.TimerSnapshot())})
	c.pauseForLock()
}

func (c *Controller) handleUnlockScreen() {
	c.sessionLocked.Store(false)
	locked := false
	c.publish(events.Event{Type: events.LockChanged, Locked: &locked, Snapshot: snapshotPtr(c.TimerSnapshot())})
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
	c.pauseRunningTimer()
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
	c.pauseRunningTimer()
}

func (c *Controller) maybePauseForLock() {
	locked := c.sessionLocked.Load()
	if c.lockStateFn != nil {
		locked = locked || c.lockStateFn()
	}
	if !locked {
		return
	}
	wasLocked := c.sessionLocked.Swap(true)
	if !wasLocked {
		lockedTrue := true
		c.publish(events.Event{Type: events.LockChanged, Locked: &lockedTrue, Snapshot: snapshotPtr(c.TimerSnapshot())})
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
	if c.idlePresenceBusy(cfg) {
		return
	}
	idle := c.idleTimeFn()
	threshold := time.Duration(cfg.AutoPause.IdlePauseMinutes) * time.Minute
	snap := c.engine.Snapshot()
	running := isTimerRunning(snap.State)
	if running {
		if !ShouldPauseForIdle(true, true, idle, threshold) {
			return
		}
	} else if idle < threshold {
		return
	}
	c.pauseIdleTimer(idle)
}

func (c *Controller) idlePresenceBusy(cfg store.Settings) bool {
	if c.windowProvider == nil {
		return false
	}
	snap, err := c.windowProvider.ForegroundSnapshot()
	if err != nil {
		return false
	}
	return guard.ShouldSkipIdlePause(snap, cfg.AutoHide.WhitelistProcesses)
}

func (c *Controller) pauseIdleTimer(idle time.Duration) {
	if c.engine == nil {
		return
	}
	undone := c.engine.PauseRewind(idle)
	if undone == nil {
		return
	}
	c.undoIdleCompletion(*undone)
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

func (c *Controller) pauseRunningTimer() {
	if c.engine == nil {
		return
	}
	c.engine.Pause()
}
