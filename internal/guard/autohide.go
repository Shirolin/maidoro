package guard

import "maidoro/internal/store"

// Rect is a Windows-style rectangle in screen coordinates (never persisted).
type Rect struct {
	Left, Top, Right, Bottom int32
}

// QUERY_USER_NOTIFICATION_STATE values from shell32 SHQueryUserNotificationState.
const (
	QUNSNotPresent           int32 = 1
	QUNSBusy                 int32 = 2
	QUNSRunningD3DFullScreen int32 = 3
	QUNSPresentationMode     int32 = 4
	QUNSAcceptsNotifications int32 = 5
	QUNSQuietTime            int32 = 6
	QUNSApp                  int32 = 7
)

// ForegroundSnapshot is an in-memory sample of the foreground window and session state.
// Window titles and process names must never be written to disk.
type ForegroundSnapshot struct {
	Window                 WindowInfo
	NotificationState      int32
	IsDesktopOrShellWindow bool
	HasBounds              bool
	WindowRect             Rect
	MonitorRect            Rect
}

// AutoHideReason explains why auto-hide / silent triggered (empty when inactive).
type AutoHideReason string

const (
	AutoHideReasonNone       AutoHideReason = ""
	AutoHideReasonFullscreen AutoHideReason = "fullscreen"
	AutoHideReasonProcess    AutoHideReason = "process"
)

// AutoHideDecision is the pure result of EvaluateAutoHide.
type AutoHideDecision struct {
	Triggered      bool
	ShouldHidePet  bool
	ShouldMute     bool
	Reason         AutoHideReason
	MatchedProcess string // matched whitelist entry, in-memory only
}

// MatchAutoHideProcess reports whether procName matches a whitelist entry.
// Always ignores empty names and maidoro itself. Matching is case-insensitive and .exe-optional.
func MatchAutoHideProcess(procName string, whitelist []string) (bool, string) {
	proc := normalizeProcStem(procName)
	if proc == "" || proc == "maidoro" {
		return false, ""
	}
	for _, raw := range whitelist {
		target := normalizeProcStem(raw)
		if target == "" || target == "maidoro" {
			continue
		}
		if target == proc {
			return true, raw
		}
	}
	return false, ""
}

// IsFullscreenSnapshot reports whether the sampled foreground window looks like exclusive
// fullscreen, a D3D game, or a presentation. Maidoro itself is never treated as fullscreen.
func IsFullscreenSnapshot(snap ForegroundSnapshot) bool {
	if normalizeProcStem(snap.Window.ProcessName) == "maidoro" {
		return false
	}
	switch snap.NotificationState {
	case QUNSBusy, QUNSRunningD3DFullScreen, QUNSPresentationMode:
		return true
	}
	if snap.IsDesktopOrShellWindow || !snap.HasBounds {
		return false
	}
	monW := snap.MonitorRect.Right - snap.MonitorRect.Left
	monH := snap.MonitorRect.Bottom - snap.MonitorRect.Top
	if monW <= 0 || monH <= 0 {
		return false
	}
	return snap.WindowRect.Left <= snap.MonitorRect.Left &&
		snap.WindowRect.Top <= snap.MonitorRect.Top &&
		snap.WindowRect.Right >= snap.MonitorRect.Right &&
		snap.WindowRect.Bottom >= snap.MonitorRect.Bottom
}

// ShouldSkipIdlePause reports whether idle should not be treated as leaving:
// fullscreen, presentation, D3D games, or a meeting/recording whitelist process.
func ShouldSkipIdlePause(snap ForegroundSnapshot, whitelist []string) bool {
	if IsFullscreenSnapshot(snap) {
		return true
	}
	switch snap.NotificationState {
	case QUNSBusy, QUNSRunningD3DFullScreen, QUNSPresentationMode:
		return true
	}
	ok, _ := MatchAutoHideProcess(snap.Window.ProcessName, whitelist)
	return ok
}

// EvaluateAutoHide decides whether the pet should hide and/or mute for this snapshot.
func EvaluateAutoHide(snap ForegroundSnapshot, cfg store.AutoHideSettings) AutoHideDecision {
	if !cfg.HidePet && !cfg.MuteSound {
		return AutoHideDecision{}
	}
	if ok, rule := MatchAutoHideProcess(snap.Window.ProcessName, cfg.WhitelistProcesses); ok {
		return AutoHideDecision{
			Triggered:      true,
			ShouldHidePet:  cfg.HidePet,
			ShouldMute:     cfg.MuteSound,
			Reason:         AutoHideReasonProcess,
			MatchedProcess: rule,
		}
	}
	if cfg.DetectFullscreen && IsFullscreenSnapshot(snap) {
		return AutoHideDecision{
			Triggered:     true,
			ShouldHidePet: cfg.HidePet,
			ShouldMute:    cfg.MuteSound,
			Reason:        AutoHideReasonFullscreen,
		}
	}
	return AutoHideDecision{}
}
