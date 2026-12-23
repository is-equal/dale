// A line has its `text`, its `code` and what the lines above say about it. The code has the length of
// the text, with spaces in the place of the parts that do not matter, so a position in the code is a
// position in the file.

// The guards on each side refuse a part of a word with an accent, such as "publica" in "publicação".
const NAME = '(?<![\\w-]|[^\\x00-\\x7F])[A-Za-z_][\\w-]*(?![\\w-]|[^\\x00-\\x7F])'
// The type that a value gets when a task reads it, as in "last: number = run ./last".
const TYPE = '(?:(?:list\\s+of\\s+)?(?:text|number|version|json|secret)|yes\\s+or\\s+no)'
const TEXTS = /"(?:[^"\\]|\\.)*(?:"|\\?$)|'[^']*(?:'|$)/g
const COMMENT = /^\s*#.*/
const COMMAND = /(?<=^\s*check\s(?!\s*=\s)|(?:^|\s)run\s).*/
const BEFORE_FUNCTION = new RegExp(
  `^\\s*(?:check\\s+(?!=\\s)|(?:(?:env\\s+)?${NAME}\\s*(?::\\s*${TYPE}\\s*)?=\\s*|return\\s+)?(?:in\\s+(?:${NAME}\\s+)?)?(?:quiet\\s+)?run\\s+)`,
)
const BEFORE_TASK = /^\s*needs\s+/
const BEFORE_PARALLEL_TASK = /^\s*/
const FIRST_LINE = { continuesCommand: false, isParallel: false }

function blank(text) {
  return ' '.repeat(text.length)
}

function readLines(text) {
  let above = FIRST_LINE
  return text.split(/\r\n|\r|\n/).map((each) => {
    const line = createLine(each, above)
    above = { continuesCommand: commandGoesOn(line), isParallel: parallelGoesOn(line) }
    return line
  })
}

function createLine(text, { continuesCommand, isParallel }) {
  const code = continuesCommand ? onlyLastBrace(text) : text.replace(COMMENT, blank).replace(TEXTS, blank)
  return { text, code, continuesCommand, isParallel }
}

function cutLine(line, end) {
  return createLine(line.text.slice(0, end), line)
}

function commandGoesOn({ text, code, continuesCommand }) {
  return text.endsWith('\\') && (continuesCommand || COMMAND.test(code))
}

function parallelGoesOn({ code, isParallel }) {
  if (/^\s*needs\s+parallel\s*\{/.test(code)) return true
  return isParallel && !/\{\s*$|^\s*\}/.test(code)
}

// The brace at the end of a command opens the block of that command.
function onlyLastBrace(text) {
  const brace = text.replace(TEXTS, blank).match(/(?<=^|\s)\{\s*$/)
  return brace ? blank(text.slice(0, brace.index)) + brace[0] : blank(text)
}

function isComment({ text, continuesCommand }) {
  return !continuesCommand && COMMENT.test(text)
}

// A command belongs to the program that it calls, so its words are not words of dale.
function withoutCommand(line) {
  return line.code.replace(COMMAND, blank)
}

// Double quotes insert ${name}, and single quotes do not.
function withoutRawTexts(line) {
  if (isComment(line)) return blank(line.text)
  return line.text.replace(TEXTS, (text) => (text[0] === "'" ? blank(text) : text))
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
function variableAt(line, character) {
  const inserted = nameAt(withoutRawTexts(line), character, new RegExp(`(\\$\\{)(${NAME})`, 'g'))
  if (inserted) return inserted
  if (BEFORE_TASK.test(line.code) || line.isParallel) return undefined
  const code = withoutCommand(line).replace(/^\s*env\s/, blank)
  return nameAt(code, character, new RegExp(`((?:^|[^\\w$-]))(${NAME})`, 'g'))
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
  callAt,
  callPlace,
  cutLine,
  isComment,
  readLines,
  variableAt,
  withoutCommand,
  withoutRawTexts,
}
