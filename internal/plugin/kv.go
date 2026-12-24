package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const maxKVBytes = 1 << 20

// KVStore persists per-plugin JSON objects and per-plugin settings under plugin_data/.
type KVStore struct {
	mu  sync.Mutex
	dir string
}

// NewKVStore stores files under dir.
func NewKVStore(dir string) *KVStore {
	return &KVStore{dir: dir}
}

func (s *KVStore) kvPath(id string) string {
	return filepath.Join(s.dir, id+".json")
}

func (s *KVStore) settingsPath(id string) string {
	return filepath.Join(s.dir, id+".settings.json")
}

func (s *KVStore) loadFile(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]any{}, nil
		}
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]any{}
	}
	return out, nil
}

func (s *KVStore) saveFile(path string, data map[string]any) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	if data == nil {
		data = map[string]any{}
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	if len(raw) > maxKVBytes {
		return fmt.Errorf("plugin data exceeds 1 MiB")
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Get returns one KV key.
func (s *KVStore) Get(id, key string) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.loadFile(s.kvPath(id))
	if err != nil {
		return nil, err
	}
	return data[key], nil
}

// Set writes one KV key.
func (s *KVStore) Set(id, key string, value any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.kvPath(id)
	data, err := s.loadFile(path)
	if err != nil {
		return err
	}
	data[key] = value
	return s.saveFile(path, data)
}

// Delete removes one KV key.
func (s *KVStore) Delete(id, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.kvPath(id)
	data, err := s.loadFile(path)
	if err != nil {
		return err
	}
	delete(data, key)
	return s.saveFile(path, data)
}

// List returns all KV keys.
func (s *KVStore) List(id string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.loadFile(s.kvPath(id))
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	return keys, nil
}

// LoadSettings reads persisted per-plugin settings without schema defaults.
func (s *KVStore) LoadSettings(id string) (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadFile(s.settingsPath(id))
}

// SaveSettings atomically persists per-plugin settings.
func (s *KVStore) SaveSettings(id string, values map[string]any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveFile(s.settingsPath(id), values)
}
