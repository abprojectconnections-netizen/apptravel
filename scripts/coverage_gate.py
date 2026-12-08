#!/usr/bin/env python3
"""Per-package Go coverage gate (ratchet toward the 80 % business-logic target).

Usage: python3 scripts/coverage_gate.py PROFILE [PROFILE ...]
  e.g. services/api-go/coverage.out services/api-go/coverage-mysql.out

Several profiles (e.g. the in-memory run and the MySQL run with -coverpkg) are
merged: a code block counts as covered if any run covered it.

* Every package listed in FLOORS must stay at or above its floor. Floors are the
  measured coverage when the gate was introduced (2026-12-01; auth/httpx raised
  2026-12-02 after new tests), rounded down; raise
  them as tests are added, never lower them to make CI pass.
* Packages already at or above TARGET must stay there.
* A package that has statements but is neither in FLOORS nor EXCLUDED fails the
  gate, so new code cannot slip in untested.
"""
import re
import sys
from collections import defaultdict

MODULE = "github.com/Bas-travel/tep/services/api-go/"
TARGET = 80.0
FLOORS = {
    "internal/api": 84.0,  # merged in-memory + MySQL profiles (in-memory alone: 65.8%)
    "internal/auth": 93.0,
    "internal/config": 80.0,
    "internal/db": 90.0,  # 2026-12-07: fake-driver Migrate tests + fake Redis; real-driver in-memory run ≈96%
    "internal/httpx": 99.0,
    "internal/media": 80.0,
    "internal/objstore": 80.0,
    "internal/stripe": 80.0,
}
EXCLUDED = {
    "cmd/api": "process wiring; covered by the CI migrations + health step",
    "internal/objstore/s3fake": "test double",
}

LINE = re.compile(r"^(.+)/[^/]+\.go:\d+\.\d+,\d+\.\d+ (\d+) (\d+)$")


def measure(paths):
    seen = {}
    for path in paths:
        with open(path) as f:
            lines = f.readlines()
        for line in lines:
            m = LINE.match(line.strip())
            if not m:
                continue
            block = line.rsplit(" ", 1)[0]
            pkg, stmts, count = m.group(1), int(m.group(2)), int(m.group(3))
            # a block can appear in several profiles (and several times in one): covered if any entry is
            prev = seen.get(block)
            seen[block] = (pkg, stmts, max(count, prev[2] if prev else 0))
    total, hit = defaultdict(int), defaultdict(int)
    for pkg, stmts, count in seen.values():
        pkg = pkg[len(MODULE):] if pkg.startswith(MODULE) else pkg
        total[pkg] += stmts
        if count > 0:
            hit[pkg] += stmts
    return {p: 100.0 * hit[p] / total[p] for p in total if total[p]}


def main(paths):
    cov = measure(paths)
    if not cov:
        print(f"no coverage data in {', '.join(paths)}")
        return 1
    print("profiles: " + ", ".join(paths) + "\n")
    failed = False
    print(f"{'package':28} {'coverage':>9} {'floor':>7}  status")
    for pkg in sorted(set(cov) | set(FLOORS)):
        if pkg in EXCLUDED:
            print(f"{pkg:28} {cov.get(pkg, 0):8.1f}% {'-':>7}  excluded: {EXCLUDED[pkg]}")
            continue
        c = cov.get(pkg)
        floor = FLOORS.get(pkg)
        if c is None:
            print(f"{pkg:28} {'n/a':>9} {floor:6.1f}%  FAIL (no coverage data: tests missing or package removed?)")
            failed = True
            continue
        if floor is None:
            print(f"{pkg:28} {c:8.1f}% {'-':>7}  FAIL (new package: add a floor in scripts/coverage_gate.py)")
            failed = True
            continue
        ok = c + 1e-9 >= floor
        note = "ok" if ok else "FAIL (below floor)"
        if ok and c < TARGET:
            note += f" (target {TARGET:.0f}%)"
        print(f"{pkg:28} {c:8.1f}% {floor:6.1f}%  {note}")
        failed |= not ok
    gated = [p for p in cov if p not in EXCLUDED]
    below = [p for p in gated if cov[p] < TARGET]
    print(f"\n{len(gated) - len(below)}/{len(gated)} packages at the {TARGET:.0f}% target")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:] or ["services/api-go/coverage.out"]))
