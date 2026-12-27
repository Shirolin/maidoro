package theme

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"maidoro/internal/audio"
	"maidoro/internal/i18n"
)

const DefaultThemeID = "pink-maid"

// CanonicalStates lists all expected visual states in a theme pack.
var CanonicalStates = []string{
	"idle",
	"focus",
	"focus-end",
	"break",
	"long-break",
	"paused",
	"celebrate",
	"drag",
	"poke",
	"mini",
}

// CanonicalDialogueTriggers lists the supported dialogue timing keys.
var CanonicalDialogueTriggers = []string{
	"focusStart",
	"focusHalf",
	"focusEnd",
	"breakStart",
	"longBreak",
	"breakEnd",
	"complete",
	"paused",
	"poke",
	"distracted",
	"wellness",
}

// Colors holds theme palette values (supports both v0.1 bubbleBg/bubbleText and v0.2 bubble/primaryLight/text).
type Colors struct {
	Primary      string `json:"primary"`
	PrimaryLight string `json:"primaryLight,omitempty"`
	Secondary    string `json:"secondary"`
	Accent       string `json:"accent"`
	Bubble       string `json:"bubble,omitempty"`
	BubbleBg     string `json:"bubbleBg"`
	BubbleBorder string `json:"bubbleBorder"`
	Text         string `json:"text"`
	BubbleText   string `json:"bubbleText"`
}

// Anchor defines the normalized sprite anchor point (0..1).
type Anchor struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Canvas describes sprite canvas dimensions and anchor string (v0.2.0).
type Canvas struct {
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
	Anchor   string `json:"anchor,omitempty"`
	MiniSize int    `json:"miniSize,omitempty"`
}

// TrayIcons maps timer status to tray icon paths inside a theme pack.
type TrayIcons struct {
	Idle   string `json:"idle,omitempty"`
	Focus  string `json:"focus,omitempty"`
	Break  string `json:"break,omitempty"`
	Paused string `json:"paused,omitempty"`
}

// Icons describes app and tray icon paths inside a theme pack (v0.2.0).
type Icons struct {
	App    string    `json:"app,omitempty"`
	AppPng string    `json:"appPng,omitempty"`
	Tray   TrayIcons `json:"tray,omitempty"`
}

// VariantConfig defines an occasional mini-action clip for a state (v0.3.0).
type VariantConfig struct {
	Image        string `json:"image"`
	DurationMs   int    `json:"durationMs,omitempty"`
	Weight       int    `json:"weight,omitempty"`
	MinBondLevel int    `json:"minBondLevel,omitempty"`
	Festival     string `json:"festival,omitempty"`
}

// HiddenDialogue is an optional theme-pack easter-egg line gated by bond level, festival date, and trigger.
type HiddenDialogue struct {
	Trigger      string              `json:"trigger,omitempty"`
	MinBondLevel int                 `json:"minBondLevel,omitempty"`
	Festival     string              `json:"festival,omitempty"`
	Lines        []string            `json:"lines,omitempty"`
	LinesI18n    map[string][]string `json:"linesI18n,omitempty"`
}

// TransitionsConfig defines enter/exit transition clips and fallback durations for a state (v0.3.5).
type TransitionsConfig struct {
	Enter   string `json:"enter,omitempty"`
	Exit    string `json:"exit,omitempty"`
	EnterMs int    `json:"enterMs,omitempty"`
	ExitMs  int    `json:"exitMs,omitempty"`
}

// StateConfig maps a visual state to its image/video path(s), animation mode, variants, transitions, and VFX parameters.
type StateConfig struct {
	Image              string             `json:"image"`
	Static             string             `json:"static,omitempty"`
	MotionMode         string             `json:"motionMode,omitempty"`
	Loop               *bool              `json:"loop,omitempty"`
	VariantIntervalSec []int              `json:"variantIntervalSec,omitempty"`
	Variants           []VariantConfig    `json:"variants,omitempty"`
	Transitions        *TransitionsConfig `json:"transitions,omitempty"`
	FloatAmp           float64            `json:"floatAmp"`
	FloatSpeed         float64            `json:"floatSpeed"`
	TiltDeg            float64            `json:"tiltDeg"`
	Breathe            float64            `json:"breathe"`
	Badge              string             `json:"badge,omitempty"`
	Filter             string             `json:"filter,omitempty"`
}

// Manifest is the parsed and normalized theme.json metadata.
type Manifest struct {
	ID              string                 `json:"id"`
	Name            string                 `json:"name"`
	NameI18n        map[string]string      `json:"nameI18n,omitempty"`
	Author          string                 `json:"author"`
	AuthorI18n      map[string]string      `json:"authorI18n,omitempty"`
	Version         string                 `json:"version,omitempty"`
	Description     string                 `json:"description,omitempty"`
	DescriptionI18n map[string]string      `json:"descriptionI18n,omitempty"`
	VfxEnabled      bool                   `json:"vfxEnabled"`
	Colors          Colors                 `json:"colors"`
	DefaultScale    float64                `json:"defaultScale"`
	Anchor          Anchor                 `json:"anchor"`
	Canvas          *Canvas                `json:"canvas,omitempty"`
	States          map[string]StateConfig `json:"states"`
	Fallback        string                 `json:"fallback,omitempty"`
	Icons           *Icons                 `json:"icons,omitempty"`
	HiddenDialogues []HiddenDialogue       `json:"hiddenDialogues,omitempty"`
}

// rawStateConfig uses pointers for numeric fields so explicit 0 overrides base values.
type rawStateConfig struct {
	Image              string             `json:"image"`
	Static             string             `json:"static"`
	MotionMode         string             `json:"motionMode"`
	Loop               *bool              `json:"loop"`
	VariantIntervalSec []int              `json:"variantIntervalSec"`
	Variants           []VariantConfig    `json:"variants"`
	Transitions        *TransitionsConfig `json:"transitions"`
	FloatAmp           *float64           `json:"floatAmp"`
	FloatSpeed         *float64           `json:"floatSpeed"`
	TiltDeg            *float64           `json:"tiltDeg"`
	Breathe            *float64           `json:"breathe"`
	Badge              *string            `json:"badge"`
	Filter             *string            `json:"filter"`
}

type rawManifest struct {
	ID              string                    `json:"id"`
	Name            string                    `json:"name"`
	NameI18n        map[string]string         `json:"nameI18n"`
	Author          string                    `json:"author"`
	AuthorI18n      map[string]string         `json:"authorI18n"`
	Version         string                    `json:"version"`
	Description     string                    `json:"description"`
	DescriptionI18n map[string]string         `json:"descriptionI18n"`
	VfxEnabled      *bool                     `json:"vfxEnabled"`
	Colors          Colors                    `json:"colors"`
	DefaultScale    float64                   `json:"defaultScale"`
	Anchor          Anchor                    `json:"anchor"`
	Canvas          *Canvas                   `json:"canvas"`
	States          map[string]rawStateConfig `json:"states"`
	Fallback        string                    `json:"fallback"`
	Icons           *Icons                    `json:"icons"`
	HiddenDialogues []HiddenDialogue          `json:"hiddenDialogues"`
}

// Summary is a compact theme entry for selection menus and visual theme cards.
type Summary struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Author       string `json:"author"`
	Description  string `json:"description,omitempty"`
	Preview      string `json:"preview,omitempty"`
	PrimaryColor string `json:"primaryColor,omitempty"`
	Source       string `json:"source,omitempty"`
}

// Dialogues maps trigger names to pools of lines.
type Dialogues map[string][]string

type loadedTheme struct {
	manifest          Manifest
	dialogues         Dialogues
	dialoguesByLocale map[string]Dialogues
	base              *loadedTheme
	hasRawDialogues   bool
	fsys              fs.FS
	source            string
}

func (th *loadedTheme) localeDialogues(loc string) Dialogues {
	if th == nil || loc == "" {
		return nil
	}
	if th.dialoguesByLocale != nil {
		if dlg, loaded := th.dialoguesByLocale[loc]; loaded {
			return dlg
		}
	}
	if th.fsys == nil {
		return nil
	}
	if th.dialoguesByLocale == nil {
		th.dialoguesByLocale = make(map[string]Dialogues, 2)
	}
	var resolved Dialogues
	var rawLoc Dialogues
	fileName := "dialogues." + loc + ".json"
	if data, ok := readFSFile(th.fsys, fileName); ok {
		if err := json.Unmarshal(data, &rawLoc); err == nil && len(rawLoc) > 0 {
			var baseLoc Dialogues
			if th.base != nil {
				baseLoc = th.base.localeDialogues(loc)
			}
			resolved = mergeDialoguesFromBase(rawLoc, baseLoc, th.dialogues)
		}
	} else if loc == i18n.ZhCN && th.hasRawDialogues {
		resolved = th.dialogues
	}
	th.dialoguesByLocale[loc] = resolved
	return resolved
}

// Options configures a theme Manager.
type Options struct {
	// BuiltinThemesFS contains multiple embedded themes at its root (e.g. pink-maid/, pink-casual/).
	BuiltinThemesFS fs.FS
	// EmbeddedFS is a single embedded default theme FS (kept for backwards compatibility).
	EmbeddedFS    fs.FS
	ExeThemesDir  string
	UserThemesDir string
	RandIntN      func(n int) int // optional deterministic RNG for tests
}

type manifestCacheKey struct {
	themeID string
	locale  string
}

// Manager loads, merges, serves, and hot-reloads Maidoro theme packs.
type Manager struct {
	mu              sync.RWMutex
	builtinThemesFS fs.FS
	embeddedFS      fs.FS
	exeThemesDir    string
	userThemesDir   string
	randIntN        func(n int) int

	themes        map[string]*loadedTheme
	defaultTh     *loadedTheme
	version       int64
	lastPicked    map[string]string
	manifestCache map[manifestCacheKey]Manifest
	listCache     map[string][]Summary
}

// NewManager creates a Manager and performs an initial theme load.
func NewManager(opts Options) *Manager {
	rng := opts.RandIntN
	if rng == nil {
		rng = rand.IntN
	}
	m := &Manager{
		builtinThemesFS: opts.BuiltinThemesFS,
		embeddedFS:      opts.EmbeddedFS,
		exeThemesDir:    opts.ExeThemesDir,
		userThemesDir:   opts.UserThemesDir,
		randIntN:        rng,
		themes:          make(map[string]*loadedTheme),
		version:         1,
		lastPicked:      make(map[string]string),
	}
	m.Reload()
	return m
}

// Version returns the monotonically increasing theme version stamp (for URL cache busting).
func (m *Manager) Version() int64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.version
}

// Reload rescans all three theme sources (embedded/builtin -> exe themes/ -> user themes/)
// and increments the version stamp.
func (m *Manager) Reload() int64 {
	base, merged := m.loadBuiltinThemes()

	if m.exeThemesDir != "" {
		loadDirThemes(m.exeThemesDir, "exe", base, merged)
	}
	if m.userThemesDir != "" {
		loadDirThemes(m.userThemesDir, "appdata", base, merged)
	}

	m.mu.Lock()
	m.defaultTh = base
	m.themes = merged
	m.manifestCache = make(map[manifestCacheKey]Manifest)
	m.listCache = make(map[string][]Summary)
	m.version++
	v := m.version
	m.mu.Unlock()
	return v
}

// List returns all loaded themes sorted with pink-maid first, then by ID.
func (m *Manager) List() []Summary {
	return m.ListForLocale("")
}

// ListForLocale returns all loaded themes with localized Name/Description/Author for locale.
func (m *Manager) ListForLocale(locale string) []Summary {
	return slices.Clone(m.ListReadOnlyForLocale(locale))
}

// ListReadOnlyForLocale returns a cached, read-only slice of all loaded themes localized for locale.
// Callers must not mutate the returned slice.
func (m *Manager) ListReadOnlyForLocale(locale string) []Summary {
	cacheKey := ""
	if locale != "" {
		cacheKey = i18n.Resolve(locale)
	}

	m.mu.RLock()
	if cached, ok := m.listCache[cacheKey]; ok {
		m.mu.RUnlock()
		return cached
	}
	m.mu.RUnlock()

	m.mu.Lock()
	defer m.mu.Unlock()
	if cached, ok := m.listCache[cacheKey]; ok {
		return cached
	}

	out := make([]Summary, 0, len(m.themes))
	for _, th := range m.themes {
		preview := ""
		if st, ok := th.manifest.States["mini"]; ok {
			for _, cand := range []string{st.Image, st.Static} {
				if cand != "" && fsFileExists(th.fsys, cand) {
					preview = cand
					break
				}
			}
		}
		if preview == "" {
			if st, ok := th.manifest.States["idle"]; ok {
				for _, cand := range []string{st.Static, st.Image} {
					if cand != "" && fsFileExists(th.fsys, cand) {
						preview = cand
						break
					}
				}
				if preview == "" {
					if st.Static != "" {
						preview = st.Static
					} else {
						preview = st.Image
					}
				}
			}
		}
		out = append(out, Summary{
			ID:           th.manifest.ID,
			Name:         resolveLocalizedText(th.manifest.Name, th.manifest.NameI18n, cacheKey),
			Author:       resolveLocalizedText(th.manifest.Author, th.manifest.AuthorI18n, cacheKey),
			Description:  resolveLocalizedText(th.manifest.Description, th.manifest.DescriptionI18n, cacheKey),
			Preview:      preview,
			PrimaryColor: th.manifest.Colors.Primary,
			Source:       th.source,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ID == DefaultThemeID {
			return true
		}
		if out[j].ID == DefaultThemeID {
			return false
		}
		return out[i].ID < out[j].ID
	})
	if m.listCache == nil {
		m.listCache = make(map[string][]Summary)
	}
	m.listCache[cacheKey] = out
	return out
}

// Get returns the normalized Manifest for themeID, falling back to the default theme if missing.
func (m *Manager) Get(themeID string) Manifest {
	return m.GetForLocale(themeID, "")
}

// GetForLocale returns a deep-copied normalized Manifest with localized Name/Description/Author for locale.
func (m *Manager) GetForLocale(themeID, locale string) Manifest {
	return cloneManifest(m.GetReadOnlyForLocale(themeID, locale))
}

// GetReadOnlyForLocale returns a cached, read-only normalized Manifest with localized metadata.
// Callers must not mutate maps/slices/pointers inside the returned Manifest.
func (m *Manager) GetReadOnlyForLocale(themeID, locale string) Manifest {
	locKey := ""
	if locale != "" {
		locKey = i18n.Resolve(locale)
	}
	key := manifestCacheKey{themeID: themeID, locale: locKey}

	m.mu.RLock()
	if cached, ok := m.manifestCache[key]; ok {
		m.mu.RUnlock()
		return cached
	}
	m.mu.RUnlock()

	m.mu.Lock()
	defer m.mu.Unlock()
	if cached, ok := m.manifestCache[key]; ok {
		return cached
	}

	var man Manifest
	if th, ok := m.themes[themeID]; ok {
		man = th.manifest
	} else {
		man = m.defaultTh.manifest
	}
	if locKey != "" {
		man.Name = resolveLocalizedText(man.Name, man.NameI18n, locKey)
		man.Author = resolveLocalizedText(man.Author, man.AuthorI18n, locKey)
		man.Description = resolveLocalizedText(man.Description, man.DescriptionI18n, locKey)
	}
	if m.manifestCache == nil {
		m.manifestCache = make(map[manifestCacheKey]Manifest)
	}
	m.manifestCache[key] = man
	return man
}

func resolveLocalizedText(fallback string, i18nMap map[string]string, locale string) string {
	if locale == "" || len(i18nMap) == 0 {
		return fallback
	}
	loc := i18n.Resolve(locale)
	if v := strings.TrimSpace(i18nMap[loc]); v != "" {
		return v
	}
	if v := strings.TrimSpace(i18nMap[i18n.En]); v != "" {
		return v
	}
	return fallback
}

// TrayIconBytes returns PNG bytes for the given theme and tray state ("idle", "focus", "break", "paused").
// Prefers 64px variants when present (matching slim builtin packs), then exact configured path,
// then falls back to the default theme.
func (m *Manager) TrayIconBytes(themeID, state string) ([]byte, bool) {
	m.mu.RLock()
	th := m.themes[themeID]
	def := m.defaultTh
	m.mu.RUnlock()

	state = strings.ToLower(strings.TrimSpace(state))
	if state == "shortbreak" || state == "longbreak" || state == "long-break" {
		state = "break"
	}

	if th != nil {
		if data, ok := readThemeTrayIcon(th, state); ok {
			return data, true
		}
	}
	if def != nil && def != th {
		if data, ok := readThemeTrayIcon(def, state); ok {
			return data, true
		}
	}
	return nil, false
}

func readThemeTrayIcon(th *loadedTheme, state string) ([]byte, bool) {
	if th == nil || th.fsys == nil {
		return nil, false
	}
	var configured string
	if th.manifest.Icons != nil {
		switch state {
		case "focus":
			configured = th.manifest.Icons.Tray.Focus
		case "break":
			configured = th.manifest.Icons.Tray.Break
		case "paused":
			configured = th.manifest.Icons.Tray.Paused
		default:
			configured = th.manifest.Icons.Tray.Idle
		}
	}

	var candidates []string
	if configured != "" {
		clean := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(configured, "\\", "/")), "/")
		// Prefer 64px variant if configured points to 256px (matches slim embedded packs).
		if strings.Contains(clean, "-256.png") {
			candidates = append(candidates, strings.Replace(clean, "-256.png", "-64.png", 1))
		}
		candidates = append(candidates, clean)
	}
	candidates = append(candidates,
		fmt.Sprintf("icons/tray-%s-64.png", state),
		fmt.Sprintf("icons/tray-%s-256.png", state),
		fmt.Sprintf("icons/tray-%s.png", state),
	)

	for _, c := range candidates {
		if data, ok := readFSFile(th.fsys, c); ok {
			return data, true
		}
	}
	return nil, false
}

// DialogueContext provides local time, companion bond level, and active locale for contextual dialogue unlocking.
type DialogueContext struct {
	Now       time.Time
	BondLevel int
	Locale    string
}

// TimeSlotKey maps a local time to its dialogue time-of-day key.
func TimeSlotKey(now time.Time) string {
	h := now.Hour()
	switch {
	case h >= 5 && h <= 10:
		return "morning"
	case h >= 11 && h <= 17:
		return "afternoon"
	case h >= 18 && h <= 22:
		return "evening"
	default:
		return "lateNight"
	}
}

// PickDialogue selects a random dialogue line for (themeID, trigger) without repeating
// the immediately previous line in the same group (when len >= 2).
// Supports bidirectional v0.1/v0.2 aliases (start <-> focusStart, halfway <-> focusHalf, break <-> breakStart)
// and longBreak fallback to breakStart. Falls back to the default theme if missing/empty.
func (m *Manager) PickDialogue(themeID, trigger string) string {
	return m.PickDialogueWithContext(themeID, trigger, DialogueContext{})
}

// PickDialogueWithContext selects a dialogue line enriched with time-of-day and unlocked bond lines
// for eligible triggers ("greeting", "focusStart", "complete", "poke").
func (m *Manager) PickDialogueWithContext(themeID, trigger string, ctx DialogueContext) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	canon := canonicalDialogueTrigger(trigger)
	resolvedLocale := ""
	if ctx.Locale != "" {
		resolvedLocale = i18n.Resolve(ctx.Locale)
	}

	var th *loadedTheme
	if found, ok := m.themes[themeID]; ok {
		th = found
	}
	def := m.defaultTh

	lookup := func(key string) []string {
		for _, src := range []*loadedTheme{th, def} {
			if src == nil {
				continue
			}
			if resolvedLocale != "" {
				if pool := lookupDialoguePool(src.localeDialogues(resolvedLocale), key); len(pool) > 0 {
					return pool
				}
			}
			// For themes without a matching locale file (e.g. third-party single-language packs),
			// use their own dialogues.json before falling back to the default theme.
			if pool := lookupDialoguePool(src.dialogues, key); len(pool) > 0 {
				return pool
			}
		}
		return nil
	}

	seen := make(map[string]struct{})
	var pool []string
	appendUnique := func(src []string) {
		for _, line := range src {
			if _, ok := seen[line]; ok {
				continue
			}
			seen[line] = struct{}{}
			pool = append(pool, line)
		}
	}

	if canon == "greeting" {
		if !ctx.Now.IsZero() {
			appendUnique(lookup(TimeSlotKey(ctx.Now)))
		}
		if ctx.BondLevel >= 2 {
			appendUnique(lookup(fmt.Sprintf("bondLv%d", min(ctx.BondLevel, 5))))
		}
		if len(pool) == 0 {
			appendUnique(lookup("focusStart"))
		}
	} else {
		appendUnique(lookup(canon))
		if canon == "focusStart" || canon == "complete" || canon == "poke" {
			if !ctx.Now.IsZero() {
				appendUnique(lookup(TimeSlotKey(ctx.Now)))
			}
			for lv := 2; lv <= min(ctx.BondLevel, 5); lv++ {
				appendUnique(lookup(fmt.Sprintf("bondLv%d", lv)))
			}
		}
	}

	if th != nil {
		for _, entry := range th.manifest.HiddenDialogues {
			if hiddenDialogueMatches(entry, canon, ctx) {
				appendUnique(pickHiddenDialogueLines(entry, resolvedLocale))
			}
		}
	}

	if len(pool) == 0 {
		return ""
	}
	if len(pool) == 1 {
		return pool[0]
	}

	key := themeID + ":" + resolvedLocale + ":" + canon
	last := m.lastPicked[key]

	candidates := make([]string, 0, len(pool))
	for _, line := range pool {
		if line != last {
			candidates = append(candidates, line)
		}
	}
	if len(candidates) == 0 {
		candidates = pool
	}

	picked := candidates[m.randIntN(len(candidates))]
	m.lastPicked[key] = picked
	return picked
}

func canonicalDialogueTrigger(trigger string) string {
	switch trigger {
	case "start":
		return "focusStart"
	case "halfway":
		return "focusHalf"
	case "break":
		return "breakStart"
	default:
		return trigger
	}
}

func clampBondLevel(n int) int {
	return min(max(n, 0), 5)
}

func monthMaxDay(month int) int {
	switch month {
	case 1, 3, 5, 7, 8, 10, 12:
		return 31
	case 4, 6, 9, 11:
		return 30
	case 2:
		return 29
	default:
		return 0
	}
}

func parseMMDD(raw string) (string, bool) {
	if len(raw) != 5 || raw[2] != '-' {
		return "", false
	}
	if raw[0] < '0' || raw[0] > '9' || raw[1] < '0' || raw[1] > '9' ||
		raw[3] < '0' || raw[3] > '9' || raw[4] < '0' || raw[4] > '9' {
		return "", false
	}
	month := int(raw[0]-'0')*10 + int(raw[1]-'0')
	day := int(raw[3]-'0')*10 + int(raw[4]-'0')
	maxDay := monthMaxDay(month)
	if maxDay == 0 || day < 1 || day > maxDay {
		return "", false
	}
	return raw, true
}

func normalizeFestival(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", true
	}
	switch s {
	case "new-year":
		return "01-01", true
	case "valentine":
		return "02-14", true
	case "halloween":
		return "10-31", true
	case "christmas":
		return "12-25", true
	}
	return parseMMDD(s)
}

func sanitizeVariantConfig(vc VariantConfig) (VariantConfig, bool) {
	vc.DurationMs = max(vc.DurationMs, 0)
	vc.Weight = max(vc.Weight, 0)
	vc.MinBondLevel = clampBondLevel(vc.MinBondLevel)
	fest, ok := normalizeFestival(vc.Festival)
	if !ok {
		return VariantConfig{}, false
	}
	vc.Festival = fest
	return vc, true
}

func sanitizeDialogueLines(lines []string) []string {
	if len(lines) == 0 {
		return nil
	}
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func sanitizeLinesI18n(src map[string][]string) map[string][]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string][]string, len(src))
	for k, lines := range src {
		key := strings.TrimSpace(k)
		cleaned := sanitizeDialogueLines(lines)
		if key == "" || len(cleaned) == 0 {
			continue
		}
		dst[key] = cleaned
	}
	if len(dst) == 0 {
		return nil
	}
	return dst
}

func sanitizeHiddenDialogues(raw []HiddenDialogue) []HiddenDialogue {
	if len(raw) == 0 {
		return nil
	}
	out := make([]HiddenDialogue, 0, len(raw))
	for _, entry := range raw {
		fest, ok := normalizeFestival(entry.Festival)
		if !ok {
			continue
		}
		entry.Festival = fest
		entry.MinBondLevel = clampBondLevel(entry.MinBondLevel)
		if strings.TrimSpace(entry.Trigger) != "" {
			entry.Trigger = canonicalDialogueTrigger(strings.TrimSpace(entry.Trigger))
		} else {
			entry.Trigger = ""
		}
		entry.Lines = sanitizeDialogueLines(entry.Lines)
		entry.LinesI18n = sanitizeLinesI18n(entry.LinesI18n)
		if len(entry.Lines) == 0 && len(entry.LinesI18n) == 0 {
			continue
		}
		out = append(out, entry)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func cloneLinesI18n(src map[string][]string) map[string][]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string][]string, len(src))
	for k, v := range src {
		dst[k] = slices.Clone(v)
	}
	return dst
}

func cloneHiddenDialogues(src []HiddenDialogue) []HiddenDialogue {
	if src == nil {
		return nil
	}
	dst := make([]HiddenDialogue, len(src))
	for i, h := range src {
		dst[i] = HiddenDialogue{
			Trigger:      h.Trigger,
			MinBondLevel: h.MinBondLevel,
			Festival:     h.Festival,
			Lines:        slices.Clone(h.Lines),
			LinesI18n:    cloneLinesI18n(h.LinesI18n),
		}
	}
	return dst
}

func hiddenDialogueMatches(entry HiddenDialogue, canon string, ctx DialogueContext) bool {
	if entry.MinBondLevel > 0 && ctx.BondLevel < entry.MinBondLevel {
		return false
	}
	if entry.Festival != "" {
		if ctx.Now.IsZero() || ctx.Now.Format("01-02") != entry.Festival {
			return false
		}
	}
	trig := entry.Trigger
	if trig == "" || trig == "*" {
		switch canon {
		case "greeting", "focusStart", "complete", "poke":
			return true
		default:
			return false
		}
	}
	return trig == canon
}

func pickHiddenDialogueLines(entry HiddenDialogue, resolvedLocale string) []string {
	if resolvedLocale != "" {
		if lines := entry.LinesI18n[resolvedLocale]; len(lines) > 0 {
			return lines
		}
	}
	if lines := entry.LinesI18n[i18n.En]; len(lines) > 0 {
		return lines
	}
	return entry.Lines
}

func lookupDialoguePool(d Dialogues, canon string) []string {
	if d == nil {
		return nil
	}
	if pool := d[canon]; len(pool) > 0 {
		return pool
	}
	if canon == "longBreak" {
		if pool := d["breakStart"]; len(pool) > 0 {
			return pool
		}
	}
	return nil
}

// Handler returns an http.Handler suitable for mygo.Protocol.Handle("theme", mgr.Handler())
// or mounted under /theme/ via http.StripPrefix("/theme", mgr.Handler()).
//
// Supported URL paths:
//   - /<themeId>/assets/<file>
//   - /<themeId>/sounds/<name>
//   - /_builtin/sounds/<name>
func (m *Manager) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		cleanPath := path.Clean("/" + r.URL.Path)
		trimmed := strings.TrimPrefix(cleanPath, "/")
		parts := strings.Split(trimmed, "/")
		if len(parts) < 3 {
			http.NotFound(w, r)
			return
		}
		for _, p := range parts {
			if p == "" || p == "." || p == ".." {
				http.NotFound(w, r)
				return
			}
		}

		themeID := parts[0]
		kind := parts[1]
		rel := path.Join(parts[2:]...)

		switch {
		case themeID == "_builtin" && kind == "sounds":
			m.serveBuiltinSound(w, r, rel)
		case kind == "assets":
			m.serveAsset(w, r, themeID, rel)
		case kind == "sounds":
			m.serveSound(w, r, themeID, rel)
		default:
			http.NotFound(w, r)
		}
	})
}

func (m *Manager) serveBuiltinSound(w http.ResponseWriter, r *http.Request, name string) {
	data, ok := audio.BuiltinWAV(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	setAssetCacheHeaders(w, r, `"`+"builtin-"+name+"-"+strconv.Itoa(len(data))+`"`)
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

func (m *Manager) serveAsset(w http.ResponseWriter, r *http.Request, themeID, rel string) {
	m.mu.RLock()
	th := m.themes[themeID]
	def := m.defaultTh
	ver := m.version
	m.mu.RUnlock()

	assetRel := path.Join("assets", rel)

	// 1. Try requested theme, then default theme exact path (with .webp/.webm -> .png fallback).
	for _, src := range []*loadedTheme{th, def} {
		if src == nil || src.fsys == nil {
			continue
		}
		if servedPath, f, info, ok := openAssetWithWebpFallback(src.fsys, assetRel); ok {
			defer f.Close()
			serveFSFile(w, r, servedPath, f, info, ver, src.manifest.ID)
			return
		}
	}

	// 2. Fallback by state stem, then default idle image.
	if def != nil && def.fsys != nil {
		stem := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
		for _, stateKey := range []string{stem, "idle"} {
			sc, ok := def.manifest.States[stateKey]
			if !ok {
				continue
			}
			for _, candidate := range []string{sc.Image, sc.Static} {
				if candidate == "" {
					continue
				}
				if servedPath, f, info, ok := openAssetWithWebpFallback(def.fsys, candidate); ok {
					defer f.Close()
					serveFSFile(w, r, servedPath, f, info, ver, def.manifest.ID)
					return
				}
			}
		}
	}

	http.NotFound(w, r)
}

func webpPngFallbackPath(assetRel string) (string, bool) {
	lower := strings.ToLower(assetRel)
	if strings.HasSuffix(lower, ".webp") || strings.HasSuffix(lower, ".webm") {
		return assetRel[:len(assetRel)-5] + ".png", true
	}
	if strings.HasSuffix(lower, ".mov") {
		return assetRel[:len(assetRel)-4] + ".png", true
	}
	return "", false
}

func movSiblingPath(assetRel string) (string, bool) {
	if strings.HasSuffix(strings.ToLower(assetRel), ".webm") {
		return assetRel[:len(assetRel)-5] + ".mov", true
	}
	return "", false
}

func resolveFSAsset(fsys fs.FS, assetRel string) (string, bool) {
	return resolveFSAssetForOS(fsys, assetRel, runtime.GOOS)
}

func resolveFSAssetForOS(fsys fs.FS, assetRel, goos string) (string, bool) {
	if goos == "darwin" {
		if movRel, ok := movSiblingPath(assetRel); ok && fsFileExists(fsys, movRel) {
			return movRel, true
		}
	}
	if fsFileExists(fsys, assetRel) {
		return assetRel, true
	}
	if movRel, ok := movSiblingPath(assetRel); ok && fsFileExists(fsys, movRel) {
		return movRel, true
	}
	if pngRel, ok := webpPngFallbackPath(assetRel); ok && fsFileExists(fsys, pngRel) {
		return pngRel, true
	}
	return "", false
}

func resolveTransitionAssetForOS(fsys fs.FS, assetRel, goos string) (string, bool) {
	if goos == "darwin" {
		if movRel, ok := movSiblingPath(assetRel); ok && fsFileExists(fsys, movRel) {
			return movRel, true
		}
	}
	if fsFileExists(fsys, assetRel) {
		return assetRel, true
	}
	if movRel, ok := movSiblingPath(assetRel); ok && fsFileExists(fsys, movRel) {
		return movRel, true
	}
	return "", false
}

func openFSFile(fsys fs.FS, name string) (fs.File, fs.FileInfo, bool) {
	if fsys == nil || name == "" {
		return nil, nil, false
	}
	name = strings.TrimPrefix(path.Clean("/"+name), "/")
	f, err := fsys.Open(name)
	if err != nil {
		return nil, nil, false
	}
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		_ = f.Close()
		return nil, nil, false
	}
	return f, info, true
}

func openAssetWithWebpFallback(fsys fs.FS, assetRel string) (string, fs.File, fs.FileInfo, bool) {
	if runtime.GOOS == "darwin" {
		if movRel, ok := movSiblingPath(assetRel); ok {
			if f, info, ok := openFSFile(fsys, movRel); ok {
				return movRel, f, info, true
			}
		}
	}
	if f, info, ok := openFSFile(fsys, assetRel); ok {
		return assetRel, f, info, true
	}
	if movRel, ok := movSiblingPath(assetRel); ok {
		if f, info, ok := openFSFile(fsys, movRel); ok {
			return movRel, f, info, true
		}
	}
	if pngRel, ok := webpPngFallbackPath(assetRel); ok {
		if f, info, ok := openFSFile(fsys, pngRel); ok {
			return pngRel, f, info, true
		}
	}
	return "", nil, nil, false
}

func (m *Manager) serveSound(w http.ResponseWriter, r *http.Request, themeID, name string) {
	m.mu.RLock()
	th := m.themes[themeID]
	def := m.defaultTh
	ver := m.version
	m.mu.RUnlock()

	candidates := soundCandidates(name)
	for _, src := range []*loadedTheme{th, def} {
		if src == nil || src.fsys == nil {
			continue
		}
		for _, c := range candidates {
			if f, info, ok := openFSFile(src.fsys, c); ok {
				defer f.Close()
				serveFSFile(w, r, c, f, info, ver, src.manifest.ID)
				return
			}
		}
	}

	// Fallback to synthesized built-in WAV.
	m.serveBuiltinSound(w, r, name)
}

func soundCandidates(name string) []string {
	clean := path.Base(name)
	if path.Ext(clean) != "" {
		return []string{path.Join("sounds", clean)}
	}
	return []string{
		path.Join("sounds", clean+".wav"),
		path.Join("sounds", clean+".mp3"),
		path.Join("sounds", clean+".ogg"),
	}
}

func formatAssetETag(version int64, themeID, name string, size, modNano int64) string {
	var buf [128]byte
	b := buf[:0]
	b = append(b, '"')
	b = strconv.AppendInt(b, version, 10)
	b = append(b, '-')
	b = append(b, themeID...)
	b = append(b, '-')
	b = append(b, name...)
	b = append(b, '-')
	b = strconv.AppendInt(b, size, 10)
	if modNano != 0 {
		b = append(b, '-')
		b = strconv.AppendInt(b, modNano, 10)
	}
	b = append(b, '"')
	return string(b)
}

func setAssetCacheHeaders(w http.ResponseWriter, r *http.Request, etag string) {
	if etag != "" {
		w.Header().Set("ETag", etag)
	}
	if r.URL != nil && r.URL.Query().Get("v") != "" {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
}

var copyBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 32*1024)
		return &buf
	},
}

// pooledCopyWriter adds io.ReaderFrom backed by copyBufPool so http.ServeContent's
// io.CopyN reuses 32 KiB buffers even on custom ResponseWriters (e.g. WebView2 protocol handlers).
type pooledCopyWriter struct {
	http.ResponseWriter
}

func (p pooledCopyWriter) ReadFrom(r io.Reader) (int64, error) {
	bp := copyBufPool.Get().(*[]byte)
	n, err := io.CopyBuffer(p.ResponseWriter, r, *bp)
	copyBufPool.Put(bp)
	return n, err
}

func (p pooledCopyWriter) Unwrap() http.ResponseWriter {
	return p.ResponseWriter
}

func serveFSFile(w http.ResponseWriter, r *http.Request, name string, f fs.File, info fs.FileInfo, version int64, themeID string) {
	w.Header().Set("Content-Type", contentTypeForName(name))
	var modTime time.Time
	var size, modNano int64
	if info != nil {
		size = info.Size()
		modTime = info.ModTime()
		if !modTime.IsZero() {
			modNano = modTime.UnixNano()
		}
	}
	setAssetCacheHeaders(w, r, formatAssetETag(version, themeID, name, size, modNano))
	dst := w
	if _, hasRF := w.(io.ReaderFrom); !hasRF {
		dst = pooledCopyWriter{ResponseWriter: w}
	}
	if rs, ok := f.(io.ReadSeeker); ok {
		http.ServeContent(dst, r, path.Base(name), modTime, rs)
		return
	}
	data, err := io.ReadAll(f)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(dst, r, path.Base(name), modTime, bytes.NewReader(data))
}

func contentTypeForName(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".webm":
		return "video/webm"
	case ".mov":
		return "video/quicktime"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".svg":
		return "image/svg+xml"
	case ".wav":
		return "audio/wav"
	case ".mp3":
		return "audio/mpeg"
	case ".ogg":
		return "audio/ogg"
	default:
		if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
			return ct
		}
		return "application/octet-stream"
	}
}

// Watch watches external theme directories (exeThemesDir and userThemesDir) using
// mygo.WatchFiles with debouncing, reloads themes on changes, and invokes onChange.
// Blocks until ctx is cancelled.
func (m *Manager) Watch(ctx context.Context, onChange func(version int64)) error {
	dirs := m.watchableDirs()
	if len(dirs) == 0 {
		<-ctx.Done()
		return ctx.Err()
	}

	trigger := make(chan struct{}, 1)
	var wg sync.WaitGroup
	var started int
	var firstErr error

	for _, dir := range dirs {
		w, err := mygo.WatchFiles(ctx, dir, mygo.FileWatchOptions{
			Recursive: true,
			Debounce:  200 * time.Millisecond,
			MaxDelay:  500 * time.Millisecond,
		})
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		started++
		wg.Add(1)
		go func(watcher *mygo.FileWatcher) {
			defer wg.Done()
			defer watcher.Close()
			for {
				events, err := watcher.Next(ctx)
				if err != nil {
					return
				}
				if len(events) > 0 {
					select {
					case trigger <- struct{}{}:
					default:
					}
				}
			}
		}(w)
	}

	if started == 0 {
		if firstErr != nil {
			return fmt.Errorf("theme: watch external dirs: %w", firstErr)
		}
		<-ctx.Done()
		return ctx.Err()
	}

	const debounceWindow = 250 * time.Millisecond
	var timer *time.Timer
	var timerCh <-chan time.Time

	for {
		select {
		case <-ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			wg.Wait()
			return ctx.Err()
		case <-trigger:
			if timer == nil {
				timer = time.NewTimer(debounceWindow)
				timerCh = timer.C
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(debounceWindow)
			}
		case <-timerCh:
			timer = nil
			timerCh = nil
			v := m.Reload()
			if onChange != nil {
				onChange(v)
			}
		}
	}
}

func (m *Manager) watchableDirs() []string {
	seen := make(map[string]bool)
	var dirs []string
	for _, d := range []string{m.exeThemesDir, m.userThemesDir} {
		if d == "" {
			continue
		}
		if err := os.MkdirAll(d, 0o755); err != nil {
			continue
		}
		abs, err := filepath.Abs(d)
		if err != nil {
			continue
		}
		key := strings.ToLower(abs)
		if seen[key] {
			continue
		}
		seen[key] = true
		dirs = append(dirs, abs)
	}
	return dirs
}

func (m *Manager) loadBuiltinThemes() (*loadedTheme, map[string]*loadedTheme) {
	fallback := hardcodedDefaultTheme()
	merged := map[string]*loadedTheme{}

	// 1. Multi-theme BuiltinThemesFS (e.g. pink-maid/, pink-casual/).
	if m.builtinThemesFS != nil {
		// Load pink-maid first as base if present.
		base := fallback
		if sub, err := fs.Sub(m.builtinThemesFS, DefaultThemeID); err == nil && fsFileExists(sub, "theme.json") {
			base = loadSingleTheme(DefaultThemeID, sub, "embedded", fallback)
		}
		merged[base.manifest.ID] = base

		if entries, err := fs.ReadDir(m.builtinThemesFS, "."); err == nil {
			for _, entry := range entries {
				if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
					continue
				}
				name := entry.Name()
				if name == DefaultThemeID {
					continue
				}
				if sub, err := fs.Sub(m.builtinThemesFS, name); err == nil {
					th := loadSingleTheme(name, sub, "embedded", base)
					merged[th.manifest.ID] = th
				}
			}
		}
		return base, merged
	}

	// 2. Single-theme EmbeddedFS (backwards compatibility).
	base := fallback
	if m.embeddedFS != nil {
		fsys := m.embeddedFS
		if !fsFileExists(fsys, "theme.json") {
			if sub, err := fs.Sub(fsys, DefaultThemeID); err == nil && fsFileExists(sub, "theme.json") {
				fsys = sub
			} else if sub, err := fs.Sub(fsys, "default_theme"); err == nil && fsFileExists(sub, "theme.json") {
				fsys = sub
			}
		}
		base = loadSingleTheme(DefaultThemeID, fsys, "embedded", fallback)
	}
	merged[base.manifest.ID] = base
	return base, merged
}

func loadDirThemes(rootDir, source string, base *loadedTheme, out map[string]*loadedTheme) {
	entries, err := os.ReadDir(rootDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		dirPath := filepath.Join(rootDir, name)
		fsys := os.DirFS(dirPath)
		th := loadSingleTheme(name, fsys, source, base)
		out[th.manifest.ID] = th
	}
}

func loadSingleTheme(dirID string, fsys fs.FS, source string, base *loadedTheme) *loadedTheme {
	var raw rawManifest
	manifestOK := false
	if data, ok := readFSFile(fsys, "theme.json"); ok {
		if err := json.Unmarshal(data, &raw); err == nil {
			manifestOK = true
		}
	}

	manifest := mergeManifest(dirID, raw, manifestOK, fsys, base)

	var rawDialogues Dialogues
	if data, ok := readFSFile(fsys, "dialogues.json"); ok {
		_ = json.Unmarshal(data, &rawDialogues)
	}
	dialogues := mergeDialogues(rawDialogues, base)

	return &loadedTheme{
		manifest:        manifest,
		dialogues:       dialogues,
		base:            base,
		hasRawDialogues: len(rawDialogues) > 0,
		fsys:            fsys,
		source:          source,
	}
}

func applyPtr[T any](dst, src *T) {
	if src != nil {
		*dst = *src
	}
}

func applyTrimmed(dst *string, src string) {
	if s := strings.TrimSpace(src); s != "" {
		*dst = s
	}
}

func applyNonEmpty(dst *string, src string) {
	if src != "" {
		*dst = src
	}
}

func stripInheritedTransitions(m *Manifest) {
	for k, st := range m.States {
		st.Transitions = nil
		m.States[k] = st
	}
}

func mergeManifest(dirID string, raw rawManifest, parsed bool, fsys fs.FS, base *loadedTheme) Manifest {
	res := cloneManifest(base.manifest)
	if !parsed {
		res.ID = dirID
		if dirID != base.manifest.ID {
			res.Name = dirID
			res.HiddenDialogues = nil
			stripInheritedTransitions(&res)
		}
		return res
	}

	res.ID = dirID
	applyTrimmed(&res.ID, raw.ID)
	// Do not inherit transition clips or localized metadata from the base theme when loading a different theme.
	if res.ID != base.manifest.ID {
		res.Name = res.ID
		res.NameI18n = nil
		res.AuthorI18n = nil
		res.DescriptionI18n = nil
		res.HiddenDialogues = nil
		stripInheritedTransitions(&res)
	}
	applyTrimmed(&res.Name, raw.Name)
	if len(raw.NameI18n) > 0 {
		res.NameI18n = cloneStringMap(raw.NameI18n)
	}
	applyTrimmed(&res.Author, raw.Author)
	if len(raw.AuthorI18n) > 0 {
		res.AuthorI18n = cloneStringMap(raw.AuthorI18n)
	}
	applyTrimmed(&res.Version, raw.Version)
	applyTrimmed(&res.Description, raw.Description)
	if len(raw.DescriptionI18n) > 0 {
		res.DescriptionI18n = cloneStringMap(raw.DescriptionI18n)
	}
	applyPtr(&res.VfxEnabled, raw.VfxEnabled)
	if raw.DefaultScale > 0 {
		res.DefaultScale = raw.DefaultScale
	}
	if raw.Canvas != nil {
		cp := *raw.Canvas
		res.Canvas = &cp
		if ax, ay, ok := parseAnchorPercent(raw.Canvas.Anchor); ok {
			res.Anchor = Anchor{X: ax, Y: ay}
		}
	}
	if raw.Anchor.X > 0 || raw.Anchor.Y > 0 {
		res.Anchor = raw.Anchor
	}
	applyTrimmed(&res.Fallback, raw.Fallback)
	if raw.Icons != nil {
		cp := *raw.Icons
		res.Icons = &cp
	}

	// Merge colors field by field; sync bubble <-> bubbleBg and text <-> bubbleText.
	applyNonEmpty(&res.Colors.Primary, raw.Colors.Primary)
	applyNonEmpty(&res.Colors.PrimaryLight, raw.Colors.PrimaryLight)
	applyNonEmpty(&res.Colors.Secondary, raw.Colors.Secondary)
	applyNonEmpty(&res.Colors.Accent, raw.Colors.Accent)
	applyNonEmpty(&res.Colors.BubbleBorder, raw.Colors.BubbleBorder)
	if bubbleColor := firstNonEmpty(raw.Colors.Bubble, raw.Colors.BubbleBg); bubbleColor != "" {
		res.Colors.Bubble = bubbleColor
		res.Colors.BubbleBg = bubbleColor
	}
	if textColor := firstNonEmpty(raw.Colors.Text, raw.Colors.BubbleText); textColor != "" {
		res.Colors.Text = textColor
		res.Colors.BubbleText = textColor
	}

	// Merge states: validate referenced image/static exists in fsys (allowing .webp/.webm -> .png fallback).
	for stateName, sc := range raw.States {
		merged := res.States[stateName]
		if sc.Static != "" {
			if staticPath := normalizeAssetPath(sc.Static); fsFileExists(fsys, staticPath) {
				merged.Static = staticPath
			}
		}
		if sc.Image != "" {
			if imgPath, ok := resolveFSAsset(fsys, normalizeAssetPath(sc.Image)); ok {
				merged.Image = imgPath
			} else if merged.Static != "" && fsFileExists(fsys, merged.Static) {
				merged.Image = merged.Static
			}
		}
		applyNonEmpty(&merged.MotionMode, sc.MotionMode)
		if sc.Loop != nil {
			v := *sc.Loop
			merged.Loop = &v
		}
		if len(sc.VariantIntervalSec) > 0 {
			merged.VariantIntervalSec = slices.Clone(sc.VariantIntervalSec)
		}
		if len(sc.Variants) > 0 {
			var valid []VariantConfig
			for _, vc := range sc.Variants {
				if vc.Image == "" {
					continue
				}
				vPath, ok := resolveFSAsset(fsys, normalizeAssetPath(vc.Image))
				if !ok {
					continue
				}
				vc.Image = vPath
				if vc, ok = sanitizeVariantConfig(vc); ok {
					valid = append(valid, vc)
				}
			}
			merged.Variants = valid
		}
		merged.Transitions = nil
		if sc.Transitions != nil {
			tc := TransitionsConfig{EnterMs: sc.Transitions.EnterMs, ExitMs: sc.Transitions.ExitMs}
			if sc.Transitions.Enter != "" {
				if p, ok := resolveTransitionAssetForOS(fsys, normalizeAssetPath(sc.Transitions.Enter), runtime.GOOS); ok {
					tc.Enter = p
				}
			}
			if sc.Transitions.Exit != "" {
				if p, ok := resolveTransitionAssetForOS(fsys, normalizeAssetPath(sc.Transitions.Exit), runtime.GOOS); ok {
					tc.Exit = p
				}
			}
			if tc.Enter != "" || tc.Exit != "" {
				merged.Transitions = &tc
			}
		}
		applyPtr(&merged.FloatAmp, sc.FloatAmp)
		applyPtr(&merged.FloatSpeed, sc.FloatSpeed)
		applyPtr(&merged.TiltDeg, sc.TiltDeg)
		applyPtr(&merged.Breathe, sc.Breathe)
		applyPtr(&merged.Badge, sc.Badge)
		applyPtr(&merged.Filter, sc.Filter)
		res.States[stateName] = merged
	}

	if len(raw.HiddenDialogues) > 0 {
		res.HiddenDialogues = sanitizeHiddenDialogues(raw.HiddenDialogues)
	}

	// Ensure every canonical state exists.
	for _, st := range CanonicalStates {
		if _, ok := res.States[st]; !ok {
			if baseSC, ok := base.manifest.States[st]; ok {
				if res.ID != base.manifest.ID {
					baseSC.Transitions = nil
				} else if baseSC.Transitions != nil {
					tc := *baseSC.Transitions
					baseSC.Transitions = &tc
				}
				res.States[st] = baseSC
			}
		}
	}

	return res
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// parseAnchorPercent parses CSS-like anchor strings such as "50% 92%" into (0.5, 0.92).
func parseAnchorPercent(s string) (float64, float64, bool) {
	fields := strings.Fields(strings.TrimSpace(s))
	if len(fields) != 2 {
		return 0, 0, false
	}
	parseOne := func(tok string) (float64, bool) {
		tok = strings.TrimSpace(tok)
		if strings.HasSuffix(tok, "%") {
			v, err := strconv.ParseFloat(strings.TrimSuffix(tok, "%"), 64)
			if err != nil {
				return 0, false
			}
			return v / 100.0, true
		}
		v, err := strconv.ParseFloat(tok, 64)
		if err != nil {
			return 0, false
		}
		return v, true
	}
	x, ok1 := parseOne(fields[0])
	y, ok2 := parseOne(fields[1])
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	return x, y, true
}

func mergeDialogues(raw Dialogues, base *loadedTheme) Dialogues {
	var baseDlg Dialogues
	if base != nil {
		baseDlg = base.dialogues
	}
	return mergeDialoguesFromBase(raw, baseDlg, nil)
}

func mergeDialoguesFromBase(raw, baseDlg, fallbackDlg Dialogues) Dialogues {
	// Normalize raw keys with v0.1/v0.2 bidirectional aliases.
	normalized := make(Dialogues)
	for k, v := range raw {
		canon := canonicalDialogueTrigger(k)
		for _, l := range v {
			if trimmed := strings.TrimSpace(l); trimmed != "" {
				normalized[canon] = append(normalized[canon], trimmed)
			}
		}
	}

	out := make(Dialogues, len(CanonicalDialogueTriggers))
	for _, trig := range CanonicalDialogueTriggers {
		lines := normalized[trig]
		if len(lines) == 0 && trig == "longBreak" {
			lines = normalized["breakStart"]
		}
		if len(lines) == 0 && baseDlg != nil {
			lines = slices.Clone(baseDlg[trig])
		}
		if len(lines) == 0 && fallbackDlg != nil {
			lines = slices.Clone(fallbackDlg[trig])
		}
		if len(lines) > 0 {
			out[trig] = lines
		}
	}
	// Preserve any extra custom trigger groups too.
	for k, v := range normalized {
		if _, exists := out[k]; exists {
			continue
		}
		if len(v) > 0 {
			out[k] = v
		}
	}
	return out
}

func cloneStringMap(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			dst[k] = trimmed
		}
	}
	if len(dst) == 0 {
		return nil
	}
	return dst
}

func normalizeAssetPath(p string) string {
	p = strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(p, "\\", "/")), "/")
	if !strings.HasPrefix(p, "assets/") {
		return path.Join("assets", p)
	}
	return p
}

func readFSFile(fsys fs.FS, name string) ([]byte, bool) {
	if fsys == nil || name == "" {
		return nil, false
	}
	name = strings.TrimPrefix(path.Clean("/"+name), "/")
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, false
	}
	return data, true
}

func fsFileExists(fsys fs.FS, name string) bool {
	if fsys == nil || name == "" {
		return false
	}
	name = strings.TrimPrefix(path.Clean("/"+name), "/")
	info, err := fs.Stat(fsys, name)
	return err == nil && !info.IsDir()
}

func cloneManifest(m Manifest) Manifest {
	cp := m
	cp.NameI18n = cloneStringMap(m.NameI18n)
	cp.AuthorI18n = cloneStringMap(m.AuthorI18n)
	cp.DescriptionI18n = cloneStringMap(m.DescriptionI18n)
	if m.Canvas != nil {
		c := *m.Canvas
		cp.Canvas = &c
	}
	if m.Icons != nil {
		ic := *m.Icons
		cp.Icons = &ic
	}
	cp.States = make(map[string]StateConfig, len(m.States))
	for k, v := range m.States {
		if v.Loop != nil {
			lv := *v.Loop
			v.Loop = &lv
		}
		if len(v.VariantIntervalSec) > 0 {
			v.VariantIntervalSec = slices.Clone(v.VariantIntervalSec)
		}
		if len(v.Variants) > 0 {
			v.Variants = slices.Clone(v.Variants)
		}
		if v.Transitions != nil {
			tc := *v.Transitions
			v.Transitions = &tc
		}
		cp.States[k] = v
	}
	cp.HiddenDialogues = cloneHiddenDialogues(m.HiddenDialogues)
	return cp
}

func hardcodedDefaultTheme() *loadedTheme {
	states := make(map[string]StateConfig, len(CanonicalStates))
	for _, st := range CanonicalStates {
		states[st] = StateConfig{
			Image:      "assets/" + st + ".png",
			Static:     "assets/" + st + ".png",
			FloatAmp:   3,
			FloatSpeed: 3.5,
			TiltDeg:    1.5,
			Breathe:    0.02,
		}
	}
	dialogues := Dialogues{
		"focusStart": {"主人，这一轮专注我陪你一起。"},
		"focusHalf":  {"已经过半啦，节奏很稳呢。"},
		"focusEnd":   {"快到终点啦，再坚持一下下。"},
		"breakStart": {"时间到啦，起来活动活动，我给你倒茶。"},
		"longBreak":  {"长休息时间到，好好放松，我陪你发会儿呆。"},
		"breakEnd":   {"休息结束啦，随时准备好就可以继续。"},
		"complete":   {"完成一轮！主人今天超棒的。"},
		"paused":     {"先暂停一下，忙完手头的事我再等你回来。"},
		"poke":       {"欸？！主人快专心啦。"},
		"distracted": {"抓到啦！主人是不是偷偷去摸鱼了？"},
		"wellness": {
			"休息时间到啦~ 试试 20-20-20 护眼法，眺望远处 20 秒吧。",
			"辛苦啦，起来接杯温水慢慢喝几口吧。",
			"轻轻转动一下肩颈，把紧绷的肩膀放松下来哦。",
			"离开座位站起来伸个懒腰，让大脑透透气吧~",
		},
	}
	dialoguesByLocale := map[string]Dialogues{
		i18n.ZhCN: dialogues,
		i18n.En: {
			"focusStart": {"Master, I'll stay right here with you for this focus round."},
			"focusHalf":  {"Halfway there! Your pace is super steady."},
			"focusEnd":   {"Almost at the finish line—just a little more!"},
			"breakStart": {"Time's up! Stretch a bit while I pour you some tea."},
			"longBreak":  {"Long break time! Relax and daydream with me for a while."},
			"breakEnd":   {"Break's over. Ready to continue whenever you are."},
			"complete":   {"Round complete! You did amazing today, Master."},
			"paused":     {"Paused for now. Take care of what you need—I'll wait here."},
			"poke":       {"Ehh?! Master, please stay focused~"},
			"distracted": {"Caught you! Master, were you sneaking a peek elsewhere?"},
			"wellness": {
				"Break time~ Try the 20-20-20 rule and look into the distance for 20 seconds.",
				"Great work! Stand up and sip some warm water slowly.",
				"Gently roll your shoulders and neck to release the tension.",
				"Step away from your chair, stretch wide, and let your mind breathe~",
			},
		},
	}
	return &loadedTheme{
		manifest: Manifest{
			ID:   DefaultThemeID,
			Name: "Pink Maid（章鱼女仆）",
			NameI18n: map[string]string{
				i18n.En:   "Pink Maid",
				i18n.ZhCN: "Pink Maid（章鱼女仆）",
				i18n.ZhTW: "Pink Maid（章魚女僕）",
				i18n.Ja:   "Pink Maid（タコメイド）",
				i18n.Ko:   "Pink Maid (문어 메이드)",
			},
			Author:     "Maidoro",
			Version:    "0.2.0",
			VfxEnabled: true,
			Colors: Colors{
				Primary:      "#F27B9B",
				PrimaryLight: "#F6A6BC",
				Secondary:    "#263056",
				Accent:       "#49C6C6",
				Bubble:       "#FFFFFF",
				BubbleBg:     "#FFFFFF",
				BubbleBorder: "#F6A6BC",
				Text:         "#33304A",
				BubbleText:   "#33304A",
			},
			DefaultScale: 1.0,
			Anchor:       Anchor{X: 0.5, Y: 0.92},
			Fallback:     "idle",
			States:       states,
		},
		dialogues:         dialogues,
		dialoguesByLocale: dialoguesByLocale,
		source:            "builtin",
	}
}
