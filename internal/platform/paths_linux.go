//go:build linux

// Package platform provides pure-Go OS abstractions for default storage paths
// and cross-process advisory file locking.
package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultDBPath returns the SQLite database path on Linux.
// It honors TODO_DB_PATH when set, otherwise $XDG_DATA_HOME/agent-todo/todos.db
// or ~/.local/share/agent-todo/todos.db.
func DefaultDBPath() (string, error) {
	if override := strings.TrimSpace(os.Getenv("TODO_DB_PATH")); override != "" {
		return filepath.Clean(override), nil
	}
	dataHome := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
	if dataHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve user home dir: %w", err)
		}
		dataHome = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(dataHome, "agent-todo", "todos.db"), nil
}
