#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
for script in scripts/*.sh; do bash -n "$script"; done
UNFORMATTED="$(gofmt -l cmd internal)"
if [[ -n "$UNFORMATTED" ]]; then printf 'Unformatted Go files:\n%s\n' "$UNFORMATTED" >&2; exit 1; fi
go mod tidy -diff
go mod verify
go vet ./...
go test -race -timeout 120s -count=1 ./...
mkdir -p bin
go build -trimpath -o bin/taskosd ./cmd/taskosd
go build -trimpath -o bin/taskosctl ./cmd/taskosctl
bash scripts/smoke.sh
