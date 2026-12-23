// A small editor on the real disk: the parts of the vscode module that the extension uses.
const fs = require('node:fs')
const Module = require('node:module')
const os = require('node:os')
const path = require('node:path')

class Uri {
  constructor(scheme, uriPath) {
    this.scheme = scheme
    this.path = uriPath
    this.fsPath = uriPath
  }
  static file(file) {
    return new Uri('file', file)
  }
  with({ path: uriPath }) {
    return new Uri(this.scheme, uriPath)
  }
  toString() {
    return `${this.scheme}:${this.path}`
  }
}

class Position {
  constructor(line, character) {
    Object.assign(this, { line, character })
  }
}

class Range {
  constructor(...place) {
    const [first, second, endLine, endCharacter] = place
    this.start = place.length === 2 ? first : new Position(first, second)
    this.end = place.length === 2 ? second : new Position(endLine, endCharacter)
  }
}

class EventEmitter {
  listeners = []
  event = (listener) => {
    this.listeners.push(listener)
    return { dispose: () => (this.listeners = this.listeners.filter((each) => each !== listener)) }
  }
  fire(value) {
    this.listeners.forEach((listener) => listener(value))
  }
  dispose() {
    this.listeners = []
  }
}

class MarkdownString {
  constructor(value = '') {
    this.value = value
  }
  appendText(text) {
    this.value += text.replace(/[\\`*_{}[\]()#+\-!~]/g, '\\$&')
  }
  appendCodeblock(code, language) {
    this.value += `\n\`\`\`${language}\n${code}\n\`\`\`\n`
  }
}

class SemanticTokensBuilder {
  tokens = []
  push(range, type) {
    this.tokens.push({ range, type })
  }
  build() {
    return this.tokens
  }
}

function record(...names) {
  return class {
    constructor(...values) {
      names.forEach((name, index) => (this[name] = values[index]))
    }
  }
}

let state
const providers = {}
process.setMaxListeners(100)
const register = (kind) => (selector, provider) => {
  providers[kind] = provider
  return { dispose() {} }
}

const vscode = {
  Uri,
  Position,
  Range,
  EventEmitter,
  MarkdownString,
  SemanticTokensBuilder,
  SemanticTokensLegend: record('types'),
  RelativePattern: record('folder', 'pattern'),
  Location: record('uri', 'range'),
  DocumentLink: record('range', 'target'),
  Hover: record('contents'),
  CompletionItem: record('label', 'kind'),
  CompletionItemKind: { Function: 'function', Constant: 'constant' },
  DocumentSymbol: record('name', 'detail', 'kind', 'range', 'selectionRange'),
  SymbolKind: { Event: 'event', Function: 'function' },
  FileType: { File: 1, Directory: 2, SymbolicLink: 64 },
  languages: {
    registerDocumentLinkProvider: register('links'),
    registerDefinitionProvider: register('definition'),
    registerHoverProvider: register('hover'),
    registerDocumentSymbolProvider: register('symbols'),
    registerDocumentSemanticTokensProvider: register('colors'),
    registerCompletionItemProvider: register('completion'),
  },
  workspace: {
    get textDocuments() {
      return state.open
    },
    asRelativePath: (uri) => path.relative(state.root, uri.path),
    getWorkspaceFolder(uri) {
      if (uri.scheme !== 'file') return undefined
      const root = state.folders.find((folder) => uri.path.startsWith(folder + '/'))
      return root && { uri: Uri.file(root) }
    },
    onDidChangeTextDocument: (listener) => state.textChanged.event(listener),
    onDidCloseTextDocument: (listener) => state.closed.event(listener),
    createFileSystemWatcher(glob, ignoreCreate, ignoreChange, ignoreDelete) {
      const events = { change: new EventEmitter(), create: new EventEmitter(), delete: new EventEmitter() }
      const ignored = { change: ignoreChange, create: ignoreCreate, delete: ignoreDelete }
      state.watchers.push({ glob, ignored, events })
      return {
        onDidChange: events.change.event,
        onDidCreate: events.create.event,
        onDidDelete: events.delete.event,
        dispose() {},
      }
    },
    async findFiles({ folder }) {
      state.searches++
      if (state.searchFails) throw new Error('the search failed')
      return daleFiles(folder.uri.path).map(Uri.file)
    },
    fs: {
      async stat(uri) {
        const stat = fs.statSync(uri.fsPath)
        return { type: stat.isDirectory() ? 2 : 1, size: stat.size }
      },
      async readFile(uri) {
        state.reads++
        return fs.readFileSync(uri.fsPath)
      },
    },
  },
}

const load = Module._load
Module._load = (name, ...rest) => (name === 'vscode' ? vscode : load(name, ...rest))
const { activate } = require('../extension')

function daleFiles(folder) {
  return fs
    .readdirSync(folder, { recursive: true })
    .filter((name) => name.endsWith('.dale'))
    .map((name) => path.join(folder, name))
    .sort()
}

// Writes the files in a new folder and starts the extension there.
function openProject(files, { folders = [''] } = {}) {
  const root = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'dale-')))
  process.once('exit', () => fs.rmSync(root, { recursive: true }))
  for (const [name, text] of Object.entries(files)) {
    fs.mkdirSync(path.dirname(path.join(root, name)), { recursive: true })
    fs.writeFileSync(path.join(root, name), text)
  }
  return start(root, folders.map((folder) => path.join(root, folder)))
}

function start(root, folders = [root]) {
  state = {
    root,
    folders,
    open: [],
    watchers: [],
    textChanged: new EventEmitter(),
    closed: new EventEmitter(),
    searches: 0,
    reads: 0,
    searchFails: false,
  }
  activate({ subscriptions: [] })
  return {
    root,
    state,
    open: (name) => open(Uri.file(path.join(root, name)), fs.readFileSync(path.join(root, name), 'utf8')),
    openUntitled: (text) => open(new Uri('untitled', 'Untitled-1'), text),
    reportOnDisk,
  }
}

// Tells only the watchers whose pattern has this path, as the real editor does.
function reportOnDisk(kind, name) {
  for (const { glob, ignored, events } of state.watchers) {
    if (!ignored[kind] && path.matchesGlob(name, glob)) events[kind].fire(Uri.file(path.join(state.root, name)))
  }
}

function open(uri, text) {
  const document = {
    uri,
    languageId: 'dale',
    version: 1,
    text,
    getText: () => document.text,
    positionAt(offset) {
      const before = document.text.slice(0, offset).split('\n')
      return new Position(before.length - 1, before.at(-1).length)
    },
    change(next) {
      document.text = next
      document.version++
      state.textChanged.fire({ document })
    },
    close() {
      state.open = state.open.filter((each) => each !== document)
      state.closed.fire(document)
    },
  }
  state.open.push(document)
  return document
}

const token = { isCancellationRequested: false }

// The place of the `|` in `marked`, a part of the text of the document without the `|`.
function at(document, marked) {
  const offset = document.text.indexOf(marked.replace('|', ''))
  if (offset < 0) throw new Error(`no such text: ${marked}`)
  return document.positionAt(offset + marked.indexOf('|'))
}

function textOf(document, range) {
  return document.text.split(/\r?\n/)[range.start.line].slice(range.start.character, range.end.character)
}

async function definition(document, marked) {
  const found = (await providers.definition.provideDefinition(document, at(document, marked), token)) ?? []
  return found.map(({ uri, range }) => {
    const name = uri.scheme === 'file' ? path.relative(state.root, uri.path) : uri.path
    return `${name}:${range.start.line + 1}`
  })
}

async function hover(document, marked) {
  return (await providers.hover.provideHover(document, at(document, marked), token))?.contents.value
}

async function complete(document, marked) {
  return (await providers.completion.provideCompletionItems(document, at(document, marked), token)) ?? []
}

async function links(document) {
  const found = await providers.links.provideDocumentLinks(document, token)
  return found.map(({ range, target }) => [textOf(document, range), path.relative(state.root, target.path)])
}

async function colors(document, using = token) {
  const found = await providers.colors.provideDocumentSemanticTokens(document, using)
  return found?.map(({ range, type }) => `${type} ${textOf(document, range)}`)
}

function onColorsChange(listener) {
  providers.colors.onDidChangeSemanticTokens(listener)
}

function symbols(document) {
  return providers.symbols.provideDocumentSymbols(document)
}

module.exports = { Uri, colors, complete, daleFiles, definition, hover, links, onColorsChange, openProject, start, symbols }
