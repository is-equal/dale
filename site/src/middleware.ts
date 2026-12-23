import { defineMiddleware } from 'astro:middleware'

const base = import.meta.env.BASE_URL.replace(/\/$/, '')
const rootLink = /(<(?:a|img)\s[^>]*?(?:href|src)=")\/(?!\/)([^"]*)/g

/** The pages write a link as "/referencia/task/". Here it gets the folder where the site lives. */
export const onRequest = defineMiddleware(async (_, next) => {
  const response = await next()
  if (!base || !response.headers.get('content-type')?.includes('text/html')) return response

  const html = (await response.text()).replace(rootLink, (link, start, path) =>
    `/${path}/`.startsWith(`${base}/`) ? link : `${start}${base}/${path}`,
  )
  return new Response(html, response)
})
