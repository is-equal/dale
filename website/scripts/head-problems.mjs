import { attributesOf, decode } from '../src/markdown/html-tree.mjs'

const errorPage = '404.html'
const required = ['description', 'og:title', 'og:description', 'og:url', 'og:type', 'og:locale', 'og:image', 'og:image:alt', 'og:site_name', 'twitter:card']
// Each page has one of these for each other language, or for each tool that builds it.
const repeatable = ['og:locale:alternate', 'generator']

/** @typedef {{ path: string, lang?: string, title: string, metas: Map<string, (string | undefined)[]> }} Head */

/**
 * Examines what a search engine and a link preview read of each page. pages: path in dist to its HTML.
 * @param {Map<string, string>} pages
 * @param {{ site: string, base: string, locales: Record<string, { lang: string }> }} website
 */
export function headProblems(pages, { site, base, locales }) {
  /** @param {string} path */
  const localeOf = (path) => Object.keys(locales).find((locale) => path.startsWith(`${locale}/`)) ?? 'root'
  /** @param {string} path */
  const isHome = (path) => path === 'index.html' || path === `${localeOf(path)}/index.html`
  const heads = [...pages].map(([path, html]) => ({ path, ...readHead(html) }))
  const problems = heads.flatMap(({ path, lang, title, metas }) => {
    const isError = path === errorPage
    const siteEnd = ` | ${metas.get('og:site_name')?.[0]}`
    const wanted = {
      // A preview already shows the name of the website beside the title.
      'og:title': title.endsWith(siteEnd) ? title.slice(0, -siteEnd.length) : title,
      'og:type': isHome(path) || isError ? 'website' : 'article',
      ...(isError ? { robots: 'noindex' } : {
        'og:url': `${site}${base}/${path.replace(/index\.html$/, '')}`,
        'og:description': metas.get('description')?.[0],
        robots: undefined,
      }),
    }
    const missing = isError ? [] : required.filter((name) => !metas.get(name)?.[0])
    const locale = metas.get('og:locale')?.[0] ?? ''
    return [
      ...missing.map((name) => `${name} is missing`),
      ...[...metas].filter(([name, values]) => values.length > 1 && !repeatable.includes(name)).map(([name]) => `${name} is there more than once`),
      ...Object.entries(wanted)
        .filter(([name, value]) => !missing.includes(name) && metas.get(name)?.[0] !== value)
        .map(([name, value]) => `${name} is ${JSON.stringify(metas.get(name)?.[0])}, not ${JSON.stringify(value)}`),
      ...(lang === locales[localeOf(path)].lang ? [] : [`the language of <html> is "${lang}"`]),
      ...(/^[a-z]{2}_[A-Z]{2}$/.test(locale) ? [] : [`og:locale is "${locale}", without the form language_TERRITORY`]),
    ].map((text) => `${path}: head: ${text}`)
  })
  /** @param {(head: Head) => string | undefined} field */
  const repeated = (field) => {
    const groups = Object.groupBy(heads.filter((head) => field(head)), (head) => `${localeOf(head.path)} ${field(head)}`)
    return Object.values(groups).flatMap((group = []) => (group.length > 1 ? [group.map(({ path }) => path).join(', ')] : []))
  }
  return [
    ...problems,
    ...repeated(({ title }) => title).map((paths) => `${paths}: head: the same title`),
    ...repeated(({ metas }) => metas.get('description')?.[0]).map((paths) => `${paths}: head: the same description`),
  ]
}

/** @type {(html: string) => Omit<Head, 'path'>} */
function readHead(html) {
  const [head] = html.split('</head>')
  /** @param {string} name */
  const tagsOf = (name) => [...head.matchAll(new RegExp(`<${name}\\b((?:"[^"]*"|'[^']*'|[^"'>])*)>`, 'g'))].map(([, text]) => attributesOf(text))
  const metas = Map.groupBy(tagsOf('meta').filter(({ name, property }) => name ?? property), ({ name, property }) => name ?? property ?? '')
  return {
    lang: tagsOf('html')[0]?.lang,
    title: decode(head.match(/<title>([\s\S]*?)<\/title>/)?.[1] ?? ''),
    metas: new Map([...metas].map(([name, tags]) => [name, tags.map(({ content }) => content)])),
  }
}
