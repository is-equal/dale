/**
 * @typedef {{ id: string, name: import('./address.mjs').Texts, unit: string, digits?: number, values: (number | null)[] }} Measure
 * @typedef {'worse' | 'better' | 'same'} Verdict
 * @typedef {{ difference: number, percent: number | null, verdict: Verdict }} Change
 * @typedef {Pick<Measure, 'id' | 'name' | 'unit' | 'digits'> & { before: number | null, after: number | null, change: Change | null }} Row
 * @typedef {{ versions: { name: string }[], measures: Measure[], reasons: { version: string, measures: string[], text: import('./address.mjs').Texts }[] }} Data
 */

/** A smaller change, in percent, shows as the same. */
const smallest = 1

/**
 * The change from one value to another. Less is better. It is null if one of the two does not exist.
 * @type {(before: number | null, after: number | null) => Change | null}
 */
function changeOf(before, after) {
  if (before == null || after == null) return null
  // 5.6 - 5.3 is not 0.3 for a computer, but a whole number of hundredths is exact.
  const hundredths = Math.round((after - before) * 100)
  // A change from zero has no percent.
  const percent = before === 0 ? null : hundredths / before
  const isSame = hundredths === 0 || (percent !== null && Math.abs(percent) < smallest)
  return { difference: hundredths / 100, percent, verdict: isSame ? 'same' : hundredths > 0 ? 'worse' : 'better' }
}

/**
 * All the measures of two versions, always in the same order, so that a person finds each one at the same place.
 * @param {Pick<Data, 'measures'>} data
 * @param {number} from the index of the older version
 * @param {number} to the index of the newer version
 * @returns {Row[]}
 */
export function compare({ measures }, from, to) {
  return measures.map(({ id, name, unit, digits, values }) => {
    const [before, after] = [values[from], values[to]]
    return { id, name, unit, digits, before, after, change: changeOf(before, after) }
  })
}

/** @param {Row[]} rows @param {Verdict} verdict */
export const countOf = (rows, verdict) => rows.filter(({ change }) => change?.verdict === verdict).length

/**
 * A reason belongs to a comparison if its version came after the older one, and one of its measures changed.
 * @param {Pick<Data, 'versions'>} data
 * @param {Pick<Data['reasons'][number], 'version' | 'measures'>} reason
 * @param {number} from
 * @param {number} to
 * @param {Row[]} rows
 */
export function explains({ versions }, reason, from, to, rows) {
  const index = versions.findIndex(({ name }) => name === reason.version)
  const moved = rows.some(({ id, change }) => reason.measures.includes(id) && change != null && change.verdict !== 'same')
  return from < index && index <= to && moved
}
