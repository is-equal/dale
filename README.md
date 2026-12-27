<img src="website/public/logo.svg" alt="" width="96">

# dale

dale is a small language and a task runner, for the commands of your Makefile and shell scripts. It runs on macOS, Linux and Windows.

**Version 0.1 is released. The language can still change before 1.0.**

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
- **It checks before it runs.** A wrong name, a wrong value or a missing program shows before the first command. A program that is only inside an `if` can still be missing halfway.
- **It stops what it started.** The programs that a task left in its group end with the task, also after a `kill -9` of dale.
- **It shows all the failures.** In a `needs parallel`, the other tasks run to their end, and the end shows each failure with its output.
- **It hides a secret** in its own messages and in the output that goes through dale, also in base64 or inside a JSON. In a plain `run`, the program writes straight to the terminal, and dale cannot hide it there.

## When another tool is better

- dale does not skip a build that did not change. Make and Task do.
- For very short tasks, Make and Bash start faster.
- dale is in its first version, and its language can still change. If you need a stable one, choose another tool.

The website has the [measures, also where dale loses](https://is-equal.github.io/dale/speed/), and the [comparison with other tools](https://is-equal.github.io/dale/compare/).

## Install

On macOS and Linux:

```sh
curl -fsSL https://is-equal.github.io/dale/install.sh | sh
```

On Windows, in PowerShell:

```powershell
irm https://is-equal.github.io/dale/install.ps1 | iex
```

The page [Install](https://is-equal.github.io/dale/install/) has the other ways. The programs are in the [latest release](https://github.com/is-equal/dale/releases/latest). Then [write your first task](https://is-equal.github.io/dale/learn/1/).

### Build from the source

You need the version of Go that `go.mod` names. In a clone of this repository, run:

```sh
go build ./cmd/dale
./dale --help
```

This lists the tasks of dale itself, from [tasks.dale](tasks.dale).

## Where to go

| You want to | Open |
|---|---|
| learn and use dale | [the website](https://is-equal.github.io/dale/), in English, Portuguese and Spanish |
| change dale | [CONTRIBUTING.md](CONTRIBUTING.md) |
| report a vulnerability | [SECURITY.md](SECURITY.md) |
| repeat the measures | [bench/](bench/README.md) |
| color `.dale` files in VS Code | [editors/vscode/](editors/vscode/README.md) |
| color `.dale` files in Zed | [editors/zed/](editors/zed/README.md) |

## License

[MIT](LICENSE)
