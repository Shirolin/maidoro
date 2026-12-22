package app

import (
	"bytes"
	"fmt"
	"image/png"
	"strings"
	"testing"
	"unicode/utf16"

	"maidoro/internal/i18n"
	"maidoro/internal/timer"
)

func TestRenderTrayProgressIconValidAndDistinct(t *testing.T) {
	type sample struct {
		name        string
		snap        timer.Snapshot
		taskbarDark bool
	}
	focus := func(progress float64) timer.Snapshot {
		return timer.Snapshot{State: timer.StateFocus, Phase: timer.PhaseFocus, Progress: progress}
	}
	samples := []sample{
		{name: "focus0-dark", snap: focus(0), taskbarDark: true},
		{name: "focus50-dark", snap: focus(0.5), taskbarDark: true},
		{name: "focus100-dark", snap: focus(1), taskbarDark: true},
		{name: "focus50-light", snap: focus(0.5), taskbarDark: false},
		{name: "shortBreak-dark", snap: timer.Snapshot{State: timer.StateShortBreak, Phase: timer.PhaseShortBreak, Progress: 0.5}, taskbarDark: true},
		{name: "longBreak-dark", snap: timer.Snapshot{State: timer.StateLongBreak, Phase: timer.PhaseLongBreak, Progress: 0.5}, taskbarDark: true},
		{name: "paused-dark", snap: timer.Snapshot{State: timer.StatePaused, Phase: timer.PhaseFocus, Progress: 0.5}, taskbarDark: true},
		{name: "overtime-dark", snap: timer.Snapshot{State: timer.StateFocus, Phase: timer.PhaseFocus, Progress: 1, Overtime: true, OvertimeSeconds: 12}, taskbarDark: true},
		{name: "overtime-light", snap: timer.Snapshot{State: timer.StateFocus, Phase: timer.PhaseFocus, Progress: 1, Overtime: true, OvertimeSeconds: 12}, taskbarDark: false},
		{name: "shortBreak-light", snap: timer.Snapshot{State: timer.StateShortBreak, Phase: timer.PhaseShortBreak, Progress: 0.5}, taskbarDark: false},
		{name: "paused-light", snap: timer.Snapshot{State: timer.StatePaused, Phase: timer.PhaseFocus, Progress: 0.5}, taskbarDark: false},
	}

	pngs := make(map[string][]byte, len(samples))
	for _, s := range samples {
		data, err := renderTrayProgressIcon(s.snap, s.taskbarDark)
		if err != nil {
			t.Fatalf("%s: render: %v", s.name, err)
		}
		if len(data) == 0 {
			t.Fatalf("%s: empty png", s.name)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: decode: %v", s.name, err)
		}
		b := img.Bounds()
		if b.Dx() != trayIconSize || b.Dy() != trayIconSize {
			t.Fatalf("%s: size %dx%d, want %dx%d", s.name, b.Dx(), b.Dy(), trayIconSize, trayIconSize)
		}
		pngs[s.name] = data
	}

	assertDistinct := func(a, b string) {
		t.Helper()
		if bytes.Equal(pngs[a], pngs[b]) {
			t.Fatalf("%s and %s produced identical png bytes", a, b)
		}
	}
	assertDistinct("focus0-dark", "focus50-dark")
	assertDistinct("focus50-dark", "focus100-dark")
	assertDistinct("focus0-dark", "focus100-dark")
	assertDistinct("focus50-dark", "shortBreak-dark")
	assertDistinct("focus50-dark", "paused-dark")
	assertDistinct("focus50-dark", "overtime-dark")
	assertDistinct("shortBreak-dark", "paused-dark")
	assertDistinct("paused-dark", "overtime-dark")
	assertDistinct("focus50-dark", "focus50-light")
	assertDistinct("overtime-dark", "overtime-light")
	assertDistinct("shortBreak-dark", "shortBreak-light")
	assertDistinct("paused-dark", "paused-light")
}

func TestTrayIconKeyThrottling(t *testing.T) {
	theme := "default"
	var ver int64 = 4
	base := timer.Snapshot{State: timer.StateFocus, Phase: timer.PhaseFocus, Progress: 0.21}
	sameBucket := timer.Snapshot{State: timer.StateFocus, Phase: timer.PhaseFocus, Progress: 0.24}
	nextBucket := timer.Snapshot{State: timer.StateFocus, Phase: timer.PhaseFocus, Progress: 0.25}

	k21 := trayIconKey(theme, ver, true, base)
	k24 := trayIconKey(theme, ver, true, sameBucket)
	if k21 != k24 {
		t.Fatalf("same 5%% bucket keys differ: %q vs %q", k21, k24)
	}
	k25 := trayIconKey(theme, ver, true, nextBucket)
	if k21 == k25 {
		t.Fatalf("crossing 5%% boundary kept key %q", k21)
	}

	over10 := timer.Snapshot{State: timer.StateFocus, Phase: timer.PhaseFocus, Overtime: true, OvertimeSeconds: 10, Progress: 1}
	over60 := timer.Snapshot{State: timer.StateFocus, Phase: timer.PhaseFocus, Overtime: true, OvertimeSeconds: 60, Progress: 1}
	if trayIconKey(theme, ver, true, over10) != trayIconKey(theme, ver, true, over60) {
		t.Fatal("overtime key should ignore per-second changes")
	}

	idle := trayIconKey(theme, ver, true, timer.Snapshot{State: timer.StateIdle, Progress: 0.4})
	wantIdle := fmt.Sprintf("static:%s:%d:idle", theme, ver)
	if idle != wantIdle {
		t.Fatalf("idle key = %q, want %q", idle, wantIdle)
	}
	if idle == k21 {
		t.Fatal("stopping to idle should switch away from dynamic key")
	}

	dark := trayIconKey(theme, ver, true, base)
	light := trayIconKey(theme, ver, false, base)
	if dark == light {
		t.Fatal("taskbar dark/light should change dynamic key")
	}
}

func TestFormatTrayTooltipLocalesAndStates(t *testing.T) {
	locales := []string{i18n.En, i18n.ZhCN, i18n.ZhTW, i18n.Ja, i18n.Ko}
	for _, loc := range locales {
		idle := formatTrayTooltip(loc, timer.Snapshot{State: timer.StateIdle})
		if idle != i18n.T(loc, "tray.tooltip.idle") {
			t.Errorf("%s idle tooltip = %q, want %q", loc, idle, i18n.T(loc, "tray.tooltip.idle"))
		}
		idleTag := formatTrayTooltip(loc, timer.Snapshot{State: timer.StateIdle, ActiveTag: "deep"})
		if !strings.Contains(idleTag, i18n.T(loc, "tray.tooltip.idle")) || !strings.Contains(idleTag, "#deep") {
			t.Errorf("%s idle+tag tooltip = %q", loc, idleTag)
		}

		focus := formatTrayTooltip(loc, timer.Snapshot{
			State:            timer.StateFocus,
			Phase:            timer.PhaseFocus,
			RemainingSeconds: 125,
			ActiveTag:        "deep",
		})
		wantFocus := fmt.Sprintf("Maidoro · %s 02:05 · #deep", i18n.T(loc, "tray.status.focus"))
		if focus != wantFocus {
			t.Errorf("%s focus tooltip = %q, want %q", loc, focus, wantFocus)
		}

		flow := formatTrayTooltip(loc, timer.Snapshot{
			State:          timer.StateFocus,
			Phase:          timer.PhaseFocus,
			Mode:           timer.ModeStopwatch,
			ElapsedSeconds: 75,
			ActiveTag:      "flow",
		})
		wantFlow := fmt.Sprintf("Maidoro · %s 01:15 · #flow", i18n.T(loc, "tray.status.flow"))
		if flow != wantFlow {
			t.Errorf("%s flow tooltip = %q, want %q", loc, flow, wantFlow)
		}

		shortBreak := formatTrayTooltip(loc, timer.Snapshot{
			State:            timer.StateShortBreak,
			Phase:            timer.PhaseShortBreak,
			RemainingSeconds: 90,
			ActiveTag:        "ignored",
		})
		wantShort := fmt.Sprintf("Maidoro · %s 01:30", i18n.T(loc, "tray.status.shortBreak"))
		if shortBreak != wantShort {
			t.Errorf("%s shortBreak tooltip = %q, want %q", loc, shortBreak, wantShort)
		}

		longBreak := formatTrayTooltip(loc, timer.Snapshot{
			State:            timer.StateLongBreak,
			Phase:            timer.PhaseLongBreak,
			RemainingSeconds: 300,
		})
		wantLong := fmt.Sprintf("Maidoro · %s 05:00", i18n.T(loc, "tray.status.longBreak"))
		if longBreak != wantLong {
			t.Errorf("%s longBreak tooltip = %q, want %q", loc, longBreak, wantLong)
		}

		paused := formatTrayTooltip(loc, timer.Snapshot{
			State:            timer.StatePaused,
			Phase:            timer.PhaseFocus,
			RemainingSeconds: 61,
			ActiveTag:        "deep",
		})
		wantPaused := fmt.Sprintf("Maidoro · %s 01:01 · #deep", i18n.T(loc, "tray.status.paused"))
		if paused != wantPaused {
			t.Errorf("%s paused tooltip = %q, want %q", loc, paused, wantPaused)
		}

		overtime := formatTrayTooltip(loc, timer.Snapshot{
			State:           timer.StateFocus,
			Phase:           timer.PhaseFocus,
			Overtime:        true,
			OvertimeSeconds: 10,
			ActiveTag:       "deep",
		})
		wantOver := fmt.Sprintf("Maidoro · %s +00:10 · #deep", i18n.T(loc, "tray.status.overtime"))
		if overtime != wantOver {
			t.Errorf("%s overtime tooltip = %q, want %q", loc, overtime, wantOver)
		}

		longTag := strings.Repeat("标签🔥", 80)
		longTip := formatTrayTooltip(loc, timer.Snapshot{
			State:            timer.StateFocus,
			Phase:            timer.PhaseFocus,
			RemainingSeconds: 9,
			ActiveTag:        longTag,
		})
		if n := len(utf16.Encode([]rune(longTip))); n > trayTooltipMaxUTF16 {
			t.Errorf("%s long-tag tooltip utf16 len %d > %d (%q)", loc, n, trayTooltipMaxUTF16, longTip)
		}
		if !strings.Contains(longTip, "Maidoro") {
			t.Errorf("%s truncated tooltip lost prefix: %q", loc, longTip)
		}
	}
}
