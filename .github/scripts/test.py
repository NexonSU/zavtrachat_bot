"""Run independent Go test processes and produce one atomic coverage profile."""

import json
import subprocess
import tempfile
from collections import Counter
from pathlib import Path


# Processes isolate the Bot, DB and Config globals. Keep all birthday tests
# together so they share the ten decoded backgrounds. PostgreSQL tests use
# private schemas. Unmatched names automatically run in the last group.
QUOTES = "Quote"
CARDS = "Nishev|Birthday"
GROUPS = {
    "quotes": f"-run=^Test({QUOTES})",
    "cards": f"-run=^Test({CARDS})",
    "other": f"-skip=^Test({QUOTES}|{CARDS})",
}


def merge_coverage(directory):
    counts = Counter()
    for group in GROUPS:
        with (directory / f"{group}.out").open() as profile:
            if profile.readline().strip() != "mode: atomic":
                raise ValueError(f"{group}: expected atomic coverage")
            for line in profile:
                block, count = line.rsplit(" ", 1)
                counts[block] += int(count)
    if not counts:
        raise ValueError("No coverage data")
    with Path("coverage.out").open("w") as merged:
        print("mode: atomic", file=merged)
        for block, count in counts.items():
            print(block, count, file=merged)


def run_tests(directory):
    processes = {}
    for group, selection in GROUPS.items():
        command = [
            "go", "test", "-vet=all", "-race", "-count=1", "-timeout=300s",
            f"-coverprofile={directory / group}.out", "-json", selection, "./...",
        ]
        print(f"Starting {group} ({selection})", flush=True)
        with (directory / f"{group}.jsonl").open("w") as log:
            processes[group] = subprocess.Popen(command, stdout=log)

    # Keep logs separate until every process exits, including on failure.
    failed = [name for name, process in processes.items() if process.wait() != 0]
    seen = set()
    with Path("test-results.jsonl").open("w") as results:
        for group in GROUPS:
            log = (directory / f"{group}.jsonl").read_text()
            results.write(log)
            if group in failed:
                print(log)
                continue
            events = [json.loads(line) for line in log.splitlines()]
            tests = {
                (e["Package"], e["Test"]) for e in events
                if e["Action"] == "run" and "/" not in e["Test"]
            }
            elapsed = sum(e["Elapsed"] for e in events if e["Action"] == "pass" and "Test" not in e)
            print(f"{group}: {len(tests)} tests, {elapsed:.1f}s")
            if not tests or seen.intersection(tests):
                print(f"Empty group or duplicate tests: {sorted(seen.intersection(tests))}")
                failed.append(group)
            seen.update(tests)
    if failed:
        raise SystemExit(f"Failed test groups: {', '.join(failed)}")
    merge_coverage(directory)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as work:
        run_tests(Path(work))
