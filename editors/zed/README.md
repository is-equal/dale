# dale for Zed

Colors, snippets with an explanation, outline, matching brackets and indentation for `.dale` files. It is not in the
store of Zed. It does not complete the names of your file, does not go to a definition and shows no errors, because Zed
takes these only from a language server. For the errors, run `dale --check`.

## Install and update

1. Download [dale-zed.zip](https://github.com/is-equal/dale/releases/latest/download/dale-zed.zip) and open it, or use
   this folder. Keep the folder, because Zed uses it and makes no copy.
2. In Zed, open the command palette with Cmd+Shift+P (Ctrl+Shift+P on Windows and Linux).
3. Run `zed: install dev extension` and choose the folder that has `extension.toml`.
4. Wait. The first time, Zed downloads a compiler for the grammar.
5. Open a `.dale` file.

To update, do it again with the new file, because Zed updates only what came from its store.

If it fails, run `zed: open log`. Zed gets the grammar from the repository on GitHub, at the commit of `rev` in
`extension.toml`, so that commit must be there.

## Try a change that is not pushed

1. At the root of the project, run `dale pack-extensions`. It writes a copy in `dist/`, which takes the grammar from this
   computer, at the same `rev`.
2. Install the folder `editors/zed/dist`. If it is already installed, choose `Rebuild` on the extensions page.

## Files

| File | What it has |
|---|---|
| `extension.toml` | the name, the version and the commit of the grammar |
| `languages/dale/highlights.scm` | the color of each part, with the roles of [the VS Code extension](../vscode/CONTRIBUTING.md#the-role-of-each-color) |
| `languages/dale/outline.scm` | the tasks, functions and parameters of the outline |
| `snippets/dale.json` | the forms to complete, a copy of the file of the VS Code extension |
| `languages/dale/config.toml` | the file type, the comment and the brackets |

## When the grammar changes

1. Commit the change of [the grammar](../tree-sitter-dale/README.md).
2. Put the whole sha of that commit in `rev` of `extension.toml`.
3. If a name in the grammar changed, change it in the `.scm` files. At the root of the project, this command shows an
   error for a name that does not exist:

   ```sh
   tree-sitter query -p editors/tree-sitter-dale editors/zed/languages/dale/highlights.scm tasks.dale
   ```
