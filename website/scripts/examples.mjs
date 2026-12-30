import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { examples } from '../src/plugins/example-files.mjs'
import { exampleProblems, listFiles } from './example-files.mjs'
import { formatProblems } from './format-problems.mjs'

const docs = fileURLToPath(new URL('../src/content/docs/', import.meta.url))
const folder = fileURLToPath(examples)

/** @type {(root: string, paths: string[]) => Map<string, string>} */
const read = (root, paths) => new Map(paths.map((path) => [path, readFileSync(join(root, path), 'utf8')]))

try {
  const pages = read(docs, listFiles(docs).filter((path) => /\.mdx?$/.test(path)))
  const files = read(folder, listFiles(folder).filter((path) => path.endsWith('.dale')))
  const problems = [
    ...exampleProblems(pages, files),
    ...[...pages].flatMap(([path, text]) => formatProblems(path, text)),
    ...[...files].flatMap(([path, text]) => formatProblems(`examples/${path}`, text)),
  ]
  if (problems.length > 0) throw new Error(`${problems.length} problems in the examples\n${problems.join('\n')}`)
  console.log(`examples: a page names each of the ${files.size} files, and each name of a page is a file`)
} catch (error) {
  console.error(`examples: ${error instanceof Error ? error.message : error}`)
  process.exitCode = 1
}
