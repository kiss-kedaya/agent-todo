package installer

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed assets/SKILL.md
var defaultSkillMD []byte

//go:embed assets/project-todo.mdc
var defaultCursorRuleMDC []byte

// DefaultSkillContent returns a copy of the embedded project-todo SKILL.md.
func DefaultSkillContent() []byte {
	return append([]byte(nil), defaultSkillMD...)
}

// DefaultCursorRuleContent returns a copy of the embedded Cursor .mdc rule.
func DefaultCursorRuleContent() []byte {
	return append([]byte(nil), defaultCursorRuleMDC...)
}

// Run executes an install or uninstall plan across the selected clients and scope.
func Run(opts Options) (Result, error) {
	if len(opts.Clients) == 0 {
		opts.Clients = append([]Client(nil), AllClients...)
	}
	for _, c := range opts.Clients {
		if !IsValidClient(c) {
			return Result{}, fmt.Errorf("unsupported client %q", c)
		}
	}

	if opts.Scope == "" {
		opts.Scope = ScopeUser
	} else {
		parsed, err := ParseScope(string(opts.Scope))
		if err != nil {
			return Result{}, err
		}
		opts.Scope = parsed
	}

	if len(opts.SkillContent) == 0 {
		opts.SkillContent = defaultSkillMD
	}
	if len(opts.CursorRuleContent) == 0 {
		opts.CursorRuleContent = defaultCursorRuleMDC
	}

	paths, err := resolvePaths(opts)
	if err != nil {
		return Result{}, err
	}

	actionName := "install"
	if opts.Uninstall {
		actionName = "uninstall"
	}

	res := Result{
		Action:     actionName,
		DryRun:     opts.DryRun,
		Scope:      opts.Scope,
		ProjectDir: paths.projectDir,
		MCPBin:     paths.mcpBin,
		CLIBin:     paths.cliBin,
		Clients:    append([]Client(nil), opts.Clients...),
		Changes:    make([]ChangeRecord, 0),
	}

	seenSharedSkills := make(map[string]bool)

	for _, client := range opts.Clients {
		changes, err := applyClient(client, opts, paths, seenSharedSkills)
		if err != nil {
			return Result{}, fmt.Errorf("client %s: %w", client, err)
		}
		res.Changes = append(res.Changes, changes...)
		if client == ClientCodex && !opts.Uninstall {
			res.Notes = append(res.Notes, "Codex: run /hooks inside Codex once to approve the new UserPromptSubmit hook in [hooks.state].")
		}
	}

	return res, nil
}

func applyClient(client Client, opts Options, p resolvedPaths, seenSharedSkills map[string]bool) ([]ChangeRecord, error) {
	var changes []ChangeRecord

	appendScope := func(scope Scope) error {
		switch client {
		case ClientClaudeCode:
			c, err := applyClaudeCode(scope, opts, p)
			if err != nil {
				return err
			}
			changes = append(changes, c...)
		case ClientCodex:
			c, err := applyCodex(scope, opts, p, seenSharedSkills)
			if err != nil {
				return err
			}
			changes = append(changes, c...)
		case ClientGeminiCLI:
			c, err := applyGeminiCLI(scope, opts, p, seenSharedSkills)
			if err != nil {
				return err
			}
			changes = append(changes, c...)
		case ClientAntigravity:
			c, err := applyAntigravity(scope, opts, p, seenSharedSkills)
			if err != nil {
				return err
			}
			changes = append(changes, c...)
		case ClientCursor:
			c, err := applyCursor(scope, opts, p, seenSharedSkills)
			if err != nil {
				return err
			}
			changes = append(changes, c...)
		}
		return nil
	}

	if opts.Scope.includesUser() {
		if err := appendScope(ScopeUser); err != nil {
			return nil, err
		}
	}
	if opts.Scope.includesProject() {
		if err := appendScope(ScopeProject); err != nil {
			return nil, err
		}
	}
	return changes, nil
}

func applyClaudeCode(scope Scope, opts Options, p resolvedPaths) ([]ChangeRecord, error) {
	var mcpPath, settingsPath, skillPath string
	if scope == ScopeUser {
		mcpPath = p.claudeJSON
		settingsPath = filepath.Join(p.claudeHome, "settings.json")
		skillPath = filepath.Join(p.claudeHome, "skills", SkillName, "SKILL.md")
	} else {
		mcpPath = filepath.Join(p.projectDir, ".mcp.json")
		settingsPath = filepath.Join(p.projectDir, ".claude", "settings.json")
		skillPath = filepath.Join(p.projectDir, ".claude", "skills", SkillName, "SKILL.md")
	}

	var changes []ChangeRecord

	mcpEntry := map[string]any{
		"type":    "stdio",
		"command": p.mcpBin,
		"args":    []any{},
	}
	rec, err := applyJSONFile(ClientClaudeCode, "mcp", scope, mcpPath, opts, func(root map[string]any) (bool, error) {
		if opts.Uninstall {
			return removeMCPServer(root, mcpPath)
		}
		return true, mergeMCPServer(root, mcpEntry, mcpPath)
	})
	if err != nil {
		return nil, err
	}
	changes = append(changes, rec)

	hookEntry := map[string]any{
		"type":    "command",
		"command": formatHookCommand(p.cliBin, ClientClaudeCode, ""),
		"timeout": 5,
	}
	rec, err = applyJSONFile(ClientClaudeCode, "hooks", scope, settingsPath, opts, func(root map[string]any) (bool, error) {
		if opts.Uninstall {
			return removeMatcherHook(root, "UserPromptSubmit", settingsPath)
		}
		return true, mergeMatcherHook(root, "UserPromptSubmit", "", hookEntry, settingsPath)
	})
	if err != nil {
		return nil, err
	}
	changes = append(changes, rec)

	rec, err = applySkillFile(ClientClaudeCode, scope, skillPath, opts.SkillContent, opts)
	if err != nil {
		return nil, err
	}
	changes = append(changes, rec)

	return changes, nil
}

func applyCodex(scope Scope, opts Options, p resolvedPaths, seenSharedSkills map[string]bool) ([]ChangeRecord, error) {
	var tomlPath, hooksPath, skillPrimary, skillShared string
	if scope == ScopeUser {
		tomlPath = filepath.Join(p.codexHome, "config.toml")
		hooksPath = filepath.Join(p.codexHome, "hooks.json")
		skillPrimary = filepath.Join(p.codexHome, "skills", SkillName, "SKILL.md")
		skillShared = filepath.Join(p.agentsHome, "skills", SkillName, "SKILL.md")
	} else {
		tomlPath = filepath.Join(p.projectDir, ".codex", "config.toml")
		hooksPath = filepath.Join(p.projectDir, ".codex", "hooks.json")
		skillPrimary = filepath.Join(p.projectDir, ".codex", "skills", SkillName, "SKILL.md")
		skillShared = filepath.Join(p.projectDir, ".agents", "skills", SkillName, "SKILL.md")
	}

	var changes []ChangeRecord

	rec, err := applyCodexTOMLFile(scope, tomlPath, p.mcpBin, opts)
	if err != nil {
		return nil, err
	}
	changes = append(changes, rec)

	hookEntry := map[string]any{
		"type":    "command",
		"command": formatHookCommand(p.cliBin, ClientCodex, ""),
		"timeout": 5,
	}
	rec, err = applyJSONFile(ClientCodex, "hooks", scope, hooksPath, opts, func(root map[string]any) (bool, error) {
		if opts.Uninstall {
			return removeMatcherHook(root, "UserPromptSubmit", hooksPath)
		}
		return true, mergeMatcherHook(root, "UserPromptSubmit", "", hookEntry, hooksPath)
	})
	if err != nil {
		return nil, err
	}
	changes = append(changes, rec)

	rec, err = applySkillFile(ClientCodex, scope, skillPrimary, opts.SkillContent, opts)
	if err != nil {
		return nil, err
	}
	changes = append(changes, rec)

	if !seenSharedSkills[skillShared] {
		seenSharedSkills[skillShared] = true
		rec, err = applySkillFile(ClientCodex, scope, skillShared, opts.SkillContent, opts)
		if err != nil {
			return nil, err
		}
		changes = append(changes, rec)
	}

	return changes, nil
}

func applyGeminiCLI(scope Scope, opts Options, p resolvedPaths, seenSharedSkills map[string]bool) ([]ChangeRecord, error) {
	var settingsPath, skillPrimary, skillShared string
	if scope == ScopeUser {
		settingsPath = filepath.Join(p.geminiHome, "settings.json")
		skillPrimary = filepath.Join(p.geminiHome, "skills", SkillName, "SKILL.md")
		skillShared = filepath.Join(p.agentsHome, "skills", SkillName, "SKILL.md")
	} else {
		settingsPath = filepath.Join(p.projectDir, ".gemini", "settings.json")
		skillPrimary = filepath.Join(p.projectDir, ".gemini", "skills", SkillName, "SKILL.md")
		skillShared = filepath.Join(p.projectDir, ".agents", "skills", SkillName, "SKILL.md")
	}

	var changes []ChangeRecord

	// Gemini CLI enforces strict mcpServers keys: ONLY command & args (no type/disabled).
	mcpEntry := map[string]any{
		"command": p.mcpBin,
		"args":    []any{},
	}
	hookEntry := map[string]any{
		"name":    HookGroupKey,
		"type":    "command",
		"command": formatHookCommand(p.cliBin, ClientGeminiCLI, ""),
		"timeout": 5000,
	}

	rec, err := applyJSONFile(ClientGeminiCLI, "mcp+hooks", scope, settingsPath, opts, func(root map[string]any) (bool, error) {
		if opts.Uninstall {
			rmMCP, err := removeMCPServer(root, settingsPath)
			if err != nil {
				return false, err
			}
			rmHook, err := removeMatcherHook(root, "BeforeAgent", settingsPath)
			if err != nil {
				return false, err
			}
			return rmMCP || rmHook, nil
		}
		if err := mergeMCPServer(root, mcpEntry, settingsPath); err != nil {
			return false, err
		}
		if err := mergeMatcherHook(root, "BeforeAgent", ".*", hookEntry, settingsPath); err != nil {
			return false, err
		}
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	changes = append(changes, rec)

	rec, err = applySkillFile(ClientGeminiCLI, scope, skillPrimary, opts.SkillContent, opts)
	if err != nil {
		return nil, err
	}
	changes = append(changes, rec)

	if !seenSharedSkills[skillShared] {
		seenSharedSkills[skillShared] = true
		rec, err = applySkillFile(ClientGeminiCLI, scope, skillShared, opts.SkillContent, opts)
		if err != nil {
			return nil, err
		}
		changes = append(changes, rec)
	}

	return changes, nil
}

func applyAntigravity(scope Scope, opts Options, p resolvedPaths, seenSharedSkills map[string]bool) ([]ChangeRecord, error) {
	var mcpPath, hooksPath, skillPrimary, skillShared string
	if scope == ScopeUser {
		mcpPath = filepath.Join(p.agyConfigDir, "mcp_config.json")
		hooksPath = filepath.Join(p.agyConfigDir, "hooks.json")
		skillPrimary = filepath.Join(p.agySkillsDir, SkillName, "SKILL.md")
		skillShared = filepath.Join(p.agentsHome, "skills", SkillName, "SKILL.md")
	} else {
		mcpPath = filepath.Join(p.projectDir, ".agents", "mcp_config.json")
		hooksPath = filepath.Join(p.projectDir, ".agents", "hooks.json")
		skillShared = filepath.Join(p.projectDir, ".agents", "skills", SkillName, "SKILL.md")
	}

	var changes []ChangeRecord

	mcpEntry := map[string]any{
		"command":  p.mcpBin,
		"args":     []any{},
		"disabled": false,
	}
	rec, err := applyJSONFile(ClientAntigravity, "mcp", scope, mcpPath, opts, func(root map[string]any) (bool, error) {
		if opts.Uninstall {
			return removeMCPServer(root, mcpPath)
		}
		return true, mergeMCPServer(root, mcpEntry, mcpPath)
	})
	if err != nil {
		return nil, err
	}
	changes = append(changes, rec)

	rec, err = applyJSONFile(ClientAntigravity, "hooks", scope, hooksPath, opts, func(root map[string]any) (bool, error) {
		if opts.Uninstall {
			return removeAntigravityHook(root), nil
		}
		mergeAntigravityHook(root, formatHookCommand(p.cliBin, ClientAntigravity, ""))
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	changes = append(changes, rec)

	if skillPrimary != "" {
		rec, err = applySkillFile(ClientAntigravity, scope, skillPrimary, opts.SkillContent, opts)
		if err != nil {
			return nil, err
		}
		changes = append(changes, rec)
	}

	if !seenSharedSkills[skillShared] {
		seenSharedSkills[skillShared] = true
		rec, err = applySkillFile(ClientAntigravity, scope, skillShared, opts.SkillContent, opts)
		if err != nil {
			return nil, err
		}
		changes = append(changes, rec)
	}

	return changes, nil
}

func applyCursor(scope Scope, opts Options, p resolvedPaths, seenSharedSkills map[string]bool) ([]ChangeRecord, error) {
	var mcpPath, hooksPath, skillPrimary, skillShared, rulePath string
	if scope == ScopeUser {
		mcpPath = filepath.Join(p.cursorHome, "mcp.json")
		hooksPath = filepath.Join(p.cursorHome, "hooks.json")
		skillPrimary = filepath.Join(p.cursorHome, "skills", SkillName, "SKILL.md")
		skillShared = filepath.Join(p.agentsHome, "skills", SkillName, "SKILL.md")
	} else {
		mcpPath = filepath.Join(p.projectDir, ".cursor", "mcp.json")
		hooksPath = filepath.Join(p.projectDir, ".cursor", "hooks.json")
		skillPrimary = filepath.Join(p.projectDir, ".cursor", "skills", SkillName, "SKILL.md")
		skillShared = filepath.Join(p.projectDir, ".agents", "skills", SkillName, "SKILL.md")
		rulePath = filepath.Join(p.projectDir, ".cursor", "rules", CursorRuleFile)
	}

	var changes []ChangeRecord

	mcpEntry := map[string]any{
		"command": p.mcpBin,
		"args":    []any{},
	}
	rec, err := applyJSONFile(ClientCursor, "mcp", scope, mcpPath, opts, func(root map[string]any) (bool, error) {
		if opts.Uninstall {
			return removeMCPServer(root, mcpPath)
		}
		return true, mergeMCPServer(root, mcpEntry, mcpPath)
	})
	if err != nil {
		return nil, err
	}
	changes = append(changes, rec)

	rec, err = applyJSONFile(ClientCursor, "hooks", scope, hooksPath, opts, func(root map[string]any) (bool, error) {
		if opts.Uninstall {
			return removeCursorHooks(root, hooksPath)
		}
		return true, mergeCursorHooks(root, p.cliBin, hooksPath)
	})
	if err != nil {
		return nil, err
	}
	changes = append(changes, rec)

	rec, err = applySkillFile(ClientCursor, scope, skillPrimary, opts.SkillContent, opts)
	if err != nil {
		return nil, err
	}
	changes = append(changes, rec)

	if !seenSharedSkills[skillShared] {
		seenSharedSkills[skillShared] = true
		rec, err = applySkillFile(ClientCursor, scope, skillShared, opts.SkillContent, opts)
		if err != nil {
			return nil, err
		}
		changes = append(changes, rec)
	}

	if rulePath != "" {
		rec, err = applyManagedFile(ClientCursor, "rule", scope, rulePath, opts.CursorRuleContent, opts)
		if err != nil {
			return nil, err
		}
		changes = append(changes, rec)
	}

	return changes, nil
}

func applyJSONFile(client Client, kind string, scope Scope, path string, opts Options, mutate func(map[string]any) (bool, error)) (ChangeRecord, error) {
	rec := ChangeRecord{
		Client: client,
		Kind:   kind,
		Scope:  scope,
		Path:   path,
	}

	root, orig, existed, mode, err := readJSONObject(path)
	if err != nil {
		return rec, err
	}
	if opts.Uninstall && !existed {
		rec.Action = ActionNoop
		return rec, nil
	}

	changed, err := mutate(root)
	if err != nil {
		return rec, err
	}
	if opts.Uninstall && !changed {
		rec.Action = ActionNoop
		return rec, nil
	}

	encoded, err := marshalJSON(root)
	if err != nil {
		return rec, fmt.Errorf("encode JSON for %s: %w", path, err)
	}

	defaultMode := os.FileMode(0o600)
	if scope == ScopeProject {
		defaultMode = 0o644
	}

	action, backupPath, err := writeFileAtomicWithBackup(path, encoded, existed, orig, mode, defaultMode, opts.NoBackup, opts.DryRun)
	if err != nil {
		return rec, err
	}
	rec.Action = action
	rec.BackupPath = backupPath
	return rec, nil
}

func applyCodexTOMLFile(scope Scope, path, mcpBin string, opts Options) (ChangeRecord, error) {
	rec := ChangeRecord{
		Client: ClientCodex,
		Kind:   "mcp",
		Scope:  scope,
		Path:   path,
	}

	orig, existed, mode, err := readAndValidateTOML(path)
	if err != nil {
		return rec, err
	}
	if opts.Uninstall && !existed {
		rec.Action = ActionNoop
		return rec, nil
	}

	var updated []byte
	if opts.Uninstall {
		var changed bool
		updated, changed, err = removeCodexTOML(orig, path)
		if err != nil {
			return rec, err
		}
		if !changed {
			rec.Action = ActionNoop
			return rec, nil
		}
	} else {
		updated, err = upsertCodexTOML(orig, mcpBin, path)
		if err != nil {
			return rec, err
		}
	}

	defaultMode := os.FileMode(0o600)
	if scope == ScopeProject {
		defaultMode = 0o644
	}
	action, backupPath, err := writeFileAtomicWithBackup(path, updated, existed, orig, mode, defaultMode, opts.NoBackup, opts.DryRun)
	if err != nil {
		return rec, err
	}
	rec.Action = action
	rec.BackupPath = backupPath
	return rec, nil
}

func applySkillFile(client Client, scope Scope, path string, content []byte, opts Options) (ChangeRecord, error) {
	if opts.Uninstall {
		return removeSkillOrRuleFile(client, "skill", scope, path, true, opts.DryRun)
	}
	return applyManagedFile(client, "skill", scope, path, content, opts)
}

func applyManagedFile(client Client, kind string, scope Scope, path string, content []byte, opts Options) (ChangeRecord, error) {
	if opts.Uninstall {
		return removeSkillOrRuleFile(client, kind, scope, path, false, opts.DryRun)
	}
	rec := ChangeRecord{
		Client: client,
		Kind:   kind,
		Scope:  scope,
		Path:   path,
	}

	var orig []byte
	var existed bool
	var mode os.FileMode
	if info, err := os.Stat(path); err == nil {
		if info.IsDir() {
			return rec, fmt.Errorf("%s is a directory", path)
		}
		existed = true
		mode = info.Mode()
		orig, err = os.ReadFile(path)
		if err != nil {
			return rec, fmt.Errorf("read %s: %w", path, err)
		}
		if bytes.Equal(orig, content) {
			rec.Action = ActionUnchanged
			return rec, nil
		}
	} else if !os.IsNotExist(err) {
		return rec, fmt.Errorf("stat %s: %w", path, err)
	}

	action, backupPath, err := writeFileAtomicWithBackup(path, content, existed, orig, mode, 0o644, opts.NoBackup, opts.DryRun)
	if err != nil {
		return rec, err
	}
	rec.Action = action
	rec.BackupPath = backupPath
	return rec, nil
}

func removeSkillOrRuleFile(client Client, kind string, scope Scope, path string, removeParentIfEmpty bool, dryRun bool) (ChangeRecord, error) {
	rec := ChangeRecord{
		Client: client,
		Kind:   kind,
		Scope:  scope,
		Path:   path,
	}
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		rec.Action = ActionNoop
		return rec, nil
	}
	if err != nil {
		return rec, fmt.Errorf("stat %s: %w", path, err)
	}
	if info.IsDir() {
		return rec, fmt.Errorf("%s is a directory", path)
	}

	rec.Action = ActionDelete
	if dryRun {
		return rec, nil
	}

	if err := os.Remove(path); err != nil {
		return rec, fmt.Errorf("remove %s: %w", path, err)
	}
	if removeParentIfEmpty {
		parent := filepath.Dir(path)
		entries, readErr := os.ReadDir(parent)
		if readErr == nil && len(entries) == 0 {
			_ = os.Remove(parent)
		}
	}
	return rec, nil
}
