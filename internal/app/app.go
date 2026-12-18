package app

import (
	"context"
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
	"maidoro/internal/store"
	"maidoro/internal/theme"
	"maidoro/internal/timer"
)

// stateUpdateEvent is the typed MyGo event pushed to all windows as "state:update".
var stateUpdateEvent = mygo.NewEvent[AppStatePayload]("state:update")

// SettingsPatch mirrors frontend SettingsPatch (all fields optional pointers).
type SettingsPatch struct {
	FocusMinutes          *int     `json:"focusMinutes,omitempty"`
	ShortBreakMinutes     *int     `json:"shortBreakMinutes,omitempty"`
	LongBreakMinutes      *int     `json:"longBreakMinutes,omitempty"`
	RoundsBeforeLongBreak *int     `json:"roundsBeforeLongBreak,omitempty"`
	AutoStartBreak        *bool    `json:"autoStartBreak,omitempty"`
	AutoStartFocus        *bool    `json:"autoStartFocus,omitempty"`
	SoundEnabled          *bool    `json:"soundEnabled,omitempty"`
	SoundVolume           *float64 `json:"soundVolume,omitempty"`
	ActiveTheme           *string  `json:"activeTheme,omitempty"`
	OpenAtLogin           *bool    `json:"openAtLogin,omitempty"`
	HotkeyToggle          *string  `json:"hotkeyToggle,omitempty"`
	HotkeyVisibility      *string  `json:"hotkeyVisibility,omitempty"`
	HotkeyClickThrough    *string  `json:"hotkeyClickThrough,omitempty"`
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
	Dialogue     *DialogueEvent     `json:"dialogue,omitempty"`
	Sound        *SoundEvent        `json:"sound,omitempty"`
	ThemeVersion int64              `json:"themeVersion"`
}

// Controller orchestrates Maidoro's windows, tray, timer, store, theme manager, and lifecycle.
type Controller struct {
	store         *store.Store
	themeMgr      *theme.Manager
	engine        *timer.Engine
	userThemesDir string

	mu          sync.Mutex
	settings    store.Settings
	windowState store.WindowState
	petVisible  bool

	petWin      *mygo.Window
	settingsWin *mygo.Window

	tray            *mygo.Tray
	trayToggleItem  *mygo.MenuItem
	trayVisibleItem *mygo.MenuItem
	trayClickItem   *mygo.MenuItem
	lastTrayIconKey string
	lastTrayTip     string

	ctx                context.Context
	cancel             context.CancelFunc
	releaseKeepRunning func()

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

	c := &Controller{
		store:         st,
		themeMgr:      themeMgr,
		userThemesDir: userThemesDir,
		settings:      cfg,
		windowState:   ws,
		petVisible:    true,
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
		c.mu.Unlock()
		c.refreshTray(c.engine.Snapshot())
		c.broadcast(nil, nil)
	})

	win.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting {
			e.PreventDefault()
			win.Hide()
			c.mu.Lock()
			c.petVisible = false
			c.mu.Unlock()
			c.refreshTray(c.engine.Snapshot())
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
		Label: "跳过本轮",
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
	settingsItem := &mygo.MenuItem{
		Label: "设置与统计...",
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
		statusLabel = "专注中"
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
			toggleLabel = "开始专注"
		} else {
			toggleLabel = "开始休息"
		}
	}

	tip := fmt.Sprintf("Maidoro · %s %s", statusLabel, formatMMSS(snap.RemainingSeconds))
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
	}
}

func (c *Controller) onTimerEvent(ev timer.Event) {
	c.refreshTray(ev.Snapshot)

	c.mu.Lock()
	activeTheme := c.settings.ActiveTheme
	soundEnabled := c.settings.SoundEnabled
	c.mu.Unlock()

	var dialogue *DialogueEvent
	var sound *SoundEvent

	makeDialogue := func(trigger string) *DialogueEvent {
		text := c.themeMgr.PickDialogue(activeTheme, trigger)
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
		dialogue = makeDialogue("focusStart")
		sound = makeSound("start")
	case timer.EventFocusHalf:
		dialogue = makeDialogue("focusHalf")
	case timer.EventFocusEnd:
		dialogue = makeDialogue("focusEnd")
	case timer.EventBreakStart:
		if ev.Phase == timer.PhaseLongBreak {
			dialogue = makeDialogue("longBreak")
		} else {
			dialogue = makeDialogue("breakStart")
		}
		sound = makeSound("break")
	case timer.EventBreakEnd:
		dialogue = makeDialogue("breakEnd")
		sound = makeSound("complete")
		c.sendNotification("Maidoro · 休息结束", dialogueTextOr(dialogue, "休息时间到啦，准备好就可以开始下一轮。"), soundEnabled)
	case timer.EventComplete:
		dialogue = makeDialogue("complete")
		sound = makeSound("complete")
		c.sendNotification("Maidoro · 专注完成", dialogueTextOr(dialogue, "太棒啦！这一轮番茄圆满完成。"), soundEnabled)
	case timer.EventPaused:
		dialogue = makeDialogue("paused")
	case timer.EventTick:
		// Just broadcast updated timer snapshot.
	}

	c.broadcast(dialogue, sound)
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
	c.mu.Unlock()

	stats, err := c.store.Stats(time.Now(), 30)
	if err != nil {
		log.Printf("maidoro: load stats failed: %v", err)
	}

	return AppStatePayload{
		Timer:        c.engine.Snapshot(),
		Settings:     cfg,
		WindowState:  ws,
		ActiveTheme:  c.themeMgr.Get(cfg.ActiveTheme),
		Themes:       c.themeMgr.List(),
		Stats:        stats,
		Dialogue:     dialogue,
		Sound:        sound,
		ThemeVersion: c.themeMgr.Version(),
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
		c.mu.Unlock()
	} else {
		win.Show()
		c.mu.Lock()
		c.petVisible = true
		c.mu.Unlock()
	}
	c.refreshTray(c.engine.Snapshot())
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
		Title:     "Maidoro 设置与统计",
		URL:       "/#/settings",
		Width:     720,
		Height:    600,
		MinWidth:  620,
		MinHeight: 480,
		Hidden:    true,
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

func formatMMSS(sec int) string {
	if sec < 0 {
		sec = 0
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
	a.c.engine.Skip()
}

func (a *AppRPC) TimerReset() {
	a.c.engine.Reset()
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

	if cfg.ActiveTheme != prev.ActiveTheme {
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
	a.c.mu.Lock()
	ws = a.c.windowState
	a.c.mu.Unlock()
	_ = a.c.store.SaveWindowState(ws)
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

func (a *AppRPC) OpenSettings() {
	a.c.openSettings()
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
		Title:  "导入 Maidoro 主题包 (.zip)",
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
		Title:       "导出番茄记录 CSV",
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
	return ExportCSVResult{Ok: true, Path: path, Message: "已导出 CSV"}
}

func (a *AppRPC) Poke() {
	a.c.mu.Lock()
	activeTheme := a.c.settings.ActiveTheme
	a.c.mu.Unlock()

	text := a.c.themeMgr.PickDialogue(activeTheme, "poke")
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
	a.c.mu.Unlock()
	if win == nil || win.IsDestroyed() {
		return
	}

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
		}
	}

	menu := mygo.NewMenu([]*mygo.MenuItem{
		{
			Label: toggleLabel,
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.engine.Toggle() },
		},
		{
			Label: "跳过本轮",
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.engine.Skip() },
		},
		{
			Label: "重置本轮",
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.engine.Reset() },
		},
		mygo.Separator(),
		{
			Label:   "锁定位置",
			Type:    mygo.MenuItemCheckbox,
			Checked: ws.Locked,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.c.toggleLock() },
		},
		{
			Label:   "迷你模式",
			Type:    mygo.MenuItemCheckbox,
			Checked: ws.MiniMode,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.c.toggleMiniMode() },
		},
		{
			Label:   "点击穿透",
			Type:    mygo.MenuItemCheckbox,
			Checked: ws.ClickThrough,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.c.toggleClickThrough() },
		},
		mygo.Separator(),
		{
			Label: "设置与统计...",
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.openSettings() },
		},
		{
			Label: "打开主题文件夹",
			Click: func(*mygo.MenuItem, *mygo.Window) { _ = a.OpenThemesDir() },
		},
		{
			Label: "隐藏桌宠",
			Click: func(*mygo.MenuItem, *mygo.Window) { a.c.togglePetVisibility() },
		},
		mygo.Separator(),
		{
			Label: "退出 Maidoro",
			Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() },
		},
	})

	menu.PopupAt(win, int(math.Round(x)), int(math.Round(y)))
}

func (a *AppRPC) Quit() {
	mygo.App.Quit()
}
