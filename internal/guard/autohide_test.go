package guard

import (
	"testing"

	"maidoro/internal/store"
)

func TestMatchAutoHideProcess(t *testing.T) {
	list := []string{"wemeetapp.exe", "Zoom.EXE", "obs64.exe"}

	if ok, _ := MatchAutoHideProcess("maidoro.exe", list); ok {
		t.Fatalf("must ignore maidoro.exe even if listed")
	}
	if ok, _ := MatchAutoHideProcess("", list); ok {
		t.Fatalf("must ignore empty process name")
	}

	ok, rule := MatchAutoHideProcess("WeMeetApp.EXE", list)
	if !ok || rule != "wemeetapp.exe" {
		t.Fatalf("expected wemeetapp.exe match, got ok=%v rule=%q", ok, rule)
	}
	if ok, _ := MatchAutoHideProcess("zoom", list); !ok {
		t.Fatalf("expected zoom match without .exe suffix")
	}
	if ok, _ := MatchAutoHideProcess("code.exe", list); ok {
		t.Fatalf("work window should not match")
	}

	listedSelf := []string{"maidoro.exe", "zoom.exe"}
	if ok, _ := MatchAutoHideProcess("maidoro.exe", listedSelf); ok {
		t.Fatalf("must ignore maidoro even when present in whitelist")
	}
}

func TestIsFullscreenSnapshotNotificationStates(t *testing.T) {
	base := ForegroundSnapshot{
		Window:            WindowInfo{ProcessName: "game.exe", Title: "Game"},
		NotificationState: QUNSAcceptsNotifications,
	}
	for _, state := range []int32{QUNSBusy, QUNSRunningD3DFullScreen, QUNSPresentationMode} {
		snap := base
		snap.NotificationState = state
		if !IsFullscreenSnapshot(snap) {
			t.Fatalf("expected fullscreen for notification state %d", state)
		}
	}
	for _, state := range []int32{QUNSNotPresent, QUNSAcceptsNotifications, QUNSQuietTime, QUNSApp} {
		snap := base
		snap.NotificationState = state
		if IsFullscreenSnapshot(snap) {
			t.Fatalf("did not expect fullscreen for notification state %d", state)
		}
	}

	self := ForegroundSnapshot{
		Window:            WindowInfo{ProcessName: "maidoro.exe", Title: "Maidoro"},
		NotificationState: QUNSBusy,
	}
	if IsFullscreenSnapshot(self) {
		t.Fatalf("must ignore maidoro.exe even in QUNSBusy")
	}
}

func TestSessionLockedFalseOnUnlockedDesktop(t *testing.T) {
	if SessionLocked() {
		t.Fatal("expected current unlocked desktop not to report locked")
	}
}

func TestShouldSkipIdlePause(t *testing.T) {
	whitelist := []string{"wemeetapp.exe"}
	if !ShouldSkipIdlePause(ForegroundSnapshot{NotificationState: QUNSPresentationMode}, whitelist) {
		t.Fatal("presentation should skip idle pause")
	}
	if !ShouldSkipIdlePause(ForegroundSnapshot{
		Window:            WindowInfo{ProcessName: "wemeetapp.exe"},
		NotificationState: QUNSAcceptsNotifications,
	}, whitelist) {
		t.Fatal("meeting process should skip idle pause")
	}
	if ShouldSkipIdlePause(ForegroundSnapshot{
		Window:            WindowInfo{ProcessName: "code.exe"},
		NotificationState: QUNSAcceptsNotifications,
	}, whitelist) {
		t.Fatal("ordinary editor should not skip idle pause")
	}
}

func TestIsFullscreenSnapshotBounds(t *testing.T) {
	monitor := Rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
	cover := ForegroundSnapshot{
		Window:      WindowInfo{ProcessName: "vlc.exe", Title: "Movie"},
		HasBounds:   true,
		WindowRect:  Rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080},
		MonitorRect: monitor,
	}
	if !IsFullscreenSnapshot(cover) {
		t.Fatalf("window covering monitor should be fullscreen")
	}

	// Maximized over the work area (taskbar remaining) must not count as fullscreen.
	maximized := cover
	maximized.WindowRect = Rect{Left: 0, Top: 0, Right: 1920, Bottom: 1040}
	if IsFullscreenSnapshot(maximized) {
		t.Fatalf("maximized window shorter than monitor must not be fullscreen")
	}

	partial := cover
	partial.WindowRect = Rect{Left: 100, Top: 80, Right: 900, Bottom: 700}
	if IsFullscreenSnapshot(partial) {
		t.Fatalf("partial window must not be fullscreen")
	}

	desktop := cover
	desktop.IsDesktopOrShellWindow = true
	if IsFullscreenSnapshot(desktop) {
		t.Fatalf("desktop/shell window must not be fullscreen")
	}

	self := cover
	self.Window.ProcessName = "maidoro.exe"
	if IsFullscreenSnapshot(self) {
		t.Fatalf("maidoro.exe covering monitor must not be fullscreen")
	}

	zeroMonitor := cover
	zeroMonitor.MonitorRect = Rect{}
	if IsFullscreenSnapshot(zeroMonitor) {
		t.Fatalf("zero-sized monitor must not be fullscreen")
	}

	noBounds := cover
	noBounds.HasBounds = false
	if IsFullscreenSnapshot(noBounds) {
		t.Fatalf("missing bounds must not be fullscreen without QUNS")
	}
}

func TestEvaluateAutoHideCombinations(t *testing.T) {
	cfg := store.DefaultAutoHideSettings()
	meeting := ForegroundSnapshot{Window: WindowInfo{ProcessName: "wemeetapp.exe", Title: "Tencent Meeting"}}
	full := ForegroundSnapshot{
		Window:            WindowInfo{ProcessName: "game.exe", Title: "Game"},
		NotificationState: QUNSRunningD3DFullScreen,
	}
	work := ForegroundSnapshot{Window: WindowInfo{ProcessName: "code.exe", Title: "main.go"}}

	d := EvaluateAutoHide(meeting, cfg)
	if !d.Triggered || d.Reason != AutoHideReasonProcess || d.MatchedProcess != "wemeetapp.exe" || !d.ShouldHidePet || !d.ShouldMute {
		t.Fatalf("expected process auto-hide, got %+v", d)
	}

	d = EvaluateAutoHide(full, cfg)
	if !d.Triggered || d.Reason != AutoHideReasonFullscreen || !d.ShouldHidePet || !d.ShouldMute {
		t.Fatalf("expected fullscreen auto-hide, got %+v", d)
	}

	d = EvaluateAutoHide(work, cfg)
	if d.Triggered || d.Reason != "" {
		t.Fatalf("work window should be inactive, got %+v", d)
	}

	inactive := cfg
	inactive.HidePet = false
	inactive.MuteSound = false
	if d = EvaluateAutoHide(full, inactive); d.Triggered || d.ShouldHidePet || d.ShouldMute {
		t.Fatalf("both switches off must be fully inactive, got %+v", d)
	}

	muteOnly := cfg
	muteOnly.HidePet = false
	d = EvaluateAutoHide(full, muteOnly)
	if !d.Triggered || d.ShouldHidePet || !d.ShouldMute || d.Reason != AutoHideReasonFullscreen {
		t.Fatalf("mute-only fullscreen: %+v", d)
	}

	hideOnly := cfg
	hideOnly.MuteSound = false
	d = EvaluateAutoHide(meeting, hideOnly)
	if !d.Triggered || !d.ShouldHidePet || d.ShouldMute || d.Reason != AutoHideReasonProcess {
		t.Fatalf("hide-only meeting: %+v", d)
	}

	noDetect := cfg
	noDetect.DetectFullscreen = false
	if d = EvaluateAutoHide(full, noDetect); d.Triggered {
		t.Fatalf("DetectFullscreen=false must ignore QUNS fullscreen, got %+v", d)
	}
	if d = EvaluateAutoHide(meeting, noDetect); !d.Triggered || d.Reason != AutoHideReasonProcess {
		t.Fatalf("process whitelist must still apply when DetectFullscreen=false, got %+v", d)
	}

	// Process match takes priority over fullscreen.
	both := full
	both.Window.ProcessName = "obs64.exe"
	d = EvaluateAutoHide(both, cfg)
	if d.Reason != AutoHideReasonProcess || d.MatchedProcess != "obs64.exe" {
		t.Fatalf("expected process reason to win over fullscreen, got %+v", d)
	}
}
