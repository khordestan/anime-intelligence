#!/usr/bin/env bash
# Run as the unprivileged postgres user in a dedicated disposable container.
set -euo pipefail
export LC_ALL=C
unset PGDATABASE PGUSER PGSERVICE PGSERVICEFILE PGOPTIONS PGPASSWORD PGPASSFILE
scratch=$(mktemp -d)
source_dir="$scratch/source"
restore_dir="$scratch/restored"
quarantine_dir="$scratch/quarantined"
archive="$scratch/archive"
incomplete_archive="$scratch/incomplete-archive"
export PGHOST="$scratch/socket" PGPORT=5432 PGUSER=postgres PGDATABASE=postgres
mkdir -m 0700 "$PGHOST" "$archive" "$incomplete_archive"

cleanup() {
  local status=$?
  if (( status != 0 )); then
    for log in "$scratch/source.log" "$scratch/quarantined.log" "$scratch/restore.log"; do
      if [[ -f "$log" ]]; then tail -40 "$log" >&2; fi
    done
  fi
  pg_ctl -D "$source_dir" -m immediate -w stop >/dev/null 2>&1 || true
  pg_ctl -D "$quarantine_dir" -m immediate -w stop >/dev/null 2>&1 || true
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

configure_restore() {
  local data="$1" wal_archive="$2"
  cat >> "$data/postgresql.conf" <<CONFIG
archive_mode = off
restore_command = 'cp "$wal_archive/%f" "%p"'
recovery_target_name = 'synthetic-before-deletion'
recovery_target_action = 'promote'
# Do not admit clients while testing whether the target can be reached.
hot_standby = off
CONFIG
  touch "$data/recovery.signal"
}

# Reuse the same base backup in a separate scratch target. Deliberately omit
# the WAL segment containing the named point, not the segment preceding it.
# Never modify the complete archive used to verify the successful restore.
cp -a "$restore_dir" "$quarantine_dir"
cp "$archive/$first_segment" "$incomplete_archive/"
test ! -e "$incomplete_archive/$target_segment"
configure_restore "$quarantine_dir" "$incomplete_archive"
# pg_ctl -w can return during standby startup, before PostgreSQL has
# reached or rejected the configured target. Observe the actual outcome.
quarantine_log="$scratch/quarantined.log"
: > "$quarantine_log"
pg_ctl -D "$quarantine_dir" -l "$quarantine_log" -W start >/dev/null
stopped=false
for attempt in {1..20}; do
  if grep -Eq 'ready to accept (read-only )?connections|selected new timeline ID' "$quarantine_log"; then
    echo 'Incomplete target unexpectedly became ready or promoted.' >&2
    exit 1
  fi
  if grep -Fq 'recovery ended before configured recovery target was reached' "$quarantine_log"; then
    if pg_ctl -D "$quarantine_dir" status >/dev/null 2>&1; then
      : # Allow the postmaster to finish shutting down after the FATAL.
    elif [[ $? -eq 3 ]]; then
      stopped=true
      break
    else
      echo 'Could not verify the incomplete target stopped.' >&2
      exit 1
    fi
  fi
  sleep 1
done
# A generic startup error or timeout is not proof: require successful archive
# replay followed by PostgreSQL's explicit failure and a stopped postmaster.
test "$stopped" = true
grep -Fq "restored log file \"$first_segment\" from archive" "$quarantine_log"
echo 'An incomplete WAL archive did not admit clients or promote the restored cluster.'

configure_restore "$restore_dir" "$archive"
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
