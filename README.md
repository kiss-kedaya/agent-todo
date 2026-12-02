# Kedaya Project Todo (`v0.1.0`)

Cross-platform (macOS + Windows) minimalist desktop Todo sticky note, shared SQLite WAL store, `project-todo` MCP server, Agent Skill, and non-blocking pre-response AI hooks designed for multi-agent collaboration without task mixups.

- **Repository**: <https://github.com/kiss-kedaya/agent-todo>
- **Issues & Feedback**: <https://github.com/kiss-kedaya/agent-todo/issues>

## Features

- **Minimalist Desktop Sticky Note (`todo-desktop`)**: Frameless sticky-note timeline UI built with Wails v2 + React + Tailwind CSS, featuring:
  - Always-on-top pinning, warm `paper` & dark `obsidian` themes, window opacity cycling (`100%` / `90%` / `78%`), **Mini Sticky Mode** compact widget, and automatic window bounds/preferences persistence (`desktop-prefs.json` beside the DB).
  - Chronological **daily timeline grouping** (`今天` / `昨天` / `更早` collapsible), `waiting` (**待确认**) status with stale waiting/unclaimed badges, completed checkmark + strikethrough + dimmed states, and 4 explicit metadata fields (`created_by`, `owner_agent`, `created_at`, `completed_at`).
  - **`@agent` quick-create** (`Title @agent-id` with expandable notes & initial status), 4.5s deferred-commit delete with Undo toast, one-click Markdown checklist copy, cohesive SVG iconography, and a Feedback button opening <https://github.com/kiss-kedaya/agent-todo/issues>.
- **Multi-Agent Anti-Mixup Store**: Local per-machine SQLite WAL database (`%APPDATA%\KedayaTodo\todos.db` on Windows, `~/Library/Application Support/KedayaTodo/todos.db` on macOS, or `TODO_DB_PATH`) with OS advisory file locks, `BEGIN IMMEDIATE`, optimistic `version` CAS, immutable `created_by`, strict `owner_agent` guards, and a `todo_events` audit trail.
- **MCP Server (`todo-mcp`)**: Stdio MCP server exposing `list_todos`, `create_todo` (supports `open`, `waiting`, `in_progress`), `claim_todo`, `update_todo`, `complete_todo`, `reopen_todo`, `delete_todo`, and `list_projects`.
- **Non-Blocking Pre-Response Hooks (`todo-cli hook`)**: Inspects all incomplete todos for the active project (highlighting `[WAIT]` items awaiting confirmation) before an AI reply and injects client-specific reminders without ever blocking the turn (always exits `0`).

### Desktop Keyboard Shortcuts

| Key | Action |
|---|---|
| `N` | Focus `@agent` quick-create input |
| `/` | Open and focus search filter |
| `1` - `4` | Switch filter (`All` / `Incomplete` / `Waiting` / `Done`) |
| `T` | Toggle `paper` / `obsidian` theme |
| `P` | Toggle always-on-top pin |
| `M` | Toggle Mini Sticky Mode |
| `?` | Open / close shortcuts cheat sheet |
| `Esc` | Close popover, clear search, or blur active input |

## Build from Source (Fresh Clone)

Because `frontend/embed.go` embeds `frontend/dist` at compile time (`//go:embed all:dist`), **build the frontend bundle before running `go build` or `go test`**:

### Windows (PowerShell)

```powershell
# Recommended all-in-one build (frontend + todo-mcp + todo-cli + todo-desktop -> .\bin\)
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\build-all.ps1

# Static & cross-platform checks (tsc, frontend build, gofmt, go vet, darwin/arm64 vet+build)
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\static-check.ps1
```

Or manually:

```powershell
pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend build
go build -o .\bin\todo-mcp.exe ./cmd/todo-mcp
go build -o .\bin\todo-cli.exe ./cmd/todo-cli
go build -tags "desktop,production" -ldflags "-w -s -H windowsgui" -o .\bin\todo-desktop.exe ./cmd/todo-desktop
go test ./...
```

### macOS / Linux (Bash)

```bash
pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend build
go build -o ./bin/todo-mcp ./cmd/todo-mcp
go build -o ./bin/todo-cli ./cmd/todo-cli
go build -tags "desktop,production" -o ./bin/todo-desktop ./cmd/todo-desktop
go test ./...
```

> Tip: If the `wails` CLI is installed, `wails build` inside the repository root also builds `frontend/dist` and produces the native desktop bundle automatically.

## One-Sentence AI Install Prompt

Tell your AI assistant (Claude Code, Codex, Gemini CLI, Antigravity, or Cursor):

> 请阅读 `skills/project-todo/SKILL.md`，帮我运行本项目的安装脚本为当前电脑上的 AI 客户端配置 `project-todo` 的 MCP、Skill 与回复前 Hook（不破坏我已有的配置）。

Or in English:

> Read `skills/project-todo/SKILL.md` and run the installer to configure `project-todo` MCP, Skill, and pre-response hooks for my AI clients without overwriting existing settings.

## Quick Install

### Windows (PowerShell)

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\install.ps1
```

Project + user scope (also writes `<project>\.cursor\rules\project-todo.mdc`):

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\install.ps1 -Scope both -Project .
```

### macOS / Linux (Bash)

```bash
chmod +x ./scripts/install.sh
./scripts/install.sh --scope both --project .
```

### Direct CLI (`todo-cli install`)

```bash
todo-cli install --clients all --scope user
todo-cli install --clients claude-code,codex --scope both --project /path/to/repo --dry-run
todo-cli install --clients all --scope user --uninstall
```

All existing JSON configs (with or without UTF-8 BOM) and Codex `config.toml` files (preserving comments, `[model_providers.*]`, `[projects.*]`, `[hooks.state.*]`, `[features]`, `[plugins.*]`) are merged non-destructively with atomic writes and timestamped `.bak` backups (`--no-backup` to disable). Malformed config files abort safely without overwriting.

## Supported AI Clients

| Client | MCP Config | Pre-Response Hook | Skill / Rule |
|---|---|---|---|
| `claude-code` | `~/.claude.json` / `<proj>/.mcp.json` | `UserPromptSubmit` (`settings.json`) | `~/.claude/skills/project-todo/SKILL.md` |
| `codex` | `~/.codex/config.toml` (`[mcp_servers.project-todo]`) | `UserPromptSubmit` (`hooks.json`) | `~/.codex/skills/` & `~/.agents/skills/` |
| `gemini-cli` | `~/.gemini/settings.json` (`command`, `args` only) | `BeforeAgent` (`settings.json`, `timeout: 5000` ms) | `~/.gemini/skills/` & `~/.agents/skills/` |
| `antigravity` | `~/.gemini/config/mcp_config.json` / `<proj>/.agents/mcp_config.json` | Flat `PreInvocation` (`hooks.json`) | `~/.gemini/antigravity/skills/` & `~/.agents/skills/` |
| `cursor` | `~/.cursor/mcp.json` | `sessionStart` + `beforeSubmitPrompt` (`hooks.json`) | `~/.cursor/skills/`, `~/.agents/skills/`, `<proj>/.cursor/rules/project-todo.mdc` |

### Client Notes

- **Codex**: Codex hashes `hooks.json` into `[hooks.state]` in `~/.codex/config.toml`. After installing or upgrading, run `/hooks` once inside Codex to approve the `UserPromptSubmit` hook.
- **Gemini CLI**: Strictly validates `mcpServers["project-todo"]` (only `command` and `args`; hyphenated server name required) and parses `BeforeAgent` timeout in milliseconds (`5000`).
- **Antigravity**: Uses `~/.gemini/config/mcp_config.json` and flat `PreInvocation` arrays in `~/.gemini/config/hooks.json` (separate from Gemini CLI's `~/.gemini/settings.json`).
- **Cursor**: Pairs `beforeSubmitPrompt` + `sessionStart` hooks with `<project>/.cursor/rules/project-todo.mdc` (`alwaysApply: true`).

## Reference Templates & Assets

- `skills/project-todo/SKILL.md` — Agent Skill specification & multi-agent anti-mixup workflow
- `configs/` — Clean reference templates for all 5 clients and Cursor `.mdc` rules

## CLI Usage

```bash
todo-cli create --project . --title "Implement feature X" --agent claude-backend
todo-cli create --project . --title "Confirm API schema" --status waiting --agent claude-backend
todo-cli list --project .
todo-cli claim --id <id> --agent codex-worker
todo-cli complete --id <id> --agent codex-worker
todo-cli delete --id <id> --agent claude-backend
todo-cli hook --client claude-code --project .
```
