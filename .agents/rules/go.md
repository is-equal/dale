---
paths:
  - "**/*.go"
trigger: model_decision
description: How the Go code of dale plugs parts together and uses interfaces, options, memory, goroutines and locks, and how to measure an optimization. Apply when you write, change or optimize Go code.
---

# Go rules

These rules add to `principles.md`. The letters in parentheses name the source. (P) is a rule of
this project without an outside source.

## Parts and dependencies

1. Use the language first, then the standard library, then a library that `go.mod` has. Write your
   own code last, because the standard tools are tested and known (G).
2. Give a part what it needs through its constructor, its parameters or its fields: the clock, the
   screen, the machine, the programs, the files. A test can then give its own (B).
3. Connect the parts by hand, only in `cmd/dale`. Do not add a dependency-injection library,
   because it pays off only with a large graph of parts (W).
4. Do not keep a package variable that changes, because two tests or two callers then affect each
   other. A fixed table or an error value is fine (B).
5. Add a new behavior to the table or the interface that exists. Do not use the package `plugin`,
   because it does not work on Windows (L).
6. Write an interface only for a second implementation, or for a fake that `testing.md` allows. Keep
   it small, in the package that uses it. The package that implements it can own it only if it has
   several implementations, as `terminal.Screen` does (C, B).
7. Do no work in `init()`, and no I/O in a package variable, because each dale, guardian and copy
   pays for it at its start. If only some runs need a value, such as a compiled regular
   expression, use `sync.OnceValue`. `GODEBUG=inittrace=1` shows the cost of each package (R).
8. Use plain parameters for required values, and an options struct for optional ones. Use Functional
   Options only if most callers set none, the options are many, and callers need different ones,
   because they need much more code (B, D). They also help if a zero value must differ from "not
   set" (D).

## Values and memory

1. Choose a value or a pointer by meaning: a pointer if the method changes the value, or if the type
   has a lock and must not be copied. Do not pass a pointer only to save a few bytes (C), because the
   value can then move to the heap (H).
2. In the path of the output of a program, read into one buffer and pass it on. Do not collect the
   whole output, because its size has no limit. Copy the bytes that you keep (P).
3. Give `make` a size if you know it. Do not guess one, because a wrong size wastes memory (B).

## Errors

1. Return an error for "I could not know", because a bool or a zero value hides it (P).
2. Add context with `%w`, and compare with `errors.Is` and `errors.As` (B). If an error does not matter, write `_ =` and
   the reason (P).
3. Make a wrong use impossible to compile, with a type or a constructor, before you write a comment that asks for care (P).

## Optimization

1. Before you optimize, take a profile of the real scenario, and change only what it shows, because a
   guess can add code and no speed (S, H). After the change, take the same profile again.
2. Name a cause only if a tool shows it, and never guess. If no tool shows it, say that the cause is not
   known. Choose the tool by the question (N):

   | Question | Tool |
   |---|---|
   | Which function uses the CPU? | CPU profile, with `go tool pprof -top -cum` and `-peek` |
   | Which code asks for memory? | `allocs` profile |
   | What stays in memory? | `heap` profile |
   | Where does dale wait, for a lock, a goroutine or the system? | `runtime/trace`, `block` and `mutex` profiles |
   | What does each package cost at the start? | `GODEBUG=inittrace=1` |
   | Why does a value go to the heap? | `go build -gcflags=-m` |
   | Is the difference real? | `b.Loop` with `-count=10`, or the two binaries in turns |
3. A profile shows where the cost is, not how large the gain is. Also compare the old and the new binary:
   time, CPU and peak memory, one run of each in turns, with the median (P).
4. The CPU profile takes 100 samples per second, so a run of a few milliseconds gives almost none. Join
   the profiles of many runs, or write a benchmark with `b.Loop` (T).
5. A profile sees only dale. Measure the programs that it starts, and the guardian, apart (P).
6. Do not leave the profiler in dale. Add it to a copy of `main.go` outside the project, and build with
   `go build -overlay` (P).
7. Keep a change only if the gain is larger than the noise and worth its code. Write the numbers in the
   report, also when you drop the change (P).

## Goroutines and locks

1. Write a synchronous function, and let the caller add the goroutine (C). Start one only for work
   that must go on at the same time as other work.
2. Give each goroutine an owner, an end and a limit on how many run. If the end is not clear from the
   code, write it in a comment, because a forgotten goroutine keeps its memory and its files (C).
3. Use a mutex to protect state, and a channel to hand over data or a result, or to signal an end (M).
4. Do not hold a lock during I/O or a wait, because one slow call then stops all the others. If the
   lock exists to put that I/O in order, write the reason in a comment (P).

5. Let each wait end by a cancel or a limit of time, and let only the sender close a channel (P).
6. Say beside a mutex which fields it guards, and never call unknown code while you hold it (P).

## Systems and tests

1. Put the code of one system in a file with a build tag, and keep the same contract in each file. Run `go vet` with the
   `GOOS` of each system, because one computer compiles only its own (P).
2. In a test, use `t.TempDir`, an injected clock or `testing/synctest`. For a rule about any input, write a fuzz test (P).

## References

- (B) Google Go Style, Best Practices: https://google.github.io/styleguide/go/best-practices
- (C) Go Code Review Comments: https://go.dev/wiki/CodeReviewComments
- (D) Dave Cheney, Functional options: https://dave.cheney.net/2014/10/17/functional-options-for-friendly-apis
- (G) Google Go Style Guide, "Least mechanism": https://google.github.io/styleguide/go/guide
- (H) A Guide to the Go Garbage Collector: https://go.dev/doc/gc-guide
- (L) Package plugin, "Warnings": https://pkg.go.dev/plugin
- (M) Go Wiki, Mutex or Channel: https://go.dev/wiki/MutexOrChannel
- (N) Go Diagnostics: https://go.dev/doc/diagnostics
- (R) Package runtime, `inittrace`: https://pkg.go.dev/runtime
- (S) The Go Blog, Profiling Go Programs: https://go.dev/blog/pprof
- (T) The Go Blog, `testing.B.Loop`: https://go.dev/blog/testing-b-loop
- (W) The Go Blog, Wire: https://go.dev/blog/wire
