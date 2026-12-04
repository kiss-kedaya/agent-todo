// Package hooks implements the pre-response AI client hook engine.
// It inspects all incomplete Todos for the current project, injects a concise
// non-blocking reminder formatted for the target client, and always exits 0.
package hooks

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/kedaya/todo/internal/core"
	"github.com/kedaya/todo/internal/platform"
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
	HookEventName   string   `json:"hook_event_name"`
	HookEventCamel  string   `json:"hookEventName"`
	SessionID       string   `json:"session_id"`
	ConversationID  string   `json:"conversation_id"`
	ConvIDCamel     string   `json:"conversationId"`
	TurnID          string   `json:"turn_id"`
	AgentType       string   `json:"agent_type"`
	InvocationNum   *int     `json:"invocationNum"`
	InitialNumSteps *int     `json:"initialNumSteps"`
	CWD             string   `json:"cwd"`
	WorkspacePaths  []string `json:"workspacePaths"`
	WorkspaceRoots  []string `json:"workspace_roots"`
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
	agentID := resolveHookAgentID(opts.AgentID, client, payload, opts.Getenv)
	stableAgent := hasStableAgentID(opts.AgentID, payload, opts.Getenv)

	stateKey := ""
	if stableAgent {
		stateKey = agentID
	} else if convID := firstNonEmpty(payload.ConvIDCamel, payload.ConversationID, payload.SessionID); convID != "" {
		stateKey = convID
	}
	statePath, hasStatePath := agentHookStatePath(stateKey, opts.DBPath)
	state := loadAgentHookState(statePath, hasStatePath)

	// Antigravity invokes PreInvocation before every model call inside a multi-tool
	// turn (same conversationId & initialNumSteps, incrementing invocationNum).
	// Deduplicate strictly to at most ONCE per user turn so tool loops never spam.
	if shouldSkipAntigravityRepeat(client, event, payload, state, hasStatePath) {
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

	// Antigravity runs hook commands with CWD set to the hooks.json directory
	// (~/.gemini/config). If an internal/background task passes no workspace or
	// cwd at all, stay silent rather than falling back to ~/.gemini/config.
	if projPath == "" && client == ClientAntigravity {
		writeQuietPass(opts.Stdout, client, event)
		return
	}

	projKey, projName, err := core.ResolveProjectKey(projPath)
	if err != nil {
		fmt.Fprintf(opts.Stderr, "todo hook: resolve project: %v\n", err)
		writeQuietPass(opts.Stdout, client, event)
		return
	}

	st, err := store.Open(opts.DBPath)
	if err != nil {
		fmt.Fprintf(opts.Stderr, "todo hook: open store: %v\n", err)
		writeQuietPass(opts.Stdout, client, event)
		return
	}
	defer func() { _ = st.Close() }()

	// Hooks are strictly read-only on the agents table so ephemeral subagents and
	// idle conversations never pollute the desktop Agent remark list. Agents are
	// registered automatically when they actually create, claim, or update a Todo.
	agentRemark := ""
	if prof, ok, getErr := st.GetAgent(ctx, agentID); getErr == nil && ok {
		agentRemark = prof.Remark
	}

	todos, err := st.ListTodos(ctx, store.ListTodosFilter{
		ProjectKey:  projKey,
		IncludeDone: false,
	})
	if err != nil {
		fmt.Fprintf(opts.Stderr, "todo hook: list todos: %v\n", err)
		writeQuietPass(opts.Stdout, client, event)
		return
	}

	// Precision routing:
	// - Owned by THIS agent -> always remind (including todos claimed by THIS agent
	//   that were filed under another project folder, so cross-project handoffs never
	//   go silent).
	// - Unclaimed -> strictly scoped to current projKey and offered ONCE per
	//   (agent, todo, version) for context-based self-claim; if ignored, never nag again.
	// - Owned by OTHER agents -> NEVER inject (prevents context confusion).
	var ownedTodos, freshUnclaimed []core.Todo
	seenOwned := make(map[string]bool)
	for _, t := range todos {
		switch t.OwnerAgent {
		case agentID:
			ownedTodos = append(ownedTodos, t)
			seenOwned[t.ID] = true
		case "":
			if !stableAgent || state.OfferedUnclaimed[t.ID] != t.Version {
				freshUnclaimed = append(freshUnclaimed, t)
			}
		}
	}

	if stableAgent {
		if allMine, ownErr := st.ListTodos(ctx, store.ListTodosFilter{
			OwnerAgent:  agentID,
			IncludeDone: false,
		}); ownErr == nil {
			for _, t := range allMine {
				if !seenOwned[t.ID] {
					ownedTodos = append(ownedTodos, t)
					seenOwned[t.ID] = true
				}
			}
		}
	}

	stateDirty := false
	if client == ClientAntigravity && strings.EqualFold(event, "PreInvocation") && payload.InitialNumSteps != nil {
		if !state.HasTurnSteps || state.LastTurnSteps != *payload.InitialNumSteps {
			state.HasTurnSteps = true
			state.LastTurnSteps = *payload.InitialNumSteps
			stateDirty = true
		}
	}
	if stableAgent && len(freshUnclaimed) > 0 {
		if state.OfferedUnclaimed == nil {
			state.OfferedUnclaimed = make(map[string]int64, len(freshUnclaimed))
		}
		for _, t := range freshUnclaimed {
			state.OfferedUnclaimed[t.ID] = t.Version
		}
		trimOfferedMap(state.OfferedUnclaimed, 256)
		stateDirty = true
	}
	if stateDirty && hasStatePath {
		saveAgentHookState(statePath, state)
	}

	if len(ownedTodos) == 0 && len(freshUnclaimed) == 0 {
		writeQuietPass(opts.Stdout, client, event)
		return
	}

	reminder := FormatTargetedReminder(projKey, projName, agentID, agentRemark, ownedTodos, freshUnclaimed)
	writeReminder(opts.Stdout, client, event, reminder)
}

// FormatReminder renders a concise targeted pre-response reminder from a mixed
// todo list by automatically excluding items owned by other agents.
func FormatReminder(projectKey, projectName, currentAgent string, todos []core.Todo) string {
	var owned, unclaimed []core.Todo
	for _, t := range todos {
		switch t.OwnerAgent {
		case currentAgent:
			owned = append(owned, t)
		case "":
			unclaimed = append(unclaimed, t)
		}
	}
	return FormatTargetedReminder(projectKey, projectName, currentAgent, "", owned, unclaimed)
}

// FormatTargetedReminder renders a focused, low-noise reminder scoped strictly
// to this agent's own claimed todos and newly-seen unclaimed todos.
func FormatTargetedReminder(projectKey, projectName, currentAgent, agentRemark string, ownedTodos, unclaimedTodos []core.Todo) string {
	var b strings.Builder
	if strings.TrimSpace(agentRemark) != "" {
		fmt.Fprintf(&b, "[Agent Todo] Project %q (%s) | Your Agent ID: %s (remark: %s)\n",
			projectName, projectKey, currentAgent, strings.TrimSpace(agentRemark))
	} else {
		fmt.Fprintf(&b, "[Agent Todo] Project %q (%s) | Your Agent ID: %s\n",
			projectName, projectKey, currentAgent)
	}

	if len(ownedTodos) > 0 {
		waitingOwned := 0
		for _, t := range ownedTodos {
			if t.Status == core.StatusWaiting {
				waitingOwned++
			}
		}
		if waitingOwned > 0 {
			fmt.Fprintf(&b, "Your claimed incomplete todo(s) (%d, waiting=%d):\n", len(ownedTodos), waitingOwned)
		} else {
			fmt.Fprintf(&b, "Your claimed incomplete todo(s) (%d):\n", len(ownedTodos))
		}
		for _, t := range ownedTodos {
			prefix := ""
			if t.Status == core.StatusWaiting {
				prefix = "[WAIT] "
			}
			projTag := ""
			if t.ProjectKey != "" && projectKey != "" && t.ProjectKey != projectKey {
				label := t.ProjectName
				if label == "" {
					label = t.ProjectKey
				}
				projTag = fmt.Sprintf(" [project: %s]", label)
			}
			fmt.Fprintf(&b, "- [%s] (%s)%s %s%s | created_at=%s\n",
				t.ID, t.Status, projTag, prefix, t.Title, t.CreatedAt)
		}
		fmt.Fprintf(&b, "Advance your claimed todo(s) as relevant and call complete_todo(id=..., agent_id=%q) once verified.", currentAgent)
		if waitingOwned > 0 {
			b.WriteString(" Prioritize confirming or unblocking [WAIT] items first.")
		}
		b.WriteString("\n")
	}

	if len(unclaimedTodos) > 0 {
		fmt.Fprintf(&b, "New unclaimed todo(s) (%d, shown once to this agent - ignore if unrelated):\n", len(unclaimedTodos))
		for _, t := range unclaimedTodos {
			prefix := ""
			if t.Status == core.StatusWaiting {
				prefix = "[WAIT] "
			}
			fmt.Fprintf(&b, "- [%s] (%s) %s%s | created_by=%s | created_at=%s\n",
				t.ID, t.Status, prefix, t.Title, t.CreatedBy, t.CreatedAt)
		}
		fmt.Fprintf(&b, "Only if an unclaimed item directly matches your current conversation context and user request, self-claim it via claim_todo(id=..., agent_id=%q). Otherwise ignore it completely and stay focused on the user's request.\n", currentAgent)
	}

	fmt.Fprintf(&b, "Tip: When you receive or confirm a new actionable requirement, record it immediately via create_todo(agent_id=%q, owner_agent=%q) (or status=\"waiting\" if awaiting user confirmation) so context compaction never loses track.",
		currentAgent, currentAgent)
	return b.String()
}

type agentHookState struct {
	LastTurnSteps    int              `json:"last_turn_steps"`
	HasTurnSteps     bool             `json:"has_turn_steps"`
	OfferedUnclaimed map[string]int64 `json:"offered_unclaimed,omitempty"`
}

func hasStableAgentID(explicit string, p stdinPayload, getenv func(string) string) bool {
	return firstNonEmpty(
		explicit,
		getenv("TODO_AGENT_ID"),
		p.SessionID,
		p.ConvIDCamel,
		p.ConversationID,
		p.TurnID,
		getenv("CODEX_THREAD_ID"),
	) != ""
}

func shouldSkipAntigravityRepeat(client ClientProfile, event string, p stdinPayload, state agentHookState, hasStatePath bool) bool {
	if client != ClientAntigravity || !strings.EqualFold(event, "PreInvocation") {
		return false
	}

	// Antigravity invocationNum is 0-indexed per user turn (0/omitted on the initial
	// model call, 1+ on follow-up tool loops), whereas initialNumSteps increments
	// after tool steps. Checking invocationNum > 0 unconditionally guarantees at
	// most ONE injection per user turn.
	if p.InvocationNum != nil && *p.InvocationNum > 0 {
		return true
	}

	if hasStatePath && p.InitialNumSteps != nil {
		return state.HasTurnSteps && state.LastTurnSteps == *p.InitialNumSteps
	}

	return false
}

func agentHookStatePath(stateKey, dbPath string) (string, bool) {
	if strings.TrimSpace(stateKey) == "" {
		return "", false
	}
	resolvedDB := strings.TrimSpace(dbPath)
	if resolvedDB == "" {
		var err error
		resolvedDB, err = platform.DefaultDBPath()
		if err != nil {
			return "", false
		}
	}
	sum := sha256.Sum256([]byte(stateKey))
	name := hex.EncodeToString(sum[:8]) + ".json"
	return filepath.Join(filepath.Dir(filepath.Clean(resolvedDB)), "hook-dedup", name), true
}

func loadAgentHookState(path string, ok bool) agentHookState {
	if !ok || path == "" {
		return agentHookState{}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return agentHookState{}
	}
	var st agentHookState
	if err := json.Unmarshal(raw, &st); err != nil {
		return agentHookState{}
	}
	return st
}

func saveAgentHookState(path string, st agentHookState) {
	if path == "" {
		return
	}
	data, err := json.Marshal(st)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(path, data, 0o600)
}

func trimOfferedMap(m map[string]int64, maxEntries int) {
	if len(m) <= maxEntries {
		return
	}
	for k := range m {
		delete(m, k)
		if len(m) <= maxEntries/2 {
			return
		}
	}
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
