import { base, locales } from '../address.mjs'
import { findAnswer } from '../components/exercise-answer.mjs'
import { notices, planAddress } from '../notice.mjs'
import { localeNames } from './address.mjs'
import { descendants, hasClass, parseHtml, textOf } from './html-tree.mjs'

/**
 * @typedef {import('../address.mjs').Locale} Locale
 * @typedef {import('./html-tree.mjs').Tag} Tag
 * @typedef {import('./html-tree.mjs').Part} Part
 * @typedef {Pick<Tag, 'children'>} Parent
 * @typedef {{ addressOf: (href: string) => string, texts: { line: string, answer: string, allPages: string } }} Page
 * @typedef {(node: Tag, page: Page) => string[]} Rule The blocks of Markdown that a tag becomes.
 */

/** @type {Record<Locale, Page['texts']>} */
const texts = {
  root: { line: 'Line', answer: 'Answer', allPages: 'All pages' },
  'pt-br': { line: 'Linha', answer: 'Resposta', allPages: 'Todas as páginas' },
  es: { line: 'Línea', answer: 'Respuesta', allPages: 'Todas las páginas' },
}

// What only a browser uses.
const skippedTags = new Set(['script', 'style', 'link', 'noscript', 'svg', 'button', 'nav', 'footer', 'i', 'dale-copy-markdown'])
const skippedClasses = ['sl-anchor-link', 'copy', 'legend', 'details', 'fold', 'head', 'narrow', 'version-picker']
const inlineTags = new Set(['a', 'code', 'strong', 'b', 'em', 'mark', 'span', 'time', 'br'])

/** @type {Record<string, Rule>} */
const blockRules = {
  main: blocks,
  div: divBlocks,
  section: sectionBlocks,
  details: blocks,
  summary: (node, page) => [`**${inline(node, page)}**`],
  dl: blocks,
  dt: (node, page) => [`**${inline(node, page)}**`],
  dd: blocks,
  p: (node, page) => paragraph(node.children, page),
  figure: codeBlock,
  ul: (node, page) => list(node, page, () => '- '),
  ol: (node, page) => list(node, page, (item, index) => (item.attributes.value ? `- ${page.texts.line} ${item.attributes.value}: ` : `${index + 1}. `)),
  table,
  'dale-opening-run': blocks,
  'dale-simulator': simulator,
  'dale-exercise': exercise,
  ...Object.fromEntries([1, 2, 3, 4].map(headingRule)),
}

/**
 * The Markdown of a page of the website, from its HTML: the page has all its texts there, whatever
 * component wrote them. addressOf gives the new address of each link, and index is the address of llms.txt.
 * @param {string} html
 * @param {{ path: string, addressOf: Page['addressOf'], index: string }} options
 */
export function toMarkdown(html, { path, addressOf, index }) {
  try {
    const main = parseHtml(html.match(/<main[\s\S]*<\/main>/)?.[0] ?? '').children[0]
    if (!main || typeof main === 'string') throw new Error('the page has no <main>')
    const locale = localeNames.find((name) => locales[name].lang === main.attributes.lang)
    if (!locale) throw new Error(`no texts for the language "${main.attributes.lang}"`)
    const page = { addressOf, texts: texts[locale] }
    const [title, ...content] = blocks(main, page)
    return `${[title, notice(locale, page, index), ...content].join('\n\n')}\n`
  } catch (error) {
    throw new Error(`${path}: Markdown version: ${error instanceof Error ? error.message : error}`)
  }
}

/**
 * The notice comes from its source and not from the banner, because only two pages have the banner.
 * @type {(locale: Locale, page: Page, index: string) => string}
 */
function notice(locale, page, index) {
  const { text, plan } = notices[locale]
  return `> ${text} [${plan}](${page.addressOf(base + planAddress(locale))})\n>\n> ${page.texts.allPages}: [llms.txt](${index})`
}

/**
 * The banner, the note under the footer and the way back of a post are not the text of the page.
 * @param {Tag} node
 */
function isNotice(node) {
  return ['p', 'a'].includes(node.name) && 'data-pagefind-ignore' in node.attributes && !hasClass(node, 'version-tag')
}

/** @param {Part} node */
function isSkipped(node) {
  if (typeof node === 'string') return false
  const { hidden, 'aria-hidden': ariaHidden } = node.attributes
  return skippedTags.has(node.name) || hidden !== undefined || ariaHidden === 'true' || skippedClasses.some((name) => hasClass(node, name)) || isNotice(node)
}

/** @param {Parent} node */
const visible = (node) => node.children.filter((child) => !isSkipped(child))
/** @param {Parent} node */
const visibleTags = (node) => visible(node).filter((child) => typeof child !== 'string')

/**
 * What the page must have, because the text would be wrong without it.
 * @template T
 * @param {T | undefined} found
 * @param {string} what
 */
function required(found, what) {
  if (found === undefined) throw new Error(`the page has no ${what}`)
  return found
}

/** @type {(node: Parent, page: Page) => string[]} */
function blocks(node, page) {
  const result = []
  /** @type {Part[]} */
  let line = []
  const endLine = () => {
    result.push(...paragraph(line, page))
    line = []
  }
  for (const child of withErrorsInColumns(visible(node))) {
    if (typeof child === 'string' || inlineTags.has(child.name)) {
      line.push(child)
      continue
    }
    endLine()
    const rule = Object.hasOwn(blockRules, child.name) && blockRules[child.name]
    if (!rule) throw noRule(child)
    result.push(...rule(child, page))
  }
  endLine()
  return result
}

/**
 * A terminal under two columns shows what the first one gives, as in "This does not work" beside "This works".
 * In one column of text it would follow the code that works, so it goes to the end of the first.
 * @param {Part[]} nodes
 */
function withErrorsInColumns(nodes) {
  const elements = nodes.filter((node) => typeof node !== 'string')
  /** @param {Tag | undefined} node */
  const isTerminal = (node) => node && hasClass(node, 'expressive-code') && descendants(node).some((child) => hasClass(child, 'is-terminal'))
  /** @type {Map<Part, Tag>} */
  const terminals = new Map()
  elements.forEach((node, index) => {
    if (hasClass(node, 'columns') && isTerminal(elements[index + 1])) terminals.set(node, elements[index + 1])
  })
  /** @type {Set<Part>} */
  const moved = new Set(terminals.values())
  return nodes
    .filter((node) => !moved.has(node))
    .map((node) => {
      const terminal = terminals.get(node)
      if (!terminal || typeof node === 'string') return node
      const [first, ...others] = visibleTags(node)
      return { ...node, children: [{ ...first, children: [...first.children, terminal] }, ...others] }
    })
}

/** @param {Tag} node */
function noRule({ name, attributes }) {
  const classes = attributes.class ? ` class="${attributes.class}"` : ''
  return new Error(`no rule for <${name}${classes}>. Say in src/markdown/to-markdown.mjs what it becomes, or that it is skipped.`)
}

/** @type {(nodes: Part[], page: Page) => string[]} */
function paragraph(nodes, page) {
  const text = inlineOf(nodes, page).trim().replace(/^\((\[[^\]]*\]\([^)]*\))\)$/, '$1')
  return text ? [text.replace(/^([-+#>]|\d+\.)(?=\s)/, '\\$1')] : []
}

/** @type {(level: number) => [string, Rule]} */
function headingRule(level) {
  return [`h${level}`, (node, page) => [`${'#'.repeat(level)} ${hasClass(node, 'word') ? codeText(textOf(node)) : inline(node, page)}`]]
}

/** @type {Rule} */
function divBlocks(node, page) {
  return hasClass(node, 'equal') ? equalBlocks(node, page) : blocks(node, page)
}

/**
 * A row of Equal.astro, whose looks name the tool of the first block.
 * @type {Rule}
 */
function equalBlocks(node, page) {
  const row = required(visibleTags(node)[0], 'row in Equal.astro')
  const tool = row.attributes.style?.match(/--from:\s*'(\w+)'/)?.[1]
  if (!tool) throw new Error('a row of Equal.astro has no name for the first tool')
  return visibleTags(row).flatMap((part, index) => [...(index < 2 ? [`${[tool, 'dale'][index]}:`] : []), ...blocks({ children: [part] }, page)])
}

/** @type {Rule} */
function sectionBlocks(node, page) {
  const label = node.attributes['aria-label']
  return [...(label ? [`**${label}**`] : []), ...blocks(node, page)]
}

/** @param {Tag} node */
function codeBlock(node) {
  const pre = required(descendants(node).find(({ name }) => name === 'pre'), '<pre> in a block of code')
  return [fence(codeLines(node).join('\n'), required(pre.attributes['data-language'], 'language of a block of code'))]
}

/** @param {Tag} node */
function codeLines(node) {
  return descendants(node)
    .filter((child) => hasClass(child, 'ec-line'))
    .map((line) => textOf(line).replace(/\n$/, ''))
}

/** @type {(code: string, language: string) => string} */
function fence(code, language) {
  const marks = '`'.repeat(Math.max(3, longestTicks(code) + 1))
  return `${marks}${language}\n${code}\n${marks}`
}

/** @param {string} text */
function longestTicks(text) {
  return Math.max(0, ...(text.match(/`+/g) ?? []).map(({ length }) => length))
}

/** @type {(node: Tag, page: Page, markOf: (item: Tag, index: number) => string) => string[]} */
function list(node, page, markOf) {
  const items = visibleTags(node).filter(({ name }) => name === 'li')
  // An item with a title is a part of the page, and its title comes first.
  if (items.some(titleOf)) {
    return items.flatMap((item) => {
      const title = titleOf(item)
      return [...blocks({ children: title ? [title] : [] }, page), ...blocks({ children: item.children.filter((child) => child !== title) }, page)]
    })
  }
  const parts = items.map((item) => itemBlocks(item, page))
  const isShort = parts.every((part) => part.length <= 1 || part.slice(1).every((block) => /^(- |\d+\. )/.test(block)))
  const written = items.map((item, index) => {
    const mark = markOf(item, index)
    const indent = ' '.repeat(mark.startsWith('-') ? 2 : mark.length)
    return mark + parts[index].join(isShort ? '\n' : '\n\n').replace(/\n(?=[^\n])/g, `\n${indent}`)
  })
  return [written.join(isShort ? '\n' : '\n\n')]
}

/** @param {Tag} item */
function titleOf(item) {
  return item.children.find((child) => typeof child !== 'string' && /^h\d$/.test(child.name))
}

/** @type {(part: Part | undefined, name: string) => part is Tag} */
function isTag(part, name) {
  return typeof part === 'object' && part.name === name
}

/** @type {Rule} */
function itemBlocks(item, page) {
  const children = visible(item).filter((child) => !hasClass(child, 'number'))
  const [link, text, ...others] = children.filter((child) => typeof child !== 'string' || child.trim())
  // A row of PageList.astro: the name of a page and its description, in two columns.
  if (isTag(link, 'a') && isTag(text, 'span') && others.length === 0) return [`${inlineOf([link], page)}: ${inline(text, page)}`]
  return blocks({ children }, page)
}

/** @type {Rule} */
function table(node, page) {
  const isAnswers = node.attributes.role === 'table'
  const rows = descendants(node)
    .filter(({ name }) => name === 'tr')
    .map((row) => visibleTags(row).filter(({ name }) => name === 'td' || name === 'th'))
    .map((cells) => cells.map((cell) => cellText(cell, page, isAnswers)))
  const [head, ...body] = rows
  /** @param {string[]} cells */
  const row = (cells) => `| ${cells.join(' | ')} |`
  return [[row(head), row(head.map(() => '---')), ...body.map(row)].join('\n')]
}

/**
 * In a table of ComparisonTable.astro, the looks separate the answer from its text.
 * @type {(cell: Tag, page: Page, isAnswer: boolean) => string}
 */
function cellText(cell, page, isAnswer) {
  const [answer, text] = isAnswer && cell.name === 'td' ? visibleTags(cell) : []
  const written = text ? `${inlineOf([answer], page)}. ${inline({ children: [text] }, page)}` : inline(cell, page)
  return written.replaceAll('|', '\\|')
}

/**
 * The table with the result of each case, which the page shows only without JavaScript, and the note under it.
 * @type {Rule}
 */
function simulator(node, page) {
  const parts = descendants(node)
  const note = required(parts.find(({ attributes }) => 'data-note' in attributes), 'note under the simulator')
  const results = required(parts.find(({ name }) => name === 'table'), 'table in the simulator')
  return [...table(results, page), ...paragraph(note.children, page)]
}

/**
 * The exercise with one right answer, because a reader of the file cannot press a button.
 * @type {Rule}
 */
function exercise(node, page) {
  const parts = descendants(node)
  /** @param {string} name */
  const part = (name) => required(parts.find((child) => child.name === name), `<${name}> in an exercise`)
  const { 'data-solution': solution = '', 'data-start': start = '' } = node.attributes
  const box = required(parts.find((child) => hasClass(child, 'sheet')), 'code in an exercise')
  const sheet = box.children.filter((child) => typeof child !== 'string')
  /** @param {string} line */
  const code = (line) => {
    const lines = sheet.flatMap((child) => (child.name === 'textarea' ? [line] : codeLines(child)))
    return fence(lines.join('\n'), sheet.length > 1 ? 'dale' : 'terminal')
  }
  const answers = parts.filter(({ attributes }) => 'data-match' in attributes)
  const answer = answers[findAnswer(answers.map(({ attributes }) => attributes['data-match'] ?? ''), solution)]
  if (!answer) throw new Error('no answer of the exercise matches its solution')
  return [
    ...blocks({ children: [part('h2')] }, page),
    inline(part('label'), page),
    ...(start.trim() ? [code(start)] : []),
    `**${page.texts.answer}**`,
    code(solution),
    ...blocks(answer, page),
  ]
}

/** @type {(node: Parent, page: Page) => string} */
function inline(node, page) {
  return inlineOf(visible(node), page).trim()
}

/** @type {(nodes: Part[], page: Page) => string} */
function inlineOf(nodes, page) {
  return nodes
    .filter((node) => !isSkipped(node))
    .map((node) => inlineText(node, page))
    .reduce((text, part) => text + (/\s$/.test(text) ? part.trimStart() : part), '')
}

/** @type {(node: Part, page: Page) => string} */
function inlineText(node, page) {
  if (typeof node === 'string') return escaped(node.replace(/\s+/g, ' '))
  if (hasClass(node, 'version-tag')) return versionTag(node, page)
  switch (node.name) {
    case 'a':
      return link(node, page)
    case 'code':
      return codeText(textOf(node))
    case 'strong':
    case 'b':
      return `**${inline(node, page)}**`
    case 'em':
      return `*${inline(node, page)}*`
    case 'br':
      return ' '
    case 'mark':
    case 'span':
    case 'time':
    case 'p':
      return inlineOf(node.children, page)
    default:
      throw noRule(node)
  }
}

/** @type {(node: Tag, page: Page) => string} */
function versionTag(node, page) {
  const text = inlineOf(node.children, page).trim()
  return ` (${node.name === 'a' ? `[${text}](${addressIn(node, page)})` : text})`
}

/** @type {(node: Tag, page: Page) => string} */
function addressIn(node, page) {
  return page.addressOf(required(node.attributes.href, 'address in a link'))
}

/** @type {(node: Tag, page: Page) => string} */
function link(node, page) {
  const children = node.children.filter((child) => !hasClass(child, 'version-tag'))
  const text = hasClass(node, 'word') ? codeText(textOf({ children }).trim()) : inlineOf(children, page).trim()
  const tags = node.children
    .filter((child) => typeof child !== 'string')
    .filter((child) => hasClass(child, 'version-tag'))
    .map((tag) => versionTag(tag, page))
  // A button of the page has space around it, and no space in the HTML.
  const space = hasClass(node, 'press') ? ' ' : ''
  return `${space}[${text}](${addressIn(node, page)})${tags.join('')}${space}`
}

/** @param {string} text */
function codeText(text) {
  const marks = '`'.repeat(longestTicks(text) + 1)
  const space = /^`|`$/.test(text) ? ' ' : ''
  return `${marks}${space}${text}${space}${marks}`
}

/** @param {string} text */
function escaped(text) {
  return text.replace(/[\\`*[\]]|<(?=[a-z/!])|(?<![\p{L}\d])_|_(?![\p{L}\d])/giu, '\\$&')
}
