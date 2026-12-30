const vscode = require('vscode')
const { NAME, callAt, stepsOf, withoutCommand } = require('./line')
const { functionNames } = require('./outline')

const tokenTypes = new vscode.SemanticTokensLegend(['enumMember', 'function', 'parameter', 'operator', 'number'])
const INPUT = new RegExp(`^\\s*(?:param|env)\\s+(${NAME})\\s*:([^=]*)`)
// An option can start with a digit and have dots, as in 3.10 or t3.micro.
const COMPARISON = new RegExp(`(${NAME})\\s+is\\s+(?:not\\s+)?(\\w[\\w.-]*)`, 'g')
const GIVEN = /(?<=\s)([A-Za-z_][\w-]*)=(\S*)/g
const PLAIN = /\$\{[^}]*\}|[^\s$]+/g
const NUMBER = /^(?:\d+|v?\d+(?:\.\d+)+(?:[-+].*)?)$/

function colorProvider(project) {
  return {
    onDidChangeSemanticTokens: project.onDidChange,
    async provideDocumentSemanticTokens(document, token) {
      const { lines, outline } = project.read(document)
      const files = await project.otherFiles(document)
      if (token.isCancellationRequested) return undefined
      const tokens = new vscode.SemanticTokensBuilder(tokenTypes)
      for (const range of comparedChoices(lines)) tokens.push(range, 'enumMember')
      for (const { number, code, call } of calledFunctions(lines, [outline, ...files.map((file) => file.outline)])) {
        tokens.push(new vscode.Range(number, call.start, number, call.start + call.name.length), 'function')
        for (const { start, end, type } of givenValues(code, call)) {
          tokens.push(new vscode.Range(number, start, number, end), type)
        }
      }
      return tokens.build()
    },
  }
}

// The grammar cannot tell "run compose", a function of the project, from "run docker", a program.
function calledFunctions(lines, outlines) {
  const names = new Set(outlines.flatMap(functionNames))
  return lines
    .flatMap((line, number) => stepsOf(line).map((step) => ({ number, code: step.code, call: callAt(step) })))
    .filter(({ call }) => call?.kind === 'function' && names.has(call.name))
}

// "run push target=staging" gives a value to a function, but in "run make target=staging" the words
// belong to the program. The grammar already colors a text and ${name}.
function givenValues(code, call) {
  const parts = []
  const add = (start, text, type) => parts.push({ start, end: start + text.length, type })
  const afterName = call.start + call.name.length
  for (const { index, 1: name, 2: value } of code.slice(afterName).matchAll(GIVEN)) {
    const start = afterName + index
    const valueStart = start + name.length + 1
    add(start, name, 'parameter')
    add(start + name.length, '=', 'operator')
    for (const { index: place, 0: text } of value.matchAll(PLAIN)) {
      if (!text.startsWith('${')) add(valueStart + place, text, NUMBER.test(value) ? 'number' : 'enumMember')
    }
  }
  return parts
}

// The grammar cannot tell "env is production" from "hash is expected", where expected is a
// variable. A word is a choice only when the param or the env on the left lists it.
function comparedChoices(lines) {
  const ranges = []
  const topChoices = new Map()
  let choices = topChoices
  lines.flatMap((line, number) => stepsOf(line).map((step) => [step, number])).forEach(([line, number]) => {
    if (/^\s*(?:task|function)\s/.test(line.code)) choices = new Map(topChoices)
    const input = line.code.match(INPUT)
    if (input) choices.set(input[1], optionsOf(line, input))

    for (const match of withoutCommand(line).matchAll(COMPARISON)) {
      if (!choices.get(match[1])?.includes(match[2])) continue
      const end = match.index + match[0].length
      ranges.push(new vscode.Range(number, end - match[2].length, number, end))
    }
  })
  return ranges
}

// The code has spaces in the place of an option in quotes, so the options come from the text at the same place.
function optionsOf(line, input) {
  const written = line.text.slice(input[0].length - input[2].length, input[0].length)
  return written.split(/\sor\s/).map((option) => option.replace(/"/g, '').trim())
}

module.exports = { colorProvider, tokenTypes }
