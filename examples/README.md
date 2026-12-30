# Examples

The dale code of the website. Each file is one block of a page, and the page in each language names it:

````mdx
```dale file="words/run/basic-example.dale"
```
````

The build of the website puts the code of the file in the block. So change the code here, and not in the
page. Use the files to read the language and to test the VS Code extension.

| Folder | What it has | What the test demands |
|---|---|---|
| `words/`, `recipes/`, `learn/`, `tutorial.dale` and the other folders | complete examples | `dale --check` accepts the file alone |
| `pieces/` | steps without a task around them, and code that needs other code of its page | the test of its page, which puts it inside a task or adds the tasks of the page |
| `wrong/` | the mistakes of the column "This does not work" | `dale --check` refuses it with an error, inside a task if it has none. A hang or a crash of dale fails |
| `calls/` | a call of dale on the command line, such as `$ dale greet name=Ana`, in a column "This does not work" or "This works" | the test of its page runs the wrong call and compares its error with the terminal block below it |

A folder below them has the path of the page, with `words/` for `reference/`. A file has the name of its
section. A mistake that dale finds only when the task runs is in `pieces/`, because `dale --check`
accepts it. A call is in `calls/`, because it is no dale code, and dale refuses it whatever its mistake is.
Each block has its own file, so two blocks never name the same file.

A file that another file includes, such as `words/include/tasks/web.dale`, has no page. It is checked
together with the file that includes it. A file of `pieces/`, `wrong/` or `calls/` includes from the folder
of the complete examples of its page, for example `words/include/` for `pieces/words/include/`.

`go test ./internal/docstest`, at the root of the project, runs the examples of the website in the real
`dale`, with fake programs, and checks each folder as the table says. A file with a word of a later
version does not get this check. `npm run examples`, in `website/`, checks that a page names each file and
that each name of a page is a file.

## Test the extension

At the root of the project:

```sh
code --extensionDevelopmentPath="$PWD/editors/vscode" examples
```

| Test | File | What happens |
|---|---|---|
| Colors | `tutorial.dale` | every word of the language has a color |
| Color of the options | `words/and-or/basic-example.dale` | `production` has the same color in the `param` and in the `if` |
| Color of the name after `run` | `recipes/reuse-steps/example.dale` | `compose` has a color in `run compose`, and `docker` does not |
| Built-in values | `words/exit-code/exit-code-command.dale` | `@exit_code` has its own color and shows an explanation under the mouse |
| Click on the `include` | `recipes/split-file/tasks.dale` | opens `tasks/api.dale` |
| Click on a task of another file | `recipes/split-file/tasks.dale` | `check-api` opens `tasks/api.dale` |
| Click on a function | `recipes/reuse-steps/example.dale` | `compose` goes to `function compose` |
| Click on a variable | `recipes/build-options/example.dale` | `pieces` goes to where the list is created |
| Complete | any file | `task`, `param` and `file` appear in the list |

To click, hold Cmd (Ctrl on Windows and Linux).
