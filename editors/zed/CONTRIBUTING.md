# Work on the Zed extension

| File | What it has |
|---|---|
| `build.mjs` | writes the folder that a person installs |
| `extension.toml` | the name, the version and the commit of the grammar |
| `languages/dale/config.toml` | the file type, the comment and the brackets |
| `languages/dale/highlights.scm` | the color of each part, with the roles of [the VS Code extension](../vscode/CONTRIBUTING.md#the-role-of-each-color) |
| `languages/dale/outline.scm` | the tasks, functions and parameters of the outline |

The snippets are not in this folder. `build.mjs` copies them from the VS Code extension, so install only a folder that
it writes.

## Try a change

1. At the root of the project, run `dale pack-extensions`. It writes the extension in `editors/zed/dist`.
2. In Zed, run `zed: install dev extension` and choose that folder. If it is already installed, choose `Rebuild` on the
   extensions page.

This copy takes the grammar from this computer, at the commit of `rev` in `extension.toml`. That commit does not have to
be on GitHub.

## When the grammar changes

1. Commit the change of [the grammar](../tree-sitter-dale/README.md).
2. Put the whole sha of that commit in `rev` of `extension.toml`.
3. If a name in the grammar changed, change it in the `.scm` files. At the root of the project, this command shows an
   error for a name that does not exist:

   ```sh
   tree-sitter query -p editors/tree-sitter-dale editors/zed/languages/dale/highlights.scm tasks.dale
   ```
