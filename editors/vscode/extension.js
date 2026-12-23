const fs = require('fs')
const path = require('path')
const vscode = require('vscode')

function activate(context) {
  const files = { language: 'dale', scheme: 'file' }
  context.subscriptions.push(
    vscode.languages.registerDocumentLinkProvider(files, { provideDocumentLinks: includeLinks }),
    vscode.languages.registerDefinitionProvider(files, { provideDefinition: findDefinition }),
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

async function findDefinition(document, position) {
  const name = calledName(document, position)
  if (!name) return undefined
  const here = definitionsIn(document, name)
  if (here.length > 0) return here

  const project = vscode.workspace.getWorkspaceFolder(document.uri)
  if (!project) return undefined
  const pattern = new vscode.RelativePattern(project, '**/*.dale')
  const uris = await vscode.workspace.findFiles(pattern, '**/node_modules/**')
  const documents = await Promise.all(uris.map((uri) => vscode.workspace.openTextDocument(uri)))
  return documents.flatMap((other) => definitionsIn(other, name))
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

module.exports = { activate }
