// Package hooks implements the pre-response AI client hook engine.
// It inspects all incomplete Todos for the current project, injects a concise
// non-blocking reminder formatted for the target client, and always exits 0.
package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/kedaya/todo/internal/core"
	"github.com/kedaya/todo/internal/store"
)

// ClientProfile identifies a supported AI client hook contract.
type ClientProfile string

const (
	ClientAuto        ClientProfile = "auto"
	ClientClaudeCode  ClientProfile = "claude-code"
	ClientCodex       ClientProfile = "codex"
	ClientGeminiCLI   ClientProfile = "gemini-cli"
	ClientAntigravity ClientProfile = "antigravity"
	ClientCursor      ClientProfile = "cursor"
)

const defaultStdinTimeout = 300 * time.Millisecond

// Options configures a single hook execution.
type Options struct {
	Client       string
	Event        string
	ProjectPath  string
	AgentID      string
	DBPath       string
	Stdin        io.Reader
	Stdout       io.Writer
	Stderr       io.Writer
	Getenv       func(string) string
	StdinTimeout time.Duration
}

type stdinPayload struct {
	HookEventName  string   `json:"hook_event_name"`
	HookEventCamel string   `json:"hookEventName"`
	SessionID      string   `json:"session_id"`
	ConversationID string   `json:"conversation_id"`
	ConvIDCamel    string   `json:"conversationId"`
	TurnID         string   `json:"turn_id"`
	AgentType      string   `json:"agent_type"`
	InvocationNum  *int     `json:"invocationNum"`
	CWD            string   `json:"cwd"`
	WorkspacePaths []string `json:"workspacePaths"`
	WorkspaceRoots []string `json:"workspace_roots"`
}

// Run executes the pre-response hook and writes the client-formatted output to
// opts.Stdout. Run never returns an error that should fail the AI client turn;
// any unexpected operational errors are written to opts.Stderr with a safe
// quiet-pass output on stdout.
func Run(ctx context.Context, opts Options) {
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	if opts.Stdin == nil {
		opts.Stdin = os.Stdin
	}
	if opts.Getenv == nil {
		opts.Getenv = os.Getenv
	}
	if opts.StdinTimeout <= 0 {
		opts.StdinTimeout = defaultStdinTimeout
	}

	rawStdin := readStdinNonBlocking(opts.Stdin, opts.StdinTimeout)
	payload := parseStdinPayload(rawStdin)

	client := resolveClient(opts.Client, payload, opts.Getenv)
	event := resolveEvent(client, opts.Event, payload)

	// Antigravity invokes PreInvocation before every model call inside a multi-tool
	// turn (incrementing invocationNum on each step). Only inject on the initial
	// model call (invocationNum <= 1 or omitted) so long tool loops are not spammed.
	if client == ClientAntigravity &&
		strings.EqualFold(event, "PreInvocation") &&
		payload.InvocationNum != nil && *payload.InvocationNum > 1 {
		writeQuietPass(opts.Stdout, client, event)
		return
	}

	projPath := firstNonEmpty(
		opts.ProjectPath,
		payload.CWD,
		firstSlice(payload.WorkspacePaths),
		firstSlice(payload.WorkspaceRoots),
		opts.Getenv("CLAUDE_PROJECT_DIR"),
		opts.Getenv("CURSOR_PROJECT_DIR"),
	)

	projKey, projName, err := core.ResolveProjectKey(projPath)
	if err != nil {
		fmt.Fprintf(opts.Stderr, "todo hook: resolve project: %v\n", err)
		writeQuietPass(opts.Stdout, client, event)
		return
	}

	agentID := resolveHookAgentID(opts.AgentID, client, payload, opts.Getenv)

	st, err := store.Open(opts.DBPath)
	if err != nil {
		fmt.Fprintf(opts.Stderr, "todo hook: open store: %v\n", err)
		writeQuietPass(opts.Stdout, client, event)
		return
	}
	defer func() { _ = st.Close() }()

	todos, err := st.ListTodos(ctx, store.ListTodosFilter{
		ProjectKey:  projKey,
		IncludeDone: false,
	})
	if err != nil {
		fmt.Fprintf(opts.Stderr, "todo hook: list todos: %v\n", err)
		writeQuietPass(opts.Stdout, client, event)
		return
	}

	if len(todos) == 0 {
		writeQuietPass(opts.Stdout, client, event)
		return
	}

	reminder := FormatReminder(projKey, projName, agentID, todos)
	writeReminder(opts.Stdout, client, event, reminder)
}

// FormatReminder renders a concise structured pre-response reminder containing
// all incomplete todos and multi-agent anti-mixup guidance.
func FormatReminder(projectKey, projectName, currentAgent string, todos []core.Todo) string {
	waitingCount := 0
	for _, t := range todos {
		if t.Status == core.StatusWaiting {
			waitingCount++
		}
	}

	var b strings.Builder
	if waitingCount > 0 {
		fmt.Fprintf(&b, "[Project Todo Reminder] Project %q (%s) has %d incomplete todo(s) (waiting=%d). Current agent: %s.\n",
			projectName, projectKey, len(todos), waitingCount, currentAgent)
	} else {
		fmt.Fprintf(&b, "[Project Todo Reminder] Project %q (%s) has %d incomplete todo(s). Current agent: %s.\n",
			projectName, projectKey, len(todos), currentAgent)
	}
	for _, t := range todos {
		owner := t.OwnerAgent
		if owner == "" {
			owner = "unclaimed"
		}
		prefix := ""
		if t.Status == core.StatusWaiting {
			prefix = "[WAIT] "
		}
		fmt.Fprintf(&b, "- [%s] (%s) %s%s | created_by=%s | owner=%s | created_at=%s\n",
			t.ID, t.Status, prefix, t.Title, t.CreatedBy, owner, t.CreatedAt)
	}
	fmt.Fprintf(&b, "Action required: Before finalizing your reply, check these incomplete todos and actively advance or complete items owned by %q or unclaimed items (claim first via claim_todo). Do NOT modify or steal items owned by other agents.",
		currentAgent)
	if waitingCount > 0 {
		b.WriteString(" Prioritize confirming or unblocking [WAIT] (waiting) items first.")
	}
	return b.String()
}

func resolveClient(flagClient string, p stdinPayload, getenv func(string) string) ClientProfile {
	switch ClientProfile(strings.TrimSpace(strings.ToLower(flagClient))) {
	case ClientClaudeCode:
		return ClientClaudeCode
	case ClientCodex:
		return ClientCodex
	case ClientGeminiCLI:
		return ClientGeminiCLI
	case ClientAntigravity:
		return ClientAntigravity
	case ClientCursor:
		return ClientCursor
	}

	if getenv("CURSOR_VERSION") != "" ||
		getenv("CURSOR_PROJECT_DIR") != "" ||
		len(p.WorkspaceRoots) > 0 ||
		p.HookEventName == "beforeSubmitPrompt" ||
		p.HookEventName == "sessionStart" {
		return ClientCursor
	}
	if getenv("AGY_PLUGIN_ROOT") != "" ||
		getenv("ANTIGRAVITY_APP_DATA_DIR") != "" ||
		p.ConvIDCamel != "" ||
		len(p.WorkspacePaths) > 0 {
		return ClientAntigravity
	}
	if getenv("CODEX_HOME") != "" ||
		getenv("CODEX_THREAD_ID") != "" ||
		getenv("PLUGIN_DATA") != "" ||
		p.TurnID != "" {
		return ClientCodex
	}
	if getenv("GEMINI_CLI") != "" ||
		p.HookEventName == "BeforeAgent" ||
		p.HookEventName == "BeforeModel" {
		return ClientGeminiCLI
	}
	if getenv("CLAUDE_PROJECT_DIR") != "" || getenv("CLAUDE_CONFIG_DIR") != "" {
		return ClientClaudeCode
	}
	return ClientClaudeCode
}

func resolveEvent(client ClientProfile, flagEvent string, p stdinPayload) string {
	ev := firstNonEmpty(flagEvent, p.HookEventName, p.HookEventCamel)
	if ev != "" {
		return ev
	}
	switch client {
	case ClientGeminiCLI:
		return "BeforeAgent"
	case ClientAntigravity:
		return "PreInvocation"
	case ClientCursor:
		return "beforeSubmitPrompt"
	default:
		return "UserPromptSubmit"
	}
}

func resolveHookAgentID(explicit string, client ClientProfile, p stdinPayload, getenv func(string) string) string {
	sess := firstNonEmpty(
		p.SessionID,
		p.ConvIDCamel,
		p.ConversationID,
		p.TurnID,
		getenv("CODEX_THREAD_ID"),
	)
	return core.ResolveAgentID(core.AgentIdentityInput{
		Explicit:        explicit,
		EnvAgentID:      getenv("TODO_AGENT_ID"),
		Client:          string(client),
		SessionOrConvID: sess,
		SubagentType:    p.AgentType,
		PID:             os.Getpid(),
	})
}

func writeQuietPass(w io.Writer, client ClientProfile, event string) {
	switch client {
	case ClientAntigravity:
		_, _ = io.WriteString(w, "{}\n")
	case ClientCursor:
		if strings.EqualFold(event, "sessionStart") {
			return
		}
		_, _ = io.WriteString(w, "{\"continue\":true}\n")
	default:
		// Claude Code, Codex, and Gemini CLI accept empty stdout as a quiet no-op.
	}
}

func writeReminder(w io.Writer, client ClientProfile, event, reminder string) {
	var out any
	switch client {
	case ClientClaudeCode, ClientCodex:
		out = map[string]any{
			"hookSpecificOutput": map[string]any{
				"hookEventName":     "UserPromptSubmit",
				"additionalContext": reminder,
			},
		}
	case ClientGeminiCLI:
		out = map[string]any{
			"hookSpecificOutput": map[string]any{
				"hookEventName":     "BeforeAgent",
				"additionalContext": reminder,
			},
		}
	case ClientAntigravity:
		out = map[string]any{
			"injectSteps": []map[string]any{
				{
					"systemMessage": map[string]any{
						"systemMessage": reminder,
					},
				},
			},
		}
	case ClientCursor:
		if strings.EqualFold(event, "sessionStart") {
			out = map[string]any{
				"additional_context": reminder,
			}
		} else {
			out = map[string]any{
				"continue":           true,
				"additional_context": reminder,
			}
		}
	default:
		out = map[string]any{
			"hookSpecificOutput": map[string]any{
				"hookEventName":     "UserPromptSubmit",
				"additionalContext": reminder,
			},
		}
	}

	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(out)
}

func readStdinNonBlocking(r io.Reader, timeout time.Duration) []byte {
	if f, ok := r.(*os.File); ok {
		if info, err := f.Stat(); err == nil && (info.Mode()&os.ModeCharDevice) != 0 {
			return nil
		}
	}

	const maxBytes = 1 << 20
	var (
		mu   sync.Mutex
		buf  bytes.Buffer
		done = make(chan struct{})
	)

	go func() {
		defer close(done)
		tmp := make([]byte, 4096)
		for {
			n, err := r.Read(tmp)
			if n > 0 {
				mu.Lock()
				remain := maxBytes - buf.Len()
				if remain > 0 {
					if n > remain {
						n = remain
					}
					_, _ = buf.Write(tmp[:n])
				}
				mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-done:
	case <-timer.C:
	}

	mu.Lock()
	data := bytes.TrimPrefix(append([]byte(nil), buf.Bytes()...), []byte{0xEF, 0xBB, 0xBF})
	mu.Unlock()
	return data
}

func parseStdinPayload(raw []byte) stdinPayload {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return stdinPayload{}
	}
	var p stdinPayload
	if err := json.Unmarshal(trimmed, &p); err != nil {
		return stdinPayload{}
	}
	return p
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func firstSlice(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}
