import { laterVersionOf } from './version-plan.mjs'
import { statuses, versions } from './versions.mjs'

// A component writes its own tags, and its links have more attributes.
const wordLink = /<a href="\/(?:(pt-br|es)\/)?(reference\/[\w-]+)\/">(?:(?!<\/a>)[\s\S])*<\/a>/g

/**
 * Puts the number of the version after each link to a word that arrives after the page. path is the address of the page.
 * @param {string} html
 * @param {string} path
 */
export function withLaterWords(html, path) {
  const pageVersion = versionOf(path.match(/reference\/[\w-]+/)?.[0] ?? '')
  return html.replace(wordLink, (link, locale = 'root', word) => {
    if (versionOf(word) <= pageVersion) return link
    const { id, status } = versions[versionOf(word)]
    const text = statuses[status].tag[/** @type {import('./address.mjs').Locale} */ (locale)]
    return `${link} <span class="version-tag" title="${text} ${id}" data-pagefind-ignore><span class="sr-only">${text} </span>${id}</span>`
  })
}

/**
 * The place of the version that brings the word. A page that is not a word has the first version.
 * @param {string} word
 */
function versionOf(word) {
  return versions.indexOf(laterVersionOf([word]) ?? versions[0])
}
