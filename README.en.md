<div align="center">

# Agent Todo

**Cross-platform (macOS + Windows) Minimalist Desktop Todo Sticky Note · Multi-Agent Anti-Mixup Store · MCP / Skills / Precision Pre-Reply Hooks Suite**

[![Release](https://img.shields.io/github/v/release/kiss-kedaya/agent-todo?style=flat-square&color=b45309&label=Release)](https://github.com/kiss-kedaya/agent-todo/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/kiss-kedaya/agent-todo/ci.yml?branch=main&style=flat-square&label=CI)](https://github.com/kiss-kedaya/agent-todo/actions/workflows/ci.yml)
[![Platform](https://img.shields.io/badge/Platform-macOS%20%7C%20Windows-1f2937?style=flat-square)](https://github.com/kiss-kedaya/agent-todo/releases)
[![Clients](https://img.shields.io/badge/AI%20Clients-Claude%20%7C%20Codex%20%7C%20Gemini%20%7C%20Antigravity%20%7C%20Cursor-15803d?style=flat-square)](#supported-ai-clients)

[简体中文](./README.md) | **English** · [Agent Install Guide](./docs/INSTALL_AGENT.md) · [Download Releases](https://github.com/kiss-kedaya/agent-todo/releases/latest) · [Feedback / Issues](https://github.com/kiss-kedaya/agent-todo/issues)

<p>
  <a href="#visual-preview">Preview</a> |
  <a href="#install-overwrite-upgrade--uninstall">Install & Upgrade</a> |
  <a href="#core-highlights">Highlights</a> |
  <a href="#desktop-keyboard-shortcuts">Shortcuts</a> |
  <a href="#supported-ai-clients">AI Clients</a> |
  <a href="#changelog">Changelog</a>
</p>

</div>

---

## Visual Preview

<table>
  <tr>
    <td align="center" width="50%">
      <img src="./docs/screenshots/paper-timeline.png" alt="Warm Paper Sticky Note Timeline" width="380" />
      <br />
      <sub><b>Warm Paper Theme</b> · Daily timeline rail, anti-misclick status dropdown & one-click Copy ID</sub>
    </td>
    <td align="center" width="50%">
      <img src="./docs/screenshots/obsidian-timeline.png" alt="Obsidian Graphite Theme with Custom Dropdown" width="380" />
      <br />
      <sub><b>Obsidian Graphite Theme</b> · Bespoke popover dropdowns, Agent remarks & per-project filtering</sub>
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

## Install, Overwrite-Upgrade & Uninstall

> No Go, Node.js, or admin privileges required. Automatically downloads platform-specific prebuilt binaries from [GitHub Releases](https://github.com/kiss-kedaya/agent-todo/releases/latest), verifies **SHA256 checksums**, safely hot-swaps running binaries **without force-closing your active AI client**, and preserves your todo database, agent remarks, preferences, and all unrelated client configs.

### Option 1: Let Your AI Agent Install It (Recommended)

Paste this prompt into **Claude Code, Codex, Gemini CLI, Antigravity, or Cursor** on any Windows or macOS machine:

> Please install and configure Agent Todo: https://github.com/kiss-kedaya/agent-todo . Read README.en.md and docs/INSTALL_AGENT.md first, run the unified installer with SHA256 verification to set up the desktop sticky note, MCP server, Skill, and pre-response hooks, preserve all my existing configs, plugins, accounts, and chat history, and do not force-close my active AI client. Verify the installed version afterward and remind me what needs a restart.

See [docs/INSTALL_AGENT.md](./docs/INSTALL_AGENT.md) for the complete Agent-oriented install & upgrade specification.

### Overwrite-Upgrade / Check Config Only (via AI Agent)

> [!TIP]
> Already installed? Paste this into any AI Agent to safely overwrite-upgrade to the latest version while keeping your SQLite todo database, agent remarks, window preferences, and all unrelated configs intact:
>
> ```text
> Please overwrite-upgrade Agent Todo to the latest release: https://github.com/kiss-kedaya/agent-todo . Read README.en.md and docs/INSTALL_AGENT.md first, run the unified installer to upgrade in place, preserve my existing todo database, agent remarks, preferences, and all unrelated client configs, and do not force-close my active AI client. Verify the installed version afterward and remind me what needs a restart.
> ```
>
> **Already installed and just want your agent to inspect/repair configs without reinstalling**:
>
> ```text
> Agent Todo is already installed on my machine — do not re-download or reinstall it. Run the installed todo-cli version --json and todo-cli install --clients all --scope user --dry-run --json to verify MCP, Skill, and pre-response hook configs; only run todo-cli install --clients all --scope user if anything is missing or drifted, preserve all existing todos and configs, do not restart my active client, and report the verification result.
> ```

### Option 2: One-Line Terminal Install / Overwrite-Upgrade

**Windows (PowerShell)**:

```powershell
irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.ps1 | iex
```

**macOS / Linux (Terminal)**:

```bash
curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.sh | bash
```

> To also configure the current project scope (`<project>/.cursor/rules/project-todo.mdc`):
> - Windows: `$env:AGENT_TODO_SCOPE="both"; $env:AGENT_TODO_PROJECT="."; irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.ps1 | iex`
> - macOS / Linux: `curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.sh | bash -s -- --scope both --project .`
> - From a local checkout: `powershell -NoProfile -ExecutionPolicy Bypass -File .\install.ps1 -FromGitHub` (Windows) or `sh ./install.sh --from-github` (macOS / Linux).

### In-App Updates & Safe Uninstall

- **In-app updater**: Click `vX.Y.Z` / `新版本` in the sticky-note footer to pull verified GitHub Releases and relaunch cleanly via `--wait-pid`.
- **Version check**: Run `todo-cli version` (or `todo-cli version --json`) anytime to inspect the installed version, database path, and `install-manifest.json`.
- **Safe uninstall**: Run `powershell -NoProfile -ExecutionPolicy Bypass -File .\uninstall.ps1` (Windows) or `sh ./uninstall.sh` (macOS / Linux). Only removes `project-todo` entries, shortcuts, and binaries—**always preserves your local todo database (`todos.db`) and preferences**.

---

## Core Highlights

- **Minimalist Desktop Sticky Note (`todo-desktop`)**: Frameless Wails v2 + React + Tailwind v4 app featuring **native system tray** (Windows bottom-right tray / macOS menu bar with right-click quick toggles & live pending count tooltip), **single-instance wakeup** (re-launching surfaces the existing window cleanly), Warm Paper & Obsidian Graphite themes, always-on-top pinning, 3-step opacity (`100% / 90% / 78%`), and Mini Sticky Mode.
- **Anti-Misclick Status Dropdown + Cross-Project Move + Project Picker + Copy ID**: Project switcher footer supports adding new folders via native OS picker or manual path input (persisted in `desktop-prefs.json`). Bottom-left card menu lets you freely switch status (`open` / `waiting` / `in_progress` / `done`), claim/release ownership, or move a todo to another project right next to a one-click **Copy ID** button. Click any agent pill (or the top remark popover) to assign readable aliases shown across cards, filters, search, `@` autocomplete, and hooks—strictly isolated per project.
- **Precision Pre-Response Hooks (`todo-cli hook`)**: Always exits `0` without blocking replies. **Completely hides other agents' claimed todos**; shows each **unclaimed todo at most once per `(agent, todo, version)`** for context-aware self-claiming; reminds **only the owning agent** for claimed tasks—including cross-project recall of THIS agent's own claimed todos annotated with `[project: <name>]` while keeping other projects' unclaimed items hidden; enforces **strictly 1 trigger per user turn** in Antigravity (`invocationNum > 0` guard); stays read-only on `agents` and skips empty-workspace background tasks.
- **Immediate Requirement Capture Discipline**: Built into MCP `Instructions`, all 5 client Skills, and Cursor rules—guiding agents to record actionable requirements or confirmed plans immediately via `create_todo` (`waiting` when pending approval, `in_progress` when starting) so context compaction never drops work.
- **Multi-Agent Anti-Mixup Local Store**: Shared per-machine SQLite WAL store with OS advisory locks (`LockFileEx` / `Flock`), `BEGIN IMMEDIATE`, optimistic `version` CAS, immutable `created_by`, strict `owner_agent` guards, `agents` remarks table, and `todo_events` audit log.

---

## Desktop Keyboard Shortcuts

| Key | Action |
| :---: | --- |
| `N` | Focus inline `@agent` quick-create bar (supports matching Agent remarks & IDs) |
| `/` | Open and focus keyword search (matches ID, title, notes, creator/owner & Agent remarks) |
| `1` - `4` | Switch filter (`All` / `Incomplete` / `Waiting` / `Done`) |
| `T` | Toggle `Warm Paper` / `Obsidian Graphite` theme |
| `P` | Toggle always-on-top pin |
| `M` | Toggle Mini Sticky Mode |
| `?` | Open / close keyboard shortcuts cheat sheet |
| `Esc` | Close popover, clear search, or blur active input |
| `Ctrl/Cmd+Q` | Quit app completely (window close button tucks cleanly into system tray) |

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

`todo-mcp` exposes **10** stdio MCP tools: `list_todos`, `create_todo` (`open` / `waiting` / `in_progress`), `claim_todo`, `update_todo`, `complete_todo`, `reopen_todo`, `delete_todo`, `list_projects`, `list_agents`, and `set_agent_remark`.

```bash
todo-cli version --json
todo-cli create --project . --title "Implement streaming cache" --agent claude-backend
todo-cli create --project . --title "Confirm API schema" --status waiting --agent claude-backend
todo-cli list --project . --include-done
todo-cli claim --id <id> --agent codex-worker
todo-cli move --id <id> --project /path/to/target-repo --agent desktop:user --force
todo-cli complete --id <id> --agent codex-worker
todo-cli agents --project .
todo-cli agent-remark --agent <agent_id> --remark "Invoice Worker"
todo-cli agents --prune
todo-cli install --clients all --scope user --dry-run --json
todo-cli install --clients all --scope user --uninstall
```

<details>
<summary><strong>Expand data directories, installed files & environment variables</strong></summary>

| Name / Path | Description |
| --- | --- |
| `%LOCALAPPDATA%\AgentTodo\bin\` (Windows) | `todo-desktop.exe`, `todo-mcp.exe`, `todo-cli.exe` (auto-adds User PATH, `App Paths` & Start Menu shortcut) |
| `~/Applications/Agent Todo.app` & `~/.local/bin/` (macOS) | macOS desktop app bundle and CLI/MCP binaries |
| `%APPDATA%\AgentTodo\todos.db` (Windows) | Shared SQLite WAL database (preserved across upgrades and uninstalls) |
| `~/Library/Application Support/AgentTodo/todos.db` (macOS) | macOS shared SQLite WAL database (preserved across upgrades and uninstalls) |
| `<dataDir>/desktop-prefs.json` | Theme, always-on-top, opacity, mini mode & saved window bounds |
| `<dataDir>/install-manifest.json` | Installed version, SHA256 digest, timestamp & hot-swap status |
| `TODO_DB_PATH` / `TODO_AGENT_ID` | Override SQLite store path or caller `agent_id` |
| `AGENT_TODO_VERSION` / `AGENT_TODO_CLIENTS` / `AGENT_TODO_SCOPE` | Installer environment overrides for piped scripts |

</details>

---

## Changelog

### v0.1.9
- **One-Click Restart from Tray & Window**: Added "重新启动 Agent Todo" in both Windows & macOS system tray menus and the in-app update popover—automatically resolving hot-swapped `.old.*` binaries back to the newly installed executable and cleaning up stale `.old.*` files.
- **Native Multi-DPI Brand Icons (Windows PE + Taskbar + Tray + macOS `.icns`)**: Embedded Windows x64 PE `RT_GROUP_ICON` (ID=3 for Wails, Explorer, Taskbar & Start Menu), fixed DPI-matched tray/window icons and AND mask initialization, and bundled `AppIcon.icns` in macOS `Agent Todo.app`.
- **Pixel-Aligned Card Action Row**: Fixed inline baseline offset on the bottom-left status dropdown wrapper so status selector, Copy ID, and right-side action buttons align identically on one row.

### v0.1.8
- **Desktop Add-Project Picker & Cross-Project Todo Move**: Added native folder picker and manual path entry in the desktop project selector footer (persisted in `desktop-prefs.json`); added "Move to another project" in the card status menu alongside audited `todo-cli move` (relocates todo + audit events + owner's project association atomically).
- **Cross-Project Recall for Own Claimed Todos**: Pre-response hooks now recall incomplete todos owned by THIS agent even when filed under another project (annotated with `[project: <name>]`), while keeping other agents' items and other projects' unclaimed todos strictly hidden.
- **Config-Only Verification Prompt**: Added a ready-to-copy prompt in README & `docs/INSTALL_AGENT.md` for already-installed machines to inspect and repair client configs without reinstalling.

### v0.1.7
- **Dedicated Agent Install & Upgrade Guide (`docs/INSTALL_AGENT.md`)**: Ready-to-copy install & overwrite-upgrade prompts with explicit zero-disruption guardrails (never force-close the active client, preserve all data & configs, verify version afterward).
- **Zero-Disruption Unified Installer & Uninstaller**: Windows `install.ps1` safely hot-swaps locked running binaries (`todo-mcp.exe` / `todo-desktop.exe`), writes `install-manifest.json`, and registers `App Paths` + Start Menu shortcut; macOS/Linux `install.sh` uses atomic inode replacement; root `install.{ps1,sh}` and `uninstall.{ps1,sh}` entrypoints added.
- **Unified Version Reporting**: Shared `core.Version` across all 3 binaries with `todo-cli version [--json]` and `todo-mcp --version`.

### v0.1.6
- **Eliminated Agent ID Spam & Enforced Per-Project Isolation**: Hooks are strictly read-only on `agents`; desktop remark popover filters strictly to the current project with one-click delete & `todo-cli agents --prune`; normalized macOS `/var` symlinks and Windows 8.3 short paths.
- **Strict Single-Trigger Antigravity Hook**: Unconditional `invocationNum > 0` dedup prevents mid-turn repeats even when `initialNumSteps` advances; empty-workspace background tasks stay silent.

### v0.1.5
- **Precision Hook Routing**: Hides other agents' todos, offers unclaimed items once per session for context-aware self-claiming, reminds only the owning agent.
- **Agent Remarks, Anti-Misclick Status Dropdown & Copy ID**: Added `agents` table, MCP `list_agents`/`set_agent_remark`, status/ownership dropdown + Copy ID button on every card, and immediate requirement capture guidance.

---

## Build from Source

Because `frontend/embed.go` embeds `frontend/dist` at compile time (`//go:embed all:dist`), build the frontend bundle before running `go build` or `go test`:

```powershell
# Windows (PowerShell)
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\build-all.ps1
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\static-check.ps1
go test -race -count=1 ./...
```

```bash
# macOS / Linux (Bash)
pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend build
go test -race -count=1 ./...
```
