package plugin

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"maidoro/internal/automation"
	"maidoro/internal/events"
)

const (
	stopTimeout    = 3 * time.Second
	maxLogBytes    = 2 << 20
	crashWindow    = 60 * time.Second
	crashThreshold = 3
)

// APIBridge connects the plugin supervisor to the unified loopback HTTP + SSE server.
type APIBridge interface {
	EnsureRunningForPlugins() (int, error)
	RegisterPluginToken(token string, grant automation.PluginGrant)
	UnregisterPluginToken(token string)
}

// Status is the runtime state shown in Settings.
type Status string

const (
	StatusDisabled Status = "disabled"
	StatusStarting Status = "starting"
	StatusRunning  Status = "running"
	StatusStopping Status = "stopping"
	StatusBackoff  Status = "backoff"
	StatusErrored  Status = "errored"
)

// Info is one plugin plus runtime status.
type Info struct {
	Manifest  Manifest  `json:"manifest"`
	Enabled   bool      `json:"enabled"`
	Status    Status    `json:"status"`
	LastError string    `json:"lastError,omitempty"`
	PID       int       `json:"pid,omitempty"`
	StartedAt time.Time `json:"startedAt,omitempty"`
}

type instance struct {
	manifest  Manifest
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	logWriter *rotatingLogWriter
	token     string
	job       *jobObject
	status    Status
	lastErr   string
	started   time.Time
	done      chan struct{}
}

// Manager discovers, supervises, and configures sidecar plugins that communicate
// with Maidoro through the unified loopback HTTP + SSE API.
type Manager struct {
	mu         sync.Mutex
	dataDir    string
	scanDirs   []string
	logDir     string
	api        APIBridge
	bus        *events.Bus
	kv         *KVStore
	locale     string
	appVersion string
	enabled    map[string]bool
	instances  map[string]*instance
	crashes    map[string][]time.Time
	backoffFn  func(int) time.Duration
	rootCtx    context.Context
	rootCancel context.CancelFunc
}

var _ automation.PluginDataStore = (*Manager)(nil)

// Options configures plugin directories and the unified API bridge.
type Options struct {
	DataDir    string
	ScanDirs   []string
	API        APIBridge
	Bus        *events.Bus
	Locale     string
	AppVersion string
}

// NewManager constructs a stopped plugin manager.
func NewManager(opts Options) *Manager {
	_ = os.MkdirAll(filepath.Join(opts.DataDir, "plugins"), 0o755)
	_ = os.MkdirAll(filepath.Join(opts.DataDir, "plugin_data"), 0o755)
	_ = os.MkdirAll(filepath.Join(opts.DataDir, "logs"), 0o755)
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{
		dataDir:    opts.DataDir,
		scanDirs:   append([]string(nil), opts.ScanDirs...),
		logDir:     filepath.Join(opts.DataDir, "logs"),
		api:        opts.API,
		bus:        opts.Bus,
		kv:         NewKVStore(filepath.Join(opts.DataDir, "plugin_data")),
		locale:     opts.Locale,
		appVersion: opts.AppVersion,
		enabled:    make(map[string]bool),
		instances:  make(map[string]*instance),
		crashes:    make(map[string][]time.Time),
		backoffFn:  backoffDelay,
		rootCtx:    ctx,
		rootCancel: cancel,
	}
}

// SetEnabledIDs replaces the enabled plugin set without starting or stopping processes.
func (m *Manager) SetEnabledIDs(ids []string) {
	m.mu.Lock()
	m.enabled = make(map[string]bool, len(ids))
	for _, id := range ids {
		m.enabled[id] = true
	}
	m.mu.Unlock()
}

// SyncEnabledIDs updates the enabled set and starts/stops running plugins to match.
func (m *Manager) SyncEnabledIDs(ids []string) {
	next := make(map[string]bool, len(ids))
	for _, id := range ids {
		next[id] = true
	}
	m.mu.Lock()
	var toStop []string
	for id := range m.instances {
		if !next[id] {
			toStop = append(toStop, id)
		}
	}
	var toStart []string
	for id := range next {
		if inst := m.instances[id]; inst == nil || inst.status == StatusDisabled {
			toStart = append(toStart, id)
		}
	}
	m.enabled = next
	for _, id := range toStop {
		delete(m.crashes, id)
	}
	for _, id := range toStart {
		delete(m.crashes, id)
	}
	m.mu.Unlock()

	for _, id := range toStop {
		m.stopPlugin(id)
	}
	for _, id := range toStart {
		_ = m.startPlugin(id)
	}
}

// Start launches all enabled plugins.
func (m *Manager) Start() {
	for _, info := range m.List() {
		if info.Enabled {
			_ = m.startPlugin(info.Manifest.ID)
		}
	}
}

// Stop shuts every plugin down and revokes its scoped token.
func (m *Manager) Stop() {
	m.rootCancel()
	m.mu.Lock()
	ids := make([]string, 0, len(m.instances))
	for id := range m.instances {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.stopPlugin(id)
	}
}

// List returns discovered plugins and runtime status.
func (m *Manager) List() []Info {
	manifests := ScanDir(m.scanDirs...)
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Info, 0, len(manifests))
	for _, man := range manifests {
		info := Info{Manifest: man, Enabled: m.enabled[man.ID], Status: StatusDisabled}
		if inst := m.instances[man.ID]; inst != nil {
			info.Status = inst.status
			info.LastError = inst.lastErr
			info.StartedAt = inst.started
			if inst.cmd != nil && inst.cmd.Process != nil {
				info.PID = inst.cmd.Process.Pid
			}
		} else if info.Enabled {
			info.Status = StatusBackoff
		}
		out = append(out, info)
	}
	return out
}

// Enable starts or stops one plugin.
func (m *Manager) Enable(id string, enabled bool) error {
	m.mu.Lock()
	m.enabled[id] = enabled
	delete(m.crashes, id)
	m.mu.Unlock()
	if enabled {
		return m.startPlugin(id)
	}
	m.stopPlugin(id)
	return nil
}

// Restart stops then starts an enabled plugin.
func (m *Manager) Restart(id string) error {
	m.mu.Lock()
	enabled := m.enabled[id]
	if enabled {
		delete(m.crashes, id)
	}
	m.mu.Unlock()
	if !enabled {
		return fmt.Errorf("plugin %s is disabled", id)
	}
	m.stopPlugin(id)
	return m.startPlugin(id)
}

// RestartAllRunning restarts every currently running plugin (e.g. after a Local API port change).
func (m *Manager) RestartAllRunning() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.instances))
	for id, inst := range m.instances {
		if m.enabled[id] && inst != nil && (inst.status == StatusRunning || inst.status == StatusStarting) {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		_ = m.Restart(id)
	}
}

// GetSettings returns the merged schema defaults and persisted settings for one plugin.
func (m *Manager) GetSettings(id string) (map[string]any, error) {
	return m.SettingsGet(id)
}

// SetSettings validates and persists settings for one plugin, then notifies it via the event bus.
func (m *Manager) SetSettings(id string, values map[string]any) (map[string]any, error) {
	man, ok := m.find(id)
	if !ok {
		return nil, fmt.Errorf("plugin %s not found", id)
	}
	allowed := make(map[string]SettingField, len(man.SettingsSchema))
	for _, f := range man.SettingsSchema {
		allowed[f.Key] = f
	}
	cleaned := make(map[string]any, len(values))
	for k, v := range values {
		if _, ok := allowed[k]; ok {
			cleaned[k] = v
		}
	}
	if err := m.kv.SaveSettings(id, cleaned); err != nil {
		return nil, err
	}
	if m.bus != nil {
		m.bus.Publish(events.Event{
			Type:     events.PluginSettingsChanged,
			PluginID: id,
		})
	}
	return m.SettingsGet(id)
}

// KVGet implements automation.PluginDataStore.
func (m *Manager) KVGet(pluginID, key string) (any, error) {
	return m.kv.Get(pluginID, key)
}

// KVSet implements automation.PluginDataStore.
func (m *Manager) KVSet(pluginID, key string, value any) error {
	return m.kv.Set(pluginID, key, value)
}

// KVDelete implements automation.PluginDataStore.
func (m *Manager) KVDelete(pluginID, key string) error {
	return m.kv.Delete(pluginID, key)
}

// KVList implements automation.PluginDataStore.
func (m *Manager) KVList(pluginID string) ([]string, error) {
	return m.kv.List(pluginID)
}

// SettingsGet implements automation.PluginDataStore, merging manifest defaults with stored overrides.
func (m *Manager) SettingsGet(pluginID string) (map[string]any, error) {
	stored, err := m.kv.LoadSettings(pluginID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(stored))
	if man, ok := m.find(pluginID); ok {
		for _, field := range man.SettingsSchema {
			if field.Default != nil {
				out[field.Key] = field.Default
			}
		}
	}
	for k, v := range stored {
		out[k] = v
	}
	return out, nil
}

// ReadLog tails a plugin output log.
func (m *Manager) ReadLog(id string, tailLines int) (string, error) {
	data, err := os.ReadFile(filepath.Join(m.logDir, "plugin-"+id+".log"))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	if tailLines <= 0 {
		return string(data), nil
	}
	lines := splitLines(string(data))
	if len(lines) > tailLines {
		lines = lines[len(lines)-tailLines:]
	}
	out := ""
	for i, line := range lines {
		if i > 0 {
			out += "\n"
		}
		out += line
	}
	return out, nil
}

// PluginsDir is the user plugin directory.
func (m *Manager) PluginsDir() string {
	return filepath.Join(m.dataDir, "plugins")
}

func (m *Manager) startPlugin(id string) error {
	man, ok := m.find(id)
	if !ok {
		return fmt.Errorf("plugin %s not found", id)
	}
	m.stopPlugin(id)

	exe, args, err := ResolveCommand(man)
	if err != nil {
		return err
	}

	apiURL := ""
	token := ""
	if m.api != nil {
		port, err := m.api.EnsureRunningForPlugins()
		if err != nil {
			return fmt.Errorf("start plugin api: %w", err)
		}
		tok, err := randomPluginToken()
		if err != nil {
			return fmt.Errorf("generate plugin token: %w", err)
		}
		token = tok
		apiURL = fmt.Sprintf("http://127.0.0.1:%d", port)
		m.api.RegisterPluginToken(token, grantFromManifest(man))
	}

	cmd := exec.Command(exe, args...)
	prepareCommand(cmd)
	cmd.Dir = man.Dir
	cmd.Env = pluginEnv(man, m.locale, m.appVersion, apiURL, token)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		m.revokeToken(token)
		return err
	}
	logPath := filepath.Join(m.logDir, "plugin-"+id+".log")
	logWriter, logErr := newRotatingLogWriter(logPath, maxLogBytes)
	if logErr != nil {
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
	} else {
		cmd.Stdout = logWriter
		cmd.Stderr = logWriter
	}
	if err := cmd.Start(); err != nil {
		if logWriter != nil {
			_ = logWriter.Close()
		}
		m.revokeToken(token)
		return err
	}
	job, jobErr := newKillOnCloseJob()
	if jobErr == nil {
		_ = job.assign(cmd.Process.Pid)
	}

	inst := &instance{
		manifest:  man,
		cmd:       cmd,
		stdin:     stdin,
		logWriter: logWriter,
		token:     token,
		job:       job,
		status:    StatusRunning,
		started:   time.Now(),
		done:      make(chan struct{}),
	}
	m.mu.Lock()
	m.instances[id] = inst
	m.mu.Unlock()

	go m.waitLoop(inst)
	return nil
}

func (m *Manager) waitLoop(inst *instance) {
	err := inst.cmd.Wait()
	if inst.logWriter != nil {
		_ = inst.logWriter.Close()
	}
	close(inst.done)
	m.onExit(inst, err)
}

func (m *Manager) onExit(inst *instance, err error) {
	m.revokeToken(inst.token)
	if inst.job != nil {
		inst.job.close()
	}
	m.mu.Lock()
	if inst.status == StatusStopping || inst.status == StatusDisabled {
		inst.status = StatusDisabled
		m.mu.Unlock()
		return
	}
	id := inst.manifest.ID
	now := time.Now()
	prev := m.crashes[id]
	kept := prev[:0]
	for _, ts := range prev {
		if now.Sub(ts) < crashWindow {
			kept = append(kept, ts)
		}
	}
	kept = append(kept, now)
	m.crashes[id] = kept
	if err != nil {
		inst.lastErr = err.Error()
	} else {
		inst.lastErr = "exited unexpectedly"
	}
	if len(kept) >= crashThreshold {
		inst.status = StatusErrored
		m.mu.Unlock()
		return
	}
	inst.status = StatusBackoff
	delayFn := m.backoffFn
	if delayFn == nil {
		delayFn = backoffDelay
	}
	delay := delayFn(len(kept))
	m.mu.Unlock()
	time.AfterFunc(delay, func() {
		if m.rootCtx.Err() != nil {
			return
		}
		m.mu.Lock()
		enabled := m.enabled[id]
		m.mu.Unlock()
		if enabled {
			_ = m.startPlugin(id)
		}
	})
}

func backoffDelay(n int) time.Duration {
	switch n {
	case 1:
		return 2 * time.Second
	case 2:
		return 5 * time.Second
	default:
		return 15 * time.Second
	}
}

func (m *Manager) stopPlugin(id string) {
	m.mu.Lock()
	inst := m.instances[id]
	if inst == nil {
		m.mu.Unlock()
		return
	}
	inst.status = StatusStopping
	m.mu.Unlock()

	m.revokeToken(inst.token)
	// Closing stdin signals a graceful shutdown (EOF) to the sidecar process.
	if inst.stdin != nil {
		_ = inst.stdin.Close()
	}
	select {
	case <-inst.done:
	case <-time.After(stopTimeout):
		terminateProcessTree(inst.cmd)
		<-inst.done
	}
	if inst.job != nil {
		inst.job.close()
	}
	m.mu.Lock()
	if m.instances[id] == inst {
		delete(m.instances, id)
	}
	m.mu.Unlock()
}

func (m *Manager) revokeToken(token string) {
	if m.api != nil && token != "" {
		m.api.UnregisterPluginToken(token)
	}
}

func (m *Manager) find(id string) (Manifest, bool) {
	for _, man := range ScanDir(m.scanDirs...) {
		if man.ID == id {
			return man, true
		}
	}
	return Manifest{}, false
}

type rotatingLogWriter struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	file     *os.File
}

func newRotatingLogWriter(path string, maxBytes int64) (*rotatingLogWriter, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	return &rotatingLogWriter{
		path:     path,
		maxBytes: maxBytes,
		file:     f,
	}, nil
}

func (w *rotatingLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return len(p), nil
	}
	if info, err := w.file.Stat(); err == nil && w.maxBytes > 0 && info.Size() > w.maxBytes {
		_ = w.file.Close()
		w.file = nil
		_ = os.Rename(w.path, w.path+".1")
		f, openErr := os.OpenFile(w.path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if openErr != nil {
			return len(p), nil
		}
		w.file = f
	}
	_, _ = w.file.Write(p)
	return len(p), nil
}

func (w *rotatingLogWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func grantFromManifest(m Manifest) automation.PluginGrant {
	perms := make(map[string]bool, len(m.Permissions))
	for _, p := range m.Permissions {
		perms[p] = true
	}
	evs := make(map[string]bool, len(m.Events))
	for _, e := range m.Events {
		evs[e] = true
	}
	return automation.PluginGrant{
		PluginID:    m.ID,
		Permissions: perms,
		Events:      evs,
	}
}

func randomPluginToken() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "mp_" + hex.EncodeToString(buf), nil
}

func pluginEnv(m Manifest, locale, appVersion, apiURL, token string) []string {
	keep := []string{"PATH", "SYSTEMROOT", "SystemRoot", "TEMP", "TMP", "APPDATA", "USERPROFILE", "HOME"}
	env := make([]string, 0, len(keep)+6)
	for _, key := range keep {
		if val, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+val)
		}
	}
	env = append(env,
		"MAIDORO_PLUGIN_ID="+m.ID,
		"MAIDORO_PLUGIN_DIR="+m.Dir,
		"MAIDORO_LOCALE="+locale,
		"MAIDORO_APP_VERSION="+appVersion,
	)
	if apiURL != "" {
		env = append(env, "MAIDORO_API_URL="+apiURL)
	}
	if token != "" {
		env = append(env, "MAIDORO_API_TOKEN="+token)
	}
	return env
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}
