import { wordGroups } from './sidebar.mjs'
import { versions } from './versions.mjs'

/** @typedef {import('./versions.mjs').Version} Version */

const words = wordGroups.flatMap(({ items }) => items)

/** @param {string} slug */
export function isWord(slug) {
  return words.includes(slug)
}

/** @param {string} slug */
export function versionOfWord(slug) {
  return versions.find((version) => version.words.includes(slug)) ?? versions[0]
}

/**
 * The words that the version brings, in the order of the menu.
 * @param {Version} version
 */
export function wordsOf(version) {
  return words.filter((slug) => versionOfWord(slug) === version)
}

/**
 * The version that brings the last of these words. The first version gives undefined, because it needs no tag.
 * @param {string[]} slugs
 */
export function laterVersionOf(slugs) {
  return versions.slice(1).findLast((version) => slugs.some((slug) => versionOfWord(slug) === version))
}

/**
 * The last version with a feature whose English link starts with this address, such as "/ai/".
 * @param {string} address
 */
export function versionOfFeature(address) {
  const version = versions.findLast(({ features }) => features.some(({ href }) => href?.root.startsWith(address)))
  if (!version) throw new Error(`no feature of src/versions.mjs links to ${address}`)
  return version
}

/**
 * The words that the code of a recipe uses. The English page lists them all in one line.
 * @param {string} body
 */
export function wordsOfRecipe(body) {
  const line = body.match(/^Words used:.*$/m)?.[0]
  if (!line) throw new Error('a recipe has no line "Words used:"')
  return [...line.matchAll(/\(\/(reference\/[\w-]+)\/\)/g)].map(([, slug]) => slug)
}
