#!/usr/bin/env python3
"""Puts the results of small.py and heavy.py in one file for each version of dale, and the other tools in tools.json.

Usage: publish.py RESULT.json... [--out DIR]. The website reads only these files and measures.json.
"""

import argparse
import json
import re
from pathlib import Path

BENCH = Path(__file__).resolve().parents[1]
MEASURES = json.loads((BENCH / "measures.json").read_text())


def small_values(result, name):
    values = {key: found[name] for key, found in result["time_ms"].items() if name in found}
    weight = result["weight"][name]
    return {**values, "memory": weight["memory_mb"], "cpu": weight["cpu_percent_of_core"], "size": {"median": result["size_mb"][name]}}


def heavy_values(result, name):
    found = result["summary"][name]
    return {
        "heavy_time": found["seconds"],
        "heavy_memory": found["peak_memory_mb"],
        "heavy_swap": {"median": found["rounds_with_swap"], "runs": result["rounds"]},
    }


def problems(result):
    """Why the numbers of a result must not be on the website."""
    if result.get("quick"):
        yield "it is a quick run, whose numbers have no value"
    if result.get("missing"):
        yield f"it has no {', '.join(result['missing'])}"
    for name, version in result["versions"].items():
        if "vcs.modified=true" in version:
            yield f"{name} was built with changes that are not in a commit"
    for name, found in result.get("summary", {}).items():
        if found["failed_rounds"]:
            yield f"{found['failed_rounds']} rounds of {name} failed"


def run_of(result):
    """How and where the run was, without the numbers."""
    kept = ["date", "computer", "memory_measure", "rounds", "warmup", "steps", "work_sha256"]
    return {key: result[key] for key in kept if key in result}


def publish(results):
    files = {}
    for result in results:
        kind, names, read = ("heavy", result["summary"], heavy_values) if "summary" in result else ("small", result["size_mb"], small_values)
        for name in names:
            version = re.fullmatch(r"dale (\S+)", name)
            file = files.setdefault(version[1] if version else "tools", {"runs": {}, "tools": {}})
            file["runs"][kind] = run_of(result)
            tool = file["tools"].setdefault("dale" if version else name, {"version": result["versions"][name.split(" -j")[0]], "values": {}})
            tool["values"].update(read(result, name))
            if kind == "heavy":
                file["runs"][kind]["go"] = result["versions"]["go"]
                tool["heavy_rounds"] = result["all_rounds"][name]
    known = {measure["id"] for measure in MEASURES}
    for name, file in files.items():
        for tool, found in file["tools"].items():
            if unknown := found["values"].keys() - known:
                raise SystemExit(f"{name}, {tool}: measures.json does not have {sorted(unknown)}")
    return files


def differences(files, folder):
    """The published files that measured another work, or used another Go or another computer."""
    published = {path.stem: json.loads(path.read_text()) for path in folder.glob("*.json")}
    all_files = {**published, **files}
    for kind in ["small", "heavy"]:
        runs = {name: file["runs"][kind] for name, file in all_files.items() if kind in file["runs"]}
        # A new folder of work/ has no sha256 in the files of the older versions, and it is no difference.
        for folder in sorted({folder for run in runs.values() for folder in run["work_sha256"]}):
            if len({run["work_sha256"][folder] for run in runs.values() if folder in run["work_sha256"]}) > 1:
                yield f"work/{folder}/ changed between the runs of {', '.join(runs)}"
        if len({run.get("go") for run in runs.values()}) > 1:
            yield f"the {kind} runs used another Go: " + ", ".join(f"{name} {run.get('go')}" for name, run in runs.items())
        if len({run["computer"].get("model") for run in runs.values()}) > 1:
            yield f"the {kind} runs are of different computers"


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("results", nargs="+", type=Path)
    parser.add_argument("--out", type=Path, default=BENCH / "results")
    args = parser.parse_args()
    results = [json.loads(path.read_text()) for path in args.results]
    if wrong := [f"{path}: {problem}" for path, result in zip(args.results, results) for problem in problems(result)]:
        raise SystemExit("\n".join(wrong))
    args.out.mkdir(parents=True, exist_ok=True)
    files = publish(results)
    if wrong := list(differences(files, args.out)):
        raise SystemExit("\n".join([*wrong, "Measure all of them again, because the page compares them."]))
    for name, file in files.items():
        target = args.out / f"{name}.json"
        target.write_text(json.dumps(file, indent=2, ensure_ascii=False) + "\n")
        print(target)


if __name__ == "__main__":
    main()
