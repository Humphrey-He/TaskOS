#!/usr/bin/env bash
set -euo pipefail
umask 077
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
export TASKOS_DATA_DIR="${TASKOS_DATA_DIR:-$ROOT/.taskos-dev}"
export TASKOS_HTTP_ADDR="${TASKOS_HTTP_ADDR:-127.0.0.1:8080}"
bash scripts/fixture.sh
mkdir -p bin
go build -o bin/taskosd ./cmd/taskosd
exec ./bin/taskosd
