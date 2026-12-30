import { InlineStyleAnnotation } from '@astrojs/starlight/expressive-code'

const TEXT_OR_COMMENT = /"""[\s\S]*?"""|"(?:[^"\\\n]|\\.)*"|(?<=^|\s)#.*/gm
const INPUT = /^\s*(?:param|env) ([\w-]+): ([^=]*)/
const NEW_NAME = /(?<=^\s*(?:task [\w-]+ )?)(task|function|lock|param|for) ([A-Z]+)(?![\w-])/g
/** @type {Record<string, string>} */
const NAME_SCOPES = {
  task: 'entity.name.function',
  function: 'entity.name.function',
  lock: 'variable.other.enummember',
  param: 'variable.parameter',
  for: 'variable.parameter',
}
const COMPARISON = /([\w-]+)\s+is\s+(?:not\s+)?(\w[\w.-]*)/g
const CALL = /^(\s*check\s+|(?:.*?\s)?run\s+)([\w-]+)(?=\s|$)/
const GIVEN = /(?<=\s)([A-Za-z_][\w-]*)=(\S*)/g
const PLAIN = /\$\{[^}]*\}|[^\s$]+/g
const NUMBER = /^(?:\d+|v?\d+(?:\.\d+)+(?:[-+].*)?)$/

/**
 * @typedef {import('@astrojs/starlight/expressive-code').ExpressiveCodeTheme} Theme
 * @typedef {{ line: number, columnStart: number, columnEnd: number, scope: string }} Place
 */

/**
 * Colors the cases that the grammar cannot tell, like editors/vscode/src/colors.js does: "run compose"
 * or "check compose" calls a function when the code declares it, the call gives it values with
 * name=value, and in "env is production" the last word is a choice when the param or the env lists it.
 * @returns {import('@astrojs/starlight/expressive-code').ExpressiveCodePlugin}
 */
export function daleMeaning() {
  return {
    name: 'dale-meaning',
    hooks: {
      postprocessAnalyzedCode: ({ codeBlock, styleVariants }) => {
        if (codeBlock.language !== 'dale') return
        const lines = codeBlock.getLines()
        for (const { line, columnStart, columnEnd, scope } of meaningOf(codeBlock.code)) {
          paint(lines[line], { columnStart, columnEnd }, scope, styleVariants)
        }
      },
    },
  }
}

/** @type {(code: string) => Place[]} */
export function meaningOf(code) {
  const lines = code.replace(TEXT_OR_COMMENT, blank).split('\n')
  return [...placesForNames(lines), ...comparedChoices(lines), ...functionCalls(lines)]
}

/**
 * The form of a word, such as "param NAME: text", shows the place of a name. The grammar takes the
 * capitals for an error.
 * @type {(lines: string[]) => Place[]}
 */
function placesForNames(lines) {
  return lines.flatMap((text, line) =>
    [...text.matchAll(NEW_NAME)].map(({ index, 1: word, 2: name }) => part(line, index + word.length + 1, name, NAME_SCOPES[word])),
  )
}

/**
 * Keeps the length and the line breaks, so a position stays the same.
 * @param {string} text
 */
function blank(text) {
  return text.replace(/[^\n]/g, ' ')
}

/** @type {(line: number, columnStart: number, text: string, scope: string) => Place} */
function part(line, columnStart, text, scope) {
  return { line, columnStart, columnEnd: columnStart + text.length, scope }
}

/** @type {(lines: string[]) => Place[]} */
function comparedChoices(lines) {
  /** @type {Map<string, string[]>} */
  const topChoices = new Map()
  let choices = topChoices
  return lines.flatMap((text, line) => {
    if (/^(?:task|function)\s/.test(text)) choices = new Map(topChoices)
    const input = text.match(INPUT)
    if (input) choices.set(input[1], input[2].trim().split(' or '))
    return [...text.matchAll(COMPARISON)]
      .filter(([, name, word]) => choices.get(name)?.includes(word))
      .map(({ index, 0: all, 2: word }) => part(line, index + all.length - word.length, word, 'variable.other.enummember'))
  })
}

/** @type {(lines: string[]) => Place[]} */
function functionCalls(lines) {
  const functions = new Set(lines.map((text) => text.match(/^function ([\w-]+)/)?.[1]))
  return lines.flatMap((text, line) => {
    const call = text.match(CALL)
    if (!call || !functions.has(call[2])) return []
    return [part(line, call[1].length, call[2], 'entity.name.function'), ...givenValues(text, line, call[0].length)]
  })
}

/** @type {(text: string, line: number, start: number) => Place[]} */
function givenValues(text, line, start) {
  return [...text.slice(start).matchAll(GIVEN)].flatMap(({ index, 1: name, 2: value }) => {
    const nameStart = start + index
    const valueStart = nameStart + name.length + 1
    const scope = NUMBER.test(value) ? 'constant.numeric' : 'variable.other.enummember'
    const words = [...value.matchAll(PLAIN)].filter(([word]) => !word.startsWith('${'))
    return [
      part(line, nameStart, name, 'variable.parameter'),
      part(line, valueStart - 1, '=', 'keyword.operator.assignment'),
      ...words.map((word) => part(line, valueStart + word.index, word[0], scope)),
    ]
  })
}

/**
 * @param {import('@astrojs/starlight/expressive-code').ExpressiveCodeLine} line
 * @param {{ columnStart: number, columnEnd: number }} inlineRange
 * @param {string} scope
 * @param {{ theme: Theme }[]} styleVariants
 */
function paint(line, inlineRange, scope, styleVariants) {
  styleVariants.forEach(({ theme }, styleVariantIndex) => {
    const color = colorOf(theme, scope)
    // "later" wins over the color that the grammar gave to the same word.
    if (color) line.addAnnotation(new InlineStyleAnnotation({ styleVariantIndex, color, inlineRange, renderPhase: 'later' }))
  })
}

/** @type {(theme: Theme, scope: string) => string | undefined} */
function colorOf(theme, scope) {
  /** @type {{ length: number, color?: string }} */
  let best = { length: 0 }
  for (const { scope: scopes, settings } of theme.settings) {
    for (const candidate of [scopes ?? []].flat()) {
      const matches = scope === candidate || scope.startsWith(candidate + '.')
      if (matches && settings.foreground && candidate.length >= best.length) {
        best = { length: candidate.length, color: settings.foreground }
      }
    }
  }
  return best.color
}
