import { base, locales } from '../address.mjs'

const otherLocales = Object.keys(locales).filter((locale) => locale !== 'root')

/** The id of a page is its address without the folder of the site: "", "reference/run", "es/ai". */
export function localeOf(id) {
  return otherLocales.find((locale) => id === locale || id.startsWith(`${locale}/`)) ?? 'root'
}

export function pageAddress(id) {
  return id ? `${base}/${id}/` : `${base}/`
}

/** "/dale/reference/run/" has its Markdown at "/dale/reference/run.md", and a home at "index.md". */
export function markdownAddress(id) {
  const isHome = id === '' || otherLocales.includes(id)
  return isHome ? `${pageAddress(id)}index.md` : `${base}/${id}.md`
}

/** entry: the page of Starlight. The dev server gives the 404 page the id of the address that is missing. */
export function hasMarkdown(entry) {
  return !entry.data.head.some(({ attrs }) => attrs?.name === 'robots' && String(attrs.content).includes('noindex'))
}

export function indexAddress(locale) {
  return `${pageAddress(locale === 'root' ? '' : locale)}llms.txt`
}

export const fullAddress = `${base}/llms-full.txt`

/** The link of a page in its Markdown version: the pages go to their Markdown, and the rest stays. */
export function markdownLink(href) {
  const [address, hash] = href.split('#')
  if (!address.startsWith(`${base}/`) || !address.endsWith('/')) return href
  const id = address.slice(base.length + 1, -1)
  return markdownAddress(id) + (hash ? `#${hash}` : '')
}
