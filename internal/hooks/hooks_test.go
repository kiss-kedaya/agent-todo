package hooks_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kedaya/todo/internal/core"
	"github.com/kedaya/todo/internal/hooks"
	"github.com/kedaya/todo/internal/store"
)

func newHookTestTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() {
		// On Windows parallel -race runs, SQLite -wal/-shm files may briefly
		// linger in DELETE_PENDING right after Close(); drain removal with short
		// backoff before t.TempDir()'s RemoveAll runs.
		for i := 0; i < 25; i++ {
			if err := os.RemoveAll(dir); err == nil {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		_ = os.RemoveAll(dir)
	})
	return dir
}

func buildTodoCLI(t *testing.T) string {
	t.Helper()
	binName := "todo-cli"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(t.TempDir(), binName)
	cmd := exec.Command("go", "build", "-o", binPath, "../../cmd/todo-cli")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build todo-cli: %v\n%s", err, string(out))
	}
	return binPath
}

func TestSubprocessHooksAllClientsQuietAndReminder(t *testing.T) {
	ctx := context.Background()
	binPath := buildTodoCLI(t)
	dbPath := filepath.Join(newHookTestTempDir(t), "todos.db")
	projDir := t.TempDir()

	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	// Seed 1 completed todo first; quiet-pass must still ignore completed todos.
	doneTodo, err := st.CreateTodo(ctx, store.CreateTodoInput{
		ProjectPath: projDir,
		Title:       "Already shipped task",
		AgentID:     "agent-seed",
		OwnerAgent:  "agent-seed",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CompleteTodo(ctx, store.CompleteTodoInput{ID: doneTodo.ID, AgentID: "agent-seed"}); err != nil {
		t.Fatal(err)
	}

	runCLI := func(args []string, stdinStr string, extraEnv ...string) (string, string) {
		cmd := exec.Command(binPath, args...)
		cmd.Env = filteredEnv(cmd.Environ(),
			"TODO_DB_PATH",
			"TODO_AGENT_ID",
			"CURSOR_VERSION",
			"CURSOR_PROJECT_DIR",
			"AGY_PLUGIN_ROOT",
			"ANTIGRAVITY_APP_DATA_DIR",
			"CODEX_HOME",
			"CODEX_THREAD_ID",
			"PLUGIN_DATA",
			"GEMINI_CLI",
			"CLAUDE_PROJECT_DIR",
			"CLAUDE_CONFIG_DIR",
		)
		cmd.Env = append(cmd.Env, "TODO_DB_PATH="+dbPath)
		cmd.Env = append(cmd.Env, extraEnv...)
		cmd.Stdin = strings.NewReader(stdinStr)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("todo-cli %v exited non-zero (%v), stderr=%s", args, err, stderr.String())
		}
		return stdout.String(), stderr.String()
	}

	// Phase 1: 0 incomplete todos -> quiet pass across all 5 clients
	t.Run("quiet_pass_all_clients", func(t *testing.T) {
		for _, client := range []string{"claude-code", "codex", "gemini-cli"} {
			out, _ := runCLI([]string{"hook", "--client", client, "--project", projDir}, "{}")
			if strings.TrimSpace(out) != "" {
				t.Fatalf("%s quiet pass expected empty stdout, got %q", client, out)
			}
		}

		agyOut, _ := runCLI([]string{"hook", "--client", "antigravity", "--project", projDir}, "{}")
		if strings.TrimSpace(agyOut) != "{}" {
			t.Fatalf("antigravity quiet pass expected {}, got %q", agyOut)
		}

		curPromptOut, _ := runCLI([]string{"hook", "--client", "cursor", "--event", "beforeSubmitPrompt", "--project", projDir}, "{}")
		var curMap map[string]any
		if err := json.Unmarshal([]byte(curPromptOut), &curMap); err != nil {
			t.Fatalf("cursor beforeSubmitPrompt quiet pass invalid JSON %q: %v", curPromptOut, err)
		}
		if curMap["continue"] != true || curMap["additional_context"] != nil {
			t.Fatalf("cursor quiet pass unexpected payload: %v", curMap)
		}

		curSessOut, _ := runCLI([]string{"hook", "--client", "cursor", "--event", "sessionStart", "--project", projDir}, "{}")
		if strings.TrimSpace(curSessOut) != "" {
			t.Fatalf("cursor sessionStart quiet pass expected empty stdout, got %q", curSessOut)
		}
	})

	// Seed 2 incomplete todos: 1 unclaimed, 1 owned by another agent
	tOpen, err := st.CreateTodo(ctx, store.CreateTodoInput{
		ProjectPath: projDir,
		Title:       "Wire MCP config",
		AgentID:     "claude:s1",
	})
	if err != nil {
		t.Fatal(err)
	}
	tOther, err := st.CreateTodo(ctx, store.CreateTodoInput{
		ProjectPath: projDir,
		Title:       "Implement desktop frame",
		AgentID:     "codex:s2",
		OwnerAgent:  "codex:s2",
	})
	if err != nil {
		t.Fatal(err)
	}

	assertUnclaimedOffer := func(t *testing.T, text string) {
		t.Helper()
		for _, must := range []string{
			"[Agent Todo]",
			tOpen.ID, "Wire MCP config", "created_by=claude:s1", tOpen.CreatedAt,
			"New unclaimed todo(s)",
			"claim_todo",
			"ignore it completely",
		} {
			if !strings.Contains(text, must) {
				t.Fatalf("unclaimed reminder missing %q\nfull text:\n%s", must, text)
			}
		}
		if strings.Contains(text, tOther.ID) || strings.Contains(text, "Implement desktop frame") {
			t.Fatalf("other agent's todo MUST NOT leak into reminder:\n%s", text)
		}
		if strings.Contains(text, doneTodo.ID) || strings.Contains(text, "Already shipped task") {
			t.Fatalf("completed todo leaked into incomplete reminder:\n%s", text)
		}
	}

	// Phase 2: Precision owner routing & single-offer unclaimed semantics across all 5 clients
	t.Run("incomplete_reminder_all_clients", func(t *testing.T) {
		// Claude Code & Codex (including UTF-8 BOM in stdin):
		// First call for a fresh session sees unclaimed tOpen ONCE, never sees codex:s2's tOther.
		for _, client := range []string{"claude-code", "codex"} {
			bomStdin := "\uFEFF" + `{"cwd":` + mustJSON(projDir) + `,"session_id":"sess-99","hook_event_name":"UserPromptSubmit"}`
			out, _ := runCLI([]string{"hook", "--client", client}, bomStdin)
			var payload struct {
				SystemMessage      any `json:"systemMessage"`
				HookSpecificOutput struct {
					HookEventName     string `json:"hookEventName"`
					AdditionalContext string `json:"additionalContext"`
				} `json:"hookSpecificOutput"`
			}
			if err := json.Unmarshal([]byte(out), &payload); err != nil {
				t.Fatalf("%s invalid JSON %q: %v", client, out, err)
			}
			if payload.SystemMessage != nil {
				t.Fatalf("%s must not emit systemMessage, got %v", client, payload.SystemMessage)
			}
			if payload.HookSpecificOutput.HookEventName != "UserPromptSubmit" {
				t.Fatalf("%s hookEventName = %q, want UserPromptSubmit", client, payload.HookSpecificOutput.HookEventName)
			}
			assertUnclaimedOffer(t, payload.HookSpecificOutput.AdditionalContext)

			// Second prompt from the SAME session without claiming tOpen -> MUST quiet-pass!
			out2, _ := runCLI([]string{"hook", "--client", client}, bomStdin)
			if strings.TrimSpace(out2) != "" {
				t.Fatalf("%s repeat prompt without claiming expected quiet pass, got %q", client, out2)
			}
		}

		// Owner-targeted routing: codex:s2 owns tOther -> codex:s2 DOES get reminded of tOther!
		ownerOut, _ := runCLI([]string{"hook", "--client", "codex", "--agent", "codex:s2", "--project", projDir}, `{"hook_event_name":"UserPromptSubmit"}`)
		if !strings.Contains(ownerOut, tOther.ID) || !strings.Contains(ownerOut, "Your claimed incomplete todo(s)") {
			t.Fatalf("owning agent codex:s2 expected its own claimed todo, got %q", ownerOut)
		}

		// Gemini CLI
		gemOut, _ := runCLI([]string{"hook", "--client", "gemini-cli", "--project", projDir}, `{"session_id":"gem-1","hook_event_name":"BeforeAgent"}`)
		var gemPayload struct {
			HookSpecificOutput struct {
				HookEventName     string `json:"hookEventName"`
				AdditionalContext string `json:"additionalContext"`
			} `json:"hookSpecificOutput"`
		}
		if err := json.Unmarshal([]byte(gemOut), &gemPayload); err != nil {
			t.Fatalf("gemini-cli invalid JSON %q: %v", gemOut, err)
		}
		if gemPayload.HookSpecificOutput.HookEventName != "BeforeAgent" {
			t.Fatalf("gemini hookEventName = %q, want BeforeAgent", gemPayload.HookSpecificOutput.HookEventName)
		}
		assertUnclaimedOffer(t, gemPayload.HookSpecificOutput.AdditionalContext)

		// Antigravity (NO metadata field inside systemMessage!)
		// Turn 1 initial model call (invocationNum=0, initialNumSteps=10) -> offers unclaimed tOpen ONCE
		// and automatically registers antigravity:conv-77 in the agents table.
		agyStdin := `{"conversationId":"conv-77","hookEventName":"PreInvocation","invocationNum":0,"initialNumSteps":10,"workspacePaths":[` + mustJSON(projDir) + `]}`
		agyOut, _ := runCLI([]string{"hook", "--client", "antigravity"}, agyStdin)
		var agyRaw map[string]any
		if err := json.Unmarshal([]byte(agyOut), &agyRaw); err != nil {
			t.Fatalf("antigravity invalid JSON %q: %v", agyOut, err)
		}
		steps, ok := agyRaw["injectSteps"].([]any)
		if !ok || len(steps) != 1 {
			t.Fatalf("antigravity injectSteps invalid: %v", agyRaw)
		}
		stepMap := steps[0].(map[string]any)
		sysMsg := stepMap["systemMessage"].(map[string]any)
		if _, hasMeta := sysMsg["metadata"]; hasMeta {
			t.Fatalf("antigravity systemMessage must NOT contain metadata: %v", sysMsg)
		}
		assertUnclaimedOffer(t, sysMsg["systemMessage"].(string))

		// Hook MUST be strictly read-only on agents table (must NOT passively pollute agents).
		if _, found, err := st.GetAgent(ctx, "antigravity:conv-77"); err != nil || found {
			t.Fatalf("passive hook should NOT insert agent row before claiming/creating todo, found=%v err=%v", found, err)
		}

		// Attach a user remark explicitly; hook should pick it up once conv-77 claims a todo.
		if _, err := st.SetAgentRemark(ctx, "antigravity:conv-77", "Hook-Worker"); err != nil {
			t.Fatalf("SetAgentRemark: %v", err)
		}

		// Turn 1 follow-up tool calls (even if initialNumSteps increments mid-turn, invocationNum > 0 MUST quiet-pass {}).
		for idx, inv := range []string{"1", "2"} {
			stepsStr := "10"
			if idx == 1 {
				stepsStr = "12"
			}
			agyRepeatStdin := `{"conversationId":"conv-77","hookEventName":"PreInvocation","invocationNum":` + inv + `,"initialNumSteps":` + stepsStr + `,"workspacePaths":[` + mustJSON(projDir) + `]}`
			agyRepeatOut, _ := runCLI([]string{"hook", "--client", "antigravity"}, agyRepeatStdin)
			if strings.TrimSpace(agyRepeatOut) != "{}" {
				t.Fatalf("antigravity same-turn invocationNum=%s initialNumSteps=%s expected quiet {}, got %q", inv, stepsStr, agyRepeatOut)
			}
		}

		// Empty workspace (internal/background Antigravity task with no workspacePaths or cwd) -> MUST quiet-pass {}.
		agyNoWsStdin := `{"conversationId":"conv-bg-empty","hookEventName":"PreInvocation","invocationNum":0}`
		agyNoWsOut, _ := runCLI([]string{"hook", "--client", "antigravity"}, agyNoWsStdin)
		if strings.TrimSpace(agyNoWsOut) != "{}" {
			t.Fatalf("antigravity empty workspace expected quiet {}, got %q", agyNoWsOut)
		}

		// Turn 2 BEFORE claiming tOpen (initialNumSteps=14) -> tOpen was already offered once and ignored,
		// and conv-77 owns nothing -> MUST quiet-pass {} (no context spam!).
		agyTurn2Unclaimed := `{"conversationId":"conv-77","hookEventName":"PreInvocation","initialNumSteps":14,"workspacePaths":[` + mustJSON(projDir) + `]}`
		agyTurn2UnclaimedOut, _ := runCLI([]string{"hook", "--client", "antigravity"}, agyTurn2Unclaimed)
		if strings.TrimSpace(agyTurn2UnclaimedOut) != "{}" {
			t.Fatalf("antigravity turn 2 without claiming expected quiet {}, got %q", agyTurn2UnclaimedOut)
		}

		// Now conv-77 claims tOpen! On Turn 3 (initialNumSteps=18), conv-77 MUST be reminded of its own
		// claimed todo (including its remark), and ONLY ONCE for turn 3.
		if _, err := st.ClaimTodo(ctx, store.ClaimTodoInput{ID: tOpen.ID, AgentID: "antigravity:conv-77"}); err != nil {
			t.Fatalf("ClaimTodo: %v", err)
		}
		agyTurn3Stdin := `{"conversationId":"conv-77","hookEventName":"PreInvocation","invocationNum":0,"initialNumSteps":18,"workspacePaths":[` + mustJSON(projDir) + `]}`
		agyTurn3Out, _ := runCLI([]string{"hook", "--client", "antigravity"}, agyTurn3Stdin)
		if !strings.Contains(agyTurn3Out, tOpen.ID) || !strings.Contains(agyTurn3Out, "Your claimed incomplete todo(s)") || !strings.Contains(agyTurn3Out, "remark: Hook-Worker") {
			t.Fatalf("antigravity turn 3 after claim expected claimed reminder + remark, got %q", agyTurn3Out)
		}
		// Follow-up tool call inside Turn 3 -> MUST quiet-pass {}.
		agyTurn3Repeat := `{"conversationId":"conv-77","hookEventName":"PreInvocation","invocationNum":1,"initialNumSteps":18,"workspacePaths":[` + mustJSON(projDir) + `]}`
		agyTurn3RepeatOut, _ := runCLI([]string{"hook", "--client", "antigravity"}, agyTurn3Repeat)
		if strings.TrimSpace(agyTurn3RepeatOut) != "{}" {
			t.Fatalf("antigravity turn 3 repeat expected quiet {}, got %q", agyTurn3RepeatOut)
		}

		// Another unrelated Antigravity session (conv-88) owns nothing and 0 unclaimed todos remain -> quiet {}.
		agyOtherConv := `{"conversationId":"conv-88","hookEventName":"PreInvocation","initialNumSteps":2,"workspacePaths":[` + mustJSON(projDir) + `]}`
		agyOtherOut, _ := runCLI([]string{"hook", "--client", "antigravity"}, agyOtherConv)
		if strings.TrimSpace(agyOtherOut) != "{}" {
			t.Fatalf("unrelated antigravity session expected quiet {}, got %q", agyOtherOut)
		}

		// Fallback when initialNumSteps is omitted: invocationNum=1 must quiet-pass {}.
		agyNoStepsRepeat := `{"conversationId":"conv-77","hookEventName":"PreInvocation","invocationNum":1,"workspacePaths":[` + mustJSON(projDir) + `]}`
		agyNoStepsOut, _ := runCLI([]string{"hook", "--client", "antigravity"}, agyNoStepsRepeat)
		if strings.TrimSpace(agyNoStepsOut) != "{}" {
			t.Fatalf("antigravity fallback invocationNum=1 expected quiet {}, got %q", agyNoStepsOut)
		}

		// Antigravity SessionStart (camelCase hookEventName) still injects claimed todos even if invocationNum > 0.
		agySessionStdin := `{"conversationId":"conv-77","hookEventName":"SessionStart","invocationNum":2,"initialNumSteps":18,"workspacePaths":[` + mustJSON(projDir) + `]}`
		agySessionOut, _ := runCLI([]string{"hook", "--client", "antigravity"}, agySessionStdin)
		if !strings.Contains(agySessionOut, `"injectSteps"`) || !strings.Contains(agySessionOut, tOpen.ID) {
			t.Fatalf("antigravity SessionStart expected injectSteps with claimed todo, got %q", agySessionOut)
		}

		// Re-seed an unclaimed todo so Cursor & auto-detect tests observe a fresh unclaimed offer.
		tOpen2, err := st.CreateTodo(ctx, store.CreateTodoInput{
			ProjectPath: projDir,
			Title:       "Wire MCP config",
			AgentID:     "claude:s1",
		})
		if err != nil {
			t.Fatal(err)
		}
		tOpen = tOpen2

		// Cursor beforeSubmitPrompt
		curStdin := `{"hook_event_name":"beforeSubmitPrompt","conversation_id":"cur-5","workspace_roots":[` + mustJSON(projDir) + `]}`
		curOut, _ := runCLI([]string{"hook", "--client", "cursor", "--event", "beforeSubmitPrompt"}, curStdin)
		var curPayload map[string]any
		if err := json.Unmarshal([]byte(curOut), &curPayload); err != nil {
			t.Fatalf("cursor invalid JSON %q: %v", curOut, err)
		}
		if curPayload["continue"] != true {
			t.Fatalf("cursor beforeSubmitPrompt continue = %v, want true", curPayload["continue"])
		}
		assertUnclaimedOffer(t, curPayload["additional_context"].(string))

		// Cursor sessionStart
		curSessOut, _ := runCLI([]string{"hook", "--client", "cursor", "--event", "sessionStart", "--project", projDir}, `{}`)
		var curSessPayload map[string]any
		if err := json.Unmarshal([]byte(curSessOut), &curSessPayload); err != nil {
			t.Fatalf("cursor sessionStart invalid JSON %q: %v", curSessOut, err)
		}
		if _, hasContinue := curSessPayload["continue"]; hasContinue {
			t.Fatalf("cursor sessionStart should not require continue key, got %v", curSessPayload)
		}
		assertUnclaimedOffer(t, curSessPayload["additional_context"].(string))
	})

	// Phase 3: Auto-detection test via env vars & stdin shapes
	t.Run("auto_detect_clients", func(t *testing.T) {
		outCursor, _ := runCLI([]string{"hook", "--client", "auto", "--project", projDir}, "{}", "CURSOR_VERSION=3.20.17")
		if !strings.Contains(outCursor, `"additional_context"`) || !strings.Contains(outCursor, `"continue":true`) {
			t.Fatalf("auto-detect cursor failed: %s", outCursor)
		}

		outAgy, _ := runCLI([]string{"hook", "--client", "auto", "--project", projDir}, "{}", "AGY_PLUGIN_ROOT=C:/plugins/todo")
		if !strings.Contains(outAgy, `"injectSteps"`) {
			t.Fatalf("auto-detect antigravity failed: %s", outAgy)
		}

		outCodex, _ := runCLI([]string{"hook", "--client", "auto", "--project", projDir}, "{}", "CODEX_HOME=C:/codex")
		if !strings.Contains(outCodex, `"UserPromptSubmit"`) {
			t.Fatalf("auto-detect codex failed: %s", outCodex)
		}

		outGem, _ := runCLI([]string{"hook", "--client", "auto", "--project", projDir}, "{}", "GEMINI_CLI=1")
		if !strings.Contains(outGem, `"BeforeAgent"`) {
			t.Fatalf("auto-detect gemini-cli failed: %s", outGem)
		}

		outClaude, _ := runCLI([]string{"hook", "--client", "auto"}, "{}", "CLAUDE_PROJECT_DIR="+projDir)
		if !strings.Contains(outClaude, `"UserPromptSubmit"`) || !strings.Contains(outClaude, "claude-code-") {
			t.Fatalf("auto-detect claude-code failed: %s", outClaude)
		}
	})
}

func TestHookNonHangingStdinTimeoutGuard(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(newHookTestTempDir(t), "todos.db")
	projDir := t.TempDir()

	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateTodo(ctx, store.CreateTodoInput{
		ProjectPath: projDir,
		Title:       "Non-hanging stdin test",
		AgentID:     "tester",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close seed store: %v", err)
	}

	// Create an io.Pipe where we write JSON with BOM and intentionally do NOT close
	// the writer (simulating Windows PowerShell wrapper holding stdin open).
	pr, pw := io.Pipe()
	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		_, _ = pw.Write([]byte("\uFEFF" + `{"cwd":` + mustJSON(projDir) + `,"session_id":"hang-guard"}`))
	}()

	var stdout, stderr bytes.Buffer
	start := time.Now()
	hooks.Run(ctx, hooks.Options{
		Client:       "claude-code",
		DBPath:       dbPath,
		Stdin:        pr,
		Stdout:       &stdout,
		Stderr:       &stderr,
		StdinTimeout: 120 * time.Millisecond,
		Getenv:       func(string) string { return "" },
	})
	elapsed := time.Since(start)
	_ = pw.Close()
	_ = pr.Close()
	<-writeDone

	if elapsed > 2*time.Second {
		t.Fatalf("hook hung for %v despite timeout guard", elapsed)
	}
	if !strings.Contains(stdout.String(), "Non-hanging stdin test") || !strings.Contains(stdout.String(), "claude-code:hang-guard") {
		t.Fatalf("expected buffered stdin payload & reminder, got: %s", stdout.String())
	}
}

func mustJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func filteredEnv(base []string, drop ...string) []string {
	dropSet := make(map[string]bool, len(drop))
	for _, k := range drop {
		dropSet[strings.ToUpper(k)] = true
	}
	out := make([]string, 0, len(base))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if ok && dropSet[strings.ToUpper(k)] {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func TestFormatReminderAnnotatesWaitingItems(t *testing.T) {
	todos := []core.Todo{
		{
			ID:        "td_open_1",
			Title:     "Regular task",
			Status:    core.StatusOpen,
			CreatedBy: "claude:1",
			CreatedAt: "2026-12-02T10:00:00.000000Z",
		},
		{
			ID:         "td_wait_mine",
			Title:      "Confirm deployment window",
			Status:     core.StatusWaiting,
			CreatedBy:  "claude:1",
			OwnerAgent: "claude:1",
			CreatedAt:  "2026-12-02T10:05:00.000000Z",
		},
		{
			ID:         "td_other_1",
			Title:      "Other agent private work",
			Status:     core.StatusInProgress,
			CreatedBy:  "codex:2",
			OwnerAgent: "codex:2",
			CreatedAt:  "2026-12-02T10:06:00.000000Z",
		},
	}

	out := hooks.FormatReminder("/work/demo", "demo", "claude:1", todos)
	for _, want := range []string{
		"[Agent Todo]",
		"waiting=1",
		"[td_wait_mine] (waiting) [WAIT] Confirm deployment window | created_at=2026-12-02T10:05:00.000000Z",
		"[td_open_1] (open) Regular task | created_by=claude:1 | created_at=2026-12-02T10:00:00.000000Z",
		"current conversation context and user request",
		"self-claim it via claim_todo",
		"ignore it completely",
		"create_todo",
		"[WAIT]",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("FormatReminder missing %q\nfull output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "td_other_1") || strings.Contains(out, "Other agent private work") {
		t.Fatalf("FormatReminder MUST exclude todos owned by other agents:\n%s", out)
	}
}

func TestHookCrossProjectClaimedReminderWithoutUnclaimedLeak(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(newHookTestTempDir(t), "todos.db")
	projA := filepath.Join(t.TempDir(), "alpha-repo")
	projB := filepath.Join(t.TempDir(), "beta-repo")
	if err := os.MkdirAll(projA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(projB, 0o755); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	mineInA, err := st.CreateTodo(ctx, store.CreateTodoInput{
		ProjectPath: projA,
		Title:       "Cross-project claimed task",
		AgentID:     "antigravity:conv-cross",
		OwnerAgent:  "antigravity:conv-cross",
		Status:      core.StatusInProgress,
	})
	if err != nil {
		t.Fatal(err)
	}
	unclaimedInA, err := st.CreateTodo(ctx, store.CreateTodoInput{
		ProjectPath: projA,
		Title:       "Unclaimed task in alpha",
		AgentID:     "desktop:user",
	})
	if err != nil {
		t.Fatal(err)
	}
	otherInA, err := st.CreateTodo(ctx, store.CreateTodoInput{
		ProjectPath: projA,
		Title:       "Other agent task in alpha",
		AgentID:     "codex:other",
		OwnerAgent:  "codex:other",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	// Agent antigravity:conv-cross works inside projB (which has 0 todos of its own),
	// yet still receives its own claimed todo from projA annotated with [project: alpha-repo].
	var stdout, stderr bytes.Buffer
	stdinA := `{"conversationId":"conv-cross","hookEventName":"PreInvocation","invocationNum":0,"initialNumSteps":1,"workspacePaths":[` + mustJSON(projB) + `]}`
	hooks.Run(ctx, hooks.Options{
		Client: "antigravity",
		DBPath: dbPath,
		Stdin:  strings.NewReader(stdinA),
		Stdout: &stdout,
		Stderr: &stderr,
		Getenv: func(string) string { return "" },
	})
	out := stdout.String()
	for _, want := range []string{
		`"injectSteps"`,
		"Your claimed incomplete todo(s)",
		mineInA.ID,
		"Cross-project claimed task",
		"[project: alpha-repo]",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("cross-project claimed reminder missing %q\nfull output:\n%s", want, out)
		}
	}
	for _, forbid := range []string{
		unclaimedInA.ID, "Unclaimed task in alpha",
		otherInA.ID, "Other agent task in alpha",
	} {
		if strings.Contains(out, forbid) {
			t.Fatalf("other-project unclaimed or other-agent todo leaked (%q):\n%s", forbid, out)
		}
	}

	// Unrelated agent inside projB owns nothing and projB has 0 unclaimed todos -> MUST quiet-pass {}.
	stdout.Reset()
	stdinOther := `{"conversationId":"conv-unrelated","hookEventName":"PreInvocation","invocationNum":0,"initialNumSteps":1,"workspacePaths":[` + mustJSON(projB) + `]}`
	hooks.Run(ctx, hooks.Options{
		Client: "antigravity",
		DBPath: dbPath,
		Stdin:  strings.NewReader(stdinOther),
		Stdout: &stdout,
		Stderr: &stderr,
		Getenv: func(string) string { return "" },
	})
	if strings.TrimSpace(stdout.String()) != "{}" {
		t.Fatalf("unrelated agent in empty projB expected quiet {}, got %q", stdout.String())
	}
}
