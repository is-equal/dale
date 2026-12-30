#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
exec >"logs/build-windows.log" 2>&1
root="$PWD"
trap 'echo $? >"$root/logs/build-windows.exit"' EXIT
export GOCACHE="$PWD/.cache/build-windows"
unset DALE_TASK
GOOS=windows GOARCH=amd64 go build ./...
