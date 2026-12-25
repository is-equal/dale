// Writes a copy of the extension in dist/ that takes the grammar from this computer, and not from GitHub.
// It lets you try a commit that is not pushed.
import { cpSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const dist = join(here, 'dist')
const repository = pathToFileURL(join(here, '../..')).href.replace(/\/$/, '')

mkdirSync(dist, { recursive: true })
for (const name of ['LICENSE', 'languages', 'snippets']) cpSync(join(here, name), join(dist, name), { recursive: true })
const manifest = readFileSync(join(here, 'extension.toml'), 'utf8')
const [extension, grammar] = manifest.split('[grammars.dale]')
const local = grammar.replace(/repository = ".*"/, `repository = "${repository}"`)
writeFileSync(join(dist, 'extension.toml'), `${extension}[grammars.dale]${local}`)
