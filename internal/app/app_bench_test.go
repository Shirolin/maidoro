package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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
	b.Cleanup(func() { _ = st.Flush() })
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

func setupOnRecordBenchController(b *testing.B, numRecords int, now time.Time) *Controller {
	b.Helper()
	dir := b.TempDir()
	notesDir := b.TempDir()

	recs := make([]store.Record, numRecords)
	for i := 0; i < numRecords; i++ {
		ended := now.Add(-time.Duration(i*37+60) * time.Minute)
		recs[i] = store.Record{
			ID:             fmt.Sprintf("seed-%d", i+1),
			StartedAt:      ended.Add(-25 * time.Minute),
			EndedAt:        ended,
			Phase:          store.PhaseFocus,
			PlannedSeconds: 1500,
			ActualSeconds:  1500,
			Completed:      true,
			Mode:           store.TimerModeCountdown,
			Tag:            "工作",
		}
	}
	raw, err := json.Marshal(recs)
	if err != nil {
		b.Fatalf("marshal seed records: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "records.json"), raw, 0o644); err != nil {
		b.Fatalf("write seed records: %v", err)
	}

	st, err := store.New(dir)
	if err != nil {
		b.Fatalf("store.New: %v", err)
	}
	b.Cleanup(func() { _ = st.Flush() })
	cfg := store.DefaultSettings()
	cfg.Language = "en"
	cfg.NoteSync = store.NoteSyncSettings{
		Enabled:          true,
		Dir:              notesDir,
		FilenameTemplate: "YYYY-MM-DD.md",
	}
	if err := st.SyncAchievementsOnStartup(now); err != nil {
		b.Fatalf("SyncAchievementsOnStartup: %v", err)
	}
	task, _, err := st.AddTask(store.TaskInput{Title: "Benchmark task", EstimatedPomodoros: 10, Tag: "coding"}, now)
	if err != nil {
		b.Fatalf("AddTask: %v", err)
	}
	if _, err := st.SelectActiveTask(task.ID); err != nil {
		b.Fatalf("SelectActiveTask: %v", err)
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

func benchmarkOnRecordFocusCompletion(b *testing.B, numRecords int) {
	now := time.Now()
	c := setupOnRecordBenchController(b, numRecords, now)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ended := now.Add(time.Duration(i+1) * time.Second)
		c.onRecord(store.Record{
			ID:             fmt.Sprintf("complete-%d", i+1),
			StartedAt:      ended.Add(-25 * time.Minute),
			EndedAt:        ended,
			Phase:          store.PhaseFocus,
			PlannedSeconds: 1500,
			ActualSeconds:  1500,
			Completed:      true,
			Mode:           store.TimerModeCountdown,
			Tag:            "coding",
		})
	}
	b.StopTimer()
	c.flushDailyNoteSync()
	if err := c.store.Flush(); err != nil {
		b.Fatalf("Flush: %v", err)
	}
}

func BenchmarkOnRecordFocusCompletion_1000Records(b *testing.B) {
	benchmarkOnRecordFocusCompletion(b, 1000)
}

func BenchmarkOnRecordFocusCompletion_5000Records(b *testing.B) {
	benchmarkOnRecordFocusCompletion(b, 5000)
}
