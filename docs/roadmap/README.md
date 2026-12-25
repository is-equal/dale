# The work of each version

What is left before the release of each version. The goal and what comes in each one are in [versions.mjs](../../website/src/versions.mjs).

| Version | What is left |
|---|---|
| 0.1 | [0.1.md](0.1.md) |
| 0.2 | [0.2.md](0.2.md) |
| 0.3 | [0.3.md](0.3.md) |
| 0.4 | [0.4.md](0.4.md) |

Remove finished work from the file, in the same commit as the code. Remove the file in the commit that releases the version, because a plan without an end gets old.

Who does a piece of work reads three things: the piece, the rules that it names in [language.md](../language.md) and the part of the code in [architecture.md](../architecture.md).

## Rules for every piece

1. Code, names, tests and messages are in English. Follow `.claude/rules/`.
2. Write the test first, through the public interface. The name of the test is the rule, in a sentence. No test uses `sleep`, because the clock comes from outside.
3. The approved dependencies are in the parts of the project, in [CLAUDE.md](../../CLAUDE.md#project). Any other one needs the owner.
4. The programs of the tests are fake: the test binary itself, with another name and an internal argument.
5. **Done** means: the check commands of [CLAUDE.md](../../CLAUDE.md#checks) pass, and the page of the website is still correct.
6. A word of another version gives the error [too-early], and never half of a behavior.

## When a version closes

The [tasks.dale](../../tasks.dale) of the root runs the commands of this project, because who builds dale needs to feel what it lacks.

1. A version closes only after `tasks.dale` uses its new words where they make the file better.
2. A word that `tasks.dale` lacks is a candidate for the roadmap.

## Other editors, without a version

These are ideas for after 0.1. Each one adds a technology, so ask the owner before you start.

| Idea | What it gives | Cost |
|---|---|---|
| A Tree-sitter grammar | colors and the outline in Zed. Neovim and Helix use the same type of grammar | each new word goes in two grammars, because VS Code uses another type |
| A language server, such as `dale lsp` | the errors of dale while a person writes, completion, explanations and definitions, in each editor with LSP. The VS Code extension can use it in place of its own code | a new part of dale, and a small extension in Rust for Zed |

## The three systems

Prove on macOS, Linux and Windows each piece that touches processes, files or the terminal. While one system is missing:

1. The piece compiles for all three: `GOOS=linux go vet ./...` and `GOOS=windows go vet ./...`.
2. It stays in "Still to prove", in the file of the version. The version is not released with this mark.
