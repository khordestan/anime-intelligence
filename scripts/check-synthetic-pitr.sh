#!/usr/bin/env bash
# Run as the unprivileged postgres user in a dedicated disposable container.
set -euo pipefail
unset PGDATABASE PGUSER PGSERVICE PGSERVICEFILE PGOPTIONS PGPASSWORD PGPASSFILE
scratch=$(mktemp -d)
source_dir="$scratch/source"
restore_dir="$scratch/restored"
archive="$scratch/archive"
export PGHOST="$scratch/socket" PGPORT=5432 PGUSER=postgres PGDATABASE=postgres
mkdir -m 0700 "$PGHOST" "$archive"

cleanup() {
  local status=$?
  if (( status != 0 )); then
    for log in "$scratch/source.log" "$scratch/restore.log"; do
      if [[ -f "$log" ]]; then tail -40 "$log" >&2; fi
    done
  fi
  pg_ctl -D "$source_dir" -m immediate -w stop >/dev/null 2>&1 || true
  pg_ctl -D "$restore_dir" -m immediate -w stop >/dev/null 2>&1 || true
  rm -rf -- "$scratch"
}
trap cleanup EXIT
export PGCONNECT_TIMEOUT=3 PGOPTIONS='-c statement_timeout=15000'

initdb -D "$source_dir" --username=postgres --auth-local=trust --auth-host=reject >/dev/null
cat >> "$source_dir/postgresql.conf" <<CONFIG
listen_addresses = ''
unix_socket_directories = '$PGHOST'
wal_level = replica
archive_mode = on
archive_command = 'test ! -f "$archive/%f" && cp "%p" "$archive/%f"'
CONFIG
pg_ctl -D "$source_dir" -l "$scratch/source.log" -w -t 20 start >/dev/null

query() {
  psql -X -A -t -q -v ON_ERROR_STOP=1 -c "$1"
}
query "CREATE TABLE synthetic_recovery_marker (state text PRIMARY KEY)"
query "INSERT INTO synthetic_recovery_marker VALUES ('before-base-backup'), ('deleted-before-recovery-point')"
backup_started=$SECONDS
pg_basebackup -w -D "$restore_dir" -X stream
backup_seconds=$((SECONDS - backup_started))
query "INSERT INTO synthetic_recovery_marker VALUES ('after-base-backup')"
first_segment=$(query "SELECT pg_walfile_name(pg_switch_wal())")
query "BEGIN; DELETE FROM synthetic_recovery_marker WHERE state='deleted-before-recovery-point'; INSERT INTO synthetic_recovery_marker VALUES ('after-wal-switch'); COMMIT"
target_segment=$(query "SELECT pg_walfile_name(pg_create_restore_point('synthetic-before-deletion'))")
query "DELETE FROM synthetic_recovery_marker; INSERT INTO synthetic_recovery_marker VALUES ('after-recovery-point')"
archive_wait_started=$SECONDS
query "SELECT pg_switch_wal()" >/dev/null
test "$first_segment" != "$target_segment"
for attempt in {1..20}; do
  if [[ -s "$archive/$first_segment" && -s "$archive/$target_segment" ]]; then break; fi
  sleep 1
done
test -s "$archive/$first_segment"
test -s "$archive/$target_segment"
archive_wait_seconds=$((SECONDS - archive_wait_started))
test "$(query 'SELECT state FROM synthetic_recovery_marker')" = 'after-recovery-point'
pg_ctl -D "$source_dir" -w -t 20 stop >/dev/null

cat >> "$restore_dir/postgresql.conf" <<CONFIG
archive_mode = off
restore_command = 'cp "$archive/%f" "%p"'
recovery_target_name = 'synthetic-before-deletion'
recovery_target_action = 'promote'
CONFIG
touch "$restore_dir/recovery.signal"
restore_started=$SECONDS
pg_ctl -D "$restore_dir" -l "$scratch/restore.log" -w -t 20 start >/dev/null
for attempt in {1..20}; do
  if result=$(query 'SELECT pg_is_in_recovery()') && [[ "$result" == f ]]; then break; fi
  sleep 1
done
test "$(query 'SELECT pg_is_in_recovery()')" = f
test "$(query 'SELECT state FROM synthetic_recovery_marker ORDER BY state')" = $'after-base-backup\nafter-wal-switch\nbefore-base-backup'
restore_verify_seconds=$((SECONDS - restore_started))
pg_ctl -D "$restore_dir" -w -t 20 stop >/dev/null
printf 'Synthetic recovery timings (seconds): base_backup=%d archive_wait=%d restore_and_verify=%d\n' \
  "$backup_seconds" "$archive_wait_seconds" "$restore_verify_seconds"
echo 'Recovered archived PostgreSQL changes to the named point.'
