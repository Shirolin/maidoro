package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"maidoro/internal/automation"
	"maidoro/internal/store"
	"maidoro/internal/timer"
)


// LooksLikeCommand reports whether args should run as a CLI client instead of the GUI.
func LooksLikeCommand(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "status", "start", "pause", "toggle", "skip", "reset", "task", "help", "-h", "--help":
		return true
	default:
		return false
	}
}

// Run executes a CLI command against the local API and returns a process exit code.
func Run(args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(os.Stdout, usage())
		return 0
	}

	dataDir, err := store.DefaultDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "maidoro: resolve data dir: %v\n", err)
		return 2
	}
	port, err := localAPIPort(dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "maidoro: %v\n", err)
		return 2
	}
	token, err := automation.LoadToken(dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "maidoro: local API token missing; enable Local API in Settings first\n")
		return 2
	}

	client := &http.Client{Timeout: 5 * time.Second}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	if err := ping(client, base); err != nil {
		fmt.Fprintf(os.Stderr, "maidoro: local API is not reachable on 127.0.0.1:%d (is Maidoro running with Local API enabled?)\n", port)
		return 2
	}

	switch args[0] {
	case "status":
		return cmdStatus(client, base, token, args[1:])
	case "start", "pause", "toggle", "skip", "reset":
		return cmdTimer(client, base, token, args[0])
	case "task":
		return cmdTask(client, base, token, args[1:])
	default:
		fmt.Fprint(os.Stderr, usage())
		return 2
	}
}

func usage() string {
	return `Maidoro CLI

Usage:
  maidoro status [--json]
  maidoro start|pause|toggle|skip|reset
  maidoro task list [--json]
  maidoro task add <title> [--est N] [--tag TAG]
  maidoro task done <id>
`
}

func localAPIPort(dataDir string) (int, error) {
	st, err := store.New(dataDir)
	if err != nil {
		return 0, err
	}
	cfg, err := st.LoadSettings()
	if err != nil {
		return 0, err
	}
	if !cfg.Automation.LocalAPI.Enabled {
		return 0, fmt.Errorf("local API is disabled")
	}
	port := cfg.Automation.LocalAPI.Port
	if port == 0 {
		port = 38421
	}
	return port, nil
}

func ping(client *http.Client, base string) error {
	resp, err := client.Get(base + "/v1/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health status %d", resp.StatusCode)
	}
	return nil
}

func cmdStatus(client *http.Client, base, token string, args []string) int {
	asJSON := hasFlag(args, "--json")
	var payload automation.StatusPayload
	if err := apiJSON(client, http.MethodGet, base+"/v1/status", token, nil, &payload); err != nil {
		fmt.Fprintf(os.Stderr, "maidoro: %v\n", err)
		return 1
	}
	if asJSON {
		return printJSON(payload)
	}
	fmt.Printf("%s %s remaining=%ds", payload.Timer.State, payload.Timer.Phase, payload.Timer.RemainingSeconds)
	if payload.ActiveTask != nil {
		fmt.Printf(" task=%s", payload.ActiveTask.Title)
	}
	fmt.Println()
	return 0
}

func cmdTimer(client *http.Client, base, token, action string) int {
	var snap timer.Snapshot
	if err := apiJSON(client, http.MethodPost, base+"/v1/timer/"+action, token, nil, &snap); err != nil {
		fmt.Fprintf(os.Stderr, "maidoro: %v\n", err)
		return 1
	}
	fmt.Printf("%s %s remaining=%ds\n", snap.State, snap.Phase, snap.RemainingSeconds)
	return 0
}

func cmdTask(client *http.Client, base, token string, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage())
		return 2
	}
	switch args[0] {
	case "list":
		var q store.TaskQueue
		if err := apiJSON(client, http.MethodGet, base+"/v1/tasks", token, nil, &q); err != nil {
			fmt.Fprintf(os.Stderr, "maidoro: %v\n", err)
			return 1
		}
		if hasFlag(args[1:], "--json") {
			return printJSON(q)
		}
		for _, task := range q.Tasks {
			mark := " "
			if task.Done {
				mark = "x"
			}
			active := ""
			if task.ID == q.ActiveTaskID {
				active = " *"
			}
			fmt.Printf("[%s] %s %s%s\n", mark, task.ID, task.Title, active)
		}
		return 0
	case "add":
		if len(args) < 2 {
			fmt.Fprint(os.Stderr, usage())
			return 2
		}
		title := args[1]
		est := 1
		tag := ""
		for i := 2; i < len(args); i++ {
			switch args[i] {
			case "--est":
				if i+1 < len(args) {
					if n, err := strconv.Atoi(args[i+1]); err == nil {
						est = n
					}
					i++
				}
			case "--tag":
				if i+1 < len(args) {
					tag = args[i+1]
					i++
				}
			}
		}
		var task store.Task
		if err := apiJSON(client, http.MethodPost, base+"/v1/tasks", token, store.TaskInput{
			Title: title, EstimatedPomodoros: est, Tag: tag,
		}, &task); err != nil {
			fmt.Fprintf(os.Stderr, "maidoro: %v\n", err)
			return 1
		}
		fmt.Printf("%s %s\n", task.ID, task.Title)
		return 0
	case "done":
		if len(args) < 2 {
			fmt.Fprint(os.Stderr, usage())
			return 2
		}
		var out map[string]bool
		if err := apiJSON(client, http.MethodPost, base+"/v1/tasks/"+args[1]+"/done", token, nil, &out); err != nil {
			fmt.Fprintf(os.Stderr, "maidoro: %v\n", err)
			return 1
		}
		fmt.Println("ok")
		return 0
	default:
		fmt.Fprint(os.Stderr, usage())
		return 2
	}
}

func apiJSON(client *http.Client, method, url, token string, body any, dest any) error {
	var rdr io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("http %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	if dest == nil || len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, dest)
}

func printJSON(v any) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		fmt.Fprintf(os.Stderr, "maidoro: %v\n", err)
		return 1
	}
	return 0
}

func hasFlag(args []string, flag string) bool {
	for _, arg := range args {
		if arg == flag {
			return true
		}
	}
	return false
}
