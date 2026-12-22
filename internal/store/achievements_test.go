package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestSummarizeAchievementsDerivationsAndBoundaries(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 22, 16, 0, 0, 0, loc)

	focusAt := func(id string, at time.Time, actualSec int, completed bool, mode string) Record {
		return Record{
			ID:             id,
			StartedAt:      at.Add(-time.Duration(actualSec) * time.Second),
			EndedAt:        at,
			Phase:          PhaseFocus,
			PlannedSeconds: actualSec,
			ActualSeconds:  actualSec,
			Completed:      completed,
			Mode:           mode,
		}
	}

	recs := []Record{
		focusAt("late", time.Date(2026, 12, 20, 22, 59, 0, 0, loc), 1500, true, TimerModeCountdown),
		focusAt("night-start", time.Date(2026, 12, 20, 23, 0, 0, 0, loc), 1500, true, TimerModeCountdown),
		focusAt("pre-morning", time.Date(2026, 12, 21, 4, 59, 0, 0, loc), 1500, true, TimerModeCountdown),
		focusAt("morning-start", time.Date(2026, 12, 21, 5, 0, 0, 0, loc), 1500, true, TimerModeCountdown),
		focusAt("morning-end", time.Date(2026, 12, 21, 10, 59, 0, 0, loc), 1500, true, TimerModeCountdown),
		focusAt("after-morning", time.Date(2026, 12, 21, 11, 0, 0, 0, loc), 1500, true, TimerModeCountdown),
		focusAt("cd-60", time.Date(2026, 12, 21, 15, 0, 0, 0, loc), 3600, true, TimerModeCountdown),
		focusAt("sw-59", time.Date(2026, 12, 21, 16, 0, 0, 0, loc), 3599, true, TimerModeStopwatch),
		focusAt("sw-60", time.Date(2026, 12, 21, 18, 0, 0, 0, loc), 3600, true, TimerModeStopwatch),
		focusAt("incomplete", time.Date(2026, 12, 21, 19, 0, 0, 0, loc), 1500, false, TimerModeCountdown),
	}

	got := byAchievementID(SummarizeAchievements(recs, now))
	if a := got[AchievementFirstFocus]; !a.Unlocked || a.Progress != 1 || a.UnlockedAt != "2026-12-20" {
		t.Fatalf("first_focus: %+v", a)
	}
	if a := got[AchievementNightOwl]; !a.Unlocked || a.Progress != 1 || a.UnlockedAt != "2026-12-20" {
		t.Fatalf("night_owl: %+v", a)
	}
	if a := got[AchievementMorningReader]; a.Unlocked || a.Progress != 2 || a.Target != 5 {
		t.Fatalf("morning_reader progress: %+v", a)
	}
	if a := got[AchievementDeepFlow]; !a.Unlocked || a.Progress != 60 || a.UnlockedAt != "2026-12-21" {
		t.Fatalf("deep_flow: %+v", a)
	}

	mornings := make([]Record, 0, 5)
	for i := 0; i < 5; i++ {
		at := time.Date(2026, 12, 10+i, 6, 0, 0, 0, loc)
		mornings = append(mornings, focusAt("m"+string(rune('a'+i)), at, 1500, true, TimerModeCountdown))
	}
	got = byAchievementID(SummarizeAchievements(mornings, now))
	if a := got[AchievementMorningReader]; !a.Unlocked || a.Progress != 5 || a.UnlockedAt != "2026-12-14" {
		t.Fatalf("morning_reader unlock: %+v", a)
	}

	// Unsorted records must still use chronological dates.
	shuffled := []Record{
		focusAt("c", time.Date(2026, 12, 19, 9, 0, 0, 0, loc), 1500, true, ""),
		focusAt("a", time.Date(2026, 12, 1, 9, 0, 0, 0, loc), 1500, true, ""),
		focusAt("b", time.Date(2026, 12, 10, 9, 0, 0, 0, loc), 1500, true, ""),
	}
	got = byAchievementID(SummarizeAchievements(shuffled, now))
	if a := got[AchievementFirstFocus]; a.UnlockedAt != "2026-12-01" {
		t.Fatalf("unsorted first_focus date: %+v", a)
	}
	if shuffled[0].ID != "c" {
		t.Fatalf("SummarizeAchievements mutated caller slice")
	}

	// First 7-day streak date, not a later longer streak.
	var streakRecs []Record
	for i := 0; i < 7; i++ {
		at := time.Date(2026, 11, 1+i, 12, 0, 0, 0, loc)
		streakRecs = append(streakRecs, focusAt("s1-"+at.Format("02"), at, 60, true, ""))
	}
	for i := 0; i < 10; i++ {
		at := time.Date(2026, 12, 1+i, 12, 0, 0, 0, loc)
		streakRecs = append(streakRecs, focusAt("s2-"+at.Format("02"), at, 60, true, ""))
	}
	got = byAchievementID(SummarizeAchievements(streakRecs, now))
	if a := got[AchievementStreak7]; !a.Unlocked || a.Progress != 7 || a.UnlockedAt != "2026-11-07" {
		t.Fatalf("streak_7 first run: %+v", a)
	}

	century := make([]Record, 0, 100)
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, loc)
	for i := 0; i < 100; i++ {
		century = append(century, focusAt("c"+strconv.Itoa(i), start.AddDate(0, 0, i), 1500, true, ""))
	}
	got = byAchievementID(SummarizeAchievements(century, now))
	if a := got[AchievementCenturyFocus]; !a.Unlocked || a.Progress != 100 || a.UnlockedAt != "2026-04-10" {
		t.Fatalf("century_focus: %+v", a)
	}
}

func TestSyncAndAcknowledgeAchievementsUpgradeVsNewUser(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, loc)
	end := time.Date(2026, 12, 20, 9, 0, 0, 0, loc)

	oldDir := t.TempDir()
	oldStore, err := New(oldDir)
	if err != nil {
		t.Fatalf("New old: %v", err)
	}
	if err := oldStore.AppendRecord(Record{
		ID:            "legacy-1",
		StartedAt:     end.Add(-25 * time.Minute),
		EndedAt:       end,
		Phase:         PhaseFocus,
		ActualSeconds: 1500,
		Completed:     true,
	}); err != nil {
		t.Fatalf("AppendRecord: %v", err)
	}
	if _, err := os.Stat(filepath.Join(oldDir, achievementsFileName)); !os.IsNotExist(err) {
		t.Fatalf("achievements.json should not exist yet, err=%v", err)
	}
	if err := oldStore.SyncAchievementsOnStartup(now); err != nil {
		t.Fatalf("SyncAchievementsOnStartup old: %v", err)
	}
	seeded, err := oldStore.LoadAchievements()
	if err != nil {
		t.Fatalf("LoadAchievements: %v", err)
	}
	if len(seeded.Acknowledged) != 1 || seeded.Acknowledged[0] != AchievementFirstFocus {
		t.Fatalf("old user seed: %+v", seeded)
	}
	newly, err := oldStore.CheckAndAcknowledgeAchievements(now)
	if err != nil || len(newly) != 0 {
		t.Fatalf("old user should not popup, newly=%+v err=%v", newly, err)
	}

	newDir := t.TempDir()
	newStore, err := New(newDir)
	if err != nil {
		t.Fatalf("New new: %v", err)
	}
	if err := newStore.SyncAchievementsOnStartup(now); err != nil {
		t.Fatalf("SyncAchievementsOnStartup new: %v", err)
	}
	empty, err := newStore.LoadAchievements()
	if err != nil || len(empty.Acknowledged) != 0 {
		t.Fatalf("new user acknowledged should be empty: %+v err=%v", empty, err)
	}
	if err := newStore.AppendRecord(Record{
		ID:            "fresh-1",
		StartedAt:     now.Add(-25 * time.Minute),
		EndedAt:       now,
		Phase:         PhaseFocus,
		ActualSeconds: 1500,
		Completed:     true,
	}); err != nil {
		t.Fatalf("new AppendRecord: %v", err)
	}
	first, err := newStore.CheckAndAcknowledgeAchievements(now)
	if err != nil || len(first) != 1 || first[0].ID != AchievementFirstFocus || !first[0].Unlocked {
		t.Fatalf("new user first unlock: %+v err=%v", first, err)
	}
	again, err := newStore.CheckAndAcknowledgeAchievements(now)
	if err != nil || len(again) != 0 {
		t.Fatalf("unlock must not repeat: %+v err=%v", again, err)
	}
}

func TestBackupRestoreAchievementsAndLegacyCompat(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, loc)
	end := time.Date(2026, 12, 21, 9, 0, 0, 0, loc)

	src, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New src: %v", err)
	}
	if err := src.AppendRecord(Record{
		ID:            "focus-1",
		StartedAt:     end.Add(-25 * time.Minute),
		EndedAt:       end,
		Phase:         PhaseFocus,
		ActualSeconds: 1500,
		Completed:     true,
	}); err != nil {
		t.Fatalf("AppendRecord: %v", err)
	}
	if err := src.SyncAchievementsOnStartup(now); err != nil {
		t.Fatalf("sync src: %v", err)
	}

	backupPath := filepath.Join(t.TempDir(), "maidoro-backup.json")
	if _, err := src.ExportBackupToFile(backupPath); err != nil {
		t.Fatalf("ExportBackupToFile: %v", err)
	}
	raw, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	var bundle BackupData
	if err := json.Unmarshal(raw, &bundle); err != nil {
		t.Fatalf("parse backup: %v", err)
	}
	if bundle.Achievements == nil || len(bundle.Achievements.Acknowledged) != 1 ||
		bundle.Achievements.Acknowledged[0] != AchievementFirstFocus {
		t.Fatalf("export missing achievements: %+v", bundle.Achievements)
	}

	stMerge, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New merge: %v", err)
	}
	if err := stMerge.saveAchievementsLocked(AchievementState{Acknowledged: []string{AchievementNightOwl}}); err != nil {
		t.Fatalf("seed merge acknowledged: %v", err)
	}
	if _, err := stMerge.RestoreBackupFromFile(backupPath, "merge"); err != nil {
		t.Fatalf("merge restore: %v", err)
	}
	merged, err := stMerge.LoadAchievements()
	if err != nil {
		t.Fatalf("LoadAchievements merge: %v", err)
	}
	if len(merged.Acknowledged) != 2 ||
		merged.Acknowledged[0] != AchievementFirstFocus ||
		merged.Acknowledged[1] != AchievementNightOwl {
		t.Fatalf("merge acknowledged: %+v", merged)
	}

	stReplace, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New replace: %v", err)
	}
	if err := stReplace.saveAchievementsLocked(AchievementState{Acknowledged: []string{AchievementNightOwl}}); err != nil {
		t.Fatalf("seed replace acknowledged: %v", err)
	}
	if _, err := stReplace.RestoreBackupFromFile(backupPath, "replace"); err != nil {
		t.Fatalf("replace restore: %v", err)
	}
	replaced, err := stReplace.LoadAchievements()
	if err != nil {
		t.Fatalf("LoadAchievements replace: %v", err)
	}
	if len(replaced.Acknowledged) != 1 || replaced.Acknowledged[0] != AchievementFirstFocus {
		t.Fatalf("replace acknowledged: %+v", replaced)
	}

	legacyPath := filepath.Join(t.TempDir(), "legacy-backup.json")
	// RestoreBackupFromFile evaluates achievements against time.Now(), so pin the
	// record to local midday to stay independent of the runner's timezone/hour.
	localNow := time.Now()
	legacyEnd := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 12, 0, 0, 0, time.Local)
	legacy := BackupData{
		Format:      BackupFormat,
		Version:     BackupVersion,
		ExportedAt:  now,
		Settings:    DefaultSettings(),
		WindowState: DefaultWindowState(),
		Records: []Record{{
			ID:            "legacy-focus",
			StartedAt:     legacyEnd.Add(-25 * time.Minute),
			EndedAt:       legacyEnd,
			Phase:         PhaseFocus,
			ActualSeconds: 1500,
			Completed:     true,
		}},
	}
	if err := writeJSONAtomic(legacyPath, legacy); err != nil {
		t.Fatalf("write legacy: %v", err)
	}

	stLegacy, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New legacy: %v", err)
	}
	if _, err := stLegacy.RestoreBackupFromFile(legacyPath, "replace"); err != nil {
		t.Fatalf("legacy restore: %v", err)
	}
	legacyState, err := stLegacy.LoadAchievements()
	if err != nil {
		t.Fatalf("LoadAchievements legacy: %v", err)
	}
	if len(legacyState.Acknowledged) != 1 || legacyState.Acknowledged[0] != AchievementFirstFocus {
		t.Fatalf("legacy missing-field should seed unlocked IDs: %+v", legacyState)
	}
	newly, err := stLegacy.CheckAndAcknowledgeAchievements(now)
	if err != nil || len(newly) != 0 {
		t.Fatalf("legacy restore must not popup later: %+v err=%v", newly, err)
	}
}

func byAchievementID(list []Achievement) map[string]Achievement {
	out := make(map[string]Achievement, len(list))
	for _, a := range list {
		out[a.ID] = a
	}
	return out
}
