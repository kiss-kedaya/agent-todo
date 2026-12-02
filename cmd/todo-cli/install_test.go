package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kedaya/todo/internal/core"
	"github.com/kedaya/todo/internal/installer"
)

func TestCLIInstallAndExecuteGeneratedHooksEndToEnd(t *testing.T) {
	tmp := newCLITestTempDir(t)
	binDir := filepath.Join(tmp, "spaced bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", binDir, err)
	}

	exeSuffix := ""
	if runtime.GOOS == "windows" {
		exeSuffix = ".exe"
	}
	cliBin := filepath.Join(binDir, "todo-cli"+exeSuffix)
	mcpBin := filepath.Join(binDir, "todo-mcp"+exeSuffix)

	buildCmd := exec.Command("go", "build", "-o", cliBin, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build todo-cli: %v\n%s", err, string(out))
	}
	// Create a dummy sibling todo-mcp executable path for installer verification.
	if err := os.WriteFile(mcpBin, []byte("stub"), 0o755); err != nil {
		t.Fatalf("write stub mcpBin: %v", err)
	}

	homeDir := filepath.Join(tmp, "home")
	projDir := filepath.Join(tmp, "my project")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatalf("mkdir home: %v", err)
	}
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}

	installCmd := exec.Command(cliBin,
		"install",
		"--clients", "all",
		"--scope", "both",
		"--project", projDir,
		"--home", homeDir,
		"--cli-bin", cliBin,
		"--mcp-bin", mcpBin,
		"--json",
	)
	installOut, err := installCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("todo-cli install failed: %v\n%s", err, string(installOut))
	}

	var res installer.Result
	if err := json.Unmarshal(installOut, &res); err != nil {
		t.Fatalf("unmarshal install json: %v\n%s", err, string(installOut))
	}
	if res.Action != "install" || len(res.Clients) != 5 {
		t.Fatalf("unexpected install result: %+v", res)
	}

	// Seed a real todo in an isolated DB for projDir.
	dbPath := filepath.Join(tmp, "todos.db")
	createCmd := exec.Command(cliBin,
		"create",
		"--db", dbPath,
		"--project", projDir,
		"--title", "Verify M2 installed hook",
		"--agent", "agent-m2",
		"--json",
	)
	createOut, err := createCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("todo-cli create failed: %v\n%s", err, string(createOut))
	}
	var created core.Todo
	if err := json.Unmarshal(createOut, &created); err != nil {
		t.Fatalf("unmarshal created todo: %v\n%s", err, string(createOut))
	}

	// Extract actual installed command strings from each client's generated config.
	claudeSettings := readJSONMap(t, filepath.Join(homeDir, ".claude", "settings.json"))
	claudeHookCmd := claudeSettings["hooks"].(map[string]any)["UserPromptSubmit"].([]any)[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)["command"].(string)

	codexHooks := readJSONMap(t, filepath.Join(homeDir, ".codex", "hooks.json"))
	codexHookCmd := codexHooks["hooks"].(map[string]any)["UserPromptSubmit"].([]any)[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)["command"].(string)

	geminiSettings := readJSONMap(t, filepath.Join(homeDir, ".gemini", "settings.json"))
	geminiHookCmd := geminiSettings["hooks"].(map[string]any)["BeforeAgent"].([]any)[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)["command"].(string)

	agyHooks := readJSONMap(t, filepath.Join(homeDir, ".gemini", "config", "hooks.json"))
	agyHookCmd := agyHooks["project-todo-reminder"].(map[string]any)["PreInvocation"].([]any)[0].(map[string]any)["command"].(string)

	cursorHooks := readJSONMap(t, filepath.Join(homeDir, ".cursor", "hooks.json"))
	cursorHooksMap := cursorHooks["hooks"].(map[string]any)
	cursorSessionCmd := cursorHooksMap["sessionStart"].([]any)[0].(map[string]any)["command"].(string)
	cursorSubmitCmd := cursorHooksMap["beforeSubmitPrompt"].([]any)[0].(map[string]any)["command"].(string)

	baseEnv := append(os.Environ(), "TODO_DB_PATH="+dbPath)

	type hookCase struct {
		name      string
		cmdStr    string
		stdinJSON string
		check     func(t *testing.T, stdout string)
		quiet     func(t *testing.T, stdout string)
	}

	cases := []hookCase{
		{
			name:      "claude-code",
			cmdStr:    claudeHookCmd,
			stdinJSON: `{"hook_event_name":"UserPromptSubmit","session_id":"s1","cwd":` + mustJSONString(t, projDir) + `}`,
			check: func(t *testing.T, stdout string) {
				m := decodeJSONString(t, stdout)
				hso := m["hookSpecificOutput"].(map[string]any)
				if hso["hookEventName"] != "UserPromptSubmit" || !strings.Contains(hso["additionalContext"].(string), "Verify M2 installed hook") {
					t.Fatalf("unexpected claude-code output: %s", stdout)
				}
			},
			quiet: func(t *testing.T, stdout string) {
				if strings.TrimSpace(stdout) != "" {
					t.Fatalf("expected empty quiet pass for claude-code, got %q", stdout)
				}
			},
		},
		{
			name:      "codex",
			cmdStr:    codexHookCmd,
			stdinJSON: `{"hook_event_name":"UserPromptSubmit","session_id":"s2","turn_id":"t2","cwd":` + mustJSONString(t, projDir) + `}`,
			check: func(t *testing.T, stdout string) {
				m := decodeJSONString(t, stdout)
				if _, hasSys := m["systemMessage"]; hasSys {
					t.Fatalf("codex output must not include systemMessage")
				}
				hso := m["hookSpecificOutput"].(map[string]any)
				if hso["hookEventName"] != "UserPromptSubmit" || !strings.Contains(hso["additionalContext"].(string), "Verify M2 installed hook") {
					t.Fatalf("unexpected codex output: %s", stdout)
				}
			},
			quiet: func(t *testing.T, stdout string) {
				if strings.TrimSpace(stdout) != "" {
					t.Fatalf("expected empty quiet pass for codex, got %q", stdout)
				}
			},
		},
		{
			name:      "gemini-cli",
			cmdStr:    geminiHookCmd,
			stdinJSON: `{"hook_event_name":"BeforeAgent","session_id":"s3","cwd":` + mustJSONString(t, projDir) + `}`,
			check: func(t *testing.T, stdout string) {
				m := decodeJSONString(t, stdout)
				hso := m["hookSpecificOutput"].(map[string]any)
				if hso["hookEventName"] != "BeforeAgent" || !strings.Contains(hso["additionalContext"].(string), "Verify M2 installed hook") {
					t.Fatalf("unexpected gemini-cli output: %s", stdout)
				}
			},
			quiet: func(t *testing.T, stdout string) {
				if strings.TrimSpace(stdout) != "" {
					t.Fatalf("expected empty quiet pass for gemini-cli, got %q", stdout)
				}
			},
		},
		{
			name:      "antigravity",
			cmdStr:    agyHookCmd,
			stdinJSON: `{"conversationId":"c4","workspacePaths":[` + mustJSONString(t, projDir) + `]}`,
			check: func(t *testing.T, stdout string) {
				m := decodeJSONString(t, stdout)
				steps := m["injectSteps"].([]any)
				sysMsg := steps[0].(map[string]any)["systemMessage"].(map[string]any)
				if _, hasMeta := sysMsg["metadata"]; hasMeta {
					t.Fatalf("antigravity systemMessage must not include metadata")
				}
				if !strings.Contains(sysMsg["systemMessage"].(string), "Verify M2 installed hook") {
					t.Fatalf("unexpected antigravity output: %s", stdout)
				}
			},
			quiet: func(t *testing.T, stdout string) {
				if strings.TrimSpace(stdout) != "{}" {
					t.Fatalf("expected {} quiet pass for antigravity, got %q", stdout)
				}
			},
		},
		{
			name:      "cursor-sessionStart",
			cmdStr:    cursorSessionCmd,
			stdinJSON: `{"hook_event_name":"sessionStart","conversation_id":"c5","workspace_roots":[` + mustJSONString(t, projDir) + `]}`,
			check: func(t *testing.T, stdout string) {
				m := decodeJSONString(t, stdout)
				if !strings.Contains(m["additional_context"].(string), "Verify M2 installed hook") {
					t.Fatalf("unexpected cursor sessionStart output: %s", stdout)
				}
			},
			quiet: func(t *testing.T, stdout string) {
				if strings.TrimSpace(stdout) != "" {
					t.Fatalf("expected empty quiet pass for cursor sessionStart, got %q", stdout)
				}
			},
		},
		{
			name:      "cursor-beforeSubmitPrompt",
			cmdStr:    cursorSubmitCmd,
			stdinJSON: `{"hook_event_name":"beforeSubmitPrompt","conversation_id":"c6","workspace_roots":[` + mustJSONString(t, projDir) + `]}`,
			check: func(t *testing.T, stdout string) {
				m := decodeJSONString(t, stdout)
				if m["continue"] != true || !strings.Contains(m["additional_context"].(string), "Verify M2 installed hook") {
					t.Fatalf("unexpected cursor beforeSubmitPrompt output: %s", stdout)
				}
			},
			quiet: func(t *testing.T, stdout string) {
				if strings.TrimSpace(stdout) != `{"continue":true}` {
					t.Fatalf("expected {\"continue\":true} quiet pass for cursor beforeSubmitPrompt, got %q", stdout)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run("active/"+tc.name, func(t *testing.T) {
			stdout, stderr, err := runShellCommand(tc.cmdStr, projDir, baseEnv, []byte(tc.stdinJSON))
			if err != nil {
				t.Fatalf("hook command %q failed: %v\nstderr=%s\nstdout=%s", tc.cmdStr, err, stderr, stdout)
			}
			tc.check(t, stdout)
		})
	}

	// Complete the todo and verify all generated hooks pass quietly.
	completeCmd := exec.Command(cliBin, "complete", "--db", dbPath, "--id", created.ID, "--agent", "agent-m2")
	if out, err := completeCmd.CombinedOutput(); err != nil {
		t.Fatalf("todo-cli complete failed: %v\n%s", err, string(out))
	}

	for _, tc := range cases {
		t.Run("quiet/"+tc.name, func(t *testing.T) {
			stdout, stderr, err := runShellCommand(tc.cmdStr, projDir, baseEnv, []byte(tc.stdinJSON))
			if err != nil {
				t.Fatalf("quiet hook command %q failed: %v\nstderr=%s\nstdout=%s", tc.cmdStr, err, stderr, stdout)
			}
			tc.quiet(t, stdout)
		})
	}

	// Uninstall via CLI and verify clean exit.
	uninstallCmd := exec.Command(cliBin,
		"install",
		"--uninstall",
		"--clients", "all",
		"--scope", "both",
		"--project", projDir,
		"--home", homeDir,
		"--cli-bin", cliBin,
		"--mcp-bin", mcpBin,
		"--json",
	)
	if out, err := uninstallCmd.CombinedOutput(); err != nil {
		t.Fatalf("todo-cli install --uninstall failed: %v\n%s", err, string(out))
	}
	if _, err := os.Stat(filepath.Join(projDir, ".cursor", "rules", "project-todo.mdc")); !os.IsNotExist(err) {
		t.Fatalf("expected project-todo.mdc to be removed on uninstall")
	}
}

func readJSONMap(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return decodeJSONString(t, string(b))
}

func decodeJSONString(t *testing.T, raw string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("unmarshal json %q: %v", raw, err)
	}
	return m
}

func mustJSONString(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("marshal %q: %v", s, err)
	}
	return string(b)
}
