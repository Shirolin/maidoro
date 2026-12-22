package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const (
	AchievementFirstFocus    = "first_focus"
	AchievementMorningReader = "morning_reader"
	AchievementNightOwl      = "night_owl"
	AchievementDeepFlow      = "deep_flow"
	AchievementStreak7       = "streak_7"
	AchievementCenturyFocus  = "century_focus"

	achievementsFileName = "achievements.json"

	deepFlowTargetMinutes = 60
	deepFlowMinSeconds    = deepFlowTargetMinutes * 60
)

// CanonicalAchievementIDs is the display and persistence order of built-in badges.
var CanonicalAchievementIDs = []string{
	AchievementFirstFocus,
	AchievementMorningReader,
	AchievementNightOwl,
	AchievementDeepFlow,
	AchievementStreak7,
	AchievementCenturyFocus,
}

var knownAchievementIDs = func() map[string]struct{} {
	m := make(map[string]struct{}, len(CanonicalAchievementIDs))
	for _, id := range CanonicalAchievementIDs {
		m[id] = struct{}{}
	}
	return m
}()

// Achievement is a derived badge status computed from local focus records.
type Achievement struct {
	ID         string `json:"id"`
	Unlocked   bool   `json:"unlocked"`
	UnlockedAt string `json:"unlockedAt,omitempty"` // YYYY-MM-DD
	Progress   int    `json:"progress"`
	Target     int    `json:"target"`
}

// AchievementState persists only which unlocked badges have already been acknowledged
// (shown as a pet bubble), so upgrades and restores never spam congratulations.
type AchievementState struct {
	Acknowledged []string `json:"acknowledged"`
}

func emptyAchievementState() AchievementState {
	return AchievementState{Acknowledged: []string{}}
}

func cloneAchievementState(s AchievementState) AchievementState {
	return AchievementState{Acknowledged: append([]string(nil), s.Acknowledged...)}
}

func normalizeAchievementState(s AchievementState) AchievementState {
	seen := make(map[string]struct{}, len(s.Acknowledged))
	for _, id := range s.Acknowledged {
		if _, ok := knownAchievementIDs[id]; ok {
			seen[id] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for _, id := range CanonicalAchievementIDs {
		if _, ok := seen[id]; ok {
			out = append(out, id)
		}
	}
	return AchievementState{Acknowledged: out}
}

func unionAcknowledged(a, b []string) []string {
	return normalizeAchievementState(AchievementState{
		Acknowledged: append(append([]string(nil), a...), b...),
	}).Acknowledged
}

func unlockedAchievementIDs(list []Achievement) []string {
	out := make([]string, 0, len(list))
	for _, a := range list {
		if a.Unlocked {
			out = append(out, a.ID)
		}
	}
	return out
}

func acknowledgedSet(ids []string) map[string]struct{} {
	set := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		set[id] = struct{}{}
	}
	return set
}

func chronologicalRecordIndices(records []Record) []int {
	idx := make([]int, len(records))
	for i := range records {
		idx[i] = i
	}
	sort.SliceStable(idx, func(i, j int) bool {
		ti := recordTime(&records[idx[i]])
		tj := recordTime(&records[idx[j]])
		if ti.Equal(tj) {
			return idx[i] < idx[j]
		}
		return ti.Before(tj)
	})
	return idx
}

func localDateString(t time.Time, loc *time.Location) string {
	y, m, d := t.In(loc).Date()
	return formatCivilDate(y, m, d)
}

func isMorningHour(hour int) bool {
	return hour >= 5 && hour <= 10
}

func isLateNightHour(hour int) bool {
	return hour >= 23 || hour < 5
}

func clampProgress(n, target int) int {
	if n < 0 {
		return 0
	}
	if n > target {
		return target
	}
	return n
}

func makeAchievement(id string, progress, target int, unlockedAt string) Achievement {
	a := Achievement{
		ID:       id,
		Progress: clampProgress(progress, target),
		Target:   target,
	}
	if a.Progress >= target && target > 0 {
		a.Unlocked = true
		a.UnlockedAt = unlockedAt
	}
	return a
}

type streakUnlock struct {
	longest    int
	unlockedAt string
}

func firstStreak7Unlock(dayNums []int, dayDates map[int]string) streakUnlock {
	if len(dayNums) == 0 {
		return streakUnlock{}
	}
	longest, run := 1, 1
	unlockedAt := ""
	for i := 1; i < len(dayNums); i++ {
		if dayNums[i] == dayNums[i-1]+1 {
			run++
		} else {
			run = 1
		}
		if run > longest {
			longest = run
		}
		if run >= 7 && unlockedAt == "" {
			unlockedAt = dayDates[dayNums[i]]
		}
	}
	return streakUnlock{longest: longest, unlockedAt: unlockedAt}
}

// SummarizeAchievements derives the six built-in badges from records using now's location
// for local calendar dates and time-of-day slots. The caller's records slice is not mutated.
func SummarizeAchievements(records []Record, now time.Time) []Achievement {
	loc := now.Location()
	idx := chronologicalRecordIndices(records)

	completedFocus := 0
	firstFocusAt := ""
	centuryAt := ""

	morningCount := 0
	morningUnlockAt := ""

	nightCount := 0
	nightUnlockAt := ""

	maxStopwatchSec := 0
	deepFlowAt := ""

	activeDays := make(map[int]string)
	var dayNums []int

	for _, i := range idx {
		r := &records[i]
		t := recordTime(r).In(loc)
		hour := t.Hour()
		date := localDateString(t, loc)

		if r.Phase == PhaseFocus && r.Completed {
			completedFocus++
			if completedFocus == 1 {
				firstFocusAt = date
			}
			if completedFocus == 100 {
				centuryAt = date
			}
			if isMorningHour(hour) {
				morningCount++
				if morningCount == 5 {
					morningUnlockAt = date
				}
			}
			if isLateNightHour(hour) {
				nightCount++
				if nightCount == 1 {
					nightUnlockAt = date
				}
			}
			if r.Mode == TimerModeStopwatch {
				if r.ActualSeconds > maxStopwatchSec {
					maxStopwatchSec = r.ActualSeconds
				}
				if r.ActualSeconds >= deepFlowMinSeconds && deepFlowAt == "" {
					deepFlowAt = date
				}
			}
		}

		if r.Phase == PhaseFocus && r.ActualSeconds >= 60 {
			y, m, d := t.Date()
			n := civilDayNumber(y, int(m), d)
			if _, ok := activeDays[n]; !ok {
				activeDays[n] = date
				dayNums = append(dayNums, n)
			}
		}
	}

	sort.Ints(dayNums)
	streak := firstStreak7Unlock(dayNums, activeDays)

	return []Achievement{
		makeAchievement(AchievementFirstFocus, completedFocus, 1, firstFocusAt),
		makeAchievement(AchievementMorningReader, morningCount, 5, morningUnlockAt),
		makeAchievement(AchievementNightOwl, nightCount, 1, nightUnlockAt),
		makeAchievement(AchievementDeepFlow, maxStopwatchSec/60, deepFlowTargetMinutes, deepFlowAt),
		makeAchievement(AchievementStreak7, streak.longest, 7, streak.unlockedAt),
		makeAchievement(AchievementCenturyFocus, completedFocus, 100, centuryAt),
	}
}

func (s *Store) LoadAchievements() (AchievementState, error) {
	s.mu.RLock()
	if s.achievementsLoaded {
		out := cloneAchievementState(s.achievements)
		s.mu.RUnlock()
		return out, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadAchievementsLocked()
	if err != nil {
		return emptyAchievementState(), err
	}
	return cloneAchievementState(st), nil
}

func (s *Store) loadAchievementsLocked() (AchievementState, error) {
	if s.achievementsLoaded {
		return s.achievements, nil
	}
	st := emptyAchievementState()
	data, err := os.ReadFile(filepath.Join(s.dir, achievementsFileName))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.achievements, s.achievementsLoaded = st, true
			return st, nil
		}
		return st, fmt.Errorf("store: read achievements: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		s.achievements, s.achievementsLoaded = st, true
		return st, nil
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return emptyAchievementState(), fmt.Errorf("store: parse achievements: %w", err)
	}
	s.achievements, s.achievementsLoaded = normalizeAchievementState(st), true
	return s.achievements, nil
}

func (s *Store) saveAchievementsLocked(st AchievementState) error {
	st = normalizeAchievementState(st)
	if err := writeJSONAtomic(filepath.Join(s.dir, achievementsFileName), st); err != nil {
		return err
	}
	s.achievements, s.achievementsLoaded = cloneAchievementState(st), true
	return nil
}

func (s *Store) achievementsFileExists() (bool, error) {
	_, err := os.Stat(filepath.Join(s.dir, achievementsFileName))
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// SyncAchievementsOnStartup seeds achievements.json for first-run / upgrade:
// missing file + existing records acknowledges already-earned badges (no popup spam);
// missing file + empty records persists acknowledged:[] so the first badge can toast.
func (s *Store) SyncAchievementsOnStartup(now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	exists, err := s.achievementsFileExists()
	if err != nil {
		return fmt.Errorf("store: stat achievements: %w", err)
	}
	if exists {
		_, loadErr := s.loadAchievementsLocked()
		return loadErr
	}

	records, err := s.loadRecordsLocked()
	if err != nil {
		return err
	}
	return s.saveAchievementsLocked(AchievementState{
		Acknowledged: unlockedAchievementIDs(SummarizeAchievements(records, now)),
	})
}

// CheckAndAcknowledgeAchievements returns newly unlocked badges (canonical order),
// persists them as acknowledged, and is a no-op when nothing is new.
func (s *Store) CheckAndAcknowledgeAchievements(now time.Time) ([]Achievement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	records, err := s.loadRecordsLocked()
	if err != nil {
		return nil, err
	}
	state, err := s.loadAchievementsLocked()
	if err != nil {
		return nil, err
	}
	summarized := SummarizeAchievements(records, now)
	acked := acknowledgedSet(state.Acknowledged)
	newly := make([]Achievement, 0, 2)
	changed := false
	for _, a := range summarized {
		if !a.Unlocked {
			continue
		}
		if _, ok := acked[a.ID]; ok {
			continue
		}
		newly = append(newly, a)
		state.Acknowledged = append(state.Acknowledged, a.ID)
		changed = true
	}
	if !changed {
		return nil, nil
	}
	if err := s.saveAchievementsLocked(state); err != nil {
		return nil, err
	}
	return newly, nil
}

// AcknowledgeUnlockedAchievements silently marks currently unlocked badges as acknowledged
// (manual backfill / delete / restore) so they never fire a delayed popup.
func (s *Store) AcknowledgeUnlockedAchievements(now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	records, err := s.loadRecordsLocked()
	if err != nil {
		return err
	}
	state, err := s.loadAchievementsLocked()
	if err != nil {
		return err
	}
	unlocked := unlockedAchievementIDs(SummarizeAchievements(records, now))
	merged := unionAcknowledged(state.Acknowledged, unlocked)
	if len(merged) == len(state.Acknowledged) {
		same := true
		for i := range merged {
			if merged[i] != state.Acknowledged[i] {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}
	return s.saveAchievementsLocked(AchievementState{Acknowledged: merged})
}

func (s *Store) restoreAchievementsLocked(bundle *AchievementState, mode string, records []Record, now time.Time) error {
	var incoming []string
	if bundle != nil {
		incoming = normalizeAchievementState(*bundle).Acknowledged
	} else {
		incoming = unlockedAchievementIDs(SummarizeAchievements(records, now))
	}
	if mode != "replace" {
		existing, err := s.loadAchievementsLocked()
		if err != nil {
			return err
		}
		incoming = unionAcknowledged(existing.Acknowledged, incoming)
	}
	return s.saveAchievementsLocked(AchievementState{Acknowledged: incoming})
}
