import { select } from '@astrojs/starlight/expressive-code/hast'

/**
 * The copy button of a terminal block gives only the commands, because the output is not for typing.
 * The search skips the hidden name of the block, or "window" finds every page with a terminal.
 * @returns {import('@astrojs/starlight/expressive-code').ExpressiveCodePlugin}
 */
export function terminalCopy() {
  return {
    name: 'terminal-copy',
    hooks: {
      postprocessRenderedBlock: ({ codeBlock, renderData }) => {
        if (codeBlock.language !== 'terminal') return
        const frame = renderData.blockAst
        const hiddenName = select('figcaption .sr-only', frame)
        if (hiddenName) hiddenName.properties.dataPagefindIgnore = ''
        const commands = commandsOf(codeBlock.code)
        if (commands.length === 0) {
          const copy = select('.copy', frame)
          frame.children = frame.children.filter((child) => child !== copy)
          return
        }
        // The script of Expressive Code turns each \x7F into a line break.
        const button = select('.copy button', frame)
        if (!button) throw new Error('terminal-copy: Expressive Code wrote no copy button')
        button.properties.dataCode = commands.join('\x7F')
      },
    },
  }
}

/** @param {string} code */
export function commandsOf(code) {
  return code
    .split('\n')
    .filter((line) => line.startsWith('$ '))
    .map((line) => line.slice(2).trimEnd())
}
