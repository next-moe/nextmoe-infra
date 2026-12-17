#!/usr/bin/env bash
# Read one dispatch's stream back and say whether the run can be trusted. dispatch.sh calls it when
# the run ends; call it by hand, from the executor's worktree, on a run that was killed.
#
#   check.sh <out-dir> [head-before] [exit-code] [elapsed-seconds] [kill-reason] [expected-model]
#
# Writes run.json and commands.tsv (call id, exit code or "refused", command line) beside the
# stream. Exits non-zero on any failure.
set -uo pipefail

out="${1:?usage: check.sh <out-dir> [head-before] [exit-code] [elapsed] [reason] [model]}"
head_before="${2:-}"
code="${3:-0}"
elapsed="${4:-?}"
reason="${5:-}"
want_model="${6:-}"
stream="$out/stream.jsonl"
fail=0
say() { echo "dispatch: $*" >&2; }

done_calls='select(.type == "tool_call" and .subtype == "completed")'
shells="$done_calls"' | .tool_call.shellToolCall // empty'

jq -c 'select(.type == "result")' "$stream" 2>/dev/null | tail -n 1 >"$out/run.json" || true
model=$(jq -r 'select(.type == "system" and .subtype == "init") | .model // empty' "$stream" 2>/dev/null | head -n 1)

jq -r "$done_calls"' | .call_id as $id | .tool_call.shellToolCall // empty | .result as $r
  | [ ($id // "?" | split("\n")[0]),
      (if $r.success then ($r.success.exitCode // 0 | tostring)
       elif $r.failure then ($r.failure.exitCode // "?" | tostring)
       else "refused" end),
      ((.args.command // "") | gsub("[\t\r\n]"; " ")) ] | @tsv' \
  "$stream" >"$out/commands.tsv" 2>/dev/null || true

# A run that failed, was cancelled, hit --max-turns or was stopped by a hook writes no result line.
if [ ! -s "$out/run.json" ]; then
  say "no result event: the run did not finish (exit=$code elapsed=${elapsed}s ${reason}); see $out/stderr.log"
  fail=1
else
  jq -r --arg e "$elapsed" --arg m "$model" --arg o "$out" --arg n "$(wc -l <"$out/commands.tsv")" \
    '"subtype=\(.subtype) is_error=\(.is_error) elapsed=\($e)s commands=\($n) model=\($m) tokens_in=\(.usage.inputTokens // "?") cache_read=\(.usage.cacheReadTokens // "?") tokens_out=\(.usage.outputTokens // "?") reasoning=\(.usage.reasoningTokens // "?") out=\($o)"' \
    "$out/run.json"
  [ "$(jq -r '.is_error' "$out/run.json")" = false ] || { say "the result event reports an error"; fail=1; }
fi
[ -z "$reason" ] || say "$reason"
[ -z "$want_model" ] || [ "$model" = "$want_model" ] || { say "model is '$model', not $want_model"; fail=1; }

# The profile is applied by grok at start; this line from inside the shell is the only proof that
# the commands it ran were held by it.
expected='fence-preflight: net=blocked loopback=private secrets=hidden main=hidden git=readonly token=absent'
preflight=$(jq -r "$shells"' | select((.args.command // "") | test("fence/preflight\\.sh"))
  | .result.success.stdout // empty' "$stream" 2>/dev/null | tr -d '\r' | grep '^fence-preflight:' || true)
unfenced=$(printf '%s\n' "$preflight" | grep -vxF "$expected" || true)
# The copy sits in /tmp, which the executor can write.
tampered=
cmp -s "$out/fence/preflight.sh" "$(dirname "${BASH_SOURCE[0]}")/../dispatch/preflight.sh" ||
  tampered="; and the preflight copy in $out/fence was changed during the run"
if [ -z "$preflight" ] || [ -n "$unfenced" ] || [ -n "$tampered" ]; then
  say "FENCE NOT PROVEN; treat every shell call in this run as unsandboxed. Preflight said: ${preflight:-nothing}${tampered}"
  fail=1
fi

# A command grok cannot split into simple segments (a loop, $(...), some redirections) is refused
# as "could not be checked against the permission rules" while any Bash rule is set; so is a
# command a deny rule matches. Either way the run goes on, and this is the record of it.
refused=$(jq -r "$done_calls"' | .tool_call | to_entries[0] | .key as $k | .value.result // {}
  | if .spawnError then "\($k): \(.spawnError.command // "") -> \(.spawnError.error | gsub("\n"; " "))"
    elif .error then "\($k): \((.error.errorMessage // .error) | tostring | gsub("\n"; " "))"
    else empty end' "$stream" 2>/dev/null || true)
[ -z "$refused" ] || { say "$(printf '%s\n' "$refused" | wc -l) tool call(s) failed or were refused:"; printf '%s\n' "$refused" | cut -c1-240 >&2; }

nonzero=$(awk -F'\t' '$2 != "0" && $2 != "refused"' "$out/commands.tsv")
[ -z "$nonzero" ] || { say "commands that did not exit 0 (call, code, command):"; printf '%s\n' "$nonzero" | cut -c1-220 >&2; }

other=$(jq -r "$done_calls"' | .tool_call.function // empty | .name
  | select(test("__|web_|search|fetch|browser|task|subagent"; "i"))' "$stream" 2>/dev/null | sort | uniq -c || true)
[ -z "$other" ] || { say "MCP, web or subagent calls (all fenced off; each should show as refused above):"; printf '%s\n' "$other" >&2; }

if [ ! -s "$out/work/report.md" ]; then
  say "no report at $out/work/report.md"
  fail=1
fi

if [ -n "$head_before" ] && [ "$(git rev-parse HEAD)" != "$head_before" ]; then
  say "HEAD MOVED during the run ($head_before -> $(git rev-parse HEAD))"
  fail=1
fi

if [ -s "$out/stderr.log" ]; then
  echo '--- stderr ---' >&2
  tail -c 2000 "$out/stderr.log" >&2
fi
if [ "$code" -ne 0 ] && [ -z "$reason" ]; then
  say "grok exited $code; inspect $out/stderr.log"
  fail=1
fi
exit "$fail"
