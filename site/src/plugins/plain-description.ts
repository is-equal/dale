import { defineRouteMiddleware } from '@astrojs/starlight/route-data'

/** The description of a page can have `code`, and a search engine would show the backticks. */
export const onRequest = defineRouteMiddleware(({ locals }) => {
  for (const { attrs } of locals.starlightRoute.head) {
    if (/description$/.test(String(attrs?.name ?? attrs?.property))) {
      attrs!.content = String(attrs!.content).replaceAll('`', '')
    }
  }
})
