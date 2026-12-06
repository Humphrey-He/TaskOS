#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
source "$ROOT/scripts/install-claude-code.sh"

if (( EUID == 0 )) || ! sudo -n true; then
  printf 'This regression test requires a non-root Linux user with passwordless sudo.\n' >&2
  exit 1
fi
TEST_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/taskos-claude-permissions.XXXXXX")"
TEST_UID="$(id -u)"
TEST_GID="$(id -g)"
cleanup() {
  for directory in "$TEST_ROOT/cache" "$TEST_ROOT/link-target" "$TEST_ROOT/other-owner"; do
    if [[ -d "$directory" && ! -L "$directory" ]]; then
      sudo -n chown --no-dereference -- "$TEST_UID:$TEST_GID" "$directory" || true
    fi
  done
  rm -rf -- "$TEST_ROOT"
}
trap cleanup EXIT

# Reproduce the image bug: root owns .cache while the user owns go-build.
mkdir -p "$TEST_ROOT/cache/go-build"
touch "$TEST_ROOT/cache/untouched"
chmod 755 "$TEST_ROOT/cache"
sudo -n chown root:root "$TEST_ROOT/cache" "$TEST_ROOT/cache/untouched"
[[ ! -w "$TEST_ROOT/cache" ]]
ensure_claude_cache_directory "$TEST_ROOT/cache"
ensure_claude_cache_directory "$TEST_ROOT/cache/claude"
touch "$TEST_ROOT/cache/claude/write-check"
[[ "$(stat -c %u -- "$TEST_ROOT/cache")" == "$TEST_UID" ]]
[[ "$(stat -c %u -- "$TEST_ROOT/cache/untouched")" == 0 ]]
[[ "$(stat -c %u -- "$TEST_ROOT/cache/go-build")" == "$TEST_UID" ]]
ensure_claude_cache_directory "$TEST_ROOT/cache"

# Existing files, unwritable symlinks, and another user's directory stay intact.
touch "$TEST_ROOT/not-a-directory"
if ensure_claude_cache_directory "$TEST_ROOT/not-a-directory"; then exit 1; fi
mkdir "$TEST_ROOT/link-target" "$TEST_ROOT/other-owner"
chmod 755 "$TEST_ROOT/link-target" "$TEST_ROOT/other-owner"
sudo -n chown root:root "$TEST_ROOT/link-target"
ln -s "$TEST_ROOT/link-target" "$TEST_ROOT/cache-link"
if ensure_claude_cache_directory "$TEST_ROOT/cache-link"; then exit 1; fi
[[ "$(stat -c %u -- "$TEST_ROOT/link-target")" == 0 ]]
sudo -n chown 65534:65534 "$TEST_ROOT/other-owner"
if ensure_claude_cache_directory "$TEST_ROOT/other-owner"; then exit 1; fi
[[ "$(stat -c %u -- "$TEST_ROOT/other-owner")" == 65534 ]]
printf 'PASS: root-owned cache repaired; repeat runs safe; unrelated files, symlinks and other owners preserved.\n'
