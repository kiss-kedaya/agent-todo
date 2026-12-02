---
name: project-todo
description: Manage per-project multi-agent Todos via MCP and non-blocking pre-response hooks. Use when checking, creating, claiming, updating, or completing project tasks, preventing cross-agent task mixups, or installing project-todo across Claude Code, Codex, Gemini CLI, Antigravity, and Cursor.
---

# Project Todo (`project-todo`)

Cross-platform, local-first project Todo system for multi-agent workflows. All AI clients share a single per-machine SQLite WAL store keyed by canonical project root (git top-level directory or normalized directory path), with immutable `created_by`, strict `owner_agent` ownership guards, and optimistic `version` concurrency control.

## 1. One-Sentence Installation & Configuration

When a user asks to install or configure `project-todo` for their AI tools:

1. **Locate or build binaries** (`todo-mcp`, `todo-cli`, and `todo-desktop` if available):
   - **Windows (PowerShell)**:
     ```powershell
     powershell -ExecutionPolicy Bypass -File ./scripts/install.ps1
     ```
     Or for a specific project + user scope:
     ```powershell
     powershell -ExecutionPolicy Bypass -File ./scripts/install.ps1 -Scope both -Project .
     ```
   - **macOS / Linux (Bash)**:
     ```bash
     ./scripts/install.sh
     ```
     Or for a specific project + user scope:
     ```bash
     ./scripts/install.sh --scope both --project .
     ```
2. **Direct `todo-cli install` invocation** (if `todo-cli` and `todo-mcp` are already built/staged):
   ```bash
   todo-cli install --clients all --scope user
   ```
   Useful flags:
   - `--clients all|claude-code,codex,gemini-cli,antigravity,cursor`
   - `--scope user|project|both` (use `both` + `--project <repo>` to also deploy `<repo>/.cursor/rules/project-todo.mdc` and project-scoped configs)
   - `--dry-run` (preview changes without writing files)
   - `--uninstall` (remove only `project-todo` MCP, hook, skill, and `.mdc` entries while preserving all unrelated configs)
   - `--json` (machine-readable summary)
3. **Post-install verification**:
   - Confirm `todo-cli install --dry-run --json` reports `unchanged` (idempotent).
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
- When incomplete todos exist, you receive `[Project Todo Reminder]` listing every open/in-progress item (`id`, `status`, `title`, `created_by`, `owner`, `created_at`).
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
