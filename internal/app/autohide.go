package app

import "maidoro/internal/guard"

// VisibilityState keeps user hide and auto-hide orthogonal.
// Auto-hide never undoes an explicit user hide, and an explicit show during
// an active avoidance condition is respected until that condition ends.
type VisibilityState struct {
	userHidden         bool
	autoHidden         bool
	autoHideSuppressed bool // true when user explicitly requested Show while auto-hide is active
	autoMute           bool
	reason             guard.AutoHideReason
}

func (v *VisibilityState) EffectiveVisible() bool {
	return !v.userHidden && (!v.autoHidden || v.autoHideSuppressed)
}

func (v *VisibilityState) UserHidden() bool {
	return v.userHidden
}

func (v *VisibilityState) AutoHideActive() bool {
	return v.autoHidden && !v.autoHideSuppressed
}

func (v *VisibilityState) AutoMuteActive() bool {
	return v.autoMute
}

func (v *VisibilityState) Reason() guard.AutoHideReason {
	return v.reason
}

func (v *VisibilityState) SetUserHidden(hidden bool) (changed bool, effectiveVisible bool) {
	prev := v.EffectiveVisible()
	if hidden {
		v.userHidden = true
		v.autoHideSuppressed = false
	} else {
		v.userHidden = false
		if v.autoHidden {
			v.autoHideSuppressed = true
		}
	}
	effectiveVisible = v.EffectiveVisible()
	return prev != effectiveVisible, effectiveVisible
}

func (v *VisibilityState) ToggleUserVisibility() (changed bool, effectiveVisible bool) {
	if v.EffectiveVisible() {
		return v.SetUserHidden(true)
	}
	return v.SetUserHidden(false)
}

func (v *VisibilityState) ApplyDecision(d guard.AutoHideDecision) (visChanged bool, stateChanged bool, effectiveVisible bool) {
	prevVis := v.EffectiveVisible()
	prevActive := v.AutoHideActive()
	prevMute := v.AutoMuteActive()
	prevReason := v.reason

	v.autoHidden = d.ShouldHidePet
	v.autoMute = d.ShouldMute
	v.reason = d.Reason
	if !d.ShouldHidePet {
		v.autoHideSuppressed = false
	}

	effectiveVisible = v.EffectiveVisible()
	visChanged = prevVis != effectiveVisible
	stateChanged = visChanged ||
		prevActive != v.AutoHideActive() ||
		prevMute != v.AutoMuteActive() ||
		prevReason != v.reason
	return visChanged, stateChanged, effectiveVisible
}
