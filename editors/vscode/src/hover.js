const vscode = require('vscode')
const { builtIns } = require('./built-ins')
const { findCalled, isOn } = require('./definition')
const { callAt, variableAt } = require('./line')
const { wordAt } = require('./words')

function hoverProvider(project) {
  return {
    async provideHover(document, position, token) {
      const { lines, outline } = project.read(document)
      const declared = outline.blocks.find((block) => block.line === position.line && isOn(block, position))
      if (declared) return explainBlock(declared)

      const call = callAt(lines, position.line)
      if (isOn(call, position)) {
        const [found] = await findCalled(project, document, call)
        return found && !token.isCancellationRequested ? explainBlock(found.place) : undefined
      }
      return explainBuiltIn(variableAt(lines, position.line, position.character)) ?? explainWord(lines, position)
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

function explainWord(lines, position) {
  const word = wordAt(lines[position.line], position.character)
  if (!word) return undefined
  return new vscode.Hover(new vscode.MarkdownString(`**${word.title}**\n\n${word.says}`))
}

module.exports = { hoverProvider }
