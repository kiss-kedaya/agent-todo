[CmdletBinding(PositionalBinding = $false)]
param(
    [string]$Clients = "all",
    [string]$Scope = "user",
    [string]$Project = "",
    [string]$BinDir = "",
    [switch]$DryRun,
    [switch]$Uninstall,
    [switch]$SkipBuild,
    [switch]$AddToPath,
    [switch]$Json,
    [Parameter(ValueFromRemainingArguments = $true)]
    [string[]]$ExtraArgs
)

$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
if ([string]::IsNullOrWhiteSpace($BinDir)) {
    if (-not [string]::IsNullOrWhiteSpace($env:LOCALAPPDATA)) {
        $BinDir = Join-Path $env:LOCALAPPDATA "KedayaTodo\bin"
    } else {
        $BinDir = Join-Path $HOME ".local\bin"
    }
}

$BinDir = [System.IO.Path]::GetFullPath($BinDir)
$cliBin = Join-Path $BinDir "todo-cli.exe"
$mcpBin = Join-Path $BinDir "todo-mcp.exe"
$desktopBin = Join-Path $BinDir "todo-desktop.exe"

if (-not $SkipBuild) {
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
        throw "Go toolchain not found on PATH. Install Go or pass -SkipBuild with prebuilt binaries in $BinDir."
    }

    New-Item -ItemType Directory -Force -Path $BinDir | Out-Null

    Push-Location $repoRoot
    try {
        Write-Host "Building todo-mcp -> $mcpBin"
        & go build -o $mcpBin ./cmd/todo-mcp
        if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/todo-mcp failed with exit code $LASTEXITCODE" }

        Write-Host "Building todo-cli -> $cliBin"
        & go build -o $cliBin ./cmd/todo-cli
        if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/todo-cli failed with exit code $LASTEXITCODE" }

        $desktopPkg = Join-Path $repoRoot "cmd\todo-desktop"
        if (Test-Path $desktopPkg) {
            if ((Test-Path (Join-Path $repoRoot "wails.json")) -and (Get-Command wails -ErrorAction SilentlyContinue)) {
                Write-Host "Building todo-desktop via wails -> $BinDir"
                & wails build -o $desktopBin
                if ($LASTEXITCODE -ne 0) { throw "wails build failed with exit code $LASTEXITCODE" }
            } else {
                $frontendDistIndex = Join-Path $repoRoot "frontend\dist\index.html"
                $frontendNodeModules = Join-Path $repoRoot "frontend\node_modules"
                if (Get-Command pnpm -ErrorAction SilentlyContinue) {
                    if (-not (Test-Path $frontendNodeModules)) {
                        Write-Host "Installing frontend dependencies..."
                        & pnpm --dir frontend install --frozen-lockfile
                        if ($LASTEXITCODE -ne 0) {
                            & pnpm --dir frontend install
                            if ($LASTEXITCODE -ne 0) { throw "pnpm --dir frontend install failed with exit code $LASTEXITCODE" }
                        }
                    }
                    Write-Host "Building frontend bundle..."
                    & pnpm --dir frontend build
                    if ($LASTEXITCODE -ne 0) { throw "pnpm --dir frontend build failed with exit code $LASTEXITCODE" }
                } elseif (-not (Test-Path $frontendDistIndex)) {
                    throw "pnpm not found on PATH and frontend/dist/index.html is missing. Install pnpm or run 'pnpm --dir frontend build' first."
                }

                Write-Host "Building todo-desktop -> $desktopBin"
                & go build -tags "desktop,production" -ldflags "-w -s -H windowsgui" -o $desktopBin ./cmd/todo-desktop
                if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/todo-desktop failed with exit code $LASTEXITCODE" }
            }
        }
    } finally {
        Pop-Location
    }
} else {
    $fallbackBin = Join-Path $repoRoot "bin"
    if ((-not (Test-Path $cliBin)) -and (Test-Path (Join-Path $fallbackBin "todo-cli.exe"))) {
        New-Item -ItemType Directory -Force -Path $BinDir | Out-Null
        Copy-Item (Join-Path $fallbackBin "todo-cli.exe") $cliBin -Force
    }
    if ((-not (Test-Path $mcpBin)) -and (Test-Path (Join-Path $fallbackBin "todo-mcp.exe"))) {
        New-Item -ItemType Directory -Force -Path $BinDir | Out-Null
        Copy-Item (Join-Path $fallbackBin "todo-mcp.exe") $mcpBin -Force
    }
}

if (-not (Test-Path $cliBin)) {
    throw "todo-cli.exe not found at $cliBin"
}
if (-not (Test-Path $mcpBin)) {
    throw "todo-mcp.exe not found at $mcpBin"
}

if ($AddToPath) {
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    $segments = @()
    if (-not [string]::IsNullOrWhiteSpace($userPath)) {
        $segments = $userPath.Split(";") | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
    }
    $already = $segments | Where-Object { $_.TrimEnd("\") -ieq $BinDir.TrimEnd("\") }
    if (-not $already) {
        $newPath = (($segments + $BinDir) -join ";")
        [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
        Write-Host "Added $BinDir to User PATH (restart terminal to pick up PATH changes)."
    }
}

$installArgs = @(
    "install",
    "--clients", $Clients,
    "--scope", $Scope,
    "--mcp-bin", $mcpBin,
    "--cli-bin", $cliBin
)
if (-not [string]::IsNullOrWhiteSpace($Project)) {
    $installArgs += @("--project", $Project)
}
if ($DryRun) {
    $installArgs += "--dry-run"
}
if ($Uninstall) {
    $installArgs += "--uninstall"
}
if ($Json) {
    $installArgs += "--json"
}
if ($ExtraArgs) {
    $installArgs += $ExtraArgs
}

& $cliBin @installArgs
exit $LASTEXITCODE
