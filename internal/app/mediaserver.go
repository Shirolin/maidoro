package app

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strings"
)

// mediaLoopbackServer serves theme media (/theme/*) and custom ambient audio (/audio/custom)
// over 127.0.0.1:0 with an unguessable per-launch path prefix.
//
// Linux WebKitGTK's GStreamer media player cannot play <video>/<audio> from custom URI schemes
// (mygo://localhost/...) and fails with MEDIA_ERR_SRC_NOT_SUPPORTED; serving media over loopback
// HTTP makes Range streaming work consistently on Windows, macOS, and Linux.
type mediaLoopbackServer struct {
	baseURL string
	ln      net.Listener
	srv     *http.Server
}

func startMediaLoopbackServer(themeHandler, customAudioHandler http.Handler) (*mediaLoopbackServer, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, fmt.Errorf("media server secret: %w", err)
	}
	secret := hex.EncodeToString(raw[:])
	prefix := "/m/" + secret

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("media server listen: %w", err)
	}

	themePrefixHandler := http.StripPrefix(prefix+"/theme", themeHandler)
	mux := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Range, If-None-Match, If-Modified-Since")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, Accept-Ranges, ETag")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !strings.HasPrefix(r.URL.Path, prefix+"/") {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, prefix+"/theme/") {
			themePrefixHandler.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == prefix+"/audio/custom" {
			customAudioHandler.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})

	srv := &http.Server{Handler: mux}
	go func() {
		_ = srv.Serve(ln)
	}()

	return &mediaLoopbackServer{
		baseURL: "http://" + ln.Addr().String() + prefix,
		ln:      ln,
		srv:     srv,
	}, nil
}

func (s *mediaLoopbackServer) BaseURL() string {
	if s == nil {
		return ""
	}
	return s.baseURL
}

func (s *mediaLoopbackServer) Close() {
	if s == nil {
		return
	}
	if s.srv != nil {
		_ = s.srv.Close()
	}
	if s.ln != nil {
		_ = s.ln.Close()
	}
}
