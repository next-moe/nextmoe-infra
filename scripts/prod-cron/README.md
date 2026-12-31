# Prod maintenance crons (kungal-neo)

Canonical copies of every root-owned maintenance cron on the prod box, plus
the shared alert/deadman library. **The deployed copy is `/root/<job>/run.sh`
(and `/root/lib/*`); it must stay byte-identical to this directory.** Deploy a
change by scp'ing the edited file over the deployed path — there is no other
sync mechanism, which is why these live in the repo: review happens here, and
a PR that changes a tool's flags can fix its invocation in the same diff.

## The invariant these scripts exist to keep

**Every Go tool runs from the `infra-tools` image, resolved to a digest at
run start.** No binary is ever staged on the host. The image is built by CI in
lockstep with `apps/api/**`, carries all `cmd/*` binaries on PATH plus tzdata,
and defaults to uid 10001 (`appuser`) — jobs that write root-owned state under
their mount run with `--user 0:0`.

This replaced hand-staged static binaries under `/root/*/bin` on 2026-08-13.
The incident that earned it: the 2026-08-05 bgm-refresh ran a stale
`backfill-work-tags` whose model predated two NOT NULL columns — 120,646
inserts failed, the tool exited 0, and both alert layers stayed silent for 15
days. A staged binary is admin code that does not ship with the application;
the image is the fix, not a preference.

## Jobs

Root's crontab fires in the box's own zone, **Asia/Shanghai (CST, +0800)** —
not UTC, which this table used to claim. The two columns below are the same
schedule twice. It matters: the daily reindex reads as an early-morning job and
actually runs at 22:10 UTC, so on 2026-09-07 the "already ran today" reindex had
in fact run *before* the cover deletion it was supposed to follow, and the index
had to be rebuilt by hand.

| job | schedule (CST, as written in crontab) | = UTC | deadman limit |
|---|---|---|---|
| bgm-refresh | Wed 11:00 | Wed 03:00 | 192h |
| crawler-restage | Sun 08:00 | Sun 00:00 | 192h |
| vndb-refresh | Sun 17:30 | Sun 09:30 | 192h |
| source-import | Sun 18:00 | Sun 10:00 | 192h |
| reindex-catalog | daily 06:10 | daily 22:10 (prev. day) | 48h |
| intromt-nightly | daily 13:00 | daily 05:00 | 48h |
| image-grade-nightly | daily 15:00 | daily 07:00 | 48h |
| image-grade-tag (off-host: `scripts/image-grade-local`, stamped by `image-grade-nightly/io.sh`) | daily 16:00 | daily 08:00 | 48h |
| text-safety-nightly | daily 16:30 | daily 08:30 | 48h |
| intro-fresh | every 20 min (:05/:25/:45) | every 20 min | 2h |
| playtime-aggregate | daily 05:20 | daily 21:20 (prev. day) | 48h |
| refresh-tag-counts | hourly :40 | hourly :40 | 6h |
| tag-vocab-backlog | 1st 12:30 | 1st 04:30 | 768h |
| work-dedup-nightly | daily 18:30 | daily 10:30 | 48h |
| llm-adjudicate-nightly | daily 21:00 | daily 13:00 | 48h |
| char-xsrc-nightly | daily 22:30 | daily 14:30 | 48h |
| image-mirror | Mon 03:30 | Sun 19:30 | 192h |
| work-dedup-watch | Mon 04:20 | Sun 20:20 | 192h |
| reconcile-watch | Mon 05:30 | Sun 21:30 | 192h |
| ymgal-pending-watch | daily 09:30 | daily 01:30 | 48h |
| eg-mirror-watch | daily 09:40 | daily 01:40 | 48h |
| cover-shelf-watch | daily 17:00 | daily 09:00 | 48h |
| retire-merged-comments | daily 23:30 | daily 15:30 | 48h |
| pg-backup | daily 02:30 | daily 18:30 (prev. day) | 48h |
| forum-backup | 02:15, 08:15, 14:15, 20:15 | 18:15 (prev. day), 00:15, 06:15, 12:15 | 14h |
| forum-watch | every 10 min | every 10 min | 2h |
| pg-offsite | daily 04:30 | daily 20:30 (prev. day) | 48h |
| disk-watch | every 10 min | every 10 min | 2h |
| log-archive | every 5 min | every 5 min | 2h |
| config-watch | hourly :25 | hourly :25 | 6h |
| umami-retention | daily 04:40 | daily 20:40 (prev. day) | 48h |

`source-import/test.sh`, `char-xsrc-nightly/test.sh`,
`llm-adjudicate-nightly/test.sh`, `image-mirror/test.sh`,
`reconcile-watch/test.sh`, `pg-backup/test.sh`, `pg-offsite/test.sh`, `disk-watch/test.sh`, `log-archive/test.sh`, `config-watch/test.sh`, `intro-fresh/test.sh` and `text-safety-nightly/test.sh` are the offline tests in this directory: each
runs the `run.sh` beside it against fake `docker` / `flock` / alert stand-ins
and asserts the call order, the ceilings and the lock/stamp rules. Run the
matching one before redeploying any of those scripts. `umami-retention/test.sh` is the one that
needs a database: it runs the real deletes against `TEST_DATABASE_DSN`. The box's `/bin/sh` is dash, which
exits a `$(...)` that fails under `set -e` where bash does not, so a harness
that passes locally under bash can still be wrong on the box.

`pg-backup` writes `pg_dump -Fc` files to `/root/pg-backup/dumps/<CST date>/`,
on the same disk as the cluster: it covers bad writes and purges, not the loss
of the disk. `pg-offsite` encrypts them with age and copies them to a Cloudflare
R2 bucket. One-time setup on the box, before its first run:

- the bucket `nextmoe-pg-backup`, with a 30-day bucket lock rule and a 35-day
  lifecycle delete rule, and an R2 API token scoped to that bucket with
  Object Read & Write;
- `/root/pg-backup/r2.env` (mode 600): `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`,
  `R2_ENDPOINT`, `R2_BUCKET` — written by the owner on the box, never through a chat;
- `/root/pg-backup/age-recipient.txt`: the owner's age public key. The private
  key never touches this host;
- `/root/lib/bin/age`: the static age v1.3.2 binary from its GitHub release.

A restore drill — download one set, `sha256sum -c`, decrypt one dump with the
private key and `pg_restore --list` it — is the only proof the key works;
nothing on this host can decrypt.

`lib/dsn-test.sh` runs every job's DSNSH/MTDSN snippet with a sentinel
password: the password must travel as PGPASSWORD and never inside a DSN,
because a container's processes and their argv show in this host's `ps`.

char-xsrc-nightly keeps its judged verdicts in `state/verdicts.jsonl` and
`state/verdicts2.jsonl`; a key there is never sent to the model again. They
were seeded from the 2026-08-06 wave (`/root/wave177`), so deleting them re-judges
every pair that wave already settled.

`logrotate/docker-containers` is host config, not a job: it is deployed as
`/etc/logrotate.d/docker-containers`. Dokploy's containers are created with an
empty `HostConfig.LogConfig.Config`, so `daemon.json`'s 100m x 3 default never
applies to them — traefik's access log had grown to 25 GB by 2026-09-07, five
days from filling the disk. The file's own header carries the detail.

`log-archive` copies every running container's log to
`/root/log-archive/archive/<container>/<UTC date>.log.gz` every 5 minutes and
keeps 30 days. Read an incident window with
`zcat /root/log-archive/archive/kun-visual-novel-infra-vqvqbc-oauth-1/2026-10-22.log.gz | grep ...`;
each line carries docker's own timestamp. It exists because a deploy recreates
the containers and Docker deletes their logs with them.

`metrics-sampler/` is the other non-job entry: a host-level resource sampler
(docker stats + loadavg + MemAvailable/SwapFree to daily CSVs under
`/root/metrics/`, 14-day retention) installed as `/etc/cron.d/kun-metrics-sampler`
(`*/5 * * * *`, flock-guarded), deployed as `/root/metrics/sample.sh`. It has no
deadman entry and never touches the infra-tools image — it exists to answer the
2026-09 upgrade-vs-split capacity question and is cheap enough to leave running.

Crontab (root) also runs `/root/lib/watchdog.sh` daily at 09:00 — the deadman
that alerts when a job has not *succeeded* within its limit, the failure mode
no in-script trap can see. Registry: `lib/watchdog.conf`.

## Alerts

`lib/alert.sh "<subject>" <body-file|->` mails through infra-tools'
`ops-alert`, which reads the SMTP settings the way the services do: the
environment compose gives the oauth container, then the config store, where the
password lives. The same alert is mailed once per 72 hours. A `[FAIL]` alert is
mailed again as soon as its job has succeeded once since the last mail. A
findings alert that passes `ALERT_DIGEST` is mailed again as soon as the
findings change. An alert that cannot be sent is appended to
`/root/lib/state/undelivered`.

The mail path runs on this host, so it cannot report itself broken. Set
`DEADMAN_URL=<check ping URL>` in `/root/lib/deadman.env` (mode 600, written on
the box; any healthchecks.io-style check with a daily period works). The
watchdog then pings it after each run. When a job is overdue or an alert went
undelivered, it pings `<url>/fail` with the report instead. A check that stops
being pinged is mailed by the external service, not by this host.
`lib/alert-test.sh` and `lib/watchdog-test.sh` are the offline tests for both.

## Layout on the box

Each job owns `/root/<job>/` with `run.sh`, `logs/`, `state/` (last-success
stamp + job-specific state), and job-local env files where needed
(intromt-nightly keeps `app.env` + `llm.env`; image-grade-nightly reads
`/root/imgsafety/env.img`, left in place by the full-corpus grading run). Every LLM call these jobs make
goes through the ai gateway with the cron access key in `/root/env-llm-key.env`,
by scene; no job holds a provider key. Secrets never live in these
scripts: DB env is snapshotted from the live catalog container per run and
shredded on exit; DSNs are assembled inside the tool container, never on a
host command line.
