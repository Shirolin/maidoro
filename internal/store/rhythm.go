package store

import (
	"slices"
	"time"
)

const (
	RhythmRange30Days = "30d"
	RhythmRange90Days = "90d"
	RhythmRangeAll    = "all"
	RhythmTagUntagged = "__untagged__"
)

// HourBucket aggregates valid focus sessions whose local start hour is Hour (0..23).
type HourBucket struct {
	Hour            int `json:"hour"`
	FocusSeconds    int `json:"focusSeconds"`
	Sessions        int `json:"sessions"`
	CompletedRounds int `json:"completedRounds"`
}

// TimeSlotBucket aggregates a contiguous 24h slot. EndHour is exclusive and may wrap (lateNight 23→5).
type TimeSlotBucket struct {
	Key             string `json:"key"`
	StartHour       int    `json:"startHour"`
	EndHour         int    `json:"endHour"`
	FocusSeconds    int    `json:"focusSeconds"`
	Sessions        int    `json:"sessions"`
	CompletedRounds int    `json:"completedRounds"`
	SharePct        int    `json:"sharePct"`
}

// WeekdayBucket aggregates one weekday. Weekday uses Go/JS numbering (0=Sun).
// FocusRhythm.Weekdays is ordered Monday-first: [1,2,3,4,5,6,0].
type WeekdayBucket struct {
	Weekday         int `json:"weekday"`
	FocusSeconds    int `json:"focusSeconds"`
	AvgFocusSeconds int `json:"avgFocusSeconds"`
	ActiveDays      int `json:"activeDays"`
	TotalDays       int `json:"totalDays"`
	Sessions        int `json:"sessions"`
	CompletedRounds int `json:"completedRounds"`
}

// FocusRhythm is the 24-hour / weekday focus-rhythm report for a range and optional tag filter.
type FocusRhythm struct {
	Range               string           `json:"range"`
	Tag                 string           `json:"tag"`
	TotalFocusSec       int              `json:"totalFocusSec"`
	TotalSessions       int              `json:"totalSessions"`
	CompletedRounds     int              `json:"completedRounds"`
	ActiveDays          int              `json:"activeDays"`
	PeakHour            int              `json:"peakHour"`
	PeakHourFocusSec    int              `json:"peakHourFocusSec"`
	PeakSlot            string           `json:"peakSlot"`
	PeakSlotFocusSec    int              `json:"peakSlotFocusSec"`
	PeakSlotSharePct    int              `json:"peakSlotSharePct"`
	PeakWeekday         int              `json:"peakWeekday"`
	PeakWeekdayFocusSec int              `json:"peakWeekdayFocusSec"`
	Hours               []HourBucket     `json:"hours"`
	TimeSlots           []TimeSlotBucket `json:"timeSlots"`
	Weekdays            []WeekdayBucket  `json:"weekdays"`
	Tags                []TagSummary     `json:"tags"`
}

type rhythmSlotDef struct {
	key       string
	startHour int
	endHour   int
}

var rhythmSlotDefs = []rhythmSlotDef{
	{key: "earlyMorning", startHour: 5, endHour: 9},
	{key: "morning", startHour: 9, endHour: 12},
	{key: "afternoon", startHour: 12, endHour: 17},
	{key: "evening", startHour: 17, endHour: 20},
	{key: "night", startHour: 20, endHour: 23},
	{key: "lateNight", startHour: 23, endHour: 5},
}

// Monday-first display order (Go weekday: 0=Sun).
var rhythmWeekdayOrder = []int{1, 2, 3, 4, 5, 6, 0}

type rhythmCacheKey struct {
	dayKey   dayCacheKey
	rangeKey string
	tag      string
}

type cachedRhythmSlot struct {
	valid bool
	key   rhythmCacheKey
	val   FocusRhythm
}

func normalizeRhythmRange(rangeKey string) string {
	switch rangeKey {
	case RhythmRange90Days, RhythmRangeAll:
		return rangeKey
	default:
		return RhythmRange30Days
	}
}

func normalizeRhythmTag(tag string) string {
	if tag == RhythmTagUntagged {
		return RhythmTagUntagged
	}
	return NormalizeTag(tag)
}

func recordStartTime(r *Record) time.Time {
	if !r.StartedAt.IsZero() {
		return r.StartedAt
	}
	if !r.EndedAt.IsZero() {
		return r.EndedAt.Add(-time.Duration(r.ActualSeconds) * time.Second)
	}
	return time.Time{}
}

func hourToRhythmSlot(hour int) int {
	switch {
	case hour >= 5 && hour < 9:
		return 0
	case hour >= 9 && hour < 12:
		return 1
	case hour >= 12 && hour < 17:
		return 2
	case hour >= 17 && hour < 20:
		return 3
	case hour >= 20 && hour < 23:
		return 4
	default:
		return 5
	}
}

func rhythmTagMatch(recordTag, filter string) bool {
	if filter == "" {
		return true
	}
	nt := NormalizeTag(recordTag)
	if filter == RhythmTagUntagged {
		return nt == ""
	}
	return nt == filter
}

// weekdayOfDayNum maps civilDayNumber to Go weekday (0=Sunday).
// civil day 0 is 1970-01-01, a Thursday.
func weekdayOfDayNum(dayNum int) int {
	w := (dayNum + 4) % 7
	if w < 0 {
		w += 7
	}
	return w
}

func weekdayOccurrences(startNum, endNum int) [7]int {
	var counts [7]int
	if endNum < startNum {
		return counts
	}
	n := endNum - startNum + 1
	full, rem := n/7, n%7
	for i := 0; i < 7; i++ {
		counts[i] = full
	}
	startWd := weekdayOfDayNum(startNum)
	for i := 0; i < rem; i++ {
		counts[(startWd+i)%7]++
	}
	return counts
}

func cloneFocusRhythm(r FocusRhythm) FocusRhythm {
	r.Hours = slices.Clone(r.Hours)
	r.TimeSlots = slices.Clone(r.TimeSlots)
	r.Weekdays = slices.Clone(r.Weekdays)
	r.Tags = slices.Clone(r.Tags)
	return r
}

// BuildFocusRhythm aggregates valid focus records into 24-hour, 6-slot, and weekday buckets.
func BuildFocusRhythm(records []Record, now time.Time, rangeKey, tag string) FocusRhythm {
	rangeKey = normalizeRhythmRange(rangeKey)
	tag = normalizeRhythmTag(tag)

	loc := now.Location()
	ny, nm, nd := now.In(loc).Date()
	todayStart := time.Date(ny, nm, nd, 0, 0, 0, 0, loc)
	todayNum := civilDayNumber(ny, int(nm), nd)

	var win dateWindow
	var startDayNum int
	windowDays := 0
	switch rangeKey {
	case RhythmRange90Days:
		windowDays = 90
		startDayNum = todayNum - 89
		win = newDateWindow(todayStart.AddDate(0, 0, -89), 90)
	case RhythmRangeAll:
		// unbounded; startDayNum unused for the window, only for weekday totals after scan
	default:
		windowDays = 30
		startDayNum = todayNum - 29
		win = newDateWindow(todayStart.AddDate(0, 0, -29), 30)
	}

	var weekdayTotals [7]int
	if windowDays > 0 {
		weekdayTotals = weekdayOccurrences(startDayNum, todayNum)
	}

	hours := make([]HourBucket, 24)
	for h := range hours {
		hours[h].Hour = h
	}
	slots := make([]TimeSlotBucket, len(rhythmSlotDefs))
	for i, def := range rhythmSlotDefs {
		slots[i] = TimeSlotBucket{Key: def.key, StartHour: def.startHour, EndHour: def.endHour}
	}

	type wdAgg struct {
		focus, sessions, rounds int
		active                  map[int]struct{}
	}
	var byWeekday [7]wdAgg
	for i := range byWeekday {
		byWeekday[i].active = make(map[int]struct{})
	}
	allActive := make(map[int]struct{})
	byTag := make(map[string]*TagSummary)

	minDayNum, maxDayNum := 0, 0
	haveMatchDay := false
	totalFocusSec, totalSessions, completedRounds := 0, 0, 0

	for i := range records {
		r := &records[i]
		if r.Phase != PhaseFocus || r.ActualSeconds <= 0 {
			continue
		}
		start := recordStartTime(r)
		if start.IsZero() {
			continue
		}
		if rangeKey != RhythmRangeAll {
			if _, ok := win.index(start); !ok {
				continue
			}
		}

		addTagStat(byTag, r)

		if !rhythmTagMatch(r.Tag, tag) {
			continue
		}

		local := start.In(loc)
		hour := local.Hour()
		if hour < 0 || hour > 23 {
			continue
		}
		wd := int(local.Weekday())
		ly, lm, ld := local.Date()
		dayNum := civilDayNumber(ly, int(lm), ld)

		hours[hour].FocusSeconds += r.ActualSeconds
		hours[hour].Sessions++
		if r.Completed {
			hours[hour].CompletedRounds++
		}

		si := hourToRhythmSlot(hour)
		slots[si].FocusSeconds += r.ActualSeconds
		slots[si].Sessions++
		if r.Completed {
			slots[si].CompletedRounds++
		}

		byWeekday[wd].focus += r.ActualSeconds
		byWeekday[wd].sessions++
		if r.Completed {
			byWeekday[wd].rounds++
		}
		byWeekday[wd].active[dayNum] = struct{}{}
		allActive[dayNum] = struct{}{}

		totalFocusSec += r.ActualSeconds
		totalSessions++
		if r.Completed {
			completedRounds++
		}

		if !haveMatchDay || dayNum < minDayNum {
			minDayNum = dayNum
		}
		if !haveMatchDay || dayNum > maxDayNum {
			maxDayNum = dayNum
		}
		haveMatchDay = true
	}

	if rangeKey == RhythmRangeAll && haveMatchDay {
		endNum := todayNum
		if maxDayNum > endNum {
			endNum = maxDayNum
		}
		weekdayTotals = weekdayOccurrences(minDayNum, endNum)
	}

	if totalFocusSec > 0 {
		for i := range slots {
			slots[i].SharePct = (slots[i].FocusSeconds * 100) / totalFocusSec
		}
	}

	weekdays := make([]WeekdayBucket, 7)
	for i, wd := range rhythmWeekdayOrder {
		agg := byWeekday[wd]
		totalDays := weekdayTotals[wd]
		avg := 0
		if totalDays > 0 {
			avg = agg.focus / totalDays
		}
		weekdays[i] = WeekdayBucket{
			Weekday:         wd,
			FocusSeconds:    agg.focus,
			AvgFocusSeconds: avg,
			ActiveDays:      len(agg.active),
			TotalDays:       totalDays,
			Sessions:        agg.sessions,
			CompletedRounds: agg.rounds,
		}
	}

	out := FocusRhythm{
		Range:           rangeKey,
		Tag:             tag,
		TotalFocusSec:   totalFocusSec,
		TotalSessions:   totalSessions,
		CompletedRounds: completedRounds,
		ActiveDays:      len(allActive),
		PeakHour:        -1,
		PeakWeekday:     -1,
		Hours:           hours,
		TimeSlots:       slots,
		Weekdays:        weekdays,
		Tags:            sortTagSummaries(byTag),
	}

	if totalFocusSec <= 0 {
		return out
	}

	peakHour := 0
	for h := 1; h < 24; h++ {
		cur, best := hours[h], hours[peakHour]
		if cur.FocusSeconds > best.FocusSeconds ||
			(cur.FocusSeconds == best.FocusSeconds && cur.Sessions > best.Sessions) {
			peakHour = h
		}
	}
	out.PeakHour = peakHour
	out.PeakHourFocusSec = hours[peakHour].FocusSeconds

	peakSlot := 0
	for i := 1; i < len(slots); i++ {
		cur, best := slots[i], slots[peakSlot]
		if cur.FocusSeconds > best.FocusSeconds ||
			(cur.FocusSeconds == best.FocusSeconds && cur.Sessions > best.Sessions) {
			peakSlot = i
		}
	}
	out.PeakSlot = slots[peakSlot].Key
	out.PeakSlotFocusSec = slots[peakSlot].FocusSeconds
	out.PeakSlotSharePct = slots[peakSlot].SharePct

	peakWdIdx := 0
	for i := 1; i < 7; i++ {
		cur, best := weekdays[i], weekdays[peakWdIdx]
		if cur.FocusSeconds > best.FocusSeconds ||
			(cur.FocusSeconds == best.FocusSeconds && cur.AvgFocusSeconds > best.AvgFocusSeconds) {
			peakWdIdx = i
		}
	}
	out.PeakWeekday = weekdays[peakWdIdx].Weekday
	out.PeakWeekdayFocusSec = weekdays[peakWdIdx].FocusSeconds
	return out
}

// FocusRhythm returns the cached 24-hour / weekday rhythm report for rangeKey and tag.
func (s *Store) FocusRhythm(now time.Time, rangeKey, tag string) (FocusRhythm, error) {
	rangeKey = normalizeRhythmRange(rangeKey)
	tag = normalizeRhythmTag(tag)
	key := rhythmCacheKey{
		dayKey:   makeDayCacheKey(now, 0),
		rangeKey: rangeKey,
		tag:      tag,
	}

	s.mu.RLock()
	if s.recordsLoaded && s.rhythmCache.valid {
		k := key
		k.dayKey.gen = s.recordsGen
		if s.rhythmCache.key == k {
			val := cloneFocusRhythm(s.rhythmCache.val)
			s.mu.RUnlock()
			return val, nil
		}
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	records, err := s.loadRecordsLocked()
	if err != nil {
		return BuildFocusRhythm(nil, now, rangeKey, tag), err
	}
	key.dayKey.gen = s.recordsGen
	if s.rhythmCache.valid && s.rhythmCache.key == key {
		return cloneFocusRhythm(s.rhythmCache.val), nil
	}
	val := BuildFocusRhythm(records, now, rangeKey, tag)
	s.rhythmCache = cachedRhythmSlot{valid: true, key: key, val: val}
	return cloneFocusRhythm(val), nil
}
