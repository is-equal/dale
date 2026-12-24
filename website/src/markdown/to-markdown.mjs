import { findAnswer } from '../components/exercise-answer.mjs'
import { descendants, hasClass, parseHtml, textOf } from './html-tree.mjs'

const texts = {
  en: { line: 'Line', answer: 'Answer', allPages: 'All pages' },
  'pt-BR': { line: 'Linha', answer: 'Resposta', allPages: 'Todas as páginas' },
  es: { line: 'Línea', answer: 'Respuesta', allPages: 'Todas las páginas' },
}

// What only a browser uses.
const skippedTags = new Set(['script', 'style', 'link', 'noscript', 'svg', 'button', 'nav', 'footer', 'i', 'dale-copy-markdown'])
const skippedClasses = ['sl-anchor-link', 'copy', 'legend', 'details', 'fold', 'head', 'narrow']
const inlineTags = new Set(['a', 'code', 'strong', 'b', 'em', 'mark', 'span', 'time', 'br'])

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
  'task-line': (node, page) => descendants(node).filter(({ name }) => name === 'p').flatMap((text) => paragraph(text.children, page)),
  'dale-simulator': simulator,
  'dale-exercise': exercise,
  ...Object.fromEntries([1, 2, 3, 4].map((level) => [`h${level}`, (node, page) => [heading(node, page, level)]])),
}

/**
 * The Markdown of a page of the website, from its HTML: the page has all its texts there, whatever
 * component wrote them. addressOf gives the new address of each link, and index is the address of llms.txt.
 */
export function toMarkdown(html, { path, addressOf, index }) {
  try {
    const main = parseHtml(html.match(/<main[\s\S]*<\/main>/)?.[0] ?? '').children[0]
    if (!main) throw new Error('the page has no <main>')
    const page = { addressOf, texts: texts[main.attributes.lang] }
    if (!page.texts) throw new Error(`no texts for the language "${main.attributes.lang}"`)
    const [title, ...content] = blocks(main, page)
    const banner = main.children.find(isNotice)
    const notice = banner && `> ${inline(banner, page)}\n>\n> ${page.texts.allPages}: [llms.txt](${index})`
    return `${[title, notice, ...content].filter(Boolean).join('\n\n')}\n`
  } catch (error) {
    throw new Error(`${path}: Markdown version: ${error.message}`)
  }
}

/** The banner and the note under the footer are on every page, and so is the way back of a post. */
function isNotice(node) {
  return ['p', 'a'].includes(node.name) && 'data-pagefind-ignore' in node.attributes && !hasClass(node, 'version-tag')
}

function isSkipped(node) {
  if (typeof node === 'string') return false
  const { hidden, 'aria-hidden': ariaHidden } = node.attributes
  return skippedTags.has(node.name) || hidden !== undefined || ariaHidden === 'true' || skippedClasses.some((name) => hasClass(node, name)) || isNotice(node)
}

const visible = (node) => node.children.filter((child) => !isSkipped(child))
const isInline = (node) => typeof node === 'string' || inlineTags.has(node.name)

function blocks(node, page) {
  const result = []
  let line = []
  const endLine = () => {
    result.push(...paragraph(line, page))
    line = []
  }
  for (const child of withErrorsInColumns(visible(node))) {
    if (isInline(child)) {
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
 */
function withErrorsInColumns(nodes) {
  const elements = nodes.filter((node) => typeof node !== 'string')
  const isTerminal = (node) => node && hasClass(node, 'expressive-code') && descendants(node).some((child) => hasClass(child, 'is-terminal'))
  const terminals = new Map(
    elements.flatMap((node, index) => (hasClass(node, 'columns') && isTerminal(elements[index + 1]) ? [[node, elements[index + 1]]] : [])),
  )
  const moved = new Set(terminals.values())
  return nodes
    .filter((node) => !moved.has(node))
    .map((node) => {
      if (!terminals.has(node)) return node
      const [first, ...others] = visible(node).filter((child) => typeof child !== 'string')
      return { ...node, children: [{ ...first, children: [...first.children, terminals.get(node)] }, ...others] }
    })
}

function noRule({ name, attributes }) {
  const classes = attributes.class ? ` class="${attributes.class}"` : ''
  return new Error(`no rule for <${name}${classes}>. Say in src/markdown/to-markdown.mjs what it becomes, or that it is skipped.`)
}

function paragraph(nodes, page) {
  const text = inlineOf(nodes, page).trim().replace(/^\((\[[^\]]*\]\([^)]*\))\)$/, '$1')
  return text ? [text.replace(/^([-+#>]|\d+\.)(?=\s)/, '\\$1')] : []
}

function heading(node, page, level) {
  const text = hasClass(node, 'word') ? codeText(textOf(node)) : inline(node, page)
  return `${'#'.repeat(level)} ${text}`
}

function divBlocks(node, page) {
  return hasClass(node, 'equal') ? equalBlocks(node, page) : blocks(node, page)
}

/** A row of Equal.astro, whose looks name the tool of the first block. */
function equalBlocks(node, page) {
  const [row] = visible(node)
  const tool = row.attributes.style?.match(/--from:\s*'(\w+)'/)?.[1]
  if (!tool) throw new Error('a row of Equal.astro has no name for the first tool')
  const parts = visible(row).filter((part) => typeof part !== 'string')
  return parts.flatMap((part, index) => [...(index < 2 ? [`${[tool, 'dale'][index]}:`] : []), ...blocks({ children: [part] }, page)])
}

function sectionBlocks(node, page) {
  const label = node.attributes['aria-label']
  return [...(label ? [`**${label}**`] : []), ...blocks(node, page)]
}

function codeBlock(node) {
  const pre = descendants(node).find(({ name }) => name === 'pre')
  return [fence(codeLines(node).join('\n'), pre.attributes['data-language'])]
}

function codeLines(node) {
  return descendants(node)
    .filter((child) => hasClass(child, 'ec-line'))
    .map((line) => textOf(line).replace(/\n$/, ''))
}

function fence(code, language) {
  const marks = '`'.repeat(Math.max(3, longestTicks(code) + 1))
  return `${marks}${language}\n${code}\n${marks}`
}

function longestTicks(text) {
  return Math.max(0, ...(text.match(/`+/g) ?? []).map(({ length }) => length))
}

function list(node, page, markOf) {
  const items = visible(node).filter(({ name }) => name === 'li')
  // An item with a title is a part of the page, and its title comes first.
  if (items.some(titleOf)) {
    return items.flatMap((item) => {
      const title = titleOf(item)
      return [...blocks({ children: [title] }, page), ...blocks({ children: item.children.filter((child) => child !== title) }, page)]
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

function titleOf(item) {
  return item.children.find(({ name }) => /^h\d$/.test(name))
}

function itemBlocks(item, page) {
  const children = visible(item).filter((child) => !hasClass(child, 'number'))
  const [link, text, ...others] = children.filter((child) => typeof child !== 'string' || child.trim())
  // A row of PageList.astro: the name of a page and its description, in two columns.
  if (link?.name === 'a' && text?.name === 'span' && others.length === 0) return [`${inlineOf([link], page)}: ${inline(text, page)}`]
  return blocks({ children }, page)
}

function table(node, page) {
  const isAnswers = node.attributes.role === 'table'
  const rows = descendants(node)
    .filter(({ name }) => name === 'tr')
    .map((row) => visible(row).filter(({ name }) => name === 'td' || name === 'th'))
    .map((cells) => cells.map((cell) => cellText(cell, page, isAnswers)))
  const [head, ...body] = rows
  const row = (cells) => `| ${cells.join(' | ')} |`
  return [[row(head), row(head.map(() => '---')), ...body.map(row)].join('\n')]
}

/** In a table of ComparisonTable.astro, the looks separate the answer from its text. */
function cellText(cell, page, isAnswer) {
  const [answer, text] = isAnswer && cell.name === 'td' ? visible(cell).filter((child) => typeof child !== 'string') : []
  const written = text ? `${inlineOf([answer], page)}. ${inline({ children: [text] }, page)}` : inline(cell, page)
  return written.replaceAll('|', '\\|')
}

/** The table with the result of each case, which the page shows only without JavaScript, and the note under it. */
function simulator(node, page) {
  const parts = descendants(node)
  const note = parts.find(({ attributes }) => 'data-note' in attributes)
  return [...table(parts.find(({ name }) => name === 'table'), page), ...paragraph(note.children, page)]
}

/** The exercise with one right answer, because a reader of the file cannot press a button. */
function exercise(node, page) {
  const parts = descendants(node)
  const part = (name) => parts.find((child) => child.name === name)
  const withAttribute = (name) => parts.filter(({ attributes }) => name in attributes)
  const { 'data-solution': solution, 'data-start': start } = node.attributes
  const code = (line) => {
    const sheet = parts.find((child) => hasClass(child, 'sheet')).children.filter((child) => typeof child !== 'string')
    const lines = sheet.flatMap((child) => (child.name === 'textarea' ? [line] : codeLines(child)))
    return fence(lines.join('\n'), sheet.length > 1 ? 'dale' : 'terminal')
  }
  const answers = withAttribute('data-match')
  const answer = answers[findAnswer(answers.map(({ attributes }) => attributes['data-match']), solution)]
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

function inline(node, page) {
  return inlineOf(visible(node), page).trim()
}

function inlineOf(nodes, page) {
  return nodes
    .filter((node) => !isSkipped(node))
    .map((node) => inlineText(node, page))
    .reduce((text, part) => text + (/\s$/.test(text) ? part.trimStart() : part), '')
}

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

function versionTag(node, page) {
  const text = inlineOf(node.children, page).trim()
  return ` (${node.name === 'a' ? `[${text}](${page.addressOf(node.attributes.href)})` : text})`
}

function link(node, page) {
  const isTag = (child) => hasClass(child, 'version-tag')
  const plain = inlineOf(node.children.filter((child) => !isTag(child)), page).trim()
  const text = hasClass(node, 'word') ? codeText(textOf({ children: node.children.filter((child) => !isTag(child)) }).trim()) : plain
  const tags = node.children.filter(isTag).map((tag) => versionTag(tag, page))
  // A button of the page has space around it, and no space in the HTML.
  const space = hasClass(node, 'press') ? ' ' : ''
  return `${space}[${text}](${page.addressOf(node.attributes.href)})${tags.join('')}${space}`
}

function codeText(text) {
  const marks = '`'.repeat(longestTicks(text) + 1)
  const space = /^`|`$/.test(text) ? ' ' : ''
  return `${marks}${space}${text}${space}${marks}`
}

function escaped(text) {
  return text.replace(/[\\`*[\]]|<(?=[a-z/!])|(?<![\p{L}\d])_|_(?![\p{L}\d])/giu, '\\$&')
}
