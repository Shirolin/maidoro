package events

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"maidoro/internal/store"
	"maidoro/internal/timer"
)

// Type identifies a host automation event. Tick events stay off this bus.
type Type string

const (
	FocusStarted    Type = "focus.started"
	FocusCompleted  Type = "focus.completed"
	BreakStarted    Type = "break.started"
	BreakEnded      Type = "break.ended"
	TimerPaused     Type = "timer.paused"
	TimerResumed    Type = "timer.resumed"
	RoundSkipped    Type = "round.skipped"
	TaskCompleted   Type = "task.completed"
	SettingsChanged       Type = "settings.changed"
	LockChanged           Type = "lock.changed"
	PluginSettingsChanged Type = "plugin.settings.changed"
)

// AllTypes lists every event the bus may publish.
var AllTypes = []Type{
	FocusStarted,
	FocusCompleted,
	BreakStarted,
	BreakEnded,
	TimerPaused,
	TimerResumed,
	RoundSkipped,
	TaskCompleted,
	SettingsChanged,
	LockChanged,
}

// Event is the JSON payload shared by webhooks, the local API, and plugins.
type Event struct {
	ID        string          `json:"id"`
	Type      Type            `json:"type"`
	Timestamp time.Time       `json:"timestamp"`
	Snapshot  *timer.Snapshot `json:"snapshot,omitempty"`
	Record    *store.Record   `json:"record,omitempty"`
	Task      *store.Task     `json:"task,omitempty"`
	Locked    *bool           `json:"locked,omitempty"`
	PluginID  string          `json:"pluginId,omitempty"`
}

const subscriberBuffer = 64

type subscriber struct {
	id     string
	filter map[Type]bool
	ch     chan Event
}

// Bus is a non-blocking in-process pub/sub. Slow subscribers drop events.
type Bus struct {
	mu          sync.Mutex
	seq         atomic.Uint64
	dropped     atomic.Uint64
	subscribers map[string]*subscriber
	closed      bool
}

// NewBus returns an empty event bus.
func NewBus() *Bus {
	return &Bus{subscribers: make(map[string]*subscriber)}
}

// NextID returns a monotonic event id.
func (b *Bus) NextID() string {
	if b == nil {
		return "evt-0"
	}
	return fmt.Sprintf("evt-%d", b.seq.Add(1))
}

// Dropped reports how many deliveries were discarded because a subscriber was full.
func (b *Bus) Dropped() uint64 {
	if b == nil {
		return 0
	}
	return b.dropped.Load()
}

// Publish delivers ev to matching subscribers without blocking the caller.
func (b *Bus) Publish(ev Event) {
	if b == nil {
		return
	}
	if ev.ID == "" {
		ev.ID = b.NextID()
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now()
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	for _, sub := range b.subscribers {
		if len(sub.filter) > 0 && !sub.filter[ev.Type] {
			continue
		}
		select {
		case sub.ch <- ev:
		default:
			b.dropped.Add(1)
		}
	}
}

// Subscribe registers a buffered subscriber. An empty types list receives every event.
// The returned cancel function unsubscribes and closes the channel.
func (b *Bus) Subscribe(id string, types ...Type) (<-chan Event, func()) {
	if b == nil {
		ch := make(chan Event)
		close(ch)
		return ch, func() {}
	}
	sub := &subscriber{
		id: id,
		ch: make(chan Event, subscriberBuffer),
	}
	if len(types) > 0 {
		sub.filter = make(map[Type]bool, len(types))
		for _, typ := range types {
			sub.filter[typ] = true
		}
	}

	b.mu.Lock()
	if prev, ok := b.subscribers[id]; ok {
		close(prev.ch)
	}
	if b.closed {
		close(sub.ch)
		b.mu.Unlock()
		return sub.ch, func() {}
	}
	b.subscribers[id] = sub
	b.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			cur, ok := b.subscribers[id]
			if !ok || cur != sub {
				return
			}
			delete(b.subscribers, id)
			close(sub.ch)
		})
	}
	return sub.ch, cancel
}

// Close unsubscribes everyone and rejects later publishes.
func (b *Bus) Close() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.closed = true
	for id, sub := range b.subscribers {
		close(sub.ch)
		delete(b.subscribers, id)
	}
}

// KnownType reports whether typ is a published automation event.
func KnownType(typ Type) bool {
	for _, known := range AllTypes {
		if known == typ {
			return true
		}
	}
	return false
}
