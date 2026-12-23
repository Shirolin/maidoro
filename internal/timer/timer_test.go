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
	cfg.ActiveNote = "  推进 v0.5.0\n小记功能  "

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
	if len(records) != 1 || !records[0].Completed || records[0].ActualSeconds != 600 || records[0].Phase != store.PhaseFocus || records[0].Note != "推进 v0.5.0 小记功能" {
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
	if len(records) != 2 || records[1].Phase != store.PhaseShortBreak || records[1].Note != "" {
		t.Fatalf("expected break record without note, got %+v", records)
	}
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

func TestStopwatchLifecycleFinishSkipAndResume(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 18, 14, 0, 0, 0, time.UTC)}
	cfg := store.DefaultSettings()
	cfg.TimerMode = store.TimerModeStopwatch
	cfg.ActiveTag = "编码"
	cfg.FocusMinutes = 25
	cfg.ShortBreakMinutes = 5
	cfg.RoundsBeforeLongBreak = 2

	var events []Event
	var records []store.Record
	eng := New(Options{
		Settings: cfg,
		Clock:    clk,
		OnEvent:  func(ev Event) { events = append(events, ev) },
		OnRecord: func(rec store.Record) { records = append(records, rec) },
	})

	// Idle in stopwatch mode: 00:00
	snap := eng.Snapshot()
	if snap.Mode != ModeStopwatch || snap.ElapsedSeconds != 0 || snap.TotalSeconds != 0 || snap.ActiveTag != "编码" {
		t.Fatalf("unexpected initial stopwatch snapshot: %+v", snap)
	}

	// Start and finish < 60s -> no record, returns to idle focus
	eng.Start()
	clk.Advance(45 * time.Second)
	eng.Tick()
	if eng.Snapshot().ElapsedSeconds != 45 || eng.Snapshot().NearEnd {
		t.Fatalf("unexpected stopwatch running snapshot: %+v", eng.Snapshot())
	}
	eng.Finish()
	if len(records) != 0 || eng.Snapshot().State != StateIdle || eng.Snapshot().NextPhase != PhaseFocus {
		t.Fatalf("expected no record on <60s finish, records=%+v snap=%+v", records, eng.Snapshot())
	}

	// Start, run 2m, pause 5m, resume 1m, finish -> Completed=true, ActualSeconds=180, PlannedSeconds=0, Tag="编码"
	events = nil
	eng.Start()
	clk.Advance(2 * time.Minute)
	eng.Pause()
	clk.Advance(5 * time.Minute) // paused time must not count
	eng.Start()
	clk.Advance(1 * time.Minute)
	eng.Finish()

	if len(records) != 1 {
		t.Fatalf("expected 1 completed stopwatch record, got %d", len(records))
	}
	rec := records[0]
	if !rec.Completed || rec.ActualSeconds != 180 || rec.PlannedSeconds != 0 || rec.Mode != store.TimerModeStopwatch || rec.Tag != "编码" {
		t.Fatalf("unexpected stopwatch record: %+v", rec)
	}
	if !hasEventType(events, EventComplete) {
		t.Fatalf("expected EventComplete on stopwatch finish")
	}
	// Break phase after stopwatch focus must use countdown mode!
	snap = eng.Snapshot()
	if snap.State != StateIdle || snap.NextPhase != PhaseShortBreak || snap.Mode != ModeCountdown || snap.TotalSeconds != 300 || snap.CompletedFocusRounds != 1 {
		t.Fatalf("expected countdown shortBreak after stopwatch finish, got %+v", snap)
	}

	// Skip idle break back to focus, then test sleep/resume and Skip (>=60s)
	eng.Skip()
	eng.Start()
	resumedAt := clk.now.Add(10 * time.Minute)
	clk.now = resumedAt
	eng.HandleResume(resumedAt)
	if eng.Snapshot().ElapsedSeconds != 600 {
		t.Fatalf("expected 600s elapsed after stopwatch resume, got %+v", eng.Snapshot())
	}

	// Switch settings to countdown while stopwatch is running: active session stays stopwatch.
	cfg2 := cfg
	cfg2.TimerMode = store.TimerModeCountdown
	cfg2.ActiveTag = "阅读"
	eng.UpdateSettings(cfg2)
	if eng.Snapshot().Mode != ModeStopwatch || eng.Snapshot().ActiveTag != "阅读" {
		t.Fatalf("expected active stopwatch preserved and tag updated, got %+v", eng.Snapshot())
	}

	eng.Skip()
	if len(records) != 2 {
		t.Fatalf("expected 2nd record on stopwatch skip >= 60s, got %d", len(records))
	}
	if records[1].Completed || records[1].ActualSeconds != 600 || records[1].PlannedSeconds != 0 || records[1].Tag != "阅读" {
		t.Fatalf("unexpected stopwatch skip record: %+v", records[1])
	}
}

func TestExtendRunningPausedAndNearEnd(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)}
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
	clk.Advance(3 * time.Minute)
	eng.Tick()
	events = nil
	eng.Extend(5)
	snap := eng.Snapshot()
	if snap.TotalSeconds != 15*60 || snap.RemainingSeconds != 12*60 || snap.ElapsedSeconds != 3*60 {
		t.Fatalf("unexpected snapshot after running extend: %+v", snap)
	}
	if snap.NearEnd || snap.Overtime {
		t.Fatalf("extend should not be nearEnd/overtime: %+v", snap)
	}
	if !hasEventType(events, EventTick) {
		t.Fatalf("expected EventTick after Extend, events=%+v", events)
	}

	// Advance to the original last-60s window (9m elapsed of original 10m, now 6m remaining of 15m).
	clk.Advance(6 * time.Minute)
	eng.Tick()
	if eng.Snapshot().NearEnd {
		t.Fatalf("should not be nearEnd with 6m remaining after extend")
	}

	// Reach new last 60s (14m elapsed of 15m) and re-trigger EventFocusEnd.
	clk.Advance(5 * time.Minute)
	events = nil
	eng.Tick()
	if !hasEventType(events, EventFocusEnd) {
		t.Fatalf("expected EventFocusEnd at new last 60s, events=%+v", events)
	}
	if !eng.Snapshot().NearEnd {
		t.Fatalf("expected NearEnd after re-trigger")
	}

	events = nil
	eng.Extend(5)
	snap = eng.Snapshot()
	if snap.NearEnd || snap.RemainingSeconds != 6*60 || snap.TotalSeconds != 20*60 {
		t.Fatalf("nearEnd extend should reset NearEnd and add 5m: %+v", snap)
	}

	// Paused extend
	eng.Pause()
	eng.Extend(5)
	snap = eng.Snapshot()
	if snap.State != StatePaused || snap.RemainingSeconds != 11*60 || snap.TotalSeconds != 25*60 {
		t.Fatalf("unexpected paused extend snapshot: %+v", snap)
	}

	eng.Start()
	clk.Advance(11 * time.Minute)
	eng.Tick()
	if len(records) != 1 {
		t.Fatalf("expected 1 settled record, got %d: %+v", len(records), records)
	}
	if !records[0].Completed || records[0].PlannedSeconds != 25*60 || records[0].ActualSeconds != 25*60 {
		t.Fatalf("extended round must settle as one record with full planned/actual: %+v", records[0])
	}
}

func TestOvertimeFlowFinishSkipResetAndExtend(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)}
	cfg := store.DefaultSettings()
	cfg.FocusMinutes = 10
	cfg.ShortBreakMinutes = 3
	cfg.OvertimeEnabled = true
	cfg.AutoStartBreak = true

	var events []Event
	var records []store.Record
	eng := New(Options{
		Settings: cfg,
		Clock:    clk,
		OnEvent:  func(ev Event) { events = append(events, ev) },
		OnRecord: func(rec store.Record) { records = append(records, rec) },
	})

	eng.Start()
	clk.Advance(10 * time.Minute)
	events = nil
	eng.Tick()
	if !hasEventType(events, EventOvertimeStart) {
		t.Fatalf("expected EventOvertimeStart at 0, events=%+v", events)
	}
	if hasEventType(events, EventComplete) || len(records) != 0 {
		t.Fatalf("overtime start must not settle a record, records=%+v events=%+v", records, events)
	}
	snap := eng.Snapshot()
	if !snap.Overtime || snap.RemainingSeconds != 0 || snap.OvertimeSeconds != 0 || snap.ElapsedSeconds != 600 ||
		snap.Progress != 1 || snap.NearEnd || snap.State != StateFocus {
		t.Fatalf("unexpected overtime start snapshot: %+v", snap)
	}

	clk.Advance(192 * time.Second) // +03:12
	eng.Tick()
	snap = eng.Snapshot()
	if snap.OvertimeSeconds != 192 || snap.ElapsedSeconds != 792 || snap.RemainingSeconds != 0 {
		t.Fatalf("unexpected overtime tick snapshot: %+v", snap)
	}

	eng.Pause()
	clk.Advance(2 * time.Minute) // paused time must not count
	if eng.Snapshot().OvertimeSeconds != 192 {
		t.Fatalf("paused overtime must freeze, got %d", eng.Snapshot().OvertimeSeconds)
	}
	eng.Start()
	clk.Advance(8 * time.Second)
	eng.Tick()
	if eng.Snapshot().OvertimeSeconds != 200 {
		t.Fatalf("expected 200s overtime after resume, got %+v", eng.Snapshot())
	}

	events = nil
	eng.Finish()
	if len(records) != 1 {
		t.Fatalf("expected 1 overtime finish record, got %d: %+v", len(records), records)
	}
	rec := records[0]
	if !rec.Completed || rec.PlannedSeconds != 600 || rec.ActualSeconds != 800 || rec.Phase != store.PhaseFocus {
		t.Fatalf("unexpected overtime finish record: %+v", rec)
	}
	if !hasEventType(events, EventComplete) {
		t.Fatalf("expected EventComplete on overtime finish, events=%+v", events)
	}
	if hasEventType(events, EventOvertimeStart) {
		t.Fatalf("finish must not re-emit overtimeStart")
	}
	snap = eng.Snapshot()
	if snap.Overtime || snap.State != StateShortBreak || snap.Phase != PhaseShortBreak || snap.CompletedFocusRounds != 1 {
		t.Fatalf("AutoStartBreak should start short break after overtime finish, got %+v", snap)
	}

	// Skip idle break back to focus and test Skip/Reset/Extend-from-overtime.
	eng.Skip()
	cfg.AutoStartBreak = false
	eng.UpdateSettings(cfg)

	events = nil
	records = nil
	eng.Start()
	clk.Advance(10 * time.Minute)
	eng.Tick()
	clk.Advance(90 * time.Second)
	eng.Tick()
	eng.Skip()
	if len(records) != 1 {
		t.Fatalf("expected 1 overtime skip record, got %d", len(records))
	}
	if records[0].Completed || records[0].ActualSeconds != 690 || records[0].PlannedSeconds != 600 {
		t.Fatalf("skip must preserve full overtime actualSeconds, Completed=false: %+v", records[0])
	}
	if eng.Snapshot().CompletedFocusRounds != 1 {
		t.Fatalf("skip must not increment completedFocusRounds, got %d", eng.Snapshot().CompletedFocusRounds)
	}

	eng.Skip() // idle break -> focus
	records = nil
	eng.Start()
	clk.Advance(10 * time.Minute)
	eng.Tick()
	clk.Advance(30 * time.Second)
	eng.Tick()
	eng.Reset()
	if len(records) != 0 {
		t.Fatalf("reset during overtime must not write a record, got %+v", records)
	}
	snap = eng.Snapshot()
	if snap.Overtime || snap.State != StateIdle || snap.NextPhase != PhaseFocus || snap.RemainingSeconds != 600 {
		t.Fatalf("unexpected snapshot after overtime reset: %+v", snap)
	}

	records = nil
	events = nil
	eng.Start()
	clk.Advance(10 * time.Minute)
	eng.Tick()
	clk.Advance(45 * time.Second)
	eng.Tick()
	eng.Extend(5)
	snap = eng.Snapshot()
	if snap.Overtime || snap.RemainingSeconds != 5*60 || snap.TotalSeconds != 945 || snap.ElapsedSeconds != 645 {
		t.Fatalf("extend from overtime should resume countdown: %+v", snap)
	}
	clk.Advance(5 * time.Minute)
	events = nil
	eng.Tick()
	if !hasEventType(events, EventOvertimeStart) || len(records) != 0 {
		t.Fatalf("extended countdown with overtime enabled should re-enter overtime, not settle: records=%+v events=%+v", records, events)
	}
	eng.Finish()
	if len(records) != 1 {
		t.Fatalf("expected 1 record after overtime-extend completion, got %d: %+v", len(records), records)
	}
	if !records[0].Completed || records[0].PlannedSeconds != 945 || records[0].ActualSeconds != 945 {
		t.Fatalf("extended overtime round must settle as one record: %+v", records[0])
	}
}

func TestHandleResumeExtendedAndOvertime(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 22, 11, 0, 0, 0, time.UTC)}
	cfg := store.DefaultSettings()
	cfg.FocusMinutes = 10
	cfg.OvertimeEnabled = true

	var events []Event
	var records []store.Record
	eng := New(Options{
		Settings: cfg,
		Clock:    clk,
		OnEvent:  func(ev Event) { events = append(events, ev) },
		OnRecord: func(rec store.Record) { records = append(records, rec) },
	})

	// Extended countdown not expired across sleep.
	eng.Start()
	clk.Advance(8 * time.Minute)
	eng.Extend(5) // planned 15m, remaining 7m
	events = nil
	resumedAt := clk.now.Add(3 * time.Minute)
	clk.now = resumedAt
	eng.HandleResume(resumedAt)
	snap := eng.Snapshot()
	if snap.State != StateFocus || snap.RemainingSeconds != 4*60 || snap.TotalSeconds != 15*60 || snap.Overtime {
		t.Fatalf("extended countdown should resume with remaining time, got %+v", snap)
	}
	if len(records) != 0 {
		t.Fatalf("non-expired resume must not settle, got %+v", records)
	}

	// Countdown expired with OvertimeEnabled -> enter overtime with wall-clock overtime.
	eng.Reset()
	records = nil
	events = nil
	eng.Start()
	resumedAt = clk.now.Add(12 * time.Minute) // 2m past 10m deadline
	clk.now = resumedAt
	eng.HandleResume(resumedAt)
	if !hasEventType(events, EventOvertimeStart) || hasEventType(events, EventComplete) {
		t.Fatalf("expired resume with overtime enabled should enter overtime, events=%+v", events)
	}
	if len(records) != 0 {
		t.Fatalf("overtime resume must not settle yet, got %+v", records)
	}
	snap = eng.Snapshot()
	if !snap.Overtime || snap.OvertimeSeconds != 120 || snap.ElapsedSeconds != 720 || snap.State != StateFocus {
		t.Fatalf("expected 2m wall-clock overtime after sleep past deadline, got %+v", snap)
	}

	// Already in overtime across another sleep: accumulate wall-clock overtime.
	events = nil
	resumedAt = clk.now.Add(90 * time.Second)
	clk.now = resumedAt
	eng.HandleResume(resumedAt)
	snap = eng.Snapshot()
	if !snap.Overtime || snap.OvertimeSeconds != 210 || snap.ElapsedSeconds != 810 {
		t.Fatalf("overtime across sleep should accumulate wall-clock overtime, got %+v", snap)
	}
	if hasEventType(events, EventComplete) || len(records) != 0 {
		t.Fatalf("overtime resume must not complete, records=%+v events=%+v", records, events)
	}
}

func TestPauseRewindRestoresCountdownRemaining(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)}
	cfg := store.DefaultSettings()
	cfg.FocusMinutes = 10
	eng := New(Options{Settings: cfg, Clock: clk})

	eng.Start()
	clk.Advance(4 * time.Minute)
	eng.Tick()
	if undone := eng.PauseRewind(3 * time.Minute); undone != nil {
		t.Fatalf("running rewind should not undo a record, got %+v", undone)
	}
	snap := eng.Snapshot()
	if snap.State != StatePaused || snap.RemainingSeconds != 9*60 {
		t.Fatalf("expected paused with 9m remaining after rewinding 3m of 4m elapsed, got %+v", snap)
	}
}

func TestPauseRewindUndoesCompletionDuringIdle(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)}
	cfg := store.DefaultSettings()
	cfg.FocusMinutes = 10
	cfg.AutoStartBreak = true

	var records []store.Record
	eng := New(Options{
		Settings: cfg,
		Clock:    clk,
		OnRecord: func(rec store.Record) { records = append(records, rec) },
	})

	eng.Start()
	clk.Advance(10 * time.Minute)
	eng.Tick()
	if snap := eng.Snapshot(); snap.State != StateShortBreak {
		t.Fatalf("expected auto-started break after completion, got %+v", snap)
	}
	clk.Advance(3 * time.Minute)

	undone := eng.PauseRewind(5 * time.Minute)
	if undone == nil || !undone.Completed || undone.Phase != string(PhaseFocus) {
		t.Fatalf("expected undone focus completion, got %+v", undone)
	}
	if len(records) != 1 {
		t.Fatalf("engine still emitted the original completion record, got %d", len(records))
	}
	snap := eng.Snapshot()
	if snap.State != StatePaused || snap.Phase != PhaseFocus || snap.RemainingSeconds != 2*60 {
		t.Fatalf("expected paused focus with 2m remaining, got %+v", snap)
	}
}

func TestPauseRewindKeepsCompletionIfPresentAtEnd(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 23, 11, 0, 0, 0, time.UTC)}
	cfg := store.DefaultSettings()
	cfg.FocusMinutes = 10
	eng := New(Options{Settings: cfg, Clock: clk})

	eng.Start()
	clk.Advance(10 * time.Minute)
	eng.Tick()
	clk.Advance(5 * time.Minute)
	if undone := eng.PauseRewind(5 * time.Minute); undone != nil {
		t.Fatalf("completion while present should stay, got %+v", undone)
	}
	if snap := eng.Snapshot(); snap.State != StateIdle {
		t.Fatalf("expected idle after kept completion, got %+v", snap)
	}
}

func TestPauseRewindStopwatchAndOvertime(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)}
	cfg := store.DefaultSettings()
	cfg.TimerMode = store.TimerModeStopwatch
	eng := New(Options{Settings: cfg, Clock: clk})

	eng.Start()
	clk.Advance(8 * time.Minute)
	eng.PauseRewind(3 * time.Minute)
	if snap := eng.Snapshot(); snap.State != StatePaused || snap.ElapsedSeconds != 5*60 {
		t.Fatalf("stopwatch rewind: got %+v", snap)
	}

	clk2 := &fakeClock{now: time.Date(2026, 12, 23, 13, 0, 0, 0, time.UTC)}
	cfg2 := store.DefaultSettings()
	cfg2.FocusMinutes = 10
	cfg2.OvertimeEnabled = true
	eng2 := New(Options{Settings: cfg2, Clock: clk2})
	eng2.Start()
	clk2.Advance(12 * time.Minute)
	eng2.Tick()
	if snap := eng2.Snapshot(); !snap.Overtime || snap.OvertimeSeconds != 2*60 {
		t.Fatalf("expected 2m overtime, got %+v", snap)
	}
	eng2.PauseRewind(5 * time.Minute)
	snap := eng2.Snapshot()
	if snap.State != StatePaused || snap.Overtime || snap.RemainingSeconds != 3*60 {
		t.Fatalf("overtime rewind should restore 3m remaining, got %+v", snap)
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
