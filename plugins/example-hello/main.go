package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type pluginSettings struct {
	Greeting      string `json:"greeting"`
	NotifyOnFocus bool   `json:"notifyOnFocus"`
}

func main() {
	apiURL := strings.TrimRight(os.Getenv("MAIDORO_API_URL"), "/")
	token := os.Getenv("MAIDORO_API_TOKEN")
	if apiURL == "" || token == "" {
		log.Fatal("example-hello: MAIDORO_API_URL and MAIDORO_API_TOKEN are required")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Graceful shutdown when host closes stdin.
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		cancel()
	}()

	client := &http.Client{Timeout: 5 * time.Second}
	var mu sync.Mutex
	cfg := pluginSettings{Greeting: "example-hello received a focus event", NotifyOnFocus: true}

	loadSettings := func() {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL+"/v1/plugin/settings", nil)
		if err != nil {
			return
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		if err != nil {
			return
		}
		defer resp.Body.Close()
		var next pluginSettings
		if err := json.NewDecoder(resp.Body).Decode(&next); err == nil {
			mu.Lock()
			if next.Greeting != "" {
				cfg.Greeting = next.Greeting
			}
			cfg.NotifyOnFocus = next.NotifyOnFocus
			mu.Unlock()
		}
	}

	sendNotify := func(body string) {
		raw, _ := json.Marshal(map[string]string{"title": "Maidoro", "body": body})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL+"/v1/notify", bytes.NewReader(raw))
		if err != nil {
			return
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
	}

	loadSettings()

	sseClient := &http.Client{}
	for ctx.Err() == nil {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL+"/v1/events", nil)
		if err != nil {
			return
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := sseClient.Do(req)
		if err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
				continue
			}
		}
		scanner := bufio.NewScanner(resp.Body)
		eventName := ""
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "event:") {
				eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			} else if line == "" && eventName != "" {
				switch eventName {
				case "plugin.settings.changed":
					loadSettings()
				case "focus.started":
					mu.Lock()
					shouldNotify := cfg.NotifyOnFocus
					greeting := cfg.Greeting
					mu.Unlock()
					if shouldNotify {
						sendNotify(greeting)
					}
				}
				eventName = ""
			}
		}
		_ = resp.Body.Close()
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
