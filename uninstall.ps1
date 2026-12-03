# Unified Windows uninstaller for Agent Todo.
# Removes only project-todo configs, hooks, skills, launchers, and binaries.
# Preserves your SQLite todo database (%APPDATA%\AgentTodo\todos.db), preferences,
# and all unrelated AI client configs, plugins, accounts, and chat history.
$ErrorActionPreference = "Stop"

if (-not [string]::IsNullOrWhiteSpace($PSScriptRoot)) {
    $target = Join-Path $PSScriptRoot "scripts\install.ps1"
    if (Test-Path $target) {
        & $target -Uninstall @args
        exit $LASTEXITCODE
    }
}

$env:AGENT_TODO_UNINSTALL = "1"
$repo = if ($env:AGENT_TODO_REPO) { $env:AGENT_TODO_REPO } else { "kiss-kedaya/agent-todo" }
$scriptText = Invoke-RestMethod -Uri "https://raw.githubusercontent.com/$repo/main/scripts/install.ps1"
Invoke-Expression $scriptText
