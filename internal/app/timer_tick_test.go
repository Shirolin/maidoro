package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"maidoro/internal/store"
	"maidoro/internal/timer"
)

func TestTimerTickEmitsOnlyToPetAndBreakGuideWindows(t *testing.T) {
	petWin := &mygo.Window{}
	settingsWin := &mygo.Window{}
	noteFlyout := &mygo.Window{}
	taskFlyout := &mygo.Window{}
	breakGuideWin := &mygo.Window{}

	var emittedWins []*mygo.Window
	var emittedSnaps []timer.Snapshot

	c := &Controller{
		settings:      store.DefaultSettings(),
		petWin:        petWin,
		settingsWin:   settingsWin,
		noteFlyout:    noteFlyout,
		taskFlyout:    taskFlyout,
		breakGuideWin: breakGuideWin,
		emitTimerTickFn: func(win *mygo.Window, snap timer.Snapshot) error {
			emittedWins = append(emittedWins, win)
			emittedSnaps = append(emittedSnaps, snap)
			return nil
		},
	}
	c.lastBroadcastDay.Store(int32(time.Now().YearDay()))

	snap := timer.Snapshot{
		State:            timer.StateFocus,
		Phase:            timer.PhaseFocus,
		RemainingSeconds: 1499,
		TotalSeconds:     1500,
		ElapsedSeconds:   1,
	}

	c.onTimerEvent(timer.Event{
		Type:     timer.EventTick,
		Phase:    timer.PhaseFocus,
		Snapshot: snap,
	})

	if len(emittedWins) != 2 {
		t.Fatalf("expected 2 targeted tick emits, got %d", len(emittedWins))
	}
	if emittedWins[0] != petWin {
		t.Fatalf("expected first emit target to be petWin, got %p", emittedWins[0])
	}
	if emittedWins[1] != breakGuideWin {
		t.Fatalf("expected second emit target to be breakGuideWin, got %p", emittedWins[1])
	}
	for i, w := range emittedWins {
		if w == settingsWin || w == noteFlyout || w == taskFlyout {
			t.Fatalf("emit %d unexpectedly targeted non-clock window %p", i, w)
		}
		if emittedSnaps[i].RemainingSeconds != snap.RemainingSeconds {
			t.Fatalf("emit %d snapshot remaining=%d, want %d", i, emittedSnaps[i].RemainingSeconds, snap.RemainingSeconds)
		}
	}
}

func TestTimerTickSkipsNilWindowsSafely(t *testing.T) {
	petWin := &mygo.Window{}
	var emittedWins []*mygo.Window

	c := &Controller{
		settings:      store.DefaultSettings(),
		petWin:        petWin,
		settingsWin:   &mygo.Window{},
		noteFlyout:    &mygo.Window{},
		taskFlyout:    &mygo.Window{},
		breakGuideWin: nil,
		emitTimerTickFn: func(win *mygo.Window, _ timer.Snapshot) error {
			emittedWins = append(emittedWins, win)
			return nil
		},
	}
	c.lastBroadcastDay.Store(int32(time.Now().YearDay()))

	c.onTimerEvent(timer.Event{
		Type:  timer.EventTick,
		Phase: timer.PhaseFocus,
		Snapshot: timer.Snapshot{
			State:            timer.StateFocus,
			Phase:            timer.PhaseFocus,
			RemainingSeconds: 1200,
			TotalSeconds:     1500,
		},
	})

	if len(emittedWins) != 1 || emittedWins[0] != petWin {
		t.Fatalf("expected only petWin to receive tick when breakGuideWin is nil, got %d emits", len(emittedWins))
	}

	// Both nil should be a safe no-op.
	emittedWins = nil
	c.petWin = nil
	c.onTimerEvent(timer.Event{
		Type:  timer.EventTick,
		Phase: timer.PhaseFocus,
		Snapshot: timer.Snapshot{
			State:            timer.StateFocus,
			Phase:            timer.PhaseFocus,
			RemainingSeconds: 1199,
			TotalSeconds:     1500,
		},
	})
	if len(emittedWins) != 0 {
		t.Fatalf("expected 0 emits when petWin and breakGuideWin are nil, got %d", len(emittedWins))
	}
}
