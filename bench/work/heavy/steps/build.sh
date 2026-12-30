#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
exec >"logs/build.log" 2>&1
root="$PWD"
trap 'echo $? >"$root/logs/build.exit"' EXIT
export GOCACHE="$PWD/.cache/build"
unset DALE_TASK
go build -trimpath -ldflags '-s -w' -o .cache/work .
