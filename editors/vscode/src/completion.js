const vscode = require('vscode')
const { builtIns } = require('./built-ins')
const { callPlace, cutLine, isComment, stepsOf, withoutCommand, withoutRawTexts } = require('./line')

function completionProvider(project) {
  return {
    async provideCompletionItems(document, position, token) {
      const { lines } = project.read(document)
      const before = lastStep(cutLine(lines[position.line], position.character))
      if (isComment(before)) return undefined
      // The @ of an address, as in user@host, is not the start of a name.
      const typed = before.text.match(/(?<![\w@-])@?[\w-]*$/)?.[0]
      if (typed === undefined) return undefined
      const range = new vscode.Range(position.line, before.text.length - typed.length, position.line, before.text.length)
      if (withoutRawTexts(before).endsWith('${' + typed)) return builtInItems(insertedAlone, typed, range)

      const methods = methodsAfter(withoutCommand(before).slice(0, before.text.length - typed.length))
      if (methods) return methodItems(methods, range)

      const place = callPlace(before)
      if (place && !typed.startsWith('@') && place.start === before.text.length - typed.length) {
        const items = await callItems(project, document, place.kind)
        return token.isCancellationRequested ? undefined : items
      }
      if (!typed) return undefined
      return builtInItems(isInCode(before, typed) ? insertedInCode : insertedInText, typed, range)
    },
  }
}

// The step that the person writes, also after the { of a block on one line.
function lastStep(line) {
  return stepsOf(line).at(-1)
}

const METHODS = {
  GET: 'Reads.',
  POST: 'Sends or creates.',
  PUT: 'Writes in the place of what is there.',
  PATCH: 'Changes a part.',
  DELETE: 'Deletes.',
  HEAD: 'Reads only the code and the headers.',
  QUERY: 'Reads, with a query in the body.',
  OPTIONS: 'Asks what the server accepts.',
  TRACE: 'Gives back what the server received, to find a problem on the way.',
}

// The answer of HEAD never has a file, so a download does not take it.
function methodsAfter(code) {
  const names = Object.keys(METHODS)
  if (/(?:^|=|^\s*check\s)\s*request\s+$/.test(code)) return names
  if (/^\s*method\s+$/.test(code)) return names.filter((name) => name !== 'HEAD')
  return undefined
}

function methodItems(names, range) {
  return names.map((name, position) => {
    const item = new vscode.CompletionItem(name, vscode.CompletionItemKind.EnumMember)
    item.detail = 'method'
    item.documentation = METHODS[name]
    item.sortText = String(position)
    item.range = range
    return item
  })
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

// The list also finds @root for a person who types root.
function builtInItems(insertion, typed, range) {
  return Object.entries(builtIns).map(([name, explanation]) => {
    const item = new vscode.CompletionItem(name, vscode.CompletionItemKind.Constant)
    item.detail = 'built in'
    item.documentation = new vscode.MarkdownString(explanation)
    item.insertText = insertion(name)
    item.filterText = typed.startsWith('@') ? name : name.slice(1)
    item.range = range
    return item
  })
}

// @args is a list, and a list enters a text or a command as ${@args...}.
function insertedAlone(name) {
  return name === '@args' ? '@args...' : name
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
