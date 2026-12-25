package store

import "slices"

// PluginSettings stores which discovered plugins the user has enabled.
type PluginSettings struct {
	EnabledIDs []string `json:"enabledIds"`
}

// DefaultPluginSettings leaves every plugin disabled until the user opts in.
func DefaultPluginSettings() PluginSettings {
	return PluginSettings{EnabledIDs: []string{}}
}

func clonePluginSettings(in PluginSettings) PluginSettings {
	return PluginSettings{EnabledIDs: slices.Clone(in.EnabledIDs)}
}

func normalizePluginSettings(in PluginSettings) PluginSettings {
	return PluginSettings{EnabledIDs: normalizeStringList(in.EnabledIDs, false, false, 0, len(in.EnabledIDs))}
}

// PluginEnabled reports whether id is in the enabled list.
func PluginEnabled(cfg PluginSettings, id string) bool {
	return slices.Contains(cfg.EnabledIDs, id)
}
