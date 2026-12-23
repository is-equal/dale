const { realpath } = require('fs/promises')
const { posix } = require('path')
const vscode = require('vscode')

const MAIN_FILE = 'tasks.dale'
// A path of dale uses / on every system. Without this, Windows opens a path with \ too.
const INCLUDE = /^(\s*include\s+")([^"\\]+)"/

function linkProvider(project) {
  return {
    async provideDocumentLinks(document, token) {
      const includes = findIncludes(project.read(document).lines)
      if (includes.length === 0) return []
      const root = await findRoot(document.uri)
      const links = await Promise.all(includes.map((include) => createLink(include, root)))
      return token.isCancellationRequested ? [] : links.filter(Boolean)
    },
  }
}

function findIncludes(lines) {
  return lines.flatMap(({ text, continuesCommand }, line) => {
    const match = !continuesCommand && text.match(INCLUDE)
    return match ? [{ name: match[2], line, start: match[1].length }] : []
  })
}

async function createLink({ name, line, start }, root) {
  const target = root.with({ path: posix.resolve(root.path, name) })
  if (!isInside(target.path, root.path) || !(await isFile(target)) || (await linksOutside(target, root))) {
    return undefined
  }
  return new vscode.DocumentLink(new vscode.Range(line, start, line, start + name.length), target)
}

// The project root is the folder of the main file. A window can show a folder above the project, so
// look for the main file from the folder of this file up to the folder of the window.
async function findRoot(file) {
  const folder = posix.dirname(file.path)
  const top = vscode.workspace.getWorkspaceFolder(file)?.uri.path ?? folder
  for (let current = folder; current !== top && isInside(current, top); current = posix.dirname(current)) {
    if (await isFile(file.with({ path: posix.join(current, MAIN_FILE) }))) return file.with({ path: current })
  }
  return file.with({ path: top })
}

function isInside(target, root) {
  const relative = posix.relative(root, target)
  return relative !== '..' && !relative.startsWith('../')
}

async function isFile(uri) {
  try {
    const { type } = await vscode.workspace.fs.stat(uri)
    return (type & vscode.FileType.File) !== 0
  } catch {
    return false
  }
}

// A symbolic link inside the project can point to a file outside it. Only a real disk has them.
async function linksOutside(uri, root) {
  if (uri.scheme !== 'file') return false
  const [target, folder] = await Promise.all([realpath(uri.fsPath), realpath(root.fsPath)])
  return !isInside(vscode.Uri.file(target).path, vscode.Uri.file(folder).path)
}

module.exports = { linkProvider }
