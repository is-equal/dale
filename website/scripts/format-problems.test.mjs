import assert from 'node:assert/strict'
import { test } from 'node:test'
import { formatProblems } from './format-problems.mjs'

const fits = `  run ${'x'.repeat(74)}`
const tooLong = `${fits}x`

function page(code, { info = 'dale', head = '' } = {}) {
  return `---\ntitle: "T"\n${head}---\n\n\`\`\`${info}\n${code}\n\`\`\`\n`
}

test('a dale line of 80 columns is accepted', () => {
  assert.deepEqual(formatProblems('a.mdx', page(fits)), [])
})

for (const info of ['dale', 'dale fragment']) {
  test(`a line over 80 columns in a "${info}" block is rejected`, () => {
    assert.deepEqual(formatProblems('a.mdx', page(tooLong, { info })), [
      'a.mdx:6: has 81 columns. The limit is 80.',
    ])
  })
}

test('a tab in a dale block is rejected', () => {
  const problems = formatProblems('a.mdx', page('task a {\n\trun x\n}'))
  assert.deepEqual(problems, ['a.mdx:7: has a tab. Use two spaces.'])
})

test('long prose and code of another language are accepted', () => {
  const text = `${page(tooLong, { info: 'terminal' })}\n${tooLong}\n`
  assert.deepEqual(formatProblems('a.mdx', text), [])
})

test('a long form of a word is rejected, and a long rule is accepted', () => {
  const head = `forms:\n  - '${tooLong}'\nrules:\n  - '${tooLong}'\n`
  assert.deepEqual(formatProblems('a.mdx', page('run x', { head })), [
    'a.mdx:4: has 81 columns. The limit is 80.',
  ])
})

test('a long line in the code of an exercise is rejected', () => {
  const code = `    task a {\n    ${tooLong}\n    }\n  hint: "${tooLong}"\n`
  const head = `exercise:\n  before: |-\n${code}`
  assert.deepEqual(formatProblems('a.mdx', page('run x', { head })), [
    'a.mdx:6: has 81 columns. The limit is 80.',
  ])
})

test('each line of a .dale file counts, also a comment', () => {
  assert.deepEqual(formatProblems('a.dale', `# ${'x'.repeat(79)}\n`), [
    'a.dale:1: has 81 columns. The limit is 80.',
  ])
})
