<img src="website/public/logo.svg" alt="" width="96">

# dale

dale is a small language and a task runner, for the commands of your Makefile and shell scripts. It runs on macOS, Linux and Windows.

**Version 0.1 is in progress. It works, but nothing is released yet.**

```dale
task check {
  help "Checks everything, before a commit"
  needs parallel {
    lint
    test
  }
}

task lint {
  run npm run lint
}

task test {
  run npm test
}

task publish {
  param target: staging or production = staging
  needs check
  confirm "Updates ${target}"
  run docker push registry.example/my-app:${target}
}
```

## What it does

- **It runs as many tasks as fit.** dale starts the tasks that fit in the memory and CPU that are free now, and the others wait. You give no number.
- **It checks before it runs.** A wrong name, a wrong value or a missing program shows before the first command.
- **It stops what it started.** The programs that a task left in its group end with the task, also after a `kill -9` of dale.
- **It shows all the failures.** In a `needs parallel`, the other tasks run to their end, and the end shows each failure with its output.
- **It hides a secret** in its own messages and in the output that goes through dale. In a plain `run`, the program writes straight to the terminal, and dale cannot hide it there.

## When another tool is better

- dale does not skip a build that did not change. Make and Task do.
- For very short tasks, Make and Bash start faster.
- To use a released tool today, choose another one.

The website has the [measures, also where dale loses](https://is-equal.github.io/dale/speed/), and the [comparison with other tools](https://is-equal.github.io/dale/compare/).

## Try it

You need the version of Go that `go.mod` names. In a clone of this repository, run:

```sh
go build ./cmd/dale
./dale --help
```

This lists the tasks of dale itself, from [tasks.dale](tasks.dale). Then [write your first task](https://is-equal.github.io/dale/learn/1/).

## Where to go

| You want to | Open |
|---|---|
| learn and use dale | [the website](https://is-equal.github.io/dale/), in English, Portuguese and Spanish |
| change the code of dale | [docs/](docs/README.md) |
| repeat the measures | [bench/](bench/README.md) |
| color `.dale` files in VS Code | [editors/vscode/](editors/vscode/README.md) |

## License

[MIT](LICENSE)
