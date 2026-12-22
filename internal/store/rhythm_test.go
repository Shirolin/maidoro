package store

import (
	"strconv"
	"testing"
	"time"
)

func testLocCST() *time.Location {
	return time.FixedZone("CST", 8*3600)
}

func focusAt(id string, start time.Time, actual int, completed bool, tag string) Record {
	return Record{
		ID:             id,
		StartedAt:      start,
		EndedAt:        start.Add(time.Duration(actual) * time.Second),
		Phase:          PhaseFocus,
		PlannedSeconds: actual,
		ActualSeconds:  actual,
		Completed:      completed,
		Tag:            tag,
	}
}

func bruteWeekdayTotals(start, end time.Time) [7]int {
	var counts [7]int
	loc := start.Location()
	cur := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, loc)
	last := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, loc)
	for !cur.After(last) {
		counts[int(cur.Weekday())]++
		cur = cur.AddDate(0, 0, 1)
	}
	return counts
}

func TestBuildFocusRhythmHourAndSlotBoundaries(t *testing.T) {
	loc := testLocCST()
	now := time.Date(2026, 12, 22, 18, 0, 0, 0, loc) // Tuesday
	day := time.Date(2026, 12, 21, 0, 0, 0, 0, loc)  // Monday

	boundaries := []struct {
		hour    int
		minute  int
		slot    string
		slotIdx int
		hourIdx int
	}{
		{4, 59, "lateNight", 5, 4},
		{5, 0, "earlyMorning", 0, 5},
		{8, 59, "earlyMorning", 0, 8},
		{9, 0, "morning", 1, 9},
		{11, 59, "morning", 1, 11},
		{12, 0, "afternoon", 2, 12},
		{16, 59, "afternoon", 2, 16},
		{17, 0, "evening", 3, 17},
		{19, 59, "evening", 3, 19},
		{20, 0, "night", 4, 20},
		{22, 59, "night", 4, 22},
		{23, 0, "lateNight", 5, 23},
	}

	recs := make([]Record, 0, len(boundaries))
	for i, b := range boundaries {
		start := time.Date(day.Year(), day.Month(), day.Day(), b.hour, b.minute, 0, 0, loc)
		recs = append(recs, focusAt("b-"+strconv.Itoa(i), start, 60, true, "编码"))
	}

	r := BuildFocusRhythm(recs, now, RhythmRange30Days, "")
	if len(r.Hours) != 24 || len(r.TimeSlots) != 6 || len(r.Weekdays) != 7 {
		t.Fatalf("bucket lengths: hours=%d slots=%d weekdays=%d", len(r.Hours), len(r.TimeSlots), len(r.Weekdays))
	}
	if r.Weekdays[0].Weekday != 1 || r.Weekdays[6].Weekday != 0 {
		t.Fatalf("weekdays not Monday-first: %+v", r.Weekdays)
	}
	if r.Weekdays[0].Sessions != len(boundaries) {
		t.Fatalf("expected all %d sessions on Monday, got %d", len(boundaries), r.Weekdays[0].Sessions)
	}

	for i, b := range boundaries {
		if r.Hours[b.hourIdx].Sessions < 1 {
			t.Fatalf("boundary %d (%02d:%02d) not counted in hour %d", i, b.hour, b.minute, b.hourIdx)
		}
		if r.TimeSlots[b.slotIdx].Key != b.slot {
			t.Fatalf("slot %d key=%s want %s", b.slotIdx, r.TimeSlots[b.slotIdx].Key, b.slot)
		}
		if r.TimeSlots[b.slotIdx].Sessions < 1 {
			t.Fatalf("boundary %d (%02d:%02d) not counted in slot %s", i, b.hour, b.minute, b.slot)
		}
	}

	if r.Hours[4].Sessions != 1 || r.Hours[5].Sessions != 1 || r.Hours[8].Sessions != 1 || r.Hours[9].Sessions != 1 {
		t.Fatalf("unexpected hour sessions: h4=%d h5=%d h8=%d h9=%d", r.Hours[4].Sessions, r.Hours[5].Sessions, r.Hours[8].Sessions, r.Hours[9].Sessions)
	}
	if r.TimeSlots[0].Sessions != 2 || r.TimeSlots[1].Sessions != 2 || r.TimeSlots[5].Sessions != 2 {
		t.Fatalf("unexpected slot sessions: %+v", r.TimeSlots)
	}
}

func TestBuildFocusRhythmValidFocusCriteria(t *testing.T) {
	loc := testLocCST()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, loc)
	base := time.Date(2026, 12, 22, 10, 0, 0, 0, loc)

	recs := []Record{
		focusAt("ok-complete", base, 600, true, "工作"),
		{
			ID:            "ok-incomplete",
			StartedAt:     base.Add(time.Hour),
			EndedAt:       base.Add(time.Hour + 3*time.Minute),
			Phase:         PhaseFocus,
			ActualSeconds: 180,
			Completed:     false,
			Tag:           "工作",
		},
		{
			ID:            "break",
			StartedAt:     base.Add(2 * time.Hour),
			EndedAt:       base.Add(2*time.Hour + 5*time.Minute),
			Phase:         PhaseShortBreak,
			ActualSeconds: 300,
			Completed:     true,
		},
		{
			ID:            "zero-actual",
			StartedAt:     base.Add(3 * time.Hour),
			EndedAt:       base.Add(3 * time.Hour),
			Phase:         PhaseFocus,
			ActualSeconds: 0,
			Completed:     true,
			Tag:           "工作",
		},
		{
			ID:            "derived-start",
			EndedAt:       time.Date(2026, 12, 22, 15, 30, 0, 0, loc),
			Phase:         PhaseFocus,
			ActualSeconds: 120,
			Completed:     true,
			Tag:           "阅读",
		},
	}

	r := BuildFocusRhythm(recs, now, RhythmRange30Days, "")
	if r.TotalFocusSec != 600+180+120 || r.TotalSessions != 3 || r.CompletedRounds != 2 {
		t.Fatalf("unexpected totals: %+v", r)
	}
	if r.Hours[10].Sessions != 1 || r.Hours[11].Sessions != 1 || r.Hours[15].Sessions != 1 {
		t.Fatalf("unexpected hours: 10=%d 11=%d 15=%d", r.Hours[10].Sessions, r.Hours[11].Sessions, r.Hours[15].Sessions)
	}
	if r.Hours[11].CompletedRounds != 0 {
		t.Fatalf("incomplete focus should not increment CompletedRounds, got %d", r.Hours[11].CompletedRounds)
	}
	if r.Hours[12].Sessions != 0 || r.Hours[13].Sessions != 0 {
		t.Fatalf("break/zero-actual leaked into hours")
	}
}

func TestBuildFocusRhythmRangeAndTagFilter(t *testing.T) {
	loc := testLocCST()
	now := time.Date(2026, 12, 22, 20, 0, 0, 0, loc)
	todayStart := time.Date(2026, 12, 22, 0, 0, 0, 0, loc)

	recs := []Record{
		focusAt("today-work", todayStart.Add(10*time.Hour), 600, true, "工作"),
		focusAt("today-untagged", todayStart.Add(11*time.Hour), 300, true, ""),
		focusAt("d29-work", todayStart.AddDate(0, 0, -29).Add(9*time.Hour), 120, true, "工作"),
		focusAt("d30-work", todayStart.AddDate(0, 0, -30).Add(9*time.Hour), 180, true, "工作"),
		focusAt("d89-read", todayStart.AddDate(0, 0, -89).Add(14*time.Hour), 240, true, "阅读"),
		focusAt("d90-read", todayStart.AddDate(0, 0, -90).Add(14*time.Hour), 480, true, "阅读"),
	}

	r30 := BuildFocusRhythm(recs, now, "30d", "")
	if r30.TotalFocusSec != 600+300+120 {
		t.Fatalf("30d total=%d want %d", r30.TotalFocusSec, 1020)
	}
	if len(r30.Tags) != 2 {
		t.Fatalf("30d tags=%+v", r30.Tags)
	}

	r90 := BuildFocusRhythm(recs, now, RhythmRange90Days, "")
	if r90.TotalFocusSec != 600+300+120+180+240 {
		t.Fatalf("90d total=%d", r90.TotalFocusSec)
	}

	rAll := BuildFocusRhythm(recs, now, RhythmRangeAll, "")
	if rAll.TotalFocusSec != 600+300+120+180+240+480 {
		t.Fatalf("all total=%d", rAll.TotalFocusSec)
	}

	rUnknown := BuildFocusRhythm(recs, now, "nope", "")
	if rUnknown.Range != RhythmRange30Days || rUnknown.TotalFocusSec != r30.TotalFocusSec {
		t.Fatalf("unknown range should normalize to 30d: %+v", rUnknown)
	}

	rWork := BuildFocusRhythm(recs, now, "30d", "工作")
	if rWork.Tag != "工作" || rWork.TotalFocusSec != 720 || rWork.TotalSessions != 2 {
		t.Fatalf("tag 工作: %+v", rWork)
	}
	if len(rWork.Tags) != 2 {
		t.Fatalf("Tags should preserve all range tags before filter, got %+v", rWork.Tags)
	}

	rUntagged := BuildFocusRhythm(recs, now, "30d", RhythmTagUntagged)
	if rUntagged.Tag != RhythmTagUntagged || rUntagged.TotalFocusSec != 300 || rUntagged.TotalSessions != 1 {
		t.Fatalf("untagged filter: %+v", rUntagged)
	}
	if len(rUntagged.Tags) != 2 {
		t.Fatalf("untagged Tags should still list range tags, got %+v", rUntagged.Tags)
	}

	rMissing := BuildFocusRhythm(recs, now, "30d", "编码")
	if rMissing.TotalFocusSec != 0 || rMissing.PeakHour != -1 || len(rMissing.Tags) != 2 {
		t.Fatalf("missing tag should empty buckets but keep Tags: %+v", rMissing)
	}
}

func TestBuildFocusRhythmPeaksAndWeekdayDenominators(t *testing.T) {
	loc := testLocCST()
	now := time.Date(2026, 12, 22, 18, 0, 0, 0, loc) // Tuesday
	todayStart := time.Date(2026, 12, 22, 0, 0, 0, 0, loc)

	recs := []Record{
		// Hour 10: 600s x2 sessions; hour 21: 600s x1 — hour 10 wins on sessions.
		focusAt("h10-a", todayStart.Add(10*time.Hour), 600, true, "工作"),
		focusAt("h10-b", todayStart.Add(10*time.Hour+time.Minute), 600, true, "工作"),
		focusAt("h21", todayStart.Add(21*time.Hour), 1200, true, "工作"),
		// Hour 9 and 11 both 300s / 1 session — earliest hour 9 wins among equals,
		// but 10 and 21 dominate. Add a separate equal-hour pair on another day.
		focusAt("h3", todayStart.Add(3*time.Hour), 60, true, "工作"),
		focusAt("h4", todayStart.Add(4*time.Hour), 60, true, "工作"),
	}

	r := BuildFocusRhythm(recs, now, "30d", "")
	// hour 10 and 21 both 1200s; hour 10 has more sessions.
	if r.PeakHour != 10 || r.PeakHourFocusSec != 1200 {
		t.Fatalf("peak hour want 10/1200 got %d/%d", r.PeakHour, r.PeakHourFocusSec)
	}
	if r.PeakSlot != "morning" {
		t.Fatalf("peak slot want morning got %s (%d sec)", r.PeakSlot, r.PeakSlotFocusSec)
	}
	if r.PeakSlotSharePct != (1200*100)/r.TotalFocusSec {
		t.Fatalf("peak slot share %d", r.PeakSlotSharePct)
	}

	// Tie-break hours: equal focus, more sessions wins; then earlier hour.
	tieNow := now
	tieRecs := []Record{
		focusAt("t-9", todayStart.Add(9*time.Hour), 300, true, "工作"),
		focusAt("t-11a", todayStart.Add(11*time.Hour), 150, true, "工作"),
		focusAt("t-11b", todayStart.Add(11*time.Hour+time.Minute), 150, true, "工作"),
		focusAt("t-8", todayStart.Add(8*time.Hour), 300, true, "工作"),
	}
	tie := BuildFocusRhythm(tieRecs, tieNow, "30d", "")
	// hours 8,9,11 all 300s; 11 has 2 sessions → 11 wins.
	if tie.PeakHour != 11 {
		t.Fatalf("session tie-break peak hour want 11 got %d", tie.PeakHour)
	}
	equalHour := BuildFocusRhythm([]Record{
		focusAt("e-6", todayStart.Add(6*time.Hour), 300, true, "工作"),
		focusAt("e-7", todayStart.Add(7*time.Hour), 300, true, "工作"),
	}, now, "30d", "")
	if equalHour.PeakHour != 6 {
		t.Fatalf("earliest-hour tie-break want 6 got %d", equalHour.PeakHour)
	}

	// Slot order tie-break: earlyMorning vs morning equal focus & sessions → earlyMorning.
	slotTie := BuildFocusRhythm([]Record{
		focusAt("s-7", todayStart.Add(7*time.Hour), 300, true, "工作"),
		focusAt("s-10", todayStart.Add(10*time.Hour), 300, true, "工作"),
	}, now, "30d", "")
	if slotTie.PeakSlot != "earlyMorning" {
		t.Fatalf("slot order tie-break want earlyMorning got %s", slotTie.PeakSlot)
	}

	want30 := bruteWeekdayTotals(todayStart.AddDate(0, 0, -29), todayStart)
	r30 := BuildFocusRhythm(recs, now, "30d", "")
	for _, wd := range r30.Weekdays {
		if wd.TotalDays != want30[wd.Weekday] {
			t.Fatalf("30d TotalDays weekday %d got %d want %d", wd.Weekday, wd.TotalDays, want30[wd.Weekday])
		}
		if wd.TotalDays > 0 && wd.AvgFocusSeconds != wd.FocusSeconds/wd.TotalDays {
			t.Fatalf("30d avg mismatch weekday %d: %+v", wd.Weekday, wd)
		}
	}

	want90 := bruteWeekdayTotals(todayStart.AddDate(0, 0, -89), todayStart)
	r90 := BuildFocusRhythm(recs, now, "90d", "")
	for _, wd := range r90.Weekdays {
		if wd.TotalDays != want90[wd.Weekday] {
			t.Fatalf("90d TotalDays weekday %d got %d want %d", wd.Weekday, wd.TotalDays, want90[wd.Weekday])
		}
	}

	// "all" span: earliest matching day → max(today, maxDay). Single-day today:
	single := BuildFocusRhythm([]Record{
		focusAt("only", todayStart.Add(10*time.Hour), 600, true, "工作"),
	}, now, RhythmRangeAll, "")
	if single.ActiveDays != 1 {
		t.Fatalf("single-day ActiveDays=%d", single.ActiveDays)
	}
	tue := int(time.Tuesday)
	for _, wd := range single.Weekdays {
		if wd.Weekday == tue {
			if wd.TotalDays != 1 || wd.AvgFocusSeconds != 600 || wd.ActiveDays != 1 {
				t.Fatalf("single-day Tuesday bucket: %+v", wd)
			}
		} else if wd.TotalDays != 0 || wd.AvgFocusSeconds != 0 {
			t.Fatalf("single-day other weekday should be 0: %+v", wd)
		}
	}

	// "all" span from last Monday to today Tuesday → Mon,Tue each TotalDays=1 plus...
	lastMon := todayStart.AddDate(0, 0, -8) // Monday 2026-12-14
	span := BuildFocusRhythm([]Record{
		focusAt("old-mon", lastMon.Add(10*time.Hour), 600, true, "工作"),
	}, now, RhythmRangeAll, "")
	wantSpan := bruteWeekdayTotals(lastMon, todayStart)
	for _, wd := range span.Weekdays {
		if wd.TotalDays != wantSpan[wd.Weekday] {
			t.Fatalf("all-span TotalDays weekday %d got %d want %d", wd.Weekday, wd.TotalDays, wantSpan[wd.Weekday])
		}
	}
	if span.PeakWeekday != 1 { // Monday
		t.Fatalf("peak weekday want Monday(1) got %d", span.PeakWeekday)
	}

	// Peak weekday: equal focus, higher avg wins (fewer TotalDays). Use 30d:
	// Put 600s on the weekday that appears less often in the 30-day window.
	var rare, common int
	if want30[1] < want30[2] {
		rare, common = 1, 2
	} else {
		rare, common = 2, 1
	}
	if want30[rare] == want30[common] {
		// Both 4 or both 5 — pick Sunday vs Monday which often differ.
		if want30[0] != want30[1] {
			if want30[0] < want30[1] {
				rare, common = 0, 1
			} else {
				rare, common = 1, 0
			}
		}
	}
	rareDay := todayStart
	for rareDay.Weekday() != time.Weekday(rare) {
		rareDay = rareDay.AddDate(0, 0, -1)
	}
	commonDay := todayStart
	for commonDay.Weekday() != time.Weekday(common) {
		commonDay = commonDay.AddDate(0, 0, -1)
	}
	avgTie := BuildFocusRhythm([]Record{
		focusAt("rare", rareDay.Add(10*time.Hour), 600, true, "工作"),
		focusAt("common", commonDay.Add(10*time.Hour), 600, true, "工作"),
	}, now, "30d", "")
	if want30[rare] != want30[common] {
		if avgTie.PeakWeekday != rare {
			t.Fatalf("avg tie-break want rare weekday %d (totals rare=%d common=%d) got %d", rare, want30[rare], want30[common], avgTie.PeakWeekday)
		}
	} else if avgTie.PeakWeekday != rhythmWeekdayOrder[0] && avgTie.PeakWeekday != rare && avgTie.PeakWeekday != common {
		t.Fatalf("unexpected peak weekday %d", avgTie.PeakWeekday)
	}

	// Mon-Sun order when focus and avg both tie: Monday and Tuesday same focus in a window where TotalDays match.
	mon := todayStart
	for mon.Weekday() != time.Monday {
		mon = mon.AddDate(0, 0, -1)
	}
	tueDay := todayStart
	for tueDay.Weekday() != time.Tuesday {
		tueDay = tueDay.AddDate(0, 0, -1)
	}
	orderTie := BuildFocusRhythm([]Record{
		focusAt("mon", mon.Add(10*time.Hour), 600, true, "工作"),
		focusAt("tue", tueDay.Add(10*time.Hour), 600, true, "工作"),
	}, now, "30d", "")
	if want30[1] == want30[2] && orderTie.PeakWeekday != 1 {
		t.Fatalf("Mon-Sun order tie-break want Monday got %d", orderTie.PeakWeekday)
	}
}

func TestBuildFocusRhythmEmptyAndZeroFilter(t *testing.T) {
	loc := testLocCST()
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, loc)

	empty := BuildFocusRhythm(nil, now, "30d", "")
	if empty.TotalFocusSec != 0 || empty.PeakHour != -1 || empty.PeakSlot != "" || empty.PeakWeekday != -1 {
		t.Fatalf("empty peaks: %+v", empty)
	}
	if len(empty.Hours) != 24 || len(empty.TimeSlots) != 6 || len(empty.Weekdays) != 7 {
		t.Fatalf("empty bucket lengths")
	}
	if empty.Tags == nil || empty.Hours == nil || empty.TimeSlots == nil || empty.Weekdays == nil {
		t.Fatalf("nil slices: %+v", empty)
	}
	todayStart := time.Date(2026, 12, 22, 0, 0, 0, 0, loc)
	want30 := bruteWeekdayTotals(todayStart.AddDate(0, 0, -29), todayStart)
	for _, wd := range empty.Weekdays {
		if wd.TotalDays != want30[wd.Weekday] || wd.AvgFocusSeconds != 0 {
			t.Fatalf("empty weekday %+v want TotalDays %d", wd, want30[wd.Weekday])
		}
	}

	allEmpty := BuildFocusRhythm(nil, now, RhythmRangeAll, "")
	for _, wd := range allEmpty.Weekdays {
		if wd.TotalDays != 0 {
			t.Fatalf("all-empty TotalDays should be 0: %+v", wd)
		}
	}

	filtered := BuildFocusRhythm([]Record{
		focusAt("x", now.Add(-time.Hour), 600, true, "工作"),
	}, now, "30d", "阅读")
	if filtered.TotalFocusSec != 0 || filtered.PeakHour != -1 || filtered.PeakSlotSharePct != 0 {
		t.Fatalf("filtered empty: %+v", filtered)
	}
	if len(filtered.Tags) != 1 || filtered.Tags[0].Tag != "工作" {
		t.Fatalf("filtered should keep range tags: %+v", filtered.Tags)
	}
}

func TestBuildFocusRhythmTimezoneConversion(t *testing.T) {
	cst := testLocCST()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, cst)

	// 16:00 UTC = 00:00 CST next calendar day; 23:00 UTC = 07:00 CST same day.
	utcAfternoon := time.Date(2026, 12, 21, 16, 0, 0, 0, time.UTC)
	utcNight := time.Date(2026, 12, 21, 23, 0, 0, 0, time.UTC)
	recs := []Record{
		focusAt("utc-next-day", utcAfternoon, 600, true, "工作"),
		focusAt("utc-morning", utcNight, 300, true, "工作"),
	}

	r := BuildFocusRhythm(recs, now, RhythmRangeAll, "")
	if r.Hours[0].FocusSeconds != 600 || r.Hours[0].Sessions != 1 {
		t.Fatalf("16:00 UTC should land in hour 0 CST, got hour0=%+v hours=%+v", r.Hours[0], hourDump(r))
	}
	if r.Hours[7].FocusSeconds != 300 {
		t.Fatalf("23:00 UTC should land in hour 7 CST, got hour7=%+v", r.Hours[7])
	}
	if r.TimeSlots[5].FocusSeconds != 600 { // lateNight includes hour 0
		t.Fatalf("hour 0 should be lateNight, slots=%+v", r.TimeSlots)
	}
	if r.TimeSlots[0].FocusSeconds != 300 { // earlyMorning 5-8, wait 7 is earlyMorning 5-8
		t.Fatalf("hour 7 should be earlyMorning, slots=%+v", r.TimeSlots)
	}

	utcNow := time.Date(2026, 12, 21, 16, 30, 0, 0, time.UTC)
	rUTC := BuildFocusRhythm(recs, utcNow, RhythmRangeAll, "")
	if rUTC.Hours[16].FocusSeconds != 600 {
		t.Fatalf("with now in UTC, 16:00 UTC should stay hour 16, got %+v", hourDump(rUTC))
	}
}

func hourDump(r FocusRhythm) []int {
	out := make([]int, 24)
	for i, h := range r.Hours {
		out[i] = h.FocusSeconds
	}
	return out
}

func TestStoreFocusRhythmCacheInvalidation(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	loc := testLocCST()
	now := time.Date(2026, 12, 22, 16, 0, 0, 0, loc)
	start := time.Date(2026, 12, 22, 10, 0, 0, 0, loc)

	if err := st.AppendRecord(focusAt("c1", start, 600, true, "工作")); err != nil {
		t.Fatalf("AppendRecord: %v", err)
	}

	r1, err := st.FocusRhythm(now, "30d", "")
	if err != nil || r1.TotalFocusSec != 600 || r1.PeakHour != 10 {
		t.Fatalf("first FocusRhythm: %+v err=%v", r1, err)
	}

	r1.Hours[10].FocusSeconds = -1
	r1.Weekdays[1].FocusSeconds = -1
	r1.Tags[0].FocusSeconds = -1
	r2, err := st.FocusRhythm(now, "30d", "")
	if err != nil || r2.Hours[10].FocusSeconds != 600 || r2.Weekdays[1].FocusSeconds != 600 || r2.Tags[0].FocusSeconds < 0 {
		t.Fatalf("cache polluted by caller mutation: %+v", r2)
	}

	rTag, err := st.FocusRhythm(now, "30d", "工作")
	if err != nil || rTag.TotalFocusSec != 600 {
		t.Fatalf("tagged cache: %+v err=%v", rTag, err)
	}
	r90, err := st.FocusRhythm(now, "90d", "")
	if err != nil || r90.TotalFocusSec != 600 {
		t.Fatalf("90d cache: %+v err=%v", r90, err)
	}

	if err := st.AppendRecord(focusAt("c2", start.Add(11*time.Hour), 300, true, "阅读")); err != nil {
		t.Fatalf("AppendRecord 2: %v", err)
	}
	r3, err := st.FocusRhythm(now, "30d", "")
	if err != nil || r3.TotalFocusSec != 900 || r3.TotalSessions != 2 {
		t.Fatalf("expected invalidation after append, got %+v err=%v", r3, err)
	}

	ok, err := st.DeleteRecord("c1")
	if err != nil || !ok {
		t.Fatalf("DeleteRecord: %v %v", ok, err)
	}
	r4, err := st.FocusRhythm(now, "30d", "")
	if err != nil || r4.TotalFocusSec != 300 || r4.PeakHour != 21 {
		t.Fatalf("expected invalidation after delete, got %+v err=%v", r4, err)
	}
}
