const vscode = require('vscode')
const { readOutline } = require('./outline')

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
  const watcher = vscode.workspace.createFileSystemWatcher('**/*.dale')

  function forgetFile(uri) {
    savedOutlines.delete(uri.toString())
    changed.fire()
  }

  function forgetLists(uri) {
    fileLists.clear()
    forgetFile(uri)
  }

  function read(document) {
    const known = openFiles.get(document)
    if (known?.version === document.version) return known
    const lines = document.getText().split(/\r\n|\r|\n/)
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
    watcher,
    watcher.onDidChange(forgetFile),
    watcher.onDidCreate(forgetLists),
    watcher.onDidDelete(forgetLists),
  ]
  return {
    read,
    otherFiles,
    onDidChange: changed.event,
    dispose: () => subscriptions.forEach((each) => each.dispose()),
  }
}

function remember(cache, key, load) {
  if (!cache.has(key)) cache.set(key, load())
  return cache.get(key)
}

// A file that is gone, not readable or too large gives no names, so one bad file does not stop the
// search in the others.
async function readSaved(uri) {
  try {
    const { size } = await vscode.workspace.fs.stat(uri)
    if (size > MAX_BYTES) return EMPTY
    const text = new TextDecoder().decode(await vscode.workspace.fs.readFile(uri))
    return readOutline(text.split(/\r\n|\r|\n/))
  } catch {
    return EMPTY
  }
}

module.exports = { createProject }
