package installer_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/kedaya/todo/internal/installer"
)

func TestParseClientsAndScope(t *testing.T) {
	all, err := installer.ParseClients("all")
	if err != nil {
		t.Fatalf("ParseClients(all): %v", err)
	}
	if len(all) != 5 {
		t.Fatalf("expected 5 clients, got %d: %v", len(all), all)
	}

	sub, err := installer.ParseClients("cursor, codex, cursor")
	if err != nil {
		t.Fatalf("ParseClients(cursor, codex, cursor): %v", err)
	}
	if len(sub) != 2 || sub[0] != installer.ClientCursor || sub[1] != installer.ClientCodex {
		t.Fatalf("unexpected deduped clients: %v", sub)
	}

	if _, err := installer.ParseClients("unknown-client"); err == nil {
		t.Fatalf("expected error for unknown client")
	}

	sc, err := installer.ParseScope("BOTH")
	if err != nil || sc != installer.ScopeBoth {
		t.Fatalf("ParseScope(BOTH) = (%q, %v)", sc, err)
	}
	if _, err := installer.ParseScope("invalid"); err == nil {
		t.Fatalf("expected error for invalid scope")
	}
}

func TestEmbeddedAssetsMatchRepoTemplates(t *testing.T) {
	normalizeLF := func(b []byte) []byte {
		return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	}

	skillPath := filepath.Join("..", "..", "skills", "project-todo", "SKILL.md")
	diskSkill, err := os.ReadFile(skillPath)
	if err != nil {
		t.Fatalf("read %s: %v", skillPath, err)
	}
	normDiskSkill := normalizeLF(diskSkill)
	normEmbeddedSkill := normalizeLF(installer.DefaultSkillContent())
	if !bytes.Equal(normDiskSkill, normEmbeddedSkill) {
		t.Fatalf("embedded SKILL.md differs from %s", skillPath)
	}
	if !strings.HasPrefix(string(normDiskSkill), "---\nname: project-todo\n") {
		t.Fatalf("SKILL.md missing expected YAML frontmatter")
	}

	mdcPath := filepath.Join("..", "..", "configs", "cursor.project-todo.mdc")
	diskMDC, err := os.ReadFile(mdcPath)
	if err != nil {
		t.Fatalf("read %s: %v", mdcPath, err)
	}
	if !bytes.Equal(normalizeLF(diskMDC), normalizeLF(installer.DefaultCursorRuleContent())) {
		t.Fatalf("embedded project-todo.mdc differs from %s", mdcPath)
	}
	if !strings.Contains(string(diskMDC), "alwaysApply: true") {
		t.Fatalf("cursor .mdc missing alwaysApply: true")
	}

	// Validate all JSON/TOML reference templates in configs/.
	jsonTemplates := []string{
		"claude-code.mcp.json",
		"claude-code.settings.json",
		"codex.hooks.json",
		"gemini-cli.settings.json",
		"antigravity.mcp_config.json",
		"antigravity.hooks.json",
		"cursor.mcp.json",
		"cursor.hooks.json",
	}
	for _, name := range jsonTemplates {
		p := filepath.Join("..", "..", "configs", name)
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("invalid JSON in %s: %v", p, err)
		}
	}

	tomlPath := filepath.Join("..", "..", "configs", "codex.config.toml")
	rawTOML, err := os.ReadFile(tomlPath)
	if err != nil {
		t.Fatalf("read %s: %v", tomlPath, err)
	}
	var tdoc map[string]any
	if err := toml.Unmarshal(rawTOML, &tdoc); err != nil {
		t.Fatalf("invalid TOML in %s: %v", tomlPath, err)
	}
}

func TestInstallPreserveIdempotencyDryRunAndUninstallAllClients(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	projectDir := filepath.Join(tmp, "repo")
	claudeHome := filepath.Join(homeDir, ".claude")
	claudeJSON := filepath.Join(homeDir, ".claude.json")
	codexHome := filepath.Join(homeDir, ".codex")
	geminiHome := filepath.Join(homeDir, ".gemini")
	agyConfigDir := filepath.Join(geminiHome, "config")
	cursorHome := filepath.Join(homeDir, ".cursor")
	agentsHome := filepath.Join(homeDir, ".agents")

	for _, d := range []string{claudeHome, codexHome, geminiHome, agyConfigDir, cursorHome, agentsHome, projectDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	cliBin := filepath.Join(tmp, "My Tools", "todo-cli.exe")
	mcpBin := filepath.Join(tmp, "My Tools", "todo-mcp.exe")

	// Pre-seed existing files with BOM, unrelated MCP servers, unrelated hooks, and Codex comments/sections.
	bom := []byte{0xEF, 0xBB, 0xBF}

	origClaudeJSON := append(append([]byte(nil), bom...), []byte(`{
  "numStartups": 42,
  "userID": "user-keep",
  "projects": {
    "/work/other": { "allowedTools": ["Read"] }
  },
  "mcpServers": {
    "context7": { "type": "stdio", "command": "npx", "args": ["-y", "@upstash/context7-mcp"] }
  }
}`)...)
	mustWriteFile(t, claudeJSON, origClaudeJSON)

	origClaudeSettings := []byte(`{
  "theme": "dark",
  "hooks": {
    "UserPromptSubmit": [
      {
        "matcher": ".*",
        "hooks": [{ "type": "command", "command": "node /other/hook.js", "timeout": 5 }]
      }
    ],
    "Stop": [
      {
        "matcher": "",
        "hooks": [{ "type": "command", "command": "echo done", "timeout": 3 }]
      }
    ]
  }
}`)
	mustWriteFile(t, filepath.Join(claudeHome, "settings.json"), origClaudeSettings)

	origCodexTOML := append(append([]byte(nil), bom...), []byte(`# Top-level Codex comment
model = "gpt-5"

[features]
hooks = true

[model_providers.custom]
name = "Custom Provider"
base_url = "https://example.invalid/v1"

[mcp_servers.other]
command = "other-mcp"
args = ["--flag"]
enabled = true

[mcp_servers.project-todo]
command = "/stale/todo-mcp"
args = ["--old"]
enabled = false

[mcp_servers.project-todo.env]
KEEP_THIS_VAR = "preserve-me"

# Trust state must survive intact
[hooks.state."user:UserPromptSubmit:0:0"]
trusted_hash = "abc123"
enabled = true

[projects.'C:\work\app']
trust_level = "trusted"

[plugins."ponytail@local"]
enabled = true
`)...)
	codexTOMLPath := filepath.Join(codexHome, "config.toml")
	mustWriteFile(t, codexTOMLPath, origCodexTOML)

	mustWriteFile(t, filepath.Join(codexHome, "hooks.json"), []byte(`{
  "hooks": {
    "UserPromptSubmit": [
      { "matcher": "", "hooks": [{ "type": "command", "command": "codex-other-hook", "timeout": 5 }] }
    ]
  }
}`))

	mustWriteFile(t, filepath.Join(geminiHome, "settings.json"), append(append([]byte(nil), bom...), []byte(`{
  "selectedAuthType": "oauth-personal",
  "mcpServers": {
    "github": { "command": "gh-mcp", "args": [] }
  },
  "hooks": {
    "BeforeAgent": [
      {
        "matcher": ".*",
        "hooks": [{ "name": "other-agent-hook", "type": "command", "command": "echo hi", "timeout": 1000 }]
      }
    ],
    "AfterAgent": [
      { "matcher": ".*", "hooks": [{ "name": "after-hook", "type": "command", "command": "echo bye", "timeout": 1000 }] }
    ]
  }
}`)...))

	mustWriteFile(t, filepath.Join(agyConfigDir, "mcp_config.json"), []byte(`{
  "mcpServers": {
    "agy-fast": { "command": "node", "args": ["fast.mjs"], "disabled": false }
  }
}`))

	mustWriteFile(t, filepath.Join(agyConfigDir, "hooks.json"), []byte(`{
  "agy-fast": {
    "enabled": true,
    "SessionStart": [{ "type": "command", "command": "node session.mjs", "timeout": 5 }]
  }
}`))

	mustWriteFile(t, filepath.Join(cursorHome, "mcp.json"), []byte(`{
  "mcpServers": {
    "linear": { "command": "linear-mcp", "args": [] }
  }
}`))

	mustWriteFile(t, filepath.Join(cursorHome, "hooks.json"), []byte(`{
  "version": 2,
  "hooks": {
    "beforeSubmitPrompt": [{ "command": "cursor-other-before", "timeout": 5 }],
    "afterFileEdit": [{ "command": "cursor-format", "timeout": 5 }]
  }
}`))

	opts := installer.Options{
		Clients:      installer.AllClients,
		Scope:        installer.ScopeBoth,
		ProjectDir:   projectDir,
		MCPBin:       mcpBin,
		CLIBin:       cliBin,
		HomeDir:      homeDir,
		ClaudeHome:   claudeHome,
		ClaudeJSON:   claudeJSON,
		CodexHome:    codexHome,
		GeminiHome:   geminiHome,
		AgyConfigDir: agyConfigDir,
		CursorHome:   cursorHome,
		AgentsHome:   agentsHome,
	}

	// 1. Dry-run first: must NOT modify any existing files or create project files.
	dryOpts := opts
	dryOpts.DryRun = true
	dryRes, err := installer.Run(dryOpts)
	if err != nil {
		t.Fatalf("dry-run Run: %v", err)
	}
	if !dryRes.DryRun || len(dryRes.Changes) == 0 {
		t.Fatalf("expected non-empty dry-run changes, got %+v", dryRes)
	}
	if got := mustReadFile(t, claudeJSON); !bytes.Equal(got, origClaudeJSON) {
		t.Fatalf("dry-run modified %s", claudeJSON)
	}
	if _, err := os.Stat(filepath.Join(projectDir, ".mcp.json")); !os.IsNotExist(err) {
		t.Fatalf("dry-run created project .mcp.json")
	}

	// 2. Real install (both scopes, all 5 clients).
	res, err := installer.Run(opts)
	if err != nil {
		t.Fatalf("install Run: %v", err)
	}
	if len(res.Notes) == 0 {
		t.Fatalf("expected Codex /hooks note in result")
	}

	// Verify backup creation for pre-existing modified files.
	var foundClaudeBackup, foundCodexBackup bool
	for _, ch := range res.Changes {
		if ch.Path == claudeJSON && ch.BackupPath != "" {
			foundClaudeBackup = true
			if !bytes.Equal(mustReadFile(t, ch.BackupPath), origClaudeJSON) {
				t.Fatalf("claude.json backup mismatch")
			}
		}
		if ch.Path == codexTOMLPath && ch.BackupPath != "" {
			foundCodexBackup = true
			if !bytes.Equal(mustReadFile(t, ch.BackupPath), origCodexTOML) {
				t.Fatalf("config.toml backup mismatch")
			}
		}
	}
	if !foundClaudeBackup || !foundCodexBackup {
		t.Fatalf("expected backups for claude.json (%v) and config.toml (%v)", foundClaudeBackup, foundCodexBackup)
	}

	// Verify Claude Code schemas & preservation.
	cj := mustReadJSON(t, claudeJSON)
	if cj["userID"] != "user-keep" {
		t.Fatalf("claude.json lost userID: %v", cj)
	}
	cjServers := cj["mcpServers"].(map[string]any)
	if _, ok := cjServers["context7"]; !ok {
		t.Fatalf("claude.json lost context7 server")
	}
	cjTodo := cjServers["project-todo"].(map[string]any)
	if cjTodo["type"] != "stdio" || cjTodo["command"] != mcpBin {
		t.Fatalf("unexpected claude project-todo MCP: %v", cjTodo)
	}

	cs := mustReadJSON(t, filepath.Join(claudeHome, "settings.json"))
	if cs["theme"] != "dark" {
		t.Fatalf("claude settings lost theme")
	}
	csHooks := cs["hooks"].(map[string]any)
	if len(csHooks["Stop"].([]any)) != 1 {
		t.Fatalf("claude settings lost Stop hook")
	}
	if len(csHooks["UserPromptSubmit"].([]any)) != 2 {
		t.Fatalf("expected 2 UserPromptSubmit entries (other + ours), got %v", csHooks["UserPromptSubmit"])
	}

	// Verify Codex TOML comment & section preservation + valid TOML.
	codexRaw := string(mustReadFile(t, codexTOMLPath))
	for _, mustKeep := range []string{
		"# Top-level Codex comment",
		"# Trust state must survive intact",
		"[features]",
		"[model_providers.custom]",
		"[mcp_servers.other]",
		"[mcp_servers.project-todo.env]",
		`KEEP_THIS_VAR = "preserve-me"`,
		`[hooks.state."user:UserPromptSubmit:0:0"]`,
		`[projects.'C:\work\app']`,
		`[plugins."ponytail@local"]`,
	} {
		if !strings.Contains(codexRaw, mustKeep) {
			t.Fatalf("Codex config.toml missing %q:\n%s", mustKeep, codexRaw)
		}
	}
	if strings.Contains(codexRaw, "/stale/todo-mcp") {
		t.Fatalf("Codex config.toml still contains stale command")
	}
	var codexParsed map[string]any
	if err := toml.Unmarshal([]byte(codexRaw), &codexParsed); err != nil {
		t.Fatalf("merged Codex TOML invalid: %v", err)
	}
	codexTodo := codexParsed["mcp_servers"].(map[string]any)["project-todo"].(map[string]any)
	if codexTodo["command"] != mcpBin || codexTodo["enabled"] != true {
		t.Fatalf("unexpected codex [mcp_servers.project-todo]: %v", codexTodo)
	}

	// Verify Gemini CLI strict schema (ONLY command + args, timeout in ms).
	gs := mustReadJSON(t, filepath.Join(geminiHome, "settings.json"))
	if gs["selectedAuthType"] != "oauth-personal" {
		t.Fatalf("gemini settings lost selectedAuthType")
	}
	gsTodo := gs["mcpServers"].(map[string]any)["project-todo"].(map[string]any)
	if len(gsTodo) != 2 || gsTodo["command"] != mcpBin {
		t.Fatalf("gemini mcpServers.project-todo must have ONLY command & args, got %v", gsTodo)
	}
	if _, hasDisabled := gsTodo["disabled"]; hasDisabled {
		t.Fatalf("gemini mcpServers.project-todo must NOT have disabled")
	}
	if _, hasType := gsTodo["type"]; hasType {
		t.Fatalf("gemini mcpServers.project-todo must NOT have type")
	}
	gsBefore := gs["hooks"].(map[string]any)["BeforeAgent"].([]any)
	if len(gsBefore) != 2 {
		t.Fatalf("expected 2 BeforeAgent entries, got %d", len(gsBefore))
	}
	ourGeminiHook := gsBefore[1].(map[string]any)["hooks"].([]any)[0].(map[string]any)
	if ourGeminiHook["name"] != "project-todo-reminder" || ourGeminiHook["timeout"] != json.Number("5000") {
		t.Fatalf("unexpected gemini hook entry: %v", ourGeminiHook)
	}

	// Verify Antigravity distinct paths + flat PreInvocation array.
	amcp := mustReadJSON(t, filepath.Join(agyConfigDir, "mcp_config.json"))
	amcpServers := amcp["mcpServers"].(map[string]any)
	if _, ok := amcpServers["agy-fast"]; !ok {
		t.Fatalf("antigravity mcp_config lost agy-fast")
	}
	if amcpServers["project-todo"].(map[string]any)["disabled"] != false {
		t.Fatalf("antigravity project-todo expected disabled=false")
	}
	ahooks := mustReadJSON(t, filepath.Join(agyConfigDir, "hooks.json"))
	if _, ok := ahooks["agy-fast"]; !ok {
		t.Fatalf("antigravity hooks lost agy-fast")
	}
	ourAgy := ahooks["project-todo-reminder"].(map[string]any)
	preInv := ourAgy["PreInvocation"].([]any)
	if len(preInv) != 1 {
		t.Fatalf("expected 1 flat PreInvocation entry, got %v", preInv)
	}
	firstPre := preInv[0].(map[string]any)
	if _, nested := firstPre["hooks"]; nested {
		t.Fatalf("antigravity PreInvocation must be flat, not nested hooks[]")
	}
	if !strings.Contains(firstPre["command"].(string), "--client antigravity") {
		t.Fatalf("antigravity command missing --client antigravity: %v", firstPre["command"])
	}

	// Verify Cursor user & project configs + .mdc rule.
	chooks := mustReadJSON(t, filepath.Join(cursorHome, "hooks.json"))
	if chooks["version"] != json.Number("2") {
		t.Fatalf("cursor hooks.json did not preserve version=2: %v", chooks["version"])
	}
	cHooksMap := chooks["hooks"].(map[string]any)
	if len(cHooksMap["afterFileEdit"].([]any)) != 1 || len(cHooksMap["beforeSubmitPrompt"].([]any)) != 2 {
		t.Fatalf("unexpected cursor hooks map: %v", cHooksMap)
	}

	projCursorHooks := mustReadJSON(t, filepath.Join(projectDir, ".cursor", "hooks.json"))
	if projCursorHooks["version"] != json.Number("1") {
		t.Fatalf("expected default version=1 in project cursor hooks.json, got %v", projCursorHooks["version"])
	}
	mdcBytes := mustReadFile(t, filepath.Join(projectDir, ".cursor", "rules", "project-todo.mdc"))
	if !strings.Contains(string(mdcBytes), "alwaysApply: true") {
		t.Fatalf("project cursor rule missing alwaysApply: true")
	}

	// Verify Skills deployed to all expected locations.
	expectedSkills := []string{
		filepath.Join(claudeHome, "skills", "project-todo", "SKILL.md"),
		filepath.Join(codexHome, "skills", "project-todo", "SKILL.md"),
		filepath.Join(geminiHome, "skills", "project-todo", "SKILL.md"),
		filepath.Join(geminiHome, "antigravity", "skills", "project-todo", "SKILL.md"),
		filepath.Join(cursorHome, "skills", "project-todo", "SKILL.md"),
		filepath.Join(agentsHome, "skills", "project-todo", "SKILL.md"),
		filepath.Join(projectDir, ".claude", "skills", "project-todo", "SKILL.md"),
		filepath.Join(projectDir, ".codex", "skills", "project-todo", "SKILL.md"),
		filepath.Join(projectDir, ".gemini", "skills", "project-todo", "SKILL.md"),
		filepath.Join(projectDir, ".cursor", "skills", "project-todo", "SKILL.md"),
		filepath.Join(projectDir, ".agents", "skills", "project-todo", "SKILL.md"),
	}
	for _, sp := range expectedSkills {
		if _, err := os.Stat(sp); err != nil {
			t.Fatalf("missing installed skill %s: %v", sp, err)
		}
	}

	// 3. Idempotency check: re-run install, expect 100% unchanged and 0 backups.
	res2, err := installer.Run(opts)
	if err != nil {
		t.Fatalf("idempotent re-run: %v", err)
	}
	for _, ch := range res2.Changes {
		if ch.Action != installer.ActionUnchanged {
			t.Fatalf("expected ActionUnchanged on re-run, got %s for %s (%s)", ch.Action, ch.Path, ch.Client)
		}
		if ch.BackupPath != "" {
			t.Fatalf("unexpected backup on unchanged re-run: %s", ch.BackupPath)
		}
	}

	// 4. Uninstall check: remove only our entries, preserve all unrelated items.
	unOpts := opts
	unOpts.Uninstall = true
	if _, err := installer.Run(unOpts); err != nil {
		t.Fatalf("uninstall Run: %v", err)
	}

	cjAfter := mustReadJSON(t, claudeJSON)
	if _, hasTodo := cjAfter["mcpServers"].(map[string]any)["project-todo"]; hasTodo {
		t.Fatalf("claude.json still has project-todo after uninstall")
	}
	if _, hasCtx7 := cjAfter["mcpServers"].(map[string]any)["context7"]; !hasCtx7 {
		t.Fatalf("claude.json lost context7 on uninstall")
	}

	csAfter := mustReadJSON(t, filepath.Join(claudeHome, "settings.json"))
	if len(csAfter["hooks"].(map[string]any)["UserPromptSubmit"].([]any)) != 1 {
		t.Fatalf("claude settings did not restore to 1 unrelated UserPromptSubmit hook")
	}

	codexAfterRaw := string(mustReadFile(t, codexTOMLPath))
	if strings.Contains(codexAfterRaw, "[mcp_servers.project-todo]") {
		t.Fatalf("codex config.toml still contains [mcp_servers.project-todo] after uninstall")
	}
	for _, mustKeep := range []string{"# Top-level Codex comment", "[model_providers.custom]", "[mcp_servers.other]", `[hooks.state."user:UserPromptSubmit:0:0"]`} {
		if !strings.Contains(codexAfterRaw, mustKeep) {
			t.Fatalf("codex config.toml lost %q on uninstall", mustKeep)
		}
	}

	ahooksAfter := mustReadJSON(t, filepath.Join(agyConfigDir, "hooks.json"))
	if _, hasOurAgy := ahooksAfter["project-todo-reminder"]; hasOurAgy {
		t.Fatalf("antigravity hooks still has project-todo-reminder after uninstall")
	}
	if _, hasOtherAgy := ahooksAfter["agy-fast"]; !hasOtherAgy {
		t.Fatalf("antigravity hooks lost agy-fast on uninstall")
	}

	if _, err := os.Stat(filepath.Join(projectDir, ".cursor", "rules", "project-todo.mdc")); !os.IsNotExist(err) {
		t.Fatalf("project cursor rule still exists after uninstall")
	}
	for _, sp := range expectedSkills {
		if _, err := os.Stat(sp); !os.IsNotExist(err) {
			t.Fatalf("skill %s still exists after uninstall", sp)
		}
	}
}

func TestMalformedConfigsAbortWithoutOverwriting(t *testing.T) {
	cases := []struct {
		name    string
		client  installer.Client
		relPath string
		content []byte
	}{
		{
			name:    "claude-malformed-json",
			client:  installer.ClientClaudeCode,
			relPath: ".claude.json",
			content: []byte("{invalid json"),
		},
		{
			name:    "gemini-array-root",
			client:  installer.ClientGeminiCLI,
			relPath: filepath.Join(".gemini", "settings.json"),
			content: []byte(`[1, 2, 3]`),
		},
		{
			name:    "cursor-wrong-hooks-type",
			client:  installer.ClientCursor,
			relPath: filepath.Join(".cursor", "hooks.json"),
			content: []byte(`{"version":1,"hooks":"not-an-object"}`),
		},
		{
			name:    "codex-malformed-toml",
			client:  installer.ClientCodex,
			relPath: filepath.Join(".codex", "config.toml"),
			content: []byte("[unclosed_header\nfoo = 1\n"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			target := filepath.Join(home, tc.relPath)
			mustWriteFile(t, target, tc.content)

			_, err := installer.Run(installer.Options{
				Clients: []installer.Client{tc.client},
				Scope:   installer.ScopeUser,
				HomeDir: home,
				CLIBin:  "/tmp/todo-cli",
				MCPBin:  "/tmp/todo-mcp",
			})
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			after := mustReadFile(t, target)
			if !bytes.Equal(after, tc.content) {
				t.Fatalf("malformed file %s was overwritten!", target)
			}
		})
	}
}

func mustWriteFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
}

func mustReadJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	raw := mustReadFile(t, path)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatalf("decode JSON %s: %v\n%s", path, err, string(raw))
	}
	return m
}
