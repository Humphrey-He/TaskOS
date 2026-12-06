#!/usr/bin/env bash
# Never trace credentials, even if this entry point is invoked with bash -x.
set +x
set -euo pipefail
umask 077

if [[ "${1:-}" == --help || "${1:-}" == -h ]]; then
  cat <<'EOF'
Usage: bash scripts/init-claude.sh [Claude Code arguments...]

Start Claude Code through the Xingchi gateway with model gpt-6.1-sol.
Set XINGCHI_API_KEY as a Codespaces Secret, or enter the key at the hidden prompt.
Credentials stay in the session environment; no credential file is written.
EOF
  exit 0
fi
if [[ "$(uname -s)" != Linux ]]; then
  printf 'Run this script inside your Linux Codespace terminal.\n' >&2
  exit 1
fi

# Accept only this gateway's named secret; do not reuse another provider's key.
relay_api_key="${XINGCHI_API_KEY:-}"
if [[ -z "$relay_api_key" ]]; then
  if [[ ! -t 0 ]]; then
    printf 'Set XINGCHI_API_KEY in Codespaces Secrets, or run in an interactive terminal.\n' >&2
    exit 1
  fi
  IFS= read -r -s -p 'Xingchi API Key (hidden): ' relay_api_key
  printf '\n'
fi
if [[ -z "$relay_api_key" || "$relay_api_key" =~ [[:space:]] ]]; then
  printf 'The gateway key must be non-empty and contain no whitespace.\n' >&2
  exit 1
fi

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
if ! command -v claude >/dev/null 2>&1; then
  export PATH="$HOME/.local/bin:$PATH"
  if ! command -v claude >/dev/null 2>&1; then
    bash "$ROOT/scripts/install-claude-code.sh"
  fi
fi

# Claude Code appends /v1/messages; the base URL must not duplicate /v1.
export ANTHROPIC_BASE_URL="https://api.xingchiapi.com"
export ANTHROPIC_AUTH_TOKEN="$relay_api_key"
unset relay_api_key
unset ANTHROPIC_API_KEY CLAUDE_CODE_OAUTH_TOKEN
unset CLAUDE_CODE_USE_BEDROCK CLAUDE_CODE_USE_VERTEX CLAUDE_CODE_USE_FOUNDRY

export ANTHROPIC_MODEL="gpt-6.1-sol"
export ANTHROPIC_DEFAULT_MODEL="$ANTHROPIC_MODEL"
export ANTHROPIC_DEFAULT_SONNET_MODEL="$ANTHROPIC_MODEL"
export ANTHROPIC_DEFAULT_OPUS_MODEL="$ANTHROPIC_MODEL"
export ANTHROPIC_DEFAULT_HAIKU_MODEL="$ANTHROPIC_MODEL"
export ANTHROPIC_DEFAULT_FABLE_MODEL="$ANTHROPIC_MODEL"
export CLAUDE_CODE_SUBAGENT_MODEL="$ANTHROPIC_MODEL"

printf 'Gateway: %s\nStartup model: %s\n' "$ANTHROPIC_BASE_URL" "$ANTHROPIC_MODEL"
exec claude --model "$ANTHROPIC_MODEL" "$@"
