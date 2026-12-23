package plugin

import (
	"encoding/json"
	"sync"
	"time"

	"maidoro/internal/events"
	"maidoro/internal/media"
	"maidoro/internal/store"
	"maidoro/internal/timer"
)

// Host is the capability surface plugins may call.
type Host interface {
	TimerSnapshot() timer.Snapshot
	TimerStart()
	TimerPause()
	TimerToggle()
	TimerSkip()
	TimerReset()
	ListTasks() store.TaskQueue
	AddTask(input store.TaskInput) (store.Task, error)
	UpdateTask(id string, patch store.TaskPatch) error
	ToggleTaskDone(id string) error
	SelectActiveTask(id string) error
	TodaySummary() (store.DaySummary, error)
	WeeklyReport(weekOffset int) store.WeeklyReport
	Notify(title, body string)
	MediaState() media.State
	MediaPlay() error
	MediaPause() error
}

type notifyWindow struct {
	times []time.Time
}

// Dispatcher routes plugin RPC methods after permission checks.
type Dispatcher struct {
	host   Host
	kv     *KVStore
	mu     sync.Mutex
	notify map[string]*notifyWindow
}

// NewDispatcher constructs a host RPC dispatcher.
func NewDispatcher(host Host, kv *KVStore) *Dispatcher {
	return &Dispatcher{host: host, kv: kv, notify: make(map[string]*notifyWindow)}
}

// Handle executes one plugin request.
func (d *Dispatcher) Handle(m Manifest, method string, params json.RawMessage) (any, *RPCError) {
	need := methodPermission(method)
	if need == "" {
		return nil, &RPCError{Code: codeMethodNotFound, Message: "method_not_found"}
	}
	if !HasPermission(m, need) {
		return nil, &RPCError{Code: codePermissionDenied, Message: "permission_denied"}
	}
	switch method {
	case "timer.get":
		return d.host.TimerSnapshot(), nil
	case "timer.start":
		d.host.TimerStart()
		return d.host.TimerSnapshot(), nil
	case "timer.pause":
		d.host.TimerPause()
		return d.host.TimerSnapshot(), nil
	case "timer.toggle":
		d.host.TimerToggle()
		return d.host.TimerSnapshot(), nil
	case "timer.skip":
		d.host.TimerSkip()
		return d.host.TimerSnapshot(), nil
	case "timer.reset":
		d.host.TimerReset()
		return d.host.TimerSnapshot(), nil
	case "tasks.list":
		return d.host.ListTasks(), nil
	case "tasks.add":
		var input store.TaskInput
		if err := json.Unmarshal(params, &input); err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: "invalid params"}
		}
		task, err := d.host.AddTask(input)
		if err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: err.Error()}
		}
		return task, nil
	case "tasks.update":
		var req struct {
			ID    string          `json:"id"`
			Patch store.TaskPatch `json:"patch"`
		}
		if err := json.Unmarshal(params, &req); err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: "invalid params"}
		}
		if err := d.host.UpdateTask(req.ID, req.Patch); err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: err.Error()}
		}
		return map[string]bool{"ok": true}, nil
	case "tasks.toggleDone":
		var req struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(params, &req); err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: "invalid params"}
		}
		if err := d.host.ToggleTaskDone(req.ID); err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: err.Error()}
		}
		return map[string]bool{"ok": true}, nil
	case "tasks.selectActive":
		var req struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(params, &req); err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: "invalid params"}
		}
		if err := d.host.SelectActiveTask(req.ID); err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: err.Error()}
		}
		return map[string]bool{"ok": true}, nil
	case "records.today":
		sum, err := d.host.TodaySummary()
		if err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: err.Error()}
		}
		return sum, nil
	case "records.weekly":
		var req struct {
			WeekOffset int `json:"weekOffset"`
		}
		_ = json.Unmarshal(params, &req)
		return d.host.WeeklyReport(req.WeekOffset), nil
	case "media.state":
		return d.host.MediaState(), nil
	case "media.play":
		if err := d.host.MediaPlay(); err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: err.Error()}
		}
		return d.host.MediaState(), nil
	case "media.pause":
		if err := d.host.MediaPause(); err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: err.Error()}
		}
		return d.host.MediaState(), nil
	case "notify.send":
		var req struct {
			Title string `json:"title"`
			Body  string `json:"body"`
		}
		if err := json.Unmarshal(params, &req); err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: "invalid params"}
		}
		if !d.allowNotify(m.ID) {
			return nil, &RPCError{Code: codePermissionDenied, Message: "notify rate limited"}
		}
		d.host.Notify(req.Title, req.Body)
		return map[string]bool{"ok": true}, nil
	case "kv.get":
		var req struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal(params, &req); err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: "invalid params"}
		}
		val, err := d.kv.Get(m.ID, req.Key)
		if err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: err.Error()}
		}
		return map[string]any{"value": val}, nil
	case "kv.set":
		var req struct {
			Key   string `json:"key"`
			Value any    `json:"value"`
		}
		if err := json.Unmarshal(params, &req); err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: "invalid params"}
		}
		if err := d.kv.Set(m.ID, req.Key, req.Value); err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: err.Error()}
		}
		return map[string]bool{"ok": true}, nil
	case "kv.delete":
		var req struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal(params, &req); err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: "invalid params"}
		}
		if err := d.kv.Delete(m.ID, req.Key); err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: err.Error()}
		}
		return map[string]bool{"ok": true}, nil
	case "kv.list":
		keys, err := d.kv.List(m.ID)
		if err != nil {
			return nil, &RPCError{Code: codeInvalidParams, Message: err.Error()}
		}
		return map[string]any{"keys": keys}, nil
	default:
		return nil, &RPCError{Code: codeMethodNotFound, Message: "method_not_found"}
	}
}

func methodPermission(method string) string {
	switch method {
	case "timer.get":
		return "timer:read"
	case "timer.start", "timer.pause", "timer.toggle", "timer.skip", "timer.reset":
		return "timer:control"
	case "tasks.list":
		return "tasks:read"
	case "tasks.add", "tasks.update", "tasks.toggleDone", "tasks.selectActive":
		return "tasks:write"
	case "records.today", "records.weekly":
		return "records:read"
	case "media.state", "media.play", "media.pause":
		return "media:control"
	case "notify.send":
		return "notify"
	case "kv.get", "kv.set", "kv.delete", "kv.list":
		return "kv"
	default:
		return ""
	}
}

func (d *Dispatcher) allowNotify(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	win := d.notify[id]
	if win == nil {
		win = &notifyWindow{}
		d.notify[id] = win
	}
	now := time.Now()
	kept := win.times[:0]
	for _, ts := range win.times {
		if now.Sub(ts) < 10*time.Second {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= 3 {
		win.times = kept
		return false
	}
	win.times = append(kept, now)
	return true
}

// FilterEvent reports whether a running plugin should receive ev.
func FilterEvent(m Manifest, ev events.Event) bool {
	return WantsEvent(m, string(ev.Type))
}

// PermissionDenied is exported for tests.
func PermissionDenied() *RPCError {
	return &RPCError{Code: codePermissionDenied, Message: "permission_denied"}
}
