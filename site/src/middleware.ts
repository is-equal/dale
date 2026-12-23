import { defineMiddleware } from 'astro:middleware'
import { withBase } from './with-base.mjs'

const base = import.meta.env.BASE_URL.replace(/\/$/, '')

/** The pages write a link as "/reference/task/". Here it gets the folder where the site lives. */
export const onRequest = defineMiddleware(async (_, next) => {
  const response = await next()
  if (!base || !response.headers.get('content-type')?.includes('text/html')) return response
  return new Response(withBase(await response.text(), base), response)
})
