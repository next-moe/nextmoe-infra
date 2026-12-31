#!/bin/sh
# Every 6 hours: dump the forum's database, which lives on the forum's own
# host, over the private tunnel to this one. pg-backup puts the 02:15 dump into
# its nightly set, and pg-offsite ships that. Losing the forum's host therefore
# loses at most six hours of posts.
#
# crontab (root): 15 2,8,14,20 * * * /root/forum-backup/run.sh
#
# Canonical copy: scripts/prod-cron/forum-backup/run.sh in nextmoe-infra — the
# deployed copy is /root/forum-backup/run.sh and must stay byte-identical.
set -eu
BASE=${FORUM_BACKUP_BASE:-/root/forum-backup}
ALERT_SH=${FORUM_BACKUP_ALERT:-/root/lib/alert.sh}
PGPASS=${FORUM_BACKUP_PGPASS:-/root/forum-link/pgpass}
KEEP=${FORUM_BACKUP_KEEP:-12}
cd "$BASE"
umask 077
mkdir -p logs state dumps
LOG="logs/run-$(date -u +%F).log"
exec >>"$LOG" 2>&1
exec 9>"$BASE/.lock"; flock -n 9 || { echo "another run holds the lock; exit"; exit 0; }

on_exit() {
  rc=$?
  if [ "$rc" -eq 0 ]; then
    date -u '+%F %T' > "$BASE/state/last-success"
  else
    echo "=== FAILED (exit $rc) - sending alert ==="
    "$ALERT_SH" "[FAIL] forum-backup (exit $rc)" "$BASE/$LOG" || echo "alert delivery failed"
  fi
}
trap on_exit EXIT
echo "=== forum-backup start $(date -u '+%F %T')Z ==="

rm -f dumps/*.partial
OUT="dumps/kungalgame-$(date -u +%Y%m%dT%H%M%SZ).dump"
docker run --rm -v "$PGPASS:/pgpass:ro" -e PGPASSFILE=/pgpass postgres:18-alpine \
  pg_dump -h 10.77.0.2 -U postgres -Fc -d kungalgame > "$OUT.partial"
docker run --rm -i postgres:18-alpine pg_restore --list < "$OUT.partial" > /dev/null
mv "$OUT.partial" "$OUT"
echo "$OUT: $(du -h "$OUT" | cut -f1)"

ls -1 dumps/kungalgame-*.dump | sort -r | tail -n "+$((KEEP + 1))" | xargs -r rm -f
find logs -name 'run-*.log' -mtime +60 -delete
