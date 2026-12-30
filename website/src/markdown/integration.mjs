import { globSync, readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { base } from '../address.mjs'
import { fullAddress, indexAddress, localeNames, markdownAddress, pageAddress } from './address.mjs'
import { fullFile, indexFile, readTextPage } from './text-files.mjs'

/**
 * @typedef {import('../sidebar.mjs').Item} Item
 * @typedef {import('./text-files.mjs').TextPages} TextPages
 */

/**
 * Writes the Markdown of each page, llms.txt and llms-full.txt from the HTML, for the AI models.
 * @param {{ sidebar: Item[] }} options
 * @returns {import('astro').AstroIntegration}
 */
export function markdownFiles({ sidebar }) {
  return {
    name: 'dale-markdown-files',
    hooks: {
      'astro:build:done': ({ dir, logger }) => {
        const dist = fileURLToPath(dir)
        const pages = new Map(
          globSync('**/index.html', { cwd: dist })
            .map((path) => path.replaceAll('\\', '/').replace(/\/?index\.html$/, ''))
            .map((id) => readTextPage(id, readFileSync(`${dist}${id && `${id}/`}index.html`, 'utf8')))
            .filter((page) => page !== undefined)
            .map((page) => [page.id, page]),
        )
        const files = textFiles(pages, sidebar)
        for (const [address, text] of files) writeFileSync(dist + address.slice(base.length + 1), text)
        logger.info(`${files.length} text files for the AI models`)
      },
      'astro:server:setup': ({ server }) => {
        server.middlewares.use(async (request, response, next) => {
          // Astro already took the folder of the website out of the address.
          const address = base + (request.url ?? '/').split('?')[0]
          const home = server.resolvedUrls?.local[0]
          if (!home || !/\.(md|txt)$/.test(address)) return next()
          try {
            const text = await devFile(address, new URL(home).origin, sidebar)
            if (text === undefined) return next()
            response.setHeader('content-type', `text/${address.endsWith('.md') ? 'markdown' : 'plain'}; charset=utf-8`)
            response.end(text)
          } catch (error) {
            next(error)
          }
        })
      },
    },
  }
}

/** @type {(pages: TextPages, sidebar: Item[]) => [address: string, text: string][]} */
function textFiles(pages, sidebar) {
  /** @type {[address: string, text: string][]} */
  const files = [[fullAddress, fullFile(pages, sidebar)]]
  for (const { id, markdown } of pages.values()) files.push([markdownAddress(id), markdown])
  for (const locale of localeNames) files.push([indexAddress(locale), indexFile(locale, pages, sidebar)])
  return files
}

/**
 * The dev server has no built HTML, so each file asks the server for the pages that it needs.
 * @type {(address: string, origin: string, sidebar: Item[]) => Promise<string | undefined>}
 */
async function devFile(address, origin, sidebar) {
  /** @param {string} id */
  const readPage = async (id) => {
    const response = await fetch(origin + pageAddress(id))
    return response.ok ? readTextPage(id, await response.text()) : undefined
  }
  if (address.endsWith('.md')) {
    const id = address.slice(base.length + 1).replace(/\/?index\.md$/, '')
    return markdownAddress(id) === address ? (await readPage(id))?.markdown : undefined
  }
  const locale = address === fullAddress ? 'root' : localeNames.find((name) => indexAddress(name) === address)
  if (!locale) return undefined
  const prefix = locale === 'root' ? '' : `${locale}/`
  /** @type {TextPages} */
  const pages = new Map()
  for (const id of [prefix.slice(0, -1), ...slugsOf(sidebar).map((slug) => prefix + slug)]) {
    const page = await readPage(id)
    if (page) pages.set(id, page)
  }
  return address === fullAddress ? fullFile(pages, sidebar) : indexFile(locale, pages, sidebar)
}

/** @type {(items: Item[]) => string[]} */
function slugsOf(items) {
  return items.flatMap((item) => (typeof item === 'string' ? [item] : 'items' in item ? slugsOf(item.items) : [item.slug]))
}
