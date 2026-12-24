# Examples

`.dale` files with the examples of the documentation. Use them to read the language and to test the
VS Code extension.

dale 0.1 is in progress in this repository. `go test ./internal/docstest`, at the root of the project,
runs the examples of the website in the real `dale`, with fake programs. It also checks the `.dale` files
of this folder with `dale --check`. A file with a word of a later version does not get
this check.

| Folder | What it has |
|---|---|
| `tutorial.dale` | the file that the tutorial builds |
| `recipes/` | the recipes |
| `words/` | one file for each word of the language, with the examples of its page |

In a file of `words/`, a name with `-2`, such as `publish-2`, avoids the same name as another example.

## Test the extension

At the root of the project:

```sh
code --extensionDevelopmentPath="$PWD/editors/vscode" examples
```

| Test | File | What happens |
|---|---|---|
| Colors | `tutorial.dale` | every word of the language has a color |
| Color of the options | `words/and-or.dale` | `production` has the same color in the `param` and in the `if` |
| Color of the name after `run` | `recipes/helper-function.dale` | `compose` has a color in `run compose`, and `docker` does not |
| Built-in values | `words/exit-code.dale` | `@exit_code` has its own color and shows an explanation under the mouse |
| Click on the `include` | `recipes/split-file/tasks.dale` | opens `tasks/api.dale` |
| Click on a task of another file | `recipes/split-file/tasks.dale` | `check-api` opens `tasks/api.dale` |
| Click on a function | `recipes/helper-function.dale` | `compose` goes to `function compose` |
| Click on a variable | `recipes/build-arguments.dale` | `pieces` goes to where the list is created |
| Complete | any file | `task`, `param` and `file` appear in the list |

To click, hold Cmd (Ctrl on Windows and Linux).
