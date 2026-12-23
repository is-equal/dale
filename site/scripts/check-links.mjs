import { readdirSync, readFileSync, existsSync } from 'node:fs'
import { join, sep } from 'node:path'
import { fileURLToPath } from 'node:url'

const dist = fileURLToPath(new URL('../dist/', import.meta.url))
// The folder of the site on the server: "base" in astro.config.mjs.
const siteBase = '/dale/'
const otherLocales = ['pt-br', 'es']
const minimumText = 80

if (!existsSync(dist)) {
  console.error('check-links: site/dist does not exist. Run "npm run build" first.')
  process.exit(1)
}

const pages = new Map(findPages().map((path) => [path, readPage(path)]))
const problems = [...brokenLinks(), ...missingTranslations(), ...emptyPages()]

if (problems.length > 0) {
  console.error(problems.join('\n'))
  console.error(`\ncheck-links: ${problems.length} problems in ${pages.size} pages`)
  process.exit(1)
}
console.log(`check-links: ${pages.size} pages, no broken link, same pages in each language`)

function findPages() {
  return readdirSync(dist, { recursive: true })
    .map((path) => path.split(sep).join('/'))
    .filter((path) => path.endsWith('.html'))
}

function readPage(path) {
  const html = readFileSync(join(dist, path), 'utf8').replace(/<script[\s\S]*?<\/script>|<style[\s\S]*?<\/style>/g, '')
  const main = html.match(/<main[\s\S]*<\/main>/)?.[0] ?? html
  return {
    ids: new Set([...html.matchAll(/\sid="([^"]+)"/g)].map((match) => decode(match[1]))),
    links: [...html.matchAll(/<a\s[^>]*?href="([^"]*)"/g)].map((match) => decode(match[1])),
    text: main.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim(),
  }
}

function decode(text) {
  return text.replace(/&#38;|&amp;/g, '&').replace(/&#39;/g, "'").replace(/&quot;/g, '"')
}

function brokenLinks() {
  const found = []
  for (const [path, page] of pages) {
    for (const link of new Set(page.links)) {
      const problem = linkProblem(path, link)
      if (problem) found.push(`${path}: ${link || '(empty link)'}: ${problem}`)
    }
  }
  return found
}

function linkProblem(from, link) {
  if (link === '') return 'the link has no target'
  const base = new URL(`http://site.local${siteBase}${from.replace(/index\.html$/, '')}`)
  const url = new URL(link, base)
  if (url.host !== base.host) return undefined

  if (!url.pathname.startsWith(siteBase)) return `the link leaves ${siteBase}`

  const path = decodeURIComponent(url.pathname.slice(siteBase.length))
  if (languageOf(path) !== languageOf(from)) return 'the link goes to another language'
  const target = pageOf(path)
  if (!target) return existsSync(join(dist, path)) ? undefined : 'the page does not exist'
  const anchor = decodeURIComponent(url.hash.slice(1))
  if (anchor && anchor !== '_top' && !pages.get(target).ids.has(anchor)) return `the page has no #${anchor}`
  return undefined
}

function languageOf(path) {
  return otherLocales.find((locale) => path.startsWith(`${locale}/`))
}

function pageOf(path) {
  const candidates = [path, `${path}index.html`, `${path}/index.html`, `${path}.html`]
  return candidates.find((candidate) => pages.has(candidate))
}

function missingTranslations() {
  const isTranslated = (path) => otherLocales.some((locale) => path.startsWith(`${locale}/`))
  const root = [...pages.keys()].filter((path) => !isTranslated(path) && path !== '404.html')
  return otherLocales.flatMap((locale) => {
    const own = [...pages.keys()].filter((path) => path.startsWith(`${locale}/`)).map((path) => path.slice(locale.length + 1))
    return [
      ...root.filter((path) => !own.includes(path)).map((path) => `${path}: no page in "${locale}"`),
      ...own.filter((path) => !root.includes(path)).map((path) => `${locale}/${path}: no page in English`),
    ]
  })
}

function emptyPages() {
  return [...pages]
    .filter(([path, page]) => path !== '404.html' && page.text.length < minimumText)
    .map(([path]) => `${path}: the page is empty`)
}
