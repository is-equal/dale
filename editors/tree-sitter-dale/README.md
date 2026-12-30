# The Tree-sitter grammar of dale

It gives an editor the parts of a `.dale` file, for the colors and the outline. The [Zed extension](../zed/README.md)
uses it. Neovim and Helix use the same type of grammar.

| File | What it is |
|---|---|
| `grammar.js` | the grammar. Change only this file |
| `src/` | the parser that Tree-sitter writes from `grammar.js`. It is in git, because Zed compiles it from there |
| `test/` | compares the reserved words with the ones of dale |

The grammar accepts more than dale does, because an editor also shows a file that is half written. The exact rule is
in [docs/language.md](../../docs/language.md), and `dale --check` finds the errors.

## When the language changes

You need the program `tree-sitter`, version 0.27.3, from its
[releases](https://github.com/tree-sitter/tree-sitter/releases/tag/v0.27.3). It is not a dependency of the project.

1. Change `grammar.js`.
2. In this folder, run `tree-sitter generate`.
3. At the root of the project, read the complete examples, without the folders that
   [`examples/README.md`](../../examples/README.md) names for the other kinds. The answer must have 0 failed parses:

   ```sh
   tree-sitter parse -q --stat -p editors/tree-sitter-dale $(find examples -name '*.dale' | grep -Ev '^examples/(pieces|wrong|calls)/') tasks.dale
   ```

4. In this folder, run `node --test`.
5. Follow [the steps of the Zed extension](../zed/CONTRIBUTING.md#when-the-grammar-changes).
