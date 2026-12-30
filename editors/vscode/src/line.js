// A line has its `text`, its `code` and what the lines above say about it. The code has the length of
// the text, with spaces in the place of the parts that do not matter, so a position in the code is a
// position in the file.

// The guards on each side refuse a part of a word with an accent, such as "publica" in "publicação".
const NAME_START = '(?<![\\w@-]|[^\\x00-\\x7F])'
const NAME_REST = '[A-Za-z_][\\w-]*(?![\\w-]|[^\\x00-\\x7F])'
// A name that a person creates.
const NAME = NAME_START + NAME_REST
// A name in a place that uses a value. The ones that dale gives begin with @, such as @root.
const VALUE = `${NAME_START}@?${NAME_REST}`
// The type that a value gets when a task reads it, as in "last: number = run ./last".
const TYPE = '(?:(?:list\\s+of\\s+)?(?:text|number|version|json|secret)|yes\\s+or\\s+no)'
const LONG_QUOTES = '"""'
// The start of a long text, a text, a pattern such as /^v[0-9]+/m or a comment.
const PART = /"""|"(?:[^"\\]|\\.)*(?:"|\\?$)|(?<=\s(?:find|extract|matches|replace)\s+)\/(?:[^/\\]|\\.)*(?:\/[a-z]*|\\?$)|(?<=^|\s)#.*/g
// "check request" calls an address, and not a program. Only one space goes between the two words, because
// in 'check "x" request' the text is blank here, and request is an argument.
const COMMAND = /(?<=^\s*check\s(?!\s*=\s|request\s)|(?:^|\s)run\s).*/
const BEFORE_FUNCTION = new RegExp(
  `^\\s*(?:check(?!\\s+=\\s|\\srequest\\s)\\s+|(?:(?:env\\s+)?${NAME}\\s*(?::\\s*${TYPE}\\s*)?=\\s*|return\\s+)?(?:in\\s+(?:${VALUE}\\s+)?)?(?:quiet\\s+)?run\\s+)`,
)
const BEFORE_TASK = /^\s*needs\s+/
const BEFORE_PARALLEL_TASK = /^\s*/
const FIRST_LINE = { continuesCommand: false, isParallel: false, isInLongText: false }

function blank(text) {
  return ' '.repeat(text.length)
}

function readLines(text) {
  let above = FIRST_LINE
  return text.split(/\r\n|\r|\n/).map((each) => {
    const line = createLine(each, above)
    above = { continuesCommand: commandGoesOn(line), isParallel: parallelGoesOn(line), isInLongText: line.opensLongText }
    return line
  })
}

function createLine(text, { continuesCommand, isParallel, isInLongText }) {
  const parts = readParts(text, isInLongText)
  const code = continuesCommand ? onlyLastBrace(parts.code) : parts.code
  return { text, code, continuesCommand, isParallel, isInLongText, opensLongText: parts.opensLongText, commentStart: parts.commentStart }
}

// The code of a line that starts inside a long text begins after the quotes that close it.
function readParts(text, isInLongText) {
  let code = ''
  let opensLongText = isInLongText
  while (code.length < text.length) {
    if (opensLongText) {
      const end = text.indexOf(LONG_QUOTES, code.length)
      if (end === -1) return { code: blank(text), opensLongText, commentStart: undefined }
      code = blank(text.slice(0, end + LONG_QUOTES.length))
      opensLongText = false
      continue
    }
    PART.lastIndex = code.length
    const part = PART.exec(text)
    if (!part) return { code: code + text.slice(code.length), opensLongText, commentStart: undefined }
    code += text.slice(code.length, part.index)
    if (part[0].startsWith('#')) return { code: code + blank(part[0]), opensLongText, commentStart: part.index }
    opensLongText = part[0] === LONG_QUOTES
    code += blank(part[0])
  }
  return { code, opensLongText, commentStart: undefined }
}

// A block on one line, as in "if watch { print name }", has several steps in the same line. Each piece is a line with
// only one of them, and with spaces in the place of the rest, so a position stays the same.
function stepsOf(line) {
  const steps = []
  let start = 0
  let isParallel = line.isParallel
  const add = (end, isLast = false) => {
    if (isLast || line.code.slice(start, end).trim()) steps.push({ ...onlyPart(line, start, end), isParallel, start, end })
    start = end
  }
  for (const { index, 0: brace } of withoutValues(line.code).matchAll(/[{}]/g)) {
    if (brace === '{') {
      const opensParallel = /^\s*needs\s+parallel\s*$/.test(blank(line.code.slice(0, start)) + line.code.slice(start, index))
      add(index + 1)
      isParallel = opensParallel
    } else {
      add(index)
      isParallel = false
    }
  }
  add(line.code.length, true)
  return steps.length > 1 ? steps : [{ ...line, start: 0, end: line.text.length }]
}

function onlyPart(line, start, end) {
  const only = (text) => blank(text.slice(0, start)) + text.slice(start, end) + blank(text.slice(end))
  return { ...line, text: only(line.text), code: only(line.code) }
}

// The step where the person is. At a brace, it is the one before it.
function stepAt(line, character) {
  const steps = stepsOf(line)
  return steps.find(({ end }) => character <= end) ?? steps.at(-1)
}

function withoutValues(code) {
  return code.replace(/\$\{[^}]*\}/g, blank)
}

// How many blocks the line opens, less the ones that it closes.
function braceChange(code) {
  const braces = withoutValues(code)
  return braces.split('{').length - braces.split('}').length
}

function cutLine(line, end) {
  return createLine(line.text.slice(0, end), line)
}

function commandGoesOn({ text, code, continuesCommand, opensLongText, commentStart }) {
  const isCommand = continuesCommand || COMMAND.test(code)
  return isCommand && (opensLongText || (text.endsWith('\\') && commentStart === undefined))
}

function parallelGoesOn({ code, isParallel }) {
  if (/^\s*needs\s+parallel\s*\{/.test(code)) return braceChange(code) > 0
  return isParallel && !/\{\s*$|^\s*\}/.test(code)
}

// The brace at the end of a command opens the block of that command.
function onlyLastBrace(code) {
  const brace = code.match(/(?<=^|\s)\{\s*$/)
  return brace ? blank(code.slice(0, brace.index)) + brace[0] : blank(code)
}

function isComment({ commentStart }) {
  return commentStart !== undefined
}

// A command belongs to the program that it calls, so its words are not words of dale.
function withoutCommand(line) {
  return line.code.replace(COMMAND, blank)
}

// A text and a pattern insert ${name}, but a comment and \${name} do not.
function withoutRawTexts({ text, commentStart }) {
  const written = commentStart === undefined ? text : text.slice(0, commentStart) + blank(text.slice(commentStart))
  return written.replace(/\\./g, blank)
}

// Only the word right after run, check or needs is a call: in "run docker build", build is an argument.
function callAt(line) {
  const place = callPlace(line)
  if (!place) return undefined
  const name = line.code.slice(place.start).match(new RegExp(`^${NAME}(?=\\s|$)`))?.[0]
  if (!name || (place.kind === 'task' && name === 'parallel')) return undefined
  return { kind: place.kind, name, start: place.start }
}

function callPlace({ code, isParallel }) {
  if (isParallel) return { kind: 'task', start: code.match(BEFORE_PARALLEL_TASK)[0].length }
  const task = code.match(BEFORE_TASK)
  if (task) return { kind: 'task', start: task[0].length }
  const called = code.match(BEFORE_FUNCTION)
  if (called) return { kind: 'function', start: called[0].length }
  return undefined
}

// In a text or in the arguments of a program, only ${name} is a variable. Elsewhere the name stands
// alone, as in "if watch".
function variableAt(wholeLine, character) {
  const line = stepAt(wholeLine, character)
  const inserted = nameAt(withoutRawTexts(line), character, new RegExp(`(\\$\\{)(${VALUE})`, 'g'))
  if (inserted) return inserted
  if (BEFORE_TASK.test(line.code) || line.isParallel) return undefined
  const code = withoutCommand(line).replace(/^\s*env\s/, blank)
  return nameAt(code, character, new RegExp(`((?:^|[^\\w$-]))(${VALUE})`, 'g'))
}

function nameAt(text, character, names) {
  for (const match of text.matchAll(names)) {
    const start = match.index + match[1].length
    if (character >= start && character <= start + match[2].length) return match[2]
  }
  return undefined
}

module.exports = {
  NAME,
  TYPE,
  VALUE,
  braceChange,
  callAt,
  callPlace,
  cutLine,
  isComment,
  readLines,
  stepAt,
  stepsOf,
  variableAt,
  withoutCommand,
  withoutRawTexts,
}
