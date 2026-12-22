package app

import (
	"testing"

	"maidoro/internal/guard"
	"maidoro/internal/store"
)

func hideDecision() guard.AutoHideDecision {
	return guard.AutoHideDecision{
		Triggered:     true,
		ShouldHidePet: true,
		ShouldMute:    true,
		Reason:        guard.AutoHideReasonFullscreen,
	}
}

func processDecision() guard.AutoHideDecision {
	return guard.AutoHideDecision{
		Triggered:      true,
		ShouldHidePet:  true,
		ShouldMute:     true,
		Reason:         guard.AutoHideReasonProcess,
		MatchedProcess: "wemeetapp.exe",
	}
}

func muteOnlyDecision() guard.AutoHideDecision {
	return guard.AutoHideDecision{
		Triggered:     true,
		ShouldHidePet: false,
		ShouldMute:    true,
		Reason:        guard.AutoHideReasonFullscreen,
	}
}

func TestVisibilityNormalFullscreenCycle(t *testing.T) {
	var v VisibilityState
	if !v.EffectiveVisible() || v.AutoHideActive() || v.AutoMuteActive() {
		t.Fatalf("fresh state should be visible and inactive")
	}

	visChanged, stateChanged, visible := v.ApplyDecision(hideDecision())
	if !visChanged || !stateChanged || visible {
		t.Fatalf("enter fullscreen: visChanged=%v stateChanged=%v visible=%v", visChanged, stateChanged, visible)
	}
	if !v.AutoHideActive() || !v.AutoMuteActive() || v.Reason() != guard.AutoHideReasonFullscreen {
		t.Fatalf("expected auto-hide+mute, got active=%v mute=%v reason=%q", v.AutoHideActive(), v.AutoMuteActive(), v.Reason())
	}

	visChanged, stateChanged, visible = v.ApplyDecision(guard.AutoHideDecision{})
	if !visChanged || !stateChanged || !visible {
		t.Fatalf("exit fullscreen: visChanged=%v stateChanged=%v visible=%v", visChanged, stateChanged, visible)
	}
	if v.AutoHideActive() || v.AutoMuteActive() || v.Reason() != "" {
		t.Fatalf("expected restored idle state, got %+v", v)
	}
}

func TestVisibilityUserHiddenStaysHiddenAcrossFullscreen(t *testing.T) {
	var v VisibilityState
	v.SetUserHidden(true)
	if v.EffectiveVisible() || !v.UserHidden() {
		t.Fatalf("expected user-hidden")
	}

	_, _, visible := v.ApplyDecision(hideDecision())
	if visible {
		t.Fatalf("user-hidden pet must stay hidden while fullscreen")
	}

	_, _, visible = v.ApplyDecision(guard.AutoHideDecision{})
	if visible || !v.UserHidden() {
		t.Fatalf("exiting fullscreen must not pop a user-hidden pet back up")
	}
}

func TestVisibilityExplicitShowDuringAutoHideThenReenters(t *testing.T) {
	var v VisibilityState
	v.ApplyDecision(hideDecision())
	if v.EffectiveVisible() {
		t.Fatalf("expected auto-hidden")
	}

	changed, visible := v.SetUserHidden(false)
	if !changed || !visible {
		t.Fatalf("explicit show during fullscreen should reveal pet, changed=%v visible=%v", changed, visible)
	}
	if v.AutoHideActive() {
		t.Fatalf("suppressed auto-hide should not report as active")
	}
	if !v.AutoMuteActive() {
		t.Fatalf("mute should remain active during suppressed auto-hide")
	}

	_, _, visible = v.ApplyDecision(guard.AutoHideDecision{})
	if !visible {
		t.Fatalf("after fullscreen ends, explicit show should keep pet visible")
	}
	if v.autoHideSuppressed {
		t.Fatalf("suppression must clear when auto-hide condition ends")
	}

	_, _, visible = v.ApplyDecision(hideDecision())
	if visible || !v.AutoHideActive() {
		t.Fatalf("next fullscreen session must auto-hide again, visible=%v active=%v", visible, v.AutoHideActive())
	}
}

func TestVisibilityExplicitShowThenManualHideStaysHidden(t *testing.T) {
	var v VisibilityState
	v.ApplyDecision(hideDecision())
	v.SetUserHidden(false) // show during fullscreen
	if !v.EffectiveVisible() {
		t.Fatalf("expected visible after explicit show")
	}

	changed, visible := v.SetUserHidden(true)
	if !changed || visible {
		t.Fatalf("manual hide after explicit show should hide, changed=%v visible=%v", changed, visible)
	}

	_, _, visible = v.ApplyDecision(guard.AutoHideDecision{})
	if visible || !v.UserHidden() {
		t.Fatalf("must stay hidden after fullscreen ends, visible=%v userHidden=%v", visible, v.UserHidden())
	}
}

func TestVisibilityMuteOnlyDoesNotHidePet(t *testing.T) {
	var v VisibilityState
	_, _, visible := v.ApplyDecision(muteOnlyDecision())
	if !visible {
		t.Fatalf("HidePet=false must keep pet visible")
	}
	if v.AutoHideActive() {
		t.Fatalf("AutoHideActive must be false when ShouldHidePet=false")
	}
	if !v.AutoMuteActive() || v.Reason() != guard.AutoHideReasonFullscreen {
		t.Fatalf("expected mute-only active, mute=%v reason=%q", v.AutoMuteActive(), v.Reason())
	}
}

func TestVisibilityDisablingHidePetRestoresUnlessUserHidden(t *testing.T) {
	var v VisibilityState
	v.ApplyDecision(hideDecision())
	if v.EffectiveVisible() {
		t.Fatalf("expected auto-hidden")
	}

	visChanged, _, visible := v.ApplyDecision(muteOnlyDecision())
	if !visChanged || !visible {
		t.Fatalf("turning HidePet off must restore pet, visChanged=%v visible=%v", visChanged, visible)
	}
	if v.AutoHideActive() || !v.AutoMuteActive() {
		t.Fatalf("expected mute-only after HidePet disabled")
	}

	var hidden VisibilityState
	hidden.SetUserHidden(true)
	hidden.ApplyDecision(hideDecision())
	_, _, visible = hidden.ApplyDecision(guard.AutoHideDecision{})
	if visible {
		t.Fatalf("disabling auto-hide must not restore a user-hidden pet")
	}
}

func TestVisibilityToggleUserVisibility(t *testing.T) {
	var v VisibilityState
	changed, visible := v.ToggleUserVisibility()
	if !changed || visible {
		t.Fatalf("toggle from visible should hide, changed=%v visible=%v", changed, visible)
	}
	changed, visible = v.ToggleUserVisibility()
	if !changed || !visible {
		t.Fatalf("toggle from hidden should show, changed=%v visible=%v", changed, visible)
	}

	v.ApplyDecision(processDecision())
	if v.EffectiveVisible() {
		t.Fatalf("expected auto-hidden by process")
	}
	changed, visible = v.ToggleUserVisibility()
	if !changed || !visible {
		t.Fatalf("toggle while auto-hidden should explicitly show")
	}
}

func TestEvaluateThenApplyMatchesStoreFlags(t *testing.T) {
	cfg := store.DefaultAutoHideSettings()
	cfg.HidePet = false
	cfg.MuteSound = true
	snap := guard.ForegroundSnapshot{
		Window:            guard.WindowInfo{ProcessName: "game.exe"},
		NotificationState: guard.QUNSPresentationMode,
	}
	d := guard.EvaluateAutoHide(snap, cfg)
	var v VisibilityState
	_, _, visible := v.ApplyDecision(d)
	if !visible || v.AutoHideActive() || !v.AutoMuteActive() {
		t.Fatalf("store HidePet=false MuteSound=true: visible=%v hide=%v mute=%v", visible, v.AutoHideActive(), v.AutoMuteActive())
	}
}
