package store

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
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
	if cfg.OvertimeEnabled {
		t.Fatalf("expected default OvertimeEnabled=false, got %+v", cfg)
	}
	if cfg.BreakGuide.Mode != BreakGuideModeOff || cfg.BreakGuide.Kind != BreakGuideKindBreathing {
		t.Fatalf("expected default BreakGuide off/breathing, got %+v", cfg.BreakGuide)
	}
	if !cfg.AutoPause.PauseOnLock || !cfg.AutoPause.PauseOnIdle || cfg.AutoPause.IdlePauseMinutes != 5 {
		t.Fatalf("expected default AutoPause lock+idle/5min, got %+v", cfg.AutoPause)
	}

	// Save custom settings including cleared hotkey, then overwrite to test atomic replace.
	cfg.FocusMinutes = 30
	cfg.SoundVolume = 0.45
	cfg.HotkeyClickThrough = ""
	cfg.OvertimeEnabled = true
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
	if loaded.FocusMinutes != 40 || loaded.SoundVolume != 0.45 || loaded.HotkeyClickThrough != "" || !loaded.OvertimeEnabled {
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
	if cfg.DailyGoalMinutes != 100 || !cfg.WellnessReminders || cfg.WheelScaleMode != WheelScaleCtrl || cfg.PetOpacity != 1.0 {
		t.Fatalf("expected default dailyGoalMinutes=100, wellnessReminders=true, wheelScaleMode=ctrl & petOpacity=1.0 on legacy load, got %+v", cfg)
	}
	if cfg.OvertimeEnabled {
		t.Fatalf("expected default OvertimeEnabled=false on legacy load, got %+v", cfg)
	}
	if cfg.BreakGuide.Mode != BreakGuideModeOff || cfg.BreakGuide.Kind != BreakGuideKindBreathing {
		t.Fatalf("expected default breakGuide off/breathing on legacy load, got %+v", cfg.BreakGuide)
	}
	if !cfg.AutoHide.HidePet || !cfg.AutoHide.MuteSound || !cfg.AutoHide.DetectFullscreen || len(cfg.AutoHide.WhitelistProcesses) == 0 {
		t.Fatalf("expected default autoHide preserved on legacy load, got %+v", cfg.AutoHide)
	}
	if !cfg.AutoPause.PauseOnLock || !cfg.AutoPause.PauseOnIdle || cfg.AutoPause.IdlePauseMinutes != 5 {
		t.Fatalf("expected default autoPause preserved on legacy load, got %+v", cfg.AutoPause)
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
	cfg.AutoPause.IdlePauseMinutes = 99
	cfg.WellnessReminders = false
	cfg.WheelScaleMode = "invalid-mode" // falls back to ctrl
	cfg.PetOpacity = 0.2                // clamps to 0.6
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
	if loaded.DailyGoalMinutes != 15 || loaded.WellnessReminders || loaded.WheelScaleMode != WheelScaleCtrl || loaded.PetOpacity != 0.6 {
		t.Fatalf("unexpected normalized dailyGoal/wellness/wheelScaleMode/petOpacity: %+v", loaded)
	}
	if loaded.AutoPause.IdlePauseMinutes != 30 {
		t.Fatalf("expected idlePauseMinutes clamped to 30, got %+v", loaded.AutoPause)
	}
	loaded.PetOpacity = 1.5 // clamps to 1.0
	if err := st.SaveSettings(loaded); err != nil {
		t.Fatalf("SaveSettings petOpacity=1.5: %v", err)
	}
	if clamped, err := st.LoadSettings(); err != nil || clamped.PetOpacity != 1.0 {
		t.Fatalf("expected petOpacity clamped to 1.0, got %+v err=%v", clamped, err)
	}
	loaded.PetOpacity = 0.85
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

func TestManualRecordDeleteAndBackupRestore(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 19, 1, 0, 0, 0, loc)

	// Invalid duration rejected
	if _, err := st.AddManualRecord(ManualRecordInput{ActualMinutes: 0}, now); err == nil {
		t.Fatalf("expected error for 0 minutes")
	}

	// Valid stopwatch backfill
	rec, err := st.AddManualRecord(ManualRecordInput{
		EndedAt:       "2026-12-18T22:30",
		ActualMinutes: 40,
		Mode:          TimerModeStopwatch,
		Tag:           " 编码 ",
		Note:          "  补录\n一条心流记录 ",
	}, now)
	if err != nil {
		t.Fatalf("AddManualRecord: %v", err)
	}
	if rec.Phase != PhaseFocus || !rec.Completed || rec.ActualSeconds != 2400 || rec.PlannedSeconds != 0 || rec.Mode != TimerModeStopwatch || rec.Tag != "编码" || rec.Note != "补录 一条心流记录" {
		t.Fatalf("unexpected manual record: %+v", rec)
	}

	// Export backup JSON from store 1
	cfg, _ := st.LoadSettings()
	cfg.FocusMinutes = 50
	cfg.DailyGoalMinutes = 150
	_ = st.SaveSettings(cfg)
	ws := WindowState{X: 300, Y: 400, HasPosition: true, Scale: 1.25}
	_ = st.SaveWindowState(ws)

	backupPath := filepath.Join(t.TempDir(), "maidoro-backup.json")
	count, err := st.ExportBackupToFile(backupPath)
	if err != nil || count != 1 {
		t.Fatalf("ExportBackupToFile: count=%d err=%v", count, err)
	}

	// Reject invalid backup format
	badPath := filepath.Join(t.TempDir(), "bad.json")
	_ = os.WriteFile(badPath, []byte(`{"format":"other","version":1}`), 0o644)
	if _, err := st.RestoreBackupFromFile(badPath, "merge"); err == nil {
		t.Fatalf("expected invalid format error")
	}

	// Merge restore into store 2 with 1 existing record + 1 duplicate ID
	st2, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New st2: %v", err)
	}
	_ = st2.AppendRecord(Record{
		ID:            "existing-1",
		StartedAt:     now.Add(-25 * time.Minute),
		EndedAt:       now,
		Phase:         PhaseFocus,
		ActualSeconds: 1500,
		Completed:     true,
	})
	_ = st2.AppendRecord(rec) // duplicate ID should not be duplicated on merge

	merged, err := st2.RestoreBackupFromFile(backupPath, "merge")
	if err != nil {
		t.Fatalf("RestoreBackupFromFile merge: %v", err)
	}
	if merged.RecordCount != 2 || merged.AddedCount != 0 || merged.Settings.FocusMinutes != 50 || merged.WindowState.Scale != 1.25 {
		t.Fatalf("unexpected merge restore summary: %+v", merged)
	}

	// Delete existing-1 on store 2
	if deleted, err := st2.DeleteRecord("missing-id"); err != nil || deleted {
		t.Fatalf("expected missing delete (false, nil), got (%v, %v)", deleted, err)
	}
	if deleted, err := st2.DeleteRecord("existing-1"); err != nil || !deleted {
		t.Fatalf("expected existing delete (true, nil), got (%v, %v)", deleted, err)
	}
	afterDel, _ := st2.LoadRecords()
	if len(afterDel) != 1 || afterDel[0].ID != rec.ID {
		t.Fatalf("unexpected records after delete: %+v", afterDel)
	}

	// Replace restore on store 2 with another record present
	_ = st2.AppendRecord(Record{ID: "extra", StartedAt: now.Add(-10 * time.Minute), EndedAt: now, Phase: PhaseFocus, ActualSeconds: 600, Completed: true})
	replaced, err := st2.RestoreBackupFromFile(backupPath, "replace")
	if err != nil {
		t.Fatalf("RestoreBackupFromFile replace: %v", err)
	}
	if replaced.RecordCount != 1 || replaced.AddedCount != 1 {
		t.Fatalf("unexpected replace restore summary: %+v", replaced)
	}
}

func TestBuildWeeklyReportCalendarAndWoW(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	// 2026-12-19 is Saturday -> this week is Mon 2026-12-14 .. Sun 2026-12-20 (6 elapsed days)
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, loc)

	recs := make([]Record, 0, 40)
	// 35 noted focus records in this week (verifies NO 30-record truncation)
	for i := 0; i < 35; i++ {
		dayOffset := i % 5 // Mon..Fri (14..18)
		start := time.Date(2026, 12, 14+dayOffset, 9, 0, 0, 0, loc).Add(time.Duration(i) * time.Minute)
		recs = append(recs, Record{
			ID:            "w0-" + strconv.Itoa(i),
			StartedAt:     start,
			EndedAt:       start.Add(10 * time.Minute),
			Phase:         PhaseFocus,
			ActualSeconds: 600,
			Completed:     true,
			Tag:           "编码",
			Note:          "本周小记 #" + strconv.Itoa(i+1),
		})
	}
	// Previous week (Mon 2026-12-07 .. Sun 2026-12-13): 2 rounds = 3000s (50m)
	prevStart := time.Date(2026, 12, 9, 14, 0, 0, 0, loc)
	recs = append(recs,
		Record{
			ID:            "w-1-a",
			StartedAt:     prevStart,
			EndedAt:       prevStart.Add(25 * time.Minute),
			Phase:         PhaseFocus,
			ActualSeconds: 1500,
			Completed:     true,
			Tag:           "阅读",
			Note:          "上周复盘笔记",
		},
		Record{
			ID:            "w-1-b",
			StartedAt:     prevStart.Add(time.Hour),
			EndedAt:       prevStart.Add(85 * time.Minute),
			Phase:         PhaseFocus,
			ActualSeconds: 1500,
			Completed:     true,
			Tag:           "阅读",
		},
	)

	rep0 := BuildWeeklyReport(recs, now, 0)
	if rep0.StartDate != "2026-12-14" || rep0.EndDate != "2026-12-20" {
		t.Fatalf("unexpected this week range: %s ~ %s", rep0.StartDate, rep0.EndDate)
	}
	if rep0.TotalFocusSec != 35*600 || rep0.CompletedRounds != 35 || rep0.ActiveDays != 5 {
		t.Fatalf("unexpected this week totals: %+v", rep0)
	}
	if len(rep0.Notes) != 35 {
		t.Fatalf("expected all 35 notes without truncation, got %d", len(rep0.Notes))
	}
	if !rep0.HasPrevData || rep0.PrevFocusSec != 3000 || rep0.DeltaFocusSec != 35*600-3000 || rep0.DeltaRounds != 33 || rep0.DeltaFocusPct != 600 {
		t.Fatalf("unexpected WoW comparison: %+v", rep0)
	}
	// Elapsed days for Saturday = 6
	if rep0.AvgDailySec != (35*600)/6 {
		t.Fatalf("expected AvgDailySec=%d, got %d", (35*600)/6, rep0.AvgDailySec)
	}

	// Last week (weekOffset = -1)
	repPrev := BuildWeeklyReport(recs, now, -1)
	if repPrev.StartDate != "2026-12-07" || repPrev.EndDate != "2026-12-13" {
		t.Fatalf("unexpected last week range: %s ~ %s", repPrev.StartDate, repPrev.EndDate)
	}
	if repPrev.TotalFocusSec != 3000 || repPrev.CompletedRounds != 2 || len(repPrev.Notes) != 1 || repPrev.HasPrevData {
		t.Fatalf("unexpected last week report: %+v", repPrev)
	}
	if repPrev.AvgDailySec != 3000/7 {
		t.Fatalf("expected last week AvgDailySec=%d, got %d", 3000/7, repPrev.AvgDailySec)
	}
}

func TestStoreCacheInvalidationIsolationAndEquivalence(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 20, 22, 0, 0, 0, loc)

	// Seed records across multiple days.
	for i := 0; i < 40; i++ {
		end := now.AddDate(0, 0, -(i % 10)).Add(-time.Duration(i) * time.Minute)
		err := st.AppendRecord(Record{
			ID:             "c-" + strconv.Itoa(i),
			StartedAt:      end.Add(-25 * time.Minute),
			EndedAt:        end,
			Phase:          PhaseFocus,
			PlannedSeconds: 1500,
			ActualSeconds:  1500,
			Completed:      true,
			Tag:            "工作",
			Note:           "note-" + strconv.Itoa(i),
		})
		if err != nil {
			t.Fatalf("AppendRecord %d: %v", i, err)
		}
	}

	// 1. Equivalence between single-pass buildStatsSummary and independent summarizers.
	recs, err := st.LoadRecords()
	if err != nil {
		t.Fatalf("LoadRecords: %v", err)
	}
	stats, err := st.Stats(now, 10)
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	wantHeatmap := SummarizeDays(recs, now, 91)
	wantTags := SummarizeWeekTags(recs, now)
	wantBond := SummarizeBond(recs, now)
	if len(stats.Heatmap) != len(wantHeatmap) || stats.Today != wantHeatmap[len(wantHeatmap)-1] {
		t.Fatalf("heatmap/today mismatch: got %+v vs %+v", stats.Today, wantHeatmap[len(wantHeatmap)-1])
	}
	if stats.Bond != wantBond {
		t.Fatalf("bond mismatch: got %+v vs %+v", stats.Bond, wantBond)
	}
	if len(stats.Tags) != len(wantTags) || stats.Tags[0] != wantTags[0] {
		t.Fatalf("tags mismatch: got %+v vs %+v", stats.Tags, wantTags)
	}
	if len(stats.Recent) != 10 || !stats.Recent[0].EndedAt.After(stats.Recent[9].EndedAt) {
		t.Fatalf("unexpected recent top-K: len=%d", len(stats.Recent))
	}

	// 2. Caller mutation isolation on cached slices.
	stats.Heatmap[len(stats.Heatmap)-1].FocusSeconds = -999
	stats.Recent[0].Note = "mutated"
	stats.Tags[0].FocusSeconds = -1
	statsAgain, err := st.Stats(now, 10)
	if err != nil {
		t.Fatalf("Stats again: %v", err)
	}
	if statsAgain.Today.FocusSeconds < 0 || statsAgain.Recent[0].Note == "mutated" || statsAgain.Tags[0].FocusSeconds < 0 {
		t.Fatalf("cache was polluted by caller mutation")
	}

	// 3. Different recentLimit & next-day rollover do not return stale cache.
	stats5, err := st.Stats(now, 5)
	if err != nil || len(stats5.Recent) != 5 {
		t.Fatalf("Stats(limit=5) failed: len=%d err=%v", len(stats5.Recent), err)
	}
	tomorrow := now.AddDate(0, 0, 1)
	statsTomorrow, err := st.Stats(tomorrow, 10)
	if err != nil || statsTomorrow.Today.Date != "2026-12-21" || statsTomorrow.Today.FocusSeconds != 0 {
		t.Fatalf("tomorrow rollover mismatch: %+v err=%v", statsTomorrow.Today, err)
	}

	// 4. Write-through invalidation on UpdateRecordNote & DeleteRecord.
	ok, err := st.UpdateRecordNote("c-0", "updated-note")
	if err != nil || !ok {
		t.Fatalf("UpdateRecordNote: ok=%v err=%v", ok, err)
	}
	statsAfterNote, err := st.Stats(now, 10)
	if err != nil || statsAfterNote.Recent[0].Note != "updated-note" {
		t.Fatalf("expected updated note in cached stats, got %q err=%v", statsAfterNote.Recent[0].Note, err)
	}

	prevRounds := statsAfterNote.Bond.TotalRounds
	ok, err = st.DeleteRecord("c-0")
	if err != nil || !ok {
		t.Fatalf("DeleteRecord: ok=%v err=%v", ok, err)
	}
	bondAfterDel, err := st.BondSummary(now)
	if err != nil || bondAfterDel.TotalRounds != prevRounds-1 {
		t.Fatalf("expected bond rounds %d after delete, got %d err=%v", prevRounds-1, bondAfterDel.TotalRounds, err)
	}
}

func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".maidoro-tmp-") {
			t.Fatalf("leftover temp file found: %s", e.Name())
		}
	}
}

func TestTasksPersistenceCRUDAndReorder(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	q, err := st.LoadTasks()
	if err != nil {
		t.Fatalf("LoadTasks missing: %v", err)
	}
	if q.Tasks == nil || len(q.Tasks) != 0 || q.ActiveTaskID != "" {
		t.Fatalf("unexpected default tasks: %+v", q)
	}

	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	longTitle := strings.Repeat("番茄", 50) // 100 runes
	first, q, err := st.AddTask(TaskInput{
		Title:              "  写今日队列\n  ",
		EstimatedPomodoros: 0,
		Tag:                " 编码 ",
	}, now)
	if err != nil {
		t.Fatalf("AddTask first: %v", err)
	}
	if first.Title != "写今日队列" || first.EstimatedPomodoros != 1 || first.Tag != "编码" || first.ID == "" {
		t.Fatalf("unexpected first task: %+v", first)
	}
	if len(q.Tasks) != 1 {
		t.Fatalf("expected 1 task, got %d", len(q.Tasks))
	}

	second, _, err := st.AddTask(TaskInput{Title: longTitle, EstimatedPomodoros: 99, Tag: "阅读"}, now.Add(time.Second))
	if err != nil {
		t.Fatalf("AddTask second: %v", err)
	}
	if n := len([]rune(second.Title)); n != maxTaskTitleLength {
		t.Fatalf("expected title clamped to %d runes, got %d", maxTaskTitleLength, n)
	}
	if second.EstimatedPomodoros != 20 {
		t.Fatalf("expected est clamped to 20, got %d", second.EstimatedPomodoros)
	}

	third, _, err := st.AddTask(TaskInput{Title: "整理桌面", EstimatedPomodoros: 2}, now.Add(2*time.Second))
	if err != nil {
		t.Fatalf("AddTask third: %v", err)
	}

	if _, _, err := st.AddTask(TaskInput{Title: "   \n\t  "}, now); err == nil {
		t.Fatal("expected empty title error")
	}

	q, err = st.SelectActiveTask(first.ID)
	if err != nil || q.ActiveTaskID != first.ID {
		t.Fatalf("SelectActiveTask: id=%q err=%v", q.ActiveTaskID, err)
	}
	q, err = st.SelectActiveTask("missing")
	if err != nil || q.ActiveTaskID != first.ID {
		t.Fatalf("invalid select should keep active, got %q err=%v", q.ActiveTaskID, err)
	}

	done, found, becameDone, q, err := st.ToggleTaskDone(first.ID, now.Add(time.Minute))
	if err != nil || !found || !becameDone || !done.Done || done.CompletedAt == nil {
		t.Fatalf("ToggleTaskDone: %+v found=%v became=%v err=%v", done, found, becameDone, err)
	}
	if q.ActiveTaskID != "" {
		t.Fatalf("expected active cleared after done, got %q", q.ActiveTaskID)
	}

	q, err = st.ReorderTasks([]string{third.ID, "unknown", second.ID})
	if err != nil {
		t.Fatalf("ReorderTasks: %v", err)
	}
	if len(q.Tasks) != 3 || q.Tasks[0].ID != third.ID || q.Tasks[1].ID != second.ID || q.Tasks[2].ID != first.ID {
		t.Fatalf("unexpected reorder: %+v", q.Tasks)
	}

	removed, q, err := st.ClearCompletedTasks()
	if err != nil || removed != 1 || len(q.Tasks) != 2 {
		t.Fatalf("ClearCompletedTasks: removed=%d len=%d err=%v", removed, len(q.Tasks), err)
	}

	deleted, q, err := st.DeleteTask(second.ID)
	if err != nil || !deleted || len(q.Tasks) != 1 || q.Tasks[0].ID != third.ID {
		t.Fatalf("DeleteTask: deleted=%v q=%+v err=%v", deleted, q, err)
	}

	q, err = st.SelectActiveTask(third.ID)
	if err != nil || q.ActiveTaskID != third.ID {
		t.Fatalf("reselect active: %+v err=%v", q, err)
	}
	inc, q, err := st.IncrementActiveTaskPomodoro()
	if err != nil || inc == nil || inc.CompletedPomodoros != 1 || q.Tasks[0].CompletedPomodoros != 1 {
		t.Fatalf("IncrementActiveTaskPomodoro: %+v q=%+v err=%v", inc, q, err)
	}

	if err := st.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	assertNoTempFiles(t, dir)

	st2, err := New(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	reloaded, err := st2.LoadTasks()
	if err != nil || len(reloaded.Tasks) != 1 || reloaded.Tasks[0].Title != "整理桌面" || reloaded.ActiveTaskID != third.ID {
		t.Fatalf("unexpected reloaded tasks: %+v err=%v", reloaded, err)
	}
}

func TestBackupRestoreTasksAndLegacyCompat(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	now := time.Date(2026, 12, 22, 11, 0, 0, 0, time.UTC)
	alpha, _, err := st.AddTask(TaskInput{Title: "备份任务 A", EstimatedPomodoros: 3, Tag: "编码"}, now)
	if err != nil {
		t.Fatalf("AddTask A: %v", err)
	}
	_, _, err = st.AddTask(TaskInput{Title: "备份任务 B", EstimatedPomodoros: 1}, now.Add(time.Second))
	if err != nil {
		t.Fatalf("AddTask B: %v", err)
	}
	if _, err := st.SelectActiveTask(alpha.ID); err != nil {
		t.Fatalf("SelectActiveTask: %v", err)
	}

	backupPath := filepath.Join(t.TempDir(), "maidoro-backup.json")
	if _, err := st.ExportBackupToFile(backupPath); err != nil {
		t.Fatalf("ExportBackupToFile: %v", err)
	}
	raw, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if !bytes.Contains(raw, []byte(`"tasks"`)) || !bytes.Contains(raw, []byte("备份任务 A")) {
		t.Fatalf("export missing tasks: %s", raw)
	}

	stMerge, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New merge: %v", err)
	}
	local, _, err := stMerge.AddTask(TaskInput{Title: "本地已有"}, now.Add(3*time.Hour))
	if err != nil {
		t.Fatalf("local AddTask: %v", err)
	}
	if _, err := stMerge.SelectActiveTask(local.ID); err != nil {
		t.Fatalf("local SelectActiveTask: %v", err)
	}
	merged, err := stMerge.RestoreBackupFromFile(backupPath, "merge")
	if err != nil {
		t.Fatalf("merge restore: %v", err)
	}
	if merged.TaskCount != 3 {
		t.Fatalf("expected 3 merged tasks, got %d (%+v)", merged.TaskCount, merged.Tasks)
	}
	if merged.Tasks.ActiveTaskID != local.ID {
		t.Fatalf("merge should keep existing active, got %q want %q", merged.Tasks.ActiveTaskID, local.ID)
	}

	stReplace, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New replace: %v", err)
	}
	if _, _, err := stReplace.AddTask(TaskInput{Title: "将被覆盖"}, now); err != nil {
		t.Fatalf("replace seed: %v", err)
	}
	replaced, err := stReplace.RestoreBackupFromFile(backupPath, "replace")
	if err != nil {
		t.Fatalf("replace restore: %v", err)
	}
	if replaced.TaskCount != 2 || replaced.Tasks.ActiveTaskID != alpha.ID {
		t.Fatalf("unexpected replace summary: %+v", replaced)
	}

	legacyPath := filepath.Join(t.TempDir(), "legacy-backup.json")
	legacy := BackupData{
		Format:      BackupFormat,
		Version:     BackupVersion,
		ExportedAt:  now,
		Settings:    DefaultSettings(),
		WindowState: DefaultWindowState(),
		Records:     []Record{},
	}
	if err := writeJSONAtomic(legacyPath, legacy); err != nil {
		t.Fatalf("write legacy: %v", err)
	}

	for _, mode := range []string{"merge", "replace"} {
		stLegacy, err := New(t.TempDir())
		if err != nil {
			t.Fatalf("New legacy %s: %v", mode, err)
		}
		kept, _, err := stLegacy.AddTask(TaskInput{Title: "请勿抹掉"}, now)
		if err != nil {
			t.Fatalf("legacy seed: %v", err)
		}
		if _, err := stLegacy.SelectActiveTask(kept.ID); err != nil {
			t.Fatalf("legacy select: %v", err)
		}
		res, err := stLegacy.RestoreBackupFromFile(legacyPath, mode)
		if err != nil {
			t.Fatalf("legacy restore %s: %v", mode, err)
		}
		if res.TaskCount != 1 || len(res.Tasks.Tasks) != 1 || res.Tasks.Tasks[0].Title != "请勿抹掉" {
			t.Fatalf("legacy %s wiped tasks: %+v", mode, res.Tasks)
		}
		reloaded, err := stLegacy.LoadTasks()
		if err != nil || len(reloaded.Tasks) != 1 || reloaded.Tasks[0].ID != kept.ID {
			t.Fatalf("legacy %s persisted wipe: %+v err=%v", mode, reloaded, err)
		}
	}
}

func TestAutoHideSettingsPersistence(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	cfg, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	def := DefaultAutoHideSettings()
	if !cfg.AutoHide.HidePet || !cfg.AutoHide.MuteSound || !cfg.AutoHide.DetectFullscreen {
		t.Fatalf("expected default autoHide flags, got %+v", cfg.AutoHide)
	}
	if len(cfg.AutoHide.WhitelistProcesses) != len(def.WhitelistProcesses) {
		t.Fatalf("expected default whitelist %v, got %v", def.WhitelistProcesses, cfg.AutoHide.WhitelistProcesses)
	}

	cfg.AutoHide = AutoHideSettings{
		HidePet:            false,
		MuteSound:          true,
		DetectFullscreen:   false,
		WhitelistProcesses: []string{" Zoom.EXE ", "zoom.exe", "OBS64.EXE", ""},
	}
	if err := st.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	loaded, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings after save: %v", err)
	}
	if loaded.AutoHide.HidePet || !loaded.AutoHide.MuteSound || loaded.AutoHide.DetectFullscreen {
		t.Fatalf("unexpected autoHide flags: %+v", loaded.AutoHide)
	}
	if len(loaded.AutoHide.WhitelistProcesses) != 2 ||
		loaded.AutoHide.WhitelistProcesses[0] != "zoom.exe" ||
		loaded.AutoHide.WhitelistProcesses[1] != "obs64.exe" {
		t.Fatalf("expected case-folded deduped whitelist, got %v", loaded.AutoHide.WhitelistProcesses)
	}

	loaded.AutoHide.WhitelistProcesses = []string{}
	if err := st.SaveSettings(loaded); err != nil {
		t.Fatalf("SaveSettings empty whitelist: %v", err)
	}
	cleared, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings empty whitelist: %v", err)
	}
	if cleared.AutoHide.WhitelistProcesses == nil || len(cleared.AutoHide.WhitelistProcesses) != 0 {
		t.Fatalf("empty whitelist must be preserved, got %#v", cleared.AutoHide.WhitelistProcesses)
	}

	legacyPath := filepath.Join(t.TempDir(), "legacy-no-autohide.json")
	legacyJSON := `{
  "format": "maidoro-backup",
  "version": 1,
  "exportedAt": "2026-12-01T00:00:00Z",
  "settings": {
    "focusMinutes": 25,
    "shortBreakMinutes": 5,
    "longBreakMinutes": 15,
    "roundsBeforeLongBreak": 4,
    "soundEnabled": true,
    "soundVolume": 0.7,
    "activeTheme": "pink-maid"
  },
  "windowState": {"scale": 1},
  "records": []
}`
	if err := os.WriteFile(legacyPath, []byte(legacyJSON), 0o644); err != nil {
		t.Fatalf("write legacy backup: %v", err)
	}
	stRestore, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New restore: %v", err)
	}
	res, err := stRestore.RestoreBackupFromFile(legacyPath, "replace")
	if err != nil {
		t.Fatalf("restore legacy without autoHide: %v", err)
	}
	if !res.Settings.AutoHide.HidePet || !res.Settings.AutoHide.MuteSound || !res.Settings.AutoHide.DetectFullscreen {
		t.Fatalf("legacy backup must keep default autoHide, got %+v", res.Settings.AutoHide)
	}
	if len(res.Settings.AutoHide.WhitelistProcesses) == 0 {
		t.Fatalf("legacy backup must keep default autoHide whitelist")
	}

	newerPath := filepath.Join(t.TempDir(), "newer-autohide.json")
	newerJSON := `{
  "format": "maidoro-backup",
  "version": 1,
  "exportedAt": "2026-12-22T00:00:00Z",
  "settings": {
    "focusMinutes": 25,
    "shortBreakMinutes": 5,
    "longBreakMinutes": 15,
    "roundsBeforeLongBreak": 4,
    "soundEnabled": true,
    "soundVolume": 0.7,
    "activeTheme": "pink-maid",
    "autoHide": {
      "hidePet": false,
      "muteSound": true,
      "detectFullscreen": false,
      "whitelistProcesses": ["obs64.exe"]
    }
  },
  "windowState": {"scale": 1},
  "records": []
}`
	if err := os.WriteFile(newerPath, []byte(newerJSON), 0o644); err != nil {
		t.Fatalf("write newer backup: %v", err)
	}
	stNewer, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New newer: %v", err)
	}
	newer, err := stNewer.RestoreBackupFromFile(newerPath, "replace")
	if err != nil {
		t.Fatalf("restore newer autoHide: %v", err)
	}
	if newer.Settings.AutoHide.HidePet || !newer.Settings.AutoHide.MuteSound || newer.Settings.AutoHide.DetectFullscreen {
		t.Fatalf("newer backup autoHide flags not applied: %+v", newer.Settings.AutoHide)
	}
	if len(newer.Settings.AutoHide.WhitelistProcesses) != 1 || newer.Settings.AutoHide.WhitelistProcesses[0] != "obs64.exe" {
		t.Fatalf("newer backup whitelist not applied: %v", newer.Settings.AutoHide.WhitelistProcesses)
	}
}

func TestBreakGuideSettingsDefaultsNormalizeAndBackup(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	cfg, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if cfg.BreakGuide.Mode != BreakGuideModeOff || cfg.BreakGuide.Kind != BreakGuideKindBreathing {
		t.Fatalf("expected default breakGuide off/breathing, got %+v", cfg.BreakGuide)
	}

	cfg.BreakGuide = BreakGuideSettings{Mode: BreakGuideModeMask, Kind: BreakGuideKindEyeRest}
	if err := st.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings mask/eyeRest: %v", err)
	}
	loaded, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings after save: %v", err)
	}
	if loaded.BreakGuide.Mode != BreakGuideModeMask || loaded.BreakGuide.Kind != BreakGuideKindEyeRest {
		t.Fatalf("expected persisted mask/eyeRest, got %+v", loaded.BreakGuide)
	}

	loaded.BreakGuide = BreakGuideSettings{Mode: "fullscreen", Kind: "stretch"}
	if err := st.SaveSettings(loaded); err != nil {
		t.Fatalf("SaveSettings invalid: %v", err)
	}
	normalized, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings after invalid: %v", err)
	}
	if normalized.BreakGuide.Mode != BreakGuideModeOff || normalized.BreakGuide.Kind != BreakGuideKindBreathing {
		t.Fatalf("expected invalid mode/kind normalized to default off/breathing, got %+v", normalized.BreakGuide)
	}

	legacyJSON := `{"focusMinutes":25,"shortBreakMinutes":5,"longBreakMinutes":15,"roundsBeforeLongBreak":4,"soundEnabled":true,"soundVolume":0.7,"activeTheme":"pink-maid"}`
	legacyDir := t.TempDir()
	stLegacy, err := New(legacyDir)
	if err != nil {
		t.Fatalf("New legacy: %v", err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, settingsFileName), []byte(legacyJSON), 0o644); err != nil {
		t.Fatalf("write legacy settings: %v", err)
	}
	legacyCfg, err := stLegacy.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings missing breakGuide: %v", err)
	}
	if legacyCfg.BreakGuide.Mode != BreakGuideModeOff || legacyCfg.BreakGuide.Kind != BreakGuideKindBreathing {
		t.Fatalf("legacy JSON missing breakGuide should default to off/breathing, got %+v", legacyCfg.BreakGuide)
	}

	exportCfg, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings before export: %v", err)
	}
	exportCfg.BreakGuide = BreakGuideSettings{Mode: BreakGuideModeCard, Kind: BreakGuideKindBreathing}
	if err := st.SaveSettings(exportCfg); err != nil {
		t.Fatalf("SaveSettings card before export: %v", err)
	}
	backupPath := filepath.Join(t.TempDir(), "maidoro-backup.json")
	if _, err := st.ExportBackupToFile(backupPath); err != nil {
		t.Fatalf("ExportBackupToFile: %v", err)
	}
	raw, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if !bytes.Contains(raw, []byte(`"breakGuide"`)) || !bytes.Contains(raw, []byte(`"card"`)) {
		t.Fatalf("export missing breakGuide card: %s", raw)
	}

	stRestore, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New restore: %v", err)
	}
	res, err := stRestore.RestoreBackupFromFile(backupPath, "replace")
	if err != nil {
		t.Fatalf("restore with breakGuide: %v", err)
	}
	if res.Settings.BreakGuide.Mode != BreakGuideModeCard || res.Settings.BreakGuide.Kind != BreakGuideKindBreathing {
		t.Fatalf("restore should apply breakGuide, got %+v", res.Settings.BreakGuide)
	}

	legacyBackupPath := filepath.Join(t.TempDir(), "legacy-no-breakguide.json")
	legacyBackup := `{
  "format": "maidoro-backup",
  "version": 1,
  "exportedAt": "2026-12-01T00:00:00Z",
  "settings": {
    "focusMinutes": 25,
    "shortBreakMinutes": 5,
    "longBreakMinutes": 15,
    "roundsBeforeLongBreak": 4,
    "soundEnabled": true,
    "soundVolume": 0.7,
    "activeTheme": "pink-maid"
  },
  "windowState": {"scale": 1},
  "records": []
}`
	if err := os.WriteFile(legacyBackupPath, []byte(legacyBackup), 0o644); err != nil {
		t.Fatalf("write legacy backup: %v", err)
	}
	stLegacyBackup, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New legacy backup: %v", err)
	}
	legacyRes, err := stLegacyBackup.RestoreBackupFromFile(legacyBackupPath, "replace")
	if err != nil {
		t.Fatalf("restore legacy without breakGuide: %v", err)
	}
	if legacyRes.Settings.BreakGuide.Mode != BreakGuideModeOff || legacyRes.Settings.BreakGuide.Kind != BreakGuideKindBreathing {
		t.Fatalf("legacy backup must keep default breakGuide off/breathing, got %+v", legacyRes.Settings.BreakGuide)
	}
}

func TestSoundExperienceSettingsNormalizeAndLegacy(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	cfg, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if cfg.Ambient.TickingEnabled || cfg.Ambient.TickingVolume != 0.35 || cfg.Ambient.CustomTrackVolume != 0.6 {
		t.Fatalf("unexpected default ambient sound fields: %+v", cfg.Ambient)
	}
	if cfg.Ambient.CustomTrackPath != "" || cfg.Ambient.CustomTrackName != "" {
		t.Fatalf("expected empty custom track by default, got %+v", cfg.Ambient)
	}
	if cfg.SoundFadeIn || cfg.SoundFadeInSec != 2.0 {
		t.Fatalf("expected default soundFadeIn=false / 2.0s, got fadeIn=%v sec=%v", cfg.SoundFadeIn, cfg.SoundFadeInSec)
	}

	legacyJSON := `{"focusMinutes":25,"shortBreakMinutes":5,"longBreakMinutes":15,"roundsBeforeLongBreak":4,"soundEnabled":true,"soundVolume":0.7,"activeTheme":"pink-maid"}`
	legacyDir := t.TempDir()
	stLegacy, err := New(legacyDir)
	if err != nil {
		t.Fatalf("New legacy: %v", err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, settingsFileName), []byte(legacyJSON), 0o644); err != nil {
		t.Fatalf("write legacy settings: %v", err)
	}
	legacyCfg, err := stLegacy.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings legacy: %v", err)
	}
	if legacyCfg.Ambient.TickingEnabled || legacyCfg.Ambient.TickingVolume != 0.35 || legacyCfg.Ambient.CustomTrackVolume != 0.6 {
		t.Fatalf("legacy JSON missing sound fields should default ticking/custom volumes, got %+v", legacyCfg.Ambient)
	}
	if legacyCfg.SoundFadeIn || legacyCfg.SoundFadeInSec != 2.0 {
		t.Fatalf("legacy JSON missing soundFadeIn should default false/2.0, got fadeIn=%v sec=%v", legacyCfg.SoundFadeIn, legacyCfg.SoundFadeInSec)
	}

	zeroVolJSON := `{
  "focusMinutes": 25,
  "shortBreakMinutes": 5,
  "longBreakMinutes": 15,
  "roundsBeforeLongBreak": 4,
  "soundEnabled": true,
  "soundVolume": 0.7,
  "activeTheme": "pink-maid",
  "ambient": {
    "enabled": true,
    "followFocus": true,
    "master": 0.55,
    "tracks": {"rain": 0.65, "fireplace": 0, "wind": 0, "cafe": 0, "pink": 0},
    "tickingEnabled": true,
    "tickingVolume": 0,
    "customTrackVolume": 0
  },
  "soundFadeIn": true,
  "soundFadeInSec": 0
}`
	zeroDir := t.TempDir()
	stZero, err := New(zeroDir)
	if err != nil {
		t.Fatalf("New zero: %v", err)
	}
	if err := os.WriteFile(filepath.Join(zeroDir, settingsFileName), []byte(zeroVolJSON), 0o644); err != nil {
		t.Fatalf("write zero volume settings: %v", err)
	}
	zeroCfg, err := stZero.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings zero volumes: %v", err)
	}
	if !zeroCfg.Ambient.TickingEnabled || zeroCfg.Ambient.TickingVolume != 0 || zeroCfg.Ambient.CustomTrackVolume != 0 {
		t.Fatalf("explicit 0 volumes must remain 0, got %+v", zeroCfg.Ambient)
	}
	if !zeroCfg.SoundFadeIn || zeroCfg.SoundFadeInSec != 2.0 {
		t.Fatalf("soundFadeInSec<=0 should normalize to 2.0, got fadeIn=%v sec=%v", zeroCfg.SoundFadeIn, zeroCfg.SoundFadeInSec)
	}

	cfg.Ambient.TickingEnabled = true
	cfg.Ambient.TickingVolume = 1.8
	cfg.Ambient.CustomTrackVolume = -0.2
	customPath := filepath.Join("sounds", "Rain Loop.MP3")
	cfg.Ambient.CustomTrackPath = "  " + customPath + "  "
	cfg.Ambient.CustomTrackName = "ignored"
	cfg.SoundFadeIn = true
	cfg.SoundFadeInSec = 3.14
	if err := st.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings clamp: %v", err)
	}
	loaded, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings after clamp: %v", err)
	}
	if !loaded.Ambient.TickingEnabled || loaded.Ambient.TickingVolume != 1 || loaded.Ambient.CustomTrackVolume != 0 {
		t.Fatalf("expected clamped ticking/custom volumes, got %+v", loaded.Ambient)
	}
	if loaded.Ambient.CustomTrackPath != customPath || loaded.Ambient.CustomTrackName != "Rain Loop.MP3" {
		t.Fatalf("expected trimmed path and derived name, got path=%q name=%q", loaded.Ambient.CustomTrackPath, loaded.Ambient.CustomTrackName)
	}
	if !loaded.SoundFadeIn || loaded.SoundFadeInSec != 3.1 {
		t.Fatalf("expected soundFadeInSec rounded to 1 decimal, got %v", loaded.SoundFadeInSec)
	}

	loaded.Ambient.CustomTrackPath = filepath.Join("music", "secret.exe")
	loaded.Ambient.CustomTrackName = "secret.exe"
	loaded.SoundFadeInSec = 9.9
	if err := st.SaveSettings(loaded); err != nil {
		t.Fatalf("SaveSettings invalid ext: %v", err)
	}
	stripped, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings invalid ext: %v", err)
	}
	if stripped.Ambient.CustomTrackPath != "" || stripped.Ambient.CustomTrackName != "" {
		t.Fatalf("invalid custom audio extension must clear path and name, got %+v", stripped.Ambient)
	}
	if stripped.SoundFadeInSec != 5.0 {
		t.Fatalf("expected soundFadeInSec clamped to 5.0, got %v", stripped.SoundFadeInSec)
	}

	stripped.SoundFadeInSec = math.NaN()
	if err := st.SaveSettings(stripped); err != nil {
		t.Fatalf("SaveSettings NaN fade: %v", err)
	}
	nanCfg, err := st.LoadSettings()
	if err != nil || nanCfg.SoundFadeInSec != 2.0 {
		t.Fatalf("expected NaN soundFadeInSec to default to 2.0, got %v err=%v", nanCfg.SoundFadeInSec, err)
	}

	if !IsAllowedCustomAudioExt("room.flac") || !IsAllowedCustomAudioExt("A.OGG") || IsAllowedCustomAudioExt("x.m4a") {
		t.Fatalf("IsAllowedCustomAudioExt mismatch")
	}
}

func TestFocusProfilesDefaultsMigrationAndApply(t *testing.T) {
	t.Run("fresh store has default profiles", func(t *testing.T) {
		st, err := New(t.TempDir())
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		cfg, err := st.LoadSettings()
		if err != nil {
			t.Fatalf("LoadSettings: %v", err)
		}
		if cfg.ActiveProfileID != "" {
			t.Fatalf("expected empty ActiveProfileID, got %q", cfg.ActiveProfileID)
		}
		defs := DefaultFocusProfiles()
		if len(cfg.Profiles) != len(defs) {
			t.Fatalf("expected %d default profiles, got %d", len(defs), len(cfg.Profiles))
		}
		for i, want := range defs {
			got := cfg.Profiles[i]
			if got.ID != want.ID || got.Name != want.Name || got.TimerMode != want.TimerMode ||
				got.FocusMinutes != want.FocusMinutes || got.Tag != want.Tag ||
				got.FocusGuardEnabled != want.FocusGuardEnabled {
				t.Fatalf("profile[%d] mismatch: %+v vs %+v", i, got, want)
			}
		}
	})

	t.Run("legacy json without profiles migrates to defaults", func(t *testing.T) {
		dir := t.TempDir()
		legacy := `{"focusMinutes":30,"timerMode":"countdown","activeTheme":"pink-maid"}`
		if err := os.WriteFile(filepath.Join(dir, settingsFileName), []byte(legacy), 0o644); err != nil {
			t.Fatalf("write legacy: %v", err)
		}
		st, err := New(dir)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		cfg, err := st.LoadSettings()
		if err != nil {
			t.Fatalf("LoadSettings: %v", err)
		}
		if cfg.FocusMinutes != 30 {
			t.Fatalf("expected focusMinutes=30 preserved, got %d", cfg.FocusMinutes)
		}
		if cfg.ActiveProfileID != "" {
			t.Fatalf("expected empty ActiveProfileID after legacy migrate, got %q", cfg.ActiveProfileID)
		}
		if len(cfg.Profiles) != 3 {
			t.Fatalf("expected default profiles on missing key, got %d", len(cfg.Profiles))
		}
		if cfg.Profiles[0].ID != ProfileIDBuiltinCoding {
			t.Fatalf("expected builtin-coding first, got %+v", cfg.Profiles[0])
		}
	})

	t.Run("explicit empty profiles stays empty", func(t *testing.T) {
		dir := t.TempDir()
		raw := `{"focusMinutes":25,"profiles":[]}`
		if err := os.WriteFile(filepath.Join(dir, settingsFileName), []byte(raw), 0o644); err != nil {
			t.Fatalf("write empty profiles: %v", err)
		}
		st, err := New(dir)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		cfg, err := st.LoadSettings()
		if err != nil {
			t.Fatalf("LoadSettings: %v", err)
		}
		if len(cfg.Profiles) != 0 {
			t.Fatalf("explicit empty profiles must not resurrect defaults, got %+v", cfg.Profiles)
		}
	})
}

func TestFocusProfileNormalization(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	cfg := DefaultSettings()
	cfg.ActiveProfileID = "missing-id"
	cfg.Profiles = []FocusProfile{
		{
			ID:                    "  keep-me  ",
			Name:                  "  深度工作  ",
			TimerMode:             "nope",
			FocusMinutes:          999,
			ShortBreakMinutes:     0,
			LongBreakMinutes:      -3,
			RoundsBeforeLongBreak: 99,
			Tag:                   "  编码  ",
			Ambient: FocusProfileAmbient{
				Tracks: map[string]float64{"rain": 1.8, "unknown": 0.9, "cafe": -0.2},
			},
		},
		{ID: "empty-name", Name: "   "},
		{ID: "", Name: "no-id"},
		{ID: "keep-me", Name: "duplicate"},
		{ID: "second", Name: "第二"},
	}
	for i := 0; i < 20; i++ {
		cfg.Profiles = append(cfg.Profiles, FocusProfile{
			ID:   fmt.Sprintf("extra-%d", i),
			Name: fmt.Sprintf("extra-%d", i),
		})
	}
	if err := st.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	loaded, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if loaded.ActiveProfileID != "" {
		t.Fatalf("dangling ActiveProfileID should be cleared, got %q", loaded.ActiveProfileID)
	}
	if len(loaded.Profiles) != maxProfileCount {
		t.Fatalf("expected cap %d, got %d", maxProfileCount, len(loaded.Profiles))
	}
	first := loaded.Profiles[0]
	if first.ID != "keep-me" || first.Name != "深度工作" {
		t.Fatalf("unexpected first profile: %+v", first)
	}
	if first.TimerMode != TimerModeCountdown || first.FocusMinutes != 180 ||
		first.ShortBreakMinutes != 5 || first.LongBreakMinutes != 15 ||
		first.RoundsBeforeLongBreak != 12 || first.Tag != "编码" {
		t.Fatalf("unexpected clamped durations/tag: %+v", first)
	}
	if _, ok := first.Ambient.Tracks["unknown"]; ok {
		t.Fatalf("unknown ambient track should be stripped: %+v", first.Ambient.Tracks)
	}
	if first.Ambient.Tracks["rain"] != 1 || first.Ambient.Tracks["cafe"] != 0 {
		t.Fatalf("unexpected clamped tracks: %+v", first.Ambient.Tracks)
	}
	if loaded.Profiles[1].ID != "second" {
		t.Fatalf("duplicate id should be dropped, got %+v", loaded.Profiles[1])
	}
}

func TestFocusProfilesBackupRoundTrip(t *testing.T) {
	src, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New src: %v", err)
	}
	cfg := DefaultSettings()
	cfg.ActiveProfileID = ProfileIDBuiltinReading
	cfg.Profiles = append(cfg.Profiles, FocusProfile{
		ID:                    "custom-night",
		Name:                  "夜读",
		TimerMode:             TimerModeCountdown,
		FocusMinutes:          40,
		ShortBreakMinutes:     8,
		LongBreakMinutes:      20,
		RoundsBeforeLongBreak: 3,
		Tag:                   "阅读",
		Ambient: FocusProfileAmbient{
			Enabled: true,
			Tracks:  map[string]float64{"rain": 0.2, "fireplace": 0.7, "wind": 0, "cafe": 0, "pink": 0},
		},
	})
	if err := src.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	backupPath := filepath.Join(t.TempDir(), "profiles-backup.json")
	if _, err := src.ExportBackupToFile(backupPath); err != nil {
		t.Fatalf("ExportBackupToFile: %v", err)
	}

	dst, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New dst: %v", err)
	}
	if _, err := dst.RestoreBackupFromFile(backupPath, "replace"); err != nil {
		t.Fatalf("RestoreBackupFromFile: %v", err)
	}
	loaded, err := dst.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if loaded.ActiveProfileID != ProfileIDBuiltinReading {
		t.Fatalf("ActiveProfileID not restored: %q", loaded.ActiveProfileID)
	}
	if len(loaded.Profiles) != 4 || loaded.Profiles[3].ID != "custom-night" || loaded.Profiles[3].FocusMinutes != 40 {
		t.Fatalf("profiles not restored: %+v", loaded.Profiles)
	}

	legacyPath := filepath.Join(t.TempDir(), "legacy-no-profiles.json")
	legacy := `{
  "format": "maidoro-backup",
  "version": 1,
  "exportedAt": "2026-12-22T00:00:00Z",
  "settings": {"focusMinutes": 33, "timerMode": "countdown"},
  "windowState": {"scale": 1},
  "records": []
}`
	if err := os.WriteFile(legacyPath, []byte(legacy), 0o644); err != nil {
		t.Fatalf("write legacy backup: %v", err)
	}
	legacyStore, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New legacy: %v", err)
	}
	if _, err := legacyStore.RestoreBackupFromFile(legacyPath, "replace"); err != nil {
		t.Fatalf("legacy restore should succeed: %v", err)
	}
	legacyCfg, err := legacyStore.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings after legacy restore: %v", err)
	}
	if legacyCfg.FocusMinutes != 33 {
		t.Fatalf("expected focusMinutes=33, got %d", legacyCfg.FocusMinutes)
	}
	if len(legacyCfg.Profiles) != 3 {
		t.Fatalf("legacy backup without profiles should inherit defaults, got %d", len(legacyCfg.Profiles))
	}
}

func TestApplyFocusProfileAtomicAndIsolation(t *testing.T) {
	cfg := DefaultSettings()
	cfg.TimerMode = TimerModeCountdown
	cfg.FocusMinutes = 25
	cfg.ShortBreakMinutes = 5
	cfg.LongBreakMinutes = 15
	cfg.RoundsBeforeLongBreak = 4
	cfg.ActiveTag = ""
	cfg.Tags = []string{"工作", "学习"}
	cfg.Ambient.Enabled = false
	cfg.Ambient.FollowFocus = true
	cfg.Ambient.Master = 0.005
	cfg.Ambient.CustomTrackPath = `C:\music\room.wav`
	cfg.Ambient.CustomTrackName = "room.wav"
	cfg.Ambient.CustomTrackVolume = 0.4
	cfg.Ambient.TickingEnabled = true
	cfg.Ambient.TickingVolume = 0.2
	cfg.Ambient.Tracks = map[string]float64{"rain": 0.1, "fireplace": 0, "wind": 0, "cafe": 0, "pink": 0}
	cfg.FocusGuard.Enabled = false
	cfg.FocusGuard.SoundAlert = true
	cfg.FocusGuard.Processes = []string{"steam.exe"}
	cfg.FocusGuard.TitleKeywords = []string{"youtube"}
	cfg.ActiveTheme = "pink-casual"
	cfg.HotkeyToggle = "Ctrl+Shift+P"

	next, prof, ok := ApplyFocusProfile(cfg, ProfileIDBuiltinCoding)
	if !ok {
		t.Fatal("expected builtin-coding to apply")
	}
	if prof.ID != ProfileIDBuiltinCoding || next.ActiveProfileID != ProfileIDBuiltinCoding {
		t.Fatalf("active profile not set: prof=%+v next=%q", prof, next.ActiveProfileID)
	}
	if next.TimerMode != TimerModeCountdown || next.FocusMinutes != 50 ||
		next.ShortBreakMinutes != 10 || next.LongBreakMinutes != 20 ||
		next.RoundsBeforeLongBreak != 4 {
		t.Fatalf("durations/mode not applied: %+v", next)
	}
	if next.ActiveTag != "编码" {
		t.Fatalf("activeTag=%q", next.ActiveTag)
	}
	foundTag := false
	for _, tag := range next.Tags {
		if tag == "编码" {
			foundTag = true
			break
		}
	}
	if !foundTag {
		t.Fatalf("missing tag should be appended, got %v", next.Tags)
	}
	if !next.Ambient.Enabled || !next.FocusGuard.Enabled {
		t.Fatalf("ambient/guard enable not applied: ambient=%v guard=%v", next.Ambient.Enabled, next.FocusGuard.Enabled)
	}
	if math.Abs(next.Ambient.Tracks["rain"]-0.65) > 0.001 {
		t.Fatalf("tracks not applied: %+v", next.Ambient.Tracks)
	}
	if next.Ambient.TickingEnabled {
		t.Fatal("tickingEnabled should come from profile (false)")
	}
	if next.Ambient.Master != 0.55 {
		t.Fatalf("master <=0.01 should bump to 0.55, got %v", next.Ambient.Master)
	}
	if next.Ambient.FollowFocus != true || next.Ambient.CustomTrackPath == "" ||
		next.Ambient.CustomTrackName != "room.wav" || next.Ambient.TickingVolume != 0.2 {
		t.Fatalf("unrelated ambient prefs mutated: %+v", next.Ambient)
	}
	if !next.FocusGuard.SoundAlert || len(next.FocusGuard.Processes) != 1 ||
		next.FocusGuard.Processes[0] != "steam.exe" || next.FocusGuard.TitleKeywords[0] != "youtube" {
		t.Fatalf("focusGuard extras mutated: %+v", next.FocusGuard)
	}
	if next.ActiveTheme != "pink-casual" || next.HotkeyToggle != "Ctrl+Shift+P" {
		t.Fatalf("unrelated settings mutated: theme=%q hotkey=%q", next.ActiveTheme, next.HotkeyToggle)
	}

	next.Ambient.Tracks["rain"] = 0.11
	next.FocusMinutes = 99
	idx := profileIndexByID(next.Profiles, ProfileIDBuiltinCoding)
	if idx < 0 {
		t.Fatal("applied profile missing from list")
	}
	saved := next.Profiles[idx]
	if saved.FocusMinutes != 50 || math.Abs(saved.Ambient.Tracks["rain"]-0.65) > 0.001 {
		t.Fatalf("mutating applied settings mutated saved profile: %+v", saved)
	}

	if _, _, ok := ApplyFocusProfile(cfg, "no-such"); ok {
		t.Fatal("missing profile should return false")
	}

	cfg.Ambient.Master = 0.8
	kept, _, ok := ApplyFocusProfile(cfg, ProfileIDBuiltinReading)
	if !ok {
		t.Fatal("expected builtin-reading")
	}
	if kept.Ambient.Master != 0.8 {
		t.Fatalf("master >0.01 must be preserved, got %v", kept.Ambient.Master)
	}
	if kept.FocusGuard.Enabled {
		t.Fatal("reading profile should leave guard disabled")
	}
}

func TestConcurrentReadersDoNotBlockDuringSlowDiskWrite(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = st.Flush() })

	now := time.Date(2026, 12, 22, 15, 0, 0, 0, time.Local)
	writeStarted := make(chan struct{})
	releaseWrite := make(chan struct{})
	var startedOnce sync.Once

	st.writeJSONFn = func(targetPath string, v any) error {
		if filepath.Base(targetPath) == recordsFileName {
			startedOnce.Do(func() { close(writeStarted) })
			<-releaseWrite
		}
		return writeJSONAtomic(targetPath, v)
	}

	if err := st.AppendRecord(Record{
		ID:             "slow-disk-1",
		StartedAt:      now.Add(-25 * time.Minute),
		EndedAt:        now,
		Phase:          PhaseFocus,
		PlannedSeconds: 1500,
		ActualSeconds:  1500,
		Completed:      true,
		Mode:           TimerModeCountdown,
		Tag:            "coding",
	}); err != nil {
		t.Fatalf("AppendRecord: %v", err)
	}

	select {
	case <-writeStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for background disk write to start")
	}

	// While writeJSONAtomic is blocked, concurrent readers must complete promptly
	// without waiting for disk I/O (would deadlock if Store.mu were held during write).
	readDone := make(chan error, 1)
	go func() {
		recs, err := st.LoadRecords()
		if err != nil {
			readDone <- fmt.Errorf("LoadRecords: %w", err)
			return
		}
		if len(recs) != 1 || recs[0].ID != "slow-disk-1" {
			readDone <- fmt.Errorf("unexpected records: %+v", recs)
			return
		}
		stats, err := st.Stats(now, 30)
		if err != nil {
			readDone <- fmt.Errorf("Stats: %w", err)
			return
		}
		if stats.Today.CompletedRounds != 1 || stats.Today.FocusSeconds != 1500 {
			readDone <- fmt.Errorf("unexpected stats.Today: %+v", stats.Today)
			return
		}
		if _, err := st.TodaySummary(now); err != nil {
			readDone <- fmt.Errorf("TodaySummary: %w", err)
			return
		}
		if _, err := st.BondSummary(now); err != nil {
			readDone <- fmt.Errorf("BondSummary: %w", err)
			return
		}
		readDone <- nil
	}()

	select {
	case err := <-readDone:
		if err != nil {
			close(releaseWrite)
			t.Fatal(err)
		}
	case <-time.After(500 * time.Millisecond):
		close(releaseWrite)
		t.Fatal("concurrent Stats/LoadRecords blocked while slow disk write was in progress")
	}

	close(releaseWrite)
	if err := st.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	reopened, err := New(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	recs, err := reopened.LoadRecords()
	if err != nil || len(recs) != 1 || recs[0].ID != "slow-disk-1" {
		t.Fatalf("reopened records: %+v err=%v", recs, err)
	}
}

func TestBackgroundFlushRetainsDirtyOnErrorAndRetriesOnFlush(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = st.Flush() })

	var failWrites atomic.Bool
	failWrites.Store(true)
	simErr := errors.New("simulated transient disk failure")
	st.writeJSONFn = func(targetPath string, v any) error {
		if failWrites.Load() {
			return simErr
		}
		return writeJSONAtomic(targetPath, v)
	}

	now := time.Date(2026, 12, 22, 16, 0, 0, 0, time.Local)
	if err := st.AppendRecord(Record{
		ID:            "retry-1",
		StartedAt:     now.Add(-25 * time.Minute),
		EndedAt:       now,
		Phase:         PhaseFocus,
		ActualSeconds: 1500,
		Completed:     true,
	}); err != nil {
		t.Fatalf("AppendRecord: %v", err)
	}

	if err := st.Flush(); !errors.Is(err, simErr) {
		t.Fatalf("expected simulated flush error, got %v", err)
	}

	// Dirty state must still be retained; once disk recovers, Flush persists the update.
	failWrites.Store(false)
	if err := st.Flush(); err != nil {
		t.Fatalf("retry Flush: %v", err)
	}

	reopened, err := New(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	recs, err := reopened.LoadRecords()
	if err != nil || len(recs) != 1 || recs[0].ID != "retry-1" {
		t.Fatalf("expected persisted record after retry, got %+v err=%v", recs, err)
	}
}

func TestSummarizeFocusCompletionMatchesIndividualQueries(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 22, 23, 30, 0, 0, loc)

	records := []Record{
		{ID: "r1", StartedAt: now.AddDate(0, 0, -6).Add(-25 * time.Minute), EndedAt: now.AddDate(0, 0, -6), Phase: PhaseFocus, ActualSeconds: 1500, Completed: true, Mode: TimerModeCountdown},
		{ID: "r2", StartedAt: now.AddDate(0, 0, -5).Add(-25 * time.Minute), EndedAt: now.AddDate(0, 0, -5), Phase: PhaseFocus, ActualSeconds: 1500, Completed: true, Mode: TimerModeCountdown},
		{ID: "r3", StartedAt: now.AddDate(0, 0, -4).Add(-25 * time.Minute), EndedAt: now.AddDate(0, 0, -4), Phase: PhaseFocus, ActualSeconds: 1500, Completed: true, Mode: TimerModeCountdown},
		{ID: "r4", StartedAt: now.AddDate(0, 0, -3).Add(-25 * time.Minute), EndedAt: now.AddDate(0, 0, -3), Phase: PhaseFocus, ActualSeconds: 1500, Completed: true, Mode: TimerModeCountdown},
		{ID: "r5", StartedAt: now.AddDate(0, 0, -2).Add(-25 * time.Minute), EndedAt: now.AddDate(0, 0, -2), Phase: PhaseFocus, ActualSeconds: 1500, Completed: true, Mode: TimerModeCountdown},
		{ID: "r6", StartedAt: now.AddDate(0, 0, -1).Add(-25 * time.Minute), EndedAt: now.AddDate(0, 0, -1), Phase: PhaseFocus, ActualSeconds: 1500, Completed: true, Mode: TimerModeCountdown},
		{ID: "r7", StartedAt: now.Add(-65 * time.Minute), EndedAt: now.Add(-5 * time.Minute), Phase: PhaseFocus, ActualSeconds: 3600, Completed: true, Mode: TimerModeStopwatch},
		{ID: "r8", StartedAt: now.Add(-5 * time.Minute), EndedAt: now, Phase: PhaseShortBreak, ActualSeconds: 300, Completed: true, Mode: TimerModeCountdown},
	}

	stCombined, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New combined: %v", err)
	}
	t.Cleanup(func() { _ = stCombined.Flush() })

	stRef, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New ref: %v", err)
	}
	t.Cleanup(func() { _ = stRef.Flush() })

	for _, rec := range records {
		if err := stCombined.AppendRecord(rec); err != nil {
			t.Fatalf("AppendRecord combined: %v", err)
		}
		if err := stRef.AppendRecord(rec); err != nil {
			t.Fatalf("AppendRecord ref: %v", err)
		}
	}

	got, err := stCombined.SummarizeFocusCompletion(now)
	if err != nil {
		t.Fatalf("SummarizeFocusCompletion: %v", err)
	}
	wantBond, err := stRef.BondSummary(now)
	if err != nil {
		t.Fatalf("BondSummary: %v", err)
	}
	wantToday, err := stRef.TodaySummary(now)
	if err != nil {
		t.Fatalf("TodaySummary: %v", err)
	}
	wantNewly, err := stRef.CheckAndAcknowledgeAchievements(now)
	if err != nil {
		t.Fatalf("CheckAndAcknowledgeAchievements: %v", err)
	}

	if !reflect.DeepEqual(got.Bond, wantBond) {
		t.Fatalf("Bond mismatch:\ngot:  %+v\nwant: %+v", got.Bond, wantBond)
	}
	if !reflect.DeepEqual(got.Today, wantToday) {
		t.Fatalf("Today mismatch:\ngot:  %+v\nwant: %+v", got.Today, wantToday)
	}
	if !reflect.DeepEqual(got.NewlyUnlockedBadges, wantNewly) {
		t.Fatalf("NewlyUnlockedBadges mismatch:\ngot:  %+v\nwant: %+v", got.NewlyUnlockedBadges, wantNewly)
	}

	stCombined.mu.RLock()
	bondCached := stCombined.bondCache.valid
	achDirtyGenBefore := stCombined.dirtyGen[persistAchievements]
	stCombined.mu.RUnlock()
	if !bondCached {
		t.Fatal("expected SummarizeFocusCompletion to populate bondCache")
	}
	if achDirtyGenBefore == 0 {
		t.Fatal("expected achievements.json to be marked dirty when new badges unlock")
	}

	// Second call with no new unlocks must not mark achievements.json dirty again.
	got2, err := stCombined.SummarizeFocusCompletion(now)
	if err != nil {
		t.Fatalf("second SummarizeFocusCompletion: %v", err)
	}
	if len(got2.NewlyUnlockedBadges) != 0 {
		t.Fatalf("expected no newly unlocked badges on second call, got %+v", got2.NewlyUnlockedBadges)
	}
	stCombined.mu.RLock()
	achDirtyGenAfter := stCombined.dirtyGen[persistAchievements]
	stCombined.mu.RUnlock()
	if achDirtyGenAfter != achDirtyGenBefore {
		t.Fatalf("achievements dirtyGen changed without new unlocks: %d -> %d", achDirtyGenBefore, achDirtyGenAfter)
	}
}
