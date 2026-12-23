import { existsSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { base, locales, site } from '../src/address.mjs'
import { sidebar } from '../src/sidebar.mjs'
import { checkSite } from './site-problems.mjs'

const dist = fileURLToPath(new URL('../dist/', import.meta.url))

if (!existsSync(dist)) {
  console.error('check-links: site/dist does not exist. Run "npm run build" first.')
  process.exit(1)
}

const { pageCount, problems } = checkSite({ dist, site, base, locales, sidebar })
if (problems.length > 0) {
  console.error(`${problems.join('\n')}\n\ncheck-links: ${problems.length} problems in ${pageCount} pages`)
  process.exit(1)
}
console.log(`check-links: ${pageCount} pages, no broken link or file, same pages in each language, the menu and the sitemap`)
