package app

import (
	"testing"

	"github.com/egoist/mygo"
	"maidoro/internal/store"
	"maidoro/internal/timer"
)

func TestBreakGuideWindowBoundsCard(t *testing.T) {
	primary := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}
	got := BreakGuideWindowBounds(primary, store.BreakGuideModeCard)
	if got.Width != 380 || got.Height != 368 {
		t.Fatalf("card size: got %dx%d, want 380x368", got.Width, got.Height)
	}
	wantX := (1920 - 380) / 2
	wantY := 1040 - 368 - 28
	if got.X != wantX || got.Y != wantY {
		t.Fatalf("card pos: got (%d,%d), want (%d,%d)", got.X, got.Y, wantX, wantY)
	}
}

func TestBreakGuideWindowBoundsMask(t *testing.T) {
	primary := mygo.Rectangle{X: 100, Y: 40, Width: 1920, Height: 1040}
	got := BreakGuideWindowBounds(primary, store.BreakGuideModeMask)
	wantH := 1040 / 2
	if wantH < 380 {
		wantH = 380
	}
	if got.Width != 1920 || got.Height != wantH {
		t.Fatalf("mask size: got %dx%d, want 1920x%d", got.Width, got.Height, wantH)
	}
	if got.X != 100 || got.Y != 40+1040-wantH {
		t.Fatalf("mask pos: got (%d,%d), want (%d,%d)", got.X, got.Y, 100, 40+1040-wantH)
	}
}

func TestBreakGuideWindowBoundsSmallScreen(t *testing.T) {
	primary := mygo.Rectangle{X: 0, Y: 0, Width: 300, Height: 200}

	card := BreakGuideWindowBounds(primary, store.BreakGuideModeCard)
	if card.Width != 300 || card.Height != 200 {
		t.Fatalf("small card size: got %dx%d, want 300x200", card.Width, card.Height)
	}
	if card.X != 0 || card.Y != 0 {
		t.Fatalf("small card should clamp inside work area, got (%d,%d)", card.X, card.Y)
	}

	mask := BreakGuideWindowBounds(primary, store.BreakGuideModeMask)
	if mask.Width != 300 || mask.Height != 200 {
		t.Fatalf("small mask size: got %dx%d, want 300x200", mask.Width, mask.Height)
	}
	if mask.X != 0 || mask.Y != 0 {
		t.Fatalf("small mask pos: got (%d,%d), want (0,0)", mask.X, mask.Y)
	}
}

func TestBreakGuideWindowBoundsUnknownModeUsesCard(t *testing.T) {
	primary := mygo.Rectangle{X: 0, Y: 0, Width: 1280, Height: 720}
	got := BreakGuideWindowBounds(primary, store.BreakGuideModeOff)
	card := BreakGuideWindowBounds(primary, store.BreakGuideModeCard)
	if got != card {
		t.Fatalf("off/unknown mode should use card geometry: got %+v want %+v", got, card)
	}
}

func TestClampBreakGuideSnoozeSeconds(t *testing.T) {
	cases := []struct {
		in, want int
	}{
		{0, 120},
		{-3, 120},
		{5, 10},
		{10, 10},
		{120, 120},
		{600, 600},
		{999, 600},
	}
	for _, tc := range cases {
		if got := clampBreakGuideSnoozeSeconds(tc.in); got != tc.want {
			t.Errorf("clampBreakGuideSnoozeSeconds(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestShouldResumeBreakGuide(t *testing.T) {
	const gen uint64 = 7
	ok := shouldResumeBreakGuide(gen, gen, timer.StateShortBreak, store.BreakGuideModeCard, false)
	if !ok {
		t.Fatal("expected resume during short break in card mode")
	}
	ok = shouldResumeBreakGuide(gen, gen, timer.StateLongBreak, store.BreakGuideModeMask, false)
	if !ok {
		t.Fatal("expected resume during long break in mask mode")
	}

	if shouldResumeBreakGuide(gen, gen+1, timer.StateShortBreak, store.BreakGuideModeCard, false) {
		t.Fatal("stale generation must not resume")
	}
	if shouldResumeBreakGuide(gen, gen, timer.StateFocus, store.BreakGuideModeCard, false) {
		t.Fatal("focus must not resume break guide")
	}
	if shouldResumeBreakGuide(gen, gen, timer.StateIdle, store.BreakGuideModeCard, false) {
		t.Fatal("idle must not resume break guide")
	}
	if shouldResumeBreakGuide(gen, gen, timer.StateShortBreak, store.BreakGuideModeOff, false) {
		t.Fatal("mode off must not resume")
	}
	if shouldResumeBreakGuide(gen, gen, timer.StateShortBreak, store.BreakGuideModeCard, true) {
		t.Fatal("auto-hide must not resume")
	}
}
