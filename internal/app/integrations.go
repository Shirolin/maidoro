package app

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"maidoro/internal/automation"
	"maidoro/internal/i18n"
	"maidoro/internal/media"
	"maidoro/internal/plugin"
	"maidoro/internal/store"
)

const appVersion = "0.8.0"

func (c *Controller) startIntegrations() {
	c.webhook = automation.NewDispatcher(automation.DispatcherOptions{Version: appVersion})
	c.localAPI = automation.NewServer(c, c.bus, appVersion)
	c.media = media.NewCoordinator(media.NewPlatformBackend())
	c.mu.Lock()
	auto := c.settings.Automation
	mediaCfg := c.settings.MediaSync
	c.mu.Unlock()
	c.media.SetSettings(mediaCfg)
	c.webhook.SetTargets(auto.Webhooks)
	c.applyLocalAPI(auto.LocalAPI)
	c.startPlugins()
	if c.ctx != nil {
		c.webhook.Start(c.ctx, c.bus)
		c.startMediaLoop()
	}
}

func (c *Controller) startPlugins() {
	exePlugins := ""
	if exePath, err := os.Executable(); err == nil {
		exePlugins = filepath.Join(filepath.Dir(exePath), "plugins")
	}
	userPlugins := filepath.Join(c.store.Dir(), "plugins")
	_ = os.MkdirAll(userPlugins, 0o755)
	c.mu.Lock()
	locale := i18n.Resolve(c.settings.Language)
	enabled := append([]string(nil), c.settings.Plugins.EnabledIDs...)
	c.mu.Unlock()
	c.plugins = plugin.NewManager(plugin.Options{
		DataDir:    c.store.Dir(),
		ScanDirs:   []string{exePlugins, userPlugins},
		API:        c.localAPI,
		Bus:        c.bus,
		Locale:     locale,
		AppVersion: appVersion,
	})
	if c.localAPI != nil {
		c.localAPI.SetPluginStore(c.plugins)
	}
	c.plugins.SetEnabledIDs(enabled)
	c.plugins.Start()
}

func (c *Controller) startMediaLoop() {
	if c.bus == nil || c.media == nil || c.ctx == nil {
		return
	}
	ch, cancel := c.bus.Subscribe("media")
	go func() {
		defer cancel()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-c.ctx.Done():
				return
			case ev, ok := <-ch:
				if !ok {
					return
				}
				c.media.Handle(ev)
			case <-ticker.C:
				if !c.media.Enabled() {
					continue
				}
				if st, err := c.media.Query(); err == nil {
					c.media.NotePlayback(st)
				}
			}
		}
	}()
}

func (c *Controller) stopIntegrations() {
	if c.plugins != nil {
		c.plugins.Stop()
	}
	if c.media != nil {
		c.media.Close()
	}
	if c.localAPI != nil {
		c.localAPI.Stop()
	}
	if c.webhook != nil {
		c.webhook.Stop()
	}
}

func (c *Controller) applyMediaSettings(cfg store.MediaSyncSettings) {
	if c.media != nil {
		c.media.SetSettings(cfg)
	}
}

func (c *Controller) syncPluginsEnabled(ids []string) {
	if c.plugins != nil {
		c.plugins.SyncEnabledIDs(ids)
	}
}

func (c *Controller) applyAutomationSettings(cfg store.AutomationSettings) {
	if c.webhook != nil {
		c.webhook.SetTargets(cfg.Webhooks)
	}
	c.applyLocalAPI(cfg.LocalAPI)
}

func (c *Controller) applyLocalAPI(cfg store.LocalAPISettings) {
	if c.localAPI == nil {
		return
	}
	if !cfg.Enabled {
		c.localAPI.DisableUserAPI()
		return
	}
	token, err := automation.EnsureToken(c.store.Dir())
	if err != nil {
		log.Printf("maidoro: local api token: %v", err)
		return
	}
	prevPort := c.localAPI.Port()
	if err := c.localAPI.Start(cfg.Port, token); err != nil {
		log.Printf("maidoro: local api listen 127.0.0.1:%d: %v", cfg.Port, err)
		return
	}
	if prevPort != 0 && prevPort != c.localAPI.Port() && c.plugins != nil {
		c.plugins.RestartAllRunning()
	}
}

// TestWebhook sends a synthetic delivery to one configured target.
func (a *AppRPC) TestWebhook(id string) automation.DeliveryResult {
	if a.c.webhook == nil {
		return automation.DeliveryResult{TargetID: id, Error: "webhook dispatcher unavailable"}
	}
	ctx := a.c.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.c.webhook.Test(ctx, id)
}

// GetWebhookLogs returns recent in-memory delivery results.
func (a *AppRPC) GetWebhookLogs() []automation.DeliveryResult {
	if a.c.webhook == nil {
		return nil
	}
	return a.c.webhook.Logs()
}

// GetLocalAPIStatus reports whether the loopback API is enabled and running.
func (a *AppRPC) GetLocalAPIStatus() automation.LocalAPIStatus {
	a.c.mu.Lock()
	cfg := a.c.settings.Automation.LocalAPI
	a.c.mu.Unlock()
	token, _ := automation.LoadToken(a.c.store.Dir())
	if a.c.localAPI == nil {
		return automation.LocalAPIStatus{Enabled: cfg.Enabled, Port: cfg.Port, Token: token}
	}
	st := a.c.localAPI.Status(cfg.Enabled, token)
	if st.Port == 0 {
		st.Port = cfg.Port
	}
	return st
}

// GetMediaState returns the current system media session for Settings.
func (a *AppRPC) GetMediaState() media.State {
	return a.c.MediaState()
}

// TestMediaToggle pauses a playing session or plays a paused one.
func (a *AppRPC) TestMediaToggle() error {
	st := a.c.MediaState()
	if st.Status == media.StatusPlaying {
		return a.c.MediaPause()
	}
	return a.c.MediaPlay()
}

// ListPlugins returns discovered sidecar plugins and runtime status.
func (a *AppRPC) ListPlugins() []plugin.Info {
	if a.c.plugins == nil {
		return []plugin.Info{}
	}
	list := a.c.plugins.List()
	if list == nil {
		return []plugin.Info{}
	}
	return list
}

// SetPluginEnabled persists and starts or stops one plugin.
func (a *AppRPC) SetPluginEnabled(id string, enabled bool) error {
	a.c.mu.Lock()
	cfg := a.c.settings
	ids := append([]string(nil), cfg.Plugins.EnabledIDs...)
	a.c.mu.Unlock()
	next := make([]string, 0, len(ids)+1)
	for _, item := range ids {
		if item != id {
			next = append(next, item)
		}
	}
	if enabled {
		next = append(next, id)
	}
	cfg.Plugins.EnabledIDs = next
	saved, err := a.persistSettingsCopy(cfg)
	if err != nil {
		return err
	}
	if a.c.plugins != nil {
		a.c.plugins.SetEnabledIDs(saved.Plugins.EnabledIDs)
		return a.c.plugins.Enable(id, enabled)
	}
	return nil
}

// RestartPlugin restarts one enabled plugin.
func (a *AppRPC) RestartPlugin(id string) error {
	if a.c.plugins == nil {
		return nil
	}
	return a.c.plugins.Restart(id)
}

// GetPluginSettings returns merged schema defaults and saved settings for one plugin.
func (a *AppRPC) GetPluginSettings(id string) (map[string]any, error) {
	if a.c.plugins == nil {
		return map[string]any{}, nil
	}
	return a.c.plugins.GetSettings(id)
}

// SetPluginSettings persists settings for one plugin and notifies it via the event bus.
func (a *AppRPC) SetPluginSettings(id string, values map[string]any) (map[string]any, error) {
	if a.c.plugins == nil {
		return map[string]any{}, nil
	}
	return a.c.plugins.SetSettings(id, values)
}

// ReadPluginLog returns the tail of a plugin stderr log.
func (a *AppRPC) ReadPluginLog(id string, tailLines int) (string, error) {
	if a.c.plugins == nil {
		return "", nil
	}
	if tailLines <= 0 {
		tailLines = 80
	}
	return a.c.plugins.ReadLog(id, tailLines)
}

// OpenPluginsDir opens the user plugin directory.
func (a *AppRPC) OpenPluginsDir() error {
	dir := filepath.Join(a.c.store.Dir(), "plugins")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return mygo.Shell.OpenPath(dir)
}

// RegenerateLocalAPIToken rotates the loopback API token and restarts the server if needed.
func (a *AppRPC) RegenerateLocalAPIToken() (string, error) {
	token, err := automation.RotateToken(a.c.store.Dir())
	if err != nil {
		return "", err
	}
	a.c.mu.Lock()
	cfg := a.c.settings.Automation.LocalAPI
	a.c.mu.Unlock()
	if cfg.Enabled {
		a.c.applyLocalAPI(cfg)
	}
	return token, nil
}
