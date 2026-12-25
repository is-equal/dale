# dale for Zed

Colors, snippets with an explanation, outline, matching brackets and indentation for `.dale` files. It is not in the
store of Zed. It does not complete the names of your file, does not go to a definition and shows no errors, because Zed
takes these only from a language server. For the errors, run `dale --check`.

## Install and update

1. Download [dale-zed.zip](https://github.com/is-equal/dale/releases/latest/download/dale-zed.zip) and open it.
   Keep the folder, because Zed uses it and makes no copy.
2. In Zed, open the command palette with Cmd+Shift+P (Ctrl+Shift+P on Windows and Linux).
3. Run `zed: install dev extension` and choose the folder that has `extension.toml`.
4. Wait. The first time, Zed downloads a compiler for the grammar.
5. Open a `.dale` file.

To update, do it again with the new file, because Zed updates only what came from its store.

If it fails, run `zed: open log`. Zed gets the grammar from the repository on GitHub, at the commit of `rev` in
`extension.toml`, so that commit must be there.
