import assert from 'node:assert/strict'
import { globSync, readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { locales } from '../src/address.mjs'
import { benchOf, lossesOf, versionMeasures } from '../src/bench.mjs'
import { partHtml } from '../src/bench-html.mjs'
import { lossReasons } from '../src/bench-texts.mjs'
import { markdownLink } from '../src/markdown/address.mjs'
import { toMarkdown } from '../src/markdown/to-markdown.mjs'

const folder = fileURLToPath(new URL('../../bench/', import.meta.url))
const json = (path) => JSON.parse(readFileSync(folder + path, 'utf8'))

// Made-up data: the numbers of bench/ change at each measurement, so no test counts on them.
const measures = [
  { id: 'start', unit: 'ms' },
  { id: 'empty', unit: 'ms' },
  { id: 'parallel', unit: 'ms' },
  { id: 'parallel_new', unit: 'ms' },
  { id: 'memory', unit: 'MB' },
  { id: 'heavy_time', unit: 's' },
]
const valuesOf = (numbers) => Object.fromEntries(Object.entries(numbers).map(([id, median]) => [id, { median }]))
const run = { date: '2030-01-02T00:00:00+00:00', computer: {} }
const fileOf = (tools) => ({
  runs: { small: run, heavy: run },
  tools: Object.fromEntries(Object.entries(tools).map(([tool, numbers]) => [tool, { version: `${tool} 1.0`, values: valuesOf(numbers) }])),
})
const others = {
  make: { start: 4.96, empty: 5.1, parallel: 1500 },
  just: { start: 6, empty: 4, parallel: 3000 },
  'make -j4': { heavy_time: 9 },
}
const dale = { start: 5.04, empty: 5, parallel: 1000.4, parallel_new: 2000, heavy_time: 10 }
const benchWith = (versions) =>
  benchOf(measures, {
    ...Object.fromEntries(Object.entries(versions).map(([version, numbers]) => [`../bench/results/${version}.json`, fileOf({ dale: numbers })])),
    '../bench/results/tools.json': fileOf(others),
  })
const bench = benchWith({ '0.2.0': dale })

test('each measure of bench/ has a name in each language, and each version file is read', () => {
  const files = Object.fromEntries(globSync('results/*.json', { cwd: folder }).map((path) => [path, json(path)]))
  assert.doesNotThrow(() => benchOf(json('measures.json'), files))
})

test('a measure without a name in one language stops the build', () => {
  const names = { start: { root: 'Start', 'pt-br': 'Início' } }
  assert.throws(() => benchOf([{ id: 'start', unit: 'ms' }], {}, names), /"start".*no name in "es"/)
})

test('versions sort by number, so 0.10.0 comes after 0.2.0', () => {
  assert.deepEqual(benchWith({ '0.10.0': dale, '0.2.0': dale }).versions, ['0.2.0', '0.10.0'])
})

test('"Where dale loses" lists exactly the tools that show a lower number', () => {
  // start: 4.96 shows as 5.0, as dale does. memory: no tool has it. parallel_new: compared with the run of the others.
  assert.deepEqual(lossesOf(bench), [
    { id: 'empty', tools: ['just'] },
    { id: 'parallel_new', tools: ['make'] },
    { id: 'heavy_time', tools: ['make -j4'] },
  ])
  const html = partHtml('loses', bench, 'root')
  assert.ok(html.includes(`just takes less time. ${lossReasons.empty.root}`), html)
  assert.ok(html.includes('<code>make -j4</code> takes less time.'), html)
})

test('a missing value is a dash, in a table and in the versions', () => {
  assert.match(partHtml('weight', bench, 'root'), /<td>Memory<\/td>(<td style="text-align: right">-<\/td>){6}/)
  assert.deepEqual(versionMeasures(bench).find(({ id }) => id === 'memory').values, [null])
})

test('the text files for the AI models have the numbers of the tables, in the form of each language', () => {
  for (const [locale, { lang }] of Object.entries(locales)) {
    const tables = ['summary', 'small', 'heavy'].map((part) => partHtml(part, bench, locale)).join('')
    const markdown = toMarkdown(`<main lang="${lang}"><h1>speed</h1>${tables}</main>`, { path: 'speed', addressOf: markdownLink, index: '/dale/llms.txt' })
    const point = locale === 'pt-br' ? ',' : '.'
    assert.ok(markdown.includes(`| 5${point}0 | 5${point}0 | 6${point}0 | - | - | - |`), markdown)
    assert.ok(markdown.includes('| 1000 | 1500 | 3000 |'), markdown)
    assert.ok(markdown.includes(`| 10${point}0 s | 9${point}0 s |`), markdown)
  }
})
