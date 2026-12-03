#!/usr/bin/env bash
set -euo pipefail

SCRIPT_SOURCE="${BASH_SOURCE[0]:-}"
REPO_ROOT=""
IS_LOCAL_REPO=0
if [[ -n "$SCRIPT_SOURCE" && -f "$SCRIPT_SOURCE" ]]; then
  SCRIPT_DIR="$(cd "$(dirname "$SCRIPT_SOURCE")" && pwd)"
  CANDIDATE_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
  if [[ -f "${CANDIDATE_ROOT}/go.mod" && -d "${CANDIDATE_ROOT}/cmd/todo-cli" ]]; then
    REPO_ROOT="$CANDIDATE_ROOT"
    IS_LOCAL_REPO=1
  fi
fi

is_truthy() {
  case "$(printf '%s' "${1:-}" | tr '[:upper:]' '[:lower:]')" in
    1|true|yes|on) return 0 ;;
    *) return 1 ;;
  esac
}

CLIENTS="${AGENT_TODO_CLIENTS:-all}"
SCOPE="${AGENT_TODO_SCOPE:-user}"
PROJECT="${AGENT_TODO_PROJECT:-}"
BIN_DIR="${AGENT_TODO_BIN_DIR:-${HOME}/.local/bin}"
REPO="${AGENT_TODO_REPO:-kiss-kedaya/agent-todo}"
VERSION="${AGENT_TODO_VERSION:-latest}"
HOME_DIR="${AGENT_TODO_HOME:-}"
FROM_GITHUB=0
BUILD_FROM_SOURCE=0
DRY_RUN=0
UNINSTALL=0
SKIP_BUILD=0
AS_JSON=0
EXTRA_ARGS=()

is_truthy "${AGENT_TODO_FROM_GITHUB:-}" && FROM_GITHUB=1
is_truthy "${AGENT_TODO_BUILD_FROM_SOURCE:-}" && BUILD_FROM_SOURCE=1
is_truthy "${AGENT_TODO_DRY_RUN:-}" && DRY_RUN=1
is_truthy "${AGENT_TODO_UNINSTALL:-}" && UNINSTALL=1
is_truthy "${AGENT_TODO_SKIP_BUILD:-}" && SKIP_BUILD=1
is_truthy "${AGENT_TODO_JSON:-}" && AS_JSON=1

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
    --repo)
      REPO="$2"
      shift 2
      ;;
    --version)
      VERSION="$2"
      shift 2
      ;;
    --home)
      HOME_DIR="$2"
      shift 2
      ;;
    --from-github)
      FROM_GITHUB=1
      shift
      ;;
    --build-from-source)
      BUILD_FROM_SOURCE=1
      shift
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

log_info() {
  if [[ "$AS_JSON" -eq 0 ]]; then
    echo "$@"
  fi
}

USE_GITHUB=0
if [[ "$FROM_GITHUB" -eq 1 || "$IS_LOCAL_REPO" -eq 0 ]]; then
  USE_GITHUB=1
fi

mkdir -p "$BIN_DIR"
BIN_DIR="$(cd "$BIN_DIR" && pwd)"
CLI_BIN="${BIN_DIR}/todo-cli"
MCP_BIN="${BIN_DIR}/todo-mcp"
DESKTOP_BIN="${BIN_DIR}/todo-desktop"

TARGET_HOME="${HOME_DIR:-$HOME}"
if [[ "$(uname -s)" == "Darwin" ]]; then
  DATA_DIR="${TARGET_HOME}/Library/Application Support/AgentTodo"
else
  DATA_DIR="${XDG_DATA_HOME:-${TARGET_HOME}/.local/share}/agent-todo"
fi
MANIFEST_PATH="${DATA_DIR}/install-manifest.json"
VERIFIED_SHA256=""
INSTALL_SOURCE="local-source"
[[ "$USE_GITHUB" -eq 1 ]] && INSTALL_SOURCE="github-release"

# Atomically swap a binary via a sibling temp file + mv -f so running processes
# (such as todo-mcp inside an active AI client) never fail with ETXTBSY and are
# never forcefully terminated.
install_binary_atomic() {
  local src="$1"
  local dst="$2"
  local tmp="${dst}.new.$$"
  cp "$src" "$tmp"
  chmod +x "$tmp"
  mv -f "$tmp" "$dst"
}

build_from_repo() {
  local src_dir="$1"
  if ! command -v go >/dev/null 2>&1; then
    echo "error: go toolchain not found on PATH (pass --skip-build or use prebuilt GitHub Releases)" >&2
    exit 1
  fi

  local stage_dir
  stage_dir="$(mktemp -d)"
  trap 'rm -rf "$stage_dir"' RETURN

  (
    cd "$src_dir"
    log_info "Building todo-mcp -> ${MCP_BIN}"
    go build -o "${stage_dir}/todo-mcp" ./cmd/todo-mcp
    install_binary_atomic "${stage_dir}/todo-mcp" "$MCP_BIN"

    log_info "Building todo-cli -> ${CLI_BIN}"
    go build -o "${stage_dir}/todo-cli" ./cmd/todo-cli
    install_binary_atomic "${stage_dir}/todo-cli" "$CLI_BIN"

    if [[ -d "${src_dir}/cmd/todo-desktop" ]]; then
      if [[ -f "${src_dir}/wails.json" ]] && command -v wails >/dev/null 2>&1; then
        log_info "Building todo-desktop via wails -> ${BIN_DIR}"
        wails build -o "todo-desktop"
        if [[ -f "${src_dir}/build/bin/todo-desktop" ]]; then
          install_binary_atomic "${src_dir}/build/bin/todo-desktop" "$DESKTOP_BIN"
        elif [[ -d "${src_dir}/build/bin/todo-desktop.app" ]]; then
          rm -rf "${BIN_DIR}/todo-desktop.app"
          cp -R "${src_dir}/build/bin/todo-desktop.app" "${BIN_DIR}/todo-desktop.app"
        fi
      else
        if command -v pnpm >/dev/null 2>&1; then
          if [[ ! -d "${src_dir}/frontend/node_modules" ]]; then
            log_info "Installing frontend dependencies..."
            pnpm --dir frontend install --frozen-lockfile || pnpm --dir frontend install
          fi
          log_info "Building frontend bundle..."
          pnpm --dir frontend build
        elif [[ ! -f "${src_dir}/frontend/dist/index.html" ]]; then
          echo "error: pnpm not found on PATH and frontend/dist/index.html is missing; install pnpm or use prebuilt GitHub Releases" >&2
          exit 1
        fi
        log_info "Building todo-desktop -> ${DESKTOP_BIN}"
        if [[ "$(uname -s)" == "Darwin" ]]; then
          CGO_ENABLED=1 CGO_LDFLAGS="${CGO_LDFLAGS:-} -framework UniformTypeIdentifiers" \
            go build -tags "desktop,production" -o "${stage_dir}/todo-desktop" ./cmd/todo-desktop
        else
          go build -tags "desktop,production" -o "${stage_dir}/todo-desktop" ./cmd/todo-desktop
        fi
        install_binary_atomic "${stage_dir}/todo-desktop" "$DESKTOP_BIN"
      fi
    fi
  )
}

verify_sha256() {
  local file_path="$1"
  local expected="$2"
  local actual=""
  if command -v shasum >/dev/null 2>&1; then
    actual="$(shasum -a 256 "$file_path" | awk '{print $1}')"
  elif command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "$file_path" | awk '{print $1}')"
  else
    echo "error: neither shasum nor sha256sum found to verify download" >&2
    return 1
  fi
  if [[ "$actual" != "$expected" ]]; then
    echo "error: SHA256 mismatch for $(basename "$file_path"): expected ${expected}, got ${actual}" >&2
    return 1
  fi
  VERIFIED_SHA256="$actual"
  log_info "SHA256 verified: ${actual}"
}

install_from_github_release() {
  local os_raw arch_raw os_name arch_name base_url tag asset_name tmp_dir archive_path checksums_path expected_hash
  os_raw="$(uname -s)"
  arch_raw="$(uname -m)"

  case "$os_raw" in
    Darwin) os_name="darwin" ;;
    Linux)  os_name="linux" ;;
    *)
      echo "unsupported OS for prebuilt release: ${os_raw}" >&2
      return 1
      ;;
  esac

  case "$arch_raw" in
    arm64|aarch64) arch_name="arm64" ;;
    x86_64|amd64)  arch_name="amd64" ;;
    *)
      echo "unsupported arch for prebuilt release: ${arch_raw}" >&2
      return 1
      ;;
  esac

  if [[ "$VERSION" == "latest" ]]; then
    base_url="https://github.com/${REPO}/releases/latest/download"
  else
    tag="$VERSION"
    [[ "$tag" == v* ]] || tag="v${tag}"
    base_url="https://github.com/${REPO}/releases/download/${tag}"
  fi

  asset_name="agent-todo-${os_name}-${arch_name}.tar.gz"
  tmp_dir="$(mktemp -d)"
  trap 'rm -rf "$tmp_dir"' RETURN

  archive_path="${tmp_dir}/${asset_name}"
  checksums_path="${tmp_dir}/checksums.txt"

  log_info "Downloading ${asset_name} from GitHub (${REPO} @ ${VERSION})..."
  curl -fsSL "${base_url}/${asset_name}" -o "$archive_path" || return 1
  curl -fsSL "${base_url}/checksums.txt" -o "$checksums_path" || return 1

  expected_hash="$(awk -v name="$asset_name" '$2 == name || $2 == ("*" name) { print $1; exit }' "$checksums_path")"
  if [[ -z "$expected_hash" ]]; then
    echo "error: checksums.txt missing entry for ${asset_name}" >&2
    return 1
  fi
  verify_sha256 "$archive_path" "$expected_hash"

  mkdir -p "${tmp_dir}/extract"
  tar -xzf "$archive_path" -C "${tmp_dir}/extract"

  for bin_name in todo-cli todo-mcp todo-desktop; do
    if [[ -f "${tmp_dir}/extract/${bin_name}" ]]; then
      install_binary_atomic "${tmp_dir}/extract/${bin_name}" "${BIN_DIR}/${bin_name}"
    fi
  done

  if [[ "$os_name" == "darwin" && -d "${tmp_dir}/extract/Agent Todo.app" ]]; then
    local app_target_dir="${TARGET_HOME}/Applications"
    local app_stage="${app_target_dir}/.Agent Todo.app.new.$$"
    mkdir -p "$app_target_dir"
    rm -rf "$app_stage"
    cp -R "${tmp_dir}/extract/Agent Todo.app" "$app_stage"
    xattr -dr com.apple.quarantine "$app_stage" 2>/dev/null || true
    rm -rf "${app_target_dir}/Agent Todo.app"
    mv "$app_stage" "${app_target_dir}/Agent Todo.app"
    log_info "Installed macOS app bundle: ${app_target_dir}/Agent Todo.app"
  fi

  INSTALL_SOURCE="github-release"
  return 0
}

install_from_github_source() {
  if ! command -v git >/dev/null 2>&1; then
    echo "error: git not found on PATH for source fallback build" >&2
    exit 1
  fi
  local tmp_clone
  tmp_clone="$(mktemp -d)"
  trap 'rm -rf "$tmp_clone"' RETURN
  local clone_url="https://github.com/${REPO}.git"
  log_info "Cloning ${clone_url} for source build..."
  if [[ "$VERSION" != "latest" ]]; then
    local tag="$VERSION"
    [[ "$tag" == v* ]] || tag="v${tag}"
    git clone --depth 1 --branch "$tag" "$clone_url" "$tmp_clone"
  else
    git clone --depth 1 "$clone_url" "$tmp_clone"
  fi
  INSTALL_SOURCE="github-source"
  build_from_repo "$tmp_clone"
}

write_manifest() {
  local installed_ver="$1"
  if [[ -n "$HOME_DIR" || "$DRY_RUN" -eq 1 || "$UNINSTALL" -eq 1 ]]; then
    return 0
  fi
  mkdir -p "$DATA_DIR"
  local ts
  ts="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  cat > "$MANIFEST_PATH" <<EOF
{
  "version": "${installed_ver}",
  "repo": "${REPO}",
  "source": "${INSTALL_SOURCE}",
  "sha256": "${VERIFIED_SHA256}",
  "bin_dir": "${BIN_DIR}",
  "clients": "${CLIENTS}",
  "scope": "${SCOPE}",
  "installed_at": "${ts}"
}
EOF
}

if [[ "$UNINSTALL" -eq 0 && "$SKIP_BUILD" -eq 0 ]]; then
  if [[ "$USE_GITHUB" -eq 1 ]]; then
    if [[ "$BUILD_FROM_SOURCE" -eq 1 ]]; then
      install_from_github_source
    elif ! install_from_github_release; then
      if command -v git >/dev/null 2>&1 && command -v go >/dev/null 2>&1; then
        log_info "Prebuilt GitHub Release unavailable for this platform; falling back to source build..."
        install_from_github_source
      else
        echo "error: failed to download prebuilt release from https://github.com/${REPO}/releases and git/go are not available for source build" >&2
        exit 1
      fi
    fi
  else
    build_from_repo "$REPO_ROOT"
  fi
elif [[ "$UNINSTALL" -eq 0 && "$IS_LOCAL_REPO" -eq 1 ]]; then
  for bin_name in todo-cli todo-mcp todo-desktop; do
    if [[ ! -x "${BIN_DIR}/${bin_name}" && -x "${REPO_ROOT}/bin/${bin_name}" ]]; then
      install_binary_atomic "${REPO_ROOT}/bin/${bin_name}" "${BIN_DIR}/${bin_name}"
    fi
  done
fi

if [[ ! -x "$CLI_BIN" ]]; then
  echo "error: todo-cli not found or not executable at ${CLI_BIN}" >&2
  exit 1
fi
if [[ "$UNINSTALL" -eq 0 && ! -x "$MCP_BIN" ]]; then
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
if [[ -n "$HOME_DIR" ]]; then
  ARGS+=(--home "$HOME_DIR")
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

"$CLI_BIN" "${ARGS[@]}"

if [[ "$UNINSTALL" -eq 1 ]]; then
  if [[ "$DRY_RUN" -eq 0 ]]; then
    rm -f "$DESKTOP_BIN" "$MCP_BIN" "$CLI_BIN" "$MANIFEST_PATH"
    if [[ -d "${TARGET_HOME}/Applications/Agent Todo.app" ]]; then
      rm -rf "${TARGET_HOME}/Applications/Agent Todo.app"
    fi
  fi
  if [[ "$AS_JSON" -eq 0 ]]; then
    log_info ""
    log_info "Agent Todo uninstalled cleanly."
    log_info "Your todo database and preferences were preserved at: ${DATA_DIR}"
  fi
else
  DETECTED_VER="$("$CLI_BIN" version 2>/dev/null | head -n1 | sed -E 's/.*v([0-9]+\.[0-9]+\.[0-9]+[^ ]*).*/\1/' || true)"
  write_manifest "$DETECTED_VER"

  if [[ "$AS_JSON" -eq 0 ]]; then
    log_info ""
    if [[ -n "$DETECTED_VER" ]]; then
      log_info "Verified installed version: v${DETECTED_VER}"
    fi
    log_info "Preserved todo store & preferences: ${DATA_DIR}"
    if [[ -d "${TARGET_HOME}/Applications/Agent Todo.app" ]]; then
      log_info "Desktop sticky note installed at: ${TARGET_HOME}/Applications/Agent Todo.app"
      log_info "Launch anytime with: open \"${TARGET_HOME}/Applications/Agent Todo.app\""
    elif [[ -x "$DESKTOP_BIN" ]]; then
      log_info "Desktop sticky note installed at: ${DESKTOP_BIN}"
      log_info "Launch anytime with: \"${DESKTOP_BIN}\" &"
    fi
    log_info "Note: Hooks take effect immediately; reopen Agent Todo / AI client after your current task to load updated UI/MCP."
  fi
fi
