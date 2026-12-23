import { laterVersionOf } from './version-plan.mjs'
import { statuses, versions } from './versions.mjs'

// A component writes its own tags, and its links have more attributes.
const wordLink = /<a href="\/(?:(pt-br|es)\/)?(reference\/[\w-]+)\/">(?:(?!<\/a>)[\s\S])*<\/a>/g

/** Puts the number of the version after each link to a word that arrives after the page. path is the address of the page. */
export function withLaterWords(html, path) {
  const pageVersion = versions.indexOf(laterVersionOf([path.match(/reference\/[\w-]+/)?.[0]]))
  return html.replace(wordLink, (link, locale = 'root', word) => {
    const version = laterVersionOf([word])
    if (versions.indexOf(version) <= pageVersion) return link
    const text = statuses[version.status].tag[locale]
    return `${link} <span class="version-tag" title="${text} ${version.id}" data-pagefind-ignore><span class="sr-only">${text} </span>${version.id}</span>`
  })
}
