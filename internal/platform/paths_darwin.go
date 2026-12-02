//go:build darwin

// Package platform provides pure-Go OS abstractions for default storage paths
// and cross-process advisory file locking.
package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultDBPath returns the SQLite database path on macOS.
// It honors TODO_DB_PATH when set, otherwise ~/Library/Application Support/KedayaTodo/todos.db.
func DefaultDBPath() (string, error) {
	if override := strings.TrimSpace(os.Getenv("TODO_DB_PATH")); override != "" {
		return filepath.Clean(override), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home dir: %w", err)
	}
	return filepath.Join(home, "Library", "Application Support", "KedayaTodo", "todos.db"), nil
}
