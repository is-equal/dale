/** Finds the position of the first pattern that matches the whole text. Extra spaces do not matter. */
export function findAnswer(patterns, text) {
  const answer = text.trim().replace(/\s+/g, ' ')
  return patterns.findIndex((pattern) => new RegExp(`^(?:${pattern})$`).test(answer))
}
