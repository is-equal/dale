const { realpath } = require('fs/promises')
const { posix } = require('path')
const vscode = require('vscode')

const INCLUDE = /^([ \t]*include[ \t]+")([^"\r\n]+)"/gm

function linkProvider() {
  return { provideDocumentLinks: includeLinks }
}

async function includeLinks(document, token) {
  const links = []
  for (const match of document.getText().matchAll(INCLUDE)) {
    const target = await findIncluded(match[2], document.uri)
    if (token.isCancellationRequested) return []
    if (!target) continue
    const start = match.index + match[1].length
    const range = new vscode.Range(document.positionAt(start), document.positionAt(start + match[2].length))
    links.push(new vscode.DocumentLink(range, target))
  }
  return links
}

// An included file can sit next to this file or be named from the project root, so look in each
// folder from this one up to the root. Nothing outside the project gets a link.
async function findIncluded(name, file) {
  const folder = posix.dirname(file.path)
  const root = vscode.workspace.getWorkspaceFolder(file)?.uri.path ?? folder
  for (let current = folder; isInside(current, root); current = posix.dirname(current)) {
    const candidate = file.with({ path: posix.resolve(current, name) })
    if (isInside(candidate.path, root) && (await isFile(candidate))) {
      return (await linksOutside(candidate, file.with({ path: root }))) ? undefined : candidate
    }
    if (current === posix.dirname(current)) return undefined
  }
  return undefined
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
