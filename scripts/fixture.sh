#!/usr/bin/env bash
set -euo pipefail
umask 077
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
DATA="${TASKOS_DATA_DIR:-$ROOT/.taskos-dev}"
FIXTURE="$DATA/fixture"
if [[ ! -d "$FIXTURE/.git" ]]; then
  if [[ -e "$FIXTURE" ]]; then
    echo "Refusing to overwrite an existing non-Git fixture directory." >&2
    exit 1
  fi
  mkdir -p "$FIXTURE"
  cp tests/fixtures/repository/README.md "$FIXTURE/README.md"
  cp tests/fixtures/repository/sample.txt "$FIXTURE/sample.txt"
  git -c init.defaultBranch=main init -q "$FIXTURE"
  git -C "$FIXTURE" -c core.autocrlf=false add README.md sample.txt
  git -C "$FIXTURE" -c user.name='TaskOS Fixture' -c user.email='fixture@taskos.invalid' \
      -c core.hooksPath=/dev/null commit -qm 'Initialize trusted TaskOS fixture'
fi
printf 'Trusted fixture: %s\n' "$FIXTURE"
