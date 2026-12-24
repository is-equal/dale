const { NAME, TYPE } = require('./line')

const DECLARATION = /^(\s*(task|function)\s+)([^\s{=]+)/
const WHOLE_NAME = new RegExp(`^${NAME}$`)
const NAMED_VALUE = new RegExp(`^(\\s*(?:param|env|for)\\s+)(${NAME})`)
const ASSIGNMENT = new RegExp(`^(\\s*)(${NAME})\\s*(?::\\s*${TYPE}\\s*)?=(?:\\s|$)`)
const FIELDS_BLOCK = /(?:=\s*json|^\s*(?:query|header|body\s+(?:json|form)))\s*\{\s*$/
const HELP = /^\s*help\s+"((?:[^"\\]|\\.)*)"/

// Finds the tasks, the functions and the names of the values, line by line. It does not check the
// file, so a half-typed line only gives fewer names. A block with a wrong name is not in the result,
// but its values belong to it and not to the top of the file. The fields of a block such as json { }
// or header { } are not values.
function readOutline(lines) {
  const blocks = []
  const variables = []
  let block
  let depth = 0
  let fieldsDepth
  lines.forEach((line, number) => {
    const { code } = line
    const declaration = code.match(DECLARATION)
    if (declaration) {
      block = createBlock(declaration, number)
      if (WHOLE_NAME.test(block.name)) blocks.push(block)
      depth = 0
      fieldsDepth = undefined
    } else if (fieldsDepth === undefined) {
      const variable = code.match(NAMED_VALUE) ?? code.match(ASSIGNMENT)
      if (variable) variables.push({ name: variable[2], line: number, start: variable[1].length, block })
    }
    if (!block) return
    block.last = number
    if (/^\s*help\s/.test(code)) block.help ??= readHelp(line.text)
    if (/^\s*param\s/.test(code)) block.params.push(line.text.trim())
    if (FIELDS_BLOCK.test(code)) fieldsDepth ??= depth
    depth += braceChange(code)
    if (depth <= fieldsDepth) fieldsDepth = undefined
    if (depth <= 0) block = undefined
  })
  return { blocks, variables }
}

function createBlock(declaration, line) {
  const [, before, kind, name] = declaration
  return { kind, name, line, start: before.length, last: line, help: undefined, params: [] }
}

// The outline of the editor shows the help on one line.
function readHelp(text) {
  return text.match(HELP)?.[1].replace(/\\(.)/g, (_, letter) => (letter === 'n' ? ' ' : letter))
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

function functionNames(outline) {
  return outline.blocks.filter(({ kind }) => kind === 'function').map(({ name }) => name)
}

module.exports = { blockAt, functionNames, readOutline }
