//go:build windows

// Package platform provides pure-Go OS abstractions for default storage paths
// and cross-process advisory file locking.
package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultDBPath returns the SQLite database path on Windows.
// It honors TODO_DB_PATH when set, otherwise %APPDATA%\KedayaTodo\todos.db.
func DefaultDBPath() (string, error) {
	if override := strings.TrimSpace(os.Getenv("TODO_DB_PATH")); override != "" {
		return filepath.Clean(override), nil
	}
	base := strings.TrimSpace(os.Getenv("APPDATA"))
	if base == "" {
		var err error
		base, err = os.UserConfigDir()
		if err != nil {
			return "", fmt.Errorf("resolve APPDATA/UserConfigDir: %w", err)
		}
	}
	return filepath.Join(base, "KedayaTodo", "todos.db"), nil
}
