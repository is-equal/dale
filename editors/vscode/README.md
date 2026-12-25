# dale in VS Code

It colors `.dale` files, folds the `{ }` blocks, comments with `#`, completes words and names,
explains what is under the mouse, opens the file of an `include` and goes to the definition of a task,
function or variable. It has no dependencies.

## Install it from this folder

1. Open the Command Palette with Cmd+Shift+P (Ctrl+Shift+P on Windows and Linux).
2. Run `Developer: Install Extension from Location...` and choose the folder `editors/vscode`.

VS Code uses the folder itself and makes no copy. After you change the extension, run `Developer: Reload Window`
to see the change. If you move or delete the folder, the extension stops.

## Try it without installing

At the root of the project:

```sh
code --extensionDevelopmentPath="$PWD/editors/vscode" .
```

A new window of VS Code opens with the extension on. Open a `.dale` file in it.

## Colors

The extension tells the role of each word, and the theme of VS Code chooses the color. Some themes use the
same color for two roles.

| Role | Example |
|---|---|
| Structure | `task`, `function`, `param`, `env`, `include`, `help` |
| Flow and execution | `if`, `for`, `skip`, `needs`, `lock`, `run`, `check`, `spawn`, `wait`, `stdin`, `stdout`, `fail`, `on error`, `is`, `<`, `>=`, `download`, `request` and the lines of their block, such as `header` and `retry` |
| Built-in action | `file … exists`, `text … find`, `list … add`, `json … get`, `version … bump`, `response … status`, `print` |
| Name of a task or function | `publish` |
| Type | `text`, `number`, `version`, `json`, `secret`, `list of` |
| Option and name of a lock | `staging or production`, `yes or no`, `lock database`, `nil`, the method in `request GET` |
| Math | `+`, `-`, `*`, `/`, `%`, `^` after `name =` or in a comparison |
| Text and pattern | `"text"`, `"""several lines"""`, `/^v[0-9]+/` after `find`, `extract`, `matches` or `replace` |
| Error | `'text'`, because dale has no single quotes, and a name in the wrong form, such as `param webPort`, `task Build` or `@x = 1`, and a word of dale as the name of a value, such as `param env` or `version = 1`, and a method that does not exist, such as `request get` |
| Value | `target`, `${target}` |
| Field of `json { }`, `form { }`, `query { }` and `header { }` | `port` in `port = 3000`, with the color of the keys of a JSON file |
| Built-in value | every name with `@`, such as `@root`, `@args` and `${@output}` |
| External command | `docker push --tag`, without a color |

The action `delete` is in bold, because it deletes, and an error is underlined. If you have your own
`textMateRules` in the settings of VS Code, they replace these.

The name after `run` or `check` gets a color only if the project has a `function` with that name. Without the
color, the name is of a program or it is wrong. The values of the call, such as `target=staging`, follow the same rule.

The options of an input, such as `staging or production`, have their own color. In a question, as in
`env is production`, the word gets this color only if it is in the list of the input. In `@system is macos`,
the list is `macos`, `linux` and `windows`. In `@system_arch is amd64`, it is the list of the architectures.
After `@system_name is`, any name gets the color, because this list is open. Without the color, check that the name is right.

## Built-in values

What starts with `@` comes from dale, and a name without `@` is yours. Hold the mouse over a built-in
value to read the explanation.

| Name | What it is | Where it exists |
|---|---|---|
| `@root` | the path of the main folder of the project | everywhere |
| `@home` | the path of the folder of the user | everywhere |
| `@system_temp` | the path of the temporary folder of the computer | everywhere |
| `@system_cache` | the path of the folder where programs keep their cache | everywhere |
| `@system` | the system that the task runs on: `macos`, `linux` or `windows` | everywhere |
| `@system_arch` | the type of processor, such as `amd64` or `arm64` | everywhere |
| `@system_name` | the name of the system, such as `ubuntu` or `alpine` | everywhere |
| `@system_version` | the version of the system, such as `24.04` | everywhere |
| `@args` | what the person types after `--` | in a task or function |
| `@output` | the answer of the command | in the block of that command |
| `@pipe` | what another program or a file gives to dale | in `stdin` or after `name =`, in a task or function |
| `@exit_code` | the exit code of the task, or of the command that failed | in `on exit`, or in `on error` |
| `@status` | the code that the server answered | in the `on error` of a `download` or a `request` |

## Complete words

Type the start of a word, such as `task` or `file`, and choose in the list. The text comes in with the
format ready, and the Tab key goes from one field to the next. If the list does not open, use
Ctrl+Space.

After `needs`, the list also shows the tasks of the project, and after `run` or `check`, the
functions. Those of the open file come first. After `request` or `method`, it shows the methods.

A built-in value comes in with the form that the place needs: `${@root}` in a command or a text, and `@root`
everywhere else. Type `@` to see them all. Inside quotes, the list opens only with `@`, `${` or
Ctrl+Space.

The words of the language appear in any place of the file, even where they do not fit. The list does not
know the names of your inputs and variables.

## See the tasks and the explanations

The Outline panel and the path at the top of the editor show the tasks and functions of the
file, with the sentence of the `help`.

Hold the mouse over the name of a task or function to see its `help` and its inputs. Over a
word of the language, over the `=` or over `${name}`, a sentence tells what it does.

## Open the file of an include

Hold Cmd (Ctrl on Windows and Linux) and click on the path. The path starts at the root of the project, and
not at the folder of the open file. The root is the nearest folder, from there up, that has a
`tasks.dale`. If none has one, the root is the folder open in VS Code. The path uses `/`, also on
Windows. A path without a link has a `\`, does not exist or is outside the project.

## Go to the definition

Hold Cmd (Ctrl on Windows and Linux) and click on the name after `run`, `check` or `needs`, or
on a line of `needs parallel`. The extension looks first in the open file and then in the other
`.dale` files of the project. After `run` or `check`, it looks only for functions: in `run test`, `test` is a
program, even if a task with that name exists.

A variable also has a link: `${target}` in a text or a command, and the name alone everywhere else, as in
`if watch`. The extension looks in the same task, then at the top of the file and last at the top of the
other files. If the task changes the value, the link goes to the last change before that point.

## Limits

- The extension reads up to 2000 `.dale` files for each open folder and skips those over 1 MB, because it
  looks for names in all of them.
- It does not find all the uses of a name, and does not change a name in all the places. Because it does not read
  the whole language, it does not know which files form a project, and the rename could change the wrong file.

## Test the code

In the folder `editors/vscode`, with the Node of `website/.nvmrc`:

```sh
node --test
```

You do not need to install anything. The color tests use the packages of `website/` and are skipped without them.

## When the language changes

Change these files together with the documentation:

| File | What it has |
|---|---|
| `syntaxes/dale.tmLanguage.json` | the colors |
| `snippets/dale.json` | the words to complete |
| `src/words.js` | the sentence of each word, taken from the `description` of the page in English |
| `src/built-ins.js` | the explanation of the built-in values |
