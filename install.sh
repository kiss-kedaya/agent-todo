#!/bin/sh
# Unified macOS/Linux installer & overwrite-upgrader entrypoint for Agent Todo.
# Works with POSIX sh (sh ./install.sh), bash (bash ./install.sh), or piped from GitHub:
#   curl -fsSL https://raw.githubusercontent.com/kiss-kedaya/agent-todo/main/install.sh | bash
set -eu

if [ -n "${0:-}" ] && [ -f "$0" ]; then
  SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
  if [ -f "${SCRIPT_DIR}/scripts/install.sh" ]; then
    exec bash "${SCRIPT_DIR}/scripts/install.sh" "$@"
  fi
fi

REPO="${AGENT_TODO_REPO:-kiss-kedaya/agent-todo}"
curl -fsSL "https://raw.githubusercontent.com/${REPO}/main/scripts/install.sh" | bash -s -- "$@"
