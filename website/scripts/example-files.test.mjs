import assert from 'node:assert/strict'
import { test } from 'node:test'
import { exampleProblems } from './example-files.mjs'

const block = (meta, code = '') => `\`\`\`dale ${meta}\n${code}\`\`\`\n`
const run = 'task a {\n  run x\n}\n'

/** @type {(pages: Record<string, string>, files?: Record<string, string>) => string[]} */
function problems(pages, files = { 'words/run/a.dale': run }) {
  return exampleProblems(new Map(Object.entries(pages)), new Map(Object.entries(files)))
}

test('a page that names each file of examples has no problem', () => {
  assert.deepEqual(problems({ 'run.mdx': `# Run\n\n${block('fragment file="words/run/a.dale"')}` }), [])
})

test('dale code written in the page is reported', () => {
  assert.deepEqual(problems({ 'run.mdx': block('file="words/run/a.dale"'), 'b.mdx': `\n${block('fragment', 'run x\n')}` }), [
    'b.mdx:2: the dale code is in the page. Move it to a file of examples/, and name the file with file="…".',
  ])
})

test('a block that names a file and has code too is reported', () => {
  assert.match(problems({ 'run.mdx': block('file="words/run/a.dale"', 'run y\n') }).join(), /has code too/)
})

test('a block that names a file that does not exist is reported', () => {
  assert.deepEqual(problems({ 'run.mdx': block('file="words/run/a.dale"') + block('file="words/run/b.dale"') }), [
    'run.mdx:3: examples/words/run/b.dale does not exist.',
  ])
})

for (const path of ['../out.dale', '/out.dale', 'words/../../out.dale', 'README.md']) {
  test(`the file name ${path} is rejected`, () => {
    assert.match(problems({ 'run.mdx': block(`file="${path}"`) }).join(), /is not a path of examples/)
  })
}

test('a translation that names other files than its English page is reported', () => {
  const files = { 'a.dale': run, 'b.dale': run }
  const pages = { 'run.mdx': block('file="a.dale"') + block('file="b.dale"'), 'es/run.mdx': block('file="b.dale"') + block('file="a.dale"') }
  assert.deepEqual(problems(pages, files), ['es/run.mdx: names other files of examples/ than the English page, or in another order.'])
})

test('a file that no page names is reported, and a file that a named file includes is not', () => {
  const files = { 'a/tasks.dale': 'include "tasks/b.dale"\n', 'a/tasks/b.dale': 'include "c.dale"\n', 'a/tasks/c.dale': run, 'old.dale': run }
  assert.deepEqual(problems({ 'a.mdx': block('file="a/tasks.dale"') }, files), [
    'examples/old.dale: no page names this file. Name it in a page, or delete it.',
  ])
})

test('two blocks of the English pages that name the same file are reported, and a translation is not', () => {
  const pages = { 'a.mdx': block('file="a.dale"'), 'b.mdx': block('file="a.dale"'), 'es/a.mdx': block('file="a.dale"') }
  assert.deepEqual(problems(pages, { 'a.dale': run }), ['b.mdx:1: the block of a.mdx:1 names examples/a.dale too. Each block has its own file.'])
})

test('a piece includes from the folder of the complete examples of its page', () => {
  const files = { 'pieces/words/include/a.dale': 'include "tasks/web.dale"\n', 'words/include/tasks/web.dale': run }
  assert.deepEqual(problems({ 'include.mdx': block('fragment file="pieces/words/include/a.dale"') }, files), [])
})

test('a call of dale is only in calls/, one line each', () => {
  const files = { 'calls/a.dale': '$ dale greet --name=Ana\n', 'calls/b.dale': 'run x\n', 'wrong/c.dale': '$ dale greet\n' }
  const pages = { 'a.mdx': ['a', 'b', 'c'].map((name) => block(`file="${Object.keys(files).find((f) => f.endsWith(`${name}.dale`))}"`)).join('') }
  assert.deepEqual(problems(pages, files), [
    'examples/calls/b.dale: a file of calls/ is one call of dale, such as "$ dale greet --name=Ana".',
    'examples/wrong/c.dale: a call of dale is no dale code. Move it to examples/calls/.',
  ])
})
