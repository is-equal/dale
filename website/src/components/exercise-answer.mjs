/**
 * Finds the position of the first pattern that matches the whole text. Extra spaces do not matter.
 * The keyboard of a phone writes “ ” for " " and — for --, so these count as the same.
 * @param {string[]} patterns
 * @param {string} text
 */
export function findAnswer(patterns, text) {
  const answer = text.replace(/[“”]/g, '"').replaceAll('—', '--').trim().replace(/\s+/g, ' ')
  return patterns.findIndex((pattern) => new RegExp(`^(?:${pattern})$`).test(answer))
}
