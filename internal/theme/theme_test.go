package theme

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"maidoro/internal/assets"
	"maidoro/internal/i18n"
)

func makeEmbeddedFS() fstest.MapFS {
	return fstest.MapFS{
		"theme.json": &fstest.MapFile{Data: []byte(`{
			"id": "pink-maid",
			"name": "Embedded Pink Maid",
			"author": "Maidoro",
			"colors": {
				"primary": "#F27B9B",
				"secondary": "#263056",
				"accent": "#49C6C6",
				"bubbleBg": "#FFFFFF",
				"bubbleBorder": "#F6A6BC",
				"text": "#263056"
			},
			"defaultScale": 1.0,
			"anchor": {"x": 0.5, "y": 1.0},
			"states": {
				"idle": {"image": "assets/idle.webp", "floatAmp": 4, "floatSpeed": 3.2, "tiltDeg": 1.5, "breathe": 0.02},
				"focus": {"image": "assets/focus.webp", "floatAmp": 2, "floatSpeed": 4.2, "tiltDeg": 0.8, "breathe": 0.015},
				"poke": {"image": "assets/poke.png", "floatAmp": 6, "floatSpeed": 0.9, "tiltDeg": 5.0, "breathe": 0.04}
			}
		}`)},
		"dialogues.json": &fstest.MapFile{Data: []byte(`{
			"focusStart": ["base-f1", "base-f2", "base-f3"],
			"poke": ["base-poke-1", "base-poke-2"]
		}`)},
		"assets/idle.webp":  &fstest.MapFile{Data: []byte("EMBED-IDLE-WEBP")},
		"assets/focus.webp": &fstest.MapFile{Data: []byte("EMBED-FOCUS-WEBP")},
		"assets/poke.png":   &fstest.MapFile{Data: []byte("EMBED-POKE-PNG")},
	}
}

func TestThreeSourceOverrideAndFallback(t *testing.T) {
	exeDir := t.TempDir()
	userDir := t.TempDir()

	// Exe theme overrides pink-maid name only.
	mustWriteFile(t, filepath.Join(exeDir, "pink-maid", "theme.json"), `{"id":"pink-maid","name":"Exe Pink Maid"}`)

	// User theme overrides pink-maid name and idle image -> highest priority.
	mustWriteFile(t, filepath.Join(userDir, "pink-maid", "theme.json"), `{
		"id": "pink-maid",
		"name": "User Pink Maid",
		"states": {
			"idle": {"image": "assets/idle.png", "floatAmp": 9}
		}
	}`)
	mustWriteFile(t, filepath.Join(userDir, "pink-maid", "assets", "idle.png"), "USER-IDLE-PNG")

	// Partial custom theme with missing image, missing dialogues, and corrupt JSON theme.
	mustWriteFile(t, filepath.Join(userDir, "custom-partial", "theme.json"), `{
		"id": "custom-partial",
		"name": "Custom Partial",
		"states": {
			"idle": {"image": "assets/missing.png"}
		}
	}`)
	mustWriteFile(t, filepath.Join(userDir, "broken-json", "theme.json"), `{not valid json`)
	mustWriteFile(t, filepath.Join(userDir, "broken-json", "dialogues.json"), `{also broken`)

	mgr := NewManager(Options{
		EmbeddedFS:    makeEmbeddedFS(),
		ExeThemesDir:  exeDir,
		UserThemesDir: userDir,
	})

	// 1. User override wins for pink-maid, while missing fields fall back to embedded.
	pm := mgr.Get("pink-maid")
	if pm.Name != "User Pink Maid" {
		t.Fatalf("expected User Pink Maid override, got %q", pm.Name)
	}
	if pm.Colors.Primary != "#F27B9B" || pm.Colors.BubbleText != "#263056" {
		t.Fatalf("expected fallback colors & synced bubbleText, got %+v", pm.Colors)
	}
	if pm.States["idle"].Image != "assets/idle.png" || pm.States["idle"].FloatAmp != 9 {
		t.Fatalf("expected overridden idle state, got %+v", pm.States["idle"])
	}
	if pm.States["focus"].Image != "assets/focus.webp" {
		t.Fatalf("expected fallback focus state image, got %+v", pm.States["focus"])
	}

	// 2. Partial theme referencing missing image falls back to default image path.
	cp := mgr.Get("custom-partial")
	if cp.States["idle"].Image != "assets/idle.webp" {
		t.Fatalf("expected missing image to fall back to assets/idle.webp, got %q", cp.States["idle"].Image)
	}
	if line := mgr.PickDialogue("custom-partial", "poke"); line == "" {
		t.Fatalf("expected missing dialogue to fall back to default theme")
	}

	// 3. Broken JSON theme does not crash and falls back cleanly.
	bj := mgr.Get("broken-json")
	if bj.ID != "broken-json" || bj.Colors.Primary != "#F27B9B" {
		t.Fatalf("expected broken-json fallback manifest, got %+v", bj)
	}

	// 4. HTTP handler serves overridden asset, falls back on missing asset, and serves built-in sound.
	h := mgr.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/pink-maid/assets/idle.png?v=2", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "USER-IDLE-PNG" {
		t.Fatalf("expected USER-IDLE-PNG, got code=%d body=%q", rec.Code, rec.Body.String())
	}

	// Missing asset in custom-partial falls back to embedded default by stem (poke.webp -> poke.png).
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/custom-partial/assets/poke.webp?v=2", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "EMBED-POKE-PNG" {
		t.Fatalf("expected fallback EMBED-POKE-PNG, got code=%d body=%q", rec.Code, rec.Body.String())
	}

	// Missing sound in theme falls back to synthesized WAV.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/custom-partial/sounds/complete?v=2", nil))
	if rec.Code != http.StatusOK || !bytes.HasPrefix(rec.Body.Bytes(), []byte("RIFF")) {
		t.Fatalf("expected synthesized WAV fallback, got code=%d len=%d", rec.Code, rec.Body.Len())
	}

	// Built-in sound endpoint.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/_builtin/sounds/start.wav", nil))
	if rec.Code != http.StatusOK || !bytes.HasPrefix(rec.Body.Bytes(), []byte("RIFF")) {
		t.Fatalf("expected builtin start.wav, got code=%d len=%d", rec.Code, rec.Body.Len())
	}
}

func TestPickDialogueNoConsecutiveRepeats(t *testing.T) {
	mgr := NewManager(Options{
		EmbeddedFS: makeEmbeddedFS(),
	})

	// Pool of 2 items ("base-poke-1", "base-poke-2") must strictly alternate.
	prev := ""
	for i := 0; i < 40; i++ {
		got := mgr.PickDialogue("pink-maid", "poke")
		if got == "" {
			t.Fatalf("empty dialogue at iter %d", i)
		}
		if got == prev {
			t.Fatalf("consecutive duplicate dialogue %q at iter %d", got, i)
		}
		prev = got
	}

	// Pool of 3 items must never repeat consecutively.
	prev = ""
	for i := 0; i < 60; i++ {
		got := mgr.PickDialogue("pink-maid", "focusStart")
		if got == "" {
			t.Fatalf("empty dialogue at iter %d", i)
		}
		if got == prev {
			t.Fatalf("consecutive duplicate dialogue %q at iter %d", got, i)
		}
		prev = got
	}
}

func TestEmbeddedDefaultThemeAssetsServed(t *testing.T) {
	mgr := NewManager(Options{
		EmbeddedFS: assets.DefaultThemeFS,
	})
	manifest := mgr.Get(DefaultThemeID)
	stripHandler := http.StripPrefix("/theme", mgr.Handler())

	for _, state := range CanonicalStates {
		sc, ok := manifest.States[state]
		if !ok || sc.Image == "" {
			t.Fatalf("missing state %q in default manifest", state)
		}
		file := strings.TrimPrefix(sc.Image, "assets/")
		urlPath := "/theme/" + DefaultThemeID + "/assets/" + file + "?v=2"
		rec := httptest.NewRecorder()
		stripHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, urlPath, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: status=%d", urlPath, rec.Code)
		}
		if rec.Body.Len() < 100 {
			t.Fatalf("GET %s: body unexpectedly small (%d bytes)", urlPath, rec.Body.Len())
		}
		ct := rec.Header().Get("Content-Type")
		if strings.HasSuffix(file, ".webp") && ct != "image/webp" {
			t.Fatalf("GET %s: expected image/webp, got %q", urlPath, ct)
		}
		if strings.HasSuffix(file, ".png") && ct != "image/png" {
			t.Fatalf("GET %s: expected image/png, got %q", urlPath, ct)
		}
	}

	// Verify built-in sound via /theme/_builtin/sounds/start.wav
	rec := httptest.NewRecorder()
	stripHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/theme/_builtin/sounds/start.wav?v=2", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "audio/wav" || !bytes.HasPrefix(rec.Body.Bytes(), []byte("RIFF")) {
		t.Fatalf("GET /theme/_builtin/sounds/start.wav failed: code=%d ct=%q len=%d", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
	}
}

func TestBuiltinDualThemesV020AndAliases(t *testing.T) {
	mgr := NewManager(Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
	})

	list := mgr.List()
	if len(list) < 2 {
		t.Fatalf("expected at least 2 builtin themes, got %+v", list)
	}
	if list[0].ID != DefaultThemeID {
		t.Fatalf("expected %q first, got %q", DefaultThemeID, list[0].ID)
	}
	hasCasual := false
	for _, s := range list {
		if s.ID == "pink-casual" {
			hasCasual = true
		}
	}
	if !hasCasual {
		t.Fatalf("expected pink-casual in builtin themes list: %+v", list)
	}

	// Verify v0.2.0 fields parsed cleanly for pink-casual.
	pc := mgr.Get("pink-casual")
	if pc.ID != "pink-casual" || !pc.VfxEnabled || pc.Description == "" {
		t.Fatalf("unexpected v0.2.0 pink-casual metadata: %+v", pc)
	}
	if pc.Colors.BubbleBg != "#FFFFFF" || pc.Colors.Bubble != "#FFFFFF" || pc.Colors.PrimaryLight == "" {
		t.Fatalf("unexpected v0.2.0 colors: %+v", pc.Colors)
	}
	if pc.Anchor.X != 0.5 || pc.Anchor.Y != 0.92 {
		t.Fatalf("expected parsed canvas anchor (0.5, 0.92), got %+v", pc.Anchor)
	}
	if pc.States["focus"].Badge != "sparkle" || pc.States["paused"].Filter != "" {
		t.Fatalf("unexpected v0.3.1 state badge/filter: focus=%+v paused=%+v", pc.States["focus"], pc.States["paused"])
	}
	if pc.States["drag"].FloatAmp != 0 || pc.States["poke"].FloatAmp != 0 {
		t.Fatalf("expected explicit 0 floatAmp preserved for drag/poke: drag=%+v poke=%+v", pc.States["drag"], pc.States["poke"])
	}

	// Verify dialogues bidirectional aliases (v0.2 start/halfway/break/longBreak <-> v0.1 focusStart/focusHalf/breakStart).
	for _, trig := range []string{"focusStart", "start", "focusHalf", "halfway", "breakStart", "break", "longBreak", "poke"} {
		if line := mgr.PickDialogue("pink-casual", trig); line == "" {
			t.Fatalf("expected non-empty dialogue for pink-casual trigger %q", trig)
		}
	}

	// Verify TrayIconBytes for both themes.
	for _, tid := range []string{"pink-maid", "pink-casual"} {
		for _, st := range []string{"idle", "focus", "break", "paused"} {
			b, ok := mgr.TrayIconBytes(tid, st)
			if !ok || !bytes.HasPrefix(b, []byte("\x89PNG")) {
				t.Fatalf("TrayIconBytes(%q, %q) failed: ok=%v len=%d", tid, st, ok, len(b))
			}
		}
	}

	// Verify .webp -> .png fallback in Handler() for slim embedded theme.
	stripHandler := http.StripPrefix("/theme", mgr.Handler())
	rec := httptest.NewRecorder()
	stripHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/theme/pink-casual/assets/idle.webp?v=2", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || !bytes.HasPrefix(rec.Body.Bytes(), []byte("\x89PNG")) {
		t.Fatalf("expected .webp -> .png fallback for slim embedded theme, got code=%d ct=%q len=%d", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
	}
}

func TestV030WebMRangeMotionModeVariantsAndZipImport(t *testing.T) {
	userDir := t.TempDir()

	// Create a v0.3.0 native WebM theme in userDir to test motionMode, loop, variants, and HTTP Range 206.
	webmPayload := bytes.Repeat([]byte("WEBM-ALPHA-FRAME-DATA-"), 20)
	mustWriteFile(t, filepath.Join(userDir, "webm-maid", "theme.json"), `{
		"id": "webm-maid",
		"name": "WebM Maid",
		"states": {
			"idle": {
				"image": "assets/idle.webm",
				"static": "assets/idle.png",
				"motionMode": "native",
				"loop": true,
				"variantIntervalSec": [25, 55],
				"variants": [
					{"image": "assets/idle-blink.webm", "durationMs": 2200, "weight": 3},
					{"image": "assets/missing-variant.webm", "durationMs": 1000, "weight": 1}
				]
			},
			"celebrate": {
				"image": "assets/celebrate.webm",
				"static": "assets/celebrate.png",
				"motionMode": "native",
				"loop": false,
				"filter": "brightness(1.05)"
			}
		}
	}`)
	mustWriteFile(t, filepath.Join(userDir, "webm-maid", "assets", "idle.webm"), string(webmPayload))
	mustWriteFile(t, filepath.Join(userDir, "webm-maid", "assets", "idle.png"), "PNG-IDLE")
	mustWriteFile(t, filepath.Join(userDir, "webm-maid", "assets", "idle-blink.webm"), "BLINK-WEBM")
	mustWriteFile(t, filepath.Join(userDir, "webm-maid", "assets", "celebrate.png"), "PNG-CELEBRATE")

	mgr := NewManager(Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
		UserThemesDir:   userDir,
	})

	wm := mgr.Get("webm-maid")
	idle := wm.States["idle"]
	if idle.MotionMode != "native" || idle.Loop == nil || !*idle.Loop {
		t.Fatalf("unexpected idle motionMode/loop: %+v", idle)
	}
	if len(idle.VariantIntervalSec) != 2 || idle.VariantIntervalSec[0] != 25 || idle.VariantIntervalSec[1] != 55 {
		t.Fatalf("unexpected variantIntervalSec: %+v", idle.VariantIntervalSec)
	}
	if len(idle.Variants) != 1 || idle.Variants[0].Image != "assets/idle-blink.webm" || idle.Variants[0].Weight != 3 {
		t.Fatalf("expected 1 valid variant (missing filtered out), got %+v", idle.Variants)
	}
	cel := wm.States["celebrate"]
	if cel.Loop == nil || *cel.Loop || cel.Filter != "brightness(1.05)" {
		t.Fatalf("expected celebrate loop=false and custom filter, got %+v", cel)
	}

	// Verify HTTP Range 206 + video/webm on .webm asset.
	stripHandler := http.StripPrefix("/theme", mgr.Handler())
	req := httptest.NewRequest(http.MethodGet, "/theme/webm-maid/assets/idle.webm?v=2", nil)
	req.Header.Set("Range", "bytes=0-31")
	rec := httptest.NewRecorder()
	stripHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent {
		t.Fatalf("expected 206 Partial Content for WebM range request, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "video/webm" {
		t.Fatalf("expected Content-Type video/webm, got %q", ct)
	}
	if rec.Body.Len() != 32 || !bytes.Equal(rec.Body.Bytes(), webmPayload[:32]) {
		t.Fatalf("unexpected range body len=%d", rec.Body.Len())
	}

	// Verify missing .webm falls back to same-stem .png.
	rec = httptest.NewRecorder()
	stripHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/theme/webm-maid/assets/celebrate.webm?v=2", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || rec.Body.String() != "PNG-CELEBRATE" {
		t.Fatalf("expected .webm -> .png fallback, got code=%d ct=%q body=%q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}

	// Test ImportThemeZip with all 3 supported layouts + Zip Slip protection.
	zipDir := t.TempDir()

	// Layout 1: theme.json at root (themeID derived from zip filename)
	zip1 := filepath.Join(zipDir, "root-pack.zip")
	createTestZip(t, zip1, map[string]string{
		"theme.json":      `{"name":"Root Pack"}`,
		"assets/idle.png": "ROOT-IDLE",
		"__MACOSX/._junk": "ignore-me",
	})
	ids, err := mgr.ImportThemeZip(zip1)
	if err != nil || len(ids) != 1 || ids[0] != "root-pack" {
		t.Fatalf("Layout 1 import failed: ids=%v err=%v", ids, err)
	}
	if mgr.Get("root-pack").Name != "Root Pack" {
		t.Fatalf("expected Root Pack loaded after import, got %+v", mgr.Get("root-pack"))
	}
	foundRootSummary := false
	for _, s := range mgr.List() {
		if s.ID == "root-pack" {
			foundRootSummary = true
			if s.Preview == "" || s.PrimaryColor == "" || s.Source != "appdata" {
				t.Fatalf("expected Summary preview/primaryColor/source populated, got %+v", s)
			}
		}
	}
	if !foundRootSummary {
		t.Fatalf("expected root-pack in mgr.List()")
	}

	// Layout 2: <id>/theme.json
	zip2 := filepath.Join(zipDir, "single-folder.zip")
	createTestZip(t, zip2, map[string]string{
		"folder-maid/theme.json":      `{"name":"Folder Maid"}`,
		"folder-maid/assets/idle.png": "FOLDER-IDLE",
		"README.txt":                  "top-level doc ignored",
	})
	ids, err = mgr.ImportThemeZip(zip2)
	if err != nil || len(ids) != 1 || ids[0] != "folder-maid" {
		t.Fatalf("Layout 2 import failed: ids=%v err=%v", ids, err)
	}
	if mgr.Get("folder-maid").Name != "Folder Maid" {
		t.Fatalf("expected Folder Maid loaded, got %+v", mgr.Get("folder-maid"))
	}

	// Layout 3: themes/<id>/theme.json (multi-theme zip)
	zip3 := filepath.Join(zipDir, "multi-pack.zip")
	createTestZip(t, zip3, map[string]string{
		"themes/alpha/theme.json":      `{"name":"Alpha"}`,
		"themes/alpha/assets/idle.png": "ALPHA-IDLE",
		"themes/beta/theme.json":       `{"name":"Beta"}`,
		"themes/beta/assets/idle.png":  "BETA-IDLE",
	})
	ids, err = mgr.ImportThemeZip(zip3)
	if err != nil || len(ids) != 2 || ids[0] != "alpha" || ids[1] != "beta" {
		t.Fatalf("Layout 3 import failed: ids=%v err=%v", ids, err)
	}

	// Zip Slip attack must be rejected.
	zipEvil := filepath.Join(zipDir, "evil.zip")
	createTestZip(t, zipEvil, map[string]string{
		"evil/theme.json": `{"name":"Evil"}`,
		"../escaped.txt":  "pwned",
	})
	if _, err := mgr.ImportThemeZip(zipEvil); err == nil {
		t.Fatalf("expected Zip Slip archive to be rejected")
	}
}

func TestPickDialogueWithContextTimeAndBond(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	if TimeSlotKey(time.Date(2026, 12, 18, 8, 0, 0, 0, loc)) != "morning" {
		t.Fatalf("expected morning at 08:00")
	}
	if TimeSlotKey(time.Date(2026, 12, 18, 14, 0, 0, 0, loc)) != "afternoon" {
		t.Fatalf("expected afternoon at 14:00")
	}
	if TimeSlotKey(time.Date(2026, 12, 18, 20, 0, 0, 0, loc)) != "evening" {
		t.Fatalf("expected evening at 20:00")
	}
	if TimeSlotKey(time.Date(2026, 12, 18, 2, 0, 0, 0, loc)) != "lateNight" {
		t.Fatalf("expected lateNight at 02:00")
	}

	userDir := t.TempDir()
	packDir := filepath.Join(userDir, "bond-maid")
	if err := os.MkdirAll(packDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "theme.json"), []byte(`{"name":"Bond Maid"}`), 0o644); err != nil {
		t.Fatalf("write theme.json: %v", err)
	}
	dlgJSON := `{
		"start": ["BASE_START"],
		"morning": ["GOOD_MORNING"],
		"lateNight": ["LATE_NIGHT"],
		"bondLv2": ["BOND_LV2"],
		"bondLv3": ["BOND_LV3"]
	}`
	if err := os.WriteFile(filepath.Join(packDir, "dialogues.json"), []byte(dlgJSON), 0o644); err != nil {
		t.Fatalf("write dialogues.json: %v", err)
	}

	mgr := NewManager(Options{UserThemesDir: userDir})

	// Greeting at 02:00 with Lv.1 -> must return LATE_NIGHT (not bondLv2/bondLv3)
	g := mgr.PickDialogueWithContext("bond-maid", "greeting", DialogueContext{
		Now:       time.Date(2026, 12, 18, 2, 0, 0, 0, loc),
		BondLevel: 1,
	})
	if g != "LATE_NIGHT" {
		t.Fatalf("expected LATE_NIGHT greeting at 02:00 Lv.1, got %q", g)
	}

	// At Lv.1, focusStart must never return bondLv2 or bondLv3
	for i := 0; i < 12; i++ {
		line := mgr.PickDialogueWithContext("bond-maid", "focusStart", DialogueContext{
			Now:       time.Date(2026, 12, 18, 8, 0, 0, 0, loc),
			BondLevel: 1,
		})
		if line == "BOND_LV2" || line == "BOND_LV3" {
			t.Fatalf("Lv.1 must not unlock bond lines, got %q", line)
		}
	}

	// At Lv.3, greeting/focusStart pool can include BOND_LV3
	seenBond3 := false
	for i := 0; i < 40; i++ {
		line := mgr.PickDialogueWithContext("bond-maid", "greeting", DialogueContext{
			Now:       time.Date(2026, 12, 18, 8, 0, 0, 0, loc),
			BondLevel: 3,
		})
		if line == "BOND_LV3" {
			seenBond3 = true
			break
		}
	}
	if !seenBond3 {
		t.Fatalf("expected Lv.3 greeting pool to unlock BOND_LV3")
	}
}

func TestBuiltinTransitionsAndCasualIsolation(t *testing.T) {
	mgr := NewManager(Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
	})

	pm := mgr.Get("pink-maid")
	expected := map[string]TransitionsConfig{
		"focus":      {Enter: "assets/focus-enter.webm", Exit: "assets/focus-exit.webm", EnterMs: 1042, ExitMs: 792},
		"focus-end":  {Enter: "assets/focus-end-enter.webm", Exit: "assets/focus-end-exit.webm", EnterMs: 1042, ExitMs: 1292},
		"break":      {Enter: "assets/break-enter.webm", Exit: "assets/break-exit.webm", EnterMs: 1792, ExitMs: 1042},
		"long-break": {Enter: "assets/long-break-enter.webm", Exit: "assets/long-break-exit.webm", EnterMs: 1042, ExitMs: 1042},
		"celebrate":  {Enter: "assets/celebrate-enter.webm", Exit: "assets/celebrate-exit.webm", EnterMs: 4000, ExitMs: 250},
	}

	stripHandler := http.StripPrefix("/theme", mgr.Handler())
	for state, want := range expected {
		got := pm.States[state].Transitions
		if got == nil {
			t.Fatalf("pink-maid state %q: expected transitions %+v, got nil", state, want)
		}
		if *got != want {
			t.Fatalf("pink-maid state %q: got transitions %+v, want %+v", state, *got, want)
		}
		for _, clip := range []string{got.Enter, got.Exit} {
			urlPath := "/theme/pink-maid/" + clip + "?v=2"
			rec := httptest.NewRecorder()
			stripHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, urlPath, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: expected 200, got %d", urlPath, rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "video/webm" {
				t.Fatalf("GET %s: expected video/webm, got %q", urlPath, ct)
			}
			if rec.Body.Len() < 1000 {
				t.Fatalf("GET %s: unexpectedly small body %d bytes", urlPath, rec.Body.Len())
			}
		}
	}

	for _, state := range []string{"idle", "paused", "drag", "poke", "mini"} {
		if pm.States[state].Transitions != nil {
			t.Fatalf("pink-maid state %q: expected nil transitions, got %+v", state, pm.States[state].Transitions)
		}
	}

	// Verify cloneManifest deep-copies Transitions.
	pm.States["focus"].Transitions.Enter = "mutated"
	if mgr.Get("pink-maid").States["focus"].Transitions.Enter != "assets/focus-enter.webm" {
		t.Fatalf("mutating returned manifest transitions leaked into manager")
	}

	// Verify pink-casual v0.4.7 has its own transitions (distinct from pink-maid).
	pc := mgr.Get("pink-casual")
	expectedCasual := map[string]TransitionsConfig{
		"focus":      {Enter: "assets/focus-enter.webm", Exit: "assets/focus-exit.webm", EnterMs: 1625, ExitMs: 2417},
		"focus-end":  {Enter: "assets/focus-end-enter.webm", Exit: "assets/focus-end-exit.webm", EnterMs: 4000, ExitMs: 250},
		"break":      {Enter: "assets/break-enter.webm", Exit: "assets/break-exit.webm", EnterMs: 1208, ExitMs: 2833},
		"long-break": {Enter: "assets/long-break-enter.webm", Exit: "assets/long-break-exit.webm", EnterMs: 1500, ExitMs: 2500},
		"paused":     {Enter: "assets/paused-enter.webm", Exit: "assets/paused-exit.webm", EnterMs: 1292, ExitMs: 2750},
		"celebrate":  {Enter: "assets/celebrate-enter.webm", Exit: "assets/celebrate-exit.webm", EnterMs: 4000, ExitMs: 250},
		"drag":       {Enter: "assets/drag-enter.webm", Exit: "assets/drag-exit.webm", EnterMs: 1333, ExitMs: 2708},
	}
	for state, want := range expectedCasual {
		got := pc.States[state].Transitions
		if got == nil || *got != want {
			t.Fatalf("pink-casual state %q: got transitions %+v, want %+v", state, got, want)
		}
		for _, clip := range []string{got.Enter, got.Exit} {
			urlPath := "/theme/pink-casual/" + clip + "?v=2"
			rec := httptest.NewRecorder()
			stripHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, urlPath, nil))
			if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "video/webm" || rec.Body.Len() < 1000 {
				t.Fatalf("GET %s failed: code=%d ct=%q len=%d", urlPath, rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
			}
		}
	}
	for _, state := range []string{"idle", "poke", "mini"} {
		if pc.States[state].Transitions != nil {
			t.Fatalf("pink-casual state %q: expected nil transitions, got %+v", state, pc.States[state].Transitions)
		}
	}

	// Verify built-in summaries prefer animated mini avatar preview.
	for _, s := range mgr.List() {
		if (s.ID == "pink-maid" || s.ID == "pink-casual") && s.Preview != "assets/mini.webm" {
			t.Fatalf("theme %q: expected mini.webm preview, got %q", s.ID, s.Preview)
		}
	}
}

func TestTransitionsValidationFilteringAndReload(t *testing.T) {
	userDir := t.TempDir()

	// Custom theme testing partial/missing transitions and no .webm -> .png fallback.
	mustWriteFile(t, filepath.Join(userDir, "custom-tr", "theme.json"), `{
		"id": "custom-tr",
		"name": "Custom Transitions",
		"states": {
			"focus": {
				"image": "assets/focus.png",
				"transitions": {
					"enter": "focus-enter.webm",
					"exit": "assets/missing-exit.webm",
					"enterMs": 1000,
					"exitMs": 900
				}
			},
			"break": {
				"image": "assets/break.png",
				"transitions": {
					"enter": "assets/break-enter.webm",
					"exit": "assets/break-exit.webm",
					"enterMs": 1000,
					"exitMs": 1000
				}
			}
		}
	}`)
	mustWriteFile(t, filepath.Join(userDir, "custom-tr", "assets", "focus.png"), "PNG-FOCUS")
	mustWriteFile(t, filepath.Join(userDir, "custom-tr", "assets", "break.png"), "PNG-BREAK")
	mustWriteFile(t, filepath.Join(userDir, "custom-tr", "assets", "focus-enter.webm"), "WEBM-FOCUS-ENTER")
	// Only a .png exists for break-enter — must NOT satisfy .webm transition.
	mustWriteFile(t, filepath.Join(userDir, "custom-tr", "assets", "break-enter.png"), "PNG-NOT-WEBM")

	mgr := NewManager(Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
		UserThemesDir:   userDir,
	})

	ct := mgr.Get("custom-tr")
	focusTr := ct.States["focus"].Transitions
	if focusTr == nil || focusTr.Enter != "assets/focus-enter.webm" || focusTr.Exit != "" || focusTr.EnterMs != 1000 || focusTr.ExitMs != 900 {
		t.Fatalf("expected only existing enter transition preserved, got %+v", focusTr)
	}
	if ct.States["break"].Transitions != nil {
		t.Fatalf("expected missing transition clips (and .png non-fallback) to yield nil, got %+v", ct.States["break"].Transitions)
	}
	if ct.States["celebrate"].Transitions != nil {
		t.Fatalf("expected unmentioned canonical state not to inherit pink-maid transitions, got %+v", ct.States["celebrate"].Transitions)
	}

	// Reload picks up newly added transition clip and bumps Version().
	v1 := mgr.Version()
	mustWriteFile(t, filepath.Join(userDir, "custom-tr", "assets", "break-enter.webm"), "WEBM-BREAK-ENTER")
	mustWriteFile(t, filepath.Join(userDir, "custom-tr", "assets", "break-exit.webm"), "WEBM-BREAK-EXIT")
	v2 := mgr.Reload()
	if v2 <= v1 {
		t.Fatalf("expected Reload() to bump version: v1=%d v2=%d", v1, v2)
	}
	ctReloaded := mgr.Get("custom-tr")
	breakTr := ctReloaded.States["break"].Transitions
	if breakTr == nil || breakTr.Enter != "assets/break-enter.webm" || breakTr.Exit != "assets/break-exit.webm" {
		t.Fatalf("expected Reload() to pick up new transition clips, got %+v", breakTr)
	}

	// Overriding a state in pink-maid without transitions clears inherited base transitions on that state.
	mustWriteFile(t, filepath.Join(userDir, "pink-maid", "theme.json"), `{
		"id": "pink-maid",
		"states": {
			"focus": {
				"image": "assets/focus.png"
			}
		}
	}`)
	mustWriteFile(t, filepath.Join(userDir, "pink-maid", "assets", "focus.png"), "OVERRIDE-FOCUS")
	mgr.Reload()
	pmOverride := mgr.Get("pink-maid")
	if pmOverride.States["focus"].Transitions != nil {
		t.Fatalf("expected overridden pink-maid focus without transitions to clear base transitions, got %+v", pmOverride.States["focus"].Transitions)
	}
}

func TestLocalizedThemesAndDialogues(t *testing.T) {
	mgr := NewManager(Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
	})

	for _, loc := range i18n.SupportedLocales {
		list := mgr.ListForLocale(loc)
		if len(list) < 2 {
			t.Fatalf("locale %s: expected >=2 themes, got %d", loc, len(list))
		}
		for _, item := range list {
			if item.Name == "" || item.Description == "" {
				t.Errorf("locale %s theme %s: empty name/description", loc, item.ID)
			}
			for _, trig := range []string{"focusStart", "breakStart", "complete", "poke", "distracted", "wellness"} {
				line := mgr.PickDialogueWithContext(item.ID, trig, DialogueContext{
					Now:       time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC),
					BondLevel: 3,
					Locale:    loc,
				})
				if line == "" {
					t.Errorf("locale %s theme %s trigger %s: empty dialogue", loc, item.ID, trig)
				}
			}
		}
	}

	if got := mgr.GetForLocale("pink-maid", i18n.En).Name; got != "Pink Maid" {
		t.Fatalf("expected English pink-maid name 'Pink Maid', got %q", got)
	}
	if got := mgr.GetForLocale("pink-casual", i18n.Ja).Name; got != "Pink Casual（普段着）" {
		t.Fatalf("expected Japanese pink-casual name, got %q", got)
	}
}

func TestVariantBondFestivalAndHiddenDialogues(t *testing.T) {
	userDir := t.TempDir()
	pack := filepath.Join(userDir, "egg-maid")
	mustWriteFile(t, filepath.Join(pack, "assets", "idle.png"), "IDLE")
	mustWriteFile(t, filepath.Join(pack, "assets", "xmas.png"), "XMAS")
	mustWriteFile(t, filepath.Join(pack, "assets", "bond.png"), "BOND")
	mustWriteFile(t, filepath.Join(pack, "assets", "bad.png"), "BAD")
	mustWriteFile(t, filepath.Join(pack, "theme.json"), `{
		"id": "egg-maid",
		"name": "Egg Maid",
		"states": {
			"idle": {
				"image": "assets/idle.png",
				"variants": [
					{"image": "assets/idle.png", "weight": 1},
					{"image": "assets/xmas.png", "festival": "christmas", "weight": 2},
					{"image": "assets/xmas.png", "festival": "12-25", "weight": 2},
					{"image": "assets/xmas.png", "festival": "02-30", "weight": 4},
					{"image": "assets/bond.png", "minBondLevel": 99, "weight": 3},
					{"image": "assets/bad.png", "festival": "not-a-day", "weight": 9},
					{"image": "assets/idle.png", "durationMs": -10, "weight": -2, "minBondLevel": -3}
				]
			}
		},
		"hiddenDialogues": [
			{"trigger": "poke", "minBondLevel": 3, "lines": ["BOND_POKE"]},
			{"trigger": "*", "festival": "christmas", "lines": ["XMAS_LINE"], "linesI18n": {"en": ["XMAS_EN"], "zh-CN": ["XMAS_ZH"]}},
			{"festival": "nope", "lines": ["INVALID"]},
			{"lines": ["  ", ""]},
			{"trigger": "complete", "lines": ["COMPLETE_HIDDEN"]},
			{"trigger": "start", "lines": ["START_ALIAS"]}
		]
	}`)
	mustWriteFile(t, filepath.Join(userDir, "plain-maid", "theme.json"), `{"id":"plain-maid","name":"Plain"}`)

	mgr := NewManager(Options{UserThemesDir: userDir, EmbeddedFS: makeEmbeddedFS()})
	got := mgr.Get("egg-maid")
	variants := got.States["idle"].Variants
	if len(variants) != 5 {
		t.Fatalf("expected 5 valid variants (invalid festivals skipped), got %d: %+v", len(variants), variants)
	}
	if variants[0].MinBondLevel != 0 || variants[0].Festival != "" {
		t.Fatalf("omitted gates should stay empty: %+v", variants[0])
	}
	if variants[1].Festival != "12-25" {
		t.Fatalf("christmas alias: %+v", variants[1])
	}
	if variants[2].Festival != "12-25" {
		t.Fatalf("MM-DD festival: %+v", variants[2])
	}
	if variants[3].MinBondLevel != 5 {
		t.Fatalf("minBondLevel 99 should clamp to 5, got %+v", variants[3])
	}
	if variants[4].DurationMs != 0 || variants[4].Weight != 0 || variants[4].MinBondLevel != 0 {
		t.Fatalf("negative clamps: %+v", variants[4])
	}
	for _, v := range variants {
		if v.Image == "assets/bad.png" || v.Festival == "02-30" {
			t.Fatalf("invalid festival variant leaked: %+v", v)
		}
	}

	hidden := got.HiddenDialogues
	if len(hidden) != 4 {
		t.Fatalf("expected 4 sanitized hiddenDialogues, got %d: %+v", len(hidden), hidden)
	}
	if hidden[3].Trigger != "focusStart" {
		t.Fatalf("start alias should canonicalize to focusStart, got %+v", hidden[3])
	}

	mut := got.HiddenDialogues[0].Lines[0]
	got.HiddenDialogues[0].Lines[0] = "mutated"
	if mgr.Get("egg-maid").HiddenDialogues[0].Lines[0] != mut {
		t.Fatalf("mutating returned HiddenDialogues leaked into manager")
	}

	loc := time.FixedZone("CST", 8*3600)
	xmas := time.Date(2026, 12, 25, 10, 0, 0, 0, loc)
	ordinary := time.Date(2026, 12, 18, 10, 0, 0, 0, loc)

	if line := mgr.PickDialogueWithContext("egg-maid", "poke", DialogueContext{BondLevel: 1, Now: ordinary}); line == "BOND_POKE" {
		t.Fatalf("Lv.1 must not unlock bond-gated hidden poke")
	}
	seenBond := false
	for i := 0; i < 40; i++ {
		if mgr.PickDialogueWithContext("egg-maid", "poke", DialogueContext{BondLevel: 3, Now: ordinary}) == "BOND_POKE" {
			seenBond = true
			break
		}
	}
	if !seenBond {
		t.Fatalf("expected Lv.3 poke pool to include BOND_POKE")
	}

	seenZH := false
	for i := 0; i < 40; i++ {
		if mgr.PickDialogueWithContext("egg-maid", "greeting", DialogueContext{
			Now: xmas, BondLevel: 1, Locale: i18n.ZhCN,
		}) == "XMAS_ZH" {
			seenZH = true
			break
		}
	}
	if !seenZH {
		t.Fatalf("expected christmas greeting zh-CN hidden line")
	}
	for i := 0; i < 20; i++ {
		line := mgr.PickDialogueWithContext("egg-maid", "greeting", DialogueContext{
			Now: ordinary, BondLevel: 1, Locale: i18n.En,
		})
		if line == "XMAS_EN" || line == "XMAS_LINE" || line == "XMAS_ZH" {
			t.Fatalf("festival line leaked on ordinary day: %q", line)
		}
	}
	for i := 0; i < 16; i++ {
		line := mgr.PickDialogueWithContext("egg-maid", "focusHalf", DialogueContext{Now: xmas, BondLevel: 5})
		if line == "XMAS_EN" || line == "XMAS_LINE" || line == "XMAS_ZH" {
			t.Fatalf("* hidden line should not apply to focusHalf: %q", line)
		}
	}
	seenComplete := false
	for i := 0; i < 40; i++ {
		if mgr.PickDialogueWithContext("egg-maid", "complete", DialogueContext{Now: ordinary, BondLevel: 1}) == "COMPLETE_HIDDEN" {
			seenComplete = true
			break
		}
	}
	if !seenComplete {
		t.Fatalf("expected complete hidden line")
	}

	other := mgr.Get("plain-maid")
	if len(other.HiddenDialogues) != 0 {
		t.Fatalf("different theme must not inherit hiddenDialogues, got %+v", other.HiddenDialogues)
	}
}

func TestAssetCacheHeadersAnd304(t *testing.T) {
	mgr := NewManager(Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
	})
	h := mgr.Handler()

	// Versioned asset URL gets immutable cache header + ETag.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/pink-maid/assets/mini.webm?v=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("expected immutable Cache-Control for versioned URL, got %q", cc)
	}
	etag1 := rec.Header().Get("ETag")
	if etag1 == "" {
		t.Fatalf("expected non-empty ETag")
	}

	// Unversioned URL uses no-cache and honors If-None-Match -> 304 Not Modified.
	rec2 := httptest.NewRecorder()
	req304 := httptest.NewRequest(http.MethodGet, "/pink-maid/assets/mini.webm", nil)
	req304.Header.Set("If-None-Match", etag1)
	h.ServeHTTP(rec2, req304)
	if rec2.Code != http.StatusNotModified || rec2.Body.Len() != 0 {
		t.Fatalf("expected 304 with empty body, got code=%d len=%d", rec2.Code, rec2.Body.Len())
	}
	if cc := rec2.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("expected no-cache for unversioned URL, got %q", cc)
	}

	// Reload bumps manager version so stale ETag is invalidated.
	mgr.Reload()
	rec3 := httptest.NewRecorder()
	reqAfterReload := httptest.NewRequest(http.MethodGet, "/pink-maid/assets/mini.webm", nil)
	reqAfterReload.Header.Set("If-None-Match", etag1)
	h.ServeHTTP(rec3, reqAfterReload)
	if rec3.Code != http.StatusOK || rec3.Header().Get("ETag") == etag1 {
		t.Fatalf("expected 200 with new ETag after Reload, got code=%d etag=%q", rec3.Code, rec3.Header().Get("ETag"))
	}
}

func TestResolveFSAssetMovPreference(t *testing.T) {
	bothDir := t.TempDir()
	mustWriteFile(t, filepath.Join(bothDir, "assets", "idle.webm"), "WEBM")
	mustWriteFile(t, filepath.Join(bothDir, "assets", "idle.mov"), "MOV")
	bothFS := os.DirFS(bothDir)

	if got, ok := resolveFSAssetForOS(bothFS, "assets/idle.webm", "darwin"); !ok || got != "assets/idle.mov" {
		t.Fatalf("darwin should prefer .mov sibling, got (%q, %v)", got, ok)
	}
	if got, ok := resolveFSAssetForOS(bothFS, "assets/idle.webm", "linux"); !ok || got != "assets/idle.webm" {
		t.Fatalf("linux should keep .webm when present, got (%q, %v)", got, ok)
	}

	movOnlyDir := t.TempDir()
	mustWriteFile(t, filepath.Join(movOnlyDir, "assets", "focus-enter.mov"), "MOV")
	movOnlyFS := os.DirFS(movOnlyDir)
	if got, ok := resolveTransitionAssetForOS(movOnlyFS, "assets/focus-enter.webm", "darwin"); !ok || got != "assets/focus-enter.mov" {
		t.Fatalf("transition should resolve .mov replacement, got (%q, %v)", got, ok)
	}
	if ct := contentTypeForName("assets/focus-enter.mov"); ct != "video/quicktime" {
		t.Fatalf("expected video/quicktime, got %q", ct)
	}
}

func createTestZip(t *testing.T, zipPath string, files map[string]string) {
	t.Helper()
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("create zip %s: %v", zipPath, err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create entry %s: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("zip write entry %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
}

func mustWriteFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("MkdirAll %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile %s: %v", p, err)
	}
}
