// Each function here reads one line and gives back a line of the same length, or a place in it. The
// parts that do not matter become spaces, so a position in the result is a position in the file.

const NAME = '[A-Za-z_][\\w-]*'
const TEXTS = /"(?:[^"\\]|\\.)*(?:"|\\?$)|'[^']*(?:'|$)/g
const COMMENT = /^\s*#.*/
const COMMAND = /(?<=^\s*check\s(?!\s*=\s)|(?:^|\s)run\s).*/
const BEFORE_FUNCTION = new RegExp(
  `^\\s*(?:(?:env\\s+)?${NAME}\\s*=\\s*|return\\s+)?(?:in\\s+(?:${NAME}\\s+)?)?(?:quiet\\s+)?run\\s+`,
)
const BEFORE_TASK = /^\s*needs\s+/
const BEFORE_PARALLEL_TASK = /^\s*/

function blank(text) {
  return ' '.repeat(text.length)
}

function codeOnly(line) {
  return line.replace(COMMENT, blank).replace(TEXTS, blank)
}

// A command belongs to the program that it calls, so its words are not words of dale.
function withoutCommand(line) {
  return codeOnly(line).replace(COMMAND, blank)
}

// Double quotes insert ${name}, and single quotes do not.
function withoutRawTexts(line) {
  return line.replace(COMMENT, blank).replace(TEXTS, (text) => (text[0] === "'" ? blank(text) : text))
}

function insideParallel(lines, number) {
  for (let current = number - 1; current >= 0; current--) {
    const code = codeOnly(lines[current])
    if (/^\s*needs\s+parallel\s*\{/.test(code)) return true
    if (/\{\s*$|^\s*\}/.test(code)) return false
  }
  return false
}

// Only the word right after run or needs is a call: in "run docker build", build is an argument.
function callAt(lines, number) {
  const code = codeOnly(lines[number])
  const place = callPlace(code, insideParallel(lines, number))
  if (!place) return undefined
  const name = code.slice(place.start).match(new RegExp(`^${NAME}(?=\\s|$)`))?.[0]
  if (!name || (place.kind === 'task' && name === 'parallel')) return undefined
  return { kind: place.kind, name, start: place.start }
}

function callPlace(code, isParallel) {
  if (isParallel) return { kind: 'task', start: code.match(BEFORE_PARALLEL_TASK)[0].length }
  const task = code.match(BEFORE_TASK)
  if (task) return { kind: 'task', start: task[0].length }
  const called = code.match(BEFORE_FUNCTION)
  if (called) return { kind: 'function', start: called[0].length }
  return undefined
}

// In a text or in the arguments of a program, only ${name} is a variable. Elsewhere the name stands
// alone, as in "if watch".
function variableAt(lines, number, character) {
  const line = lines[number]
  const inserted = nameAt(withoutRawTexts(line), character, new RegExp(`(\\$\\{)(${NAME})`, 'g'))
  if (inserted) return inserted
  if (BEFORE_TASK.test(line) || insideParallel(lines, number)) return undefined
  const code = withoutCommand(line).replace(/^\s*env\s/, blank)
  return nameAt(code, character, new RegExp(`((?:^|[^\\w$-]))(${NAME})`, 'g'))
}

function nameAt(line, character, names) {
  for (const match of line.matchAll(names)) {
    const start = match.index + match[1].length
    if (character >= start && character <= start + match[2].length) return match[2]
  }
  return undefined
}

module.exports = {
  NAME,
  callAt,
  callPlace,
  codeOnly,
  insideParallel,
  variableAt,
  withoutCommand,
  withoutRawTexts,
}
