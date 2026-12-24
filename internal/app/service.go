package app

import (
	"log"
	"time"

	"maidoro/internal/events"
	"maidoro/internal/i18n"
	"maidoro/internal/media"
	"maidoro/internal/store"
	"maidoro/internal/timer"
)

// HostAPI is the WebView-free control surface shared by AppRPC, the local API, and plugins.
type HostAPI interface {
	TimerSnapshot() timer.Snapshot
	TimerStart()
	TimerPause()
	TimerToggle()
	TimerSkip()
	TimerReset()

	ListTasks() store.TaskQueue
	AddTask(input store.TaskInput) (store.Task, error)
	UpdateTask(id string, patch store.TaskPatch) error
	ToggleTaskDone(id string) error
	SelectActiveTask(id string) error

	TodaySummary() (store.DaySummary, error)
	WeeklyReport(weekOffset int) store.WeeklyReport

	Notify(title, body string)
	MediaState() media.State
	MediaPlay() error
	MediaPause() error
}

var _ HostAPI = (*Controller)(nil)

func (c *Controller) publish(ev events.Event) {
	if c == nil || c.bus == nil {
		return
	}
	if ev.ID == "" {
		ev.ID = c.bus.NextID()
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now()
	}
	c.bus.Publish(ev)
}

func snapshotPtr(snap timer.Snapshot) *timer.Snapshot {
	cp := snap
	return &cp
}

func (c *Controller) activeTaskPtr() *store.Task {
	if c.store == nil {
		return nil
	}
	task, err := c.store.ActiveTask()
	if err != nil || task == nil {
		return nil
	}
	cp := *task
	return &cp
}

func (c *Controller) publishTimer(typ events.Type, snap timer.Snapshot) {
	c.publish(events.Event{
		Type:     typ,
		Snapshot: snapshotPtr(snap),
		Task:     c.activeTaskPtr(),
	})
}

// TimerSnapshot returns the authoritative timer snapshot.
func (c *Controller) TimerSnapshot() timer.Snapshot {
	if c.engine == nil {
		return timer.Snapshot{}
	}
	return c.engine.Snapshot()
}

// TimerStart starts or resumes the current phase.
func (c *Controller) TimerStart() {
	before := c.TimerSnapshot()
	if c.engine != nil {
		c.engine.Start()
	}
	c.publishResumeIfNeeded(before)
}

// TimerPause pauses a running round.
func (c *Controller) TimerPause() {
	if c.engine != nil {
		c.engine.Pause()
	}
}

// TimerToggle starts or pauses the current phase.
func (c *Controller) TimerToggle() {
	before := c.TimerSnapshot()
	if c.engine != nil {
		c.engine.Toggle()
	}
	c.publishResumeIfNeeded(before)
}

func (c *Controller) publishResumeIfNeeded(before timer.Snapshot) {
	if before.State != timer.StatePaused {
		return
	}
	after := c.TimerSnapshot()
	if after.State == timer.StatePaused || after.State == timer.StateIdle {
		return
	}
	c.publishTimer(events.TimerResumed, after)
}

// TimerSkip skips the current phase and publishes round.skipped when a round was active.
func (c *Controller) TimerSkip() {
	c.guardEval.ClearSnooze()
	c.dismissBreakGuideIfNotPreview()
	before := c.TimerSnapshot()
	if c.engine != nil {
		c.engine.Skip()
	}
	if before.State != timer.StateIdle {
		c.publishTimer(events.RoundSkipped, before)
	}
}

// TimerReset resets the current phase.
func (c *Controller) TimerReset() {
	c.guardEval.ClearSnooze()
	c.dismissBreakGuideIfNotPreview()
	if c.engine != nil {
		c.engine.Reset()
	}
}

// ListTasks returns today's task queue.
func (c *Controller) ListTasks() store.TaskQueue {
	if c.store == nil {
		return store.TaskQueue{}
	}
	q, err := c.store.LoadTasks()
	if err != nil {
		log.Printf("maidoro: load tasks failed: %v", err)
		return store.TaskQueue{}
	}
	return q
}

// AddTask appends a task and broadcasts the new queue.
func (c *Controller) AddTask(input store.TaskInput) (store.Task, error) {
	task, _, err := c.store.AddTask(input, time.Now())
	if err != nil {
		return store.Task{}, err
	}
	c.broadcast(nil, nil)
	return task, nil
}

// UpdateTask patches a task and broadcasts the new queue.
func (c *Controller) UpdateTask(id string, patch store.TaskPatch) error {
	if _, _, err := c.store.UpdateTask(id, patch); err != nil {
		return err
	}
	c.broadcast(nil, nil)
	return nil
}

// ToggleTaskDone flips a task's done flag, publishing task.completed when it becomes done.
func (c *Controller) ToggleTaskDone(id string) error {
	task, found, becameDone, _, err := c.store.ToggleTaskDone(id, time.Now())
	if err != nil {
		return err
	}
	if found && becameDone {
		c.mu.Lock()
		locale := i18n.Resolve(c.settings.Language)
		c.mu.Unlock()
		cp := task
		c.publish(events.Event{Type: events.TaskCompleted, Task: &cp, Snapshot: snapshotPtr(c.TimerSnapshot())})
		c.broadcast(&DialogueEvent{
			ID:        c.nextID("dlg"),
			Trigger:   "taskComplete",
			Text:      i18n.T(locale, "dialogue.taskComplete", task.Title),
			Timestamp: time.Now().UnixMilli(),
		}, nil)
		return nil
	}
	c.broadcast(nil, nil)
	return nil
}

// SelectActiveTask sets the active task and broadcasts.
func (c *Controller) SelectActiveTask(id string) error {
	if _, err := c.store.SelectActiveTask(id); err != nil {
		return err
	}
	c.broadcast(nil, nil)
	return nil
}

// TodaySummary returns today's aggregated focus stats.
func (c *Controller) TodaySummary() (store.DaySummary, error) {
	return c.store.TodaySummary(time.Now())
}

// WeeklyReport returns the weekly report for weekOffset (0 = current week).
func (c *Controller) WeeklyReport(weekOffset int) store.WeeklyReport {
	report, err := c.store.WeeklyReport(time.Now(), weekOffset)
	if err != nil {
		log.Printf("maidoro: load weekly report failed: %v", err)
	}
	return report
}

// Notify shows a system notification using the current sound preference.
func (c *Controller) Notify(title, body string) {
	c.mu.Lock()
	soundEnabled := c.settings.SoundEnabled
	c.mu.Unlock()
	c.sendNotification(title, body, soundEnabled)
}

// MediaState returns the current system media session snapshot.
func (c *Controller) MediaState() media.State {
	if c.media == nil {
		return media.State{Status: media.StatusUnknown}
	}
	st, err := c.media.Query()
	if err != nil {
		return media.State{Status: media.StatusUnknown}
	}
	return st
}

// MediaPlay asks the current media session to resume.
func (c *Controller) MediaPlay() error {
	if c.media == nil {
		return nil
	}
	return c.media.Play()
}

// MediaPause asks the current media session to pause.
func (c *Controller) MediaPause() error {
	if c.media == nil {
		return nil
	}
	return c.media.Pause()
}
