package store

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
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
	PetOpacity            float64            `json:"petOpacity,omitempty"`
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
		PetOpacity:            1.0,
	}
}

// NormalizeTag trims whitespace and clamps a tag to maxTagLength runes.
func NormalizeTag(raw string) string {
	t := strings.TrimSpace(raw)
	if t == "" {
		return ""
	}
	// Fast path: 1 rune >= 1 byte, so len(t) <= maxTagLength guarantees rune count <= maxTagLength.
	if len(t) <= maxTagLength {
		return t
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
	if s.PetOpacity == 0 {
		s.PetOpacity = 1.0
	} else if s.PetOpacity < 0.6 {
		s.PetOpacity = 0.6
	} else if s.PetOpacity > 1.0 {
		s.PetOpacity = 1.0
	}
	s.PetOpacity = math.Round(s.PetOpacity*100) / 100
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

type statsCacheKey struct {
	gen         uint64
	dayNum      int
	locOffset   int
	locName     string
	recentLimit int
}

type statsCacheEntry struct {
	valid bool
	key   statsCacheKey
	val   StatsSummary
}

type bondCacheKey struct {
	gen       uint64
	dayNum    int
	locOffset int
	locName   string
}

type bondCacheEntry struct {
	valid bool
	key   bondCacheKey
	val   BondSummary
}

type weeklyCacheKey struct {
	gen        uint64
	dayNum     int
	locOffset  int
	locName    string
	weekOffset int
}

type weeklyCacheEntry struct {
	valid bool
	key   weeklyCacheKey
	val   WeeklyReport
}

// Store manages atomic JSON persistence for settings, records, and window state
// with write-through in-memory caching for hot read/stats paths.
type Store struct {
	mu  sync.RWMutex
	dir string

	settingsLoaded    bool
	settings          Settings
	windowStateLoaded bool
	windowState       WindowState
	recordsLoaded     bool
	records           []Record
	recordsGen        uint64

	statsCache  statsCacheEntry
	bondCache   bondCacheEntry
	weeklyCache weeklyCacheEntry
}

func cloneSettings(cfg Settings) Settings {
	if cfg.Tags != nil {
		cfg.Tags = append([]string(nil), cfg.Tags...)
	}
	if cfg.Ambient.Tracks != nil {
		tracks := make(map[string]float64, len(cfg.Ambient.Tracks))
		for k, v := range cfg.Ambient.Tracks {
			tracks[k] = v
		}
		cfg.Ambient.Tracks = tracks
	}
	if cfg.FocusGuard.Processes != nil {
		cfg.FocusGuard.Processes = append([]string(nil), cfg.FocusGuard.Processes...)
	}
	if cfg.FocusGuard.TitleKeywords != nil {
		cfg.FocusGuard.TitleKeywords = append([]string(nil), cfg.FocusGuard.TitleKeywords...)
	}
	return cfg
}

func cloneStatsSummary(s StatsSummary) StatsSummary {
	if s.Week != nil {
		s.Week = append([]DaySummary(nil), s.Week...)
	}
	if s.Heatmap != nil {
		s.Heatmap = append([]DaySummary(nil), s.Heatmap...)
	}
	if s.Tags != nil {
		s.Tags = append([]TagSummary(nil), s.Tags...)
	}
	if s.Recent != nil {
		s.Recent = append([]Record(nil), s.Recent...)
	}
	return s
}

func cloneWeeklyReport(r WeeklyReport) WeeklyReport {
	if r.Days != nil {
		r.Days = append([]DaySummary(nil), r.Days...)
	}
	if r.Tags != nil {
		r.Tags = append([]TagSummary(nil), r.Tags...)
	}
	if r.Notes != nil {
		r.Notes = append([]WeeklyNoteItem(nil), r.Notes...)
	}
	return r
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
	if s.settingsLoaded {
		cfg := cloneSettings(s.settings)
		s.mu.RUnlock()
		return cfg, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := s.loadSettingsLocked()
	if err != nil {
		return cfg, err
	}
	return cloneSettings(cfg), nil
}

func (s *Store) loadSettingsLocked() (Settings, error) {
	if s.settingsLoaded {
		return s.settings, nil
	}
	cfg := DefaultSettings()
	path := filepath.Join(s.dir, settingsFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.settings = cfg
			s.settingsLoaded = true
			return cfg, nil
		}
		return cfg, fmt.Errorf("store: read settings: %w", err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return DefaultSettings(), fmt.Errorf("store: parse settings: %w", err)
	}
	cfg = normalizeSettings(cfg)
	s.settings = cfg
	s.settingsLoaded = true
	return cfg, nil
}

// SaveSettings atomically writes settings.json.
func (s *Store) SaveSettings(cfg Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg = normalizeSettings(cfg)
	if err := writeJSONAtomic(filepath.Join(s.dir, settingsFileName), cfg); err != nil {
		return err
	}
	s.settings = cloneSettings(cfg)
	s.settingsLoaded = true
	return nil
}

// LoadWindowState loads window_state.json, returning DefaultWindowState if missing.
func (s *Store) LoadWindowState() (WindowState, error) {
	s.mu.RLock()
	if s.windowStateLoaded {
		ws := s.windowState
		s.mu.RUnlock()
		return ws, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadWindowStateLocked()
}

func (s *Store) loadWindowStateLocked() (WindowState, error) {
	if s.windowStateLoaded {
		return s.windowState, nil
	}
	ws := DefaultWindowState()
	path := filepath.Join(s.dir, windowStateFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.windowState = ws
			s.windowStateLoaded = true
			return ws, nil
		}
		return ws, fmt.Errorf("store: read window state: %w", err)
	}
	if err := json.Unmarshal(data, &ws); err != nil {
		return DefaultWindowState(), fmt.Errorf("store: parse window state: %w", err)
	}
	ws = normalizeWindowState(ws)
	s.windowState = ws
	s.windowStateLoaded = true
	return ws, nil
}

// SaveWindowState atomically writes window_state.json.
func (s *Store) SaveWindowState(ws WindowState) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ws = normalizeWindowState(ws)
	if err := writeJSONAtomic(filepath.Join(s.dir, windowStateFileName), ws); err != nil {
		return err
	}
	s.windowState = ws
	s.windowStateLoaded = true
	return nil
}

// LoadRecords loads all records from records.json.
func (s *Store) LoadRecords() ([]Record, error) {
	s.mu.RLock()
	if s.recordsLoaded {
		out := make([]Record, len(s.records))
		copy(out, s.records)
		s.mu.RUnlock()
		return out, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	recs, err := s.loadRecordsLocked()
	if err != nil {
		return nil, err
	}
	out := make([]Record, len(recs))
	copy(out, recs)
	return out, nil
}

func (s *Store) loadRecordsLocked() ([]Record, error) {
	if s.recordsLoaded {
		return s.records, nil
	}
	path := filepath.Join(s.dir, recordsFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.records = []Record{}
			s.recordsLoaded = true
			return s.records, nil
		}
		return nil, fmt.Errorf("store: read records: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		s.records = []Record{}
		s.recordsLoaded = true
		return s.records, nil
	}
	var records []Record
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, fmt.Errorf("store: parse records: %w", err)
	}
	if records == nil {
		records = []Record{}
	}
	s.records = records
	s.recordsLoaded = true
	return s.records, nil
}

func (s *Store) setRecordsLocked(records []Record) {
	if records == nil {
		records = []Record{}
	}
	s.records = records
	s.recordsLoaded = true
	s.recordsGen++
	s.statsCache.valid = false
	s.bondCache.valid = false
	s.weeklyCache.valid = false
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
	updated := make([]Record, len(records)+1)
	copy(updated, records)
	updated[len(records)] = rec
	if err := writeJSONAtomic(filepath.Join(s.dir, recordsFileName), updated); err != nil {
		return err
	}
	s.setRecordsLocked(updated)
	return nil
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
			updated := make([]Record, len(records))
			copy(updated, records)
			updated[i].Note = normalized
			if err := writeJSONAtomic(filepath.Join(s.dir, recordsFileName), updated); err != nil {
				return false, err
			}
			s.setRecordsLocked(updated)
			return true, nil
		}
	}
	return false, nil
}

// DeleteRecord removes a record by ID and atomically saves records.json.
func (s *Store) DeleteRecord(id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	records, err := s.loadRecordsLocked()
	if err != nil {
		return false, err
	}
	idx := -1
	for i := range records {
		if records[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false, nil
	}
	updated := make([]Record, 0, len(records)-1)
	updated = append(updated, records[:idx]...)
	updated = append(updated, records[idx+1:]...)
	if err := writeJSONAtomic(filepath.Join(s.dir, recordsFileName), updated); err != nil {
		return false, err
	}
	s.setRecordsLocked(updated)
	return true, nil
}

// ManualRecordInput describes a user-entered completed focus record.
type ManualRecordInput struct {
	EndedAt       string `json:"endedAt"`
	ActualMinutes int    `json:"actualMinutes"`
	Mode          string `json:"mode,omitempty"`
	Tag           string `json:"tag,omitempty"`
	Note          string `json:"note,omitempty"`
}

func parseManualTime(raw string, now time.Time) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return now, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	loc := now.Location()
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("store: invalid endedAt time %q", raw)
}

// AddManualRecord validates and appends a manually backfilled completed focus record.
func (s *Store) AddManualRecord(input ManualRecordInput, now time.Time) (Record, error) {
	if input.ActualMinutes < 1 || input.ActualMinutes > 240 {
		return Record{}, fmt.Errorf("store: actualMinutes must be between 1 and 240")
	}
	endedAt, err := parseManualTime(input.EndedAt, now)
	if err != nil {
		return Record{}, err
	}
	actualSec := input.ActualMinutes * 60
	mode := normalizeTimerMode(input.Mode)
	plannedSec := actualSec
	if mode == TimerModeStopwatch {
		plannedSec = 0
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	records, err := s.loadRecordsLocked()
	if err != nil {
		return Record{}, err
	}
	rec := Record{
		ID:             fmt.Sprintf("manual-%d-%d", now.UnixMilli(), len(records)+1),
		StartedAt:      endedAt.Add(-time.Duration(actualSec) * time.Second),
		EndedAt:        endedAt,
		Phase:          PhaseFocus,
		PlannedSeconds: plannedSec,
		ActualSeconds:  actualSec,
		Completed:      true,
		Mode:           mode,
		Tag:            NormalizeTag(input.Tag),
		Note:           NormalizeNote(input.Note),
	}
	updated := make([]Record, len(records)+1)
	copy(updated, records)
	updated[len(records)] = rec
	if err := writeJSONAtomic(filepath.Join(s.dir, recordsFileName), updated); err != nil {
		return Record{}, err
	}
	s.setRecordsLocked(updated)
	return rec, nil
}

const (
	BackupFormat   = "maidoro-backup"
	BackupVersion  = 1
	maxBackupBytes = 32 << 20 // 32 MiB safety limit
)

// BackupData is the portable JSON backup bundle for settings, window state, and records.
type BackupData struct {
	Format      string      `json:"format"`
	Version     int         `json:"version"`
	ExportedAt  time.Time   `json:"exportedAt"`
	Settings    Settings    `json:"settings"`
	WindowState WindowState `json:"windowState"`
	Records     []Record    `json:"records"`
}

// RestoreSummary reports what was persisted after a backup import.
type RestoreSummary struct {
	Settings    Settings
	WindowState WindowState
	RecordCount int
	AddedCount  int
}

func normalizeRecord(r Record, fallbackIdx int) (Record, bool) {
	if r.EndedAt.IsZero() && r.StartedAt.IsZero() {
		return Record{}, false
	}
	if r.ActualSeconds < 0 {
		return Record{}, false
	}
	if r.EndedAt.IsZero() {
		r.EndedAt = r.StartedAt.Add(time.Duration(r.ActualSeconds) * time.Second)
	}
	if r.StartedAt.IsZero() {
		r.StartedAt = r.EndedAt.Add(-time.Duration(r.ActualSeconds) * time.Second)
	}
	switch r.Phase {
	case PhaseFocus, PhaseShortBreak, PhaseLongBreak:
	default:
		r.Phase = PhaseFocus
	}
	if r.PlannedSeconds < 0 {
		r.PlannedSeconds = 0
	}
	r.Mode = normalizeTimerMode(r.Mode)
	r.Tag = NormalizeTag(r.Tag)
	r.Note = NormalizeNote(r.Note)
	if strings.TrimSpace(r.ID) == "" {
		r.ID = fmt.Sprintf("restored-%d-%d", r.EndedAt.UnixNano(), fallbackIdx+1)
	}
	return r, true
}

// ExportBackupToFile atomically writes settings, window state, and all records as a JSON backup.
func (s *Store) ExportBackupToFile(targetPath string) (int, error) {
	s.mu.Lock()
	cfg, err := s.loadSettingsLocked()
	if err != nil {
		s.mu.Unlock()
		return 0, err
	}
	ws, err := s.loadWindowStateLocked()
	if err != nil {
		s.mu.Unlock()
		return 0, err
	}
	recs, err := s.loadRecordsLocked()
	if err != nil {
		s.mu.Unlock()
		return 0, err
	}
	cfg = cloneSettings(cfg)
	records := make([]Record, len(recs))
	copy(records, recs)
	s.mu.Unlock()

	bundle := BackupData{
		Format:      BackupFormat,
		Version:     BackupVersion,
		ExportedAt:  time.Now(),
		Settings:    cfg,
		WindowState: ws,
		Records:     records,
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return 0, fmt.Errorf("store: create backup dir: %w", err)
	}
	if err := writeJSONAtomic(targetPath, bundle); err != nil {
		return 0, err
	}
	return len(records), nil
}

// RestoreBackupFromFile validates a JSON backup and restores settings, window state, and records.
// mode may be "merge" (default, keeps existing records and appends missing IDs) or "replace".
func (s *Store) RestoreBackupFromFile(srcPath, mode string) (RestoreSummary, error) {
	info, err := os.Stat(srcPath)
	if err != nil {
		return RestoreSummary{}, fmt.Errorf("无法读取备份文件：%w", err)
	}
	if info.Size() > maxBackupBytes {
		return RestoreSummary{}, errors.New("备份文件过大（超过 32 MB）")
	}
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return RestoreSummary{}, fmt.Errorf("读取备份文件失败：%w", err)
	}

	var bundle BackupData
	if err := json.Unmarshal(raw, &bundle); err != nil {
		return RestoreSummary{}, fmt.Errorf("备份 JSON 解析失败：%w", err)
	}
	if bundle.Format != BackupFormat {
		return RestoreSummary{}, errors.New("不是有效的 Maidoro 备份文件（缺少 format 标识）")
	}
	if bundle.Version != BackupVersion {
		return RestoreSummary{}, fmt.Errorf("不支持的备份版本：v%d", bundle.Version)
	}

	cfg := normalizeSettings(bundle.Settings)
	ws := normalizeWindowState(bundle.WindowState)

	s.mu.Lock()
	defer s.mu.Unlock()

	var finalRecords []Record
	addedCount := 0
	if mode == "replace" {
		seen := make(map[string]struct{}, len(bundle.Records))
		finalRecords = make([]Record, 0, len(bundle.Records))
		for i, rawRec := range bundle.Records {
			rec, ok := normalizeRecord(rawRec, i)
			if !ok {
				continue
			}
			if _, dup := seen[rec.ID]; dup {
				continue
			}
			seen[rec.ID] = struct{}{}
			finalRecords = append(finalRecords, rec)
		}
		addedCount = len(finalRecords)
	} else {
		existing, err := s.loadRecordsLocked()
		if err != nil {
			return RestoreSummary{}, err
		}
		seen := make(map[string]struct{}, len(existing)+len(bundle.Records))
		finalRecords = make([]Record, 0, len(existing)+len(bundle.Records))
		for _, rec := range existing {
			seen[rec.ID] = struct{}{}
			finalRecords = append(finalRecords, rec)
		}
		for i, rawRec := range bundle.Records {
			rec, ok := normalizeRecord(rawRec, i)
			if !ok {
				continue
			}
			if _, dup := seen[rec.ID]; dup {
				continue
			}
			seen[rec.ID] = struct{}{}
			finalRecords = append(finalRecords, rec)
			addedCount++
		}
	}

	sort.Slice(finalRecords, func(i, j int) bool {
		return finalRecords[i].EndedAt.Before(finalRecords[j].EndedAt)
	})

	if err := writeJSONAtomic(filepath.Join(s.dir, settingsFileName), cfg); err != nil {
		return RestoreSummary{}, err
	}
	if err := writeJSONAtomic(filepath.Join(s.dir, windowStateFileName), ws); err != nil {
		return RestoreSummary{}, err
	}
	if err := writeJSONAtomic(filepath.Join(s.dir, recordsFileName), finalRecords); err != nil {
		return RestoreSummary{}, err
	}
	s.settings = cloneSettings(cfg)
	s.settingsLoaded = true
	s.windowState = ws
	s.windowStateLoaded = true
	s.setRecordsLocked(finalRecords)
	return RestoreSummary{
		Settings:    cfg,
		WindowState: ws,
		RecordCount: len(finalRecords),
		AddedCount:  addedCount,
	}, nil
}

// civilDayNumber converts a Gregorian calendar date (year, month 1..12, day 1..31)
// to a monotonic integer day number (days since 1970-01-01).
func civilDayNumber(y, m, d int) int {
	if m <= 2 {
		y--
	}
	era := y / 400
	if y < 0 && y%400 != 0 {
		era--
	}
	yoe := y - era*400
	mp := m + 9
	if m > 2 {
		mp = m - 3
	}
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

func formatCivilDate(y int, m time.Month, d int) string {
	var buf [10]byte
	buf[0] = byte('0' + (y/1000)%10)
	buf[1] = byte('0' + (y/100)%10)
	buf[2] = byte('0' + (y/10)%10)
	buf[3] = byte('0' + y%10)
	buf[4] = '-'
	mm := int(m)
	buf[5] = byte('0' + mm/10)
	buf[6] = byte('0' + mm%10)
	buf[7] = '-'
	buf[8] = byte('0' + d/10)
	buf[9] = byte('0' + d%10)
	return string(buf[:])
}

func timeDayKey(now time.Time) (dayNum int, locOffset int, locName string) {
	loc := now.Location()
	localNow := now.In(loc)
	y, m, d := localNow.Date()
	_, offset := localNow.Zone()
	return civilDayNumber(y, int(m), d), offset, loc.String()
}

// TodaySummary returns aggregated focus stats for the calendar day of now.
func (s *Store) TodaySummary(now time.Time) (DaySummary, error) {
	dayNum, locOffset, locName := timeDayKey(now)

	s.mu.RLock()
	if s.recordsLoaded {
		if s.statsCache.valid &&
			s.statsCache.key.gen == s.recordsGen &&
			s.statsCache.key.dayNum == dayNum &&
			s.statsCache.key.locOffset == locOffset &&
			s.statsCache.key.locName == locName {
			today := s.statsCache.val.Today
			s.mu.RUnlock()
			return today, nil
		}
		today := SummarizeDay(s.records, now)
		s.mu.RUnlock()
		return today, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	records, err := s.loadRecordsLocked()
	if err != nil {
		return DaySummary{}, err
	}
	return SummarizeDay(records, now), nil
}

// WeeklySummary returns 7 daily summaries ending on now's calendar day (oldest to newest).
func (s *Store) WeeklySummary(now time.Time) ([]DaySummary, error) {
	s.mu.RLock()
	if s.recordsLoaded {
		res := SummarizeWeek(s.records, now)
		s.mu.RUnlock()
		return res, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	records, err := s.loadRecordsLocked()
	if err != nil {
		return nil, err
	}
	return SummarizeWeek(records, now), nil
}

// Stats returns today's summary, the 7-day breakdown, and up to recentLimit newest records.
func (s *Store) Stats(now time.Time, recentLimit int) (StatsSummary, error) {
	dayNum, locOffset, locName := timeDayKey(now)

	s.mu.RLock()
	if s.recordsLoaded &&
		s.statsCache.valid &&
		s.statsCache.key.gen == s.recordsGen &&
		s.statsCache.key.dayNum == dayNum &&
		s.statsCache.key.locOffset == locOffset &&
		s.statsCache.key.locName == locName &&
		s.statsCache.key.recentLimit == recentLimit {
		res := cloneStatsSummary(s.statsCache.val)
		s.mu.RUnlock()
		return res, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	records, err := s.loadRecordsLocked()
	if err != nil {
		return StatsSummary{}, err
	}
	key := statsCacheKey{
		gen:         s.recordsGen,
		dayNum:      dayNum,
		locOffset:   locOffset,
		locName:     locName,
		recentLimit: recentLimit,
	}
	if s.statsCache.valid && s.statsCache.key == key {
		return cloneStatsSummary(s.statsCache.val), nil
	}

	res := buildStatsSummary(records, now, recentLimit)
	s.statsCache = statsCacheEntry{
		valid: true,
		key:   key,
		val:   res,
	}
	s.bondCache = bondCacheEntry{
		valid: true,
		key: bondCacheKey{
			gen:       s.recordsGen,
			dayNum:    dayNum,
			locOffset: locOffset,
			locName:   locName,
		},
		val: res.Bond,
	}
	return cloneStatsSummary(res), nil
}

// BondSummary computes companion bond progression and focus streaks from all persisted records.
func (s *Store) BondSummary(now time.Time) (BondSummary, error) {
	dayNum, locOffset, locName := timeDayKey(now)

	s.mu.RLock()
	if s.recordsLoaded &&
		s.bondCache.valid &&
		s.bondCache.key.gen == s.recordsGen &&
		s.bondCache.key.dayNum == dayNum &&
		s.bondCache.key.locOffset == locOffset &&
		s.bondCache.key.locName == locName {
		val := s.bondCache.val
		s.mu.RUnlock()
		return val, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	records, err := s.loadRecordsLocked()
	if err != nil {
		return SummarizeBond(nil, now), err
	}
	key := bondCacheKey{
		gen:       s.recordsGen,
		dayNum:    dayNum,
		locOffset: locOffset,
		locName:   locName,
	}
	if s.bondCache.valid && s.bondCache.key == key {
		return s.bondCache.val, nil
	}
	val := SummarizeBond(records, now)
	s.bondCache = bondCacheEntry{
		valid: true,
		key:   key,
		val:   val,
	}
	return val, nil
}

// WeeklyNoteItem represents a focus session with a non-empty note inside a calendar week.
type WeeklyNoteItem struct {
	ID            string    `json:"id"`
	StartedAt     time.Time `json:"startedAt"`
	EndedAt       time.Time `json:"endedAt"`
	ActualSeconds int       `json:"actualSeconds"`
	Mode          string    `json:"mode,omitempty"`
	Tag           string    `json:"tag,omitempty"`
	Note          string    `json:"note"`
}

// WeeklyReport aggregates a Monday-Sunday calendar week with week-over-week comparison and full notes.
type WeeklyReport struct {
	WeekOffset      int              `json:"weekOffset"`
	StartDate       string           `json:"startDate"`
	EndDate         string           `json:"endDate"`
	TotalFocusSec   int              `json:"totalFocusSec"`
	CompletedRounds int              `json:"completedRounds"`
	ActiveDays      int              `json:"activeDays"`
	AvgDailySec     int              `json:"avgDailySec"`
	PrevFocusSec    int              `json:"prevFocusSec"`
	PrevRounds      int              `json:"prevRounds"`
	DeltaFocusSec   int              `json:"deltaFocusSec"`
	DeltaRounds     int              `json:"deltaRounds"`
	DeltaFocusPct   int              `json:"deltaFocusPct"`
	HasPrevData     bool             `json:"hasPrevData"`
	PeakDayDate     string           `json:"peakDayDate,omitempty"`
	PeakDayFocusSec int              `json:"peakDayFocusSec"`
	Days            []DaySummary     `json:"days"`
	Tags            []TagSummary     `json:"tags"`
	Notes           []WeeklyNoteItem `json:"notes"`
}

// WeeklyReport computes a calendar-week report (weekOffset: 0 = this week, -1 = last week, ...).
func (s *Store) WeeklyReport(now time.Time, weekOffset int) (WeeklyReport, error) {
	if weekOffset > 0 {
		weekOffset = 0
	}
	if weekOffset < -52 {
		weekOffset = -52
	}
	dayNum, locOffset, locName := timeDayKey(now)

	s.mu.RLock()
	if s.recordsLoaded &&
		s.weeklyCache.valid &&
		s.weeklyCache.key.gen == s.recordsGen &&
		s.weeklyCache.key.dayNum == dayNum &&
		s.weeklyCache.key.locOffset == locOffset &&
		s.weeklyCache.key.locName == locName &&
		s.weeklyCache.key.weekOffset == weekOffset {
		res := cloneWeeklyReport(s.weeklyCache.val)
		s.mu.RUnlock()
		return res, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	records, err := s.loadRecordsLocked()
	if err != nil {
		return BuildWeeklyReport(nil, now, weekOffset), err
	}
	key := weeklyCacheKey{
		gen:        s.recordsGen,
		dayNum:     dayNum,
		locOffset:  locOffset,
		locName:    locName,
		weekOffset: weekOffset,
	}
	if s.weeklyCache.valid && s.weeklyCache.key == key {
		return cloneWeeklyReport(s.weeklyCache.val), nil
	}
	res := BuildWeeklyReport(records, now, weekOffset)
	s.weeklyCache = weeklyCacheEntry{
		valid: true,
		key:   key,
		val:   res,
	}
	return cloneWeeklyReport(res), nil
}

// BuildWeeklyReport aggregates a Monday-to-Sunday calendar week and compares it with the preceding week.
func BuildWeeklyReport(records []Record, now time.Time, weekOffset int) WeeklyReport {
	if weekOffset > 0 {
		weekOffset = 0
	}
	if weekOffset < -52 {
		weekOffset = -52
	}

	loc := now.Location()
	localNow := now.In(loc)
	ny, nm, nd := localNow.Date()
	today := time.Date(ny, nm, nd, 0, 0, 0, 0, loc)
	// Monday = 0 .. Sunday = 6
	weekdayIdx := (int(today.Weekday()) + 6) % 7
	thisMonday := today.AddDate(0, 0, -weekdayIdx)
	targetMonday := thisMonday.AddDate(0, 0, weekOffset*7)
	prevMonday := targetMonday.AddDate(0, 0, -7)
	targetEnd := targetMonday.AddDate(0, 0, 7)

	prevStartUnix := prevMonday.Unix()
	targetEndUnix := targetEnd.Unix()
	uniformDays := (targetEndUnix - prevStartUnix) == 14*86400
	py, pm, pd := prevMonday.Date()
	prevStartDayNum := civilDayNumber(py, int(pm), pd)

	days := make([]DaySummary, 7)
	for i := 0; i < 7; i++ {
		d := targetMonday.AddDate(0, 0, i)
		dy, dm, dd := d.Date()
		days[i] = DaySummary{Date: formatCivilDate(dy, dm, dd)}
	}

	var (
		totalFocusSec   int
		completedRounds int
		prevFocusSec    int
		prevRounds      int
	)
	byTag := make(map[string]*TagSummary)
	notes := make([]WeeklyNoteItem, 0)

	for i := range records {
		r := &records[i]
		t := r.EndedAt
		if t.IsZero() {
			t = r.StartedAt
		}
		if t.IsZero() {
			continue
		}
		sec := t.Unix()
		if sec < prevStartUnix || sec >= targetEndUnix {
			continue
		}

		var offset int
		if uniformDays {
			offset = int((sec - prevStartUnix) / 86400)
		} else {
			ty, tm, td := t.In(loc).Date()
			offset = civilDayNumber(ty, int(tm), td) - prevStartDayNum
		}

		if offset >= 7 && offset < 14 {
			idx := offset - 7
			days[idx].TotalRecords++
			if r.Phase == PhaseFocus && r.ActualSeconds > 0 {
				days[idx].FocusSeconds += r.ActualSeconds
				totalFocusSec += r.ActualSeconds
				if r.Completed {
					days[idx].CompletedRounds++
					completedRounds++
				}

				tag := NormalizeTag(r.Tag)
				entry, ok := byTag[tag]
				if !ok {
					entry = &TagSummary{Tag: tag}
					byTag[tag] = entry
				}
				entry.FocusSeconds += r.ActualSeconds
				if r.Completed {
					entry.CompletedRounds++
				}

				if r.Note != "" {
					if note := NormalizeNote(r.Note); note != "" {
						mode := r.Mode
						if mode == "" {
							mode = TimerModeCountdown
						}
						notes = append(notes, WeeklyNoteItem{
							ID:            r.ID,
							StartedAt:     r.StartedAt,
							EndedAt:       r.EndedAt,
							ActualSeconds: r.ActualSeconds,
							Mode:          mode,
							Tag:           tag,
							Note:          note,
						})
					}
				}
			}
			continue
		}

		if offset >= 0 && offset < 7 {
			if r.Phase == PhaseFocus && r.ActualSeconds > 0 {
				prevFocusSec += r.ActualSeconds
				if r.Completed {
					prevRounds++
				}
			}
		}
	}

	activeDays := 0
	peakDayDate := ""
	peakDayFocusSec := 0
	for _, d := range days {
		if d.FocusSeconds >= 60 {
			activeDays++
		}
		if d.FocusSeconds > peakDayFocusSec {
			peakDayFocusSec = d.FocusSeconds
			peakDayDate = d.Date
		}
	}

	elapsedDays := 7
	if weekOffset == 0 {
		elapsedDays = weekdayIdx + 1
	}
	avgDailySec := 0
	if elapsedDays > 0 {
		avgDailySec = totalFocusSec / elapsedDays
	}

	tags := sortTagSummaries(byTag)

	sort.Slice(notes, func(i, j int) bool {
		return notes[i].StartedAt.Before(notes[j].StartedAt)
	})

	deltaFocusSec := totalFocusSec - prevFocusSec
	deltaRounds := completedRounds - prevRounds
	hasPrevData := prevFocusSec > 0 || prevRounds > 0
	deltaFocusPct := 0
	if prevFocusSec > 0 {
		deltaFocusPct = (deltaFocusSec * 100) / prevFocusSec
	} else if totalFocusSec > 0 {
		deltaFocusPct = 100
	}

	return WeeklyReport{
		WeekOffset:      weekOffset,
		StartDate:       days[0].Date,
		EndDate:         days[6].Date,
		TotalFocusSec:   totalFocusSec,
		CompletedRounds: completedRounds,
		ActiveDays:      activeDays,
		AvgDailySec:     avgDailySec,
		PrevFocusSec:    prevFocusSec,
		PrevRounds:      prevRounds,
		DeltaFocusSec:   deltaFocusSec,
		DeltaRounds:     deltaRounds,
		DeltaFocusPct:   deltaFocusPct,
		HasPrevData:     hasPrevData,
		PeakDayDate:     peakDayDate,
		PeakDayFocusSec: peakDayFocusSec,
		Days:            days,
		Tags:            tags,
		Notes:           notes,
	}
}

func sortTagSummaries(byTag map[string]*TagSummary) []TagSummary {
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

func finalizeBondSummary(totalFocusSec, totalRounds int, activeDays map[int]struct{}, todayNum int) BondSummary {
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

	_, activeToday := activeDays[todayNum]
	_, activeYesterday := activeDays[todayNum-1]

	// Compute current streak (forgiving: keeps streak alive through today if yesterday was active).
	currentStreak := 0
	if activeToday || activeYesterday {
		cursor := todayNum
		if !activeToday {
			cursor = todayNum - 1
		}
		for {
			if _, ok := activeDays[cursor]; !ok {
				break
			}
			currentStreak++
			cursor--
		}
	}

	// Compute longest historical streak across sorted unique active day numbers.
	longestStreak := 0
	if len(activeDays) > 0 {
		nums := make([]int, 0, len(activeDays))
		for dayNum := range activeDays {
			nums = append(nums, dayNum)
		}
		slices.Sort(nums)
		run := 1
		longestStreak = 1
		for i := 1; i < len(nums); i++ {
			if nums[i] == nums[i-1]+1 {
				run++
				if run > longestStreak {
					longestStreak = run
				}
			} else {
				run = 1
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

// buildStatsSummary computes heatmap (91d), week (7d), today, week tags, bond summary,
// and top-K recent records in a single pass over records.
func buildStatsSummary(records []Record, now time.Time, recentLimit int) StatsSummary {
	const heatmapDays = 91
	loc := now.Location()
	localNow := now.In(loc)
	ny, nm, nd := localNow.Date()
	endDate := time.Date(ny, nm, nd, 0, 0, 0, 0, loc)
	startDate := endDate.AddDate(0, 0, -(heatmapDays - 1))
	endExclusive := endDate.AddDate(0, 0, 1)

	startUnix := startDate.Unix()
	endUnix := endExclusive.Unix()
	uniformDays := (endUnix - startUnix) == int64(heatmapDays)*86400
	sy, sm, sd := startDate.Date()
	startDayNum := civilDayNumber(sy, int(sm), sd)
	todayNum := civilDayNumber(ny, int(nm), nd)

	heatmap := make([]DaySummary, heatmapDays)
	for i := 0; i < heatmapDays; i++ {
		d := startDate.AddDate(0, 0, i)
		dy, dm, dd := d.Date()
		heatmap[i] = DaySummary{Date: formatCivilDate(dy, dm, dd)}
	}

	byTag := make(map[string]*TagSummary)
	var totalFocusSec, totalRounds int
	activeDays := make(map[int]struct{}, 64)

	useTopK := recentLimit > 0 && recentLimit < len(records)
	var recent []Record
	if useTopK {
		recent = make([]Record, 0, recentLimit)
	}

	for i := range records {
		r := &records[i]
		t := r.EndedAt
		if t.IsZero() {
			t = r.StartedAt
		}
		sec := t.Unix()

		inHeatmap := sec >= startUnix && sec < endUnix
		var idx int
		if inHeatmap {
			if uniformDays {
				idx = int((sec - startUnix) / 86400)
			} else {
				ty, tm, td := t.In(loc).Date()
				idx = civilDayNumber(ty, int(tm), td) - startDayNum
			}
			if idx >= 0 && idx < heatmapDays {
				heatmap[idx].TotalRecords++
				if r.Phase == PhaseFocus {
					heatmap[idx].FocusSeconds += r.ActualSeconds
					if r.Completed {
						heatmap[idx].CompletedRounds++
					}
					if idx >= heatmapDays-7 && r.ActualSeconds > 0 {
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
				}
			} else {
				inHeatmap = false
			}
		}

		if r.Phase == PhaseFocus && r.ActualSeconds > 0 {
			totalFocusSec += r.ActualSeconds
			if r.Completed {
				totalRounds++
			}
			if r.ActualSeconds >= 60 {
				if inHeatmap {
					activeDays[startDayNum+idx] = struct{}{}
				} else {
					ty, tm, td := t.In(loc).Date()
					activeDays[civilDayNumber(ty, int(tm), td)] = struct{}{}
				}
			}
		}

		if useTopK {
			n := len(recent)
			if n < recentLimit {
				recent = append(recent, *r)
				j := n
				for j > 0 && recent[j].EndedAt.After(recent[j-1].EndedAt) {
					recent[j], recent[j-1] = recent[j-1], recent[j]
					j--
				}
			} else if r.EndedAt.After(recent[n-1].EndedAt) {
				recent[n-1] = *r
				j := n - 1
				for j > 0 && recent[j].EndedAt.After(recent[j-1].EndedAt) {
					recent[j], recent[j-1] = recent[j-1], recent[j]
					j--
				}
			}
		}
	}

	if !useTopK {
		recent = make([]Record, len(records))
		copy(recent, records)
		sort.Slice(recent, func(i, j int) bool {
			return recent[i].EndedAt.After(recent[j].EndedAt)
		})
	}

	week := append([]DaySummary(nil), heatmap[heatmapDays-7:]...)
	today := week[len(week)-1]
	tags := sortTagSummaries(byTag)
	bond := finalizeBondSummary(totalFocusSec, totalRounds, activeDays, todayNum)

	return StatsSummary{
		Today:   today,
		Week:    week,
		Heatmap: heatmap,
		Tags:    tags,
		Bond:    bond,
		Recent:  recent,
	}
}

// SummarizeDay computes a DaySummary for the local calendar date of day.
func SummarizeDay(records []Record, day time.Time) DaySummary {
	loc := day.Location()
	localDay := day.In(loc)
	y, m, d := localDay.Date()
	dayStart := time.Date(y, m, d, 0, 0, 0, 0, loc)
	dayEnd := dayStart.AddDate(0, 0, 1)
	startUnix := dayStart.Unix()
	endUnix := dayEnd.Unix()

	sum := DaySummary{Date: formatCivilDate(y, m, d)}
	for i := range records {
		r := &records[i]
		t := r.EndedAt
		if t.IsZero() {
			t = r.StartedAt
		}
		sec := t.Unix()
		if sec < startUnix || sec >= endUnix {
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
	localNow := now.In(loc)
	ny, nm, nd := localNow.Date()
	endDate := time.Date(ny, nm, nd, 0, 0, 0, 0, loc)
	startDate := endDate.AddDate(0, 0, -(days - 1))
	endExclusive := endDate.AddDate(0, 0, 1)

	startUnix := startDate.Unix()
	endUnix := endExclusive.Unix()
	uniformDays := (endUnix - startUnix) == int64(days)*86400
	sy, sm, sd := startDate.Date()
	startDayNum := civilDayNumber(sy, int(sm), sd)

	out := make([]DaySummary, days)
	for i := 0; i < days; i++ {
		d := startDate.AddDate(0, 0, i)
		dy, dm, dd := d.Date()
		out[i] = DaySummary{Date: formatCivilDate(dy, dm, dd)}
	}

	for i := range records {
		r := &records[i]
		t := r.EndedAt
		if t.IsZero() {
			t = r.StartedAt
		}
		sec := t.Unix()
		if sec < startUnix || sec >= endUnix {
			continue
		}
		var idx int
		if uniformDays {
			idx = int((sec - startUnix) / 86400)
		} else {
			ty, tm, td := t.In(loc).Date()
			idx = civilDayNumber(ty, int(tm), td) - startDayNum
		}
		if idx < 0 || idx >= days {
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
	localNow := now.In(loc)
	ny, nm, nd := localNow.Date()
	endDate := time.Date(ny, nm, nd, 0, 0, 0, 0, loc)
	startUnix := endDate.AddDate(0, 0, -6).Unix()
	endUnix := endDate.AddDate(0, 0, 1).Unix()

	byTag := make(map[string]*TagSummary)
	for i := range records {
		r := &records[i]
		if r.Phase != PhaseFocus || r.ActualSeconds <= 0 {
			continue
		}
		t := r.EndedAt
		if t.IsZero() {
			t = r.StartedAt
		}
		sec := t.Unix()
		if sec < startUnix || sec >= endUnix {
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

	return sortTagSummaries(byTag)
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
	localNow := now.In(loc)
	ny, nm, nd := localNow.Date()
	todayNum := civilDayNumber(ny, int(nm), nd)

	var totalFocusSec int
	var totalRounds int
	activeDays := make(map[int]struct{}, 64)

	for i := range records {
		r := &records[i]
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
			ty, tm, td := t.In(loc).Date()
			activeDays[civilDayNumber(ty, int(tm), td)] = struct{}{}
		}
	}

	return finalizeBondSummary(totalFocusSec, totalRounds, activeDays, todayNum)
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
