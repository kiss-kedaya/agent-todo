[CmdletBinding(PositionalBinding = $false)]
param(
    [string]$Clients = "",
    [string]$Scope = "",
    [string]$Project = "",
    [string]$BinDir = "",
    [string]$Repo = "",
    [string]$Version = "",
    [string]$HomeDir = "",
    [switch]$FromGitHub,
    [switch]$BuildFromSource,
    [switch]$DryRun,
    [switch]$Uninstall,
    [switch]$SkipBuild,
    [switch]$AddToPath,
    [switch]$Json,
    [Parameter(ValueFromRemainingArguments = $true)]
    [string[]]$ExtraArgs
)

$ErrorActionPreference = "Stop"

$truthy = @("1", "true", "yes", "on")
if ([string]::IsNullOrWhiteSpace($Clients)) {
    $Clients = if ($env:AGENT_TODO_CLIENTS) { $env:AGENT_TODO_CLIENTS } else { "all" }
}
if ([string]::IsNullOrWhiteSpace($Scope)) {
    $Scope = if ($env:AGENT_TODO_SCOPE) { $env:AGENT_TODO_SCOPE } else { "user" }
}
if ([string]::IsNullOrWhiteSpace($Project) -and $env:AGENT_TODO_PROJECT) { $Project = $env:AGENT_TODO_PROJECT }
if ([string]::IsNullOrWhiteSpace($BinDir) -and $env:AGENT_TODO_BIN_DIR) { $BinDir = $env:AGENT_TODO_BIN_DIR }
if ([string]::IsNullOrWhiteSpace($Repo)) {
    $Repo = if ($env:AGENT_TODO_REPO) { $env:AGENT_TODO_REPO } else { "kiss-kedaya/agent-todo" }
}
if ([string]::IsNullOrWhiteSpace($Version)) {
    $Version = if ($env:AGENT_TODO_VERSION) { $env:AGENT_TODO_VERSION } else { "latest" }
}
if ([string]::IsNullOrWhiteSpace($HomeDir) -and $env:AGENT_TODO_HOME) { $HomeDir = $env:AGENT_TODO_HOME }

if (-not $FromGitHub -and $env:AGENT_TODO_FROM_GITHUB -and ($truthy -contains $env:AGENT_TODO_FROM_GITHUB.Trim().ToLowerInvariant())) { $FromGitHub = $true }
if (-not $BuildFromSource -and $env:AGENT_TODO_BUILD_FROM_SOURCE -and ($truthy -contains $env:AGENT_TODO_BUILD_FROM_SOURCE.Trim().ToLowerInvariant())) { $BuildFromSource = $true }
if (-not $DryRun -and $env:AGENT_TODO_DRY_RUN -and ($truthy -contains $env:AGENT_TODO_DRY_RUN.Trim().ToLowerInvariant())) { $DryRun = $true }
if (-not $Uninstall -and $env:AGENT_TODO_UNINSTALL -and ($truthy -contains $env:AGENT_TODO_UNINSTALL.Trim().ToLowerInvariant())) { $Uninstall = $true }
if (-not $SkipBuild -and $env:AGENT_TODO_SKIP_BUILD -and ($truthy -contains $env:AGENT_TODO_SKIP_BUILD.Trim().ToLowerInvariant())) { $SkipBuild = $true }
if (-not $AddToPath -and $env:AGENT_TODO_ADD_TO_PATH -and ($truthy -contains $env:AGENT_TODO_ADD_TO_PATH.Trim().ToLowerInvariant())) { $AddToPath = $true }
if (-not $Json -and $env:AGENT_TODO_JSON -and ($truthy -contains $env:AGENT_TODO_JSON.Trim().ToLowerInvariant())) { $Json = $true }

$isPiped = [string]::IsNullOrWhiteSpace($PSCommandPath)

function Write-Info([string]$Message) {
    if (-not $Json) {
        Write-Host $Message
    }
}

$repoRoot = ""
$isLocalRepo = $false
if (-not [string]::IsNullOrWhiteSpace($PSScriptRoot)) {
    $candidateRoot = Split-Path -Parent $PSScriptRoot
    if ((Test-Path (Join-Path $candidateRoot "go.mod")) -and (Test-Path (Join-Path $candidateRoot "cmd\todo-cli"))) {
        $repoRoot = $candidateRoot
        $isLocalRepo = $true
    }
}

$useGitHub = $FromGitHub -or (-not $isLocalRepo)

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

function Build-FromRepo([string]$SourceDir) {
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
        throw "Go toolchain not found on PATH. Install Go or download prebuilt binaries from https://github.com/$Repo/releases"
    }

    New-Item -ItemType Directory -Force -Path $BinDir | Out-Null

    Push-Location $SourceDir
    try {
        Write-Info "Building todo-mcp -> $mcpBin"
        & go build -o $mcpBin ./cmd/todo-mcp
        if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/todo-mcp failed with exit code $LASTEXITCODE" }

        Write-Info "Building todo-cli -> $cliBin"
        & go build -o $cliBin ./cmd/todo-cli
        if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/todo-cli failed with exit code $LASTEXITCODE" }

        $desktopPkg = Join-Path $SourceDir "cmd\todo-desktop"
        if (Test-Path $desktopPkg) {
            if ((Test-Path (Join-Path $SourceDir "wails.json")) -and (Get-Command wails -ErrorAction SilentlyContinue)) {
                Write-Info "Building todo-desktop via wails -> $BinDir"
                & wails build -o $desktopBin
                if ($LASTEXITCODE -ne 0) { throw "wails build failed with exit code $LASTEXITCODE" }
            } else {
                $frontendDistIndex = Join-Path $SourceDir "frontend\dist\index.html"
                $frontendNodeModules = Join-Path $SourceDir "frontend\node_modules"
                if (Get-Command pnpm -ErrorAction SilentlyContinue) {
                    if (-not (Test-Path $frontendNodeModules)) {
                        Write-Info "Installing frontend dependencies..."
                        & pnpm --dir frontend install --frozen-lockfile
                        if ($LASTEXITCODE -ne 0) {
                            & pnpm --dir frontend install
                            if ($LASTEXITCODE -ne 0) { throw "pnpm --dir frontend install failed with exit code $LASTEXITCODE" }
                        }
                    }
                    Write-Info "Building frontend bundle..."
                    & pnpm --dir frontend build
                    if ($LASTEXITCODE -ne 0) { throw "pnpm --dir frontend build failed with exit code $LASTEXITCODE" }
                } elseif (-not (Test-Path $frontendDistIndex)) {
                    throw "pnpm not found on PATH and frontend/dist/index.html is missing."
                }

                Write-Info "Building todo-desktop -> $desktopBin"
                & go build -tags "desktop,production" -ldflags "-w -s -H windowsgui" -o $desktopBin ./cmd/todo-desktop
                if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/todo-desktop failed with exit code $LASTEXITCODE" }
            }
        }
    } finally {
        Pop-Location
    }
}

function Install-FromGitHubRelease {
    $curlCmd = Get-Command curl.exe -ErrorAction SilentlyContinue
    if (-not $curlCmd) {
        throw "curl.exe not found on PATH."
    }

    $baseUrl = if ($Version -eq "latest") {
        "https://github.com/$Repo/releases/latest/download"
    } else {
        $tag = if ($Version.StartsWith("v")) { $Version } else { "v$Version" }
        "https://github.com/$Repo/releases/download/$tag"
    }

    $assetName = "agent-todo-windows-amd64.zip"
    $stageRoot = Join-Path (Split-Path -Parent $BinDir) ".release-stage"
    if (Test-Path $stageRoot) {
        Remove-Item -Path $stageRoot -Recurse -Force -ErrorAction SilentlyContinue
    }
    New-Item -ItemType Directory -Force -Path $stageRoot | Out-Null

    try {
        $zipFile = Join-Path $stageRoot $assetName
        $checksumsFile = Join-Path $stageRoot "checksums.txt"

        Write-Info "Downloading $assetName from GitHub ($Repo @ $Version)..."
        & $curlCmd.Source -fsSL "$baseUrl/$assetName" -o $zipFile
        if ($LASTEXITCODE -ne 0) { throw "Failed to download $baseUrl/$assetName (curl exit $LASTEXITCODE)" }

        & $curlCmd.Source -fsSL "$baseUrl/checksums.txt" -o $checksumsFile
        if ($LASTEXITCODE -ne 0) { throw "Failed to download $baseUrl/checksums.txt (curl exit $LASTEXITCODE)" }

        $expectedHash = ""
        foreach ($line in (Get-Content -Path $checksumsFile)) {
            $trimmed = $line.Trim()
            if ($trimmed -match "^([0-9a-fA-F]{64})\s+\*?$([Regex]::Escape($assetName))$") {
                $expectedHash = $Matches[1].ToLowerInvariant()
                break
            }
        }
        if ([string]::IsNullOrWhiteSpace($expectedHash)) {
            throw "checksums.txt does not contain an entry for $assetName"
        }

        $actualHash = (Get-FileHash -Path $zipFile -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($actualHash -ne $expectedHash) {
            throw "SHA256 mismatch for ${assetName}: expected $expectedHash, got $actualHash"
        }
        Write-Info "SHA256 verified: $actualHash"

        $extractDir = Join-Path $stageRoot "extract"
        New-Item -ItemType Directory -Force -Path $extractDir | Out-Null

        $tarCmd = Get-Command tar.exe -ErrorAction SilentlyContinue
        if ($tarCmd) {
            & $tarCmd.Source -xf $zipFile -C $extractDir
            if ($LASTEXITCODE -ne 0) { throw "tar.exe extraction failed ($LASTEXITCODE)" }
        } else {
            Expand-Archive -Path $zipFile -DestinationPath $extractDir -Force
        }

        New-Item -ItemType Directory -Force -Path $BinDir | Out-Null
        foreach ($binName in @("todo-cli.exe", "todo-mcp.exe", "todo-desktop.exe")) {
            $src = Join-Path $extractDir $binName
            if (Test-Path $src) {
                $dst = Join-Path $BinDir $binName
                try {
                    Copy-Item -Path $src -Destination $dst -Force
                } catch {
                    if ($binName -eq "todo-desktop.exe") {
                        Write-Info "Warning: could not overwrite running todo-desktop.exe; close the sticky note and re-run to upgrade."
                    } else {
                        throw
                    }
                }
            }
        }
    } finally {
        Remove-Item -Path $stageRoot -Recurse -Force -ErrorAction SilentlyContinue
    }
}

function Install-FromGitHubSource {
    if (-not (Get-Command git -ErrorAction SilentlyContinue)) {
        throw "git not found on PATH for source build."
    }
    $cloneDir = Join-Path (Split-Path -Parent $BinDir) ".source-stage"
    if (Test-Path $cloneDir) {
        Remove-Item -Path $cloneDir -Recurse -Force -ErrorAction SilentlyContinue
    }
    try {
        $cloneUrl = "https://github.com/$Repo.git"
        Write-Info "Cloning $cloneUrl for source build..."
        if ($Version -ne "latest") {
            $tag = if ($Version.StartsWith("v")) { $Version } else { "v$Version" }
            & git clone --depth 1 --branch $tag $cloneUrl $cloneDir
        } else {
            & git clone --depth 1 $cloneUrl $cloneDir
        }
        if ($LASTEXITCODE -ne 0) { throw "git clone failed with exit code $LASTEXITCODE" }
        Build-FromRepo $cloneDir
    } finally {
        Remove-Item -Path $cloneDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}

if (-not $SkipBuild) {
    if ($useGitHub) {
        if ($BuildFromSource) {
            Install-FromGitHubSource
        } else {
            try {
                Install-FromGitHubRelease
            } catch {
                $releaseErr = $_.Exception.Message
                if ((Get-Command git -ErrorAction SilentlyContinue) -and (Get-Command go -ErrorAction SilentlyContinue)) {
                    Write-Info "Prebuilt GitHub Release download unavailable ($releaseErr); falling back to source build..."
                    Install-FromGitHubSource
                } else {
                    throw "Failed to install from GitHub Release (${Repo}): $releaseErr"
                }
            }
        }
    } else {
        Build-FromRepo $repoRoot
    }
} elseif ($isLocalRepo) {
    $fallbackBin = Join-Path $repoRoot "bin"
    foreach ($binName in @("todo-cli.exe", "todo-mcp.exe", "todo-desktop.exe")) {
        $dst = Join-Path $BinDir $binName
        $src = Join-Path $fallbackBin $binName
        if ((-not (Test-Path $dst)) -and (Test-Path $src)) {
            New-Item -ItemType Directory -Force -Path $BinDir | Out-Null
            Copy-Item -Path $src -Destination $dst -Force
        }
    }
}

if (-not (Test-Path $cliBin)) {
    throw "todo-cli.exe not found at $cliBin"
}
if (-not (Test-Path $mcpBin)) {
    throw "todo-mcp.exe not found at $mcpBin"
}

if ($AddToPath -and -not $DryRun) {
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    $segments = @()
    if (-not [string]::IsNullOrWhiteSpace($userPath)) {
        $segments = $userPath.Split(";") | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
    }
    $already = $segments | Where-Object { $_.TrimEnd("\") -ieq $BinDir.TrimEnd("\") }
    if (-not $already) {
        $newPath = (($segments + $BinDir) -join ";")
        [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
        Write-Info "Added $BinDir to User PATH (restart terminal to pick up PATH changes)."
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
if (-not [string]::IsNullOrWhiteSpace($HomeDir)) {
    $installArgs += @("--home", $HomeDir)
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
$exitCode = $LASTEXITCODE

if ($exitCode -ne 0) {
    if ($isPiped) {
        throw "todo-cli install exited with code $exitCode"
    }
    exit $exitCode
}

if (-not $Json -and -not $Uninstall -and (Test-Path $desktopBin)) {
    Write-Info ""
    Write-Info "Desktop sticky note installed at: $desktopBin"
    Write-Info "Launch anytime with: Start-Process `"$desktopBin`""
}

if (-not $isPiped) {
    exit 0
}
