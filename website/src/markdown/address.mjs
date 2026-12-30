import { base, locales } from '../address.mjs'

/** @typedef {import('../address.mjs').Locale} Locale */

// Not in src/address.mjs, because the scripts of the pages load that file, and the build would keep this call in each page.
export const localeNames = /** @type {Locale[]} */ (Object.keys(locales))

const otherLocales = localeNames.filter((locale) => locale !== 'root')

/**
 * The id of a page is its address without the folder of the website: "", "reference/run", "es/ai".
 * @param {string} id
 * @returns {Locale}
 */
export function localeOf(id) {
  return otherLocales.find((locale) => id === locale || id.startsWith(`${locale}/`)) ?? 'root'
}

/** @param {string} id */
export function pageAddress(id) {
  return id ? `${base}/${id}/` : `${base}/`
}

/**
 * An address without a file name has its Markdown at "index.md", as https://llmstxt.org says.
 * @param {string} id
 */
export function markdownAddress(id) {
  return `${pageAddress(id)}index.md`
}

/**
 * The dev server gives the 404 page the id of the address that is missing.
 * @param {import('@astrojs/starlight/route-data').StarlightRouteData['entry']} entry
 */
export function hasMarkdown(entry) {
  return !entry.data.head.some(({ attrs }) => attrs?.name === 'robots' && String(attrs.content).includes('noindex'))
}

/** @param {Locale} locale */
export function indexAddress(locale) {
  return `${pageAddress(locale === 'root' ? '' : locale)}llms.txt`
}

export const fullAddress = `${base}/llms-full.txt`

/**
 * The link of a page in its Markdown version: the pages go to their Markdown, and the rest stays.
 * @param {string} href
 */
export function markdownLink(href) {
  const [address, hash] = href.split('#')
  if (!address.startsWith(`${base}/`) || !address.endsWith('/')) return href
  const id = address.slice(base.length + 1, -1)
  return markdownAddress(id) + (hash ? `#${hash}` : '')
}
