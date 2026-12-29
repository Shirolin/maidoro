package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"maidoro/internal/assets"
	"maidoro/internal/automation"
	"maidoro/internal/events"
	"maidoro/internal/guard"
	"maidoro/internal/i18n"
	"maidoro/internal/media"
	"maidoro/internal/plugin"
	"maidoro/internal/store"
	"maidoro/internal/theme"
	"maidoro/internal/timer"
)

const maxCustomAudioBytes int64 = 50 << 20 // 50 MiB

// stateUpdateEvent is the typed MyGo event pushed to all windows as "state:update".
var stateUpdateEvent = mygo.NewEvent[AppStatePayload]("state:update")

// timerTickEvent is the lightweight per-second timer snapshot event pushed as "timer:tick".
var timerTickEvent = mygo.NewEvent[timer.Snapshot]("timer:tick")

// motionCommandEvent and motionReportEvent bridge Settings motion debug panel and the live Pet window.
var motionCommandEvent = mygo.NewEvent[json.RawMessage]("motion:command")
var motionReportEvent = mygo.NewEvent[json.RawMessage]("motion:report")

// settingsNavigateEvent asks an already-open Settings window to focus a specific target section/card.
var settingsNavigateEvent = mygo.NewEvent[string]("settings:navigate")

// SettingsPatch mirrors frontend SettingsPatch (all fields optional pointers).
type SettingsPatch struct {
	FocusMinutes          *int                      `json:"focusMinutes,omitempty"`
	ShortBreakMinutes     *int                      `json:"shortBreakMinutes,omitempty"`
	LongBreakMinutes      *int                      `json:"longBreakMinutes,omitempty"`
	RoundsBeforeLongBreak *int                      `json:"roundsBeforeLongBreak,omitempty"`
	AutoStartBreak        *bool                     `json:"autoStartBreak,omitempty"`
	AutoStartFocus        *bool                     `json:"autoStartFocus,omitempty"`
	SoundEnabled          *bool                     `json:"soundEnabled,omitempty"`
	SoundVolume           *float64                  `json:"soundVolume,omitempty"`
	ActiveTheme           *string                   `json:"activeTheme,omitempty"`
	OpenAtLogin           *bool                     `json:"openAtLogin,omitempty"`
	HotkeyToggle          *string                   `json:"hotkeyToggle,omitempty"`
	HotkeyVisibility      *string                   `json:"hotkeyVisibility,omitempty"`
	HotkeyClickThrough    *string                   `json:"hotkeyClickThrough,omitempty"`
	TimerMode             *string                   `json:"timerMode,omitempty"`
	Tags                  *[]string                 `json:"tags,omitempty"`
	ActiveTag             *string                   `json:"activeTag,omitempty"`
	ActiveNote            *string                   `json:"activeNote,omitempty"`
	Appearance            *string                   `json:"appearance,omitempty"`
	Ambient               *store.AmbientSettings    `json:"ambient,omitempty"`
	FocusGuard            *store.FocusGuardSettings `json:"focusGuard,omitempty"`
	AutoHide              *store.AutoHideSettings   `json:"autoHide,omitempty"`
	DailyGoalMinutes      *int                      `json:"dailyGoalMinutes,omitempty"`
	WellnessReminders     *bool                     `json:"wellnessReminders,omitempty"`
	OvertimeEnabled       *bool                     `json:"overtimeEnabled,omitempty"`
	BreakGuide            *store.BreakGuideSettings `json:"breakGuide,omitempty"`
	AutoPause             *store.AutoPauseSettings  `json:"autoPause,omitempty"`
	WheelScaleMode        *string                   `json:"wheelScaleMode,omitempty"`
	PetOpacity            *float64                  `json:"petOpacity,omitempty"`
	Language              *string                   `json:"language,omitempty"`
	SoundFadeIn           *bool                     `json:"soundFadeIn,omitempty"`
	SoundFadeInSec        *float64                  `json:"soundFadeInSec,omitempty"`
	Profiles              *[]store.FocusProfile     `json:"profiles,omitempty"`
	ActiveProfileID       *string                   `json:"activeProfileId,omitempty"`
	NoteSync              *store.NoteSyncSettings   `json:"noteSync,omitempty"`
	Automation            *store.AutomationSettings `json:"automation,omitempty"`
	MediaSync             *store.MediaSyncSettings  `json:"mediaSync,omitempty"`
}

// InputRect represents an interactive bounding box in window DIPs.
type InputRect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// DialogueEvent is pushed inside state:update when the pet speaks.
type DialogueEvent struct {
	ID        string `json:"id"`
	Trigger   string `json:"trigger"`
	Text      string `json:"text"`
	Timestamp int64  `json:"timestamp,omitempty"`
}

// SoundEvent is pushed inside state:update when a chime should play.
type SoundEvent struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Timestamp int64  `json:"timestamp,omitempty"`
}

// ExportCSVResult is returned by ExportCSV.
type ExportCSVResult struct {
	Ok       bool   `json:"ok"`
	Path     string `json:"path,omitempty"`
	Message  string `json:"message,omitempty"`
	Canceled bool   `json:"canceled,omitempty"`
}

// BackupResult is returned by ExportBackupJSON and ImportBackupJSON.
type BackupResult struct {
	Ok       bool   `json:"ok"`
	Path     string `json:"path,omitempty"`
	Count    int    `json:"count,omitempty"`
	Added    int    `json:"added,omitempty"`
	Message  string `json:"message,omitempty"`
	Canceled bool   `json:"canceled,omitempty"`
}

// ImportThemeResult is returned by ImportThemeZip.
type ImportThemeResult struct {
	OK          bool     `json:"ok"`
	Imported    []string `json:"imported,omitempty"`
	ActiveTheme string   `json:"activeTheme,omitempty"`
	Message     string   `json:"message,omitempty"`
	Canceled    bool     `json:"canceled,omitempty"`
}

// CustomAudioResult is returned by SelectCustomAmbientAudio.
type CustomAudioResult struct {
	OK       bool   `json:"ok"`
	Path     string `json:"path,omitempty"`
	Name     string `json:"name,omitempty"`
	Message  string `json:"message,omitempty"`
	Canceled bool   `json:"canceled,omitempty"`
}

// AppStatePayload is the unified state object for GetBootstrap and state:update.
type AppStatePayload struct {
	Timer              timer.Snapshot     `json:"timer"`
	Settings           store.Settings     `json:"settings"`
	WindowState        store.WindowState  `json:"windowState"`
	ActiveTheme        theme.Manifest     `json:"activeTheme"`
	Themes             []theme.Summary    `json:"themes"`
	Stats              store.StatsSummary `json:"stats"`
	Dialogue           *DialogueEvent     `json:"dialogue,omitempty"`
	Sound              *SoundEvent        `json:"sound,omitempty"`
	ThemeVersion       int64              `json:"themeVersion"`
	EffectiveDark      bool               `json:"effectiveDark"`
	EffectiveLanguage  string             `json:"effectiveLanguage"`
	GuardSnoozed       bool               `json:"guardSnoozed"`
	PetVisible         bool               `json:"petVisible"`
	AutoHideActive     bool               `json:"autoHideActive"`
	AutoMuteActive     bool               `json:"autoMuteActive"`
	AutoHideReason     string             `json:"autoHideReason,omitempty"`
	Tasks              store.TaskQueue    `json:"tasks"`
	BreakGuide         *BreakGuideState   `json:"breakGuide,omitempty"`
	CustomAudioMissing bool               `json:"customAudioMissing,omitempty"`
	Platform           string             `json:"platform"`
	MediaBaseURL       string             `json:"mediaBaseUrl,omitempty"`
}

// Controller orchestrates Maidoro's windows, tray, timer, store, theme manager, and lifecycle.
type Controller struct {
	store          *store.Store
	themeMgr       *theme.Manager
	engine         *timer.Engine
	guardEval      *guard.Evaluator
	windowProvider guard.WindowProvider
	userThemesDir  string
	bus            *events.Bus
	webhook        *automation.Dispatcher
	localAPI       *automation.Server
	mediaServer    *mediaLoopbackServer
	media          *media.Coordinator
	plugins        *plugin.Manager

	mu                   sync.Mutex
	settings             store.Settings
	windowState          store.WindowState
	vis                  VisibilityState
	lastInputRegions     []InputRect
	applyInputRegionsFn  func(*mygo.Window, []InputRect)
	lastBondLevel        int
	pendingLevelUp       *store.BondSummary
	lastGoalAchievedDate string
	pendingGoalReached   bool
	pendingAchievements  []store.Achievement

	petWin                *mygo.Window
	settingsWin           *mygo.Window
	noteFlyout            *mygo.Window
	taskFlyout            *mygo.Window
	breakGuideWin         *mygo.Window
	emitTimerTickFn       func(win *mygo.Window, snap timer.Snapshot) error
	breakGuide            BreakGuideState
	breakGuideGen         uint64
	breakGuideSnoozeTimer *time.Timer

	tray             *mygo.Tray
	trayToggleItem   *mygo.MenuItem
	traySkipItem     *mygo.MenuItem
	trayVisibleItem  *mygo.MenuItem
	trayResetPosItem *mygo.MenuItem
	trayClickItem    *mygo.MenuItem
	traySettingsItem *mygo.MenuItem
	trayQuitItem     *mygo.MenuItem
	lastTrayIconKey  string
	lastTrayTip      string
	lastTrayMenuSig  string

	ctx           context.Context
	cancel        context.CancelFunc
	cleanups      []func()
	idleTimeFn    func() time.Duration
	lockStateFn   func() bool
	sessionLocked atomic.Bool

	savePosMu    sync.Mutex
	savePosTimer *time.Timer

	noteSyncMu      sync.Mutex
	noteSyncPending bool
	noteSyncRunning bool
	noteSyncTime    time.Time
	noteSyncDone    chan struct{}

	isDarkFn         func() bool
	effectiveDark    atomic.Bool
	lastBroadcastDay atomic.Int32

	eventSeq atomic.Uint64
}

// NewController initializes the store, theme manager, and timer engine (before App.Run).
func NewController() (*Controller, error) {
	st, err := store.NewDefault()
	if err != nil {
		return nil, err
	}
	cfg, err := st.LoadSettings()
	if err != nil {
		log.Printf("maidoro: load settings fallback: %v", err)
		cfg = store.DefaultSettings()
	}
	ws, err := st.LoadWindowState()
	if err != nil {
		log.Printf("maidoro: load window state fallback: %v", err)
		ws = store.DefaultWindowState()
	}

	exeThemesDir := ""
	if exePath, err := os.Executable(); err == nil {
		exeThemesDir = filepath.Join(filepath.Dir(exePath), "themes")
	}
	userThemesDir := filepath.Join(st.Dir(), "themes")
	_ = os.MkdirAll(userThemesDir, 0o755)

	themeMgr := theme.NewManager(theme.Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
		EmbeddedFS:      assets.DefaultThemeFS,
		ExeThemesDir:    exeThemesDir,
		UserThemesDir:   userThemesDir,
	})

	mygo.Theme.SetSource(themeSourceForAppearance(cfg.Appearance))

	now := time.Now()
	if err := st.SyncAchievementsOnStartup(now); err != nil {
		log.Printf("maidoro: sync achievements fallback: %v", err)
	}
	initialBond, _ := st.BondSummary(now)
	if initialBond.Level < 1 {
		initialBond.Level = 1
	}
	initialGoalDate := ""
	if todaySum, err := st.TodaySummary(now); err == nil && cfg.DailyGoalMinutes > 0 && todaySum.FocusSeconds >= cfg.DailyGoalMinutes*60 {
		initialGoalDate = todaySum.Date
	}

	c := &Controller{
		store:                st,
		themeMgr:             themeMgr,
		guardEval:            guard.NewEvaluator(),
		windowProvider:       guard.NewPlatformProvider(),
		userThemesDir:        userThemesDir,
		settings:             cfg,
		windowState:          ws,
		lastBondLevel:        initialBond.Level,
		lastGoalAchievedDate: initialGoalDate,
		bus:                  events.NewBus(),
	}

	c.engine = timer.New(timer.Options{
		Settings: cfg,
		OnRecord: c.onRecord,
		OnEvent:  c.onTimerEvent,
	})

	return c, nil
}

// ThemeManager returns the underlying theme manager for protocol registration before App.Run.
func (c *Controller) ThemeManager() *theme.Manager {
	return c.themeMgr
}

// RPC returns the slim IPC adapter bound to MyGo as "App".
func (c *Controller) RPC() *AppRPC {
	return &AppRPC{c: c}
}

func (c *Controller) addCleanup(fn func()) {
	if fn == nil {
		return
	}
	c.mu.Lock()
	c.cleanups = append(c.cleanups, fn)
	c.mu.Unlock()
}

// Start runs inside mygo.App.WhenReady on the main thread.
func (c *Controller) Start() {
	c.ctx, c.cancel = context.WithCancel(context.Background())

	c.addCleanup(mygo.Power.KeepRunning("Maidoro Pomodoro Timer"))
	mygo.Power.OnSuspend(c.handleSuspend)
	mygo.Power.OnResume(func() {
		c.engine.HandleResume(time.Now())
	})
	c.idleTimeFn = mygo.Power.IdleTime
	c.lockStateFn = guard.SessionLocked
	c.addCleanup(mygo.Power.OnLockScreen(c.handleLockScreen))
	c.addCleanup(mygo.Power.OnUnlockScreen(c.handleUnlockScreen))

	c.createPetWindow()
	c.createTray()
	c.registerHotkeys()
	if ms, err := startMediaLoopbackServer(c.themeMgr.Handler(), c.CustomAudioHandler()); err != nil {
		log.Printf("maidoro: start media loopback server failed: %v", err)
	} else {
		c.mu.Lock()
		c.mediaServer = ms
		c.mu.Unlock()
	}

	c.refreshEffectiveDark()
	c.addCleanup(mygo.Theme.OnUpdated(func() {
		c.refreshEffectiveDark()
		c.broadcast(nil, nil)
	}))

	// Keep Windows registry Run entry strictly in sync with settings.json.
	c.mu.Lock()
	openAtLogin := c.settings.OpenAtLogin
	c.mu.Unlock()
	if mygo.App.OpenAtLogin() != openAtLogin {
		if err := mygo.App.SetOpenAtLogin(openAtLogin); err != nil {
			log.Printf("maidoro: sync open-at-login(%v): %v", openAtLogin, err)
		}
	}

	c.startIntegrations()

	go c.engine.Run(c.ctx, 250*time.Millisecond)
	go c.runFocusGuardLoop(c.ctx)
	go func() {
		if err := c.themeMgr.Watch(c.ctx, func(version int64) {
			c.refreshTray(c.engine.Snapshot())
			c.broadcast(nil, nil)
		}); err != nil && c.ctx.Err() == nil {
			log.Printf("maidoro: theme watch stopped: %v", err)
		}
	}()
}

// Shutdown cleans up background goroutines, shortcuts, tray, and pending writes.
func (c *Controller) Shutdown() {
	started := c.cancel != nil
	if c.cancel != nil {
		c.cancel()
	}
	c.stopIntegrations()
	if c.bus != nil {
		c.bus.Close()
		c.bus = nil
	}
	c.flushWindowStateSave()
	c.flushDailyNoteSync()
	if c.store != nil {
		if err := c.store.Flush(); err != nil {
			log.Printf("maidoro: flush store failed: %v", err)
		}
	}
	if started {
		mygo.GlobalShortcut.UnregisterAll()
	}
	c.stopBreakGuideSnoozeTimer()
	c.mu.Lock()
	cleanups := c.cleanups
	c.cleanups = nil
	tray := c.tray
	c.tray = nil
	ms := c.mediaServer
	c.mediaServer = nil
	c.trayToggleItem = nil
	c.traySkipItem = nil
	c.trayVisibleItem = nil
	c.trayResetPosItem = nil
	c.trayClickItem = nil
	c.traySettingsItem = nil
	c.trayQuitItem = nil
	c.mu.Unlock()
	if ms != nil {
		ms.Close()
	}
	for _, fn := range cleanups {
		fn()
	}
	if tray != nil {
		tray.Destroy()
	}
}

// OnSecondInstance brings the pet window back into view when launched again,
// honoring recovery flags (--settings, --disable-click-through) and helping
// desktop environments without a system tray (such as vanilla GNOME) escape
// click-through or hidden states.
func (c *Controller) OnSecondInstance(args []string) {
	openSettings := false
	disableClickThrough := false
	for _, arg := range args {
		switch strings.TrimSpace(arg) {
		case "--settings":
			openSettings = true
		case "--disable-click-through":
			disableClickThrough = true
		}
	}
	if disableClickThrough {
		c.DisableClickThroughAndShow()
	} else {
		c.showPetWindow()
		c.mu.Lock()
		stuckWithoutTray := c.tray == nil && c.windowState.ClickThrough
		c.mu.Unlock()
		if stuckWithoutTray {
			openSettings = true
		}
	}
	if openSettings {
		c.openSettings()
	}
}

// DisableClickThroughAndShow turns off click-through and ensures the pet window is visible.
func (c *Controller) DisableClickThroughAndShow() {
	c.mu.Lock()
	changed := c.windowState.ClickThrough
	c.windowState.ClickThrough = false
	ws := c.windowState
	win := c.petWin
	c.vis.SetUserHidden(false)
	c.mu.Unlock()
	if win != nil && !win.IsDestroyed() {
		win.SetIgnoreMouseEvents(false)
		win.Show()
	}
	c.reapplyPetInputRegions()
	if changed {
		_ = c.store.SaveWindowState(ws)
	}
	c.refreshTray(c.engine.Snapshot())
	c.broadcast(nil, nil)
}

// SmokeProbePayload is written when --smoke-probe is passed for CI and local Linux verification.
type SmokeProbePayload struct {
	Platform         string `json:"platform"`
	Arch             string `json:"arch"`
	Version          string `json:"version"`
	PetWidth         int    `json:"petWidth"`
	PetHeight        int    `json:"petHeight"`
	TrayCreated      bool   `json:"trayCreated"`
	MediaServerReady bool   `json:"mediaServerReady"`
	MediaHTTPStatus  int    `json:"mediaHttpStatus"`
}

// ScheduleSmokeProbe writes a JSON diagnostic probe once the pet window and media loopback server are up.
func (c *Controller) ScheduleSmokeProbe(outPath string) {
	go func() {
		// Give the WebView and window initialization a short window to settle.
		time.Sleep(1500 * time.Millisecond)
		mygo.RunOnMain(func() {
			c.mu.Lock()
			win := c.petWin
			trayOK := c.tray != nil
			ms := c.mediaServer
			c.mu.Unlock()

			payload := SmokeProbePayload{
				Platform:         runtime.GOOS,
				Arch:             runtime.GOARCH,
				Version:          effectiveAppVersion(),
				TrayCreated:      trayOK,
				MediaServerReady: ms != nil && ms.BaseURL() != "",
			}
			if win != nil && !win.IsDestroyed() {
				b := win.Bounds()
				payload.PetWidth = b.Width
				payload.PetHeight = b.Height
			}
			if ms != nil && ms.BaseURL() != "" {
				req, err := http.NewRequest(http.MethodGet, ms.BaseURL()+"/theme/pink-maid/assets/idle.png", nil)
				if err == nil {
					req.Header.Set("Range", "bytes=0-15")
					client := &http.Client{Timeout: 3 * time.Second}
					if resp, err := client.Do(req); err == nil {
						payload.MediaHTTPStatus = resp.StatusCode
						_ = resp.Body.Close()
					}
				}
			}
			if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err == nil {
				if data, err := json.MarshalIndent(payload, "", "  "); err == nil {
					_ = os.WriteFile(outPath, append(data, '\n'), 0o644)
				}
			}
		})
	}()
}

func (c *Controller) createPetWindow() {
	c.mu.Lock()
	ws := c.windowState
	c.mu.Unlock()

	winW, winH := DefaultPetWindowSize(ws.Scale, ws.MiniMode)
	displays := mygo.Screen.Displays()
	var x, y int
	if ws.HasPosition {
		x, y = ClampPositionToDisplays(ws.X, ws.Y, winW, winH, displays)
	} else {
		primary := mygo.Screen.PrimaryDisplay().WorkArea
		x, y = DefaultDockPosition(primary, winW, winH)
		c.mu.Lock()
		c.windowState.X = x
		c.windowState.Y = y
		c.windowState.HasPosition = true
		c.mu.Unlock()
		c.scheduleWindowStateSave()
	}

	win := mygo.NewWindow(mygo.WindowOptions{
		Title:             "Maidoro",
		URL:               "/#/pet",
		Width:             winW,
		Height:            winH,
		Position:          &mygo.Point{X: x, Y: y},
		Hidden:            true,
		Frameless:         true,
		Transparent:       true,
		AlwaysOnTop:       true,
		SkipTaskbar:       true,
		DisableFocus:      true,
		DisableShadow:     true,
		DisableResize:     true,
		IgnoreMouseEvents: ws.ClickThrough,
	})
	_ = win.SetIcon(assets.AppIcon)

	win.OnMove(func() {
		b := win.Bounds()
		c.mu.Lock()
		changed := !c.windowState.HasPosition || c.windowState.X != b.X || c.windowState.Y != b.Y
		if changed {
			c.windowState.X = b.X
			c.windowState.Y = b.Y
			c.windowState.HasPosition = true
		}
		c.mu.Unlock()
		if changed {
			c.scheduleWindowStateSave()
		}
	})

	win.OnReadyToShow(func() {
		c.mu.Lock()
		visible := c.vis.EffectiveVisible()
		activeTheme := c.settings.ActiveTheme
		bondLevel := c.lastBondLevel
		locale := i18n.Resolve(c.settings.Language)
		c.mu.Unlock()
		if visible {
			win.Show()
			c.reapplyPetInputRegions()
		}
		c.refreshTray(c.engine.Snapshot())
		c.broadcast(c.pickDialogue(activeTheme, "greeting", locale, bondLevel, time.Now()), nil)
	})

	win.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting {
			e.PreventDefault()
			win.Hide()
			c.mu.Lock()
			c.vis.SetUserHidden(true)
			nf := c.noteFlyout
			tf := c.taskFlyout
			c.mu.Unlock()
			hideIfAlive(nf)
			hideIfAlive(tf)
			c.refreshTray(c.engine.Snapshot())
			c.broadcast(nil, nil)
		}
	})

	c.mu.Lock()
	c.petWin = win
	c.mu.Unlock()
}

func (c *Controller) effectiveLocale() string {
	c.mu.Lock()
	lang := c.settings.Language
	c.mu.Unlock()
	return i18n.Resolve(lang)
}

func (c *Controller) createTray() {
	c.mu.Lock()
	clickThrough := c.windowState.ClickThrough
	activeTheme := c.settings.ActiveTheme
	locale := i18n.Resolve(c.settings.Language)
	c.mu.Unlock()

	c.trayToggleItem = &mygo.MenuItem{
		Label: i18n.T(locale, "tray.startFocus"),
		Click: func(*mygo.MenuItem, *mygo.Window) {
			c.TimerToggle()
		},
	}
	c.traySkipItem = &mygo.MenuItem{
		Label: i18n.T(locale, "tray.skipPhase"),
		Click: func(*mygo.MenuItem, *mygo.Window) {
			c.TimerSkip()
		},
	}
	c.trayVisibleItem = &mygo.MenuItem{
		Label: i18n.T(locale, "tray.hidePet"),
		Click: func(*mygo.MenuItem, *mygo.Window) {
			c.togglePetVisibility()
		},
	}
	c.trayClickItem = &mygo.MenuItem{
		Label:   i18n.T(locale, "tray.clickThrough"),
		Type:    mygo.MenuItemCheckbox,
		Checked: clickThrough,
		Click: func(*mygo.MenuItem, *mygo.Window) {
			c.toggleClickThrough()
		},
	}
	c.trayResetPosItem = &mygo.MenuItem{
		Label: i18n.T(locale, "tray.resetPosition"),
		Click: func(*mygo.MenuItem, *mygo.Window) {
			c.resetPetPosition()
		},
	}
	c.traySettingsItem = &mygo.MenuItem{
		Label: i18n.T(locale, "tray.settingsAndStats"),
		Click: func(*mygo.MenuItem, *mygo.Window) {
			c.openSettings()
		},
	}
	c.trayQuitItem = &mygo.MenuItem{
		Label: i18n.T(locale, "tray.quit"),
		Click: func(*mygo.MenuItem, *mygo.Window) {
			mygo.App.Quit()
		},
	}

	menu := mygo.NewMenu([]*mygo.MenuItem{
		c.trayToggleItem,
		c.traySkipItem,
		mygo.Separator(),
		c.trayVisibleItem,
		c.trayResetPosItem,
		c.trayClickItem,
		mygo.Separator(),
		c.traySettingsItem,
		mygo.Separator(),
		c.trayQuitItem,
	})

	trayIcon := assets.TrayIdle
	if b, ok := c.themeMgr.TrayIconBytes(activeTheme, "idle"); ok {
		trayIcon = b
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "maidoro-tray",
		Icon:    trayIcon,
		ToolTip: i18n.T(locale, "tray.tooltip.idle"),
		Menu:    menu,
	})
	if err != nil {
		log.Printf("maidoro: create tray failed: %v", err)
		return
	}
	tray.OnClick(func() {
		c.showPetWindow()
	})
	c.mu.Lock()
	c.tray = tray
	c.lastTrayIconKey = fmt.Sprintf("static:%s:%d:idle", activeTheme, c.themeMgr.Version())
	c.mu.Unlock()

	c.addCleanup(tray.OnAppearanceChange(func() {
		c.refreshTray(c.engine.Snapshot())
	}))

	c.refreshTray(c.engine.Snapshot())
}

func clickThroughMenuLabel(locale, hotkey string) string {
	hk := strings.TrimSpace(hotkey)
	if hk != "" {
		return i18n.T(locale, "tray.clickThroughWithHotkey", hk)
	}
	return i18n.T(locale, "tray.clickThroughTrayOnly")
}

func skipPhaseMenuLabel(locale string, snap timer.Snapshot) string {
	if snap.State == timer.StateIdle {
		return i18n.T(locale, "tray.skipPhase")
	}
	if snap.Phase == timer.PhaseFocus {
		if snap.RoundsBeforeLongBreak > 0 && (snap.CompletedFocusRounds+1)%snap.RoundsBeforeLongBreak == 0 {
			return i18n.T(locale, "tray.skipFocusToLongBreak")
		}
		return i18n.T(locale, "tray.skipFocusToShortBreak")
	}
	return i18n.T(locale, "tray.skipBreak")
}

func trayToggleLabel(locale string, snap timer.Snapshot) string {
	switch snap.State {
	case timer.StateFocus, timer.StateShortBreak, timer.StateLongBreak:
		return i18n.T(locale, "tray.pause")
	case timer.StatePaused:
		return i18n.T(locale, "tray.resume")
	default:
		if snap.NextPhase != timer.PhaseFocus {
			return i18n.T(locale, "tray.startBreak")
		}
		if snap.Mode == timer.ModeStopwatch {
			return i18n.T(locale, "tray.startFlow")
		}
		return i18n.T(locale, "tray.startFocus")
	}
}

func (c *Controller) refreshTray(snap timer.Snapshot) {
	locale := c.effectiveLocale()
	toggleLabel := trayToggleLabel(locale, snap)

	c.mu.Lock()
	tray := c.tray
	if tray == nil {
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()

	taskbarDark := tray.Dark()
	themeVer := c.themeMgr.Version()
	tip := formatTrayTooltip(locale, snap)

	c.mu.Lock()
	tray = c.tray
	if tray == nil {
		c.mu.Unlock()
		return
	}
	activeTheme := c.settings.ActiveTheme
	visible := c.vis.EffectiveVisible()
	clickThrough := c.windowState.ClickThrough
	clickThroughHotkey := c.settings.HotkeyClickThrough
	toggleItem := c.trayToggleItem
	skipItem := c.traySkipItem
	visibleItem := c.trayVisibleItem
	resetPosItem := c.trayResetPosItem
	clickItem := c.trayClickItem
	settingsItem := c.traySettingsItem
	quitItem := c.trayQuitItem

	skipLabel := skipPhaseMenuLabel(locale, snap)
	skipEnabled := snap.State != timer.StateIdle
	clickLabel := clickThroughMenuLabel(locale, clickThroughHotkey)

	fullIconKey := trayIconKey(activeTheme, themeVer, taskbarDark, snap)
	iconChanged := fullIconKey != c.lastTrayIconKey
	if iconChanged {
		c.lastTrayIconKey = fullIconKey
	}
	tipChanged := tip != c.lastTrayTip
	if tipChanged {
		c.lastTrayTip = tip
	}
	menuSig := fmt.Sprintf("%s|%s|%s|%t|%t|%t|%s", locale, toggleLabel, skipLabel, skipEnabled, visible, clickThrough, clickLabel)
	menuChanged := menuSig != c.lastTrayMenuSig
	if menuChanged {
		c.lastTrayMenuSig = menuSig
	}
	c.mu.Unlock()

	if iconChanged {
		var iconBytes []byte
		if snap.State == timer.StateIdle {
			iconBytes = resolveStaticTrayIcon(c.themeMgr, activeTheme, snap)
		} else {
			rendered, err := renderTrayProgressIcon(snap, taskbarDark)
			if err != nil {
				log.Printf("maidoro: render tray progress icon: %v", err)
				iconBytes = resolveStaticTrayIcon(c.themeMgr, activeTheme, snap)
			} else {
				iconBytes = rendered
			}
		}
		_ = tray.SetIcon(iconBytes, false)
	}
	if tipChanged {
		tray.SetToolTip(tip)
	}
	if !menuChanged {
		return
	}
	if toggleItem != nil {
		toggleItem.SetLabel(toggleLabel)
	}
	if skipItem != nil {
		skipItem.SetLabel(skipLabel)
		skipItem.SetEnabled(skipEnabled)
	}
	if visibleItem != nil {
		if visible {
			visibleItem.SetLabel(i18n.T(locale, "tray.hidePet"))
		} else {
			visibleItem.SetLabel(i18n.T(locale, "tray.showPet"))
		}
	}
	if resetPosItem != nil {
		resetPosItem.SetLabel(i18n.T(locale, "tray.resetPosition"))
	}
	if clickItem != nil {
		clickItem.SetLabel(clickLabel)
		clickItem.SetChecked(clickThrough)
	}
	if settingsItem != nil {
		settingsItem.SetLabel(i18n.T(locale, "tray.settingsAndStats"))
	}
	if quitItem != nil {
		quitItem.SetLabel(i18n.T(locale, "tray.quit"))
	}
}

func (c *Controller) registerHotkeys() {
	mygo.GlobalShortcut.UnregisterAll()

	c.mu.Lock()
	cfg := c.settings
	c.mu.Unlock()

	reg := func(acc, id, desc string, fn func()) {
		acc = strings.TrimSpace(acc)
		if acc == "" {
			return
		}
		if err := mygo.GlobalShortcut.RegisterWith(acc, mygo.GlobalShortcutOptions{
			ID:          id,
			Description: desc,
		}, fn); err != nil {
			log.Printf("maidoro: register hotkey %q (%s) failed: %v", acc, id, err)
		}
	}

	locale := i18n.Resolve(cfg.Language)
	reg(cfg.HotkeyToggle, "maidoro-toggle", i18n.T(locale, "hotkey.toggle"), func() {
		c.TimerToggle()
	})
	reg(cfg.HotkeyVisibility, "maidoro-visibility", i18n.T(locale, "hotkey.visibility"), func() {
		c.togglePetVisibility()
	})
	reg(cfg.HotkeyClickThrough, "maidoro-click-through", i18n.T(locale, "hotkey.clickThrough"), func() {
		c.toggleClickThrough()
	})
}

func (c *Controller) onRecord(rec store.Record) {
	if rec.Phase == store.PhaseFocus {
		var active *store.Task
		var err error
		if rec.Completed {
			active, _, err = c.store.IncrementActiveTaskPomodoro()
		} else {
			active, err = c.store.ActiveTask()
		}
		if err != nil {
			log.Printf("maidoro: active task lookup failed: %v", err)
		} else if active != nil {
			if active.Tag != "" {
				rec.Tag = active.Tag
			}
			if rec.Note == "" {
				rec.Note = active.Title
			} else if rec.Note != active.Title {
				rec.Note = store.NormalizeNote(active.Title + " · " + rec.Note)
			}
		}
	}
	if err := c.store.AppendRecord(rec); err != nil {
		log.Printf("maidoro: append record failed: %v", err)
		return
	}
	if rec.Phase != store.PhaseFocus {
		return
	}
	now := time.Now()
	summary, err := c.store.SummarizeFocusCompletion(now)
	if err != nil {
		log.Printf("maidoro: summarize focus completion failed: %v", err)
	}

	c.mu.Lock()
	if err == nil {
		if summary.Bond.Level > c.lastBondLevel {
			c.lastBondLevel = summary.Bond.Level
			up := summary.Bond
			c.pendingLevelUp = &up
		}
		goalMinutes := c.settings.DailyGoalMinutes
		if goalMinutes > 0 && summary.Today.FocusSeconds >= goalMinutes*60 && summary.Today.Date != c.lastGoalAchievedDate {
			c.lastGoalAchievedDate = summary.Today.Date
			c.pendingGoalReached = true
		}
		if len(summary.NewlyUnlockedBadges) > 0 && rec.Completed {
			c.pendingAchievements = append(c.pendingAchievements, summary.NewlyUnlockedBadges...)
		}
	}
	c.mu.Unlock()

	if rec.Completed {
		c.enqueueDailyNoteSync(now)
		cp := rec
		c.publish(events.Event{
			Type:     events.FocusCompleted,
			Record:   &cp,
			Snapshot: snapshotPtr(c.TimerSnapshot()),
			Task:     c.activeTaskPtr(),
		})
	}
}

func (c *Controller) onTimerEvent(ev timer.Event) {
	c.refreshTray(ev.Snapshot)

	c.mu.Lock()
	activeTheme := c.settings.ActiveTheme
	soundEnabled := c.settings.SoundEnabled
	wellnessEnabled := c.settings.WellnessReminders
	dailyGoalMinutes := c.settings.DailyGoalMinutes
	bondLevel := c.lastBondLevel
	locale := i18n.Resolve(c.settings.Language)
	petVisible := c.vis.EffectiveVisible()
	autoMute := c.vis.AutoMuteActive()
	autoHide := c.vis.AutoHideActive()
	breakGuideMode := c.settings.BreakGuide.Mode
	breakGuideKind := c.settings.BreakGuide.Kind
	var levelUp *store.BondSummary
	var goalReached bool
	var unlockedBadges []store.Achievement
	if ev.Type == timer.EventComplete {
		if c.pendingLevelUp != nil {
			levelUp = c.pendingLevelUp
			c.pendingLevelUp = nil
		}
		if c.pendingGoalReached {
			goalReached = true
			c.pendingGoalReached = false
		}
		if len(c.pendingAchievements) > 0 {
			unlockedBadges = append([]store.Achievement(nil), c.pendingAchievements...)
			c.pendingAchievements = nil
		}
	}
	c.mu.Unlock()

	var dialogue *DialogueEvent
	var sound *SoundEvent
	now := time.Now()
	makeDialogue := func(trigger string) *DialogueEvent {
		return c.pickDialogue(activeTheme, trigger, locale, bondLevel, now)
	}
	makeSound := func(name string) *SoundEvent {
		return c.newSound(name, now)
	}

	switch ev.Type {
	case timer.EventFocusStart:
		c.guardEval.ClearSnooze()
		c.dismissBreakGuideIfNotPreview()
		c.publishTimer(events.FocusStarted, ev.Snapshot)
		dialogue = makeDialogue("focusStart")
		sound = makeSound("start")
	case timer.EventFocusHalf:
		dialogue = makeDialogue("focusHalf")
	case timer.EventFocusEnd:
		dialogue = makeDialogue("focusEnd")
	case timer.EventBreakStart:
		c.publishTimer(events.BreakStarted, ev.Snapshot)
		c.guardEval.ClearSnooze()
		if wellnessEnabled {
			dialogue = makeDialogue("wellness")
		}
		if dialogue == nil {
			if ev.Phase == timer.PhaseLongBreak {
				dialogue = makeDialogue("longBreak")
			} else {
				dialogue = makeDialogue("breakStart")
			}
		}
		sound = makeSound("break")
		if !autoHide && breakGuideMode != store.BreakGuideModeOff {
			c.showBreakGuide(breakGuideMode, breakGuideKind, false)
		}
	case timer.EventBreakEnd:
		c.dismissBreakGuideIfNotPreview()
		c.publishTimer(events.BreakEnded, ev.Snapshot)
		dialogue = makeDialogue("breakEnd")
		sound = makeSound("complete")
		if !autoHide {
			c.sendNotification(i18n.T(locale, "notify.breakEnd.title"), dialogueTextOr(dialogue, i18n.T(locale, "notify.breakEnd.fallback")), soundEnabled || autoMute)
		}
	case timer.EventComplete:
		c.guardEval.ClearSnooze()
		c.dismissBreakGuideIfNotPreview()
		if len(unlockedBadges) > 0 {
			dialogue = achievementDialogue(c.nextID("dlg"), locale, unlockedBadges)
		} else if levelUp != nil {
			dialogue = c.newDialogue("complete", i18n.T(locale, "dialogue.bondLevelUp", levelUp.Level, i18n.BondTitle(locale, levelUp.Level)), now)
		} else if goalReached {
			dialogue = c.newDialogue("complete", i18n.T(locale, "dialogue.goalReached", dailyGoalMinutes), now)
		} else {
			dialogue = makeDialogue("complete")
		}
		sound = makeSound("complete")
		if !autoHide {
			c.sendNotification(i18n.T(locale, "notify.focusDone.title"), dialogueTextOr(dialogue, i18n.T(locale, "notify.focusDone.fallback")), soundEnabled || autoMute)
		}
	case timer.EventPaused:
		c.guardEval.ResetTracking()
		c.publishTimer(events.TimerPaused, ev.Snapshot)
		dialogue = makeDialogue("paused")
	case timer.EventOvertimeStart:
		dialogue = c.newDialogue("overtimeStart", i18n.T(locale, "dialogue.overtimeStart"), now)
		sound = makeSound("overtime")
		if !petVisible && !autoHide {
			c.sendNotification(i18n.T(locale, "notify.overtime.title"), dialogue.Text, soundEnabled || autoMute)
		}
	case timer.EventTick:
		// Fast path: per-second timer tick only changes timer.Snapshot unless the calendar day rolled over.
		if c.lastBroadcastDay.Load() == int32(now.YearDay()) {
			c.emitTimerTick(ev.Snapshot)
			return
		}
	}

	if autoMute {
		sound = nil
	}
	c.broadcast(dialogue, sound)
}

func (c *Controller) emitTimerTick(snap timer.Snapshot) {
	c.mu.Lock()
	petWin := c.petWin
	breakGuideWin := c.breakGuideWin
	emitFn := c.emitTimerTickFn
	c.mu.Unlock()

	if emitFn == nil {
		emitFn = timerTickEvent.Emit
	}
	if petWin != nil && !petWin.IsDestroyed() {
		_ = emitFn(petWin, snap)
	}
	if breakGuideWin != nil && !breakGuideWin.IsDestroyed() {
		_ = emitFn(breakGuideWin, snap)
	}
}

func (c *Controller) runFocusGuardLoop(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			c.maybePauseForIdle()
			c.maybePauseForLock()
			c.sampleWindowAwareness(now)
		}
	}
}

func (c *Controller) sampleWindowAwareness(now time.Time) {
	snap := c.engine.Snapshot()
	focusing := snap.State == timer.StateFocus
	snoozed := c.guardEval.IsSnoozed()

	c.mu.Lock()
	cfg := c.settings
	activeTheme := cfg.ActiveTheme
	soundEnabled := cfg.SoundEnabled
	bondLevel := c.lastBondLevel
	locale := i18n.Resolve(cfg.Language)
	c.mu.Unlock()

	autoHideOn := cfg.AutoHide.HidePet || cfg.AutoHide.MuteSound
	guardOn := focusing && cfg.FocusGuard.Enabled && !snoozed
	if !autoHideOn && !guardOn {
		c.guardEval.ResetTracking()
		return
	}

	var fgSnap guard.ForegroundSnapshot
	if c.windowProvider != nil {
		sampled, err := c.windowProvider.ForegroundSnapshot()
		if err != nil {
			return
		}
		fgSnap = sampled
	}

	if autoHideOn {
		c.applyAutoHideDecision(guard.EvaluateAutoHide(fgSnap, cfg.AutoHide))
	}

	c.mu.Lock()
	autoHideActive := c.vis.AutoHideActive()
	autoMuteActive := c.vis.AutoMuteActive()
	petVisible := c.vis.EffectiveVisible()
	c.mu.Unlock()

	if autoHideActive {
		c.guardEval.ResetTracking()
		return
	}
	if !guardOn {
		c.guardEval.ResetTracking()
		return
	}

	alert := c.guardEval.Evaluate(now, focusing, cfg.FocusGuard, fgSnap.Window)
	if alert == nil {
		return
	}

	dlg := c.pickDialogue(activeTheme, "distracted", locale, bondLevel, now)
	if dlg == nil {
		dlg = c.newDialogue("distracted", i18n.T(locale, "dialogue.distracted.fallback"), now)
	}
	if !petVisible {
		c.sendNotification(i18n.T(locale, "notify.guard.title"), dlg.Text, !cfg.FocusGuard.SoundAlert || autoMuteActive)
		return
	}

	var snd *SoundEvent
	if cfg.FocusGuard.SoundAlert && soundEnabled && !autoMuteActive {
		snd = c.newSound("break", now)
	}
	c.broadcast(dlg, snd)
}

func hideIfAlive(win *mygo.Window) {
	if win != nil && !win.IsDestroyed() {
		win.Hide()
	}
}

func showIfAlive(win *mygo.Window) {
	if win != nil && !win.IsDestroyed() {
		win.Show()
	}
}

func (c *Controller) applyAutoHideDecision(d guard.AutoHideDecision) {
	c.mu.Lock()
	visChanged, stateChanged, visible := c.vis.ApplyDecision(d)
	win := c.petWin
	nf := c.noteFlyout
	tf := c.taskFlyout
	bg := c.breakGuideWin
	bgActive := c.breakGuide.Active
	c.mu.Unlock()

	if visChanged {
		if visible {
			showIfAlive(win)
			c.reapplyPetInputRegions()
			if bgActive {
				showIfAlive(bg)
			}
		} else {
			hideIfAlive(win)
			hideIfAlive(nf)
			hideIfAlive(tf)
			hideIfAlive(bg)
		}
	}
	if stateChanged {
		c.refreshTray(c.engine.Snapshot())
		c.broadcast(nil, nil)
	}
}

func (c *Controller) reevaluateAutoHide() {
	c.mu.Lock()
	cfg := c.settings.AutoHide
	c.mu.Unlock()
	if !cfg.HidePet && !cfg.MuteSound {
		c.applyAutoHideDecision(guard.AutoHideDecision{})
		return
	}
	if c.windowProvider == nil {
		c.applyAutoHideDecision(guard.EvaluateAutoHide(guard.ForegroundSnapshot{}, cfg))
		return
	}
	snap, err := c.windowProvider.ForegroundSnapshot()
	if err != nil {
		return
	}
	c.applyAutoHideDecision(guard.EvaluateAutoHide(snap, cfg))
}

func (c *Controller) sendNotification(title, body string, appSoundEnabled bool) {
	go func() {
		n := mygo.NewNotification(mygo.NotificationOptions{
			Title:  title,
			Body:   body,
			Silent: appSoundEnabled, // avoid overlapping OS chime with our custom chime
			Image:  assets.AppIcon,
		})
		if err := n.Show(); err != nil {
			log.Printf("maidoro: notification show failed: %v", err)
		}
	}()
}

func (c *Controller) refreshEffectiveDark() {
	if c.isDarkFn != nil {
		c.effectiveDark.Store(c.isDarkFn())
		return
	}
	c.effectiveDark.Store(mygo.Theme.IsDark())
}

func (c *Controller) buildPayload(dialogue *DialogueEvent, sound *SoundEvent) AppStatePayload {
	c.mu.Lock()
	cfg := c.settings
	ws := c.windowState
	petVisible := c.vis.EffectiveVisible()
	autoHideActive := c.vis.AutoHideActive()
	autoMuteActive := c.vis.AutoMuteActive()
	autoHideReason := string(c.vis.Reason())
	var breakGuide *BreakGuideState
	if c.breakGuide.Active || c.breakGuide.Snoozed {
		cp := c.breakGuide
		breakGuide = &cp
	}
	c.mu.Unlock()

	now := time.Now()
	c.lastBroadcastDay.Store(int32(now.YearDay()))
	locale := i18n.Resolve(cfg.Language)

	var stats store.StatsSummary
	var tasks store.TaskQueue
	if c.store != nil {
		var err error
		stats, err = c.store.StatsReadOnly(now, 30)
		if err != nil {
			log.Printf("maidoro: load stats failed: %v", err)
		}
		stats.Bond.Title = i18n.BondTitle(locale, stats.Bond.Level)
		tasks, err = c.store.LoadTasksReadOnly()
		if err != nil {
			log.Printf("maidoro: load tasks failed: %v", err)
			tasks = store.TaskQueue{Tasks: []store.Task{}}
		}
	}

	var snap timer.Snapshot
	if c.engine != nil {
		snap = c.engine.Snapshot()
	}

	var activeTheme theme.Manifest
	var themes []theme.Summary
	var themeVersion int64
	if c.themeMgr != nil {
		activeTheme = c.themeMgr.GetReadOnlyForLocale(cfg.ActiveTheme, locale)
		themes = c.themeMgr.ListReadOnlyForLocale(locale)
		themeVersion = c.themeMgr.Version()
	}

	guardSnoozed := false
	if c.guardEval != nil {
		guardSnoozed = c.guardEval.IsSnoozed()
	}

	c.mu.Lock()
	mediaBaseURL := c.mediaServer.BaseURL()
	c.mu.Unlock()

	return AppStatePayload{
		Timer:              snap,
		Settings:           cfg,
		WindowState:        ws,
		ActiveTheme:        activeTheme,
		Themes:             themes,
		Stats:              stats,
		Dialogue:           dialogue,
		Sound:              sound,
		ThemeVersion:       themeVersion,
		EffectiveDark:      c.effectiveDark.Load(),
		EffectiveLanguage:  locale,
		GuardSnoozed:       guardSnoozed,
		PetVisible:         petVisible,
		AutoHideActive:     autoHideActive,
		AutoMuteActive:     autoMuteActive,
		AutoHideReason:     autoHideReason,
		Tasks:              tasks,
		BreakGuide:         breakGuide,
		CustomAudioMissing: customAudioMissing(cfg.Ambient.CustomTrackPath),
		Platform:           runtime.GOOS,
		MediaBaseURL:       mediaBaseURL,
	}
}

func (c *Controller) broadcast(dialogue *DialogueEvent, sound *SoundEvent) {
	_ = stateUpdateEvent.Broadcast(c.buildPayload(dialogue, sound))
}

func (c *Controller) showPetWindow() {
	c.mu.Lock()
	c.vis.SetUserHidden(false)
	win := c.petWin
	c.mu.Unlock()
	showIfAlive(win)
	c.reapplyPetInputRegions()
	c.refreshTray(c.engine.Snapshot())
	c.broadcast(nil, nil)
}

func (c *Controller) togglePetVisibility() {
	c.mu.Lock()
	win := c.petWin
	if win == nil || win.IsDestroyed() {
		c.mu.Unlock()
		return
	}
	_, visible := c.vis.ToggleUserVisibility()
	nf := c.noteFlyout
	tf := c.taskFlyout
	c.mu.Unlock()
	if visible {
		showIfAlive(win)
		c.reapplyPetInputRegions()
	} else {
		hideIfAlive(win)
		hideIfAlive(nf)
		hideIfAlive(tf)
	}
	c.refreshTray(c.engine.Snapshot())
	c.broadcast(nil, nil)
}

func (c *Controller) toggleClickThrough() {
	c.mu.Lock()
	c.windowState.ClickThrough = !c.windowState.ClickThrough
	ws := c.windowState
	win := c.petWin
	c.mu.Unlock()

	if win != nil && !win.IsDestroyed() {
		win.SetIgnoreMouseEvents(ws.ClickThrough)
	}
	if !ws.ClickThrough {
		c.reapplyPetInputRegions()
	}
	_ = c.store.SaveWindowState(ws)
	c.refreshTray(c.engine.Snapshot())
	c.broadcast(nil, nil)
}

func (c *Controller) toggleLock() {
	c.mu.Lock()
	c.windowState.Locked = !c.windowState.Locked
	ws := c.windowState
	c.mu.Unlock()

	_ = c.store.SaveWindowState(ws)
	c.broadcast(nil, nil)
}

func (c *Controller) toggleMiniMode() {
	c.mu.Lock()
	c.windowState.MiniMode = !c.windowState.MiniMode
	ws := c.windowState
	win := c.petWin
	c.mu.Unlock()

	if win != nil && !win.IsDestroyed() {
		c.resizePetWindowLocked(win, ws)
	}
	_ = c.store.SaveWindowState(ws)
	c.broadcast(nil, nil)
}

func (c *Controller) resetPetPosition() {
	c.mu.Lock()
	win := c.petWin
	ws := c.windowState
	c.mu.Unlock()

	winW, winH := DefaultPetWindowSize(ws.Scale, ws.MiniMode)
	primary := mygo.Screen.PrimaryDisplay().WorkArea
	x, y := DefaultDockPosition(primary, winW, winH)

	if win != nil && !win.IsDestroyed() {
		win.SetSize(winW, winH)
		win.SetPosition(x, y)
		win.Show()
	}

	c.mu.Lock()
	c.windowState.X = x
	c.windowState.Y = y
	c.windowState.HasPosition = true
	if win != nil && !win.IsDestroyed() {
		c.vis.SetUserHidden(false)
	}
	ws = c.windowState
	c.mu.Unlock()

	if win != nil && !win.IsDestroyed() {
		c.reapplyPetInputRegions()
	}

	_ = c.store.SaveWindowState(ws)
	c.refreshTray(c.engine.Snapshot())
	c.broadcast(nil, nil)
}

func (c *Controller) resizePetWindowLocked(win *mygo.Window, ws store.WindowState) {
	oldBounds := win.Bounds()
	newW, newH := DefaultPetWindowSize(ws.Scale, ws.MiniMode)
	// Anchor around bottom-center so scaling/mini toggle feels grounded.
	newX := oldBounds.X + (oldBounds.Width-newW)/2
	newY := oldBounds.Y + (oldBounds.Height - newH)
	newX, newY = ClampPositionToDisplays(newX, newY, newW, newH, mygo.Screen.Displays())

	win.SetSize(newW, newH)
	win.SetPosition(newX, newY)

	c.mu.Lock()
	c.windowState.X = newX
	c.windowState.Y = newY
	c.windowState.HasPosition = true
	c.mu.Unlock()
}

func (c *Controller) openSettings() {
	c.openSettingsTarget("")
}

func (c *Controller) openSettingsTarget(target string) {
	target = strings.TrimSpace(target)
	c.mu.Lock()
	win := c.settingsWin
	c.mu.Unlock()

	if win != nil && !win.IsDestroyed() {
		if runtime.GOOS == "darwin" {
			mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
			mygo.App.Focus()
		}
		win.Show()
		win.Focus()
		c.broadcast(nil, nil)
		if target != "" {
			_ = settingsNavigateEvent.Broadcast(target)
		}
		return
	}

	settingsURL := "/#/settings"
	if target != "" {
		settingsURL = "/#/settings?target=" + target
	}

	win = mygo.NewWindow(mygo.WindowOptions{
		Title:             i18n.T(c.effectiveLocale(), "window.settings.title"),
		URL:               settingsURL,
		Width:             780,
		Height:            620,
		MinWidth:          680,
		MinHeight:         500,
		Hidden:            true,
		TitleBarStyle:     mygo.TitleBarHidden,
		HideWindowButtons: true,
	})
	_ = win.SetIcon(assets.AppIcon)

	win.OnReadyToShow(func() {
		if runtime.GOOS == "darwin" {
			mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
			mygo.App.Focus()
		}
		win.Show()
		win.Focus()
		c.broadcast(nil, nil)
	})
	win.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting {
			e.PreventDefault()
			win.Hide()
			if runtime.GOOS == "darwin" {
				mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
			}
		}
	})

	c.mu.Lock()
	c.settingsWin = win
	c.mu.Unlock()
}

func (c *Controller) openFlyout(slot, other **mygo.Window, anchor InputRect, url string, w, h int) {
	c.closeFlyout(other)

	c.mu.Lock()
	petWin := c.petWin
	win := *slot
	c.mu.Unlock()
	if petWin == nil || petWin.IsDestroyed() {
		return
	}

	rect := mygo.Rectangle{
		X:      int(math.Floor(anchor.X)),
		Y:      int(math.Floor(anchor.Y)),
		Width:  max(1, int(math.Ceil(anchor.Width))),
		Height: max(1, int(math.Ceil(anchor.Height))),
	}

	if win != nil && !win.IsDestroyed() {
		win.SetAnchor(rect)
		win.Show()
		win.Focus()
		c.broadcast(nil, nil)
		return
	}

	win = mygo.NewFlyout(mygo.FlyoutOptions{
		Parent:       petWin,
		Anchor:       rect,
		Placement:    mygo.PlacementTop,
		Gap:          8,
		Width:        w,
		Height:       h,
		Focusable:    true,
		Shadow:       true,
		Hidden:       true,
		CornerRadius: 14,
		URL:          url,
	})
	win.OnReadyToShow(func() {
		win.Show()
		win.Focus()
		c.broadcast(nil, nil)
	})
	win.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting {
			e.PreventDefault()
			win.Hide()
		}
	})

	c.mu.Lock()
	*slot = win
	c.mu.Unlock()
}

func (c *Controller) closeFlyout(slot **mygo.Window) {
	c.mu.Lock()
	win := *slot
	c.mu.Unlock()
	hideIfAlive(win)
}

func (c *Controller) scheduleWindowStateSave() {
	c.savePosMu.Lock()
	defer c.savePosMu.Unlock()
	if c.savePosTimer != nil {
		c.savePosTimer.Stop()
	}
	c.savePosTimer = time.AfterFunc(250*time.Millisecond, func() {
		c.mu.Lock()
		ws := c.windowState
		c.mu.Unlock()
		_ = c.store.SaveWindowState(ws)
	})
}

func (c *Controller) flushWindowStateSave() {
	c.savePosMu.Lock()
	if c.savePosTimer != nil {
		c.savePosTimer.Stop()
		c.savePosTimer = nil
	}
	c.savePosMu.Unlock()

	c.mu.Lock()
	ws := c.windowState
	c.mu.Unlock()
	if c.store != nil {
		_ = c.store.SaveWindowState(ws)
	}
}

func (c *Controller) nextID(prefix string) string {
	n := c.eventSeq.Add(1)
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixMilli(), n)
}

func (c *Controller) newDialogue(trigger, text string, now time.Time) *DialogueEvent {
	return &DialogueEvent{ID: c.nextID("dlg"), Trigger: trigger, Text: text, Timestamp: now.UnixMilli()}
}

func (c *Controller) pickDialogue(activeTheme, trigger, locale string, bondLevel int, now time.Time) *DialogueEvent {
	text := c.themeMgr.PickDialogueWithContext(activeTheme, trigger, theme.DialogueContext{
		Now:       now,
		BondLevel: bondLevel,
		Locale:    locale,
	})
	if text == "" {
		return nil
	}
	return c.newDialogue(trigger, text, now)
}

func (c *Controller) newSound(name string, now time.Time) *SoundEvent {
	return &SoundEvent{ID: c.nextID("snd"), Name: name, Timestamp: now.UnixMilli()}
}

func applyPtr[T any](dst, src *T) {
	if src != nil {
		*dst = *src
	}
}

func cloneMap[K comparable, V any](src map[K]V) map[K]V {
	if src == nil {
		return nil
	}
	out := make(map[K]V, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func filterValidInputRects(rects []InputRect) []InputRect {
	if len(rects) == 0 {
		return nil
	}
	out := make([]InputRect, 0, len(rects))
	for _, r := range rects {
		if int(math.Ceil(r.Width)) <= 0 || int(math.Ceil(r.Height)) <= 0 {
			continue
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (c *Controller) applyPetInputRegions(win *mygo.Window, rects []InputRect) {
	if len(rects) == 0 {
		return
	}
	if c.applyInputRegionsFn != nil {
		c.applyInputRegionsFn(win, rects)
		return
	}
	setWindowInputRegions(win, rects)
}

func (c *Controller) reapplyPetInputRegions() {
	c.mu.Lock()
	if c.windowState.ClickThrough || !c.vis.EffectiveVisible() || len(c.lastInputRegions) == 0 {
		c.mu.Unlock()
		return
	}
	win := c.petWin
	rects := make([]InputRect, len(c.lastInputRegions))
	copy(rects, c.lastInputRegions)
	c.mu.Unlock()

	if c.applyInputRegionsFn == nil && (win == nil || win.IsDestroyed()) {
		return
	}
	c.applyPetInputRegions(win, rects)
}

func setWindowInputRegions(win *mygo.Window, rects []InputRect) {
	if win == nil || win.IsDestroyed() {
		return
	}
	out := make([]mygo.Rectangle, 0, len(rects))
	for _, r := range rects {
		w := int(math.Ceil(r.Width))
		h := int(math.Ceil(r.Height))
		if w <= 0 || h <= 0 {
			continue
		}
		out = append(out, mygo.Rectangle{X: int(math.Floor(r.X)), Y: int(math.Floor(r.Y)), Width: w, Height: h})
	}
	if len(out) > 0 {
		win.SetInputRegion(out)
	}
}

func openDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return mygo.Shell.OpenPath(dir)
}

func dialogueTextOr(d *DialogueEvent, fallback string) string {
	if d != nil && d.Text != "" {
		return d.Text
	}
	return fallback
}

func achievementDialogue(id, locale string, badges []store.Achievement) *DialogueEvent {
	titles := make([]string, len(badges))
	for i, a := range badges {
		titles[i] = i18n.AchievementTitle(locale, a.ID)
	}
	text := i18n.T(locale, "dialogue.achievementUnlocked", titles[0])
	if len(badges) > 1 {
		sep := ", "
		switch locale {
		case i18n.ZhCN, i18n.ZhTW, i18n.Ja:
			sep = "、"
		}
		text = i18n.T(locale, "dialogue.achievementsUnlocked", len(badges), strings.Join(titles, sep))
	}
	return &DialogueEvent{
		ID:        id,
		Trigger:   "achievement",
		Text:      text,
		Timestamp: time.Now().UnixMilli(),
	}
}

func themeSourceForAppearance(mode string) mygo.ThemeSource {
	switch mode {
	case store.AppearanceLight:
		return mygo.ThemeLight
	case store.AppearanceDark:
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

func formatMMSS(sec int) string {
	if sec < 0 {
		sec = 0
	}
	if sec >= 3600 {
		h := sec / 3600
		m := (sec % 3600) / 60
		s := sec % 60
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
}

func resolveStaticTrayIcon(mgr *theme.Manager, activeTheme string, snap timer.Snapshot) []byte {
	state := "idle"
	fallback := assets.TrayIdle
	switch snap.State {
	case timer.StateFocus:
		state, fallback = "focus", assets.TrayFocus
	case timer.StateShortBreak, timer.StateLongBreak:
		state, fallback = "break", assets.TrayBreak
	case timer.StatePaused:
		state, fallback = "paused", assets.TrayPaused
	}
	if b, ok := mgr.TrayIconBytes(activeTheme, state); ok {
		return b
	}
	return fallback
}

/* -------------------------------------------------------------------------- */
/*  AppRPC: Slim exported surface bound via mygo.BindAs("App", ctrl.RPC())    */
/* -------------------------------------------------------------------------- */

// AppRPC exposes the exact IPC contract expected by frontend/src/bridge.ts.
type AppRPC struct {
	c *Controller
}

func (a *AppRPC) GetBootstrap() AppStatePayload {
	return a.c.buildPayload(nil, nil)
}

func (a *AppRPC) TimerStart() {
	a.c.TimerStart()
}

func (a *AppRPC) TimerPause() {
	a.c.TimerPause()
}

func (a *AppRPC) TimerToggle() {
	a.c.TimerToggle()
}

func (a *AppRPC) TimerSkip() {
	a.c.TimerSkip()
}

func (a *AppRPC) TimerFinish() {
	a.c.guardEval.ClearSnooze()
	a.c.engine.Finish()
}

func (a *AppRPC) TimerExtend(minutes int) {
	if minutes <= 0 {
		minutes = 5
	}
	a.c.engine.Extend(minutes)
}

func (a *AppRPC) TimerReset() {
	a.c.TimerReset()
}

func (a *AppRPC) SnoozeFocusGuard() {
	a.c.guardEval.SnoozeRound()
	a.c.broadcast(nil, nil)
}

func (a *AppRPC) DismissBreakGuide() {
	a.c.dismissBreakGuide(true)
}

func (a *AppRPC) SnoozeBreakGuide(seconds int) {
	a.c.snoozeBreakGuide(seconds)
}

func (a *AppRPC) PreviewBreakGuide() {
	a.c.mu.Lock()
	cfg := a.c.settings.BreakGuide
	a.c.mu.Unlock()
	mode := cfg.Mode
	if mode != store.BreakGuideModeCard && mode != store.BreakGuideModeMask {
		mode = store.BreakGuideModeCard
	}
	a.c.showBreakGuide(mode, cfg.Kind, true)
}

func (a *AppRPC) SetBreakGuideInputRegions(rects []InputRect) {
	a.c.mu.Lock()
	win := a.c.breakGuideWin
	a.c.mu.Unlock()
	setWindowInputRegions(win, rects)
}

func (a *AppRPC) ListOpenWindows() []guard.WindowInfo {
	list, err := a.c.windowProvider.ListVisible()
	if err != nil || list == nil {
		return []guard.WindowInfo{}
	}
	return list
}

func (c *Controller) syncMilestoneBaseline() {
	now := time.Now()
	c.mu.Lock()
	dailyGoalMinutes := c.settings.DailyGoalMinutes
	c.mu.Unlock()

	bond, _ := c.store.BondSummary(now)
	if bond.Level < 1 {
		bond.Level = 1
	}
	goalDate := ""
	if todaySum, err := c.store.TodaySummary(now); err == nil && dailyGoalMinutes > 0 && todaySum.FocusSeconds >= dailyGoalMinutes*60 {
		goalDate = todaySum.Date
	}

	_ = c.store.AcknowledgeUnlockedAchievements(now)

	c.mu.Lock()
	c.lastBondLevel = bond.Level
	c.lastGoalAchievedDate = goalDate
	c.pendingAchievements = nil
	c.mu.Unlock()
}

func (a *AppRPC) UpdateRecordNote(id, note string) error {
	updated, err := a.c.store.UpdateRecordNote(id, note)
	if err != nil {
		return err
	}
	if updated {
		a.c.broadcast(nil, nil)
	}
	return nil
}

func (a *AppRPC) AddManualRecord(input store.ManualRecordInput) error {
	if _, err := a.c.store.AddManualRecord(input, time.Now()); err != nil {
		return err
	}
	a.c.syncMilestoneBaseline()
	a.c.broadcast(nil, nil)
	return nil
}

func (a *AppRPC) DeleteRecord(id string) error {
	deleted, err := a.c.store.DeleteRecord(id)
	if err != nil {
		return err
	}
	if deleted {
		a.c.syncMilestoneBaseline()
		a.c.broadcast(nil, nil)
	}
	return nil
}

func (a *AppRPC) GetWeeklyReport(weekOffset int) store.WeeklyReport {
	return a.c.WeeklyReport(weekOffset)
}

func (a *AppRPC) GetFocusRhythm(rangeKey, tag string) store.FocusRhythm {
	rhythm, err := a.c.store.FocusRhythm(time.Now(), rangeKey, tag)
	if err != nil {
		log.Printf("maidoro: load focus rhythm failed: %v", err)
	}
	return rhythm
}

func (c *Controller) persistSettings(cfg store.Settings) (store.Settings, error) {
	if err := c.store.SaveSettings(cfg); err != nil {
		return cfg, err
	}
	if normalized, err := c.store.LoadSettings(); err == nil {
		cfg = normalized
	}
	c.mu.Lock()
	c.settings = cfg
	c.mu.Unlock()
	return cfg, nil
}

func (c *Controller) syncOpenAtLogin(prev bool, cfg *store.Settings) error {
	if cfg.OpenAtLogin == prev {
		return nil
	}
	if err := mygo.App.SetOpenAtLogin(cfg.OpenAtLogin); err != nil {
		log.Printf("maidoro: SetOpenAtLogin(%v) failed: %v", cfg.OpenAtLogin, err)
		cfg.OpenAtLogin = prev
		c.mu.Lock()
		c.settings.OpenAtLogin = prev
		c.mu.Unlock()
		_ = c.store.SaveSettings(*cfg)
		return err
	}
	return nil
}

func (c *Controller) applyCommonSettingsEffects(prev, cfg store.Settings) {
	prevLocale := i18n.Resolve(prev.Language)
	newLocale := i18n.Resolve(cfg.Language)
	langChanged := newLocale != prevLocale

	if cfg.HotkeyToggle != prev.HotkeyToggle ||
		cfg.HotkeyVisibility != prev.HotkeyVisibility ||
		cfg.HotkeyClickThrough != prev.HotkeyClickThrough ||
		langChanged {
		c.registerHotkeys()
	}
	if cfg.Appearance != prev.Appearance {
		mygo.Theme.SetSource(themeSourceForAppearance(cfg.Appearance))
		c.refreshEffectiveDark()
	}
	if langChanged {
		c.withSettingsWin(func(sw *mygo.Window) {
			sw.SetTitle(i18n.T(newLocale, "window.settings.title"))
		})
	}
}

func (a *AppRPC) UpdateSettings(patch SettingsPatch) error {
	a.c.mu.Lock()
	prev := a.c.settings
	cfg := prev
	applyPtr(&cfg.FocusMinutes, patch.FocusMinutes)
	applyPtr(&cfg.ShortBreakMinutes, patch.ShortBreakMinutes)
	applyPtr(&cfg.LongBreakMinutes, patch.LongBreakMinutes)
	applyPtr(&cfg.RoundsBeforeLongBreak, patch.RoundsBeforeLongBreak)
	applyPtr(&cfg.AutoStartBreak, patch.AutoStartBreak)
	applyPtr(&cfg.AutoStartFocus, patch.AutoStartFocus)
	applyPtr(&cfg.SoundEnabled, patch.SoundEnabled)
	applyPtr(&cfg.SoundVolume, patch.SoundVolume)
	applyPtr(&cfg.ActiveTheme, patch.ActiveTheme)
	applyPtr(&cfg.OpenAtLogin, patch.OpenAtLogin)
	applyPtr(&cfg.HotkeyToggle, patch.HotkeyToggle)
	applyPtr(&cfg.HotkeyVisibility, patch.HotkeyVisibility)
	applyPtr(&cfg.HotkeyClickThrough, patch.HotkeyClickThrough)
	applyPtr(&cfg.TimerMode, patch.TimerMode)
	if patch.Tags != nil {
		cfg.Tags = append([]string(nil), (*patch.Tags)...)
	}
	applyPtr(&cfg.ActiveTag, patch.ActiveTag)
	applyPtr(&cfg.ActiveNote, patch.ActiveNote)
	applyPtr(&cfg.Appearance, patch.Appearance)
	if patch.Ambient != nil {
		amb := *patch.Ambient
		amb.Tracks = cloneMap(amb.Tracks)
		cfg.Ambient = amb
	}
	if patch.FocusGuard != nil {
		fg := *patch.FocusGuard
		fg.Processes = append([]string(nil), fg.Processes...)
		fg.TitleKeywords = append([]string(nil), fg.TitleKeywords...)
		cfg.FocusGuard = fg
	}
	if patch.AutoHide != nil {
		ah := *patch.AutoHide
		ah.WhitelistProcesses = append([]string(nil), ah.WhitelistProcesses...)
		cfg.AutoHide = ah
	}
	applyPtr(&cfg.DailyGoalMinutes, patch.DailyGoalMinutes)
	applyPtr(&cfg.WellnessReminders, patch.WellnessReminders)
	applyPtr(&cfg.OvertimeEnabled, patch.OvertimeEnabled)
	applyPtr(&cfg.BreakGuide, patch.BreakGuide)
	applyPtr(&cfg.AutoPause, patch.AutoPause)
	applyPtr(&cfg.WheelScaleMode, patch.WheelScaleMode)
	applyPtr(&cfg.PetOpacity, patch.PetOpacity)
	applyPtr(&cfg.Language, patch.Language)
	applyPtr(&cfg.SoundFadeIn, patch.SoundFadeIn)
	applyPtr(&cfg.SoundFadeInSec, patch.SoundFadeInSec)
	if patch.Profiles != nil {
		cfg.Profiles = cloneFocusProfiles(*patch.Profiles)
	}
	applyPtr(&cfg.ActiveProfileID, patch.ActiveProfileID)
	applyPtr(&cfg.NoteSync, patch.NoteSync)
	applyPtr(&cfg.Automation, patch.Automation)
	applyPtr(&cfg.MediaSync, patch.MediaSync)
	a.c.mu.Unlock()

	cfg, err := a.c.persistSettings(cfg)
	if err != nil {
		return err
	}
	a.c.engine.UpdateSettings(cfg)

	loginErr := a.c.syncOpenAtLogin(prev.OpenAtLogin, &cfg)
	a.c.applyCommonSettingsEffects(prev, cfg)

	if patch.FocusGuard != nil {
		// Reset stale dwell/cooldown/snooze so updated guard rules take effect immediately without restart.
		a.c.guardEval.ClearSnooze()
	}
	if patch.AutoHide != nil {
		a.c.reevaluateAutoHide()
	}
	if patch.BreakGuide != nil {
		a.c.applyBreakGuideSettings(prev.BreakGuide, cfg.BreakGuide)
	}
	if patch.Automation != nil {
		a.c.applyAutomationSettings(cfg.Automation)
	}
	if patch.MediaSync != nil && a.c.media != nil {
		a.c.media.SetSettings(cfg.MediaSync)
	}

	if cfg.ActiveTheme != prev.ActiveTheme ||
		cfg.TimerMode != prev.TimerMode ||
		cfg.ActiveTag != prev.ActiveTag ||
		i18n.Resolve(cfg.Language) != i18n.Resolve(prev.Language) {
		a.c.refreshTray(a.c.engine.Snapshot())
	}

	a.c.publish(events.Event{Type: events.SettingsChanged, Snapshot: snapshotPtr(a.c.TimerSnapshot())})
	a.c.broadcast(nil, nil)
	return loginErr
}

func builtinFocusProfileDefaultName(id string) string {
	for _, p := range store.DefaultFocusProfiles() {
		if p.ID == id {
			return p.Name
		}
	}
	return ""
}

func focusProfileMenuLabel(locale string, p store.FocusProfile) string {
	name := p.Name
	if def := builtinFocusProfileDefaultName(p.ID); def != "" && p.Name == def {
		switch p.ID {
		case store.ProfileIDBuiltinCoding:
			name = i18n.T(locale, "menu.profile.coding")
		case store.ProfileIDBuiltinReading:
			name = i18n.T(locale, "menu.profile.reading")
		case store.ProfileIDBuiltinFlow:
			name = i18n.T(locale, "menu.profile.flow")
		}
	}
	suffix := fmt.Sprintf("%d/%d", p.FocusMinutes, p.ShortBreakMinutes)
	if p.TimerMode == store.TimerModeStopwatch {
		suffix = i18n.T(locale, "menu.profile.flowSuffix")
	}
	return name + " · " + suffix
}

func cloneFocusProfiles(in []store.FocusProfile) []store.FocusProfile {
	if in == nil {
		return nil
	}
	out := make([]store.FocusProfile, len(in))
	for i, p := range in {
		out[i] = p
		out[i].Ambient.Tracks = cloneMap(p.Ambient.Tracks)
	}
	return out
}

func (a *AppRPC) SaveFocusProfile(input store.FocusProfile) (store.FocusProfile, error) {
	if strings.TrimSpace(input.Name) == "" {
		return store.FocusProfile{}, fmt.Errorf("profile name is required")
	}

	a.c.mu.Lock()
	cfg := a.c.settings
	a.c.mu.Unlock()
	cfg.Profiles = cloneFocusProfiles(cfg.Profiles)

	id := strings.TrimSpace(input.ID)
	existing := make(map[string]int, len(cfg.Profiles))
	for i, p := range cfg.Profiles {
		existing[p.ID] = i
	}
	if id == "" {
		base := fmt.Sprintf("profile-%d", time.Now().UnixMilli())
		id = base
		for n := 2; ; n++ {
			if _, ok := existing[id]; !ok {
				break
			}
			id = fmt.Sprintf("%s-%d", base, n)
		}
		input.ID = id
	}
	saved := store.NormalizeFocusProfile(input)
	if saved.Name == "" || saved.ID == "" {
		return store.FocusProfile{}, fmt.Errorf("profile name is required")
	}

	if idx, ok := existing[saved.ID]; ok {
		cfg.Profiles[idx] = saved
	} else {
		if len(cfg.Profiles) >= 16 {
			return store.FocusProfile{}, fmt.Errorf("maximum of 16 focus profiles")
		}
		cfg.Profiles = append(cfg.Profiles, saved)
	}

	cfg, err := a.c.persistSettings(cfg)
	if err != nil {
		return store.FocusProfile{}, err
	}
	for _, p := range cfg.Profiles {
		if p.ID == saved.ID {
			saved = p
			break
		}
	}
	a.c.broadcast(nil, nil)
	return saved, nil
}

func (a *AppRPC) DeleteFocusProfile(id string) error {
	id = strings.TrimSpace(id)
	a.c.mu.Lock()
	cfg := a.c.settings
	a.c.mu.Unlock()

	next := make([]store.FocusProfile, 0, len(cfg.Profiles))
	for _, p := range cfg.Profiles {
		if p.ID != id {
			next = append(next, p)
		}
	}
	cfg.Profiles = next
	if cfg.ActiveProfileID == id {
		cfg.ActiveProfileID = ""
	}
	if _, err := a.c.persistSettings(cfg); err != nil {
		return err
	}
	a.c.broadcast(nil, nil)
	return nil
}

func (a *AppRPC) ApplyFocusProfile(id string) error {
	a.c.mu.Lock()
	prev := a.c.settings
	a.c.mu.Unlock()

	cfg, _, ok := store.ApplyFocusProfile(prev, id)
	if !ok {
		return fmt.Errorf("focus profile not found: %s", id)
	}
	cfg, err := a.c.persistSettings(cfg)
	if err != nil {
		return err
	}
	if a.c.guardEval != nil {
		a.c.guardEval.ClearSnooze()
	}
	if a.c.engine != nil {
		a.c.engine.UpdateSettings(cfg)
		a.c.refreshTray(a.c.engine.Snapshot())
	}
	a.c.broadcast(nil, nil)
	return nil
}

func (a *AppRPC) MoveWindowBy(dx, dy float64) {
	a.c.mu.Lock()
	win := a.c.petWin
	locked := a.c.windowState.Locked
	a.c.mu.Unlock()
	if win == nil || win.IsDestroyed() || locked {
		return
	}

	b := win.Bounds()
	nx := b.X + int(math.Round(dx))
	ny := b.Y + int(math.Round(dy))
	nx, ny = ClampDragPositionToDisplays(nx, ny, b.Width, b.Height, mygo.Screen.Displays())
	win.SetPosition(nx, ny)

	a.c.mu.Lock()
	a.c.windowState.X = nx
	a.c.windowState.Y = ny
	a.c.windowState.HasPosition = true
	a.c.mu.Unlock()
	a.c.scheduleWindowStateSave()
}

func (a *AppRPC) SetWindowPos(x, y float64) {
	a.c.mu.Lock()
	win := a.c.petWin
	a.c.mu.Unlock()
	if win == nil || win.IsDestroyed() {
		return
	}

	b := win.Bounds()
	nx, ny := ClampPositionToDisplays(int(math.Round(x)), int(math.Round(y)), b.Width, b.Height, mygo.Screen.Displays())
	win.SetPosition(nx, ny)

	a.c.mu.Lock()
	a.c.windowState.X = nx
	a.c.windowState.Y = ny
	a.c.windowState.HasPosition = true
	ws := a.c.windowState
	a.c.mu.Unlock()
	_ = a.c.store.SaveWindowState(ws)
	a.c.broadcast(nil, nil)
}

func (a *AppRPC) SetScale(scale float64) {
	if scale < 0.6 {
		scale = 0.6
	}
	if scale > 1.8 {
		scale = 1.8
	}
	scale = math.Round(scale*100) / 100

	a.c.mu.Lock()
	a.c.windowState.Scale = scale
	ws := a.c.windowState
	win := a.c.petWin
	a.c.mu.Unlock()

	if win != nil && !win.IsDestroyed() {
		a.c.resizePetWindowLocked(win, ws)
	}
	a.c.scheduleWindowStateSave()
	a.c.broadcast(nil, nil)
}

func (a *AppRPC) SetInputRegions(rects []InputRect) {
	valid := filterValidInputRects(rects)
	a.c.mu.Lock()
	if len(valid) > 0 {
		a.c.lastInputRegions = valid
	}
	win := a.c.petWin
	skip := a.c.windowState.ClickThrough || !a.c.vis.EffectiveVisible()
	a.c.mu.Unlock()
	if skip {
		return
	}
	a.c.applyPetInputRegions(win, valid)
}

func (a *AppRPC) ToggleLock() {
	a.c.toggleLock()
}

func (a *AppRPC) ToggleMiniMode() {
	a.c.toggleMiniMode()
}

func (a *AppRPC) ToggleClickThrough() {
	a.c.toggleClickThrough()
}

func (a *AppRPC) ResetPetPosition() {
	a.c.resetPetPosition()
}

func (a *AppRPC) OpenSettings() {
	a.c.openSettings()
}

func (a *AppRPC) OpenSettingsTarget(target string) {
	a.c.openSettingsTarget(target)
}

func (a *AppRPC) OpenNoteFlyout(anchor InputRect) {
	a.c.openFlyout(&a.c.noteFlyout, &a.c.taskFlyout, anchor, "/#/note", 276, 108)
}

func (a *AppRPC) CloseNoteFlyout() {
	a.c.closeFlyout(&a.c.noteFlyout)
}

func (a *AppRPC) OpenTaskFlyout(anchor InputRect) {
	a.c.openFlyout(&a.c.taskFlyout, &a.c.noteFlyout, anchor, "/#/tasks", 320, 380)
}

func (a *AppRPC) CloseTaskFlyout() {
	a.c.closeFlyout(&a.c.taskFlyout)
}

func (a *AppRPC) AddTask(input store.TaskInput) error {
	_, err := a.c.AddTask(input)
	return err
}

func (a *AppRPC) UpdateTask(id string, patch store.TaskPatch) error {
	return a.c.UpdateTask(id, patch)
}

func (a *AppRPC) ToggleTaskDone(id string) error {
	return a.c.ToggleTaskDone(id)
}

func (a *AppRPC) DeleteTask(id string) error {
	if _, _, err := a.c.store.DeleteTask(id); err != nil {
		return err
	}
	a.c.broadcast(nil, nil)
	return nil
}

func (a *AppRPC) ReorderTasks(ids []string) error {
	if _, err := a.c.store.ReorderTasks(ids); err != nil {
		return err
	}
	a.c.broadcast(nil, nil)
	return nil
}

func (a *AppRPC) ClearCompletedTasks() error {
	if _, _, err := a.c.store.ClearCompletedTasks(); err != nil {
		return err
	}
	a.c.broadcast(nil, nil)
	return nil
}

func (a *AppRPC) SelectActiveTask(id string) error {
	return a.c.SelectActiveTask(id)
}

func (c *Controller) withSettingsWin(fn func(*mygo.Window)) {
	c.mu.Lock()
	win := c.settingsWin
	c.mu.Unlock()
	if win != nil && !win.IsDestroyed() {
		fn(win)
	}
}

func (a *AppRPC) SettingsMinimize()       { a.c.withSettingsWin((*mygo.Window).Minimize) }
func (a *AppRPC) SettingsToggleMaximize() { a.c.withSettingsWin((*mygo.Window).ToggleMaximize) }
func (a *AppRPC) SettingsClose()          { a.c.withSettingsWin((*mygo.Window).Close) }

func (a *AppRPC) OpenThemesDir() error {
	return openDir(a.c.userThemesDir)
}

func (a *AppRPC) ImportThemeZip() ImportThemeResult {
	a.c.mu.Lock()
	parent := a.c.settingsWin
	locale := i18n.Resolve(a.c.settings.Language)
	a.c.mu.Unlock()

	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: parent,
		Title:  i18n.T(locale, "dialog.importTheme.title"),
		Filters: []mygo.FileFilter{
			{Name: i18n.T(locale, "dialog.importTheme.filter"), Extensions: []string{"zip"}},
		},
	})
	if err != nil {
		return ImportThemeResult{OK: false, Message: err.Error()}
	}
	if len(paths) == 0 || paths[0] == "" {
		return ImportThemeResult{OK: false, Canceled: true}
	}

	imported, err := a.c.themeMgr.ImportThemeZipLocalized(paths[0], locale)
	if err != nil {
		return ImportThemeResult{OK: false, Message: err.Error()}
	}

	activeTheme := ""
	if len(imported) > 0 {
		activeTheme = imported[0]
		a.c.mu.Lock()
		a.c.settings.ActiveTheme = activeTheme
		cfg := a.c.settings
		a.c.mu.Unlock()
		_ = a.c.store.SaveSettings(cfg)
		a.c.refreshTray(a.c.engine.Snapshot())
	}

	a.c.broadcast(nil, nil)
	return ImportThemeResult{
		OK:          true,
		Imported:    imported,
		ActiveTheme: activeTheme,
		Message:     i18n.T(locale, "dialog.importTheme.success", len(imported)),
	}
}

func customAudioContentType(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".ogg":
		return "audio/ogg"
	case ".flac":
		return "audio/flac"
	default:
		return ""
	}
}

func inspectCustomAudio(path string) (code int, info os.FileInfo) {
	if strings.TrimSpace(path) == "" {
		return http.StatusNotFound, nil
	}
	if !store.IsAllowedCustomAudioExt(path) {
		return http.StatusBadRequest, nil
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() || !st.Mode().IsRegular() {
		return http.StatusNotFound, nil
	}
	if st.Size() > maxCustomAudioBytes {
		return http.StatusRequestEntityTooLarge, st
	}
	return 0, st
}

func customAudioMissing(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	code, _ := inspectCustomAudio(path)
	return code != 0
}

func (a *AppRPC) SelectCustomAmbientAudio() CustomAudioResult {
	a.c.mu.Lock()
	parent := a.c.settingsWin
	locale := i18n.Resolve(a.c.settings.Language)
	a.c.mu.Unlock()

	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: parent,
		Title:  i18n.T(locale, "dialog.customAudio.title"),
		Filters: []mygo.FileFilter{
			{Name: i18n.T(locale, "dialog.customAudio.filter"), Extensions: []string{"mp3", "wav", "ogg", "flac"}},
		},
	})
	if err != nil {
		return CustomAudioResult{OK: false, Message: err.Error()}
	}
	if len(paths) == 0 || paths[0] == "" {
		return CustomAudioResult{OK: false, Canceled: true}
	}

	selected := paths[0]
	code, info := inspectCustomAudio(selected)
	switch code {
	case http.StatusBadRequest:
		return CustomAudioResult{OK: false, Message: i18n.T(locale, "dialog.customAudio.invalidExt")}
	case http.StatusRequestEntityTooLarge:
		return CustomAudioResult{OK: false, Message: i18n.T(locale, "dialog.customAudio.tooLarge")}
	case http.StatusNotFound:
		return CustomAudioResult{OK: false, Message: i18n.T(locale, "dialog.customAudio.unreadable")}
	}
	if info == nil {
		return CustomAudioResult{OK: false, Message: i18n.T(locale, "dialog.customAudio.unreadable")}
	}

	a.c.mu.Lock()
	cfg := a.c.settings
	a.c.mu.Unlock()
	cfg.Ambient.CustomTrackPath = selected
	cfg.Ambient.CustomTrackName = filepath.Base(selected)
	if cfg.Ambient.CustomTrackVolume <= 0.005 {
		cfg.Ambient.CustomTrackVolume = 0.6
	}
	cfg, err = a.c.persistSettings(cfg)
	if err != nil {
		return CustomAudioResult{OK: false, Message: err.Error()}
	}

	a.c.broadcast(nil, nil)
	return CustomAudioResult{
		OK:      true,
		Path:    cfg.Ambient.CustomTrackPath,
		Name:    cfg.Ambient.CustomTrackName,
		Message: i18n.T(locale, "dialog.customAudio.selected"),
	}
}

func (c *Controller) CustomAudioHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		c.mu.Lock()
		path := c.settings.Ambient.CustomTrackPath
		c.mu.Unlock()

		code, info := inspectCustomAudio(path)
		if code != 0 {
			http.Error(w, http.StatusText(code), code)
			return
		}
		ctype := customAudioContentType(path)
		if ctype == "" {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
			return
		}

		f, err := os.Open(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()

		w.Header().Set("Content-Type", ctype)
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, info.Name(), info.ModTime(), f)
	})
}

func (a *AppRPC) ExportCSV() ExportCSVResult {
	a.c.mu.Lock()
	parent := a.c.settingsWin
	locale := i18n.Resolve(a.c.settings.Language)
	a.c.mu.Unlock()

	defaultName := fmt.Sprintf("maidoro-records-%s.csv", time.Now().Format("20060102"))
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      parent,
		Title:       i18n.T(locale, "dialog.exportCSV.title"),
		DefaultPath: defaultName,
		Filters: []mygo.FileFilter{
			{Name: i18n.T(locale, "dialog.exportCSV.filter"), Extensions: []string{"csv"}},
		},
	})
	if err != nil {
		return ExportCSVResult{Ok: false, Message: err.Error()}
	}
	if path == "" {
		return ExportCSVResult{Ok: false, Canceled: true}
	}
	if err := a.c.store.ExportCSVToFile(path); err != nil {
		return ExportCSVResult{Ok: false, Message: err.Error()}
	}
	return ExportCSVResult{Ok: true, Path: path, Message: i18n.T(locale, "dialog.exportCSV.success")}
}

func (a *AppRPC) ExportBackupJSON() BackupResult {
	a.c.mu.Lock()
	parent := a.c.settingsWin
	locale := i18n.Resolve(a.c.settings.Language)
	a.c.mu.Unlock()

	defaultName := fmt.Sprintf("maidoro-backup-%s.json", time.Now().Format("20060102"))
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      parent,
		Title:       i18n.T(locale, "dialog.exportBackup.title"),
		DefaultPath: defaultName,
		Filters: []mygo.FileFilter{
			{Name: i18n.T(locale, "dialog.exportBackup.filter"), Extensions: []string{"json"}},
		},
	})
	if err != nil {
		return BackupResult{Ok: false, Message: err.Error()}
	}
	if path == "" {
		return BackupResult{Ok: false, Canceled: true}
	}
	count, err := a.c.store.ExportBackupToFile(path)
	if err != nil {
		return BackupResult{Ok: false, Message: err.Error()}
	}
	return BackupResult{
		Ok:      true,
		Path:    path,
		Count:   count,
		Message: i18n.T(locale, "dialog.exportBackup.success", count),
	}
}

func (a *AppRPC) ImportBackupJSON(mode string) BackupResult {
	if mode != "replace" {
		mode = "merge"
	}
	a.c.mu.Lock()
	parent := a.c.settingsWin
	prevCfg := a.c.settings
	locale := i18n.Resolve(prevCfg.Language)
	a.c.mu.Unlock()

	title := i18n.T(locale, "dialog.importBackup.merge")
	if mode == "replace" {
		title = i18n.T(locale, "dialog.importBackup.replace")
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: parent,
		Title:  title,
		Filters: []mygo.FileFilter{
			{Name: i18n.T(locale, "dialog.exportBackup.filter"), Extensions: []string{"json"}},
		},
	})
	if err != nil {
		return BackupResult{Ok: false, Message: err.Error()}
	}
	if len(paths) == 0 || paths[0] == "" {
		return BackupResult{Ok: false, Canceled: true}
	}

	res, err := a.c.store.RestoreBackupFromFileLocalized(paths[0], mode, locale)
	if err != nil {
		return BackupResult{Ok: false, Message: err.Error()}
	}

	cfg := res.Settings
	a.c.mu.Lock()
	a.c.settings = cfg
	a.c.windowState = res.WindowState
	win := a.c.petWin
	a.c.mu.Unlock()
	_ = a.c.syncOpenAtLogin(prevCfg.OpenAtLogin, &cfg)

	newLocale := i18n.Resolve(cfg.Language)
	a.c.engine.UpdateSettings(cfg)
	a.c.guardEval.ClearSnooze()
	a.c.reevaluateAutoHide()
	a.c.applyBreakGuideSettings(prevCfg.BreakGuide, cfg.BreakGuide)
	a.c.applyAutomationSettings(cfg.Automation)
	if a.c.media != nil {
		a.c.media.SetSettings(cfg.MediaSync)
	}
	if a.c.plugins != nil {
		a.c.plugins.SyncEnabledIDs(cfg.Plugins.EnabledIDs)
	}
	a.c.applyCommonSettingsEffects(prevCfg, cfg)
	if win != nil && !win.IsDestroyed() {
		a.c.resizePetWindowLocked(win, res.WindowState)
		win.SetIgnoreMouseEvents(res.WindowState.ClickThrough)
	}
	if !res.WindowState.ClickThrough {
		a.c.reapplyPetInputRegions()
	}
	a.c.syncMilestoneBaseline()
	a.c.refreshTray(a.c.engine.Snapshot())
	a.c.broadcast(nil, nil)

	msg := i18n.T(newLocale, "dialog.importBackup.merged", res.AddedCount, res.RecordCount)
	if mode == "replace" {
		msg = i18n.T(newLocale, "dialog.importBackup.replaced", res.RecordCount)
	}
	return BackupResult{
		Ok:      true,
		Path:    paths[0],
		Count:   res.RecordCount,
		Added:   res.AddedCount,
		Message: msg,
	}
}

func (a *AppRPC) Poke() {
	a.c.mu.Lock()
	activeTheme := a.c.settings.ActiveTheme
	bondLevel := a.c.lastBondLevel
	locale := i18n.Resolve(a.c.settings.Language)
	a.c.mu.Unlock()

	now := time.Now()
	dlg := a.c.pickDialogue(activeTheme, "poke", locale, bondLevel, now)
	if dlg == nil {
		dlg = a.c.newDialogue("poke", i18n.T(locale, "dialogue.poke.fallback"), now)
	}
	a.c.broadcast(dlg, nil)
}

func (a *AppRPC) ShowContextMenu(x, y float64) {
	a.c.mu.Lock()
	win := a.c.petWin
	ws := a.c.windowState
	activeThemeID := a.c.settings.ActiveTheme
	isStopwatchSetting := a.c.settings.TimerMode == store.TimerModeStopwatch
	ambientCfg := a.c.settings.Ambient
	focusGuardCfg := a.c.settings.FocusGuard
	clickThroughHotkey := a.c.settings.HotkeyClickThrough
	locale := i18n.Resolve(a.c.settings.Language)
	profiles := append([]store.FocusProfile(nil), a.c.settings.Profiles...)
	activeProfileID := a.c.settings.ActiveProfileID
	a.c.mu.Unlock()
	if win == nil || win.IsDestroyed() {
		return
	}
	defaultScale := a.c.themeMgr.Get(activeThemeID).DefaultScale
	if defaultScale < 0.6 || defaultScale > 1.8 {
		defaultScale = 1.0
	}
	curScale := ws.Scale
	if curScale < 0.6 || curScale > 1.8 {
		curScale = defaultScale
	}
	scalePresets := []struct {
		label string
		value float64
	}{
		{i18n.T(locale, "menu.scale.small"), 0.75},
		{i18n.T(locale, "menu.scale.standard"), 1.0},
		{i18n.T(locale, "menu.scale.large"), 1.25},
		{i18n.T(locale, "menu.scale.xlarge"), 1.5},
	}
	scaleSubmenu := make([]*mygo.MenuItem, 0, len(scalePresets)+2)
	for _, p := range scalePresets {
		val := p.value
		scaleSubmenu = append(scaleSubmenu, &mygo.MenuItem{
			Label:   p.label,
			Type:    mygo.MenuItemRadio,
			Checked: math.Abs(curScale-val) < 0.025,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.SetScale(val) },
		})
	}
	scaleSubmenu = append(scaleSubmenu,
		mygo.Separator(),
		&mygo.MenuItem{
			Label: i18n.T(locale, "menu.scale.resetDefault", int(math.Round(defaultScale*100))),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.SetScale(defaultScale) },
		},
	)

	snap := a.c.engine.Snapshot()
	toggleLabel := trayToggleLabel(locale, snap)

	canFinishStopwatch := snap.Mode == timer.ModeStopwatch &&
		snap.Phase == timer.PhaseFocus &&
		(snap.State == timer.StateFocus || snap.State == timer.StatePaused)
	canExtendFocus := snap.Mode == timer.ModeCountdown &&
		snap.Phase == timer.PhaseFocus &&
		(snap.State == timer.StateFocus || snap.State == timer.StatePaused)
	canFinishOvertime := snap.Overtime &&
		snap.Phase == timer.PhaseFocus &&
		(snap.State == timer.StateFocus || snap.State == timer.StatePaused)

	items := []*mygo.MenuItem{
		{
			Label: toggleLabel,
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.TimerToggle() },
		},
	}
	if canExtendFocus {
		items = append(items, &mygo.MenuItem{
			Label: i18n.T(locale, "menu.extend5Min"),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.engine.Extend(5) },
		})
	}
	if canFinishStopwatch || canFinishOvertime {
		items = append(items, &mygo.MenuItem{
			Label: i18n.T(locale, "tray.finishFlow"),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.engine.Finish() },
		})
	}
	if snap.State != timer.StateIdle {
		items = append(items,
			&mygo.MenuItem{
				Label: skipPhaseMenuLabel(locale, snap),
				Click: func(*mygo.MenuItem, *mygo.Window) { a.c.TimerSkip() },
			},
			&mygo.MenuItem{
				Label: i18n.T(locale, "tray.resetPhase"),
				Click: func(*mygo.MenuItem, *mygo.Window) { a.c.TimerReset() },
			},
		)
	}
	items = append(items, mygo.Separator())
	if len(profiles) > 0 {
		profilesSubmenu := make([]*mygo.MenuItem, 0, len(profiles))
		for _, p := range profiles {
			profID := p.ID
			profilesSubmenu = append(profilesSubmenu, &mygo.MenuItem{
				Label:   focusProfileMenuLabel(locale, p),
				Type:    mygo.MenuItemRadio,
				Checked: p.ID == activeProfileID,
				Click:   func(*mygo.MenuItem, *mygo.Window) { _ = a.ApplyFocusProfile(profID) },
			})
		}
		items = append(items, &mygo.MenuItem{
			Label:   i18n.T(locale, "menu.focusProfiles"),
			Submenu: profilesSubmenu,
		})
	}
	timerModeSubmenu := []*mygo.MenuItem{
		{
			Label:   i18n.T(locale, "menu.modeCountdown"),
			Type:    mygo.MenuItemRadio,
			Checked: !isStopwatchSetting,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				mode := store.TimerModeCountdown
				_ = a.UpdateSettings(SettingsPatch{TimerMode: &mode})
			},
		},
		{
			Label:   i18n.T(locale, "menu.modeStopwatch"),
			Type:    mygo.MenuItemRadio,
			Checked: isStopwatchSetting,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				mode := store.TimerModeStopwatch
				_ = a.UpdateSettings(SettingsPatch{TimerMode: &mode})
			},
		},
	}
	ambientPresets := []struct {
		labelKey string
		tracks   map[string]float64
	}{
		{
			labelKey: "menu.ambientPreset.rainyStudy",
			tracks:   map[string]float64{"rain": 0.7, "fireplace": 0, "wind": 0.25, "cafe": 0, "pink": 0},
		},
		{
			labelKey: "menu.ambientPreset.cozyCabin",
			tracks:   map[string]float64{"rain": 0.4, "fireplace": 0.72, "wind": 0, "cafe": 0, "pink": 0},
		},
		{
			labelKey: "menu.ambientPreset.quietCafe",
			tracks:   map[string]float64{"rain": 0, "fireplace": 0, "wind": 0, "cafe": 0.65, "pink": 0.22},
		},
	}
	ambientSubmenu := make([]*mygo.MenuItem, 0, len(ambientPresets)+2)
	ambientSubmenu = append(ambientSubmenu,
		&mygo.MenuItem{
			Label:   i18n.T(locale, "menu.ambientToggle"),
			Type:    mygo.MenuItemCheckbox,
			Checked: ambientCfg.Enabled,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				next := ambientCfg
				next.Enabled = !ambientCfg.Enabled
				_ = a.UpdateSettings(SettingsPatch{Ambient: &next})
			},
		},
		mygo.Separator(),
	)
	for _, preset := range ambientPresets {
		presetTracks := preset.tracks
		matched := ambientCfg.Enabled
		if matched {
			for k, want := range presetTracks {
				if math.Abs(ambientCfg.Tracks[k]-want) >= 0.03 {
					matched = false
					break
				}
			}
		}
		ambientSubmenu = append(ambientSubmenu, &mygo.MenuItem{
			Label:   i18n.T(locale, preset.labelKey),
			Type:    mygo.MenuItemRadio,
			Checked: matched,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				next := ambientCfg
				next.Enabled = true
				if next.Master <= 0.01 {
					next.Master = 0.55
				}
				next.Tracks = make(map[string]float64, len(presetTracks))
				for k, v := range presetTracks {
					next.Tracks[k] = v
				}
				_ = a.UpdateSettings(SettingsPatch{Ambient: &next})
			},
		})
	}
	items = append(items,
		&mygo.MenuItem{
			Label:   i18n.T(locale, "menu.timerMode"),
			Submenu: timerModeSubmenu,
		},
		&mygo.MenuItem{
			Label:   i18n.T(locale, "menu.ambientNoise"),
			Submenu: ambientSubmenu,
		},
		&mygo.MenuItem{
			Label:   i18n.T(locale, "menu.focusGuard"),
			Type:    mygo.MenuItemCheckbox,
			Checked: focusGuardCfg.Enabled,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				next := focusGuardCfg
				next.Enabled = !focusGuardCfg.Enabled
				_ = a.UpdateSettings(SettingsPatch{FocusGuard: &next})
			},
		},
	)
	if focusGuardCfg.Enabled && snap.State == timer.StateFocus {
		snoozed := a.c.guardEval.IsSnoozed()
		items = append(items, &mygo.MenuItem{
			Label:   i18n.T(locale, "menu.snoozeGuard"),
			Type:    mygo.MenuItemCheckbox,
			Checked: snoozed,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if snoozed {
					a.c.guardEval.ClearSnooze()
					a.c.broadcast(nil, nil)
				} else {
					a.SnoozeFocusGuard()
				}
			},
		})
	}
	items = append(items,
		mygo.Separator(),
		&mygo.MenuItem{
			Label:   i18n.T(locale, "menu.lockPosSize"),
			Type:    mygo.MenuItemCheckbox,
			Checked: ws.Locked,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.c.toggleLock() },
		},
		&mygo.MenuItem{
			Label:   i18n.T(locale, "menu.miniMode"),
			Type:    mygo.MenuItemCheckbox,
			Checked: ws.MiniMode,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.c.toggleMiniMode() },
		},
		&mygo.MenuItem{
			Label:   i18n.T(locale, "menu.petSize", int(math.Round(curScale*100))),
			Submenu: scaleSubmenu,
		},
		&mygo.MenuItem{
			Label: i18n.T(locale, "tray.resetPosition"),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.resetPetPosition() },
		},
		&mygo.MenuItem{
			Label:   clickThroughMenuLabel(locale, clickThroughHotkey),
			Type:    mygo.MenuItemCheckbox,
			Checked: ws.ClickThrough,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.c.toggleClickThrough() },
		},
		mygo.Separator(),
		&mygo.MenuItem{
			Label: i18n.T(locale, "tray.settingsAndStats"),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.openSettings() },
		},
		&mygo.MenuItem{
			Label: i18n.T(locale, "tray.hidePet"),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.togglePetVisibility() },
		},
		mygo.Separator(),
		&mygo.MenuItem{
			Label: i18n.T(locale, "tray.quit"),
			Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() },
		},
	)

	menu := mygo.NewMenu(items)

	menu.PopupAt(win, int(math.Round(x)), int(math.Round(y)))
}

func (a *AppRPC) MotionDebugCommand(cmd json.RawMessage) {
	var parsed struct {
		Action string `json:"action"`
		RunID  string `json:"runId"`
	}
	_ = json.Unmarshal(cmd, &parsed)
	if parsed.Action == "run-scenario" {
		a.c.mu.Lock()
		visible := a.c.vis.EffectiveVisible()
		locale := i18n.Resolve(a.c.settings.Language)
		a.c.mu.Unlock()
		if !visible {
			payload, err := json.Marshal(map[string]any{
				"ok":     false,
				"runId":  parsed.RunID,
				"reason": i18n.T(locale, "motion.petHidden"),
			})
			if err == nil {
				_ = motionReportEvent.Broadcast(json.RawMessage(payload))
			}
			return
		}
	}
	_ = motionCommandEvent.Broadcast(cmd)
}

func (a *AppRPC) MotionDebugReport(report json.RawMessage) {
	_ = motionReportEvent.Broadcast(report)
}

func (a *AppRPC) Quit() {
	mygo.App.Quit()
}
