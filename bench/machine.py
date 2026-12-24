"""What differs between macOS and Linux: the processes, their memory and CPU, the programs and the machine data."""

import ctypes
import os
import platform
import re
import shutil
import subprocess
from pathlib import Path


def output(command):
    done = subprocess.run(command, capture_output=True, text=True)
    return (done.stdout or done.stderr).strip()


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

    def computer(self):
        def sysctl(name):
            return output(["/usr/sbin/sysctl", "-n", name])

        return {
            "chip": sysctl("machdep.cpu.brand_string"),
            "cores": int(sysctl("hw.ncpu")),
            "memory_gb": int(sysctl("hw.memsize")) / 2**30,
            "system": f"macOS {platform.mac_ver()[0]} {platform.machine()}",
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
        for text in (listing, Path("/proc/cpuinfo").read_text()):
            found = re.search(r"^model name\s*:\s*(\w.*)$", text, re.M | re.I)
            if found:
                return found[1].strip()
        return "unknown processor"

    def computer(self):
        release = Path("/etc/os-release").read_text()
        system = re.search(r'^PRETTY_NAME="?([^"\n]*)', release, re.M)
        # Only the number of the kernel, because the rest is a free text of the person who built it.
        kernel = re.match(r"[\d.]*", platform.release())[0]
        return {
            "chip": self.chip(),
            "cores": os.cpu_count(),
            "memory_gb": os.sysconf("SC_PHYS_PAGES") * os.sysconf("SC_PAGE_SIZE") / 2**30,
            "system": f"{system[1] if system else 'Linux'}, kernel {kernel}, {platform.machine()}",
        }


KNOWN = {"Darwin": Mac, "Linux": Linux}
if platform.system() not in KNOWN:
    raise SystemExit("The scripts of bench/ run only on macOS and Linux.")
HERE = KNOWN[platform.system()]()
