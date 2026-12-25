import assert from 'node:assert/strict'
import { test } from 'node:test'
import { headProblems } from './head-problems.mjs'

const address = { site: 'https://example.org', base: '/docs', locales: { root: { lang: 'en' }, es: { lang: 'es' } } }

function page(path, { lang = 'en', title = `Title of ${path}`, end = ' | docs', ...changes } = {}) {
  const metas = {
    description: `What ${path} says`,
    'og:title': title,
    'og:description': `What ${path} says`,
    'og:url': `https://example.org/docs/${path.replace('index.html', '')}`,
    'og:type': 'article',
    'og:locale': 'en_US',
    'og:image': 'https://example.org/docs/preview.png',
    'og:image:alt': 'A file',
    'og:site_name': 'docs',
    'twitter:card': 'summary_large_image',
    ...changes,
  }
  const tags = Object.entries(metas).filter(([, content]) => content !== undefined).map(([name, content]) => `<meta property="${name}" content='${content}'>`)
  return [path, `<html lang="${lang}"><head><title>${title}${end}</title>${tags.join('')}</head>`]
}

const problemsOf = (...pages) => headProblems(new Map(pages), address)

test('correct pages have no problem', () => {
  const pages = [
    page('index.html', { 'og:type': 'website' }),
    page('a/index.html', { title: 'Say "a"' }),
    page('run/index.html', { title: 'run | Reference', end: '' }),
    page('es/index.html', { lang: 'es', 'og:type': 'website', 'og:locale': 'es_LA' }),
    page('404.html', { 'og:type': 'website', robots: 'noindex', description: undefined, 'og:description': undefined, 'og:url': undefined }),
  ]
  assert.deepEqual(problemsOf(...pages), [])
})

for (const [rule, changes, expected] of [
  ['a page without a description', { description: undefined, 'og:description': undefined }, /description is missing/],
  ['a preview with another title', { 'og:title': 'Other' }, /og:title is "Other"/],
  ['a preview with the address of another page', { 'og:url': 'https://example.org/docs/' }, /og:url is/],
  ['a page that says that it is the home', { 'og:type': 'website' }, /og:type is "website", not "article"/],
  ['a locale without a territory', { 'og:locale': 'en' }, /language_TERRITORY/],
  ['a page that search engines cannot show', { robots: 'noindex' }, /robots is "noindex"/],
  ['a page in the wrong language', { lang: 'es' }, /the language of <html> is "es"/],
]) {
  test(`${rule} is a problem`, () => {
    assert.match(problemsOf(page('a/index.html', changes)).join('\n'), expected)
  })
}

test('two pages of a language with the same title are a problem', () => {
  const problems = problemsOf(page('a/index.html', { title: 'Same' }), page('b/index.html', { title: 'Same' }))
  assert.deepEqual(problems, ['a/index.html, b/index.html: head: the same title'])
})
