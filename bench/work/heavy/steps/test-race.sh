#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
exec >"logs/test-race.log" 2>&1
root="$PWD"
trap 'echo $? >"$root/logs/test-race.exit"' EXIT
export GOCACHE="$PWD/.cache/test-race"
unset DALE_TASK
go test -race -count=1 ./...
