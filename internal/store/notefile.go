package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// NoteBlockStart and NoteBlockEnd bracket the managed section inside a user's daily note.
	NoteBlockStart = "<!-- maidoro:start -->"
	NoteBlockEnd   = "<!-- maidoro:end -->"
	// DefaultNoteFilenameTemplate is used when the user leaves the filename template empty or invalid.
	DefaultNoteFilenameTemplate = "YYYY-MM-DD.md"
)

var (
	ErrNoteDirEmpty       = errors.New("store: note directory is empty")
	ErrMalformedNoteBlock = errors.New("store: malformed maidoro block markers")
	ErrUnsafeNoteFilename = errors.New("store: unsafe note filename")
)

// NoteSyncSettings controls optional auto-writing of the daily Markdown report into a local notes folder.
type NoteSyncSettings struct {
	Enabled          bool   `json:"enabled"`
	Dir              string `json:"dir,omitempty"`
	FilenameTemplate string `json:"filenameTemplate"`
}

// DefaultNoteSyncSettings returns the default (disabled) local note sync configuration.
func DefaultNoteSyncSettings() NoteSyncSettings {
	return NoteSyncSettings{FilenameTemplate: DefaultNoteFilenameTemplate}
}

func normalizeNoteSyncSettings(s NoteSyncSettings) NoteSyncSettings {
	s.Dir = strings.TrimSpace(s.Dir)
	s.FilenameTemplate = NormalizeNoteFilenameTemplate(s.FilenameTemplate)
	return s
}

// NormalizeNoteFilenameTemplate trims the template and falls back to the default when empty or unsafe.
func NormalizeNoteFilenameTemplate(tpl string) string {
	tpl = strings.TrimSpace(tpl)
	if tpl == "" || !isSafeNoteFilename(tpl) {
		return DefaultNoteFilenameTemplate
	}
	return tpl
}

// RenderNoteFilename expands YYYY, MM and DD placeholders for day's local date.
func RenderNoteFilename(tpl string, day time.Time) string {
	tpl = NormalizeNoteFilenameTemplate(tpl)
	tpl = strings.ReplaceAll(tpl, "YYYY", fmt.Sprintf("%04d", day.Year()))
	tpl = strings.ReplaceAll(tpl, "MM", fmt.Sprintf("%02d", int(day.Month())))
	tpl = strings.ReplaceAll(tpl, "DD", fmt.Sprintf("%02d", day.Day()))
	return tpl
}

// isSafeNoteFilename rejects path traversal, separators and characters invalid on Windows filenames.
func isSafeNoteFilename(name string) bool {
	if name == "" || name == "." || name == ".." || len(name) > 200 {
		return false
	}
	if strings.Contains(name, "..") {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return false
		}
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return false
		}
	}
	return true
}

// WrapNoteBlock wraps a Markdown report in the managed HTML comment markers.
func WrapNoteBlock(markdown string) string {
	return NoteBlockStart + "\n" + strings.TrimRight(markdown, "\n") + "\n" + NoteBlockEnd
}

// UpsertNoteBlock returns existing with the managed block replaced, or appends a new block.
// Bytes outside the marker pair are preserved exactly; malformed markers return ErrMalformedNoteBlock.
func UpsertNoteBlock(existing, block string) (string, error) {
	startIdx := strings.Index(existing, NoteBlockStart)
	firstEnd := strings.Index(existing, NoteBlockEnd)
	if startIdx < 0 {
		if firstEnd >= 0 {
			return "", ErrMalformedNoteBlock
		}
		if existing == "" {
			return block + "\n", nil
		}
		prefix := existing
		if !strings.HasSuffix(prefix, "\n") {
			prefix += "\n"
		}
		if !strings.HasSuffix(prefix, "\n\n") {
			prefix += "\n"
		}
		return prefix + block + "\n", nil
	}
	if firstEnd >= 0 && firstEnd < startIdx {
		return "", ErrMalformedNoteBlock
	}
	relEnd := strings.Index(existing[startIdx+len(NoteBlockStart):], NoteBlockEnd)
	if relEnd < 0 {
		return "", ErrMalformedNoteBlock
	}
	endPos := startIdx + len(NoteBlockStart) + relEnd + len(NoteBlockEnd)
	return existing[:startIdx] + block + existing[endPos:], nil
}

// WriteDailyNoteFile writes markdown into dir/filename (rendered from tpl for day) atomically,
// creating dir when missing and touching only the Maidoro-managed block when markers exist.
func WriteDailyNoteFile(dir, tpl string, day time.Time, markdown string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", ErrNoteDirEmpty
	}
	filename := RenderNoteFilename(tpl, day)
	if !isSafeNoteFilename(filename) {
		return "", ErrUnsafeNoteFilename
	}
	path := filepath.Join(dir, filename)

	existing := ""
	data, err := os.ReadFile(path)
	if err == nil {
		existing = string(data)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("store: read note %q: %w", path, err)
	}
	next, err := UpsertNoteBlock(existing, WrapNoteBlock(markdown))
	if err != nil {
		return "", err
	}
	if err := writeFileAtomic(path, []byte(next)); err != nil {
		return "", err
	}
	return path, nil
}
