const fs = require('fs')
const path = require('path')
const vscode = require('vscode')

function activate(context) {
  const links = vscode.languages.registerDocumentLinkProvider(
    { language: 'dale', scheme: 'file' },
    { provideDocumentLinks: includeLinks },
  )
  context.subscriptions.push(links)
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

module.exports = { activate }
