// The HTML of the parts of the pages that show measured numbers. It is plain HTML, such as that of Markdown,
// so the look, the box of a wide table and the text versions for AI models come by themselves.
import { digitsOf, heavyTools, lossesOf, lowestOf, numberOf, smallTools, valueOf } from './bench.mjs'
import { lossReasons, texts } from './bench-texts.mjs'
import { withCode } from './with-code.ts'

/**
 * @typedef {import('./bench.mjs').Bench} Bench
 * @typedef {import('./address.mjs').Locale} Locale
 * @typedef {{ head: string[], rows: string[][], right: (column: number) => boolean }} Table
 */

const missing = '-'
const toolNames = /** @type {Record<string, string>} */ ({ task: 'Task', bash: 'Bash' })

/** The name of a tool in a sentence. A call, such as `make -j4`, is code. @param {string} tool */
const nameOf = (tool) => toolNames[tool] ?? (tool.includes(' ') ? `\`${tool}\`` : tool)

/** @param {Locale} locale @param {string[]} items */
const listOf = (locale, items) => new Intl.ListFormat(texts[locale].listLanguage).format(items)

/** @type {(locale: Locale, value: number, digits: number) => string} */
const write = (locale, value, digits) =>
  value.toLocaleString(texts[locale].language, { minimumFractionDigits: digits, maximumFractionDigits: digits, useGrouping: false })

/** A number of a measure without its unit, or a dash. @type {(locale: Locale, id: string, value: number | null | undefined) => string} */
export const written = (locale, id, value) => (value === null || value === undefined ? missing : write(locale, value, digitsOf(id, value)))

/** @type {(bench: Bench, locale: Locale, id: string, value: number | null | undefined) => string} */
function withUnit(bench, locale, id, value) {
  if (value === null || value === undefined) return missing
  const unit = bench.measures.find((measure) => measure.id === id)?.unit
  return `${written(locale, id, value)}${unit === '%' ? '' : ' '}${unit}`
}

/** @param {Table} table */
function tableHtml({ head, rows, right }) {
  /** @type {(tag: string, cells: string[]) => string} */
  const row = (tag, cells) =>
    `<tr>${cells.map((cell, column) => `<${tag}${right(column) ? ' style="text-align: right"' : ''}>${withCode(cell)}</${tag}>`).join('')}</tr>`
  return `<table><thead>${row('th', head)}</thead><tbody>${rows.map((cells) => row('td', cells)).join('')}</tbody></table>`
}

/** @param {Bench} bench */
const stepsOf = (bench) => Object.keys(bench.newest.runs.heavy.steps ?? {}).length

const situations = /** @type {const} */ (['start', 'empty', 'list100', 'lines', 'parallel', 'parallel_new', 'heavy_time'])

/** @type {(bench: Bench, locale: Locale) => Table} */
function summaryTable(bench, locale) {
  const text = texts[locale]
  return {
    head: [text.situation, text.fastest, 'dale'],
    right: (column) => column === 2,
    rows: situations.map((id) => {
      const lowest = lowestOf(bench, id === 'heavy_time' ? heavyTools(bench) : smallTools, id)
      return [
        text.situations[id](stepsOf(bench)),
        lowest ? `${listOf(locale, lowest.tools.map(nameOf))}, ${withUnit(bench, locale, id, lowest.number)}` : missing,
        withUnit(bench, locale, id, numberOf(bench, 'dale', id)),
      ]
    }),
  }
}

/** One row for each measure, and one column for each tool. @type {(bench: Bench, locale: Locale, ids: string[], unit: boolean) => Table} */
function toolTable(bench, locale, ids, unit) {
  return {
    head: [texts[locale].measure, ...smallTools.map(nameOf)],
    right: (column) => column > 0,
    rows: ids.map((id) => [
      bench.names[id][locale],
      ...smallTools.map((tool) => (unit ? withUnit(bench, locale, id, numberOf(bench, tool, id)) : written(locale, id, numberOf(bench, tool, id)))),
    ]),
  }
}

/** @type {(bench: Bench, locale: Locale) => Table} */
function heavyTable(bench, locale) {
  const text = texts[locale]
  const tools = heavyTools(bench)
  /** @type {(label: string, cell: (tool: string) => string) => string[]} */
  const row = (label, cell) => [label, ...tools.map(cell)]
  return {
    head: [text.measure, ...tools.map(nameOf)],
    right: (column) => column > 0,
    rows: [
      row(text.time, (tool) => withUnit(bench, locale, 'heavy_time', numberOf(bench, tool, 'heavy_time'))),
      row(text.spread, (tool) => {
        const { min, max } = valueOf(bench, tool, 'heavy_time') ?? {}
        if (min === undefined || max === undefined) return missing
        return text.range(written(locale, 'heavy_time', min), withUnit(bench, locale, 'heavy_time', max))
      }),
      row(text.peak, (tool) => withUnit(bench, locale, 'heavy_memory', numberOf(bench, tool, 'heavy_memory'))),
      row(text.swap, (tool) => {
        const swap = valueOf(bench, tool, 'heavy_swap')
        return swap ? `${swap.median} / ${swap.runs}` : missing
      }),
    ],
  }
}

/** @param {string} text */
const paragraph = (text) => `<p>${withCode(text)}</p>`

/** @type {(bench: Bench, locale: Locale) => string} */
function introHtml(bench, locale) {
  const text = texts[locale]
  /** @param {string} tool */
  const heavy = (tool) => withUnit(bench, locale, 'heavy_time', numberOf(bench, tool, 'heavy_time'))
  const makes = heavyTools(bench).slice(1).map((tool) => text.takes(nameOf(tool), heavy(tool)))
  const start = withUnit(bench, locale, 'start', numberOf(bench, 'dale', 'start'))
  return paragraph(text.intro({ version: bench.versions.at(-1) ?? '', start, heavy: heavy('dale'), makes: listOf(locale, makes) }))
}

/** @type {(bench: Bench, locale: Locale) => string} */
function cpuHtml(bench, locale) {
  const dale = numberOf(bench, 'dale', 'cpu')
  const others = smallTools.slice(1).flatMap((tool) => numberOf(bench, tool, 'cpu') ?? [])
  if (dale === null || others.length === 0) return ''
  return paragraph(texts[locale].cpu(withUnit(bench, locale, 'cpu', dale), withUnit(bench, locale, 'cpu', Math.max(...others))))
}

const lossKinds = /** @type {const} */ ({ ms: 'time', s: 'time', MB: 'memory', '%': 'cpu', rounds: 'swap' })

/** @type {(bench: Bench, locale: Locale) => string} */
function losesHtml(bench, locale) {
  const text = texts[locale]
  const lines = lossesOf(bench).map(({ id, tools }) => {
    const unit = /** @type {keyof typeof lossKinds} */ (bench.measures.find((measure) => measure.id === id)?.unit)
    const kind = id === 'size' ? 'size' : (lossKinds[unit] ?? 'time')
    const reason = lossReasons[id]?.[locale]
    const sentence = text.loses[kind](listOf(locale, tools.map(nameOf)), tools.length)
    return `<li><strong>${withCode(bench.names[id][locale])}:</strong> ${withCode([sentence, reason].filter(Boolean).join(' '))}</li>`
  })
  return lines.length > 0 ? `<ul>${lines.join('')}</ul>` : paragraph(text.noLoss)
}

/** @type {(bench: Bench, locale: Locale) => string} */
function heavyStoryHtml(bench, locale) {
  const text = texts[locale]
  const makes = heavyTools(bench).slice(1).map((tool) => text.runsUpTo(nameOf(tool), tool.replace(/\D/g, '')))
  return paragraph(text.heavy({ steps: stepsOf(bench), makes: listOf(locale, makes), warmup: bench.newest.runs.heavy.warmup ?? 0 }))
}

/** How much more memory dale used than the first make, as a sentence. @type {(bench: Bench, locale: Locale) => string} */
function memorySentence(bench, locale) {
  const [, make] = heavyTools(bench)
  const [dale, other] = [numberOf(bench, 'dale', 'heavy_memory'), numberOf(bench, make, 'heavy_memory')]
  if (dale === null || !other) return ''
  const percent = Math.round((100 * (dale - other)) / other)
  return texts[locale].memoryAgainst(`${Math.abs(percent)}%`, Math.sign(percent), nameOf(make))
}

/** The least memory that was free before a round of the heavy work. @type {(bench: Bench, locale: Locale) => string} */
function freeSentence(bench, locale) {
  const free = [bench.newest, bench.others]
    .flatMap((file) => Object.values(file.tools))
    .flatMap((tool) => tool.heavy_rounds ?? [])
    .flatMap((round) => round.free_before_mb ?? [])
  if (free.length === 0) return ''
  // Down, because the sentence says "at least". The result counts in MB of 10^6 bytes, and the computer in GB of 2^30.
  return texts[locale].free(write(locale, Math.floor((Math.min(...free) * 1e6 * 10) / 2 ** 30) / 10, 1))
}

/** @type {(bench: Bench, locale: Locale) => string} */
function heavyResultHtml(bench, locale) {
  const text = texts[locale]
  const [, make] = heavyTools(bench)
  const [dale, other] = [numberOf(bench, 'dale', 'heavy_time'), numberOf(bench, make, 'heavy_time')]
  const time =
    dale === null || other === null
      ? ''
      : text.timeAgainst(
          withUnit(bench, locale, 'heavy_time', dale),
          withUnit(bench, locale, 'heavy_time', Math.abs(Number((dale - other).toFixed(1)))),
          Math.sign(Number((dale - other).toFixed(1))),
          nameOf(make),
        )
  const noSwap = heavyTools(bench).every((tool) => valueOf(bench, tool, 'heavy_swap')?.median === 0)
  const sentences = [time, memorySentence(bench, locale), freeSentence(bench, locale), text.swapIs, noSwap ? text.noSwap : text.someSwap, text.otherComputer]
  return paragraph(sentences.filter(Boolean).join(' '))
}

/** @type {(bench: Bench, locale: Locale) => string} */
function homeHtml(bench, locale) {
  const text = texts[locale]
  const { computer, warmup } = bench.newest.runs.heavy
  const sentences = [
    text.home({ steps: stepsOf(bench), chip: computer.chip ?? missing, memory: `${computer.memory_gb ?? missing}` }),
    freeSentence(bench, locale),
    text.homeNobody(warmup ?? 0),
    memorySentence(bench, locale),
  ]
  return paragraph(sentences.filter(Boolean).join(' '))
}

/** The numbers of a version, such as "3.2.57" of "GNU bash, version 3.2.57(1)-release". @param {string} [version] */
const numbersIn = (version = '') => version.match(/\d+(\.\d+)+/g) ?? []

/** @type {(bench: Bench, locale: Locale) => string} */
function methodHtml(bench, locale) {
  const text = texts[locale].method
  const { newest, others } = bench
  const { small, heavy } = newest.runs
  const { chip, cores, core_kinds = {}, memory_gb, system, power, load_at_start } = small.computer
  const kinds = Object.entries(core_kinds).map(([kind, count]) => `${count} ${text.kinds[/** @type {'Performance'} */ (kind)] ?? kind}`)
  const dates = [small, heavy, others.runs.small, others.runs.heavy].map((run) => run.date.slice(0, 10))
  /** @param {number[] | undefined} load */
  const load = (load) => (load ? write(locale, load[0], 1) : missing)
  const computer = [chip, cores && text.cores(cores, kinds.join(', ')), memory_gb && `${memory_gb} GB`, system, text.date(listOf(locale, [...new Set(dates)]))]

  const dale = newest.tools.dale.version
  const go = dale.match(/go(\d+(\.\d+)+)/)?.[1]
  const commit = dale.match(/vcs\.revision=([0-9a-f]{7})/)?.[1]
  const tools = smallTools.slice(1).flatMap((tool) => {
    const [version, node] = numbersIn(others.tools[tool]?.version)
    if (!version) return []
    if (tool === 'zx' && node) return text.withNode(version, node)
    return `${tool === 'make' ? 'GNU Make' : nameOf(tool)} ${version}`
  })
  const built = go && commit ? `, ${text.built(go, commit)}` : ''
  const versions = listOf(locale, [`dale ${bench.versions.at(-1)}${built}`, ...tools])

  /** @type {[string, (string | false | undefined)[]][]} */
  const items = [
    [
      text.computer,
      [`${computer.filter(Boolean).join(', ')}.`, text.power[/** @type {'plugged in'} */ (power)], text.load(load(load_at_start), load(heavy.computer.load_at_start))],
    ],
    [text.versions, [`${versions}.`, system?.startsWith('macOS') && text.system]],
    [text.work, [text.sameWork]],
    [
      text.repetition,
      [text.runs({ small: newest.tools.dale.values.empty?.runs ?? 0, waits: newest.tools.dale.values.parallel?.runs ?? 0, rounds: heavy.rounds ?? 0 })],
    ],
  ]
  return `<ul>${items.map(([label, sentences]) => `<li><strong>${label}:</strong> ${withCode(sentences.filter(Boolean).join(' '))}</li>`).join('')}</ul>`
}

const parts = {
  intro: introHtml,
  summary: (/** @type {Bench} */ bench, /** @type {Locale} */ locale) => tableHtml(summaryTable(bench, locale)),
  small: (/** @type {Bench} */ bench, /** @type {Locale} */ locale) =>
    tableHtml(toolTable(bench, locale, ['start', 'empty', 'list100', 'run100', 'parallel', 'lines'], false)),
  loses: losesHtml,
  weight: (/** @type {Bench} */ bench, /** @type {Locale} */ locale) => tableHtml(toolTable(bench, locale, ['memory', 'size'], true)),
  cpu: cpuHtml,
  heavyStory: heavyStoryHtml,
  heavy: (/** @type {Bench} */ bench, /** @type {Locale} */ locale) => tableHtml(heavyTable(bench, locale)),
  heavyResult: heavyResultHtml,
  method: methodHtml,
  home: homeHtml,
}

/** @typedef {keyof typeof parts} Part */

/** @type {(part: Part, bench: Bench, locale: Locale) => string} */
export const partHtml = (part, bench, locale) => parts[part](bench, locale)
