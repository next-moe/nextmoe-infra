#!/bin/sh
# Nightly logical backups of the databases that hold first-party data.
#
# WHY: until 2026-09-24 prod had no routine backup at all (archive_mode=off, no
# dump cron). Two accidental forum purges on 2026-09-23 were recovered only from
# a dump that happened to exist (G0 window) and from dead tuples.
#
# Same-disk logical dumps: they cover bad writes, purges and broken migrations,
# not the loss of this disk. pg-offsite copies them off the host, encrypted.
#
# Every database in the cluster that SKIP does not name is dumped. DBS lists
# the ones expected to exist, so one that disappears fails the run; one that is
# dumped but not in DBS is mailed as a reminder to name it. Until 2026-11-18 a
# database in neither list was left undumped and failed the run instead, and
# kun_agent went three weeks without a backup while that alert was tuned out.
# SKIP, and why each entry needs no dump here:
#   dlsite, getchu, howlongtobeat  primary copy on the crawler box; crawler-restage
#                                  pulls them back every Sunday
#   erogamescape                   weekly instead (below); its crawler on this
#                                  host can re-crawl it, slowly
#   kun_galgame_wiki_retired_w1    frozen since the wiki's retirement
#   kun_letmoe_staging, postgres   nothing first-party
#   kungalgame                     the live one is on the forum's own host;
#                                  forum-backup dumps it, and the newest of
#                                  those goes into the set below. The database
#                                  of that name here is what the move left.
#
# Also dumped, from their own clusters:
#   dokploy (the panel's database)  daily, beside the others: it holds every
#                                  service's configuration, the first thing a
#                                  rebuild of this host needs
#   erogamescape, umami            weekly on Sundays into dumps/weekly/, newest
#                                  copy only: umami alone is tens of GB, and
#                                  pg-offsite keeps the history
#
# Retention: 7 daily, plus Sunday dumps for 28 days.
# Restore into a scratch database, never over the live one:
#   docker exec <pg> createdb -U postgres <db>_restore
#   docker exec -i <pg> pg_restore -U postgres -d <db>_restore < dumps/<day>/<db>.dump
#
# crontab (root): 30 2 * * * /root/pg-backup/run.sh
#
# Canonical copy: scripts/prod-cron/pg-backup/run.sh in nextmoe-infra —
# installing or updating it on the box is a manual scp over
# /root/pg-backup/run.sh, so edit here first and copy it out.
set -eu
BASE=${PG_BACKUP_BASE:-/root/pg-backup}
ALERT_SH=${PG_BACKUP_ALERT:-/root/lib/alert.sh}
MIN_FREE_GB=${PG_BACKUP_MIN_FREE_GB:-25}
FORUM_DUMPS=${PG_BACKUP_FORUM_DUMPS:-/root/forum-backup/dumps}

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
    "$ALERT_SH" "[FAIL] pg-backup (exit $rc)" "$BASE/$LOG" || echo "alert delivery failed"
  fi
}
trap on_exit EXIT
echo "=== pg-backup start $(date -u '+%F %T')Z ==="

PG=kun-visual-novel-infra-vqvqbc-postgres-1
UMAMI=kun-visual-novel-umami-fm1njw-db-1
DBS="kun_galgame_infra kun_catalog kun_community kun_chat kun_trust kun_images kungalgame_patch kun_shortlink kun_letmoe kun_news kun_artifacts kungalgame_sticker kun_blog kun_ai kun_agent kun_telemetry"
SKIP="dlsite getchu howlongtobeat erogamescape kun_galgame_wiki_retired_w1 kun_letmoe_staging postgres kungalgame"

# The dumps share the disk with the database itself; filling it would take
# postgres down with it.
free_gb=$(df -BG --output=avail "$BASE" | tail -1 | tr -dc 0-9)
if [ "$free_gb" -lt "$MIN_FREE_GB" ]; then
  echo "only ${free_gb}G free, need ${MIN_FREE_GB}G; not dumping"
  exit 2
fi

present=" $(docker exec "$PG" psql -U postgres -d postgres -tAc \
  "SELECT string_agg(datname, ' ' ORDER BY datname) FROM pg_database WHERE datallowconn AND NOT datistemplate") "
unlisted=""
targets=""
for db in $present; do
  case " $SKIP " in *" $db "*) continue ;; esac
  targets="$targets $db"
  case " $DBS " in
    *" $db "*) ;;
    *) unlisted="$unlisted $db" ;;
  esac
done
missing=""
for db in $DBS; do
  case "$present" in
    *" $db "*) ;;
    *) missing="$missing $db" ;;
  esac
done

DAY=$(date +%F)
OUT="dumps/$DAY"
rm -rf dumps/*.partial dumps/weekly/*.partial
mkdir -p "$OUT.partial"

docker exec "$PG" pg_dumpall -U postgres --globals-only > "$OUT.partial/globals.sql"
# kun_telemetry promises the apps' users that raw events, sessions and crash
# rows are gone after 30 days; a dump kept longer would break that promise, so
# those tables go in as schema only. Apps, symbols metadata, issues, metrics and
# alerts are dumped in full.
pg_dump_db() {
  if [ "$1" = kun_telemetry ]; then
    docker exec "$PG" pg_dump -U postgres -Fc \
      --exclude-table-data='telemetry_event*' \
      --exclude-table-data=telemetry_session \
      --exclude-table-data=telemetry_crash \
      -d "$1"
  else
    docker exec "$PG" pg_dump -U postgres -Fc -d "$1"
  fi
}

for db in $targets; do
  start=$(date +%s)
  pg_dump_db "$db" > "$OUT.partial/$db.dump"
  docker exec -i "$PG" pg_restore --list < "$OUT.partial/$db.dump" > /dev/null
  echo "$db: $(du -h "$OUT.partial/$db.dump" | cut -f1) in $(( $(date +%s) - start ))s"
done

# dump <container> <user> <db> <file>: a dump that pg_restore cannot list fails the run.
dump() {
  docker exec "$1" pg_dump -U "$2" -Fc -d "$3" > "$4"
  docker exec -i "$1" pg_restore --list < "$4" > /dev/null
}

panel=$(docker ps --format '{{.Names}}' | grep '^dokploy-postgres\.' | head -n 1 || true)
if [ -n "$panel" ]; then
  dump "$panel" dokploy dokploy "$OUT.partial/dokploy.dump"
else
  echo "no dokploy-postgres container: the panel database was not dumped"
  missing="$missing dokploy"
fi

forum=$(find "$FORUM_DUMPS" -name 'kungalgame-*.dump' -mmin -480 2>/dev/null | sort | tail -n 1)
if [ -n "$forum" ]; then
  cp "$forum" "$OUT.partial/kungalgame.dump"
  echo "kungalgame: $forum"
else
  echo "no forum-backup dump younger than 8 hours in $FORUM_DUMPS"
  missing="$missing kungalgame"
fi

rm -rf "$OUT"
mv "$OUT.partial" "$OUT"
echo "total today: $(du -sh "$OUT" | cut -f1)"

weekly() {
  start=$(date +%s)
  dump "$1" "$2" "$3" "dumps/weekly/$3.dump.partial"
  mv "dumps/weekly/$3.dump.partial" "dumps/weekly/$3.dump"
  echo "weekly $3: $(du -h "dumps/weekly/$3.dump" | cut -f1) in $(( $(date +%s) - start ))s"
}
if [ "${PG_BACKUP_WEEKDAY:-$(date +%u)}" = 7 ] || [ ! -d dumps/weekly ]; then
  mkdir -p dumps/weekly
  weekly "$PG" postgres erogamescape
  weekly "$UMAMI" umami umami
fi

now=$(date +%s)
for dir in dumps/????-??-??; do
  [ -d "$dir" ] || continue
  d=${dir#dumps/}
  age=$(( (now - $(date -d "$d" +%s)) / 86400 ))
  dow=$(date -d "$d" +%u)
  if [ "$age" -gt 28 ] || { [ "$age" -gt 7 ] && [ "$dow" -ne 7 ]; }; then
    echo "pruning $dir (age ${age}d)"
    rm -rf "$dir"
  fi
done
find logs -name 'run-*.log' -mtime +60 -delete

if [ -n "$unlisted" ]; then
  echo "dumped, but in neither DBS nor SKIP:$unlisted"
  echo "dumped, but in neither DBS nor SKIP:$unlisted" | ALERT_DIGEST="$unlisted" \
    "$ALERT_SH" "[BACKUP] name the new database(s) in pg-backup's DBS" - || echo "alert delivery failed"
fi
if [ -n "$missing" ]; then
  echo "in DBS but not in the cluster:$missing"
  exit 3
fi
echo "=== pg-backup done $(date -u '+%F %T')Z, ${free_gb}G was free ==="
