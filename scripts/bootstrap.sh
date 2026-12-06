#!/usr/bin/env bash
set -euo pipefail
umask 077
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
go mod download
mkdir -p bin
go build -trimpath -o bin/taskosd ./cmd/taskosd
go build -trimpath -o bin/taskosctl ./cmd/taskosctl
bash scripts/fixture.sh
./bin/taskosctl doctor
printf '\nReady. Run: bash scripts/dev.sh\n'
printf 'Then in another terminal: ./bin/taskosctl token\n'
