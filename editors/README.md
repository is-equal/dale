# The editors

| Folder | What it is |
|---|---|
| [vscode/](vscode/README.md) | the VS Code extension |
| [zed/](zed/README.md) | the Zed extension |
| [tree-sitter-dale/](tree-sitter-dale/README.md) | the grammar that the Zed extension uses |

The readme of each extension is for the person who uses it. To change an extension, read
[vscode/CONTRIBUTING.md](vscode/CONTRIBUTING.md) or [zed/CONTRIBUTING.md](zed/CONTRIBUTING.md).

The two extensions have the same snippets, from `vscode/snippets/dale.json`. The colors have two grammars, because
VS Code reads a TextMate grammar and Zed reads a Tree-sitter grammar.

## Commands

Run them at the root of the project:

| Command | What it does |
|---|---|
| `dale extensions` | tests the VS Code extension and the grammar |
| `dale pack-extensions` | writes the two extensions, to install them on this computer |

`pack-extensions` writes `vscode/dist/dale-vscode.vsix` and the folder `zed/dist`.
