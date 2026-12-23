package automation

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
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
