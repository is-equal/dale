import { defineMiddleware } from 'astro:middleware'
import { withUnbrokenCode } from './unbroken-code.mjs'
import { withBase } from './with-base.mjs'

const base = import.meta.env.BASE_URL.replace(/\/$/, '')

/** The pages write a link as "/reference/task/". Here it gets the folder where the site lives. */
export const onRequest = defineMiddleware(async (_, next) => {
  const response = await next()
  if (!response.headers.get('content-type')?.includes('text/html')) return response
  const html = withUnbrokenCode(await response.text())
  return new Response(base ? withBase(html, base) : html, response)
})
