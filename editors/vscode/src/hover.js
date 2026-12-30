const vscode = require('vscode')
const { builtIns } = require('./built-ins')
const { findCalled, isOn } = require('./definition')
const { callAt, stepAt, variableAt } = require('./line')
const { wordAt } = require('./words')

function hoverProvider(project) {
  return {
    async provideHover(document, position, token) {
      const { lines, outline } = project.read(document)
      const declared = outline.blocks.find((block) => block.line === position.line && isOn(block, position))
      if (declared) return explainBlock(declared)

      const line = lines[position.line]
      const call = callAt(stepAt(line, position.character))
      if (isOn(call, position)) {
        const [found] = await findCalled(project, document, call)
        return found && !token.isCancellationRequested ? explainBlock(found.place) : undefined
      }
      return explainBuiltIn(variableAt(line, position.character)) ?? explainWord(line, position.character)
    },
  }
}

// The help is text of the project, not of this extension. appendText escapes it, so it cannot load an
// image or add a link.
function explainBlock(block) {
  const text = new vscode.MarkdownString()
  text.appendCodeblock([`${block.kind} ${block.name}`, ...block.params.map((param) => `  ${param}`)].join('\n'), 'dale')
  if (block.help) text.appendText(block.help)
  return new vscode.Hover(text)
}

function explainBuiltIn(name) {
  if (!name || !Object.hasOwn(builtIns, name)) return undefined
  return new vscode.Hover(new vscode.MarkdownString(`**${name}** (built in)\n\n${builtIns[name]}`))
}

function explainWord(line, character) {
  const word = wordAt(line, character)
  if (!word) return undefined
  return new vscode.Hover(new vscode.MarkdownString(`**${word.title}**\n\n${word.says}`))
}

module.exports = { hoverProvider }
