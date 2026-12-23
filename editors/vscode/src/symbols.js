const vscode = require('vscode')
const { nameRange } = require('./definition')

function symbolProvider(project) {
  return {
    provideDocumentSymbols(document) {
      const { lines, outline } = project.read(document)
      return outline.blocks.map((block) => createSymbol(block, lines))
    },
  }
}

function createSymbol(block, lines) {
  const range = new vscode.Range(block.line, 0, block.last, lines[block.last].text.length)
  const kind = block.kind === 'task' ? vscode.SymbolKind.Event : vscode.SymbolKind.Function
  return new vscode.DocumentSymbol(block.name, block.help ?? block.kind, kind, range, nameRange(block))
}

module.exports = { symbolProvider }
