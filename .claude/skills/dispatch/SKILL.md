---
name: dispatch
description: The shared protocol for handing work to another agent - whether to dispatch at all, which executor, how to write a task book that does not lead the executor, and how to accept the result from facts before prose. Read it before any dispatch-grok, dispatch-cursor or dispatch-agy run, and when choosing between doing the work here, a Claude subagent, a cross-model review, or an external CLI executor. Holds preflight.sh and verify-report.py, which the executor skills share.
---

# Dispatching work to another agent

This session is the **orchestrator**: it decides, writes the task book, owns git and accepts.
An executor is a headless agent CLI run once, fenced, on a written task book. The executor skills
(`dispatch-grok`, `dispatch-cursor`, `dispatch-agy`) hold each CLI's fence and mechanics; this
file holds what is the same for all of them.

Generation is cheap; verification is the bottleneck. A dispatch costs a task book, a run and an
acceptance, and it pays only when the work is bounded, checkable, and cheaper to accept than to do.

## 1. Whether to dispatch, and to what

| Situation | Use |
|---|---|
| A handful of tool calls, or the answer needs this conversation's context | do it here |
| A broad read across many files where only the conclusion matters | Claude subagent (`Explore`) |
| Independent same-model work in parallel that writes code | Claude subagent with `isolation: "worktree"`, each on its own paths |
| A review of work this session wrote or argued for | a **fresh-context** reviewer given the code, not this session's conclusion (section 5) |
| A second model family's eyes on a design, a diff or a hunt | an external executor, read-only task book (section 5) |
| Bounded implementation or investigation, fenced, while this session keeps its context for acceptance | an external executor |
| The user steering several sessions by hand with diff review | a GUI control plane such as T3 Code; it has no fence and no acceptance, so it replaces neither |

Claude Code agent teams are experimental and Claude-only: they add coordination, not a second
model family, and teammates are not fenced the way these executors are.

## 2. Choosing the executor

| | grok | cursor | agy |
|---|---|---|---|
| Model | `grok-4.7` (xAI) | pinned `grok-4.7-xhigh`; many families on the account | Gemini 4 Neon only |
| Kernel fence | `strict`-based profile: secrets, main checkout and network out of reach, git read-only | Landlock, only in allowlist mode: network and loopback blocked, **credentials readable, git writable**; rules cover the rest | Antigravity sandbox: secrets and main checkout hidden, git read-only, network blocked; `~/.cache` closed by `dispatch.sh` |
| Ends a run early | `--max-turns`, a refused prompt never does | nothing; wall clock | **any action needing approval ends it**, reported as SUCCESS |
| Strength | long autonomous implementation, LSP | broad model choice, mature ledger | fast, capable reasoning on a small slice |
| Hazard | refuses unrun any command with a loop or a `$VAR` | the sandbox fails open silently (its section 2) | sycophantic, hallucinates over long context |
| Shell sees `CURSOR_API_KEY` | yes per its docs (it signs in with the key, and its default shell environment passes everything; the probe itself is refused as a `$VAR`) | yes, measured | no, measured |

For review diversity choose a family other than Claude: a Claude model through cursor is a copy
of the orchestrator's blind spots.

## 3. The task book

The executor sees nothing of this conversation. Each skill has a template; whatever the template,
the book:

- states the goal, the scope, what is **out** of scope, the binding constraints quoted verbatim,
  the precedent to follow, and the acceptance commands;
- names exactly the writable paths. One writer per path: never two dispatches, or a dispatch and
  this session, over overlapping paths (iron rule 13);
- carries **no hypothesis**. Ask for observations, not verdicts, and ask both ways ("where does X
  hold, where does it fail"). A model handed a suspicion returns it confirmed;
- keeps the answer key out. If the orchestrator has an expectation, it writes it to
  `<out>/expectation.md` **before** reading the result, outside anything the executor can read;
- asks for one concern per run. A run that reads half the repository starts inventing it;
- asks for the report in the machine-checked form below, with every finding at equal weight
  (no ranking, no "minor") and a positive control for any search that comes back empty.

```
EVIDENCE <path>:<line> | <that line, verbatim>
GATE <exit code> | <the command exactly as it was run>
```

## 4. Accepting the result: facts before prose

In this order, and the prose last:

1. **The skill's `check.sh` verdict** (printed when the run ends). FENCE NOT PROVEN, no result
   event, a moved HEAD or a cut-short run stops acceptance here.
2. **`python3 /home/kun/Desktop/code/website/nextmoe-infra/.claude/skills/dispatch/verify-report.py <out> <worktree>`.**
   It checks every `EVIDENCE` line against the tree and every `GATE` line against `commands.tsv`,
   the exit codes `check.sh` read from the stream. A line that is NOT FOUND, MISPLACED or NEVER
   RAN is not a finding; a report full of them is not read further.
3. **`git -C <worktree> status` and `diff`.** The diff is the result; the report is a claim about it.
4. **Re-run the gates** that matter, here.
5. **Then the prose**, read for leads to check, not for conclusions to adopt.

Never answer a report with "are you sure?": an executor asked to reconsider flips, whichever way
the truth lies. Doubt goes into a fresh run with a narrower book, or into checking it here.
The orchestrator commits the accepted diff itself, with explicit paths.

## 5. Review by another model

A reviewer that shares the author's context inherits its conclusions, and one that shares its
model family shares its blind spots. What measurably helps is the union of a fresh same-model
review and a cross-model review; a single stronger cross-model reviewer alone did not beat them
(arXiv 2610.01471). So, for work that matters:

- a fresh Claude subagent given the diff and the binding constraints, **not** this session's
  reasoning or verdict;
- one external executor of another family given the same, read-only, findings as `EVIDENCE` lines;
- every finding of either adjudicated here against the code. Agreement between reviewers is not
  evidence; the quoted line is.

## 6. Shared tools

- `preflight.sh` is the first command of every agy and grok run. It prints
  `fence-preflight: net=… loopback=… secrets=… main=… git=… token=…` from inside the executor's
  shell, which is the only proof the fence held; each `check.sh` holds the line it expects.
  cursor keeps its own preflight, whose sandbox shape differs.
- `verify-report.py <out> [tree]` as in section 4. The report may sit at `<out>/work/report.md`
  or `<out>/report.md`.

## 7. Never delegated

Design adjudication and scope; anything outward-facing (push, PR, deploy, messages, writes to a
shared database); merges and every other write to shared git state; reading or handling secrets;
the final acceptance. An executor may draft any of these as text for this session to act on.
