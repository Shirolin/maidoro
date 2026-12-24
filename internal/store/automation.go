package store

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	maxWebhookCount     = 16
	maxWebhookNameRunes = 40
	maxWebhookURLLen    = 2048
	maxWebhookSecretLen = 128
	defaultLocalAPIPort = 38421
	minLocalAPIPort     = 1024
	maxLocalAPIPort     = 65535
)

var allowedWebhookEvents = map[string]struct{}{
	"focus.started":    {},
	"focus.completed":  {},
	"break.started":    {},
	"break.ended":      {},
	"timer.paused":     {},
	"timer.resumed":    {},
	"round.skipped":    {},
	"task.completed":   {},
	"settings.changed": {},
	"lock.changed":     {},
}

// WebhookTarget is one outbound automation endpoint.
type WebhookTarget struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	Enabled bool     `json:"enabled"`
	Events  []string `json:"events,omitempty"`
	Secret  string   `json:"secret,omitempty"`
}

// LocalAPISettings controls the loopback HTTP control surface.
type LocalAPISettings struct {
	Enabled bool `json:"enabled"`
	Port    int  `json:"port"`
}

// AutomationSettings holds webhook and local API preferences.
type AutomationSettings struct {
	Webhooks []WebhookTarget  `json:"webhooks"`
	LocalAPI LocalAPISettings `json:"localApi"`
}

// MediaSyncSettings controls play/pause of the user's existing media session.
type MediaSyncSettings struct {
	Enabled          bool `json:"enabled"`
	PlayOnFocus      bool `json:"playOnFocus"`
	PauseOnBreak     bool `json:"pauseOnBreak"`
	PauseOnTimerStop bool `json:"pauseOnTimerStop"`
	ResumeAfterBreak bool `json:"resumeAfterBreak"`
}

// DefaultMediaSyncSettings keeps media linking off until the user opts in.
func DefaultMediaSyncSettings() MediaSyncSettings {
	return MediaSyncSettings{
		PlayOnFocus:      true,
		PauseOnBreak:     true,
		PauseOnTimerStop: true,
		ResumeAfterBreak: true,
	}
}

func normalizeMediaSyncSettings(in MediaSyncSettings) MediaSyncSettings {
	def := DefaultMediaSyncSettings()
	// Zero value from old settings.json should keep the recommended defaults, with Enabled left false.
	if !in.Enabled && !in.PlayOnFocus && !in.PauseOnBreak && !in.PauseOnTimerStop && !in.ResumeAfterBreak {
		return def
	}
	return in
}

// DefaultAutomationSettings keeps outbound automation off until the user opts in.
func DefaultAutomationSettings() AutomationSettings {
	return AutomationSettings{
		Webhooks: []WebhookTarget{},
		LocalAPI: LocalAPISettings{Port: defaultLocalAPIPort},
	}
}

func cloneAutomationSettings(in AutomationSettings) AutomationSettings {
	out := in
	if in.Webhooks == nil {
		out.Webhooks = []WebhookTarget{}
		return out
	}
	out.Webhooks = make([]WebhookTarget, len(in.Webhooks))
	for i, wh := range in.Webhooks {
		wh.Events = append([]string(nil), wh.Events...)
		out.Webhooks[i] = wh
	}
	return out
}

func normalizeAutomationSettings(in AutomationSettings) AutomationSettings {
	out := DefaultAutomationSettings()
	if in.LocalAPI.Port == 0 {
		out.LocalAPI.Port = defaultLocalAPIPort
	} else {
		out.LocalAPI.Port = min(max(in.LocalAPI.Port, minLocalAPIPort), maxLocalAPIPort)
	}
	out.LocalAPI.Enabled = in.LocalAPI.Enabled

	seen := make(map[string]struct{})
	for _, raw := range in.Webhooks {
		if len(out.Webhooks) >= maxWebhookCount {
			break
		}
		wh, ok := normalizeWebhookTarget(raw)
		if !ok {
			continue
		}
		if _, dup := seen[wh.ID]; dup {
			continue
		}
		seen[wh.ID] = struct{}{}
		out.Webhooks = append(out.Webhooks, wh)
	}
	return out
}

func normalizeWebhookTarget(in WebhookTarget) (WebhookTarget, bool) {
	id := strings.TrimSpace(in.ID)
	name := strings.TrimSpace(in.Name)
	rawURL := strings.TrimSpace(in.URL)
	if id == "" || rawURL == "" || utf8.RuneCountInString(rawURL) > maxWebhookURLLen {
		return WebhookTarget{}, false
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return WebhookTarget{}, false
	}
	if name == "" {
		name = id
	}
	if utf8.RuneCountInString(name) > maxWebhookNameRunes {
		name = string([]rune(name)[:maxWebhookNameRunes])
	}
	secret := strings.TrimSpace(in.Secret)
	if utf8.RuneCountInString(secret) > maxWebhookSecretLen {
		secret = string([]rune(secret)[:maxWebhookSecretLen])
	}
	events := make([]string, 0, len(in.Events))
	seen := make(map[string]struct{})
	for _, ev := range in.Events {
		ev = strings.TrimSpace(ev)
		if _, ok := allowedWebhookEvents[ev]; !ok {
			continue
		}
		if _, dup := seen[ev]; dup {
			continue
		}
		seen[ev] = struct{}{}
		events = append(events, ev)
	}
	return WebhookTarget{
		ID:      id,
		Name:    name,
		URL:     rawURL,
		Enabled: in.Enabled,
		Events:  events,
		Secret:  secret,
	}, true
}

// RedactBackupSettings clears webhook secrets before a backup is written.
func RedactBackupSettings(cfg Settings) Settings {
	cfg = cloneSettings(cfg)
	for i := range cfg.Automation.Webhooks {
		cfg.Automation.Webhooks[i].Secret = ""
	}
	return cfg
}
