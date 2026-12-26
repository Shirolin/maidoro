package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
	return AchievementState{Acknowledged: slices.Clone(s.Acknowledged)}
}

func normalizeAchievementState(s AchievementState) AchievementState {
	out := make([]string, 0, len(CanonicalAchievementIDs))
	for _, id := range CanonicalAchievementIDs {
		if slices.Contains(s.Acknowledged, id) {
			out = append(out, id)
		}
	}
	return AchievementState{Acknowledged: out}
}

func unionAcknowledged(a, b []string) []string {
	return normalizeAchievementState(AchievementState{
		Acknowledged: append(slices.Clone(a), b...),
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

func makeAchievement(id string, progress, target int, unlockedAt string) Achievement {
	a := Achievement{
		ID:       id,
		Progress: min(max(progress, 0), target),
		Target:   target,
	}
	if a.Progress >= target && target > 0 {
		a.Unlocked = true
		a.UnlockedAt = unlockedAt
	}
	return a
}

func civilDateFromDayNumber(z int) (int, time.Month, int) {
	z += 719468
	era := z / 146097
	if z < 0 && z%146097 != 0 {
		era--
	}
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	y := yoe + era*400
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d := doy - (153*mp+2)/5 + 1
	m := mp + 3
	if mp >= 10 {
		m = mp - 9
	}
	if m <= 2 {
		y++
	}
	return y, time.Month(m), d
}

func formatDayNum(dayNum int) string {
	y, m, d := civilDateFromDayNumber(dayNum)
	return formatCivilDate(y, m, d)
}

type streakUnlock struct {
	longest       int
	unlockedDay   int
	hasUnlockDay  bool
}

func firstStreak7Unlock(dayNums []int) streakUnlock {
	if len(dayNums) == 0 {
		return streakUnlock{}
	}
	longest, run := 1, 1
	res := streakUnlock{longest: 1}
	for i := 1; i < len(dayNums); i++ {
		if dayNums[i] == dayNums[i-1] {
			continue
		}
		if dayNums[i] == dayNums[i-1]+1 {
			run++
		} else {
			run = 1
		}
		if run > longest {
			longest = run
		}
		if run >= 7 && !res.hasUnlockDay {
			res.unlockedDay = dayNums[i]
			res.hasUnlockDay = true
		}
	}
	res.longest = longest
	return res
}

type timedDay struct {
	unixNano int64
	idx      int
	dayNum   int
}

func (a timedDay) before(b timedDay) bool {
	if a.unixNano != b.unixNano {
		return a.unixNano < b.unixNano
	}
	return a.idx < b.idx
}

// kthEarliest maintains the k smallest timedDay values in a fixed-size max-heap (0 heap allocs).
// After pushing all items, when count >= k, buf[0] is the exact k-th earliest item.
func pushMaxHeap(buf []timedDay, n *int, capK int, item timedDay) {
	if *n < capK {
		i := *n
		buf[i] = item
		*n = i + 1
		for i > 0 {
			p := (i - 1) >> 1
			if !buf[p].before(buf[i]) {
				break
			}
			buf[p], buf[i] = buf[i], buf[p]
			i = p
		}
		return
	}
	if !item.before(buf[0]) {
		return
	}
	buf[0] = item
	i := 0
	for {
		l := (i << 1) + 1
		if l >= capK {
			break
		}
		largest := l
		if r := l + 1; r < capK && buf[l].before(buf[r]) {
			largest = r
		}
		if !buf[i].before(buf[largest]) {
			break
		}
		buf[i], buf[largest] = buf[largest], buf[i]
		i = largest
	}
}

func firstStreak7FromActiveDays(s *activeDaySet) streakUnlock {
	if s.overflow == nil {
		longest, run := 0, 0
		res := streakUnlock{}
		for i := 0; i < activeDayBitsWords; i++ {
			w := s.bits[i]
			if w == 0 {
				run = 0
				continue
			}
			base := s.baseDayNum + i*64
			for bit := 0; bit < 64; bit++ {
				if (w & (1 << uint(bit))) != 0 {
					run++
					if run > longest {
						longest = run
					}
					if run >= 7 && !res.hasUnlockDay {
						res.unlockedDay = base + bit
						res.hasUnlockDay = true
					}
				} else {
					run = 0
				}
			}
		}
		res.longest = longest
		return res
	}

	days := make([]int, 0, len(s.overflow)+64)
	for i := 0; i < activeDayBitsWords; i++ {
		w := s.bits[i]
		if w == 0 {
			continue
		}
		base := s.baseDayNum + i*64
		for bit := 0; bit < 64; bit++ {
			if (w & (1 << uint(bit))) != 0 {
				days = append(days, base+bit)
			}
		}
	}
	for d := range s.overflow {
		days = append(days, d)
	}
	sort.Ints(days)
	return firstStreak7Unlock(days)
}

// SummarizeAchievements derives the six built-in badges from records using now's location
// for local calendar dates and time-of-day slots. The caller's records slice is not mutated.
func SummarizeAchievements(records []Record, now time.Time) []Achievement {
	dayMapper := newFastDayMapper(now)
	todayNum := dayMapper.dayNumber(now)
	activeDays := newActiveDaySet(todayNum)

	completedFocus := 0
	var firstFocus timedDay
	var centuryHeap [100]timedDay
	centuryN := 0

	morningCount := 0
	var morningHeap [5]timedDay
	morningN := 0

	nightCount := 0
	var firstNight timedDay

	maxStopwatchSec := 0
	hasDeepFlow := false
	var firstDeepFlow timedDay

	for i := range records {
		r := &records[i]
		if r.Phase != PhaseFocus {
			continue
		}
		isCompleted := r.Completed
		isActive := r.ActualSeconds >= 60
		if !isCompleted && !isActive {
			continue
		}

		t := recordTime(r)
		dayNum, hour := dayMapper.dayAndHour(t)

		if isCompleted {
			td := timedDay{unixNano: t.UnixNano(), idx: i, dayNum: dayNum}
			completedFocus++
			if completedFocus == 1 || td.before(firstFocus) {
				firstFocus = td
			}
			pushMaxHeap(centuryHeap[:], &centuryN, 100, td)

			if hour >= 5 && hour <= 10 {
				morningCount++
				pushMaxHeap(morningHeap[:], &morningN, 5, td)
			}
			if hour >= 23 || hour < 5 {
				nightCount++
				if nightCount == 1 || td.before(firstNight) {
					firstNight = td
				}
			}
			if r.Mode == TimerModeStopwatch {
				if r.ActualSeconds > maxStopwatchSec {
					maxStopwatchSec = r.ActualSeconds
				}
				if r.ActualSeconds >= deepFlowMinSeconds && (!hasDeepFlow || td.before(firstDeepFlow)) {
					hasDeepFlow = true
					firstDeepFlow = td
				}
			}
		}

		if isActive {
			activeDays.add(dayNum)
		}
	}

	streak := firstStreak7FromActiveDays(&activeDays)

	optDate := func(ok bool, dayNum int) string {
		if !ok {
			return ""
		}
		return formatDayNum(dayNum)
	}

	return []Achievement{
		makeAchievement(AchievementFirstFocus, completedFocus, 1, optDate(completedFocus >= 1, firstFocus.dayNum)),
		makeAchievement(AchievementMorningReader, morningCount, 5, optDate(morningCount >= 5, morningHeap[0].dayNum)),
		makeAchievement(AchievementNightOwl, nightCount, 1, optDate(nightCount >= 1, firstNight.dayNum)),
		makeAchievement(AchievementDeepFlow, maxStopwatchSec/60, deepFlowTargetMinutes, optDate(hasDeepFlow, firstDeepFlow.dayNum)),
		makeAchievement(AchievementStreak7, streak.longest, 7, optDate(streak.hasUnlockDay, streak.unlockedDay)),
		makeAchievement(AchievementCenturyFocus, completedFocus, 100, optDate(completedFocus >= 100, centuryHeap[0].dayNum)),
	}
}

func (s *Store) LoadAchievements() (AchievementState, error) {
	return loadCached(s, &s.achievementsLoaded, &s.achievements, cloneAchievementState, s.loadAchievementsLocked)
}

func (s *Store) loadAchievementsLocked() (AchievementState, error) {
	if s.achievementsLoaded {
		return s.achievements, nil
	}
	st, err := readJSONFile(filepath.Join(s.dir, achievementsFileName), "achievements", emptyAchievementState(), true, normalizeAchievementState)
	if err != nil {
		return emptyAchievementState(), err
	}
	s.achievements, s.achievementsLoaded = st, true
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

// SyncAchievementsOnStartup seeds achievements.json for first-run / upgrade:
// missing file + existing records acknowledges already-earned badges (no popup spam);
// missing file + empty records persists acknowledged:[] so the first badge can toast.
func (s *Store) SyncAchievementsOnStartup(now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := os.Stat(filepath.Join(s.dir, achievementsFileName)); err == nil {
		_, loadErr := s.loadAchievementsLocked()
		return loadErr
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("store: stat achievements: %w", err)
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
	var newly []Achievement
	for _, a := range SummarizeAchievements(records, now) {
		if !a.Unlocked || slices.Contains(state.Acknowledged, a.ID) {
			continue
		}
		newly = append(newly, a)
		state.Acknowledged = append(state.Acknowledged, a.ID)
	}
	if len(newly) == 0 {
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
	merged := unionAcknowledged(state.Acknowledged, unlockedAchievementIDs(SummarizeAchievements(records, now)))
	if slices.Equal(merged, state.Acknowledged) {
		return nil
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
