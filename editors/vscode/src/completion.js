const vscode = require('vscode')
const { builtIns } = require('./built-ins')
const { callPlace, cutLine, isComment, withoutCommand, withoutRawTexts } = require('./line')

function completionProvider(project) {
  return {
    async provideCompletionItems(document, position, token) {
      const { lines } = project.read(document)
      const before = cutLine(lines[position.line], position.character)
      if (isComment(before)) return undefined
      const typed = before.text.match(/[\w-]*$/)[0]
      if (withoutRawTexts(before).endsWith('${' + typed)) return builtInItems(insertedAlone)

      const place = callPlace(before)
      if (place && place.start === before.text.length - typed.length) {
        const items = await callItems(project, document, place.kind)
        return token.isCancellationRequested ? undefined : items
      }
      if (!typed) return undefined
      return builtInItems(isInCode(before, typed) ? insertedInCode : insertedInText)
    },
  }
}

async function callItems(project, document, kind) {
  const here = { uri: document.uri, outline: project.read(document).outline }
  const items = new Map()
  for (const { uri, outline } of [here, ...(await project.otherFiles(document))]) {
    for (const block of outline.blocks) {
      if (block.kind !== kind || items.has(block.name)) continue
      items.set(block.name, callItem(block, uri, uri === here.uri))
    }
  }
  return [...items.values()]
}

function callItem(block, uri, isHere) {
  const item = new vscode.CompletionItem(block.name, vscode.CompletionItemKind.Function)
  item.detail = isHere ? block.kind : `${block.kind}, ${vscode.workspace.asRelativePath(uri)}`
  item.documentation = block.help
  item.sortText = `${isHere ? 0 : 1}${block.name}`
  return item
}

function builtInItems(insertion) {
  return Object.entries(builtIns).map(([name, explanation]) => {
    const item = new vscode.CompletionItem(name, vscode.CompletionItemKind.Constant)
    item.detail = 'built in'
    item.documentation = new vscode.MarkdownString(explanation)
    item.insertText = insertion(name)
    return item
  })
}

// args is a list, and a list enters a text or a command as ${args...}.
function insertedAlone(name) {
  return name === 'args' ? 'args...' : name
}

function insertedInText(name) {
  return '${' + insertedAlone(name) + '}'
}

function insertedInCode(name) {
  return name
}

function isInCode(before, typed) {
  if (before.isParallel || /^\s*needs\s/.test(before.code)) return false
  return withoutCommand(before).endsWith(typed)
}

module.exports = { completionProvider }
