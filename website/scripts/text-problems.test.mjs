import assert from 'node:assert/strict'
import { test } from 'node:test'
import { textProblems } from './text-problems.mjs'

const site = { base: '/docs', locales: { root: { lang: 'en' }, es: { lang: 'es' } } }
const page = (address) => `<link rel="alternate" type="text/markdown" href="/docs/${address}">`
const code = '```dale\nrun a\n```'

function problemsOf({ texts = {}, pages = {}, sources = {} } = {}) {
  const files = {
    texts: {
      'index.md': '# Home\n',
      'a.md': `# A\n\n[Home](/docs/index.md) \`<b>\`\n\n${code}\n`,
      'es/index.md': '# Inicio\n',
      'es/a.md': '# A\n',
      'llms.txt': '- [A](/docs/a.md): Text\n',
      'es/llms.txt': '- [A](/docs/es/a.md): Texto\n',
      'llms-full.txt': '',
      ...texts,
    },
    pages: {
      'index.html': page('index.md'),
      'a/index.html': page('a.md'),
      'es/index.html': page('es/index.md'),
      'es/a/index.html': page('es/a.md'),
      '404.html': '<meta name="robots" content="noindex">',
      ...pages,
    },
    sources: { 'a.mdx': code, ...sources },
  }
  const present = (group) => new Map(Object.entries(group).filter(([, text]) => text !== undefined))
  return textProblems({ texts: present(files.texts), pages: present(files.pages), sources: present(files.sources) }, site)
}

test('correct files have no problem', () => {
  assert.deepEqual(problemsOf(), [])
})

for (const [rule, files, expected] of [
  ['a page without its Markdown', { texts: { 'es/a.md': undefined, 'es/llms.txt': '' } }, 'es/a.md: the page has no Markdown version'],
  ['a Markdown file without a page', { pages: { 'es/a/index.html': undefined } }, 'es/a.md: the Markdown version has no page'],
  ['a page that does not link to its Markdown', { pages: { 'a/index.html': page('index.md') } }, 'a.md: its page has no link to it'],
  ['a tag in the text', { texts: { 'es/a.md': '# A\n\n<div>b\n' } }, 'es/a.md: HTML or JSX in the text: <div>b'],
  ['a code that differs from the page', { sources: { 'a.mdx': '```dale\nrun b\n```' } }, 'a.md: a block of code of the page is missing or different: "dale\\nrun b"'],
  ['a link to a page without Markdown', { texts: { 'es/a.md': '[b](/docs/es/b/)' } }, 'es/a.md: /docs/es/b/: no text file has this address'],
  ['a page that the index forgets', { texts: { 'llms.txt': '# dale\n' } }, 'llms.txt: a.md is not there once, with a description'],
  ['a missing file with all the pages', { texts: { 'llms-full.txt': undefined } }, 'llms-full.txt: the file does not exist'],
]) {
  test(`${rule} is a problem`, () => assert.deepEqual(problemsOf(files), [expected]))
}
