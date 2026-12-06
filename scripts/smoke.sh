#!/usr/bin/env bash
set -euo pipefail
umask 077
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
SMOKE_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/taskos-smoke.XXXXXX")"
PID=""
cleanup() {
  if [[ -n "$PID" ]]; then kill -TERM "$PID" 2>/dev/null || true; wait "$PID" 2>/dev/null || true; fi
  rm -rf -- "$SMOKE_ROOT"
}
trap cleanup EXIT
export TASKOS_DATA_DIR="$SMOKE_ROOT/data"
export TASKOS_HTTP_ADDR="127.0.0.1:${TASKOS_SMOKE_PORT:-18080}"
unset TASKOS_ALLOWED_ROOTS
bash scripts/fixture.sh
start_daemon() {
  ./bin/taskosd >"$SMOKE_ROOT/daemon.log" 2>&1 &
  PID=$!
  for _ in $(seq 1 100); do
    if ! kill -0 "$PID" 2>/dev/null; then cat "$SMOKE_ROOT/daemon.log" >&2; exit 1; fi
    if [[ -S "$TASKOS_DATA_DIR/runtime/taskos.sock" ]] && ./bin/taskosctl health > /dev/null 2>&1; then return; fi
    sleep 0.1
  done
  echo "Daemon did not become ready." >&2
  exit 1
}
start_daemon
STATUS="$(curl --silent --output /dev/null --write-out '%{http_code}' "http://$TASKOS_HTTP_ADDR/api/tasks")"
[[ "$STATUS" == 401 ]]
TASK_JSON="$(./bin/taskosctl demo)"
TASK_ID="$(printf '%s' "$TASK_JSON" | jq -er .id)"
[[ "$(printf '%s' "$TASK_JSON" | jq -r .state)" == WAITING_APPROVAL ]]
./bin/taskosctl approve "$TASK_ID" > /dev/null
for _ in $(seq 1 100); do
  ./bin/taskosctl get "$TASK_ID" > "$SMOKE_ROOT/detail.json"
  STATE="$(jq -r .task.state "$SMOKE_ROOT/detail.json")"
  if [[ "$STATE" == SUCCEEDED ]]; then break; fi
  if [[ "$STATE" == FAILED || "$STATE" == NEEDS_RECONCILIATION ]]; then cat "$SMOKE_ROOT/detail.json"; exit 1; fi
  sleep 0.1
done
[[ "$STATE" == SUCCEEDED ]]
[[ "$(jq '.artifacts | length' "$SMOKE_ROOT/detail.json")" == 1 ]]
ARTIFACT_ID="$(jq -r '.artifacts[0].id' "$SMOKE_ROOT/detail.json")"
EXPECTED_HASH="$(jq -r '.artifacts[0].sha256' "$SMOKE_ROOT/detail.json")"
TOKEN="$(./bin/taskosctl token)"
curl --fail --silent -H "Authorization: Bearer $TOKEN" \
  "http://$TASKOS_HTTP_ADDR/api/artifacts/$ARTIFACT_ID" -o "$SMOKE_ROOT/report.json"
ACTUAL_HASH="$(sha256sum "$SMOKE_ROOT/report.json" | cut -d ' ' -f 1)"
[[ "$ACTUAL_HASH" == "$EXPECTED_HASH" ]]
kill -TERM "$PID"
wait "$PID"
PID=""
start_daemon
[[ "$(./bin/taskosctl get "$TASK_ID" | jq -r .task.state)" == SUCCEEDED ]]
[[ "$(sqlite3 "$TASKOS_DATA_DIR/taskos.db" 'SELECT COUNT(*) FROM activity_attempts;')" == 2 ]]
printf 'PASS: API auth, Unix IPC, approval, execution, artifact hash, daemon restart, no duplicate attempts.\n'
