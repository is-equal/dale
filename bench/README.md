# How we measure dale

This folder is the source of the numbers of the website: what we measure, the tasks of each tool, the scripts and the results. Run it to check the numbers on your own computer. It uses nothing else of this repository, except dale itself. So a change to the tests, the examples or the website of dale does not change the numbers.

| Path | What it has |
|---|---|
| [`measures.json`](measures.json) | each measure and its unit |
| [`work/small/`](work/small/) | 13 small tasks, written for dale, make, just, Task, Bash and zx |
| [`work/hundred/`](work/hundred/) | 100 tasks, for the same tools |
| [`work/heavy/`](work/heavy/) | six heavy steps on a small web server in Go, for dale and make. The Go code uses only the standard library |
| [`scripts/`](scripts/) | the programs that measure |
| [`results/`](results/) | one file for each version of dale, such as `0.1.2.json`, and `tools.json` for the other tools. The website reads them |

| Script | What it does | System | Time |
|---|---|---|---|
| `setup.py` | downloads the other tools into one folder | macOS, Linux | less than 1 minute |
| `small.py` | measures dale, make, just, Task, Bash and zx in the small tasks | macOS, Linux | about 20 minutes |
| `heavy.py` | runs the six heavy steps with dale, with `make -j4` and with make and one job per core, such as `make -j8` | macOS | 20 rounds |
| `publish.py` | puts the results in `results/` | macOS, Linux | less than 1 second |

**Do not change `work/`**, because then the numbers of before and after come from different work. Each result has a sha256 of its folder, and `publish.py` refuses to join two different ones. If you must change it, measure every version and every tool again.

`machine.py` holds what differs between the systems. The limits that dale must meet are in [architecture.md, section 6](../docs/architecture.md#6-the-measures).

## What we measure

| Measure of `small.py` | What runs |
|---|---|
| Start | `--help` |
| Empty task | a task that runs `true` |
| List 100 tasks | the list of the tasks of a file with 100 tasks |
| Run 1 of 100 tasks | one task of that file |
| 8 x sleep 1 in parallel | eight tasks that wait 1 second |
| The same, dale without history | dale only, as in its first run |
| 100,000 lines of output | a task that runs `seq 1 100000` |
| Memory and CPU | the tool while its task runs `sleep 20` |
| Installed size | the file of the program |

## Prepare

You need:

- A clone of this repository with git, because the result records the commit.
- Go, in the version of `go.mod`, and `python3`, 3.9 or later.
- make and Bash. On macOS, they come with Xcode and the system.
- Node with npm, in the version of `.nvmrc`. The scripts look in `BENCH_NODE`, in `PATH` and in `~/.nvm`. Without Node, zx is left out.

From the root of the repository, run:

```bash
python3 bench/scripts/setup.py
```

It downloads just 1.60.0, Task 3.55.0, hyperfine 2.0.0 and zx 8.8.5 into a temporary folder. To choose the folder, give a new or empty one as the argument. The last line of the output is an `export BENCH_TOOLS=...`. Run that line in the same terminal.

The script installs nothing on your computer. To remove the tools, delete the folder.

### Where each sha256 comes from

`setup.py` has the sha256 of each file, for macOS and Linux, arm64 and amd64. It refuses a file with another sha256.

| Tool | Source of the sha256 |
|---|---|
| just | `SHA256SUMS` of the release |
| Task | `task_checksums.txt` of the release |
| hyperfine | The release has no checksum file. We computed it from the download, and it is equal to the digest that GitHub shows for the file. |
| zx | We computed it from the download. The sha512 of the same file is equal to the `integrity` of the npm registry. |

Of each archive, the script writes only the program. npm installs zx from the verified file, offline, with `--ignore-scripts` and its own cache.

## Run

1. Plug in the computer, and close the other programs, because they change the numbers.
2. Prove that the script works. It takes less than 1 minute, and its numbers have no value:

   ```bash
   python3 bench/scripts/small.py --quick --out /tmp/dale-quick
   ```

3. Measure:

   ```bash
   python3 bench/scripts/small.py
   ```

Each run writes a JSON file and a table to `bench/raw/`, which git ignores. `--out` changes the folder. The script names each tool that it did not find, and leaves it out. It deletes its temporary files at the end, also after Ctrl-C.

On macOS, `python3 bench/scripts/heavy.py` runs the heavy work. To only prove that it works, add `--rounds 1 --warmup 0 --pause 0`.

Without an option, the scripts build dale from this clone. To compare versions, give each program with `--dale`:

```bash
python3 bench/scripts/small.py --dale ./dale-0.1.1 --dale ./dale-0.1.2
```

Then `python3 bench/scripts/publish.py bench/raw/SMALL.json bench/raw/HEAVY.json` writes the files of `results/`. It refuses a quick run, a round that failed, a tool that is missing, and a dale with changes that are not in a commit.

## Read the result

- **Time** is in milliseconds: the median, then the minimum and the maximum. The JSON also has the quartiles and the number of runs. If the minimum and the maximum are far apart, other work disturbed the run.
- **The computer** is described by its model, processor, kinds of core, memory, system and power. The script leaves out a value that the system does not give. On Linux, it does not look for kinds of core.
- **Load at the start** is the work of the computer before the run. Measure again if it is high for the number of cores.
- **Memory** is that of the tool and of the processes that it started, without the `sleep`. 1 MB is 1,000,000 bytes. Only the memory of the computer, total and free at the start, uses GB of 1,073,741,824 bytes.
- **"none"** means that the tool has no command for the measure.
- **"Where dale loses"** lists each measure in which another tool had a lower number.
- **`vcs.modified=true`** means that the clone had changes or new files. Move earlier results out of the clone before you measure.

Compare only numbers of the same run. Never mix the results of two computers in one table.

### Free memory

dale chooses how many tasks run at the same time by the free memory, so its time depends on it. The number of make is fixed. The result has the free memory at the start, and `heavy.py` also records it before each round.

Free memory has the same meaning as in dale. It is what the programs can take without swap, and not only the empty memory:

| System | What it adds |
|---|---|
| macOS | the empty pages, the pages of files and the pages that programs marked as disposable |
| Linux | `MemAvailable` of `/proc/meminfo`, or what is left of the limit of the cgroup v2, if that is less |

### Memory on macOS and on Linux

| System | Measure | What it counts |
|---|---|---|
| macOS | `phys_footprint` of `proc_pid_rusage` | the memory that the system charges to the process, also when it is compressed |
| Linux | `Pss_Anon` + `Pss_Shmem` + `SwapPss` of `/proc/PID/smaps_rollup` | the memory with no file behind it, also in swap. Processes that share a page divide it. |

Both leave out the code of the program, because the system can drop it and read it again from the file. We do not use the whole `Pss` on Linux, because it counts that code. **The two measures are close but not equal, so do not compare the memory of macOS with that of Linux.**

On Linux, the CPU time comes from `/proc/PID/stat`, which counts in steps of 10 ms on most systems. A tool that uses less shows zero.

## Why the comparison is fair

- **Same work.** Each task calls the same program by its full path, so that no shell uses its own version of it.
- **Usual form.** Each tool runs tasks in parallel in its own way: `needs parallel`, `make -j8`, `[parallel]`, `deps`, `&` with `wait`, and `Promise.all`.
- **Repetition.** `small.py` does 6 rounds. Each round has 3 warm-up runs and 10 measured runs of each tool, or 5 for the tasks in parallel.
- **Order.** The order of the tools changes in each round, because the computer gets warmer and slower.
- **History of dale.** dale learns how much each task uses. The table has a line apart for dale without this history, with no warm-up runs.
- **Clean environment.** The tools run with a temporary `HOME` and few variables. They do not read or change your settings.
- **Same dale.** The script builds dale from the clone. On Linux it sets `CGO_ENABLED=0`, so that a C compiler on the computer does not change the program.
- **Size.** It leaves out the libraries of the system. That of zx is Node and the package of zx. On macOS, make and Bash hold the code of two architectures.
- **`heavy.py`.** The steps are three builds, for macOS, Linux and Windows, a check of the code with `go vet`, the tests, and the tests that look for data races. The build cache of Go is cold in each round, so each step also compiles what it uses of the standard library. Another version of Go is another work, so compare only results with the same one. There are six steps, so make with six jobs or more starts all of them at once.

make and Bash are those of your system, so their versions differ between computers. The result records each version.

## Send the result of your computer

1. Run `small.py` without `--quick`, with all the tools and with `vcs.modified=false`.
2. Copy the JSON file to `bench/results/community/`. Do not change its content or its name.
3. Open a pull request with only that file. Write if it ran in a virtual machine or a container. If the file says `unknown processor`, write the name of the processor.

The file has the model of the computer, the processor, the cores, the total and the free memory, the system, the power, the load, the versions, the time in UTC and the numbers. It has no serial number, user name, folder or name of the computer. Read it before you send it, because a pull request is public.

**We do not verify a result that another person sends.** It stays in `community/`, apart from ours, and shows what one person measured on one computer.
