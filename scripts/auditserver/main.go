package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"maidoro/internal/assets"
	"maidoro/internal/theme"
)

type themesAPIResponse struct {
	Themes    []theme.Summary           `json:"themes"`
	Manifests map[string]theme.Manifest `json:"manifests"`
	Version   int64                     `json:"version"`
}

func main() {
	port := flag.Int("port", 18765, "TCP port to listen on (127.0.0.1)")
	distDir := flag.String("dist", "frontend/dist", "Path to built frontend dist directory")
	themesDir := flag.String("themes", "themes", "Path to themes directory (overrides builtin themes)")
	flag.Parse()

	_ = mime.AddExtensionType(".webm", "video/webm")
	_ = mime.AddExtensionType(".woff2", "font/woff2")
	_ = mime.AddExtensionType(".mjs", "text/javascript; charset=utf-8")

	absDist, err := filepath.Abs(*distDir)
	if err != nil {
		log.Fatalf("resolve dist dir: %v", err)
	}
	absThemes, err := filepath.Abs(*themesDir)
	if err != nil {
		log.Fatalf("resolve themes dir: %v", err)
	}
	if _, err := os.Stat(absThemes); err != nil {
		absThemes = ""
	}

	mgr := theme.NewManager(theme.Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
		ExeThemesDir:    absThemes,
	})

	mux := http.NewServeMux()
	mux.Handle("/theme/", http.StripPrefix("/theme", mgr.Handler()))

	mux.HandleFunc("/api/themes", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		summaries := mgr.List()
		manifests := make(map[string]theme.Manifest, len(summaries))
		for _, s := range summaries {
			manifests[s.ID] = mgr.Get(s.ID)
		}
		resp := themesAPIResponse{
			Themes:    summaries,
			Manifests: manifests,
			Version:   mgr.Version(),
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(resp)
	})

	fileServer := http.FileServer(http.Dir(absDist))
	indexPath := filepath.Join(absDist, "index.html")
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		cleanPath := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		if cleanPath == "." || cleanPath == "" {
			http.ServeFile(w, r, indexPath)
			return
		}
		candidate := filepath.Join(absDist, cleanPath)
		if rel, err := filepath.Rel(absDist, candidate); err == nil && !strings.HasPrefix(rel, "..") {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		// SPA fallback to index.html for unknown routes
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/theme/") {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, indexPath)
	})

	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	log.Printf("auditserver listening on http://%s (dist=%s, themes=%s, version=%d)", addr, absDist, absThemes, mgr.Version())
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("auditserver failed: %v", err)
	}
}
