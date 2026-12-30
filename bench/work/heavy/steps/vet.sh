#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
exec >"logs/vet.log" 2>&1
root="$PWD"
trap 'echo $? >"$root/logs/vet.exit"' EXIT
export GOCACHE="$PWD/.cache/vet"
unset DALE_TASK
go vet ./...
