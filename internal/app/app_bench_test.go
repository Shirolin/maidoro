package app

import (
	"encoding/json"
	"testing"
	"time"

	"maidoro/internal/assets"
	"maidoro/internal/guard"
	"maidoro/internal/store"
	"maidoro/internal/theme"
	"maidoro/internal/timer"
)

func setupBenchController(b *testing.B, numRecords int) *Controller {
	b.Helper()
	dir := b.TempDir()
	st, err := store.New(dir)
	if err != nil {
		b.Fatalf("store.New: %v", err)
	}
	cfg := store.DefaultSettings()
	now := time.Now()
	for i := 0; i < numRecords; i++ {
		ended := now.Add(-time.Duration(i*37) * time.Minute)
		if err := st.AppendRecord(store.Record{
			ID:             "rec-" + string(rune('a'+(i%26))),
			StartedAt:      ended.Add(-25 * time.Minute),
			EndedAt:        ended,
			Phase:          store.PhaseFocus,
			PlannedSeconds: 1500,
			ActualSeconds:  1500,
			Completed:      true,
			Mode:           store.TimerModeCountdown,
			Tag:            "工作",
		}); err != nil {
			b.Fatalf("AppendRecord: %v", err)
		}
	}

	tm := theme.NewManager(theme.Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
		EmbeddedFS:      assets.DefaultThemeFS,
	})
	eng := timer.New(timer.Options{Settings: cfg})
	eng.Start()

	return &Controller{
		store:       st,
		themeMgr:    tm,
		engine:      eng,
		guardEval:   guard.NewEvaluator(),
		settings:    cfg,
		windowState: store.DefaultWindowState(),
		isDarkFn:    func() bool { return false },
	}
}

func BenchmarkBuildPayloadAndMarshal_Full(b *testing.B) {
	c := setupBenchController(b, 200)
	// Warm store stats cache so we measure steady-state per-second tick cost.
	_ = c.buildPayload(nil, nil)

	var lastSize int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := c.buildPayload(nil, nil)
		raw, err := json.Marshal(p)
		if err != nil {
			b.Fatalf("marshal: %v", err)
		}
		lastSize = len(raw)
	}
	b.ReportMetric(float64(lastSize), "payload_B")
}

func BenchmarkTickDeltaAndMarshal(b *testing.B) {
	c := setupBenchController(b, 200)
	_ = c.buildPayload(nil, nil)

	var lastSize int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		snap := c.engine.Snapshot()
		raw, err := json.Marshal(snap)
		if err != nil {
			b.Fatalf("marshal: %v", err)
		}
		lastSize = len(raw)
	}
	b.ReportMetric(float64(lastSize), "payload_B")
}

func BenchmarkRenderTrayProgressIcon_Steady(b *testing.B) {
	snap := timer.Snapshot{
		State:    timer.StateFocus,
		Phase:    timer.PhaseFocus,
		Progress: 0.42,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := renderTrayProgressIcon(snap, true); err != nil {
			b.Fatalf("renderTrayProgressIcon: %v", err)
		}
	}
}

func BenchmarkRenderTrayProgressIcon_AllSteps(b *testing.B) {
	snaps := make([]timer.Snapshot, 0, 21)
	for step := 0; step <= 20; step++ {
		snaps = append(snaps, timer.Snapshot{
			State:    timer.StateFocus,
			Phase:    timer.PhaseFocus,
			Progress: float64(step) / 20.0,
		})
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		snap := snaps[i%len(snaps)]
		if _, err := renderTrayProgressIcon(snap, true); err != nil {
			b.Fatalf("renderTrayProgressIcon: %v", err)
		}
	}
}

func BenchmarkRenderTrayProgressIcon_Cold(b *testing.B) {
	key := trayIconCacheKey{
		accent:      trayColorFocus,
		taskbarDark: true,
		paused:      false,
		step:        8,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := renderTrayProgressIconUncached(key); err != nil {
			b.Fatalf("renderTrayProgressIconUncached: %v", err)
		}
	}
}
