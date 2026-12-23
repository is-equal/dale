import { wordGroups } from './sidebar.mjs'
import { versions } from './versions.mjs'

const words = wordGroups.flatMap(({ items }) => items)
const asClass = (id) => id.replaceAll('.', '-')

export function isWord(slug) {
  return words.includes(slug)
}

export function versionOfWord(slug) {
  return versions.find((version) => version.words.includes(slug)) ?? versions[0]
}

export function wordCount(version) {
  return words.filter((slug) => versionOfWord(slug) === version).length
}

/** An element with these classes shows only when the reader chose a version older than this one. */
export function laterClasses({ id }) {
  return `later since-${asClass(id)}`
}

export function columnClass({ id }) {
  return `column-${asClass(id)}`
}

/** The rules that answer to the choice, which is the data-version of the page. */
export function versionStyles() {
  const ids = versions.map(({ id }) => id)
  const rules = ids.flatMap((chosen, index) => {
    const root = `:root[data-version="${chosen}"]`
    const later = ids.slice(index + 1).map((id) => `${root} .later.since-${asClass(id)}`)
    return [
      `${root} thead .column-${asClass(chosen)}{background:var(--dale-yellow);color:var(--dale-on-color)}`,
      ...(later.length > 0 ? [`${later}{display:inline-block}`] : []),
    ]
  })
  return ['.later{display:none}', ...rules].join('')
}
