package automation

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"maidoro/internal/events"
	"maidoro/internal/media"
	"maidoro/internal/store"
	"maidoro/internal/timer"
)

// Host is the unified control surface shared by the local API, CLI, and sidecar plugins.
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

// PluginDataStore provides isolated KV and settings access for authenticated plugins.
type PluginDataStore interface {
	KVGet(pluginID, key string) (any, error)
	KVSet(pluginID, key string, value any) error
	KVDelete(pluginID, key string) error
	KVList(pluginID string) ([]string, error)
	SettingsGet(pluginID string) (map[string]any, error)
}

// PluginGrant binds an ephemeral bearer token to one running plugin's identity and scopes.
type PluginGrant struct {
	PluginID    string
	Permissions map[string]bool
	Events      map[string]bool
}

type authPrincipal struct {
	isUser bool
	plugin *PluginGrant
}

type notifyWindow struct {
	times []time.Time
}

// StatusPayload is returned by GET /v1/status.
type StatusPayload struct {
	Timer      timer.Snapshot `json:"timer"`
	ActiveTask *store.Task    `json:"activeTask,omitempty"`
}

// LocalAPIStatus is shown in Settings.
type LocalAPIStatus struct {
	Enabled bool   `json:"enabled"`
	Running bool   `json:"running"`
	Port    int    `json:"port"`
	Token   string `json:"token,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Server is a loopback-only HTTP + SSE control API shared by CLI, scripts, and sidecar plugins.
type Server struct {
	mu           sync.Mutex
	host         Host
	bus          *events.Bus
	pluginStore  PluginDataStore
	token        string // non-empty only when user Local API is enabled
	version      string
	port         int
	userPort     int
	httpSrv      *http.Server
	ln           net.Listener
	lastErr      string
	pluginGrants map[string]PluginGrant
	notifyRates  map[string]*notifyWindow
}

// NewServer constructs a stopped local API server.
func NewServer(host Host, bus *events.Bus, version string) *Server {
	if version == "" {
		version = "0.9.0"
	}
	return &Server{
		host:         host,
		bus:          bus,
		version:      version,
		pluginGrants: make(map[string]PluginGrant),
		notifyRates:  make(map[string]*notifyWindow),
	}
}

// SetPluginStore attaches the per-plugin KV and settings backend.
func (s *Server) SetPluginStore(ps PluginDataStore) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.pluginStore = ps
	s.mu.Unlock()
}

// RegisterPluginToken authorizes an ephemeral scoped token for a running sidecar plugin.
func (s *Server) RegisterPluginToken(token string, grant PluginGrant) {
	if s == nil || token == "" {
		return
	}
	s.mu.Lock()
	s.pluginGrants[token] = grant
	s.mu.Unlock()
}

// UnregisterPluginToken revokes a plugin's scoped token.
func (s *Server) UnregisterPluginToken(token string) {
	if s == nil || token == "" {
		return
	}
	s.mu.Lock()
	delete(s.pluginGrants, token)
	s.mu.Unlock()
}

// EnsureRunningForPlugins guarantees the loopback API is listening so sidecar plugins
// can connect even when the user-facing Local API is disabled.
func (s *Server) EnsureRunningForPlugins() (int, error) {
	if s == nil {
		return 0, fmt.Errorf("local api is nil")
	}
	s.mu.Lock()
	if s.httpSrv != nil && s.port > 0 {
		port := s.port
		s.mu.Unlock()
		return port, nil
	}
	s.mu.Unlock()
	if err := s.startListener(0, ""); err != nil {
		return 0, err
	}
	return s.Port(), nil
}

// Start binds 127.0.0.1:port for the user-facing Local API. Port 0 picks an ephemeral port.
func (s *Server) Start(port int, token string) error {
	if s == nil {
		return fmt.Errorf("local api is nil")
	}
	if port < 0 {
		port = 0
	}
	s.mu.Lock()
	// Hot-swap token without disturbing active plugin connections when already bound to the target port.
	if s.httpSrv != nil && port > 0 && s.port == port {
		s.token = token
		s.userPort = port
		s.lastErr = ""
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()
	return s.startListener(port, token)
}

func (s *Server) startListener(port int, userToken string) error {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		s.mu.Lock()
		s.lastErr = err.Error()
		s.mu.Unlock()
		return err
	}
	actual := ln.Addr().(*net.TCPAddr).Port
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/health", s.handleHealth)
	mux.HandleFunc("/v1/status", s.auth("timer:read", s.handleStatus))
	mux.HandleFunc("/v1/timer/start", s.auth("timer:control", s.handleTimer("start")))
	mux.HandleFunc("/v1/timer/pause", s.auth("timer:control", s.handleTimer("pause")))
	mux.HandleFunc("/v1/timer/toggle", s.auth("timer:control", s.handleTimer("toggle")))
	mux.HandleFunc("/v1/timer/skip", s.auth("timer:control", s.handleTimer("skip")))
	mux.HandleFunc("/v1/timer/reset", s.auth("timer:control", s.handleTimer("reset")))
	mux.HandleFunc("/v1/tasks", s.authDynamic(s.handleTasks))
	mux.HandleFunc("/v1/tasks/", s.auth("tasks:write", s.handleTaskSubroute))
	mux.HandleFunc("/v1/stats/today", s.auth("records:read", s.handleToday))
	mux.HandleFunc("/v1/stats/weekly", s.auth("records:read", s.handleWeekly))
	mux.HandleFunc("/v1/media", s.auth("media:control", s.handleMediaState))
	mux.HandleFunc("/v1/media/play", s.auth("media:control", s.handleMediaAction(true)))
	mux.HandleFunc("/v1/media/pause", s.auth("media:control", s.handleMediaAction(false)))
	mux.HandleFunc("/v1/notify", s.auth("notify", s.handleNotify))
	mux.HandleFunc("/v1/events", s.auth("", s.handleEvents))
	mux.HandleFunc("/v1/plugin/kv", s.authPluginOnly("kv", s.handlePluginKVList))
	mux.HandleFunc("/v1/plugin/kv/", s.authPluginOnly("kv", s.handlePluginKVKey))
	mux.HandleFunc("/v1/plugin/settings", s.authPluginOnly("", s.handlePluginSettings))

	srv := &http.Server{
		Handler:           s.guardHost(actual, mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	s.mu.Lock()
	prevSrv := s.httpSrv
	s.ln = ln
	s.httpSrv = srv
	s.token = userToken
	s.port = actual
	if userToken != "" {
		s.userPort = actual
	}
	s.lastErr = ""
	s.mu.Unlock()

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("maidoro: local api stopped: %v", err)
			s.mu.Lock()
			if s.httpSrv == srv {
				s.lastErr = err.Error()
			}
			s.mu.Unlock()
		}
	}()
	shutdownHTTPServer(prevSrv)
	return nil
}

// DisableUserAPI revokes user-token access; stops the listener if no plugins are active.
func (s *Server) DisableUserAPI() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.token = ""
	s.userPort = 0
	hasPlugins := len(s.pluginGrants) > 0
	s.mu.Unlock()
	if !hasPlugins {
		s.stopListener()
	}
}

// Stop shuts the listener down completely (used on application shutdown).
func (s *Server) Stop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.token = ""
	s.userPort = 0
	s.pluginGrants = make(map[string]PluginGrant)
	s.mu.Unlock()
	s.stopListener()
}

func (s *Server) stopListener() {
	s.mu.Lock()
	srv := s.httpSrv
	s.httpSrv = nil
	s.ln = nil
	s.port = 0
	s.mu.Unlock()
	shutdownHTTPServer(srv)
}

func shutdownHTTPServer(srv *http.Server) {
	if srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	_ = srv.Shutdown(ctx)
	cancel()
}

// Status reports user-facing Local API state for Settings.
func (s *Server) Status(enabled bool, token string) LocalAPIStatus {
	if s == nil {
		return LocalAPIStatus{Enabled: enabled, Token: token}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	running := s.httpSrv != nil && s.token != ""
	port := s.userPort
	if !running {
		port = 0
	}
	return LocalAPIStatus{
		Enabled: enabled,
		Running: running,
		Port:    port,
		Token:   token,
		Error:   s.lastErr,
	}
}

// Port returns the bound port, or 0 when stopped.
func (s *Server) Port() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.port
}

func (s *Server) guardHost(port int, next http.Handler) http.Handler {
	allowed := map[string]struct{}{
		fmt.Sprintf("127.0.0.1:%d", port): {},
		fmt.Sprintf("localhost:%d", port): {},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := allowed[r.Host]; !ok {
			writeAPIError(w, http.StatusForbidden, "forbidden_host", "host must be loopback")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authenticate(r *http.Request) (authPrincipal, bool) {
	got := bearerToken(r.Header.Get("Authorization"))
	if got == "" {
		return authPrincipal{}, false
	}
	s.mu.Lock()
	userTok := s.token
	if userTok != "" && subtle.ConstantTimeCompare([]byte(got), []byte(userTok)) == 1 {
		s.mu.Unlock()
		return authPrincipal{isUser: true}, true
	}
	for tok, grant := range s.pluginGrants {
		if subtle.ConstantTimeCompare([]byte(got), []byte(tok)) == 1 {
			cp := grant
			s.mu.Unlock()
			return authPrincipal{plugin: &cp}, true
		}
	}
	s.mu.Unlock()
	return authPrincipal{}, false
}

func (s *Server) auth(needPerm string, next func(http.ResponseWriter, *http.Request, authPrincipal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := s.authenticate(r)
		if !ok {
			writeAPIError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid bearer token")
			return
		}
		if p.plugin != nil && needPerm != "" && !p.plugin.Permissions[needPerm] {
			writeAPIError(w, http.StatusForbidden, "permission_denied", "missing permission: "+needPerm)
			return
		}
		next(w, r, p)
	}
}

func (s *Server) authDynamic(next func(http.ResponseWriter, *http.Request, authPrincipal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := s.authenticate(r)
		if !ok {
			writeAPIError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid bearer token")
			return
		}
		next(w, r, p)
	}
}

func (s *Server) authPluginOnly(needPerm string, next func(http.ResponseWriter, *http.Request, *PluginGrant)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := s.authenticate(r)
		if !ok {
			writeAPIError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid bearer token")
			return
		}
		if p.plugin == nil {
			writeAPIError(w, http.StatusForbidden, "plugin_only", "endpoint requires a plugin token")
			return
		}
		if needPerm != "" && !p.plugin.Permissions[needPerm] {
			writeAPIError(w, http.StatusForbidden, "permission_denied", "missing permission: "+needPerm)
			return
		}
		next(w, r, p.plugin)
	}
}

func bearerToken(header string) string {
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(header, prefix))
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": s.version})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request, _ authPrincipal) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	writeJSON(w, http.StatusOK, s.statusPayload())
}

func (s *Server) statusPayload() StatusPayload {
	payload := StatusPayload{Timer: s.host.TimerSnapshot()}
	q := s.host.ListTasks()
	if q.ActiveTaskID != "" {
		for i := range q.Tasks {
			if q.Tasks[i].ID == q.ActiveTaskID {
				task := q.Tasks[i]
				payload.ActiveTask = &task
				break
			}
		}
	}
	return payload
}

func (s *Server) handleTimer(action string) func(http.ResponseWriter, *http.Request, authPrincipal) {
	return func(w http.ResponseWriter, r *http.Request, _ authPrincipal) {
		if r.Method != http.MethodPost {
			writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
			return
		}
		switch action {
		case "start":
			s.host.TimerStart()
		case "pause":
			s.host.TimerPause()
		case "toggle":
			s.host.TimerToggle()
		case "skip":
			s.host.TimerSkip()
		case "reset":
			s.host.TimerReset()
		}
		writeJSON(w, http.StatusOK, s.host.TimerSnapshot())
	}
}

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request, p authPrincipal) {
	switch r.Method {
	case http.MethodGet:
		if p.plugin != nil && !p.plugin.Permissions["tasks:read"] {
			writeAPIError(w, http.StatusForbidden, "permission_denied", "missing permission: tasks:read")
			return
		}
		writeJSON(w, http.StatusOK, s.host.ListTasks())
	case http.MethodPost:
		if p.plugin != nil && !p.plugin.Permissions["tasks:write"] {
			writeAPIError(w, http.StatusForbidden, "permission_denied", "missing permission: tasks:write")
			return
		}
		var input store.TaskInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeAPIError(w, http.StatusBadRequest, "invalid_json", "invalid task payload")
			return
		}
		task, err := s.host.AddTask(input)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "task_rejected", err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, task)
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET or POST required")
	}
}

func (s *Server) handleTaskSubroute(w http.ResponseWriter, r *http.Request, _ authPrincipal) {
	path := strings.TrimPrefix(r.URL.Path, "/v1/tasks/")
	id, rest, hasRest := strings.Cut(path, "/")
	id = strings.TrimSpace(id)
	if id == "" {
		writeAPIError(w, http.StatusNotFound, "not_found", "unknown task route")
		return
	}
	if !hasRest {
		if r.Method != http.MethodPatch {
			writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "PATCH required")
			return
		}
		var patch store.TaskPatch
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			writeAPIError(w, http.StatusBadRequest, "invalid_json", "invalid task patch")
			return
		}
		if err := s.host.UpdateTask(id, patch); err != nil {
			writeAPIError(w, http.StatusBadRequest, "task_rejected", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	switch rest {
	case "done":
		if err := s.host.ToggleTaskDone(id); err != nil {
			writeAPIError(w, http.StatusBadRequest, "task_rejected", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case "select":
		if err := s.host.SelectActiveTask(id); err != nil {
			writeAPIError(w, http.StatusBadRequest, "task_rejected", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeAPIError(w, http.StatusNotFound, "not_found", "unknown task route")
	}
}

func (s *Server) handleToday(w http.ResponseWriter, r *http.Request, _ authPrincipal) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	sum, err := s.host.TodaySummary()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "store_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *Server) handleWeekly(w http.ResponseWriter, r *http.Request, _ authPrincipal) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			offset = n
		}
	}
	writeJSON(w, http.StatusOK, s.host.WeeklyReport(offset))
}

func (s *Server) handleMediaState(w http.ResponseWriter, r *http.Request, _ authPrincipal) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	writeJSON(w, http.StatusOK, s.host.MediaState())
}

func (s *Server) handleMediaAction(play bool) func(http.ResponseWriter, *http.Request, authPrincipal) {
	return func(w http.ResponseWriter, r *http.Request, _ authPrincipal) {
		if r.Method != http.MethodPost {
			writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
			return
		}
		var err error
		if play {
			err = s.host.MediaPlay()
		} else {
			err = s.host.MediaPause()
		}
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "media_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, s.host.MediaState())
	}
}

func (s *Server) handleNotify(w http.ResponseWriter, r *http.Request, p authPrincipal) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	var req struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_json", "invalid notify payload")
		return
	}
	caller := "_user"
	if p.plugin != nil {
		caller = p.plugin.PluginID
	}
	if !s.allowNotify(caller) {
		writeAPIError(w, http.StatusTooManyRequests, "rate_limited", "notify rate limited")
		return
	}
	s.host.Notify(req.Title, req.Body)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) allowNotify(caller string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	win := s.notifyRates[caller]
	if win == nil {
		win = &notifyWindow{}
		s.notifyRates[caller] = win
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

func (s *Server) handlePluginKVList(w http.ResponseWriter, r *http.Request, grant *PluginGrant) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	ps := s.getPluginStore()
	if ps == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "store_unavailable", "plugin store unavailable")
		return
	}
	keys, err := ps.KVList(grant.PluginID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "kv_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": keys})
}

func (s *Server) handlePluginKVKey(w http.ResponseWriter, r *http.Request, grant *PluginGrant) {
	ps := s.getPluginStore()
	if ps == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "store_unavailable", "plugin store unavailable")
		return
	}
	rawKey := strings.TrimPrefix(r.URL.Path, "/v1/plugin/kv/")
	key, err := url.PathUnescape(rawKey)
	if err != nil || strings.TrimSpace(key) == "" {
		writeAPIError(w, http.StatusBadRequest, "invalid_key", "key is required")
		return
	}
	switch r.Method {
	case http.MethodGet:
		val, err := ps.KVGet(grant.PluginID, key)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "kv_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"value": val})
	case http.MethodPut:
		var req struct {
			Value any `json:"value"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "invalid_json", "invalid kv payload")
			return
		}
		if err := ps.KVSet(grant.PluginID, key, req.Value); err != nil {
			writeAPIError(w, http.StatusBadRequest, "kv_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case http.MethodDelete:
		if err := ps.KVDelete(grant.PluginID, key); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "kv_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET, PUT, or DELETE required")
	}
}

func (s *Server) handlePluginSettings(w http.ResponseWriter, r *http.Request, grant *PluginGrant) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	ps := s.getPluginStore()
	if ps == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "store_unavailable", "plugin store unavailable")
		return
	}
	vals, err := ps.SettingsGet(grant.PluginID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "settings_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, vals)
}

func (s *Server) getPluginStore() PluginDataStore {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pluginStore
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request, p authPrincipal) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeAPIError(w, http.StatusInternalServerError, "sse_unsupported", "streaming unsupported")
		return
	}
	if s.bus == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "bus_unavailable", "event bus unavailable")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher.Flush()

	ch, cancel := s.bus.Subscribe("sse-" + r.RemoteAddr + "-" + strconv.FormatInt(time.Now().UnixNano(), 10))
	defer cancel()
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			if _, err := fmt.Fprintf(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case ev, ok := <-ch:
			if !ok {
				return
			}
			// Scope plugin.settings.changed strictly to the owning plugin.
			if ev.Type == events.PluginSettingsChanged {
				if p.plugin == nil || ev.PluginID != p.plugin.PluginID {
					continue
				}
			} else if p.plugin != nil {
				// Sidecar plugins only receive events declared in their manifest.
				if !p.plugin.Events[string(ev.Type)] {
					continue
				}
			}
			data, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, data); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}
