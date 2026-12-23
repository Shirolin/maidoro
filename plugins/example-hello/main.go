package main

import (
	"bufio"
	"encoding/json"
	"os"
)

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
}

func main() {
	in := bufio.NewReader(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	notifyCount := 0
	for {
		line, err := in.ReadBytes('\n')
		if err != nil {
			return
		}
		var msg message
		if err := json.Unmarshal(line, &msg); err != nil {
			continue
		}
		switch msg.Method {
		case "host.hello":
			_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "method": "plugin.ready", "params": map[string]any{}})
		case "event":
			if notifyCount == 0 {
				notifyCount++
				_ = enc.Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      1,
					"method":  "notify.send",
					"params":  map[string]string{"title": "Maidoro", "body": "example-hello received a focus event"},
				})
			}
		case "host.shutdown":
			return
		}
		if msg.ID != nil && msg.Method == "" {
			continue
		}
	}
}
