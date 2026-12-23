package automation

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"maidoro/internal/events"
	"maidoro/internal/store"
	"maidoro/internal/timer"
)

// Host is the control surface the local API and CLI share with the desktop app.
type Host interface {
	TimerSnapshot() timer.Snapshot
	TimerStart()
	TimerPause()
	TimerToggle()
	TimerSkip()
	TimerReset()
	ListTasks() store.TaskQueue
	AddTask(input store.TaskInput) (store.Task, error)
	ToggleTaskDone(id string) error
	TodaySummary() (store.DaySummary, error)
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

// Server is a loopback-only HTTP control API.
type Server struct {
	mu      sync.Mutex
	host    Host
	bus     *events.Bus
	token   string
	version string
	port    int
	httpSrv *http.Server
	ln      net.Listener
	lastErr string
}

// NewServer constructs a stopped local API server.
func NewServer(host Host, bus *events.Bus, version string) *Server {
	if version == "" {
		version = "0.1.0"
	}
	return &Server{host: host, bus: bus, version: version}
}

// Start binds 127.0.0.1:port. Port 0 picks an ephemeral port.
func (s *Server) Start(port int, token string) error {
	if s == nil {
		return fmt.Errorf("local api is nil")
	}
	s.Stop()
	if port < 0 {
		port = 0
	}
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
	mux.HandleFunc("/v1/status", s.auth(s.handleStatus))
	mux.HandleFunc("/v1/timer/start", s.auth(s.handleTimer("start")))
	mux.HandleFunc("/v1/timer/pause", s.auth(s.handleTimer("pause")))
	mux.HandleFunc("/v1/timer/toggle", s.auth(s.handleTimer("toggle")))
	mux.HandleFunc("/v1/timer/skip", s.auth(s.handleTimer("skip")))
	mux.HandleFunc("/v1/timer/reset", s.auth(s.handleTimer("reset")))
	mux.HandleFunc("/v1/tasks", s.auth(s.handleTasks))
	mux.HandleFunc("/v1/tasks/", s.auth(s.handleTaskDone))
	mux.HandleFunc("/v1/stats/today", s.auth(s.handleToday))
	mux.HandleFunc("/v1/events", s.auth(s.handleEvents))

	srv := &http.Server{
		Handler:           s.guardHost(actual, mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	s.mu.Lock()
	s.ln = ln
	s.httpSrv = srv
	s.token = token
	s.port = actual
	s.lastErr = ""
	s.mu.Unlock()

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("maidoro: local api stopped: %v", err)
			s.mu.Lock()
			s.lastErr = err.Error()
			s.mu.Unlock()
		}
	}()
	return nil
}

// Stop shuts the listener down.
func (s *Server) Stop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	srv := s.httpSrv
	s.httpSrv = nil
	s.ln = nil
	s.mu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	}
}

// Status reports bind state for Settings.
func (s *Server) Status(enabled bool, token string) LocalAPIStatus {
	if s == nil {
		return LocalAPIStatus{Enabled: enabled, Token: token}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return LocalAPIStatus{
		Enabled: enabled,
		Running: s.httpSrv != nil,
		Port:    s.port,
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
		host := r.Host
		if _, ok := allowed[host]; !ok {
			writeAPIError(w, http.StatusForbidden, "forbidden_host", "host must be loopback")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		want := s.token
		s.mu.Unlock()
		got := bearerToken(r.Header.Get("Authorization"))
		if want == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			writeAPIError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid bearer token")
			return
		}
		next(w, r)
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

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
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

func (s *Server) handleTimer(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.host.ListTasks())
	case http.MethodPost:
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

func (s *Server) handleTaskDone(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/v1/tasks/")
	id, rest, ok := strings.Cut(path, "/")
	if !ok || rest != "done" || strings.TrimSpace(id) == "" {
		writeAPIError(w, http.StatusNotFound, "not_found", "unknown task route")
		return
	}
	if err := s.host.ToggleTaskDone(id); err != nil {
		writeAPIError(w, http.StatusBadRequest, "task_rejected", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleToday(w http.ResponseWriter, r *http.Request) {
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

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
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

	ch, cancel := s.bus.Subscribe("sse-" + r.RemoteAddr + "-" + time.Now().Format("150405.000"))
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
