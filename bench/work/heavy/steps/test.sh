#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
exec >"logs/test.log" 2>&1
root="$PWD"
trap 'echo $? >"$root/logs/test.exit"' EXIT
export GOCACHE="$PWD/.cache/test"
unset DALE_TASK
go test -count=1 ./...
