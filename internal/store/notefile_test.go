package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpsertNoteBlockCreateAppendAndReplace(t *testing.T) {
	block := WrapNoteBlock("## Report A\n\n- line 1")
	got, err := UpsertNoteBlock("", block)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if want := block + "\n"; got != want {
		t.Fatalf("create mismatch:\n got=%q\nwant=%q", got, want)
	}

	user := "# My notes\r\n\r\nhandwritten line without newline"
	got, err = UpsertNoteBlock(user, block)
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if !strings.HasPrefix(got, user) {
		t.Fatalf("append modified user prefix: %q", got)
	}
	if want := user + "\n\n" + block + "\n"; got != want {
		t.Fatalf("append mismatch:\n got=%q\nwant=%q", got, want)
	}

	before := "# Header\n\nkept before\n"
	after := "\nkept after\n\n- [ ] todo\n"
	existing := before + block + after
	updated := WrapNoteBlock("## Report B\n\n- line 2")
	got, err = UpsertNoteBlock(existing, updated)
	if err != nil {
		t.Fatalf("replace: %v", err)
	}
	if want := before + updated + after; got != want {
		t.Fatalf("replace mismatch:\n got=%q\nwant=%q", got, want)
	}
	if !strings.HasPrefix(got, before) || !strings.HasSuffix(got, after) {
		t.Fatal("replace changed bytes outside the managed block")
	}

	again, err := UpsertNoteBlock(got, updated)
	if err != nil {
		t.Fatalf("idempotent replace: %v", err)
	}
	if again != got {
		t.Fatal("replacing with identical block must be idempotent")
	}
}

func TestUpsertNoteBlockMalformedMarkers(t *testing.T) {
	block := WrapNoteBlock("report")
	cases := map[string]string{
		"start only":     "user text\n" + NoteBlockStart + "\npartial\n",
		"end only":       "user text\n" + NoteBlockEnd + "\n",
		"end before out": NoteBlockEnd + "\n...\n" + NoteBlockStart + "\n",
	}
	for name, existing := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := UpsertNoteBlock(existing, block); !errors.Is(err, ErrMalformedNoteBlock) {
				t.Fatalf("err=%v, want ErrMalformedNoteBlock", err)
			}
		})
	}
}

func TestRenderNoteFilename(t *testing.T) {
	day := time.Date(2026, 12, 22, 15, 4, 5, 0, time.UTC)
	cases := map[string]string{
		"":                       "2026-12-22.md",
		"YYYY-MM-DD.md":          "2026-12-22.md",
		"note-YYYYMMDD.md":       "note-20261222.md",
		"  daily/MM-DD.md  ":     "2026-12-22.md", // path separators fall back to default
		"..\\escape-YYYY.md":     "2026-12-22.md",
		"journal-DD-MM-YYYY.txt": "journal-22-12-2026.txt",
		"YYYY-MM-DD.md:invalid":  "2026-12-22.md",
	}
	for tpl, want := range cases {
		if got := RenderNoteFilename(tpl, day); got != want {
			t.Errorf("RenderNoteFilename(%q) = %q, want %q", tpl, got, want)
		}
	}
}

func TestWriteDailyNoteFileCreateAndUpdatePreservesUserContent(t *testing.T) {
	root := t.TempDir()
	notesDir := filepath.Join(root, "vault", "daily")
	day := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

	path, err := WriteDailyNoteFile(notesDir, "notes-YYYY-MM-DD.md", day, "## Report v1\n\n- 25m")
	if err != nil {
		t.Fatalf("create note: %v", err)
	}
	if filepath.Base(path) != "notes-2026-12-22.md" {
		t.Fatalf("unexpected filename %q", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read created file: %v", err)
	}
	want := WrapNoteBlock("## Report v1\n\n- 25m") + "\n"
	if string(data) != want {
		t.Fatalf("created content mismatch:\n got=%q\nwant=%q", string(data), want)
	}

	userBefore := "# My Daily Note\n\n写点自己的东西。\n\n"
	userAfter := "\n## 手写清单\n- [ ] 保持原样\n"
	withMarkers := userBefore + WrapNoteBlock("## Report v1") + userAfter
	if err := os.WriteFile(path, []byte(withMarkers), 0o644); err != nil {
		t.Fatalf("seed user content: %v", err)
	}

	if _, err := WriteDailyNoteFile(notesDir, "notes-YYYY-MM-DD.md", day, "## Report v2\n\n- 50m"); err != nil {
		t.Fatalf("update note: %v", err)
	}
	updated, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read updated: %v", err)
	}
	wantUpdated := userBefore + WrapNoteBlock("## Report v2\n\n- 50m") + userAfter
	if string(updated) != wantUpdated {
		t.Fatalf("update mismatch:\n got=%q\nwant=%q", string(updated), wantUpdated)
	}
	if strings.Count(string(updated), NoteBlockStart) != 1 || strings.Count(string(updated), NoteBlockEnd) != 1 {
		t.Fatalf("expected exactly one managed block, got:\n%s", updated)
	}

	// Second identical sync must not grow the file.
	if _, err := WriteDailyNoteFile(notesDir, "notes-YYYY-MM-DD.md", day, "## Report v2\n\n- 50m"); err != nil {
		t.Fatalf("second update: %v", err)
	}
	again, _ := os.ReadFile(path)
	if string(again) != string(updated) {
		t.Fatal("repeated sync changed the file")
	}

	entries, err := os.ReadDir(notesDir)
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".maidoro-tmp-") {
			t.Fatalf("leftover temp file %q", e.Name())
		}
	}
}

func TestWriteDailyNoteFileAppendsToPlainExistingFile(t *testing.T) {
	dir := t.TempDir()
	day := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	path := filepath.Join(dir, "2026-12-22.md")
	original := "我的随笔\n没有尾随换行"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := WriteDailyNoteFile(dir, "YYYY-MM-DD.md", day, "## Report"); err != nil {
		t.Fatalf("sync: %v", err)
	}
	data, _ := os.ReadFile(path)
	want := original + "\n\n" + WrapNoteBlock("## Report") + "\n"
	if string(data) != want {
		t.Fatalf("append mismatch:\n got=%q\nwant=%q", string(data), want)
	}
}

func TestWriteDailyNoteFileErrors(t *testing.T) {
	day := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	if _, err := WriteDailyNoteFile("   ", "YYYY-MM-DD.md", day, "report"); !errors.Is(err, ErrNoteDirEmpty) {
		t.Fatalf("empty dir err=%v, want ErrNoteDirEmpty", err)
	}

	// A directory occupying the target filename makes reading/writing fail without clobbering it.
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "2026-12-22.md"), 0o755); err != nil {
		t.Fatalf("mkdir target: %v", err)
	}
	if _, err := WriteDailyNoteFile(dir, "YYYY-MM-DD.md", day, "report"); err == nil {
		t.Fatal("expected error when target path is a directory")
	}

	// Malformed existing markers must abort without rewriting the file.
	dir2 := t.TempDir()
	path := filepath.Join(dir2, "2026-12-22.md")
	broken := "user\n" + NoteBlockStart + "\nno end marker\n"
	if err := os.WriteFile(path, []byte(broken), 0o644); err != nil {
		t.Fatalf("seed broken: %v", err)
	}
	if _, err := WriteDailyNoteFile(dir2, "YYYY-MM-DD.md", day, "report"); !errors.Is(err, ErrMalformedNoteBlock) {
		t.Fatalf("broken markers err=%v, want ErrMalformedNoteBlock", err)
	}
	after, _ := os.ReadFile(path)
	if string(after) != broken {
		t.Fatal("malformed file must be left untouched")
	}
}

func TestBuildDailyMarkdown(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 22, 18, 0, 0, 0, loc)
	records := []Record{
		{
			StartedAt:     time.Date(2026, 12, 22, 9, 30, 0, 0, loc),
			EndedAt:       time.Date(2026, 12, 22, 9, 55, 0, 0, loc),
			Phase:         PhaseFocus,
			ActualSeconds: 1500,
			Completed:     true,
			Tag:           "编码",
			Note:          "写代码",
		},
		{
			StartedAt:     time.Date(2026, 12, 22, 14, 5, 0, 0, loc),
			EndedAt:       time.Date(2026, 12, 22, 14, 35, 0, 0, loc),
			Phase:         PhaseFocus,
			ActualSeconds: 1800,
			Mode:          TimerModeStopwatch,
			Completed:     false,
		},
		{
			StartedAt:     time.Date(2026, 12, 22, 14, 40, 0, 0, loc),
			EndedAt:       time.Date(2026, 12, 22, 14, 45, 0, 0, loc),
			Phase:         PhaseShortBreak,
			ActualSeconds: 300,
			Completed:     true,
		},
		{
			StartedAt:     time.Date(2026, 12, 21, 10, 0, 0, 0, loc),
			EndedAt:       time.Date(2026, 12, 21, 10, 25, 0, 0, loc),
			Phase:         PhaseFocus,
			ActualSeconds: 1500,
			Completed:     true,
		},
	}

	md := BuildDailyMarkdown(records, now, 60, "zh-CN")
	for _, want := range []string{
		"## Maidoro 专注日报（2026-12-22）",
		"- **今日完成**：1 轮 · 55 分钟（目标 60 分钟，92%）",
		"### 今日专注明细",
		"- 09:30 · 25 分钟 `#编码` — 写代码",
		"- 14:05 · 30 分钟（心流）（未完成）",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q\n---\n%s", want, md)
		}
	}
	if strings.Contains(md, "2026-12-21") {
		t.Error("yesterday's record leaked into today's report")
	}
	if strings.Index(md, "09:30") > strings.Index(md, "14:05") {
		t.Error("session details should be chronological")
	}

	reached := BuildDailyMarkdown(records, now, 30, "en")
	if !strings.Contains(reached, "- **Completed Today**: 1 rounds · 55m (Goal 30 min, Goal Reached ✓)") {
		t.Errorf("unexpected english summary:\n%s", reached)
	}

	empty := BuildDailyMarkdown(nil, now, 60, "zh-CN")
	if strings.Contains(empty, "### 今日专注明细") {
		t.Errorf("empty report should omit details heading:\n%s", empty)
	}
}

func TestNormalizeNoteSyncSettings(t *testing.T) {
	cfg := normalizeSettings(Settings{NoteSync: NoteSyncSettings{
		Enabled:          true,
		Dir:              "  D:\\notes  ",
		FilenameTemplate: "",
	}})
	if cfg.NoteSync.Dir != "D:\\notes" {
		t.Errorf("dir not trimmed: %q", cfg.NoteSync.Dir)
	}
	if cfg.NoteSync.FilenameTemplate != DefaultNoteFilenameTemplate {
		t.Errorf("empty template -> %q, want default", cfg.NoteSync.FilenameTemplate)
	}
	if !cfg.NoteSync.Enabled {
		t.Error("enabled flag lost")
	}
	bad := normalizeSettings(Settings{NoteSync: NoteSyncSettings{FilenameTemplate: "..\\evil.md"}})
	if bad.NoteSync.FilenameTemplate != DefaultNoteFilenameTemplate {
		t.Errorf("unsafe template -> %q, want default", bad.NoteSync.FilenameTemplate)
	}
}
