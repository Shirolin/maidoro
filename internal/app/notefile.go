package app

import (
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"maidoro/internal/i18n"
	"maidoro/internal/store"
)

// NoteSyncResult is returned by SyncDailyNote.
type NoteSyncResult struct {
	OK      bool   `json:"ok"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message,omitempty"`
}

// DirPickResult is returned by SelectNoteSyncDir.
type DirPickResult struct {
	OK       bool   `json:"ok"`
	Canceled bool   `json:"canceled,omitempty"`
	Path     string `json:"path,omitempty"`
	Message  string `json:"message,omitempty"`
}

func (c *Controller) writeDailyNote(now time.Time, requireEnabled bool) (path, locale string, err error) {
	c.mu.Lock()
	noteCfg := c.settings.NoteSync
	goalMinutes := c.settings.DailyGoalMinutes
	locale = i18n.Resolve(c.settings.Language)
	c.mu.Unlock()

	if requireEnabled && !noteCfg.Enabled {
		return "", locale, nil
	}
	if strings.TrimSpace(noteCfg.Dir) == "" {
		return "", locale, nil
	}
	markdown, err := c.store.DailyMarkdown(now, goalMinutes, locale)
	if err != nil {
		return "", locale, err
	}
	path, err = store.WriteDailyNoteFile(noteCfg.Dir, noteCfg.FilenameTemplate, now, markdown)
	return path, locale, err
}

func (c *Controller) syncDailyNote(now time.Time) error {
	_, _, err := c.writeDailyNote(now, true)
	return err
}

// GetDailyMarkdown returns today's localized Markdown focus report.
func (a *AppRPC) GetDailyMarkdown() string {
	a.c.mu.Lock()
	goalMinutes := a.c.settings.DailyGoalMinutes
	locale := i18n.Resolve(a.c.settings.Language)
	a.c.mu.Unlock()

	markdown, err := a.c.store.DailyMarkdown(time.Now(), goalMinutes, locale)
	if err != nil {
		log.Printf("maidoro: build daily markdown failed: %v", err)
		return ""
	}
	return markdown
}

// SyncDailyNote writes today's report into the configured local notes folder.
func (a *AppRPC) SyncDailyNote() NoteSyncResult {
	path, locale, err := a.c.writeDailyNote(time.Now(), false)
	if err != nil {
		return NoteSyncResult{OK: false, Message: i18n.T(locale, "noteSync.err.write", err)}
	}
	if path == "" {
		return NoteSyncResult{OK: false, Message: i18n.T(locale, "noteSync.err.noDir")}
	}
	return NoteSyncResult{OK: true, Path: path, Message: i18n.T(locale, "noteSync.success", path)}
}

// SelectNoteSyncDir opens a native folder picker for the local notes directory.
func (a *AppRPC) SelectNoteSyncDir() DirPickResult {
	a.c.mu.Lock()
	parent := a.c.settingsWin
	locale := i18n.Resolve(a.c.settings.Language)
	a.c.mu.Unlock()

	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    parent,
		Title:     i18n.T(locale, "dialog.noteSyncDir.title"),
		Directory: true,
	})
	if err != nil {
		return DirPickResult{Message: err.Error()}
	}
	if len(paths) == 0 || paths[0] == "" {
		return DirPickResult{Canceled: true}
	}
	return DirPickResult{OK: true, Path: paths[0]}
}
