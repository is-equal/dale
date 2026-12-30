# Architecture of dale

How the code is divided, how dale starts and stops programs, how it decides how many tasks run and how it writes on the screen. The rules of the language are in [language.md](language.md). dale is only one program, in Go, with no background service.

## 1. The parts

![The parts of the code: the file goes through syntax, check and plan to run, which asks schedule and uses process; terminal writes on the screen](diagrams/parts.svg)

| Package | What it does | What it does not do |
|---|---|---|
| `cmd/dale` | reads the command line, finds and reads the file, does the `--check` and gives back the exit code | no rule of the language |
| `internal/diagnostic` | the table of errors and warnings, how they are drawn, with line, column and `^^^`, and the origin of each part of a text | does not decide when there is an error |
| `internal/language/syntax` | the table of the words, of the built-in values and of the version of each form; reads the text and gives the tree, with place and comments | does not know types |
| `internal/language/check` | names, types, uses, places, cycles, `nil` | does not read the environment or look for programs |
| `internal/engine/plan` | what will run, with values, programs, questions and the steps that `--dry-run` shows | starts nothing |
| `internal/engine/eval` | the value of each expression, for `plan` and `run` | does not start programs |
| `internal/language/value` | the values and the actions of text, list, number and time | does not touch the disk |
| `internal/language/jsondoc` | reads a JSON by path and changes only one part; gives the pieces of a secret, in `pieces.go` | does not know the language |
| `internal/language/version` | reads, orders and increases versions | does not know the language |
| `internal/system` | the computer: files, environment, `PATH`, folders of the user, system, and the search for the `tasks.dale`, in `root.go` | |
| `internal/engine/run` | the order of the tasks, the steps, `on error`, `on exit`, `lock` | does not call `os/exec` |
| `internal/engine/process` | **the only place that starts and stops programs** | |
| `internal/engine/schedule` | measures the machine, in `machine_*.go`, and decides who starts, in `Decide`; keeps on disk the history, the claims and the locks | `Decide` does not read a clock or a file |
| `internal/terminal` | **the only place that writes to the terminal** | |
| `internal/docstest` | the examples of the website, as tests of dale | does not go into the binary |

The module is at the root of the repository, `github.com/is-equal/dale`. The binary is `dale`.

`tools/` is another module. It has only the tools that check the Go code, with their versions. The reason: a tool in the `go.mod` of dale can change the version of a library that dale ships. How to run and add one is in [AGENTS.md](../AGENTS.md#checks).

## 2. The limits between the parts

1. **Only one place starts programs.** The group, the Job Object and the list of the guardian apply to every program.
2. **The tree keeps file, line, column and comments.** The file is part of the place, because of `include`. Without the comments, `--fmt` would need another parser.
3. **The plan comes before the run.** It keeps the tasks, the values, the programs and the questions. `--dry-run`, the search for the programs, the question and the run read the same plan. So what the person approves is what runs. A step that the plan does not know is an error [unknown-step], and nothing runs.
   - **The run asks each question that nobody approved.** The plan finds the questions of the start and gives the run only the ones that got a yes. So a mistake of the plan can ask too much, and never too little.
   - A task has one list of lines, and `needs` and `confirm` are in it. No part of dale runs a line outside its turn.
4. **Only one place writes on the screen.** The secrets disappear there, and a question in the middle of the task does not mix with anything. `cmd/dale` writes only three lines without it. The first is the name of a `tasks.dale` of a folder above. The others are the errors of a lost output and of an [end by force](#34-the-end-by-force), because the screen is closed or can hang there.
5. **The decision to start is only a calculation.** To change a number does not touch who runs, and the test does not wait.
6. **The type of a value says if it can be missing,** because `nil`, `number` and `version` go through the same check.
7. **The reason of a wait is data,** and not a text. The screen writes the sentence.
8. **The clock comes from outside in all the parts,** to test without `sleep`.
9. **`process` receives everything ready:** the path of the program, the arguments, the folder and the whole environment. It looks for nothing.
10. **Everything that goes to the disk has a version number,** because two versions of dale can run together.
11. **Every wait of the steps is in `internal/engine/run/wait.go`,** so that none forgets Ctrl-C or the `timeout`. The rules are in [The waits](#22-the-waits).

### 2.1 Where a text comes from

dale hides a secret only in what came from outside. If it changed one of its own words, a person who knows the word would read the secret in it. So each text for the screen is a `diagnostic.Text`, which knows the origin of each of its bytes (`internal/diagnostic/origin.go`).

| Function | For what |
|---|---|
| `Say` | a sentence of dale. The values fill its names in `< >` |
| `Outside`, `Quote`, `Value` | a value: a variable, a parameter, a path, the output of a program |
| `InCommand` | a value in a command to copy. If it has a secret, the screen leaves its line out, because a command with `***` is another command |
| `FromFile` | a name or a piece of `tasks.dale`, or the mark `${NAME}` of a secret |
| `Count` | a number that dale counted |
| `Reason` | an error of the system. Only its fixed text counts as a word of dale |

The compiler refuses the common mistakes:

- `Say` takes only a constant. A `string` that a program built does not compile there.
- In `internal/terminal`, only the type `shown` goes to the screen, and a `string` does not become one by itself. `shown(…)` in the code is a promise that the text has no secret.
- `eval.NewWorld` is the only way to make a `World`, and it asks for the function that hides a secret.

**The compiler does not see a value inside `FromFile`,** so never give it one. `FuzzNoWordOfDaleChangesWithASecret` and `FuzzSecretNeverPasses`, in `internal/terminal`, look for a mistake there.

**An error in a statement that touches a secret shows no part of its line** ([language.md, 2.5](language.md#25-secret)). `Problem.WithoutLine`, in `internal/diagnostic/problem.go`, chooses by the origin of each piece of the message: a word of dale stays, and a piece of the file or a value becomes `***`. So no code looks for a value in the line. `File.WithSecrets` and `File.Hide`, in `internal/language/syntax/secret.go`, decide which errors get this form.

**A value gets a name in one place,** `Frame.keep`, in `internal/engine/eval/world.go`. It tells the screen the secrets of the value. The names of a frame have the type `kept`, so a value that did not pass there does not go in. Before the plan, `plan.TellSecrets` gives the screen the secrets of the environment, because an error can come before any name has its value.

**The pieces of a secret** come from `jsondoc.Pieces`, once for each secret. `internal/terminal/mask.go` keeps them in alphabetical order and finds all of them in one pass over the line. So the time does not grow with each piece, and a secret of 20 thousand lines does not stop dale. 

**dale decodes the line, and does not encode the secret.** It reads the escapes (`internal/terminal/escapes.go`) and the words of base64 and hexadecimal (`internal/terminal/encoded.go`), and looks for the pieces in the text that they write. The reason: each program chooses which signs it escapes and how wide its lines are, so a list of the forms of a secret is never complete, and it costs many times the size of the secret. A line break can cut a secret in base64, so an `index/suffixarray` finds any part of 4 bytes or more. The rule of what is a piece is in [What dale hides of a secret](language.md#what-dale-hides-of-a-secret).

### 2.2 The waits

A wait of a step ends at the first of three things: what it waits for, the end of the call, or the `timeout`. The end of the call is a Ctrl-C, another signal or a lost output. In an `on exit`, only three quick Ctrl-C end it.

- `wait` is for something that comes, and `waitWork` for a work that nothing can stop.
- `waitProgram` is for a program, and `waitTask` for another task.
- A long work, such as a `glob`, receives the function `over` and asks it between two pieces. The plan has no step yet, so it passes `eval.NeverOver`. There, a signal ends dale at once.
- The search of an `extract` runs apart (`internal/engine/eval/apart.go`), because the engine of Go cannot stop. dale gives up on it and leaves it. At most one search for each core runs, so a loop of timeouts cannot take the computer.

`TestOnlyWaitGoWaits`, in `internal/engine/run`, reads the code of the package. It fails for a channel, a `select`, a `Wait` or a `time.Sleep` in another file. The few exceptions are in its table, with the reason of each one.

## 3. Start and stop programs

The rule: **dale ends the program that it opened and its group, as the terminal does with Ctrl-C.** This applies to success, failure, `timeout`, Ctrl-C and also if somebody kills dale with `kill -9`. A program that leaves the group does not belong to dale, because it left on purpose. A service, such as the one of docker, is for the `on exit`.

**dale never needs an administrator,** on any system. A feature that works only with `sudo` does not go in.

![While the task runs, dale measures the group and holds the pipe of the guardian. To end it, dale asks the group, waits 5 s and forces it. If somebody kills dale, the pipe closes and the guardian ends the groups of the list](diagrams/stop.svg)

### 3.1 With and without a keyboard

| | With a keyboard | Without a keyboard |
|---|---|---|
| Used in | `run`, `name = run`, `run` with `@output` or `stdout file` | `quiet`, `check`, parallel, `spawn`, and with `stdin` |
| Input | the one of dale | empty, or what `stdin` says: a text, a file or the pipe of dale, with `@pipe` |
| Terminal | the same as dale | none: its own session |
| Ctrl-C | the terminal sends it to both | only dale receives it, and passes it on |
| Who waits | dale waits without a limit; three presses in 2 s force the end | 5 s, and then dale ends it |

- A `run` with `stdin` in a task that runs alone writes directly to the terminal, but has no keyboard.
- Without a keyboard, the program has its own session, and not only its own group. So a program that opens `/dev/tty` fails at once. With only its own group, the system freezes it, and dale waits forever.
- **When the two outputs go to the same place, the program receives only one pipe,** because with two pipes the lines change their order. With different destinations, they stay separate.
- After the program ends, dale reads what is left for at most 1 s, because a forgotten child can hold the output open.
- dale does not use a pseudoterminal, because it joins the standard output with the error output, and the Ctrl-C does not reach dale.
- A goroutine writes the `stdin` while dale reads the output, because a large text would block both sides. A file and the pipe of `@pipe` do not go through it: the program receives the input itself and reads it directly.

### 3.2 On each system

| | macOS | Linux | Windows |
|---|---|---|---|
| Session without a keyboard | `Setsid` | `Setsid` | `CREATE_NEW_PROCESS_GROUP` and no input console |
| The group | the group of the session; with a keyboard, the one of dale | same | Job Object, one for each program |
| Ask to stop | `SIGINT` at the Ctrl-C; `SIGTERM` at the `timeout`, at the end of the task and at the `SIGTERM` to dale | same | `CTRL_BREAK_EVENT` to the group; with a keyboard or without a console, there is no way to ask |
| Force, after 5 s | `SIGKILL` to the group | same | `TerminateJobObject` |
| If somebody kills dale by force | the guardian | the guardian | `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` |

- **What a program left running in the group,** such as `server &` in a script, lives until the end of the task. At a Ctrl-C, a program in the background ignores the `SIGINT`, because the shell sets it so. So, if only the rest of the group is left after 1 s, dale asks once more, with `SIGTERM`.
- **On macOS, a signal to the group does not reach a program that is being born at that instant,** and the list of the group does not show it either. When dale sends the signal itself, it sends the same one to that program as soon as it appears, if it started before the signal. A Ctrl-C with a keyboard comes from the terminal, so there dale does not do this. A program that started later does not receive it, because it can be the cleanup of another one. **Known limit:** a script can still open a program up to a few milliseconds after the signal. That one stops only with the request after 1 s. **Known limit:** a script that starts many programs at that instant can have one that receives the signal twice.
- **With a keyboard, the program stays in the group of dale,** because then the terminal sends the Ctrl-C to both. In its own group in the foreground, dale does not see the Ctrl-C, and the next step starts. The group of dale also has programs of others, such as the `tee` of `dale test | tee log`. dale notes who is already there before it opens the program, and ends only what came from it. **Known limit, on macOS and Linux:** if a program of others starts a new one in this group later and ends, the new one has no parent there. dale takes it for its own and ends it.
- **The guardian** is dale itself, in its own session. dale opens it while it prepares the run, if it already knows that a program will run, or else with the first program. The guardian only holds the end of a pipe and a list of groups: dale writes when one starts and when one ends. If dale dies, the pipe closes, and the guardian sends `SIGKILL` to the groups of the list. At a normal end, the list is empty, and it just ends.
- **A dead or stopped guardian does not hang dale.** If somebody stops it with `SIGSTOP`, nobody reads the pipe. When the pipe fills, dale kills the guardian in about 0.1 s and goes on without it. It does not skip lines, because a guardian that comes back with an old list can kill the group of another program. A guardian that is only slow loses no lines: dale waits for it. **Known limit:** without the guardian, a `kill -9` of dale leaves the programs alive.
- **A group leaves the list when it becomes empty,** because the system can give its number to another program.
- **The guardian knows the group before the program runs.** With a keyboard, dale writes the line before it opens the program, because the group is its own. Without a keyboard, the number of the group is the pid, which exists only after the program opens. So the program opens and waits, and each system does this in its own way.
- **On macOS, a program that is not of the `on exit` opens paused,** with the `posix_spawn` of the system library (`internal/engine/process/spawn_darwin.go`), because Go does not have this option. dale writes the pid in the pipe of the guardian and only then sends `SIGCONT`. A short program takes about 1 ms, from start to end.
- **If dale dies before it writes the pid,** the paused program is not in the list. The guardian then looks for the paused programs that lead their own session and that this dale opened. macOS keeps in each process a number of the parent that does not change or repeat. The guardian is also a child of dale, so it compares this number with its own. A program older than the guardian stays out, because a script opened it and then became dale with `exec`. At a normal end, dale writes `closed`, and the guardian does not look.
- **A program that opens paused receives the limit of open files of dale,** and Go raises this limit. So dale goes back to the limit that it received, before the first program without a keyboard. **Known limit, on macOS:** when the open files of dale pass half of this limit, dale raises it, and the next programs receive the higher limit. With the 256 of macOS, this takes about 60 programs at the same time, if the output and the error go through separate pipes. Without this, they would not open.
- **The program receives the files that the shell gave to dale,** such as the one of `dale build 3>log`, and none of dale. The ones of dale close when a program opens. On macOS, Go marks a new pipe for this only just after it creates it. So dale opens one program at a time, with the lock `syscall.ForkLock`, which Go uses when it creates the pipe. **Known limit:** if a program is on a network disk that does not answer, the others wait for its start. On Linux, the two pipes of the copy use numbers that the shell did not use.
- **On Linux, dale reads the list of `/proc` until no name is new** (`internal/engine/process/process_linux.go`). A program can start another one and end while dale reads, as in `(server &) &`. One reading then shows neither of them, and the server stays alive.
- **On Linux, dale opens a copy of itself,** already in its own session. The copy writes the pid in the pipe of the guardian and becomes the program with `exec`. On macOS, dale does so only for a program of the `on exit` (`internal/engine/process/copy_unix.go`), for the reason in the point about a Ctrl-C at the birth below.
- **The program does not see the copy.** The pipes of the guardian and of the error close at the `exec`. If the program held the one of the guardian, the guardian would not see the end of dale. The variables reach the copy with a number in front, because one such as `GODEBUG` would change the copy itself. If the `exec` fails, the copy sends the error of the system through the other pipe.
- **The copy costs about 1 ms for each program on Linux, and about 4 ms on macOS,** where only a program of the `on exit` starts through it. Its CPU counts as CPU of the program.
- **dale prepares several programs at the same time,** at most one for each core, and does not hold the lock of the Ctrl-C while the system opens one. A program that finishes opening after the Ctrl-C stops at once.
- **The guardian does not open the programs.** That would avoid the copy and the paused start. But a dead or stopped guardian would leave programs alive, take away the `on exit` and block the Ctrl-C.
- **An update of dale does not stop the run,** even if it deletes or replaces the file of dale. On macOS, the guardian comes from this file, and dale notes the file just before. Before each copy, dale compares the file with that note, because a changed file is another version. If it changed, the program of the `on exit` starts paused, as the others. On Linux, the copy comes from `/proc/self/exe`, which is always the same version.
- **Known limit, on macOS:** after an update changes the file of dale during the run, a Ctrl-C at the birth of a program of the `on exit` can cut it.
- **Known limit, on macOS:** an update can replace the file between the comparison and the start of the copy. Another binary then runs as the copy. If it ends before it says that it becomes the program, and no signal of the four below ended it, the program of the `on exit` does not run, and its step fails with a start error. The same happens on each system if the copy of a program of the `on exit` crashes. dale never takes the end of that copy for the result of the program.
- **Known limit, on a Linux without `/proc`:** dale opens no program, because the guardian and the copy come from `/proc/self/exe`.
- **Known limit, on macOS and Linux:** dale cannot stop a program of another user, such as the one that `sudo` opens. It tries for 2 s and says `cannot stop`. The task fails, and the call never gives the code 0, because a program is still alive.
- **A list that the system does not give is not an empty list.** If the system does not list a group, dale takes it for alive and goes on for 2 s, because a program that it takes for dead stays alive. Then it says `cannot stop`. The group stays in the list of the guardian, which tries again after dale ends.
- **With a keyboard, dale needs that list before the start,** to know who is already in the group. Without it for 2 s, the program does not start. If only a later list fails, just the program itself gets the signal, because the group also has programs of others.
- **On Windows**, the program enters the Job before its first line. dale creates it with `CreateProcess` and the attribute list `PROC_THREAD_ATTRIBUTE_JOB_LIST`, because `os/exec` does not have this option. A Job inside another one is valid since Windows 8.
- **A `.cmd` or `.bat` on Windows** goes through `cmd.exe`, which reads the arguments in another way. dale builds the quotes for it. If a sign cannot be protected, such as a line break, it is an error [cannot-start].
- **`cmd.exe` looks for a program in the current folder before the `PATH`,** and a `node.exe` of the project would run in the place of the `node` that `npm.cmd` calls. dale gives `NoDefaultCurrentDirectoryInExePath` to the `.cmd`, and this turns the search off. A `.cmd` that calls a program of the current folder writes `.\name`.
- **Known limit, in a `.cmd`:** dale writes a quote as `""`, which Node, Python and the programs in C and Rust read right. A program in Go closes the quotes there: if the argument has a quote and then a space, it receives two.
- **Windows can hold a program that already ended.** It has the exit code and runs nothing more, but its files stay open. dale waits 2 s for it and goes on.
- `SIGTERM`, `SIGHUP` and `SIGQUIT` to dale stop all the programs, also one with a keyboard that ignored the Ctrl-C. dale asks for `SIGQUIT` because without that Go ends dale at once, and no `on exit` runs.
- **When the output is lost,** or when a kept output is too big, dale stops the program in the same way, with `SIGTERM`, and waits 5 s. In that time dale reads the output and throws it away, so a program that never stops to write does not hold dale. dale sends one signal also if there are two reasons to stop. The rule is in [Ctrl-C](language.md#310-ctrl-c). On macOS and Linux, dale also asks the system if the pipe still has a reader, because a program that writes directly sees the end first.
- **A new program is in the group of dale until the system gives it its own session,** so a Ctrl-C at that instant ends it before its first instruction. dale starts a program of the `on exit` again then, if `SIGINT`, `SIGTERM`, `SIGHUP` or `SIGQUIT` ended it, and until three quick Ctrl-C force the end (`internal/engine/process/tree_unix.go`). Another signal, such as the `SIGSYS` of a seccomp filter, can end each new start too, so it does not count. Under signals that never stop, each one that lands in a birth costs one more start, and three quick Ctrl-C end the cleanup. On Windows the case does not happen, because `CreateProcess` gives a program without a keyboard its own group (`CREATE_NEW_PROCESS_GROUP`), and each program of the `on exit` has no keyboard. dale knows this because the copy did not say that it was about to become the program. dale relies on Go: it blocks all signals from the fork until after `setsid`, and then unblocks them with the default handlers (`syscall/exec_libc2.go`, `syscall/exec_linux.go`, `syscall_runtime_AfterForkInChild` in `runtime/proc.go`). So a signal that reached the new process in the group of dale ends it before the copy writes this. On macOS a signal to a group is not atomic with a birth, as the point above says, and a signal that arrives after the copy wrote this ends the program, which then reports that signal. A program that dale opens paused on macOS gives no such proof, because the signal can arrive after the loader of macOS already ran. For any other program nothing changes, because the Ctrl-C ends it anyway.
- **The guardian is born in the group of dale too,** so a Ctrl-C at that instant can end it. After its `exec`, the guardian writes `+` through a second pipe. dale relies on the guardian only after this sign. Without it, dale starts the guardian again, with the same four signals and the same end by force as a program of the `on exit` (`internal/engine/process/guardian_unix.go`). **Known limit, on macOS:** if an update puts an older dale in the file before the guardian starts, that guardian never writes the sign. dale then waits until three quick Ctrl-C end it.
- **A program of the `on exit`** never has the keyboard, because the Ctrl-C of the terminal would kill it. If the standard output is a pipe, dale reads the output and writes it itself, as it always does for an error output that is not a terminal. The reason: a program that writes to a pipe ends when the reader ends, and waits for ever when the reader stops, and both cut the cleanup. A file has no reader, so there the program writes directly.
- **Known limit:** what a program leaves behind loses each output that dale reads for it, because nobody reads it after dale ends. Its next write there can end it. This is so for the standard output of an `on exit` in a pipe, and for each error output that is not a terminal. With `> log 2>&1`, dale reads both outputs of every program through one pipe, to keep the order of the lines. A program that must live longer than dale opens its own file: `server > server.log 2>&1 &`.
- A Ctrl-Z clears the live line before it stops, and dale draws it again after the `fg`. A question comes back too.
- **Without a shell that can continue dale, a Ctrl-Z does nothing,** as for any program. Examples are `docker run -it` and a script. dale stops itself with `SIGTTIN`, because the system ignores it there. After a `SIGSTOP`, dale would stay stopped, and a Ctrl-C would do nothing.
- **Known limit, on macOS and Linux:** a `kill -INT` that goes only to dale does not reach a program with the keyboard, because dale cannot tell it from a Ctrl-C, which the terminal sends to both. dale waits for the program to end. A `SIGTERM` stops both at once.
- **After a program with the terminal ends,** dale takes the terminal back and restores its mode, because a program can end before it does so. If a Ctrl-Z stopped dale while the program ran, dale changes nothing while a living group of others has the terminal, because after `bg` that group is the shell. A `fg` ends this: dale gets a `SIGCONT` while its own group has the terminal, so a group that takes the terminal later came from the program.

### 3.3 The file of `stdout file`

dale opens a file beside it, with a unique name, and gives the descriptor to the program. The bytes do not go through dale, so the size does not matter. When it changes the name and when it deletes the file is in [A command](language.md#36-a-command).

### 3.4 The end by force

Three quick Ctrl-C kill all the programs, and dale then ends by itself. But the own work of dale can hang, for example in a call of the system on a network disk. So `endByForce`, in `cmd/dale/main.go`, ends the process 3 s later.

- It does not use the screen, because the work that hangs can hold its lock. It writes one line directly, and gives up on this write after 1 s.
- It shows the cursor again and restores the mode that the terminal had before dale (`process.KeepTerminal`).
- The pipe of the guardian closes with dale, so the guardian kills the groups that are left in its list.

## 4. How many tasks at the same time

A task starts if memory and CPU are left after dale counts what the others will still ask for. dale decides every 0.5 s, when a task ends, and 0.1 s after a task began to wait, with a short lock that applies to the whole machine. It begins with the task that has the longest time until the end of the plan.

![Five questions in order: if this dale runs nothing, it starts; between large tasks, with pressure or without memory, it waits; without CPU, or in the first run without memory to spare, it waits; otherwise, it starts](diagrams/decide.svg)

| Question | Exact calculation |
|---|---|
| 1 | no task that ends is running in this dale, and it does not have to wait for [another dale](#41-two-dales-at-the-same-time) |
| 2 | the pressure signal of [Measure](#43-measure), between large tasks |
| 3 | `free - missing - forecast < margin`, between large tasks |
| 4 | the task is not small, and `busy + 0.6 * cpu forecast > cores` |
| 5 | it is unknown, two unknown ones run, and `free - missing - forecast - doubt < margin` |

```text
margin  = min(clamp(10% of memory, 512 MB, 4 GB), 25% of memory)
cores   = min(cores of the machine, limit of the container)
missing = sum(max(0, forecast - used now)) of the running tasks
busy    = sum(max(cpu forecast, cpu now)) of the running tasks + cpu of other programs
doubt   = max(forecast, used now) of the largest running unknown task that started under 2 s ago
          or grew 5% in the last second; 0 without one
light   = known, memory <= 5% of memory
small   = light and cpu <= 1
```

**Questions 2 and 3 apply only between large tasks.** They do not hold a task in two cases:

- It is light and, added to the light ones that run in this dale, stays within 5% of the memory.
- All the ones that run in this dale are known and, added up, stay within 5% of the memory. Their end would not free room, so to wait protects nothing. Beside another dale, the rule of [Two dales at the same time](#41-two-dales-at-the-same-time) applies.

So, when memory is missing, dale starts at most one large task at a time, with up to 5% of the memory in light tasks beside it. This is almost the same as to run one after the other.

**Question 5 covers a wrong guess.** The forecast of an unknown task is a guess, so `doubt` keeps room for one of them to use the double. With memory to spare, the unknown ones start together: with 20 GB free of 32 GB, 8 start at once, if there is CPU. With 8 GB free of 16 GB, 5 start, and with 4 GB, 2. The others start when the ones that run stop growing or end. **Known limit:** several unknown tasks that grow late, beyond the guess, can still make the machine slow the first time.

**The CPU of other programs** is what all programs used since the last sample, without what the tasks of this dale used, also the ones that ended. A sample needs 0.1 s, because the systems count the CPU in steps of up to 16 ms. Until the next one, the last value counts: the tasks of a group ask some microseconds apart, and in that time no counter moves. The first group has no value yet, and a wait for it would slow each call. So the first decision takes the threads that want a core now, from the system. That number is a guess, and a wrong one costs 0.1 s to the tasks that do not fit beside it. On macOS it can cost 0.5 s more: the system answers about 10 of these questions in a second for all programs, and then repeats the last count, so dale waits for its next decision. A small task never waits for CPU, so it does not pay.

`missing` avoids counting twice: what a task already uses already left what the machine says is free. `free` is a live signal, so it includes docker, the browser and the rest.

The forecast comes from the last 20 runs:

| Runs | Memory | CPU and time |
|---|---|---|
| 3 or more | highest peak × 1.1 | median |
| 1 or 2 | highest peak × 1.5, and it counts as unknown | median |
| none | the smaller of 1 GB and a fifth of the free memory; unknown | 1 core |

The memory uses the highest peak, because the median is too low in 19% to 46% of the cases. The 0.6 is the number of Bazel. The 1 GB or a fifth comes from Buck2.

The × 1.1 covers the difference between two equal runs: in 116, none passed the forecast, and without it 7 would pass. It does not cover a cache that disappeared, because the same build can then use 20 times more.

An unknown task that only waits, such as a `sleep`, does not give back the guess before it ends. In a container of 1 GB, 8 tasks waited 2 s and then compiled: when they gave it back, 6 ran together and the system killed part of them. The price is a slower first run for who only waits.

### 4.1 Two dales at the same time

A dale that runs nothing, or only light tasks, starts the first large task at once, because to wait for another terminal looks like a stuck program. It waits only if all of this is true:

1. **The memory is really missing.** For a known task, it is question 2 or 3. For an unknown one, it is the pressure or `free < margin`, because its forecast is a guess.
2. **The task is not light.** Within the 5% of the memory, a light one never waits for another dale.
3. **The end of a task of the other dale frees room.** That task holds more than 5% of the memory, and with what it gives back the calculation of question 3 passes.
4. **That task ends soon.** A `spawn` does not count, nor one that already runs for more than 1 minute and more than 3 times its usual time. A server such as `npm run dev` has no history, because the person stops it with Ctrl-C, and the minute is enough.

The wait ends at 60 s and the task starts, because a wait without an end is worse than a slow computer.

When the memory is missing and the task starts anyway, dale warns `low memory` only if the forecast passes the free memory. A warning that shows more free memory than the task asks for looks like an error. The warning comes once for each call, because in a container of 512 MB each large task would repeat it.

### 4.2 Rules around it

- Only a small task passes one that waits for 60 s, which is a starved task. The others wait for its turn, and the reason of the wait says its name. This applies inside one dale, and not between two, because each one knows only its own queue.
- Inside one dale, the wait for memory does not have the end of 60 s. It already ends with the tasks that run, and two large ones together can leave the computer without memory.
- Without history, not even the one of the same `tasks.dale` in another folder, the turn follows the lines of the `needs`, but the system can open the program of the next one first.
- **Known limit:** a wait for CPU or for memory inside one dale ends only when a task ends or the system gets room. So five servers in a `needs parallel` on 4 free cores keep the fifth one waiting for ever, because dale does not know that a task is a server: the person stops it with Ctrl-C, and that leaves no history. The screen says the reason of the wait. The person starts the rest in another terminal, because a dale that runs nothing starts its first task. A limit of time would start a task that does not fit, also when the others only take long.
- `on exit` never waits. The Ctrl-C leaves the wait.
- In a dale that a task opened, the first task never waits and never warns that memory is missing, because the outer one already has the claim. Without this, one would wait for the other forever.
- A `spawn` is only one request, with the sum of the programs, and stays in the claims until the end. It does not count as a "task that ends".
- If the measurement fails, dale warns once and runs at most one task for each core, as with `DALE_RESOURCES=off`. The limit counts the tasks that end of this dale.
- **Known limit:** dale does not undo what it started. A task that grows far beyond the other times can still make the machine slow.

### 4.3 Measure

| | Linux | macOS | Windows |
|---|---|---|---|
| Memory of the group | sum of the `Pss` of `smaps_rollup` | sum of `phys_footprint` | sum of the private memory; the peak is `PeakJobMemoryUsed` |
| CPU | `wait4`, or the sum of the group if it is larger | same | user and kernel time of the Job |
| CPU of all programs | `/proc/stat`, in a cpuset only the CPUs that dale can use, or `cpu.stat` of the cgroup that limits it | `host_statistics` | `GetSystemTimes` |
| CPU at the first decision | `procs_running` of `/proc/stat`; none in a cgroup with a limit or in a cpuset | the load average of 5 s of `host_statistics` | none |
| Free | `MemAvailable`, or the limit of the cgroup if it is smaller | free pages + file pages + purgeable pages | `ullAvailPhys` |
| Pressure | PSI: on with the average of 5 s above 10, off with 5 s and 30 s below 5 | pressure level 4, the critical one; off after 10 s below it | low memory notification; off after 10 normal seconds |

- RSS does not work, because it counts shared memory once for each process. Four processes with the same file of 300 MB add up to 1,218 MB in RSS and 12 MB in `phys_footprint`.
- On macOS, `kern.memorystatus_level` does not change with 3 GB in use, and the pressure level warns late. The "free pages" alone look like a full computer. So dale adds the three types of page.
- The pressure level 2 of macOS, the warning one, does not count as pressure, because a Mac that works well can stay in it for hours. At this level, question 3 decides by the free memory.
- The memory peak of `wait4` is the one of the largest process, and not the sum, so the memory comes from the samples. The CPU time comes from `wait4`, because the one of the samples misses short programs.
- The average of 5 s of PSI comes from the field `total`, because Linux gives only the ones of 10, 60 and 300 s. There are two limits, so that the signal does not turn on and off all the time.
- The measurement does not ask for `sudo` or cgo. On macOS, the CPU of the machine comes from `host_statistics`, a function of the system library, called as `golang.org/x/sys` calls the others.
- **Known limit:** on Windows, and in a container with a CPU limit or a cpuset, the first group does not see the CPU of other programs, because the system has no number for one moment. The tasks that did not start with it see that CPU 0.1 s later. On macOS, a repeated count can keep a wrong guess until the next decision, 0.5 s later.
- **Known limit:** on a Linux with more than 1024 CPUs, the system does not tell dale which ones it can use. In a cpuset there, dale sees the CPU of no other program.
- **Known limit:** on Linux, dale reads only the limits of cgroup v2. With v1, it sees the memory and the CPU of the whole machine, and not the ones of the container.
- **Known limit:** a `docker build` runs in the service of Docker and not in the group of the task, so its forecast is low on the three systems. The free memory and the pressure signal still include it.
- **On Mac and on Windows** that service runs in a virtual machine. dale cannot learn the use of a build from the growth of this machine, because it does not give the memory back. In three equal jobs of 2 GB with Podman on a Mac, it grew 1.8 GB in the first one and nothing in the others.
- Go reads the CPU limit of a container by itself, but not the memory limit. The smallest limit applies, going up through the parent cgroups.

### 4.4 On disk

- **Place:** `os.UserCacheDir()`, in `dale/`. Only the user can read it. It is safe to delete the folder. If `sudo` made it in the home of the person, it belongs to root and dale cannot use it, so the warning names the step that failed, the folder and its owner.
- **Without the folder,** as on a read-only disk, dale runs in the same way. Each run counts as the first, and one dale does not see the other. The warning [warn-cache] comes once for each call, and only if two of its tasks can run together, without `DALE_RESOURCES=off`. In the other calls nothing changes for the person, and in a container with a read-only disk the line would always come.
- **History:** one file for each project, with the hash of the folder in the name. The key is the task and the choices of its parameters that have a closed list of options. It keeps peak, CPU, time, if it failed, date and the size of the machine. **It never keeps a text, a number, a `secret` or a command.** A run that failed counts only if its peak was higher, and does not help to make the task known, because it can stop long before the peak. What is 90 days old leaves.
- **Without a run with these choices,** the forecast uses the ones of the task. Without any, it uses the ones of the same `tasks.dale` in another folder, as unknown, because agents work in copies of the project.
- **Another size of machine:** with fewer than 3 runs on this size, the task is unknown.
- **Read and write in groups:** each call reads the history once, at the start. It writes it at the end, and when a task ends 5 s or more after the last write. The reason: one write for each task is heavy on a slow disk, and only one at the end would lose everything at a `kill -9`. To write, it reads the file again with the short lock, so two dales do not lose runs of each other.
- **Write:** a file beside it and the change of the name. dale ignores a damaged file, goes on and writes it again. It does not write over the history of a newer dale.
- **Claims:** each dale locks its own file, with `flock` or `LockFileEx`, and the system releases it if dale dies. dale writes this file only at these moments, because less than that does not change the decision of another dale: when a task starts or ends, at the first measure, when an unknown task starts or stops growing, or when the use changes by 1/16 of the `margin` or of the cores. Without a task in the queue or a change, it does not even open the folder. **The child programs cannot inherit this file,** because the claim would stay held. The next dale removes the file of a dead one.
- **What dale removes:** the claims of a dead dale, and a history that nobody wrote for 90 days. It removes only a regular file with a name in the form that dale writes. It refuses a `claims`, `history` or `locks` that is a link, because it changes the mode of the folder, and the link can point to one of the person. To keep the cache on another disk, a link at the `dale` folder itself works.
- **The short lock** is one for all the dales of the user. While dale holds it, dale only uses the disk and never writes on the screen, because a stopped screen, as in `dale | less`, would stop all of them. Who waits for it gives up in 2 s, or in 0.1 s after a Ctrl-C. dale then warns [warn-cache] once, also with only one task, and goes on as without the folder, by the free memory and by its own tasks. At each decision it tries again, without waiting, until the lock opens.
- **Lock of the language, `lock` (0.2):** another file, separate from the claims. The guardian also holds it, so that the lock does not open while an orphan program still lives. `schedule` already has the file, and nothing uses it yet.

## 5. The screen

dale shows **one live line** below the output, and only while no program owns the terminal.

```text
⠋ lint, test           1 of 4 done  ━━━━━───────────────  3s
```

| Moment | What appears |
|---|---|
| the first `run` or `print` of a task, in a call with several | `▸ publish  4 of 4`, and then the output, with nothing over it. The number is the position in the order in which the tasks started. A task that starts no program counts too, and a skipped one does not. A task that waited in the middle, for a `needs` or for resources, gets the line again. With only one task, no line |
| the first `run`, `check` or `print` of an item of a `for` | `▸ site  1 of 2`, and then the output. The number is the position of the item in the list. An item without them has no line, because a `for` that only calculates would fill the screen |
| `for` over a `glob` that found nothing | `▸ migrations/*.sql: no files` |
| an action that created the folders of the destination (0.2) | `▸ created the folder build/reports`, at once. The rules are in [Actions that change something](language.md#29-actions-that-change-something) |
| `quiet run` | the live line: spinner, names, counter, bar and time |
| `name = run` | no live line, because the program has the keyboard and can ask in the terminal |
| `check` | the time and the limit: `6s of 1m`. A `check` is one step of the task, so a `for` or a `check` inside its function has no line of its own |
| `download` (0.2) and `request` (0.3) | the lines of [Network requests](language.md#313-network-requests) |
| parallel | each line with the name of the task in front, and the live line below. The failures wait for the end, as [The screen](language.md#44-the-screen) says |
| task that failed | `✗ test-api failed` in the live line, also during its `on exit`. A task whose need failed counts as failed at that moment, and ends with `failed   because test-api failed` ([3.4](language.md#34-dependencies-and-parallel-tasks)) |
| a question | the live line goes away, and the lines of the other tasks wait. In plain text, the line of every 30 s waits too, because all of them would come together after the answer |
| `spawn` in the wait | `⠋ dev  2 running, Ctrl-C stops them` |
| wait for a `lock` | `waiting for lock database: migrate is using it, 40s, in another terminal` |
| wait for a resource | `test-api waiting for memory: needs 1.5 GB, 3.9 GB free (1.6 GB for the system, 1 GB for running tasks)`; `waiting for memory: the system has little left`; `waiting for cpu: needs 1.1 of 8 cores, 7.1 are taken`; `waiting: first run of test-api, starting a few at a time`; `waiting: build goes first, because it waits longer` |
| it started, but may not fit | `low memory: test-api starts anyway, needs about 9 GB, 4 GB free; if it gets slow, close other programs` |
| end | `✓` or `✗`, task, parameters, `done` or `failed`, the line of a `return` that left steps out, handled failures, ignored failures, skipped steps, time and wait: `41s, waited 18s for memory`. The reason appears only if it is `memory`, `cpu` or `lock`; in the other cases, it is `waited 2s`. With several, the list and the line `Total` |

The numbers of a wait are the ones of questions 3 and 4 of [How many tasks at the same time](#4-how-many-tasks-at-the-same-time): the margin, `missing`, 0.6 of the CPU forecast and `busy`. What the task asks for goes up to the next tenth, and what is free goes down. So the calculation that the person does never says that the task fits. If who takes the most is in another dale, the line ends with `build is using 4.2 GB, in another terminal`.

1. The symbols are `✓ ✗ ·`, with the green and the red of the 16 colors of the terminal. The spinner is `⠋ ⠙ ⠹ ⠸ ⠼ ⠴ ⠦ ⠧ ⠇ ⠏`, and the bar, `━━━───`. The command does not appear beside the task.
2. The bar appears only with a known total: tasks, items of a `for` and the limit of a `check`.
3. The live line waits 0.5 s to appear, because a short task would make it blink.
4. The line has at most 74 columns. In a narrow terminal the bar, the counter and the names leave, in this order: `lint, test-api +1  7s`. Below 60 columns, the summary has no bars. The reason of a skipped step is cut so that the line fits in the window, and a line of the summary that is still wider breaks at a space.
5. **Plain text** has the same lines, without control codes. The final list has no symbol, bar or `Total`, so that a program can read it. A task that fails alone has no final line, because the error already says it. A wait writes one line at the start and one every 30 s. A hidden step writes one every 30 s and, with several tasks, one at the start. Without UTF-8, the symbols become ASCII. When it turns on is in [The screen](language.md#44-the-screen), in the language.
6. **GitHub Actions:** the lines have the same form as in every plain text, with the name of the parallel task in front. A `::group::` does not work, because GitHub reads the two outputs apart, and the text can come after its group. A line that starts with `::` has no name in front, because GitHub reads its commands only there, and `::add-mask::` hides a secret. The copy of an output at the end is not a command again, because GitHub would count an `::error` twice: `: :error file=a.js::text`. GitHub accepts blanks before `::`, so the two spaces in front of a copy are not enough. A mask stays a command in the copy too, because it does no harm twice, and as a text it could show the word.
7. The language of the output is English.

### 5.1 How to draw

- Every 50 ms, if something changed, dale clears the live line, writes the new lines of the programs and draws the live line again. Everything goes out between the codes of synchronized output.
- A line without an end, such as a question, appears inside the live area.
- A control code or an invisible sign, such as U+202E, can split a secret in the middle. So dale also looks for the secrets in the line without them. After it takes out the codes, it looks once more. Only a value without a secret shows these signs as `\u202e`. Each line of a secret disappears by itself, because an output can show only one line of a key.
- A text can wait before it goes out: for the end of a question, for the next turn, or for the end of a task. Each one keeps the count of the secrets that dale knew when it hid them. If the count is another one, `current`, in `internal/terminal/common.go`, hides the secrets again. A line of a program is masked once more, and a message of dale is made again, because its own words must stay.
- A carriage return stays in the line. A terminal gets only the text after the last one, and a file or a pipe gets all of it.
- Before a program starts, the screen writes the lines that wait for a standard output that is not a terminal. So a failed write stops the task before the next program.
- A value inside a message of dale loses all the codes, because a program can write over the text. In a question, in the first line of an error and in the plan, its line breaks, codes and invisible signs show as `\n` or `\u202e`, because the person must see which file it is. Before a question, dale restores the terminal and throws away the keys that the person already typed, because they would answer without reading.
- The queue has 64 KB, and a fast program waits for it.
- One goroutine for each output does the writes (`internal/terminal/outlet.go`). The reason: a write to a pipe that nobody reads does not end, and Go has no deadline for an output that dale did not open. After a signal, dale gives up on a stuck write ([Ctrl-C](language.md#310-ctrl-c), item 10).
- The hidden output of each program stays in memory up to 256 KB, and the rest goes to a temporary file. The beginning is not lost, because the first error of a build is usually in it.
  - The sum of the outputs has no limit of its own, because each one belongs to a program that runs, and it takes more memory than that. A limit of the sum would also send the short output of a task to the disk, because of the others.
  - Of a program that already appears on the screen, dale keeps only the last 50 lines, without a file.
  - The file belongs only to the user, and receives the text already without the secrets. On macOS and Linux it loses its name just after it opens, and also disappears with `kill -9`. **Known limit, on Windows:** after somebody kills dale by force, the file `dale-output-…` stays in the temporary folder.
  - If the disk is full or read-only, the task goes on. dale keeps the beginning and the end and deletes the file, because the program may need the space. In the place of the cut, it says that lines are missing and why.
- The echo of the keyboard stays off during the live line, and the Ctrl-C still works.
- After each program, dale restores the color, the cursor and the column, because a program can leave the three wrong.
- **Known limit:** with `CI` or `TERM=dumb` on a terminal, the text of dale can join the last line of a program that did not end it. dale cannot see that line, because the program wrote to the terminal itself. With `--plain`, spaces move the text to its own line. These other outputs are often recorded, and there spaces stay as text.
- The spinner and the bar come from Bubbles, and the colors, the alignment and the table, from Lip Gloss. dale chooses the frame of the spinner with its own clock, because the one of Bubbles moves only with messages of Bubble Tea.
- The live area is our own code, because the Charm libraries lose output of the programs:
  - Bubble Tea 2 drops the empty line of `Println("")` and writes to only one output: with the stdout in a file, the file receives nothing. When it gives the terminal back to a program with `ReleaseTerminal` and `RestoreTerminal`, it can erase the last line of the program.
  - `ultraviolet` has no stable version, and its `InsertAbove` loses the last character of a line with the exact width of the window.
- In a window that gets smaller, dale counts again how many lines the live area takes, because the terminal breaks it. In a terminal that cuts and does not break, such as xterm, it can erase a line of a program.

## 6. The measures

The limits of "Stop", "Silent errors" and "Secret" do not change after we see the result. The others are references, because a new part of dale can cost size, memory or time. If a measure passes its reference, look for a clean way to come near it. Do not use a trick that makes the code fragile or the use of dale worse. Between "passes" and "fails", the owner decides.

| Measure | How | Passes | Fails |
|---|---|---|---|
| Stop | 50 cancellations for each system, at different moments, and 20 forced kills of dale | no program alive | 1 alive |
| Silent errors | planted failures that dale is able to know: a program that ends with an error, also in the middle of a `\|`, a value that is invalid or missing, a task that did not run. Counts the ones that end with success | none | 1 |
| Parallel | 20 rounds of real tasks against a fixed limit of 4, already with history | never uses swap, and takes up to 1.3 times when everything fits | uses swap more times, or passes 2 times |
| Start | `dale --help` on a Mac with Apple Silicon | up to 50 ms | more than 200 ms |
| Weight | memory of dale and of the guardian while a program runs, CPU of dale in that time, and size of the binary | up to 20 MB, less than 1% of a core, up to 10 MB | the double of one of them |
| Weak machine | all the tests on a Linux with 256 MB and half a core | they pass | one fails |
| Speed | empty task, list of 100 tasks, 8 tasks in parallel and output of 100 thousand lines, against make, just, Taskfile, Bash and zx | does not get 20% slower than in the previous version | gets slower |
| Secret | search for the value in all the output of dale, in all the tests | never | 1 time |
| An AI writes | one Claude model and two of other companies, 10 tasks, only with the documentation, one try | 8 of 10 in each one | fewer than 6 in one |
| An AI fixes | the same models receive only the output of 10 failures | right line and cause in 27 of 30 | fewer than 21 |
| A person understands | 5 people who never saw dale: "what runs, and what happens if it fails?" | more right answers than with the original, without taking longer | fewer right answers |

- "Weight", "Weak machine" and "Speed" are measured at the end of each version of the roadmap, with nothing else running on the computer, because another program changes the number. The website shows the result with the machine, the versions and the script, and also where dale loses.
- The tests that run tasks in parallel give dale a fixed computer (`schedule.Fixed`), because `DALE_RESOURCES=off` still limits to one task for each core. The website test builds dale with the tag `docstest` for this.
- The website test (`internal/docstest`) runs only on macOS and Linux. It copies itself with the name of other programs, such as `kubectl.exe`, and so Windows Defender puts the program of the test in quarantine.
- On macOS, 0.1.2 passes the reference of "Speed" in each task that starts one short program: the empty task takes 9.6 ms, against 6.9 ms in 0.1.1. dale waits about 2.7 ms for the sign of the guardian, because a Ctrl-C at its birth can end it, as [3.2](#32-on-each-system) says. The cost stays, because without the wait dale loses a guardian under load, and a `kill -9` of dale then leaves the programs alive. [The roadmap of 0.1.3](roadmap/0.1.3.md) has a design without the wait.
- If "Stop" fails on a system, that system does not go out in 0.1.
- If "Parallel" fails, a limit for each core comes back.
- If "Silent errors" fails, the version does not go out, because dale exists to never hide a failure.
- "Silent errors" does not count a program that says that it worked and did not do the work, such as a `curl` without `--fail` that saves the error page. dale does not know the options of the programs, because that list would have no end.
- The last three need a dale that runs, so they apply after 0.1.

## 7. Symptom and where to look

Start with the file of the row, and run its test with `go test ./<package> -run <test>`.

| What the person sees | Where to look | The test that proves the rule |
|---|---|---|
| a secret on the screen | `internal/terminal/mask.go`, which hides, and `internal/terminal/lines.go`, which cuts the output into lines | `TestSecretIsHiddenWhereverTheProgramCutsIt`, in `internal/terminal` |
| a secret on the screen with the escapes of a URL, of JSON or of XML | `internal/terminal/escapes.go` | `TestASecretIsHiddenInTheEscapesOfARealProgram`, in `internal/terminal` |
| a secret on the screen in base64 or in hexadecimal | `internal/terminal/encoded.go` | `TestASecretInBase64OrHexIsHiddenAtAnyWidthOfTheLines`, in `internal/terminal` |
| `***` in a word of dale or of `tasks.dale` | the code that makes the text: a word is `Outside` and not `Say` or `FromFile` ([Where a text comes from](#21-where-a-text-comes-from)) | `TestAShortSecretChangesNoTextOfDale`, in `cmd/dale` |
| the `tasks.dale` of another folder runs, or none is found | `internal/system/root.go` | `TestATasksDaleThatCannotBeUsedNeverGivesWayToTheOneAbove`, in `cmd/dale` |
| a Ctrl-C or a `timeout` does not end a step | `internal/engine/run/wait.go` | `TestOnlyWaitGoWaits`, in `internal/engine/run` |
| code 0 with an output that was not written | `withOutput`, in `cmd/dale/main.go`, and `keepFailure`, in `internal/terminal/common.go` | `TestAnOutputThatCannotBeWrittenIsAnErrorAndStopsTheCall`, in `cmd/dale` |
| a program alive after the end of the task | `internal/engine/process/tree_unix.go`; on Windows, `internal/engine/process/job_windows.go` | `TestNoServerIsLeft`, in `internal/engine/process`; on Windows, `TestNoServerIsLeftAtTheEndOfTheTask` |
| a program alive after a `kill -9` of dale | `internal/engine/process/guardian_unix.go`; for a program that did not even run, `killPaused`, in `internal/engine/process/spawn_darwin.go`; on Windows, `internal/engine/process/job_windows.go` | `TestDaleKilledByForceLeavesNothing`, in `internal/engine/process` |
| a parallel task waits too long, or starts when it does not fit | `Decide`, in `internal/engine/schedule/schedule.go` | `TestEachWaitSaysItsReason`, in `internal/engine/schedule` |
| `first run` in every call, or the warning [warn-cache] | `openStore`, in `cmd/dale/project.go`, and `internal/engine/schedule/history.go` | `TestACallWithoutACacheFolderWorksAndSaysItOnceOnlyIfItChangesTheRun`, in `cmd/dale` |
| `--dry-run` does not show a step, or the error [unknown-step] | `internal/engine/plan/reach.go`, which decides what can run, `internal/engine/plan/show.go` and `internal/engine/plan/programs.go` | `TestEachStepThatAPersonApprovesInADryRunIsAStepThatRuns`, in `cmd/dale` |
| a question comes at the wrong time, or not at all | when: `internal/engine/plan/reach.go` and `internal/engine/plan/questions.go`; the question itself: `internal/engine/run/ask.go` | `TestAQuestionComesAtItsLineOrAtTheStart` and `TestNothingBelowAQuestionRunsWithoutAYes`, in `cmd/dale` |
| a call needs a variable of the environment too early, too late or not at all | which ones: `connect`, in `internal/language/check/graph.go`; when: `look`, in `internal/engine/plan/questions.go`; at its line: `declare`, in `internal/engine/run/command.go` | `TestAVariableOfAnIfStopsTheCallBeforeTheStartIfItsLineSurelyRuns` and `TestAFunctionGetsAVariableThatALineOfItsCallerGives`, in `cmd/dale` |
| the lines of a task run in the wrong order | `perform`, in `internal/engine/run/task.go` | `TestARandomFileRunsInTheWrittenOrderAndNothingBelowAQuestionRunsWithoutAYes`, in `internal/engine/run` |
| `is not installed` for a program that exists | `LookPath`, in `internal/system/path_list.go`, and `Require`, in `internal/engine/plan/programs.go` | `TestAProgramIsFoundInPathAndNeverInTheCurrentFolder`, in `internal/system` |
| an error of the check that is missing, is extra or points to the wrong place | `internal/language/check`; the text is in `internal/diagnostic/table.go` | `TestEachMistakeHasItsErrorInItsPlace`, in `internal/language/check` |
| `did you mean` with the wrong word | `internal/diagnostic/nearest.go` | `TestNearestFindsATypingMistakeAndNothingElse`, in `internal/diagnostic` |
| a rest of the live line on the screen, or a cut line | `internal/terminal/live.go` | `TestNarrowerWindowLeavesNothingOfTheLiveLine` and `TestTwentyThousandFastLinesStayWholeAndInOrder`, in `internal/terminal` |
| the wrong exit code | `code`, in `internal/engine/run/run.go`; after a signal, `stoppedBy`, in `cmd/dale/main.go` | `TestACleanupThatFailsGivesItsCodeOnlyWhenTheTaskWorked` and `TestTheResultNamesTheSignalThatStoppedDale`, in `cmd/dale` |
| the `on exit` did not run, or stopped in the middle | `cleanUp`, in `internal/engine/run/steps.go` | `TestACtrlCDuringOnExitDoesNotCutTheCleaning`, in `cmd/dale` |
| a slow `--check` in a large file | `internal/language/check/state.go` | `TestAFileWithTwiceTheTasksCostsAboutTwiceTheMemory`, in `internal/language/check` |

## 8. A release

The steps to change the number and to write the post are in [website/README.md](../website/README.md#versions).

### 8.1 How the packages are built

The pipeline builds the packages, in `.github/workflows/ci.yml`. No package of a release comes from the computer of a person.

1. The jobs `test`, `lint`, `website` and `extensions` run all the checks, each on its own machine.
2. At the same time, the job `package` builds the programs on another machine. Only `release` and `deploy` publish something, and they wait for all the other jobs. `package` runs no test, no tool and no npm there, and takes no cache of another job. The reason: a tool or a test could change the program.
3. It builds each program for macOS, Linux and Windows, on amd64 and arm64, without cgo and without the paths of the machine.
4. It compares the modules inside the programs with `.github/shipped-modules.txt`. A module that is not in this list stops the release.
5. The job `package-extensions` packs the editor extensions on another machine, because that one needs npm. The release takes only two files from it, by name, and writes their checksums itself.
6. For a tag, the job `release` checks the checksums that the two jobs gave. It also checks that the tag is the version that `dale --version` shows, and then publishes. The release becomes the latest one, which the install scripts take, only if no other published release has a higher version. A tag whose pipeline failed does not count. One release runs at a time, and the others wait. `website/scripts/publish-release.test.mjs` runs this step with other releases.
7. The website also needs npm. So before the job `deploy` publishes it, it compares `install.sh` and `install.ps1` of the website with the ones of the commit.

### 8.2 What to try by hand

The pipeline runs only on Ubuntu. Try this with the finished program before a release, on each system. Somebody who did not write the code also tries to break it.

**On all the systems:**

1. Run `go test -count=1 ./...`, with `-race` where Go has it.
2. Press Ctrl-C in a real terminal: once, three times, during an `on exit` and during a large `glob`.
3. Write the output to a full disk.
4. Ask `exists` in a folder without permission.
5. Run `dale fuzz` on one of the systems. If a test writes a case in `testdata/fuzz`, fix the defect and keep the case.

**On macOS:**

1. Ask `exists` in a folder that the privacy of the system protects, such as `~/Documents` without permission for the terminal.
2. Search for the `tasks.dale` from `/tmp` and from the folder of another user.
3. Run `TestNoServerIsLeft` 40 times.

**On Linux:**

1. Run the tests as a common user and as root.
2. As root in a container, run dale in a mounted folder of another user.
3. Read a file of `/proc`, because the system gives its size as 0.
4. Kill dale with `kill -9` at different moments, and look for a program that is still alive.

**On Windows:**

1. Give `NUL`, `CON` and a named pipe to `stdin file`.
2. Search for the `tasks.dale` in a folder of the user, in one that an administrator made, on a FAT disk and on a network folder.
3. Use as a common user a project that an administrator cloned.
4. Search with a `glob` for a name of 300 letters.
5. Press Ctrl-C and Ctrl-Break in a real console, and close its window.
6. Run a task with `run winget --version`, because `winget` is an alias of the Microsoft Store and no common file. Do it alone, with `quiet` and with a Ctrl-C.
7. Run `install.ps1` in PowerShell 5.1 with another `dale.exe` in a folder of the `PATH` of the computer. It must name the other one. Without the other, it must not.

## Sources

- [ResourceManager.java](https://github.com/bazelbuild/bazel/blob/master/src/main/java/com/google/devtools/build/lib/actions/ResourceManager.java) of Bazel and [scheduler.rs](https://github.com/facebook/buck2/blob/main/app/buck2_resource_control/src/scheduler.rs) of Buck2, for the numbers of section 4.
- [Job Objects](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects), for Windows.
- [cgroup v2](https://docs.kernel.org/admin-guide/cgroup-v2.html) and [PSI](https://docs.kernel.org/accounting/psi.html), for Linux.
