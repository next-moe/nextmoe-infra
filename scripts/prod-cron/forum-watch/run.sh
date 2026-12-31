#!/bin/sh
# Every 10 minutes: is the forum, on its own host, up and with room on its
# disk? Asked over the private tunnel, so the tunnel is watched too. A check
# has to fail twice in a row before it is mailed: a deploy restarts the API.
#
# Canonical copy: scripts/prod-cron/forum-watch/run.sh in nextmoe-infra — the
# deployed copy is /root/forum-watch/run.sh and must stay byte-identical.
set -eu
BASE=${FORUM_WATCH_BASE:-/root/forum-watch}
ALERT_SH=${FORUM_WATCH_ALERT:-/root/lib/alert.sh}
PGPASS=${FORUM_WATCH_PGPASS:-/root/forum-link/pgpass}
MIN_FREE_GB=${FORUM_WATCH_MIN_FREE_GB:-25}
cd "$BASE"
mkdir -p logs state
LOG="logs/run-$(date -u +%F).log"
exec >>"$LOG" 2>&1
exec 9>"$BASE/.lock"; flock -n 9 || { echo "another run holds the lock; exit"; exit 0; }

now=$(date -u '+%F %T')
bad=""
code=$(curl -s -o /dev/null -m 10 -w '%{http_code}' http://10.77.0.2:2334/healthz) || code=000
[ "$code" = 200 ] || bad="API answers $code over the tunnel"

free=$(timeout 30 docker run --rm -v "$PGPASS:/pgpass:ro" -e PGPASSFILE=/pgpass postgres:18-alpine \
  psql -h 10.77.0.2 -U postgres -d postgres -XqAt -v ON_ERROR_STOP=1 \
  -c "create temp table df(l text)" -c "copy df from program 'df -Pk /var/lib/postgresql | tail -1'" \
  -c "select split_part(regexp_replace(l, ' +', ' ', 'g'), ' ', 4)::bigint / 1048576 from df") || free=""
if [ -z "$free" ]; then
  bad="${bad:+$bad; }Postgres does not answer over the tunnel"
elif [ "$free" -lt "$MIN_FREE_GB" ]; then
  bad="${bad:+$bad; }only ${free}G free on the forum's disk"
fi
echo "$now api=$code free=${free:-?}G${bad:+ BAD: $bad}"

if [ -n "$bad" ]; then
  if [ -e state/failing ]; then
    echo "$bad" | ALERT_DIGEST="$bad" "$ALERT_SH" "[FORUM] the forum's host needs a look" - || echo "alert delivery failed"
  fi
  touch state/failing
else
  rm -f state/failing
fi
echo "$now" > state/last-success
find logs -name 'run-*.log' -mtime +30 -delete
