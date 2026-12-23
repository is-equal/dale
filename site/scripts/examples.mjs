import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, join, sep } from 'node:path'
import { fileURLToPath } from 'node:url'

const docs = fileURLToPath(new URL('../src/content/docs/', import.meta.url))
const examples = fileURLToPath(new URL('../../examples/', import.meta.url))

// The files that an include of a page names. The page shows only the file that includes them.
const includedFiles = {
  'recipes/split-file/tasks/api.dale': 'task check-api {\n  in "api" run go test ./...\n}\n',
  'recipes/split-file/tasks/web.dale': 'task check-web {\n  in "web" run npm test\n}\n',
  'words/include/release.dale': 'task release {\n  run ./release.sh\n}\n',
  'words/include/tasks/web.dale': 'task check-web {\n  in "web" run npm test\n}\n',
  'words/include/tasks/api.dale': 'task check-api {\n  in "api" run go test ./...\n}\n',
  'words/include/tasks/docker.dale': 'task image {\n  run docker build --tag my-app:latest .\n}\n',
}

const wanted = new Map([...Object.entries(includedFiles), ...filesFromPages()])
const current = new Set(listFiles(examples).filter((path) => path.endsWith('.dale')))

if (process.argv.includes('--check')) compare()
else write()

function compare() {
  const differences = [
    ...[...wanted].filter(([path, text]) => !current.has(path) || read(examples, path) !== text).map(([path]) => path),
    ...[...current].filter((path) => !wanted.has(path)),
  ]
  if (differences.length > 0) {
    console.error(`${differences.join('\n')}\n\nexamples: ${differences.length} files differ from the pages. Run "npm run examples".`)
    process.exit(1)
  }
  console.log(`examples: ${wanted.size} files equal the pages`)
}

function write() {
  for (const path of current) if (!wanted.has(path)) rmSync(join(examples, path))
  for (const [path, text] of wanted) {
    mkdirSync(dirname(join(examples, path)), { recursive: true })
    writeFileSync(join(examples, path), text)
  }
  console.log(`examples: ${wanted.size} files written`)
}

function filesFromPages() {
  const files = listFiles(docs)
    .filter((path) => /\.mdx?$/.test(path) && !/^(en|es)\//.test(path))
    .map((path) => ({ path, page: read(docs, path) }))
    .filter(({ page }) => frontmatter(page, 'example'))
    .map(({ path, page }) => [frontmatter(page, 'example'), exampleFile(path, page)])
  if (files.length === 0) throw new Error('No page has the frontmatter key "example"')
  const repeated = files.map(([name]) => name).filter((name, index, names) => names.indexOf(name) !== index)
  if (repeated.length > 0) throw new Error(`Two pages have the same "example": ${repeated.join(', ')}`)
  return files
}

function exampleFile(path, page) {
  const codes = [...page.matchAll(/^( *)```dale([^\n]*)\n([\s\S]*?)\n\1```/gm)]
    .filter((fence) => !/\bfragment\b/.test(fence[2]))
    .map((fence) => fence[3].replaceAll(`\n${fence[1]}`, '\n').slice(fence[1].length))
  if (codes.length === 0) throw new Error(`${path} has "example", but no dale code`)
  return `# ${firstLine(path, frontmatter(page, 'example'))}\n\n${merge(codes)}\n`
}

function firstLine(path, example) {
  if (example === 'tutorial.dale') return 'The file at the end of the step-by-step guide'
  const key = example.startsWith('recipes/') ? 'title' : 'description'
  const text = frontmatter(read(docs, join('en', path)), key)
  if (!text) throw new Error(`en/${path} has no "${key}"`)
  return text.replaceAll('`', '')
}

function frontmatter(page, key) {
  const head = page.match(/^---\n([\s\S]*?)\n---/)?.[1] ?? ''
  const value = head.match(new RegExp(`^${key}: *(.+)$`, 'm'))?.[1].trim()
  if (value?.startsWith('"')) return JSON.parse(value)
  if (value?.startsWith("'")) return value.slice(1, -1).replaceAll("''", "'")
  return value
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

function listFiles(folder) {
  if (!existsSync(folder)) return []
  return readdirSync(folder, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => join(entry.parentPath, entry.name).slice(folder.length).split(sep).join('/'))
}

function read(folder, path) {
  return readFileSync(join(folder, path), 'utf8')
}
