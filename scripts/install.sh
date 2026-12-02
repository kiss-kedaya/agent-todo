#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

CLIENTS="all"
SCOPE="user"
PROJECT=""
BIN_DIR="${HOME}/.local/bin"
DRY_RUN=0
UNINSTALL=0
SKIP_BUILD=0
AS_JSON=0
EXTRA_ARGS=()

while [[ $# -gt 0 ]]; do
  case "$1" in
    --clients)
      CLIENTS="$2"
      shift 2
      ;;
    --scope)
      SCOPE="$2"
      shift 2
      ;;
    --project)
      PROJECT="$2"
      shift 2
      ;;
    --bin-dir)
      BIN_DIR="$2"
      shift 2
      ;;
    --dry-run)
      DRY_RUN=1
      shift
      ;;
    --uninstall)
      UNINSTALL=1
      shift
      ;;
    --skip-build)
      SKIP_BUILD=1
      shift
      ;;
    --json)
      AS_JSON=1
      shift
      ;;
    *)
      EXTRA_ARGS+=("$1")
      shift
      ;;
  esac
done

mkdir -p "$BIN_DIR"
BIN_DIR="$(cd "$BIN_DIR" && pwd)"
CLI_BIN="${BIN_DIR}/todo-cli"
MCP_BIN="${BIN_DIR}/todo-mcp"
DESKTOP_BIN="${BIN_DIR}/todo-desktop"

if [[ "$SKIP_BUILD" -eq 0 ]]; then
  if ! command -v go >/dev/null 2>&1; then
    echo "error: go toolchain not found on PATH (pass --skip-build to use existing binaries in ${BIN_DIR})" >&2
    exit 1
  fi

  (
    cd "$REPO_ROOT"
    echo "Building todo-mcp -> ${MCP_BIN}"
    go build -o "$MCP_BIN" ./cmd/todo-mcp
    echo "Building todo-cli -> ${CLI_BIN}"
    go build -o "$CLI_BIN" ./cmd/todo-cli

    if [[ -d "${REPO_ROOT}/cmd/todo-desktop" ]]; then
      if [[ -f "${REPO_ROOT}/wails.json" ]] && command -v wails >/dev/null 2>&1; then
        echo "Building todo-desktop via wails -> ${BIN_DIR}"
        wails build -o "todo-desktop"
        if [[ -f "${REPO_ROOT}/build/bin/todo-desktop" ]]; then
          cp "${REPO_ROOT}/build/bin/todo-desktop" "$DESKTOP_BIN"
        elif [[ -d "${REPO_ROOT}/build/bin/todo-desktop.app" ]]; then
          rm -rf "${BIN_DIR}/todo-desktop.app"
          cp -R "${REPO_ROOT}/build/bin/todo-desktop.app" "${BIN_DIR}/todo-desktop.app"
        fi
      else
        if command -v pnpm >/dev/null 2>&1; then
          if [[ ! -d "${REPO_ROOT}/frontend/node_modules" ]]; then
            echo "Installing frontend dependencies..."
            pnpm --dir frontend install --frozen-lockfile || pnpm --dir frontend install
          fi
          echo "Building frontend bundle..."
          pnpm --dir frontend build
        elif [[ ! -f "${REPO_ROOT}/frontend/dist/index.html" ]]; then
          echo "error: pnpm not found on PATH and frontend/dist/index.html is missing; install pnpm or run 'pnpm --dir frontend build' first" >&2
          exit 1
        fi
        echo "Building todo-desktop -> ${DESKTOP_BIN}"
        go build -tags "desktop,production" -o "$DESKTOP_BIN" ./cmd/todo-desktop
      fi
    fi
  )
else
  if [[ ! -x "$CLI_BIN" && -x "${REPO_ROOT}/bin/todo-cli" ]]; then
    cp "${REPO_ROOT}/bin/todo-cli" "$CLI_BIN"
    chmod +x "$CLI_BIN"
  fi
  if [[ ! -x "$MCP_BIN" && -x "${REPO_ROOT}/bin/todo-mcp" ]]; then
    cp "${REPO_ROOT}/bin/todo-mcp" "$MCP_BIN"
    chmod +x "$MCP_BIN"
  fi
fi

if [[ ! -x "$CLI_BIN" ]]; then
  echo "error: todo-cli not found or not executable at ${CLI_BIN}" >&2
  exit 1
fi
if [[ ! -x "$MCP_BIN" ]]; then
  echo "error: todo-mcp not found or not executable at ${MCP_BIN}" >&2
  exit 1
fi

ARGS=(
  install
  --clients "$CLIENTS"
  --scope "$SCOPE"
  --mcp-bin "$MCP_BIN"
  --cli-bin "$CLI_BIN"
)

if [[ -n "$PROJECT" ]]; then
  ARGS+=(--project "$PROJECT")
fi
if [[ "$DRY_RUN" -eq 1 ]]; then
  ARGS+=(--dry-run)
fi
if [[ "$UNINSTALL" -eq 1 ]]; then
  ARGS+=(--uninstall)
fi
if [[ "$AS_JSON" -eq 1 ]]; then
  ARGS+=(--json)
fi
if [[ ${#EXTRA_ARGS[@]} -gt 0 ]]; then
  ARGS+=("${EXTRA_ARGS[@]}")
fi

exec "$CLI_BIN" "${ARGS[@]}"
