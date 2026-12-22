package guard

import (
	"strings"
	"sync"
	"time"

	"maidoro/internal/store"
)

// WindowInfo describes a desktop window's owning process and title (never persisted to disk).
type WindowInfo struct {
	ProcessName string `json:"processName"`
	Title       string `json:"title"`
}

// Alert is emitted when the user stays on a distracting window past the grace period.
type Alert struct {
	ProcessName string
	Title       string
	MatchedRule string
}

// WindowProvider abstracts OS window inspection for deterministic unit testing.
type WindowProvider interface {
	Foreground() (WindowInfo, error)
	ForegroundSnapshot() (ForegroundSnapshot, error)
	ListVisible() ([]WindowInfo, error)
}

// Evaluator tracks continuous distraction duration, cooldowns, and per-round snoozing.
type Evaluator struct {
	mu           sync.Mutex
	snoozed      bool
	matchedSince time.Time
	lastAlertAt  time.Time
}

// NewEvaluator creates a fresh distraction evaluator.
func NewEvaluator() *Evaluator {
	return &Evaluator{}
}

// SnoozeRound silences distraction alerts for the remainder of the current focus round.
func (e *Evaluator) SnoozeRound() {
	e.mu.Lock()
	e.snoozed = true
	e.matchedSince = time.Time{}
	e.mu.Unlock()
}

// ClearSnooze re-enables alerts (called when a round ends, resets, or a new focus round starts).
func (e *Evaluator) ClearSnooze() {
	e.mu.Lock()
	e.snoozed = false
	e.matchedSince = time.Time{}
	e.lastAlertAt = time.Time{}
	e.mu.Unlock()
}

// IsSnoozed reports whether alerts are snoozed for the current focus round.
func (e *Evaluator) IsSnoozed() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.snoozed
}

// ResetTracking clears the current distraction dwell timer without touching snooze state.
func (e *Evaluator) ResetTracking() {
	e.mu.Lock()
	e.matchedSince = time.Time{}
	e.mu.Unlock()
}

// Match checks whether info matches any configured distraction process or title keyword.
// Always ignores maidoro.exe itself.
func Match(info WindowInfo, cfg store.FocusGuardSettings) (bool, string) {
	proc := normalizeProcStem(info.ProcessName)
	if proc == "" || proc == "maidoro" {
		return false, ""
	}

	for _, raw := range cfg.Processes {
		target := normalizeProcStem(raw)
		if target != "" && target == proc {
			return true, raw
		}
	}

	titleLower := strings.ToLower(strings.TrimSpace(info.Title))
	if titleLower != "" {
		for _, kw := range cfg.TitleKeywords {
			trimmed := strings.TrimSpace(kw)
			if trimmed == "" {
				continue
			}
			if strings.Contains(titleLower, strings.ToLower(trimmed)) {
				return true, trimmed
			}
		}
	}

	return false, ""
}

// Evaluate advances the distraction state machine for the sampled foreground window.
func (e *Evaluator) Evaluate(now time.Time, focusing bool, cfg store.FocusGuardSettings, info WindowInfo) *Alert {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !focusing || !cfg.Enabled || e.snoozed {
		e.matchedSince = time.Time{}
		return nil
	}

	matched, rule := Match(info, cfg)
	if !matched {
		e.matchedSince = time.Time{}
		return nil
	}

	if e.matchedSince.IsZero() {
		e.matchedSince = now
		return nil
	}

	grace := time.Duration(cfg.GraceSeconds) * time.Second
	if grace <= 0 {
		grace = 10 * time.Second
	}
	if now.Sub(e.matchedSince) < grace {
		return nil
	}

	cooldown := time.Duration(cfg.CooldownSeconds) * time.Second
	if cooldown <= 0 {
		cooldown = 90 * time.Second
	}
	if !e.lastAlertAt.IsZero() && now.Sub(e.lastAlertAt) < cooldown {
		return nil
	}

	e.lastAlertAt = now
	return &Alert{
		ProcessName: info.ProcessName,
		Title:       info.Title,
		MatchedRule: rule,
	}
}

func normalizeProcStem(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		return ""
	}
	s = strings.TrimSuffix(s, ".exe")
	return strings.TrimSpace(s)
}
