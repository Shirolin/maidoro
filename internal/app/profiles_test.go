package app

import (
	"strings"
	"testing"
	"time"

	"maidoro/internal/store"
	"maidoro/internal/timer"
)

func newProfileRPC(t *testing.T, cfg store.Settings) *AppRPC {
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
	eng := timer.New(timer.Options{Settings: loaded})
	c := &Controller{
		store:    st,
		engine:   eng,
		settings: loaded,
	}
	t.Cleanup(func() {
		c.flushDailyNoteSync()
		_ = st.Flush()
	})
	return &AppRPC{c: c}
}

func TestSaveFocusProfileCreateEditAndValidation(t *testing.T) {
	rpc := newProfileRPC(t, store.DefaultSettings())

	created, err := rpc.SaveFocusProfile(store.FocusProfile{
		Name:                  "夜读",
		TimerMode:             store.TimerModeCountdown,
		FocusMinutes:          40,
		ShortBreakMinutes:     8,
		LongBreakMinutes:      20,
		RoundsBeforeLongBreak: 3,
		Tag:                   "阅读",
	})
	if err != nil {
		t.Fatalf("SaveFocusProfile create: %v", err)
	}
	if created.ID == "" || created.Name != "夜读" || created.FocusMinutes != 40 {
		t.Fatalf("unexpected created profile: %+v", created)
	}

	live := rpc.c.settings
	if live.FocusMinutes != 25 {
		t.Fatalf("saving a template must not overwrite live settings, focusMinutes=%d", live.FocusMinutes)
	}
	found := false
	for _, p := range live.Profiles {
		if p.ID == created.ID {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("created profile missing from live settings list")
	}

	created.Name = "深夜阅读"
	created.FocusMinutes = 45
	updated, err := rpc.SaveFocusProfile(created)
	if err != nil {
		t.Fatalf("SaveFocusProfile edit: %v", err)
	}
	if updated.ID != created.ID || updated.Name != "深夜阅读" || updated.FocusMinutes != 45 {
		t.Fatalf("unexpected updated profile: %+v", updated)
	}
	if rpc.c.settings.FocusMinutes != 25 {
		t.Fatalf("edit must not overwrite live durations, got %d", rpc.c.settings.FocusMinutes)
	}

	if _, err := rpc.SaveFocusProfile(store.FocusProfile{Name: "   "}); err == nil {
		t.Fatal("empty name should be rejected")
	}

	for len(rpc.c.settings.Profiles) < 16 {
		if _, err := rpc.SaveFocusProfile(store.FocusProfile{Name: "extra"}); err != nil {
			t.Fatalf("fill profiles: %v", err)
		}
	}
	if _, err := rpc.SaveFocusProfile(store.FocusProfile{Name: "overflow"}); err == nil {
		t.Fatal("max profile count should be enforced")
	} else if !strings.Contains(err.Error(), "16") {
		t.Fatalf("unexpected max-count error: %v", err)
	}
}

func TestDeleteFocusProfileClearsActive(t *testing.T) {
	rpc := newProfileRPC(t, store.DefaultSettings())
	if err := rpc.ApplyFocusProfile(store.ProfileIDBuiltinCoding); err != nil {
		t.Fatalf("ApplyFocusProfile: %v", err)
	}
	if rpc.c.settings.ActiveProfileID != store.ProfileIDBuiltinCoding {
		t.Fatalf("expected active coding profile, got %q", rpc.c.settings.ActiveProfileID)
	}
	if err := rpc.DeleteFocusProfile(store.ProfileIDBuiltinCoding); err != nil {
		t.Fatalf("DeleteFocusProfile: %v", err)
	}
	if rpc.c.settings.ActiveProfileID != "" {
		t.Fatalf("deleting active profile should clear ActiveProfileID, got %q", rpc.c.settings.ActiveProfileID)
	}
	for _, p := range rpc.c.settings.Profiles {
		if p.ID == store.ProfileIDBuiltinCoding {
			t.Fatal("deleted profile still present")
		}
	}
	if err := rpc.DeleteFocusProfile("missing"); err != nil {
		t.Fatalf("delete missing should be no-op: %v", err)
	}
}

func TestApplyFocusProfileIdleAndRunning(t *testing.T) {
	cfg := store.DefaultSettings()
	cfg.FocusMinutes = 25
	cfg.TimerMode = store.TimerModeCountdown
	rpc := newProfileRPC(t, cfg)

	if err := rpc.ApplyFocusProfile(store.ProfileIDBuiltinCoding); err != nil {
		t.Fatalf("ApplyFocusProfile idle: %v", err)
	}
	loaded, err := rpc.c.store.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if loaded.FocusMinutes != 50 || loaded.ActiveProfileID != store.ProfileIDBuiltinCoding {
		t.Fatalf("idle apply not persisted: %+v", loaded)
	}
	snap := rpc.c.engine.Snapshot()
	if snap.State != timer.StateIdle {
		t.Fatalf("idle apply should stay idle, got %s", snap.State)
	}
	if snap.RemainingSeconds != 50*60 || snap.TotalSeconds != 50*60 {
		t.Fatalf("idle snapshot should pick up new duration, got rem=%d total=%d", snap.RemainingSeconds, snap.TotalSeconds)
	}

	cfg2 := store.DefaultSettings()
	cfg2.FocusMinutes = 25
	rpc2 := newProfileRPC(t, cfg2)
	rpc2.c.engine.Start()
	before := rpc2.c.engine.Snapshot()
	if before.State != timer.StateFocus {
		t.Fatalf("expected running focus, got %s", before.State)
	}
	time.Sleep(20 * time.Millisecond)
	if err := rpc2.ApplyFocusProfile(store.ProfileIDBuiltinCoding); err != nil {
		t.Fatalf("ApplyFocusProfile running: %v", err)
	}
	after := rpc2.c.engine.Snapshot()
	if after.State != timer.StateFocus {
		t.Fatalf("running session must stay in focus, got %s", after.State)
	}
	if after.RemainingSeconds < 20*60 || after.RemainingSeconds > 26*60 {
		t.Fatalf("running countdown should keep original remaining, got %d", after.RemainingSeconds)
	}
	persisted, err := rpc2.c.store.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings after running apply: %v", err)
	}
	if persisted.FocusMinutes != 50 || persisted.ActiveProfileID != store.ProfileIDBuiltinCoding {
		t.Fatalf("running apply should persist new settings: %+v", persisted)
	}
	if err := rpc2.ApplyFocusProfile("nope"); err == nil {
		t.Fatal("missing profile should error")
	}
}
