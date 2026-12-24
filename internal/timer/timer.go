package timer

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"maidoro/internal/store"
)

// State represents the authoritative timer state.
type State string

const (
	StateIdle       State = "idle"
	StateFocus      State = "focus"
	StateShortBreak State = "shortBreak"
	StateLongBreak  State = "longBreak"
	StatePaused     State = "paused"
)

// Phase represents a Pomodoro phase.
type Phase string

const (
	PhaseFocus      Phase = store.PhaseFocus
	PhaseShortBreak Phase = store.PhaseShortBreak
	PhaseLongBreak  Phase = store.PhaseLongBreak
)

// Mode represents countdown (classic Pomodoro) or stopwatch (Flowtime).
type Mode string

const (
	ModeCountdown Mode = store.TimerModeCountdown
	ModeStopwatch Mode = store.TimerModeStopwatch

	maxStopwatchDuration = 12 * time.Hour
)

// EventType identifies timer lifecycle events.
type EventType string

const (
	EventFocusStart    EventType = "focusStart"
	EventFocusHalf     EventType = "focusHalf"
	EventFocusEnd      EventType = "focusEnd" // <= 60s remaining in focus
	EventBreakStart    EventType = "breakStart"
	EventBreakEnd      EventType = "breakEnd"
	EventComplete      EventType = "complete"
	EventPaused        EventType = "paused"
	EventTick          EventType = "tick"
	EventOvertimeStart EventType = "overtimeStart"
)

// Event is emitted to listeners when timer state or milestones change.
type Event struct {
	Type     EventType     `json:"type"`
	Phase    Phase         `json:"phase"`
	Snapshot Snapshot      `json:"snapshot"`
	Record   *store.Record `json:"record,omitempty"`
}

// Snapshot is a JSON-serializable view of the timer state.
type Snapshot struct {
	State                 State   `json:"state"`
	Phase                 Phase   `json:"phase"`
	NextPhase             Phase   `json:"nextPhase"`
	Mode                  Mode    `json:"mode"`
	ActiveTag             string  `json:"activeTag"`
	RemainingSeconds      int     `json:"remainingSeconds"`
	TotalSeconds          int     `json:"totalSeconds"`
	ElapsedSeconds        int     `json:"elapsedSeconds"`
	CompletedFocusRounds  int     `json:"completedFocusRounds"`
	RoundsBeforeLongBreak int     `json:"roundsBeforeLongBreak"`
	Progress              float64 `json:"progress"`
	NearEnd               bool    `json:"nearEnd"`
	Overtime              bool    `json:"overtime"`
	OvertimeSeconds       int     `json:"overtimeSeconds"`
}

// Clock abstracts time for deterministic unit testing.
type Clock interface {
	Now() time.Time
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

// Options configures a new Engine.
type Options struct {
	Settings store.Settings
	Clock    Clock
	OnEvent  func(Event)
	OnRecord func(store.Record)
}

// Engine is the authoritative Pomodoro timer state machine.
type Engine struct {
	mu sync.Mutex

	clock    Clock
	settings store.Settings
	onEvent  func(Event)
	onRecord func(store.Record)

	state                State
	activePhase          Phase
	nextPhase            Phase
	activeMode           Mode
	completedFocusRounds int

	startedAt       time.Time
	plannedDuration time.Duration
	deadline        time.Time // carries monotonic reading when using realClock
	wallDeadline    time.Time // wall-clock only (stripped monotonic) for sleep/resume settlement
	pausedRemaining time.Duration

	runStartedAt  time.Time     // monotonic anchor for current running stopwatch segment
	wallRunStart  time.Time     // wall-clock anchor for current running stopwatch segment
	pausedElapsed time.Duration // accumulated elapsed time before current stopwatch segment

	halfFired          bool
	nearEndFired       bool
	lastEmittedSeconds int
	recordSeq          int

	overtime          bool
	overtimeStartedAt time.Time
	wallOvertimeStart time.Time
	overtimePaused    time.Duration

	lastSettle *settleUndo
}

// settleUndo keeps the pre-completion engine state so an idle rewind can
// restore a round that finished while the user was already away.
type settleUndo struct {
	endedAt              time.Time
	record               store.Record
	state                State
	activePhase          Phase
	nextPhase            Phase
	activeMode           Mode
	completedFocusRounds int
	startedAt            time.Time
	plannedDuration      time.Duration
	deadline             time.Time
	wallDeadline         time.Time
	pausedRemaining      time.Duration
	runStartedAt         time.Time
	wallRunStart         time.Time
	pausedElapsed        time.Duration
	halfFired            bool
	nearEndFired         bool
	overtime             bool
	overtimeStartedAt    time.Time
	wallOvertimeStart    time.Time
	overtimePaused       time.Duration
}

// New creates a new Pomodoro Engine in idle state ready for focus.
func New(opts Options) *Engine {
	clk := opts.Clock
	if clk == nil {
		clk = realClock{}
	}
	cfg := opts.Settings
	if cfg.FocusMinutes <= 0 {
		cfg = store.DefaultSettings()
	}
	e := &Engine{
		clock:              clk,
		settings:           cfg,
		onEvent:            opts.OnEvent,
		onRecord:           opts.OnRecord,
		state:              StateIdle,
		activePhase:        PhaseFocus,
		nextPhase:          PhaseFocus,
		lastEmittedSeconds: -1,
	}
	return e
}

// Snapshot returns the current timer snapshot.
func (e *Engine) Snapshot() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.snapshotLocked(e.clock.Now())
}

// UpdateSettings updates timer settings. If idle, the pending duration updates immediately.
func (e *Engine) UpdateSettings(cfg store.Settings) {
	e.mu.Lock()
	e.settings = cfg
	snap := e.snapshotLocked(e.clock.Now())
	ev := Event{Type: EventTick, Phase: snap.Phase, Snapshot: snap}
	e.mu.Unlock()
	e.dispatch([]Event{ev}, nil)
}

// Start starts the nextPhase if idle, or resumes if paused.
func (e *Engine) Start() {
	e.mu.Lock()
	now := e.clock.Now()
	var events []Event

	switch e.state {
	case StateIdle:
		e.lastSettle = nil
		events = e.startPhaseLocked(e.nextPhase, now)
	case StatePaused:
		e.state = stateForPhase(e.activePhase)
		if e.activeMode == ModeStopwatch {
			e.runStartedAt = now
			e.wallRunStart = now.Round(0)
			snap := e.snapshotLocked(now)
			e.lastEmittedSeconds = snap.ElapsedSeconds
			events = append(events, Event{Type: EventTick, Phase: e.activePhase, Snapshot: snap})
		} else if e.overtime {
			e.overtimeStartedAt = now
			e.wallOvertimeStart = now.Round(0)
			snap := e.snapshotLocked(now)
			e.lastEmittedSeconds = snap.OvertimeSeconds
			events = append(events, Event{Type: EventTick, Phase: e.activePhase, Snapshot: snap})
		} else {
			e.deadline = now.Add(e.pausedRemaining)
			e.wallDeadline = now.Round(0).Add(e.pausedRemaining)
			snap := e.snapshotLocked(now)
			e.lastEmittedSeconds = snap.RemainingSeconds
			events = append(events, Event{Type: EventTick, Phase: e.activePhase, Snapshot: snap})
		}
	default:
		// Already running.
	}

	e.mu.Unlock()
	e.dispatch(events, nil)
}

// Pause pauses the timer if currently running.
func (e *Engine) Pause() {
	e.mu.Lock()
	if !isRunningState(e.state) {
		e.mu.Unlock()
		return
	}
	now := e.clock.Now()
	if e.activeMode == ModeStopwatch {
		e.pausedElapsed = e.elapsedLocked(now)
		e.state = StatePaused
		snap := e.snapshotLocked(now)
		e.lastEmittedSeconds = snap.ElapsedSeconds
		ev := Event{Type: EventPaused, Phase: e.activePhase, Snapshot: snap}
		e.mu.Unlock()
		e.dispatch([]Event{ev}, nil)
		return
	}
	if e.overtime {
		e.overtimePaused = e.overtimeElapsedLocked(now)
		e.state = StatePaused
		snap := e.snapshotLocked(now)
		e.lastEmittedSeconds = snap.OvertimeSeconds
		ev := Event{Type: EventPaused, Phase: e.activePhase, Snapshot: snap}
		e.mu.Unlock()
		e.dispatch([]Event{ev}, nil)
		return
	}
	rem := e.deadline.Sub(now)
	if rem < 0 {
		rem = 0
	}
	e.pausedRemaining = rem
	e.state = StatePaused
	snap := e.snapshotLocked(now)
	e.lastEmittedSeconds = snap.RemainingSeconds
	ev := Event{Type: EventPaused, Phase: e.activePhase, Snapshot: snap}
	e.mu.Unlock()

	e.dispatch([]Event{ev}, nil)
}

// PauseRewind pauses a running round and restores remaining/elapsed time to
// `away` ago, so idle wait is not counted as focus. If the round completed
// during that away window, the completion is undone and the undone record is
// returned so the caller can delete it.
func (e *Engine) PauseRewind(away time.Duration) *store.Record {
	e.mu.Lock()
	now := e.clock.Now()
	if away < 0 {
		away = 0
	}

	if e.lastSettle != nil && away > 0 {
		undo := *e.lastSettle
		awayStart := now.Round(0).Add(-away)
		sinceEnd := now.Round(0).Sub(undo.endedAt)
		if sinceEnd < 0 {
			sinceEnd = 0
		}
		rewind := away - sinceEnd
		if !undo.endedAt.Before(awayStart) && rewind > 0 {
			undone := undo.record
			e.restoreSettleLocked(undo)
			e.pauseRewindLocked(now, rewind)
			e.lastSettle = nil
			snap := e.snapshotLocked(now)
			e.lastEmittedSeconds = emittedSecondsLocked(snap)
			ev := Event{Type: EventPaused, Phase: e.activePhase, Snapshot: snap}
			e.mu.Unlock()
			e.dispatch([]Event{ev}, nil)
			return &undone
		}
	}

	if isRunningState(e.state) {
		e.pauseRewindLocked(now, away)
		snap := e.snapshotLocked(now)
		e.lastEmittedSeconds = emittedSecondsLocked(snap)
		ev := Event{Type: EventPaused, Phase: e.activePhase, Snapshot: snap}
		e.lastSettle = nil
		e.mu.Unlock()
		e.dispatch([]Event{ev}, nil)
		return nil
	}

	e.mu.Unlock()
	return nil
}

// Toggle starts/resumes if idle or paused, and pauses if running.
func (e *Engine) Toggle() {
	e.mu.Lock()
	running := isRunningState(e.state)
	e.mu.Unlock()

	if running {
		e.Pause()
	} else {
		e.Start()
	}
}

// Reset returns the current phase to idle without recording a session.
func (e *Engine) Reset() {
	e.mu.Lock()
	now := e.clock.Now()
	if e.state == StateIdle {
		e.mu.Unlock()
		return
	}
	e.nextPhase = e.activePhase
	e.state = StateIdle
	e.lastSettle = nil
	e.activeMode = ""
	e.plannedDuration = 0
	e.pausedRemaining = 0
	e.pausedElapsed = 0
	e.halfFired = false
	e.nearEndFired = false
	e.clearOvertimeLocked()
	snap := e.snapshotLocked(now)
	e.lastEmittedSeconds = snap.RemainingSeconds
	ev := Event{Type: EventTick, Phase: snap.Phase, Snapshot: snap}
	e.mu.Unlock()

	e.dispatch([]Event{ev}, nil)
}

// Extend adds minutes to the current countdown focus round (running or paused).
// When already in overtime, overtime exits and the remaining time becomes `minutes`.
// Remaining time and planned duration update together; the round still settles as one Record.
func (e *Engine) Extend(minutes int) {
	e.mu.Lock()
	if minutes <= 0 || e.activeMode != ModeCountdown || e.activePhase != PhaseFocus ||
		!(isRunningState(e.state) || e.state == StatePaused) {
		e.mu.Unlock()
		return
	}
	const maxMinutes = int(maxStopwatchDuration / time.Minute)
	if minutes > maxMinutes {
		minutes = maxMinutes
	}
	now := e.clock.Now()
	delta := time.Duration(minutes) * time.Minute
	if e.overtime {
		elapsedSoFar := e.elapsedLocked(now)
		if elapsedSoFar >= maxStopwatchDuration {
			e.mu.Unlock()
			return
		}
		e.clearOvertimeLocked()
		planned := elapsedSoFar + delta
		if planned > maxStopwatchDuration {
			planned = maxStopwatchDuration
		}
		e.plannedDuration = planned
		rem := e.plannedDuration - elapsedSoFar
		if isRunningState(e.state) {
			e.deadline = now.Add(rem)
			e.wallDeadline = now.Round(0).Add(rem)
		} else {
			e.pausedRemaining = rem
		}
		if rem > 60*time.Second {
			e.nearEndFired = false
		}
	} else {
		room := maxStopwatchDuration - e.plannedDuration
		if room <= 0 {
			e.mu.Unlock()
			return
		}
		if delta > room {
			delta = room
		}
		e.plannedDuration += delta
		if isRunningState(e.state) {
			e.deadline = e.deadline.Add(delta)
			e.wallDeadline = e.wallDeadline.Add(delta)
			if e.deadline.Sub(now) > 60*time.Second {
				e.nearEndFired = false
			}
		} else {
			e.pausedRemaining += delta
			if e.pausedRemaining > 60*time.Second {
				e.nearEndFired = false
			}
		}
	}
	snap := e.snapshotLocked(now)
	e.lastEmittedSeconds = snap.RemainingSeconds
	ev := Event{Type: EventTick, Phase: e.activePhase, Snapshot: snap}
	e.mu.Unlock()
	e.dispatch([]Event{ev}, nil)
}

// Finish settles an active or paused stopwatch or overtime focus session as Completed=true
// (stopwatch requires >= 60s elapsed) and transitions to the next break phase.
// If stopwatch elapsed is < 60s, resets to idle without writing a record.
// In countdown mode outside overtime, Finish is a no-op.
func (e *Engine) Finish() {
	e.mu.Lock()
	if !(isRunningState(e.state) || e.state == StatePaused) || e.activePhase != PhaseFocus ||
		(e.activeMode != ModeStopwatch && !e.overtime) {
		e.mu.Unlock()
		return
	}
	now := e.clock.Now()
	elapsed := e.elapsedLocked(now)
	actualSec := int(elapsed.Seconds())

	if actualSec < 60 && !e.overtime {
		e.nextPhase = PhaseFocus
		e.activePhase = PhaseFocus
		e.state = StateIdle
		e.lastSettle = nil
		e.activeMode = ""
		e.plannedDuration = 0
		e.pausedRemaining = 0
		e.pausedElapsed = 0
		e.halfFired = false
		e.nearEndFired = false
		e.clearOvertimeLocked()
		snap := e.snapshotLocked(now)
		e.lastEmittedSeconds = snap.ElapsedSeconds
		ev := Event{Type: EventTick, Phase: snap.Phase, Snapshot: snap}
		e.mu.Unlock()
		e.dispatch([]Event{ev}, nil)
		return
	}

	events, records := e.settleCompletionLocked(now, now.Round(0), true, actualSec)
	e.mu.Unlock()
	e.dispatch(events, records)
}

// Skip skips the current phase and moves to the next phase in idle state.
// If running or paused with >= 60 seconds elapsed, writes a Completed=false record
// without incrementing completedFocusRounds. If < 60 seconds, writes no record.
func (e *Engine) Skip() {
	e.mu.Lock()
	now := e.clock.Now()
	var records []store.Record

	if isRunningState(e.state) || e.state == StatePaused {
		elapsed := e.elapsedLocked(now)
		actualSec := int(elapsed.Seconds())
		plannedSec := int(e.plannedDuration.Seconds())
		if e.activeMode != ModeStopwatch && !e.overtime && actualSec > plannedSec {
			actualSec = plannedSec
		}
		if actualSec >= 60 {
			rec := e.newRecordLocked(e.activePhase, e.startedAt, now.Round(0), plannedSec, actualSec, false)
			records = append(records, rec)
		}
		// Advance to next phase without incrementing completedFocusRounds.
		switch e.activePhase {
		case PhaseFocus:
			e.nextPhase = PhaseShortBreak
		case PhaseLongBreak:
			e.completedFocusRounds = 0
			e.nextPhase = PhaseFocus
		default:
			e.nextPhase = PhaseFocus
		}
	} else {
		// Idle: switch pending phase.
		switch e.nextPhase {
		case PhaseFocus:
			e.nextPhase = PhaseShortBreak
		case PhaseLongBreak:
			e.completedFocusRounds = 0
			e.nextPhase = PhaseFocus
		default:
			e.nextPhase = PhaseFocus
		}
	}

	e.activePhase = e.nextPhase
	e.state = StateIdle
	e.lastSettle = nil
	e.activeMode = ""
	e.plannedDuration = 0
	e.pausedRemaining = 0
	e.pausedElapsed = 0
	e.halfFired = false
	e.nearEndFired = false
	e.clearOvertimeLocked()
	snap := e.snapshotLocked(now)
	e.lastEmittedSeconds = snap.RemainingSeconds

	ev := Event{Type: EventTick, Phase: snap.Phase, Snapshot: snap}
	if len(records) > 0 {
		r := records[0]
		ev.Record = &r
	}
	e.mu.Unlock()

	e.dispatch([]Event{ev}, records)
}

// Tick advances the timer using the configured clock.
func (e *Engine) Tick() {
	e.mu.Lock()
	if !isRunningState(e.state) {
		e.mu.Unlock()
		return
	}
	now := e.clock.Now()
	if e.activeMode == ModeStopwatch {
		snap := e.snapshotLocked(now)
		var events []Event
		if snap.ElapsedSeconds != e.lastEmittedSeconds {
			e.lastEmittedSeconds = snap.ElapsedSeconds
			events = append(events, Event{Type: EventTick, Phase: e.activePhase, Snapshot: snap})
		}
		e.mu.Unlock()
		e.dispatch(events, nil)
		return
	}
	if e.overtime {
		snap := e.snapshotLocked(now)
		var events []Event
		if snap.OvertimeSeconds != e.lastEmittedSeconds {
			e.lastEmittedSeconds = snap.OvertimeSeconds
			events = append(events, Event{Type: EventTick, Phase: e.activePhase, Snapshot: snap})
		}
		e.mu.Unlock()
		e.dispatch(events, nil)
		return
	}
	rem := e.deadline.Sub(now)
	events, records := e.advanceRunningLocked(now, rem, true)
	e.mu.Unlock()

	e.dispatch(events, records)
}

// HandleResume settles elapsed wall-clock time after OS sleep/hibernate.
// If not expired, resumes seamlessly with the remaining wall-clock time.
// If expired, settles ONLY the current round as Completed=true (actual == planned),
// emits 1 completion event, and parks in idle on the next phase (never chaining).
func (e *Engine) HandleResume(now time.Time) {
	e.mu.Lock()
	if !isRunningState(e.state) {
		e.mu.Unlock()
		return
	}
	if e.activeMode == ModeStopwatch {
		wallDelta := now.Round(0).Sub(e.wallRunStart)
		if wallDelta < 0 {
			wallDelta = 0
		}
		e.pausedElapsed += wallDelta
		if e.pausedElapsed > maxStopwatchDuration {
			e.pausedElapsed = maxStopwatchDuration
		}
		e.runStartedAt = now
		e.wallRunStart = now.Round(0)
		snap := e.snapshotLocked(now)
		e.lastEmittedSeconds = snap.ElapsedSeconds
		ev := Event{Type: EventTick, Phase: e.activePhase, Snapshot: snap}
		e.mu.Unlock()
		e.dispatch([]Event{ev}, nil)
		return
	}
	if e.overtime {
		wallDelta := now.Round(0).Sub(e.wallOvertimeStart)
		if wallDelta < 0 {
			wallDelta = 0
		}
		capLeft := e.overtimeCapLocked()
		e.overtimePaused += wallDelta
		if e.overtimePaused > capLeft {
			e.overtimePaused = capLeft
		}
		e.overtimeStartedAt = now
		e.wallOvertimeStart = now.Round(0)
		snap := e.snapshotLocked(now)
		e.lastEmittedSeconds = snap.OvertimeSeconds
		ev := Event{Type: EventTick, Phase: e.activePhase, Snapshot: snap}
		e.mu.Unlock()
		e.dispatch([]Event{ev}, nil)
		return
	}
	rem := e.wallDeadline.Sub(now.Round(0))
	if rem > 0 {
		// Re-anchor monotonic deadline to the resumed clock.
		e.deadline = now.Add(rem)
		e.wallDeadline = now.Round(0).Add(rem)
		events, records := e.advanceRunningLocked(now, rem, false)
		// Ensure UI always gets at least a tick after resume.
		if len(events) == 0 {
			snap := e.snapshotLocked(now)
			e.lastEmittedSeconds = snap.RemainingSeconds
			events = append(events, Event{Type: EventTick, Phase: e.activePhase, Snapshot: snap})
		}
		e.mu.Unlock()
		e.dispatch(events, records)
		return
	}

	if e.activePhase == PhaseFocus && e.settings.OvertimeEnabled {
		initialOvertime := -rem
		ev := e.enterOvertimeLocked(now, initialOvertime)
		e.mu.Unlock()
		e.dispatch([]Event{ev}, nil)
		return
	}

	// Expired while asleep: settle ONLY current round, stop at nextPhase idle (no auto-start chaining).
	// plannedDuration includes any Extend minutes applied before sleep.
	events, records := e.settleCompletionLocked(now, e.wallDeadline, false, int(e.plannedDuration.Seconds()))
	e.mu.Unlock()
	e.dispatch(events, records)
}

// Run ticks the engine periodically until ctx is cancelled.
func (e *Engine) Run(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 250 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.Tick()
		}
	}
}

func (e *Engine) startPhaseLocked(phase Phase, now time.Time) []Event {
	mode := e.modeForPhaseLocked(phase)
	e.activePhase = phase
	e.nextPhase = phase
	e.activeMode = mode
	e.state = stateForPhase(phase)
	e.startedAt = now.Round(0)
	e.pausedRemaining = 0
	e.pausedElapsed = 0
	e.halfFired = false
	e.nearEndFired = false
	e.clearOvertimeLocked()

	if mode == ModeStopwatch {
		e.plannedDuration = 0
		e.runStartedAt = now
		e.wallRunStart = now.Round(0)
	} else {
		dur := e.durationForPhaseLocked(phase)
		e.plannedDuration = dur
		e.deadline = now.Add(dur)
		e.wallDeadline = now.Round(0).Add(dur)
	}

	snap := e.snapshotLocked(now)
	if mode == ModeStopwatch {
		e.lastEmittedSeconds = snap.ElapsedSeconds
	} else {
		e.lastEmittedSeconds = snap.RemainingSeconds
	}

	evType := EventFocusStart
	if phase != PhaseFocus {
		evType = EventBreakStart
	}
	return []Event{{Type: evType, Phase: phase, Snapshot: snap}}
}

func (e *Engine) advanceRunningLocked(now time.Time, rem time.Duration, allowAutoStart bool) ([]Event, []store.Record) {
	if rem <= 0 {
		if e.activePhase == PhaseFocus && e.settings.OvertimeEnabled {
			initialOvertime := -rem
			if initialOvertime < 0 {
				initialOvertime = 0
			}
			return []Event{e.enterOvertimeLocked(now, initialOvertime)}, nil
		}
		return e.settleCompletionLocked(now, now.Round(0), allowAutoStart, int(e.plannedDuration.Seconds()))
	}

	var events []Event
	snap := e.snapshotLocked(now)

	if e.activePhase == PhaseFocus {
		elapsed := e.plannedDuration - rem
		if !e.halfFired && e.plannedDuration >= 2*time.Second && elapsed >= e.plannedDuration/2 {
			e.halfFired = true
			events = append(events, Event{Type: EventFocusHalf, Phase: PhaseFocus, Snapshot: snap})
		}
		if !e.nearEndFired && e.plannedDuration > 60*time.Second && rem <= 60*time.Second {
			e.nearEndFired = true
			events = append(events, Event{Type: EventFocusEnd, Phase: PhaseFocus, Snapshot: snap})
		}
	}

	if snap.RemainingSeconds != e.lastEmittedSeconds {
		e.lastEmittedSeconds = snap.RemainingSeconds
		events = append(events, Event{Type: EventTick, Phase: e.activePhase, Snapshot: snap})
	}
	return events, nil
}

func (e *Engine) settleCompletionLocked(now time.Time, endedAt time.Time, allowAutoStart bool, actualSec int) ([]Event, []store.Record) {
	finishedPhase := e.activePhase
	plannedSec := int(e.plannedDuration.Seconds())
	if endedAt.Before(e.startedAt) {
		endedAt = now.Round(0)
	}
	rec := e.newRecordLocked(finishedPhase, e.startedAt, endedAt, plannedSec, actualSec, true)
	e.lastSettle = &settleUndo{
		endedAt:              endedAt,
		record:               rec,
		state:                e.state,
		activePhase:          e.activePhase,
		nextPhase:            e.nextPhase,
		activeMode:           e.activeMode,
		completedFocusRounds: e.completedFocusRounds,
		startedAt:            e.startedAt,
		plannedDuration:      e.plannedDuration,
		deadline:             e.deadline,
		wallDeadline:         e.wallDeadline,
		pausedRemaining:      e.pausedRemaining,
		runStartedAt:         e.runStartedAt,
		wallRunStart:         e.wallRunStart,
		pausedElapsed:        e.pausedElapsed,
		halfFired:            e.halfFired,
		nearEndFired:         e.nearEndFired,
		overtime:             e.overtime,
		overtimeStartedAt:    e.overtimeStartedAt,
		wallOvertimeStart:    e.wallOvertimeStart,
		overtimePaused:       e.overtimePaused,
	}

	// Compute next phase and cycle progress.
	switch finishedPhase {
	case PhaseFocus:
		e.completedFocusRounds++
		if e.completedFocusRounds >= e.roundsBeforeLongBreakLocked() {
			e.nextPhase = PhaseLongBreak
		} else {
			e.nextPhase = PhaseShortBreak
		}
	case PhaseLongBreak:
		e.completedFocusRounds = 0
		e.nextPhase = PhaseFocus
	default:
		e.nextPhase = PhaseFocus
	}

	e.activePhase = e.nextPhase
	e.state = StateIdle
	e.activeMode = ""
	e.plannedDuration = 0
	e.pausedRemaining = 0
	e.pausedElapsed = 0
	e.halfFired = false
	e.nearEndFired = false
	e.clearOvertimeLocked()

	snap := e.snapshotLocked(now)
	if snap.Mode == ModeStopwatch {
		e.lastEmittedSeconds = snap.ElapsedSeconds
	} else {
		e.lastEmittedSeconds = snap.RemainingSeconds
	}

	evType := EventComplete
	if finishedPhase != PhaseFocus {
		evType = EventBreakEnd
	}
	recCopy := rec
	events := []Event{{
		Type:     evType,
		Phase:    finishedPhase,
		Snapshot: snap,
		Record:   &recCopy,
	}}

	if allowAutoStart {
		if finishedPhase == PhaseFocus && e.settings.AutoStartBreak {
			events = append(events, e.startPhaseLocked(e.nextPhase, now)...)
		} else if finishedPhase != PhaseFocus && e.settings.AutoStartFocus {
			events = append(events, e.startPhaseLocked(e.nextPhase, now)...)
		}
	}

	return events, []store.Record{rec}
}

func (e *Engine) overtimeCapLocked() time.Duration {
	capLeft := maxStopwatchDuration - e.plannedDuration
	if capLeft < 0 {
		return 0
	}
	return capLeft
}

func (e *Engine) overtimeElapsedLocked(now time.Time) time.Duration {
	var total time.Duration
	switch {
	case isRunningState(e.state):
		seg := now.Sub(e.overtimeStartedAt)
		if seg < 0 {
			seg = 0
		}
		total = e.overtimePaused + seg
	case e.state == StatePaused:
		total = e.overtimePaused
	default:
		return 0
	}
	if total < 0 {
		total = 0
	}
	if capLeft := e.overtimeCapLocked(); total > capLeft {
		total = capLeft
	}
	return total
}

func (e *Engine) clearOvertimeLocked() {
	e.overtime = false
	e.overtimePaused = 0
	e.overtimeStartedAt = time.Time{}
	e.wallOvertimeStart = time.Time{}
}

func (e *Engine) enterOvertimeLocked(now time.Time, initialOvertime time.Duration) Event {
	if initialOvertime < 0 {
		initialOvertime = 0
	}
	if capLeft := e.overtimeCapLocked(); initialOvertime > capLeft {
		initialOvertime = capLeft
	}
	e.overtime = true
	e.overtimePaused = initialOvertime
	e.overtimeStartedAt = now
	e.wallOvertimeStart = now.Round(0)
	snap := e.snapshotLocked(now)
	e.lastEmittedSeconds = snap.OvertimeSeconds
	return Event{Type: EventOvertimeStart, Phase: PhaseFocus, Snapshot: snap}
}

func (e *Engine) elapsedLocked(now time.Time) time.Duration {
	if e.overtime {
		total := e.plannedDuration + e.overtimeElapsedLocked(now)
		if total > maxStopwatchDuration {
			total = maxStopwatchDuration
		}
		return total
	}
	if e.activeMode == ModeStopwatch {
		var total time.Duration
		switch {
		case isRunningState(e.state):
			seg := now.Sub(e.runStartedAt)
			if seg < 0 {
				seg = 0
			}
			total = e.pausedElapsed + seg
		case e.state == StatePaused:
			total = e.pausedElapsed
		default:
			return 0
		}
		if total > maxStopwatchDuration {
			total = maxStopwatchDuration
		}
		return total
	}
	if e.plannedDuration <= 0 {
		return 0
	}
	var rem time.Duration
	switch {
	case isRunningState(e.state):
		rem = e.deadline.Sub(now)
	case e.state == StatePaused:
		rem = e.pausedRemaining
	default:
		return 0
	}
	if rem < 0 {
		rem = 0
	}
	if rem > e.plannedDuration {
		rem = e.plannedDuration
	}
	return e.plannedDuration - rem
}

func (e *Engine) snapshotLocked(now time.Time) Snapshot {
	roundsTarget := e.roundsBeforeLongBreakLocked()
	var phase Phase
	var mode Mode
	var totalSec int
	var remSec int
	var elapsedSec int
	var overtimeSec int
	var progress float64

	switch {
	case (isRunningState(e.state) || e.state == StatePaused) && e.overtime:
		phase = e.activePhase
		mode = e.activeMode
		if mode == "" {
			mode = ModeCountdown
		}
		totalSec = int(e.plannedDuration.Seconds())
		remSec = 0
		overtimeSec = int(e.overtimeElapsedLocked(now).Seconds())
		elapsedSec = totalSec + overtimeSec
		progress = 1
	case isRunningState(e.state):
		phase = e.activePhase
		mode = e.activeMode
		if mode == "" {
			mode = ModeCountdown
		}
		if mode == ModeStopwatch {
			elapsed := e.elapsedLocked(now)
			elapsedSec = int(elapsed.Seconds())
			cycle := e.durationForPhaseLocked(PhaseFocus).Seconds()
			if cycle <= 0 {
				cycle = 1500
			}
			if elapsed.Seconds() > 0 {
				progress = math.Mod(elapsed.Seconds(), cycle) / cycle
			}
		} else {
			totalSec = int(e.plannedDuration.Seconds())
			rem := e.deadline.Sub(now)
			if rem < 0 {
				rem = 0
			}
			if rem > e.plannedDuration {
				rem = e.plannedDuration
			}
			remSec = int(math.Ceil(rem.Seconds()))
			if remSec > totalSec {
				remSec = totalSec
			}
			elapsedSec = totalSec - remSec
			if totalSec > 0 {
				progress = float64(e.plannedDuration-rem) / float64(e.plannedDuration)
			}
		}
	case e.state == StatePaused:
		phase = e.activePhase
		mode = e.activeMode
		if mode == "" {
			mode = ModeCountdown
		}
		if mode == ModeStopwatch {
			elapsed := e.elapsedLocked(now)
			elapsedSec = int(elapsed.Seconds())
			cycle := e.durationForPhaseLocked(PhaseFocus).Seconds()
			if cycle <= 0 {
				cycle = 1500
			}
			if elapsed.Seconds() > 0 {
				progress = math.Mod(elapsed.Seconds(), cycle) / cycle
			}
		} else {
			totalSec = int(e.plannedDuration.Seconds())
			rem := e.pausedRemaining
			if rem < 0 {
				rem = 0
			}
			remSec = int(math.Ceil(rem.Seconds()))
			if remSec > totalSec {
				remSec = totalSec
			}
			elapsedSec = totalSec - remSec
			if totalSec > 0 {
				progress = float64(e.plannedDuration-rem) / float64(e.plannedDuration)
			}
		}
	default:
		phase = e.nextPhase
		mode = e.modeForPhaseLocked(e.nextPhase)
		if mode == ModeStopwatch {
			totalSec = 0
			remSec = 0
			elapsedSec = 0
			progress = 0
		} else {
			totalSec = int(e.durationForPhaseLocked(e.nextPhase).Seconds())
			remSec = totalSec
			elapsedSec = 0
			progress = 0
		}
	}

	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}

	nearEnd := mode != ModeStopwatch &&
		(e.state == StateFocus || (e.state == StatePaused && phase == PhaseFocus)) &&
		totalSec > 60 && remSec <= 60 && remSec > 0

	return Snapshot{
		State:                 e.state,
		Phase:                 phase,
		NextPhase:             e.nextPhase,
		Mode:                  mode,
		ActiveTag:             store.NormalizeTag(e.settings.ActiveTag),
		RemainingSeconds:      remSec,
		TotalSeconds:          totalSec,
		ElapsedSeconds:        elapsedSec,
		CompletedFocusRounds:  e.completedFocusRounds,
		RoundsBeforeLongBreak: roundsTarget,
		Progress:              progress,
		NearEnd:               nearEnd,
		Overtime:              e.overtime && (isRunningState(e.state) || e.state == StatePaused),
		OvertimeSeconds:       overtimeSec,
	}
}

func (e *Engine) modeForPhaseLocked(phase Phase) Mode {
	if phase == PhaseFocus && e.settings.TimerMode == store.TimerModeStopwatch {
		return ModeStopwatch
	}
	return ModeCountdown
}

func (e *Engine) durationForPhaseLocked(phase Phase) time.Duration {
	switch phase {
	case PhaseShortBreak:
		m := e.settings.ShortBreakMinutes
		if m <= 0 {
			m = 5
		}
		return time.Duration(m) * time.Minute
	case PhaseLongBreak:
		m := e.settings.LongBreakMinutes
		if m <= 0 {
			m = 15
		}
		return time.Duration(m) * time.Minute
	default:
		m := e.settings.FocusMinutes
		if m <= 0 {
			m = 25
		}
		return time.Duration(m) * time.Minute
	}
}

func (e *Engine) roundsBeforeLongBreakLocked() int {
	if e.settings.RoundsBeforeLongBreak <= 0 {
		return 4
	}
	return e.settings.RoundsBeforeLongBreak
}

func (e *Engine) newRecordLocked(phase Phase, startedAt, endedAt time.Time, plannedSec, actualSec int, completed bool) store.Record {
	e.recordSeq++
	mode := string(e.activeMode)
	if mode == "" {
		mode = store.TimerModeCountdown
	}
	tag := ""
	note := ""
	if phase == PhaseFocus {
		tag = store.NormalizeTag(e.settings.ActiveTag)
		note = store.NormalizeNote(e.settings.ActiveNote)
	}
	return store.Record{
		ID:             fmt.Sprintf("%d-%d", endedAt.UnixNano(), e.recordSeq),
		StartedAt:      startedAt,
		EndedAt:        endedAt,
		Phase:          string(phase),
		PlannedSeconds: plannedSec,
		ActualSeconds:  actualSec,
		Completed:      completed,
		Mode:           mode,
		Tag:            tag,
		Note:           note,
	}
}

func (e *Engine) dispatch(events []Event, records []store.Record) {
	if e.onRecord != nil {
		for _, r := range records {
			e.onRecord(r)
		}
	}
	if e.onEvent != nil {
		for _, ev := range events {
			e.onEvent(ev)
		}
	}
}

func stateForPhase(p Phase) State {
	switch p {
	case PhaseShortBreak:
		return StateShortBreak
	case PhaseLongBreak:
		return StateLongBreak
	default:
		return StateFocus
	}
}

func isRunningState(s State) bool {
	return s == StateFocus || s == StateShortBreak || s == StateLongBreak
}

func (e *Engine) restoreSettleLocked(undo settleUndo) {
	e.state = undo.state
	e.activePhase = undo.activePhase
	e.nextPhase = undo.nextPhase
	e.activeMode = undo.activeMode
	e.completedFocusRounds = undo.completedFocusRounds
	e.startedAt = undo.startedAt
	e.plannedDuration = undo.plannedDuration
	e.deadline = undo.deadline
	e.wallDeadline = undo.wallDeadline
	e.pausedRemaining = undo.pausedRemaining
	e.runStartedAt = undo.runStartedAt
	e.wallRunStart = undo.wallRunStart
	e.pausedElapsed = undo.pausedElapsed
	e.halfFired = undo.halfFired
	e.nearEndFired = undo.nearEndFired
	e.overtime = undo.overtime
	e.overtimeStartedAt = undo.overtimeStartedAt
	e.wallOvertimeStart = undo.wallOvertimeStart
	e.overtimePaused = undo.overtimePaused
}

func (e *Engine) pauseRewindLocked(now time.Time, away time.Duration) {
	if away < 0 {
		away = 0
	}
	if e.activeMode == ModeStopwatch {
		elapsed := e.elapsedLocked(now)
		if away > elapsed {
			away = elapsed
		}
		e.pausedElapsed = elapsed - away
		e.state = StatePaused
		return
	}
	if e.overtime {
		ot := e.overtimeElapsedLocked(now)
		if away <= ot {
			e.overtimePaused = ot - away
			e.state = StatePaused
			return
		}
		remain := away - ot
		if remain > e.plannedDuration {
			remain = e.plannedDuration
		}
		e.clearOvertimeLocked()
		e.pausedRemaining = remain
		e.state = StatePaused
		return
	}
	elapsed := e.elapsedLocked(now)
	if away > elapsed {
		away = elapsed
	}
	elapsed -= away
	rem := e.plannedDuration - elapsed
	if rem < 0 {
		rem = 0
	}
	if rem > e.plannedDuration {
		rem = e.plannedDuration
	}
	e.pausedRemaining = rem
	e.state = StatePaused
}

func emittedSecondsLocked(snap Snapshot) int {
	if snap.Overtime {
		return snap.OvertimeSeconds
	}
	if snap.Mode == ModeStopwatch {
		return snap.ElapsedSeconds
	}
	return snap.RemainingSeconds
}
