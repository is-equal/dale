#!/usr/bin/env python3
"""Six heavy steps of this repository in parallel, with dale, `make -j4` and make with one job per core. macOS only."""

import argparse
import os
import re
import shutil
import statistics
import subprocess
import sys
import time
from pathlib import Path

sys.dont_write_bytecode = True
import speed  # noqa: E402
from machine import HERE, output  # noqa: E402

# Everything that the steps read. Secret files and local notes stay out of the copy.
SOURCES = ["cmd", "internal", "docs", "editors", "examples", "website", "go.mod", "go.sum", ".editorconfig"]
SECRETS = shutil.ignore_patterns(".env", ".env.*", "*.pem", "*.key", "*.p12", "credentials.json", "secrets")
# The test of the website examples stays out, because it spends most of its time waiting for a time limit.
PACKAGES = "$(go list ./... | grep -v /internal/docstest)"
STEPS = {
    "build": "go build -trimpath -ldflags '-s -w' -o .cache/dale-built ./cmd/dale",
    "build-windows": "GOOS=windows GOARCH=amd64 go build ./...",
    "vet": "go vet ./...",
    "test": f"go test -count=1 {PACKAGES}",
    "test-race": f"go test -race -count=1 {PACKAGES}",
    "website": "cd website\nnpm run check",
}
# The runner that the limits of docs/architecture.md, section 6, compare dale with.
REFERENCE = "make -j4"


def runners(dale, make):
    """The command of each runner, by the name that the result shows."""
    jobs = [4, os.cpu_count()]
    return {"dale": [str(dale), "all"], **{f"make -j{n}": [str(make), f"-j{n}", "all"] for n in jobs}}


def copy_repository(target):
    target.mkdir()
    for name in SOURCES:
        source = speed.REPO / name
        if source.is_dir():
            shutil.copytree(source, target / name, symlinks=True, ignore=SECRETS)
        elif source.exists():
            shutil.copy2(source, target / name)


def write_tasks(repo):
    (repo / "steps").mkdir()
    for name, command in STEPS.items():
        script = [
            "#!/bin/bash",
            "set -euo pipefail",
            'cd "$(dirname "$0")/.."',
            f'exec >"logs/{name}.log" 2>&1',
            'root="$PWD"',
            f"trap 'echo $? >\"$root/logs/{name}.exit\"' EXIT",
            f'export GOCACHE="$PWD/.cache/{name}"',
            "unset DALE_TASK",
            command,
        ]
        (repo / "steps" / f"{name}.sh").write_text("\n".join(script) + "\n")
    parallel = [f"    {name}" for name in STEPS]
    dale = ["task all {", "  needs parallel {", *parallel, "  }", "}"]
    make = [f".PHONY: all {' '.join(STEPS)}", f"all: {' '.join(STEPS)}"]
    for name in STEPS:
        dale += [f"task {name} {{", f"  run /bin/bash ./steps/{name}.sh", "}"]
        make += [f"{name}:", f"\t@/bin/bash ./steps/{name}.sh"]
    (repo / "tasks.dale").write_text("\n".join(dale) + "\n")
    (repo / "Makefile").write_text("\n".join(make) + "\n")


def environment(folder):
    env = speed.environment(folder)
    go = shutil.which("go")
    ask = [go, "env", "GOPATH", "GOMODCACHE"]
    gopath, modules = subprocess.run(ask, capture_output=True, text=True, check=True).stdout.split()
    env.update(
        PATH=f"{Path(go).parent}:{env['PATH']}",
        GOPATH=gopath,
        GOMODCACHE=modules,
        GOFLAGS="-mod=readonly",
        GOPROXY="off",
        GOTOOLCHAIN="local",
        npm_config_cache=str(folder / "npm"),
        npm_config_userconfig="/dev/null",
        npm_config_update_notifier="false",
        ASTRO_TELEMETRY_DISABLED="1",
    )
    return env


def reset(repo):
    for name in [".cache", "logs", "website/dist", "website/.astro"]:
        shutil.rmtree(repo / name, ignore_errors=True)
    (repo / "logs").mkdir()


def swap():
    """Of the whole computer: bytes written to swap since boot, bytes in swap now, and the pressure level."""
    statistics_text = output(["/usr/bin/vm_stat"])
    page = int(re.search(r"page size of (\d+)", statistics_text)[1])
    written = int(re.search(r"Swapouts:\s+(\d+)", statistics_text)[1]) * page
    used = float(re.search(r"used = ([\d.]+)M", output(["/usr/sbin/sysctl", "-n", "vm.swapusage"]))[1]) * 2**20
    pressure = int(output(["/usr/sbin/sysctl", "-n", "kern.memorystatus_vm_pressure_level"]))
    return written, used, pressure


def failed_steps(repo):
    failed = []
    for name in STEPS:
        status = repo / "logs" / f"{name}.exit"
        if status.exists() and status.read_text().strip() == "0":
            continue
        failed.append(name)
        log = repo / "logs" / f"{name}.log"
        if log.exists():
            print(f"--- {name}", *log.read_text(errors="replace").splitlines()[-25:], sep="\n", file=sys.stderr)
    return failed


def run_round(command, repo, env):
    reset(repo)
    free_before = HERE.free_memory()
    written_before, used_before, _ = swap()
    peak, used_most, pressure_most = 0, used_before, 1
    started = time.monotonic()
    quiet = subprocess.DEVNULL
    child = subprocess.Popen(command, cwd=repo, env=env, stdin=quiet, stdout=quiet, stderr=quiet)
    while child.poll() is None:
        found = [HERE.usage(pid) for pid in speed.tree(child.pid)]
        peak = max(peak, sum(footprint for footprint, _ in filter(None, found)))
        _, used, pressure = swap()
        used_most, pressure_most = max(used_most, used), max(pressure_most, pressure)
        try:
            child.wait(timeout=0.5)
        except subprocess.TimeoutExpired:
            pass
    return {
        "seconds": time.monotonic() - started,
        "free_before_mb": free_before / 1e6 if free_before is not None else None,
        "peak_memory_mb": peak / 1e6,
        "swap_written_mb": (swap()[0] - written_before) / 1e6,
        "swap_used_before_mb": used_before / 1e6,
        "swap_used_most_mb": used_most / 1e6,
        "pressure_most": pressure_most,
        "exit_code": child.returncode,
        "failed_steps": failed_steps(repo),
    }


def summary(rounds):
    good = [r for r in rounds if r["exit_code"] == 0]
    free = [r["free_before_mb"] for r in rounds if r["free_before_mb"] is not None]
    return {
        "free_before_mb": speed.spread(free) if free else None,
        "seconds": speed.spread([r["seconds"] for r in good]) if good else None,
        "peak_memory_mb": speed.spread([r["peak_memory_mb"] for r in good]) if good else None,
        "rounds_with_swap": sum(r["swap_written_mb"] > 0 for r in rounds),
        "swap_written_mb": sum(r["swap_written_mb"] for r in rounds),
        "failed_rounds": len(rounds) - len(good),
    }


def verdict(found):
    """The limits of docs/architecture.md, section 6."""
    dale, fixed = found["dale"], found[REFERENCE]
    if not dale["seconds"] or not fixed["seconds"]:
        return None, "no time to compare, because the rounds failed"
    ratio = dale["seconds"]["median"] / fixed["seconds"]["median"]
    if dale["rounds_with_swap"] > fixed["rounds_with_swap"] or ratio > 2:
        return ratio, "fail"
    if dale["rounds_with_swap"] == 0 and ratio <= 1.3:
        return ratio, "pass"
    return ratio, "between pass and fail: the owner decides"


def losses(summaries):
    dale = summaries["dale"]
    for name, other in summaries.items():
        for key, title in (("seconds", "Time"), ("peak_memory_mb", "Most memory")):
            if dale[key] and other[key] and dale[key]["median"] > other[key]["median"]:
                yield f"- {title}: {dale[key]['median'] / other[key]['median']:.2f} times that of `{name}`."
        if dale["rounds_with_swap"] > other["rounds_with_swap"]:
            yield f"- It uses swap in more rounds than `{name}`."


def markdown(report):
    def cell(found, unit, digits):
        if not found:
            return "-"
        return f"{found['median']:.{digits}f} {unit} ({found['min']:.{digits}f} to {found['max']:.{digits}f})"

    rows = []
    for name, found in report["summary"].items():
        rows.append(
            [
                name,
                cell(found["seconds"], "s", 1),
                cell(found["peak_memory_mb"], "MB", 0),
                cell(found["free_before_mb"], "MB", 0),
                f"{found['rounds_with_swap']} of {report['rounds']}",
                f"{found['swap_written_mb']:.0f} MB",
                str(found["failed_rounds"]),
            ]
        )
    header = ["Runner", "Time", "Most memory", "Free memory before", "Rounds with swap", "Written to swap", "Failed rounds"]
    ratio, word = verdict(report["summary"])
    text = [
        f"# Heavy work in parallel, {report['date']}",
        "",
        *speed.computer_lines(report["computer"]),
        "",
        f"Steps: {', '.join(STEPS)}. Cold build cache of Go; warm modules, npm packages and disk. "
        f"dale did {report['warmup']} rounds before, to have a history, and the order changes in each round.",
        "",
        speed.table(header, rows),
        "",
        f"Time of dale divided by that of `{REFERENCE}`: {f'{ratio:.2f}' if ratio else '-'}. Result: {word}.",
        "",
        "## Where dale loses",
        "",
        *(list(losses(report["summary"])) or ["- In no measure."]),
        "",
        "Swap is that of the whole computer, so another open program changes the number.",
        "",
        "## Versions",
        "",
        *[f"- {name}: {version}" for name, version in report["versions"].items()],
    ]
    return "\n".join(text) + "\n"


def options():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, default=speed.REPO / "bench" / "results")
    parser.add_argument("--rounds", type=int, default=20)
    parser.add_argument("--warmup", type=int, default=3, help="rounds of dale that are not counted")
    parser.add_argument("--pause", type=int, default=30, help="seconds between rounds")
    return parser.parse_args()


def main():
    args = options()
    if HERE.name != "macos":
        raise SystemExit("parallel.py runs only on macOS, because it reads the swap and the memory pressure of macOS.")
    if os.getloadavg()[0] > 2:
        print(f"warning: the load is {os.getloadavg()[0]:.1f}, so other work is running", file=sys.stderr)
    with speed.workspace() as folder:
        env = environment(folder)
        repo = folder / "repo"
        copy_repository(repo)
        write_tasks(repo)
        dale = speed.build_dale(folder)
        make = str(HERE.find_make())
        commands = runners(dale, make)
        computer = speed.computer()
        node = str(speed.find_node())
        for turn in range(args.warmup):
            print(f"warm-up {turn + 1}/{args.warmup}", file=sys.stderr)
            run_round(commands["dale"], repo, env)
        rounds = {name: [] for name in commands}
        for turn in range(args.rounds):
            for name in speed.rotated(list(commands), turn):
                time.sleep(args.pause)
                found = run_round(commands[name], repo, env)
                print(f"round {turn + 1}/{args.rounds}, {name}: {found['seconds']:.0f} s", file=sys.stderr)
                rounds[name].append(found)
        report = {
            "date": speed.now(),
            "computer": computer,
            "memory_measure": HERE.memory_measure,
            "versions": {
                "dale": speed.dale_version(dale),
                "make": speed.first_line([make, "--version"]),
                "go": speed.first_line(["go", "version"]),
                "node": speed.first_line([node, "--version"]),
            },
            "rounds": args.rounds,
            "warmup": args.warmup,
            "steps": STEPS,
            "summary": {name: summary(found) for name, found in rounds.items()},
            "all_rounds": rounds,
        }
        speed.save(args.out, "parallel", report, markdown(report))


if __name__ == "__main__":
    main()
