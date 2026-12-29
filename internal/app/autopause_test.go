package app

import (
	"testing"
	"time"

	"maidoro/internal/guard"
	"maidoro/internal/store"
	"maidoro/internal/timer"
)

func TestShouldPauseForIdle(t *testing.T) {
	threshold := 5 * time.Minute
	cases := []struct {
		name        string
		running     bool
		pauseOnIdle bool
		idle        time.Duration
		want        bool
	}{
		{name: "idle past threshold", running: true, pauseOnIdle: true, idle: threshold, want: true},
		{name: "idle below threshold", running: true, pauseOnIdle: true, idle: threshold - time.Second, want: false},
		{name: "disabled", running: true, pauseOnIdle: false, idle: threshold, want: false},
		{name: "not running", running: false, pauseOnIdle: true, idle: threshold, want: false},
		{name: "zero threshold", running: true, pauseOnIdle: true, idle: threshold, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			th := threshold
			if tc.name == "zero threshold" {
				th = 0
			}
			got := ShouldPauseForIdle(tc.running, tc.pauseOnIdle, tc.idle, th)
			if got != tc.want {
				t.Fatalf("ShouldPauseForIdle() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHandleLockScreenPausesRunningTimer(t *testing.T) {
	c := newAutoPauseController(t, store.DefaultSettings())
	c.engine.Start()
	c.handleLockScreen()
	if snap := c.engine.Snapshot(); snap.State != timer.StatePaused {
		t.Fatalf("lock should pause running timer, got %s", snap.State)
	}
}

func TestHandleLockScreenRespectsDisabledSetting(t *testing.T) {
	cfg := store.DefaultSettings()
	cfg.AutoPause.PauseOnLock = false
	c := newAutoPauseController(t, cfg)
	c.engine.Start()
	c.handleLockScreen()
	if snap := c.engine.Snapshot(); snap.State != timer.StateFocus {
		t.Fatalf("disabled lock pause should keep focusing, got %s", snap.State)
	}
}

func TestMaybePauseForIdlePausesAfterThreshold(t *testing.T) {
	c := newAutoPauseController(t, store.DefaultSettings())
	c.engine.Start()
	c.idleTimeFn = func() time.Duration { return 5 * time.Minute }
	c.maybePauseForIdle()
	if snap := c.engine.Snapshot(); snap.State != timer.StatePaused {
		t.Fatalf("idle should pause running timer, got %s", snap.State)
	}
}

func TestMaybePauseForIdleIgnoresShortIdle(t *testing.T) {
	c := newAutoPauseController(t, store.DefaultSettings())
	c.engine.Start()
	c.idleTimeFn = func() time.Duration { return 4 * time.Minute }
	c.maybePauseForIdle()
	if snap := c.engine.Snapshot(); snap.State != timer.StateFocus {
		t.Fatalf("short idle should keep focusing, got %s", snap.State)
	}
}

func TestMaybePauseForIdleRewindsToLastInput(t *testing.T) {
	c := newAutoPauseController(t, store.DefaultSettings())
	c.engine.Start()
	time.Sleep(20 * time.Millisecond)
	c.idleTimeFn = func() time.Duration { return 5 * time.Minute }
	c.maybePauseForIdle()
	snap := c.engine.Snapshot()
	if snap.State != timer.StatePaused {
		t.Fatalf("idle should pause running timer, got %s", snap.State)
	}
	if snap.RemainingSeconds < snap.TotalSeconds-1 {
		t.Fatalf("idle pause should rewind to last input, remaining=%d total=%d", snap.RemainingSeconds, snap.TotalSeconds)
	}
}

func TestMaybePauseForIdleSkipsPresentation(t *testing.T) {
	c := newAutoPauseController(t, store.DefaultSettings())
	c.engine.Start()
	c.idleTimeFn = func() time.Duration { return 10 * time.Minute }
	c.windowProvider = stubForeground{snap: guard.ForegroundSnapshot{
		NotificationState: guard.QUNSPresentationMode,
		Window:            guard.WindowInfo{ProcessName: "powerpnt.exe"},
	}}
	c.maybePauseForIdle()
	if snap := c.engine.Snapshot(); snap.State != timer.StateFocus {
		t.Fatalf("presentation should skip idle pause, got %s", snap.State)
	}
}

func TestMaybePauseForLockUsesPolledState(t *testing.T) {
	c := newAutoPauseController(t, store.DefaultSettings())
	c.engine.Start()
	c.lockStateFn = func() bool { return true }
	c.maybePauseForLock()
	if snap := c.engine.Snapshot(); snap.State != timer.StatePaused {
		t.Fatalf("polled lock should pause running timer, got %s", snap.State)
	}
}

func TestHandleSuspendPausesWhenAutoPauseEnabled(t *testing.T) {
	c := newAutoPauseController(t, store.DefaultSettings())
	c.engine.Start()
	c.handleSuspend()
	if snap := c.engine.Snapshot(); snap.State != timer.StatePaused {
		t.Fatalf("suspend should pause running timer, got %s", snap.State)
	}
}

func TestHandleSuspendKeepsSleepCatchupWhenAutoPauseDisabled(t *testing.T) {
	cfg := store.DefaultSettings()
	cfg.AutoPause.PauseOnLock = false
	cfg.AutoPause.PauseOnIdle = false
	c := newAutoPauseController(t, cfg)
	c.engine.Start()
	c.handleSuspend()
	if snap := c.engine.Snapshot(); snap.State != timer.StateFocus {
		t.Fatalf("disabled auto-pause should keep sleep catch-up, got %s", snap.State)
	}
}

func TestMaybePauseForIdleRespectsDisabledSetting(t *testing.T) {
	cfg := store.DefaultSettings()
	cfg.AutoPause.PauseOnIdle = false
	c := newAutoPauseController(t, cfg)
	c.engine.Start()
	c.idleTimeFn = func() time.Duration { return 10 * time.Minute }
	c.maybePauseForIdle()
	if snap := c.engine.Snapshot(); snap.State != timer.StateFocus {
		t.Fatalf("disabled idle pause should keep focusing, got %s", snap.State)
	}
}

func newAutoPauseController(t *testing.T, cfg store.Settings) *Controller {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() { _ = st.Flush() })
	if err := st.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	loaded, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	return &Controller{
		store:    st,
		engine:   timer.New(timer.Options{Settings: loaded}),
		settings: loaded,
	}
}

type stubForeground struct {
	snap guard.ForegroundSnapshot
}

func (s stubForeground) Foreground() (guard.WindowInfo, error) { return s.snap.Window, nil }
func (s stubForeground) ForegroundSnapshot() (guard.ForegroundSnapshot, error) {
	return s.snap, nil
}
func (s stubForeground) ListVisible() ([]guard.WindowInfo, error) { return nil, nil }

type fakeClock struct {
	now time.Time
}

func (f *fakeClock) Now() time.Time { return f.now }

func TestLockAndSuspendRewindWhenAlreadyIdle(t *testing.T) {
	for _, trigger := range []string{"lock", "suspend"} {
		t.Run(trigger, func(t *testing.T) {
			clk := &fakeClock{now: time.Date(2026, 12, 23, 10, 0, 0, 0, time.Local)}
			cfg := store.DefaultSettings()
			cfg.AutoPause.PauseOnLock = true
			cfg.AutoPause.PauseOnIdle = true
			cfg.AutoPause.IdlePauseMinutes = 5
			st, err := store.New(t.TempDir())
			if err != nil {
				t.Fatalf("store.New: %v", err)
			}
			t.Cleanup(func() { _ = st.Flush() })
			_ = st.SaveSettings(cfg)
			loaded, _ := st.LoadSettings()
			c := &Controller{
				store:      st,
				engine:     timer.New(timer.Options{Settings: loaded, Clock: clk}),
				settings:   loaded,
				idleTimeFn: func() time.Duration { return 5 * time.Minute },
			}
			c.engine.Start()
			// Advance 6 minutes (1 min active + 5 min idle).
			clk.now = clk.now.Add(6 * time.Minute)
			if trigger == "lock" {
				c.handleLockScreen()
			} else {
				c.handleSuspend()
			}
			snap := c.engine.Snapshot()
			if snap.State != timer.StatePaused {
				t.Fatalf("%s should pause timer, got %s", trigger, snap.State)
			}
			wantRem := 24 * 60 // 25m - 1m active (5m idle rewound)
			if snap.RemainingSeconds != wantRem {
				t.Fatalf("%s with idle past threshold should rewind idle time: got remaining=%d, want=%d", trigger, snap.RemainingSeconds, wantRem)
			}
		})
	}
}
