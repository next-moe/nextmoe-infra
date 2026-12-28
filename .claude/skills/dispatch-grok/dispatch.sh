#!/usr/bin/env bash
# Dispatch one grok executor run. See SKILL.md in this directory.
#
#   GROK_OUT_ROOT=<dir> dispatch.sh <slug> [--deny '<rule>']...
#
# Run it from the root of a linked worktree of this repo (never the main checkout). Expects
# <GROK_OUT_ROOT>/<slug>/task.md. The executor may write the worktree and the temp directories,
# where its report goes (<out>/work/report.md); stream.jsonl, stderr.log, run.json and
# commands.tsv land beside task.md. Knobs are environment variables (SKILL.md section 3).
#
# Start it detached (SKILL.md section 3).
set -euo pipefail

slug="${1:?usage: dispatch.sh <slug> [--deny rule]...}"
shift

root="${GROK_OUT_ROOT:?set GROK_OUT_ROOT to a directory under the session scratchpad}"
out="$root/$slug"
skill="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
profile=nextmoe-infra-dispatch
[ -f "$out/task.md" ] || { echo "dispatch: missing $out/task.md" >&2; exit 2; }

tree="$PWD"
[ "$(git rev-parse --show-toplevel 2>/dev/null)" = "$tree" ] ||
  { echo "dispatch: run from the root of a git worktree" >&2; exit 2; }
gitdir=$(git rev-parse --path-format=absolute --git-dir)
common=$(git rev-parse --path-format=absolute --git-common-dir)
[ "$gitdir" != "$common" ] ||
  { echo "dispatch: $tree is a main checkout; dispatch into a linked worktree (iron rule 13)" >&2; exit 2; }
grep -qF "\"$common\"" "$skill/sandbox-profile.toml" ||
  { echo "dispatch: the $profile profile grants $common nothing; this skill serves one checkout" >&2; exit 2; }

# The profile can only live in the user's ~/.grok/sandbox.toml, and one bad key there makes grok
# ignore the whole file, so the installed copy is compared with the reference before every run.
python3 -I - "$skill/sandbox-profile.toml" "$HOME/.grok/sandbox.toml" <<'EOF'
import sys, tomllib
want = tomllib.load(open(sys.argv[1], "rb"))["profiles"]
try:
    have = tomllib.load(open(sys.argv[2], "rb")).get("profiles", {})
except (OSError, tomllib.TOMLDecodeError) as e:
    sys.exit(f"dispatch: cannot read {sys.argv[2]}: {e}")
for name, body in want.items():
    if have.get(name) != body:
        sys.exit(f"dispatch: [profiles.{name}] in {sys.argv[2]} is missing or differs from {sys.argv[1]} (SKILL.md section 2)")
EOF

extra=()
while [ $# -gt 0 ]; do
  case "$1" in
    --deny) extra+=(--deny "${2:?--deny needs a rule}"); shift 2 ;;
    *) echo "dispatch: refusing $1; every other flag is fixed here, and the knobs are environment variables" >&2; exit 2 ;;
  esac
done

model="${GROK_MODEL:-grok-4.7}"

mkdir -p "$out/work" "$out/fence" "$out/zdotdir"
cp "$skill/../dispatch/preflight.sh" "$out/fence/preflight.sh"

# The kernel fence is the profile, which also denies grok's own credential files. These rules
# fence what it leaves open: MCP servers (grok connects to the remote ones itself, outside the
# child-network block) and commands that have no business in a dispatch.
deny=(
  'MCPTool(*)'
  'Bash(grok *)' 'Bash(agent *)' 'Bash(cursor-agent *)' 'Bash(agy *)' 'Bash(claude *)' 'Bash(codex *)'
  'Bash(gh *)' 'Bash(ssh *)' 'Bash(scp *)' 'Bash(psql *)' 'Bash(docker *)' 'Bash(pnpm dev*)'
)
deny_args=()
for r in "${deny[@]}"; do deny_args+=(--deny "$r"); done

# Defence in depth behind the profile's network block: anything a command prints goes to the model.
# ~/.gitconfig and ~/.config/git/ignore are unreadable under the profile, and git dies on either
# ("unknown error occurred while reading the configuration files"), hence the two git lines below.
# grok signs in with CURSOR_API_KEY (unset, it reports "Not signed in"), so that one stays, and its
# commands see it: on 2.0.21 a GROK_CONFIG [shell_environment_policy] that would withhold it stops
# the run with "Grok's background service does not support [shell_environment_policy] yet".
unset_env=(-u SSH_AUTH_SOCK -u DATABASE_URL -u PGHOST -u PGUSER -u PGSERVICE)
while IFS= read -r v; do
  [ "$v" = CURSOR_API_KEY ] && continue
  case "$v" in *TOKEN* | *_KEY | *SECRET* | *PASSWORD* | *_DSN | *CREDENTIAL*) unset_env+=(-u "$v") ;; esac
done < <(compgen -e)
set_env=(
  SHELL=/bin/bash
  ZDOTDIR="$out/zdotdir"
  PGPASSFILE=/nonexistent/pgpass-denied-by-dispatch
  PGSERVICEFILE=/nonexistent/pgservice-denied-by-dispatch
  DOCKER_HOST=unix:///nonexistent/docker-denied-by-dispatch.sock
  GOMAXPROCS=8
  GOPROXY=off
  GOTOOLCHAIN=local
  GIT_CONFIG_GLOBAL=/dev/null
  XDG_CONFIG_HOME="$out/config"
  XDG_CACHE_HOME="$out/cache"
  GROK_PROC_PROTECTION=1
  DISPATCH_MAIN="$(dirname "$common")"
)

# A listener on the host's loopback for the preflight to fail to reach. A listening socket
# completes the handshake without accept(), so reaching it proves the loopback is shared.
python3 -c 'import socket, time
s = socket.socket(); s.bind(("127.0.0.1", 0)); s.listen(8)
print(s.getsockname()[1], flush=True); time.sleep(10**6)' >"$out/loopback.port" &
lpid=$!
trap 'kill "$lpid" 2>/dev/null || true' EXIT
for _ in $(seq 50); do [ -s "$out/loopback.port" ] && break; sleep 0.1; done
set_env+=(DISPATCH_LOOPBACK_PORT="$(cat "$out/loopback.port")")

limit="${GROK_TIMEOUT:-5400}"
head_before=$(git rev-parse HEAD)
echo "dispatch: model=$model timeout=${limit}s out=$out" >&2

env "${unset_env[@]}" "${set_env[@]}" grok --prompt-file "$out/task.md" --cwd "$tree" \
  --sandbox "$profile" --always-approve --no-memory --no-subagents --disable-web-search \
  --model "$model" --max-turns "${GROK_MAX_TURNS:-300}" \
  --output-format stream-json "${deny_args[@]}" "${extra[@]}" \
  >"$out/stream.jsonl" 2>"$out/stderr.log" </dev/null &
pid=$!

start=$(date +%s)
seen=
reason=
while kill -0 "$pid" 2>/dev/null; do
  now=$(date +%s)
  if [ -z "$seen" ] && grep -q '"type":"result"' "$out/stream.jsonl" 2>/dev/null; then
    seen=$now
  fi
  if [ -n "$seen" ] && [ $((now - seen)) -ge 60 ]; then
    reason='hung after its result event; killed'
    kill "$pid"
    break
  fi
  if [ $((now - start)) -ge "$limit" ]; then
    reason="hit GROK_TIMEOUT=${limit}s; killed"
    kill "$pid"
    break
  fi
  sleep 5
done
code=0
wait "$pid" || code=$?
elapsed=$(($(date +%s) - start))
kill "$lpid" 2>/dev/null || true
chmod -R u+w "$out/cache" 2>/dev/null && rm -rf "$out/cache"

exec "$skill/check.sh" "$out" "$head_before" "$code" "$elapsed" "$reason" "$model"
