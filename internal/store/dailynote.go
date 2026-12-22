package store

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"maidoro/internal/i18n"
)

// BuildDailyMarkdown renders the localized daily focus report shared by clipboard copy and note sync.
func BuildDailyMarkdown(records []Record, now time.Time, goalMinutes int, locale string) string {
	day := SummarizeDay(records, now)
	bond := SummarizeBond(records, now)
	loc := now.Location()
	y, mo, d := now.In(loc).Date()
	dateLabel := fmt.Sprintf("%04d-%02d-%02d", y, int(mo), d)

	goalStatus := fmt.Sprintf("%d%%", dailyGoalPercent(day.FocusSeconds, goalMinutes))
	if goalMinutes > 0 && day.FocusSeconds >= goalMinutes*60 {
		goalStatus = i18n.T(locale, "md.daily.goalReached")
	}

	lines := []string{
		i18n.T(locale, "md.daily.heading", dateLabel),
		"",
		i18n.T(locale, "md.daily.summary",
			day.CompletedRounds,
			formatMarkdownDuration(locale, day.FocusSeconds),
			goalMinutes,
			goalStatus,
		),
		i18n.T(locale, "md.daily.streakBond", bond.CurrentStreak, bond.Level, i18n.BondTitle(locale, bond.Level)),
	}

	dayStart := time.Date(y, mo, d, 0, 0, 0, 0, loc)
	startUnix, endUnix := dayStart.Unix(), dayStart.AddDate(0, 0, 1).Unix()
	var sessions []Record
	for i := range records {
		r := &records[i]
		if r.Phase != PhaseFocus {
			continue
		}
		ts := recordTime(r).Unix()
		if ts < startUnix || ts >= endUnix {
			continue
		}
		sessions = append(sessions, *r)
	}
	if len(sessions) > 0 {
		sort.SliceStable(sessions, func(i, j int) bool {
			return recordTime(&sessions[i]).Before(recordTime(&sessions[j]))
		})
		lines = append(lines, "", i18n.T(locale, "md.daily.detailsHeading"))
		for i := range sessions {
			r := &sessions[i]
			start := r.StartedAt
			if start.IsZero() {
				start = r.EndedAt
			}
			local := start.In(loc)
			modePart := ""
			if r.Mode == TimerModeStopwatch {
				modePart = i18n.T(locale, "md.modeFlowTag")
			}
			statusPart := ""
			if !r.Completed {
				statusPart = i18n.T(locale, "md.incompleteTag")
			}
			tagPart := ""
			if r.Tag != "" {
				tagPart = " `#" + r.Tag + "`"
			}
			notePart := ""
			if r.Note != "" {
				notePart = " — " + r.Note
			}
			lines = append(lines, fmt.Sprintf("- %02d:%02d · %s%s%s%s%s",
				local.Hour(), local.Minute(),
				formatMarkdownDuration(locale, r.ActualSeconds),
				modePart, statusPart, tagPart, notePart,
			))
		}
	}
	return strings.Join(lines, "\n")
}

// DailyMarkdown loads records and renders today's localized daily focus report.
func (s *Store) DailyMarkdown(now time.Time, goalMinutes int, locale string) (string, error) {
	records, err := s.LoadRecords()
	if err != nil {
		return "", err
	}
	return BuildDailyMarkdown(records, now, goalMinutes, locale), nil
}

func dailyGoalPercent(focusSeconds, goalMinutes int) int {
	if goalMinutes <= 0 {
		return 0
	}
	pct := int(math.Round(float64(focusSeconds) / float64(goalMinutes*60) * 100))
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func formatMarkdownDuration(locale string, totalSeconds int) string {
	safe := max(totalSeconds, 0)
	hours := safe / 3600
	mins := (safe % 3600) / 60
	secs := safe % 60
	if hours > 0 {
		if mins > 0 {
			return i18n.T(locale, "duration.hoursMinutes", hours, mins)
		}
		return i18n.T(locale, "duration.hours", hours)
	}
	if mins > 0 {
		return i18n.T(locale, "duration.minutes", mins)
	}
	return i18n.T(locale, "duration.seconds", secs)
}
