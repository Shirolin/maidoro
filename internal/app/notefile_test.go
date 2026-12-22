package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"maidoro/internal/store"
)

func TestSyncDailyNoteWritesAndPreservesUserContent(t *testing.T) {
	notesDir := t.TempDir()
	cfg := store.DefaultSettings()
	cfg.Language = "zh-CN"
	cfg.NoteSync = store.NoteSyncSettings{
		Enabled:          true,
		Dir:              notesDir,
		FilenameTemplate: "YYYY-MM-DD.md",
	}
	rpc := newProfileRPC(t, cfg)

	now := time.Now()
	today := now.Format("2006-01-02")
	path := filepath.Join(notesDir, today+".md")
	userBefore := "# 我的日记\n\n手写内容\n\n"
	userAfter := "\n## 末尾\n"
	if err := os.WriteFile(path, []byte(userBefore+store.WrapNoteBlock("old report")+userAfter), 0o644); err != nil {
		t.Fatalf("seed note: %v", err)
	}

	res := rpc.SyncDailyNote()
	if !res.OK || res.Path != path {
		t.Fatalf("SyncDailyNote = %+v", res)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read note: %v", err)
	}
	content := string(data)
	if !strings.HasPrefix(content, userBefore) || !strings.HasSuffix(content, userAfter) {
		t.Fatalf("user content changed:\n%s", content)
	}
	if !strings.Contains(content, "## Maidoro 专注日报（"+today+"）") {
		t.Fatalf("report missing from note:\n%s", content)
	}
	if strings.Contains(content, "old report") {
		t.Fatal("stale managed block was not replaced")
	}
}

func TestOnRecordAutoSyncsOnlyCompletedFocus(t *testing.T) {
	notesDir := t.TempDir()
	cfg := store.DefaultSettings()
	cfg.Language = "en"
	cfg.NoteSync = store.NoteSyncSettings{
		Enabled:          true,
		Dir:              notesDir,
		FilenameTemplate: "YYYY-MM-DD.md",
	}
	rpc := newProfileRPC(t, cfg)
	now := time.Now()

	rpc.c.onRecord(store.Record{
		StartedAt:     now.Add(-10 * time.Minute),
		EndedAt:       now,
		Phase:         store.PhaseFocus,
		ActualSeconds: 600,
		Completed:     false,
	})
	path := filepath.Join(notesDir, now.Format("2006-01-02")+".md")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("incomplete record should not auto-sync, stat err=%v", err)
	}

	rpc.c.onRecord(store.Record{
		StartedAt:     now.Add(-25 * time.Minute),
		EndedAt:       now,
		Phase:         store.PhaseFocus,
		ActualSeconds: 1500,
		Completed:     true,
		Tag:           "coding",
	})
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("expected auto-synced note: %v", err)
	}
	if !strings.Contains(string(data), "## Maidoro Daily Focus Report") || !strings.Contains(string(data), "`#coding`") {
		t.Fatalf("unexpected auto-synced note:\n%s", data)
	}
}

func TestSyncDailyNoteWithoutDirReportsError(t *testing.T) {
	cfg := store.DefaultSettings()
	cfg.Language = "zh-CN"
	rpc := newProfileRPC(t, cfg)
	res := rpc.SyncDailyNote()
	if res.OK || res.Message == "" {
		t.Fatalf("expected failure message, got %+v", res)
	}
}

func TestGetDailyMarkdownReturnsLocalizedReport(t *testing.T) {
	cfg := store.DefaultSettings()
	cfg.Language = "zh-CN"
	rpc := newProfileRPC(t, cfg)
	md := rpc.GetDailyMarkdown()
	if !strings.HasPrefix(md, "## Maidoro 专注日报（") {
		t.Fatalf("unexpected markdown: %q", md)
	}
}
