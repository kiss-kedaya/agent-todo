---
name: project-todo
description: Manage per-project multi-agent Todos via MCP and non-blocking pre-response hooks. Use when checking, creating, claiming, updating, or completing project tasks, preventing cross-agent task mixups, or installing project-todo from GitHub across Claude Code, Codex, Gemini CLI, Antigravity, and Cursor.
---

# Project Todo (`project-todo`)

Cross-platform, local-first project Todo system for multi-agent workflows (<https://github.com/kiss-kedaya/agent-todo>). All AI clients share a single per-machine SQLite WAL store keyed by canonical project root (git top-level directory or normalized directory path), with immutable `created_by`, strict `owner_agent` ownership guards, and optimistic `version` concurrency control.

## 1. One-Sentence Installation & Configuration (Direct from GitHub)

When a user asks to install or configure `project-todo` from GitHub (`https://github.com/kiss-kedaya/agent-todo`) for their AI tools:

1. **Run the GitHub one-line installer for the user's OS** (downloads SHA256-verified prebuilt binaries from GitHub Releases without requiring Go/Node; automatically falls back to cloning and building from source if needed; non-destructively merges configs for all 5 AI clients):
   - **Windows (PowerShell)**:
     ```powershell
     irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/scripts/install.ps1 | iex
     ```
     For user + current project scope (also writes `<project>\.cursor\rules\project-todo.mdc`):
     ```powershell
     $env:AGENT_TODO_SCOPE="both"; $env:AGENT_TODO_PROJECT="."; irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/scripts/install.ps1 | iex
     ```
   - **macOS / Linux (Bash)**:
     ```bash
     curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/scripts/install.sh | bash
     ```
     For user + current project scope:
     ```bash
     curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/scripts/install.sh | bash -s -- --scope both --project .
     ```
   - Useful environment overrides for piped runs: `AGENT_TODO_VERSION` (e.g. `v0.1.1` or `latest`), `AGENT_TODO_CLIENTS` (`all` or comma-separated), `AGENT_TODO_SCOPE` (`user|project|both`), `AGENT_TODO_PROJECT`, `AGENT_TODO_BIN_DIR`, `AGENT_TODO_DRY_RUN=1`, `AGENT_TODO_UNINSTALL=1`, `AGENT_TODO_ADD_TO_PATH=1`.

2. **From a local git checkout** (alternative when already inside the repo):
   - Windows: `powershell -ExecutionPolicy Bypass -File ./scripts/install.ps1` (or `-FromGitHub` to pull release binaries)
   - macOS / Linux: `./scripts/install.sh` (or `--from-github`)

3. **Direct `todo-cli install` invocation** (if `todo-cli` and `todo-mcp` are already installed):
   ```bash
   todo-cli install --clients all --scope user
   ```
   Useful flags:
   - `--clients all|claude-code,codex,gemini-cli,antigravity,cursor`
   - `--scope user|project|both` (use `both` + `--project <repo>` to also deploy `<repo>/.cursor/rules/project-todo.mdc` and project-scoped configs)
   - `--dry-run` (preview changes without writing files)
   - `--uninstall` (remove only `project-todo` MCP, hook, skill, and `.mdc` entries while preserving all unrelated configs)
   - `--json` (machine-readable summary)

4. **Post-install verification**:
   - Confirm `todo-cli install --dry-run --json` reports `unchanged` (idempotent).
   - Tell the user where the desktop sticky note was installed (`%LOCALAPPDATA%\KedayaTodo\bin\todo-desktop.exe` on Windows, `~/Applications/Kedaya Todo.app` or `~/.local/bin/todo-desktop` on macOS).
   - For **Codex**, inform the user to approve the newly added `UserPromptSubmit` hook once via `/hooks` in Codex (Codex skips unapproved hooks until trusted in `[hooks.state]`).

## 2. Multi-Agent Anti-Mixup Workflow

Follow these rules whenever multiple AI agents or terminals collaborate on the same project:

1. **Use a distinct `agent_id`**:
   - Pass a clear, stable `agent_id` (e.g., `claude-backend`, `codex-reviewer`, `cursor-ui`, or your session identifier) on `create_todo`, `claim_todo`, `update_todo`, `complete_todo`, and `reopen_todo`.
   - `created_by` is immutable once recorded; `owner_agent` tracks who currently owns execution.
2. **Check before acting (`list_todos`)**:
   - Call `list_todos` (with `include_done: false` for active tasks or `true` for the full timeline) at task start and before wrapping up.
3. **Claim before editing (`claim_todo`)**:
   - Unclaimed tasks have `owner_agent: ""`. Call `claim_todo` with your `agent_id` before working on an unclaimed task.
   - If `claim_todo` fails with an ownership conflict, do **not** bypass with `force: true` unless the user explicitly tells you to take over that task.
4. **Update & complete cleanly (`update_todo`, `complete_todo`)**:
   - Pass `expected_version` when updating shared tasks to catch concurrent edits.
   - Call `complete_todo` as soon as the task is genuinely verified complete (`completed_at` is recorded atomically).

## 3. MCP Tools (`project-todo`)

| Tool | Purpose | Key Parameters |
|---|---|---|
| `list_todos` | List chronological project todos | `project_path`, `status` (`open`/`waiting`/`in_progress`/`done`), `owner_agent`, `include_done` |
| `create_todo` | Add a new todo with immutable `created_by` | `title` (required), `notes`, `status` (`open`/`waiting`/`in_progress`), `project_path`, `owner_agent`, `agent_id` |
| `claim_todo` | Claim an unclaimed todo | `id` (required), `agent_id`, `expected_version`, `force` |
| `update_todo` | Update title, notes, status, or owner | `id` (required), `title`, `notes`, `status` (`open`/`waiting`/`in_progress`/`done`), `owner_agent`, `agent_id`, `expected_version`, `force` |
| `complete_todo` | Mark todo `done` and stamp `completed_at` | `id` (required), `agent_id`, `expected_version`, `force` |
| `reopen_todo` | Reopen a completed todo | `id` (required), `status` (`open`/`waiting`/`in_progress`), `agent_id`, `expected_version`, `force` |
| `delete_todo` | Delete a todo (enforces ownership & version) | `id` (required), `agent_id`, `expected_version`, `force` |
| `list_projects` | Summarize tracked projects and counts | _(none)_ |

> Status `waiting` ("待确认") marks items waiting for user or peer confirmation so they are surfaced in reminders and never silently forgotten.

## 4. Responding to Pre-Response Hook Reminders

Before each reply, your AI client hook runs:

```text
"<cliBin>" hook --client <client-name>
```

- When the project has **0 incomplete todos**, the hook exits `0` quietly with no reminder.
- When incomplete todos exist, you receive `[Project Todo Reminder]` listing every open/waiting/in-progress item (`id`, `status`, `title`, `created_by`, `owner`, `created_at`).
- **Required behavior when reminded**:
  1. Do **not** ignore the reminder.
  2. Actively advance or complete items owned by your `agent_id`, or claim and execute relevant unclaimed items (`owner=unclaimed`).
  3. Never modify or steal items owned by another agent unless explicitly instructed by the user.
  4. If remaining todos belong to other agents or wait on user input, briefly note their status without fabricating completion.

## 5. Client Profile Summary

| Client | MCP Config | Hook Mechanism | Skill / Rule Location |
|---|---|---|---|
| `claude-code` | `~/.claude.json` / `<proj>/.mcp.json` | `UserPromptSubmit` in `settings.json` | `~/.claude/skills/project-todo/` |
| `codex` | `~/.codex/config.toml` (`[mcp_servers.project-todo]`) | `UserPromptSubmit` in `hooks.json` | `~/.codex/skills/` & `~/.agents/skills/` |
| `gemini-cli` | `~/.gemini/settings.json` (`command`, `args` only) | `BeforeAgent` in `settings.json` (`timeout: 5000` ms) | `~/.gemini/skills/` & `~/.agents/skills/` |
| `antigravity` | `~/.gemini/config/mcp_config.json` / `<proj>/.agents/mcp_config.json` | Flat `PreInvocation` under `project-todo-reminder` in `hooks.json` | `~/.gemini/antigravity/skills/` & `~/.agents/skills/` |
| `cursor` | `~/.cursor/mcp.json` | `sessionStart` & `beforeSubmitPrompt` in `hooks.json` | `~/.cursor/skills/`, `~/.agents/skills/`, `<proj>/.cursor/rules/project-todo.mdc` |
