// Writes the extension in a folder: node build.mjs FOLDER [--local]
// With --local, Zed takes the grammar from this computer and not from GitHub, so you can try a commit that is
// not pushed.
import { cpSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const [folder, option] = process.argv.slice(2)
if (!folder || (option && option !== '--local')) {
  console.error('Use: node build.mjs FOLDER [--local]')
  process.exit(2)
}

mkdirSync(folder, { recursive: true })
for (const name of ['LICENSE', 'README.md', 'extension.toml', 'languages']) {
  cpSync(join(here, name), join(folder, name), { recursive: true })
}
cpSync(join(here, '../vscode/snippets'), join(folder, 'snippets'), { recursive: true })
if (option) useLocalGrammar(join(folder, 'extension.toml'))

function useLocalGrammar(manifest) {
  const repository = pathToFileURL(join(here, '../..')).href.replace(/\/$/, '')
  const [extension, grammar] = readFileSync(manifest, 'utf8').split('[grammars.dale]')
  const local = grammar.replace(/repository = ".*"/, `repository = "${repository}"`)
  writeFileSync(manifest, `${extension}[grammars.dale]${local}`)
}
