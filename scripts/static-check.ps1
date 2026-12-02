[CmdletBinding()]
param()

$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot

Push-Location $repoRoot
$origCgo = $env:CGO_ENABLED
$origGoos = $env:GOOS
$origGoarch = $env:GOARCH

try {
    Write-Host "[1/6] Running frontend TypeScript check (tsc --noEmit)..."
    & pnpm --dir frontend exec tsc --noEmit
    if ($LASTEXITCODE -ne 0) { throw "tsc --noEmit failed with exit code $LASTEXITCODE" }

    Write-Host "[2/6] Running frontend production build (ensures frontend/dist exists for go:embed)..."
    & pnpm --dir frontend build
    if ($LASTEXITCODE -ne 0) { throw "pnpm --dir frontend build failed with exit code $LASTEXITCODE" }

    Write-Host "[3/6] Checking gofmt..."
    $unformatted = & gofmt -l .
    if ($LASTEXITCODE -ne 0) { throw "gofmt failed with exit code $LASTEXITCODE" }
    if ($unformatted) {
        $list = ($unformatted -join "`n")
        throw "Unformatted Go files detected:`n$list"
    }

    Write-Host "[4/6] Running go vet ./..."
    & go vet ./...
    if ($LASTEXITCODE -ne 0) { throw "go vet ./... failed with exit code $LASTEXITCODE" }

    Write-Host "[5/6] Running macOS cross-OS static check: CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go vet ./..."
    $env:CGO_ENABLED = "0"
    $env:GOOS = "darwin"
    $env:GOARCH = "arm64"
    & go vet ./...
    if ($LASTEXITCODE -ne 0) { throw "darwin go vet ./... failed with exit code $LASTEXITCODE" }

    Write-Host "[6/6] Running macOS cross-OS pure-Go build: ./internal/... ./cmd/todo-mcp ./cmd/todo-cli"
    & go build ./internal/... ./cmd/todo-mcp ./cmd/todo-cli
    if ($LASTEXITCODE -ne 0) { throw "darwin cross-build failed with exit code $LASTEXITCODE" }

    Write-Host "All static checks passed."
} finally {
    $env:CGO_ENABLED = $origCgo
    $env:GOOS = $origGoos
    $env:GOARCH = $origGoarch
    Pop-Location
}
