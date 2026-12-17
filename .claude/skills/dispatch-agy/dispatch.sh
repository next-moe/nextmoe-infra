#!/usr/bin/env bash
# Dispatch one agy (Antigravity CLI, Gemini) executor run. See SKILL.md in this directory.
#
#   AGY_OUT_ROOT=<dir> dispatch.sh <slug> [--deny '<rule>']... [extra agy args...]
#
# Run it from the root of a linked worktree (never the main checkout). Expects
# <AGY_OUT_ROOT>/<slug>/task.md. The executor may write the worktree and <out>/work/, where its
# report goes; settings.json, stream.jsonl, stderr.log, run.json and commands.tsv land beside
# task.md. `--deny` adds a per-task rule; everything else passes straight through.
#
# Start it detached (SKILL.md section 3).
set -euo pipefail

slug="${1:?usage: dispatch.sh <slug> [--deny rule]... [extra agy args...]}"
shift

root="${AGY_OUT_ROOT:?set AGY_OUT_ROOT to a directory under the session scratchpad}"
out="$root/$slug"
skill="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
[ -f "$out/task.md" ] || { echo "dispatch: missing $out/task.md" >&2; exit 2; }
# The task book travels as one argv string, and Linux caps a single argument at 128 KiB.
[ "$(wc -c <"$out/task.md")" -lt 120000 ] || { echo "dispatch: task.md is over 120 KiB" >&2; exit 2; }

tree="$PWD"
[ "$(git rev-parse --show-toplevel 2>/dev/null)" = "$tree" ] ||
  { echo "dispatch: run from the root of a git worktree" >&2; exit 2; }
gitdir=$(git rev-parse --path-format=absolute --git-dir)
common=$(git rev-parse --path-format=absolute --git-common-dir)
[ "$gitdir" != "$common" ] ||
  { echo "dispatch: $tree is a main checkout; dispatch into a linked worktree (iron rule 13)" >&2; exit 2; }
main="$(dirname "$common")"

model="${AGY_MODEL:-gemini-4-neon-high}"
case "$model" in
  gemini-4-neon-*) ;;
  *) echo "dispatch: AGY_MODEL=$model; this skill dispatches the Neon family only (SKILL.md section 1)" >&2; exit 2 ;;
esac

extra=()
pass=()
while [ $# -gt 0 ]; do
  case "$1" in
    --deny) extra+=("${2:?--deny needs a rule}"); shift 2 ;;
    # Each of these defeats the fence, swaps the model or the prompt, or resumes a long context.
    --dangerously-skip-permissions | --mode | --mode=* | --settings | --settings=* | --sandbox \
      | --add-dir | --add-dir=* | --model | --model=* | --effort | --effort=* | -c | --continue \
      | -r | --conversation | --conversation=* | --resume | --resume=* | --remote-agent \
      | --remote-control | --project | --project=* | --new-project | --agent | --agent=* \
      | -i | --prompt-interactive | -p | --print | --prompt | --input-format | --input-format=* \
      | --output-format | --output-format=* | --print-timeout | --print-timeout=*)
      echo "dispatch: refusing $1 (SKILL.md section 3)" >&2; exit 2 ;;
    *) pass+=("$1"); shift ;;
  esac
done

mkdir -p "$out/work" "$out/fence" "$out/zdotdir"
cp "$skill/../dispatch/preflight.sh" "$out/fence/preflight.sh"

# The user's global settings allow command(*), read_file(*), write_file(*) and read_url(*): a
# command allow runs a command outside the sandbox unprompted, a write_file allow is mounted
# read-write into it, a read_url allow opens its network. --settings merges inside `permissions`
# list by list, so a deny-only override keeps every global allow; each list is set here.
# A write_file deny inside the tree is a read-only mount for the shell as well.
deny=(
  "write_file($tree/.claude)" "write_file($tree/.cursor)" "write_file($tree/.agents)"
  "write_file($tree/.agent)"  "write_file($tree/.gemini)" "write_file($tree/CLAUDE.md)"
  "write_file($tree/AGENTS.md)" "write_file($tree/GEMINI.md)" "write_file($out/fence)"
  "write_file($HOME/.cache)"
  'command(git clean)' 'command(git checkout)' 'command(git restore)' 'command(git reset)'
  'command(git stash)' 'command(git switch)'
  'command(agy)' 'command(grok)' 'command(cursor-agent)' 'command(claude)' 'command(codex)'
  'command(gh)' 'command(ssh)' 'command(psql)' 'command(docker)' 'command(sudo)' 'command(pnpm dev)'
)
# The worktree's git dir lives in the main checkout's .git, which the sandbox hides: without this
# read-only mount every git command fails, with it every git write fails `Read-only file system`.
# On 2026-12-17 a sandboxed `touch ~/.cache/x` landed on the host, and ~/.zshrc sources
# ~/.cache/p10k-instant-prompt-*.zsh at every shell start. The write deny above closes ~/.cache;
# an allow for ~/.cache/go-build under it was not mounted at all, so caches go to the run's own
# XDG_CACHE_HOME and the host's build cache is never writable.
allow=("read_file($common)" "read_file($out/fence)")
jq -n --argjson n "${#allow[@]}" '{
    agentMode: "accept-edits",
    enableTerminalSandbox: true,
    toolPermission: "proceed-in-sandbox",
    allowNonWorkspaceAccess: false,
    artifactReviewPolicy: "always-proceed",
    permissions: {allow: $ARGS.positional[:$n], ask: [], deny: $ARGS.positional[$n:]}
  }' --args "${allow[@]}" "${deny[@]}" "${extra[@]}" >"$out/settings.json"

# Defence in depth behind the sandbox's network block: on 2026-12-17 the first probe's sandboxed
# shell could read GITHUB_PERSONAL_ACCESS_TOKEN, and anything it prints goes to the model.
unset_env=(-u SSH_AUTH_SOCK -u DATABASE_URL -u PGHOST -u PGUSER -u PGSERVICE)
while IFS= read -r v; do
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
  XDG_CACHE_HOME="$out/work/.cache"
  DISPATCH_MAIN="$main"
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

limit="${AGY_TIMEOUT:-5400}"
head_before=$(git rev-parse HEAD)
quota=$(agy usage 2>/dev/null | awk -F'\t' '$1 == "Gemini Models" && $2 ~ /Weekly/ {print $3}' || true)
echo "dispatch: model=$model timeout=${limit}s gemini_weekly_remaining=${quota:-?} out=$out" >&2

env "${unset_env[@]}" "${set_env[@]}" agy -p "$(cat "$out/task.md")" \
  --sandbox --settings "$out/settings.json" --add-dir "$out/work" \
  --model "$model" --output-format stream-json --print-timeout "${limit}s" \
  "${pass[@]}" >"$out/stream.jsonl" 2>"$out/stderr.log" </dev/null &
pid=$!

start=$(date +%s)
seen=
reason=
while kill -0 "$pid" 2>/dev/null; do
  now=$(date +%s)
  if [ -z "$seen" ] && grep -q '"event":"result"' "$out/stream.jsonl" 2>/dev/null; then
    seen=$now
  fi
  if [ -n "$seen" ] && [ $((now - seen)) -ge 60 ]; then
    reason='hung after its result event; killed'
    kill "$pid"
    break
  fi
  if [ $((now - start)) -ge $((limit + 300)) ]; then
    reason="outlived --print-timeout ${limit}s by five minutes; killed"
    kill "$pid"
    break
  fi
  sleep 5
done
code=0
wait "$pid" || code=$?
elapsed=$(($(date +%s) - start))
kill "$lpid" 2>/dev/null || true
chmod -R u+w "$out/work/.cache" 2>/dev/null && rm -rf "$out/work/.cache"

exec "$skill/check.sh" "$out" "$head_before" "$code" "$elapsed" "$reason" "$model"
