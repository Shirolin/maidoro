package media

import (
	"sync"

	"maidoro/internal/events"
	"maidoro/internal/store"
)

// PlaybackStatus is a simplified view of the current system media session.
type PlaybackStatus string

const (
	StatusUnknown PlaybackStatus = "unknown"
	StatusPlaying PlaybackStatus = "playing"
	StatusPaused  PlaybackStatus = "paused"
	StatusStopped PlaybackStatus = "stopped"
)

// State is the current media session snapshot.
type State struct {
	Available bool           `json:"available"`
	AppID     string         `json:"appId,omitempty"`
	Status    PlaybackStatus `json:"status"`
	CanPlay   bool           `json:"canPlay,omitempty"`
	CanPause  bool           `json:"canPause,omitempty"`
}

// Backend talks to the platform media session.
type Backend interface {
	Query() (State, error)
	Play() error
	Pause() error
}

// Coordinator applies focus/break events to the user's existing player.
type Coordinator struct {
	mu              sync.Mutex
	backend         Backend
	cfg             store.MediaSyncSettings
	pausedByMaidoro bool
	pausedByBreak   bool
	pausedAppID     string
	startedFocus    bool
	acting          bool
}

// NewCoordinator wraps a platform backend.
func NewCoordinator(backend Backend) *Coordinator {
	if backend == nil {
		backend = nopBackend{}
	}
	return &Coordinator{backend: backend, cfg: store.DefaultMediaSyncSettings()}
}

// SetSettings updates live media-sync preferences.
func (c *Coordinator) SetSettings(cfg store.MediaSyncSettings) {
	c.mu.Lock()
	wasEnabled := c.cfg.Enabled
	c.cfg = cfg
	if !cfg.Enabled {
		c.pausedByMaidoro = false
		c.pausedByBreak = false
		c.pausedAppID = ""
	}
	c.mu.Unlock()
	if wasEnabled && !cfg.Enabled {
		c.Close()
	}
}

// Enabled reports whether media sync is active.
func (c *Coordinator) Enabled() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg.Enabled
}

// Close releases platform media resources if the backend supports closing.
func (c *Coordinator) Close() {
	if closer, ok := c.backend.(interface{ Close() }); ok {
		closer.Close()
	}
}

// Query returns the current session state.
func (c *Coordinator) Query() (State, error) {
	return c.backend.Query()
}

// Play asks the current session to resume.
func (c *Coordinator) Play() error { return c.backend.Play() }

// Pause asks the current session to pause.
func (c *Coordinator) Pause() error { return c.backend.Pause() }

// Handle reacts to automation events without fighting a user who paused playback.
func (c *Coordinator) Handle(ev events.Event) {
	c.mu.Lock()
	cfg := c.cfg
	c.mu.Unlock()
	if !cfg.Enabled {
		return
	}
	switch ev.Type {
	case events.FocusStarted:
		c.onFocusStarted(cfg, false)
	case events.TimerResumed:
		if ev.Snapshot != nil && ev.Snapshot.Phase != store.PhaseFocus {
			return
		}
		c.onFocusStarted(cfg, true)
	case events.BreakStarted:
		if cfg.PauseOnBreak {
			c.pauseIfPlaying(true)
		}
	case events.TimerPaused:
		if cfg.PauseOnTimerStop {
			c.pauseIfPlaying(false)
		}
	case events.BreakEnded:
		// Resume is deferred to the next focus.started so auto-start focus stays in one place.
	}
}

func (c *Coordinator) onFocusStarted(cfg store.MediaSyncSettings, fromResume bool) {
	st, err := c.backend.Query()
	c.mu.Lock()
	first := !c.startedFocus
	ours := c.pausedByMaidoro
	fromBreak := c.pausedByBreak
	c.startedFocus = true
	c.mu.Unlock()
	if err != nil || !st.Available {
		return
	}
	if st.Status == StatusPlaying {
		c.mu.Lock()
		c.pausedByMaidoro = false
		c.pausedByBreak = false
		c.pausedAppID = ""
		c.mu.Unlock()
		return
	}
	shouldPlay := false
	switch {
	case ours && fromBreak:
		shouldPlay = cfg.ResumeAfterBreak
	case ours && !fromBreak:
		shouldPlay = cfg.PlayOnFocus
	case first && !fromResume:
		shouldPlay = cfg.PlayOnFocus
	}
	if !shouldPlay {
		if ours && fromBreak {
			c.mu.Lock()
			c.pausedByMaidoro = false
			c.pausedByBreak = false
			c.pausedAppID = ""
			c.mu.Unlock()
		}
		return
	}
	c.mu.Lock()
	sameApp := c.pausedAppID == "" || st.AppID == "" || c.pausedAppID == st.AppID
	c.mu.Unlock()
	if sameApp {
		if st.Status != StatusPlaying {
			c.mu.Lock()
			c.acting = true
			c.mu.Unlock()
			_ = c.backend.Play()
			c.mu.Lock()
			c.acting = false
			c.pausedByMaidoro = false
			c.pausedByBreak = false
			c.pausedAppID = ""
			c.mu.Unlock()
		}
	}
}

func (c *Coordinator) pauseIfPlaying(fromBreak bool) {
	st, err := c.backend.Query()
	if err != nil {
		return
	}
	if st.Status != StatusPlaying {
		if st.Status == StatusPaused || st.Status == StatusStopped {
			c.mu.Lock()
			c.pausedByMaidoro = false
			c.pausedByBreak = false
			c.pausedAppID = ""
			c.mu.Unlock()
		}
		return
	}
	if st.Status == StatusPlaying {
		c.mu.Lock()
		c.acting = true
		c.mu.Unlock()
		err := c.backend.Pause()
		c.mu.Lock()
		c.acting = false
		if err != nil {
			c.mu.Unlock()
			return
		}
		c.pausedByMaidoro = true
		c.pausedByBreak = fromBreak
		c.pausedAppID = st.AppID
		c.mu.Unlock()
	}
}

// NotePlayback reacts to SMTC playback changes, including a user pausing by hand.
func (c *Coordinator) NotePlayback(st State) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.acting {
		return
	}
	if st.Status == StatusPaused || st.Status == StatusStopped {
		if c.pausedByMaidoro && (c.pausedAppID == "" || st.AppID == "" || c.pausedAppID == st.AppID) {
			// Stay attributed to Maidoro until focus resumes or the user clearly took over
			// after we already recorded our pause. A later user pause is detected when
			// pauseIfPlaying sees the session already paused and clears the flag.
			return
		}
		c.pausedByMaidoro = false
		c.pausedByBreak = false
		c.pausedAppID = ""
	}
	if st.Status == StatusPlaying {
		c.pausedByMaidoro = false
		c.pausedByBreak = false
		c.pausedAppID = ""
	}
}

// PausedByMaidoro reports whether the last pause was issued by Maidoro.
func (c *Coordinator) PausedByMaidoro() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pausedByMaidoro
}

// PausedAppID returns the player Maidoro last paused.
func (c *Coordinator) PausedAppID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pausedAppID
}

type nopBackend struct{}

func (nopBackend) Query() (State, error) {
	return State{Status: StatusUnknown, CanPlay: true, CanPause: true}, nil
}
func (nopBackend) Play() error  { return nil }
func (nopBackend) Pause() error { return nil }

// NewPlatformBackend returns the OS media backend.
func NewPlatformBackend() Backend {
	return newPlatformBackend()
}
