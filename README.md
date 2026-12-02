<div align="center">

# Agent Todo

**跨平台（macOS + Windows）极简质感桌面 Todo 小便签 · 多 Agent 防窜台协同引擎 · MCP / Skills / 回复前 Hooks 套件**

[![Release](https://img.shields.io/github/v/release/kiss-kedaya/agent-todo?style=flat-square&color=b45309&label=Release)](https://github.com/kiss-kedaya/agent-todo/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/kiss-kedaya/agent-todo/ci.yml?branch=main&style=flat-square&label=CI)](https://github.com/kiss-kedaya/agent-todo/actions/workflows/ci.yml)
[![Platform](https://img.shields.io/badge/Platform-macOS%20%7C%20Windows-1f2937?style=flat-square)](https://github.com/kiss-kedaya/agent-todo/releases)
[![Clients](https://img.shields.io/badge/AI%20Clients-Claude%20%7C%20Codex%20%7C%20Gemini%20%7C%20Antigravity%20%7C%20Cursor-15803d?style=flat-square)](#支持的主流-ai-客户端)

**简体中文** | [English](./README.en.md) · [下载预编译包](https://github.com/kiss-kedaya/agent-todo/releases/latest) · [提交反馈 / Issues](https://github.com/kiss-kedaya/agent-todo/issues)

</div>

---

## 界面一览

<table>
  <tr>
    <td align="center" width="50%">
      <img src="./docs/screenshots/paper-timeline.png" alt="Warm Paper 浅色暖纸便签时间轴" width="380" />
      <br />
      <sub><b>Warm Paper 暖纸浅色主题</b> · 按天时间轴、待确认高亮、已完成打勾划线变暗</sub>
    </td>
    <td align="center" width="50%">
      <img src="./docs/screenshots/obsidian-timeline.png" alt="Obsidian Graphite 暗黑石墨主题与自定义浮层" width="380" />
      <br />
      <sub><b>Obsidian Graphite 暗黑石墨主题</b> · 自定义通透下拉浮层与按 Agent 筛选</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="./docs/screenshots/update-popover.png" alt="GitHub 自动更新检测与一键拉取热更新浮层" width="380" />
      <br />
      <sub><b>GitHub 自动更新检测与热拉取</b> · 后台静默比对版本，SHA256 校验后一键更新重启</sub>
    </td>
    <td align="center" width="50%">
      <img src="./docs/screenshots/mini-mode.png" alt="迷你折叠便签条模式" width="360" />
      <br />
      <sub><b>迷你折叠便签模式（快捷键 <code>M</code>）</b> · 常驻桌面的轻量待办挂件与 <code>@agent</code> 快建</sub>
    </td>
  </tr>
</table>

---

## 一句话让 AI 从 GitHub 自动安装配置

在**任意新电脑（Windows 或 macOS）**上打开 **Claude Code、Codex、Gemini CLI、Antigravity 或 Cursor**，直接把下面这句话发给 AI 即可完成全套安装与无损配置（无需手动 clone，无需预先安装 Go 或 Node.js）：

> 请从 GitHub 安装并配置 https://github.com/kiss-kedaya/agent-todo ：阅读 https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/skills/project-todo/SKILL.md ，按当前系统运行对应的 GitHub 一键安装脚本，帮我配好桌面 Todo 小便签、MCP、Skill 和回复前 Hook（不要破坏我已有的配置）。

---

## 终端一行安装（直连 GitHub Releases）

脚本会自动从 [GitHub Releases](https://github.com/kiss-kedaya/agent-todo/releases/latest) 拉取对应系统与架构的预编译包，自动执行 **SHA256 校验**，安装桌面端与 CLI/MCP 二进制，并无损合并 5 大 AI 客户端配置（保留全部已有配置并自动生成 `.bak` 备份）：

### Windows (PowerShell)

```powershell
irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/scripts/install.ps1 | iex
```

同时配置当前项目目录（包含 `<项目>\.cursor\rules\project-todo.mdc`）：

```powershell
$env:AGENT_TODO_SCOPE="both"; $env:AGENT_TODO_PROJECT="."; irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/scripts/install.ps1 | iex
```

### macOS / Linux (Terminal)

```bash
curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/scripts/install.sh | bash
```

同时配置当前项目目录：

```bash
curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/scripts/install.sh | bash -s -- --scope both --project .
```

> **安装产物位置**：Windows 默认在 `%LOCALAPPDATA%\AgentTodo\bin\`（双击或运行 `todo-desktop.exe` 启动便签）；macOS 同时安装 `~/Applications/Agent Todo.app` 与 `~/.local/bin/todo-{cli,mcp,desktop}`。

---

## 为什么需要它

当多个 AI Agent 同时在多个终端和项目里干活时，最容易踩两个坑：
1. **聊完忘了确认 / 任务石沉大海**：AI 写好方案等你回复确认，忙起来切去别的窗口，第二天完全忘了这件事做没做。
2. **多 Agent 同项目窜台覆盖**：两个 Agent 同时推进同一个仓库，不知道谁写了哪条待办、谁在负责哪一项，互相抢活或错标完成。

**Agent Todo** 用一套本地零依赖闭环彻底解决这两个问题：
- **桌面极简时间轴便签 (`todo-desktop`)**：常驻桌面最前，支持**缩小/收起到系统托盘**（Windows 右下角托盘 / macOS 顶部状态栏，右键菜单快捷开关置顶/迷你/检查更新/退出，悬停显示未完成计数）与**单实例防重开自动唤出**；暖纸 / 暗黑石墨双主题、三档透明度、迷你折叠条、窗口位置与偏好自动记忆；清晰呈现每条待办的 **写入者**、**归属 Agent**、**创建时间**、**完成时间**，支持 `待确认 (waiting)` 与超时「久未确认」轻提示，已完成项自动打勾、划线并视觉变暗。
- **回复前非阻塞 Hooks (`todo-cli hook`)**：每次 AI 回复前自动扫描当前项目全部未完成 Todo 并注入提醒（恒定退出码 `0`，**只提醒不强行阻断回复**），优先高亮 `[WAIT]` 待确认任务，引导 AI 主动推进归属自己或未认领的待办。
- **多 Agent 防窜台本地存储**：本机共享 SQLite WAL 数据库 + OS 文件锁（Windows `LockFileEx` / macOS `Flock`）+ `BEGIN IMMEDIATE` + 乐观锁 `version` + 不可变 `created_by` + `owner_agent` 归属拦截 + `todo_events` 操作审计日志，高并发不丢单、不窜台。
- **内置 GitHub 更新检测与热拉取**：桌面端启动后静默检测 GitHub Releases 新版本，有更新时底栏轻点亮起 `新版本 vX.Y.Z`，点击可一键从 GitHub 拉取压缩包、校验 SHA256 并平滑替换重启（也可随时点击底栏版本号手动检测）。

---

## 桌面端交互与快捷键

| 快捷键 | 功能 |
| :---: | --- |
| `N` | 聚焦单行快速新建输入框（支持输入 `标题 @agent-id` 内联指定归属） |
| `/` | 展开并聚焦关键词搜索框（匹配标题、备注、写入者与归属 Agent） |
| `1` - `4` | 切换状态视图：`全部` / `未完成` / `待确认` / `已完成` |
| `T` | 切换 **Warm Paper（暖纸浅色）** / **Obsidian Graphite（暗黑石墨）** 主题 |
| `P` | 切换桌面窗口置顶 |
| `M` | 切换迷你折叠便签条模式 |
| `?` | 打开 / 关闭快捷键一览面板 |
| `Esc` | 关闭浮层、清空搜索或失焦 |

> **细节手感**：支持 4.5 秒延迟提交删除与 **悬停暂停撤销（Undo Toast）**、一键复制当前项目未完成 Markdown 清单给 AI 续跑、自定义无原生灰框浮层下拉菜单、以及底栏直达 [GitHub Issues](https://github.com/kiss-kedaya/agent-todo/issues) 反馈入口。

---

## 支持的主流 AI 客户端

| 客户端 | MCP 配置位置 | 回复前 Hook 机制 | Skill / Rule 位置 |
| --- | --- | --- | --- |
| **Claude Code** (`claude-code`) | `~/.claude.json` / `<项目>/.mcp.json` | `UserPromptSubmit` (`settings.json`) | `~/.claude/skills/project-todo/SKILL.md` |
| **Codex** (`codex`) | `~/.codex/config.toml` (`[mcp_servers.project-todo]`) | `UserPromptSubmit` (`hooks.json`) | `~/.codex/skills/` 与 `~/.agents/skills/` |
| **Gemini CLI** (`gemini-cli`) | `~/.gemini/settings.json` | `BeforeAgent` (`settings.json`, `5000ms`) | `~/.gemini/skills/` 与 `~/.agents/skills/` |
| **Antigravity** (`antigravity`) | `~/.gemini/config/mcp_config.json` / `<项目>/.agents/mcp_config.json` | 扁平 `PreInvocation` (`hooks.json`) | `~/.gemini/config/skills/` 与 `~/.agents/skills/` |
| **Cursor** (`cursor`) | `~/.cursor/mcp.json` | `sessionStart` + `beforeSubmitPrompt` (`hooks.json`) | `~/.cursor/skills/`、`<项目>/.cursor/rules/project-todo.mdc` |

**客户端说明**：
- **Codex**：首次安装或更新 Hook 后，在 Codex 内运行一次 `/hooks` 批准 `UserPromptSubmit` 即可生效。
- **无损合并保障**：所有 JSON（兼容 UTF-8 BOM）与 Codex `config.toml`（完整保留注释、`[model_providers.*]`、`[projects.*]`、`[hooks.state.*]` 等）均原子写入并留 `.bak` 备份；遇到语法损坏的配置文件会安全中止而不覆盖。

---

## MCP 工具与 CLI 速查

`todo-mcp` 通过 Stdio 暴露 8 个标准 MCP 工具：`list_todos`、`create_todo`（支持 `open` / `waiting` / `in_progress`）、`claim_todo`、`update_todo`、`complete_todo`、`reopen_todo`、`delete_todo`、`list_projects`。

命令行同样可直接操作同一本地数据库（Windows：`%APPDATA%\AgentTodo\todos.db`；macOS：`~/Library/Application Support/AgentTodo/todos.db`；支持 `TODO_DB_PATH` 覆写）：

```bash
# 创建待办 / 待确认项
todo-cli create --project . --title "实现流式响应缓存" --agent claude-backend
todo-cli create --project . --title "确认支付回调接口字段" --status waiting --agent claude-backend

# 列表、认领、完成、删除与审计
todo-cli list --project . --include-done
todo-cli claim --id <id> --agent codex-worker
todo-cli complete --id <id> --agent codex-worker
todo-cli events --id <id>

# 手动运行安装器 / 预览 / 卸载
todo-cli install --clients all --scope user --dry-run
todo-cli install --clients all --scope user --uninstall
```

---

## 本地源码构建

由于 `frontend/embed.go` 在编译期通过 `//go:embed all:dist` 嵌入前端静态资源，从源码构建前请先编译前端：

### Windows (PowerShell)

```powershell
# 一键编译前端 + todo-mcp + todo-cli + todo-desktop -> .\bin\
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\build-all.ps1

# 运行全量静态与 macOS 交叉检查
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

---

<div align="center">
  <sub>觉得顺手欢迎点 Star，遇到问题或有新点子欢迎直接提 <a href="https://github.com/kiss-kedaya/agent-todo/issues">GitHub Issues</a>。</sub>
</div>
