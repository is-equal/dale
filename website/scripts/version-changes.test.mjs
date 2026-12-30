import assert from 'node:assert/strict'
import { test } from 'node:test'
import { locales } from '../src/address.mjs'
import { versionReasons } from '../src/bench-texts.mjs'
import { cellsOf, texts } from '../src/components/versions/texts.mjs'
import { compare, countOf, explains } from '../src/version-changes.mjs'

const measure = (id, values, unit = 'MB') => ({ id, name: id, unit, values })
const dataOf = (measures, reasons = []) => ({ versions: measures[0].values.map((_, index) => ({ name: `0.${index + 1}` })), measures, reasons })
const rowOf = (values, unit) => compare(dataOf([measure('a', values, unit)]), 0, values.length - 1)[0]

for (const [rule, before, after, verdict] of [
  ['a value that grows by 1% is worse', 100, 101, 'worse'],
  ['a value that grows by less than 1% is the same', 100, 100.9, 'same'],
  ['a value that falls by 1% is better', 100, 99, 'better'],
  ['a value that falls by less than 1% is the same', 100, 99.1, 'same'],
  ['a value that is no longer zero is worse', 0, 1, 'worse'],
  ['an equal value is the same', 10, 10, 'same'],
]) {
  test(rule, () => assert.equal(rowOf([before, after]).change.verdict, verdict))
}

test('a change from zero has no percent', () => {
  assert.equal(cellsOf('en', rowOf([0, 0.1], '%')).difference, '+0.10%')
})

test('each pair of versions has all the measures in the same order, also the equal and the missing ones', () => {
  const data = dataOf([measure('a', [1, 1, 2]), measure('b', [2, null, 1]), measure('c', [1, 2, 3])])
  for (const [from, to] of [[0, 1], [1, 2], [0, 2]]) assert.deepEqual(compare(data, from, to).map(({ id }) => id), ['a', 'b', 'c'])
})

test('two versions that are not neighbors show the total of the changes between them', () => {
  assert.deepEqual(rowOf([10, 10.9, 11.8]).change, { difference: 1.8, percent: 18, verdict: 'worse' })
})

test('a measure without a value in one of the two versions has a dash, no verdict and no count', () => {
  const rows = compare(dataOf([measure('new', [null, 1]), measure('gone', [1, null]), measure('kept', [1, 2])]), 0, 1)
  assert.deepEqual(cellsOf('en', rows[0]), { before: '-', after: '1.00 MB', difference: '-' })
  assert.deepEqual(rows.map(({ change }) => change?.verdict), [undefined, undefined, 'worse'])
  assert.deepEqual(['worse', 'better', 'same'].map((verdict) => countOf(rows, verdict)), [1, 0, 0])
})

test('a reason shows only if its version is in the comparison and one of its measures changed', () => {
  const data = dataOf([measure('a', [1, 2, 2]), measure('b', [1, 1, 1])])
  const shows = (version, measures, from, to) => explains(data, { version, measures }, from, to, compare(data, from, to))
  assert.equal(shows('0.2', ['a', 'b'], 0, 1), true)
  assert.equal(shows('0.2', ['a'], 0, 2), true)
  assert.equal(shows('0.2', ['a'], 1, 2), false)
  assert.equal(shows('0.1', ['a'], 0, 1), false)
  assert.equal(shows('0.2', ['b'], 0, 1), false)
})

test('a number has the form of its language', () => {
  const written = Object.keys(locales).map((locale) => Object.values(cellsOf(texts[locale].language, rowOf([23.7, 1.5], 's'))).join(', '))
  assert.deepEqual(written, ['23.70 s, 1.50 s, −22.20 s (−94%)', '23,70 s, 1,50 s, −22,20 s (−94%)', '23.70 s, 1.50 s, −22.20 s (−94%)'])
})

test('the difference of two versions keeps the digit that the other tables of the page leave out', () => {
  assert.deepEqual(cellsOf('pt-BR', rowOf([1038.5, 1039.3], 'ms')), { before: '1038,5 ms', after: '1039,3 ms', difference: '+0,8 ms (+0,1%)' })
  assert.equal(cellsOf('pt-BR', rowOf([3.51, 3.52], 'ms')).difference, '+0,01 ms (+0,3%)')
})

test('a change of less than 1% never shows as 0%', () => {
  assert.equal(cellsOf('en', rowOf([1000, 1000.1])).difference, '+0.1 MB (+0.1%)')
})

test('each reason of a version has a text in each language', () => {
  assert.deepEqual(versionReasons.filter(({ text }) => !Object.keys(locales).every((locale) => text[locale])), [])
})
