package app

import (
	"testing"
	"time"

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
