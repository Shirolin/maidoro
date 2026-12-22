package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"maidoro/internal/store"
)

func TestCustomAudioHandlerAndMissingFlag(t *testing.T) {
	dir := t.TempDir()
	wavPath := filepath.Join(dir, "room.wav")
	if err := os.WriteFile(wavPath, []byte("RIFF....WAVEfmt "), 0o644); err != nil {
		t.Fatalf("write wav: %v", err)
	}
	txtPath := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(txtPath, []byte("not audio"), 0o644); err != nil {
		t.Fatalf("write txt: %v", err)
	}
	missingPath := filepath.Join(dir, "gone.mp3")

	t.Run("valid wav served", func(t *testing.T) {
		c := &Controller{settings: store.Settings{
			Ambient: store.AmbientSettings{CustomTrackPath: wavPath},
		}}
		req := httptest.NewRequest(http.MethodGet, "/audio/custom", nil)
		rec := httptest.NewRecorder()
		c.CustomAudioHandler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "audio/wav") {
			t.Fatalf("Content-Type=%q", ct)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("Cache-Control=%q", rec.Header().Get("Cache-Control"))
		}
		if rec.Body.Len() == 0 {
			t.Fatal("expected audio body")
		}
		if customAudioMissing(wavPath) {
			t.Fatal("existing regular wav should not be reported missing")
		}
	})

	t.Run("missing file 404", func(t *testing.T) {
		c := &Controller{settings: store.Settings{
			Ambient: store.AmbientSettings{CustomTrackPath: missingPath},
		}}
		req := httptest.NewRequest(http.MethodGet, "/audio/custom", nil)
		rec := httptest.NewRecorder()
		c.CustomAudioHandler().ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if !customAudioMissing(missingPath) {
			t.Fatal("missing configured path should report customAudioMissing")
		}
		if customAudioMissing("") {
			t.Fatal("empty path is unconfigured, not missing")
		}
	})

	t.Run("invalid extension rejected", func(t *testing.T) {
		c := &Controller{settings: store.Settings{
			Ambient: store.AmbientSettings{CustomTrackPath: txtPath},
		}}
		req := httptest.NewRequest(http.MethodGet, "/audio/custom", nil)
		rec := httptest.NewRecorder()
		c.CustomAudioHandler().ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if !customAudioMissing(txtPath) {
			t.Fatal("invalid extension should report customAudioMissing")
		}
	})

	t.Run("unconfigured 404", func(t *testing.T) {
		c := &Controller{}
		req := httptest.NewRequest(http.MethodGet, "/audio/custom", nil)
		rec := httptest.NewRecorder()
		c.CustomAudioHandler().ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status=%d", rec.Code)
		}
	})
}
