const vscode = require('vscode')
const { colorProvider, tokenTypes } = require('./src/colors')
const { completionProvider } = require('./src/completion')
const { definitionProvider } = require('./src/definition')
const { hoverProvider } = require('./src/hover')
const { linkProvider } = require('./src/includes')
const { createProject } = require('./src/project')
const { symbolProvider } = require('./src/symbols')

function activate(context) {
  const project = createProject()
  const { languages } = vscode
  context.subscriptions.push(
    project,
    languages.registerDocumentLinkProvider('dale', linkProvider(project)),
    languages.registerDefinitionProvider('dale', definitionProvider(project)),
    languages.registerHoverProvider('dale', hoverProvider(project)),
    languages.registerDocumentSymbolProvider('dale', symbolProvider(project)),
    languages.registerDocumentSemanticTokensProvider('dale', colorProvider(project), tokenTypes),
    languages.registerCompletionItemProvider('dale', completionProvider(project), ' ', '{', '@'),
  )
}

module.exports = { activate }
