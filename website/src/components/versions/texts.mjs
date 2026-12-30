/**
 * @typedef {import('../../version-changes.mjs').Row} Row
 * @typedef {import('../../version-changes.mjs').Verdict} Verdict
 */

/** The arrow follows the number, and less is better. */
export const signs = { worse: '▲', better: '▼', same: '=' }

/** What a cell shows if a version does not have the measure, as in the other tables of the page. */
export const missing = '-'

/**
 * The words around the measures of the versions, in the three languages. The names and the reasons are in src/bench-texts.mjs.
 * @type {Record<import('../../address.mjs').Locale, {
 *   language: string, compare: string, with: string, older: string, newer: string, measure: string, difference: string,
 *   verdicts: Record<Verdict, [one: string, many: string]>,
 * }>}
 */
export const texts = {
  root: {
    // The form of the numbers
    language: 'en',
    compare: 'Compare',
    with: 'with',
    older: 'Older version',
    newer: 'Newer version',
    measure: 'Measure',
    difference: 'Difference',
    verdicts: { worse: ['got worse', 'got worse'], better: ['got better', 'got better'], same: ['same', 'same'] },
  },
  'pt-br': {
    language: 'pt-BR',
    compare: 'Comparar',
    with: 'com',
    older: 'Versão mais antiga',
    newer: 'Versão mais nova',
    measure: 'Medida',
    difference: 'Diferença',
    verdicts: { worse: ['piorou', 'pioraram'], better: ['melhorou', 'melhoraram'], same: ['igual', 'iguais'] },
  },
  es: {
    // Latin America writes 0.3, and "es" alone gives 0,3.
    language: 'es-MX',
    compare: 'Comparar',
    with: 'con',
    older: 'Versión más antigua',
    newer: 'Versión más nueva',
    measure: 'Medida',
    difference: 'Diferencia',
    verdicts: { worse: ['empeoró', 'empeoraron'], better: ['mejoró', 'mejoraron'], same: ['igual', 'iguales'] },
  },
}

/**
 * The cells of a row in the form of a language: "3.5 ms", "6.8 ms" and "+3.3 ms (+94%)".
 * @param {string} language
 * @param {Row} row
 */
export function cellsOf(language, { before, after, unit, change, digits: own }) {
  // One digit more than in the other tables of the page, because two versions of dale can differ by less than a tenth.
  const digits = own ?? (Math.max(before ?? 0, after ?? 0) >= 1000 ? 1 : 2)
  /** @param {number} value */
  const number = (value) => value.toLocaleString(language, { minimumFractionDigits: digits, maximumFractionDigits: digits, useGrouping: false })
  /** @param {number} value */
  const withUnit = (value) => `${number(value)}${unit === '%' || !unit ? unit : ` ${unit}`}`
  /** @param {number | null} value */
  const cell = (value) => (value == null ? missing : withUnit(value))
  return { before: cell(before), after: cell(after), difference: differenceIn(language, change, withUnit) }
}

/** A small difference shows as the same, and still has its numbers. @type {(language: string, change: Row['change'], withUnit: (value: number) => string) => string} */
function differenceIn(language, change, withUnit) {
  if (!change) return missing
  if (change.difference === 0) return '0%'
  const sign = change.difference > 0 ? '+' : '−'
  const amount = `${sign}${withUnit(Math.abs(change.difference))}`
  if (change.percent === null) return amount
  const percent = Math.abs(change.percent)
  // A change is never "+0%".
  const written = percent < 1 ? Math.max(percent, 0.1).toLocaleString(language, { maximumFractionDigits: 1 }) : Math.round(percent)
  return `${amount} (${sign}${written}%)`
}
