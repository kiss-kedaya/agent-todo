---
name: project-todo
description: Manage per-project multi-agent Todos via MCP and non-blocking pre-response hooks. Use when checking, creating, claiming, updating, or completing project tasks, preventing cross-agent task mixups, or installing project-todo from GitHub across Claude Code, Codex, Gemini CLI, Antigravity, and Cursor.
---

# Agent Todo (`project-todo`)

Cross-platform, local-first project Todo system for multi-agent workflows (<https://github.com/kiss-kedaya/agent-todo>). All AI clients share a single per-machine SQLite WAL store keyed by canonical project root (git top-level directory or normalized directory path), with immutable `created_by`, strict `owner_agent` ownership guards, and optimistic `version` concurrency control.

## 1. One-Sentence Installation & Overwrite-Upgrade (Direct from GitHub)

When a user asks to install or overwrite-upgrade `project-todo` / **Agent Todo** from GitHub (`https://github.com/kiss-kedaya/agent-todo`) for their AI tools:

1. **Read `docs/INSTALL_AGENT.md` and observe zero-disruption boundaries**:
   - **Never force-close** the user's active AI client or running desktop sticky note; the unified installer automatically hot-swaps running Windows binaries (rename-aside) and atomically replaces binaries on macOS/Linux.
   - **Preserve all user data**: `todos.db`, agent remarks, `desktop-prefs.json`, and all unrelated client plugins, accounts, MCP servers, hooks, and chat history stay completely intact.
2. **Run the GitHub unified installer / overwrite-upgrader for the user's OS** (downloads SHA256-verified prebuilt binaries from GitHub Releases without requiring Go/Node; falls back to source build if needed; non-destructively merges configs for all 5 AI clients):
   - **Windows (PowerShell)**:
     ```powershell
     irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.ps1 | iex
     ```
     For user + current project scope (also writes `<project>\.cursor\rules\project-todo.mdc`):
     ```powershell
     $env:AGENT_TODO_SCOPE="both"; $env:AGENT_TODO_PROJECT="."; irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.ps1 | iex
     ```
   - **macOS / Linux (Bash)**:
     ```bash
     curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.sh | bash
     ```
     For user + current project scope:
     ```bash
     curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.sh | bash -s -- --scope both --project .
     ```
   - Useful environment overrides for piped runs: `AGENT_TODO_VERSION` (e.g. `v0.1.7` or `latest`), `AGENT_TODO_CLIENTS` (`all` or comma-separated), `AGENT_TODO_SCOPE` (`user|project|both`), `AGENT_TODO_PROJECT`, `AGENT_TODO_BIN_DIR`, `AGENT_TODO_DRY_RUN=1`, `AGENT_TODO_UNINSTALL=1`.

3. **From a local git checkout** (alternative when already inside the repo):
   - Windows: `powershell -NoProfile -ExecutionPolicy Bypass -File .\install.ps1 -FromGitHub` (or omit `-FromGitHub` to build from local source)
   - macOS / Linux: `sh ./install.sh --from-github` (or omit `--from-github` to build from local source)
   - Safe uninstall (preserves `todos.db`): `.\uninstall.ps1` (Windows) or `sh ./uninstall.sh` (macOS / Linux).

4. **Direct `todo-cli install` invocation** (if `todo-cli` and `todo-mcp` are already installed):
   ```bash
   todo-cli install --clients all --scope user
   ```
   Useful flags:
   - `--clients all|claude-code,codex,gemini-cli,antigravity,cursor`
   - `--scope user|project|both` (use `both` + `--project <repo>` to also deploy `<repo>/.cursor/rules/project-todo.mdc` and project-scoped configs)
   - `--dry-run` (preview changes without writing files)
   - `--uninstall` (remove only `project-todo` MCP, hook, skill, and `.mdc` entries while preserving all unrelated configs)
   - `--json` (machine-readable summary)

5. **Post-install / post-upgrade verification & restart reminder**:
   - Run `todo-cli version --json` to verify the exact installed version and `install-manifest.json`.
   - Confirm `todo-cli install --clients all --scope user --dry-run --json` reports `unchanged` across all entries (idempotent).
   - Tell the user the verified version and what needs a restart: Hooks & Skills take effect immediately; reopen the desktop sticky note (from system tray) for updated UI; restart/reconnect the AI client after finishing the current task if `todo-mcp` was hot-swapped.
   - For **Codex**, remind the user to approve the newly added `UserPromptSubmit` hook once via `/hooks` in Codex (Codex skips unapproved hooks until trusted in `[hooks.state]`).

## 2. Multi-Agent Anti-Mixup & Immediate Capture Workflow

Follow these rules whenever working on a project (single-agent or multi-agent):

1. **Capture requirements IMMEDIATELY (prevent loss on compaction or pending approval)**:
   - The moment you receive an actionable user requirement — or the user confirms a plan — call `create_todo` **immediately** before doing anything else. Do not stall or wait until work is finished.
   - If the execution plan still needs user confirmation, create it immediately with `status: "waiting"` ("待确认") so it stays visible even if context compacts.
   - If you are starting execution immediately, create it with `owner_agent: <your agent_id>` and `status: "in_progress"`.
2. **Use your unique session `agent_id`**:
   - Each AI session automatically gets its own distinct `agent_id` (for example `antigravity:<conversationId>`, `claude-code:<sessionId>`, `codex:<threadId>`), which is registered automatically and can be given a readable remark in the desktop app or via `set_agent_remark`.
   - Always pass that exact `agent_id` on `create_todo`, `claim_todo`, `update_todo`, `complete_todo`, and `reopen_todo` so hook reminders route strictly to the owning agent.
   - `created_by` is immutable once recorded; `owner_agent` tracks who currently owns execution.
3. **Check & context-aware self-claim (`list_todos`, `claim_todo`)**:
   - Unclaimed tasks have `owner_agent: ""`. Only self-claim an unclaimed task via `claim_todo` when it directly matches your current conversation context and user request; leave unrelated unclaimed tasks untouched for other agents.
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
| `list_agents` | List auto-registered agents and their remarks | `project_path` |
| `set_agent_remark` | Set or clear a human-readable remark for an agent | `agent_id` (required), `remark` |

> Status `waiting` ("待确认") marks items waiting for user or peer confirmation so they are surfaced in reminders and never silently forgotten.

## 4. Precision Pre-Response Hook Behavior

Your AI client hook runs:

```text
"<cliBin>" hook --client <client-name>
```

- **Strict owner routing & anti-spam**:
  - Todos owned by **other agents** are **never** injected into your hook (zero cross-agent context confusion).
  - Todos owned by **your `agent_id`** are reminded strictly to you (and at most once per user turn in Antigravity, never repeating across tool-call loops).
  - **Unclaimed** todos are shown **at most once** per `(agent, todo, version)` so you can check against your current context and self-claim matching ones via `claim_todo`; if unrelated, ignore them and you will not be reminded about them again.
  - When you own 0 incomplete todos and no new unclaimed todos exist, the hook exits `0` silently.
- **Required behavior when reminded**:
  1. Actively advance or complete items owned by your `agent_id` (passing `agent_id` on `complete_todo`).
  2. For newly shown unclaimed items, only self-claim via `claim_todo(id=..., agent_id=...)` if they directly match your current conversation context; otherwise ignore them completely.
  3. Record any new or confirmed user requirement into `create_todo` immediately so context compaction never loses track.

## 5. Client Profile Summary

| Client | MCP Config | Hook Mechanism | Skill / Rule Location |
|---|---|---|---|
| `claude-code` | `~/.claude.json` / `<proj>/.mcp.json` | `UserPromptSubmit` in `settings.json` | `~/.claude/skills/project-todo/` |
| `codex` | `~/.codex/config.toml` (`[mcp_servers.project-todo]`) | `UserPromptSubmit` in `hooks.json` | `~/.codex/skills/` & `~/.agents/skills/` |
| `gemini-cli` | `~/.gemini/settings.json` (`command`, `args` only) | `BeforeAgent` in `settings.json` (`timeout: 5000` ms) | `~/.gemini/skills/` & `~/.agents/skills/` |
| `antigravity` | `~/.gemini/config/mcp_config.json` / `<proj>/.agents/mcp_config.json` | Flat `PreInvocation` under `project-todo-reminder` in `hooks.json` | `~/.gemini/config/skills/` & `~/.agents/skills/` |
| `cursor` | `~/.cursor/mcp.json` | `sessionStart` & `beforeSubmitPrompt` in `hooks.json` | `~/.cursor/skills/`, `~/.agents/skills/`, `<proj>/.cursor/rules/project-todo.mdc` |
