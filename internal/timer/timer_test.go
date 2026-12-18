package timer

import (
	"testing"
	"time"

	"maidoro/internal/store"
)

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func TestFocusMilestonesAndLongBreakCycle(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)}
	cfg := store.DefaultSettings()
	cfg.FocusMinutes = 10
	cfg.ShortBreakMinutes = 2
	cfg.LongBreakMinutes = 5
	cfg.RoundsBeforeLongBreak = 2

	var events []Event
	var records []store.Record

	eng := New(Options{
		Settings: cfg,
		Clock:    clk,
		OnEvent:  func(ev Event) { events = append(events, ev) },
		OnRecord: func(rec store.Record) { records = append(records, rec) },
	})

	// Round 1 focus
	eng.Start()
	if len(events) != 1 || events[0].Type != EventFocusStart {
		t.Fatalf("expected focusStart, got %+v", events)
	}

	// Advance to halfway (5m)
	clk.Advance(5 * time.Minute)
	eng.Tick()
	if !hasEventType(events, EventFocusHalf) {
		t.Fatalf("expected focusHalf at 5m, events=%+v", events)
	}

	// Advance to 60s remaining (9m elapsed)
	clk.Advance(4 * time.Minute)
	eng.Tick()
	if !hasEventType(events, EventFocusEnd) {
		t.Fatalf("expected focusEnd at 60s remaining, events=%+v", events)
	}
	if !eng.Snapshot().NearEnd {
		t.Fatalf("expected Snapshot.NearEnd=true at 60s remaining")
	}

	// Complete round 1
	clk.Advance(1 * time.Minute)
	eng.Tick()
	if !hasEventType(events, EventComplete) {
		t.Fatalf("expected complete event")
	}
	if len(records) != 1 || !records[0].Completed || records[0].ActualSeconds != 600 || records[0].Phase != store.PhaseFocus {
		t.Fatalf("unexpected record after round 1: %+v", records)
	}
	snap := eng.Snapshot()
	if snap.State != StateIdle || snap.NextPhase != PhaseShortBreak || snap.CompletedFocusRounds != 1 {
		t.Fatalf("unexpected snapshot after round 1: %+v", snap)
	}

	// Short break
	eng.Start()
	clk.Advance(2 * time.Minute)
	eng.Tick()
	if eng.Snapshot().NextPhase != PhaseFocus {
		t.Fatalf("expected nextPhase=focus after short break, got %+v", eng.Snapshot())
	}

	// Round 2 focus -> should lead to longBreak
	eng.Start()
	clk.Advance(10 * time.Minute)
	eng.Tick()
	snap = eng.Snapshot()
	if snap.State != StateIdle || snap.NextPhase != PhaseLongBreak || snap.CompletedFocusRounds != 2 {
		t.Fatalf("expected longBreak after 2 rounds, got %+v", snap)
	}
}

func TestHandleResumeNotExpired(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)}
	cfg := store.DefaultSettings()
	cfg.FocusMinutes = 10

	var events []Event
	var records []store.Record
	eng := New(Options{
		Settings: cfg,
		Clock:    clk,
		OnEvent:  func(ev Event) { events = append(events, ev) },
		OnRecord: func(rec store.Record) { records = append(records, rec) },
	})

	eng.Start()
	events = nil

	// Simulate sleeping for 6 minutes (not expired, 4 minutes remaining, crossed halfway).
	resumedAt := clk.now.Add(6 * time.Minute)
	clk.now = resumedAt
	eng.HandleResume(resumedAt)

	snap := eng.Snapshot()
	if snap.State != StateFocus {
		t.Fatalf("expected still running focus after non-expired resume, got %s", snap.State)
	}
	if snap.RemainingSeconds != 240 {
		t.Fatalf("expected 240s remaining, got %d", snap.RemainingSeconds)
	}
	if len(records) != 0 {
		t.Fatalf("expected no records on non-expired resume, got %d", len(records))
	}
	if !hasEventType(events, EventFocusHalf) {
		t.Fatalf("expected focusHalf milestone on resume past halfway, events=%+v", events)
	}
}

func TestHandleResumeExpiredNoChaining(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)}
	cfg := store.DefaultSettings()
	cfg.FocusMinutes = 25
	cfg.ShortBreakMinutes = 5
	cfg.AutoStartBreak = true
	cfg.AutoStartFocus = true

	var events []Event
	var records []store.Record
	eng := New(Options{
		Settings: cfg,
		Clock:    clk,
		OnEvent:  func(ev Event) { events = append(events, ev) },
		OnRecord: func(rec store.Record) { records = append(records, rec) },
	})

	eng.Start()
	events = nil

	// Sleep for 3 hours (well past focus + break + many rounds).
	resumedAt := clk.now.Add(3 * time.Hour)
	clk.now = resumedAt
	eng.HandleResume(resumedAt)

	// Must settle ONLY 1 completed focus round, emit 1 complete event, and park in idle!
	if len(records) != 1 {
		t.Fatalf("expected exactly 1 settled record, got %d: %+v", len(records), records)
	}
	r := records[0]
	if !r.Completed || r.ActualSeconds != 1500 || r.PlannedSeconds != 1500 || r.Phase != store.PhaseFocus {
		t.Fatalf("unexpected settled record: %+v", r)
	}
	if len(events) != 1 || events[0].Type != EventComplete {
		t.Fatalf("expected exactly 1 complete event, got %+v", events)
	}
	snap := eng.Snapshot()
	if snap.State != StateIdle || snap.NextPhase != PhaseShortBreak || snap.CompletedFocusRounds != 1 {
		t.Fatalf("expected idle on shortBreak without chaining, got %+v", snap)
	}
}

func TestSkipThreshold60Seconds(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 18, 11, 0, 0, 0, time.UTC)}
	cfg := store.DefaultSettings()
	cfg.FocusMinutes = 25

	var records []store.Record
	eng := New(Options{
		Settings: cfg,
		Clock:    clk,
		OnRecord: func(rec store.Record) { records = append(records, rec) },
	})

	// Case 1: Skip after 59s (< 60s) -> NO record.
	eng.Start()
	clk.Advance(59 * time.Second)
	eng.Skip()
	if len(records) != 0 {
		t.Fatalf("expected no record when skipped at 59s, got %+v", records)
	}
	if eng.Snapshot().State != StateIdle || eng.Snapshot().NextPhase != PhaseShortBreak {
		t.Fatalf("expected idle on shortBreak after skip, got %+v", eng.Snapshot())
	}

	// Skip idle shortBreak back to focus
	eng.Skip()
	if eng.Snapshot().NextPhase != PhaseFocus {
		t.Fatalf("expected nextPhase=focus")
	}

	// Case 2: Pause after 90s (>= 60s), then Skip -> writes Completed=false, ActualSeconds=90, does not increment rounds.
	eng.Start()
	clk.Advance(90 * time.Second)
	eng.Pause()
	clk.Advance(5 * time.Minute) // paused time should not add to actualSeconds
	eng.Skip()

	if len(records) != 1 {
		t.Fatalf("expected 1 record when skipped at 90s, got %d", len(records))
	}
	r := records[0]
	if r.Completed || r.ActualSeconds != 90 || r.PlannedSeconds != 1500 || r.Phase != store.PhaseFocus {
		t.Fatalf("unexpected skip record: %+v", r)
	}
	if eng.Snapshot().CompletedFocusRounds != 0 {
		t.Fatalf("skip must not increment CompletedFocusRounds, got %d", eng.Snapshot().CompletedFocusRounds)
	}
	if eng.Snapshot().State != StateIdle || eng.Snapshot().NextPhase != PhaseShortBreak {
		t.Fatalf("expected idle on shortBreak after skip, got %+v", eng.Snapshot())
	}
}

func TestResetWritesNoRecord(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}
	cfg := store.DefaultSettings()
	cfg.FocusMinutes = 25

	var records []store.Record
	eng := New(Options{
		Settings: cfg,
		Clock:    clk,
		OnRecord: func(rec store.Record) { records = append(records, rec) },
	})

	eng.Start()
	clk.Advance(10 * time.Minute)
	eng.Reset()

	if len(records) != 0 {
		t.Fatalf("reset must not write any record, got %+v", records)
	}
	snap := eng.Snapshot()
	if snap.State != StateIdle || snap.NextPhase != PhaseFocus || snap.RemainingSeconds != 1500 || snap.ElapsedSeconds != 0 {
		t.Fatalf("unexpected snapshot after reset: %+v", snap)
	}
}

func hasEventType(events []Event, target EventType) bool {
	for _, ev := range events {
		if ev.Type == target {
			return true
		}
	}
	return false
}
