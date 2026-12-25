# dale for Zed

Colors, outline, matching brackets and indentation for `.dale` files. It is not in the store of Zed.
It has no completion and shows no errors: run `dale --check` for them.

## Install it from this folder

1. In Zed, open the command palette with Cmd+Shift+P (Ctrl+Shift+P on Windows and Linux).
2. Run `zed: install dev extension` and choose the folder `editors/zed`.
3. Wait. The first time, Zed downloads a compiler for the grammar.
4. Open a `.dale` file.

If it fails, run `zed: open log`. Zed gets the grammar from the repository on GitHub, at the commit of `rev` in
`extension.toml`, so that commit must be there.

## Files

| File | What it has |
|---|---|
| `extension.toml` | the name, the version and the commit of the grammar |
| `languages/dale/highlights.scm` | the color of each part, with the roles of [the VS Code extension](../vscode/CONTRIBUTING.md#the-role-of-each-color) |
| `languages/dale/outline.scm` | the tasks, functions and parameters of the outline |
| `languages/dale/config.toml` | the file type, the comment and the brackets |

## When the grammar changes

1. Commit the change of [the grammar](../tree-sitter-dale/README.md).
2. Put the whole sha of that commit in `rev` of `extension.toml`.
3. If a name in the grammar changed, change it in the `.scm` files. At the root of the project, this command shows an
   error for a name that does not exist:

   ```sh
   tree-sitter query -p editors/tree-sitter-dale editors/zed/languages/dale/highlights.scm tasks.dale
   ```
