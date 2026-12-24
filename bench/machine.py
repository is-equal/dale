"""What differs between macOS and Linux: the processes, their memory and CPU, the programs and the machine data."""

import ctypes
import os
import platform
import re
import shutil
import subprocess
from pathlib import Path

UNKNOWN_CHIP = "unknown processor"


def output(command):
    done = subprocess.run(command, capture_output=True, text=True)
    return (done.stdout or done.stderr).strip()


def answer(command):
    """What the command prints, or an empty text if this computer does not have the command or the value."""
    try:
        return subprocess.run(command, capture_output=True, text=True).stdout.strip()
    except OSError:
        return ""


def read(path):
    """The text of the file, or an empty text if this computer does not have it or does not let us read it."""
    try:
        return Path(path).read_text(errors="replace").strip()
    except OSError:
        return ""


def existing(path):
    return Path(path).resolve() if path and os.path.exists(path) else None


def architecture():
    return {"aarch64": "arm64", "x86_64": "amd64"}.get(platform.machine(), platform.machine())


class Timebase(ctypes.Structure):
    _fields_ = [("numer", ctypes.c_uint32), ("denom", ctypes.c_uint32)]


class Mac:
    name = "macos"
    memory_measure = "phys_footprint of proc_pid_rusage"
    cache_folder = "Library/Caches"
    language = "en_US.UTF-8"
    build_settings = {}

    def processes(self):
        rows = [line.split(None, 2) for line in output(["/bin/ps", "-axo", "pid=,ppid=,comm="]).splitlines()]
        return {int(pid): (int(parent), os.path.basename(name)) for pid, parent, name in rows}

    def usage(self, pid):
        lib = ctypes.CDLL("/usr/lib/libSystem.B.dylib")
        info = (ctypes.c_uint64 * 64)()
        if lib.proc_pid_rusage(pid, 2, info) != 0:
            return None
        base = Timebase()
        lib.mach_timebase_info(ctypes.byref(base))
        # The first two fields of rusage_info_v2 are a 16-byte UUID. Times are in mach units.
        cpu = (info[2] + info[3]) * base.numer / base.denom / 1e9
        return info[9], cpu

    def find_make(self):
        # /usr/bin/make is only a shim of Xcode that looks for the real program.
        return existing(output(["/usr/bin/xcrun", "-f", "make"]))

    def find_bash(self):
        return existing("/bin/bash")

    def sysctl(self, *names):
        return answer(["/usr/sbin/sysctl", "-n", *names])

    def free_memory(self):
        """In bytes, as internal/engine/schedule/machine_darwin.go counts it."""
        kinds = ["vm.page_free_count", "vm.page_pageable_external_count", "vm.page_purgeable_count"]
        found = [int(line) for line in self.sysctl("hw.memsize", "vm.pagesize", *kinds).splitlines()]
        if len(found) != 5:
            return None
        total, page, *pages = found
        return min(sum(pages) * page, total)

    def core_kinds(self):
        levels = range(int(self.sysctl("hw.nperflevels") or 0))
        kinds = {self.sysctl(f"hw.perflevel{n}.name"): self.sysctl(f"hw.perflevel{n}.physicalcpu") for n in levels}
        if len(kinds) < 2 or not all(kinds.values()):
            return None
        return {name: int(count) for name, count in kinds.items()}

    def power(self):
        found = re.search(r"drawing from '(AC|Battery) Power'", answer(["/usr/bin/pmset", "-g", "batt"]))
        return {"AC": "plugged in", "Battery": "battery"}[found[1]] if found else None

    def computer(self):
        return {
            "model": self.sysctl("hw.model"),
            "chip": self.sysctl("machdep.cpu.brand_string") or UNKNOWN_CHIP,
            "cores": os.cpu_count(),
            "core_kinds": self.core_kinds(),
            "memory_gb": int(self.sysctl("hw.memsize")) / 2**30,
            "system": f"macOS {platform.mac_ver()[0]} {platform.machine()}",
            "power": self.power(),
        }


class Linux:
    name = "linux"
    memory_measure = "Pss_Anon + Pss_Shmem + SwapPss of smaps_rollup"
    cache_folder = ".cache"
    language = "C.UTF-8"
    # With a C compiler, Go links dale to the C library. Without this, two computers measure two programs.
    build_settings = {"CGO_ENABLED": "0"}

    def stat(self, pid):
        """The name of the process, and the fields of /proc/PID/stat that come after it."""
        try:
            text = Path(f"/proc/{pid}/stat").read_text(errors="replace")
        except (FileNotFoundError, ProcessLookupError):
            return None
        # The name can hold spaces and parentheses.
        before, after = text.rsplit(")", 1)
        return before.split("(", 1)[1], after.split()

    def processes(self):
        found = {int(pid): self.stat(pid) for pid in os.listdir("/proc") if pid.isdigit()}
        return {pid: (int(stat[1][1]), stat[0]) for pid, stat in found.items() if stat}

    def usage(self, pid):
        stat = self.stat(pid)
        try:
            rollup = Path(f"/proc/{pid}/smaps_rollup").read_text()
        except (FileNotFoundError, ProcessLookupError):
            rollup = ""
        if not stat or not rollup:
            return None
        kilobytes = {name: int(size) for name, size in re.findall(r"^(\w+):\s+(\d+) kB", rollup, re.M)}
        memory = sum(kilobytes[name] for name in ("Pss_Anon", "Pss_Shmem", "SwapPss")) * 1024
        cpu = (int(stat[1][11]) + int(stat[1][12])) / os.sysconf("SC_CLK_TCK")
        return memory, cpu

    def find_make(self):
        return existing(shutil.which("make"))

    def find_bash(self):
        return existing(shutil.which("bash"))

    def chip(self):
        # /proc/cpuinfo has no name for most ARM processors. lscpu knows some of them by their number.
        listing = output(["env", "LC_ALL=C", "lscpu"]) if shutil.which("lscpu") else ""
        for text in (listing, read("/proc/cpuinfo")):
            found = re.search(r"^model name\s*:\s*(\w.*)$", text, re.M | re.I)
            if found:
                return found[1].strip()
        return UNKNOWN_CHIP

    def free_memory(self):
        """In bytes, as internal/engine/schedule/procfs.go counts it."""
        available = re.search(r"^MemAvailable:\s+(\d+)", read("/proc/meminfo"), re.M)
        if not available:
            return None
        free = int(available[1]) * 1024
        group = re.search(r"^0::(/.*)$", read("/proc/self/cgroup"), re.M)
        folder = Path("/sys/fs/cgroup" + (group[1] if group else "/"))
        for place in [folder, *folder.parents][: len(folder.parts) - 3]:
            limit, used = read(place / "memory.max"), read(place / "memory.current")
            if limit.isdigit() and used.isdigit():
                unused_files = re.search(r"^inactive_file (\d+)", read(place / "memory.stat"), re.M)
                free = min(free, max(0, int(limit) - int(used) + int(unused_files[1] if unused_files else 0)))
        return free

    def power(self):
        supplies = Path("/sys/class/power_supply").glob("*")
        mains = [read(supply / "online") for supply in supplies if read(supply / "type") == "Mains"]
        if not mains:
            return None
        return "plugged in" if "1" in mains else "battery"

    def computer(self):
        system = re.search(r'^PRETTY_NAME="?([^"\n]*)', read("/etc/os-release"), re.M)
        # Only the number of the kernel, because the rest is a free text of the person who built it.
        kernel = re.match(r"[\d.]*", platform.release())[0]
        return {
            "model": read("/sys/class/dmi/id/product_name"),
            "chip": self.chip(),
            "cores": os.cpu_count(),
            "memory_gb": os.sysconf("SC_PHYS_PAGES") * os.sysconf("SC_PAGE_SIZE") / 2**30,
            "system": f"{system[1] if system else 'Linux'}, kernel {kernel}, {platform.machine()}",
            "power": self.power(),
        }


KNOWN = {"Darwin": Mac, "Linux": Linux}
if platform.system() not in KNOWN:
    raise SystemExit("The scripts of bench/ run only on macOS and Linux.")
HERE = KNOWN[platform.system()]()
