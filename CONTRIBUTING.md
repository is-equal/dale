# Contribute to dale

Write code, docs, issues and commits in English. The pages of the website have three languages.

Report a vulnerability in private, as [SECURITY.md](SECURITY.md) says, and not in an issue.

## Prepare

1. Install Go, in the version of `go.mod`.
2. For the website and the editors, install Node, in the version of `.nvmrc`. With nvm, run `nvm install`.
3. For the website, run `npm ci --ignore-scripts` in the folder `website`.
4. For the task `docs`, install [nudge](https://github.com/is-equal/nudge).

## Change

| To change | Read first |
|---|---|
| the language or the program | [docs/](docs/README.md) |
| the website | [website/README.md](website/README.md) |
| the VS Code or the Zed extension | [editors/](editors/README.md) |
| the measures | [bench/README.md](bench/README.md) |

The rules of the code, the tests and the texts are in [.agents/rules/](.agents/rules/principles.md). They are for people
and for AI agents. `.claude/rules` is a link to that folder. On Windows, git makes it only in the developer mode and with
`git config core.symlinks true`. Open an issue before you add a dependency or a word of the language.

## Check

dale runs its own checks. At the root of the project, list the tasks and run the one of the part that you changed:

```sh
go run ./cmd/dale --help
go run ./cmd/dale test
```

[AGENTS.md](AGENTS.md#checks) says which task checks each part. `go run ./cmd/dale check` runs all of them, and needs
everything of "Prepare".

## Commit

Use [Conventional Commits](https://www.conventionalcommits.org/), with only the subject line. For example:
`fix(engine): stop the programs of a task that failed`.
