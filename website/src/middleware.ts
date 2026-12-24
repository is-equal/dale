import { defineMiddleware } from 'astro:middleware'
import { withLaterWords } from './later-words.mjs'
import { withTableBoxes } from './table-box.mjs'
import { withUnbrokenCode } from './unbroken-code.mjs'
import { withBase } from './with-base.mjs'

const base = import.meta.env.BASE_URL.replace(/\/$/, '')

/** The pages write a link as "/reference/task/". Here it gets the folder where the website lives. */
export const onRequest = defineMiddleware(async ({ url }, next) => {
  const response = await next()
  if (!response.headers.get('content-type')?.includes('text/html')) return response
  const html = withTableBoxes(withUnbrokenCode(withLaterWords(await response.text(), url.pathname)))
  return new Response(base ? withBase(html, base) : html, response)
})
