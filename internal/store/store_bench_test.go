package store

import (
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func generateBenchmarkRecords(n int, now time.Time) []Record {
	tags := []string{"工作", "学习", "编码", "阅读", ""}
	notes := []string{"完成核心模块重构", "阅读论文笔记", "", "修复边界条件", ""}
	recs := make([]Record, n)
	for i := 0; i < n; i++ {
		// Spread records across ~365 days
		dayOffset := -(i * 365) / n
		endedAt := now.AddDate(0, 0, dayOffset).Add(-time.Duration(i%480) * time.Minute)
		phase := PhaseFocus
		actual := 1500
		completed := true
		if i%5 == 0 {
			phase = PhaseShortBreak
			actual = 300
		} else if i%11 == 0 {
			actual = 420
			completed = false
		}
		recs[i] = Record{
			ID:             fmt.Sprintf("bench-%d", i+1),
			StartedAt:      endedAt.Add(-time.Duration(actual) * time.Second),
			EndedAt:        endedAt,
			Phase:          phase,
			PlannedSeconds: actual,
			ActualSeconds:  actual,
			Completed:      completed,
			Mode:           TimerModeCountdown,
			Tag:            tags[i%len(tags)],
			Note:           notes[i%len(notes)],
		}
	}
	return recs
}

func setupBenchStore(b *testing.B, n int, now time.Time) (*Store, []Record) {
	b.Helper()
	dir := b.TempDir()
	st, err := New(dir)
	if err != nil {
		b.Fatalf("New: %v", err)
	}
	recs := generateBenchmarkRecords(n, now)
	if err := writeJSONAtomic(filepath.Join(dir, recordsFileName), recs); err != nil {
		b.Fatalf("seed records: %v", err)
	}
	return st, recs
}

func BenchmarkStoreStats_1000Records(b *testing.B) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 20, 22, 0, 0, 0, loc)
	st, _ := setupBenchStore(b, 1000, now)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.Stats(now, 30); err != nil {
			b.Fatalf("Stats: %v", err)
		}
	}
}

func BenchmarkStoreStats_5000Records(b *testing.B) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 20, 22, 0, 0, 0, loc)
	st, _ := setupBenchStore(b, 5000, now)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.Stats(now, 30); err != nil {
			b.Fatalf("Stats: %v", err)
		}
	}
}

func BenchmarkStoreStatsReadOnly_5000Records(b *testing.B) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 20, 22, 0, 0, 0, loc)
	st, _ := setupBenchStore(b, 5000, now)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.StatsReadOnly(now, 30); err != nil {
			b.Fatalf("StatsReadOnly: %v", err)
		}
	}
}

func BenchmarkStoreBondSummary_1000Records(b *testing.B) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 20, 22, 0, 0, 0, loc)
	st, _ := setupBenchStore(b, 1000, now)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.BondSummary(now); err != nil {
			b.Fatalf("BondSummary: %v", err)
		}
	}
}

func BenchmarkStoreWeeklyReport_1000Records(b *testing.B) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 20, 22, 0, 0, 0, loc)
	st, _ := setupBenchStore(b, 1000, now)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.WeeklyReport(now, 0); err != nil {
			b.Fatalf("WeeklyReport: %v", err)
		}
	}
}

func BenchmarkPureSummarizeDays_5000Records(b *testing.B) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 20, 22, 0, 0, 0, loc)
	recs := generateBenchmarkRecords(5000, now)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = SummarizeDays(recs, now, 91)
	}
}

func BenchmarkPureSummarizeBond_5000Records(b *testing.B) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 20, 22, 0, 0, 0, loc)
	recs := generateBenchmarkRecords(5000, now)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = SummarizeBond(recs, now)
	}
}

func BenchmarkPureBuildWeeklyReport_5000Records(b *testing.B) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 20, 22, 0, 0, 0, loc)
	recs := generateBenchmarkRecords(5000, now)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = BuildWeeklyReport(recs, now, 0)
	}
}

func BenchmarkPureSummarizeAchievements_5000Records(b *testing.B) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 20, 22, 0, 0, 0, loc)
	recs := generateBenchmarkRecords(5000, now)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = SummarizeAchievements(recs, now)
	}
}

func BenchmarkPureBuildFocusRhythm_5000Records(b *testing.B) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 20, 22, 0, 0, 0, loc)
	recs := generateBenchmarkRecords(5000, now)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = BuildFocusRhythm(recs, now, RhythmRangeAll, "")
	}
}

func benchmarkAppendRecordWithConcurrentStats(b *testing.B, n int) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 20, 22, 0, 0, 0, loc)
	st, _ := setupBenchStore(b, n, now)
	if _, err := st.Stats(now, 30); err != nil {
		b.Fatalf("warm Stats: %v", err)
	}

	stop := make(chan struct{})
	var readCount atomic.Int64
	var readTotalNs atomic.Int64
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			t0 := time.Now()
			if _, err := st.Stats(now, 30); err != nil {
				return
			}
			readTotalNs.Add(time.Since(t0).Nanoseconds())
			readCount.Add(1)
		}
	}()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ended := now.Add(time.Duration(i+1) * time.Second)
		if err := st.AppendRecord(Record{
			ID:             fmt.Sprintf("append-bench-%d", i+1),
			StartedAt:      ended.Add(-25 * time.Minute),
			EndedAt:        ended,
			Phase:          PhaseFocus,
			PlannedSeconds: 1500,
			ActualSeconds:  1500,
			Completed:      true,
			Mode:           TimerModeCountdown,
			Tag:            "工作",
		}); err != nil {
			b.Fatalf("AppendRecord: %v", err)
		}
	}
	b.StopTimer()
	close(stop)
	wg.Wait()
	if err := st.Flush(); err != nil {
		b.Fatalf("Flush: %v", err)
	}

	if cnt := readCount.Load(); cnt > 0 {
		b.ReportMetric(float64(readTotalNs.Load())/float64(cnt), "ns/read")
		b.ReportMetric(float64(cnt)/float64(max(b.N, 1)), "reads/op")
	}
}

func BenchmarkAppendRecordWithConcurrentStats_1000Records(b *testing.B) {
	benchmarkAppendRecordWithConcurrentStats(b, 1000)
}

func BenchmarkAppendRecordWithConcurrentStats_5000Records(b *testing.B) {
	benchmarkAppendRecordWithConcurrentStats(b, 5000)
}
