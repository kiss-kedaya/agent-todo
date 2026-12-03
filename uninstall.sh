#!/bin/sh
# Unified macOS/Linux uninstaller for Agent Todo.
# Removes only project-todo configs, hooks, skills, app bundle, and binaries.
# Preserves your SQLite todo database, preferences, and all unrelated client configs.
set -eu

if [ -n "${0:-}" ] && [ -f "$0" ]; then
  SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
  if [ -f "${SCRIPT_DIR}/scripts/install.sh" ]; then
    exec bash "${SCRIPT_DIR}/scripts/install.sh" --uninstall "$@"
  fi
fi

REPO="${AGENT_TODO_REPO:-kiss-kedaya/agent-todo}"
curl -fsSL "https://raw.githubusercontent.com/${REPO}/main/scripts/install.sh" | bash -s -- --uninstall "$@"
