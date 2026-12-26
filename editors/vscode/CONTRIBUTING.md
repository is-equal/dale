# Work on the VS Code extension

The extension is plain JavaScript and JSON. Its only dependency is `vsce`, the tool of Microsoft that packs it.
`README.md` is the page that people see in VS Code, so this file has what only a developer needs.

## Install it from this folder

1. Open the Command Palette with Cmd+Shift+P (Ctrl+Shift+P on Windows and Linux).
2. Run `Developer: Install Extension from Location...` and choose the folder `editors/vscode`.

VS Code uses the folder itself and makes no copy. After you change the extension, run `Developer: Reload Window`
to see the change. If you move or delete the folder, the extension stops.

To try it without installing, run this at the root of the project:

```sh
code --extensionDevelopmentPath="$PWD/editors/vscode" .
```

## Test the code

In the folder `editors/vscode`, with the Node of `.nvmrc`:

```sh
node --test
```

You do not need to install anything. The color tests use the packages of `website/` and are skipped without them.

## Pack it

The pipeline puts the package in each release, and the extension has the version of dale. To make the package here,
run this at the root of the project:

```sh
dale pack-extensions
code --install-extension editors/vscode/dist/dale-vscode.vsix
```

`.vscodeignore` names the files that stay out of the package.

The `overrides` of `package.json` fix known vulnerabilities; remove them when `vsce` asks for `minimatch` 11.0.8 or
later.

## When the language changes

Change these files together with the documentation:

| File | What it has |
|---|---|
| `syntaxes/dale.tmLanguage.json` | the colors |
| `snippets/dale.json` | the words to complete, here and in Zed |
| `src/words.js` | the sentence of each word, taken from the `description` of the page in English |
| `src/built-ins.js` | the explanation of the built-in values |

## Images

| File | What it is |
|---|---|
| `images/icon.png` | the icon of the store: the letter D of `website/public/favicon.svg`, 256 by 256 pixels |
| `images/file.svg` | the icon of a `.dale` file, a copy of `website/public/favicon.svg` |
| the other PNG files | real pictures of VS Code, with its default dark theme |

The store refuses an SVG image in `README.md` and as its icon. In `README.md`, write the whole `https` address of an
image, because the page of an installed extension does not load a relative path. A new image shows only after the push.

## The role of each color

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

The name after `run` or `check` gets a color only if the project has a `function` with that name. The values of
the call, such as `target=staging`, follow the same rule.

In a question, as in `env is production`, the word gets the color of an option only if it is in the list of the
input. In `@system is macos`, the list is `macos`, `linux` and `windows`. In `@system_arch is amd64`, it is the
list of the architectures. After `@system_name is`, any name gets the color, because this list is open.

## Where a link starts

The path of an `include` starts at the root of the project, and not at the folder of the open file. The root is
the nearest folder, from there up, that has a `tasks.dale`. If none has one, the root is the folder open in VS Code.

For a task or a function, the extension looks first in the open file and then in the other `.dale` files of the
project. For a variable, it looks in the same task, then at the top of the file and last at the top of the other
files. If the task changes the value, the link goes to the last change before that point.
