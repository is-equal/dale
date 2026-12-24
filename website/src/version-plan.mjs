import { wordGroups } from './sidebar.mjs'
import { versions } from './versions.mjs'

const words = wordGroups.flatMap(({ items }) => items)

export function isWord(slug) {
  return words.includes(slug)
}

export function versionOfWord(slug) {
  return versions.find((version) => version.words.includes(slug)) ?? versions[0]
}

/** The words that the version brings, in the order of the menu. */
export function wordsOf(version) {
  return words.filter((slug) => versionOfWord(slug) === version)
}

/** The version that brings the last of these words. The first version gives undefined, because it needs no tag. */
export function laterVersionOf(slugs) {
  return versions.slice(1).findLast((version) => slugs.some((slug) => versionOfWord(slug) === version))
}

/** The last version with a feature whose English link starts with this address, such as "/ai/". */
export function versionOfFeature(address) {
  const version = versions.findLast(({ features }) => features.some(({ href }) => href?.root.startsWith(address)))
  if (!version) throw new Error(`no feature of src/versions.mjs links to ${address}`)
  return version
}

/** The words that the code of a recipe uses. The English page lists them all in one line. */
export function wordsOfRecipe(body) {
  const line = body.match(/^Words used:.*$/m)?.[0]
  if (!line) throw new Error('a recipe has no line "Words used:"')
  return [...line.matchAll(/\(\/(reference\/[\w-]+)\/\)/g)].map(([, slug]) => slug)
}
