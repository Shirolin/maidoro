package app

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestMediaLoopbackServerRoutingAndSecret(t *testing.T) {
	themeH := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/webm")
		if r.Header.Get("Range") == "bytes=0-3" {
			w.Header().Set("Content-Range", "bytes 0-3/8")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte("WEBM"))
			return
		}
		_, _ = w.Write([]byte(r.URL.Path))
	})
	audioH := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("CUSTOM-AUDIO"))
	})

	srv, err := startMediaLoopbackServer(themeH, audioH)
	if err != nil {
		t.Fatalf("startMediaLoopbackServer: %v", err)
	}
	defer srv.Close()

	base := srv.BaseURL()
	if !strings.HasPrefix(base, "http://127.0.0.1:") || !strings.Contains(base, "/m/") {
		t.Fatalf("unexpected base URL: %q", base)
	}

	// Wrong secret prefix must return 404.
	hostRoot := base[:strings.Index(base, "/m/")]
	resp, err := http.Get(hostRoot + "/m/wrong-secret/audio/custom")
	if err != nil {
		t.Fatalf("GET wrong secret: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for wrong secret, got %d", resp.StatusCode)
	}

	// Valid theme Range request returns 206 + CORS headers.
	req, _ := http.NewRequest(http.MethodGet, base+"/theme/pink-maid/assets/idle.webm", nil)
	req.Header.Set("Range", "bytes=0-3")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Range GET: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206, got %d", resp.StatusCode)
	}
	if string(body) != "WEBM" {
		t.Fatalf("expected WEBM, got %q", string(body))
	}
	if resp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("missing CORS header: %q", resp.Header.Get("Access-Control-Allow-Origin"))
	}

	// Valid custom audio route.
	resp, err = http.Get(base + "/audio/custom")
	if err != nil {
		t.Fatalf("GET custom audio: %v", err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "CUSTOM-AUDIO" {
		t.Fatalf("unexpected custom audio response: status=%d body=%q", resp.StatusCode, string(body))
	}
}
