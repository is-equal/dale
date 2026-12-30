import { readFileSync } from 'node:fs'

/** The folder with the dale code of the pages. */
export const examples = new URL('../../../examples/', import.meta.url)

const fileAttribute = /(?:^| )file="([^"]*)"/

/**
 * Gives the file of examples/ that the meta of a block names, and the rest of the meta. Gives undefined
 * for a block that names no file.
 * @type {(meta: string) => { file: string, meta: string } | undefined}
 */
export function exampleOf(meta) {
  const found = meta.match(fileAttribute)
  if (!found) return undefined
  const file = found[1]
  // Only plain names, because a ".." would read outside the folder of the examples.
  if (!/^([\w-]+\/)*[\w-]+\.dale$/.test(file)) {
    throw new Error(`file="${file}" is not a path of examples/ such as "words/run/basic-example.dale"`)
  }
  return { file, meta: meta.replace(fileAttribute, '').trim() }
}

/**
 * The code of a file of examples/, without its last line break, as a block of a page has it.
 * @param {string} file
 */
export function exampleText(file) {
  return readFileSync(new URL(file, examples), 'utf8').replace(/\n$/, '')
}

/**
 * The text of a page with the code of each file that its dale blocks name, for the scripts that read the pages.
 * @param {string} page
 */
export function withExampleFiles(page) {
  return page.replace(/^( *)```dale([^\n]*)\n\1```$/gm, (block, indent, meta) => {
    const example = exampleOf(meta.trim())
    if (!example) return block
    const code = exampleText(example.file).replace(/^(?=.)/gm, indent)
    return `${indent}\`\`\`dale${example.meta ? ` ${example.meta}` : ''}\n${code}\n${indent}\`\`\``
  })
}

/**
 * The plugin of the Markdown processor that fills each dale block that names a file, for example
 * ```dale file="words/run/basic-example.dale"```, with the code of that file. It runs before the code
 * blocks become HTML, so Expressive Code, LineByLine and the text versions read the code as if the page had it.
 * @type {() => import('@astrojs/markdown-satteri').SatteriResolvedOptions['mdastPlugins'][number]}
 */
export function exampleFiles() {
  return {
    name: 'dale-example-files',
    code(node, context) {
      if (node.lang !== 'dale') return
      const example = exampleOf(node.meta ?? '')
      if (!example) return
      if (node.value !== '') throw new Error(`the block of ${example.file} has code in the page. Write the code only in the file.`)
      context.setProperty(node, 'value', exampleText(example.file))
      context.setProperty(node, 'meta', example.meta || null)
    },
  }
}
