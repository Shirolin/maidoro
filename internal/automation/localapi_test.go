package automation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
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
