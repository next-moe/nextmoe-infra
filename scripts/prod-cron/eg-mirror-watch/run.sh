#!/bin/sh
# Daily freshness watch on the ErogameScape mirror (`erogamescape` database).
#
# WHY this job exists: from 2026-10-07 to 2026-12-16 every daily crawl failed
#   dial tcp 162.43.79.37:443: i/o timeout
# while the crawler container stayed Up, so nothing alerted and the catalog
# served October scores for ten weeks (found through forum #377). The crawler
# logs a failed pass and sleeps by design (docs/deploy/19-crawler-box.md
# §19.2), so the only honest liveness signal is the data: each successful
# pass re-pulls `games` and moves its synced_at.
#
# It runs no Go tool, so like ymgal-pending-watch it sits outside the
# infra-tools invariant: one count via `docker exec`, no DSN, no password.
#
# Canonical copy: scripts/prod-cron/eg-mirror-watch/run.sh in nextmoe-infra
# — the deployed copy is /root/eg-mirror-watch/run.sh and must stay
# byte-identical; scp is the only sync mechanism.
set -eu
BASE=/root/eg-mirror-watch
cd "$BASE"
mkdir -p logs state
LOG="logs/run-$(date -u +%F).log"
exec >>"$LOG" 2>&1
exec 9>"$BASE/.lock"; flock -n 9 || { echo "another run holds the lock; exit"; exit 0; }
LOCKED=1

MAX_HOURS=${MAX_HOURS:-72}

on_exit() {
  rc=$?
  if [ "$rc" -eq 0 ] && [ "${LOCKED:-0}" = 1 ]; then
    date -u '+%F %T' > "$BASE/state/last-success"
  else
    echo "=== FAILED (exit $rc) - sending alert ==="
    /root/lib/alert.sh "[FAIL] eg mirror watch (exit $rc)" "$BASE/$LOG" || echo "alert delivery failed"
  fi
}
trap on_exit EXIT
echo "=== eg mirror watch start $(date -u '+%F %T')Z ==="

PG=kun-visual-novel-infra-vqvqbc-postgres-1
REPORT="$BASE/state/age-$(date -u +%F).txt"

docker exec "$PG" psql -U postgres -d erogamescape -At -F'|' -c \
  "SELECT COALESCE(floor(extract(epoch FROM now() - max(synced_at)) / 3600)::int, 999999),
          COALESCE(to_char(max(synced_at) AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'), 'never')
     FROM games" > "$REPORT"

AGE=$(cut -d'|' -f1 "$REPORT")
LAST=$(cut -d'|' -f2 "$REPORT")
echo "erogamescape.games last synced $LAST UTC, ${AGE}h ago (alert at >=${MAX_HOURS}h)"

if [ "$AGE" -ge "$MAX_HOURS" ]; then
  docker logs --tail 20 nextmoe-crawler-erogamescapeapi-qrl7ri-erogamescape-refresh-1 >> "$REPORT" 2>&1 || true
  /root/lib/alert.sh "[eg-mirror] ErogameScape mirror stale: last synced $LAST UTC (${AGE}h)" "$REPORT" \
    || echo "alert delivery failed"
fi

find state -name 'age-*.txt' -mtime +90 -delete
find logs -name 'run-*.log' ! -name "run-$(date -u +%F).log" -exec gzip -qf {} \;
