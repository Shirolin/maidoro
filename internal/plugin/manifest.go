package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var pluginIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,47}$`)

var allowedPermissions = map[string]struct{}{
	"timer:read":     {},
	"timer:control":  {},
	"tasks:read":     {},
	"tasks:write":    {},
	"records:read":   {},
	"media:control":  {},
	"notify":         {},
	"kv":             {},
}

var allowedEvents = map[string]struct{}{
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

var allowedSettingTypes = map[string]struct{}{
	"string":  {},
	"secret":  {},
	"boolean": {},
	"number":  {},
}

// SettingField declares one user-editable plugin setting rendered in Settings.
type SettingField struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
	Default     any    `json:"default,omitempty"`
}

// Manifest is the plugin.json contract.
type Manifest struct {
	SchemaVersion  int            `json:"schemaVersion"`
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Version        string         `json:"version"`
	Description    string         `json:"description,omitempty"`
	Command        string         `json:"command"`
	Args           []string       `json:"args,omitempty"`
	Events         []string       `json:"events,omitempty"`
	Permissions    []string       `json:"permissions,omitempty"`
	SettingsSchema []SettingField `json:"settingsSchema,omitempty"`
	Dir            string         `json:"-"`
}

// LoadManifest reads and validates plugin.json in dir.
func LoadManifest(dir string) (Manifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, err
	}
	m.Dir = dir
	if err := ValidateManifest(m); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// ValidateManifest rejects unsafe or incomplete plugin manifests.
func ValidateManifest(m Manifest) error {
	if m.SchemaVersion != 1 {
		return fmt.Errorf("unsupported schemaVersion %d", m.SchemaVersion)
	}
	if !pluginIDPattern.MatchString(m.ID) {
		return fmt.Errorf("invalid plugin id %q", m.ID)
	}
	if strings.TrimSpace(m.Name) == "" || strings.TrimSpace(m.Version) == "" {
		return fmt.Errorf("name and version are required")
	}
	cmd := strings.TrimSpace(m.Command)
	if cmd == "" {
		return fmt.Errorf("command is required")
	}
	if strings.Contains(cmd, "..") {
		return fmt.Errorf("command must not contain ..")
	}
	if filepath.IsAbs(cmd) {
		return fmt.Errorf("command must be relative or a bare executable name")
	}
	for _, perm := range m.Permissions {
		if _, ok := allowedPermissions[perm]; !ok {
			return fmt.Errorf("unknown permission %q", perm)
		}
	}
	for _, ev := range m.Events {
		if _, ok := allowedEvents[ev]; !ok {
			return fmt.Errorf("unknown event %q", ev)
		}
	}
	seenKeys := make(map[string]struct{}, len(m.SettingsSchema))
	for _, field := range m.SettingsSchema {
		key := strings.TrimSpace(field.Key)
		if key == "" {
			return fmt.Errorf("settingsSchema field key is required")
		}
		if _, dup := seenKeys[key]; dup {
			return fmt.Errorf("duplicate settingsSchema key %q", key)
		}
		seenKeys[key] = struct{}{}
		if _, ok := allowedSettingTypes[field.Type]; !ok {
			return fmt.Errorf("unsupported settingsSchema type %q for key %q", field.Type, key)
		}
	}
	return nil
}

// ResolveCommand returns the executable path and args without invoking a shell.
func ResolveCommand(m Manifest) (string, []string, error) {
	cmd := strings.TrimSpace(m.Command)
	if strings.ContainsAny(cmd, `/\`) {
		full := filepath.Join(m.Dir, cmd)
		rel, err := filepath.Rel(m.Dir, full)
		if err != nil || strings.HasPrefix(rel, "..") {
			return "", nil, fmt.Errorf("command escapes plugin directory")
		}
		return full, append([]string(nil), m.Args...), nil
	}
	local := filepath.Join(m.Dir, cmd)
	if _, err := os.Stat(local); err == nil {
		return local, append([]string(nil), m.Args...), nil
	}
	if filepath.Ext(cmd) == "" {
		for _, ext := range []string{".exe", ".cmd", ".bat"} {
			candidate := local + ext
			if _, err := os.Stat(candidate); err == nil {
				return candidate, append([]string(nil), m.Args...), nil
			}
		}
	}
	return cmd, append([]string(nil), m.Args...), nil
}

// ScanDir loads every subdirectory that contains a valid plugin.json. Later dirs override earlier ids.
func ScanDir(dirs ...string) []Manifest {
	found := make(map[string]Manifest)
	order := make([]string, 0)
	for _, root := range dirs {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			m, err := LoadManifest(filepath.Join(root, entry.Name()))
			if err != nil {
				continue
			}
			if _, ok := found[m.ID]; !ok {
				order = append(order, m.ID)
			}
			found[m.ID] = m
		}
	}
	out := make([]Manifest, 0, len(order))
	for _, id := range order {
		out = append(out, found[id])
	}
	return out
}

// HasPermission reports whether the manifest declared perm.
func HasPermission(m Manifest, perm string) bool {
	for _, item := range m.Permissions {
		if item == perm {
			return true
		}
	}
	return false
}

// WantsEvent reports whether the plugin subscribed to typ. Empty means none.
func WantsEvent(m Manifest, typ string) bool {
	for _, item := range m.Events {
		if item == typ {
			return true
		}
	}
	return false
}
