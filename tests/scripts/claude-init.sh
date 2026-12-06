#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
TEST_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/taskos-claude-init.XXXXXX")"
trap 'rm -rf -- "$TEST_ROOT"' EXIT
mkdir "$TEST_ROOT/bin"

# Inspect the child environment without installing Claude or contacting a model.
cat > "$TEST_ROOT/bin/claude" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
[[ "$ANTHROPIC_BASE_URL" == https://api.xingchiapi.com ]]
[[ "$ANTHROPIC_AUTH_TOKEN" == test-only-gateway-credential ]]
[[ -z "${ANTHROPIC_API_KEY+x}" && -z "${CLAUDE_CODE_OAUTH_TOKEN+x}" ]]
[[ -z "${CLAUDE_CODE_USE_BEDROCK+x}" && -z "${CLAUDE_CODE_USE_VERTEX+x}" && -z "${CLAUDE_CODE_USE_FOUNDRY+x}" ]]
for model_variable in ANTHROPIC_MODEL ANTHROPIC_DEFAULT_MODEL ANTHROPIC_DEFAULT_SONNET_MODEL ANTHROPIC_DEFAULT_OPUS_MODEL ANTHROPIC_DEFAULT_HAIKU_MODEL ANTHROPIC_DEFAULT_FABLE_MODEL CLAUDE_CODE_SUBAGENT_MODEL; do
  [[ "${!model_variable}" == gpt-6.1-sol ]]
done
[[ $# == 3 && "$1" == --model && "$2" == gpt-6.1-sol && "$3" == --version ]]
printf 'PASS: gateway, named credential, model aliases and CLI arguments.\n'
EOF
chmod 700 "$TEST_ROOT/bin/claude"

env PATH="$TEST_ROOT/bin:$PATH" XINGCHI_API_KEY=test-only-gateway-credential \
  ANTHROPIC_API_KEY=unused-official-key ANTHROPIC_AUTH_TOKEN=unused-token \
  CLAUDE_CODE_OAUTH_TOKEN=unused-oauth CLAUDE_CODE_USE_BEDROCK=1 \
  CLAUDE_CODE_USE_VERTEX=1 CLAUDE_CODE_USE_FOUNDRY=1 ANTHROPIC_MODEL=wrong-model \
  bash -x "$ROOT/scripts/init-claude.sh" --version > "$TEST_ROOT/output" 2>&1
grep -Fq 'PASS: gateway' "$TEST_ROOT/output"
if grep -Eq 'test-only-gateway-credential|unused-official-key|unused-token|unused-oauth' "$TEST_ROOT/output"; then
  printf 'A credential appeared in launcher output.\n' >&2
  exit 1
fi
if env -u XINGCHI_API_KEY PATH="$TEST_ROOT/bin:$PATH" ANTHROPIC_AUTH_TOKEN=unused-token \
  bash "$ROOT/scripts/init-claude.sh" --version < /dev/null > "$TEST_ROOT/missing-key" 2>&1; then
  printf 'A missing gateway-specific key must not reuse an unrelated token.\n' >&2
  exit 1
fi
grep -Fq 'Set XINGCHI_API_KEY' "$TEST_ROOT/missing-key"
printf 'PASS: gateway initialization; missing secret rejected; no credentials logged.\n'
