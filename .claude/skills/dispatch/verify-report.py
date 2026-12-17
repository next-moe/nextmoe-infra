#!/usr/bin/env python3
"""Check a report's EVIDENCE and GATE lines against the tree and the stream. See SKILL.md here.

    verify-report.py <out-dir> [tree]      (tree defaults to the current directory)

    EVIDENCE <path>:<line> | <the text of that line, verbatim>
    GATE <exit code> | <the command line exactly as it was run>

The report is <out-dir>/work/report.md, or <out-dir>/report.md. EVIDENCE is checked against the
file as it is now; GATE against commands.tsv, which each executor's check.sh writes from the run's
own tool results. Exits 1 if any line is unsupported.
"""
import csv
import pathlib
import re
import sys

EVIDENCE = re.compile(r"^EVIDENCE\s+(?P<path>[^\s:|]+):(?P<line>\d+)\s*\|\s?(?P<quote>.*)$")
GATE = re.compile(r"^GATE\s+(?P<code>-?\d+)\s*\|\s?(?P<cmd>.*)$")
NEAR = 5
MIN_QUOTE = 12


def ws(s: str) -> str:
    return " ".join(s.split())


def unwrap(s: str) -> str:
    s = s.strip()
    if len(s) >= 2 and s[0] == s[-1] == "`" and s.count("`") == 2:
        s = s[1:-1].strip()
    return s


def check_evidence(tree: pathlib.Path, path: str, line_no: int, quote: str) -> str:
    q = ws(unwrap(quote))
    if not q:
        return "MALFORMED: empty quote"
    f = pathlib.Path(path) if path.startswith("/") else tree / path
    if not f.is_file():
        return "NO FILE"
    lines = [ws(x) for x in f.read_text(errors="replace").splitlines()]
    at = lines[line_no - 1] if 1 <= line_no <= len(lines) else None
    if at is not None and q in at:
        return "ok" if len(q) >= MIN_QUOTE or q == at else "WEAK: quote too short to identify the line"
    for d in range(1, NEAR + 1):
        for n in (line_no - d, line_no + d):
            if 1 <= n <= len(lines) and q in lines[n - 1]:
                return f"SHIFTED to line {n}"
    hits = [i + 1 for i, x in enumerate(lines) if q in x]
    if hits:
        return f"MISPLACED: the text is at line {', '.join(map(str, hits[:5]))}"
    return "NOT FOUND in the file"


def main() -> int:
    if len(sys.argv) < 2:
        print(__doc__, file=sys.stderr)
        return 2
    out = pathlib.Path(sys.argv[1])
    tree = pathlib.Path(sys.argv[2] if len(sys.argv) > 2 else ".").resolve()
    report = next((p for p in (out / "work" / "report.md", out / "report.md") if p.is_file()), out / "report.md")
    if not report.is_file():
        print(f"verify: no report at {report}", file=sys.stderr)
        return 1

    ran: dict[str, list[str]] = {}
    tsv = out / "commands.tsv"
    if not tsv.is_file():
        print(f"verify: no {tsv}; every GATE line will read NEVER RAN", file=sys.stderr)
    else:
        for row in csv.reader(tsv.open(), delimiter="\t", quoting=csv.QUOTE_NONE):
            if len(row) == 3:
                ran.setdefault(ws(row[2]), []).append(row[1])

    bad = evidence = gates = 0
    for raw in report.read_text(errors="replace").splitlines():
        s = unwrap(re.sub(r"^(?:[-*]\s+|\d+\.\s+)", "", raw.strip()))
        if m := EVIDENCE.match(s):
            evidence += 1
            verdict = check_evidence(tree, m["path"], int(m["line"]), m["quote"])
        elif m := GATE.match(s):
            gates += 1
            codes = ran.get(ws(unwrap(m["cmd"])))
            if not codes:
                verdict = "NEVER RAN in this stream"
            elif m["code"] in codes:
                verdict = "ok"
            else:
                verdict = f"EXIT MISMATCH: the stream shows {', '.join(codes)}"
        elif s.startswith(("EVIDENCE", "GATE")):
            verdict = "MALFORMED"
        else:
            continue
        if verdict != "ok":
            bad += 1
            print(f"{verdict:<44} {s[:200]}")
    print(f"verify: {evidence} evidence and {gates} gate line(s), {bad} unsupported", file=sys.stderr)
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
