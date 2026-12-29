package automation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"maidoro/internal/events"
	"maidoro/internal/media"
	"maidoro/internal/store"
	"maidoro/internal/timer"
)

type fakeHost struct {
	snap       timer.Snapshot
	tasks      store.TaskQueue
	added      store.TaskInput
	notified   []string
	mediaState media.State
}

func (f *fakeHost) TimerSnapshot() timer.Snapshot { return f.snap }
func (f *fakeHost) TimerStart()                   { f.snap.State = timer.StateFocus }
func (f *fakeHost) TimerPause()                   { f.snap.State = timer.StatePaused }
func (f *fakeHost) TimerToggle()                  { f.snap.State = timer.StateFocus }
func (f *fakeHost) TimerSkip()                    { f.snap.State = timer.StateShortBreak }
func (f *fakeHost) TimerReset()                   { f.snap.State = timer.StateIdle }
func (f *fakeHost) ListTasks() store.TaskQueue    { return f.tasks }
func (f *fakeHost) AddTask(input store.TaskInput) (store.Task, error) {
	f.added = input
	task := store.Task{ID: "task-1", Title: input.Title, EstimatedPomodoros: input.EstimatedPomodoros}
	f.tasks.Tasks = append(f.tasks.Tasks, task)
	return task, nil
}
func (f *fakeHost) UpdateTask(id string, patch store.TaskPatch) error { return nil }
func (f *fakeHost) ToggleTaskDone(id string) error                    { return nil }
func (f *fakeHost) SelectActiveTask(id string) error                  { return nil }
func (f *fakeHost) TodaySummary() (store.DaySummary, error) {
	return store.DaySummary{Date: "2026-12-23", FocusSeconds: 1500}, nil
}
func (f *fakeHost) WeeklyReport(weekOffset int) store.WeeklyReport { return store.WeeklyReport{} }
func (f *fakeHost) Notify(title, body string)                      { f.notified = append(f.notified, title+": "+body) }
func (f *fakeHost) MediaState() media.State                        { return f.mediaState }
func (f *fakeHost) MediaPlay() error {
	f.mediaState.Status = media.StatusPlaying
	return nil
}
func (f *fakeHost) MediaPause() error {
	f.mediaState.Status = media.StatusPaused
	return nil
}

type fakePluginStore struct {
	kv       map[string]map[string]any
	settings map[string]map[string]any
}

func (f *fakePluginStore) KVGet(id, key string) (any, error) { return f.kv[id][key], nil }
func (f *fakePluginStore) KVSet(id, key string, value any) error {
	if f.kv[id] == nil {
		f.kv[id] = map[string]any{}
	}
	f.kv[id][key] = value
	return nil
}
func (f *fakePluginStore) KVDelete(id, key string) error {
	delete(f.kv[id], key)
	return nil
}
func (f *fakePluginStore) KVList(id string) ([]string, error) {
	var keys []string
	for k := range f.kv[id] {
		keys = append(keys, k)
	}
	return keys, nil
}
func (f *fakePluginStore) SettingsGet(id string) (map[string]any, error) {
	if f.settings[id] == nil {
		return map[string]any{}, nil
	}
	return f.settings[id], nil
}

func TestLocalAPIAuthHostAndTimer(t *testing.T) {
	host := &fakeHost{snap: timer.Snapshot{State: timer.StateIdle, Phase: timer.PhaseFocus}}
	bus := events.NewBus()
	defer bus.Close()
	srv := NewServer(host, bus, "test")
	if err := srv.Start(0, "tok-123"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Stop()
	base := fmt.Sprintf("http://127.0.0.1:%d", srv.Port())

	resp, err := http.Get(base + "/v1/health")
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status %d", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, base+"/v1/status", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("status unauth: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, base+"/v1/status", nil)
	req.Header.Set("Authorization", "Bearer tok-123")
	req.Host = "evil.example:80"
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("bad host: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for foreign host, got %d", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodPost, base+"/v1/timer/start", nil)
	req.Header.Set("Authorization", "Bearer tok-123")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("start status %d", resp.StatusCode)
	}
	var snap timer.Snapshot
	if err := json.NewDecoder(resp.Body).Decode(&snap); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if snap.State != timer.StateFocus {
		t.Fatalf("expected focus after start, got %s", snap.State)
	}

	body, _ := json.Marshal(store.TaskInput{Title: "CLI task", EstimatedPomodoros: 2})
	req, _ = http.NewRequest(http.MethodPost, base+"/v1/tasks", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer tok-123")
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("add task: %v", err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add task status %d", resp.StatusCode)
	}
	if host.added.Title != "CLI task" {
		t.Fatalf("task not forwarded: %+v", host.added)
	}

	_ = time.Second
}

func TestLocalAPIPluginScopedTokenAndIsolation(t *testing.T) {
	host := &fakeHost{snap: timer.Snapshot{State: timer.StateIdle, Phase: timer.PhaseFocus}}
	bus := events.NewBus()
	defer bus.Close()
	srv := NewServer(host, bus, "test")
	ps := &fakePluginStore{
		kv:       map[string]map[string]any{},
		settings: map[string]map[string]any{"demo": {"greeting": "hi"}},
	}
	srv.SetPluginStore(ps)

	port, err := srv.EnsureRunningForPlugins()
	if err != nil || port == 0 {
		t.Fatalf("EnsureRunningForPlugins: port=%d err=%v", port, err)
	}
	defer srv.Stop()

	// User-facing Local API status should report stopped when only plugin internal API is running.
	if st := srv.Status(false, ""); st.Running {
		t.Fatal("user-facing Local API should not report running when user token is disabled")
	}

	srv.RegisterPluginToken("mp_demo", PluginGrant{
		PluginID:    "demo",
		Permissions: map[string]bool{"kv": true, "notify": true},
		Events:      map[string]bool{"focus.started": true},
	})
	base := fmt.Sprintf("http://127.0.0.1:%d", port)

	// Missing permission timer:control must return 403.
	req, _ := http.NewRequest(http.MethodPost, base+"/v1/timer/start", nil)
	req.Header.Set("Authorization", "Bearer mp_demo")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("scoped timer start: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 permission_denied, got %d", resp.StatusCode)
	}

	// KV put/get works for the plugin's own scope.
	req, _ = http.NewRequest(http.MethodPut, base+"/v1/plugin/kv/count", bytes.NewBufferString(`{"value":42}`))
	req.Header.Set("Authorization", "Bearer mp_demo")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("kv put: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("kv put status %d", resp.StatusCode)
	}

	// Plugin settings endpoint returns plugin's own settings.
	req, _ = http.NewRequest(http.MethodGet, base+"/v1/plugin/settings", nil)
	req.Header.Set("Authorization", "Bearer mp_demo")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("settings get: %v", err)
	}
	defer resp.Body.Close()
	var gotSettings map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&gotSettings); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if gotSettings["greeting"] != "hi" {
		t.Fatalf("unexpected settings: %+v", gotSettings)
	}
}

func TestLocalAPIStartOccupiedPortPreservesPluginListener(t *testing.T) {
	host := &fakeHost{snap: timer.Snapshot{State: timer.StateIdle, Phase: timer.PhaseFocus}}
	bus := events.NewBus()
	defer bus.Close()
	srv := NewServer(host, bus, "test")
	ps := &fakePluginStore{
		kv:       map[string]map[string]any{},
		settings: map[string]map[string]any{"demo": {"greeting": "hi"}},
	}
	srv.SetPluginStore(ps)

	pluginPort, err := srv.EnsureRunningForPlugins()
	if err != nil || pluginPort == 0 {
		t.Fatalf("EnsureRunningForPlugins: port=%d err=%v", pluginPort, err)
	}
	defer srv.Stop()

	srv.RegisterPluginToken("mp_demo", PluginGrant{
		PluginID:    "demo",
		Permissions: map[string]bool{"kv": true},
	})

	blocker, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen blocker: %v", err)
	}
	defer blocker.Close()
	occupiedPort := blocker.Addr().(*net.TCPAddr).Port

	if err := srv.Start(occupiedPort, "user-tok"); err == nil {
		t.Fatalf("expected Start on occupied port %d to fail", occupiedPort)
	}

	if got := srv.Port(); got != pluginPort {
		t.Fatalf("expected Port() to remain %d after bind failure, got %d", pluginPort, got)
	}
	st := srv.Status(true, "user-tok")
	if st.Running {
		t.Fatalf("expected user-facing Status.Running=false after failed Start, got %+v", st)
	}
	if st.Port != 0 {
		t.Fatalf("expected user-facing Status.Port=0 when user API is not running, got %+v", st)
	}
	if st.Error == "" {
		t.Fatalf("expected Status.Error to report bind error, got empty")
	}

	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	base := fmt.Sprintf("http://127.0.0.1:%d", pluginPort)

	resp, err := client.Get(base + "/v1/health")
	if err != nil {
		t.Fatalf("health on existing plugin listener failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d, want 200", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, base+"/v1/plugin/settings", nil)
	req.Header.Set("Authorization", "Bearer mp_demo")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("plugin settings on existing listener failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("plugin settings status = %d, want 200", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, base+"/v1/status", nil)
	req.Header.Set("Authorization", "Bearer user-tok")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("user status request failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("failed Start should not activate user token, got status %d", resp.StatusCode)
	}

	// Recover on a free port.
	if err := srv.Start(0, "user-tok"); err != nil {
		t.Fatalf("recovery Start(0) failed: %v", err)
	}
	newPort := srv.Port()
	if newPort == 0 || newPort == pluginPort {
		t.Fatalf("expected new port distinct from %d, got %d", pluginPort, newPort)
	}
	st = srv.Status(true, "user-tok")
	if !st.Running || st.Port != newPort || st.Error != "" {
		t.Fatalf("unexpected Status after recovery: %+v", st)
	}

	newBase := fmt.Sprintf("http://127.0.0.1:%d", newPort)
	req, _ = http.NewRequest(http.MethodGet, newBase+"/v1/status", nil)
	req.Header.Set("Authorization", "Bearer user-tok")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("status on recovered port failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status on recovered port = %d, want 200", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, newBase+"/v1/plugin/settings", nil)
	req.Header.Set("Authorization", "Bearer mp_demo")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("plugin settings on recovered port failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("plugin settings on recovered port = %d, want 200", resp.StatusCode)
	}

	if resp, err := client.Get(base + "/v1/health"); err == nil {
		resp.Body.Close()
		t.Fatalf("expected old plugin listener on port %d to be shut down", pluginPort)
	}
}

func TestLocalAPIStartOccupiedPortPreservesActiveUserServer(t *testing.T) {
	host := &fakeHost{snap: timer.Snapshot{State: timer.StateIdle, Phase: timer.PhaseFocus}}
	bus := events.NewBus()
	defer bus.Close()
	srv := NewServer(host, bus, "test")

	if err := srv.Start(0, "user-tok-1"); err != nil {
		t.Fatalf("initial Start: %v", err)
	}
	defer srv.Stop()
	activePort := srv.Port()
	if activePort == 0 {
		t.Fatal("expected non-zero active port")
	}

	srv.RegisterPluginToken("mp_demo", PluginGrant{
		PluginID:    "demo",
		Permissions: map[string]bool{"timer:read": true},
	})

	blocker, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen blocker: %v", err)
	}
	defer blocker.Close()
	occupiedPort := blocker.Addr().(*net.TCPAddr).Port

	if err := srv.Start(occupiedPort, "user-tok-2"); err == nil {
		t.Fatalf("expected Start on occupied port %d to fail", occupiedPort)
	}

	if got := srv.Port(); got != activePort {
		t.Fatalf("expected Port() to remain %d after bind failure, got %d", activePort, got)
	}
	st := srv.Status(true, "user-tok-2")
	if !st.Running || st.Port != activePort {
		t.Fatalf("expected Status to keep running on port %d, got %+v", activePort, st)
	}
	if st.Error == "" {
		t.Fatalf("expected Status.Error to report bind error, got empty")
	}

	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	base := fmt.Sprintf("http://127.0.0.1:%d", activePort)

	resp, err := client.Get(base + "/v1/health")
	if err != nil {
		t.Fatalf("health on active user server failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d, want 200", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, base+"/v1/status", nil)
	req.Header.Set("Authorization", "Bearer user-tok-1")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("status with previous user token failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("previous user token status = %d, want 200", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, base+"/v1/status", nil)
	req.Header.Set("Authorization", "Bearer user-tok-2")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("status with rejected user token failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("rejected user token status = %d, want 401", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, base+"/v1/status", nil)
	req.Header.Set("Authorization", "Bearer mp_demo")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("status with plugin token failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("plugin token status = %d, want 200", resp.StatusCode)
	}

	// Recover on a free port.
	if err := srv.Start(0, "user-tok-2"); err != nil {
		t.Fatalf("recovery Start(0) failed: %v", err)
	}
	newPort := srv.Port()
	if newPort == 0 || newPort == activePort {
		t.Fatalf("expected new port distinct from %d, got %d", activePort, newPort)
	}
	st = srv.Status(true, "user-tok-2")
	if !st.Running || st.Port != newPort || st.Error != "" {
		t.Fatalf("unexpected Status after recovery: %+v", st)
	}

	newBase := fmt.Sprintf("http://127.0.0.1:%d", newPort)
	req, _ = http.NewRequest(http.MethodGet, newBase+"/v1/status", nil)
	req.Header.Set("Authorization", "Bearer user-tok-2")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("status with new user token failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("new user token status = %d, want 200", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, newBase+"/v1/status", nil)
	req.Header.Set("Authorization", "Bearer user-tok-1")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("status with old user token on new port failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old user token status on new port = %d, want 401", resp.StatusCode)
	}

	if resp, err := client.Get(base + "/v1/health"); err == nil {
		resp.Body.Close()
		t.Fatalf("expected old user listener on port %d to be shut down", activePort)
	}
}
