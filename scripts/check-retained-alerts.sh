#!/usr/bin/env bash
# Run from the repository root. This test always owns a fresh synthetic state.
set -euo pipefail
umask 077
root=$(mktemp -d)
pid=
stop() {
  if [[ -n $pid ]]; then
    kill -TERM "$pid" 2>/dev/null || true
    wait "$pid"
    pid=
    if [[ -e "$root/state/.active" || -e "$root/state/pgdata/postmaster.pid" ]]; then
      echo "The retained preview did not shut down cleanly." >&2
      return 1
    fi
  fi
}
cleanup() {
  stop || true
  rm -rf -- "$root"
}
trap cleanup EXIT
trap 'exit 130' INT TERM
go build -o "$root/preview" ./cmd/local-preview
mkfifo "$root/input"
exec 3<>"$root/input"
await_output() {
  local deadline=$((SECONDS + 420))
  until grep -Fq "$1" "$root/output"; do
    if ! kill -0 "$pid" 2>/dev/null || (( SECONDS >= deadline )); then
      echo "Preview failed before: $1" >&2
      return 1
    fi
    sleep 1
  done
}
start() {
  "$root/preview" -rehearsal-state "$root/state" "$@" <"$root/input" >"$root/output" 2>&1 &
  pid=$!
  await_output "Local preview ready:"
}
stage() {
  node web/acceptance/retained-alerts.mjs "$root" "$1"
}
start
stage setup
stop
start -refresh-reviewed-catalog
await_output "The reviewed catalog packs are already present; no catalog changes were made."
echo "Already-present retained catalog refresh was read-only before restored progress and follows."
stage restored
echo release >&3
await_output "Simulated Season 2, episode 1 (SUB)"
stage confirmed
stop
start
echo release >&3
await_output "no duplicate event was created"
stage replayed
stop
