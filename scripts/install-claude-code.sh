#!/usr/bin/env bash
set -euo pipefail
umask 077

usage() {
  cat <<'EOF'
Usage: bash scripts/install-claude-code.sh [stable|latest|X.Y.Z]

Install Claude Code for the current Linux user (Codespaces: vscode).
The default release channel is stable. No sudo or Node.js is required.
EOF
}

if [[ "${1:-}" == --help || "${1:-}" == -h ]]; then
  usage
  exit 0
fi
TARGET="${1:-stable}"
if (( $# > 1 )) || [[ ! "$TARGET" =~ ^(stable|latest|[0-9]+\.[0-9]+\.[0-9]+)$ ]]; then
  usage >&2
  exit 2
fi
if [[ "$(uname -s)" != Linux ]]; then
  printf 'Run this script inside your Linux Codespace terminal.\n' >&2
  exit 1
fi
if (( EUID == 0 )); then
  printf 'Run as the regular Codespaces user (vscode), without sudo.\n' >&2
  exit 1
fi
if ! command -v curl >/dev/null 2>&1; then
  printf 'curl is required; the TaskOS development container includes it.\n' >&2
  exit 1
fi

INSTALL_DIR="$(mktemp -d "${TMPDIR:-/tmp}/taskos-claude-install.XXXXXX")"
trap 'rm -rf -- "$INSTALL_DIR"' EXIT
printf 'Downloading the official Claude Code installer (%s)...\n' "$TARGET"
curl --fail --silent --show-error --location --retry 3 \
  --proto '=https' --tlsv1.2 --connect-timeout 15 --max-time 120 \
  https://claude.ai/install.sh --output "$INSTALL_DIR/install.sh"
bash "$INSTALL_DIR/install.sh" "$TARGET"

CLAUDE_BIN="$HOME/.local/bin/claude"
if [[ ! -x "$CLAUDE_BIN" ]]; then
  printf 'Installation did not create %s; review the installer output above.\n' "$CLAUDE_BIN" >&2
  exit 1
fi
"$CLAUDE_BIN" --version

# A child Bash process cannot update its parent terminal's PATH.
# Keep future interactive Bash terminals ready without replacing user config.
PATH_LINE='export PATH="$HOME/.local/bin:$PATH"'
if ! grep -Fqx -- "$PATH_LINE" "$HOME/.bashrc" 2>/dev/null; then
  printf '\n# Claude Code native installer\n%s\n' "$PATH_LINE" >> "$HOME/.bashrc"
fi
cat <<'EOF'

Installed. In your current terminal, run:
  export PATH="$HOME/.local/bin:$PATH"
  claude

Follow the browser sign-in instructions in the terminal.
New Bash terminals include the install directory automatically.
EOF
