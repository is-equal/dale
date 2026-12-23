const vscode = require('vscode')
const { NAME, callAt, withoutCommand } = require('./line')
const { functionNames } = require('./outline')

const tokenTypes = new vscode.SemanticTokensLegend(['enumMember', 'function'])
const INPUT = new RegExp(`^\\s*(?:param|env)\\s+(${NAME})\\s*:([^=]*)`)
const COMPARISON = new RegExp(`(${NAME})\\s+is\\s+(?:not\\s+)?(${NAME})`, 'g')

function colorProvider(project) {
  return {
    onDidChangeSemanticTokens: project.onDidChange,
    async provideDocumentSemanticTokens(document, token) {
      const { lines, outline } = project.read(document)
      const files = await project.otherFiles(document)
      if (token.isCancellationRequested) return undefined
      const tokens = new vscode.SemanticTokensBuilder(tokenTypes)
      for (const range of comparedChoices(lines)) tokens.push(range, 'enumMember')
      for (const range of calledFunctions(lines, [outline, ...files.map((file) => file.outline)])) {
        tokens.push(range, 'function')
      }
      return tokens.build()
    },
  }
}

// The grammar cannot tell "run compose", a function of the project, from "run docker", a program.
function calledFunctions(lines, outlines) {
  const names = new Set(outlines.flatMap(functionNames))
  const ranges = []
  lines.forEach((line, number) => {
    const call = callAt(line)
    if (call?.kind !== 'function' || !names.has(call.name)) return
    ranges.push(new vscode.Range(number, call.start, number, call.start + call.name.length))
  })
  return ranges
}

// The grammar cannot tell "env is production" from "hash is expected", where expected is a
// variable. A word is a choice only when the param or the env on the left lists it.
function comparedChoices(lines) {
  const ranges = []
  const topChoices = new Map()
  let choices = topChoices
  lines.forEach((line, number) => {
    if (/^\s*(?:task|function)\s/.test(line.code)) choices = new Map(topChoices)
    const input = line.code.match(INPUT)
    if (input) choices.set(input[1], input[2].split(/\sor\s/).map((choice) => choice.trim()))

    for (const match of withoutCommand(line).matchAll(COMPARISON)) {
      if (!choices.get(match[1])?.includes(match[2])) continue
      const end = match.index + match[0].length
      ranges.push(new vscode.Range(number, end - match[2].length, number, end))
    }
  })
  return ranges
}

module.exports = { colorProvider, tokenTypes }
