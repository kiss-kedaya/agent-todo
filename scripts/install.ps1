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
    [switch]$NoAddToPath,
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
if (-not $NoAddToPath -and $env:AGENT_TODO_NO_ADD_TO_PATH -and ($truthy -contains $env:AGENT_TODO_NO_ADD_TO_PATH.Trim().ToLowerInvariant())) { $NoAddToPath = $true }
if (-not $Json -and $env:AGENT_TODO_JSON -and ($truthy -contains $env:AGENT_TODO_JSON.Trim().ToLowerInvariant())) { $Json = $true }

$isPiped = [string]::IsNullOrWhiteSpace($PSCommandPath)
$customHome = -not [string]::IsNullOrWhiteSpace($HomeDir)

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
        $BinDir = Join-Path $env:LOCALAPPDATA "AgentTodo\bin"
    } else {
        $BinDir = Join-Path $HOME ".local\bin"
    }
}

$BinDir = [System.IO.Path]::GetFullPath($BinDir)
$cliBin = Join-Path $BinDir "todo-cli.exe"
$mcpBin = Join-Path $BinDir "todo-mcp.exe"
$desktopBin = Join-Path $BinDir "todo-desktop.exe"

$dataDir = if (-not [string]::IsNullOrWhiteSpace($env:APPDATA)) {
    Join-Path $env:APPDATA "AgentTodo"
} else {
    Join-Path $HOME ".agent-todo"
}
$manifestPath = Join-Path $dataDir "install-manifest.json"
$script:HotSwapped = New-Object System.Collections.Generic.List[string]
$script:VerifiedSha256 = ""
$script:InstallSource = if ($useGitHub) { "github-release" } else { "local-source" }

function Install-BinaryHotSwap([string]$SourcePath, [string]$DestPath, [string]$BinName) {
    $parent = Split-Path -Parent $DestPath
    if (-not (Test-Path $parent)) {
        New-Item -ItemType Directory -Force -Path $parent | Out-Null
    }

    # Best-effort cleanup of stale unlocked .old.* files from earlier hot-swaps.
    Get-ChildItem -Path $parent -Filter "$BinName.old.*" -ErrorAction SilentlyContinue | ForEach-Object {
        Remove-Item -Path $_.FullName -Force -ErrorAction SilentlyContinue
    }

    try {
        Copy-Item -Path $SourcePath -Destination $DestPath -Force -ErrorAction Stop
    } catch {
        # Binary is currently running (e.g. todo-mcp.exe inside an active AI client or
        # todo-desktop.exe sticky note). Rename aside instead of force-closing any client.
        $stamp = Get-Date -Format "yyyyMMddHHmmssfff"
        $aside = "$DestPath.old.$stamp"
        Move-Item -Path $DestPath -Destination $aside -Force -ErrorAction Stop
        Copy-Item -Path $SourcePath -Destination $DestPath -Force -ErrorAction Stop
        if (-not $script:HotSwapped.Contains($BinName)) {
            $script:HotSwapped.Add($BinName)
        }
        Write-Info "Hot-swapped running $BinName safely (previous image moved aside to $(Split-Path -Leaf $aside))"
    }
}

function Build-FromRepo([string]$SourceDir) {
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
        throw "Go toolchain not found on PATH. Install Go or download prebuilt binaries from https://github.com/$Repo/releases"
    }

    New-Item -ItemType Directory -Force -Path $BinDir | Out-Null
    $stageDir = Join-Path (Split-Path -Parent $BinDir) ".build-stage"
    if (Test-Path $stageDir) {
        Remove-Item -Path $stageDir -Recurse -Force -ErrorAction SilentlyContinue
    }
    New-Item -ItemType Directory -Force -Path $stageDir | Out-Null

    Push-Location $SourceDir
    try {
        $stageMcp = Join-Path $stageDir "todo-mcp.exe"
        $stageCli = Join-Path $stageDir "todo-cli.exe"
        $stageDesktop = Join-Path $stageDir "todo-desktop.exe"

        Write-Info "Building todo-mcp..."
        & go build -o $stageMcp ./cmd/todo-mcp
        if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/todo-mcp failed with exit code $LASTEXITCODE" }
        Install-BinaryHotSwap $stageMcp $mcpBin "todo-mcp.exe"

        Write-Info "Building todo-cli..."
        & go build -o $stageCli ./cmd/todo-cli
        if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/todo-cli failed with exit code $LASTEXITCODE" }
        Install-BinaryHotSwap $stageCli $cliBin "todo-cli.exe"

        $desktopPkg = Join-Path $SourceDir "cmd\todo-desktop"
        if (Test-Path $desktopPkg) {
            if ((Test-Path (Join-Path $SourceDir "wails.json")) -and (Get-Command wails -ErrorAction SilentlyContinue)) {
                Write-Info "Building todo-desktop via wails..."
                & wails build -o $stageDesktop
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

                Write-Info "Building todo-desktop..."
                & go build -tags "desktop,production" -ldflags "-w -s -H windowsgui" -o $stageDesktop ./cmd/todo-desktop
                if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/todo-desktop failed with exit code $LASTEXITCODE" }
            }
            Install-BinaryHotSwap $stageDesktop $desktopBin "todo-desktop.exe"
        }
    } finally {
        Pop-Location
        Remove-Item -Path $stageDir -Recurse -Force -ErrorAction SilentlyContinue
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
        $script:VerifiedSha256 = $actualHash
        $script:InstallSource = "github-release"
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
                Install-BinaryHotSwap $src $dst $binName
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
        $script:InstallSource = "github-source"
        Build-FromRepo $cloneDir
    } finally {
        Remove-Item -Path $cloneDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}

function Register-WindowsLaunchers {
    if ($customHome -or $DryRun -or -not (Test-Path $desktopBin)) {
        return
    }
    try {
        foreach ($alias in @("todo-desktop.exe", "agent-todo.exe")) {
            $regKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\App Paths\$alias"
            New-Item -Path $regKey -Force | Out-Null
            Set-ItemProperty -Path $regKey -Name "(Default)" -Value $desktopBin
            Set-ItemProperty -Path $regKey -Name "Path" -Value $BinDir
        }
        $startMenuDir = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs"
        if (Test-Path $startMenuDir) {
            $lnkPath = Join-Path $startMenuDir "Agent Todo.lnk"
            $wsh = New-Object -ComObject WScript.Shell
            $sc = $wsh.CreateShortcut($lnkPath)
            $sc.TargetPath = $desktopBin
            $sc.WorkingDirectory = $BinDir
            $sc.IconLocation = "$desktopBin,0"
            $sc.Description = "Agent Todo — Desktop Todo Sticky Note"
            $sc.Save()
        }
    } catch {
        Write-Info "Note: skipped optional Start Menu / App Paths registration ($($_.Exception.Message))"
    }
}

function Unregister-WindowsLaunchers {
    if ($customHome -or $DryRun) {
        return
    }
    foreach ($alias in @("todo-desktop.exe", "agent-todo.exe")) {
        $regKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\App Paths\$alias"
        if (Test-Path $regKey) {
            Remove-Item -Path $regKey -Recurse -Force -ErrorAction SilentlyContinue
        }
    }
    $lnkPath = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Agent Todo.lnk"
    if (Test-Path $lnkPath) {
        Remove-Item -Path $lnkPath -Force -ErrorAction SilentlyContinue
    }
}

function Write-InstallManifest([string]$InstalledVersion) {
    if ($customHome -or $DryRun -or $Uninstall) {
        return
    }
    try {
        New-Item -ItemType Directory -Force -Path $dataDir | Out-Null
        $manifestObj = [ordered]@{
            version      = $InstalledVersion
            repo         = $Repo
            source       = $script:InstallSource
            sha256       = $script:VerifiedSha256
            bin_dir      = $BinDir
            clients      = $Clients
            scope        = $Scope
            hot_swapped  = @($script:HotSwapped)
            installed_at = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
        }
        $jsonText = $manifestObj | ConvertTo-Json -Depth 4
        [System.IO.File]::WriteAllText($manifestPath, $jsonText + "`n", (New-Object System.Text.UTF8Encoding($false)))
    } catch {
        Write-Info "Note: could not write install-manifest.json ($($_.Exception.Message))"
    }
}

if (-not $Uninstall -and -not $SkipBuild) {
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
} elseif (-not $Uninstall -and $isLocalRepo) {
    $fallbackBin = Join-Path $repoRoot "bin"
    foreach ($binName in @("todo-cli.exe", "todo-mcp.exe", "todo-desktop.exe")) {
        $dst = Join-Path $BinDir $binName
        $src = Join-Path $fallbackBin $binName
        if ((-not (Test-Path $dst)) -and (Test-Path $src)) {
            Install-BinaryHotSwap $src $dst $binName
        }
    }
}

if (-not (Test-Path $cliBin)) {
    throw "todo-cli.exe not found at $cliBin"
}
if (-not $Uninstall -and -not (Test-Path $mcpBin)) {
    throw "todo-mcp.exe not found at $mcpBin"
}

$shouldAddToPath = (-not $Uninstall) -and (-not $DryRun) -and (-not $customHome) -and (-not $NoAddToPath) -and ($AddToPath -or $true)
if ($shouldAddToPath) {
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    $segments = @()
    if (-not [string]::IsNullOrWhiteSpace($userPath)) {
        $segments = $userPath.Split(";") | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
    }
    $already = $segments | Where-Object { $_.TrimEnd("\") -ieq $BinDir.TrimEnd("\") }
    if (-not $already) {
        $newPath = (($segments + $BinDir) -join ";")
        [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
        Write-Info "Added $BinDir to User PATH (new terminals pick up PATH automatically)."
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

if ($Uninstall) {
    Unregister-WindowsLaunchers
    if (-not $DryRun) {
        foreach ($binName in @("todo-desktop.exe", "todo-mcp.exe", "todo-cli.exe")) {
            $p = Join-Path $BinDir $binName
            if (Test-Path $p) {
                Remove-Item -Path $p -Force -ErrorAction SilentlyContinue
            }
        }
        if (Test-Path $manifestPath) {
            Remove-Item -Path $manifestPath -Force -ErrorAction SilentlyContinue
        }
    }
    if (-not $Json) {
        Write-Info ""
        Write-Info "Agent Todo uninstalled cleanly."
        Write-Info "Your todo database and preferences were preserved at: $dataDir"
    }
} else {
    Register-WindowsLaunchers

    $detectedVersion = ""
    try {
        $verJson = (& $cliBin version --json 2>$null | ConvertFrom-Json)
        if ($verJson -and $verJson.version) {
            $detectedVersion = [string]$verJson.version
        }
    } catch {
        $detectedVersion = ""
    }
    Write-InstallManifest $detectedVersion

    if (-not $Json) {
        Write-Info ""
        if ($detectedVersion) {
            Write-Info "Verified installed version: v$detectedVersion"
        }
        Write-Info "Preserved todo store & preferences: $dataDir"
        if (Test-Path $desktopBin) {
            Write-Info "Desktop sticky note: $desktopBin (Win+R -> todo-desktop, or Start Menu -> Agent Todo)"
        }
        if ($script:HotSwapped.Count -gt 0) {
            Write-Info "Hot-swapped active binaries without closing your client: $($script:HotSwapped -join ', ')"
            if ($script:HotSwapped.Contains("todo-desktop.exe")) {
                Write-Info "  -> Reopen Agent Todo from the system tray (right-click -> Quit, then relaunch) to load the updated UI."
            }
            if ($script:HotSwapped.Contains("todo-mcp.exe")) {
                Write-Info "  -> Restart or reconnect your AI client after finishing your current task to load the updated MCP server."
            }
        }
    }
}

if (-not $isPiped) {
    exit 0
}
