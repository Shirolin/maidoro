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

// EventType identifies timer lifecycle events.
type EventType string

const (
	EventFocusStart EventType = "focusStart"
	EventFocusHalf  EventType = "focusHalf"
	EventFocusEnd   EventType = "focusEnd" // <= 60s remaining in focus
	EventBreakStart EventType = "breakStart"
	EventBreakEnd   EventType = "breakEnd"
	EventComplete   EventType = "complete"
	EventPaused     EventType = "paused"
	EventTick       EventType = "tick"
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
	RemainingSeconds      int     `json:"remainingSeconds"`
	TotalSeconds          int     `json:"totalSeconds"`
	ElapsedSeconds        int     `json:"elapsedSeconds"`
	CompletedFocusRounds  int     `json:"completedFocusRounds"`
	RoundsBeforeLongBreak int     `json:"roundsBeforeLongBreak"`
	Progress              float64 `json:"progress"`
	NearEnd               bool    `json:"nearEnd"`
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
	completedFocusRounds int

	startedAt       time.Time
	plannedDuration time.Duration
	deadline        time.Time // carries monotonic reading when using realClock
	wallDeadline    time.Time // wall-clock only (stripped monotonic) for sleep/resume settlement
	pausedRemaining time.Duration

	halfFired          bool
	nearEndFired       bool
	lastEmittedSeconds int
	recordSeq          int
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
		events = e.startPhaseLocked(e.nextPhase, now)
	case StatePaused:
		e.state = stateForPhase(e.activePhase)
		e.deadline = now.Add(e.pausedRemaining)
		e.wallDeadline = now.Round(0).Add(e.pausedRemaining)
		snap := e.snapshotLocked(now)
		e.lastEmittedSeconds = snap.RemainingSeconds
		events = append(events, Event{Type: EventTick, Phase: e.activePhase, Snapshot: snap})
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
	e.plannedDuration = 0
	e.pausedRemaining = 0
	e.halfFired = false
	e.nearEndFired = false
	snap := e.snapshotLocked(now)
	e.lastEmittedSeconds = snap.RemainingSeconds
	ev := Event{Type: EventTick, Phase: snap.Phase, Snapshot: snap}
	e.mu.Unlock()

	e.dispatch([]Event{ev}, nil)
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
		if actualSec > plannedSec {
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
	e.plannedDuration = 0
	e.pausedRemaining = 0
	e.halfFired = false
	e.nearEndFired = false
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

	// Expired while asleep: settle ONLY current round, stop at nextPhase idle (no auto-start chaining).
	events, records := e.settleCompletionLocked(now, e.wallDeadline, false)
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
	dur := e.durationForPhaseLocked(phase)
	e.activePhase = phase
	e.nextPhase = phase
	e.state = stateForPhase(phase)
	e.startedAt = now.Round(0)
	e.plannedDuration = dur
	e.deadline = now.Add(dur)
	e.wallDeadline = now.Round(0).Add(dur)
	e.pausedRemaining = 0
	e.halfFired = false
	e.nearEndFired = false

	snap := e.snapshotLocked(now)
	e.lastEmittedSeconds = snap.RemainingSeconds

	evType := EventFocusStart
	if phase != PhaseFocus {
		evType = EventBreakStart
	}
	return []Event{{Type: evType, Phase: phase, Snapshot: snap}}
}

func (e *Engine) advanceRunningLocked(now time.Time, rem time.Duration, allowAutoStart bool) ([]Event, []store.Record) {
	if rem <= 0 {
		return e.settleCompletionLocked(now, now.Round(0), allowAutoStart)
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

func (e *Engine) settleCompletionLocked(now time.Time, endedAt time.Time, allowAutoStart bool) ([]Event, []store.Record) {
	finishedPhase := e.activePhase
	plannedSec := int(e.plannedDuration.Seconds())
	if endedAt.Before(e.startedAt) {
		endedAt = now.Round(0)
	}
	rec := e.newRecordLocked(finishedPhase, e.startedAt, endedAt, plannedSec, plannedSec, true)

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
	e.plannedDuration = 0
	e.pausedRemaining = 0
	e.halfFired = false
	e.nearEndFired = false

	snap := e.snapshotLocked(now)
	e.lastEmittedSeconds = snap.RemainingSeconds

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

func (e *Engine) elapsedLocked(now time.Time) time.Duration {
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
	var totalSec int
	var remSec int
	var elapsedSec int
	var progress float64

	switch {
	case isRunningState(e.state):
		phase = e.activePhase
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
	case e.state == StatePaused:
		phase = e.activePhase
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
	default:
		phase = e.nextPhase
		totalSec = int(e.durationForPhaseLocked(e.nextPhase).Seconds())
		remSec = totalSec
		elapsedSec = 0
		progress = 0
	}

	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}

	nearEnd := (e.state == StateFocus || (e.state == StatePaused && phase == PhaseFocus)) &&
		totalSec > 60 && remSec <= 60 && remSec > 0

	return Snapshot{
		State:                 e.state,
		Phase:                 phase,
		NextPhase:             e.nextPhase,
		RemainingSeconds:      remSec,
		TotalSeconds:          totalSec,
		ElapsedSeconds:        elapsedSec,
		CompletedFocusRounds:  e.completedFocusRounds,
		RoundsBeforeLongBreak: roundsTarget,
		Progress:              progress,
		NearEnd:               nearEnd,
	}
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
	return store.Record{
		ID:             fmt.Sprintf("%d-%d", endedAt.UnixNano(), e.recordSeq),
		StartedAt:      startedAt,
		EndedAt:        endedAt,
		Phase:          string(phase),
		PlannedSeconds: plannedSec,
		ActualSeconds:  actualSec,
		Completed:      completed,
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
