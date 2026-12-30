const maxColumns = 80

/** @typedef {{ code: string, index: number }} Line */

/**
 * The dale lines with a tab or over 80 columns, as "file:line: problem".
 * @type {(path: string, text: string) => string[]}
 */
export function formatProblems(path, text) {
  const lines = text.split('\n').map((code, index) => ({ code, index }))
  const daleLines = path.endsWith('.dale') ? lines : daleLinesOfPage(lines)
  return daleLines.flatMap(({ code, index }) =>
    problemsOf(code).map((problem) => `${path}:${index + 1}: ${problem}`),
  )
}

/** @param {string} code */
function problemsOf(code) {
  const problems = []
  if (code.includes('\t')) problems.push('has a tab. Use two spaces.')
  if (code.length > maxColumns) {
    problems.push(`has ${code.length} columns. The limit is ${maxColumns}.`)
  }
  return problems
}

/** @param {Line[]} lines */
function daleLinesOfPage(lines) {
  const end = lines.findIndex(({ code }, index) => index > 0 && code === '---')
  return [
    ...frontmatterCode(lines.slice(0, end + 1)),
    ...fencedCode(lines.slice(end + 1)),
  ]
}

/** @param {Line[]} lines */
function fencedCode(lines) {
  const found = []
  /** @type {{ indent: string, lang: string } | undefined} */
  let fence
  for (const line of lines) {
    const mark = line.code.match(/^( *)```(\w*)/)
    if (mark) fence = fence ? undefined : { indent: mark[1], lang: mark[2] }
    else if (fence?.lang === 'dale') {
      found.push({ ...line, code: line.code.slice(fence.indent.length) })
    }
  }
  return found
}

/**
 * The forms of a word and the code of an exercise. Both start at column 5.
 * @param {Line[]} lines
 */
function frontmatterCode(lines) {
  const found = []
  let keyIndent = -1
  for (const line of lines) {
    const indent = line.code.search(/\S/)
    const key = line.code.match(/^( *)(forms|before|start|after|solution): */)
    if (key) {
      keyIndent = key[1].length
      const code = withoutQuotes(line.code.slice(key[0].length))
      found.push({ ...line, code })
    } else if (indent >= 0 && indent <= keyIndent) keyIndent = -1
    else if (keyIndent >= 0) {
      found.push({ ...line, code: withoutQuotes(line.code.slice(4)) })
    }
  }
  return found
}

/** @param {string} value */
function withoutQuotes(value) {
  return value.replace(/^(['"])(.*)\1$/, '$2')
}
