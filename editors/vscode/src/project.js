const vscode = require('vscode')
const { readLines } = require('./line')
const { functionNames, readOutline } = require('./outline')

const MAX_FILES = 2000
const MAX_BYTES = 1024 * 1024
const EMPTY = { blocks: [], variables: [] }

// Keeps the names of each .dale file, because the colors ask for them at each change of the text.
// A file is read again only after it changes on disk.
function createProject() {
  const fileLists = new Map()
  const savedOutlines = new Map()
  const openFiles = new WeakMap()
  const changed = new vscode.EventEmitter()
  const saves = vscode.workspace.createFileSystemWatcher('**/*.dale', false, false, true)
  // A deleted folder can give one event, for the folder only, so this pattern has every path.
  const deletions = vscode.workspace.createFileSystemWatcher('**', true, true, false)

  function forgetFile(uri) {
    savedOutlines.delete(uri.toString())
    changed.fire()
  }

  function forgetLists(uri) {
    fileLists.clear()
    forgetFile(uri)
  }

  function forgetDeleted(uri) {
    const deleted = uri.toString()
    const gone = [...savedOutlines.keys()].filter((key) => key === deleted || key.startsWith(`${deleted}/`))
    if (gone.length === 0) return
    gone.forEach((key) => savedOutlines.delete(key))
    fileLists.clear()
    changed.fire()
  }

  // The colors of the other open files depend only on the names of the functions.
  function reportNewFunctions({ document }) {
    if (document.languageId !== 'dale') return
    const before = openFiles.get(document)
    const after = read(document)
    if (before && String(functionNames(before.outline)) === String(functionNames(after.outline))) return
    changed.fire()
  }

  // A file that closes without a save has the names of the disk again.
  function reportClosed(document) {
    if (document.languageId === 'dale') changed.fire()
  }

  function read(document) {
    const known = openFiles.get(document)
    if (known?.version === document.version) return known
    const lines = readLines(document.getText())
    const file = { version: document.version, lines, outline: readOutline(lines) }
    openFiles.set(document, file)
    return file
  }

  async function otherFiles(document) {
    const folder = vscode.workspace.getWorkspaceFolder(document.uri)
    if (!folder) return []
    const open = new Map(vscode.workspace.textDocuments.map((each) => [each.uri.toString(), each]))
    const uris = (await listFiles(folder)).filter((uri) => uri.toString() !== document.uri.toString())
    return Promise.all(
      uris.map(async (uri) => {
        const opened = open.get(uri.toString())
        return { uri, outline: opened ? read(opened).outline : await savedOutline(uri) }
      }),
    )
  }

  function listFiles(folder) {
    const pattern = new vscode.RelativePattern(folder, '**/*.dale')
    return remember(fileLists, folder.uri.toString(), () =>
      vscode.workspace.findFiles(pattern, '**/node_modules/**', MAX_FILES),
    )
  }

  function savedOutline(uri) {
    return remember(savedOutlines, uri.toString(), () => readSaved(uri))
  }

  const subscriptions = [
    changed,
    saves,
    saves.onDidChange(forgetFile),
    saves.onDidCreate(forgetLists),
    deletions,
    deletions.onDidDelete(forgetDeleted),
    vscode.workspace.onDidChangeTextDocument(reportNewFunctions),
    vscode.workspace.onDidCloseTextDocument(reportClosed),
  ]
  return {
    read,
    otherFiles,
    onDidChange: changed.event,
    dispose: () => subscriptions.forEach((each) => each.dispose()),
  }
}

function remember(cache, key, load) {
  if (cache.has(key)) return cache.get(key)
  const loading = load()
  cache.set(key, loading)
  loading.then(undefined, () => cache.delete(key))
  return loading
}

// A file that is gone, not readable or too large gives no names, so one bad file does not stop the
// search in the others.
async function readSaved(uri) {
  try {
    const { size } = await vscode.workspace.fs.stat(uri)
    if (size > MAX_BYTES) return EMPTY
    const text = new TextDecoder().decode(await vscode.workspace.fs.readFile(uri))
    return readOutline(readLines(text))
  } catch {
    return EMPTY
  }
}

module.exports = { createProject }
