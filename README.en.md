<div align="center">

# Agent Todo

**Cross-platform (macOS + Windows) Minimalist Desktop Todo Sticky Note · Multi-Agent Anti-Mixup Store · MCP / Skills / Pre-Reply Hooks Suite**

[![Release](https://img.shields.io/github/v/release/kiss-kedaya/agent-todo?style=flat-square&color=b45309&label=Release)](https://github.com/kiss-kedaya/agent-todo/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/kiss-kedaya/agent-todo/ci.yml?branch=main&style=flat-square&label=CI)](https://github.com/kiss-kedaya/agent-todo/actions/workflows/ci.yml)
[![Platform](https://img.shields.io/badge/Platform-macOS%20%7C%20Windows-1f2937?style=flat-square)](https://github.com/kiss-kedaya/agent-todo/releases)
[![Clients](https://img.shields.io/badge/AI%20Clients-Claude%20%7C%20Codex%20%7C%20Gemini%20%7C%20Antigravity%20%7C%20Cursor-15803d?style=flat-square)](#supported-ai-clients)

[简体中文](./README.md) | **English** · [Download Releases](https://github.com/kiss-kedaya/agent-todo/releases/latest) · [Feedback / Issues](https://github.com/kiss-kedaya/agent-todo/issues)

</div>

---

## Visual Preview

<table>
  <tr>
    <td align="center" width="50%">
      <img src="./docs/screenshots/paper-timeline.png" alt="Warm Paper Sticky Note Timeline" width="380" />
      <br />
      <sub><b>Warm Paper Theme</b> · Daily timeline rail, waiting alerts, completed check + strikethrough + dimmed state</sub>
    </td>
    <td align="center" width="50%">
      <img src="./docs/screenshots/obsidian-timeline.png" alt="Obsidian Graphite Theme with Custom Dropdown" width="380" />
      <br />
      <sub><b>Obsidian Graphite Theme</b> · Bespoke popover dropdowns & per-Agent filtering</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="./docs/screenshots/update-popover.png" alt="GitHub Update Detection & One-Click Pull Popover" width="380" />
      <br />
      <sub><b>Built-in GitHub Update Checker</b> · Silent release check + SHA256-verified in-app update & relaunch</sub>
    </td>
    <td align="center" width="50%">
      <img src="./docs/screenshots/mini-mode.png" alt="Mini Sticky Mode" width="360" />
      <br />
      <sub><b>Mini Sticky Mode (<code>M</code>)</b> · Always-on-top compact desktop widget with inline <code>@agent</code> quick-create</sub>
    </td>
  </tr>
</table>

---

## One-Sentence AI Install Prompt (Direct from GitHub)

Paste this into **Claude Code, Codex, Gemini CLI, Antigravity, or Cursor** on any fresh Windows or macOS machine—no manual clone, Go, or Node.js required:

> Install and configure https://github.com/kiss-kedaya/agent-todo : read https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/skills/project-todo/SKILL.md and run the GitHub one-line installer for my OS to set up the desktop Todo sticky note, MCP server, Skill, and pre-response hooks without overwriting existing configs.

---

## One-Line Terminal Install (Direct from GitHub Releases)

Automatically fetches the platform archive from [GitHub Releases](https://github.com/kiss-kedaya/agent-todo/releases/latest), verifies its **SHA256 checksum**, installs `todo-desktop`, `todo-mcp`, and `todo-cli`, and non-destructively merges configurations for all 5 AI clients (preserving existing configs with timestamped `.bak` backups):

### Windows (PowerShell)

```powershell
irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/scripts/install.ps1 | iex
```

Install for both user and current project scope (also writes `<project>\.cursor\rules\project-todo.mdc`):

```powershell
$env:AGENT_TODO_SCOPE="both"; $env:AGENT_TODO_PROJECT="."; irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/scripts/install.ps1 | iex
```

### macOS / Linux (Terminal)

```bash
curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/scripts/install.sh | bash
```

Install for both user and current project scope:

```bash
curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/scripts/install.sh | bash -s -- --scope both --project .
```

> **Installed Paths**: Windows installs to `%LOCALAPPDATA%\AgentTodo\bin\` (`todo-desktop.exe`); macOS installs both `~/Applications/Agent Todo.app` and `~/.local/bin/todo-{cli,mcp,desktop}`.

---

## Core Highlights

- **Minimalist Desktop Sticky Note (`todo-desktop`)**: Frameless Wails v2 + React + Tailwind v4 app featuring **native system tray** (Windows bottom-right tray / macOS menu bar with right-click quick toggles & live pending count tooltip), **single-instance wakeup** (re-launching surfaces the existing window cleanly), Warm Paper & Obsidian Graphite themes, always-on-top pinning, 3-step window opacity (`100% / 90% / 78%`), Mini Sticky Mode, automatic window bounds & preference persistence, bespoke popover selectors, and left status accent rails.
- **Timeline with Anti-Forgetting `waiting` State**: Daily-grouped chronological timeline displaying explicit `created_by`, `owner_agent`, `created_at`, and `completed_at` fields. Highlights stale `waiting` items so forgotten confirmations surface immediately; completed items feature checkmark, strikethrough, and dimmed styling.
- **Multi-Agent Anti-Mixup Local Store**: Shared per-machine SQLite WAL database (`%APPDATA%\AgentTodo\todos.db` on Windows, `~/Library/Application Support/AgentTodo/todos.db` on macOS, or `TODO_DB_PATH`) with OS advisory locks (`LockFileEx` / `Flock`), `BEGIN IMMEDIATE`, optimistic `version` CAS, immutable `created_by`, strict `owner_agent` guards, and a `todo_events` audit log.
- **Non-Blocking Pre-Response Hooks (`todo-cli hook`)**: Inspects all incomplete project todos before every AI reply and injects structured reminders (highlighting `[WAIT]` tasks) while always exiting `0` so replies are never forcefully blocked.
- **Built-in GitHub Release Updater**: Silently checks GitHub Releases on startup and supports manual checking from the footer version badge. When an update is available, pull the verified archive directly from GitHub, check SHA256, swap binaries safely, and relaunch in one click.

---

## Desktop Keyboard Shortcuts

| Key | Action |
| :---: | --- |
| `N` | Focus inline `@agent` quick-create bar (`Title @agent-id`) |
| `/` | Open and focus keyword search filter |
| `1` - `4` | Switch filter (`All` / `Incomplete` / `Waiting` / `Done`) |
| `T` | Toggle `Warm Paper` / `Obsidian Graphite` theme |
| `P` | Toggle always-on-top pin |
| `M` | Toggle Mini Sticky Mode |
| `?` | Open / close keyboard shortcuts cheat sheet |
| `Esc` | Close popover, clear search, or blur active input |

---

## Supported AI Clients

| Client | MCP Config | Pre-Response Hook | Skill / Rule |
| --- | --- | --- | --- |
| `claude-code` | `~/.claude.json` / `<proj>/.mcp.json` | `UserPromptSubmit` (`settings.json`) | `~/.claude/skills/project-todo/SKILL.md` |
| `codex` | `~/.codex/config.toml` (`[mcp_servers.project-todo]`) | `UserPromptSubmit` (`hooks.json`) | `~/.codex/skills/` & `~/.agents/skills/` |
| `gemini-cli` | `~/.gemini/settings.json` | `BeforeAgent` (`settings.json`, `5000ms`) | `~/.gemini/skills/` & `~/.agents/skills/` |
| `antigravity` | `~/.gemini/config/mcp_config.json` / `<proj>/.agents/mcp_config.json` | Flat `PreInvocation` (`hooks.json`) | `~/.gemini/config/skills/` & `~/.agents/skills/` |
| `cursor` | `~/.cursor/mcp.json` | `sessionStart` + `beforeSubmitPrompt` (`hooks.json`) | `~/.cursor/skills/`, `<proj>/.cursor/rules/project-todo.mdc` |

- **Codex Note**: After installing or updating hooks, run `/hooks` once inside Codex to trust the `UserPromptSubmit` entry.
- **Non-Destructive Merge**: Existing JSON files (including UTF-8 BOM) and Codex `config.toml` comments/sections are preserved atomically with `.bak` backups; malformed config files abort safely without overwriting.

---

## MCP Tools & CLI Usage

`todo-mcp` exposes 8 stdio MCP tools: `list_todos`, `create_todo` (`open` / `waiting` / `in_progress`), `claim_todo`, `update_todo`, `complete_todo`, `reopen_todo`, `delete_todo`, and `list_projects`.

```bash
todo-cli create --project . --title "Implement streaming cache" --agent claude-backend
todo-cli create --project . --title "Confirm API schema" --status waiting --agent claude-backend
todo-cli list --project . --include-done
todo-cli claim --id <id> --agent codex-worker
todo-cli complete --id <id> --agent codex-worker
todo-cli install --clients all --scope user --dry-run
todo-cli install --clients all --scope user --uninstall
```

---

## Build from Source

Because `frontend/embed.go` embeds `frontend/dist` at compile time (`//go:embed all:dist`), build the frontend bundle before running `go build` or `go test`:

### Windows (PowerShell)

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\build-all.ps1
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\static-check.ps1
```

### macOS / Linux (Bash)

```bash
pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend build
go build -o ./bin/todo-mcp ./cmd/todo-mcp
go build -o ./bin/todo-cli ./cmd/todo-cli
CGO_ENABLED=1 CGO_LDFLAGS="-framework UniformTypeIdentifiers" go build -tags "desktop,production" -o ./bin/todo-desktop ./cmd/todo-desktop
go test -race ./...
```
