#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
exec >"logs/build-linux.log" 2>&1
root="$PWD"
trap 'echo $? >"$root/logs/build-linux.exit"' EXIT
export GOCACHE="$PWD/.cache/build-linux"
unset DALE_TASK
GOOS=linux GOARCH=amd64 go build ./...
