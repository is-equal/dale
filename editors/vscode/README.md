# dale for VS Code

Write the tasks of your project with colors, completion and explanations.

[dale](https://is-equal.github.io/dale/) is a small language and a task runner, for the commands of your Makefile
and shell scripts. This extension helps you write its `.dale` files. It does not run tasks, and it works without
dale installed.

![A tasks.dale file with colors, and its four tasks in the Outline panel](https://raw.githubusercontent.com/is-equal/dale/main/editors/vscode/images/overview.png)

## What you get

### Complete words and names

Type the start of a word, such as `task` or `file`, and choose it in the list. The Tab key goes from one field to
the next. After `needs`, the list shows the tasks of your project, and after `run`, its functions. Type `@` to see
the built-in values.

![After needs, the list shows the tasks check, lint, publish and test](https://raw.githubusercontent.com/is-equal/dale/main/editors/vscode/images/completion.png)

### Read what a word does

Hold the mouse over a word of the language to read what it does. Over a task or a function, you see its `help` and its
`param` lines.

![Over the name check, its help says: Checks everything, before a commit](https://raw.githubusercontent.com/is-equal/dale/main/editors/vscode/images/hover.png)

### Go to the definition

Hold Cmd (Ctrl on Windows and Linux) and click on a task, a function or a variable to go to its definition. Click on
the path of an `include` to open the file.

### See mistakes in the colors

Your theme chooses the colors. An error is underlined, such as single quotes or a name in the wrong form. After
`run`, the name of a function of your project gets a color, and the name of a program does not.

### Find a task

The Outline panel shows the tasks and the functions of the file, each one with its `help`.

## Format of a .dale file

In `.dale` files, the extension changes these settings of VS Code:

- **Indentation:** 2 spaces. The Tab key writes spaces, and never a tab. Tabs that are already in a file stay.
- **Line end:** a new file uses `\n`, also on Windows.
- **When you save:** VS Code removes the spaces at the end of each line, and ends the file with a line break.
- **Ruler:** a line at column 80.

To change one of them, write it under `"[dale]"` in your settings, because your settings win.

## Install and update

The extension is not in the store. Download
[dale-vscode.vsix](https://github.com/is-equal/dale/releases/latest/download/dale-vscode.vsix), run
`Extensions: Install from VSIX...` in the Command Palette and choose the file. To update, do it again, because
VS Code does not update an extension that came from a file.

## Limits

- The extension also completes words of versions of dale that are not released yet, without saying so. dale tells you
  the version of a word that it does not have yet.
- The list shows the words of the language also where they do not fit, and it does not know your variables.
- It does not find all the uses of a name and does not rename.
- It reads up to 2000 `.dale` files in each open folder, and skips those over 1 MB.

## Learn more

- [Write your first task](https://is-equal.github.io/dale/learn/1/)
- [All the words](https://is-equal.github.io/dale/reference/)
- [Report a problem](https://github.com/is-equal/dale/issues)
- [Install it from the source, or change it](https://github.com/is-equal/dale/blob/main/editors/vscode/CONTRIBUTING.md)
