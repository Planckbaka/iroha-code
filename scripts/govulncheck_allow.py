#!/usr/bin/env python3
"""Fail CI on called govulncheck findings, with one documented exception.

google.golang.org/adk (through v1.10.0) imports the OpenTelemetry log API
from otel v1.45. otel v1.47 removes log.Value and does not compile with that
ADK. GO-2026-6974 is fixed only in otel v1.47, so it stays reachable until
ADK moves. Every other called vulnerability still fails the build.
"""

import json
import sys

# Called findings whose fix cannot be applied without breaking the ADK build.
ALLOWED_CALLED = {"GO-2026-6974"}


def findings(path):
    raw = open(path, encoding="utf-8").read()
    dec = json.JSONDecoder()
    i = 0
    while i < len(raw):
        while i < len(raw) and raw[i].isspace():
            i += 1
        if i >= len(raw):
            break
        obj, i = dec.raw_decode(raw, i)
        finding = obj.get("finding")
        if finding:
            yield finding


def called_ids(path):
    ids = []
    for finding in findings(path):
        trace = finding.get("trace") or []
        top = trace[0] if trace else {}
        if top.get("function"):
            ids.append(finding.get("osv", ""))
    return ids


def main(argv):
    if len(argv) != 2:
        print("usage: govulncheck_allow.py govulncheck.json", file=sys.stderr)
        return 2
    ids = called_ids(argv[1])
    blocked = sorted({osv for osv in ids if osv not in ALLOWED_CALLED})
    allowed = sorted({osv for osv in ids if osv in ALLOWED_CALLED})
    if allowed:
        print(
            "govulncheck: allowing called "
            + ", ".join(allowed)
            + " (OpenTelemetry v1.47 does not compile with google.golang.org/adk)"
        )
    if blocked:
        print("govulncheck: called vulnerabilities:", ", ".join(blocked), file=sys.stderr)
        return 1
    print("govulncheck: no unexpected called vulnerabilities")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
