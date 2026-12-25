import { locales, site } from '../address.mjs'
import { statuses } from '../versions.mjs'
import { fullAddress, indexAddress, localeOf, markdownAddress, markdownLink, pageAddress } from './address.mjs'
import { attributesOf } from './html-tree.mjs'
import { toMarkdown } from './to-markdown.mjs'

// These pages only gather texts of the other pages, so they would repeat them in llms-full.txt.
const gatheringPages = ['reference', 'reference/cheat-sheet', 'recipes', 'blog']

const texts = {
  root: {
    advice: (install) => `Version 0.1 of dale is released, and the language can still change before 1.0. To install it, follow ${install}. Only the words of version 0.1 work today: a word of a later version has a mark such as "Planned for version 0.2", and dale refuses it. The tests compare the terminal output of version 0.1 with the real dale. The output of a later version shows the plan.`,
    start: (rules, sheet) => `To write a \`.dale\` file, read these two pages first: ${rules} and ${sheet}. Then open the page of each word that you use. In the rules of a word, a name in capital letters is yours to choose, and \`…\` is the rest of the block.`,
    home: 'Home page',
    full: 'All pages in one file',
    languages: 'In other languages',
  },
  'pt-br': {
    advice: (install) => `A versão 0.1 da dale foi lançada, e a linguagem ainda pode mudar antes da 1.0. Para instalar, siga ${install}. Só as palavras da versão 0.1 funcionam hoje: uma palavra de uma versão posterior tem uma marca como "Planejada para a versão 0.2", e a dale a recusa. Os testes comparam as saídas de terminal da versão 0.1 com a dale de verdade. As de uma versão posterior mostram o plano.`,
    start: (rules, sheet) => `Para escrever um arquivo \`.dale\`, leia primeiro estas duas páginas: ${rules} e ${sheet}. Depois, abra a página de cada palavra que você usar. Nas regras de uma palavra, você escolhe o nome que está em maiúsculas, e \`…\` é o resto do bloco.`,
    home: 'Página inicial',
    full: 'Todas as páginas num arquivo só, em inglês',
    languages: 'Em outros idiomas',
  },
  es: {
    advice: (install) => `La versión 0.1 de dale ya se publicó, y el lenguaje todavía puede cambiar antes de la 1.0. Para instalarlo, sigue ${install}. Solo las palabras de la versión 0.1 funcionan hoy: una palabra de una versión posterior tiene una marca como "Planeada para la versión 0.2", y dale la rechaza. Las pruebas comparan las salidas de terminal de la versión 0.1 con la herramienta dale real. Las de una versión posterior muestran el plan.`,
    start: (rules, sheet) => `Para escribir un archivo \`.dale\`, lee primero estas dos páginas: ${rules} y ${sheet}. Después, abre la página de cada palabra que uses. En las reglas de una palabra, tú eliges el nombre que está en mayúsculas, y \`…\` es el resto del bloque.`,
    home: 'Página de inicio',
    full: 'Todas las páginas en un solo archivo, en inglés',
    languages: 'En otros idiomas',
  },
}

/** The Markdown of one page, with what llms.txt says about it. Without a noindex, a page has one. */
export function readTextPage(id, html) {
  const tags = [...html.matchAll(/<meta\s((?:"[^"]*"|'[^']*'|[^"'>])*)>/g)].map(([, text]) => attributesOf(text))
  const content = (name) => tags.find((tag) => tag.name === name)?.content ?? ''
  if (content('robots').includes('noindex')) return undefined
  const markdown = toMarkdown(html, { path: id || 'home', addressOf: markdownLink, index: indexAddress(localeOf(id)) })
  return { id, markdown, title: markdown.match(/^# (.*)/)[1], planned: plannedMark(markdown, localeOf(id)), description: content('description') }
}

/** What the top of a page says when it is only planned, such as "Planned for version 0.2". */
export function plannedMark(markdown, locale) {
  return markdown.match(new RegExp(`^\\[(${statuses.planned.tag[locale]} [\\d.]+)\\]`, 'm'))?.[1]
}

const linkOf = ({ id, title }) => `[${title}](${markdownAddress(id)})`

/** The index of one language, in the form of https://llmstxt.org. pages: id to the result of readTextPage. */
export function indexFile(locale, pages, sidebar) {
  const idOf = (slug) => (locale === 'root' ? slug : `${locale}/${slug}`)
  const page = (slug) => {
    const found = pages.get(idOf(slug))
    if (!found) throw new Error(`llms.txt: src/sidebar.mjs names a page that does not exist: ${idOf(slug)}`)
    return found
  }
  const home = pages.get(locale === 'root' ? '' : locale)
  const { advice, start, home: homeLabel, full, languages } = texts[locale]
  const others = Object.entries(locales)
    .filter(([other]) => other !== locale)
    .map(([other, { label }]) => `[${label}](${indexAddress(other)})`)
  const section = (label, items) => `## ${label}\n\n${items.map((item) => `- ${linkOf(item)}${item.planned ? ` (${item.planned})` : ''}: ${item.description}`).join('\n')}`
  const sections = sectionsOf(sidebar, locales[locale].lang).map(({ label, slugs }) => section(label ?? page(slugs[0]).title, slugs.map(page)))
  return `${[
    '# dale',
    `> ${home.description}`,
    `Base URL: ${site}${pageAddress(home.id)}`,
    advice(linkOf(page('install'))),
    start(linkOf(page('reference/rules')), linkOf(page('reference/cheat-sheet'))),
    `- [${full}](${fullAddress})\n- ${languages}: ${others.join(', ')}`,
    section(homeLabel, [home]),
    ...sections,
  ].join('\n\n')}\n`
}

/** The pages of a group stand together. The pages outside the groups make the last section. */
function sectionsOf(sidebar, lang) {
  const isPage = (item) => typeof item === 'string' || item.slug !== undefined
  const slugOf = (item) => (typeof item === 'string' ? item : item.slug)
  const sectionsIn = (items, path) => {
    const slugs = items.filter(isPage).map(slugOf)
    const groups = items.filter((item) => !isPage(item))
    const own = slugs.length > 0 ? [{ label: path.length > 0 ? path.join(': ') : undefined, slugs }] : []
    const nested = groups.flatMap(({ label, translations, items }) => sectionsIn(items, [...path, translations?.[lang] ?? label]))
    return path.length > 0 ? [...own, ...nested] : [...nested, ...own]
  }
  return sectionsIn(sidebar, [])
}

/** All the pages in English, in the order of the menu. */
export function fullFile(pages, sidebar) {
  const slugs = sectionsOf(sidebar, locales.root.lang).flatMap(({ slugs }) => slugs)
  const own = ['', ...slugs.filter((slug) => !gatheringPages.includes(slug))].map((slug) => pages.get(slug))
  // The notice of each page is the same, so the top of the file has it once.
  const parts = own.map(({ id, markdown }) => markdown.trimEnd().replace(/\n\n(?:>.*\n?)+/, `\n\n${markdownAddress(id)}\n`))
  const { description } = pages.get('')
  const top = `# dale\n\n> ${description}\n\n${texts.root.advice(linkOf(pages.get('install')))}\n\nIn the rules of a word, a name in capital letters is yours to choose, and \`…\` is the rest of the block.\n\nEach page starts with its title and its address. The index is [llms.txt](${indexAddress('root')}).`
  return `${[top, ...parts].join('\n\n---\n\n')}\n`
}
