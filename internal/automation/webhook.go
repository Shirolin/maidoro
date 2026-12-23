package automation

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"maidoro/internal/events"
	"maidoro/internal/store"
)

const (
	webhookQueueSize = 128
	webhookLogSize   = 20
	maxWebhookBody   = 1 << 20
)

// DeliveryResult is one in-memory webhook attempt shown in Settings.
type DeliveryResult struct {
	At         time.Time `json:"at"`
	TargetID   string    `json:"targetId"`
	TargetName string    `json:"targetName"`
	EventType  string    `json:"eventType"`
	Status     int       `json:"status,omitempty"`
	OK         bool      `json:"ok"`
	Error      string    `json:"error,omitempty"`
}

// Dispatcher posts automation events to configured webhooks.
type Dispatcher struct {
	mu       sync.Mutex
	targets  []store.WebhookTarget
	logs     []DeliveryResult
	queue    chan events.Event
	client   *http.Client
	timeout  time.Duration
	backoffs []time.Duration
	version  string
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

// DispatcherOptions configures timeouts and retry delays.
type DispatcherOptions struct {
	Version  string
	Timeout  time.Duration
	Backoffs []time.Duration
	Client   *http.Client
}

// NewDispatcher returns a stopped webhook dispatcher.
func NewDispatcher(opts DispatcherOptions) *Dispatcher {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	backoffs := opts.Backoffs
	if len(backoffs) == 0 {
		backoffs = []time.Duration{2 * time.Second, 8 * time.Second, 30 * time.Second}
	}
	client := opts.Client
	if client == nil {
		client = &http.Client{
			Timeout: timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
					return fmt.Errorf("refusing redirect to %s", req.URL.Scheme)
				}
				if len(via) >= 5 {
					return fmt.Errorf("too many redirects")
				}
				return nil
			},
		}
	}
	version := opts.Version
	if version == "" {
		version = "0.1.0"
	}
	return &Dispatcher{
		queue:    make(chan events.Event, webhookQueueSize),
		client:   client,
		timeout:  timeout,
		backoffs: backoffs,
		version:  version,
	}
}

// Start consumes the event bus until ctx is cancelled.
func (d *Dispatcher) Start(ctx context.Context, bus *events.Bus) {
	if d == nil || bus == nil {
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	d.mu.Lock()
	if d.cancel != nil {
		d.cancel()
	}
	d.cancel = cancel
	d.mu.Unlock()

	ch, unsub := bus.Subscribe("webhook")
	d.wg.Add(2)
	go func() {
		defer d.wg.Done()
		defer unsub()
		for {
			select {
			case <-runCtx.Done():
				return
			case ev, ok := <-ch:
				if !ok {
					return
				}
				select {
				case d.queue <- ev:
				default:
					log.Printf("maidoro: webhook queue full, dropping %s", ev.Type)
				}
			}
		}
	}()
	go func() {
		defer d.wg.Done()
		for {
			select {
			case <-runCtx.Done():
				return
			case ev := <-d.queue:
				d.deliverAll(runCtx, ev)
			}
		}
	}()
}

// Stop waits for workers to exit.
func (d *Dispatcher) Stop() {
	if d == nil {
		return
	}
	d.mu.Lock()
	cancel := d.cancel
	d.cancel = nil
	d.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	d.wg.Wait()
}

// SetTargets replaces the live webhook list.
func (d *Dispatcher) SetTargets(targets []store.WebhookTarget) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.targets = append([]store.WebhookTarget(nil), targets...)
	d.mu.Unlock()
}

// Logs returns the most recent delivery results, newest last.
func (d *Dispatcher) Logs() []DeliveryResult {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]DeliveryResult(nil), d.logs...)
}

// Test sends a synthetic ping to one target and records the result.
func (d *Dispatcher) Test(ctx context.Context, id string) DeliveryResult {
	if ctx == nil {
		ctx = context.Background()
	}
	d.mu.Lock()
	var target store.WebhookTarget
	found := false
	for _, wh := range d.targets {
		if wh.ID == id {
			target = wh
			found = true
			break
		}
	}
	d.mu.Unlock()
	if !found {
		return DeliveryResult{At: time.Now(), TargetID: id, OK: false, Error: "webhook not found"}
	}
	ev := events.Event{
		ID:        "evt-test",
		Type:      events.SettingsChanged,
		Timestamp: time.Now(),
	}
	return d.deliverOne(ctx, target, ev, false)
}

func (d *Dispatcher) deliverAll(ctx context.Context, ev events.Event) {
	if ev.Type == events.PluginSettingsChanged {
		return
	}
	d.mu.Lock()
	targets := append([]store.WebhookTarget(nil), d.targets...)
	d.mu.Unlock()
	for _, target := range targets {
		if !target.Enabled || !webhookWants(target, ev.Type) {
			continue
		}
		d.deliverOne(ctx, target, ev, true)
	}
}

func webhookWants(target store.WebhookTarget, typ events.Type) bool {
	if len(target.Events) == 0 {
		return true
	}
	for _, ev := range target.Events {
		if ev == string(typ) {
			return true
		}
	}
	return false
}

func (d *Dispatcher) deliverOne(ctx context.Context, target store.WebhookTarget, ev events.Event, retry bool) DeliveryResult {
	body, err := json.Marshal(ev)
	if err != nil {
		res := DeliveryResult{At: time.Now(), TargetID: target.ID, TargetName: target.Name, EventType: string(ev.Type), Error: err.Error()}
		d.record(res)
		return res
	}

	attempts := 1
	if retry {
		attempts += len(d.backoffs)
	}
	var last DeliveryResult
	for i := 0; i < attempts; i++ {
		if i > 0 {
			timer := time.NewTimer(d.backoffs[i-1])
			select {
			case <-ctx.Done():
				timer.Stop()
				last.Error = ctx.Err().Error()
				d.record(last)
				return last
			case <-timer.C:
			}
		}
		last = d.post(ctx, target, ev, body)
		if last.OK || !retryable(last) {
			d.record(last)
			return last
		}
	}
	d.record(last)
	return last
}

func retryable(res DeliveryResult) bool {
	if res.OK {
		return false
	}
	if res.Status == 0 || res.Status == http.StatusTooManyRequests || res.Status >= 500 {
		return true
	}
	return false
}

func (d *Dispatcher) post(ctx context.Context, target store.WebhookTarget, ev events.Event, body []byte) DeliveryResult {
	res := DeliveryResult{
		At:         time.Now(),
		TargetID:   target.ID,
		TargetName: target.Name,
		EventType:  string(ev.Type),
	}
	reqCtx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, target.URL, bytes.NewReader(body))
	if err != nil {
		res.Error = err.Error()
		return res
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("User-Agent", "Maidoro/"+d.version)
	req.Header.Set("X-Maidoro-Event", string(ev.Type))
	req.Header.Set("X-Maidoro-Delivery", ev.ID)
	req.Header.Set("X-Maidoro-Timestamp", ts)
	if secret := strings.TrimSpace(target.Secret); secret != "" {
		req.Header.Set("X-Maidoro-Signature", SignBody(secret, ts, body))
	}

	resp, err := d.client.Do(req)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxWebhookBody))
	res.Status = resp.StatusCode
	res.OK = resp.StatusCode >= 200 && resp.StatusCode < 300
	if !res.OK {
		res.Error = fmt.Sprintf("http %d", resp.StatusCode)
	}
	return res
}

func (d *Dispatcher) record(res DeliveryResult) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.logs = append(d.logs, res)
	if len(d.logs) > webhookLogSize {
		d.logs = append([]DeliveryResult(nil), d.logs[len(d.logs)-webhookLogSize:]...)
	}
}

// SignBody returns the X-Maidoro-Signature header value.
func SignBody(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}
