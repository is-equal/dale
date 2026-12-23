import { existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join, sep } from 'node:path'

/** Gives the path and the text of each example that a page of the default language names. */
export function examplesOfPages(docs, includedFiles = {}) {
  const files = listFiles(docs)
    .filter((path) => /\.mdx?$/.test(path) && !/^(pt-br|es)\//.test(path))
    .map((path) => ({ path, text: readFileSync(join(docs, path), 'utf8') }))
    .filter((page) => frontmatter(page, 'example'))
    .map((page) => [examplePath(page), exampleText(page)])
  if (files.length === 0) throw new Error('no page has the frontmatter key "example"')
  const names = [...Object.keys(includedFiles), ...files.map(([name]) => name)]
  const repeated = names.filter((name, index) => names.indexOf(name) !== index)
  if (repeated.length > 0) throw new Error(`two sources write the same example: ${repeated.join(', ')}`)
  return new Map([...Object.entries(includedFiles), ...files])
}

/** outdated: files to write. unknown: ".dale" files that no page writes. */
export function compareExamples(folder, wanted) {
  const current = new Set(listFiles(folder).filter((path) => path.endsWith('.dale')))
  const isOutdated = ([path, text]) => !current.has(path) || readFileSync(join(folder, path), 'utf8') !== text
  return {
    outdated: [...wanted].filter(isOutdated).map(([path]) => path),
    unknown: [...current].filter((path) => !wanted.has(path)),
  }
}

export function writeExamples(folder, wanted, paths) {
  for (const path of paths) {
    mkdirSync(dirname(join(folder, path)), { recursive: true })
    writeFileSync(join(folder, path), wanted.get(path))
  }
}

function examplePath(page) {
  const path = frontmatter(page, 'example')
  // Only plain names, because a ".." would write outside the folder of the examples.
  if (!/^([\w-]+\/)*[\w-]+\.dale$/.test(path)) throw new Error(`${page.path}: "example" is not a path such as "words/run.dale": ${path}`)
  return path
}

function exampleText(page) {
  const codes = [...page.text.matchAll(/^( *)```dale([^\n]*)\n([\s\S]*?)\n\1```/gm)]
    .filter((fence) => !/\bfragment\b/.test(fence[2]))
    .map((fence) => fence[3].replaceAll(`\n${fence[1]}`, '\n').slice(fence[1].length))
  if (codes.length === 0) throw new Error(`${page.path}: has "example", but no dale code`)
  return `${comment(firstLine(page))}\n\n${merge(codes)}\n`
}

function comment(text) {
  const lines = ['#']
  for (const word of text.split(' ')) {
    const line = `${lines.at(-1)} ${word}`
    if (line.length <= 80) lines[lines.length - 1] = line
    else lines.push(`# ${word}`)
  }
  return lines.join('\n')
}

function firstLine(page) {
  const example = frontmatter(page, 'example')
  if (example === 'tutorial.dale') return 'The file at the end of the step-by-step guide'
  const key = example.startsWith('recipes/') ? 'title' : 'description'
  const text = frontmatter(page, key)
  if (!text) throw new Error(`${page.path}: has no "${key}"`)
  return text.replaceAll('`', '')
}

function frontmatter({ path, text }, key) {
  const head = text.match(/^---\n([\s\S]*?)\n---/)?.[1] ?? ''
  const value = head.match(new RegExp(`^${key}: *(.+)$`, 'm'))?.[1].trim()
  if (value?.startsWith("'")) return value.slice(1, -1).replaceAll("''", "'")
  if (!value?.startsWith('"')) return value
  try {
    return JSON.parse(value)
  } catch {
    throw new Error(`${path}: "${key}" is not text between quotes on one line: ${value}`)
  }
}

// One file cannot have two tasks with the same name, so the second one gets "-2", and so do its calls.
function merge(codes) {
  const tops = []
  const definitions = new Map()
  for (const { top, blocks } of codes.map(splitCode)) {
    for (const line of top) if (!tops.includes(line)) tops.push(line)
    const newNames = new Map()
    for (const block of blocks) {
      const name = nameOf(block)
      if (definitions.has(name) && definitions.get(name) !== block) newNames.set(name, freeName(name, definitions))
    }
    for (const block of blocks) {
      const renamed = [...newNames].reduce((text, [from, to]) => rename(text, from, to), block)
      if (!definitions.has(nameOf(renamed))) definitions.set(nameOf(renamed), renamed)
    }
  }
  const includes = tops.filter((line) => line.startsWith('include'))
  const values = tops.filter((line) => !line.startsWith('include'))
  return [includes.join('\n'), values.join('\n'), ...definitions.values()].filter(Boolean).join('\n\n')
}

function splitCode(code) {
  const top = []
  const blocks = []
  let block
  for (const line of code.split('\n')) {
    if (/^(task|function) /.test(line)) blocks.push((block = [line]))
    else if (block && line) block.push(line)
    else if (line) top.push(line)
    if (line === '}') block = undefined
  }
  return { top, blocks: blocks.map((lines) => lines.join('\n')) }
}

function nameOf(block) {
  return block.match(/^(?:task|function) ([\w-]+)/)[1]
}

function freeName(name, definitions) {
  let number = 2
  while (definitions.has(`${name}-${number}`)) number++
  return `${name}-${number}`
}

function rename(block, from, to) {
  return block
    .replace(new RegExp(`^((?:task|function) )${from}(?= )`), `$1${to}`)
    .replace(new RegExp(`^(\\s*needs |\\s*(?:[\\w-]+ = )?run )${from}(?= |$)`, 'gm'), `$1${to}`)
    .replace(/(needs parallel \{\n)([\s\S]*?)(\n {2}\})/g, (_, open, tasks, close) =>
      open + tasks.replace(new RegExp(`^(\\s*)${from}(?= |$)`, 'gm'), `$1${to}`) + close,
    )
}

export function listFiles(folder) {
  if (!existsSync(folder)) return []
  return readdirSync(folder, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => join(entry.parentPath, entry.name).slice(folder.length).split(sep).join('/'))
    .map((path) => path.replace(/^\//, ''))
}
