#!/usr/bin/env python3
"""The measure "Paralelo": six heavy steps of this repository, with dale and with `make -j4`. macOS only."""

import argparse
import os
import re
import shutil
import statistics
import subprocess
import sys
import time
from datetime import datetime
from pathlib import Path

sys.dont_write_bytecode = True
import speed  # noqa: E402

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
RUNNERS = {"dale": "dale", "fixed": "make -j4"}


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


def output(command):
    return subprocess.run(command, capture_output=True, text=True).stdout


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
    written_before, used_before, _ = swap()
    peak, used_most, pressure_most = 0, used_before, 1
    started = time.monotonic()
    quiet = subprocess.DEVNULL
    child = subprocess.Popen(command, cwd=repo, env=env, stdin=quiet, stdout=quiet, stderr=quiet)
    while child.poll() is None:
        found = [speed.usage(pid) for pid in speed.tree(child.pid)]
        peak = max(peak, sum(footprint for footprint, _ in filter(None, found)))
        _, used, pressure = swap()
        used_most, pressure_most = max(used_most, used), max(pressure_most, pressure)
        try:
            child.wait(timeout=0.5)
        except subprocess.TimeoutExpired:
            pass
    return {
        "seconds": time.monotonic() - started,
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
    return {
        "seconds": speed.spread([r["seconds"] for r in good]) if good else None,
        "peak_memory_mb": speed.spread([r["peak_memory_mb"] for r in good]) if good else None,
        "rounds_with_swap": sum(r["swap_written_mb"] > 0 for r in rounds),
        "swap_written_mb": sum(r["swap_written_mb"] for r in rounds),
        "failed_rounds": len(rounds) - len(good),
    }


def verdict(found):
    """The limits of docs/arquitetura.md, section 6."""
    dale, fixed = found["dale"], found["fixed"]
    if not dale["seconds"] or not fixed["seconds"]:
        return None, "sem tempo para comparar, porque as rodadas falharam"
    ratio = dale["seconds"]["median"] / fixed["seconds"]["median"]
    if dale["rounds_with_swap"] > fixed["rounds_with_swap"] or ratio > 2:
        return ratio, "falha"
    if dale["rounds_with_swap"] == 0 and ratio <= 1.3:
        return ratio, "passa"
    return ratio, "entre passa e falha: o dono decide"


def markdown(report):
    rows = []
    for name, found in report["summary"].items():
        seconds, peak = found["seconds"], found["peak_memory_mb"]
        rows.append(
            [
                RUNNERS[name],
                f"{seconds['median']:.1f} s ({seconds['min']:.1f} a {seconds['max']:.1f})" if seconds else "-",
                f"{peak['median']:.0f} MB ({peak['min']:.0f} a {peak['max']:.0f})" if peak else "-",
                f"{found['rounds_with_swap']} de {report['rounds']}",
                f"{found['swap_written_mb']:.0f} MB",
                str(found["failed_rounds"]),
            ]
        )
    header = ["Quem roda", "Tempo", "Pico de memória", "Rodadas com swap", "Swap gravado", "Rodadas com falha"]
    ratio, word = verdict(report["summary"])
    dale, fixed = report["summary"]["dale"], report["summary"]["fixed"]
    lost = []
    if ratio and ratio > 1:
        lost.append(f"- Tempo: {ratio:.2f} vezes o do `make -j4`.")
    if dale["peak_memory_mb"] and fixed["peak_memory_mb"]:
        if dale["peak_memory_mb"]["median"] > fixed["peak_memory_mb"]["median"]:
            lost.append("- Pico de memória maior que o do `make -j4`.")
    if dale["rounds_with_swap"] > fixed["rounds_with_swap"]:
        lost.append("- Usa swap em mais rodadas.")
    computer = report["computer"]
    text = [
        f"# Paralelo, {report['date']}",
        "",
        f"{computer['chip']}, {computer['cores']} núcleos, {computer['memory_gb']:.0f} GB, {computer['system']}. "
        f"Carga no começo: {computer['load_at_start'][0]:.2f}.",
        "",
        f"Passos: {', '.join(STEPS)}. Cache de build do Go frio; módulos, pacotes npm e disco quentes. "
        f"A dale fez {report['warmup']} rodadas antes, para ter histórico, e a ordem alterna.",
        "",
        speed.table(header, rows),
        "",
        f"Tempo da dale sobre o do limite fixo: {f'{ratio:.2f}' if ratio else '-'}. Resultado: {word}.",
        "",
        "## Onde a dale perde",
        "",
        *(lost or ["- Em nenhuma medida."]),
        "",
        "O swap é o do computador inteiro, e por isso outro programa aberto muda o número.",
        "",
        "## Versões",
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
    if os.getloadavg()[0] > 2:
        print(f"aviso: a carga é {os.getloadavg()[0]:.1f}, e o computador não está quieto", file=sys.stderr)
    with speed.workspace() as folder:
        env = environment(folder)
        repo = folder / "repo"
        copy_repository(repo)
        write_tasks(repo)
        dale = speed.build_dale(folder)
        make = subprocess.run(["/usr/bin/xcrun", "-f", "make"], capture_output=True, text=True).stdout.strip()
        commands = {"dale": [str(dale), "all"], "fixed": [make, "-j4", "all"]}
        computer = speed.computer()
        node = str(speed.find_node())
        for turn in range(args.warmup):
            print(f"aquecimento {turn + 1}/{args.warmup}", file=sys.stderr)
            run_round(commands["dale"], repo, env)
        rounds = {name: [] for name in commands}
        for turn in range(args.rounds):
            for name in speed.rotated(list(commands), turn):
                time.sleep(args.pause)
                found = run_round(commands[name], repo, env)
                print(f"volta {turn + 1}/{args.rounds}, {RUNNERS[name]}: {found['seconds']:.0f} s", file=sys.stderr)
                rounds[name].append(found)
        report = {
            "date": datetime.now().astimezone().isoformat(timespec="seconds"),
            "computer": computer,
            "versions": {
                "dale": speed.first_line([str(dale), "--version"]),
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
