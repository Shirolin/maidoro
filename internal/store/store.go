package store

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	PhaseFocus      = "focus"
	PhaseShortBreak = "shortBreak"
	PhaseLongBreak  = "longBreak"

	TimerModeCountdown = "countdown"
	TimerModeStopwatch = "stopwatch"

	AppearanceSystem = "system"
	AppearanceLight  = "light"
	AppearanceDark   = "dark"

	WheelScaleDirect = "direct"
	WheelScaleCtrl   = "ctrl"
	WheelScaleOff    = "off"

	maxTagLength = 20
	maxTagCount  = 16

	maxNoteLength = 120

	maxGuardItems      = 32
	maxGuardKeywordLen = 32

	settingsFileName    = "settings.json"
	recordsFileName     = "records.json"
	windowStateFileName = "window_state.json"
)

// FocusGuardSettings holds gentle distraction-guard preferences (in-memory matching only).
type FocusGuardSettings struct {
	Enabled         bool     `json:"enabled"`
	SoundAlert      bool     `json:"soundAlert"`
	GraceSeconds    int      `json:"graceSeconds"`
	CooldownSeconds int      `json:"cooldownSeconds"`
	Processes       []string `json:"processes"`
	TitleKeywords   []string `json:"titleKeywords"`
}

// DefaultFocusGuardSettings returns gentle defaults (disabled by default until user opts in).
func DefaultFocusGuardSettings() FocusGuardSettings {
	return FocusGuardSettings{
		Enabled:         false,
		SoundAlert:      false,
		GraceSeconds:    10,
		CooldownSeconds: 90,
		Processes:       []string{"steam.exe", "weixin.exe", "wechat.exe", "qq.exe"},
		TitleKeywords:   []string{"哔哩哔哩", "bilibili", "抖音", "youtube"},
	}
}

func normalizeGuardList(items []string, lower bool, maxLen int) []string {
	if len(items) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		t := strings.TrimSpace(raw)
		if t == "" {
			continue
		}
		if lower {
			t = strings.ToLower(t)
		}
		runes := []rune(t)
		if maxLen > 0 && len(runes) > maxLen {
			t = strings.TrimSpace(string(runes[:maxLen]))
		}
		if t == "" {
			continue
		}
		key := strings.ToLower(t)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, t)
		if len(out) >= maxGuardItems {
			break
		}
	}
	return out
}

func normalizeFocusGuardSettings(g FocusGuardSettings) FocusGuardSettings {
	if g.GraceSeconds < 5 {
		if g.GraceSeconds == 0 {
			g.GraceSeconds = 10
		} else {
			g.GraceSeconds = 5
		}
	}
	if g.GraceSeconds > 60 {
		g.GraceSeconds = 60
	}
	if g.CooldownSeconds < 30 {
		if g.CooldownSeconds == 0 {
			g.CooldownSeconds = 90
		} else {
			g.CooldownSeconds = 30
		}
	}
	if g.CooldownSeconds > 300 {
		g.CooldownSeconds = 300
	}
	g.Processes = normalizeGuardList(g.Processes, true, 64)
	g.TitleKeywords = normalizeGuardList(g.TitleKeywords, false, maxGuardKeywordLen)
	return g
}

var allowedAmbientTracks = []string{"rain", "fireplace", "wind", "cafe", "pink"}

// AmbientSettings holds multi-track ambient white-noise mixer preferences.
type AmbientSettings struct {
	Enabled     bool               `json:"enabled"`
	FollowFocus bool               `json:"followFocus"`
	Master      float64            `json:"master"`
	Tracks      map[string]float64 `json:"tracks"`
}

// DefaultAmbientSettings returns default mixer settings (gentle rain ready to toggle on).
func DefaultAmbientSettings() AmbientSettings {
	return AmbientSettings{
		Enabled:     false,
		FollowFocus: true,
		Master:      0.55,
		Tracks: map[string]float64{
			"rain":      0.65,
			"fireplace": 0,
			"wind":      0,
			"cafe":      0,
			"pink":      0,
		},
	}
}

func normalizeAmbientSettings(a AmbientSettings) AmbientSettings {
	if a.Master < 0 {
		a.Master = 0
	}
	if a.Master > 1 {
		a.Master = 1
	}
	tracks := make(map[string]float64, len(allowedAmbientTracks))
	for _, key := range allowedAmbientTracks {
		v := a.Tracks[key]
		if v < 0 {
			v = 0
		}
		if v > 1 {
			v = 1
		}
		tracks[key] = v
	}
	a.Tracks = tracks
	return a
}

// Settings holds persisted user preferences.
type Settings struct {
	FocusMinutes          int             `json:"focusMinutes"`
	ShortBreakMinutes     int             `json:"shortBreakMinutes"`
	LongBreakMinutes      int             `json:"longBreakMinutes"`
	RoundsBeforeLongBreak int             `json:"roundsBeforeLongBreak"`
	AutoStartBreak        bool            `json:"autoStartBreak"`
	AutoStartFocus        bool            `json:"autoStartFocus"`
	SoundEnabled          bool            `json:"soundEnabled"`
	SoundVolume           float64         `json:"soundVolume"`
	ActiveTheme           string          `json:"activeTheme"`
	OpenAtLogin           bool            `json:"openAtLogin"`
	HotkeyToggle          string          `json:"hotkeyToggle"`
	HotkeyVisibility      string          `json:"hotkeyVisibility"`
	HotkeyClickThrough    string          `json:"hotkeyClickThrough"`
	TimerMode             string          `json:"timerMode"`
	Tags                  []string        `json:"tags"`
	ActiveTag             string          `json:"activeTag"`
	ActiveNote            string          `json:"activeNote,omitempty"`
	Appearance            string             `json:"appearance"`
	Ambient               AmbientSettings    `json:"ambient"`
	FocusGuard            FocusGuardSettings `json:"focusGuard"`
	DailyGoalMinutes      int                `json:"dailyGoalMinutes"`
	WellnessReminders     bool               `json:"wellnessReminders"`
	WheelScaleMode        string             `json:"wheelScaleMode,omitempty"`
}

// DefaultSettings returns the default application settings.
func DefaultSettings() Settings {
	return Settings{
		FocusMinutes:          25,
		ShortBreakMinutes:     5,
		LongBreakMinutes:      15,
		RoundsBeforeLongBreak: 4,
		AutoStartBreak:        false,
		AutoStartFocus:        false,
		SoundEnabled:          true,
		SoundVolume:           0.7,
		ActiveTheme:           "pink-maid",
		OpenAtLogin:           false,
		HotkeyToggle:          "Ctrl+Alt+P",
		HotkeyVisibility:      "Ctrl+Alt+H",
		HotkeyClickThrough:    "Ctrl+Alt+T",
		TimerMode:             TimerModeCountdown,
		Tags:                  []string{"工作", "学习", "编码", "阅读"},
		ActiveTag:             "",
		Appearance:            AppearanceSystem,
		Ambient:               DefaultAmbientSettings(),
		FocusGuard:            DefaultFocusGuardSettings(),
		DailyGoalMinutes:      100,
		WellnessReminders:     true,
		WheelScaleMode:        WheelScaleCtrl,
	}
}

// NormalizeTag trims whitespace and clamps a tag to maxTagLength runes.
func NormalizeTag(raw string) string {
	t := strings.TrimSpace(raw)
	if t == "" {
		return ""
	}
	runes := []rune(t)
	if len(runes) > maxTagLength {
		t = strings.TrimSpace(string(runes[:maxTagLength]))
	}
	return t
}

// NormalizeNote trims whitespace, flattens line breaks/tabs, and clamps a focus note to maxNoteLength runes.
func NormalizeNote(raw string) string {
	s := strings.Join(strings.Fields(raw), " ")
	if s == "" {
		return ""
	}
	runes := []rune(s)
	if len(runes) > maxNoteLength {
		s = strings.TrimSpace(string(runes[:maxNoteLength]))
	}
	return s
}

func normalizeTags(tags []string) []string {
	if len(tags) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(tags))
	out := make([]string, 0, len(tags))
	for _, raw := range tags {
		t := NormalizeTag(raw)
		if t == "" {
			continue
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
		if len(out) >= maxTagCount {
			break
		}
	}
	return out
}

func normalizeTimerMode(mode string) string {
	if mode == TimerModeStopwatch {
		return TimerModeStopwatch
	}
	return TimerModeCountdown
}

func normalizeAppearance(mode string) string {
	switch mode {
	case AppearanceLight, AppearanceDark:
		return mode
	default:
		return AppearanceSystem
	}
}

func normalizeWheelScaleMode(mode string) string {
	switch mode {
	case WheelScaleDirect, WheelScaleCtrl, WheelScaleOff:
		return mode
	default:
		return WheelScaleCtrl
	}
}

func normalizeSettings(s Settings) Settings {
	def := DefaultSettings()
	if s.FocusMinutes <= 0 {
		s.FocusMinutes = def.FocusMinutes
	}
	if s.FocusMinutes > 180 {
		s.FocusMinutes = 180
	}
	if s.ShortBreakMinutes <= 0 {
		s.ShortBreakMinutes = def.ShortBreakMinutes
	}
	if s.ShortBreakMinutes > 60 {
		s.ShortBreakMinutes = 60
	}
	if s.LongBreakMinutes <= 0 {
		s.LongBreakMinutes = def.LongBreakMinutes
	}
	if s.LongBreakMinutes > 90 {
		s.LongBreakMinutes = 90
	}
	if s.RoundsBeforeLongBreak <= 0 {
		s.RoundsBeforeLongBreak = def.RoundsBeforeLongBreak
	}
	if s.RoundsBeforeLongBreak > 12 {
		s.RoundsBeforeLongBreak = 12
	}
	if s.SoundVolume < 0 {
		s.SoundVolume = 0
	}
	if s.SoundVolume > 1 {
		s.SoundVolume = 1
	}
	if s.ActiveTheme == "" {
		s.ActiveTheme = def.ActiveTheme
	}
	s.TimerMode = normalizeTimerMode(s.TimerMode)
	s.Tags = normalizeTags(s.Tags)
	s.ActiveTag = NormalizeTag(s.ActiveTag)
	s.ActiveNote = NormalizeNote(s.ActiveNote)
	s.Appearance = normalizeAppearance(s.Appearance)
	s.WheelScaleMode = normalizeWheelScaleMode(s.WheelScaleMode)
	s.Ambient = normalizeAmbientSettings(s.Ambient)
	s.FocusGuard = normalizeFocusGuardSettings(s.FocusGuard)
	if s.DailyGoalMinutes == 0 {
		s.DailyGoalMinutes = def.DailyGoalMinutes
	} else if s.DailyGoalMinutes < 15 {
		s.DailyGoalMinutes = 15
	} else if s.DailyGoalMinutes > 720 {
		s.DailyGoalMinutes = 720
	}
	return s
}

// Record represents a completed or skipped (actual >= 60s) pomodoro session.
type Record struct {
	ID             string    `json:"id"`
	StartedAt      time.Time `json:"startedAt"`
	EndedAt        time.Time `json:"endedAt"`
	Phase          string    `json:"phase"`
	PlannedSeconds int       `json:"plannedSeconds"`
	ActualSeconds  int       `json:"actualSeconds"`
	Completed      bool      `json:"completed"`
	Mode           string    `json:"mode,omitempty"`
	Tag            string    `json:"tag,omitempty"`
	Note           string    `json:"note,omitempty"`
}

// DaySummary aggregates focus statistics for a single local calendar day.
type DaySummary struct {
	Date            string `json:"date"`
	CompletedRounds int    `json:"completedRounds"`
	FocusSeconds    int    `json:"focusSeconds"`
	TotalRecords    int    `json:"totalRecords"`
}

// TagSummary aggregates focus statistics for a single tag.
type TagSummary struct {
	Tag             string `json:"tag"`
	CompletedRounds int    `json:"completedRounds"`
	FocusSeconds    int    `json:"focusSeconds"`
}

// BondSummary captures companion bond progression and consecutive focus streaks derived from records.
type BondSummary struct {
	Level           int    `json:"level"`
	Title           string `json:"title"`
	Points          int    `json:"points"`
	CurrentLevelPts int    `json:"currentLevelPts"`
	NextLevelPts    int    `json:"nextLevelPts"`
	TotalFocusSec   int    `json:"totalFocusSec"`
	TotalRounds     int    `json:"totalRounds"`
	CurrentStreak   int    `json:"currentStreak"`
	LongestStreak   int    `json:"longestStreak"`
	ActiveToday     bool   `json:"activeToday"`
}

// StatsSummary bundles today's summary, the last 7 days, 91-day heatmap, tag breakdown, bond progression, and recent records.
type StatsSummary struct {
	Today   DaySummary   `json:"today"`
	Week    []DaySummary `json:"week"`
	Heatmap []DaySummary `json:"heatmap"`
	Tags    []TagSummary `json:"tags"`
	Bond    BondSummary  `json:"bond"`
	Recent  []Record     `json:"recent"`
}

// WindowState holds persisted desktop pet window geometry and interaction flags.
type WindowState struct {
	X            int     `json:"x"`
	Y            int     `json:"y"`
	HasPosition  bool    `json:"hasPosition"`
	Scale        float64 `json:"scale"`
	Locked       bool    `json:"locked"`
	MiniMode     bool    `json:"miniMode"`
	ClickThrough bool    `json:"clickThrough"`
}

// DefaultWindowState returns the default window state.
func DefaultWindowState() WindowState {
	return WindowState{
		Scale: 1.0,
	}
}

func normalizeWindowState(ws WindowState) WindowState {
	if ws.Scale == 0 {
		ws.Scale = 1.0
	}
	if ws.Scale < 0.6 {
		ws.Scale = 0.6
	}
	if ws.Scale > 1.8 {
		ws.Scale = 1.8
	}
	return ws
}

// DefaultDir returns %APPDATA%\Maidoro (or os.UserConfigDir()/Maidoro).
func DefaultDir() (string, error) {
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, "Maidoro"), nil
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("store: resolve user config dir: %w", err)
	}
	return filepath.Join(cfgDir, "Maidoro"), nil
}

// Store manages atomic JSON persistence for settings, records, and window state.
type Store struct {
	mu  sync.RWMutex
	dir string
}

// New creates a Store backed by dir, creating the directory if needed.
func New(dir string) (*Store, error) {
	if dir == "" {
		var err error
		dir, err = DefaultDir()
		if err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("store: create dir %q: %w", dir, err)
	}
	return &Store{dir: dir}, nil
}

// NewDefault creates a Store in the default %APPDATA%\Maidoro directory.
func NewDefault() (*Store, error) {
	return New("")
}

// Dir returns the store root directory.
func (s *Store) Dir() string {
	return s.dir
}

// LoadSettings loads settings.json, returning DefaultSettings if missing.
func (s *Store) LoadSettings() (Settings, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	cfg := DefaultSettings()
	path := filepath.Join(s.dir, settingsFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("store: read settings: %w", err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return DefaultSettings(), fmt.Errorf("store: parse settings: %w", err)
	}
	return normalizeSettings(cfg), nil
}

// SaveSettings atomically writes settings.json.
func (s *Store) SaveSettings(cfg Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg = normalizeSettings(cfg)
	return writeJSONAtomic(filepath.Join(s.dir, settingsFileName), cfg)
}

// LoadWindowState loads window_state.json, returning DefaultWindowState if missing.
func (s *Store) LoadWindowState() (WindowState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ws := DefaultWindowState()
	path := filepath.Join(s.dir, windowStateFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ws, nil
		}
		return ws, fmt.Errorf("store: read window state: %w", err)
	}
	if err := json.Unmarshal(data, &ws); err != nil {
		return DefaultWindowState(), fmt.Errorf("store: parse window state: %w", err)
	}
	return normalizeWindowState(ws), nil
}

// SaveWindowState atomically writes window_state.json.
func (s *Store) SaveWindowState(ws WindowState) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ws = normalizeWindowState(ws)
	return writeJSONAtomic(filepath.Join(s.dir, windowStateFileName), ws)
}

// LoadRecords loads all records from records.json.
func (s *Store) LoadRecords() ([]Record, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.loadRecordsLocked()
}

func (s *Store) loadRecordsLocked() ([]Record, error) {
	path := filepath.Join(s.dir, recordsFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Record{}, nil
		}
		return nil, fmt.Errorf("store: read records: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return []Record{}, nil
	}
	var records []Record
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, fmt.Errorf("store: parse records: %w", err)
	}
	if records == nil {
		records = []Record{}
	}
	return records, nil
}

// AppendRecord appends a single record and atomically saves records.json.
func (s *Store) AppendRecord(rec Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	records, err := s.loadRecordsLocked()
	if err != nil {
		return err
	}
	if rec.ID == "" {
		rec.ID = fmt.Sprintf("%d-%d", rec.EndedAt.UnixNano(), len(records)+1)
	}
	rec.Note = NormalizeNote(rec.Note)
	records = append(records, rec)
	return writeJSONAtomic(filepath.Join(s.dir, recordsFileName), records)
}

// UpdateRecordNote updates the note of an existing record by ID and atomically saves records.json.
func (s *Store) UpdateRecordNote(id, note string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	records, err := s.loadRecordsLocked()
	if err != nil {
		return false, err
	}
	normalized := NormalizeNote(note)
	for i := range records {
		if records[i].ID == id {
			records[i].Note = normalized
			if err := writeJSONAtomic(filepath.Join(s.dir, recordsFileName), records); err != nil {
				return false, err
			}
			return true, nil
		}
	}
	return false, nil
}

// TodaySummary returns aggregated focus stats for the calendar day of now.
func (s *Store) TodaySummary(now time.Time) (DaySummary, error) {
	records, err := s.LoadRecords()
	if err != nil {
		return DaySummary{}, err
	}
	return SummarizeDay(records, now), nil
}

// WeeklySummary returns 7 daily summaries ending on now's calendar day (oldest to newest).
func (s *Store) WeeklySummary(now time.Time) ([]DaySummary, error) {
	records, err := s.LoadRecords()
	if err != nil {
		return nil, err
	}
	return SummarizeWeek(records, now), nil
}

// Stats returns today's summary, the 7-day breakdown, and up to recentLimit newest records.
func (s *Store) Stats(now time.Time, recentLimit int) (StatsSummary, error) {
	records, err := s.LoadRecords()
	if err != nil {
		return StatsSummary{}, err
	}
	heatmap := SummarizeDays(records, now, 91)
	week := append([]DaySummary(nil), heatmap[len(heatmap)-7:]...)
	today := week[len(week)-1]
	tags := SummarizeWeekTags(records, now)
	bond := SummarizeBond(records, now)

	sorted := make([]Record, len(records))
	copy(sorted, records)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].EndedAt.After(sorted[j].EndedAt)
	})
	if recentLimit > 0 && len(sorted) > recentLimit {
		sorted = sorted[:recentLimit]
	}

	return StatsSummary{
		Today:   today,
		Week:    week,
		Heatmap: heatmap,
		Tags:    tags,
		Bond:    bond,
		Recent:  sorted,
	}, nil
}

// BondSummary computes companion bond progression and focus streaks from all persisted records.
func (s *Store) BondSummary(now time.Time) (BondSummary, error) {
	records, err := s.LoadRecords()
	if err != nil {
		return SummarizeBond(nil, now), err
	}
	return SummarizeBond(records, now), nil
}

// SummarizeDay computes a DaySummary for the local calendar date of day.
func SummarizeDay(records []Record, day time.Time) DaySummary {
	loc := day.Location()
	targetKey := day.In(loc).Format("2006-01-02")
	sum := DaySummary{Date: targetKey}
	for _, r := range records {
		t := r.EndedAt
		if t.IsZero() {
			t = r.StartedAt
		}
		if t.In(loc).Format("2006-01-02") != targetKey {
			continue
		}
		sum.TotalRecords++
		if r.Phase == PhaseFocus {
			sum.FocusSeconds += r.ActualSeconds
			if r.Completed {
				sum.CompletedRounds++
			}
		}
	}
	return sum
}

// SummarizeWeek computes 7 DaySummaries ending on now's local calendar date (oldest first).
func SummarizeWeek(records []Record, now time.Time) []DaySummary {
	return SummarizeDays(records, now, 7)
}

// SummarizeDays computes `days` consecutive DaySummaries ending on now's local calendar date (oldest first).
func SummarizeDays(records []Record, now time.Time, days int) []DaySummary {
	if days <= 0 {
		return []DaySummary{}
	}
	loc := now.Location()
	endDate := time.Date(now.In(loc).Year(), now.In(loc).Month(), now.In(loc).Day(), 0, 0, 0, 0, loc)

	indexByDate := make(map[string]int, days)
	out := make([]DaySummary, days)
	for i := 0; i < days; i++ {
		d := endDate.AddDate(0, 0, i-(days-1))
		key := d.Format("2006-01-02")
		out[i] = DaySummary{Date: key}
		indexByDate[key] = i
	}

	for _, r := range records {
		t := r.EndedAt
		if t.IsZero() {
			t = r.StartedAt
		}
		key := t.In(loc).Format("2006-01-02")
		idx, ok := indexByDate[key]
		if !ok {
			continue
		}
		out[idx].TotalRecords++
		if r.Phase == PhaseFocus {
			out[idx].FocusSeconds += r.ActualSeconds
			if r.Completed {
				out[idx].CompletedRounds++
			}
		}
	}
	return out
}

// SummarizeWeekTags aggregates focus records over the last 7 calendar days by tag (descending by FocusSeconds).
func SummarizeWeekTags(records []Record, now time.Time) []TagSummary {
	loc := now.Location()
	endDate := time.Date(now.In(loc).Year(), now.In(loc).Month(), now.In(loc).Day(), 0, 0, 0, 0, loc)
	validDates := make(map[string]struct{}, 7)
	for i := 0; i < 7; i++ {
		d := endDate.AddDate(0, 0, i-6)
		validDates[d.Format("2006-01-02")] = struct{}{}
	}

	byTag := make(map[string]*TagSummary)
	for _, r := range records {
		if r.Phase != PhaseFocus || r.ActualSeconds <= 0 {
			continue
		}
		t := r.EndedAt
		if t.IsZero() {
			t = r.StartedAt
		}
		key := t.In(loc).Format("2006-01-02")
		if _, ok := validDates[key]; !ok {
			continue
		}
		tag := NormalizeTag(r.Tag)
		entry, exists := byTag[tag]
		if !exists {
			entry = &TagSummary{Tag: tag}
			byTag[tag] = entry
		}
		entry.FocusSeconds += r.ActualSeconds
		if r.Completed {
			entry.CompletedRounds++
		}
	}

	if len(byTag) == 0 {
		return []TagSummary{}
	}
	out := make([]TagSummary, 0, len(byTag))
	for _, entry := range byTag {
		out = append(out, *entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].FocusSeconds != out[j].FocusSeconds {
			return out[i].FocusSeconds > out[j].FocusSeconds
		}
		if out[i].CompletedRounds != out[j].CompletedRounds {
			return out[i].CompletedRounds > out[j].CompletedRounds
		}
		if out[i].Tag == "" {
			return false
		}
		if out[j].Tag == "" {
			return true
		}
		return out[i].Tag < out[j].Tag
	})
	return out
}

type bondTier struct {
	level  int
	minPts int
	title  string
}

var bondTiers = []bondTier{
	{level: 1, minPts: 0, title: "初次见面"},
	{level: 2, minPts: 60, title: "默契搭档"},
	{level: 3, minPts: 240, title: "贴心女仆"},
	{level: 4, minPts: 720, title: "灵魂拍档"},
	{level: 5, minPts: 1800, title: "心有灵犀"},
}

// SummarizeBond derives bond level, points, and consecutive focus-day streaks from all focus records.
func SummarizeBond(records []Record, now time.Time) BondSummary {
	loc := now.Location()
	todayDate := time.Date(now.In(loc).Year(), now.In(loc).Month(), now.In(loc).Day(), 0, 0, 0, 0, loc)
	todayKey := todayDate.Format("2006-01-02")
	yesterdayKey := todayDate.AddDate(0, 0, -1).Format("2006-01-02")

	var totalFocusSec int
	var totalRounds int
	activeDays := make(map[string]struct{})

	for _, r := range records {
		if r.Phase != PhaseFocus || r.ActualSeconds <= 0 {
			continue
		}
		totalFocusSec += r.ActualSeconds
		if r.Completed {
			totalRounds++
		}
		if r.ActualSeconds >= 60 {
			t := r.EndedAt
			if t.IsZero() {
				t = r.StartedAt
			}
			activeDays[t.In(loc).Format("2006-01-02")] = struct{}{}
		}
	}

	points := totalFocusSec/60 + totalRounds*5

	tierIdx := 0
	for i := range bondTiers {
		if points >= bondTiers[i].minPts {
			tierIdx = i
		}
	}
	curTier := bondTiers[tierIdx]
	nextPts := points
	if tierIdx+1 < len(bondTiers) {
		nextPts = bondTiers[tierIdx+1].minPts
	}

	_, activeToday := activeDays[todayKey]
	_, activeYesterday := activeDays[yesterdayKey]

	// Compute current streak (forgiving: keeps streak alive through today if yesterday was active).
	currentStreak := 0
	if activeToday || activeYesterday {
		cursor := todayDate
		if !activeToday {
			cursor = todayDate.AddDate(0, 0, -1)
		}
		for {
			if _, ok := activeDays[cursor.Format("2006-01-02")]; !ok {
				break
			}
			currentStreak++
			cursor = cursor.AddDate(0, 0, -1)
		}
	}

	// Compute longest historical streak across sorted unique active dates.
	longestStreak := 0
	if len(activeDays) > 0 {
		dates := make([]time.Time, 0, len(activeDays))
		for key := range activeDays {
			if parsed, err := time.ParseInLocation("2006-01-02", key, loc); err == nil {
				dates = append(dates, parsed)
			}
		}
		sort.Slice(dates, func(i, j int) bool { return dates[i].Before(dates[j]) })
		run := 0
		for i, d := range dates {
			if i == 0 {
				run = 1
			} else {
				prevNext := dates[i-1].AddDate(0, 0, 1)
				if prevNext.Year() == d.Year() && prevNext.Month() == d.Month() && prevNext.Day() == d.Day() {
					run++
				} else {
					run = 1
				}
			}
			if run > longestStreak {
				longestStreak = run
			}
		}
	}
	if currentStreak > longestStreak {
		longestStreak = currentStreak
	}

	return BondSummary{
		Level:           curTier.level,
		Title:           curTier.title,
		Points:          points,
		CurrentLevelPts: curTier.minPts,
		NextLevelPts:    nextPts,
		TotalFocusSec:   totalFocusSec,
		TotalRounds:     totalRounds,
		CurrentStreak:   currentStreak,
		LongestStreak:   longestStreak,
		ActiveToday:     activeToday,
	}
}

// ExportCSV writes all records in UTF-8 (with BOM for Excel compatibility) to w.
func (s *Store) ExportCSV(w io.Writer) error {
	records, err := s.LoadRecords()
	if err != nil {
		return err
	}
	return WriteRecordsCSV(w, records)
}

// ExportCSVToFile atomically writes all records as CSV to targetPath.
func (s *Store) ExportCSVToFile(targetPath string) error {
	records, err := s.LoadRecords()
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := WriteRecordsCSV(&buf, records); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return fmt.Errorf("store: create export dir: %w", err)
	}
	return writeFileAtomic(targetPath, buf.Bytes())
}

// WriteRecordsCSV formats records as CSV with UTF-8 BOM.
func WriteRecordsCSV(w io.Writer, records []Record) error {
	// UTF-8 BOM so Windows Excel opens UTF-8 CSV cleanly.
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{
		"id",
		"started_at",
		"ended_at",
		"phase",
		"planned_seconds",
		"actual_seconds",
		"completed",
		"mode",
		"tag",
		"note",
	}); err != nil {
		return err
	}
	for _, r := range records {
		mode := r.Mode
		if mode == "" {
			mode = TimerModeCountdown
		}
		if err := cw.Write([]string{
			r.ID,
			r.StartedAt.Format(time.RFC3339),
			r.EndedAt.Format(time.RFC3339),
			r.Phase,
			strconv.Itoa(r.PlannedSeconds),
			strconv.Itoa(r.ActualSeconds),
			strconv.FormatBool(r.Completed),
			mode,
			r.Tag,
			r.Note,
		}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func writeJSONAtomic(targetPath string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("store: marshal %s: %w", filepath.Base(targetPath), err)
	}
	data = append(data, '\n')
	return writeFileAtomic(targetPath, data)
}

func writeFileAtomic(targetPath string, data []byte) error {
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("store: mkdir %q: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".maidoro-tmp-*")
	if err != nil {
		return fmt.Errorf("store: create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("store: write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("store: sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("store: close temp file: %w", err)
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return fmt.Errorf("store: rename %q -> %q: %w", tmpPath, targetPath, err)
	}
	cleanup = false
	return nil
}
