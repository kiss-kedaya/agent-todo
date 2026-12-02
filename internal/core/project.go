package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ResolveProjectKey normalizes path to a canonical project_key and derives a
// human-friendly project_name.
//
// If path (or any ancestor directory) contains a `.git` entry, the git root
// directory is used so multiple agents working in different subdirectories of
// the same repository share one project_key. Windows drive letters are
// uppercased and path separators are normalized to forward slashes (`/`).
func ResolveProjectKey(path string) (projectKey string, projectName string, err error) {
	raw := strings.TrimSpace(path)
	if raw == "" {
		raw, err = os.Getwd()
		if err != nil {
			return "", "", fmt.Errorf("get working directory: %w", err)
		}
	}

	// Normalize separators before filepath.Abs so mixed Windows/POSIX paths
	// on Windows resolve cleanly.
	cleanedInput := filepath.FromSlash(raw)
	absPath, err := filepath.Abs(cleanedInput)
	if err != nil {
		return "", "", fmt.Errorf("resolve absolute path %q: %w", raw, err)
	}

	if _, statErr := os.Stat(absPath); statErr == nil {
		if evalPath, evalErr := filepath.EvalSymlinks(absPath); evalErr == nil && evalPath != "" {
			absPath = evalPath
		}
	}

	// If path points to a file (e.g. a file inside a repo), start git search
	// from its parent directory.
	searchStart := absPath
	if info, statErr := os.Stat(absPath); statErr == nil && !info.IsDir() {
		searchStart = filepath.Dir(absPath)
	}

	root := findGitRoot(searchStart)
	if root == "" {
		root = searchStart
	}

	projectKey = CanonicalizePath(root)
	base := filepath.Base(filepath.FromSlash(projectKey))
	if base == "" || base == "." || base == "/" || base == `\` {
		base = projectKey
	}
	return projectKey, base, nil
}

// CanonicalizePath converts an absolute/clean filesystem path into a canonical
// slash-separated key with an uppercase Windows drive letter when applicable.
func CanonicalizePath(p string) string {
	slash := filepath.ToSlash(filepath.Clean(filepath.FromSlash(strings.TrimSpace(p))))
	if slash == "" || slash == "." {
		return slash
	}

	// Uppercase single-letter Windows drive prefix (e.g., "f:/GO/Todo" -> "F:/GO/Todo").
	if len(slash) >= 2 && slash[1] == ':' && isASCIIAlpha(slash[0]) {
		slash = strings.ToUpper(slash[:1]) + slash[1:]
	}

	// Trim trailing slash unless root ("/" or "X:/").
	if len(slash) > 1 && strings.HasSuffix(slash, "/") {
		if !(len(slash) == 3 && slash[1] == ':') && slash != "//" {
			slash = strings.TrimRight(slash, "/")
			if slash == "" {
				slash = "/"
			}
		}
	}
	return slash
}

func findGitRoot(startDir string) string {
	cur := filepath.Clean(startDir)
	for {
		gitPath := filepath.Join(cur, ".git")
		if _, err := os.Stat(gitPath); err == nil {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return ""
		}
		cur = parent
	}
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
