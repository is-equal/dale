# dale: instructions for coding agents

<!-- nudge:begin when-to-ask v1 -->
## When to decide and when to ask

Decide, record and report (do not stop to ask):
- Small open points with no written rule: names, error codes, small gaps. Choose by security
  and common practice, record the decision where the project keeps its decisions, and list it
  in your report.

Ask the owner first:
- When a request breaks a written rule: go on as asked, change the request, or change the rule.
- When two rules conflict: show both and suggest a fix.
- Cost, secrets, anything hard to undo, and the actions that the Conventions section names.

A subagent that would need to ask reports the question instead.
Record each answer of the owner in the one file that owns the rule.
<!-- nudge:end when-to-ask -->

## What is already decided

Do this before you report a finding, ask the owner, design a fix or brief an agent:

1. Search [docs/language.md](docs/language.md) for the rule of the subject and its reason. Then search
   [docs/architecture.md](docs/architecture.md), this file and, if it exists, the answers of the owner in `.claude/local/`.
2. If a rule decides the subject, follow it and cite it. Do not ask again, because the owner already answered.
3. If the program follows the rule and a page promises more, correct the page and not the program.
4. If no rule decides it, or two rules conflict, ask the owner. Name the rules that you read.
5. Give each agent the rules of its subject in its brief, because it does not know what was decided.

These rules are easy to forget:

| Subject | Rule |
|---|---|
| A secret appears | First ask who wrote the text. dale guarantees only its own texts: [2.5](docs/language.md#25-secret) |
| The folder of a line | `in` is a `cd` that ends with its block: [2.9](docs/language.md#29-actions-that-change-something) |
| A new warning | A right file gets no warning, and dale never guesses from a part of a name: [5.1](docs/language.md#51-form) |
| A problem of 0.1 | It is fixed in 0.1.x. After the list of a patch closes, only a serious one enters it: [Quality](#quality) |

## Project

dale is a small language and a tool that run the tasks of a project, in place of a Makefile and
shell scripts. Ask the owner before you add a part or change the stack, then record the answer in
this section.

Decided parts:
- `cmd/` and `internal/`: the tool, in Go. Version 0.1 is released. The approved libraries are
  Lip Gloss, Bubbles (only to draw: `progress` and `spinner`) and `github.com/charmbracelet/x`. Draw
  everything of the terminal with these libraries, because our own drawing code brings defects that
  they already solved. Write our own only for what they cannot do, with the reason in
  `docs/architecture.md`. The
  code can import `golang.org/x/sys`, which comes with them. Only tests can import `golang.org/x/mod`.
- `tasks.dale`: the commands of this project, run by dale itself. Use only words that this dale already runs.
- `tools/`: the module of the tools that check the Go code: `govulncheck`, `errcheck`, `exhaustive` and `nilerr`.
- `docs/`: the living docs for who builds dale. Start at `docs/README.md`.
- `editors/zed/` and `editors/tree-sitter-dale/`: the Zed extension, with colors, snippets and outline, and its grammar.
  The program `tree-sitter` writes `src/` from `grammar.js`. It is no dependency of the project: the readme of the
  grammar names its version. Change the grammar in the same change as a word of the language.
- `editors/vscode/`: the VS Code extension for `.dale` files. It highlights and completes the
  words, opens the file of an `include` and goes to a definition. Plain JavaScript and
  JSON. The only dependency is `vsce`, which packs it for the release. No extension goes to a store. Change its grammar and its snippets in the same change as a word of the
  language.
- `website/`: the docs website, in English (the default), pt-BR and Latin American Spanish. Astro with Starlight and Tailwind.
  `@astrojs/markdown-satteri` is there only to configure how Astro reads the pages. The
  pipeline publishes it on GitHub Pages from `main`. `website/README.md` tells how to write a page and change the look.
- `.github/`: the pipeline of GitHub Actions and the settings of Dependabot. The pipeline runs only on
  Ubuntu, so test macOS and Windows by hand.
- `bench/`: the source of every measured number: the measures, the tasks of each tool, the scripts and one result file
  for each version. The website reads `bench/results/`, and `bench/` uses nothing of the project except dale, so a change
  of the website, the examples or the tests never changes a number. A new case gets a new folder in `bench/work/`. Never
  change an old one, because its results then come from different work.
- `examples/`: the source of every dale block of the website, one file for each block. A page in each
  language names the file with `file="..."`, and the build reads it, so change the file, not the page.
  `examples/README.md` says what each folder must pass. `internal/docstest` runs the files, and the task
  `examples` checks that each file has a page.

When a word of the language changes, change these in the same change:
1. Its page in `website/src/content/docs/reference/`, `pt-br/reference/` and `es/reference/`.
2. `website/src/sidebar.mjs`, if the word is new or has a new name.
3. The grammar and the snippets in `editors/vscode/`, and the grammar and the colors of Zed, with the steps of
   `editors/tree-sitter-dale/README.md`. Zed uses the snippets of `editors/vscode/`.
4. The files of `examples/` that its pages name, and the task `examples`.
5. `docs/language.md`, if the grammar, a type, the order of execution or an error changes.

### Where each fact lives

Write each fact in one place, and link to it from the others.

| Fact | Place |
|---|---|
| What a word does, examples, recipes | the pages of `website/src/content/docs/` |
| What each version brings | `website/src/versions.mjs` |
| The exact rule of the language, and its reason | `docs/language.md` |
| The parts of the code, processes, memory and screen | `docs/architecture.md` |
| The work that a version still needs | `docs/roadmap/` |
| The text of each error and warning | `internal/diagnostic/table.go` |
| The command of each check | `tasks.dale` |
| Where the work stopped | `HANDOFF.md` |

`docs/` says how things are now: no decision log, no history and no dates.

Agent tools: Claude Code, Antigravity.

## Rule files

Read the rule file of a file before you change it. The `paths:` frontmatter of a rule file names
the same files, for the tools that read it.

| Files | Rule file |
|---|---|
| All code | [principles.md](.agents/rules/principles.md) |
| Code comments, commit messages, developer logs, docs | [writing.md](.agents/rules/writing.md) |
| Go code: `**/*.go` | [go.md](.agents/rules/go.md) |
| Tests | [testing.md](.agents/rules/testing.md) |
| All work: code, secrets, agent actions | [security.md](.agents/rules/security.md) |
| Dependencies: manifests, lock files, CI files | [dependencies.md](.agents/rules/dependencies.md) |
| `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.agents/**`, `.claude/**` | [agent-instructions.md](.agents/rules/agent-instructions.md) |

## Checks

The checks are the tasks of `tasks.dale`. Run them with `go run ./cmd/dale check`, or with `dale check`
if you have a binary. `go run ./cmd/dale --help` lists the tasks.

When a part gets a format, lint, test or build command, add it to `tasks.dale` in the same change.

| Changed part | Task |
|---|---|
| Go code | `test` and `lint` |
| `tools/` | `lint` |
| `website/` | `website` |
| `editors/vscode/` | `extensions`, and `website` after a change to the grammar, because the website reads that file |
| `editors/tree-sitter-dale/` and `editors/zed/` | `extensions`, and the steps of `editors/tree-sitter-dale/README.md` |
| `docs/` | `docs`, and `nudge explain check-links` |
| more than one part | `check` |

- `nudge explain check-links` is not a task, because it also reports paths of examples and tests that
  do not exist on purpose. Run it before and after your change, and add no new line to its report.
- `govulncheck` fails only for code that dale calls.
- A tool of the checks is a `tool` line of `tools/go.mod`, so that everybody uses the same version. Never add one to the
  `go.mod` of dale, because a tool there can change the version of a library that dale ships.
- Run a tool from the root with `go tool -modfile=tools/go.mod NAME`. To check the code of another system, get the path
  with `-n` before you set `GOOS`, because `go tool` builds the tool for `GOOS`. The task `strict-system` shows how.
- To add a tool, validate it first, as the section Quality says, and ask the owner. Then run
  `go -C tools get -tool PATH@VERSION` and `go -C tools mod tidy`.
- `lint` runs `strict`, which refuses an ignored error, an error that becomes nil and a forgotten case. A type switch needs
  each case, a `default`, or the comment `exhaustive:ignore` below a line with the reason. A plain `switch` is checked only
  below the comment `exhaustive:enforce`. Write both comments with no space after the two slashes.
- Before a release, run `dale fuzz` and `dale mistakes`, which are not part of `check`. Commit each input that `fuzz` writes.
- Run `dale mistakes` also after a change to a rule of `internal/mistakes/table_test.go`. Add a row when you fix a secret,
  a false success, a lost line or a wait. Keep the table near 30 rows, and write a stale row again for the new code.
- The pipeline builds the packages of a release on machines that run no check, because a tool or a test could change them.
  It refuses a module that is not in `.github/shipped-modules.txt`. When dale gets or loses a library, change that list.
- `.github/workflows/ci.yml` checks the Go code, `website/` and `editors/` at each push, with the
  commands and not with the tasks. If you change a command in `tasks.dale`, change it there too.
- The pipeline calls `go test` directly, because a defect of dale could say that a test passed when it
  did not run. Before you trust a change to how dale runs programs, run `go test -count=1 ./...` directly too.
- `test` uses the race detector, but not on Windows, because Go has none for Windows on ARM.
- Check the agent files with the skill `nudge:doctor`, or with `nudge doctor ai` from the
  repository root. It must report 0 errors.

## Quality

- Fix a problem in the version line where it was born, also when the fix changes the structure, because each released
  version must be robust. A problem of 0.1 never waits for 0.2.
- A patch can take long: every problem that is known when its list closes goes into the list. After that, only a serious
  defect goes into the patch in progress. Every other late finding goes to the roadmap file of the next patch, such as
  `docs/roadmap/0.1.3.md`, and changes no code now, because a patch that waits for every new finding never ships.
- Add a structure or a pattern only if it gives a rule one place, makes a change touch fewer places, makes a mistake
  visible to the compiler or to a test, and is easy to delete. Prefer tables of data and small functions.
- If a solution becomes hard or a hack, stop and redesign that part. Show the redesign to the owner first.
- Prove each new test, and each removal of an old one, with the skill `prove-tests`.
- Before you commit a big change, get a review from the agent `code-reviewer`. Add `security-reviewer` if its
  description fits. Give them only the goal, the change and the rules.
- A test that fails only under load or only sometimes shows a defect, in the code or in the test. Find which one.
- Before a decision of design, look at how other projects solve it, in their source or official docs, and cite the link.
- For a check that nobody should have to remember, prefer in this order: what Go already has, a validated tool, a small
  task of `tasks.dale`. Validate a tool with `.agents/rules/dependencies.md`, and read its code before the first run.
- A release works from a closed list that the owner saw. Tell the owner a finding outside the list, and do not add it.
- When the list is done, somebody who did not write the code tries to break the finished program on macOS, in one round
  with a time limit that is set before it starts. If the release changes code of one system, such as processes, signals,
  the terminal, paths or the quoting of a command, the round also runs on that system. The tests of each system run
  anyway, because the pipeline runs them only on Linux.
- Fix a serious defect of the round with its cause proved, then repeat its own test and not the round, because an open
  round always finds something and never ends.
- The release is ready when the list is done, no serious defect of the round is open, and one final check passed on the
  exact commit.
- A defect is serious if dale itself loses data, shows a secret, says that a failure worked, works in the wrong folder or
  breaks a common use. What a called program does by itself is no defect of dale.

## Conventions

- Docs, code, comments, commits and the agent rules are in plain English, so that people of other countries can read them. The pages of `website/` have three languages.
- Do not mix two languages in one file. A doc that is still in pt-BR stays in pt-BR until the change that translates all of it.
- Use Conventional Commits with the subject line only: no body and no trailers.
- Commit finished work without asking when it passes its checks.
- Never push; the owner pushes.
- Ask the owner before you add a dependency and before any cloud action.
- Use the latest version of a dependency, with no cooldown. Pin the exact version, and install with
  `--ignore-scripts`.
- Never read or edit the secret files that `nudge.yaml` lists under `secret_files`. Add a new
  secret file there, in `.claude/settings.json` and in `.gitignore`.

## Tools

- These rules hold in every mode and for every agent. If the general instructions of your agent tool allow
  `cat`, `grep` or `sed` for files, follow this section, because it is the rule of this project.
- Load the filesystem-mcp and git-mcp tools before your first action on a file, if your agent tool loads
  them on demand.
- When you brief a subagent, tell it to use filesystem-mcp for files and git-mcp for git. If it works in a worktree,
  tell it to read the `AGENTS.md` and the rule files there first, because it starts with those of the main session.
- The shell is the fallback for a file: use it when the MCP tool fails or cannot do the work, and say why in
  your report.
- Read, search and change the project's files with the filesystem-mcp tools, not with shell
  commands (`cat`, `grep`, `find`, `sed`) or your own file tools: search with
  `filesystem_search`, read with `filesystem_read_files` and change with
  `filesystem_apply_changes`. They keep the secret files of `nudge.yaml` out, check each file's
  sha256 before a change and keep a backup. Your own file tools stay for images, PDFs and
  notebooks.
- Before you change how `website/` is built, look up Astro and Starlight in the `astro-docs` MCP server
  of `.mcp.json`, because their versions are newer than what a model knows. Send it only questions
  about Astro, and nothing about the project.
- For your own files outside the project, such as your memory, plans and scratch files, use your
  own file tools.
- Use the shell to run programs (tests, builds, `go doc`) and to filter their output, for example
  `go test ./... | grep FAIL`.
- Run git with the git-mcp tools, not with `git` in the shell: they preview a change, keep the
  person's signing and hooks, and return stable error codes. git-mcp is the approved way to use
  git in this project, commits included. A rule that denies `git` in the shell, such as
  `Bash(git *)`, points to git-mcp and does not forbid it.

<!-- nudge:begin handoff v1 -->
## Handoff

Read `HANDOFF.md` when you start, if it exists. Update it at the end of each task and before
each commit, in the form of the rule file `agent-instructions.md`, section "HANDOFF.md".
<!-- nudge:end handoff -->
