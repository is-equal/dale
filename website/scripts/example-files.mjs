import { existsSync, readdirSync } from 'node:fs'
import { join, posix, sep } from 'node:path'
import { exampleOf } from '../src/plugins/example-files.mjs'

/** @typedef {Map<string, string>} Files The text of each file, by its path. */

/** The folders of examples/ whose files are not complete examples. ../../examples/README.md says what each one has. */
const otherKinds = ['pieces', 'wrong', 'calls']
const call = /^\$ dale [^\n]*\n$/

/**
 * The problems between the pages and the files of examples/, one line each: a dale block with its code in
 * the page, a name of a file that does not exist, a file that two blocks name, a translation that names
 * other files than its English page, a file that no page names, and a call of dale outside calls/.
 * @type {(pages: Files, files: Files) => string[]}
 */
export function exampleProblems(pages, files) {
  const problems = []
  /** @type {Map<string, string[]>} */
  const named = new Map()
  /** @type {Map<string, string>} */
  const firstBlock = new Map()
  for (const [page, text] of pages) {
    const isEnglish = !/^(pt-br|es)\//.test(page)
    const names = []
    for (const block of daleBlocks(text)) {
      const at = `${page}:${block.line}`
      const example = fileOfBlock(block.meta)
      if (typeof example === 'string') problems.push(`${at}: ${example}`)
      else if (!example) problems.push(`${at}: the dale code is in the page. Move it to a file of examples/, and name the file with file="…".`)
      else if (block.hasCode) problems.push(`${at}: the block names ${example.file} and has code too. Write the code only in the file.`)
      else if (!files.has(example.file)) problems.push(`${at}: examples/${example.file} does not exist.`)
      if (!example || typeof example === 'string') continue
      names.push(example.file)
      // A translation names the files of its English page, so only the English pages can repeat a file.
      if (!isEnglish) continue
      const first = firstBlock.get(example.file)
      if (first) problems.push(`${at}: the block of ${first} names examples/${example.file} too. Each block has its own file.`)
      else firstBlock.set(example.file, at)
    }
    named.set(page, names)
  }
  for (const [page, names] of named) {
    const english = named.get(page.replace(/^(pt-br|es)\//, ''))
    if (english && english.join('\n') !== names.join('\n')) {
      problems.push(`${page}: names other files of examples/ than the English page, or in another order.`)
    }
  }
  const used = new Set([...named.values()].flat())
  // A Set visits the files that the loop adds, so an include of an included file counts too.
  for (const file of used) for (const included of includedBy(file, files)) used.add(included)
  for (const [file, text] of files) {
    if (!used.has(file)) problems.push(`examples/${file}: no page names this file. Name it in a page, or delete it.`)
    const isCall = file.startsWith('calls/')
    if (isCall && !call.test(text)) problems.push(`examples/${file}: a file of calls/ is one call of dale, such as "$ dale greet --name=Ana".`)
    if (!isCall && text.startsWith('$ ')) problems.push(`examples/${file}: a call of dale is no dale code. Move it to examples/calls/.`)
  }
  return problems
}

/**
 * Each dale block of a page, with the line of its fence.
 * @param {string} text
 */
function daleBlocks(text) {
  const blocks = []
  const lines = text.split('\n')
  for (let i = 0; i < lines.length; i++) {
    const open = lines[i].match(/^( *)```(\S*)(.*)$/)
    if (!open) continue
    const close = lines.findIndex((line, j) => j > i && line === `${open[1]}\`\`\``)
    if (close < 0) break
    if (open[2] === 'dale') blocks.push({ line: i + 1, meta: open[3].trim(), hasCode: close > i + 1 })
    i = close
  }
  return blocks
}

/**
 * The file that a block names, or the problem of its name as a text.
 * @param {string} meta
 */
function fileOfBlock(meta) {
  try {
    return exampleOf(meta)
  } catch (error) {
    return error instanceof Error ? error.message : String(error)
  }
}

/** @type {(file: string, files: Files) => string[]} */
function includedBy(file, files) {
  return [...(files.get(file) ?? '').matchAll(/^include "([^"]+)"/gm)].map(([, name]) => posix.join(pageFolder(file), name))
}

/**
 * The folder of the complete examples of the page of a file. A piece, a mistake and a call include from there,
 * because the included files of a page are beside its complete examples.
 * @param {string} file
 */
export function pageFolder(file) {
  const [kind, ...rest] = file.split('/')
  return posix.dirname(otherKinds.includes(kind) ? rest.join('/') : file)
}

/** @param {string} folder */
export function listFiles(folder) {
  if (!existsSync(folder)) return []
  return readdirSync(folder, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => join(entry.parentPath, entry.name).slice(folder.length).split(sep).join('/'))
    .map((path) => path.replace(/^\//, ''))
}
