<div align="center">

# Agent Todo

**跨平台（macOS + Windows）极简质感桌面 Todo 小便签 · 多 Agent 防窜台协同引擎 · MCP / Skills / 精准回复前 Hooks 套件**

[![Release](https://img.shields.io/github/v/release/kiss-kedaya/agent-todo?style=flat-square&color=b45309&label=Release)](https://github.com/kiss-kedaya/agent-todo/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/kiss-kedaya/agent-todo/ci.yml?branch=main&style=flat-square&label=CI)](https://github.com/kiss-kedaya/agent-todo/actions/workflows/ci.yml)
[![Platform](https://img.shields.io/badge/Platform-macOS%20%7C%20Windows-1f2937?style=flat-square)](https://github.com/kiss-kedaya/agent-todo/releases)
[![Clients](https://img.shields.io/badge/AI%20Clients-Claude%20%7C%20Codex%20%7C%20Gemini%20%7C%20Antigravity%20%7C%20Cursor-15803d?style=flat-square)](#支持的主流-ai-客户端)

**简体中文** | [English](./README.en.md) · [Agent 安装指南](./docs/INSTALL_AGENT.md) · [下载预编译包](https://github.com/kiss-kedaya/agent-todo/releases/latest) · [提交反馈 / Issues](https://github.com/kiss-kedaya/agent-todo/issues)

<p>
  <a href="#界面一览">界面一览</a> |
  <a href="#安装覆盖升级与卸载">安装与升级</a> |
  <a href="#为什么需要它">核心特性</a> |
  <a href="#桌面端交互与快捷键">快捷键</a> |
  <a href="#支持的主流-ai-客户端">AI 客户端</a> |
  <a href="#更新日志">更新日志</a>
</p>

</div>

---

## 界面一览

<table>
  <tr>
    <td align="center" width="50%">
      <img src="./docs/screenshots/paper-timeline.png" alt="Warm Paper 浅色暖纸便签时间轴" width="380" />
      <br />
      <sub><b>Warm Paper 暖纸浅色主题</b> · 按天时间轴、待确认高亮、防误触状态下拉框与一键复制 ID</sub>
    </td>
    <td align="center" width="50%">
      <img src="./docs/screenshots/obsidian-timeline.png" alt="Obsidian Graphite 暗黑石墨主题与自定义浮层" width="380" />
      <br />
      <sub><b>Obsidian Graphite 暗黑石墨主题</b> · 自定义通透下拉浮层、Agent 备注与按项目筛选</sub>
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
      <sub><b>迷你折叠便签模式（快捷键 <code>M</code>）</b> · 常驻桌面的轻量待办挂件与 <code>@agent</code> 中文备注快建</sub>
    </td>
  </tr>
</table>

---

## 安装、覆盖升级与卸载

> 免装 Go / Node.js，免管理员权限。自动从 [GitHub Releases](https://github.com/kiss-kedaya/agent-todo/releases/latest) 下载对应平台预编译包并执行 **SHA256 校验**；运行中的二进制自动安全热替换，**不强制关闭当前 AI 客户端**，完整保留本地待办数据库、Agent 备注、偏好设置与所有第三方配置。

### 方式一：发给 AI Agent 自动安装（推荐）

在**任意 Windows 或 macOS 电脑**上打开 **Claude Code、Codex、Gemini CLI、Antigravity 或 Cursor**，直接发送下方提示词即可：

> 请帮我安装并配置 Agent Todo：https://github.com/kiss-kedaya/agent-todo 。先阅读 README 和 docs/INSTALL_AGENT.md，使用项目统一安装器拉取最新 Release（自动 SHA256 校验），帮我配好桌面便签、MCP、Skill 和回复前 Hook；保留我已有的其他配置、插件、多账号和聊天记录，不要强制退出当前客户端。安装后核对版本号并告诉我结果，需要重启时最后提醒我。

详细执行约束与核对清单见 [Agent 安装与覆盖升级指南](docs/INSTALL_AGENT.md)。

### 覆盖升级 / 仅检查配置（发给 AI Agent）

> [!TIP]
> 已安装旧版本时，直接把下面提示词发给任意 AI Agent 即可一键覆盖升级到最新版——完整保留 `todos.db` 待办记录、Agent 备注、窗口偏好及其他客户端配置，不会强制关闭正在对话的客户端：
>
> ```text
> 请帮我覆盖升级 Agent Todo 到最新版本：https://github.com/kiss-kedaya/agent-todo 。先阅读 README 和 docs/INSTALL_AGENT.md，使用项目统一安装器覆盖安装，保留已有待办数据库、Agent 备注、窗口偏好和其他客户端配置，不要强制退出当前客户端；安装后核对版本号并提醒我重启。
> ```
>
> **已经安装好、只想让 Agent 免重装直接检查并补全配置**：
>
> ```text
> 我本机已经安装过 Agent Todo，不需要重新下载安装。请只用已安装的 todo-cli 检查版本号、核对 MCP、Skill 和回复前 Hook 是否配置完整；如果缺失或过期再运行 todo-cli install --clients all --scope user 无损补全，不要覆盖已有待办数据库和其他配置，也不要重启当前客户端，最后告诉我核对结果和版本号。
> ```

### 方式二：终端一行安装 / 覆盖升级

**Windows (PowerShell)**：

```powershell
irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.ps1 | iex
```

**macOS / Linux (Terminal)**：

```bash
curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.sh | bash
```

> 同时配置当前项目作用域（额外写入 `<项目>/.cursor/rules/project-todo.mdc`）：
> - Windows：`$env:AGENT_TODO_SCOPE="both"; $env:AGENT_TODO_PROJECT="."; irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.ps1 | iex`
> - macOS / Linux：`curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.sh | bash -s -- --scope both --project .`
> - 本地克隆目录也可直接运行：`powershell -NoProfile -ExecutionPolicy Bypass -File .\install.ps1 -FromGitHub`（Windows）或 `sh ./install.sh --from-github`（macOS / Linux）。

### 应用内更新与安全卸载

- **应用内一键热更新**：点击桌面便签左下角 `新版本 vX.Y.Z`（或随时点版本号检查更新），自动拉取 GitHub Release、校验 SHA256 并通过 `--wait-pid` 平滑替换重启。
- **版本核对**：随时运行 `todo-cli version`（或 `todo-cli version --json`）查看当前安装版本、数据库位置与 `install-manifest.json`。
- **安全卸载**：运行 `powershell -NoProfile -ExecutionPolicy Bypass -File .\uninstall.ps1`（Windows）或 `sh ./uninstall.sh`（macOS / Linux），也可直接远程执行 `irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/uninstall.ps1 | iex` / `curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/uninstall.sh | bash`。卸载仅移除 `project-todo` 配置、Hook、Skill 与二进制，**默认完整保留本地待办数据库与偏好设置**。

---

## 为什么需要它

当多个 AI Agent 同时在多个终端和项目里干活时，最容易踩三个坑：
1. **聊完忘了确认 / 上下文压缩丢需求**：AI 刚收到需求或写好方案等你拍板，还没落盘就压缩上下文或切去别的窗口，回头彻底忘掉。
2. **多 Agent 同项目窜台与 Hook 刷屏**：两个 Agent 同时推进同一个仓库，不知道谁负责哪条；Hook 每轮把别人的任务灌进当前会话，还把上下文搞混。
3. **满屏 UUID 分不清谁是谁、手滑误点完成**：只看到 `antigravity:6b0be260-...` 根本记不住对应哪件事，卡片直点按钮还容易误触改状态。

**Agent Todo** 用一套本地零依赖闭环彻底解决这些问题：
- **桌面极简时间轴便签 (`todo-desktop`)**：常驻桌面最前，支持**缩小/收起到系统托盘**（Windows 右下角托盘 / macOS 顶部状态栏，悬停显示未完成数）与**单实例防重开唤出**；暖纸 / 暗黑石墨双主题、三档透明度、迷你折叠条、窗口位置自动记忆；项目下拉框支持**原生选择文件夹或手动输入路径添加新项目**；卡片左下角采用**防误触状态、归属与跨项目移动下拉菜单**（自由切换「待办 / 待确认 / 进行中 / 已完成」、接管/释放或「移至其他项目」）+ **一键「复制 ID」**（粘贴 `td_...` 即可让任意 Agent 接手）；点击卡片上的 Agent 标签或顶部弹窗即可设置**可读备注**（全链路联动卡片、筛选、`@` 中文联想与 Hook 提示），且严格按当前项目隔离。
- **精准防混淆回复前 Hooks (`todo-cli hook`)**：恒定退出码 `0` 不阻断回复；**彻底隐藏其他 Agent 已认领的待办**；**未认领待办按 `(agent, todo, version)` 每会话仅提示 1 次**供对照上下文自主认领（不认领则后续零打扰）；**已认领待办只提醒归属 Agent**（并自动跨项目召回当前 Agent 自己认领的未完成项、标注 `[project: <项目名>]` 防漏），且 Antigravity `PreInvocation` 优先按 `invocationNum > 0` 锁死**单轮工具循环严格最多触发 1 次**；Hook 纯只读不刷库，无工作区内部任务静默跳过。
- **收到/确认需求即刻落 Todo 规范**：内置到 MCP `Instructions`、5 客户端 `SKILL.md` 与 Cursor 规则中，引导 AI 收到新需求或用户确认方案时第一时间调用 `create_todo` 落盘（待拍板标 `waiting`，直接开工标 `in_progress`），防压缩遗忘。
- **多 Agent 防窜台本地存储**：本机共享 SQLite WAL 数据库 + OS 文件锁（Windows `LockFileEx` / macOS `Flock`）+ `BEGIN IMMEDIATE` + 乐观锁 `version` + 不可变 `created_by` + `owner_agent` 归属拦截 + `agents` 备注表 + `todo_events` 操作审计日志。

---

## 桌面端交互与快捷键

| 快捷键 | 功能 |
| :---: | --- |
| `N` | 聚焦单行快速新建输入框（支持输入 `标题 @备注或agent-id` 内联指定归属，支持中文备注联想） |
| `/` | 展开并聚焦关键词搜索框（匹配 ID、标题、备注、写入者/归属 Agent 及 Agent 备注） |
| `1` - `4` | 切换状态视图：`全部` / `未完成` / `待确认` / `已完成` |
| `T` | 切换 **Warm Paper（暖纸浅色）** / **Obsidian Graphite（暗黑石墨）** 主题 |
| `P` | 切换桌面窗口置顶 |
| `M` | 切换迷你折叠便签条模式 |
| `?` | 打开 / 关闭快捷键一览面板 |
| `Esc` | 关闭浮层、清空搜索或失焦 |
| `Ctrl/Cmd+Q` | 彻底退出应用（点击窗口关闭按钮默认收起到系统托盘） |

---

## 支持的主流 AI 客户端

| 客户端 | MCP 配置位置 | 回复前 Hook 机制 | Skill / Rule 位置 |
| --- | --- | --- | --- |
| **Claude Code** (`claude-code`) | `~/.claude.json` / `<项目>/.mcp.json` | `UserPromptSubmit` (`settings.json`) | `~/.claude/skills/project-todo/SKILL.md` |
| **Codex** (`codex`) | `~/.codex/config.toml` (`[mcp_servers.project-todo]`) | `UserPromptSubmit` (`hooks.json`) | `~/.codex/skills/` 与 `~/.agents/skills/` |
| **Gemini CLI** (`gemini-cli`) | `~/.gemini/settings.json` | `BeforeAgent` (`settings.json`, `5000ms`) | `~/.gemini/skills/` 与 `~/.agents/skills/` |
| **Antigravity** (`antigravity`) | `~/.gemini/config/mcp_config.json` / `<项目>/.agents/mcp_config.json` | 扁平 `PreInvocation` (`hooks.json`) | `~/.gemini/config/skills/` 与 `~/.agents/skills/` |
| **Cursor** (`cursor`) | `~/.cursor/mcp.json` | `sessionStart` + `beforeSubmitPrompt` (`hooks.json`) | `~/.cursor/skills/`、`<项目>/.cursor/rules/project-todo.mdc` |

- **Codex**：首次安装或更新 Hook 后，在 Codex 内运行一次 `/hooks` 批准 `UserPromptSubmit` 即可生效。
- **无损合并保障**：所有 JSON（兼容 UTF-8 BOM）与 Codex `config.toml`（完整保留注释、`[model_providers.*]`、`[projects.*]`、`[hooks.state.*]` 等）均原子写入并留 `.bak` 备份；遇到语法损坏的配置文件会安全中止而不覆盖。

---

## MCP 工具与 CLI 速查

`todo-mcp` 通过 Stdio 暴露 **10 个**标准 MCP 工具：`list_todos`、`create_todo`（支持 `open` / `waiting` / `in_progress`）、`claim_todo`、`update_todo`、`complete_todo`、`reopen_todo`、`delete_todo`、`list_projects`、`list_agents`、`set_agent_remark`。

```bash
# 核对版本与安装清单
todo-cli version
todo-cli version --json

# 创建待办 / 待确认项
todo-cli create --project . --title "实现流式响应缓存" --agent claude-backend
todo-cli create --project . --title "确认支付回调接口字段" --status waiting --agent claude-backend

# 列表、认领、跨项目移动、完成与审计
todo-cli list --project . --include-done
todo-cli claim --id <id> --agent codex-worker
todo-cli move --id <id> --project /path/to/target-repo --agent desktop:user --force
todo-cli complete --id <id> --agent codex-worker
todo-cli events --id <id>

# 管理 Agent 备注与清理无关联噪声记录
todo-cli agents --project .
todo-cli agent-remark --agent <agent_id> --remark "发票对接"
todo-cli agents --prune

# 手动运行安装器 / 幂等预览 / 卸载
todo-cli install --clients all --scope user --dry-run --json
todo-cli install --clients all --scope user --uninstall
```

<details>
<summary><strong>展开查看数据目录、安装产物与环境变量说明</strong></summary>

| 名称 / 路径 | 说明 |
| --- | --- |
| `%LOCALAPPDATA%\AgentTodo\bin\` (Windows) | `todo-desktop.exe`、`todo-mcp.exe`、`todo-cli.exe` 安装目录（自动写入 User PATH 与 `App Paths` + 开始菜单 `Agent Todo.lnk`） |
| `~/Applications/Agent Todo.app` & `~/.local/bin/` (macOS) | macOS 桌面应用包与 CLI/MCP 二进制目录 |
| `%APPDATA%\AgentTodo\todos.db` (Windows) | 共享 SQLite WAL 待办数据库（升级与卸载均完整保留） |
| `~/Library/Application Support/AgentTodo/todos.db` (macOS) | macOS 共享 SQLite WAL 待办数据库（升级与卸载均完整保留） |
| `<数据目录>/desktop-prefs.json` | 桌面主题、置顶、透明度、迷你模式与窗口坐标记忆 |
| `<数据目录>/install-manifest.json` | 统一安装器写入的版本、SHA256、安装时间与热替换清单 |
| `<数据目录>/hook-dedup/` | 每会话轻量去重状态（单轮去重与未认领单次提醒记录） |
| `TODO_DB_PATH` | 自定义 SQLite 数据库文件路径 |
| `TODO_AGENT_ID` | 显式覆盖当前进程使用的 `agent_id` |
| `AGENT_TODO_VERSION` / `AGENT_TODO_CLIENTS` / `AGENT_TODO_SCOPE` | 安装器环境变量覆写（用于管道一键脚本定制版本、客户端或作用域） |

</details>

---

## 更新日志

### v0.1.9
- **托盘 & 窗口内一键重新启动**：Windows / macOS 系统托盘右键菜单与桌面端版本更新浮层均新增「重新启动 Agent Todo」，热更新替换二进制后点击即可优雅重启并加载新版本，同时自动清理 `.old.*` 残留文件。
- **双端高 DPI 品牌图标**：内嵌 Windows PE `RT_GROUP_ICON` 资源（ID=3，Wails/任务栏/Alt+Tab/资源管理器/开始菜单原生识别），修复任务栏默认空白图标与托盘掩码问题，并同步为 macOS `.app` 打包 `AppIcon.icns`。
- **卡片底部操作栏像素级对齐**：修复状态下拉容器行内基线撑高偏差，使左下角状态下拉、复制 ID 与右侧工具按钮严格齐平在同一行。

### v0.1.8
- **桌面端添加项目目录 & 跨项目移动待办**：项目切换下拉框底部新增原生「选择项目文件夹…」与「输入路径」入口（持久化至 `desktop-prefs.json` 的 `savedProjects`）；卡片左下角状态菜单新增「移至其他项目」，并同步新增带事务审计的 `todo-cli move` 命令，自动迁移历史事件并更新归属 Agent 所在项目。
- **跨项目已认领待办防静默**：回复前 Hook 新增跨项目召回**当前 Agent 自己认领**的未完成待办（带 `[project: <项目名>]` 标注），避免跨目录或建错项目时漏提醒，同时继续严格隐藏其他 Agent 与其他项目的未认领待办。
- **已安装免重装核对提示词**：补充「仅检查并无损补全配置」一句话提示词，方便在不重装的前提下快速体检多客户端配置。

### v0.1.7
- **Agent 专用安装/覆盖升级指南 (`docs/INSTALL_AGENT.md`)**：参照社区最佳实践提供专给 AI Agent 执行的安装、覆盖升级、版本核对与安全卸载手册，补充「全新安装」与「覆盖升级」双提示词。
- **统一安装器零报错热替换**：Windows `install.ps1` 支持对运行中 `todo-mcp.exe` / `todo-desktop.exe` 自动 rename-aside 热替换、写入 `install-manifest.json` 并注册 `App Paths`（`Win+R -> todo-desktop`）与开始菜单快捷方式；macOS / Linux `install.sh` 采用原子 inode 替换防 `ETXTBSY`；根目录同步提供 `install.{ps1,sh}` 与 `uninstall.{ps1,sh}`。
- **三端统一版本号**：新增 `todo-cli version [--json]` 与 `todo-mcp --version`，三端统一读取注入的 `core.Version`。

### v0.1.6
- **根治 Agent 标识泛滥与按项目隔离**：Hook 改为纯只读不刷库，只有真正创建/认领/更新过待办的 Agent 才登记；桌面端「Agent 备注」严格按当前项目过滤，支持一键删除冗余 Agent 与 `todo-cli agents --prune`；统一通过 `core.ResolveProjectKey` 对齐 macOS `/var` 软链与 Windows 8.3 短路径。
- **锁死 Antigravity 单轮只触发 1 次**：优先按 `invocationNum > 0` 无条件拦截同轮重复 `PreInvocation`，空工作区内部任务直接静默跳过。

### v0.1.5
- **精准 Hook 路由防混淆**：彻底隐藏其他 Agent 的待办，未认领待办每会话仅提示 1 次供按上下文自主认领，已认领待办仅提醒归属 Agent。
- **Agent 备注管理 & 卡片交互升级**：新增 `agents` 表、MCP `list_agents` / `set_agent_remark`、桌面端卡片/弹窗/筛选/`@` 中文备注联想；卡片左下角替换为防误触状态与归属下拉菜单 + 一键「复制 ID」；强化「收到/确认需求即刻落 Todo」规范。

<details>
<summary><strong>查看更早版本 (v0.1.1 - v0.1.4)</strong></summary>

- **v0.1.4**：新增 Windows 右下角原生托盘与 macOS 顶部状态栏托盘、单实例防重开自动唤出前置、`--wait-pid` 安全热更新重启、默认回退最近活跃项目。
- **v0.1.3**：对齐 Antigravity 全局 Skill 路径至 `~/.gemini/config/skills/project-todo/SKILL.md`，新增 camelCase `hookEventName` 解析。
- **v0.1.2**：正式更名为 **Agent Todo**，统一平台目录与 `Agent Todo.app`，补齐中英文双语 README 与高保真界面截图。
- **v0.1.1**：首个跨平台完整发行版，支持 Wails v2 暖纸/暗黑双主题桌面便签、SQLite WAL 多 Agent 协同、5 大 AI 客户端无损安装器与 GitHub Release 自动更新。

</details>

---

## 本地源码构建

由于 `frontend/embed.go` 在编译期嵌入 `frontend/dist`（`//go:embed all:dist`），执行 `go build` 或 `go test` 前需先构建前端产物：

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

---

## 协议与反馈

- **问题反馈 / 建议**：[GitHub Issues](https://github.com/kiss-kedaya/agent-todo/issues)（提交时建议附上 `todo-cli version` 输出与操作系统版本）
