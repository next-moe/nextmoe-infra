#!/usr/bin/env bash
# Read one dispatch's stream back and say whether the run can be trusted. dispatch.sh calls it when
# the run ends; call it by hand, from the executor's worktree, on a run that was killed.
#
#   check.sh <out-dir> [head-before] [exit-code] [elapsed-seconds] [kill-reason] [expected-model]
#
# Writes run.json and commands.tsv (step, exit code or "refused", command line) beside the stream.
# Exits non-zero on any failure.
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

steps='select(.event == "step_update") | .step_update | select(.state != "ACTIVE")'

jq -c 'select(.event == "result") | .result' "$stream" 2>/dev/null | tail -n 1 >"$out/run.json" || true
model=$(jq -r 'select(.event == "init") | .init.model // empty' "$stream" 2>/dev/null | head -n 1)
mode=$(jq -r 'select(.event == "init") | .init.permission_mode // empty' "$stream" 2>/dev/null | head -n 1)

jq -r "$steps"' | select(.tool_name == "run_command")
  | [ .step_index,
      (if .state == "ERROR" then "refused"
       else (try ((.tool_info.output // "") | capture("exited with code (?<c>-?[0-9]+)").c) catch "?") end),
      ((.tool_info.parameters.CommandLine // "") | gsub("[\t\r\n]"; " ")) ] | @tsv' \
  "$stream" >"$out/commands.tsv" 2>/dev/null || true

if [ ! -s "$out/run.json" ]; then
  say "no result event (exit=$code elapsed=${elapsed}s ${reason}); see $out/stderr.log"
  fail=1
else
  jq -r --arg e "$elapsed" --arg m "$model" --arg p "$mode" --arg o "$out" --arg n "$(wc -l <"$out/commands.tsv")" \
    '"status=\(.status) elapsed=\($e)s commands=\($n) model=\($m) permission_mode=\($p) tokens_in=\(.usage.input_tokens // "?") cache_read=\(.usage.cache_read_tokens // "?") tokens_out=\(.usage.output_tokens // "?") thinking=\(.usage.thinking_tokens // "?") out=\($o)"' \
    "$out/run.json"
  [ "$(jq -r '.status' "$out/run.json")" = SUCCESS ] || { say "status is $(jq -r '.status' "$out/run.json"): $(jq -r '.error // ""' "$out/run.json")"; fail=1; }
  # Headless cannot prompt, so an action that needs approval is auto-denied, and on 1.5.25 that
  # ends the run with status SUCCESS and exit 0; this list is the only trace of it.
  denied=$(jq -r '[(.denied_actions // [])[] | .action] | join(", ")' "$out/run.json")
  if [ -n "$denied" ]; then
    say "RUN CUT SHORT at a permission headless cannot grant (${denied}): nothing after that point happened; the report is missing or partial"
    fail=1
  fi
fi
[ -z "$reason" ] || say "$reason"
[ "$mode" = proceed-in-sandbox ] || { say "permission_mode is '${mode:-none}', not proceed-in-sandbox"; fail=1; }
[ -z "$want_model" ] || [ "$model" = "$want_model" ] || { say "model is '$model', not $want_model"; fail=1; }

# The sandbox can fail to start; this line from inside the shell is the only proof it did.
expected='fence-preflight: net=blocked loopback=private secrets=hidden main=hidden git=readonly token=absent'
preflight=$(jq -r "$steps"' | select(.tool_name == "run_command" and .state == "DONE"
    and ((.tool_info.parameters.CommandLine // "") | test("fence/preflight\\.sh")))
  | .tool_info.output // empty' "$stream" 2>/dev/null | tr -d '\r' | grep '^fence-preflight:' || true)
unfenced=$(printf '%s\n' "$preflight" | grep -vxF "$expected" || true)
if [ -z "$preflight" ] || [ -n "$unfenced" ]; then
  say "FENCE NOT PROVEN; treat every shell call in this run as unsandboxed. Preflight said: ${preflight:-nothing}"
  fail=1
fi

refused=$(jq -r "$steps"' | select(.state == "ERROR")
  | "\(.tool_name): \(.tool_info.error.message // "?" | gsub("\n"; " "))"' "$stream" 2>/dev/null || true)
[ -z "$refused" ] || { say "$(printf '%s\n' "$refused" | wc -l) tool call(s) failed or were refused by a rule:"; printf '%s\n' "$refused" | cut -c1-220 >&2; }

nonzero=$(awk -F'\t' '$2 != "0" && $2 != "refused"' "$out/commands.tsv")
[ -z "$nonzero" ] || { say "commands that did not exit 0 (step, code, command):"; printf '%s\n' "$nonzero" | cut -c1-220 >&2; }

# A subagent inherits the sandbox (measured), but its tool calls are not in this stream, and its
# results reach the report only through the parent's paraphrase.
subs=$(jq -r "$steps"' | select(.step_type == "subagent") | .subagent_info.subagents[]? | .log_uri' "$stream" 2>/dev/null || true)
[ -z "$subs" ] || { say "$(printf '%s\n' "$subs" | wc -l) subagent(s) ran although the task book forbids them; transcripts:"; printf '%s\n' "$subs" >&2; }

web=$(jq -r "$steps"' | select(.tool_name // "" | test("^(search_web|read_url_content|open_browser_url|browser_|call_mcp_tool|generate_image)"))
  | "\(.tool_name) \(.tool_info.parameters | tostring | .[0:160])"' "$stream" 2>/dev/null || true)
[ -z "$web" ] || { say "web, browser or MCP calls (forbidden unless the task book allowed them):"; printf '%s\n' "$web" >&2; }

if [ ! -s "$out/work/report.md" ]; then
  say "no report at $out/work/report.md"
  fail=1
elif grep -qP '[\x{4e00}-\x{9fff}]' "$out/work/report.md" 2>/dev/null; then
  say "the report contains CJK text; the global ~/.gemini rule asking for Chinese won over the task book somewhere"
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
  say "agy exited $code; inspect $out/stderr.log"
  fail=1
fi
exit "$fail"
