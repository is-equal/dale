const { NAME, codeOnly } = require('./line')

const DECLARATION = new RegExp(`^(\\s*(task|function)\\s+)(${NAME})`)
const NAMED_VALUE = new RegExp(`^(\\s*(?:param|env|for)\\s+)(${NAME})`)
const ASSIGNMENT = new RegExp(`^(\\s*)(${NAME})\\s*=(?:\\s|$)`)
const HELP = /^\s*help\s+"((?:[^"\\]|\\.)*)"/

// Finds the tasks, the functions and the names of the values, line by line. It does not check the
// file, so a half-typed line only gives fewer names.
function readOutline(lines) {
  const blocks = []
  const variables = []
  let block
  let depth = 0
  lines.forEach((line, number) => {
    const code = codeOnly(line)
    const declaration = code.match(DECLARATION)
    if (declaration) {
      block = createBlock(declaration, number)
      blocks.push(block)
      depth = 0
    } else {
      const variable = code.match(NAMED_VALUE) ?? code.match(ASSIGNMENT)
      if (variable) variables.push({ name: variable[2], line: number, start: variable[1].length, block })
    }
    if (!block) return
    block.last = number
    block.help ??= line.match(HELP)?.[1].replace(/\\(.)/g, '$1')
    if (/^\s*param\s/.test(code)) block.params.push(line.trim())
    depth += braceChange(code)
    if (depth <= 0) block = undefined
  })
  return { blocks, variables }
}

function createBlock(declaration, line) {
  const [, before, kind, name] = declaration
  return { kind, name, line, start: before.length, last: line, help: undefined, params: [] }
}

// A brace opens a block at the end of a line and closes it at the start of one. The others belong to
// ${name} or to a command.
function braceChange(code) {
  const opens = /\{\s*$/.test(code) ? 1 : 0
  const closes = /^\s*\}/.test(code) ? 1 : 0
  return opens - closes
}

function blockAt(outline, line) {
  return outline.blocks.find((block) => block.line <= line && line <= block.last)
}

module.exports = { blockAt, readOutline }
