#!/bin/sh
set -eu
case "$1" in codex|claude|simulation) ;; *) exit 2 ;; esac
# Keep the invoking agent's PATH and virtual-environment indicators. Isolate
# only the storage home. The matrix receives a single JSON document.
status=0
report=$(HOME="$PWD/../state" ./shelldrift check --strict --json --source "$1") || status=$?
printf '%s\n' "$report" | ./matrix "$1" "$status"
