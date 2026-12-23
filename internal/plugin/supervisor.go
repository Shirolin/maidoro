package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"maidoro/internal/events"
)

const (
	readyTimeout   = 5 * time.Second
	stopTimeout    = 3 * time.Second
	maxLogBytes    = 2 << 20
	crashWindow    = 60 * time.Second
	crashThreshold = 3
)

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
	manifest Manifest
	cmd      *exec.Cmd
	conn     *Conn
	stdin    io.WriteCloser
	job      *jobObject
	status   Status
	lastErr  string
	started  time.Time
	crashes  []time.Time
	cancel   context.CancelFunc
}

// Manager discovers, starts, and supervises sidecar plugins.
type Manager struct {
	mu         sync.Mutex
	dataDir    string
	scanDirs   []string
	logDir     string
	host       Host
	bus        *events.Bus
	dispatch   *Dispatcher
	locale     string
	appVersion string
	enabled    map[string]bool
	instances  map[string]*instance
	rootCtx    context.Context
	rootCancel context.CancelFunc
}

// Options configures plugin directories.
type Options struct {
	DataDir    string
	ScanDirs   []string
	Host       Host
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
	kv := NewKVStore(filepath.Join(opts.DataDir, "plugin_data"))
	return &Manager{
		dataDir:    opts.DataDir,
		scanDirs:   append([]string(nil), opts.ScanDirs...),
		logDir:     filepath.Join(opts.DataDir, "logs"),
		host:       opts.Host,
		bus:        opts.Bus,
		dispatch:   NewDispatcher(opts.Host, kv),
		locale:     opts.Locale,
		appVersion: opts.AppVersion,
		enabled:    make(map[string]bool),
		instances:  make(map[string]*instance),
		rootCtx:    ctx,
		rootCancel: cancel,
	}
}

// SetEnabledIDs replaces the enabled plugin set.
func (m *Manager) SetEnabledIDs(ids []string) {
	m.mu.Lock()
	m.enabled = make(map[string]bool, len(ids))
	for _, id := range ids {
		m.enabled[id] = true
	}
	m.mu.Unlock()
}

// Start launches enabled plugins and the event fan-out loop.
func (m *Manager) Start() {
	if m.bus != nil {
		ch, cancel := m.bus.Subscribe("plugins")
		go func() {
			defer cancel()
			for {
				select {
				case <-m.rootCtx.Done():
					return
				case ev, ok := <-ch:
					if !ok {
						return
					}
					m.broadcast(ev)
				}
			}
		}()
	}
	for _, info := range m.List() {
		if info.Enabled {
			_ = m.startPlugin(info.Manifest.ID)
		}
	}
}

// Stop shuts every plugin down.
func (m *Manager) Stop() {
	m.rootCancel()
	m.mu.Lock()
	ids := make([]string, 0, len(m.instances))
	for id := range m.instances {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.stopPlugin(id, "shutdown")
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
	m.mu.Unlock()
	if enabled {
		return m.startPlugin(id)
	}
	m.stopPlugin(id, "disabled")
	return nil
}

// Restart stops then starts a plugin.
func (m *Manager) Restart(id string) error {
	m.stopPlugin(id, "restart")
	return m.startPlugin(id)
}

// ReadLog tails a plugin stderr log.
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
	m.stopPlugin(id, "restart")

	exe, args, err := ResolveCommand(man)
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = man.Dir
	cmd.Env = pluginEnv(man, m.locale)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	job, jobErr := newKillOnCloseJob()
	if jobErr == nil {
		_ = job.assign(cmd.Process.Pid)
	}

	ctx, cancel := context.WithCancel(m.rootCtx)
	inst := &instance{
		manifest: man,
		cmd:      cmd,
		conn:     NewConn(stdout, stdin),
		stdin:    stdin,
		job:      job,
		status:   StatusStarting,
		started:  time.Now(),
		cancel:   cancel,
	}
	m.mu.Lock()
	m.instances[id] = inst
	m.mu.Unlock()

	go m.pumpStderr(id, stderr)
	go m.readLoop(ctx, inst)

	if err := inst.conn.Notify("host.hello", map[string]any{
		"protocolVersion": 1,
		"appVersion":      m.appVersion,
		"pluginId":        man.ID,
		"locale":          m.locale,
		"permissions":     man.Permissions,
	}); err != nil {
		m.failStart(inst, err)
		return err
	}

	deadline := time.Now().Add(readyTimeout)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		status := inst.status
		m.mu.Unlock()
		if status == StatusRunning {
			return nil
		}
		if status == StatusErrored || status == StatusBackoff {
			return fmt.Errorf("plugin %s failed to start", id)
		}
		time.Sleep(20 * time.Millisecond)
	}
	m.failStart(inst, fmt.Errorf("plugin.ready timeout"))
	return fmt.Errorf("plugin.ready timeout")
}

func (m *Manager) readLoop(ctx context.Context, inst *instance) {
	for {
		msg, err := inst.conn.ReadMessage()
		if err != nil {
			m.onExit(inst, err)
			return
		}
		if msg.Method == "plugin.ready" {
			m.mu.Lock()
			inst.status = StatusRunning
			inst.lastErr = ""
			m.mu.Unlock()
			continue
		}
		if msg.Method == "" || msg.ID == nil {
			continue
		}
		result, rpcErr := m.dispatch.Handle(inst.manifest, msg.Method, msg.Params)
		reply := Message{ID: msg.ID}
		if rpcErr != nil {
			reply.Error = rpcErr
		} else {
			raw, _ := json.Marshal(result)
			reply.Result = raw
		}
		_ = inst.conn.WriteMessage(reply)
		select {
		case <-ctx.Done():
			return
		default:
		}
	}
}

func (m *Manager) onExit(inst *instance, err error) {
	m.mu.Lock()
	if inst.status == StatusStopping || inst.status == StatusDisabled {
		inst.status = StatusDisabled
		m.mu.Unlock()
		return
	}
	now := time.Now()
	kept := inst.crashes[:0]
	for _, ts := range inst.crashes {
		if now.Sub(ts) < crashWindow {
			kept = append(kept, ts)
		}
	}
	inst.crashes = append(kept, now)
	inst.lastErr = err.Error()
	if len(inst.crashes) >= crashThreshold {
		inst.status = StatusErrored
		m.mu.Unlock()
		return
	}
	inst.status = StatusBackoff
	delay := backoffDelay(len(inst.crashes))
	id := inst.manifest.ID
	m.mu.Unlock()
	time.AfterFunc(delay, func() {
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

func (m *Manager) failStart(inst *instance, err error) {
	m.mu.Lock()
	inst.lastErr = err.Error()
	inst.status = StatusErrored
	m.mu.Unlock()
	m.stopPlugin(inst.manifest.ID, "failed")
}

func (m *Manager) stopPlugin(id, reason string) {
	m.mu.Lock()
	inst := m.instances[id]
	if inst == nil {
		m.mu.Unlock()
		return
	}
	inst.status = StatusStopping
	m.mu.Unlock()

	if inst.conn != nil {
		_ = inst.conn.Notify("host.shutdown", map[string]string{"reason": reason})
	}
	done := make(chan struct{})
	go func() {
		_ = inst.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(stopTimeout):
		if inst.cmd.Process != nil {
			_ = inst.cmd.Process.Kill()
		}
		<-done
	}
	if inst.stdin != nil {
		_ = inst.stdin.Close()
	}
	if inst.cancel != nil {
		inst.cancel()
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

func (m *Manager) broadcast(ev events.Event) {
	m.mu.Lock()
	insts := make([]*instance, 0, len(m.instances))
	for _, inst := range m.instances {
		if inst.status == StatusRunning && FilterEvent(inst.manifest, ev) {
			insts = append(insts, inst)
		}
	}
	m.mu.Unlock()
	for _, inst := range insts {
		_ = inst.conn.Notify("event", ev)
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

func (m *Manager) pumpStderr(id string, r io.Reader) {
	path := filepath.Join(m.logDir, "plugin-"+id+".log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		_, _ = io.Copy(io.Discard, r)
		return
	}
	defer f.Close()
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if info, statErr := f.Stat(); statErr == nil && info.Size() > maxLogBytes {
				_ = f.Close()
				_ = os.Rename(path, path+".1")
				f, _ = os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
			}
			if f != nil {
				_, _ = f.Write(buf[:n])
			}
		}
		if err != nil {
			return
		}
	}
}

func pluginEnv(m Manifest, locale string) []string {
	keep := []string{"PATH", "SYSTEMROOT", "SystemRoot", "TEMP", "TMP", "APPDATA", "USERPROFILE", "HOME"}
	env := make([]string, 0, len(keep)+4)
	for _, key := range keep {
		if val, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+val)
		}
	}
	env = append(env,
		"MAIDORO_PLUGIN_ID="+m.ID,
		"MAIDORO_PLUGIN_DIR="+m.Dir,
		"MAIDORO_LOCALE="+locale,
	)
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
