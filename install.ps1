# Unified Windows installer / overwrite-upgrader entrypoint for Agent Todo.
# Works both from a local checkout (.\install.ps1) and piped directly from GitHub:
#   irm https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.ps1 | iex
$ErrorActionPreference = "Stop"

if (-not [string]::IsNullOrWhiteSpace($PSScriptRoot)) {
    $target = Join-Path $PSScriptRoot "scripts\install.ps1"
    if (Test-Path $target) {
        & $target @args
        exit $LASTEXITCODE
    }
}

$repo = if ($env:AGENT_TODO_REPO) { $env:AGENT_TODO_REPO } else { "kiss-kedaya/agent-todo" }
$scriptText = Invoke-RestMethod -Uri "https://raw.githubusercontent.com/$repo/main/scripts/install.ps1"
Invoke-Expression $scriptText
