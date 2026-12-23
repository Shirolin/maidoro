package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const maxKVBytes = 1 << 20

// KVStore persists per-plugin JSON objects.
type KVStore struct {
	mu  sync.Mutex
	dir string
}

// NewKVStore stores files under dir.
func NewKVStore(dir string) *KVStore {
	return &KVStore{dir: dir}
}

func (s *KVStore) path(id string) string {
	return filepath.Join(s.dir, id+".json")
}

func (s *KVStore) load(id string) (map[string]any, error) {
	data, err := os.ReadFile(s.path(id))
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

func (s *KVStore) save(id string, data map[string]any) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	if len(raw) > maxKVBytes {
		return fmt.Errorf("plugin kv exceeds 1 MiB")
	}
	tmp := s.path(id) + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(id))
}

// Get returns one key.
func (s *KVStore) Get(id, key string) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.load(id)
	if err != nil {
		return nil, err
	}
	return data[key], nil
}

// Set writes one key.
func (s *KVStore) Set(id, key string, value any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.load(id)
	if err != nil {
		return err
	}
	data[key] = value
	return s.save(id, data)
}

// Delete removes one key.
func (s *KVStore) Delete(id, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.load(id)
	if err != nil {
		return err
	}
	delete(data, key)
	return s.save(id, data)
}

// List returns all keys.
func (s *KVStore) List(id string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.load(id)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	return keys, nil
}
