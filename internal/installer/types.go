// Package installer implements non-destructive multi-client installation
// and uninstallation for project-todo MCP servers, pre-response hooks,
// Agent Skills, and Cursor rules across Claude Code, Codex, Gemini CLI,
// Antigravity, and Cursor.
package installer

import (
	"fmt"
	"strings"
)

const (
	// ServerKey is the canonical MCP server key registered in all clients.
	// It intentionally uses a hyphen (no underscores) for Gemini CLI FQN policy compatibility.
	ServerKey = "project-todo"

	// SkillName is the canonical Agent Skill folder name.
	SkillName = "project-todo"

	// HookGroupKey is the canonical hook identifier used by Antigravity and Gemini CLI.
	HookGroupKey = "project-todo-reminder"

	// CursorRuleFile is the always-apply Cursor rule filename placed in .cursor/rules/.
	CursorRuleFile = "project-todo.mdc"
)

// Client identifies a supported AI CLI or IDE client profile.
type Client string

const (
	ClientClaudeCode  Client = "claude-code"
	ClientCodex       Client = "codex"
	ClientGeminiCLI   Client = "gemini-cli"
	ClientAntigravity Client = "antigravity"
	ClientCursor      Client = "cursor"
)

// AllClients lists all supported clients in deterministic installation order.
var AllClients = []Client{
	ClientClaudeCode,
	ClientCodex,
	ClientGeminiCLI,
	ClientAntigravity,
	ClientCursor,
}

// ParseClients parses a comma-separated client list or "all".
func ParseClients(raw string) ([]Client, error) {
	trimmed := strings.TrimSpace(strings.ToLower(raw))
	if trimmed == "" || trimmed == "all" {
		out := make([]Client, len(AllClients))
		copy(out, AllClients)
		return out, nil
	}

	parts := strings.Split(trimmed, ",")
	seen := make(map[Client]bool, len(parts))
	out := make([]Client, 0, len(parts))
	for _, part := range parts {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		c := Client(p)
		if !IsValidClient(c) {
			return nil, fmt.Errorf("unknown client %q (expected all or comma-separated: claude-code,codex,gemini-cli,antigravity,cursor)", p)
		}
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no valid clients specified")
	}
	return out, nil
}

// IsValidClient reports whether c is one of the 5 supported client profiles.
func IsValidClient(c Client) bool {
	switch c {
	case ClientClaudeCode, ClientCodex, ClientGeminiCLI, ClientAntigravity, ClientCursor:
		return true
	default:
		return false
	}
}

// Scope controls whether configuration targets user-global, project-local, or both.
type Scope string

const (
	ScopeUser    Scope = "user"
	ScopeProject Scope = "project"
	ScopeBoth    Scope = "both"
)

// ParseScope validates and normalizes an installation scope string.
func ParseScope(raw string) (Scope, error) {
	s := Scope(strings.TrimSpace(strings.ToLower(raw)))
	if s == "" {
		return ScopeUser, nil
	}
	switch s {
	case ScopeUser, ScopeProject, ScopeBoth:
		return s, nil
	default:
		return "", fmt.Errorf("invalid scope %q (expected user, project, or both)", raw)
	}
}

func (s Scope) includesUser() bool {
	return s == ScopeUser || s == ScopeBoth
}

func (s Scope) includesProject() bool {
	return s == ScopeProject || s == ScopeBoth
}

// Options configures an install or uninstall invocation.
type Options struct {
	Clients           []Client
	Scope             Scope
	ProjectDir        string
	MCPBin            string
	CLIBin            string
	BinDir            string
	DryRun            bool
	Uninstall         bool
	NoBackup          bool
	HomeDir           string
	ClaudeHome        string
	ClaudeJSON        string
	CodexHome         string
	GeminiHome        string
	AgyConfigDir      string
	CursorHome        string
	AgentsHome        string
	SkillContent      []byte
	CursorRuleContent []byte
}

// FileAction describes the effect of an install/uninstall operation on one file.
type FileAction string

const (
	ActionCreate    FileAction = "create"
	ActionUpdate    FileAction = "update"
	ActionUnchanged FileAction = "unchanged"
	ActionDelete    FileAction = "delete"
	ActionNoop      FileAction = "noop"
)

// ChangeRecord captures one file-level operation performed or planned.
type ChangeRecord struct {
	Client     Client     `json:"client"`
	Kind       string     `json:"kind"`
	Scope      Scope      `json:"scope"`
	Path       string     `json:"path"`
	Action     FileAction `json:"action"`
	BackupPath string     `json:"backup_path,omitempty"`
}

// Result summarizes the outcome of Run.
type Result struct {
	Action     string         `json:"action"`
	DryRun     bool           `json:"dry_run"`
	Scope      Scope          `json:"scope"`
	ProjectDir string         `json:"project_dir,omitempty"`
	MCPBin     string         `json:"mcp_bin"`
	CLIBin     string         `json:"cli_bin"`
	Clients    []Client       `json:"clients"`
	Changes    []ChangeRecord `json:"changes"`
	Notes      []string       `json:"notes,omitempty"`
}
