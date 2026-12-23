package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"maidoro/internal/events"
	"maidoro/internal/media"
	"maidoro/internal/store"
	"maidoro/internal/timer"
)

func TestValidateManifestRejectsTraversal(t *testing.T) {
	err := ValidateManifest(Manifest{
		SchemaVersion: 1,
		ID:            "bad-plugin",
		Name:          "Bad",
		Version:       "0.1.0",
		Command:       "../evil.exe",
	})
	if err == nil {
		t.Fatal("expected path traversal to be rejected")
	}
}

func TestDispatcherPermissionDenied(t *testing.T) {
	d := NewDispatcher(&stubHost{}, NewKVStore(t.TempDir()))
	_, rpcErr := d.Handle(Manifest{ID: "x", Permissions: []string{"kv"}}, "timer.start", nil)
	if rpcErr == nil || rpcErr.Code != codePermissionDenied {
		t.Fatalf("expected permission_denied, got %+v", rpcErr)
	}
}

func TestSidecarHandshakeAndPermission(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "plugins", "echo-plugin")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	helperName := "helper.exe"
	src, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, helperName), src, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{
		SchemaVersion: 1,
		ID:            "echo-plugin",
		Name:          "Echo",
		Version:       "0.1.0",
		Command:       helperName,
		Args:          []string{"-test.run=TestPluginHelperProcess"},
		Events:        []string{"focus.started"},
		Permissions:   []string{"timer:read", "kv"},
	}
	raw, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	bus := events.NewBus()
	defer bus.Close()
	mgr := NewManager(Options{
		DataDir:  dir,
		ScanDirs: []string{filepath.Join(dir, "plugins")},
		Host:     &stubHost{},
		Bus:      bus,
		Locale:   "zh-CN",
	})
	if err := mgr.Enable("echo-plugin", true); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	defer mgr.Stop()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		infos := mgr.List()
		if len(infos) == 1 && infos[0].Status == StatusRunning {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("plugin did not become running: %+v log=%s", mgr.List(), mustLog(mgr, "echo-plugin"))
}

func TestPluginHelperProcess(t *testing.T) {
	if os.Getenv("MAIDORO_PLUGIN_ID") != "echo-plugin" {
		return
	}
	conn := NewConn(os.Stdin, os.Stdout)
	for {
		msg, err := conn.ReadMessage()
		if err != nil {
			os.Exit(0)
		}
		if msg.Method == "host.hello" {
			_ = conn.Notify("plugin.ready", map[string]any{"capabilities": []string{}})
			continue
		}
		if msg.Method == "host.shutdown" {
			os.Exit(0)
		}
		if msg.ID != nil && msg.Method != "" {
			_ = conn.WriteMessage(Message{ID: msg.ID, Result: json.RawMessage(`{"ok":true}`)})
		}
	}
}

func mustLog(m *Manager, id string) string {
	s, _ := m.ReadLog(id, 50)
	return s
}

type stubHost struct{}

func (stubHost) TimerSnapshot() timer.Snapshot { return timer.Snapshot{State: timer.StateIdle} }
func (stubHost) TimerStart()                   {}
func (stubHost) TimerPause()                   {}
func (stubHost) TimerToggle()                  {}
func (stubHost) TimerSkip()                    {}
func (stubHost) TimerReset()                   {}
func (stubHost) ListTasks() store.TaskQueue    { return store.TaskQueue{} }
func (stubHost) AddTask(input store.TaskInput) (store.Task, error) {
	return store.Task{Title: input.Title}, nil
}
func (stubHost) UpdateTask(string, store.TaskPatch) error { return nil }
func (stubHost) ToggleTaskDone(string) error              { return nil }
func (stubHost) SelectActiveTask(string) error            { return nil }
func (stubHost) TodaySummary() (store.DaySummary, error)  { return store.DaySummary{}, nil }
func (stubHost) WeeklyReport(int) store.WeeklyReport      { return store.WeeklyReport{} }
func (stubHost) Notify(string, string)                    {}
func (stubHost) MediaState() media.State                  { return media.State{} }
func (stubHost) MediaPlay() error                         { return nil }
func (stubHost) MediaPause() error                        { return nil }
