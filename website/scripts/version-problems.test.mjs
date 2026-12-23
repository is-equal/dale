import assert from 'node:assert/strict'
import { test } from 'node:test'
import { locales } from '../src/address.mjs'
import { wordGroups } from '../src/sidebar.mjs'
import { deprecationOf, laterVersionOf, versionOfFeature, versionOfWord, wordsOfRecipe } from '../src/version-plan.mjs'
import { notPlanned, statuses, versions } from '../src/versions.mjs'
import { versionProblems } from './version-problems.mjs'

const text = { root: 'Text', es: 'Texto' }
const version = (id, changes = {}) => ({ id, status: 'planned', name: text, goal: text, words: [], features: [], ...changes })
const problemsOf = (versions, notPlanned = []) =>
  versionProblems({ versions, notPlanned, statuses: { planned: { label: text, tag: text } }, words: ['reference/run', 'reference/spawn'], locales: ['root', 'es'] })

test('the plan of the site has no problem', () => {
  const words = wordGroups.flatMap(({ items }) => items)
  assert.deepEqual(versionProblems({ versions, notPlanned, statuses, words, locales: Object.keys(locales) }), [])
})

test('a word that no version lists belongs to the first version', () => {
  assert.equal(versionOfWord('reference/a-new-word'), versions[0])
})

test('a recipe gets the version of the last word that arrives', () => {
  const later = versions.find(({ words }, index) => index > 0 && words.length > 0)
  const body = `Text.\n\nWords used: [\`task\`](/reference/task/), [\`x\`](/${later.words[0]}/).\n\nSee [\`run\`](/reference/run/).`
  assert.deepEqual(wordsOfRecipe(body), ['reference/task', later.words[0]])
  assert.equal(laterVersionOf(wordsOfRecipe(body)), later)
})

test('a recipe with only words of the first version gets no version', () => {
  assert.equal(laterVersionOf(['reference/task', 'reference/run']), undefined)
})

test('a feature that no version has is an error', () => {
  assert.throws(() => versionOfFeature('/no-such-page/'), /no feature/)
})

test('a recipe that does not list its words is an error', () => {
  assert.throws(() => wordsOfRecipe('Only text.'), /Words used/)
})

test('a deprecated word names its version and its replacement', () => {
  const plan = [version('0.1'), version('0.2', { deprecated: [{ word: 'reference/run', replacement: 'reference/spawn' }] })]
  assert.deepEqual(deprecationOf('reference/run', plan), { version: plan[1], replacement: 'reference/spawn' })
  assert.equal(deprecationOf('reference/spawn', plan), undefined)
  assert.deepEqual(problemsOf(plan), [])
})

for (const [rule, plan, expected] of [
  ['a word that does not exist', [version('0.1', { words: ['reference/gone'] })], /reference\/gone is not a word/],
  ['a word in two versions', [version('0.1', { words: ['reference/run'] }), version('0.2', { words: ['reference/run'] })], /arrives twice/],
  ['a replacement that does not exist', [version('0.1', { deprecated: [{ word: 'reference/run', replacement: 'reference/gone' }] })], /reference\/gone is not a word/],
  ['a deprecated word that does not exist', [version('0.1', { deprecated: [{ word: 'reference/gone', replacement: 'reference/run' }] })], /reference\/gone is not a word/],
  ['an id in two versions', [version('0.1'), version('0.1')], /0\.1: two versions/],
  ['a status that does not exist', [version('0.1', { status: 'soon' })], /the status soon does not exist/],
  ['a name without its translation', [version('0.1', { name: { root: 'Only English' } })], /"Only English" has no text in "es"/],
  ['a feature without its link in one language', [version('0.1', { features: [{ label: text, href: { root: '/a/' } }] })], /"\/a\/" has no text in "es"/],
]) {
  test(`${rule} is a problem`, () => {
    const problems = problemsOf(plan)
    assert.equal(problems.length, 1)
    assert.match(problems[0], expected)
  })
}
