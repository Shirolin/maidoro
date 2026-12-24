package media

import (
	"testing"

	"maidoro/internal/events"
	"maidoro/internal/store"
	"maidoro/internal/timer"
)

type fakeBackend struct {
	state  State
	plays  int
	pause  int
	closes int
}

func (f *fakeBackend) Close() { f.closes++ }

func (f *fakeBackend) Query() (State, error) {
	st := f.state
	st.CanPlay = true
	st.CanPause = true
	return st, nil
}
func (f *fakeBackend) Play() error {
	f.plays++
	f.state.Status = StatusPlaying
	return nil
}
func (f *fakeBackend) Pause() error {
	f.pause++
	f.state.Status = StatusPaused
	return nil
}

func TestMediaSyncDoesNotResumeUserPause(t *testing.T) {
	fb := &fakeBackend{state: State{Available: true, Status: StatusPaused, AppID: "Spotify.exe"}}
	c := NewCoordinator(fb)
	cfg := store.DefaultMediaSyncSettings()
	cfg.Enabled = true
	c.SetSettings(cfg)

	c.Handle(events.Event{Type: events.FocusStarted})
	if fb.plays != 1 {
		t.Fatalf("first focus should start playback, plays=%d", fb.plays)
	}

	fb.state.Status = StatusPaused // user paused during focus
	c.Handle(events.Event{Type: events.BreakStarted})
	if fb.pause != 0 {
		t.Fatalf("already paused session must not be paused again, pause=%d", fb.pause)
	}
	if c.PausedByMaidoro() {
		t.Fatal("user pause must not be attributed to Maidoro")
	}

	c.Handle(events.Event{Type: events.FocusStarted})
	if fb.plays != 1 {
		t.Fatalf("must not resume music the user paused, plays=%d", fb.plays)
	}
}

func TestMediaSyncPausesOnBreakAndResumes(t *testing.T) {
	fb := &fakeBackend{state: State{Available: true, Status: StatusPlaying, AppID: "cloudmusic.exe"}}
	c := NewCoordinator(fb)
	cfg := store.DefaultMediaSyncSettings()
	cfg.Enabled = true
	c.SetSettings(cfg)

	c.Handle(events.Event{Type: events.FocusStarted})
	c.Handle(events.Event{Type: events.BreakStarted})
	if fb.pause != 1 || !c.PausedByMaidoro() {
		t.Fatalf("break should pause playing media, pause=%d ours=%v", fb.pause, c.PausedByMaidoro())
	}
	c.Handle(events.Event{Type: events.FocusStarted})
	if fb.plays != 1 {
		t.Fatalf("returning to focus should resume Maidoro pause, plays=%d", fb.plays)
	}
}

func TestMediaSyncResumesAfterTimerPause(t *testing.T) {
	fb := &fakeBackend{state: State{Available: true, Status: StatusPlaying, AppID: "Chrome"}}
	c := NewCoordinator(fb)
	cfg := store.DefaultMediaSyncSettings()
	cfg.Enabled = true
	c.SetSettings(cfg)

	c.Handle(events.Event{Type: events.FocusStarted})
	c.Handle(events.Event{Type: events.TimerPaused})
	if fb.pause != 1 || fb.state.Status != StatusPaused {
		t.Fatalf("timer pause should pause playback, pause=%d status=%s", fb.pause, fb.state.Status)
	}
	snap := timerSnapshotFocus()
	c.Handle(events.Event{Type: events.TimerResumed, Snapshot: &snap})
	if fb.plays != 1 || fb.state.Status != StatusPlaying {
		t.Fatalf("timer resume should restore Maidoro pause, plays=%d status=%s", fb.plays, fb.state.Status)
	}
}

func TestMediaSyncDoesNotResumeDifferentApp(t *testing.T) {
	fb := &fakeBackend{state: State{Available: true, Status: StatusPlaying, AppID: "Spotify.exe"}}
	c := NewCoordinator(fb)
	cfg := store.DefaultMediaSyncSettings()
	cfg.Enabled = true
	c.SetSettings(cfg)

	c.Handle(events.Event{Type: events.FocusStarted})
	c.Handle(events.Event{Type: events.BreakStarted})
	if c.PausedAppID() != "Spotify.exe" {
		t.Fatalf("expected pause attribution to Spotify.exe, got %q", c.PausedAppID())
	}

	fb.state = State{Available: true, Status: StatusPaused, AppID: "Chrome"}
	c.Handle(events.Event{Type: events.FocusStarted})
	if fb.plays != 0 {
		t.Fatalf("must not resume a different player, plays=%d", fb.plays)
	}
}

func timerSnapshotFocus() timer.Snapshot {
	return timer.Snapshot{State: timer.StateFocus, Phase: timer.PhaseFocus}
}

func TestMediaSyncRespectsResumeAfterBreakOff(t *testing.T) {
	fb := &fakeBackend{state: State{Available: true, Status: StatusPlaying, AppID: "Spotify.exe"}}
	c := NewCoordinator(fb)
	cfg := store.DefaultMediaSyncSettings()
	cfg.Enabled = true
	cfg.ResumeAfterBreak = false
	c.SetSettings(cfg)

	c.Handle(events.Event{Type: events.FocusStarted})
	c.Handle(events.Event{Type: events.BreakStarted})
	if fb.pause != 1 || !c.PausedByMaidoro() {
		t.Fatalf("break should pause playing media, pause=%d ours=%v", fb.pause, c.PausedByMaidoro())
	}
	c.Handle(events.Event{Type: events.FocusStarted})
	if fb.plays != 0 {
		t.Fatalf("ResumeAfterBreak=false must not resume after break, plays=%d", fb.plays)
	}
}

func TestMediaSyncDisablingClosesBackend(t *testing.T) {
	fb := &fakeBackend{state: State{Available: true, Status: StatusPlaying}}
	c := NewCoordinator(fb)
	cfg := store.DefaultMediaSyncSettings()
	cfg.Enabled = true
	c.SetSettings(cfg)
	cfg.Enabled = false
	c.SetSettings(cfg)
	if fb.closes != 1 {
		t.Fatalf("disabling media sync should close backend, closes=%d", fb.closes)
	}
}
