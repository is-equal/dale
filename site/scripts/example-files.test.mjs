import assert from 'node:assert/strict'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { compareExamples, examplesOfPages, writeExamples } from './example-files.mjs'

function folderWith(t, files) {
  const folder = mkdtempSync(join(tmpdir(), 'example-files-'))
  t.after(() => rmSync(folder, { recursive: true }))
  for (const [path, text] of Object.entries(files)) {
    mkdirSync(dirname(join(folder, path)), { recursive: true })
    writeFileSync(join(folder, path), text)
  }
  return folder
}

function page(example, ...codes) {
  const fences = codes.map((code) => `\`\`\`dale\n${code}\n\`\`\``)
  return `---\ntitle: "T"\ndescription: "Uses \`run\`."\nexample: "${example}"\n---\n\n${fences.join('\n\n')}\n`
}

test('an example has the description and the complete codes of its page', (t) => {
  const docs = folderWith(t, { 'run.mdx': `${page('words/run.dale', 'task a {\n  run x\n}')}\n\`\`\`dale fragment\nrun wrong\n\`\`\`\n` })
  assert.equal(examplesOfPages(docs).get('words/run.dale'), '# Uses run.\n\ntask a {\n  run x\n}\n')
})

test('a long description becomes several comment lines of 80 columns', (t) => {
  const text = page('a.dale', 'task a {\n}')
    .replace('Uses `run`.', `${'word '.repeat(20)}end.`)
  const docs = folderWith(t, { 'a.mdx': text })
  assert.equal(
    examplesOfPages(docs).get('a.dale').split('\n\n')[0],
    `#${' word'.repeat(15)}\n#${' word'.repeat(5)} end.`,
  )
})

test('a second task with the same name gets a new name, and so does its call', (t) => {
  const docs = folderWith(t, { 'a.mdx': page('a.dale', 'task a {\n  run x\n}', 'task a {\n  run y\n}\n\ntask b {\n  needs a\n}') })
  assert.match(examplesOfPages(docs).get('a.dale'), /task a-2 \{\n {2}run y\n\}\n\ntask b \{\n {2}needs a-2\n\}/)
})

for (const path of ['../out.dale', '/out.dale', 'words/../../out.dale', 'README.md']) {
  test(`the example path ${path} is rejected`, (t) => {
    const docs = folderWith(t, { 'a.mdx': page(path, 'task a {\n}') })
    assert.throws(() => examplesOfPages(docs), /a\.mdx: "example" is not a path/)
  })
}

test('two pages cannot write the same example', (t) => {
  const docs = folderWith(t, { 'a.mdx': page('x.dale', 'task a {\n}'), 'b.mdx': page('x.dale', 'task b {\n}') })
  assert.throws(() => examplesOfPages(docs), /same example: x\.dale/)
})

test('a file written by hand is reported and stays', (t) => {
  const folder = folderWith(t, { 'mine.dale': 'task mine {\n}\n', 'README.md': 'By hand', 'old.dale': 'old' })
  const wanted = new Map([['old.dale', 'new'], ['words/run.dale', 'run']])
  const { outdated, unknown } = compareExamples(folder, wanted)
  writeExamples(folder, wanted, outdated)

  assert.deepEqual(unknown, ['mine.dale'])
  assert.ok(existsSync(join(folder, 'mine.dale')) && existsSync(join(folder, 'README.md')))
  assert.equal(readFileSync(join(folder, 'old.dale'), 'utf8'), 'new')
  assert.deepEqual(compareExamples(folder, wanted).outdated, [])
})
