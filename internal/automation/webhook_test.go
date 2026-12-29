package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"maidoro/internal/events"
	"maidoro/internal/store"
)

func TestSignBodyStable(t *testing.T) {
	got := SignBody("secret", "1700000000", []byte(`{"type":"focus.started"}`))
	if got[:7] != "sha256=" || len(got) != 7+64 {
		t.Fatalf("unexpected signature: %s", got)
	}
	if SignBody("secret", "1700000000", []byte(`{"type":"focus.started"}`)) != got {
		t.Fatal("signature should be deterministic")
	}
}

func TestWebhookRetriesServerErrorNotClientError(t *testing.T) {
	var hits atomic.Int32
	var lastSig atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		lastSig.Store(r.Header.Get("X-Maidoro-Signature"))
		body, _ := io.ReadAll(r.Body)
		var ev events.Event
		if err := json.Unmarshal(body, &ev); err != nil {
			t.Errorf("payload: %v", err)
		}
		if n == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	d := NewDispatcher(DispatcherOptions{
		Timeout:  time.Second,
		Backoffs: []time.Duration{5 * time.Millisecond, 5 * time.Millisecond, 5 * time.Millisecond},
	})
	d.SetTargets([]store.WebhookTarget{{
		ID: "wh-1", Name: "test", URL: srv.URL, Enabled: true, Secret: "s3cret",
	}})
	bus := events.NewBus()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d.Start(ctx, bus)
	defer d.Stop()

	bus.Publish(events.Event{ID: "evt-1", Type: events.FocusStarted, Timestamp: time.Now()})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if hits.Load() >= 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if hits.Load() < 2 {
		t.Fatalf("expected retry after 502, hits=%d", hits.Load())
	}
	if sig, _ := lastSig.Load().(string); sig == "" {
		t.Fatal("expected HMAC signature header")
	}

	hits.Store(0)
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer bad.Close()
	d.SetTargets([]store.WebhookTarget{{
		ID: "wh-2", Name: "bad", URL: bad.URL, Enabled: true,
	}})
	bus.Publish(events.Event{ID: "evt-2", Type: events.FocusStarted, Timestamp: time.Now()})
	time.Sleep(80 * time.Millisecond)
	if hits.Load() != 1 {
		t.Fatalf("4xx must not retry, hits=%d", hits.Load())
	}
}

func TestWebhookHealthyTargetNotBlockedByFailingTarget(t *testing.T) {
	var failingHits atomic.Int32
	failingSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		failingHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer failingSrv.Close()

	var mu sync.Mutex
	var healthyIDs []string
	healthyDone := make(chan struct{})
	healthySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var ev events.Event
		if err := json.Unmarshal(body, &ev); err != nil {
			t.Errorf("unmarshal healthy payload: %v", err)
		}
		mu.Lock()
		healthyIDs = append(healthyIDs, ev.ID)
		if len(healthyIDs) == 3 {
			close(healthyDone)
		}
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer healthySrv.Close()

	d := NewDispatcher(DispatcherOptions{
		Timeout:  time.Second,
		Backoffs: []time.Duration{500 * time.Millisecond, 500 * time.Millisecond},
	})
	d.SetTargets([]store.WebhookTarget{
		{ID: "wh-failing", Name: "failing", URL: failingSrv.URL, Enabled: true},
		{ID: "wh-healthy", Name: "healthy", URL: healthySrv.URL, Enabled: true},
	})

	bus := events.NewBus()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d.Start(ctx, bus)
	defer d.Stop()

	start := time.Now()
	for i := 1; i <= 3; i++ {
		bus.Publish(events.Event{
			ID:        fmt.Sprintf("evt-%d", i),
			Type:      events.FocusStarted,
			Timestamp: time.Now(),
		})
	}

	select {
	case <-healthyDone:
	case <-time.After(300 * time.Millisecond):
		t.Fatalf("healthy target was delayed waiting for failing target backoff")
	}

	elapsed := time.Since(start)
	if elapsed >= 300*time.Millisecond {
		t.Fatalf("healthy target took %v; expected well under 500ms retry backoff", elapsed)
	}

	mu.Lock()
	got := append([]string(nil), healthyIDs...)
	mu.Unlock()
	want := []string{"evt-1", "evt-2", "evt-3"}
	if len(got) != len(want) {
		t.Fatalf("healthy target received %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("healthy target order mismatch: got %v, want %v", got, want)
		}
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && failingHits.Load() < 1 {
		time.Sleep(5 * time.Millisecond)
	}
	if failingHits.Load() < 1 {
		t.Fatal("expected failing target to receive at least one attempt")
	}
}

func TestWebhookOverflowIsolatedToFailingTarget(t *testing.T) {
	firstFailingHit := make(chan struct{})
	var failingOnce sync.Once
	failingSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		failingOnce.Do(func() { close(firstFailingHit) })
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer failingSrv.Close()

	const totalEvents = 20
	var mu sync.Mutex
	var healthyIDs []string
	healthyAck := make(chan string, totalEvents)
	healthySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var ev events.Event
		if err := json.Unmarshal(body, &ev); err != nil {
			t.Errorf("unmarshal healthy payload: %v", err)
		}
		mu.Lock()
		healthyIDs = append(healthyIDs, ev.ID)
		mu.Unlock()
		healthyAck <- ev.ID
		w.WriteHeader(http.StatusNoContent)
	}))
	defer healthySrv.Close()

	var logBuf bytes.Buffer
	var logMu sync.Mutex
	origOut := log.Writer()
	log.SetOutput(&syncWriter{mu: &logMu, w: &logBuf})
	defer log.SetOutput(origOut)

	d := NewDispatcher(DispatcherOptions{
		Timeout:   time.Second,
		Backoffs:  []time.Duration{2 * time.Second, 2 * time.Second},
		QueueSize: 4,
	})
	d.SetTargets([]store.WebhookTarget{
		{ID: "wh-failing", Name: "failing", URL: failingSrv.URL, Enabled: true},
		{ID: "wh-healthy", Name: "healthy", URL: healthySrv.URL, Enabled: true},
	})

	bus := events.NewBus()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d.Start(ctx, bus)
	defer d.Stop()

	// Publish first event and wait until failing worker is in its retry backoff and healthy target received it.
	bus.Publish(events.Event{ID: "evt-0", Type: events.FocusStarted, Timestamp: time.Now()})
	select {
	case <-firstFailingHit:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for first failing attempt")
	}
	select {
	case <-healthyAck:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for healthy evt-0")
	}

	// Publish remaining events while wh-failing is stalled in backoff; its 4-item queue overflows
	// while wh-healthy drains each event promptly without drops.
	for i := 1; i < totalEvents; i++ {
		id := fmt.Sprintf("evt-%d", i)
		bus.Publish(events.Event{
			ID:        id,
			Type:      events.FocusStarted,
			Timestamp: time.Now(),
		})
		select {
		case gotID := <-healthyAck:
			if gotID != id {
				t.Fatalf("healthy target received %s, want %s", gotID, id)
			}
		case <-time.After(time.Second):
			t.Fatalf("healthy target timed out waiting for %s", id)
		}
	}

	if dropped := bus.Dropped(); dropped != 0 {
		t.Fatalf("expected 0 bus drops, got %d", dropped)
	}

	mu.Lock()
	got := append([]string(nil), healthyIDs...)
	mu.Unlock()
	if len(got) != totalEvents {
		t.Fatalf("expected %d healthy deliveries, got %d", totalEvents, len(got))
	}
	for i := 0; i < totalEvents; i++ {
		want := fmt.Sprintf("evt-%d", i)
		if got[i] != want {
			t.Fatalf("healthy target order mismatch at %d: got %s, want %s", i, got[i], want)
		}
	}

	logMu.Lock()
	logged := logBuf.String()
	logMu.Unlock()
	if !strings.Contains(logged, "wh-failing") || !strings.Contains(logged, string(events.FocusStarted)) {
		t.Fatalf("expected drop log to include target ID and event type, got %q", logged)
	}
	if strings.Contains(logged, "wh-healthy") {
		t.Fatalf("healthy target should not have dropped any events, got log %q", logged)
	}
}

func TestWebhookSetTargetsLifecycleAndIsolation(t *testing.T) {
	var removedHits atomic.Int32
	removedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		removedHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer removedSrv.Close()

	var disabledHits atomic.Int32
	disabledSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		disabledHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer disabledSrv.Close()

	var keepHits atomic.Int32
	keepSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		keepHits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer keepSrv.Close()

	var mod1Hits atomic.Int32
	mod1Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mod1Hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer mod1Srv.Close()

	var mod2Hits atomic.Int32
	mod2Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mod2Hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer mod2Srv.Close()

	var addedHits atomic.Int32
	addedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		addedHits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer addedSrv.Close()

	d := NewDispatcher(DispatcherOptions{
		Timeout:  time.Second,
		Backoffs: []time.Duration{150 * time.Millisecond, 150 * time.Millisecond},
	})
	d.SetTargets([]store.WebhookTarget{
		{ID: "wh-remove", Name: "remove", URL: removedSrv.URL, Enabled: true},
		{ID: "wh-disable", Name: "disable", URL: disabledSrv.URL, Enabled: true},
		{ID: "wh-keep", Name: "keep", URL: keepSrv.URL, Enabled: true},
		{ID: "wh-mod", Name: "mod-v1", URL: mod1Srv.URL, Enabled: true},
	})

	bus := events.NewBus()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d.Start(ctx, bus)
	defer d.Stop()

	bus.Publish(events.Event{ID: "evt-1", Type: events.FocusStarted, Timestamp: time.Now()})
	waitFor(t, time.Second, func() bool {
		return removedHits.Load() >= 1 && disabledHits.Load() >= 1 && keepHits.Load() >= 1 && mod1Hits.Load() >= 1
	}, "initial deliveries to all targets")

	// Remove wh-remove, disable wh-disable, keep wh-keep, update wh-mod, add wh-added.
	d.SetTargets([]store.WebhookTarget{
		{ID: "wh-disable", Name: "disable", URL: disabledSrv.URL, Enabled: false},
		{ID: "wh-keep", Name: "keep", URL: keepSrv.URL, Enabled: true},
		{ID: "wh-mod", Name: "mod-v2", URL: mod2Srv.URL, Enabled: true},
		{ID: "wh-added", Name: "added", URL: addedSrv.URL, Enabled: true},
	})

	removedAtUpdate := removedHits.Load()
	disabledAtUpdate := disabledHits.Load()

	bus.Publish(events.Event{ID: "evt-2", Type: events.FocusStarted, Timestamp: time.Now()})
	waitFor(t, time.Second, func() bool {
		return keepHits.Load() >= 2 && mod2Hits.Load() >= 1 && addedHits.Load() >= 1
	}, "deliveries after SetTargets update")

	// Wait past the retry backoff window to verify cancelled workers do not retry.
	time.Sleep(220 * time.Millisecond)
	if removedHits.Load() != removedAtUpdate {
		t.Fatalf("removed worker kept delivering: before=%d after=%d", removedAtUpdate, removedHits.Load())
	}
	if disabledHits.Load() != disabledAtUpdate {
		t.Fatalf("disabled worker kept delivering: before=%d after=%d", disabledAtUpdate, disabledHits.Load())
	}
	if mod1Hits.Load() != 1 {
		t.Fatalf("modified target should not hit old URL after update, mod1Hits=%d", mod1Hits.Load())
	}
}

func TestWebhookStopCancelsActiveRetriesPromptly(t *testing.T) {
	firstHit := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() { close(firstHit) })
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	d := NewDispatcher(DispatcherOptions{
		Timeout:  time.Second,
		Backoffs: []time.Duration{10 * time.Second, 10 * time.Second},
	})
	d.SetTargets([]store.WebhookTarget{
		{ID: "wh-slow-retry", Name: "slow-retry", URL: srv.URL, Enabled: true},
	})

	bus := events.NewBus()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d.Start(ctx, bus)

	bus.Publish(events.Event{ID: "evt-1", Type: events.FocusStarted, Timestamp: time.Now()})
	select {
	case <-firstHit:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for initial failing request")
	}
	// Give worker a brief moment to enter retry backoff select.
	time.Sleep(20 * time.Millisecond)

	stopStart := time.Now()
	d.Stop()
	stopElapsed := time.Since(stopStart)
	if stopElapsed >= 500*time.Millisecond {
		t.Fatalf("Stop took %v; expected prompt cancellation of 10s retry backoff", stopElapsed)
	}
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

type syncWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}
