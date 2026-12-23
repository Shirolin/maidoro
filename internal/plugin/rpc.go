package plugin

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sync"
)

const maxRPCLine = 1 << 20

// Message is a JSON-RPC 2.0 envelope.
type Message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// RPCError is a JSON-RPC error object.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

const (
	codePermissionDenied = -32001
	codeMethodNotFound   = -32601
	codeInvalidParams    = -32602
)

// Conn reads and writes NDJSON JSON-RPC messages.
type Conn struct {
	r  *bufio.Reader
	w  io.Writer
	mu sync.Mutex
}

// NewConn wraps plugin stdio.
func NewConn(r io.Reader, w io.Writer) *Conn {
	return &Conn{r: bufio.NewReaderSize(r, 64*1024), w: w}
}

// ReadMessage reads one NDJSON line.
func (c *Conn) ReadMessage() (Message, error) {
	line, err := c.r.ReadBytes('\n')
	if err != nil {
		return Message{}, err
	}
	if len(line) > maxRPCLine {
		return Message{}, fmt.Errorf("rpc line exceeds 1 MiB")
	}
	var msg Message
	if err := json.Unmarshal(line, &msg); err != nil {
		return Message{}, err
	}
	return msg, nil
}

// WriteMessage writes one NDJSON line.
func (c *Conn) WriteMessage(msg Message) error {
	if msg.JSONRPC == "" {
		msg.JSONRPC = "2.0"
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	if len(data)+1 > maxRPCLine {
		return fmt.Errorf("rpc line exceeds 1 MiB")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err := c.w.Write(append(data, '\n')); err != nil {
		return err
	}
	return nil
}

// Notify sends a JSON-RPC notification.
func (c *Conn) Notify(method string, params any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return c.WriteMessage(Message{Method: method, Params: raw})
}
