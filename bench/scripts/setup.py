#!/usr/bin/env python3
"""Downloads fixed versions of just, Task, hyperfine and zx into a folder, for small.py. Installs nothing else."""

import argparse
import hashlib
import io
import os
import shlex
import shutil
import subprocess
import sys
import tarfile
import tempfile
import urllib.request
from pathlib import Path

sys.dont_write_bytecode = True
import small  # noqa: E402
from machine import HERE, architecture  # noqa: E402

JUST = "https://github.com/casey/just/releases/download/1.60.0/just-1.60.0-"
TASK = "https://github.com/go-task/task/releases/download/v3.55.0/task_"
HYPERFINE = "https://github.com/sharkdp/hyperfine/releases/download/v2.0.0/hyperfine-v2.0.0-"

# README.md tells where each sha256 comes from.
PROGRAMS = {
    "macos-arm64": {
        "just": (
            JUST + "aarch64-apple-darwin.tar.gz",
            "e106705404a9d8a6309378437503bc32d5e81c60afb194996ea8079f0936debd",
        ),
        "task": (
            TASK + "darwin_arm64.tar.gz",
            "d6629cdfda5a490e4290e8cba9641c12fe50c7a821689462fc76a1b83ade4c82",
        ),
        "hyperfine": (
            HYPERFINE + "aarch64-apple-darwin.tar.gz",
            "590b839cfea386b384ce0b42d16daf2910277cf30950656194bb3a5f20dea81e",
        ),
    },
    "macos-amd64": {
        "just": (
            JUST + "x86_64-apple-darwin.tar.gz",
            "b6eb1eac785f2cde6257b5414848e45402151b491ca1fa18db622c7c8554eb77",
        ),
        "task": (
            TASK + "darwin_amd64.tar.gz",
            "c52b69cddb55a495197a70926ec39c115fbeda60c018fafa50f14f931bab7088",
        ),
        "hyperfine": (
            HYPERFINE + "x86_64-apple-darwin.tar.gz",
            "8afe204926afefa406ad320cef0672b739e5f676c623fbd6d43d779bacd684e3",
        ),
    },
    "linux-arm64": {
        "just": (
            JUST + "aarch64-unknown-linux-musl.tar.gz",
            "0f87f3faa0b6de4316e75e599543d9011476299702015191ad085870466125ca",
        ),
        "task": (
            TASK + "linux_arm64.tar.gz",
            "6dadcfe592c04b1ac4cbb3175cf4388a61e01359ce699164a2ddf441a50d36db",
        ),
        "hyperfine": (
            HYPERFINE + "aarch64-unknown-linux-musl.tar.gz",
            "f0591c2cb8f66f2d2624d23979cf96dc99a67cb935f9925c82b9a4e3ffe5b2e1",
        ),
    },
    "linux-amd64": {
        "just": (
            JUST + "x86_64-unknown-linux-musl.tar.gz",
            "c8f0c3c43a4ad4061857a491dce23427f2828f24cff2ebb6dd8d8024ba79a131",
        ),
        "task": (
            TASK + "linux_amd64.tar.gz",
            "82ed42072d958476ee5da1619366bcc6bff06cc567eb1403e83be3b03a21dd03",
        ),
        "hyperfine": (
            HYPERFINE + "x86_64-unknown-linux-musl.tar.gz",
            "38e59087bd65520930a13cf513d8a493b7043741e8ad62349a8a9929eb61bc5c",
        ),
    },
}
ZX = (
    "https://registry.npmjs.org/zx/-/zx-8.8.5.tgz",
    "20df3c1b6160372f02bd26176898c9b791690af4599573c99a04b2624a6aaab9",
)
LARGEST = 100_000_000


def download(url, sha256):
    """The content of the file, given back only when its sha256 is the expected one."""
    print(f"download: {url}", file=sys.stderr)
    try:
        with urllib.request.urlopen(url, timeout=60) as answer:
            content = answer.read(LARGEST)
    except OSError as error:
        raise SystemExit(f"The download of {url} failed: {error}")
    found = hashlib.sha256(content).hexdigest()
    if found != sha256:
        raise SystemExit(f"Wrong sha256, so the file was not used: {url}\n  expected {sha256}\n  found    {found}")
    return content


def place_program(name, archive, folder):
    """Writes only the program, in a path that we choose, so that no path of the archive reaches the disk."""
    with tarfile.open(fileobj=io.BytesIO(archive), mode="r:gz") as opened:
        matches = [member for member in opened if member.isfile() and os.path.basename(member.name) == name]
        if len(matches) != 1:
            raise SystemExit(f"The archive of {name} has {len(matches)} files with this name, and not 1.")
        content = opened.extractfile(matches[0]).read()
    target = folder / name / name
    target.parent.mkdir()
    target.write_bytes(content)
    target.chmod(0o755)


def find_npm(node):
    beside = node.parent / "npm" if node else None
    return str(beside) if beside and beside.exists() else shutil.which("npm")


def install_zx(folder):
    node = small.find_node()
    npm = find_npm(node)
    if not node or not npm:
        print("zx: left out, because Node or npm was not found", file=sys.stderr)
        return
    package = folder / "zx" / "zx.tgz"
    package.parent.mkdir()
    package.write_bytes(download(*ZX))
    # Offline, because the verified file is all that npm needs: zx has no dependency.
    options = ["--ignore-scripts", "--offline", "--no-audit", "--no-fund", "--no-update-notifier"]
    options += ["--userconfig", os.devnull, "--cache", str(folder / "npm-cache"), "--prefix", str(package.parent)]
    path = f"{node.parent}{os.pathsep}{os.environ['PATH']}"
    done = subprocess.run([npm, "install", *options, str(package)], env={**os.environ, "PATH": path}, stdout=sys.stderr)
    if done.returncode != 0:
        raise SystemExit("npm did not install zx.")


def empty_folder(wanted):
    if not wanted:
        return Path(tempfile.mkdtemp(prefix="dale-bench-tools-")).resolve()
    folder = wanted.resolve()
    folder.mkdir(parents=True, exist_ok=True)
    if any(folder.iterdir()):
        raise SystemExit(f"{folder} is not empty. Give a new folder.")
    return folder


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path, nargs="?", help="a new or empty folder; without it, a temporary one")
    args = parser.parse_args()
    system = f"{HERE.name}-{architecture()}"
    if system not in PROGRAMS:
        raise SystemExit(f"There are no files for {system}, only for {', '.join(PROGRAMS)}.")
    folder = empty_folder(args.folder)
    for name, (url, sha256) in PROGRAMS[system].items():
        place_program(name, download(url, sha256), folder)
    install_zx(folder)
    print(f"export BENCH_TOOLS={shlex.quote(str(folder))}")


if __name__ == "__main__":
    main()
