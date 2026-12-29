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

type targetWorker struct {
	target store.WebhookTarget
	queue  chan events.Event
	ctx    context.Context
	cancel context.CancelFunc
}

// Dispatcher posts automation events to configured webhooks.
type Dispatcher struct {
	mu        sync.Mutex
	targets   []store.WebhookTarget
	workers   map[string]*targetWorker
	logs      []DeliveryResult
	queueSize int
	client    *http.Client
	timeout   time.Duration
	backoffs  []time.Duration
	version   string
	runCtx    context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
}

// DispatcherOptions configures timeouts and retry delays.
type DispatcherOptions struct {
	Version   string
	Timeout   time.Duration
	Backoffs  []time.Duration
	QueueSize int
	Client    *http.Client
}

// NewDispatcher returns a stopped webhook dispatcher.
func NewDispatcher(opts DispatcherOptions) *Dispatcher {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	var backoffs []time.Duration
	if len(opts.Backoffs) == 0 {
		backoffs = []time.Duration{2 * time.Second, 8 * time.Second, 30 * time.Second}
	} else {
		backoffs = append([]time.Duration(nil), opts.Backoffs...)
	}
	queueSize := opts.QueueSize
	if queueSize <= 0 {
		queueSize = webhookQueueSize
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
		queueSize: queueSize,
		client:    client,
		timeout:   timeout,
		backoffs:  backoffs,
		version:   version,
	}
}

// Start consumes the event bus until ctx is cancelled.
func (d *Dispatcher) Start(ctx context.Context, bus *events.Bus) {
	if d == nil || bus == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ch, unsub := bus.Subscribe("webhook")
	runCtx, cancel := context.WithCancel(ctx)

	d.mu.Lock()
	if d.cancel != nil {
		d.cancel()
	}
	d.runCtx = runCtx
	d.cancel = cancel
	d.workers = make(map[string]*targetWorker)
	d.syncWorkersLocked()
	d.wg.Add(1)
	d.mu.Unlock()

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
				d.fanOut(ev)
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
	d.runCtx = nil
	d.workers = nil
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
	cloned := make([]store.WebhookTarget, len(targets))
	for i, target := range targets {
		cloned[i] = cloneWebhookTarget(target)
	}
	d.mu.Lock()
	d.targets = cloned
	if d.runCtx != nil {
		d.syncWorkersLocked()
	}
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
			target = cloneWebhookTarget(wh)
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

func (d *Dispatcher) syncWorkersLocked() {
	if d.workers == nil {
		d.workers = make(map[string]*targetWorker)
	}
	desired := make(map[string]store.WebhookTarget, len(d.targets))
	for _, target := range d.targets {
		if !target.Enabled || target.ID == "" {
			continue
		}
		desired[target.ID] = cloneWebhookTarget(target)
	}
	for id, w := range d.workers {
		if target, ok := desired[id]; ok {
			w.target = target
			continue
		}
		w.cancel()
		delete(d.workers, id)
	}
	for id, target := range desired {
		if _, exists := d.workers[id]; exists {
			continue
		}
		wCtx, wCancel := context.WithCancel(d.runCtx)
		w := &targetWorker{
			target: target,
			queue:  make(chan events.Event, d.queueSize),
			ctx:    wCtx,
			cancel: wCancel,
		}
		d.workers[id] = w
		d.wg.Add(1)
		go d.runWorker(w)
	}
}

func (d *Dispatcher) fanOut(ev events.Event) {
	if ev.Type == events.PluginSettingsChanged {
		return
	}
	var dropped []string
	d.mu.Lock()
	for _, w := range d.workers {
		if !w.target.Enabled || !webhookWants(w.target, ev.Type) {
			continue
		}
		select {
		case w.queue <- ev:
		default:
			dropped = append(dropped, w.target.ID)
		}
	}
	d.mu.Unlock()
	for _, targetID := range dropped {
		log.Printf("maidoro: webhook target %s queue full, dropping %s", targetID, ev.Type)
	}
}

func (d *Dispatcher) runWorker(w *targetWorker) {
	defer d.wg.Done()
	for {
		select {
		case <-w.ctx.Done():
			return
		default:
		}
		select {
		case <-w.ctx.Done():
			return
		case ev := <-w.queue:
			if w.ctx.Err() != nil {
				return
			}
			d.mu.Lock()
			target := cloneWebhookTarget(w.target)
			d.mu.Unlock()
			d.deliverOne(w.ctx, target, ev, true)
		}
	}
}

func cloneWebhookTarget(in store.WebhookTarget) store.WebhookTarget {
	out := in
	if in.Events != nil {
		out.Events = append([]string(nil), in.Events...)
	}
	return out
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
