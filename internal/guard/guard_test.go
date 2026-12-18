package guard

import (
	"testing"
	"time"

	"maidoro/internal/store"
)

func TestMatchRulesAndSelfIgnore(t *testing.T) {
	cfg := store.DefaultFocusGuardSettings()
	cfg.Enabled = true

	// Never match maidoro.exe itself, even if title contains a keyword.
	if ok, _ := Match(WindowInfo{ProcessName: "maidoro.exe", Title: "bilibili - Maidoro"}, cfg); ok {
		t.Fatalf("must ignore maidoro.exe itself")
	}

	// Process match: case-insensitive, with or without .exe suffix.
	if ok, rule := Match(WindowInfo{ProcessName: "Steam.EXE", Title: "Store"}, cfg); !ok || rule != "steam.exe" {
		t.Fatalf("expected steam.exe match, got ok=%v rule=%q", ok, rule)
	}
	cfgNoExt := cfg
	cfgNoExt.Processes = []string{"WeChat"}
	if ok, _ := Match(WindowInfo{ProcessName: "wechat.exe", Title: "微信"}, cfgNoExt); !ok {
		t.Fatalf("expected process match without .exe suffix")
	}

	// Title keyword match: case-insensitive substring.
	if ok, rule := Match(WindowInfo{ProcessName: "chrome.exe", Title: "热门视频 - YouTube - Google Chrome"}, cfg); !ok || rule != "youtube" {
		t.Fatalf("expected youtube keyword match, got ok=%v rule=%q", ok, rule)
	}

	// Normal work window should not match.
	if ok, _ := Match(WindowInfo{ProcessName: "code.exe", Title: "guard.go - maidoro - Visual Studio Code"}, cfg); ok {
		t.Fatalf("work window should not match")
	}
}

func TestEvaluatorGraceCooldownAndSnooze(t *testing.T) {
	ev := NewEvaluator()
	cfg := store.DefaultFocusGuardSettings()
	cfg.Enabled = true
	cfg.GraceSeconds = 10
	cfg.CooldownSeconds = 90

	base := time.Date(2026, 12, 18, 17, 0, 0, 0, time.UTC)
	bili := WindowInfo{ProcessName: "chrome.exe", Title: "哔哩哔哩 - Google Chrome"}
	work := WindowInfo{ProcessName: "code.exe", Title: "main.go - Visual Studio Code"}

	// Not focusing -> never alerts.
	if a := ev.Evaluate(base, false, cfg, bili); a != nil {
		t.Fatalf("expected nil when not focusing")
	}

	// Short glance (9s) then switch back to work -> must NOT alert.
	if a := ev.Evaluate(base, true, cfg, bili); a != nil {
		t.Fatalf("expected nil at 0s")
	}
	if a := ev.Evaluate(base.Add(9*time.Second), true, cfg, bili); a != nil {
		t.Fatalf("expected nil at 9s (< grace 10s)")
	}
	if a := ev.Evaluate(base.Add(10*time.Second), true, cfg, work); a != nil {
		t.Fatalf("expected nil after returning to work")
	}

	// New dwell: 0s -> 10s -> triggers alert.
	t1 := base.Add(20 * time.Second)
	if a := ev.Evaluate(t1, true, cfg, bili); a != nil {
		t.Fatalf("expected nil at dwell start")
	}
	a := ev.Evaluate(t1.Add(10*time.Second), true, cfg, bili)
	if a == nil || a.MatchedRule != "哔哩哔哩" {
		t.Fatalf("expected alert at 10s dwell, got %+v", a)
	}

	// Inside cooldown (89s after alert) -> must NOT re-alert.
	if a2 := ev.Evaluate(t1.Add(99*time.Second), true, cfg, bili); a2 != nil {
		t.Fatalf("expected nil during cooldown, got %+v", a2)
	}

	// After cooldown (90s after alert) -> alerts again if still on distracting window.
	if a3 := ev.Evaluate(t1.Add(100*time.Second), true, cfg, bili); a3 == nil {
		t.Fatalf("expected re-alert after cooldown elapsed")
	}

	// Snooze for current round -> silences even past cooldown.
	ev.SnoozeRound()
	if !ev.IsSnoozed() {
		t.Fatalf("expected IsSnoozed=true")
	}
	if a4 := ev.Evaluate(t1.Add(300*time.Second), true, cfg, bili); a4 != nil {
		t.Fatalf("expected nil while snoozed, got %+v", a4)
	}

	// ClearSnooze for next round -> resumes guarding cleanly.
	ev.ClearSnooze()
	t2 := t1.Add(400 * time.Second)
	_ = ev.Evaluate(t2, true, cfg, bili)
	if a5 := ev.Evaluate(t2.Add(10*time.Second), true, cfg, bili); a5 == nil {
		t.Fatalf("expected alert after ClearSnooze in next round")
	}
}
