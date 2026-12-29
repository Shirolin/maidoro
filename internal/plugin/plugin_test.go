package plugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"maidoro/internal/automation"
	"maidoro/internal/events"
	"maidoro/internal/media"
	"maidoro/internal/store"
	"maidoro/internal/timer"
)

func TestValidateManifestRejectsTraversalAndBadSchema(t *testing.T) {
	if err := ValidateManifest(Manifest{
		SchemaVersion: 1,
		ID:            "bad-plugin",
		Name:          "Bad",
		Version:       "0.1.0",
		Command:       "../evil.exe",
	}); err == nil {
		t.Fatal("expected path traversal to be rejected")
	}

	if err := ValidateManifest(Manifest{
		SchemaVersion: 1,
		ID:            "bad-schema",
		Name:          "Bad",
		Version:       "0.1.0",
		Command:       "helper.exe",
		SettingsSchema: []SettingField{
			{Key: "token", Label: "Token", Type: "invalid-type"},
		},
	}); err == nil {
		t.Fatal("expected invalid settingsSchema type to be rejected")
	}
}

func TestSidecarUnifiedHTTPAPIAndSettings(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "plugins", "echo-plugin")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "helper.exe"), src, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{
		SchemaVersion: 1,
		ID:            "echo-plugin",
		Name:          "Echo",
		Version:       "0.2.0",
		Command:       "helper.exe",
		Args:          []string{"-test.run=TestPluginHelperProcess"},
		Events:        []string{"focus.started"},
		Permissions:   []string{"kv", "notify"},
		SettingsSchema: []SettingField{
			{Key: "greeting", Label: "Greeting", Type: "string", Default: "hello-default"},
		},
	}
	raw, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	bus := events.NewBus()
	defer bus.Close()
	host := &stubHost{}
	apiSrv := automation.NewServer(host, bus, "test")
	defer apiSrv.Stop()

	mgr := NewManager(Options{
		DataDir:    dir,
		ScanDirs:   []string{filepath.Join(dir, "plugins")},
		API:        apiSrv,
		Bus:        bus,
		Locale:     "zh-CN",
		AppVersion: "0.8.0",
	})
	apiSrv.SetPluginStore(mgr)

	// Verify schema defaults and saving settings before launch.
	saved, err := mgr.SetSettings("echo-plugin", map[string]any{"greeting": "hello-custom", "unknown": "dropped"})
	if err != nil {
		t.Fatalf("SetSettings: %v", err)
	}
	if saved["greeting"] != "hello-custom" || saved["unknown"] != nil {
		t.Fatalf("unexpected saved settings: %+v", saved)
	}

	if err := mgr.Enable("echo-plugin", true); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	defer mgr.Stop()

	// Helper process reads /v1/plugin/settings and writes it into /v1/plugin/kv/seen_greeting,
	// and also checks that /v1/timer/start is denied with 403.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		val, _ := mgr.KVGet("echo-plugin", "seen_greeting")
		denied, _ := mgr.KVGet("echo-plugin", "timer_denied")
		if val == "hello-custom" && denied == true {
			return
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("plugin did not complete unified HTTP verification; log=%s", mustLog(mgr, "echo-plugin"))
}

func TestPluginHelperProcess(t *testing.T) {
	switch os.Getenv("MAIDORO_PLUGIN_ID") {
	case "echo-plugin":
		apiURL := os.Getenv("MAIDORO_API_URL")
		token := os.Getenv("MAIDORO_API_TOKEN")
		client := &http.Client{Timeout: 3 * time.Second}

		// 1. Read own settings.
		req, _ := http.NewRequest(http.MethodGet, apiURL+"/v1/plugin/settings", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		if err != nil {
			os.Exit(1)
		}
		var settings map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&settings)
		resp.Body.Close()

		// 2. Verify missing timer:control scope is rejected with 403.
		req, _ = http.NewRequest(http.MethodPost, apiURL+"/v1/timer/start", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err = client.Do(req)
		denied := err == nil && resp.StatusCode == http.StatusForbidden
		if resp != nil {
			resp.Body.Close()
		}

		// 3. Persist results to own KV.
		putKV := func(k string, v any) {
			b, _ := json.Marshal(map[string]any{"value": v})
			r, _ := http.NewRequest(http.MethodPut, apiURL+"/v1/plugin/kv/"+k, bytes.NewReader(b))
			r.Header.Set("Authorization", "Bearer "+token)
			r.Header.Set("Content-Type", "application/json")
			if out, err := client.Do(r); err == nil {
				out.Body.Close()
			}
		}
		putKV("seen_greeting", settings["greeting"])
		putKV("timer_denied", denied)

		// Wait for graceful shutdown via stdin EOF.
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)

	case "crash-plugin":
		time.Sleep(40 * time.Millisecond)
		os.Exit(1)

	case "log-spam-plugin":
		const (
			chunksPerStream = 400
			chunkSize       = 3220
		)
		outChunk := bytes.Repeat([]byte("O"), chunkSize)
		errChunk := bytes.Repeat([]byte("E"), chunkSize)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := 0; i < chunksPerStream; i++ {
				_, _ = os.Stdout.Write(outChunk)
			}
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < chunksPerStream; i++ {
				_, _ = os.Stderr.Write(errChunk)
			}
		}()
		wg.Wait()
		os.Exit(0)
	}
}

func TestRestartDisabledPluginRejected(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "plugins", "echo-plugin")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "helper.exe"), src, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{
		SchemaVersion: 1,
		ID:            "echo-plugin",
		Name:          "Echo",
		Version:       "0.2.0",
		Command:       "helper.exe",
		Args:          []string{"-test.run=TestPluginHelperProcess"},
	}
	raw, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(Options{
		DataDir:  dir,
		ScanDirs: []string{filepath.Join(dir, "plugins")},
		Locale:   "zh-CN",
	})
	defer mgr.Stop()

	if err := mgr.Restart("echo-plugin"); err == nil {
		t.Fatal("Restart on a disabled plugin must return an error")
	}
	infos := mgr.List()
	if len(infos) != 1 || infos[0].Status != StatusDisabled || infos[0].Enabled {
		t.Fatalf("disabled plugin must stay disabled after Restart, got %+v", infos)
	}
}

func TestPluginCrashCircuitBreaker(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "plugins", "crash-plugin")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "helper.exe"), src, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{
		SchemaVersion: 1,
		ID:            "crash-plugin",
		Name:          "Crash",
		Version:       "0.2.0",
		Command:       "helper.exe",
		Args:          []string{"-test.run=TestPluginHelperProcess"},
	}
	raw, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(Options{
		DataDir:  dir,
		ScanDirs: []string{filepath.Join(dir, "plugins")},
		Locale:   "zh-CN",
	})
	mgr.backoffFn = func(int) time.Duration { return 20 * time.Millisecond }
	defer mgr.Stop()

	if err := mgr.Enable("crash-plugin", true); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		infos := mgr.List()
		if len(infos) == 1 && infos[0].Status == StatusErrored {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatalf("crashing plugin did not trip circuit breaker to StatusErrored: %+v", mgr.List())
}

func TestRotatingLogWriterConcurrentRotationAndClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plugin-concurrent.log")
	w, err := newRotatingLogWriter(path, maxLogBytes)
	if err != nil {
		t.Fatalf("newRotatingLogWriter: %v", err)
	}
	defer w.Close()
	initialFile := w.file

	const (
		chunksPerGoroutine = 400
		chunkSize          = 3220
		expectedBytes      = 2 * chunksPerGoroutine * chunkSize
	)
	chunkA := bytes.Repeat([]byte("A"), chunkSize)
	chunkB := bytes.Repeat([]byte("B"), chunkSize)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < chunksPerGoroutine; i++ {
			if n, err := w.Write(chunkA); err != nil || n != len(chunkA) {
				t.Errorf("Write(A) = (%d, %v), want (%d, nil)", n, err, len(chunkA))
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < chunksPerGoroutine; i++ {
			if n, err := w.Write(chunkB); err != nil || n != len(chunkB) {
				t.Errorf("Write(B) = (%d, %v), want (%d, nil)", n, err, len(chunkB))
				return
			}
		}
	}()
	wg.Wait()

	w.mu.Lock()
	rotatedFile := w.file
	w.mu.Unlock()
	if rotatedFile == nil {
		t.Fatal("expected active rotated file handle before Close")
	}
	if rotatedFile == initialFile {
		t.Fatal("expected rotation to replace the initial file handle")
	}
	if _, err := initialFile.Write([]byte("x")); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("expected initial file handle to be closed after rotation, got err=%v", err)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	w.mu.Lock()
	remainingHandle := w.file
	w.mu.Unlock()
	if remainingHandle != nil {
		t.Fatal("expected w.file to be nil after Close")
	}
	if _, err := rotatedFile.Write([]byte("x")); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("expected rotated file handle to be closed after Close, got err=%v", err)
	}

	activeData, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read active log: %v", err)
	}
	rotatedData, err := os.ReadFile(path + ".1")
	if err != nil {
		t.Fatalf("read rotated log: %v", err)
	}
	gotBytes := len(activeData) + len(rotatedData)
	if gotBytes != expectedBytes {
		t.Fatalf("dropped bytes during concurrent rotation: got %d (active=%d, rotated=%d), want %d",
			gotBytes, len(activeData), len(rotatedData), expectedBytes)
	}

	if err := os.Remove(path); err != nil {
		t.Fatalf("remove active log after Close: %v", err)
	}
	if err := os.Remove(path + ".1"); err != nil {
		t.Fatalf("remove rotated log after Close: %v", err)
	}
}

func TestRotatingLogWriterReopenFailureDiscardsWrites(t *testing.T) {
	subDir := filepath.Join(t.TempDir(), "logs")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(subDir, "plugin-fail.log")
	w, err := newRotatingLogWriter(path, 16)
	if err != nil {
		t.Fatalf("newRotatingLogWriter: %v", err)
	}
	defer w.Close()

	first := bytes.Repeat([]byte("x"), 32)
	if n, err := w.Write(first); err != nil || n != len(first) {
		t.Fatalf("initial Write = (%d, %v), want (%d, nil)", n, err, len(first))
	}

	// Point path into a nonexistent directory so reopening after rotation fails on all platforms.
	w.mu.Lock()
	w.path = filepath.Join(t.TempDir(), "missing", "plugin-fail.log")
	w.mu.Unlock()

	second := bytes.Repeat([]byte("y"), 32)
	if n, err := w.Write(second); err != nil || n != len(second) {
		t.Fatalf("Write during reopen failure = (%d, %v), want (%d, nil)", n, err, len(second))
	}
	w.mu.Lock()
	handle := w.file
	w.mu.Unlock()
	if handle != nil {
		t.Fatal("expected file handle to be nil after reopen failure")
	}

	// Subsequent writes must keep discarding without error.
	if n, err := w.Write(second); err != nil || n != len(second) {
		t.Fatalf("Write after reopen failure = (%d, %v), want (%d, nil)", n, err, len(second))
	}
}

func TestPluginConcurrentStdoutStderrLogRotation(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "plugins", "log-spam-plugin")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "helper.exe"), src, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{
		SchemaVersion: 1,
		ID:            "log-spam-plugin",
		Name:          "LogSpam",
		Version:       "0.1.0",
		Command:       "helper.exe",
		Args:          []string{"-test.run=TestPluginHelperProcess"},
	}
	raw, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(Options{
		DataDir:  dir,
		ScanDirs: []string{filepath.Join(dir, "plugins")},
		Locale:   "en-US",
	})
	mgr.backoffFn = func(int) time.Duration { return time.Hour }
	defer mgr.Stop()

	if err := mgr.Enable("log-spam-plugin", true); err != nil {
		t.Fatalf("Enable: %v", err)
	}

	mgr.mu.Lock()
	inst := mgr.instances["log-spam-plugin"]
	mgr.mu.Unlock()
	if inst == nil {
		t.Fatal("expected plugin instance to be registered")
	}

	select {
	case <-inst.done:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for log-spam-plugin to exit")
	}

	if inst.logWriter == nil {
		t.Fatal("expected instance to hold rotatingLogWriter")
	}
	inst.logWriter.mu.Lock()
	remainingHandle := inst.logWriter.file
	inst.logWriter.mu.Unlock()
	if remainingHandle != nil {
		t.Fatal("expected logWriter handle to be closed before inst.done closes")
	}

	logPath := filepath.Join(dir, "logs", "plugin-log-spam-plugin.log")
	activeData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read active log: %v", err)
	}
	rotatedData, err := os.ReadFile(logPath + ".1")
	if err != nil {
		t.Fatalf("read rotated log: %v", err)
	}

	const expectedBytes = 2 * 400 * 3220
	gotBytes := len(activeData) + len(rotatedData)
	if gotBytes != expectedBytes {
		t.Fatalf("dropped bytes across plugin stdout/stderr rotation: got %d (active=%d, rotated=%d), want %d",
			gotBytes, len(activeData), len(rotatedData), expectedBytes)
	}
}

func mustLog(m *Manager, id string) string {
	s, _ := m.ReadLog(id, 50)
	return s
}

type stubHost struct{}

func (stubHost) TimerSnapshot() timer.Snapshot               { return timer.Snapshot{} }
func (stubHost) TimerStart()                                 {}
func (stubHost) TimerPause()                                 {}
func (stubHost) TimerToggle()                                {}
func (stubHost) TimerSkip()                                  {}
func (stubHost) TimerReset()                                 {}
func (stubHost) ListTasks() store.TaskQueue                  { return store.TaskQueue{} }
func (stubHost) AddTask(store.TaskInput) (store.Task, error) { return store.Task{}, nil }
func (stubHost) UpdateTask(string, store.TaskPatch) error    { return nil }
func (stubHost) ToggleTaskDone(string) error                 { return nil }
func (stubHost) SelectActiveTask(string) error               { return nil }
func (stubHost) TodaySummary() (store.DaySummary, error)     { return store.DaySummary{}, nil }
func (stubHost) WeeklyReport(int) store.WeeklyReport         { return store.WeeklyReport{} }
func (stubHost) Notify(string, string)                       {}
func (stubHost) MediaState() media.State                     { return media.State{} }
func (stubHost) MediaPlay() error                            { return nil }
func (stubHost) MediaPause() error                           { return nil }
