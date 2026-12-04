# Agent 安装与覆盖升级指南

适用于 **Antigravity、Claude Code、Codex、Gemini CLI、Cursor** 以及其他可以运行本地命令的 AI Agent。

## 执行边界与零破坏红线

在安装或覆盖升级 **Agent Todo** (`https://github.com/kiss-kedaya/agent-todo`) 时，必须严格遵守以下规则：

1. **绝不强制退出当前客户端**：严禁终止正在承载本次会话的 AI 客户端进程（Antigravity / Claude Code / Codex / Gemini CLI / Cursor），也不要强杀用户正在查看的桌面便签窗口。Windows 安装器对运行中的 `todo-mcp.exe` 与 `todo-desktop.exe` 会自动采用时间戳 rename-aside 安全热替换；macOS / Linux 采用原子 inode 替换。
2. **绝不覆盖或删除用户已有数据**：完整保留本地 SQLite 待办数据库（Windows：`%APPDATA%\AgentTodo\todos.db`；macOS：`~/Library/Application Support/AgentTodo/todos.db`）、Agent 自定义备注（`agents` 表）、窗口位置与主题偏好（`desktop-prefs.json`），以及所有无关的插件、MCP 服务、多账号、权限与聊天记录。
3. **免装 Go / Node，免管理员权限**：统一安装器优先从 GitHub Releases 下载对应系统与架构的预编译包并自动执行 **SHA256 校验**，仅在预编译包不可用时才回退源码构建；Windows 仅写入用户态 `HKCU` 注册表与开始菜单，不请求 UAC 管理员权限。
4. **不编造地址，不在当前对话发送测试提示**：仅从用户指定的仓库地址（`https://github.com/kiss-kedaya/agent-todo`）或本地源码目录安装。

---

## 方式一：从 GitHub 首次安装或覆盖升级（推荐）

覆盖升级与首次安装共用同一统一入口，脚本会自动拉取最新 Release、校验 SHA256、安全热替换运行中的二进制，并无损合并 5 大 AI 客户端的 MCP、Skill 与回复前 Hook 配置（同时保留 `.bak` 备份）。

- **Windows (PowerShell)**：
  ```powershell
  irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.ps1 | iex
  ```
- **macOS / Linux (Terminal)**：
  ```bash
  curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.sh | bash
  ```

> 如需同时配置当前项目作用域（写入 `<项目>/.cursor/rules/project-todo.mdc` 等）：
> - Windows：`$env:AGENT_TODO_SCOPE="both"; $env:AGENT_TODO_PROJECT="."; irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.ps1 | iex`
> - macOS / Linux：`curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.sh | bash -s -- --scope both --project .`

---

## 方式二：在已下载的本地目录安装或覆盖升级

1. 确认目录内存在 `go.mod` 与 `cmd/todo-cli`（属于 `github.com/kedaya/todo`）。
2. 执行根目录统一安装器：
   - **Windows (PowerShell)**：
     - 拉取最新 GitHub 预编译包覆盖安装（推荐，免编译）：
       ```powershell
       powershell -NoProfile -ExecutionPolicy Bypass -File .\install.ps1 -FromGitHub
       ```
     - 或从当前本地源码构建安装：
       ```powershell
       powershell -NoProfile -ExecutionPolicy Bypass -File .\install.ps1
       ```
   - **macOS / Linux**：
     - 拉取最新 GitHub 预编译包覆盖安装（推荐）：
       ```sh
       sh ./install.sh --from-github
       ```
     - 或从当前本地源码构建安装：
       ```sh
       sh ./install.sh
       ```

---

## 安装 / 覆盖升级后必做核对

执行完统一安装器后，按顺序核对以下两项：

1. **核对版本号与安装清单**：
   - Windows：`& "$env:LOCALAPPDATA\AgentTodo\bin\todo-cli.exe" version --json`
   - macOS / Linux：`"$HOME/.local/bin/todo-cli" version --json`
   - 核对返回的 `version` 与目标版本一致，且 `manifest_path`（`install-manifest.json`）已更新。
2. **核对 5 客户端幂等状态**：
   - Windows：`& "$env:LOCALAPPDATA\AgentTodo\bin\todo-cli.exe" install --clients all --scope user --dry-run --json`
   - macOS / Linux：`"$HOME/.local/bin/todo-cli" install --clients all --scope user --dry-run --json`
   - 确认输出中所有已配置项 `action` 均为 `unchanged`。

---

## 向用户汇报结果与重启提醒

核对完成后，简明告知用户版本号、安装路径、已保留的数据，并按生效时机给出重启提醒：

- **回复前 Hook 与 Skill**：**立刻生效**，下一轮对话无需重启。
- **桌面 Todo 小便签**：若用户当前未打开，可直接通过 `Win+R -> todo-desktop`（或开始菜单搜索 `Agent Todo` / macOS 打开 `~/Applications/Agent Todo.app`）启动；若已开着旧版窗口，提醒用户完成当前操作后从系统托盘右键「退出」再重开即可加载新版界面。
- **MCP 服务 (`todo-mcp`)**：若安装器提示 `todo-mcp` 已热替换，提醒用户在完成当前任务后重新打开客户端（或重载 MCP）以加载新版 MCP 服务，**不要强制关闭客户端**。
- **Codex 特别提示**：首次安装或更新 Hook 后，提醒用户在 Codex 内运行一次 `/hooks` 批准 `UserPromptSubmit`。

---

## 可以直接复制的提示词

### 全新安装（中文）

> 请帮我安装并配置 Agent Todo：https://github.com/kiss-kedaya/agent-todo 。先阅读 README 和 docs/INSTALL_AGENT.md，使用项目统一安装器拉取最新 Release（自动 SHA256 校验），帮我配好桌面便签、MCP、Skill 和回复前 Hook；保留我已有的其他配置、插件、多账号和聊天记录，不要强制退出当前客户端。安装后核对版本号并告诉我结果，需要重启时最后提醒我。

### 覆盖升级到最新版本（中文）

> 请帮我覆盖升级 Agent Todo 到最新版本：https://github.com/kiss-kedaya/agent-todo 。先阅读 README 和 docs/INSTALL_AGENT.md，使用项目统一安装器覆盖安装，保留已有待办数据库、Agent 备注、窗口偏好和其他客户端配置，不要强制退出当前客户端；安装后核对版本号并提醒我重启。

### 已安装免重装，仅检查并补全配置（中文）

> 我本机已经安装过 Agent Todo，不需要重新下载安装。请只用已安装的 `todo-cli` 检查版本号、核对当前客户端（以及全部已安装客户端）的 MCP、Skill 和回复前 Hook 是否配置完整；如果缺失或过期再运行 `todo-cli install --clients all --scope user` 无损补全，不要覆盖已有待办数据库和其他配置，也不要重启当前客户端，最后告诉我核对结果和版本号。

### Fresh Install / Overwrite Upgrade (English)

> Please install or overwrite-upgrade Agent Todo to the latest release: https://github.com/kiss-kedaya/agent-todo . Read README.en.md and docs/INSTALL_AGENT.md first, run the unified installer with SHA256 verification, preserve my existing todo database, agent remarks, preferences, and all unrelated client configs/plugins/accounts/chat history, and do not force-close my active AI client. Verify the installed version afterward and remind me what needs a restart.

### Already Installed — Check & Repair Config Only (English)

> Agent Todo is already installed on my machine — do not re-download or reinstall it. Run the installed `todo-cli version --json` and `todo-cli install --clients all --scope user --dry-run --json` to verify MCP, Skill, and pre-response hook configs; only run `todo-cli install --clients all --scope user` if anything is missing or drifted, preserve all existing todos and configs, do not restart my active client, and report the verification result.

若使用已下载的本地目录，将提示词中的 GitHub 链接替换为本地目录路径即可。

---

## 安全卸载

- **Windows (PowerShell)**：`powershell -NoProfile -ExecutionPolicy Bypass -File .\uninstall.ps1`（或 `irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/uninstall.ps1 | iex`）
- **macOS / Linux**：`sh ./uninstall.sh`（或 `curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/uninstall.sh | bash`）

卸载仅移除各 AI 客户端中的 `project-todo` MCP / Hook / Skill 条目、桌面快捷入口和程序二进制，**默认完整保留**本地待办数据库（`todos.db`）、偏好设置以及所有其他插件、账号与聊天记录。
