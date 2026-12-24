import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { texts } from '../src/components/home/simulator-texts.mjs'
import { fill, mostRows, placesAt, resultOf } from '../src/components/home/simulator.mjs'
import { measured } from '../src/measured.mjs'
import data from '../src/simulator.json' with { type: 'json' }

const tasks = [{ name: 'lint' }, { name: 'build' }, { name: 'docs' }]
const frame = (state, free = 1) => ({ state, free })
const ends = (seconds, ...frames) => ({ seconds, frames })
const stops = (short, ...frames) => ({ stopped: true, short, frames })

test('each task is in the place of its letter', () => {
  const { waiting, running, done, phase } = placesAt(ends(1, frame('DRW'), frame('DDD')), tasks, 0)
  assert.deepEqual({ waiting, running, done, phase }, { waiting: ['docs'], running: ['build'], done: ['lint'], phase: 'running' })
})

test('a side that ended stays in its last frame while the other one runs', () => {
  const { done, phase } = placesAt(ends(0.5, frame('RRR'), frame('DDD')), tasks, 9)
  assert.deepEqual([done, phase], [['lint', 'build', 'docs'], 'ended'])
})

test('a side that does not fit stays stopped with what is missing, and never ends', () => {
  const { running, short, phase } = placesAt(stops(0.3, frame('RRW', -0.3)), tasks, 9)
  assert.deepEqual([running, short, phase], [['lint', 'build'], 0.3, 'stopped'])
})

test('the result says who ends first, and by how much', () => {
  const slow = ends(18, frame('RWW'))
  const fast = ends(16, frame('RRW', 3), frame('RDW', 1))
  assert.deepEqual(resultOf({ dale: slow, make: fast }), { kind: 'make', by: 2, dale: 18, make: 16, daleMost: 1, makeMost: 2, makeFree: 1 })
  assert.equal(resultOf({ dale: fast, make: slow }).kind, 'dale')
  assert.equal(resultOf({ dale: slow, make: stops(0.3, frame('RRR', -0.3)) }).kind, 'stopped')
})

test('a result without a text stops the build', () => {
  const one = ends(1, frame('DDD'))
  assert.throws(() => resultOf({ dale: one, make: one }), /end together/)
  assert.throws(() => resultOf({ dale: stops(1, frame('RRR', -1)), make: one }), /do not fit/)
  assert.throws(() => fill('{by} s', {}, 'en'), /no value for \{by\}/)
})

test('the longest screen counts the lines that break', () => {
  const cases = [{ dale: { frames: [{}, { narrow: ['123456', '12'] }] } }]
  assert.equal(mostRows(cases, 'narrow', 4), 3)
})

test('each case of the data has a name and a result in the three languages', () => {
  for (const { language, cases, results } of Object.values(texts)) {
    assert.equal(cases.length, data.cases.length)
    for (const one of data.cases) {
      const { kind, ...numbers } = resultOf(one)
      const { title, text } = results[kind]
      assert.doesNotThrow(() => fill(title + text, { ...numbers, kept: data.kept }, language))
    }
  }
})

test('the measurement of the home is the one of the page about speed', () => {
  const page = readFileSync(new URL('../src/content/docs/speed.mdx', import.meta.url), 'utf8')
  const row = `| Time | ${measured.times.map(({ seconds }) => `${seconds.toFixed(1)} s`).join(' | ')} |`
  assert.ok(page.includes(row), row)
  assert.ok(page.includes(`used ${measured.moreMemory}% more memory`))
})
