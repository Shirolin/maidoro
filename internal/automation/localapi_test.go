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
	"maidoro/internal/store"
	"maidoro/internal/timer"
)

type fakeHost struct {
	snap  timer.Snapshot
	tasks store.TaskQueue
	added store.TaskInput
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
func (f *fakeHost) ToggleTaskDone(id string) error { return nil }
func (f *fakeHost) TodaySummary() (store.DaySummary, error) {
	return store.DaySummary{Date: "2026-12-23", FocusSeconds: 1500}, nil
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
