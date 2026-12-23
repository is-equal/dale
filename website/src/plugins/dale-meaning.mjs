import { InlineStyleAnnotation } from '@astrojs/starlight/expressive-code'

/**
 * Colors the two cases that the grammar cannot tell, like the VS Code extension does: "run compose"
 * or "check compose" calls a function when the code declares it, and in "env is production" the last
 * word is a choice when the param lists it.
 */
export function daleMeaning() {
  return {
    name: 'dale-meaning',
    hooks: {
      postprocessAnalyzedCode: ({ codeBlock, styleVariants }) => {
        if (codeBlock.language !== 'dale') return
        const functions = declaredFunctions(codeBlock.code)
        const choices = declaredChoices(codeBlock.code)
        for (const line of codeBlock.getLines()) {
          const code = withoutText(line.text)
          paint(line, calledFunction(code, functions), 'entity.name.function', styleVariants)
          for (const range of comparedChoices(code, choices)) {
            paint(line, range, 'variable.other.enummember', styleVariants)
          }
        }
      },
    },
  }
}

function declaredFunctions(code) {
  return new Set([...code.matchAll(/^function ([\w-]+)/gm)].map((match) => match[1]))
}

function declaredChoices(code) {
  const params = [...code.matchAll(/^\s*param ([\w-]+): ([^=\n]*)/gm)]
  return new Map(params.map(([, name, type]) => [name, type.trim().split(' or ')]))
}

function withoutText(line) {
  const blank = (text) => ' '.repeat(text.length)
  return line.replace(/^\s*#.*/, blank).replace(/"(?:[^"\\]|\\.)*"|'[^']*'/g, blank)
}

function calledFunction(code, functions) {
  const call = code.match(/^(\s*check\s+|(?:.*?\s)?run\s+)([\w-]+)(?=\s|$)/)
  if (!call || !functions.has(call[2])) return undefined
  return { columnStart: call[1].length, columnEnd: call[0].length }
}

function comparedChoices(code, choices) {
  return [...code.matchAll(/([\w-]+)\s+is\s+(?:not\s+)?([\w-]+)/g)]
    .filter(([, name, word]) => choices.get(name)?.includes(word))
    .map((match) => {
      const columnEnd = match.index + match[0].length
      return { columnStart: columnEnd - match[2].length, columnEnd }
    })
}

function paint(line, inlineRange, scope, styleVariants) {
  if (!inlineRange) return
  styleVariants.forEach(({ theme }, styleVariantIndex) => {
    const color = colorOf(theme, scope)
    // "later" wins over the color that the grammar gave to the same word.
    if (color) line.addAnnotation(new InlineStyleAnnotation({ styleVariantIndex, color, inlineRange, renderPhase: 'later' }))
  })
}

function colorOf(theme, scope) {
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
