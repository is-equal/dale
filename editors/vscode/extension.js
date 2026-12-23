const fs = require('fs')
const path = require('path')
const vscode = require('vscode')

const tokenTypes = new vscode.SemanticTokensLegend(['enumMember', 'function'])

const reservedNames = {
  root: 'The full path of the main folder of the project.',
  args: 'The list of what the person types after `--`. In a function, what comes after `--` in the `run` that calls it.',
  output: 'The answer of the command. It exists only inside the block of that command.',
  exit_code:
    'The exit code that the task ends with. It exists only inside `on exit`. 0 is success, 1 is a `fail`, 2 is an error of dale and 130 is Ctrl-C. If a command failed, it is the code of that command.',
}

function activate(context) {
  const files = { language: 'dale', scheme: 'file' }
  context.subscriptions.push(
    vscode.languages.registerDocumentLinkProvider(files, { provideDocumentLinks: includeLinks }),
    vscode.languages.registerDefinitionProvider(files, { provideDefinition: findDefinition }),
    vscode.languages.registerHoverProvider(files, { provideHover: explainReservedName }),
    vscode.languages.registerDocumentSemanticTokensProvider(
      files,
      { provideDocumentSemanticTokens: colorByMeaning },
      tokenTypes,
    ),
  )
}

function includeLinks(document) {
  const project = vscode.workspace.getWorkspaceFolder(document.uri)?.uri.fsPath
  const links = []
  for (const match of document.getText().matchAll(/^[ \t]*include[ \t]+"([^"\r\n]+)"/gm)) {
    const target = findIncluded(match[1], path.dirname(document.uri.fsPath), project)
    if (!target) continue
    const end = match.index + match[0].length - 1
    const range = new vscode.Range(document.positionAt(end - match[1].length), document.positionAt(end))
    links.push(new vscode.DocumentLink(range, vscode.Uri.file(target)))
  }
  return links
}

// An included file can sit next to this file or be named from the project root, so look in each
// folder from this one up to the root. Nothing outside the project gets a link.
function findIncluded(name, folder, project) {
  const root = project ?? folder
  for (let current = folder; isInside(current, root); current = path.dirname(current)) {
    const candidate = path.resolve(current, name)
    if (isInside(candidate, root) && fs.existsSync(candidate)) return candidate
    if (current === root) return undefined
  }
  return undefined
}

function isInside(target, root) {
  const relative = path.relative(root, target)
  return relative !== '..' && !relative.startsWith('..' + path.sep) && !path.isAbsolute(relative)
}

function explainReservedName(document, position) {
  const name = variableName(document, position)
  if (!name || !Object.hasOwn(reservedNames, name)) return undefined
  return new vscode.Hover(new vscode.MarkdownString(`**${name}** (built in)\n\n${reservedNames[name]}`))
}

async function findDefinition(document, position) {
  const called = calledName(document, position)
  if (called) return findCalled(document, called)
  const variable = variableName(document, position)
  if (variable) return findVariable(document, position.line, variable)
  return undefined
}

async function findCalled(document, name) {
  const here = definitionsIn(document, name)
  if (here.length > 0) return here
  const documents = await projectDocuments(document)
  return documents.flatMap((other) => definitionsIn(other, name))
}

async function findVariable(document, lineNumber, name) {
  const body = enclosingBody(document, lineNumber)
  const local = body ? variablesIn(document, name, body.first, body.last) : []
  if (local.length > 0) {
    const before = local.filter((location) => location.range.start.line <= lineNumber)
    return before.at(-1) ?? local[0]
  }
  const here = topVariables(document, name)
  if (here.length > 0) return here
  const documents = await projectDocuments(document)
  return documents.flatMap((other) => topVariables(other, name))
}

async function projectDocuments(document) {
  const project = vscode.workspace.getWorkspaceFolder(document.uri)
  if (!project) return []
  const pattern = new vscode.RelativePattern(project, '**/*.dale')
  const uris = await vscode.workspace.findFiles(pattern, '**/node_modules/**')
  return Promise.all(uris.map((uri) => vscode.workspace.openTextDocument(uri)))
}

// Only the word right after run or needs is a call: in "run docker build", build is an argument.
function calledName(document, position) {
  const line = document.lineAt(position.line).text
  const call = insideParallel(document, position.line)
    ? line.match(/^(\s*)([A-Za-z_][\w-]*)/)
    : line.match(/^(\s*needs\s+|(?:.*?\s)?run\s+)([A-Za-z_][\w-]*)(?=\s|$)/)
  if (!call) return undefined
  const start = call[1].length
  const isOnName = position.character >= start && position.character <= start + call[2].length
  return isOnName ? call[2] : undefined
}

function insideParallel(document, lineNumber) {
  for (let current = lineNumber - 1; current >= 0; current--) {
    const line = document.lineAt(current).text
    if (/^\s*needs\s+parallel\s*\{/.test(line)) return true
    if (/[{}]\s*$/.test(line)) return false
  }
  return false
}

function definitionsIn(document, name) {
  const locations = []
  for (const match of document.getText().matchAll(/^([ \t]*(?:task|function)[ \t]+)([A-Za-z_][\w-]*)/gm)) {
    if (match[2] !== name) continue
    const start = document.positionAt(match.index + match[1].length)
    locations.push(new vscode.Location(document.uri, start))
  }
  return locations
}

// In a text or in the arguments of a program, only ${name} is a variable. Elsewhere the name stands
// alone, as in "if watch".
function variableName(document, position) {
  const line = document.lineAt(position.line).text
  if (/^\s*#/.test(line)) return undefined
  const texts = /"(?:[^"\\]|\\.)*"|'[^']*'/g
  const withoutRaw = line.replace(texts, (text) => (text[0] === "'" ? blank(text) : text))
  const inserted = nameAt(withoutRaw, position.character, /(\$\{)([A-Za-z_][\w-]*)/g)
  if (inserted) return inserted

  if (/^\s*needs\s/.test(line) || insideParallel(document, position.line)) return undefined
  const code = line
    .replace(texts, blank)
    .replace(/^\s*env\s/, blank)
    .replace(/(?:^\s*check|(?:^|\s)run)\s.*/, blank)
  return nameAt(code, position.character, /((?:^|[^\w$-]))([A-Za-z_][\w-]*)/g)
}

function blank(text) {
  return ' '.repeat(text.length)
}

function nameAt(line, character, names) {
  for (const match of line.matchAll(names)) {
    const start = match.index + match[1].length
    if (character >= start && character <= start + match[2].length) return match[2]
  }
  return undefined
}

// A task or a function starts and ends at the first column.
function enclosingBody(document, lineNumber) {
  let first = lineNumber
  while (first >= 0 && !/^(?:task|function)\s/.test(document.lineAt(first).text)) {
    if (first < lineNumber && /^\}/.test(document.lineAt(first).text)) return undefined
    first--
  }
  if (first < 0) return undefined
  let last = lineNumber
  while (last < document.lineCount - 1 && !/^\}/.test(document.lineAt(last).text)) last++
  return { first, last }
}

function topVariables(document, name) {
  return variablesIn(document, name, 0, document.lineCount - 1).filter(
    (location) => !enclosingBody(document, location.range.start.line),
  )
}

function variablesIn(document, name, first, last) {
  const locations = []
  for (let current = first; current <= last; current++) {
    const line = document.lineAt(current).text
    const match =
      line.match(/^(\s*(?:param|env|for)\s+)([A-Za-z_][\w-]*)/) ??
      line.match(/^(\s*)([A-Za-z_][\w-]*)\s+=(?:\s|$)/)
    if (match?.[2] !== name) continue
    locations.push(new vscode.Location(document.uri, new vscode.Position(current, match[1].length)))
  }
  return locations
}

async function colorByMeaning(document) {
  const tokens = new vscode.SemanticTokensBuilder(tokenTypes)
  for (const range of comparedChoices(document)) tokens.push(range, 'enumMember')
  for (const range of await calledFunctions(document)) tokens.push(range, 'function')
  return tokens.build()
}

// The grammar cannot tell "run compose", a function of the project, from "run docker", a program.
async function calledFunctions(document) {
  const names = new Set()
  for (const each of [document, ...(await projectDocuments(document))]) {
    for (const match of each.getText().matchAll(/^[ \t]*function[ \t]+([A-Za-z_][\w-]*)/gm)) names.add(match[1])
  }
  const ranges = []
  for (let current = 0; current < document.lineCount; current++) {
    const call = codeOnly(document.lineAt(current).text).match(/^((?:.*?\s)?run\s+)([A-Za-z_][\w-]*)(?=\s|$)/)
    if (!call || !names.has(call[2])) continue
    ranges.push(new vscode.Range(current, call[1].length, current, call[0].length))
  }
  return ranges
}

function codeOnly(line) {
  return line.replace(/^\s*#.*/, blank).replace(/"(?:[^"\\]|\\.)*"|'[^']*'/g, blank)
}

// The grammar cannot tell "env is production" from "hash is expected", where expected is a
// variable. A word is a choice only when the param on the left lists it.
function comparedChoices(document) {
  const ranges = []
  let choices = new Map()
  for (let current = 0; current < document.lineCount; current++) {
    const line = document.lineAt(current).text
    if (/^(?:task|function)\s/.test(line)) choices = new Map()
    const param = line.match(/^\s*param\s+([A-Za-z_][\w-]*)\s*:([^=]*)/)
    if (param) choices.set(param[1], param[2].split(/\sor\s/).map((choice) => choice.trim()))

    for (const match of codeOnly(line).matchAll(/([A-Za-z_][\w-]*)\s+is\s+(?:not\s+)?([A-Za-z_][\w-]*)/g)) {
      if (!choices.get(match[1])?.includes(match[2])) continue
      const end = match.index + match[0].length
      ranges.push(new vscode.Range(current, end - match[2].length, current, end))
    }
  }
  return ranges
}

module.exports = { activate }
