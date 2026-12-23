import { ExpressiveCodeAnnotation } from '@astrojs/starlight/expressive-code'

/** Keeps an option such as "--tags" on one line, because the browser can break a line after a hyphen. */
export function wholeOptions() {
  return {
    name: 'whole-options',
    hooks: {
      postprocessAnalyzedCode: ({ codeBlock }) => {
        for (const line of codeBlock.getLines()) {
          for (const match of line.text.matchAll(/--[\w-]+/g)) {
            const inlineRange = { columnStart: match.index, columnEnd: match.index + match[0].length }
            line.addAnnotation(new OnOneLine({ inlineRange, renderPhase: 'latest' }))
          }
        }
      },
    },
  }
}

class OnOneLine extends ExpressiveCodeAnnotation {
  render({ nodesToTransform }) {
    return nodesToTransform.map((node) => ({
      type: 'element',
      tagName: 'span',
      properties: { style: 'white-space:nowrap' },
      children: [node],
    }))
  }
}
