package store

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"math"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"maidoro/internal/i18n"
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

	BreakGuideModeOff  = "off"
	BreakGuideModeCard = "card"
	BreakGuideModeMask = "mask"

	BreakGuideKindBreathing = "breathing"
	BreakGuideKindEyeRest   = "eyeRest"

	maxTagLength       = 20
	maxTagCount        = 16
	maxNoteLength      = 120
	maxGuardItems      = 32
	maxGuardKeywordLen = 32

	maxProfileCount      = 16
	maxProfileNameLength = 32
	maxProfileIDLength   = 48

	ProfileIDBuiltinCoding  = "builtin-coding"
	ProfileIDBuiltinReading = "builtin-reading"
	ProfileIDBuiltinFlow    = "builtin-flow"

	defaultProfileNameCoding  = "深度编码"
	defaultProfileNameReading = "静心阅读"
	defaultProfileNameFlow    = "心流冲刺"

	settingsFileName    = "settings.json"
	recordsFileName     = "records.json"
	windowStateFileName = "window_state.json"
	tasksFileName       = "tasks.json"

	maxTaskTitleLength = 80
	maxTaskCount       = 64

	BackupFormat   = "maidoro-backup"
	BackupVersion  = 1
	maxBackupBytes = 32 << 20 // 32 MiB safety limit
)

var allowedAmbientTracks = []string{"rain", "fireplace", "wind", "cafe", "pink"}

const (
	maxCustomTrackPathLen    = 512
	defaultTickingVolume     = 0.35
	defaultCustomTrackVolume = 0.6
	defaultSoundFadeInSec    = 2.0
	minSoundFadeInSec        = 1.0
	maxSoundFadeInSec        = 5.0
)

var allowedCustomAudioExts = []string{".mp3", ".wav", ".ogg", ".flac"}

// IsAllowedCustomAudioExt reports whether path has an allowed local ambient audio extension.
func IsAllowedCustomAudioExt(path string) bool {
	return slices.Contains(allowedCustomAudioExts, strings.ToLower(filepath.Ext(path)))
}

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
		GraceSeconds:    10,
		CooldownSeconds: 90,
		Processes:       []string{"steam.exe", "weixin.exe", "wechat.exe", "qq.exe"},
		TitleKeywords:   []string{"哔哩哔哩", "bilibili", "抖音", "youtube"},
	}
}

// AutoHideSettings holds smart auto-hide / silent preferences (in-memory matching only).
type AutoHideSettings struct {
	HidePet            bool     `json:"hidePet"`
	MuteSound          bool     `json:"muteSound"`
	DetectFullscreen   bool     `json:"detectFullscreen"`
	WhitelistProcesses []string `json:"whitelistProcesses"`
}

// DefaultAutoHideSettings returns defaults that hide and mute during fullscreen, meetings, and recording.
func DefaultAutoHideSettings() AutoHideSettings {
	return AutoHideSettings{
		HidePet:          true,
		MuteSound:        true,
		DetectFullscreen: true,
		WhitelistProcesses: []string{
			"wemeetapp.exe",
			"zoom.exe",
			"ms-teams.exe",
			"teams.exe",
			"obs64.exe",
			"dingtalk.exe",
			"feishu.exe",
		},
	}
}

// AutoPauseSettings holds lock-screen and idle auto-pause preferences.
type AutoPauseSettings struct {
	PauseOnLock      bool `json:"pauseOnLock"`
	PauseOnIdle      bool `json:"pauseOnIdle"`
	IdlePauseMinutes int  `json:"idlePauseMinutes"`
}

const (
	defaultIdlePauseMinutes = 5
	minIdlePauseMinutes     = 1
	maxIdlePauseMinutes     = 30
)

// DefaultAutoPauseSettings pauses a running round when the screen locks or the
// user has been idle, so away time is not counted as focus.
func DefaultAutoPauseSettings() AutoPauseSettings {
	return AutoPauseSettings{
		PauseOnLock:      true,
		PauseOnIdle:      true,
		IdlePauseMinutes: defaultIdlePauseMinutes,
	}
}

// BreakGuideSettings holds gentle rest-guide preferences shown during breaks.
type BreakGuideSettings struct {
	Mode string `json:"mode"` // "off" | "card" | "mask"
	Kind string `json:"kind"` // "breathing" | "eyeRest"
}

// DefaultBreakGuideSettings returns the opt-in defaults (guide off until enabled in Settings).
func DefaultBreakGuideSettings() BreakGuideSettings {
	return BreakGuideSettings{
		Mode: BreakGuideModeOff,
		Kind: BreakGuideKindBreathing,
	}
}

// AmbientSettings holds multi-track ambient white-noise mixer preferences.
type AmbientSettings struct {
	Enabled           bool               `json:"enabled"`
	FollowFocus       bool               `json:"followFocus"`
	Master            float64            `json:"master"`
	Tracks            map[string]float64 `json:"tracks"`
	TickingEnabled    bool               `json:"tickingEnabled,omitempty"`
	TickingVolume     float64            `json:"tickingVolume"`
	CustomTrackPath   string             `json:"customTrackPath,omitempty"`
	CustomTrackName   string             `json:"customTrackName,omitempty"`
	CustomTrackVolume float64            `json:"customTrackVolume"`
}

// DefaultAmbientSettings returns default mixer settings (gentle rain ready to toggle on).
func DefaultAmbientSettings() AmbientSettings {
	return AmbientSettings{
		FollowFocus:       true,
		Master:            0.55,
		TickingVolume:     defaultTickingVolume,
		CustomTrackVolume: defaultCustomTrackVolume,
		Tracks: map[string]float64{
			"rain":      0.65,
			"fireplace": 0,
			"wind":      0,
			"cafe":      0,
			"pink":      0,
		},
	}
}

// FocusProfileAmbient is the subset of ambient mixer state a profile may switch.
// Custom track path/name, master volume, and followFocus stay with the user's live prefs.
type FocusProfileAmbient struct {
	Enabled        bool               `json:"enabled"`
	Tracks         map[string]float64 `json:"tracks"`
	TickingEnabled bool               `json:"tickingEnabled,omitempty"`
}

// FocusProfile is a one-click focus scene: duration, tag, ambient mix, and focus guard.
type FocusProfile struct {
	ID                    string              `json:"id"`
	Name                  string              `json:"name"`
	TimerMode             string              `json:"timerMode"`
	FocusMinutes          int                 `json:"focusMinutes"`
	ShortBreakMinutes     int                 `json:"shortBreakMinutes"`
	LongBreakMinutes      int                 `json:"longBreakMinutes"`
	RoundsBeforeLongBreak int                 `json:"roundsBeforeLongBreak"`
	Tag                   string              `json:"tag,omitempty"`
	Ambient               FocusProfileAmbient `json:"ambient"`
	FocusGuardEnabled     bool                `json:"focusGuardEnabled"`
}

// Settings holds persisted user preferences.
type Settings struct {
	FocusMinutes          int                `json:"focusMinutes"`
	ShortBreakMinutes     int                `json:"shortBreakMinutes"`
	LongBreakMinutes      int                `json:"longBreakMinutes"`
	RoundsBeforeLongBreak int                `json:"roundsBeforeLongBreak"`
	AutoStartBreak        bool               `json:"autoStartBreak"`
	AutoStartFocus        bool               `json:"autoStartFocus"`
	SoundEnabled          bool               `json:"soundEnabled"`
	SoundVolume           float64            `json:"soundVolume"`
	ActiveTheme           string             `json:"activeTheme"`
	OpenAtLogin           bool               `json:"openAtLogin"`
	HotkeyToggle          string             `json:"hotkeyToggle"`
	HotkeyVisibility      string             `json:"hotkeyVisibility"`
	HotkeyClickThrough    string             `json:"hotkeyClickThrough"`
	TimerMode             string             `json:"timerMode"`
	Tags                  []string           `json:"tags"`
	ActiveTag             string             `json:"activeTag"`
	ActiveNote            string             `json:"activeNote,omitempty"`
	Appearance            string             `json:"appearance"`
	Ambient               AmbientSettings    `json:"ambient"`
	FocusGuard            FocusGuardSettings `json:"focusGuard"`
	AutoHide              AutoHideSettings   `json:"autoHide"`
	DailyGoalMinutes      int                `json:"dailyGoalMinutes"`
	WellnessReminders     bool               `json:"wellnessReminders"`
	OvertimeEnabled       bool               `json:"overtimeEnabled"`
	BreakGuide            BreakGuideSettings `json:"breakGuide"`
	AutoPause             AutoPauseSettings  `json:"autoPause"`
	WheelScaleMode        string             `json:"wheelScaleMode,omitempty"`
	PetOpacity            float64            `json:"petOpacity,omitempty"`
	Language              string             `json:"language,omitempty"`
	SoundFadeIn           bool               `json:"soundFadeIn,omitempty"`
	SoundFadeInSec        float64            `json:"soundFadeInSec,omitempty"`
	Profiles              []FocusProfile     `json:"profiles"`
	ActiveProfileID       string             `json:"activeProfileId,omitempty"`
	NoteSync              NoteSyncSettings   `json:"noteSync"`
	Automation            AutomationSettings `json:"automation"`
	MediaSync             MediaSyncSettings  `json:"mediaSync"`
	Plugins               PluginSettings     `json:"plugins"`
}

// DefaultSettings returns the default application settings.
func DefaultSettings() Settings {
	return Settings{
		FocusMinutes:          25,
		ShortBreakMinutes:     5,
		LongBreakMinutes:      15,
		RoundsBeforeLongBreak: 4,
		SoundEnabled:          true,
		SoundVolume:           0.7,
		ActiveTheme:           "pink-maid",
		HotkeyToggle:          "Ctrl+Alt+P",
		HotkeyVisibility:      "Ctrl+Alt+H",
		HotkeyClickThrough:    "Ctrl+Alt+T",
		TimerMode:             TimerModeCountdown,
		Tags:                  []string{"工作", "学习", "编码", "阅读"},
		Appearance:            AppearanceSystem,
		Ambient:               DefaultAmbientSettings(),
		FocusGuard:            DefaultFocusGuardSettings(),
		AutoHide:              DefaultAutoHideSettings(),
		DailyGoalMinutes:      100,
		WellnessReminders:     true,
		BreakGuide:            DefaultBreakGuideSettings(),
		AutoPause:             DefaultAutoPauseSettings(),
		WheelScaleMode:        WheelScaleCtrl,
		PetOpacity:            1.0,
		Language:              i18n.System,
		SoundFadeIn:           false,
		SoundFadeInSec:        defaultSoundFadeInSec,
		Profiles:              DefaultFocusProfiles(),
		NoteSync:              DefaultNoteSyncSettings(),
		Automation:            DefaultAutomationSettings(),
		MediaSync:             DefaultMediaSyncSettings(),
		Plugins:               DefaultPluginSettings(),
	}
}

// DefaultFocusProfiles returns the three built-in, user-editable focus scene templates.
func DefaultFocusProfiles() []FocusProfile {
	return []FocusProfile{
		{
			ID:                    ProfileIDBuiltinCoding,
			Name:                  defaultProfileNameCoding,
			TimerMode:             TimerModeCountdown,
			FocusMinutes:          50,
			ShortBreakMinutes:     10,
			LongBreakMinutes:      20,
			RoundsBeforeLongBreak: 4,
			Tag:                   "编码",
			Ambient: FocusProfileAmbient{
				Enabled: true,
				Tracks: map[string]float64{
					"rain":      0.65,
					"fireplace": 0,
					"wind":      0,
					"cafe":      0,
					"pink":      0,
				},
			},
			FocusGuardEnabled: true,
		},
		{
			ID:                    ProfileIDBuiltinReading,
			Name:                  defaultProfileNameReading,
			TimerMode:             TimerModeCountdown,
			FocusMinutes:          25,
			ShortBreakMinutes:     5,
			LongBreakMinutes:      15,
			RoundsBeforeLongBreak: 4,
			Tag:                   "阅读",
			Ambient: FocusProfileAmbient{
				Enabled: true,
				Tracks: map[string]float64{
					"rain":      0,
					"fireplace": 0.6,
					"wind":      0,
					"cafe":      0,
					"pink":      0,
				},
			},
		},
		{
			ID:                    ProfileIDBuiltinFlow,
			Name:                  defaultProfileNameFlow,
			TimerMode:             TimerModeStopwatch,
			FocusMinutes:          25,
			ShortBreakMinutes:     5,
			LongBreakMinutes:      15,
			RoundsBeforeLongBreak: 4,
			Tag:                   "工作",
			Ambient: FocusProfileAmbient{
				Enabled: true,
				Tracks: map[string]float64{
					"rain":      0,
					"fireplace": 0,
					"wind":      0,
					"cafe":      0.55,
					"pink":      0,
				},
			},
			FocusGuardEnabled: true,
		},
	}
}

// NormalizeTag trims whitespace and clamps a tag to maxTagLength runes.
func NormalizeTag(raw string) string {
	return clampRunes(raw, maxTagLength)
}

// NormalizeNote trims whitespace, flattens line breaks/tabs, and clamps a focus note to maxNoteLength runes.
func NormalizeNote(raw string) string {
	return clampRunes(strings.Join(strings.Fields(raw), " "), maxNoteLength)
}

func normalizeStringList(items []string, lower, foldDup bool, maxLen, maxCount int) []string {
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
		if maxLen > 0 && len(t) > maxLen {
			if runes := []rune(t); len(runes) > maxLen {
				t = strings.TrimSpace(string(runes[:maxLen]))
			}
		}
		if t == "" {
			continue
		}
		key := t
		if foldDup {
			key = strings.ToLower(t)
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, t)
		if len(out) >= maxCount {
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

func clampOrDefaultInt(v, defVal, lo, hi int) int {
	if v == 0 {
		return defVal
	}
	return min(max(v, lo), hi)
}

func clampUnitVolume(v, defVal float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return defVal
	}
	return min(max(v, 0), 1)
}

func normalizeCustomTrack(raw string) (path, name string) {
	path = strings.TrimSpace(raw)
	if path == "" || len(path) > maxCustomTrackPathLen || !IsAllowedCustomAudioExt(path) {
		return "", ""
	}
	name = path
	if idx := strings.LastIndexAny(path, `/\`); idx >= 0 && idx+1 < len(path) {
		name = path[idx+1:]
	}
	return path, name
}

func normalizeSoundFadeInSec(v float64) float64 {
	if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return defaultSoundFadeInSec
	}
	return math.Round(min(max(v, minSoundFadeInSec), maxSoundFadeInSec)*10) / 10
}

func clampRunes(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	if runes := []rune(s); len(runes) > maxLen {
		return strings.TrimSpace(string(runes[:maxLen]))
	}
	return s
}

func cloneFocusProfiles(profiles []FocusProfile) []FocusProfile {
	if profiles == nil {
		return nil
	}
	out := make([]FocusProfile, len(profiles))
	for i, p := range profiles {
		out[i] = p
		out[i].Ambient.Tracks = maps.Clone(p.Ambient.Tracks)
	}
	return out
}

func normalizeAmbientTracks(src map[string]float64) map[string]float64 {
	tracks := make(map[string]float64, len(allowedAmbientTracks))
	for _, key := range allowedAmbientTracks {
		tracks[key] = clampUnitVolume(src[key], 0)
	}
	return tracks
}

func normalizeDurationMinutes(v, defVal, maxVal int) int {
	if v <= 0 {
		return defVal
	}
	return min(v, maxVal)
}

// NormalizeFocusProfile trims, clamps, and fills a single focus profile.
func NormalizeFocusProfile(p FocusProfile) FocusProfile {
	p.ID = clampRunes(p.ID, maxProfileIDLength)
	p.Name = clampRunes(p.Name, maxProfileNameLength)
	p.TimerMode = normalizeTimerMode(p.TimerMode)
	p.FocusMinutes = normalizeDurationMinutes(p.FocusMinutes, 25, 180)
	p.ShortBreakMinutes = normalizeDurationMinutes(p.ShortBreakMinutes, 5, 60)
	p.LongBreakMinutes = normalizeDurationMinutes(p.LongBreakMinutes, 15, 90)
	p.RoundsBeforeLongBreak = normalizeDurationMinutes(p.RoundsBeforeLongBreak, 4, 12)
	p.Tag = NormalizeTag(p.Tag)
	p.Ambient.Tracks = normalizeAmbientTracks(p.Ambient.Tracks)
	return p
}

func normalizeFocusProfiles(profiles []FocusProfile) []FocusProfile {
	if profiles == nil {
		return []FocusProfile{}
	}
	seen := make(map[string]struct{}, len(profiles))
	out := make([]FocusProfile, 0, min(len(profiles), maxProfileCount))
	for _, raw := range profiles {
		p := NormalizeFocusProfile(raw)
		if p.ID == "" || p.Name == "" {
			continue
		}
		if _, dup := seen[p.ID]; dup {
			continue
		}
		seen[p.ID] = struct{}{}
		out = append(out, p)
		if len(out) >= maxProfileCount {
			break
		}
	}
	return out
}

func profileIndexByID(profiles []FocusProfile, id string) int {
	return slices.IndexFunc(profiles, func(p FocusProfile) bool { return p.ID == id })
}

// ApplyFocusProfile copies a saved profile onto live settings in one step.
// Unrelated preferences (ambient master/custom track/followFocus, guard lists,
// theme, hotkeys, etc.) stay as they are. The saved profile itself is not mutated.
func ApplyFocusProfile(cfg Settings, profileID string) (Settings, FocusProfile, bool) {
	id := strings.TrimSpace(profileID)
	if id == "" {
		return cfg, FocusProfile{}, false
	}
	idx := profileIndexByID(cfg.Profiles, id)
	if idx < 0 {
		return cfg, FocusProfile{}, false
	}
	prof := NormalizeFocusProfile(cfg.Profiles[idx])
	next := cloneSettings(cfg)
	next.ActiveProfileID = prof.ID
	next.TimerMode = prof.TimerMode
	next.FocusMinutes = prof.FocusMinutes
	next.ShortBreakMinutes = prof.ShortBreakMinutes
	next.LongBreakMinutes = prof.LongBreakMinutes
	next.RoundsBeforeLongBreak = prof.RoundsBeforeLongBreak
	next.ActiveTag = prof.Tag
	if prof.Tag != "" && len(next.Tags) < maxTagCount && !slices.Contains(next.Tags, prof.Tag) {
		next.Tags = append(next.Tags, prof.Tag)
	}
	next.Ambient.Enabled = prof.Ambient.Enabled
	next.Ambient.Tracks = maps.Clone(prof.Ambient.Tracks)
	next.Ambient.TickingEnabled = prof.Ambient.TickingEnabled
	if prof.Ambient.Enabled && next.Ambient.Master <= 0.01 {
		next.Ambient.Master = 0.55
	}
	next.FocusGuard.Enabled = prof.FocusGuardEnabled
	return normalizeSettings(next), prof, true
}

func normalizeSettings(s Settings) Settings {
	def := DefaultSettings()
	s.FocusMinutes = normalizeDurationMinutes(s.FocusMinutes, def.FocusMinutes, 180)
	s.ShortBreakMinutes = normalizeDurationMinutes(s.ShortBreakMinutes, def.ShortBreakMinutes, 60)
	s.LongBreakMinutes = normalizeDurationMinutes(s.LongBreakMinutes, def.LongBreakMinutes, 90)
	s.RoundsBeforeLongBreak = normalizeDurationMinutes(s.RoundsBeforeLongBreak, def.RoundsBeforeLongBreak, 12)
	s.SoundVolume = min(max(s.SoundVolume, 0), 1)
	if s.ActiveTheme == "" {
		s.ActiveTheme = def.ActiveTheme
	}
	s.TimerMode = normalizeTimerMode(s.TimerMode)
	s.Tags = normalizeStringList(s.Tags, false, false, maxTagLength, maxTagCount)
	s.ActiveTag = NormalizeTag(s.ActiveTag)
	s.ActiveNote = NormalizeNote(s.ActiveNote)
	if s.Appearance != AppearanceLight && s.Appearance != AppearanceDark {
		s.Appearance = AppearanceSystem
	}
	if s.WheelScaleMode != WheelScaleDirect && s.WheelScaleMode != WheelScaleOff {
		s.WheelScaleMode = WheelScaleCtrl
	}
	if s.PetOpacity == 0 {
		s.PetOpacity = 1.0
	} else {
		s.PetOpacity = min(max(s.PetOpacity, 0.6), 1.0)
	}
	s.PetOpacity = math.Round(s.PetOpacity*100) / 100
	s.Language = i18n.NormalizeSetting(s.Language)

	s.Ambient.Master = clampUnitVolume(s.Ambient.Master, 0)
	s.Ambient.Tracks = normalizeAmbientTracks(s.Ambient.Tracks)
	s.Ambient.TickingVolume = clampUnitVolume(s.Ambient.TickingVolume, defaultTickingVolume)
	s.Ambient.CustomTrackVolume = clampUnitVolume(s.Ambient.CustomTrackVolume, defaultCustomTrackVolume)
	s.Ambient.CustomTrackPath, s.Ambient.CustomTrackName = normalizeCustomTrack(s.Ambient.CustomTrackPath)
	s.SoundFadeInSec = normalizeSoundFadeInSec(s.SoundFadeInSec)

	s.FocusGuard.GraceSeconds = clampOrDefaultInt(s.FocusGuard.GraceSeconds, 10, 5, 60)
	s.FocusGuard.CooldownSeconds = clampOrDefaultInt(s.FocusGuard.CooldownSeconds, 90, 30, 300)
	s.FocusGuard.Processes = normalizeStringList(s.FocusGuard.Processes, true, true, 64, maxGuardItems)
	s.FocusGuard.TitleKeywords = normalizeStringList(s.FocusGuard.TitleKeywords, false, true, maxGuardKeywordLen, maxGuardItems)
	s.AutoHide.WhitelistProcesses = normalizeStringList(s.AutoHide.WhitelistProcesses, true, true, 64, maxGuardItems)
	s.DailyGoalMinutes = clampOrDefaultInt(s.DailyGoalMinutes, def.DailyGoalMinutes, 15, 720)
	if s.BreakGuide.Mode != BreakGuideModeCard && s.BreakGuide.Mode != BreakGuideModeMask && s.BreakGuide.Mode != BreakGuideModeOff {
		s.BreakGuide.Mode = def.BreakGuide.Mode
	}
	if s.BreakGuide.Kind != BreakGuideKindEyeRest {
		s.BreakGuide.Kind = BreakGuideKindBreathing
	}
	s.AutoPause.IdlePauseMinutes = clampOrDefaultInt(s.AutoPause.IdlePauseMinutes, defaultIdlePauseMinutes, minIdlePauseMinutes, maxIdlePauseMinutes)

	s.NoteSync = normalizeNoteSyncSettings(s.NoteSync)
	s.Automation = normalizeAutomationSettings(s.Automation)
	s.MediaSync = normalizeMediaSyncSettings(s.MediaSync)
	s.Plugins = normalizePluginSettings(s.Plugins)

	s.Profiles = normalizeFocusProfiles(s.Profiles)
	s.ActiveProfileID = strings.TrimSpace(s.ActiveProfileID)
	if s.ActiveProfileID != "" && profileIndexByID(s.Profiles, s.ActiveProfileID) < 0 {
		s.ActiveProfileID = ""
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
	Today        DaySummary    `json:"today"`
	Week         []DaySummary  `json:"week"`
	Heatmap      []DaySummary  `json:"heatmap"`
	Tags         []TagSummary  `json:"tags"`
	Bond         BondSummary   `json:"bond"`
	Recent       []Record      `json:"recent"`
	Achievements []Achievement `json:"achievements"`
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
	return WindowState{Scale: 1.0}
}

func normalizeWindowState(ws WindowState) WindowState {
	if ws.Scale == 0 {
		ws.Scale = 1.0
	}
	ws.Scale = min(max(ws.Scale, 0.6), 1.8)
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

type dayCacheKey struct {
	gen       uint64
	dayNum    int
	locOffset int
	locName   string
	extra     int
}

type cachedSlot[K comparable, V any] struct {
	valid bool
	key   K
	val   V
}

type persistFile uint8

const (
	persistSettings persistFile = iota
	persistWindowState
	persistRecords
	persistTasks
	persistAchievements
	persistFileCount
)

// Store manages atomic JSON persistence for settings, records, and window state
// with write-through in-memory caching for hot read/stats paths and an ordered
// background persistence worker so Store.mu is never held across disk I/O.
type Store struct {
	mu  sync.RWMutex
	dir string

	settingsLoaded     bool
	settings           Settings
	windowStateLoaded  bool
	windowState        WindowState
	recordsLoaded      bool
	records            []Record
	recordsGen         uint64
	tasksLoaded        bool
	tasks              TaskQueue
	achievementsLoaded bool
	achievements       AchievementState

	statsCache  cachedSlot[dayCacheKey, StatsSummary]
	bondCache   cachedSlot[dayCacheKey, BondSummary]
	weeklyCache cachedSlot[dayCacheKey, WeeklyReport]
	rhythmCache cachedSlot[rhythmCacheKey, FocusRhythm]

	dirtyGen   [persistFileCount]uint64
	flushedGen [persistFileCount]uint64

	persistMu      sync.Mutex
	persistRunning bool
	persistPending bool

	writeMu     sync.Mutex
	writeJSONFn func(targetPath string, v any) error
}

func cloneSettings(cfg Settings) Settings {
	cfg.Tags = slices.Clone(cfg.Tags)
	cfg.Ambient.Tracks = maps.Clone(cfg.Ambient.Tracks)
	cfg.FocusGuard.Processes = slices.Clone(cfg.FocusGuard.Processes)
	cfg.FocusGuard.TitleKeywords = slices.Clone(cfg.FocusGuard.TitleKeywords)
	cfg.AutoHide.WhitelistProcesses = slices.Clone(cfg.AutoHide.WhitelistProcesses)
	cfg.Profiles = cloneFocusProfiles(cfg.Profiles)
	cfg.Automation = cloneAutomationSettings(cfg.Automation)
	cfg.Plugins = clonePluginSettings(cfg.Plugins)
	return cfg
}

func cloneStatsSummary(s StatsSummary) StatsSummary {
	s.Week = slices.Clone(s.Week)
	s.Heatmap = slices.Clone(s.Heatmap)
	s.Tags = slices.Clone(s.Tags)
	s.Recent = slices.Clone(s.Recent)
	s.Achievements = slices.Clone(s.Achievements)
	return s
}

func cloneWeeklyReport(r WeeklyReport) WeeklyReport {
	r.Days = slices.Clone(r.Days)
	r.Tags = slices.Clone(r.Tags)
	r.Notes = slices.Clone(r.Notes)
	return r
}

// New creates a Store backed by dir, creating the directory if needed.
func New(dir string) (*Store, error) {
	if dir == "" {
		var err error
		if dir, err = DefaultDir(); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("store: create dir %q: %w", dir, err)
	}
	return &Store{dir: dir}, nil
}

// NewDefault creates a Store in the default %APPDATA%\Maidoro directory.
func NewDefault() (*Store, error) { return New("") }

// Dir returns the store root directory.
func (s *Store) Dir() string { return s.dir }

func (s *Store) markDirtyLocked(f persistFile) {
	s.dirtyGen[f]++
}

func (s *Store) schedulePersist() {
	s.persistMu.Lock()
	s.persistPending = true
	if !s.persistRunning {
		s.persistRunning = true
		go s.runPersistWorker()
	}
	s.persistMu.Unlock()
}

func (s *Store) runPersistWorker() {
	for {
		s.persistMu.Lock()
		s.persistPending = false
		s.persistMu.Unlock()

		s.writeMu.Lock()
		_ = s.drainDirtyLocked()
		s.writeMu.Unlock()

		s.persistMu.Lock()
		if !s.persistPending {
			s.persistRunning = false
			s.persistMu.Unlock()
			return
		}
		s.persistMu.Unlock()
	}
}

// Flush synchronously waits until all queued dirty snapshots finish writeJSONAtomic.
// If any write fails, its dirty state is retained for retry and the first error is returned.
func (s *Store) Flush() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.drainDirtyLocked()
}

func (s *Store) writeJSON(targetPath string, v any) error {
	if s.writeJSONFn != nil {
		return s.writeJSONFn(targetPath, v)
	}
	return writeJSONAtomic(targetPath, v)
}

func (s *Store) drainDirtyLocked() error {
	var firstErr error
	var failedGen [persistFileCount]uint64

	for {
		didWork := false
		for f := persistFile(0); f < persistFileCount; f++ {
			snap, path, gen, ok := s.snapshotIfDirty(f, failedGen[f])
			if !ok {
				continue
			}
			didWork = true
			if err := s.writeJSON(path, snap); err != nil {
				log.Printf("store: flush %s failed: %v", filepath.Base(path), err)
				failedGen[f] = gen
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			s.markFlushed(f, gen)
		}
		if !didWork {
			return firstErr
		}
	}
}

func (s *Store) snapshotIfDirty(f persistFile, skipGen uint64) (any, string, uint64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	gen := s.dirtyGen[f]
	if gen <= s.flushedGen[f] || gen == skipGen {
		return nil, "", 0, false
	}

	switch f {
	case persistSettings:
		return cloneSettings(s.settings), filepath.Join(s.dir, settingsFileName), gen, true
	case persistWindowState:
		return s.windowState, filepath.Join(s.dir, windowStateFileName), gen, true
	case persistRecords:
		recs := slices.Clone(s.records)
		if recs == nil {
			recs = []Record{}
		}
		return recs, filepath.Join(s.dir, recordsFileName), gen, true
	case persistTasks:
		return cloneTaskQueue(s.tasks), filepath.Join(s.dir, tasksFileName), gen, true
	case persistAchievements:
		return cloneAchievementState(s.achievements), filepath.Join(s.dir, achievementsFileName), gen, true
	default:
		return nil, "", 0, false
	}
}

func (s *Store) markFlushed(f persistFile, gen uint64) {
	s.mu.Lock()
	if gen > s.flushedGen[f] {
		s.flushedGen[f] = gen
	}
	s.mu.Unlock()
}

func loadCached[T any](s *Store, loaded *bool, slot *T, clone func(T) T, loadLocked func() (T, error)) (T, error) {
	s.mu.RLock()
	if *loaded {
		v := *slot
		if clone != nil {
			v = clone(v)
		}
		s.mu.RUnlock()
		return v, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	v, err := loadLocked()
	if err != nil {
		return v, err
	}
	if clone != nil {
		return clone(v), nil
	}
	return v, nil
}

func readJSONFile[T any](path, label string, defVal T, allowEmpty bool, normalize func(T) T) (T, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return defVal, nil
		}
		return defVal, fmt.Errorf("store: read %s: %w", label, err)
	}
	if allowEmpty && len(bytes.TrimSpace(data)) == 0 {
		return defVal, nil
	}
	val := defVal
	if err := json.Unmarshal(data, &val); err != nil {
		return defVal, fmt.Errorf("store: parse %s: %w", label, err)
	}
	if normalize != nil {
		val = normalize(val)
	}
	return val, nil
}

// LoadSettings loads settings.json, returning DefaultSettings if missing.
func (s *Store) LoadSettings() (Settings, error) {
	return loadCached(s, &s.settingsLoaded, &s.settings, cloneSettings, s.loadSettingsLocked)
}

func (s *Store) loadSettingsLocked() (Settings, error) {
	if s.settingsLoaded {
		return s.settings, nil
	}
	cfg, err := readJSONFile(filepath.Join(s.dir, settingsFileName), "settings", DefaultSettings(), false, normalizeSettings)
	if err != nil {
		return cfg, err
	}
	s.settings, s.settingsLoaded = cfg, true
	return s.settings, nil
}

// SaveSettings updates settings in memory and schedules an atomic write to settings.json.
func (s *Store) SaveSettings(cfg Settings) error {
	cfg = normalizeSettings(cfg)
	s.mu.Lock()
	s.settings, s.settingsLoaded = cloneSettings(cfg), true
	s.markDirtyLocked(persistSettings)
	s.mu.Unlock()
	s.schedulePersist()
	return nil
}

// LoadWindowState loads window_state.json, returning DefaultWindowState if missing.
func (s *Store) LoadWindowState() (WindowState, error) {
	return loadCached(s, &s.windowStateLoaded, &s.windowState, nil, s.loadWindowStateLocked)
}

func (s *Store) loadWindowStateLocked() (WindowState, error) {
	if s.windowStateLoaded {
		return s.windowState, nil
	}
	ws, err := readJSONFile(filepath.Join(s.dir, windowStateFileName), "window state", DefaultWindowState(), false, normalizeWindowState)
	if err != nil {
		return ws, err
	}
	s.windowState, s.windowStateLoaded = ws, true
	return s.windowState, nil
}

// SaveWindowState updates window state in memory and schedules an atomic write to window_state.json.
func (s *Store) SaveWindowState(ws WindowState) error {
	ws = normalizeWindowState(ws)
	s.mu.Lock()
	s.windowState, s.windowStateLoaded = ws, true
	s.markDirtyLocked(persistWindowState)
	s.mu.Unlock()
	s.schedulePersist()
	return nil
}

// LoadRecords loads all records from records.json.
func (s *Store) LoadRecords() ([]Record, error) {
	return loadCached(s, &s.recordsLoaded, &s.records, slices.Clone[[]Record], s.loadRecordsLocked)
}

func (s *Store) loadRecordsLocked() ([]Record, error) {
	if s.recordsLoaded {
		return s.records, nil
	}
	recs, err := readJSONFile(filepath.Join(s.dir, recordsFileName), "records", []Record{}, true, func(in []Record) []Record {
		if in == nil {
			return []Record{}
		}
		return in
	})
	if err != nil {
		return nil, err
	}
	s.records, s.recordsLoaded = recs, true
	return s.records, nil
}

func (s *Store) saveRecordsLocked(records []Record) {
	if records == nil {
		records = []Record{}
	}
	s.records = records
	s.recordsLoaded = true
	s.recordsGen++
	s.statsCache.valid = false
	s.bondCache.valid = false
	s.weeklyCache.valid = false
	s.rhythmCache.valid = false
	s.markDirtyLocked(persistRecords)
}

// AppendRecord appends a single record in memory and schedules an atomic write to records.json.
func (s *Store) AppendRecord(rec Record) error {
	s.mu.Lock()
	records, err := s.loadRecordsLocked()
	if err != nil {
		s.mu.Unlock()
		return err
	}
	if rec.ID == "" {
		rec.ID = fmt.Sprintf("%d-%d", rec.EndedAt.UnixNano(), len(records)+1)
	}
	rec.Note = NormalizeNote(rec.Note)
	s.saveRecordsLocked(append(records, rec))
	s.mu.Unlock()

	s.schedulePersist()
	return nil
}

// UpdateRecordNote updates the note of an existing record by ID and schedules an atomic write to records.json.
func (s *Store) UpdateRecordNote(id, note string) (bool, error) {
	s.mu.Lock()
	records, err := s.loadRecordsLocked()
	if err != nil {
		s.mu.Unlock()
		return false, err
	}
	normalized := NormalizeNote(note)
	for i := range records {
		if records[i].ID == id {
			updated := slices.Clone(records)
			updated[i].Note = normalized
			s.saveRecordsLocked(updated)
			s.mu.Unlock()
			s.schedulePersist()
			return true, nil
		}
	}
	s.mu.Unlock()
	return false, nil
}

// DeleteRecord removes a record by ID and schedules an atomic write to records.json.
func (s *Store) DeleteRecord(id string) (bool, error) {
	s.mu.Lock()
	records, err := s.loadRecordsLocked()
	if err != nil {
		s.mu.Unlock()
		return false, err
	}
	idx := slices.IndexFunc(records, func(r Record) bool { return r.ID == id })
	if idx < 0 {
		s.mu.Unlock()
		return false, nil
	}
	updated := make([]Record, 0, len(records)-1)
	updated = append(updated, records[:idx]...)
	updated = append(updated, records[idx+1:]...)
	s.saveRecordsLocked(updated)
	s.mu.Unlock()

	s.schedulePersist()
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
	records, err := s.loadRecordsLocked()
	if err != nil {
		s.mu.Unlock()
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
	s.saveRecordsLocked(append(records, rec))
	s.mu.Unlock()

	s.schedulePersist()
	return rec, nil
}

// BackupData is the portable JSON backup bundle for settings, window state, records, and tasks.
type BackupData struct {
	Format       string            `json:"format"`
	Version      int               `json:"version"`
	ExportedAt   time.Time         `json:"exportedAt"`
	Settings     Settings          `json:"settings"`
	WindowState  WindowState       `json:"windowState"`
	Records      []Record          `json:"records"`
	Tasks        *TaskQueue        `json:"tasks,omitempty"`
	Achievements *AchievementState `json:"achievements,omitempty"`
}

// RestoreSummary reports what was persisted after a backup import.
type RestoreSummary struct {
	Settings    Settings
	WindowState WindowState
	RecordCount int
	AddedCount  int
	Tasks       TaskQueue
	TaskCount   int
}

func normalizeRecord(r Record, fallbackIdx int) (Record, bool) {
	if (r.EndedAt.IsZero() && r.StartedAt.IsZero()) || r.ActualSeconds < 0 {
		return Record{}, false
	}
	if r.EndedAt.IsZero() {
		r.EndedAt = r.StartedAt.Add(time.Duration(r.ActualSeconds) * time.Second)
	}
	if r.StartedAt.IsZero() {
		r.StartedAt = r.EndedAt.Add(-time.Duration(r.ActualSeconds) * time.Second)
	}
	if r.Phase != PhaseFocus && r.Phase != PhaseShortBreak && r.Phase != PhaseLongBreak {
		r.Phase = PhaseFocus
	}
	r.PlannedSeconds = max(r.PlannedSeconds, 0)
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
	var ws WindowState
	var recs []Record
	if err == nil {
		ws, err = s.loadWindowStateLocked()
	}
	if err == nil {
		recs, err = s.loadRecordsLocked()
	}
	var tasks TaskQueue
	if err == nil {
		tasks, err = s.loadTasksLocked()
	}
	var achievements AchievementState
	if err == nil {
		achievements, err = s.loadAchievementsLocked()
	}
	if err != nil {
		s.mu.Unlock()
		return 0, err
	}
	tasksCopy := cloneTaskQueue(tasks)
	achCopy := cloneAchievementState(achievements)
	bundle := BackupData{
		Format:       BackupFormat,
		Version:      BackupVersion,
		ExportedAt:   time.Now(),
		Settings:     RedactBackupSettings(cfg),
		WindowState:  ws,
		Records:      slices.Clone(recs),
		Tasks:        &tasksCopy,
		Achievements: &achCopy,
	}
	s.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return 0, fmt.Errorf("store: create backup dir: %w", err)
	}
	if err := writeJSONAtomic(targetPath, bundle); err != nil {
		return 0, err
	}
	return len(bundle.Records), nil
}

// RestoreBackupFromFile validates a JSON backup and restores settings, window state, and records.
// mode may be "merge" (default, keeps existing records and appends missing IDs) or "replace".
func (s *Store) RestoreBackupFromFile(srcPath, mode string) (RestoreSummary, error) {
	return s.RestoreBackupFromFileLocalized(srcPath, mode, i18n.ZhCN)
}

// RestoreBackupFromFileLocalized validates a JSON backup and restores settings, window state, and records,
// formatting user-facing errors in the given locale.
func (s *Store) RestoreBackupFromFileLocalized(srcPath, mode, locale string) (RestoreSummary, error) {
	info, err := os.Stat(srcPath)
	if err != nil {
		return RestoreSummary{}, errors.New(i18n.T(locale, "backup.err.stat", err))
	}
	if info.Size() > maxBackupBytes {
		return RestoreSummary{}, errors.New(i18n.T(locale, "backup.err.tooLarge"))
	}
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return RestoreSummary{}, errors.New(i18n.T(locale, "backup.err.read", err))
	}

	bundle := BackupData{Settings: DefaultSettings()}
	if err := json.Unmarshal(raw, &bundle); err != nil {
		return RestoreSummary{}, errors.New(i18n.T(locale, "backup.err.parse", err))
	}
	if bundle.Format != BackupFormat {
		return RestoreSummary{}, errors.New(i18n.T(locale, "backup.err.invalidFormat"))
	}
	if bundle.Version != BackupVersion {
		return RestoreSummary{}, errors.New(i18n.T(locale, "backup.err.unsupportedVer", bundle.Version))
	}

	cfg := normalizeSettings(bundle.Settings)
	ws := normalizeWindowState(bundle.WindowState)

	s.mu.Lock()
	var existing []Record
	if mode != "replace" {
		if existing, err = s.loadRecordsLocked(); err != nil {
			s.mu.Unlock()
			return RestoreSummary{}, err
		}
	}
	seen := make(map[string]struct{}, len(existing)+len(bundle.Records))
	finalRecords := make([]Record, 0, len(existing)+len(bundle.Records))
	for _, rec := range existing {
		seen[rec.ID] = struct{}{}
		finalRecords = append(finalRecords, rec)
	}
	addedCount := 0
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
	sort.Slice(finalRecords, func(i, j int) bool {
		return finalRecords[i].EndedAt.Before(finalRecords[j].EndedAt)
	})

	s.settings, s.settingsLoaded = cloneSettings(cfg), true
	s.markDirtyLocked(persistSettings)
	s.windowState, s.windowStateLoaded = ws, true
	s.markDirtyLocked(persistWindowState)
	s.saveRecordsLocked(finalRecords)

	restoredTasks, err := s.restoreTasksLocked(bundle.Tasks, mode)
	if err != nil {
		s.mu.Unlock()
		return RestoreSummary{}, err
	}
	if err := s.restoreAchievementsLocked(bundle.Achievements, mode, finalRecords, time.Now()); err != nil {
		s.mu.Unlock()
		return RestoreSummary{}, err
	}

	summary := RestoreSummary{
		Settings:    cfg,
		WindowState: ws,
		RecordCount: len(finalRecords),
		AddedCount:  addedCount,
		Tasks:       cloneTaskQueue(restoredTasks),
		TaskCount:   len(restoredTasks.Tasks),
	}
	s.mu.Unlock()

	if err := s.Flush(); err != nil {
		return RestoreSummary{}, err
	}
	return summary, nil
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

func makeDayCacheKey(now time.Time, extra int) dayCacheKey {
	loc := now.Location()
	localNow := now.In(loc)
	y, m, d := localNow.Date()
	_, offset := localNow.Zone()
	return dayCacheKey{
		dayNum:    civilDayNumber(y, int(m), d),
		locOffset: offset,
		locName:   loc.String(),
		extra:     extra,
	}
}

func recordTime(r *Record) time.Time {
	if !r.EndedAt.IsZero() {
		return r.EndedAt
	}
	return r.StartedAt
}

// dateWindow maps timestamps within a contiguous local-calendar day span to [0, days).
// Uses O(1) Unix-second division when no DST transition occurs inside the span,
// falling back to civilDayNumber across DST transitions.
type dateWindow struct {
	loc         *time.Location
	startUnix   int64
	endUnix     int64
	startDayNum int
	days        int
	uniformDays bool
}

func newDateWindow(startDate time.Time, days int) dateWindow {
	endExclusive := startDate.AddDate(0, 0, days)
	startUnix := startDate.Unix()
	endUnix := endExclusive.Unix()
	sy, sm, sd := startDate.Date()
	return dateWindow{
		loc:         startDate.Location(),
		startUnix:   startUnix,
		endUnix:     endUnix,
		startDayNum: civilDayNumber(sy, int(sm), sd),
		days:        days,
		uniformDays: (endUnix - startUnix) == int64(days)*86400,
	}
}

func (w dateWindow) index(t time.Time) (int, bool) {
	sec := t.Unix()
	if sec < w.startUnix || sec >= w.endUnix {
		return 0, false
	}
	var idx int
	if w.uniformDays {
		idx = int((sec - w.startUnix) / 86400)
	} else {
		ty, tm, td := t.In(w.loc).Date()
		idx = civilDayNumber(ty, int(tm), td) - w.startDayNum
	}
	return idx, idx >= 0 && idx < w.days
}

func cachedQuery[K comparable, V any](s *Store, slot *cachedSlot[K, V], keyForGen func(uint64) K, clone func(V) V, compute func([]Record) V) (V, error) {
	s.mu.RLock()
	if s.recordsLoaded && slot.valid && slot.key == keyForGen(s.recordsGen) {
		val := slot.val
		if clone != nil {
			val = clone(val)
		}
		s.mu.RUnlock()
		return val, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	records, err := s.loadRecordsLocked()
	if err != nil {
		var zero V
		return zero, err
	}
	key := keyForGen(s.recordsGen)
	if slot.valid && slot.key == key {
		if clone != nil {
			return clone(slot.val), nil
		}
		return slot.val, nil
	}
	val := compute(records)
	*slot = cachedSlot[K, V]{valid: true, key: key, val: val}
	if clone != nil {
		return clone(val), nil
	}
	return val, nil
}

func dayKeyForGen(base dayCacheKey) func(uint64) dayCacheKey {
	return func(gen uint64) dayCacheKey {
		base.gen = gen
		return base
	}
}

// TodaySummary returns aggregated focus stats for the calendar day of now.
func (s *Store) TodaySummary(now time.Time) (DaySummary, error) {
	key := makeDayCacheKey(now, 0)
	s.mu.RLock()
	if s.recordsLoaded {
		if s.statsCache.valid &&
			s.statsCache.key.gen == s.recordsGen &&
			s.statsCache.key.dayNum == key.dayNum &&
			s.statsCache.key.locOffset == key.locOffset &&
			s.statsCache.key.locName == key.locName {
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
	return s.statsQuery(now, recentLimit, cloneStatsSummary)
}

// StatsReadOnly returns the cached StatsSummary without cloning inner slices.
// Callers must not mutate any returned slice (Daily, Heatmap, Tags, Recent, Achievements).
func (s *Store) StatsReadOnly(now time.Time, recentLimit int) (StatsSummary, error) {
	return s.statsQuery(now, recentLimit, nil)
}

func (s *Store) statsQuery(now time.Time, recentLimit int, cloneFn func(StatsSummary) StatsSummary) (StatsSummary, error) {
	key := makeDayCacheKey(now, recentLimit)
	return cachedQuery(s, &s.statsCache, dayKeyForGen(key), cloneFn, func(records []Record) StatsSummary {
		res := buildStatsSummary(records, now, recentLimit)
		bondKey := key
		bondKey.gen = s.recordsGen
		bondKey.extra = 0
		s.bondCache = cachedSlot[dayCacheKey, BondSummary]{valid: true, key: bondKey, val: res.Bond}
		return res
	})
}

// BondSummary computes companion bond progression and focus streaks from all persisted records.
func (s *Store) BondSummary(now time.Time) (BondSummary, error) {
	val, err := cachedQuery(s, &s.bondCache, dayKeyForGen(makeDayCacheKey(now, 0)), nil, func(records []Record) BondSummary {
		return SummarizeBond(records, now)
	})
	if err != nil {
		return SummarizeBond(nil, now), err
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
	weekOffset = min(max(weekOffset, -52), 0)
	val, err := cachedQuery(s, &s.weeklyCache, dayKeyForGen(makeDayCacheKey(now, weekOffset)), cloneWeeklyReport, func(records []Record) WeeklyReport {
		return BuildWeeklyReport(records, now, weekOffset)
	})
	if err != nil {
		return BuildWeeklyReport(nil, now, weekOffset), err
	}
	return val, nil
}

// BuildWeeklyReport aggregates a Monday-to-Sunday calendar week and compares it with the preceding week.
func BuildWeeklyReport(records []Record, now time.Time, weekOffset int) WeeklyReport {
	weekOffset = min(max(weekOffset, -52), 0)

	loc := now.Location()
	ny, nm, nd := now.In(loc).Date()
	today := time.Date(ny, nm, nd, 0, 0, 0, 0, loc)
	// Monday = 0 .. Sunday = 6
	weekdayIdx := (int(today.Weekday()) + 6) % 7
	targetMonday := today.AddDate(0, 0, -weekdayIdx+weekOffset*7)
	win := newDateWindow(targetMonday.AddDate(0, 0, -7), 14)

	days := make([]DaySummary, 7)
	for i := range days {
		dy, dm, dd := targetMonday.AddDate(0, 0, i).Date()
		days[i] = DaySummary{Date: formatCivilDate(dy, dm, dd)}
	}

	var totalFocusSec, completedRounds, prevFocusSec, prevRounds int
	byTag := make(map[string]*TagSummary)
	notes := make([]WeeklyNoteItem, 0)

	for i := range records {
		r := &records[i]
		t := recordTime(r)
		if t.IsZero() {
			continue
		}
		offset, ok := win.index(t)
		if !ok {
			continue
		}
		if offset < 7 {
			if r.Phase == PhaseFocus && r.ActualSeconds > 0 {
				prevFocusSec += r.ActualSeconds
				if r.Completed {
					prevRounds++
				}
			}
			continue
		}

		idx := offset - 7
		days[idx].TotalRecords++
		if r.Phase != PhaseFocus || r.ActualSeconds <= 0 {
			continue
		}
		days[idx].FocusSeconds += r.ActualSeconds
		totalFocusSec += r.ActualSeconds
		if r.Completed {
			days[idx].CompletedRounds++
			completedRounds++
		}
		tag := addTagStat(byTag, r)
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

	activeDays, peakDayFocusSec, peakDayDate := 0, 0, ""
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

	sort.Slice(notes, func(i, j int) bool {
		return notes[i].StartedAt.Before(notes[j].StartedAt)
	})

	deltaFocusSec := totalFocusSec - prevFocusSec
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
		AvgDailySec:     totalFocusSec / elapsedDays,
		PrevFocusSec:    prevFocusSec,
		PrevRounds:      prevRounds,
		DeltaFocusSec:   deltaFocusSec,
		DeltaRounds:     completedRounds - prevRounds,
		DeltaFocusPct:   deltaFocusPct,
		HasPrevData:     prevFocusSec > 0 || prevRounds > 0,
		PeakDayDate:     peakDayDate,
		PeakDayFocusSec: peakDayFocusSec,
		Days:            days,
		Tags:            sortTagSummaries(byTag),
		Notes:           notes,
	}
}

func addTagStat(byTag map[string]*TagSummary, r *Record) string {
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
	return tag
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

type fastDayMapper struct {
	loc         *time.Location
	offset      int64
	alwaysFixed bool
	hasStart    bool
	startUnix   int64
	hasEnd      bool
	endUnix     int64
}

func newFastDayMapper(now time.Time) fastDayMapper {
	loc := now.Location()
	localNow := now.In(loc)
	_, offset := localNow.Zone()
	startBound, endBound := localNow.ZoneBounds()
	m := fastDayMapper{
		loc:         loc,
		offset:      int64(offset),
		alwaysFixed: startBound.IsZero() && endBound.IsZero(),
	}
	if !startBound.IsZero() {
		m.hasStart = true
		m.startUnix = startBound.Unix()
	}
	if !endBound.IsZero() {
		m.hasEnd = true
		m.endUnix = endBound.Unix()
	}
	return m
}

func floorDiv86400(sec int64) int {
	if sec >= 0 {
		return int(sec / 86400)
	}
	return int((sec - 86399) / 86400)
}

func (m *fastDayMapper) dayNumber(t time.Time) int {
	u := t.Unix()
	if m.alwaysFixed || ((!m.hasStart || u >= m.startUnix) && (!m.hasEnd || u < m.endUnix)) {
		return floorDiv86400(u + m.offset)
	}
	y, mon, d := t.In(m.loc).Date()
	return civilDayNumber(y, int(mon), d)
}

func (m *fastDayMapper) dayAndHour(t time.Time) (int, int) {
	u := t.Unix()
	if m.alwaysFixed || ((!m.hasStart || u >= m.startUnix) && (!m.hasEnd || u < m.endUnix)) {
		sec := u + m.offset
		dayNum := floorDiv86400(sec)
		rem := sec - int64(dayNum)*86400
		return dayNum, int(rem / 3600)
	}
	local := t.In(m.loc)
	y, mon, d := local.Date()
	return civilDayNumber(y, int(mon), d), local.Hour()
}

const (
	activeDayBitsWords = 64
	activeDayBitsSpan  = activeDayBitsWords * 64 // 4096 days (~11.2 years) on stack
)

type activeDaySet struct {
	baseDayNum int
	bits       [activeDayBitsWords]uint64
	overflow   map[int]struct{}
}

func newActiveDaySet(todayNum int) activeDaySet {
	return activeDaySet{baseDayNum: todayNum - (activeDayBitsSpan - 1)}
}

func (s *activeDaySet) add(dayNum int) {
	idx := dayNum - s.baseDayNum
	if uint(idx) < activeDayBitsSpan {
		s.bits[idx>>6] |= 1 << (uint(idx) & 63)
		return
	}
	if s.overflow == nil {
		s.overflow = make(map[int]struct{}, 16)
	}
	s.overflow[dayNum] = struct{}{}
}

func (s *activeDaySet) has(dayNum int) bool {
	idx := dayNum - s.baseDayNum
	if uint(idx) < activeDayBitsSpan {
		return (s.bits[idx>>6] & (1 << (uint(idx) & 63))) != 0
	}
	if s.overflow == nil {
		return false
	}
	_, ok := s.overflow[dayNum]
	return ok
}

func (s *activeDaySet) longestStreak() int {
	if s.overflow == nil {
		longest, run := 0, 0
		for i := 0; i < activeDayBitsWords; i++ {
			w := s.bits[i]
			if w == 0 {
				run = 0
				continue
			}
			if w == ^uint64(0) {
				run += 64
				if run > longest {
					longest = run
				}
				continue
			}
			pos := 0
			for pos < 64 {
				rem := w >> pos
				if rem == 0 {
					run = 0
					break
				}
				zeros := bits.TrailingZeros64(rem)
				if zeros > 0 {
					run = 0
					pos += zeros
					rem >>= zeros
				}
				ones := bits.TrailingZeros64(^rem)
				run += ones
				if run > longest {
					longest = run
				}
				pos += ones
			}
		}
		return longest
	}

	nums := make([]int, 0, len(s.overflow)+64)
	for i := 0; i < activeDayBitsWords; i++ {
		w := s.bits[i]
		for w != 0 {
			tz := bits.TrailingZeros64(w)
			nums = append(nums, s.baseDayNum+i*64+tz)
			w &= w - 1
		}
	}
	for dayNum := range s.overflow {
		nums = append(nums, dayNum)
	}
	if len(nums) == 0 {
		return 0
	}
	slices.Sort(nums)
	run, longest := 1, 1
	for i := 1; i < len(nums); i++ {
		if nums[i] == nums[i-1]+1 {
			run++
			if run > longest {
				longest = run
			}
		} else if nums[i] != nums[i-1] {
			run = 1
		}
	}
	return longest
}

func finalizeBondSummary(totalFocusSec, totalRounds int, activeDays *activeDaySet, todayNum int) BondSummary {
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

	activeToday := activeDays.has(todayNum)
	activeYesterday := activeDays.has(todayNum - 1)

	// Forgiving streak: stays alive through today if yesterday was active.
	currentStreak := 0
	if activeToday || activeYesterday {
		cursor := todayNum
		if !activeToday {
			cursor = todayNum - 1
		}
		for activeDays.has(cursor) {
			currentStreak++
			cursor--
		}
	}

	longestStreak := activeDays.longestStreak()

	return BondSummary{
		Level:           curTier.level,
		Title:           curTier.title,
		Points:          points,
		CurrentLevelPts: curTier.minPts,
		NextLevelPts:    nextPts,
		TotalFocusSec:   totalFocusSec,
		TotalRounds:     totalRounds,
		CurrentStreak:   currentStreak,
		LongestStreak:   max(longestStreak, currentStreak),
		ActiveToday:     activeToday,
	}
}

// buildStatsSummary computes heatmap (91d), week (7d), today, week tags, bond summary,
// and top-K recent records in a single pass over records.
func buildStatsSummary(records []Record, now time.Time, recentLimit int) StatsSummary {
	const heatmapDays = 91
	loc := now.Location()
	ny, nm, nd := now.In(loc).Date()
	startDate := time.Date(ny, nm, nd, 0, 0, 0, 0, loc).AddDate(0, 0, -(heatmapDays - 1))
	win := newDateWindow(startDate, heatmapDays)
	todayNum := civilDayNumber(ny, int(nm), nd)

	heatmap := make([]DaySummary, heatmapDays)
	for i := range heatmap {
		dy, dm, dd := startDate.AddDate(0, 0, i).Date()
		heatmap[i] = DaySummary{Date: formatCivilDate(dy, dm, dd)}
	}

	byTag := make(map[string]*TagSummary)
	var totalFocusSec, totalRounds int
	activeDays := newActiveDaySet(todayNum)
	dayMapper := newFastDayMapper(now)

	useTopK := recentLimit > 0 && recentLimit < len(records)
	var recent []Record
	if useTopK {
		recent = make([]Record, 0, recentLimit)
	}

	for i := range records {
		r := &records[i]
		t := recordTime(r)

		idx, inHeatmap := win.index(t)
		if inHeatmap {
			heatmap[idx].TotalRecords++
			if r.Phase == PhaseFocus {
				heatmap[idx].FocusSeconds += r.ActualSeconds
				if r.Completed {
					heatmap[idx].CompletedRounds++
				}
				if idx >= heatmapDays-7 && r.ActualSeconds > 0 {
					addTagStat(byTag, r)
				}
			}
		}

		if r.Phase == PhaseFocus && r.ActualSeconds > 0 {
			totalFocusSec += r.ActualSeconds
			if r.Completed {
				totalRounds++
			}
			if r.ActualSeconds >= 60 {
				if inHeatmap {
					activeDays.add(win.startDayNum + idx)
				} else {
					activeDays.add(dayMapper.dayNumber(t))
				}
			}
		}

		if useTopK {
			if n := len(recent); n < recentLimit {
				recent = append(recent, *r)
				for j := n; j > 0 && recent[j].EndedAt.After(recent[j-1].EndedAt); j-- {
					recent[j], recent[j-1] = recent[j-1], recent[j]
				}
			} else if r.EndedAt.After(recent[n-1].EndedAt) {
				recent[n-1] = *r
				for j := n - 1; j > 0 && recent[j].EndedAt.After(recent[j-1].EndedAt); j-- {
					recent[j], recent[j-1] = recent[j-1], recent[j]
				}
			}
		}
	}

	if !useTopK {
		recent = slices.Clone(records)
		sort.Slice(recent, func(i, j int) bool {
			return recent[i].EndedAt.After(recent[j].EndedAt)
		})
	}

	week := slices.Clone(heatmap[heatmapDays-7:])
	return StatsSummary{
		Today:        week[len(week)-1],
		Week:         week,
		Heatmap:      heatmap,
		Tags:         sortTagSummaries(byTag),
		Bond:         finalizeBondSummary(totalFocusSec, totalRounds, &activeDays, todayNum),
		Recent:       recent,
		Achievements: SummarizeAchievements(records, now),
	}
}

// SummarizeDay computes a DaySummary for the local calendar date of day.
func SummarizeDay(records []Record, day time.Time) DaySummary {
	loc := day.Location()
	y, m, d := day.In(loc).Date()
	dayStart := time.Date(y, m, d, 0, 0, 0, 0, loc)
	startUnix, endUnix := dayStart.Unix(), dayStart.AddDate(0, 0, 1).Unix()

	sum := DaySummary{Date: formatCivilDate(y, m, d)}
	for i := range records {
		r := &records[i]
		sec := recordTime(r).Unix()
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
	ny, nm, nd := now.In(loc).Date()
	startDate := time.Date(ny, nm, nd, 0, 0, 0, 0, loc).AddDate(0, 0, -(days - 1))
	win := newDateWindow(startDate, days)

	out := make([]DaySummary, days)
	for i := range out {
		dy, dm, dd := startDate.AddDate(0, 0, i).Date()
		out[i] = DaySummary{Date: formatCivilDate(dy, dm, dd)}
	}
	for i := range records {
		r := &records[i]
		idx, ok := win.index(recordTime(r))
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
	ny, nm, nd := now.In(loc).Date()
	endDate := time.Date(ny, nm, nd, 0, 0, 0, 0, loc)
	startUnix, endUnix := endDate.AddDate(0, 0, -6).Unix(), endDate.AddDate(0, 0, 1).Unix()

	byTag := make(map[string]*TagSummary)
	for i := range records {
		r := &records[i]
		if r.Phase != PhaseFocus || r.ActualSeconds <= 0 {
			continue
		}
		sec := recordTime(r).Unix()
		if sec < startUnix || sec >= endUnix {
			continue
		}
		addTagStat(byTag, r)
	}
	return sortTagSummaries(byTag)
}

// SummarizeBond derives bond level, points, and consecutive focus-day streaks from all focus records.
func SummarizeBond(records []Record, now time.Time) BondSummary {
	loc := now.Location()
	ny, nm, nd := now.In(loc).Date()
	todayNum := civilDayNumber(ny, int(nm), nd)

	var totalFocusSec, totalRounds int
	activeDays := newActiveDaySet(todayNum)
	dayMapper := newFastDayMapper(now)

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
			activeDays.add(dayMapper.dayNumber(recordTime(r)))
		}
	}
	return finalizeBondSummary(totalFocusSec, totalRounds, &activeDays, todayNum)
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
		"id", "started_at", "ended_at", "phase", "planned_seconds",
		"actual_seconds", "completed", "mode", "tag", "note",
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
