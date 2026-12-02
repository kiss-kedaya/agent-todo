[CmdletBinding()]
param(
    [switch]$SkipFrontendInstall
)

$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot
$binDir = Join-Path $repoRoot "bin"

Push-Location $repoRoot
try {
    if (-not (Get-Command pnpm -ErrorAction SilentlyContinue)) {
        throw "pnpm not found on PATH."
    }
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
        throw "go toolchain not found on PATH."
    }

    $nodeModules = Join-Path $repoRoot "frontend\node_modules"
    if (-not $SkipFrontendInstall -and -not (Test-Path $nodeModules)) {
        Write-Host "[1/5] Installing frontend dependencies..."
        & pnpm --dir frontend install
        if ($LASTEXITCODE -ne 0) { throw "pnpm --dir frontend install failed ($LASTEXITCODE)" }
    } else {
        Write-Host "[1/5] Frontend dependencies present, skipping install."
    }

    Write-Host "[2/5] Building frontend bundle..."
    & pnpm --dir frontend build
    if ($LASTEXITCODE -ne 0) { throw "pnpm --dir frontend build failed ($LASTEXITCODE)" }

    New-Item -ItemType Directory -Force -Path $binDir | Out-Null

    $mcpOut = Join-Path $binDir "todo-mcp.exe"
    Write-Host "[3/5] Building todo-mcp -> $mcpOut"
    & go build -o $mcpOut ./cmd/todo-mcp
    if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/todo-mcp failed ($LASTEXITCODE)" }

    $cliOut = Join-Path $binDir "todo-cli.exe"
    Write-Host "[4/5] Building todo-cli -> $cliOut"
    & go build -o $cliOut ./cmd/todo-cli
    if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/todo-cli failed ($LASTEXITCODE)" }

    $desktopOut = Join-Path $binDir "todo-desktop.exe"
    Write-Host "[5/5] Building todo-desktop -> $desktopOut"
    & go build -tags "desktop,production" -ldflags "-w -s -H windowsgui" -o $desktopOut ./cmd/todo-desktop
    if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/todo-desktop failed ($LASTEXITCODE)" }

    foreach ($artifact in @($mcpOut, $cliOut, $desktopOut)) {
        if (-not (Test-Path $artifact)) {
            throw "Missing expected build output: $artifact"
        }
        $item = Get-Item $artifact
        Write-Host ("Built {0} ({1:N0} bytes)" -f $item.FullName, $item.Length)
    }
} finally {
    Pop-Location
}
