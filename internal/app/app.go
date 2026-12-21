package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"maidoro/internal/assets"
	"maidoro/internal/guard"
	"maidoro/internal/store"
	"maidoro/internal/theme"
	"maidoro/internal/timer"
)

// stateUpdateEvent is the typed MyGo event pushed to all windows as "state:update".
var stateUpdateEvent = mygo.NewEvent[AppStatePayload]("state:update")

// motionCommandEvent and motionReportEvent bridge Settings motion debug panel and the live Pet window.
var motionCommandEvent = mygo.NewEvent[json.RawMessage]("motion:command")
var motionReportEvent = mygo.NewEvent[json.RawMessage]("motion:report")

// SettingsPatch mirrors frontend SettingsPatch (all fields optional pointers).
type SettingsPatch struct {
	FocusMinutes          *int      `json:"focusMinutes,omitempty"`
	ShortBreakMinutes     *int      `json:"shortBreakMinutes,omitempty"`
	LongBreakMinutes      *int      `json:"longBreakMinutes,omitempty"`
	RoundsBeforeLongBreak *int      `json:"roundsBeforeLongBreak,omitempty"`
	AutoStartBreak        *bool     `json:"autoStartBreak,omitempty"`
	AutoStartFocus        *bool     `json:"autoStartFocus,omitempty"`
	SoundEnabled          *bool     `json:"soundEnabled,omitempty"`
	SoundVolume           *float64  `json:"soundVolume,omitempty"`
	ActiveTheme           *string   `json:"activeTheme,omitempty"`
	OpenAtLogin           *bool     `json:"openAtLogin,omitempty"`
	HotkeyToggle          *string   `json:"hotkeyToggle,omitempty"`
	HotkeyVisibility      *string   `json:"hotkeyVisibility,omitempty"`
	HotkeyClickThrough    *string   `json:"hotkeyClickThrough,omitempty"`
	TimerMode             *string                `json:"timerMode,omitempty"`
	Tags                  *[]string              `json:"tags,omitempty"`
	ActiveTag             *string                `json:"activeTag,omitempty"`
	ActiveNote            *string                `json:"activeNote,omitempty"`
	Appearance            *string                   `json:"appearance,omitempty"`
	Ambient               *store.AmbientSettings    `json:"ambient,omitempty"`
	FocusGuard            *store.FocusGuardSettings `json:"focusGuard,omitempty"`
	DailyGoalMinutes      *int                      `json:"dailyGoalMinutes,omitempty"`
	WellnessReminders     *bool                     `json:"wellnessReminders,omitempty"`
	WheelScaleMode        *string                   `json:"wheelScaleMode,omitempty"`
	PetOpacity            *float64                  `json:"petOpacity,omitempty"`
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

// AppStatePayload is the unified state object for GetBootstrap and state:update.
type AppStatePayload struct {
	Timer        timer.Snapshot     `json:"timer"`
	Settings     store.Settings     `json:"settings"`
	WindowState  store.WindowState  `json:"windowState"`
	ActiveTheme  theme.Manifest     `json:"activeTheme"`
	Themes       []theme.Summary    `json:"themes"`
	Stats        store.StatsSummary `json:"stats"`
	Dialogue      *DialogueEvent     `json:"dialogue,omitempty"`
	Sound         *SoundEvent        `json:"sound,omitempty"`
	ThemeVersion  int64              `json:"themeVersion"`
	EffectiveDark bool               `json:"effectiveDark"`
	GuardSnoozed  bool               `json:"guardSnoozed"`
	PetVisible    bool               `json:"petVisible"`
}

// Controller orchestrates Maidoro's windows, tray, timer, store, theme manager, and lifecycle.
type Controller struct {
	store          *store.Store
	themeMgr       *theme.Manager
	engine         *timer.Engine
	guardEval      *guard.Evaluator
	windowProvider guard.WindowProvider
	userThemesDir  string

	mu             sync.Mutex
	settings       store.Settings
	windowState    store.WindowState
	petVisible     bool
	lastBondLevel        int
	pendingLevelUp       *store.BondSummary
	lastGoalAchievedDate string
	pendingGoalReached   bool

	petWin      *mygo.Window
	settingsWin *mygo.Window
	noteFlyout  *mygo.Window

	tray            *mygo.Tray
	trayToggleItem  *mygo.MenuItem
	trayVisibleItem *mygo.MenuItem
	trayClickItem   *mygo.MenuItem
	lastTrayIconKey string
	lastTrayTip     string

	ctx                context.Context
	cancel             context.CancelFunc
	releaseKeepRunning func()
	offThemeUpdated    func()

	savePosMu    sync.Mutex
	savePosTimer *time.Timer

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
		petVisible:           true,
		lastBondLevel:        initialBond.Level,
		lastGoalAchievedDate: initialGoalDate,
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

// Start runs inside mygo.App.WhenReady on the main thread.
func (c *Controller) Start() {
	c.ctx, c.cancel = context.WithCancel(context.Background())

	c.releaseKeepRunning = mygo.Power.KeepRunning("Maidoro Pomodoro Timer")
	mygo.Power.OnSuspend(func() {
		// Nothing to stop; wallDeadline handles elapsed sleep time on resume.
	})
	mygo.Power.OnResume(func() {
		c.engine.HandleResume(time.Now())
	})

	c.createPetWindow()
	c.createTray()
	c.registerHotkeys()

	c.offThemeUpdated = mygo.Theme.OnUpdated(func() {
		c.broadcast(nil, nil)
	})

	// Keep Windows registry Run entry strictly in sync with settings.json.
	c.mu.Lock()
	openAtLogin := c.settings.OpenAtLogin
	c.mu.Unlock()
	if mygo.App.OpenAtLogin() != openAtLogin {
		if err := mygo.App.SetOpenAtLogin(openAtLogin); err != nil {
			log.Printf("maidoro: sync open-at-login(%v): %v", openAtLogin, err)
		}
	}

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
	if c.cancel != nil {
		c.cancel()
	}
	c.flushWindowStateSave()
	mygo.GlobalShortcut.UnregisterAll()
	if c.releaseKeepRunning != nil {
		c.releaseKeepRunning()
		c.releaseKeepRunning = nil
	}
	if c.offThemeUpdated != nil {
		c.offThemeUpdated()
		c.offThemeUpdated = nil
	}
	c.mu.Lock()
	tray := c.tray
	c.tray = nil
	c.trayToggleItem = nil
	c.trayVisibleItem = nil
	c.trayClickItem = nil
	c.mu.Unlock()
	if tray != nil {
		tray.Destroy()
	}
}

// OnSecondInstance brings the pet window back into view when launched again.
func (c *Controller) OnSecondInstance() {
	c.showPetWindow()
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

	win.OnReadyToShow(func() {
		win.Show()
		c.mu.Lock()
		c.petVisible = true
		activeTheme := c.settings.ActiveTheme
		bondLevel := c.lastBondLevel
		c.mu.Unlock()
		c.refreshTray(c.engine.Snapshot())
		var greeting *DialogueEvent
		if text := c.themeMgr.PickDialogueWithContext(activeTheme, "greeting", theme.DialogueContext{
			Now:       time.Now(),
			BondLevel: bondLevel,
		}); text != "" {
			greeting = &DialogueEvent{
				ID:        c.nextID("dlg"),
				Trigger:   "greeting",
				Text:      text,
				Timestamp: time.Now().UnixMilli(),
			}
		}
		c.broadcast(greeting, nil)
	})

	win.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting {
			e.PreventDefault()
			win.Hide()
			c.mu.Lock()
			c.petVisible = false
			c.mu.Unlock()
			c.refreshTray(c.engine.Snapshot())
			c.broadcast(nil, nil)
		}
	})

	c.mu.Lock()
	c.petWin = win
	c.mu.Unlock()
}

func (c *Controller) createTray() {
	c.trayToggleItem = &mygo.MenuItem{
		Label: "开始专注",
		Click: func(*mygo.MenuItem, *mygo.Window) {
			c.engine.Toggle()
		},
	}
	skipItem := &mygo.MenuItem{
		Label: "跳过当前阶段",
		Click: func(*mygo.MenuItem, *mygo.Window) {
			c.engine.Skip()
		},
	}
	c.trayVisibleItem = &mygo.MenuItem{
		Label: "隐藏桌宠",
		Click: func(*mygo.MenuItem, *mygo.Window) {
			c.togglePetVisibility()
		},
	}
	c.mu.Lock()
	clickThrough := c.windowState.ClickThrough
	c.mu.Unlock()
	c.trayClickItem = &mygo.MenuItem{
		Label:   "点击穿透",
		Type:    mygo.MenuItemCheckbox,
		Checked: clickThrough,
		Click: func(*mygo.MenuItem, *mygo.Window) {
			c.toggleClickThrough()
		},
	}
	resetPosItem := &mygo.MenuItem{
		Label: "重置桌宠位置",
		Click: func(*mygo.MenuItem, *mygo.Window) {
			c.resetPetPosition()
		},
	}
	settingsItem := &mygo.MenuItem{
		Label: "设置与统计…",
		Click: func(*mygo.MenuItem, *mygo.Window) {
			c.openSettings()
		},
	}
	quitItem := &mygo.MenuItem{
		Label: "退出 Maidoro",
		Click: func(*mygo.MenuItem, *mygo.Window) {
			mygo.App.Quit()
		},
	}

	menu := mygo.NewMenu([]*mygo.MenuItem{
		c.trayToggleItem,
		skipItem,
		mygo.Separator(),
		c.trayVisibleItem,
		resetPosItem,
		c.trayClickItem,
		mygo.Separator(),
		settingsItem,
		mygo.Separator(),
		quitItem,
	})

	c.mu.Lock()
	activeTheme := c.settings.ActiveTheme
	c.mu.Unlock()

	trayIcon := assets.TrayIdle
	if b, ok := c.themeMgr.TrayIconBytes(activeTheme, "idle"); ok {
		trayIcon = b
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "maidoro-tray",
		Icon:    trayIcon,
		ToolTip: "Maidoro · 待机",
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
	c.lastTrayIconKey = fmt.Sprintf("%s:%d:idle", activeTheme, c.themeMgr.Version())
	c.mu.Unlock()
	c.refreshTray(c.engine.Snapshot())
}

func (c *Controller) refreshTray(snap timer.Snapshot) {
	var iconKey string
	var iconBytes []byte
	var statusLabel string
	var toggleLabel string

	switch snap.State {
	case timer.StateFocus:
		iconKey = "focus"
		iconBytes = assets.TrayFocus
		if snap.Mode == timer.ModeStopwatch {
			statusLabel = "心流中"
		} else {
			statusLabel = "专注中"
		}
		toggleLabel = "暂停"
	case timer.StateShortBreak:
		iconKey = "break"
		iconBytes = assets.TrayBreak
		statusLabel = "短休息"
		toggleLabel = "暂停"
	case timer.StateLongBreak:
		iconKey = "break"
		iconBytes = assets.TrayBreak
		statusLabel = "长休息"
		toggleLabel = "暂停"
	case timer.StatePaused:
		iconKey = "paused"
		iconBytes = assets.TrayPaused
		statusLabel = "已暂停"
		toggleLabel = "继续"
	default:
		iconKey = "idle"
		iconBytes = assets.TrayIdle
		statusLabel = "待机"
		if snap.NextPhase == timer.PhaseFocus {
			if snap.Mode == timer.ModeStopwatch {
				toggleLabel = "开始心流"
			} else {
				toggleLabel = "开始专注"
			}
		} else {
			toggleLabel = "开始休息"
		}
	}

	displaySec := snap.RemainingSeconds
	if snap.Mode == timer.ModeStopwatch {
		displaySec = snap.ElapsedSeconds
	}
	tip := fmt.Sprintf("Maidoro · %s %s", statusLabel, formatMMSS(displaySec))
	if snap.ActiveTag != "" && snap.Phase == timer.PhaseFocus {
		tip += " · #" + snap.ActiveTag
	}
	themeVer := c.themeMgr.Version()

	c.mu.Lock()
	tray := c.tray
	if tray == nil {
		c.mu.Unlock()
		return
	}
	activeTheme := c.settings.ActiveTheme
	visible := c.petVisible
	clickThrough := c.windowState.ClickThrough
	toggleItem := c.trayToggleItem
	visibleItem := c.trayVisibleItem
	clickItem := c.trayClickItem

	fullIconKey := fmt.Sprintf("%s:%d:%s", activeTheme, themeVer, iconKey)
	iconChanged := fullIconKey != c.lastTrayIconKey
	if iconChanged {
		c.lastTrayIconKey = fullIconKey
	}
	tipChanged := tip != c.lastTrayTip
	if tipChanged {
		c.lastTrayTip = tip
	}
	c.mu.Unlock()

	if iconChanged {
		if b, ok := c.themeMgr.TrayIconBytes(activeTheme, iconKey); ok {
			iconBytes = b
		}
		_ = tray.SetIcon(iconBytes, false)
	}
	if tipChanged {
		tray.SetToolTip(tip)
	}
	if toggleItem != nil {
		toggleItem.SetLabel(toggleLabel)
	}
	if visibleItem != nil {
		if visible {
			visibleItem.SetLabel("隐藏桌宠")
		} else {
			visibleItem.SetLabel("显示桌宠")
		}
	}
	if clickItem != nil {
		clickItem.SetChecked(clickThrough)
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

	reg(cfg.HotkeyToggle, "maidoro-toggle", "Maidoro 开始/暂停", func() {
		c.engine.Toggle()
	})
	reg(cfg.HotkeyVisibility, "maidoro-visibility", "Maidoro 显示/隐藏桌宠", func() {
		c.togglePetVisibility()
	})
	reg(cfg.HotkeyClickThrough, "maidoro-click-through", "Maidoro 点击穿透开关", func() {
		c.toggleClickThrough()
	})
}

func (c *Controller) onRecord(rec store.Record) {
	if err := c.store.AppendRecord(rec); err != nil {
		log.Printf("maidoro: append record failed: %v", err)
		return
	}
	if rec.Phase != store.PhaseFocus {
		return
	}
	now := time.Now()
	bond, err := c.store.BondSummary(now)
	todaySum, todayErr := c.store.TodaySummary(now)

	c.mu.Lock()
	if err == nil && bond.Level > c.lastBondLevel {
		c.lastBondLevel = bond.Level
		up := bond
		c.pendingLevelUp = &up
	}
	goalMinutes := c.settings.DailyGoalMinutes
	if todayErr == nil && goalMinutes > 0 && todaySum.FocusSeconds >= goalMinutes*60 && todaySum.Date != c.lastGoalAchievedDate {
		c.lastGoalAchievedDate = todaySum.Date
		c.pendingGoalReached = true
	}
	c.mu.Unlock()
}

func (c *Controller) onTimerEvent(ev timer.Event) {
	c.refreshTray(ev.Snapshot)

	c.mu.Lock()
	activeTheme := c.settings.ActiveTheme
	soundEnabled := c.settings.SoundEnabled
	wellnessEnabled := c.settings.WellnessReminders
	dailyGoalMinutes := c.settings.DailyGoalMinutes
	bondLevel := c.lastBondLevel
	var levelUp *store.BondSummary
	var goalReached bool
	if ev.Type == timer.EventComplete {
		if c.pendingLevelUp != nil {
			levelUp = c.pendingLevelUp
			c.pendingLevelUp = nil
		}
		if c.pendingGoalReached {
			goalReached = true
			c.pendingGoalReached = false
		}
	}
	c.mu.Unlock()

	var dialogue *DialogueEvent
	var sound *SoundEvent

	makeDialogue := func(trigger string) *DialogueEvent {
		text := c.themeMgr.PickDialogueWithContext(activeTheme, trigger, theme.DialogueContext{
			Now:       time.Now(),
			BondLevel: bondLevel,
		})
		if text == "" {
			return nil
		}
		return &DialogueEvent{
			ID:        c.nextID("dlg"),
			Trigger:   trigger,
			Text:      text,
			Timestamp: time.Now().UnixMilli(),
		}
	}
	makeSound := func(name string) *SoundEvent {
		return &SoundEvent{
			ID:        c.nextID("snd"),
			Name:      name,
			Timestamp: time.Now().UnixMilli(),
		}
	}

	switch ev.Type {
	case timer.EventFocusStart:
		c.guardEval.ClearSnooze()
		dialogue = makeDialogue("focusStart")
		sound = makeSound("start")
	case timer.EventFocusHalf:
		dialogue = makeDialogue("focusHalf")
	case timer.EventFocusEnd:
		dialogue = makeDialogue("focusEnd")
	case timer.EventBreakStart:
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
	case timer.EventBreakEnd:
		dialogue = makeDialogue("breakEnd")
		sound = makeSound("complete")
		c.sendNotification("Maidoro · 休息结束", dialogueTextOr(dialogue, "休息结束啦，随时准备好就可以开始下一轮。"), soundEnabled)
	case timer.EventComplete:
		c.guardEval.ClearSnooze()
		if levelUp != nil {
			dialogue = &DialogueEvent{
				ID:        c.nextID("dlg"),
				Trigger:   "complete",
				Text:      fmt.Sprintf("羁绊升级 Lv.%d「%s」！解锁了新的专属台词哦~", levelUp.Level, levelUp.Title),
				Timestamp: time.Now().UnixMilli(),
			}
		} else if goalReached {
			dialogue = &DialogueEvent{
				ID:        c.nextID("dlg"),
				Trigger:   "complete",
				Text:      fmt.Sprintf("今日 %d 分钟专注目标达成啦，今天超棒！", dailyGoalMinutes),
				Timestamp: time.Now().UnixMilli(),
			}
		} else {
			dialogue = makeDialogue("complete")
		}
		sound = makeSound("complete")
		c.sendNotification("Maidoro · 专注完成", dialogueTextOr(dialogue, "太棒啦，这一轮专注圆满完成。"), soundEnabled)
	case timer.EventPaused:
		c.guardEval.ResetTracking()
		dialogue = makeDialogue("paused")
	case timer.EventTick:
		// Just broadcast updated timer snapshot.
	}

	c.broadcast(dialogue, sound)
}

func (c *Controller) runFocusGuardLoop(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			c.sampleFocusGuard(now)
		}
	}
}

func (c *Controller) sampleFocusGuard(now time.Time) {
	snap := c.engine.Snapshot()
	focusing := snap.State == timer.StateFocus

	c.mu.Lock()
	guardCfg := c.settings.FocusGuard
	activeTheme := c.settings.ActiveTheme
	soundEnabled := c.settings.SoundEnabled
	petVisible := c.petVisible
	bondLevel := c.lastBondLevel
	c.mu.Unlock()

	if !focusing || !guardCfg.Enabled || c.guardEval.IsSnoozed() {
		c.guardEval.ResetTracking()
		return
	}

	info, err := c.windowProvider.Foreground()
	if err != nil {
		return
	}
	alert := c.guardEval.Evaluate(now, focusing, guardCfg, info)
	if alert == nil {
		return
	}

	text := c.themeMgr.PickDialogueWithContext(activeTheme, "distracted", theme.DialogueContext{
		Now:       now,
		BondLevel: bondLevel,
	})
	if text == "" {
		text = "抓到啦，是不是偷偷分心了？"
	}

	if !petVisible {
		c.sendNotification("Maidoro · 温和提醒", text, !guardCfg.SoundAlert)
		return
	}

	dlg := &DialogueEvent{
		ID:        c.nextID("dlg"),
		Trigger:   "distracted",
		Text:      text,
		Timestamp: now.UnixMilli(),
	}
	var snd *SoundEvent
	if guardCfg.SoundAlert && soundEnabled {
		snd = &SoundEvent{
			ID:        c.nextID("snd"),
			Name:      "break",
			Timestamp: now.UnixMilli(),
		}
	}
	c.broadcast(dlg, snd)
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

func (c *Controller) buildPayload(dialogue *DialogueEvent, sound *SoundEvent) AppStatePayload {
	c.mu.Lock()
	cfg := c.settings
	ws := c.windowState
	petVisible := c.petVisible
	c.mu.Unlock()

	stats, err := c.store.Stats(time.Now(), 30)
	if err != nil {
		log.Printf("maidoro: load stats failed: %v", err)
	}

	return AppStatePayload{
		Timer:         c.engine.Snapshot(),
		Settings:      cfg,
		WindowState:   ws,
		ActiveTheme:   c.themeMgr.Get(cfg.ActiveTheme),
		Themes:        c.themeMgr.List(),
		Stats:         stats,
		Dialogue:      dialogue,
		Sound:         sound,
		ThemeVersion:  c.themeMgr.Version(),
		EffectiveDark: mygo.Theme.IsDark(),
		GuardSnoozed:  c.guardEval.IsSnoozed(),
		PetVisible:    petVisible,
	}
}

func (c *Controller) broadcast(dialogue *DialogueEvent, sound *SoundEvent) {
	payload := c.buildPayload(dialogue, sound)
	_ = stateUpdateEvent.Broadcast(payload)
}

func (c *Controller) showPetWindow() {
	c.mu.Lock()
	win := c.petWin
	c.petVisible = true
	c.mu.Unlock()
	if win != nil && !win.IsDestroyed() {
		win.Show()
	}
	c.refreshTray(c.engine.Snapshot())
	c.broadcast(nil, nil)
}

func (c *Controller) togglePetVisibility() {
	c.mu.Lock()
	win := c.petWin
	visible := c.petVisible
	c.mu.Unlock()
	if win == nil || win.IsDestroyed() {
		return
	}
	if visible {
		win.Hide()
		c.mu.Lock()
		c.petVisible = false
		nf := c.noteFlyout
		c.mu.Unlock()
		if nf != nil && !nf.IsDestroyed() {
			nf.Hide()
		}
	} else {
		win.Show()
		c.mu.Lock()
		c.petVisible = true
		c.mu.Unlock()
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
		c.petVisible = true
	}
	ws = c.windowState
	c.mu.Unlock()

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
	c.mu.Lock()
	win := c.settingsWin
	c.mu.Unlock()

	if win != nil && !win.IsDestroyed() {
		win.Show()
		win.Focus()
		c.broadcast(nil, nil)
		return
	}

	win = mygo.NewWindow(mygo.WindowOptions{
		Title:             "Maidoro 设置与统计",
		URL:               "/#/settings",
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
	c.settingsWin = win
	c.mu.Unlock()
}

func (c *Controller) openNoteFlyout(anchor InputRect) {
	c.mu.Lock()
	petWin := c.petWin
	win := c.noteFlyout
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
		Width:        276,
		Height:       108,
		Focusable:    true,
		Shadow:       true,
		Hidden:       true,
		CornerRadius: 14,
		URL:          "/#/note",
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
	c.noteFlyout = win
	c.mu.Unlock()
}

func (c *Controller) closeNoteFlyout() {
	c.mu.Lock()
	win := c.noteFlyout
	c.mu.Unlock()
	if win != nil && !win.IsDestroyed() {
		win.Hide()
	}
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
	_ = c.store.SaveWindowState(ws)
}

func (c *Controller) nextID(prefix string) string {
	n := c.eventSeq.Add(1)
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixMilli(), n)
}

func dialogueTextOr(d *DialogueEvent, fallback string) string {
	if d != nil && d.Text != "" {
		return d.Text
	}
	return fallback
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
	a.c.engine.Start()
}

func (a *AppRPC) TimerPause() {
	a.c.engine.Pause()
}

func (a *AppRPC) TimerToggle() {
	a.c.engine.Toggle()
}

func (a *AppRPC) TimerSkip() {
	a.c.guardEval.ClearSnooze()
	a.c.engine.Skip()
}

func (a *AppRPC) TimerFinish() {
	a.c.guardEval.ClearSnooze()
	a.c.engine.Finish()
}

func (a *AppRPC) TimerReset() {
	a.c.guardEval.ClearSnooze()
	a.c.engine.Reset()
}

func (a *AppRPC) SnoozeFocusGuard() {
	a.c.guardEval.SnoozeRound()
	a.c.broadcast(nil, nil)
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

	c.mu.Lock()
	c.lastBondLevel = bond.Level
	c.lastGoalAchievedDate = goalDate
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
	report, err := a.c.store.WeeklyReport(time.Now(), weekOffset)
	if err != nil {
		log.Printf("maidoro: load weekly report failed: %v", err)
	}
	return report
}

func (a *AppRPC) UpdateSettings(patch SettingsPatch) error {
	a.c.mu.Lock()
	prev := a.c.settings
	cfg := prev
	if patch.FocusMinutes != nil {
		cfg.FocusMinutes = *patch.FocusMinutes
	}
	if patch.ShortBreakMinutes != nil {
		cfg.ShortBreakMinutes = *patch.ShortBreakMinutes
	}
	if patch.LongBreakMinutes != nil {
		cfg.LongBreakMinutes = *patch.LongBreakMinutes
	}
	if patch.RoundsBeforeLongBreak != nil {
		cfg.RoundsBeforeLongBreak = *patch.RoundsBeforeLongBreak
	}
	if patch.AutoStartBreak != nil {
		cfg.AutoStartBreak = *patch.AutoStartBreak
	}
	if patch.AutoStartFocus != nil {
		cfg.AutoStartFocus = *patch.AutoStartFocus
	}
	if patch.SoundEnabled != nil {
		cfg.SoundEnabled = *patch.SoundEnabled
	}
	if patch.SoundVolume != nil {
		cfg.SoundVolume = *patch.SoundVolume
	}
	if patch.ActiveTheme != nil {
		cfg.ActiveTheme = *patch.ActiveTheme
	}
	if patch.OpenAtLogin != nil {
		cfg.OpenAtLogin = *patch.OpenAtLogin
	}
	if patch.HotkeyToggle != nil {
		cfg.HotkeyToggle = *patch.HotkeyToggle
	}
	if patch.HotkeyVisibility != nil {
		cfg.HotkeyVisibility = *patch.HotkeyVisibility
	}
	if patch.HotkeyClickThrough != nil {
		cfg.HotkeyClickThrough = *patch.HotkeyClickThrough
	}
	if patch.TimerMode != nil {
		cfg.TimerMode = *patch.TimerMode
	}
	if patch.Tags != nil {
		cfg.Tags = append([]string(nil), (*patch.Tags)...)
	}
	if patch.ActiveTag != nil {
		cfg.ActiveTag = *patch.ActiveTag
	}
	if patch.ActiveNote != nil {
		cfg.ActiveNote = *patch.ActiveNote
	}
	if patch.Appearance != nil {
		cfg.Appearance = *patch.Appearance
	}
	if patch.Ambient != nil {
		amb := *patch.Ambient
		if amb.Tracks != nil {
			cloned := make(map[string]float64, len(amb.Tracks))
			for k, v := range amb.Tracks {
				cloned[k] = v
			}
			amb.Tracks = cloned
		}
		cfg.Ambient = amb
	}
	if patch.FocusGuard != nil {
		fg := *patch.FocusGuard
		fg.Processes = append([]string(nil), fg.Processes...)
		fg.TitleKeywords = append([]string(nil), fg.TitleKeywords...)
		cfg.FocusGuard = fg
	}
	if patch.DailyGoalMinutes != nil {
		cfg.DailyGoalMinutes = *patch.DailyGoalMinutes
	}
	if patch.WellnessReminders != nil {
		cfg.WellnessReminders = *patch.WellnessReminders
	}
	if patch.WheelScaleMode != nil {
		cfg.WheelScaleMode = *patch.WheelScaleMode
	}
	if patch.PetOpacity != nil {
		cfg.PetOpacity = *patch.PetOpacity
	}
	a.c.mu.Unlock()

	if err := a.c.store.SaveSettings(cfg); err != nil {
		return err
	}
	// Reload normalized copy from store.
	if normalized, err := a.c.store.LoadSettings(); err == nil {
		cfg = normalized
	}

	a.c.mu.Lock()
	a.c.settings = cfg
	a.c.mu.Unlock()

	a.c.engine.UpdateSettings(cfg)

	var loginErr error
	if cfg.OpenAtLogin != prev.OpenAtLogin {
		if err := mygo.App.SetOpenAtLogin(cfg.OpenAtLogin); err != nil {
			log.Printf("maidoro: SetOpenAtLogin(%v) failed: %v", cfg.OpenAtLogin, err)
			loginErr = err
			// Roll back OpenAtLogin so settings.json and UI stay consistent with Windows registry.
			cfg.OpenAtLogin = prev.OpenAtLogin
			a.c.mu.Lock()
			a.c.settings.OpenAtLogin = prev.OpenAtLogin
			a.c.mu.Unlock()
			_ = a.c.store.SaveSettings(cfg)
		}
	}
	if cfg.HotkeyToggle != prev.HotkeyToggle ||
		cfg.HotkeyVisibility != prev.HotkeyVisibility ||
		cfg.HotkeyClickThrough != prev.HotkeyClickThrough {
		a.c.registerHotkeys()
	}

	if cfg.Appearance != prev.Appearance {
		mygo.Theme.SetSource(themeSourceForAppearance(cfg.Appearance))
	}

	if patch.FocusGuard != nil {
		// Reset stale dwell/cooldown/snooze so updated guard rules take effect immediately without restart.
		a.c.guardEval.ClearSnooze()
	}

	if cfg.ActiveTheme != prev.ActiveTheme ||
		cfg.TimerMode != prev.TimerMode ||
		cfg.ActiveTag != prev.ActiveTag {
		a.c.refreshTray(a.c.engine.Snapshot())
	}

	a.c.broadcast(nil, nil)
	return loginErr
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
	a.c.mu.Lock()
	win := a.c.petWin
	a.c.mu.Unlock()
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
		out = append(out, mygo.Rectangle{
			X:      int(math.Floor(r.X)),
			Y:      int(math.Floor(r.Y)),
			Width:  w,
			Height: h,
		})
	}
	if len(out) > 0 {
		win.SetInputRegion(out)
	}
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

func (a *AppRPC) OpenNoteFlyout(anchor InputRect) {
	a.c.openNoteFlyout(anchor)
}

func (a *AppRPC) CloseNoteFlyout() {
	a.c.closeNoteFlyout()
}

func (a *AppRPC) SettingsMinimize() {
	a.c.mu.Lock()
	win := a.c.settingsWin
	a.c.mu.Unlock()
	if win != nil && !win.IsDestroyed() {
		win.Minimize()
	}
}

func (a *AppRPC) SettingsToggleMaximize() {
	a.c.mu.Lock()
	win := a.c.settingsWin
	a.c.mu.Unlock()
	if win != nil && !win.IsDestroyed() {
		win.ToggleMaximize()
	}
}

func (a *AppRPC) SettingsClose() {
	a.c.mu.Lock()
	win := a.c.settingsWin
	a.c.mu.Unlock()
	if win != nil && !win.IsDestroyed() {
		win.Close()
	}
}

func (a *AppRPC) OpenThemesDir() error {
	if err := os.MkdirAll(a.c.userThemesDir, 0o755); err != nil {
		return err
	}
	return mygo.Shell.OpenPath(a.c.userThemesDir)
}

func (a *AppRPC) ImportThemeZip() ImportThemeResult {
	a.c.mu.Lock()
	parent := a.c.settingsWin
	a.c.mu.Unlock()

	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: parent,
		Title:  "导入 Maidoro 主题包（.zip）",
		Filters: []mygo.FileFilter{
			{Name: "主题包 (*.zip)", Extensions: []string{"zip"}},
		},
	})
	if err != nil {
		return ImportThemeResult{OK: false, Message: err.Error()}
	}
	if len(paths) == 0 || paths[0] == "" {
		return ImportThemeResult{OK: false, Canceled: true}
	}

	imported, err := a.c.themeMgr.ImportThemeZip(paths[0])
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
		Message:     fmt.Sprintf("已导入 %d 套主题", len(imported)),
	}
}

func (a *AppRPC) ExportCSV() ExportCSVResult {
	a.c.mu.Lock()
	parent := a.c.settingsWin
	a.c.mu.Unlock()

	defaultName := fmt.Sprintf("maidoro-records-%s.csv", time.Now().Format("20060102"))
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      parent,
		Title:       "导出专注记录（CSV）",
		DefaultPath: defaultName,
		Filters: []mygo.FileFilter{
			{Name: "CSV 文件", Extensions: []string{"csv"}},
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
	return ExportCSVResult{Ok: true, Path: path, Message: "已导出专注记录 CSV"}
}

func (a *AppRPC) ExportBackupJSON() BackupResult {
	a.c.mu.Lock()
	parent := a.c.settingsWin
	a.c.mu.Unlock()

	defaultName := fmt.Sprintf("maidoro-backup-%s.json", time.Now().Format("20060102"))
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      parent,
		Title:       "导出 Maidoro 备份（.json）",
		DefaultPath: defaultName,
		Filters: []mygo.FileFilter{
			{Name: "Maidoro 备份 (*.json)", Extensions: []string{"json"}},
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
		Message: fmt.Sprintf("已导出备份（含 %d 条记录）", count),
	}
}

func (a *AppRPC) ImportBackupJSON(mode string) BackupResult {
	if mode != "replace" {
		mode = "merge"
	}
	a.c.mu.Lock()
	parent := a.c.settingsWin
	prevCfg := a.c.settings
	a.c.mu.Unlock()

	title := "合并恢复 Maidoro 备份（.json）"
	if mode == "replace" {
		title = "覆盖恢复 Maidoro 备份（.json）"
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: parent,
		Title:  title,
		Filters: []mygo.FileFilter{
			{Name: "Maidoro 备份 (*.json)", Extensions: []string{"json"}},
		},
	})
	if err != nil {
		return BackupResult{Ok: false, Message: err.Error()}
	}
	if len(paths) == 0 || paths[0] == "" {
		return BackupResult{Ok: false, Canceled: true}
	}

	res, err := a.c.store.RestoreBackupFromFile(paths[0], mode)
	if err != nil {
		return BackupResult{Ok: false, Message: err.Error()}
	}

	cfg := res.Settings
	if cfg.OpenAtLogin != prevCfg.OpenAtLogin {
		if err := mygo.App.SetOpenAtLogin(cfg.OpenAtLogin); err != nil {
			log.Printf("maidoro: restore SetOpenAtLogin(%v) failed: %v", cfg.OpenAtLogin, err)
			cfg.OpenAtLogin = prevCfg.OpenAtLogin
			_ = a.c.store.SaveSettings(cfg)
		}
	}

	a.c.mu.Lock()
	a.c.settings = cfg
	a.c.windowState = res.WindowState
	win := a.c.petWin
	a.c.mu.Unlock()

	a.c.engine.UpdateSettings(cfg)
	a.c.guardEval.ClearSnooze()
	if cfg.HotkeyToggle != prevCfg.HotkeyToggle ||
		cfg.HotkeyVisibility != prevCfg.HotkeyVisibility ||
		cfg.HotkeyClickThrough != prevCfg.HotkeyClickThrough {
		a.c.registerHotkeys()
	}
	if cfg.Appearance != prevCfg.Appearance {
		mygo.Theme.SetSource(themeSourceForAppearance(cfg.Appearance))
	}
	if win != nil && !win.IsDestroyed() {
		a.c.resizePetWindowLocked(win, res.WindowState)
		win.SetIgnoreMouseEvents(res.WindowState.ClickThrough)
	}
	a.c.syncMilestoneBaseline()
	a.c.refreshTray(a.c.engine.Snapshot())
	a.c.broadcast(nil, nil)

	msg := fmt.Sprintf("已合并恢复，新增 %d 条记录（共 %d 条）", res.AddedCount, res.RecordCount)
	if mode == "replace" {
		msg = fmt.Sprintf("已覆盖恢复，共 %d 条记录", res.RecordCount)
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
	a.c.mu.Unlock()

	text := a.c.themeMgr.PickDialogueWithContext(activeTheme, "poke", theme.DialogueContext{
		Now:       time.Now(),
		BondLevel: bondLevel,
	})
	if text == "" {
		text = "欸？！专心啦。"
	}
	dlg := &DialogueEvent{
		ID:        a.c.nextID("dlg"),
		Trigger:   "poke",
		Text:      text,
		Timestamp: time.Now().UnixMilli(),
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
		{"小（75%）", 0.75},
		{"标准（100%）", 1.0},
		{"大（125%）", 1.25},
		{"特大（150%）", 1.5},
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
			Label: fmt.Sprintf("恢复默认大小（%d%%）", int(math.Round(defaultScale*100))),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.SetScale(defaultScale) },
		},
	)

	snap := a.c.engine.Snapshot()
	toggleLabel := "开始专注"
	switch snap.State {
	case timer.StateFocus, timer.StateShortBreak, timer.StateLongBreak:
		toggleLabel = "暂停"
	case timer.StatePaused:
		toggleLabel = "继续"
	default:
		if snap.NextPhase != timer.PhaseFocus {
			toggleLabel = "开始休息"
		} else if snap.Mode == timer.ModeStopwatch {
			toggleLabel = "开始心流"
		}
	}

	canFinishStopwatch := snap.Mode == timer.ModeStopwatch &&
		snap.Phase == timer.PhaseFocus &&
		(snap.State == timer.StateFocus || snap.State == timer.StatePaused)

	items := []*mygo.MenuItem{
		{
			Label: toggleLabel,
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.engine.Toggle() },
		},
	}
	if canFinishStopwatch {
		items = append(items, &mygo.MenuItem{
			Label: "完成并结算",
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.engine.Finish() },
		})
	}
	items = append(items,
		&mygo.MenuItem{
			Label: "跳过当前阶段",
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.engine.Skip() },
		},
		&mygo.MenuItem{
			Label: "重置当前阶段",
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.engine.Reset() },
		},
		mygo.Separator(),
		&mygo.MenuItem{
			Label:   "心流正计时",
			Type:    mygo.MenuItemCheckbox,
			Checked: isStopwatchSetting,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				nextMode := store.TimerModeStopwatch
				if isStopwatchSetting {
					nextMode = store.TimerModeCountdown
				}
				_ = a.UpdateSettings(SettingsPatch{TimerMode: &nextMode})
			},
		},
		&mygo.MenuItem{
			Label:   "环境白噪音",
			Type:    mygo.MenuItemCheckbox,
			Checked: ambientCfg.Enabled,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				next := ambientCfg
				next.Enabled = !ambientCfg.Enabled
				_ = a.UpdateSettings(SettingsPatch{Ambient: &next})
			},
		},
		&mygo.MenuItem{
			Label:   "温和防分心",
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
			Label:   "本轮暂不提醒",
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
			Label:   "锁定位置与大小",
			Type:    mygo.MenuItemCheckbox,
			Checked: ws.Locked,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.c.toggleLock() },
		},
		&mygo.MenuItem{
			Label:   "迷你模式",
			Type:    mygo.MenuItemCheckbox,
			Checked: ws.MiniMode,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.c.toggleMiniMode() },
		},
		&mygo.MenuItem{
			Label:   fmt.Sprintf("桌宠大小（%d%%）", int(math.Round(curScale*100))),
			Submenu: scaleSubmenu,
		},
		&mygo.MenuItem{
			Label: "重置桌宠位置",
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.resetPetPosition() },
		},
		&mygo.MenuItem{
			Label:   "点击穿透",
			Type:    mygo.MenuItemCheckbox,
			Checked: ws.ClickThrough,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.c.toggleClickThrough() },
		},
		mygo.Separator(),
		&mygo.MenuItem{
			Label: "设置与统计…",
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.openSettings() },
		},
		&mygo.MenuItem{
			Label: "打开主题目录",
			Click: func(*mygo.MenuItem, *mygo.Window) { _ = a.OpenThemesDir() },
		},
		&mygo.MenuItem{
			Label: "隐藏桌宠",
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.togglePetVisibility() },
		},
		mygo.Separator(),
		&mygo.MenuItem{
			Label: "退出 Maidoro",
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
		visible := a.c.petVisible
		a.c.mu.Unlock()
		if !visible {
			payload, err := json.Marshal(map[string]any{
				"ok":     false,
				"runId":  parsed.RunID,
				"reason": "桌宠当前已隐藏，请先显示桌宠后再演练",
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
