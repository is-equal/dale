import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { exampleFiles, examples, withExampleFiles } from '../src/plugins/example-files.mjs'

// A file that the pages name. The tests compare with its text, so a change of the example does not break them.
const file = 'words/task/basic-example.dale'
const code = readFileSync(new URL(file, examples), 'utf8').replace(/\n$/, '')

/** The context of Sätteri, which only records the changes. */
function context() {
  /** @type {Record<string, unknown>} */
  const set = {}
  return { set, setProperty: (/** @type {unknown} */ _node, /** @type {string} */ key, /** @type {unknown} */ value) => { set[key] = value } }
}

/** @type {(node: Record<string, unknown>) => Record<string, unknown>} */
function filled(node) {
  const plugin = /** @type {any} */ (exampleFiles())
  const ctx = context()
  plugin.code(node, ctx)
  return ctx.set
}

test('the plugin puts the code of the file in the block, and keeps the rest of the meta', () => {
  assert.deepEqual(filled({ type: 'code', lang: 'dale', meta: `fragment file="${file}" title="x"`, value: '' }), { value: code, meta: 'fragment title="x"' })
})

test('the plugin leaves no meta when the block had only the file', () => {
  assert.deepEqual(filled({ type: 'code', lang: 'dale', meta: `file="${file}"`, value: '' }), { value: code, meta: null })
})

test('the plugin does not change a block without a file or of another language', () => {
  assert.deepEqual(filled({ type: 'code', lang: 'dale', meta: 'fragment', value: 'run x' }), {})
  assert.deepEqual(filled({ type: 'code', lang: 'bash', meta: `file="${file}"`, value: '' }), {})
})

test('the plugin refuses a block that names a file and has code too', () => {
  assert.throws(() => filled({ type: 'code', lang: 'dale', meta: `file="${file}"`, value: 'run x' }), /has code in the page/)
})

test('a page for the scripts gets the code of the file, with the indent of its block', () => {
  const page = `<LineByLine>\n\n  \`\`\`dale fragment file="${file}"\n  \`\`\`\n`
  const indented = code.replace(/^(?=.)/gm, '  ')
  assert.equal(withExampleFiles(page), `<LineByLine>\n\n  \`\`\`dale fragment\n${indented}\n  \`\`\`\n`)
})
