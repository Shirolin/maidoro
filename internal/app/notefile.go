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

func (c *Controller) syncDailyNote(now time.Time) error {
	c.mu.Lock()
	noteCfg := c.settings.NoteSync
	goalMinutes := c.settings.DailyGoalMinutes
	locale := i18n.Resolve(c.settings.Language)
	c.mu.Unlock()

	if !noteCfg.Enabled || strings.TrimSpace(noteCfg.Dir) == "" {
		return nil
	}
	markdown, err := c.store.DailyMarkdown(now, goalMinutes, locale)
	if err != nil {
		return err
	}
	_, err = store.WriteDailyNoteFile(noteCfg.Dir, noteCfg.FilenameTemplate, now, markdown)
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
	a.c.mu.Lock()
	noteCfg := a.c.settings.NoteSync
	goalMinutes := a.c.settings.DailyGoalMinutes
	locale := i18n.Resolve(a.c.settings.Language)
	a.c.mu.Unlock()

	if strings.TrimSpace(noteCfg.Dir) == "" {
		return NoteSyncResult{OK: false, Message: i18n.T(locale, "noteSync.err.noDir")}
	}
	now := time.Now()
	markdown, err := a.c.store.DailyMarkdown(now, goalMinutes, locale)
	if err != nil {
		return NoteSyncResult{OK: false, Message: i18n.T(locale, "noteSync.err.write", err)}
	}
	path, err := store.WriteDailyNoteFile(noteCfg.Dir, noteCfg.FilenameTemplate, now, markdown)
	if err != nil {
		return NoteSyncResult{OK: false, Message: i18n.T(locale, "noteSync.err.write", err)}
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
