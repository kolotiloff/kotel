"""Summarize the existing go test -json stream without rerunning tests."""

import json
import sys
import time

start = time.monotonic()
tests = []
skipped = 0
packages = []
for line in sys.stdin:
    try:
        event = json.loads(line)
    except json.JSONDecodeError:
        # Keep diagnostics from tools that print outside the event stream.
        print(line, end="")
        continue
    action = event.get("Action")
    test = event.get("Test", "")
    if action in ("output", "build-output"):
        output = event.get("Output", "")
        if not (test and output.startswith(("=== RUN", "=== PAUSE", "=== CONT", "=== NAME", "--- PASS:"))):
            print(output, end="")
    if action == "skip" and test and "/" not in test:
        skipped += 1
    if action not in ("pass", "fail") or "/" in test:
        continue
    package = event["Package"].removeprefix("github.com/kolotiloff/agent-messenger/")
    row = (event.get("Elapsed", 0), package, test, action)
    (tests if test else packages).append(row)

print(f"Top-level tests completed: {len(tests)}, skipped: {skipped}")
for seconds, package, name, status in sorted(tests, reverse=True)[:10]:
    print(f"Slow test: {seconds:.2f}s {package} {name} {status}")

with open(sys.argv[1], "a", encoding="utf-8") as summary:
    print(f"### Native race suite ({time.monotonic() - start:.1f}s including build)\n", file=summary)
    print("Package times overlap. Top-level tests include their subtests.\n", file=summary)
    for title, rows, limit in [("Slowest packages", packages, 5), ("Slowest tests", tests, 15)]:
        print(f"#### {title}\n\nSeconds | Package | Test | Result\n---:|---|---|---", file=summary)
        for seconds, package, name, status in sorted(rows, reverse=True)[:limit]:
            print(f"{seconds:.2f} | `{package}` | {name or 'All'} | {status}", file=summary)
        print(file=summary)
