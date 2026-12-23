const vscode = require('vscode')
const { callAt, variableAt } = require('./line')
const { blockAt } = require('./outline')

function definitionProvider(project) {
  return {
    async provideDefinition(document, position, token) {
      const { lines } = project.read(document)
      const call = callAt(lines[position.line])
      const found = isOn(call, position)
        ? await findCalled(project, document, call)
        : await findVariable(project, document, position)
      if (token.isCancellationRequested) return undefined
      return found.map(({ uri, place }) => new vscode.Location(uri, nameRange(place)))
    },
  }
}

function isOn(place, position) {
  if (!place) return false
  return position.character >= place.start && position.character <= place.start + place.name.length
}

function nameRange({ line, start, name }) {
  return new vscode.Range(line, start, line, start + name.length)
}

// needs asks for a task and run calls a function. "run test" is the program test, even if the
// project has a task with that name.
function findCalled(project, document, call) {
  return findHereFirst(project, document, ({ blocks }) =>
    blocks.filter((block) => block.kind === call.kind && block.name === call.name),
  )
}

async function findVariable(project, document, position) {
  const { lines, outline } = project.read(document)
  const name = variableAt(lines[position.line], position.character)
  if (!name) return []
  const block = blockAt(outline, position.line)
  const local = outline.variables.filter((variable) => block && variable.block === block && variable.name === name)
  if (local.length > 0) {
    const before = local.filter((variable) => variable.line <= position.line)
    return [{ uri: document.uri, place: before.at(-1) ?? local[0] }]
  }
  return findHereFirst(project, document, ({ variables }) =>
    variables.filter((variable) => !variable.block && variable.name === name),
  )
}

async function findHereFirst(project, document, select) {
  const here = select(project.read(document).outline)
  if (here.length > 0) return here.map((place) => ({ uri: document.uri, place }))
  const files = await project.otherFiles(document)
  return files.flatMap(({ uri, outline }) => select(outline).map((place) => ({ uri, place })))
}

module.exports = { definitionProvider, findCalled, isOn, nameRange }
