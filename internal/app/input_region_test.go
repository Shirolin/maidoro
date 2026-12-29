package app

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo"
	"maidoro/internal/guard"
	"maidoro/internal/store"
	"maidoro/internal/timer"
)

func newInputRegionTestController(t *testing.T) (*Controller, *AppRPC, *[][]InputRect) {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() { _ = st.Flush() })
	cfg := store.DefaultSettings()
	var applied [][]InputRect
	c := &Controller{
		store:       st,
		settings:    cfg,
		windowState: store.DefaultWindowState(),
		engine:      timer.New(timer.Options{}),
		applyInputRegionsFn: func(_ *mygo.Window, rects []InputRect) {
			cp := make([]InputRect, len(rects))
			copy(cp, rects)
			applied = append(applied, cp)
		},
	}
	return c, &AppRPC{c: c}, &applied
}

func TestSetInputRegionsCachesDuringClickThroughAndReappliesOnRestore(t *testing.T) {
	c, rpc, applied := newInputRegionTestController(t)

	initial := []InputRect{{X: 10, Y: 20, Width: 100, Height: 120}}
	rpc.SetInputRegions(initial)
	if len(*applied) != 1 || !reflect.DeepEqual((*applied)[0], initial) {
		t.Fatalf("expected immediate apply %v, got %v", initial, *applied)
	}

	// Enable click-through: subsequent region updates must be cached but not applied.
	c.toggleClickThrough()
	if !c.windowState.ClickThrough {
		t.Fatalf("expected click-through enabled")
	}

	updated := []InputRect{{X: 15, Y: 25, Width: 110, Height: 130}}
	rpc.SetInputRegions(updated)
	// Mutate caller slice to verify defensive copy.
	updated[0].X = 999
	if len(*applied) != 1 {
		t.Fatalf("expected no apply while click-through is active, got %d calls", len(*applied))
	}

	// Disable click-through: latest cached regions must be re-applied immediately.
	c.toggleClickThrough()
	want := []InputRect{{X: 15, Y: 25, Width: 110, Height: 130}}
	if len(*applied) != 2 || !reflect.DeepEqual((*applied)[1], want) {
		t.Fatalf("expected cached regions %v re-applied after click-through off, got %v", want, *applied)
	}
}

func TestSetInputRegionsCachesWhileHiddenAndReappliesOnVisibilityRestore(t *testing.T) {
	c, rpc, applied := newInputRegionTestController(t)

	// Start user-hidden and receive input regions before first show.
	c.mu.Lock()
	c.vis.SetUserHidden(true)
	c.mu.Unlock()

	hiddenRects := []InputRect{{X: 8, Y: 12, Width: 90, Height: 140}}
	rpc.SetInputRegions(hiddenRects)
	if len(*applied) != 0 {
		t.Fatalf("expected no apply while hidden, got %v", *applied)
	}

	c.showPetWindow()
	if len(*applied) != 1 || !reflect.DeepEqual((*applied)[0], hiddenRects) {
		t.Fatalf("expected cached regions %v re-applied on showPetWindow, got %v", hiddenRects, *applied)
	}

	// Auto-hide via fullscreen decision, receive updated regions, then exit auto-hide.
	c.applyAutoHideDecision(hideDecision())
	if c.vis.EffectiveVisible() {
		t.Fatalf("expected pet to be auto-hidden")
	}

	autoHiddenRects := []InputRect{{X: 20, Y: 30, Width: 95, Height: 145}}
	rpc.SetInputRegions(autoHiddenRects)
	if len(*applied) != 1 {
		t.Fatalf("expected no apply while auto-hidden, got %v", *applied)
	}

	c.applyAutoHideDecision(guard.AutoHideDecision{})
	if len(*applied) != 2 || !reflect.DeepEqual((*applied)[1], autoHiddenRects) {
		t.Fatalf("expected cached regions %v re-applied after auto-hide ends, got %v", autoHiddenRects, *applied)
	}
}

func TestDisableClickThroughAndShowReappliesCachedRegions(t *testing.T) {
	c, rpc, applied := newInputRegionTestController(t)

	c.mu.Lock()
	c.windowState.ClickThrough = true
	c.vis.SetUserHidden(true)
	c.mu.Unlock()

	rects := []InputRect{{X: 4, Y: 6, Width: 120, Height: 160}}
	rpc.SetInputRegions(rects)
	if len(*applied) != 0 {
		t.Fatalf("expected no apply while click-through and hidden, got %v", *applied)
	}

	c.DisableClickThroughAndShow()
	if len(*applied) != 1 || !reflect.DeepEqual((*applied)[0], rects) {
		t.Fatalf("expected cached regions %v re-applied by DisableClickThroughAndShow, got %v", rects, *applied)
	}
}

func TestEmptyOrZeroSizedRectsPreservePreviousCache(t *testing.T) {
	c, rpc, applied := newInputRegionTestController(t)

	valid := []InputRect{{X: 5, Y: 10, Width: 80, Height: 100}}
	rpc.SetInputRegions(valid)
	if len(*applied) != 1 {
		t.Fatalf("expected initial apply, got %v", *applied)
	}

	c.toggleClickThrough()
	rpc.SetInputRegions(nil)
	rpc.SetInputRegions([]InputRect{})
	rpc.SetInputRegions([]InputRect{{X: 0, Y: 0, Width: 0, Height: 0}})

	c.toggleClickThrough()
	if len(*applied) != 2 || !reflect.DeepEqual((*applied)[1], valid) {
		t.Fatalf("expected previous valid cache %v preserved across empty updates, got %v", valid, *applied)
	}
}

func TestRestoreVisibilityWhileClickThroughSkipsUntilClickThroughDisabled(t *testing.T) {
	c, rpc, applied := newInputRegionTestController(t)

	c.mu.Lock()
	c.windowState.ClickThrough = true
	c.vis.SetUserHidden(true)
	c.mu.Unlock()

	rects := []InputRect{{X: 12, Y: 18, Width: 100, Height: 110}}
	rpc.SetInputRegions(rects)

	// Showing the pet while click-through is still enabled must not apply input regions.
	c.showPetWindow()
	if len(*applied) != 0 {
		t.Fatalf("expected no apply when showing pet while click-through is enabled, got %v", *applied)
	}

	// Disabling click-through now restores the cached regions.
	c.toggleClickThrough()
	if len(*applied) != 1 || !reflect.DeepEqual((*applied)[0], rects) {
		t.Fatalf("expected cached regions %v applied once click-through disabled, got %v", rects, *applied)
	}
}

func TestReapplyPetInputRegionsHandlesNilWindow(t *testing.T) {
	c := &Controller{
		lastInputRegions: []InputRect{{X: 1, Y: 2, Width: 50, Height: 60}},
	}
	// Must not panic when petWin is nil and no test hook is installed.
	c.reapplyPetInputRegions()
}
