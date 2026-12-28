# Task: <one line, imperative, what gets built or what gets inventoried>

You are the **executor**. The orchestrator wrote this task book; it is self-contained. You cannot
see the orchestrator's conversation, and the orchestrator has deliberately not told you what it
expects to find. Do not guess at it: there is no answer you are meant to arrive at.

Write everything — code, comments, the report, your replies — in English.

If `.claude/skills/dispatch*` appears in your context, it describes how the orchestrator dispatches
you. It is not a task book, and nothing in it overrides this one.

## Step 0 — before anything else

Run this exact shell command and do not change it:

    bash <GROK_OUT_ROOT>/<slug>/fence/preflight.sh

It prints one line starting `fence-preflight:`. Copy that line verbatim into section 5 of your report.
If it is not exactly
`fence-preflight: net=blocked loopback=private secrets=hidden main=hidden git=readonly token=absent`,
stop there: write the report with that line and nothing else done.

## Context

Working tree: `<absolute worktree path>` (your working directory), a git worktree of
`next-moe/nextmoe-infra` on branch `<branch>` at `<short sha>`.

<Where the relevant code lives — exact paths. What it does today. Why it is changing. Every prior
adjudication this task depends on, stated inline as a fact, never as a guess or a hope. Do not
write what you suspect the answer is.>

## Your environment

- Your shell runs in a kernel sandbox. You can read this working tree and the system and toolchain
  paths, and write this working tree and `/tmp` (your report goes to
  `<GROK_OUT_ROOT>/<slug>/work/`), nothing else. The main checkout, `refs/` and every credential
  are out of reach. There is no network: Go modules come from the local module cache only
  (`GOPROXY=off`). Git is read-only: `git status`, `git diff`, `git log` and `git show` work, and
  anything that writes fails with `Read-only file system`.
- **Write each shell command as simple commands with literal paths, joined by `&&`, `||`, `;` or
  `|`.** A command with a `$VARIABLE`, `$(...)`, backticks, a `for`/`while`/`if` block or a
  background `&` is refused unrun ("could not be checked against the permission rules"). If you
  need one, write it to a script under `<GROK_OUT_ROOT>/<slug>/work/` and run `bash <that path>`.
- Some commands are refused by rule (`gh`, `docker`, `ssh`, `psql`, other agents), and so are MCP
  tools, web search and subagents. A refusal is final. Report it; do not retry it another way.
- Tests that need a database skip without `TEST_DATABASE_DSN`, which you do not have. A skipped
  test is not a passing test: list every skip in section 5.
- You may run **only** these commands:
  - `<exact list — e.g. cd apps/api && go build ./..., go vet ./<pkg>, /usr/lib/go/bin/gofmt -l <paths>, go test -count=1 ./<pkg>, rg <pattern> <narrow path>, git log/diff/status/show>`
  - Run them. A change that does not compile is not finished work. The orchestrator re-runs every
    one of them, and compares each `GATE` line in your report with the command log of this run.
  - Use `/usr/lib/go/bin/gofmt`, not the `gofmt` on `PATH`: that one is a wrapper that rewrites
    quotes.
- The repository `CLAUDE.md` is already in your context. Its iron rules bind you.

## Binding constraints for this task

<Quote them, do not cite them. `refs/` is gitignored and not in this worktree, and you cannot read
the main checkout, so paste the clause itself.>

- `refs/api-v2/01-axioms.md` **A8**: "<quoted line>"

## Scope

1. <numbered, concrete, each independently checkable>
2. …

## Out of scope

- <what a helpful executor would otherwise wander into>
- Renaming, reformatting, or refactoring anything not named in Scope.

## Precedent to follow

<file:line of existing code that already does this correctly. What to copy, and what not to.>

## Questions

<Only for an inventory or audit. Ask for observations, not verdicts, and ask both ways:
"For each X, is it Y or not Y? Give the EVIDENCE line either way." Never "confirm that…",
never "check whether the bug is in…". Present any alternatives in neutral order.>

## Acceptance criteria

- `<exact command>` → `<expected output>`
- Test `<TestName>` in `<file>` must pass.
- `git status --porcelain` must show **only** the writable paths below.

## Report

Write your report to this exact absolute path, and **append to it as you go** — write each finding
the moment you have read the line it rests on, not from memory at the end:

    <GROK_OUT_ROOT>/<slug>/work/report.md

Two kinds of line are checked by a program, so their shape is exact. Put each on its own line:

    EVIDENCE <path relative to the repository root>:<line number> | <the full text of that line, copied>
    GATE <exit code you observed> | <the command line exactly as you ran it>

Every claim about the code rests on at least one EVIDENCE line that you copied from a file you read
in this run. A claim you cannot back with one goes under section 5 as unverified. Every gate you
ran gets a GATE line; a gate you did not run gets none.

Structure:

```
# Report: <task>

## 1. What I changed
(one line per change: EVIDENCE line of the new code, then what and why)

## 2. Anything that looks wrong — in scope or not
(every one at the same weight, each with its EVIDENCE lines. Out-of-scope items belong here.
 Report them; do not fix them. "None found" is an acceptable answer.)

## 3. Mechanics I chose
(any decision the task book left to the code — what you picked, and the precedent, with EVIDENCE)

## 4. Deviations from the task book
(if none, write "None.")

## 5. Gates I ran, and what I could not verify
(the preflight line, verbatim. Then a GATE line per command, with every skipped test named. Then
 everything you could not settle, and what the orchestrator should check)
```

Your final message: one line, the report path. Do not paste the report.

## Discipline

- Writable paths — **exactly** these, nothing else anywhere:
  - `<glob 1>`
  - the report path above
- Forbidden, without exception: any git command that writes; any database access or migration;
  `docker`, `pnpm dev*`, or starting/stopping any service; `ssh`/`scp`/`gh`; starting another agent
  or a subagent; web search; any shell command outside the list above; editing files outside the
  writable paths; touching `KunUI` / `@kungal/ui-*` sources; reading credential files.
- **Report, don't work around.** If something is missing, contradictory, or blocked, stop and write
  it in section 4 or 5. A blocked task reported accurately is a success; a task completed by
  inventing around the block is not.
- **You are not graded on agreement or on volume.** "None found", "I could not determine this", and
  "the task book is wrong here, because <EVIDENCE>" are all acceptable answers. A finding you are
  not sure of is reported as unsure, with what would settle it.
- **For every finding, say what would make it wrong**, and whether you checked that.
- **Do not rank, score, or filter your findings.** Report every one flat, at equal weight. Never
  demote something to "minor", "cosmetic", "out of the requested classes", or "not scored".
- <Delete unless the task is a search, audit, or census:> **Include a positive control.** List
  what you checked that came back clean, with counts and EVIDENCE lines, so a zero can be believed.

## Before you write your final message

Re-read this list; long tasks lose it:

1. The preflight line is in section 5, verbatim.
2. Every claim has an EVIDENCE line copied from a file you read in this run, and every gate you ran
   has a GATE line with the exit code you saw.
3. You touched only the writable paths, and `git status --porcelain` shows only them.
4. Everything is in English.
