#!/usr/bin/env bash
# Run the Go checks CI runs in its test job, in the same order, stopping at
# the first failure. Run it before pushing.
#
# Usage: scripts/check.sh
set -euo pipefail
cd "$(dirname "$0")/.."

step() { printf '==> %s\n' "$*"; }

step "gofmt"
unformatted=$(gofmt -l .)
if [[ -n $unformatted ]]; then
  echo "These files need gofmt -w:" >&2
  echo "$unformatted" >&2
  exit 1
fi

step "go vet"
go vet ./...

step "staticcheck"
go tool staticcheck ./...

step "go test -race"
go test -race ./...

# Some tests depend on timing and skip themselves under -race (or -short);
# this run includes them.
step "go test"
go test ./...

echo "All checks passed."
