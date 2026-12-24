#!/usr/bin/env python3
"""Speed, weight and size of dale against make, just, Task, Bash and zx, on macOS and Linux."""

import argparse
import json
import os
import shlex
import shutil
import signal
import statistics
import subprocess
import sys
import tempfile
import time
from contextlib import contextmanager
from datetime import datetime, timezone
from pathlib import Path

sys.dont_write_bytecode = True
from machine import HERE, output  # noqa: E402

REPO = Path(__file__).resolve().parent.parent
TOOLS = ["dale", "make", "just", "task", "bash", "zx"]
TITLES = {
    "start": "Start (--help)",
    "empty": "Empty task",
    "list100": "List 100 tasks",
    "run100": "Run 1 of 100 tasks",
    "parallel": "8 x sleep 1 in parallel",
    "parallel_new": "8 x sleep 1, dale without history",
    "lines": "100,000 lines of output",
}
EIGHT = [f"p{i}" for i in range(1, 9)]
HUNDRED = [f"t{i}" for i in range(1, 101)]


def tree(root):
    table = HERE.processes()
    found = [root] if root in table else []
    for parent in found:
        found += [pid for pid, (above, _) in table.items() if above == parent]
    return {pid: table[pid][1] for pid in found}


def kill_children():
    for signal_number in (signal.SIGTERM, signal.SIGKILL):
        children = [pid for pid in tree(os.getpid()) if pid != os.getpid()]
        for pid in children:
            try:
                os.kill(pid, signal_number)
            except ProcessLookupError:
                pass
        time.sleep(0.5)


def interrupt(*_):
    raise KeyboardInterrupt


@contextmanager
def workspace():
    """A temporary folder that is removed also after Ctrl-C, with the programs started here."""
    signal.signal(signal.SIGTERM, interrupt)
    signal.signal(signal.SIGHUP, interrupt)
    # Under /tmp, because a test of dale counts on a temporary folder that is not deep.
    folder = Path(tempfile.mkdtemp(prefix="dale-bench-", dir="/tmp")).resolve()
    try:
        yield folder
    finally:
        signal.signal(signal.SIGINT, signal.SIG_IGN)
        kill_children()
        shutil.rmtree(folder, ignore_errors=True)


def find_node():
    version = (REPO / "website" / ".nvmrc").read_text().strip()
    nvm = Path.home() / ".nvm" / "versions" / "node" / f"v{version}" / "bin" / "node"
    node = os.environ.get("BENCH_NODE") or shutil.which("node") or str(nvm)
    return Path(node).resolve() if os.path.exists(node) else None


def find_tool(name):
    folder = os.environ.get("BENCH_TOOLS")
    if folder:
        for found in sorted(Path(folder).glob(f"**/{name}")):
            if found.is_file() and os.access(found, os.X_OK) and "completion" not in found.parts:
                return found.resolve()
    found = shutil.which(name)
    return Path(found).resolve() if found else None


def find_zx():
    folder = os.environ.get("BENCH_TOOLS")
    found = sorted(Path(folder).glob("**/node_modules/zx/build/cli.js")) if folder else []
    return found[0].resolve() if found else None


def build_dale(folder):
    binary = folder / "dale"
    flags = ["-trimpath", "-buildvcs=true", "-ldflags", "-s -w"]
    env = {**os.environ, **HERE.build_settings}
    subprocess.run(["go", "build", *flags, "-o", str(binary), "./cmd/dale"], cwd=REPO, env=env, check=True)
    return binary


def find_commands(folder):
    node, zx = find_node(), find_zx()
    paths = {
        "dale": build_dale(folder),
        "make": HERE.find_make(),
        "just": find_tool("just"),
        "task": find_tool("task"),
        "bash": HERE.find_bash(),
        "zx": zx if node else None,
    }
    commands = {name: [str(path)] for name, path in paths.items() if path}
    if "bash" in commands:
        commands["bash"] += ["tasks.sh"]
    if "zx" in commands:
        commands["zx"] = [str(node), str(zx), "tasks.mjs"]
    return commands


def environment(folder):
    node = find_node()
    home, temporary = folder / "home", folder / "tmp"
    home.mkdir()
    temporary.mkdir()
    path = ":".join(([str(node.parent)] if node else []) + ["/usr/bin", "/bin"])
    return {"HOME": str(home), "TMPDIR": str(temporary), "PATH": path, "LANG": HERE.language}


def system_program(name):
    found = shutil.which(name, path="/usr/bin:/bin")
    if not found:
        raise SystemExit(f"{name} was not found in /usr/bin or /bin.")
    return found


def write_small_project(folder, hold):
    sleep = system_program("sleep")
    bodies = {"empty": system_program("true"), "lines": system_program("seq") + " 1 100000", "hold": f"{sleep} {hold}"}
    bodies.update({name: f"{sleep} 1" for name in EIGHT})
    write_project(folder, bodies, parallel=EIGHT)


def write_hundred_project(folder):
    write_project(folder, {name: system_program("true") for name in HUNDRED}, parallel=[])


def write_project(folder, bodies, parallel):
    """The same tasks, each in the usual form of its tool."""
    dale, make, just, task, bash, zx = [], [], [], ["version: '3'", "silent: true", "tasks:"], [], ["const tasks = {"]
    for name, command in bodies.items():
        dale += [f"task {name} {{", f'  help "Runs {name}"', f"  run {command}", "}", ""]
        make += [f"# Runs {name}", f".PHONY: {name}", f"{name}:", f"\t@{command}", ""]
        just += [f"# Runs {name}", f"{name}:", f"    @{command}", ""]
        task += [f"  {name}:", f"    desc: Runs {name}", "    cmds:", f"      - {command}"]
        bash += [f"{name}() {{ {command}; }}"]
        shown = ".pipe(process.stdout)" if name == "lines" else ""
        zx += [f"  '{name}': () => $`{command}`{shown},"]
    if parallel:
        names = " ".join(parallel)
        dale += ["task all {", "  needs parallel {", *[f"    {name}" for name in parallel], "  }", "}"]
        make += [".PHONY: all", f"all: {names}"]
        just += ["[parallel]", f"all: {names}"]
        task += ["  all:", f"    deps: [{', '.join(parallel)}]"]
        bash += [
            "all() {",
            "  local pids=() pid",
            f'  for name in {names}; do "$name" & pids+=($!); done',
            '  for pid in "${pids[@]}"; do wait "$pid"; done',
            "}",
        ]
        zx += [f"  all: () => Promise.all([{', '.join(repr(n) for n in parallel)}].map((n) => tasks[n]())),"]
    bash += ["list() { compgen -A function; }", '"$1"']
    zx += ["  list: () => console.log(Object.keys(tasks).join('\\n')),", "}", "await tasks[process.argv.at(-1)]()"]
    folder.mkdir()
    files = {"tasks.dale": dale, "Makefile": make, "justfile": just, "Taskfile.yml": task, "tasks.sh": bash, "tasks.mjs": zx}
    for file, lines in files.items():
        (folder / file).write_text("\n".join(lines) + "\n")


def scenarios(commands, small, hundred, cache):
    """Each one: key, folder, the arguments of each tool, and the options of hyperfine."""

    def same(word, tools=TOOLS):
        return {tool: [word] for tool in tools}

    listing = {"dale": ["--help"], "just": ["--list"], "task": ["--list"], "bash": ["list"], "zx": ["list"]}
    all_tasks = {**same("all"), "make": ["-j8", "all"]}
    forget = f"{system_program('rm')} -rf {shlex.quote(str(cache))}"
    slow = {"runs": 5}
    return [
        ("start", small, same("--help", ["dale", "make", "just", "task"]), {}),
        ("empty", small, same("empty"), {}),
        ("list100", hundred, listing, {}),
        ("run100", hundred, same("t50"), {}),
        ("parallel", small, all_tasks, slow),
        ("parallel_new", small, {"dale": ["all"]}, {**slow, "prepare": forget, "warmup": 0}),
        ("lines", small, same("lines"), {"output": "pipe"}),
    ]


def spread(values):
    ordered = sorted(values)
    quarter = (len(ordered) - 1) / 4
    return {
        "median": statistics.median(ordered),
        "min": ordered[0],
        "p25": ordered[round(quarter)],
        "p75": ordered[round(3 * quarter)],
        "max": ordered[-1],
        "runs": len(ordered),
    }


def rotated(items, turn):
    cut = turn % len(items)
    return items[cut:] + items[:cut]


def time_scenario(hyperfine, commands, scenario, args, env, export):
    key, folder, arguments, options = scenario
    tools = [tool for tool in commands if tool in arguments]
    samples = {tool: [] for tool in tools}
    runs = args.runs or options.get("runs", 10)
    for turn in range(args.rounds):
        order = rotated(tools, turn)
        call = [str(hyperfine), "-N", "--runs", str(runs), "--warmup", str(options.get("warmup", args.warmup))]
        call += ["--style", "none", "--export-json", str(export), "--output", options.get("output", "null")]
        if "prepare" in options:
            call += ["--prepare", options["prepare"]]
        call += [shlex.join(commands[tool] + arguments[tool]) for tool in order]
        print(f"{key}: round {turn + 1}/{args.rounds}", file=sys.stderr)
        if subprocess.Popen(call, cwd=folder, env=env).wait() != 0:
            raise SystemExit(f"{key}: hyperfine failed")
        for tool, result in zip(order, json.loads(export.read_text())["results"]):
            samples[tool] += [run["time_wall_clock"]["value"] * 1000 for run in result["measurements"]]
    return {tool: spread(values) for tool, values in samples.items()}


def weigh_once(command, folder, env, hold):
    """Memory and CPU of the whole tree of the tool while the sleep runs, without the sleep."""
    quiet = subprocess.DEVNULL
    started = time.monotonic()
    child = subprocess.Popen(command, cwd=folder, env=env, stdin=quiet, stdout=quiet, stderr=quiet)
    memory, cpu, names = [], {}, set()
    while time.monotonic() - started < hold - min(2, hold / 4) and child.poll() is None:
        time.sleep(0.5)
        if time.monotonic() - started < min(2, hold / 4):
            continue
        members = tree(child.pid)
        if "sleep" not in members.values():
            continue
        total = 0
        for pid, name in members.items():
            found = None if name == "sleep" else HERE.usage(pid)
            if found:
                total += found[0]
                names.add(name)
                now = (found[1], time.monotonic())
                cpu[pid] = (cpu.get(pid, (now, now))[0], now)
        memory.append(total)
    if child.wait() != 0 or not memory:
        raise SystemExit(f"weight: {command} failed or was not measured")
    used = sum(last[0] - first[0] for first, last in cpu.values())
    window = max(last[1] - first[1] for first, last in cpu.values())
    return statistics.median(memory), max(memory), 100 * used / window if window else 0, names


def weigh(commands, folder, env, args):
    samples = {tool: [] for tool in commands}
    for turn in range(args.weight_rounds):
        for tool in rotated(list(commands), turn):
            print(f"weight: {tool}, round {turn + 1}/{args.weight_rounds}", file=sys.stderr)
            samples[tool].append(weigh_once(commands[tool] + ["hold"], folder, env, args.hold))
    return {
        tool: {
            "memory_mb": spread([s[0] / 1e6 for s in found]),
            "peak_mb": max(s[1] for s in found) / 1e6,
            "cpu_percent_of_core": spread([s[2] for s in found]),
            "processes": sorted(set().union(*[s[3] for s in found])),
        }
        for tool, found in samples.items()
    }


def folder_size(path):
    return sum(f.stat().st_size for f in path.rglob("*") if f.is_file() and not f.is_symlink())


def sizes(commands):
    result = {}
    for tool, command in commands.items():
        size = os.path.getsize(command[0])
        if tool == "zx":
            size += folder_size(Path(command[1]).parent.parent)
        result[tool] = size / 1e6
    return result


def first_line(command):
    return output(command).splitlines()[0]


def computer():
    free = HERE.free_memory()
    found = {
        **HERE.computer(),
        "free_memory_gb_at_start": free / 2**30 if free is not None else None,
        "load_at_start": os.getloadavg(),
    }
    return {name: value for name, value in found.items() if value not in (None, "")}


def computer_lines(found):
    kinds = ", ".join(f"{count} {name}" for name, count in found.get("core_kinds", {}).items())
    free = found.get("free_memory_gb_at_start")
    lines = [
        f"- Model: {found['model']}" if "model" in found else None,
        f"- Processor: {found['chip']}, {found['cores']} cores" + (f" ({kinds})" if kinds else ""),
        f"- Memory: {found['memory_gb']:.0f} GB" + (f", {free:.1f} GB free at the start" if free is not None else ""),
        f"- System: {found['system']}",
        f"- Power: {found['power']}" if "power" in found else None,
        f"- Load at the start: {found['load_at_start'][0]:.2f}",
    ]
    return [line for line in lines if line]


def now():
    # In UTC, because the time zone tells where the person is.
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def dale_version(binary):
    """With the Go that built it, which can differ from the Go in PATH, and the commit."""
    build = output(["go", "version", "-m", str(binary)]).splitlines()
    stamps = [line.split()[-1] for line in build if "vcs.revision=" in line or "vcs.modified=" in line]
    return ", ".join([first_line([str(binary), "--version"]), "built with " + build[0].split(": ")[-1], *stamps])


def versions(commands, hyperfine):
    found = {tool: first_line(command[:1] + ["--version"]) for tool, command in commands.items() if tool != "zx"}
    found["dale"] = dale_version(commands["dale"][0])
    if "zx" in commands:
        package = json.loads((Path(commands["zx"][1]).parent.parent / "package.json").read_text())
        found["zx"] = f"zx {package['version']}, node {first_line([commands['zx'][0], '--version'])}"
    if hyperfine:
        found["hyperfine"] = first_line([str(hyperfine), "--version"])
    return found


def table(header, rows):
    lines = [header, ["---"] * len(header), *rows]
    return "\n".join("| " + " | ".join(line) + " |" for line in lines)


def losses(report):
    measures = [(TITLES[k], {t: v["median"] for t, v in r.items()}) for k, r in report["time_ms"].items()]
    weight = report["weight"]
    measures.append(("Memory", {t: v["memory_mb"]["median"] for t, v in weight.items()}))
    measures.append(("CPU during the sleep", {t: v["cpu_percent_of_core"]["median"] for t, v in weight.items()}))
    measures.append(("Installed size", report["size_mb"]))
    for title, values in measures:
        mine = values.get("dale")
        better = [(t, v) for t, v in values.items() if mine is not None and v < mine]
        if better:
            yield f"- {title}: " + ", ".join(
                f"{t} ({mine / v:.1f} times less)" if v else f"{t} (zero)" for t, v in sorted(better, key=lambda x: x[1])
            )


def markdown(report):
    tools = [tool for tool in TOOLS if tool in report["size_mb"]]
    header = ["Measure", *tools]

    def cell(values, tool, form):
        return form(values[tool]) if tool in values else "none"

    def with_spread(unit, digits):
        return lambda v: f"{v['median']:.{digits}f} {unit} ({v['min']:.{digits}f} to {v['max']:.{digits}f})"

    rows = [
        [TITLES[key], *[cell(found, t, with_spread("ms", 1)) for t in tools]] for key, found in report["time_ms"].items()
    ]
    rows = [[c if not (r[0] == TITLES["parallel_new"] and c == "none") else "-" for c in r] for r in rows]
    weight = report["weight"]
    if weight:
        memory = {t: v["memory_mb"] for t, v in weight.items()}
        cpu = {t: v["cpu_percent_of_core"] for t, v in weight.items()}
        rows.append(["Memory during the sleep", *[cell(memory, t, with_spread("MB", 1)) for t in tools]])
        rows.append(["CPU during the sleep, % of one core", *[cell(cpu, t, with_spread("%", 2)) for t in tools]])
    rows.append(["Installed size", *[f"{report['size_mb'][t]:.1f} MB" for t in tools]])
    text = [
        f"# Speed and weight, {report['date']}",
        "",
        *(["**Quick run: it only proves that the script works. Do not use the numbers.**", ""] if report["quick"] else []),
        *computer_lines(report["computer"]),
        "",
        "Median (minimum to maximum). Warm cache: each measure of time has warm-up runs, "
        "and the order of the tools changes in each round.",
        f"Memory is {report['memory_measure']}. Do not compare it with the memory of another system.",
        "",
        table(header, rows),
        "",
        "## Where dale loses",
        "",
        *(list(losses(report)) or ["- In no measure."]),
        "",
        "## Versions",
        "",
        *[f"- {name}: {version}" for name, version in report["versions"].items()],
    ]
    if report["missing"]:
        text += ["", "Left out, because they were not found: " + ", ".join(report["missing"]) + "."]
    return "\n".join(text) + "\n"


def save(out, name, report, text):
    out.mkdir(parents=True, exist_ok=True)
    stem = f"{name}-{datetime.now(timezone.utc):%Y%m%d-%H%M}"
    (out / f"{stem}.json").write_text(json.dumps(report, indent=2, ensure_ascii=False) + "\n")
    (out / f"{stem}.md").write_text(text)
    print(out / f"{stem}.json")
    print(out / f"{stem}.md")


def options():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, default=REPO / "bench" / "results")
    parser.add_argument("--quick", action="store_true", help="only proves that the script works")
    args = parser.parse_args()
    args.rounds, args.runs, args.warmup, args.hold, args.weight_rounds = 6, None, 3, 20, 3
    if args.quick:
        args.rounds, args.runs, args.warmup, args.hold, args.weight_rounds = 1, 1, 0, 3, 1
    return args


def main():
    args = options()
    with workspace() as folder:
        commands = find_commands(folder)
        env = environment(folder)
        hyperfine = find_tool("hyperfine")
        missing = [tool for tool in TOOLS if tool not in commands] + ([] if hyperfine else ["hyperfine"])
        for name in missing:
            print(f"left out: {name} (not found)", file=sys.stderr)
        small, hundred = folder / "small", folder / "hundred"
        write_small_project(small, args.hold)
        write_hundred_project(hundred)
        report = {
            "date": now(),
            "quick": args.quick,
            "computer": computer(),
            "memory_measure": HERE.memory_measure,
            "versions": versions(commands, hyperfine),
            "missing": missing,
            "time_ms": {},
            "size_mb": sizes(commands),
        }
        cache = Path(env["HOME"]) / HERE.cache_folder / "dale"
        if hyperfine:
            for scenario in scenarios(commands, small, hundred, cache):
                key = scenario[0]
                report["time_ms"][key] = time_scenario(hyperfine, commands, scenario, args, env, folder / "hf.json")
        report["weight"] = weigh(commands, small, env, args)
        save(args.out, "speed", report, markdown(report))


if __name__ == "__main__":
    main()
