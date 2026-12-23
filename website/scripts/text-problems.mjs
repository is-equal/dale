import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { listFiles } from './example-files.mjs'

/** Reads the built text files, the HTML and the sources of the pages, for textProblems. */
export function readTexts(dist, docs) {
  const read = (folder, paths) => new Map(paths.map((path) => [path, readFileSync(join(folder, path), 'utf8')]))
  const built = listFiles(dist).filter((path) => !path.startsWith('pagefind/'))
  return {
    texts: read(dist, built.filter((path) => /\.(md|txt)$/.test(path))),
    pages: read(dist, built.filter((path) => path.endsWith('.html'))),
    sources: read(docs, listFiles(docs).filter((path) => path.endsWith('.mdx'))),
  }
}

/** Examines the files for the AI models and gives one line of text for each problem. */
export function textProblems({ texts, pages, sources }, { base, locales }) {
  const otherLocales = Object.keys(locales).filter((locale) => locale !== 'root')
  const isIndexed = (html) => !/<meta name="robots" content="[^"]*noindex/.test(html)
  const expected = new Map([...pages].filter(([, html]) => isIndexed(html)).map(([path, html]) => [markdownPath(path, otherLocales), html]))
  const markdown = [...texts].filter(([path]) => path.endsWith('.md'))
  const sourceOf = new Map([...sources].map(([path, text]) => [markdownPath(path.replace(/(^|\/)index\.mdx$|\.mdx$/, '/index.html').replace(/^\//, ''), otherLocales), text]))
  return [
    ...[...expected.keys()].filter((path) => !texts.has(path)).map((path) => `${path}: the page has no Markdown version`),
    ...markdown.filter(([path]) => !expected.has(path)).map(([path]) => `${path}: the Markdown version has no page`),
    ...[...expected].filter(([path, html]) => !linksTo(html, `${base}/${path}`)).map(([path]) => `${path}: its page has no link to it`),
    ...markdown.flatMap(([path, text]) => leftovers(text).map((line) => `${path}: HTML or JSX in the text: ${line}`)),
    ...markdown.flatMap(([path, text]) => missingCode(text, sourceOf.get(path) ?? '').map((code) => `${path}: a block of code of the page is missing or different: ${code}`)),
    ...[...texts].flatMap(([path, text]) => brokenLinks(text, texts, base).map((link) => `${path}: ${link}: no text file has this address`)),
    ...Object.keys(locales).flatMap((locale) => indexProblems(locale, { texts, base, otherLocales, markdown })),
    ...(texts.has('llms-full.txt') ? [] : ['llms-full.txt: the file does not exist']),
  ]
}

function markdownPath(htmlPath, otherLocales) {
  const folder = htmlPath.replace(/\/?index\.html$/, '')
  if (folder === '') return 'index.md'
  return otherLocales.includes(folder) ? `${folder}/index.md` : `${folder}.md`
}

function linksTo(html, address) {
  return (html.match(/<link\b[^>]*>/g) ?? []).some((tag) => tag.includes('rel="alternate"') && tag.includes('type="text/markdown"') && tag.includes(`href="${address}"`))
}

const fences = /^( *)(`{3,})(\S*)[^\n]*\n([\s\S]*?)\n?\1\2$/gm

function codesOf(text) {
  return [...text.matchAll(fences)].map(([, indent, , language, code]) => `${language}\n${code.replace(new RegExp(`^${indent}`, 'gm'), '')}`)
}

function missingCode(text, source) {
  const written = new Set(codesOf(text))
  return codesOf(source).filter((code) => !written.has(code)).map((code) => JSON.stringify(code.slice(0, 80)))
}

function proseOf(text) {
  return text.replace(fences, '').replace(/(`+)(?!`)[\s\S]*?[^`]\1(?!`)/g, '')
}

function leftovers(text) {
  return proseOf(text)
    .split('\n')
    .filter((line) => /(?<!\\)<\/?[a-z]|^\s*import .* from |\bclass="|&(?:\w+|#\w+);|(?<!\$)\{[\w.]+\}/i.test(line))
}

function linksOf(text) {
  return [...proseOf(text).matchAll(/\]\(([^)\s]+)\)/g)].map(([, link]) => link)
}

function brokenLinks(text, texts, base) {
  return linksOf(text).filter((link) => link.startsWith('/') && !(link.startsWith(`${base}/`) && texts.has(link.slice(base.length + 1).split('#')[0])))
}

/** The index of a language names each of its pages once. The home is not in the menu, so it is not in the index. */
function indexProblems(locale, { texts, base, otherLocales, markdown }) {
  const folder = locale === 'root' ? '' : `${locale}/`
  const path = `${folder}llms.txt`
  if (!texts.has(path)) return [`${path}: the file does not exist`]
  const listed = [...texts.get(path).matchAll(/^- \[.*\]\(([^)\s]+\.md)\): \S/gm)].map(([, link]) => link.slice(base.length + 1))
  const localeOf = (page) => otherLocales.find((other) => page.startsWith(`${other}/`)) ?? 'root'
  const own = markdown.map(([page]) => page).filter((page) => localeOf(page) === locale && page !== `${folder}index.md`)
  return own.filter((page) => listed.filter((link) => link === page).length !== 1).map((page) => `${path}: ${page} is not there once, with a description`)
}
