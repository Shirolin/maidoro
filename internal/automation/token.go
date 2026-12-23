package automation

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const apiTokenFileName = "api_token"

// TokenPath returns the loopback API token file under the data directory.
func TokenPath(dataDir string) string {
	return filepath.Join(dataDir, apiTokenFileName)
}

// LoadToken reads the existing API token, if present.
func LoadToken(dataDir string) (string, error) {
	data, err := os.ReadFile(TokenPath(dataDir))
	if err != nil {
		return "", err
	}
	token := strings.TrimSpace(string(data))
	if token == "" {
		return "", fmt.Errorf("empty api token")
	}
	return token, nil
}

// EnsureToken returns the current token, creating one when missing.
func EnsureToken(dataDir string) (string, error) {
	if token, err := LoadToken(dataDir); err == nil {
		return token, nil
	}
	return RotateToken(dataDir)
}

// RotateToken writes a new random API token with 0600 permissions.
func RotateToken(dataDir string) (string, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return "", err
	}
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf[:])
	path := TokenPath(dataDir)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(token+"\n"), 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	_ = os.Chmod(path, 0o600)
	return token, nil
}
