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
	"sync"
	"time"
)

const (
	PhaseFocus      = "focus"
	PhaseShortBreak = "shortBreak"
	PhaseLongBreak  = "longBreak"

	settingsFileName    = "settings.json"
	recordsFileName     = "records.json"
	windowStateFileName = "window_state.json"
)

// Settings holds persisted user preferences.
type Settings struct {
	FocusMinutes          int     `json:"focusMinutes"`
	ShortBreakMinutes     int     `json:"shortBreakMinutes"`
	LongBreakMinutes      int     `json:"longBreakMinutes"`
	RoundsBeforeLongBreak int     `json:"roundsBeforeLongBreak"`
	AutoStartBreak        bool    `json:"autoStartBreak"`
	AutoStartFocus        bool    `json:"autoStartFocus"`
	SoundEnabled          bool    `json:"soundEnabled"`
	SoundVolume           float64 `json:"soundVolume"`
	ActiveTheme           string  `json:"activeTheme"`
	OpenAtLogin           bool    `json:"openAtLogin"`
	HotkeyToggle          string  `json:"hotkeyToggle"`
	HotkeyVisibility      string  `json:"hotkeyVisibility"`
	HotkeyClickThrough    string  `json:"hotkeyClickThrough"`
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
}

// DaySummary aggregates focus statistics for a single local calendar day.
type DaySummary struct {
	Date            string `json:"date"`
	CompletedRounds int    `json:"completedRounds"`
	FocusSeconds    int    `json:"focusSeconds"`
	TotalRecords    int    `json:"totalRecords"`
}

// StatsSummary bundles today's summary, the last 7 days, and recent records.
type StatsSummary struct {
	Today  DaySummary   `json:"today"`
	Week   []DaySummary `json:"week"`
	Recent []Record     `json:"recent"`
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
	records = append(records, rec)
	return writeJSONAtomic(filepath.Join(s.dir, recordsFileName), records)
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
	week := SummarizeWeek(records, now)
	today := week[len(week)-1]

	sorted := make([]Record, len(records))
	copy(sorted, records)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].EndedAt.After(sorted[j].EndedAt)
	})
	if recentLimit > 0 && len(sorted) > recentLimit {
		sorted = sorted[:recentLimit]
	}

	return StatsSummary{
		Today:  today,
		Week:   week,
		Recent: sorted,
	}, nil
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
	loc := now.Location()
	endDate := time.Date(now.In(loc).Year(), now.In(loc).Month(), now.In(loc).Day(), 0, 0, 0, 0, loc)

	indexByDate := make(map[string]int, 7)
	out := make([]DaySummary, 7)
	for i := 0; i < 7; i++ {
		d := endDate.AddDate(0, 0, i-6)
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
	}); err != nil {
		return err
	}
	for _, r := range records {
		if err := cw.Write([]string{
			r.ID,
			r.StartedAt.Format(time.RFC3339),
			r.EndedAt.Format(time.RFC3339),
			r.Phase,
			strconv.Itoa(r.PlannedSeconds),
			strconv.Itoa(r.ActualSeconds),
			strconv.FormatBool(r.Completed),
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
