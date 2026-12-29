#!/bin/sh
# Daily freshness watch on the ErogameScape mirror (`erogamescape` database).
#
# WHY this job exists: from 2026-10-07 to 2026-12-16 every daily crawl failed
#   dial tcp 162.43.79.37:443: i/o timeout
# while the crawler container stayed Up, so nothing alerted and the catalog
# served October scores for ten weeks (found through forum #377). The crawler
# logs a failed pass and sleeps by design (docs/deploy/19-crawler-box.md
# §19.2), so the only honest liveness signal is the data.
#
# The newest row is not that signal. From 2026-12-18 to 2026-12-29 every pass
# was cut off by the origin's rate limit after the same 12,000 rows of `games`:
# max(synced_at) moved daily, this job reported success, and the weekly import
# refused ErogameScape as "33.6% fresh". So the four daily tables are judged by
# the share of rows a recent pass touched, the measure audit-anchor-liveness
# refuses on, and every table by when a pass last read it to the end. Rows the
# origin deleted stay in the mirror and are never touched again, so once a pass
# has read a table to the end 90% is enough, as in audit-anchor-liveness.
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

MAX_HOURS=${MAX_HOURS:-48}
MIN_FRESH=${MIN_FRESH:-97}
MIN_FINISHED=${MIN_FINISHED:-90}
MAX_DAYS=${MAX_DAYS:-15}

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

docker exec -i "$PG" psql -X -w -U postgres -d erogamescape -At -v ON_ERROR_STOP=1 \
  -v hours="$MAX_HOURS" -v fresh="$MIN_FRESH" -v finished="$MIN_FINISHED" -v days="$MAX_DAYS" > "$REPORT" <<'SQL'
WITH daily AS (
  SELECT 'games' AS tbl, synced_at FROM games
  UNION ALL SELECT 'brands', synced_at FROM brands
  UNION ALL SELECT 'creaters', synced_at FROM creaters
  UNION ALL SELECT 'characters', synced_at FROM characters
), share AS (
  SELECT tbl, count(*) AS total,
         count(*) FILTER (WHERE synced_at >= now() - make_interval(hours => :hours)) AS fresh
    FROM daily GROUP BY tbl
), judged AS (
  SELECT share.*, CASE WHEN EXISTS (
           SELECT 1 FROM sync_cursor c WHERE c.table_name = share.tbl
              AND c.finished_at >= now() - make_interval(hours => :hours))
         THEN :finished ELSE :fresh END AS need
    FROM share
)
SELECT CASE WHEN fresh * 100 < total * need THEN 'STALE ' ELSE 'ok ' END
       || tbl || ' ' || round(100.0 * fresh / total, 1) || '% synced within ' || :hours || 'h (needs ' || need || '%)'
  FROM judged
UNION ALL
SELECT 'STALE ' || table_name || ' last read to the end '
       || COALESCE(to_char(finished_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'), 'never')
  FROM sync_cursor
 WHERE finished_at IS NULL OR finished_at < now() - make_interval(days => :days)
 ORDER BY 1 DESC;
SQL

cat "$REPORT"
[ "$(grep -c ' synced within ' "$REPORT")" -eq 4 ] || { echo "FATAL: a daily table is empty or missing"; exit 1; }

if grep -q '^STALE ' "$REPORT"; then
  N=$(grep -c '^STALE ' "$REPORT")
  docker logs --tail 20 nextmoe-crawler-erogamescapeapi-qrl7ri-erogamescape-refresh-1 >> "$REPORT" 2>&1 || true
  /root/lib/alert.sh "[eg-mirror] ErogameScape mirror stale: $N table(s)" "$REPORT" \
    || echo "alert delivery failed"
fi

find state -name 'age-*.txt' -mtime +90 -delete
find logs -name 'run-*.log' ! -name "run-$(date -u +%F).log" -exec gzip -qf {} \;
