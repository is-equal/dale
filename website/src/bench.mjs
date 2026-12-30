// The measured numbers. bench/ is their only source, and bench/README.md says how they are measured. This module
// gives them their form for the pages. It reads no file, so that the tests can give it made-up data: src/bench-data.mjs
// reads the files at build time.
import { locales } from './address.mjs'
import { measureNames } from './bench-texts.mjs'

/**
 * @typedef {import('./address.mjs').Locale} Locale
 * @typedef {import('./address.mjs').Texts} Texts
 * @typedef {{ id: string, unit: string }} Measure
 * @typedef {{ median: number, min?: number, max?: number, runs?: number }} Value
 * @typedef {{ version: string, values: Record<string, Value>, heavy_rounds?: { free_before_mb: number | null }[] }} Tool
 * @typedef {{
 *   date: string,
 *   computer: { chip?: string, cores?: number, core_kinds?: Record<string, number>, memory_gb?: number, system?: string, power?: string, load_at_start?: number[] },
 *   rounds?: number, warmup?: number, steps?: Record<string, string>, go?: string,
 * }} Run
 * @typedef {{ runs: { small: Run, heavy: Run }, tools: Record<string, Tool> }} Results
 * @typedef {{ measures: Measure[], names: Record<string, Texts>, versions: string[], files: Record<string, Results>, newest: Results, others: Results }} Bench
 */

const versionNumber = /^\d+\.\d+\.\d+$/

/** @type {(a: string, b: string) => number} */
const byNumber = (a, b) => a.localeCompare(b, 'en', { numeric: true })

/**
 * @param {Measure[]} measures bench/measures.json
 * @param {Record<string, unknown>} found the JSON of each file of bench/results/, by its path
 * @param {Record<string, Texts>} [names]
 * @returns {Bench}
 */
export function benchOf(measures, found, names = measureNames) {
  for (const { id } of measures) {
    const missing = Object.keys(locales).find((locale) => !names[id]?.[/** @type {Locale} */ (locale)])
    if (missing) throw new Error(`bench/measures.json has "${id}", and it has no name in "${missing}". Add it in src/bench-texts.mjs.`)
  }
  const files = Object.fromEntries(
    Object.entries(found).map(([path, file]) => [path.replace(/^.*\//, '').replace(/\.json$/, ''), /** @type {Results} */ (file)]),
  )
  const versions = Object.keys(files).filter((name) => versionNumber.test(name)).sort(byNumber)
  const newest = files[versions.at(-1) ?? '']
  if (!newest?.tools.dale || !files.tools) throw new Error('bench/results/ needs tools.json and one file for a version of dale, such as 0.1.2.json.')
  return { measures, names, versions, files, newest, others: files.tools }
}

/** The tools of the small tasks and of the weight, in the order of the columns. */
export const smallTools = ['dale', 'make', 'just', 'task', 'bash', 'zx']

/** dale and the two ways to run make in the heavy work, such as `make -j4`. @param {Bench} bench */
export const heavyTools = ({ others }) => ['dale', ...Object.keys(others.tools).filter((tool) => /^make -j\d+$/.test(tool)).sort(byNumber)]

/**
 * The other tools have no history, so their first run of the parallel tasks is like each run.
 * @type {(bench: Bench, tool: string, id: string) => Value | undefined}
 */
export function valueOf({ newest, others }, tool, id) {
  if (tool === 'dale') return newest.tools.dale.values[id]
  return others.tools[tool]?.values[id === 'parallel_new' ? 'parallel' : id]
}

/** The digits of a measure that does not have one: a tenth says nothing beside the memory of a whole build, and too little of the CPU. */
const fixedDigits = /** @type {Record<string, number>} */ ({ heavy_memory: 0, heavy_swap: 0, cpu: 2 })

/** A tenth says nothing beside a thousand. @type {(id: string, value: number) => number} */
export const digitsOf = (id, value) => fixedDigits[id] ?? (value >= 1000 ? 0 : 1)

/** The number that the pages show. Two numbers that look equal are equal. @type {(id: string, value: number) => number} */
export const shown = (id, value) => Number(value.toFixed(digitsOf(id, value)))

/** @type {(bench: Bench, tool: string, id: string) => number | null} */
export function numberOf(bench, tool, id) {
  const value = valueOf(bench, tool, id)
  return value ? shown(id, value.median) : null
}

/**
 * The lowest shown number of a measure, with each tool that has it.
 * @type {(bench: Bench, tools: string[], id: string) => { number: number, tools: string[] } | null}
 */
export function lowestOf(bench, tools, id) {
  const found = tools.flatMap((tool) => {
    const number = numberOf(bench, tool, id)
    return number === null ? [] : [{ tool, number }]
  })
  if (found.length === 0) return null
  const number = Math.min(...found.map((one) => one.number))
  return { number, tools: found.filter((one) => one.number === number).map(({ tool }) => tool) }
}

/**
 * Each measure in which a tool shows a lower number than dale, with these tools.
 * @param {Bench} bench
 * @returns {{ id: string, tools: string[] }[]}
 */
export function lossesOf(bench) {
  const tools = [...new Set([...smallTools, ...heavyTools(bench), ...Object.keys(bench.others.tools)])]
  return bench.measures.flatMap(({ id }) => {
    const dale = numberOf(bench, 'dale', id)
    if (dale === null) return []
    const lower = tools.filter((tool) => tool !== 'dale' && (numberOf(bench, tool, id) ?? dale) < dale)
    return lower.length > 0 ? [{ id, tools: lower }] : []
  })
}

/** One bar of the home page for each tool of the heavy work. @param {Bench} bench */
export const homeBars = (bench) =>
  heavyTools(bench).flatMap((tool) => {
    const seconds = numberOf(bench, tool, 'heavy_time')
    return seconds === null ? [] : [{ tool, seconds }]
  })

/**
 * The measures of each version of dale, for the comparison between versions. The values have more digits than in the
 * other tables, because two versions of dale differ by less than a tenth.
 * @param {Bench} bench
 */
export function versionMeasures({ measures, names, versions, files }) {
  return measures.map(({ id, unit }) => {
    const found = versions.map((version) => files[version].tools.dale.values[id])
    return {
      id,
      name: names[id],
      // The name of the measure already says that it counts rounds.
      unit: unit === 'rounds' ? '' : unit,
      digits: fixedDigits[id],
      values: found.map((value) => (value ? Number(value.median.toFixed(2)) : null)),
    }
  })
}
