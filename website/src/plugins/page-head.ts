import { defineRouteMiddleware, type StarlightRouteData } from '@astrojs/starlight/route-data'
import { isWord } from '../version-plan.mjs'

type HeadTag = StarlightRouteData['head'][number]

// Open Graph wants a language and a territory. "es_LA" is the Spanish of Latin America on Facebook.
const shares: Record<string, { locale: string; image: string }> = {
  en: { locale: 'en_US', image: 'The logo of dale beside a file with the tasks test, build and publish' },
  'pt-BR': { locale: 'pt_BR', image: 'O logo da dale ao lado de um arquivo com as tarefas test, build e publish' },
  es: { locale: 'es_LA', image: 'El logo de dale junto a un archivo con las tareas test, build y publish' },
}

// The big title of the home is a promise, and the title of a word can be only "run". Outside the page, each one needs more.
const titles: Record<string, { home: string; language: string }> = {
  en: { home: 'dale: a task runner that fits your free memory and CPU', language: 'dale language reference' },
  'pt-BR': { home: 'dale: um executor de tarefas que cabe na memória e na CPU livres', language: 'Referência da linguagem dale' },
  es: { home: 'dale: un ejecutor de tareas que se ajusta a la memoria y la CPU libres', language: 'Referencia del lenguaje dale' },
}

export const onRequest = defineRouteMiddleware(({ locals }) => {
  const route = locals.starlightRoute
  route.head.forEach(removeBackticks)
  route.head.push(...shareTags(route))
  setTitle(route)
  if (route.id === '404') route.head = route.head.filter((tag) => !namesOwnAddress(tag))
})

/** The description of a page can have `code`, and a search engine would show the backticks. */
function removeBackticks({ attrs }: HeadTag) {
  if (attrs && /description$/.test(String(attrs.name ?? attrs.property))) {
    attrs.content = String(attrs.content).replaceAll('`', '')
  }
}

/** Starlight writes the language of the page as the locale, and calls every page an article. */
function shareTags({ id, lang, locale, entry, head }: StarlightRouteData): HeadTag[] {
  const isHome = id === (locale ?? '')
  const share = shares[lang]
  setMeta(head, 'og:locale', share.locale)
  if (isHome || id === '404') setMeta(head, 'og:type', 'website')

  const others = Object.values(shares).filter((other) => other !== share)
  const tags = [metaTag('og:image:alt', share.image), ...others.map((other) => metaTag('og:locale:alternate', other.locale))]
  const { date } = entry.data
  return date ? [...tags, metaTag('article:published_time', date.toISOString())] : tags
}

function setTitle({ id, lang, locale, entry, head }: StarlightRouteData) {
  const slug = locale ? id.replace(`${locale}/`, '') : id
  const { home, language } = titles[lang]
  const text = id === (locale ?? '') ? home : isWord(slug) ? `${entry.data.title} | ${language}` : undefined
  if (!text) return
  const tag = head.find(({ tag }) => tag === 'title')
  if (!tag) throw new Error(`Starlight wrote no title for the page "${id}"`)
  tag.content = text
  setMeta(head, 'og:title', text)
}

function setMeta(head: HeadTag[], property: string, content: string) {
  const tag = head.find(({ attrs }) => attrs?.property === property)
  if (!tag?.attrs) throw new Error(`Starlight wrote no ${property}`)
  tag.attrs.content = content
}

function metaTag(property: string, content: string): HeadTag {
  return { tag: 'meta', attrs: { property, content }, content: '' }
}

/** The server shows the 404 page at any address, so the page has no address and no translation. */
function namesOwnAddress({ attrs }: HeadTag) {
  return attrs?.rel === 'canonical' || attrs?.rel === 'alternate' || attrs?.property === 'og:url' || attrs?.property === 'og:locale:alternate'
}
