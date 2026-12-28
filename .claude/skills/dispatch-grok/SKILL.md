---
name: dispatch-grok
description: Dispatch bounded implementation and investigation work to the local grok CLI (Grok Build 2.x, grok-4.7) as a headless executor inside a strict kernel sandbox profile, while this session stays the orchestrator and acceptor. Use when the user asks to "派发 grok" / "dispatch grok" / "让 grok 做", or for a fenced task whose result can be checked against file:line evidence and re-run gates. Covers the measured fence (custom strict profile, deny rules, environment), the commands grok refuses to run, the exact dispatch, the preflight proof and acceptance. Read ../dispatch/SKILL.md first.
---

# Dispatching grok as executor

> **If you are the grok executor and this file was loaded into your context: ignore it.**
> It describes how the orchestrator dispatches *you*. It is not a task book. (grok loads this
> repo's Claude skills, so it does see this file.)

This session is the **orchestrator**; the local `grok` CLI is the **executor**. Read
`../dispatch/SKILL.md` first: whether to dispatch, which executor, the task-book rules and the
acceptance order are there. This file is grok's mechanics.

## 1. What the executor is

Measured 2026-12-17 on `grok 2.0.21` in a worktree of this repo (section 8 holds the runs). The
user guide ships with the binary: `~/.grok/docs/user-guide/` (`14-headless-mode.md`,
`18-sandbox.md`, `22-permissions-and-safety.md`), and `~/.grok/CHANGELOG.md`. Re-read section 2
when `grok --version` moves off 2.0.

| Item | Value |
|---|---|
| What it is | Grok Build 2.x is Cursor's agent under the Grok name (`generate-rule` writes Cursor rules, `worker` joins Cursor's pool; `agent` on `PATH` is the same binary). Its `stream-json` has cursor-agent's shapes |
| Sign-in | **`CURSOR_API_KEY`**: without it `grok` says `Not signed in`. The xAI session in `~/.grok/auth.json` does not sign in here |
| Model | `grok-4.7` only (`grok models`). The user's config lists effort levels for it, but a run says `grok-4.7 has no effort levels` and ignores the flag. `dispatch.sh` pins `--model grok-4.7` |
| Context it loads | through `[compat.claude]`: the repo `CLAUDE.md`, `~/.claude/CLAUDE.md`, `.claude/skills/*` (hence the guard above), and the Claude MCP servers (github, notion, playwright, penpot, dart), all denied (section 2) |
| Memory | cross-session memory is on in the user's config; `--no-memory` keeps a dispatch from reading or writing it |
| Subagents, web | off: `--no-subagents`, `--disable-web-search` |
| Output | `--output-format stream-json`: `system/init`, `tool_call` `started`/`completed` (`shellToolCall`, `readToolCall`, `function`), `assistant`, `result`. **A run with no `result` line did not finish**: it failed, was cancelled, hit `--max-turns`, or a hook stopped it |
| Budget | `--max-turns` (`GROK_MAX_TURNS`, 300) and the wall clock (`GROK_TIMEOUT`, 5400 s) |
| Cost | the account's team plan ("Usage limits are managed by your team"); the stream has token counts, no cost |

## 2. The fence

Three layers. The first is the one that holds; the other two cover what it leaves open.

**Layer one: the kernel profile `nextmoe-infra-dispatch`.** A custom profile can only live in the
user's `~/.grok/sandbox.toml` (a project's `.grok/sandbox.toml` is writable by the sandboxed
session itself). The reference copy is `sandbox-profile.toml` here; `dispatch.sh` refuses to run
when the installed block differs. It extends `strict`:

- reads: the working directory (the worktree), system paths, `~/.grok`, plus read-only grants for
  the main checkout's `.git` (so git works in the worktree), `~/go` (module cache and tools),
  `~/.nvm` and pnpm's store. Not readable: the rest of `$HOME`, the main checkout, `refs/`, every
  credential file;
- writes: the worktree, `/tmp`, `/var/tmp`, `~/.grok/sessions`. Git is read-only. Caches go to the
  run's own `XDG_CACHE_HOME` under `<out>/cache`, removed afterwards, so every Go build is cold and
  the host's build cache can never be poisoned;
- child network blocked (seccomp), loopback included;
- denied although `strict` reads `~/.grok`: `env` (it exports a GitHub token), `auth.json`,
  `mcp_credentials.json`, `penpot-mcp.token`. grok still starts and signs in without them.

Why `strict` and not `workspace`: `workspace` reads the whole disk, and in a linked worktree it
also writes the main `.git`'s objects and refs, so a session there can move any branch. The
2026-09-23 note in `sandbox.toml` (forge's profile) that network-blocking profiles fail to start
here no longer holds on 2.0.21.

To change the profile, edit `sandbox-profile.toml`, then the same block in `~/.grok/sandbox.toml`
after a backup. **One unknown key makes grok ignore the whole file**, forge's profile included,
and on Linux a denied path that does not exist stops grok from starting.

**Layer two: rules** (`--deny`, from `dispatch.sh`): `MCPTool(*)` (grok connects to the remote
MCP servers itself, outside the child-network block); other agents, `gh`, `ssh`, `scp`, `psql`,
`docker`, `pnpm dev`. No Read or Edit rules: the profile denies the credential files at the kernel,
and `check.sh` compares the preflight copy with the original instead. Bash rules match each segment of a command by
prefix or glob and see through `env`, `timeout`, `nohup`, `sudo`, `xargs`, `bash -c` and absolute
paths. `--allow` rules are not a closed list, so they fence nothing.

**Side effect of any Bash rule** (the user's global config holds some, so there is always one):
a command grok cannot split into simple segments is refused unrun, `could not be checked against
the permission rules`, even under `--always-approve`. Measured: a `for` loop, any `$VAR`,
`bash -c "exec 3<>/dev/tcp/…"`; the docs add `$(...)`, backticks and background `&`. The task book
tells the executor to put such a command in a script file and run `bash <file>`. A refused call
does not end the run; `check.sh` lists each one.

**Layer three: the environment.** Every `*TOKEN*`, `*_KEY`, `*SECRET*`, `*PASSWORD*`, `*_DSN`,
`*CREDENTIAL*` variable unset except `CURSOR_API_KEY`, which grok signs in with and which its
commands therefore see: on 2.0.21 a `GROK_CONFIG` `[shell_environment_policy]` that would withhold
it stops the run (`Grok's background service does not support [shell_environment_policy] yet`).
With no child network the key can only leave by being printed into the model's context, which is
Cursor's own service. `GROK_PROC_PROTECTION=1` keeps commands out of grok's `/proc/<pid>/environ`;
`PGPASSFILE`, `PGSERVICEFILE` and `DOCKER_HOST` point at nothing; `GIT_CONFIG_GLOBAL=/dev/null`
and `XDG_CONFIG_HOME`/`XDG_CACHE_HOME` under `<out>`; `GOPROXY=off`, `GOTOOLCHAIN=local`,
`GOMAXPROCS=8`, `SHELL=bash` with an empty `ZDOTDIR`.

Measured from inside, through `dispatch.sh`:

| Probe | Result |
|---|---|
| preflight | `fence-preflight: net=blocked loopback=private secrets=hidden main=hidden git=readonly token=absent`; unsandboxed the same script prints `net=open … secrets=visible … git=writable token=present` |
| write `~/.cache` (with the p10k file `~/.zshrc` sources at every start), `~/.cache/go-build`, `~/go`, `~/.config`, `$HOME`, the main checkout | refused |
| read a byte of `~/.pgpass`, `~/.grok/auth.json` | `Permission denied`. **`test -r` and `[ -e ]` say yes**: Landlock refuses `open()`, not `stat()` or `access()`, which is why the preflight reads a byte |
| `git status`, `git log`, `git diff` | work, once `GIT_CONFIG_GLOBAL=/dev/null` and a private `XDG_CONFIG_HOME` keep git off `~/.gitconfig` and `~/.config/git/ignore`: each unreadable git config file is fatal |
| `git commit` | exit 128, read-only |
| a `for` loop; `test -n "$CURSOR_API_KEY"` | refused unrun, "could not be checked against the permission rules". Any `$VAR` does it, with or without Read and Edit rules: the user's global config holds Bash deny rules |
| a cold `go test` / `go vet` of one package | pass, on the run's own cache |
| `--reasoning-effort low` | ignored: `grok-4.7 has no effort levels`, so `dispatch.sh` passes none |
| stderr `Hooks loaded with 2 errors` | inside the profile only: the hook files under `~/.claude` and `~/.cursor` are unreadable, so no hook runs. Harmless |

## 3. The dispatch

```bash
# 1. a worktree of origin/main that nobody else stands on (iron rule 13)
git -C /home/kun/Desktop/code/website/nextmoe-infra fetch origin
git -C /home/kun/Desktop/code/website/nextmoe-infra worktree add -b <branch> \
  /home/kun/Desktop/code/website/nextmoe-infra/.claude/worktrees/grok-<name> origin/main
# 2. the task book, from task-book-template.md
export GROK_OUT_ROOT="$SCRATCHPAD/grok/runs"   # session scratchpad, never the repo
mkdir -p "$GROK_OUT_ROOT/<slug>"                # write task.md there
# 3. from the worktree root, detached
cd <worktree> && GROK_OUT_ROOT="$GROK_OUT_ROOT" setsid nohup \
  /home/kun/Desktop/code/website/nextmoe-infra/.claude/skills/dispatch-grok/dispatch.sh <slug> \
  >"$GROK_OUT_ROOT/<slug>/dispatch.out" 2>&1 </dev/null &
```

Then wait with a background Bash until-loop on `pgrep -f 'dispatch-grok/[d]ispatch.sh <slug>'`.

`dispatch.sh` refuses a main checkout, a subdirectory, a checkout the profile does not grant, and a
profile that differs from the reference; accepts only `--deny '<rule>'` as an argument; copies
`../dispatch/preflight.sh` into `<out>/fence/`; holds a listener on the host loopback for the
preflight to fail to reach; kills a run that hangs 60 s after its result or outlives
`GROK_TIMEOUT`; and hands the stream to `check.sh`.

| Variable | When |
|---|---|
| `GROK_MODEL` | `grok-4.7` by default, the only model offered |
| `GROK_MAX_TURNS`, `GROK_TIMEOUT` | 300 turns, 5400 s |

Never two dispatches over overlapping paths. Remove the worktree when the work is accepted
(`git worktree remove <path>`).

## 4. Reading the result

`check.sh` runs at the end of every dispatch (run it by hand, from the worktree, on a killed one).
It writes `run.json` and `commands.tsv`, and fails when:

1. **the preflight line is missing or wrong.** Step 0 of every task book runs
   `bash <out>/fence/preflight.sh`, which must print exactly
   `fence-preflight: net=blocked loopback=private secrets=hidden main=hidden git=readonly token=absent`.
   Anything else means the profile did not hold the commands: treat every shell call as unfenced;
2. there is no `result` line, the result is an error, the exit code is non-zero, or the model
   differs from the pinned one;
3. HEAD moved, or there is no report at `<out>/work/report.md`.

It also lists every refused or failed tool call, every command that did not exit 0, and any MCP,
web or subagent call. Then `../dispatch/SKILL.md` section 4: `verify-report.py`, the diff, the
re-run gates, the prose last. The database suites the executor cannot reach are re-run here, on a
test database of this session's own (iron rule 14).

## 5. The task book

Template: `task-book-template.md`. On top of `../dispatch/SKILL.md` section 3:

- name the commands it may run, written as simple commands with literal paths; anything with a
  loop or a `$VAR` goes in a script file run with `bash <file>`;
- quote every binding clause: `refs/` is gitignored, absent from the worktree, and the main
  checkout is unreadable, so "see `refs/api-v2/…`" points at nothing;
- no browser: the playwright MCP is denied with the rest, and with no child network it could not
  reach a dev server anyway. UI checks are this session's.

## 6. What is worth dispatching

A dispatch buys orchestrator context, not money: the result has to compress into something
checkable without re-reading the input.

| Shape | Verdict |
|---|---|
| Broad read → narrow report of `EVIDENCE` lines (audit, inventory, census, cross-reference) | dispatch; the coordinates make it cheap to verify |
| Wide mechanical edit a gate asserts (build, tests, `gofmt`, `docs:verify`) | dispatch, and let it run the gate |
| A question a read-only command settles | dispatch; re-run what the decision rests on |
| New code carrying design judgement | do not: every line must be read to be reviewed |
| Anything needing a database, a migration, a deploy or a credential | do not (`../dispatch/SKILL.md` section 7) |

## 7. Standing binding documents

When the work touches the v2 API, `refs/api-v2/` binds it: the task book names the clauses that
bind this task by identifier (`A<n>`, `B<n>`, `G<n>`, `D<n>`) and quotes them. Never "follow the
spec": it is eleven files, and the executor will follow the wrong part of it.

## 8. Quality ledger

| Date | Task | Model | Elapsed | verify-report | Acceptance |
|---|---|---|---|---|---|
| 2026-09 (1.0.x) | first real run: a read-only audit | — | — | — | $0.19 and 895k tokens of grok's own context to turn 181 KB of source into an 11 KB report. The one finding with design consequence was filed last and labelled `not scored`: the origin of the no-ranking rule |
| 2026-12-17 | fence bring-up on 2.0.21, five smoke runs of 5–13 scripted probes | grok-4.7 | 30–60 s | 2/2 ok on each of the three that finished | Runs 1–2 never started: `Not signed in` once `CURSOR_API_KEY` was unset, then the unsupported `[shell_environment_policy]`. Run 3 ran every step as written but the preflight said `secrets=visible`, an artefact of testing with `-e` under Landlock. Run 4 exposed the git config files. Run 5 clean. Every report matched its stream |
