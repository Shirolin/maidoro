package store

import "strings"

// PluginSettings stores which discovered plugins the user has enabled.
type PluginSettings struct {
	EnabledIDs []string `json:"enabledIds"`
}

// DefaultPluginSettings leaves every plugin disabled until the user opts in.
func DefaultPluginSettings() PluginSettings {
	return PluginSettings{EnabledIDs: []string{}}
}

func clonePluginSettings(in PluginSettings) PluginSettings {
	return PluginSettings{EnabledIDs: append([]string(nil), in.EnabledIDs...)}
}

func normalizePluginSettings(in PluginSettings) PluginSettings {
	out := DefaultPluginSettings()
	seen := make(map[string]struct{})
	for _, id := range in.EnabledIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out.EnabledIDs = append(out.EnabledIDs, id)
	}
	return out
}

// PluginEnabled reports whether id is in the enabled list.
func PluginEnabled(cfg PluginSettings, id string) bool {
	for _, item := range cfg.EnabledIDs {
		if item == id {
			return true
		}
	}
	return false
}
