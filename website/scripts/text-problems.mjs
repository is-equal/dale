import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { plannedMark } from '../src/markdown/text-files.mjs'
import { withExampleFiles } from '../src/plugins/example-files.mjs'
import { listFiles } from './example-files.mjs'

/**
 * @typedef {import('../src/address.mjs').Locale} Locale
 * @typedef {Map<string, string>} Files By the path of each file.
 * @typedef {{ site: string, base: string, locales: typeof import('../src/address.mjs').locales }} Website
 */

/**
 * Reads the built text files, the HTML and the sources of the pages with the code of examples/, for textProblems.
 * @type {(dist: string, docs: string) => { texts: Files, pages: Files, sources: Files }}
 */
export function readTexts(dist, docs) {
  /** @type {(folder: string, paths: string[]) => Files} */
  const read = (folder, paths) => new Map(paths.map((path) => [path, readFileSync(join(folder, path), 'utf8')]))
  const built = listFiles(dist).filter((path) => !path.startsWith('pagefind/'))
  return {
    texts: read(dist, built.filter((path) => /\.(md|txt)$/.test(path))),
    pages: read(dist, built.filter((path) => path.endsWith('.html'))),
    sources: new Map([...read(docs, listFiles(docs).filter((path) => path.endsWith('.mdx')))].map(([path, text]) => [path, withExampleFiles(text)])),
  }
}

/**
 * Examines the files for the AI models and gives one line of text for each problem.
 * @type {(files: { texts: Files, pages: Files, sources: Files }, website: Website) => string[]}
 */
export function textProblems({ texts, pages, sources }, { site, base, locales }) {
  const localeNames = /** @type {Locale[]} */ (Object.keys(locales))
  const otherLocales = localeNames.filter((locale) => locale !== 'root')
  /** @param {string} html */
  const isIndexed = (html) => !/<meta name="robots" content="[^"]*noindex/.test(html)
  /** @type {(path: string) => Locale} */
  const localeOf = (path) => otherLocales.find((locale) => path.startsWith(`${locale}/`)) ?? 'root'
  const expected = new Map([...pages].filter(([, html]) => isIndexed(html)).map(([path, html]) => [path.replace(/\.html$/, '.md'), html]))
  const markdown = [...texts].filter(([path]) => path.endsWith('.md'))
  const sourceOf = new Map([...sources].map(([path, text]) => [path.replace(/(\/?index)?\.mdx$/, '/index.md').replace(/^\//, ''), text]))
  return [
    ...[...expected.keys()].filter((path) => !texts.has(path)).map((path) => `${path}: the page has no Markdown version`),
    ...markdown.filter(([path]) => !expected.has(path)).map(([path]) => `${path}: the Markdown version has no page`),
    ...[...expected].filter(([path, html]) => !linksTo(html, 'alternate', `${base}/${path}`)).map(([path]) => `${path}: its page has no link to it`),
    ...[...expected].filter(([path, html]) => !linksTo(html, 'describedby', `${base}/${indexPath(localeOf(path))}`)).map(([path]) => `${path}: its page has no link to the llms.txt of its language`),
    ...markdown.flatMap(([path, text]) => leftovers(text).map((line) => `${path}: HTML or JSX in the text: ${line}`)),
    ...markdown.flatMap(([path, text]) => missingCode(text, sourceOf.get(path) ?? '').map((code) => `${path}: a block of code of the page is missing or different: ${code}`)),
    ...[...texts].flatMap(([path, text]) => brokenLinks(text, texts, base).map((link) => `${path}: ${link}: no text file has this address`)),
    ...localeNames.flatMap((locale) => indexProblems(indexPath(locale), { texts, site, base, locale, own: markdown.map(([path]) => path).filter((path) => localeOf(path) === locale) })),
    ...(texts.has('llms-full.txt') ? [] : ['llms-full.txt: the file does not exist']),
  ]
}

/** @param {Locale} locale */
function indexPath(locale) {
  return locale === 'root' ? 'llms.txt' : `${locale}/llms.txt`
}

/** @type {(html: string, relation: string, address: string) => boolean} */
function linksTo(html, relation, address) {
  return (html.match(/<link\b[^>]*>/g) ?? []).some((tag) => tag.includes(`rel="${relation}"`) && tag.includes(`href="${address}"`))
}

const fences = /^( *)(`{3,})(\S*)[^\n]*\n([\s\S]*?)\n?\1\2$/gm

/** @param {string} text */
function codesOf(text) {
  return [...text.matchAll(fences)].map(([, indent, , language, code]) => `${language}\n${code.replace(new RegExp(`^${indent}`, 'gm'), '')}`)
}

/** @type {(text: string, source: string) => string[]} */
function missingCode(text, source) {
  const written = new Set(codesOf(text))
  return codesOf(source).filter((code) => !written.has(code)).map((code) => JSON.stringify(code.slice(0, 80)))
}

/** @param {string} text */
function proseOf(text) {
  return text.replace(fences, '').replace(/(`+)(?!`)[\s\S]*?[^`]\1(?!`)/g, '')
}

/** @param {string} text */
function leftovers(text) {
  return proseOf(text)
    .split('\n')
    .filter((line) => /(?<!\\)<\/?[a-z]|^\s*import .* from |\bclass="|&(?:\w+|#\w+);|(?<!\$)\{[\w.]+\}/i.test(line))
}

/** @param {string} text */
function linksOf(text) {
  return [...proseOf(text).matchAll(/\]\(([^)\s]+)\)/g)].map(([, link]) => link)
}

/** @type {(text: string, texts: Files, base: string) => string[]} */
function brokenLinks(text, texts, base) {
  return linksOf(text).filter((link) => link.startsWith('/') && !(link.startsWith(`${base}/`) && texts.has(link.slice(base.length + 1).split('#')[0])))
}

/**
 * The index of a language has the form of https://llmstxt.org, and names each page of the language once and no other.
 * own: the pages of the language.
 * @type {(path: string, website: { texts: Files, site: string, base: string, locale: Locale, own: string[] }) => string[]}
 */
function indexProblems(path, { texts, site, base, locale, own }) {
  const text = texts.get(path)
  if (text === undefined) return [`${path}: the file does not exist`]
  const [top, ...sections] = text.split(/^## /m)
  const items = sections.flatMap((section) => section.split('\n').filter((line) => line.startsWith('- ')))
  const folder = `${site}${base}/${path.replace(/llms\.txt$/, '')}`
  const listed = items.map((item) => new URL(item.match(listItem)?.[1] ?? '', folder).pathname.slice(base.length + 1))
  const marks = new Map(listed.map((page, index) => [page, items[index].match(listItem)?.[2]]))
  return [
    ...(/^# .+\n\n> .+\n/.test(top) && text.match(/^# /gm)?.length === 1 ? [] : [`${path}: it does not start with its only title and a summary after ">"`]),
    ...(top.includes(`\nBase URL: ${folder}\n`) ? [] : [`${path}: it has no line "Base URL: ${folder}"`]),
    ...sections.filter((section) => !isFileList(section)).map((section) => `${path}: "${section.split('\n')[0]}" is not a title with a list of links`),
    ...own.filter((page) => listed.filter((link) => link === page).length !== 1).map((page) => `${path}: ${page} is not there once, with a description`),
    ...own
      .map((page) => ({ page, mark: marks.get(page), wanted: plannedMark(texts.get(page) ?? '', locale) }))
      .filter(({ page, mark, wanted }) => marks.has(page) && mark !== wanted)
      .map(({ page, mark, wanted }) => `${path}: ${page} has the mark "${mark ?? ''}", and its page says "${wanted ?? ''}"`),
    ...listed.filter((page) => !own.includes(page)).map((page) => `${path}: ${page} is not a page of this language`),
  ]
}

const listItem = /^- \[[^\]]+\]\(([^)\s]+)\)(?: \(([^)]+)\))?: \S/

/**
 * A section can have one paragraph before its list.
 * @param {string} section
 */
function isFileList(section) {
  const [, ...parts] = section.trim().split(/\n\n+/)
  const list = parts.at(-1)?.split('\n') ?? []
  return parts.length <= 2 && list.length > 0 && list.every((line) => listItem.test(line)) && !/^([-#>]|```)/.test(parts.length === 2 ? parts[0] : '')
}
