package store

import (
	"bytes"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoreAtomicWriteAndDefaults(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// Missing files return defaults.
	cfg, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings missing: %v", err)
	}
	if cfg.FocusMinutes != 25 || cfg.ActiveTheme != "pink-maid" || cfg.HotkeyToggle != "Ctrl+Alt+P" {
		t.Fatalf("unexpected default settings: %+v", cfg)
	}

	// Save custom settings including cleared hotkey, then overwrite to test atomic replace.
	cfg.FocusMinutes = 30
	cfg.SoundVolume = 0.45
	cfg.HotkeyClickThrough = ""
	if err := st.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings 1: %v", err)
	}
	cfg.FocusMinutes = 40
	if err := st.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings 2: %v", err)
	}

	loaded, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings after save: %v", err)
	}
	if loaded.FocusMinutes != 40 || loaded.SoundVolume != 0.45 || loaded.HotkeyClickThrough != "" {
		t.Fatalf("unexpected loaded settings: %+v", loaded)
	}

	// Verify no leftover temp files in dir.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".maidoro-tmp-") {
			t.Fatalf("leftover temp file found: %s", e.Name())
		}
	}

	// WindowState defaults and scale clamping.
	ws, err := st.LoadWindowState()
	if err != nil {
		t.Fatalf("LoadWindowState missing: %v", err)
	}
	if ws.Scale != 1.0 || ws.HasPosition {
		t.Fatalf("unexpected default window state: %+v", ws)
	}
	ws.X, ws.Y, ws.HasPosition = 120, 240, true
	ws.Scale = 2.5 // should clamp to 1.8
	ws.Locked = true
	if err := st.SaveWindowState(ws); err != nil {
		t.Fatalf("SaveWindowState: %v", err)
	}
	wsLoaded, err := st.LoadWindowState()
	if err != nil {
		t.Fatalf("LoadWindowState after save: %v", err)
	}
	if wsLoaded.Scale != 1.8 || !wsLoaded.Locked || wsLoaded.X != 120 || wsLoaded.Y != 240 {
		t.Fatalf("unexpected loaded window state: %+v", wsLoaded)
	}
}

func TestRecordsSummariesAndCSVExport(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 18, 15, 0, 0, 0, loc)

	recs := []Record{
		// Today: completed focus 25m
		{
			ID:             "r1",
			StartedAt:      now.Add(-2 * time.Hour),
			EndedAt:        now.Add(-95 * time.Minute),
			Phase:          PhaseFocus,
			PlannedSeconds: 1500,
			ActualSeconds:  1500,
			Completed:      true,
		},
		// Today: skipped focus 3m (actual >= 60s, completed=false)
		{
			ID:             "r2",
			StartedAt:      now.Add(-60 * time.Minute),
			EndedAt:        now.Add(-57 * time.Minute),
			Phase:          PhaseFocus,
			PlannedSeconds: 1500,
			ActualSeconds:  180,
			Completed:      false,
		},
		// Today: short break (should not count as focus seconds or focus rounds)
		{
			ID:             "r3",
			StartedAt:      now.Add(-50 * time.Minute),
			EndedAt:        now.Add(-45 * time.Minute),
			Phase:          PhaseShortBreak,
			PlannedSeconds: 300,
			ActualSeconds:  300,
			Completed:      true,
		},
		// 6 days ago: inside 7-day window
		{
			ID:             "r4",
			StartedAt:      now.AddDate(0, 0, -6).Add(-25 * time.Minute),
			EndedAt:        now.AddDate(0, 0, -6),
			Phase:          PhaseFocus,
			PlannedSeconds: 1500,
			ActualSeconds:  1500,
			Completed:      true,
		},
		// 8 days ago: outside 7-day window
		{
			ID:             "r5",
			StartedAt:      now.AddDate(0, 0, -8).Add(-25 * time.Minute),
			EndedAt:        now.AddDate(0, 0, -8),
			Phase:          PhaseFocus,
			PlannedSeconds: 1500,
			ActualSeconds:  1500,
			Completed:      true,
		},
	}

	for _, r := range recs {
		if err := st.AppendRecord(r); err != nil {
			t.Fatalf("AppendRecord %s: %v", r.ID, err)
		}
	}

	today, err := st.TodaySummary(now)
	if err != nil {
		t.Fatalf("TodaySummary: %v", err)
	}
	if today.Date != "2026-12-18" || today.CompletedRounds != 1 || today.FocusSeconds != 1680 || today.TotalRecords != 3 {
		t.Fatalf("unexpected TodaySummary: %+v", today)
	}

	week, err := st.WeeklySummary(now)
	if err != nil {
		t.Fatalf("WeeklySummary: %v", err)
	}
	if len(week) != 7 {
		t.Fatalf("expected 7 days, got %d", len(week))
	}
	if week[0].Date != "2026-12-12" || week[0].CompletedRounds != 1 || week[0].FocusSeconds != 1500 {
		t.Fatalf("unexpected week[0]: %+v", week[0])
	}
	if week[6].Date != "2026-12-18" || week[6].CompletedRounds != 1 || week[6].FocusSeconds != 1680 {
		t.Fatalf("unexpected week[6]: %+v", week[6])
	}

	// CSV export in memory
	var buf bytes.Buffer
	if err := st.ExportCSV(&buf); err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	raw := buf.Bytes()
	if !bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("expected UTF-8 BOM prefix in CSV")
	}
	rows, err := csv.NewReader(bytes.NewReader(raw[3:])).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	if len(rows) != 6 { // header + 5 records
		t.Fatalf("expected 6 CSV rows, got %d", len(rows))
	}
	if rows[0][0] != "id" || rows[1][0] != "r1" || rows[1][6] != "true" || rows[2][6] != "false" {
		t.Fatalf("unexpected CSV content: header=%v row1=%v row2=%v", rows[0], rows[1], rows[2])
	}

	// CSV export to file
	csvPath := filepath.Join(dir, "exports", "records.csv")
	if err := st.ExportCSVToFile(csvPath); err != nil {
		t.Fatalf("ExportCSVToFile: %v", err)
	}
	fileBytes, err := os.ReadFile(csvPath)
	if err != nil {
		t.Fatalf("ReadFile exported CSV: %v", err)
	}
	if !bytes.Equal(raw, fileBytes) {
		t.Fatalf("exported CSV file mismatch")
	}
}

func TestLegacySettingsTagsAndTagStats(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// Simulate legacy settings.json without timerMode/tags/activeTag.
	legacyJSON := `{"focusMinutes":30,"shortBreakMinutes":5,"longBreakMinutes":15,"roundsBeforeLongBreak":4,"soundEnabled":true,"soundVolume":0.7,"activeTheme":"pink-maid"}`
	if err := os.WriteFile(filepath.Join(dir, settingsFileName), []byte(legacyJSON), 0o644); err != nil {
		t.Fatalf("write legacy settings: %v", err)
	}

	cfg, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings legacy: %v", err)
	}
	if cfg.TimerMode != TimerModeCountdown {
		t.Fatalf("expected default timerMode=countdown, got %q", cfg.TimerMode)
	}
	if len(cfg.Tags) != 4 || cfg.Tags[0] != "工作" {
		t.Fatalf("expected default tags preserved on legacy load, got %v", cfg.Tags)
	}
	if cfg.Appearance != AppearanceSystem || !cfg.Ambient.FollowFocus || cfg.Ambient.Tracks["rain"] != 0.65 {
		t.Fatalf("expected default appearance & ambient preserved on legacy load, got %+v", cfg)
	}
	if cfg.FocusGuard.Enabled || cfg.FocusGuard.GraceSeconds != 10 || cfg.FocusGuard.CooldownSeconds != 90 || len(cfg.FocusGuard.Processes) == 0 {
		t.Fatalf("expected default focusGuard preserved on legacy load, got %+v", cfg.FocusGuard)
	}
	if cfg.DailyGoalMinutes != 100 || !cfg.WellnessReminders || cfg.WheelScaleMode != WheelScaleCtrl {
		t.Fatalf("expected default dailyGoalMinutes=100, wellnessReminders=true & wheelScaleMode=ctrl on legacy load, got %+v", cfg)
	}

	// Normalization: trim, dedupe, clamp length, invalid timerMode fallback, ambient & focusGuard clamp.
	cfg.TimerMode = "stopwatch"
	cfg.Appearance = "dark"
	cfg.Ambient = AmbientSettings{
		Enabled:     true,
		FollowFocus: false,
		Master:      1.8,
		Tracks:      map[string]float64{"rain": 1.5, "wind": -0.2, "unknown": 0.9},
	}
	cfg.FocusGuard = FocusGuardSettings{
		Enabled:         true,
		SoundAlert:      true,
		GraceSeconds:    2,   // clamps to 5
		CooldownSeconds: 999, // clamps to 300
		Processes:       []string{" Steam.EXE ", "steam.exe", ""},
		TitleKeywords:   []string{" 哔哩哔哩 ", "哔哩哔哩", "YouTube"},
	}
	cfg.DailyGoalMinutes = 5 // clamps to 15
	cfg.WellnessReminders = false
	cfg.WheelScaleMode = "invalid-mode" // falls back to ctrl
	cfg.Tags = []string{"  编码 ", "", "编码", "阅读", "超长标签名称测试超过二十个字符的时候会被自动截断掉的哦"}
	cfg.ActiveTag = " 编码 "
	if err := st.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	loaded, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings after save: %v", err)
	}
	if loaded.TimerMode != TimerModeStopwatch || loaded.ActiveTag != "编码" || loaded.Appearance != AppearanceDark {
		t.Fatalf("unexpected mode/activeTag/appearance: %+v", loaded)
	}
	if !loaded.Ambient.Enabled || loaded.Ambient.FollowFocus || loaded.Ambient.Master != 1.0 || loaded.Ambient.Tracks["rain"] != 1.0 || loaded.Ambient.Tracks["wind"] != 0 {
		t.Fatalf("unexpected normalized ambient: %+v", loaded.Ambient)
	}
	if _, hasUnknown := loaded.Ambient.Tracks["unknown"]; hasUnknown {
		t.Fatalf("expected unknown ambient track to be stripped: %+v", loaded.Ambient.Tracks)
	}
	if !loaded.FocusGuard.Enabled || !loaded.FocusGuard.SoundAlert || loaded.FocusGuard.GraceSeconds != 5 || loaded.FocusGuard.CooldownSeconds != 300 || len(loaded.FocusGuard.Processes) != 1 || loaded.FocusGuard.Processes[0] != "steam.exe" || len(loaded.FocusGuard.TitleKeywords) != 2 {
		t.Fatalf("unexpected normalized focusGuard: %+v", loaded.FocusGuard)
	}
	if loaded.DailyGoalMinutes != 15 || loaded.WellnessReminders || loaded.WheelScaleMode != WheelScaleCtrl {
		t.Fatalf("unexpected normalized dailyGoal/wellness/wheelScaleMode: %+v", loaded)
	}
	loaded.WheelScaleMode = WheelScaleOff
	if err := st.SaveSettings(loaded); err != nil {
		t.Fatalf("SaveSettings wheelScaleMode=off: %v", err)
	}
	loadedOff, err := st.LoadSettings()
	if err != nil || loadedOff.WheelScaleMode != WheelScaleOff {
		t.Fatalf("expected wheelScaleMode=off persisted, got %+v err=%v", loadedOff, err)
	}
	if len(loaded.Tags) != 3 || len([]rune(loaded.Tags[2])) != 20 {
		t.Fatalf("unexpected normalized tags: %v", loaded.Tags)
	}

	// Tag distribution over 7-day window + CSV mode/tag columns.
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 18, 16, 0, 0, 0, loc)
	recs := []Record{
		{ID: "t1", StartedAt: now.Add(-60 * time.Minute), EndedAt: now.Add(-30 * time.Minute), Phase: PhaseFocus, PlannedSeconds: 0, ActualSeconds: 1800, Completed: true, Mode: TimerModeStopwatch, Tag: "编码"},
		{ID: "t2", StartedAt: now.Add(-25 * time.Minute), EndedAt: now.Add(-15 * time.Minute), Phase: PhaseFocus, PlannedSeconds: 1500, ActualSeconds: 600, Completed: false, Mode: TimerModeCountdown, Tag: "编码"},
		{ID: "t3", StartedAt: now.AddDate(0, 0, -2), EndedAt: now.AddDate(0, 0, -2).Add(25 * time.Minute), Phase: PhaseFocus, PlannedSeconds: 1500, ActualSeconds: 1500, Completed: true, Tag: ""},
		{ID: "t4", StartedAt: now.Add(-10 * time.Minute), EndedAt: now.Add(-5 * time.Minute), Phase: PhaseShortBreak, PlannedSeconds: 300, ActualSeconds: 300, Completed: true, Tag: "编码"},
		{ID: "t5", StartedAt: now.AddDate(0, 0, -9), EndedAt: now.AddDate(0, 0, -9).Add(25 * time.Minute), Phase: PhaseFocus, PlannedSeconds: 1500, ActualSeconds: 1500, Completed: true, Tag: "过期"},
	}
	for _, r := range recs {
		if err := st.AppendRecord(r); err != nil {
			t.Fatalf("AppendRecord %s: %v", r.ID, err)
		}
	}

	stats, err := st.Stats(now, 10)
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if len(stats.Tags) != 2 {
		t.Fatalf("expected 2 tag summaries, got %+v", stats.Tags)
	}
	if len(stats.Heatmap) != 91 || stats.Heatmap[90].Date != "2026-12-18" || stats.Heatmap[0].Date != "2026-09-19" {
		t.Fatalf("unexpected 91-day heatmap bounds: len=%d first=%+v last=%+v", len(stats.Heatmap), stats.Heatmap[0], stats.Heatmap[len(stats.Heatmap)-1])
	}
	if stats.Tags[0].Tag != "编码" || stats.Tags[0].FocusSeconds != 2400 || stats.Tags[0].CompletedRounds != 1 {
		t.Fatalf("unexpected top tag summary: %+v", stats.Tags[0])
	}
	if stats.Tags[1].Tag != "" || stats.Tags[1].FocusSeconds != 1500 || stats.Tags[1].CompletedRounds != 1 {
		t.Fatalf("unexpected untagged summary: %+v", stats.Tags[1])
	}

	var buf bytes.Buffer
	if err := st.ExportCSV(&buf); err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	rows, err := csv.NewReader(bytes.NewReader(buf.Bytes()[3:])).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	if len(rows[0]) != 10 || rows[0][7] != "mode" || rows[0][8] != "tag" || rows[0][9] != "note" {
		t.Fatalf("unexpected CSV header: %v", rows[0])
	}
	if rows[1][7] != TimerModeStopwatch || rows[1][8] != "编码" || rows[1][9] != "" {
		t.Fatalf("unexpected stopwatch CSV row: %v", rows[1])
	}
	if rows[3][7] != TimerModeCountdown || rows[3][8] != "" || rows[3][9] != "" {
		t.Fatalf("expected legacy empty mode to export as countdown, got: %v", rows[3])
	}
}

func TestNotesPersistenceUpdateAndCSV(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// NormalizeNote flattens newlines, trims, and clamps to 120 runes.
	if got := NormalizeNote("  第一行\r\n第二行\t第三段  "); got != "第一行 第二行 第三段" {
		t.Fatalf("unexpected normalized note: %q", got)
	}
	longNote := strings.Repeat("专", 135)
	if got := NormalizeNote(longNote); len([]rune(got)) != maxNoteLength {
		t.Fatalf("expected note clamped to %d runes, got %d", maxNoteLength, len([]rune(got)))
	}

	// ActiveNote persists through SaveSettings/LoadSettings with normalization.
	cfg, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	cfg.ActiveNote = "  完成\n小记功能  "
	if err := st.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	loadedCfg, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings after save: %v", err)
	}
	if loadedCfg.ActiveNote != "完成 小记功能" {
		t.Fatalf("unexpected loaded ActiveNote: %q", loadedCfg.ActiveNote)
	}

	now := time.Date(2026, 12, 18, 17, 0, 0, 0, time.UTC)
	if err := st.AppendRecord(Record{
		ID:             "n1",
		StartedAt:      now.Add(-25 * time.Minute),
		EndedAt:        now,
		Phase:          PhaseFocus,
		PlannedSeconds: 1500,
		ActualSeconds:  1500,
		Completed:      true,
		Tag:            "编码",
		Note:           "  初版\n记录 ",
	}); err != nil {
		t.Fatalf("AppendRecord: %v", err)
	}

	// UpdateRecordNote on missing ID returns false, nil.
	found, err := st.UpdateRecordNote("missing", "x")
	if err != nil || found {
		t.Fatalf("expected missing ID to return (false, nil), got (%v, %v)", found, err)
	}

	// UpdateRecordNote on existing ID normalizes and persists.
	found, err = st.UpdateRecordNote("n1", "  补写\r\n复盘结论  ")
	if err != nil || !found {
		t.Fatalf("UpdateRecordNote: found=%v err=%v", found, err)
	}
	recs, err := st.LoadRecords()
	if err != nil {
		t.Fatalf("LoadRecords: %v", err)
	}
	if len(recs) != 1 || recs[0].Note != "补写 复盘结论" {
		t.Fatalf("unexpected updated record note: %+v", recs)
	}

	// CSV exports updated note in 10th column.
	var buf bytes.Buffer
	if err := st.ExportCSV(&buf); err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	rows, err := csv.NewReader(bytes.NewReader(buf.Bytes()[3:])).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	if len(rows) != 2 || len(rows[1]) != 10 || rows[1][9] != "补写 复盘结论" {
		t.Fatalf("unexpected CSV note row: %v", rows)
	}
}

func TestSummarizeBondAndStreaks(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 18, 16, 0, 0, 0, loc)

	// Empty records -> Lv.1, 0 points, 0 streak
	empty := SummarizeBond(nil, now)
	if empty.Level != 1 || empty.Points != 0 || empty.CurrentStreak != 0 || empty.LongestStreak != 0 || empty.ActiveToday {
		t.Fatalf("unexpected empty bond summary: %+v", empty)
	}

	makeFocus := func(daysAgo int, mins int, completed bool) Record {
		end := now.AddDate(0, 0, -daysAgo)
		return Record{
			Phase:          PhaseFocus,
			StartedAt:      end.Add(-time.Duration(mins) * time.Minute),
			EndedAt:        end,
			PlannedSeconds: mins * 60,
			ActualSeconds:  mins * 60,
			Completed:      completed,
		}
	}

	// Historical 4-day streak (10..7 days ago) + current 2-day streak (yesterday & 2 days ago, forgiving today)
	recs := []Record{
		makeFocus(10, 25, true),
		makeFocus(9, 25, true),
		makeFocus(8, 25, true),
		makeFocus(7, 25, true),
		makeFocus(2, 25, true),
		makeFocus(1, 25, true),
	}
	b := SummarizeBond(recs, now)
	// 6 * (25 + 5) = 180 points -> Lv.2 (60..240)
	if b.Level != 2 || b.Points != 180 || b.Title != "默契搭档" {
		t.Fatalf("unexpected bond level/points: %+v", b)
	}
	if b.CurrentStreak != 2 || b.LongestStreak != 4 || b.ActiveToday {
		t.Fatalf("unexpected streaks (forgiving yesterday): %+v", b)
	}

	// Add today's focus -> CurrentStreak becomes 3, ActiveToday=true
	recs = append(recs, makeFocus(0, 30, true))
	b2 := SummarizeBond(recs, now)
	if b2.CurrentStreak != 3 || !b2.ActiveToday || b2.LongestStreak != 4 {
		t.Fatalf("unexpected streaks after today's focus: %+v", b2)
	}
}
